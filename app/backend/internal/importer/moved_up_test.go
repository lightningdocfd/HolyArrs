package importer

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer/tags"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// planned is what a plan does with each file: the Slot it goes on, 0 for none.
func planned(files []string, at AlbumTarget) string {
	cands := make([]Candidate, len(files))
	for i, f := range files {
		cands[i] = Candidate{Path: "/d/" + f, Size: int64(1000 - i)}
	}
	out := []string{}
	for _, s := range PlanTracks(cands, at) {
		var slot int64
		if s.Method == "hardlink" {
			slot = s.TargetSlotIDs[0]
		}
		out = append(out, fmt.Sprint(slot))
	}
	return strings.Join(out, " ")
}

// albumOf numbers names from 1 on each disc; the Slot is disc*100 + number.
func albumOf(discs ...[]string) AlbumTarget {
	at := AlbumTarget{LibraryPath: "/lib", ArtistFolder: "A", Album: "B", Artist: "Lab Band"}
	for d, names := range discs {
		for i, n := range names {
			at.Tracks = append(at.Tracks, Track{ItemID: int64(len(at.Tracks) + 1), Disc: d + 1, Number: i + 1, Name: n, SlotID: int64(100*(d+1) + i + 1), Wanted: true})
		}
	}
	return at
}

var fourSongs = []string{"Dawn", "Glass River", "Night Train", "Harbour"}

func TestPlanTracksNumbersMovedUp(t *testing.T) {
	four, second := fourSongs, []string{"Coda", "Encore", "Farewell"}
	for _, c := range []struct {
		name  string
		discs [][]string
		files []string
		want  string
	}{
		// Proven: the song in between takes no track, the later files go by title.
		{"bonus in the middle", [][]string{four}, []string{"01 - Dawn.mp3", "02 - Glass River.mp3", "03 - Hidden Tune.mp3", "04 - Night Train.mp3", "05 - Harbour.mp3"}, "101 102 0 103 104"},
		{"bonus before the last", [][]string{four}, []string{"03 - Night Train.mp3", "04 - Hidden Tune.mp3", "05 - Harbour.mp3"}, "103 0 104"},
		{"intro in front", [][]string{four}, []string{"01 - Intro.mp3", "02 - Dawn.mp3", "03 - Glass River.mp3", "04 - Night Train.mp3", "05 - Harbour.mp3"}, "0 101 102 103 104"},
		{"two in a row", [][]string{four}, []string{"01 - Dawn.mp3", "02 - Hidden Tune.mp3", "03 - Skit.mp3", "04 - Glass River.mp3", "05 - Night Train.mp3", "06 - Harbour.mp3"}, "101 0 0 102 103 104"},
		{"two apart", [][]string{four}, []string{"01 - Skit.mp3", "02 - Dawn.mp3", "03 - Glass River.mp3", "04 - Hidden Tune.mp3", "05 - Night Train.mp3", "06 - Harbour.mp3"}, "0 101 102 0 103 104"},
		{"artist and album in the name", [][]string{four}, []string{"Lab Band - B - 03 - Hidden Tune.mp3", "Lab Band - B - 04 - Night Train.mp3"}, "0 103"},
		{"artist behind the number", [][]string{four}, []string{"03 - Lab Band - Hidden Tune.mp3", "04 - Lab Band - Night Train.mp3"}, "0 103"},
		{"artist at the end", [][]string{four}, []string{"03 - Hidden Tune - Lab Band.mp3", "04 - Night Train - Lab Band.mp3"}, "0 103"},
		{"scene names", [][]string{four}, []string{"03-lab_band-hidden_tune.mp3", "04-lab_band-night_train.mp3"}, "0 103"},
		{"feat. and remaster tails", [][]string{four}, []string{"03 Hidden Tune.mp3", "04 Night Train (feat. Guest) (2011 Remaster).mp3"}, "0 103"},
		{"non-Latin titles", [][]string{{"Рассвет", "Река", "Поезд"}}, []string{"02 - Песня.mp3", "03 - Река.mp3"}, "0 102"},
		{"disc folder", [][]string{four, second}, []string{"CD1/02 - Glass River.mp3", "CD2/02 - Hidden Tune.mp3", "CD2/03 - Encore.mp3"}, "102 0 202"},
		{"disc in the number", [][]string{four, second}, []string{"2-02 Hidden Tune.mp3", "2-03 Encore.mp3"}, "0 202"},
		{"two copies of the moved file", [][]string{four}, []string{"03 - Hidden Tune.flac", "04 - Night Train.flac", "04 - Night Train.mp3"}, "0 103 0"},

		// Another recording of the song, or a track spelled in another way, is
		// no proof: the number decides.
		{"radio edit behind a misspelled track", [][]string{four}, []string{"04 - Harbor.mp3", "05 - Harbour (Radio Edit).mp3"}, "104 0"},
		{"single version", [][]string{four}, []string{"04 - Harbor.mp3", "05 - Harbour (Single Version).mp3"}, "104 0"},
		{"mono", [][]string{four}, []string{"04 - Harbor.mp3", "05 - Harbour (Mono).mp3"}, "104 0"},
		{"stereo remaster", [][]string{four}, []string{"04 - Harbor.mp3", "05 - Harbour (2011 Stereo Remaster).mp3"}, "104 0"},
		{"clean", [][]string{four}, []string{"04 - Harbor.mp3", "05 - Harbour [Clean].mp3"}, "104 0"},
		{"edit behind a dash", [][]string{four}, []string{"04 - Harbor.mp3", "05 - Harbour - Radio Edit.mp3"}, "104 0"},
		{"radio edit behind another song", [][]string{four}, []string{"03 - Hidden Tune.mp3", "04 - Night Train (Radio Edit).mp3"}, "103 0"},
		{"radio edit with a guest", [][]string{four}, []string{"03 - Hidden Tune.mp3", "04 - Night Train feat. Guest - Radio Edit.mp3"}, "103 0"},
		{"radio edit in front of the guest", [][]string{four}, []string{"03 - Hidden Tune.mp3", "04 - Night Train (Radio Edit) (feat. Guest).mp3"}, "103 0"},
		{"misspelled last track", [][]string{four}, []string{"04 - Harbor.mp3", "05 - Harbour.mp3"}, "104 0"},
		{"misspelled track inside", [][]string{four}, []string{"03 - Nite Trane.mp3", "04 - Night Train.mp3"}, "103 0"},
		{"misspelled with the artist and a tail", [][]string{four}, []string{"04 - Lab Band - Harbor (Live in Town).mp3", "05 - Harbour.mp3"}, "104 0"},
		{"'n' for and", [][]string{{"Dawn", "Rock and Roll"}}, []string{"01 - Dawn.mp3", "02 - Rock 'n' Roll.mp3", "03 - Rock and Roll.mp3"}, "101 102 0"},
		{"Pt. for Part", [][]string{{"Dawn", "Part 2"}}, []string{"01 - Dawn.mp3", "02 - Pt. 2.mp3", "03 - Part 2.mp3"}, "101 102 0"},
		{"a misspelled track is no extra song", [][]string{four}, []string{"01 - Down.mp3", "02 - Opening.mp3", "04 - Glass River.mp3"}, "101 102 0"},
		{"misspelled track behind another song", [][]string{four}, []string{"01 - Skit.mp3", "03 - Nite Trane.mp3", "04 - Night Train.mp3"}, "101 103 0"},
		{"a generic title is no extra song", [][]string{four}, []string{"04 - Hidden Tune.mp3", "05 - Track 05.mp3", "06 - Harbour.mp3"}, "104 0 0"},
		{"edit that is a track of its own", [][]string{{"Dawn", "Harbour (Radio Edit)", "Noon"}}, []string{"01 - Dawn.mp3", "02 - Hidden Tune.mp3", "03 - Harbour (Radio Edit).mp3", "04 - Noon.mp3"}, "101 0 102 103"},

		// A title that is exactly a track's wins from the number; where the
		// titles are not the album's, or say too little, the number decides.
		{"nothing in the track's place", [][]string{four}, []string{"01 - Skit.mp3", "04 - Night Train.mp3"}, "101 103"},
		{"only the artist in the track's place", [][]string{four}, []string{"01 - Skit.mp3", "03 - Lab Band.mp3", "04 - Night Train.mp3"}, "101 103 0"},
		{"only the artist in front", [][]string{four}, []string{"01 - Lab Band.mp3", "02 - Dawn.mp3", "03 - Glass River.mp3"}, "101 0 102"},
		{"a generic title in front", [][]string{four}, []string{"01 - Track 01.mp3", "02 - Dawn.mp3", "03 - Glass River.mp3"}, "101 0 102"},
		{"perhaps the cut title of its own number", [][]string{{"Harbour", "Dawn", "Dawn, Part 2"}}, []string{"01 - Skit.mp3", "02 - Opening.mp3", "03 - Dawn.mp3"}, "101 102 0"},
		{"no contradiction", [][]string{four}, []string{"01 - Dawn.mp3", "02 - Glass River.mp3", "03 - Night Train.mp3", "04 - Harbour.mp3"}, "101 102 103 104"},
		{"translated titles", [][]string{four}, []string{"01 - Morgenrot.mp3", "02 - Glasfluss.mp3", "03 - Nachtzug.mp3", "04 - Hafen.mp3"}, "101 102 103 104"},
		{"translated, the original as a bonus", [][]string{four}, []string{"01 - Morgenrot.mp3", "02 - Glasfluss.mp3", "03 - Nachtzug.mp3", "04 - Hafen.mp3", "05 - Night Train.mp3"}, "101 102 103 104 0"},
		{"one translated, the original far behind", [][]string{four}, []string{"01 - Dawn.mp3", "02 - Glass River.mp3", "03 - Nachtzug.mp3", "04 - Harbour.mp3", "09 - Night Train.mp3"}, "101 102 103 104 0"},
		{"a number too low beside an unknown song", [][]string{four}, []string{"02 - Night Train.mp3", "03 - Nachtzug.mp3"}, "0 103"},
		{"one translated, the original as a bonus", [][]string{four}, []string{"01 - Dawn.mp3", "02 - Glass River.mp3", "03 - Nachtzug.mp3", "04 - Harbour.mp3", "05 - Night Train.mp3"}, "101 102 103 104 0"},
		{"two numbers with the title", [][]string{four}, []string{"03 - Hidden Tune.mp3", "04 - Night Train.mp3", "06 - Night Train.mp3"}, "103 0 0"},
		{"two albums in one folder", [][]string{four}, []string{"03 - Hidden Tune.mp3", "03 - Skit.mp3", "04 - Night Train.mp3"}, "103 0 0"},
		{"another artist in the name", [][]string{four}, []string{"03 - Guest - Hidden Tune.mp3", "04 - Guest - Night Train.mp3"}, "103 0"},
		{"another order, no other song", [][]string{four}, []string{"01 - Glass River.mp3", "02 - Dawn.mp3"}, "102 101"},
		{"numbers one too high, no other song", [][]string{four}, []string{"02 - Dawn.mp3", "03 - Glass River.mp3", "04 - Night Train.mp3"}, "101 102 103"},
		{"other script", [][]string{four}, []string{"01 - 夜明け.mp3", "03 - Ночной поезд.mp3"}, "101 103"},
		{"no title or a generic one", [][]string{four}, []string{"01.mp3", "02 - Track 02.mp3", "03 - Unknown Track.mp3", "04 - Lab Band - Titel 4.mp3"}, "101 102 103 104"},
		{"generic title beside the real one", [][]string{four}, []string{"03 - Track 03.mp3", "04 - Night Train.mp3"}, "103 0"},
		{"only the artist beside the real one", [][]string{four}, []string{"03 - Lab Band.mp3", "04 - Night Train.mp3"}, "103 0"},
		{"cut title beside the real one", [][]string{four}, []string{"03 - Night Tr.mp3", "04 - Night Train.mp3"}, "103 0"},
		{"longer title beside the real one", [][]string{four}, []string{"03 - Night Train (Live).mp3", "04 - Night Train.mp3"}, "103 0"},
		{"accents", [][]string{{"Café del Mar", "Señorita", "Noon"}}, []string{"01 - Cafe del Mar.mp3", "02 - Senorita.mp3", "03 - Nooon.mp3"}, "101 102 103"},
		{"bonus with no other sign", [][]string{four}, []string{"03 - Hidden Tune.mp3", "05 - Harbour.mp3"}, "103 104"},
		{"live take of the track at the end", [][]string{four}, []string{"03 - Nite Trane.mp3", "09 - Night Train (Live).mp3"}, "103 0"},
		{"two files for one track, same number", [][]string{four}, []string{"03 - Nite Trane.flac", "03 - Night Train.mp3"}, "103 0"},
		{"two files for one track, one with no number", [][]string{four}, []string{"03 - Nite Trane.flac", "Night Train.mp3"}, "103 0"},
		{"a part of the title on a later track", [][]string{{"Dawn", "Glass River", "Dawn, Part 2"}}, []string{"01 - Morgenrot.mp3", "03 - Dawn.mp3"}, "101 0"},
		{"same title on two tracks", [][]string{{"Intro", "Dawn", "Intro"}}, []string{"01 - Opening.mp3", "02 - Intro.mp3"}, "101 102"},
		{"same title on two discs", [][]string{{"Intro", "Dawn"}, {"Noon", "Intro"}}, []string{"CD1/01 - Intro.mp3", "CD2/02 - Opening.mp3"}, "101 202"},
		{"other folder", [][]string{four}, []string{"a/03 - Nite Trane.mp3", "b/04 - Night Train.mp3"}, "103 0"},
		{"covers and companion files", [][]string{four}, []string{"03 - Nite Trane.mp3", "04 - Night Train.jpg", "._04 - Night Train.mp3"}, "103 0 0"},
	} {
		if got := planned(c.files, albumOf(c.discs...)); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

// Title tags stand in for a title the name lacks, and overrule nothing else:
// a file they speak for keeps the track of its number.
func TestPlanTracksNumbersMovedUpWithTags(t *testing.T) {
	for _, c := range []struct {
		name, want string
		files      []string
		titles     map[string]string
	}{
		{"numbers only", "101 102 0 103 104", []string{"01.mp3", "02.mp3", "03.mp3", "04.mp3", "05.mp3"},
			map[string]string{"01": "Dawn", "02": "Glass River", "03": "Hidden Tune", "04": "Night Train", "05": "Harbour"}},
		{"titles that are close to each other", "101 0 102 103 104", []string{"01.mp3", "02.mp3", "03.mp3", "04.mp3", "05.mp3"},
			map[string]string{"01": "Dawn", "02": "Hidden Tune", "03": "Glass River", "04": "Night Train", "05": "Night Trail"}},
		{"numbers only, right", "101 102 103 104", []string{"01.mp3", "02.mp3", "03.mp3", "04.mp3"},
			map[string]string{"01": "Dawn", "02": "Glass River", "03": "Night Train", "04": "Harbour"}},
		{"the tag speaks for the number", "103 0", []string{"03 - Nite Trane.mp3", "04 - Night Train.mp3"},
			map[string]string{"03 - Nite Trane": "Night Train", "04 - Night Train": "Night Train"}},
		{"the tag of a translated name speaks for the number", "103 0", []string{"03 - Nachtzug.mp3", "04 - Night Train.mp3"},
			map[string]string{"03 - Nachtzug": "Night Train", "04 - Night Train": "Night Train"}},
		{"a misspelled tag speaks for the number", "103 0", []string{"03 - Nachtzug.mp3", "04 - Night Train.mp3"},
			map[string]string{"03 - Nachtzug": "Nite Train"}},
		{"the tag of the later file says a radio edit", "103 0", []string{"03 - Hidden Tune.mp3", "04 - Night Train.mp3"},
			map[string]string{"04 - Night Train": "Night Train (Radio Edit)"}},
		{"the tag of the later file says another song", "103 104", []string{"03 - Hidden Tune.mp3", "04 - Night Train.mp3"},
			map[string]string{"03 - Hidden Tune": "Hidden Tune", "04 - Night Train": "Harbour"}},
	} {
		at := albumOf(fourSongs)
		if strings.HasPrefix(c.name, "titles that are close") {
			at = albumOf([]string{"Dawn", "Glass River", "Night Train", "Night Trail"})
		}
		at.Tags = func(p string) (tags.Tags, error) {
			base := strings.TrimSuffix(filepath.Base(p), ".mp3")
			if c.titles[base] == "" {
				return tags.Tags{}, errors.New("no tags")
			}
			_, num := numberOf(base, 1)
			return tags.Tags{Track: num, Title: c.titles[base]}, nil
		}
		if got := planned(c.files, at); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	// With tags unread a number is all there is.
	if got := planned([]string{"03.mp3", "04.mp3"}, albumOf(fourSongs)); got != "103 104" {
		t.Errorf("tags unread: %s", got)
	}
}

// The by-hand page and a Library scan look at one file at a time, and see the
// files beside it too.
func TestByHandMusicNumbersMovedUp(t *testing.T) {
	for _, tagged := range []bool{false, true} {
		w := musicSetup(t)
		dir := filepath.Join("Brad Paisley", "Part II (2001)")
		song := func(num int, title string) string {
			n := fmt.Sprintf("%02d - %s.mp3", num, title)
			var frames [][2]string
			if tagged {
				frames = [][2]string{{"TPE1", "Brad Paisley"}, {"TALB", "Part II"}, {"TRCK", fmt.Sprint(num)}, {"TIT2", title}}
			}
			mp3Fixture(t, filepath.Join(w.in, dir, n), frames...)
			return filepath.ToSlash(dir) + "/" + n
		}
		bonus := song(3, "Hidden Tune")
		if g := w.scan(t, w.in)[bonus].Guess; g.Track != 3 {
			t.Fatalf("tagged %v, on its own the number counts: %+v", tagged, g)
		}
		third, fourth := song(4, partTwo[2]), song(5, partTwo[3])
		got := w.scan(t, w.in)
		if g := got[bonus].Guess; g.Confidence >= 0.7 {
			t.Errorf("tagged %v, the bonus song: %+v", tagged, g)
		}
		for i, f := range []string{third, fourth} {
			if g := got[f].Guess; g.Track != i+3 || g.SlotID != w.slots[i+2] || g.Confidence < 0.7 {
				t.Errorf("tagged %v, %s: %+v", tagged, f, g)
			}
		}
	}
}

// A download with a song the pressing lacks fills every track: nothing is
// searched again and the Release is not turned down.
func TestAlbumImportNumbersMovedUp(t *testing.T) {
	for _, upgrade := range []bool{false, true} {
		w := albumSetup(t, 1, "01 - Dawn.flac", "02 - Hidden Tune.flac", "03 - Glass River.flac", "04 - Night Train.flac")
		src := func(f string) string { return filepath.Join(w.dl, albumRel, f) }
		for _, f := range []string{"01 - Dawn", "02 - Hidden Tune", "03 - Glass River", "04 - Night Train"} {
			// Each file's own text at its end, to know it again.
			b, err := os.ReadFile(src(f + ".flac"))
			if err != nil {
				t.Fatal(err)
			}
			copy(b[len(b)-20:], f)
			if err := os.WriteFile(src(f+".flac"), b, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if upgrade {
			w.haveTracks(t, "mp3", "Lab Band - First Light (2020) [MP3 320]")
		}
		var again []int64
		im := &Importer{Store: w.s, OnRejected: func(_ context.Context, id int64) { again = append(again, id) }}
		ctx := context.Background()
		preview, err := im.Import(ctx, w.dlID, true, domain.System)
		if err != nil {
			t.Fatal(err)
		}
		imp, err := im.Import(ctx, w.dlID, false, domain.System)
		if err != nil {
			t.Fatal(err)
		}
		targets := func(plan []mediafiles.PlanStep) string {
			out := []string{}
			for _, s := range plan {
				out = append(out, fmt.Sprint(filepath.Base(s.SourceFile), " ", s.TargetSlotIDs, " ", filepath.Base(s.TargetPath)))
			}
			return strings.Join(out, "; ")
		}
		if targets(preview.Plan) != targets(imp.Plan) {
			t.Errorf("preview %s\nimport %s", targets(preview.Plan), targets(imp.Plan))
		}
		var down string
		_ = w.s.Read().QueryRow("SELECT coalesce(json_extract(verdict, '$.turned_down_slot_ids'), '') FROM releases WHERE id = ?", w.relID).Scan(&down)
		if imp.State != "done" || len(again) != 0 || down != "" {
			t.Fatalf("upgrade %v: state %s, searched again %v, turned down for %q: %+v", upgrade, imp.State, again, down, imp.Plan)
		}
		check := func() {
			t.Helper()
			for i, f := range []string{"01 - Dawn", "03 - Glass River", "04 - Night Train"} {
				to := filepath.Join(w.lib, "Lab Band", "First Light (2020)", fmt.Sprintf("%02d - %s.flac", i+1, fourSongs[i]))
				b, err := os.ReadFile(to)
				if err != nil || !strings.Contains(string(b), f) {
					t.Errorf("upgrade %v: %s is not %s (%v)", upgrade, to, f, err)
				}
				if st := w.state(t, i); st != mediafiles.SlotInLibrary {
					t.Errorf("upgrade %v: track %d is %s", upgrade, i+1, st)
				}
			}
			if !exists(src("02 - Hidden Tune.flac")) {
				t.Error("the bonus song left the download")
			}
		}
		check()
		_, _ = im.Import(ctx, w.dlID, false, domain.System) // a second run, refused or not
		check()
		if len(again) != 0 {
			t.Errorf("a second import searched again: %v", again)
		}
	}
}

// A folder is read once, however many albums ask for its files.
func TestNumbersMovedUpReadsAFolderOnce(t *testing.T) {
	reads := 0
	files := []string{"/d/01 - Dawn.mp3", "/d/02 - Hidden Tune.mp3", "/d/03 - Glass River.mp3"}
	names := newFolderNames(func(string) []string { reads++; return files }, nil)
	for range 50 {
		m := newMovedUp(albumOf(fourSongs).Tracks, "Lab Band", names)
		for range 2 {
			if i, ok := m.of(files[2]); !ok || i != 1 {
				t.Fatalf("%d %v", i, ok)
			}
			if i, ok := m.of(files[1]); !ok || i != noTrack {
				t.Fatalf("%d %v", i, ok)
			}
		}
	}
	if reads != 1 {
		t.Fatalf("read %d times", reads)
	}
}

// "201" is disc 2, track 1 on an album of several discs and track 201 on any
// other, also when both albums have their files in one folder.
func TestFolderNamesByDiscs(t *testing.T) {
	names := newFolderNames(func(string) []string { return []string{"/d/201 - Dawn.mp3"} }, nil)
	for range 2 {
		for discs, at := range map[int][2]int{1: {1, 201}, 2: {2, 1}} {
			if ff := names.folder("/d", discs); len(ff.byNum[at]) != 1 {
				t.Errorf("%d discs: %v, want %v", discs, ff.byNum, at)
			}
		}
	}
}
