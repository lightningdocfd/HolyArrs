package importer

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/binary"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func TestOtherPart(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"CD01", "CD02", true},
		{"M.1979.XviD.CD1-GRP", "m.1979.xvid.cd2-grp", true},
		{"M disc 1", "M disc 2", true},
		{"M.dvd.a", "M.dvd.b", true},
		{"M part a", "M part b", true},
		{"M pt1", "M pt3", true},
		{"M CD1 of 2", "M CD2 of 2", true},
		{"M.Part.2.CD1", "M.Part.2.CD2", true},
		{"M CD1 cd1", "M CD2 cd2", true},
		{"M cd1", "M cd1", false},
		{"M cd1", "N cd2", false},
		{"M cd1", "M cd2 extra", false},
		{"M cd1 pt2", "M cd2 pt1", false},
		{"M Part 1 2010", "M Part 2 2011", false},
		{"M.DVD.480p", "M.DVD.720p", false},
		{"M dvd", "M dvd2", false},
		{"M cd0", "M cd1", false},
		{"moviecd1", "moviecd2", true},
		{"M.DVD5", "M.DVD9", false},
		{"M dvd-5", "M dvd-9", false},
		{"M.DVD9.CD1", "M.DVD9.CD2", true},
		{"M dvd1", "M dvd2", true},
		{"M cd - 1", "M cd - 2", true},
		{"M.p1", "M.p2", true},
		{"M part a cd1", "M part a cd2", true},
		{"M 1080p.5", "M 1080p.2", false},
		{"M 1080p DVD 5.1", "M 1080p DVD 2.0", false},
		{"M abcda", "M abcdb", false},
		{"M mp3", "M mp4", false},
		{"M part of", "M part two", false},
		{"M cd99999999999999999999", "M cd2", false},
		{"", "", false},
		{"電影 cd1", "電影 cd2", true},
	} {
		for _, p := range [][2]string{{c.a, c.b}, {c.b, c.a}} {
			if _, ok := readPartName(p[0]).otherPart(readPartName(p[1])); ok != c.want {
				t.Errorf("otherPart(%q, %q) = %v, want %v", p[0], p[1], ok, c.want)
			}
		}
	}
}

func TestFilesOfSplit(t *testing.T) {
	for _, c := range []struct {
		name  string
		files []string // the first is judged
		want  int
	}{
		{"two of a kind", []string{"x/m.cd1.avi", "x/m.cd2.avi", "x/m.nfo", "x/m.sample.cd3.avi"}, 2},
		{"three", []string{"x/m pt1.avi", "x/m pt2.avi", "x/m pt3.avi"}, 3},
		{"a folder each", []string{"x/CD1/a.avi", "x/CD2/b.avi", "x/CD2/sample.avi"}, 2},
		{"two drives of movies", []string{"disk1/a.mkv", "disk1/b.mkv", "disk2/c.mkv", "disk2/d.mkv"}, 0},
		{"on its own", []string{"x/m.cd1.avi"}, 0},
		{"no videos beside it", []string{"x/m.cd1.avi", "x/m.cd2.srt"}, 0},
	} {
		var cands []Candidate
		for _, f := range c.files {
			cands = append(cands, Candidate{Path: filepath.FromSlash(f)})
		}
		if got := filesOfSplit(cands[0].Path, partFiles(cands), 0, 0); got != c.want {
			t.Errorf("%s: %d files, want %d", c.name, got, c.want)
		}
	}
}

// A folder full of split movies is read once for the whole scan.
func TestNoteSplitInAFullFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "disk1")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var files []string
	for i := range ByHandMax {
		p := filepath.Join(dir, "movie "+strconv.Itoa(i/2)+" part "+strconv.Itoa(i%2+1)+".mkv")
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		files = append(files, p)
	}
	start, cache := time.Now(), map[int64]*byHandTitle{}
	for i, p := range files {
		id := int64(i / 2)
		if cache[id] == nil {
			cache[id] = &byHandTitle{near: nearOf(cache)}
			cache[id].t.Kind = "movie"
		}
		f := ByHandFile{Path: p}
		noteSplit(&f, cache[id])
		if !strings.Contains(f.Note, "in 2 files") {
			t.Fatalf("%s: %q", p, f.Note)
		}
	}
	t.Logf("%d files of %d movies in %v", len(files), len(cache), time.Since(start))
	if n := len(nearOf(cache)); n != 1 {
		t.Fatalf("%d folder lists, want one shared", n)
	}
}

// mp4Lasting is a small video file whose header says it plays secs.
func mp4Lasting(secs int) []byte {
	mvhd := make([]byte, 100)
	binary.BigEndian.PutUint32(mvhd[12:16], 1)
	binary.BigEndian.PutUint32(mvhd[16:20], uint32(secs))
	moov := append(audioMP4Box("mvhd", mvhd), bytes.Join([][]byte{audioMP4Track("vide", "hvc1", "und"), audioMP4Track("soun", "mp4a", "en")}, nil)...)
	return append(audioMP4Box("ftyp", []byte("isom\x00\x00\x00\x00isom")), audioMP4Box("moov", moov)...)
}

const cameInTwo = "the movie came in 2 files"

// splitWorld is a movie of minutes (0: not known) whose finished download
// holds files, each lasting the given seconds (0: no length in it).
func splitWorld(t *testing.T, minutes int, names []string, secs []int) world {
	t.Helper()
	w := setup(t)
	js := []string{}
	for i, n := range names {
		p := filepath.Join(w.dl, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		data := mp4Lasting(secs[i])
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		js = append(js, `{"name":"`+n+`","size":`+strconv.Itoa(len(data))+`,"progress":1,"priority":1}`)
	}
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		if minutes > 0 {
			if _, err := tx.Exec("UPDATE items SET runtime = ?", minutes); err != nil {
				return err
			}
		}
		_, err := tx.Exec("UPDATE downloads SET files_seen = ? WHERE id = ?", "["+strings.Join(js, ",")+"]", w.dlID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return w
}

func TestMovieInTwoFilesNeverPassesAsWhole(t *testing.T) {
	const dir = "Dune Part Two (2024)/"
	two := []string{dir + "CD01.mp4", dir + "CD02.mp4"}
	for _, c := range []struct {
		name    string
		minutes int
		checks  string // refuse_tiny_releases
		files   []string
		secs    []int
		want    string // the reason it waits with; "" is imported
	}{
		{"two halves", 98, "true", two, []int{49 * 60, 49 * 60}, cameInTwo},
		{"two halves, checks off", 98, "false", two, []int{49 * 60, 49 * 60}, cameInTwo},
		{"two halves, runtime not known", 0, "true", two, []int{49 * 60, 49 * 60}, cameInTwo},
		{"two halves of a short film", 16, "true", two, []int{8 * 60, 8 * 60}, cameInTwo},
		{"a long first half", 98, "true", two, []int{88 * 60, 10 * 60}, cameInTwo},
		{"a second half nobody can read", 98, "true", two, []int{49 * 60, 0}, cameInTwo},
		{"a long first half beside one nobody can read", 98, "true", two, []int{88 * 60, 0}, cameInTwo},
		{"one folder per disc", 98, "true", []string{"CD1/" + relName + ".mp4", "CD2/" + relName + ".mp4"}, []int{49 * 60, 49 * 60}, cameInTwo},
		{"a folder per disc, other file names, checks off", 98, "false", []string{"CD1/" + relName + "-a.mp4", "CD2/" + relName + "-b.mp4"}, []int{49 * 60, 49 * 60}, cameInTwo},
		{"another movie of the story beside it", 98, "true", []string{"Dune Part Two 2024 pt2.mp4", "Dune Part Two 2024 pt1.mp4"}, []int{98 * 60, 90 * 60}, ""},
		{"an extended cut", 100, "true", two, []int{90 * 60, 40 * 60}, cameInTwo},
		{"a runtime that is wrong", 45, "true", two, []int{48 * 60, 42 * 60}, cameInTwo},
		{"a PAL copy and a trailer disc", 98, "true", []string{"Disc 1/" + relName + ".mp4", "Disc 2/trailer.mp4"}, []int{94 * 60, 5 * 60}, ""},
		{"one short file", 98, "true", two[:1], []int{49 * 60}, "it plays 49 min but the title runs 98 min"},
		{"the whole movie and a bonus disc", 98, "true", two, []int{98 * 60, 40 * 60}, ""},
		{"the whole movie on its own", 98, "true", two[:1], []int{98 * 60}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := splitWorld(t, c.minutes, c.files, c.secs)
			setFake(t, w.s, "refuse_tiny_releases", c.checks)
			cleared := false
			im := &Importer{Store: w.s, OnImported: func(context.Context, int64) { cleared = true }}
			imp, err := im.Import(context.Background(), w.dlID, false, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			slot, entries := slotOf(t, w), []os.DirEntry(nil)
			entries, _ = os.ReadDir(w.lib)
			if c.want == "" {
				if slot.State != mediafiles.SlotInLibrary || len(entries) == 0 {
					t.Fatalf("not imported: slot %+v, plan %+v", slot, imp.Plan)
				}
				return
			}
			if slot.State != mediafiles.SlotNeedsADecision || slot.LastReason == nil || !strings.Contains(*slot.LastReason, c.want) {
				t.Errorf("slot is %s, plan %+v, want it to wait with %q", slot.State, imp.Plan, c.want)
			}
			if slot.FileID != nil || len(entries) != 0 || cleared {
				t.Errorf("half a movie went in: file %v, Library %v, the download may be cleared: %v", slot.FileID, entries, cleared)
			}
			for _, n := range c.files {
				if _, err := os.Stat(filepath.Join(w.dl, filepath.FromSlash(n))); err != nil {
					t.Error(err)
				}
			}
		})
	}
}

func TestHalfAMovieNeverReplacesTheWholeOne(t *testing.T) {
	const base = "Dune.Part.Two.2024.1080p.WEB.H264-HOLYARRS"
	w, _, oldID := upgradeWorld(t, base, base, "Dune.Part.Two.2024.720p.WEB.H264-HOLYARRS")
	js := []string{}
	for _, n := range []string{base + ".cd1.mp4", base + ".cd2.mp4"} {
		data := mp4Lasting(49 * 60)
		if err := os.WriteFile(filepath.Join(w.dl, n), data, 0o600); err != nil {
			t.Fatal(err)
		}
		js = append(js, `{"name":"`+n+`","size":`+strconv.Itoa(len(data))+`,"progress":1,"priority":1}`)
	}
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE downloads SET files_seen = ? WHERE id = ?", "["+strings.Join(js, ",")+"]", w.dlID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	slot := slotOf(t, w)
	if slot.FileID == nil || *slot.FileID != oldID || slot.LastReason == nil || !strings.Contains(*slot.LastReason, cameInTwo) {
		t.Fatalf("the whole copy was replaced by half a movie: %+v", slot)
	}
}

func TestMovieInTwoRarSetsIsHeld(t *testing.T) {
	one, two := mp4Lasting(49*60), mp4Lasting(49*60)
	w := packedWorld(t, map[string][]byte{
		relName + "/CD1/dune-a.rar": rar4(relName+".cd1.mp4", one, len(one), false, false, false, false),
		relName + "/CD2/dune-b.rar": rar4(relName+".cd2.mp4", two, len(two), false, false, false, false),
	})
	if _, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	slot := slotOf(t, w)
	if slot.FileID != nil || slot.LastReason == nil || !strings.Contains(*slot.LastReason, cameInTwo) {
		why := ""
		if slot.LastReason != nil {
			why = *slot.LastReason
		}
		t.Fatalf("slot is %s: %q", slot.State, why)
	}
}

func TestWatchPassLeavesASplitMovie(t *testing.T) {
	for _, c := range []struct {
		name  string
		files []string
		secs  int
		taken bool
	}{
		{"files side by side", []string{relName + ".cd1.mp4", relName + ".cd2.mp4"}, 49 * 60, false},
		{"a folder per disc", []string{relName + "/CD1/" + relName + ".mp4", relName + "/CD2/" + relName + ".mp4"}, 49 * 60, false},
		{"a folder per disc, other file names", []string{relName + "/CD1/" + relName + "-a.mp4", relName + "/CD2/" + relName + "-b.mp4"}, 49 * 60, false},
		{"the first half on its own", []string{relName + ".cd1.mp4"}, 49 * 60, false},
		{"the whole movie", []string{relName + ".mp4"}, 98 * 60, true},
		{"the whole movie, marked as a disc", []string{relName + ".cd1.mp4"}, 98 * 60, true},
		{"a whole movie beside another part", []string{relName + ".pt2.mp4", relName + ".pt1.mp4"}, 98 * 60, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := splitWorld(t, 98, nil, nil)
			ctx := context.Background()
			if err := w.s.Write(ctx, func(tx *sql.Tx) error {
				_, err := tx.Exec("UPDATE slots SET state = 'wanted' WHERE id = ?", w.slotID)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			drop := t.TempDir()
			old := time.Now().Add(-time.Hour)
			for _, n := range c.files {
				p := filepath.Join(drop, filepath.FromSlash(n))
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, mp4Lasting(c.secs), 0o600); err != nil {
					t.Fatal(err)
				}
				_ = os.Chtimes(p, old, old)
			}
			if _, err := SaveWatchFolders(ctx, w.s, []string{drop}, domain.System); err != nil {
				t.Fatal(err)
			}
			im := &Importer{Store: w.s}
			for range 2 { // the second pass has marked the first one's files
				if err := im.WatchPass(ctx); err != nil {
					t.Fatal(err)
				}
			}
			if !c.taken {
				scan, err := im.ScanByHand(ctx, drop)
				if err != nil || len(scan.Files) != len(c.files) {
					t.Fatalf("scan %+v %v", scan, err)
				}
				for _, f := range scan.Files {
					if f.Note == "" {
						t.Errorf("%s starts ticked in Import files by hand", f.Name)
					}
				}
			}
			if got := slotOf(t, w).FileID != nil; got != c.taken {
				t.Fatalf("taken %v, want %v", got, c.taken)
			}
		})
	}
}

func TestNamePart(t *testing.T) {
	for _, c := range []struct {
		name, base string
		n          int
	}{
		{"The Hunger Games: Mockingjay - Part 1", "hunger games mockingjay", 1},
		{"Dune: Part Two", "dune", 2},
		{"The Godfather Part II", "godfather", 2},
		{"Der Film - Teil 2", "der film", 2},
		{"Heat", "heat", 0},
		{"The Part Played", "part played", 0},
		{"History of the World Part", "history of the world part", 0},
		{"Part 2010", "part 2010", 0},
	} {
		if base, n := NamePart(c.name); base != c.base || n != c.n {
			t.Errorf("NamePart(%q) = %q %d, want %q %d", c.name, base, n, c.base, c.n)
		}
	}
}

// Only a video that NamedAsPart lets through can be found to be a part.
func TestNamedAsPart(t *testing.T) {
	for video, want := range map[string]bool{
		"/m/Heat (1995)/Heat.cd1.avi": true, "/m/Heat (1995)/CD2/heat.avi": true, "/m/Heat pt 1.mkv": true, "/m/Heat part b.mkv": true, "/m/Heat p2.mkv": true,
		"/m/Heat (1995)/Heat.1080p.mkv": false, "/m/Heat (1995).mkv": false, "/m/Party (1996)/Party.mkv": false, "/cd1/Heat (1995)/Heat.mkv": false,
	} {
		if got := NamedAsPart(video); got != want {
			t.Errorf("NamedAsPart(%q) = %v, want %v", video, got, want)
		}
	}
}
