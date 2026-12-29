package discover

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/shows"
)

// A plugin with a folder grant learns the file linked to a track (path
// inside its folder, size); nobody else does, and a file outside its
// folders stays hidden.
func TestAddPluginFiles(t *testing.T) {
	t.Parallel()
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	lib := t.TempDir()
	if err := os.MkdirAll(filepath.Join(lib, "Artist", "Album"), 0o755); err != nil {
		t.Fatal(err)
	}
	const rel = "Artist/Album/01 One.flac"
	if err := os.WriteFile(filepath.Join(lib, filepath.FromSlash(rel)), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	ts, by := database.FormatTime(time.Now().UTC()), `{"kind":"system"}`
	var fid int64
	err = s.Write(context.Background(), func(tx *sql.Tx) error {
		ex := func(q string, args ...any) int64 {
			res, err := tx.Exec(q, args...)
			if err != nil {
				t.Fatalf("%s: %v", q, err)
			}
			id, _ := res.LastInsertId()
			return id
		}
		lf := ex(`INSERT INTO library_folders (created_at, created_by, updated_at, updated_by, path, kind, label, health, same_disk_as) VALUES (?, ?, ?, ?, ?, 'music', 'Music', 'ok', '[]')`, ts, by, ts, by, lib)
		var rules int64
		if err := tx.QueryRow("SELECT min(id) FROM pick_rules").Scan(&rules); err != nil {
			return err
		}
		title := ex(`INSERT INTO titles (created_at, created_by, updated_at, updated_by, kind, name, sort_name, source_ids, metadata_source, why_added, state)
			VALUES (?, ?, ?, ?, 'artist', 'Artist', 'Artist', '{}', 'tmdb', 'by_hand', 'active')`, ts, by, ts, by)
		ver := ex(`INSERT INTO versions (created_at, created_by, updated_at, updated_by, title_id, label, pick_rules_id, library_folder_id, folder_name, is_main) VALUES (?, ?, ?, ?, ?, 'Main', ?, ?, 'Artist', 1)`, ts, by, ts, by, title, rules, lf)
		fid = ex(`INSERT INTO files (created_at, created_by, updated_at, updated_by, slot_ids, version_id, relative_path, size, added_at, origin, placed_by, state) VALUES (?, ?, ?, ?, '[]', ?, ?, 1234, ?, 'imported', 'copy', 'present')`,
			ts, by, ts, by, ver, rel, ts)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	outside, err := os.MkdirTemp("", "holyarrs-outside-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(outside) })
	if err := os.WriteFile(filepath.Join(outside, "elsewhere.flac"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	linkRel := "Artist/Album/02 Link.flac"
	linked := os.Symlink(filepath.Join(outside, "elsewhere.flac"), filepath.Join(lib, filepath.FromSlash(linkRel))) == nil
	var linkID, goneID int64
	err = s.Write(context.Background(), func(tx *sql.Tx) error {
		var ver int64
		if err := tx.QueryRow("SELECT version_id FROM files WHERE id = ?", fid).Scan(&ver); err != nil {
			return err
		}
		add := func(rel string) int64 {
			res, err := tx.Exec(`INSERT INTO files (created_at, created_by, updated_at, updated_by, slot_ids, version_id, relative_path, size, added_at, origin, placed_by, state) VALUES (?, ?, ?, ?, '[]', ?, ?, 5, ?, 'imported', 'copy', 'present')`, ts, by, ts, by, ver, rel, ts)
			if err != nil {
				t.Fatal(err)
			}
			id, _ := res.LastInsertId()
			return id
		}
		linkID, goneID = add(linkRel), add("Artist/Album/03 Gone.flac")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// foldersOf stands in for plugins.Engine.FoldersOf (tested in its package).
	foldersOf := func(granted []string) FoldersOf {
		if granted == nil {
			return func(string) FolderOf { return nil }
		}
		folderOf := func(file string) (string, string, bool) {
			for _, g := range granted {
				if real, err := filepath.EvalSymlinks(g); err == nil {
					g = real // links followed on both sides, as a saved grant is
				}
				if r, err := filepath.Rel(g, file); err == nil && filepath.IsLocal(r) {
					return "MUSIC", filepath.ToSlash(r), true
				}
			}
			return "", "", false
		}
		return func(string) FolderOf { return folderOf }
	}
	plugin := webserver.Caller{Via: "plugin", PluginID: "checks"}
	cases := []struct {
		name    string
		who     *webserver.Caller
		granted []string
		want    string
	}{
		{"plugin given the library folder", &plugin, []string{lib}, rel},
		{"plugin given a parent folder", &plugin, []string{filepath.Dir(lib)}, filepath.Base(lib) + "/" + rel},
		{"plugin given another folder", &plugin, []string{t.TempDir()}, ""},
		{"plugin given no folder", &plugin, nil, ""},
		{"signed-in person", &webserver.Caller{Via: "session"}, []string{lib}, ""},
		{"API key", &webserver.Caller{Via: "api_key"}, []string{lib}, ""},
		{"no caller", nil, []string{lib}, ""},
	}
	for _, c := range cases {
		ctx := context.Background()
		if c.who != nil {
			ctx = webserver.ContextWith(ctx, *c.who)
		}
		sl := map[int64][]shows.EpisodeSlot{1: {{FileID: &fid}, {}, {FileID: &linkID}, {FileID: &goneID}}}
		AddPluginFiles(ctx, s.Read(), sl, foldersOf(c.granted))
		got := sl[1][0]
		switch {
		case c.want == "" && (got.PluginFile != nil || got.File != nil):
			t.Errorf("%s: got %+v %+v; want nothing", c.name, got.PluginFile, got.File)
		case c.want != "" && (got.PluginFile == nil || got.PluginFile.Path != c.want || got.PluginFile.Folder != "MUSIC"):
			t.Errorf("%s: plugin file %+v; want MUSIC %s", c.name, got.PluginFile, c.want)
		case c.want != "" && (got.File == nil || got.File.Size != 1234 || got.File.RelativePath != "" || got.File.ID != fid):
			t.Errorf("%s: file %+v; want id %d, size 1234, no Library path", c.name, got.File, fid)
		}
		for i := range sl[1] {
			gone := i == 3 || i == 2 && !linked
			if want := gone && c.who == &plugin && c.granted != nil; sl[1][i].PluginFileUnknown != want {
				t.Errorf("%s: slot %d unknown %v, want %v", c.name, i, !want, want)
			}
		}
		if sl[1][1].File != nil || sl[1][1].PluginFile != nil {
			t.Errorf("%s: an empty slot got a file", c.name)
		}
		if linked && sl[1][2].PluginFile != nil {
			t.Errorf("%s: a link out of the folder counted: %+v", c.name, sl[1][2].PluginFile)
		}
		if sl[1][3].PluginFile != nil {
			t.Errorf("%s: a file gone from disk counted", c.name)
		}
	}
	if !linked {
		t.Log("symlinks unavailable here; the link case was skipped")
	}
}
