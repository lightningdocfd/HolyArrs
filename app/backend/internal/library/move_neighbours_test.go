package library

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// plainSubs takes base.<anything>.srt for a subtitle, enough for these tests.
type plainSubs struct{}

func (plainSubs) IsBeside(base, name string) bool {
	return strings.HasPrefix(name, base+".") && strings.HasSuffix(name, ".srt")
}
func (plainSubs) TextSub([]byte) bool                 { return true }
func (plainSubs) OldAppLanguage(string, int64) string { return "" }

// sharedWorld is a folder "Alien Collection" with three movies in it, and an
// empty Library folder to move them to.
type sharedWorld struct {
	t        *testing.T
	s        *database.Store
	from, to mediafiles.LibraryFolder
	ids      map[string]int64 // by the name of the video
	jobs     int
}

const coll = "Alien Collection"

func newShared(t *testing.T, flagged bool) *sharedWorld {
	t.Helper()
	old := subtitleNames()
	UseSubtitleNames(plainSubs{})
	t.Cleanup(func() { UseSubtitleNames(old) })
	s := open(t)
	w := &sharedWorld{t: t, s: s, from: addFolder(t, s), ids: map[string]int64{}}
	for i, name := range []string{"Alien", "Aliens", "Alien.3"} {
		m := metadata.Movie{Name: name, Year: 1979 + i, IDs: map[string]string{"tmdb": string(rune('1' + i))}}
		id, err := AddMovie(context.Background(), s, m, AddOptions{}, nil, now, domain.System)
		if err != nil {
			t.Fatal(err)
		}
		w.ids[name] = id
		w.write("UPDATE versions SET folder_name = ?, shared_folder = ? WHERE title_id = ?", coll, flagged, id)
		w.file(id, coll+"/"+name+".mkv", "adopted")
		for _, end := range []string{".en.srt", ".nfo", "-poster.jpg", "-trailer.mkv", ".trickplay/320/0.jpg"} {
			writeFile(t, w.at(w.from, coll+"/"+name+end), name+end)
		}
	}
	writeFile(t, w.at(w.from, coll+"/poster.jpg"), "collection")
	writeFile(t, w.at(w.from, coll+"/Extras/making of.mkv"), "extra")
	writeFile(t, w.at(w.from, coll+"/notes.txt"), "notes")
	to, err := AddFolder(context.Background(), s, FolderInput{Path: t.TempDir(), Kind: "movie"}, nil, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	w.to = to
	return w
}

func (w *sharedWorld) write(q string, args ...any) {
	w.t.Helper()
	(&moveWorld{t: w.t, s: w.s}).write(q, args...)
}

func (w *sharedWorld) at(lf mediafiles.LibraryFolder, rel string) string {
	return filepath.Join(lf.Path, filepath.FromSlash(rel))
}

func (w *sharedWorld) file(id int64, rel, origin string) int64 {
	w.t.Helper()
	f := putFile(w.t, w.s, w.from, id, rel, "x", origin)
	w.write("UPDATE files SET size = ? WHERE id = ?", len("video:"+rel), f.ID)
	if origin == "found" {
		w.write("UPDATE files SET slot_ids = '[]' WHERE id = ?", f.ID)
	}
	return f.ID
}

func (w *sharedWorld) move(name string) domain.Job {
	w.t.Helper()
	svc, q, _ := runQueue(w.t, w.s, nil)
	defer q.Stop()
	if _, err := svc.Move(context.Background(), w.ids[name], w.to.ID, true, domain.System); err != nil {
		w.t.Fatal(err)
	}
	w.jobs++
	j := waitJobs(w.t, w.s, w.jobs)[w.jobs-1]
	if j.State != "done" {
		w.t.Fatalf("moving %s: %+v", name, j)
	}
	return j
}

// only checks that each path is in the Library folder in and not in the other.
func (w *sharedWorld) only(in mediafiles.LibraryFolder, rels ...string) {
	w.t.Helper()
	other := w.to
	if in.ID == w.to.ID {
		other = w.from
	}
	for _, rel := range rels {
		if _, err := os.Stat(w.at(in, coll+"/"+rel)); err != nil {
			w.t.Errorf("%s is not where it belongs", rel)
		}
		if _, err := os.Stat(w.at(other, coll+"/"+rel)); err == nil {
			w.t.Errorf("%s is in the other folder", rel)
		}
	}
}

func of(name string) []string {
	return []string{name + ".mkv", name + ".en.srt", name + ".nfo", name + "-poster.jpg", name + "-trailer.mkv", name + ".trickplay/320/0.jpg"}
}

// Of movies that share a folder only the one that is moved goes, with
// what is named after it. The next ones can follow it into the same folder, and
// the last takes the rest along. Also when the Library was never told that the
// folder is shared.
func TestMoveLeavesTheOtherMoviesInASharedFolder(t *testing.T) {
	for _, flagged := range []bool{true, false} {
		t.Run(map[bool]string{true: "flagged", false: "not flagged"}[flagged], func(t *testing.T) {
			w := newShared(t, flagged)
			rest := []string{"poster.jpg", "Extras/making of.mkv", "notes.txt"}

			w.move("Alien")
			w.only(w.to, of("Alien")...)
			w.only(w.from, append(append(of("Aliens"), of("Alien.3")...), rest...)...)

			if !w.shared("Alien") || w.shared("Aliens") != flagged || w.shared("Alien.3") != flagged {
				t.Error("only the movie that left gets the mark")
			}

			w.move("Aliens")
			w.only(w.to, append(of("Alien"), of("Aliens")...)...)
			w.only(w.from, append(of("Alien.3"), rest...)...)

			w.move("Alien.3")
			w.only(w.to, append(append(append(of("Alien"), of("Aliens")...), of("Alien.3")...), rest...)...)
			if _, err := os.Stat(w.at(w.from, coll)); !os.IsNotExist(err) {
				t.Error("the emptied folder is still there")
			}
			if !w.shared("Alien") || !w.shared("Aliens") || !w.shared("Alien.3") {
				t.Error("they share the new folder")
			}
		})
	}
}

// A scan can have noted the other movie's video on this title before that
// movie was added. The note is no reason to take the file.
func TestMoveLeavesAFileThatOnlyANoteSaysIsIts(t *testing.T) {
	w := newShared(t, false)
	note := w.file(w.ids["Alien"], coll+"/Aliens.mkv", "found")
	w.move("Alien")
	w.only(w.to, of("Alien")...)
	w.only(w.from, of("Aliens")...)
	var n int
	if err := w.s.Read().QueryRow("SELECT count(*) FROM files WHERE id = ?", note).Scan(&n); err != nil || n != 0 {
		t.Errorf("the note still says the file moved: %d %v", n, err)
	}
}

// One file that two titles have cannot move with one of them.
func TestMoveRefusesAFileOfTwoTitles(t *testing.T) {
	w := newShared(t, true)
	w.file(w.ids["Alien"], coll+"/Aliens.mkv", "adopted")
	svc := &Service{Store: w.s}
	_, err := svc.Move(context.Background(), w.ids["Alien"], w.to.ID, true, domain.System)
	if err == nil || !strings.Contains(err.Error(), "another title") {
		t.Fatalf("err %v", err)
	}
	w.only(w.from, append(of("Alien"), of("Aliens")...)...)
}

// A movie that 1.4.15 took along lies in the new folder while the Library looks
// for it in the old one. Moving it too makes it right again.
func TestMoveMendsAMovieThatWasTakenAlong(t *testing.T) {
	for i, state := range []string{"present", "missing", "present", "missing"} {
		w := newShared(t, i < 2)
		// A scan had noted it on the movie that took it along.
		note := w.file(w.ids["Alien"], coll+"/Aliens.mkv", "found")
		w.write("UPDATE versions SET library_folder_id = ? WHERE title_id = ?", w.to.ID, w.ids["Alien"])
		if err := os.Rename(w.at(w.from, coll), w.at(w.to, coll)); err != nil {
			t.Fatal(err)
		}
		writeFile(t, w.at(w.from, "other/x.txt"), "the drive is there")
		w.write("UPDATE files SET state = ? WHERE version_id IN (SELECT id FROM versions WHERE title_id = ?)", state, w.ids["Aliens"])
		w.move("Aliens")
		w.only(w.to, append(of("Alien"), of("Aliens")...)...)
		var lf int64
		if err := w.s.Read().QueryRow("SELECT library_folder_id FROM versions WHERE title_id = ?", w.ids["Aliens"]).Scan(&lf); err != nil || lf != w.to.ID {
			t.Errorf("%s: the Library has it in %d (%v), want %d", state, lf, err, w.to.ID)
		}
		var notes, unmarked int
		_ = w.s.Read().QueryRow("SELECT count(*) FROM files WHERE id = ?", note).Scan(&notes)
		_ = w.s.Read().QueryRow("SELECT count(*) FROM versions WHERE library_folder_id = ? AND shared_folder = 0", w.to.ID).Scan(&unmarked)
		if state == "present" && notes != 0 || unmarked != 0 {
			t.Errorf("%s: %d notes on the file, %d movies whose folder is not marked as shared", state, notes, unmarked)
		}
	}
}

// The 4K copy of a movie in the same folder stays with what is named after it.
func TestMoveLeavesTheOtherCopyInTheFolder(t *testing.T) {
	w := newShared(t, true)
	// Aliens becomes a second Version of Alien.
	w.write("UPDATE versions SET title_id = ?, is_main = 0, label = '4K' WHERE title_id = ?", w.ids["Alien"], w.ids["Aliens"])
	w.write("UPDATE titles SET state = 'removed' WHERE id = ?", w.ids["Alien.3"])
	w.move("Alien")
	w.only(w.to, of("Alien")...)
	w.only(w.from, of("Aliens")...)
	if w.shared("Alien") {
		t.Error("it is alone in its folder, but a scan would leave that out")
	}
}

// A folder of its own that holds another title's folder: all of it goes but
// that folder.
func TestMoveLeavesAnotherTitlesFolderInside(t *testing.T) {
	for _, kind := range []string{"show", "artist"} {
		w := newMoveWorld(t, kind, duneDir+"/Season 01/e1.mkv")
		m := metadata.Movie{Name: "Bluey", Year: 2018, IDs: map[string]string{"tmdb": "77"}}
		other, err := AddMovie(context.Background(), w.s, m, AddOptions{LibraryFolderID: movieFolderFor(t, w)}, nil, now, domain.System)
		if err != nil {
			t.Fatal(err)
		}
		w.write("UPDATE titles SET kind = ? WHERE id = ?", kind, other)
		w.write("UPDATE versions SET folder_name = ?, library_folder_id = ? WHERE title_id = ?", duneDir+"/Bluey", w.from.ID, other)
		putFile(t, w.s, w.from, other, duneDir+"/Bluey/Season 01/b1.mkv", "x", "adopted")
		writeFile(t, w.at(w.from, duneDir+"/Bluey/poster.jpg"), "bluey")
		if j := w.move(1); j.State != "done" {
			t.Fatalf("move %+v", j)
		}
		for rel, in := range map[string]mediafiles.LibraryFolder{"Season 01/e1.mkv": w.to, "poster.jpg": w.to, "Bluey/Season 01/b1.mkv": w.from, "Bluey/poster.jpg": w.from} {
			if _, err := os.Stat(w.at(in, duneDir+"/"+rel)); err != nil {
				t.Errorf("%s: %s is not where it belongs", kind, rel)
			}
		}
	}
}

// shared reads the mark on the main Version of a movie.
func (w *sharedWorld) shared(name string) (is bool) {
	w.t.Helper()
	if err := w.s.Read().QueryRow("SELECT shared_folder FROM versions WHERE title_id = ? AND is_main = 1", w.ids[name]).Scan(&is); err != nil {
		w.t.Fatal(err)
	}
	return is
}

func movieFolderFor(t *testing.T, w *moveWorld) int64 {
	t.Helper()
	lf, err := AddFolder(context.Background(), w.s, FolderInput{Path: t.TempDir(), Kind: "movie", Label: "Other"}, nil, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	return lf.ID
}

// A move that an older version was clearing up when it was cut off leaves the
// others alone as well: its notes know nothing of them.
func TestMoveCutOffWhileClearingLeavesTheOthers(t *testing.T) {
	w := newShared(t, true)
	s := &Service{Store: w.s}
	p := MovePlan{VersionID: w.version("Alien"), FromDir: w.at(w.from, coll), ToDir: w.at(w.to, coll), ToFolderName: coll, fromRoot: w.from.Path, toRoot: w.to.Path,
		Steps: []MoveStep{{From: w.at(w.from, coll+"/Alien.mkv"), To: w.at(w.to, coll+"/Alien.mkv")}}}
	w.write("UPDATE versions SET library_folder_id = ? WHERE id = ?", w.to.ID, p.VersionID)
	if _, left := s.clearOld(context.Background(), p, nil, true, func() error { return nil }); len(left) > 0 {
		t.Errorf("left %v", left)
	}
	w.only(w.to, of("Alien")...)
	w.only(w.from, append(of("Aliens"), "poster.jpg")...)
}

// The same when the mark of a shared folder was already taken off: the notes
// still say it, so videos the Library does not know stay.
func TestMoveCutOffAfterTheMarkIsGoneLeavesUnknownVideos(t *testing.T) {
	w := newShared(t, false)
	w.write("UPDATE titles SET state = 'removed' WHERE id IN (?, ?)", w.ids["Aliens"], w.ids["Alien.3"])
	p := MovePlan{VersionID: w.version("Alien"), FromDir: w.at(w.from, coll), ToDir: w.at(w.to, coll), ToFolderName: coll,
		Steps: []MoveStep{{From: w.at(w.from, coll+"/Alien.mkv"), To: w.at(w.to, coll+"/Alien.mkv")}}}
	n := readNotes(moveNotes{Plan: p, FromRoot: w.from.Path, ToRoot: w.to.Path, Shared: true}.result())
	w.write("UPDATE versions SET library_folder_id = ? WHERE id = ?", w.to.ID, p.VersionID)
	(&Service{Store: w.s}).clearOld(context.Background(), n.Plan, nil, true, func() error { return nil })
	w.only(w.to, of("Alien")...)
	w.only(w.from, append(of("Aliens"), "poster.jpg")...)
}

func (w *sharedWorld) version(name string) (id int64) {
	w.t.Helper()
	if err := w.s.Read().QueryRow("SELECT id FROM versions WHERE title_id = ?", w.ids[name]).Scan(&id); err != nil {
		w.t.Fatal(err)
	}
	return id
}

// An unknown movie in a folder that was marked shared stays, a folder of an
// unrelated movie in the new Library folder is still refused, and so is a name
// that another movie has there.
func TestMoveSharedFolderEdges(t *testing.T) {
	w := newShared(t, true)
	w.write("UPDATE titles SET state = 'removed' WHERE id IN (?, ?)", w.ids["Aliens"], w.ids["Alien.3"])
	w.move("Alien")
	w.only(w.to, of("Alien")...)
	w.only(w.from, append(of("Aliens"), "poster.jpg")...)

	w = newShared(t, true)
	w.write("UPDATE versions SET library_folder_id = ?, shared_folder = 0 WHERE title_id = ?", w.to.ID, w.ids["Aliens"])
	ps, err := PlanMove(context.Background(), w.s.Read(), w.s.Read(), w.ids["Alien"], w.to.ID)
	if err != nil || len(ps) != 1 || ps[0].Blocked != ErrVersionFolder.Error() {
		t.Errorf("into another movie's own folder: %+v %v", ps, err)
	}

	w = newShared(t, true)
	w.write("UPDATE versions SET library_folder_id = ? WHERE title_id = ?", w.to.ID, w.ids["Aliens"])
	w.write("UPDATE files SET relative_path = ? WHERE version_id = ?", coll+"/Alien.mkv", w.version("Aliens"))
	ps, err = PlanMove(context.Background(), w.s.Read(), w.s.Read(), w.ids["Alien"], w.to.ID)
	if err != nil || len(ps) != 1 || ps[0].Blocked == "" {
		t.Errorf("onto another movie's file: %+v %v", ps, err)
	}
}

// What a scan only noted on a movie is not its file: in a folder with others a
// trailer named after its video goes, whoever has the note, and the rest stays.
func TestMoveGoesByNamesNotByAScansNotes(t *testing.T) {
	w := newShared(t, false)
	for _, rel := range []string{"Aliens-trailer.mkv", "Alien-trailer.mkv", "Extras/making of.mkv", "Alien Resurrection.mkv"} {
		w.file(w.ids["Alien"], coll+"/"+rel, "found")
	}
	w.move("Alien")
	w.only(w.to, of("Alien")...)
	w.only(w.from, append(of("Aliens"), "Extras/making of.mkv", "Alien Resurrection.mkv", "poster.jpg")...)
	w.file(w.ids["Alien.3"], coll+"/Aliens-trailer.mkv", "found")
	w.move("Aliens")
	w.only(w.to, of("Aliens")...)
	w.only(w.from, append(of("Alien.3"), "Extras/making of.mkv", "Alien Resurrection.mkv")...)
}

// A note of an outer show on a file in this one's folder does not make the
// folder a shared one.
func TestMoveTakesAllWhenAnOuterTitleOnlyNotedAFile(t *testing.T) {
	w := newMoveWorld(t, "show", duneDir+"/Season 01/e1.mkv")
	other, err := AddMovie(context.Background(), w.s, metadata.Movie{Name: "Outer", Year: 2018, IDs: map[string]string{"tmdb": "77"}},
		AddOptions{LibraryFolderID: movieFolderFor(t, w)}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	w.write("UPDATE titles SET kind = 'show' WHERE id = ?", other)
	w.write("UPDATE versions SET folder_name = 'Shows', library_folder_id = ? WHERE title_id = ?", w.from.ID, other)
	f := putFile(t, w.s, w.from, other, duneDir+"/Extras/talk.mkv", "x", "found")
	w.write("UPDATE files SET slot_ids = '[]' WHERE id = ?", f.ID)
	if j := w.move(1); j.State != "done" {
		t.Fatalf("move %+v", j)
	}
	w.whole(w.to, w.from)
}

// Both parts of a movie split over two files go, although a folder marked as
// shared is never scanned and the Library knows only the first.
func TestMoveTakesBothPartsOfASplitMovie(t *testing.T) {
	for _, cd := range []string{"cd", "pt"} {
		w := newShared(t, true)
		one, two := "Alien "+cd+"1.mkv", "Alien "+cd+"2"
		if err := os.Rename(w.at(w.from, coll+"/Alien.mkv"), w.at(w.from, coll+"/"+one)); err != nil {
			t.Fatal(err)
		}
		w.write("UPDATE files SET relative_path = ? WHERE version_id = ?", coll+"/"+one, w.version("Alien"))
		for _, rel := range []string{two + ".mkv", two + ".en.srt", "Alien 4 " + one[6:]} {
			writeFile(t, w.at(w.from, coll+"/"+rel), rel)
		}
		w.move("Alien")
		w.only(w.to, one, two+".mkv", two+".en.srt", "Alien.nfo", "Alien-poster.jpg")
		w.only(w.from, append(of("Aliens"), "Alien 4 "+one[6:], "poster.jpg")...)
	}
}

// Two movies can be called pt1 and pt2: what is named after the other stays.
func TestMoveLeavesAnotherMovieNamedLikeAPart(t *testing.T) {
	w := newShared(t, true)
	for name, file := range map[string]string{"Alien": "Alien pt1.mkv", "Aliens": "Alien pt2.mkv"} {
		if err := os.Rename(w.at(w.from, coll+"/"+name+".mkv"), w.at(w.from, coll+"/"+file)); err != nil {
			t.Fatal(err)
		}
		w.write("UPDATE files SET relative_path = ? WHERE version_id = ?", coll+"/"+file, w.version(name))
	}
	writeFile(t, w.at(w.from, coll+"/Alien pt2.en.srt"), "subtitle")
	w.move("Alien")
	w.only(w.from, "Alien pt2.mkv", "Alien pt2.en.srt")
}
