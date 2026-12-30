package mediafiles

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

type fakeTrailers struct {
	err   error
	asked []string
}

func (f *fakeTrailers) Save(_ context.Context, kind, id, lang string, height int, dest string) (metadata.SavedTrailer, error) {
	f.asked = append(f.asked, kind+" "+id+" "+lang)
	if f.err != nil {
		return metadata.SavedTrailer{}, f.err
	}
	return metadata.SavedTrailer{Key: "abcdefghijk", Height: height}, os.WriteFile(dest, []byte("mp4"), 0o644)
}

func TestSavedTrailers(t *testing.T) {
	ctx := context.Background()
	st, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	movies, shows := t.TempDir(), t.TempDir()
	insert := func(q string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := st.Write(ctx, func(tx *sql.Tx) error {
			res, err := tx.Exec(q, args...)
			if err != nil {
				return err
			}
			id, err = res.LastInsertId()
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	const who = "'now', 'test', 'now', 'test'"
	const stamps = "created_at, created_by, updated_at, updated_by"
	title := func(kind, name, root, folder, file string) int64 {
		lf := insert("INSERT INTO library_folders ("+stamps+", path, kind, label) VALUES ("+who+", ?, ?, ?)", filepath.Join(root, safeName(name)), kind, name)
		id := insert("INSERT INTO titles ("+stamps+", kind, name, sort_name, metadata_source, source_ids, original_language, why_added) VALUES ("+who+", ?, ?, ?, 'tmdb', '{\"tmdb\":\"11\"}', 'fr', 'by_hand')", kind, name, name)
		v := insert("INSERT INTO versions ("+stamps+", title_id, label, pick_rules_id, library_folder_id, folder_name, is_main) VALUES ("+who+", ?, 'Main', (SELECT min(id) FROM pick_rules), ?, ?, 1)", id, lf, folder)
		insert("INSERT INTO files ("+stamps+", version_id, relative_path, added_at, origin, placed_by) VALUES ("+who+", ?, ?, 'now', 'imported', 'move')", v, folder+"/"+file)
		full := filepath.Join(root, safeName(name), folder, file)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		return id
	}
	movie := title("movie", "Heat", movies, "Heat (1995)", "Heat (1995).mkv")
	show := title("show", "Dark: One", shows, "Dark", "S01E01.mkv")
	// A show whose TMDB id is a copied TVDB or TVmaze id: that is another show's trailer.
	for name, ids := range map[string]string{"Copy A": `{"tmdb":"77","tvdb":"77"}`, "Copy B": `{"tmdb":"78","tvmaze":"78"}`} {
		id := title("show", name, shows, name, "S01E01.mkv")
		insert("UPDATE titles SET source_ids = ? WHERE id = ?", ids, id)
		if _, can, err := readTrailerTitle(ctx, st.Read(), id); can || err != nil {
			t.Fatalf("%s: a trailer is offered by another show's id (%v)", name, err)
		}
		if l, err := trailersWanted(ctx, st.Read(), "show", 9); err != nil || slices.Contains(l, id) {
			t.Fatalf("%s: waits for a trailer: %v %v", name, l, err)
		}
	}
	theirs := title("movie", "Ran", movies, "Ran (1985)", "Ran.mkv")
	own := filepath.Join(movies, "Ran", "Ran (1985)", "Ran-trailer.mkv")
	if err := os.WriteFile(own, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	fake := &fakeTrailers{}
	s := &SavedTrailers{Store: st, Source: fake, KindOn: func(string) bool { return true }}
	s.Pass(ctx)
	if len(fake.asked) != 0 {
		t.Fatalf("saved while turned off: %v", fake.asked)
	}
	if err := SaveTrailerSettings(ctx, st, TrailerSettings{Movies: true, Shows: true, Quality: 1080}, database.System); err != nil {
		t.Fatal(err)
	}

	// YouTube or the metadata server not answering leaves no row: asked again.
	fake.err = errors.New("no answer")
	s.Pass(ctx)
	if _, found, _ := readSavedTrailer(ctx, st.Read(), movie); found {
		t.Fatal("a passing failure was kept")
	}

	fake.err, fake.asked = nil, nil
	s.Pass(ctx)
	movieTrailer := filepath.Join(movies, "Heat", "Heat (1995)", "Heat (1995)-trailer.mp4")
	showTrailer := filepath.Join(shows, "Dark One", "Dark", "Trailers", "Dark One.mp4")
	for _, p := range []string{movieTrailer, showTrailer} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("not saved: %v", err)
		}
	}
	if len(fake.asked) != 2 || fake.asked[0] != "movie 11 fr" {
		t.Errorf("asked = %v", fake.asked)
	}
	if row, _, _ := readSavedTrailer(ctx, st.Read(), theirs); row.State != "present" {
		t.Errorf("their trailer: %+v", row)
	}
	fake.asked = nil
	s.Pass(ctx)
	if len(fake.asked) != 0 {
		t.Errorf("asked again: %v", fake.asked)
	}

	// A failed re-download keeps the one there.
	fake.err = metadata.ErrNoStream
	if err := s.save(ctx, movie, true); err != nil {
		t.Fatal(err)
	}
	if row, _, _ := readSavedTrailer(ctx, st.Read(), movie); row.State != "saved" {
		t.Errorf("after a failed re-download: %+v", row)
	}

	// Another file under the saved name is someone else's.
	if err := os.WriteFile(movieTrailer, []byte("mine, not the saved one"), 0o644); err != nil {
		t.Fatal(err)
	}
	DropSavedTrailer(ctx, st, movie)
	if err := os.Remove(movieTrailer); err != nil {
		t.Errorf("a replaced trailer was deleted: %v", err)
	}
	// The button never replaces a file someone else put under that name.
	fake.err = nil
	mine := filepath.Join(movies, "Ran", "Ran (1985)", "Ran-trailer.mp4")
	if err := os.WriteFile(mine, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	fake.asked = nil
	if err := s.save(ctx, theirs, true); err != nil || len(fake.asked) != 0 {
		t.Errorf("replaced their file: %v %v", err, fake.asked)
	}
	DropSavedTrailer(ctx, st, show)
	DropSavedTrailer(ctx, st, theirs)
	for _, p := range []string{movieTrailer, showTrailer, filepath.Dir(showTrailer)} {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("still there: %s", p)
		}
	}
	if _, err := os.Stat(mine); err != nil {
		t.Error("removed a file HolyArrs did not save")
	}
	if _, err := os.Stat(own); err != nil {
		t.Error("removed a trailer HolyArrs did not save")
	}
}
