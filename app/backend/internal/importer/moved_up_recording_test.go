package importer

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/importer/tags"
)

// A track title that holds the title of the track behind it is still exactly
// its own.
func TestNumbersMovedUpTitleInsideATitle(t *testing.T) {
	for _, c := range []struct {
		name, want string
		tracks     []string
		files      []string
	}{
		{"bonus in front", "101 102 0 103 104", []string{"Dawn", "Noon", "Love Song", "Love"},
			[]string{"01 - Dawn.mp3", "02 - Noon.mp3", "03 - Hidden Tune.mp3", "04 - Love Song.mp3", "05 - Love.mp3"}},
		{"live take that is a track", "101 0 102 103", []string{"Dawn", "Love (Live)", "Love"},
			[]string{"01 - Dawn.mp3", "02 - Hidden Tune.mp3", "03 - Love (Live).mp3", "04 - Love.mp3"}},
		{"no bonus", "101 102 103 104", []string{"Dawn", "Noon", "Love Song", "Love"},
			[]string{"01 - Dawn.mp3", "02 - Noon.mp3", "03 - Love Song.mp3", "04 - Love.mp3"}},
		{"a longer title that is no track", "103 0", []string{"Dawn", "Noon", "Love"},
			[]string{"03 - Love (Live).mp3", "04 - Love.mp3"}},
	} {
		if got := planned(c.files, albumOf(c.tracks)); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

// The recording id in a file's tags says which track it is when its name and
// its number do not agree, with or without a bonus song.
func TestPlanTracksByRecording(t *testing.T) {
	for _, c := range []struct {
		name, want string
		files      []string
		ids        map[string]string
	}{
		{"another order", "102 101", []string{"01 - Lied B.mp3", "02 - Lied A.mp3"}, map[string]string{"01": "r2", "02": "r1"}},
		{"numbers one too high, no other song", "101 102 103", []string{"02 - Dawn.mp3", "03 - Glass River.mp3", "04 - Night Train.mp3"},
			map[string]string{"02": "r1", "03": "r2", "04": "R3"}},
		{"translated behind a bonus", "101 0 102", []string{"01 - Morgenrot.mp3", "02 - Hidden Tune.mp3", "03 - Glasfluss.mp3"},
			map[string]string{"01": "r1", "02": "zz", "03": "r2"}},
		{"the number and the id agree", "103 0", []string{"03 - Nachtzug.mp3", "04 - Night Train.mp3"}, map[string]string{"03": "r3"}},
		{"an unknown id is no proof", "103", []string{"03 - Nachtzug.mp3"}, map[string]string{"03": "zz"}},
		{"the name and the number agree", "101", []string{"01 - Dawn.mp3"}, map[string]string{"01": "r3"}},
		{"a wrong id beside the right file", "101 102 103 104", []string{"01 - Dawn.mp3", "02 - Glass River.mp3", "03 - Night Train.mp3", "04 - Hafen.mp3"},
			map[string]string{"04": "r1"}},
		{"one id on every file", "101 102 103 104", []string{"01 - Morgenrot.mp3", "02 - Glasfluss.mp3", "03 - Nachtzug.mp3", "04 - Hafen.mp3"},
			map[string]string{"01": "r1", "02": "r1", "03": "r1", "04": "r1"}},
		{"the id of a track that has its own file", "101 102 0 104 103", []string{"01 - Dawn.mp3", "02 - Glass River.mp3", "03 - Hidden Tune.mp3", "04 - Harbour.mp3", "05 - Night Train.mp3"},
			map[string]string{"03": "zz", "05": "r3"}},
		{"a wrong id on a translated name", "101 102 103 104 0", []string{"01 - Dawn.mp3", "02 - Glass River.mp3", "03 - Nachtzug.mp3", "04 - Harbour.mp3", "05 - Night Train.mp3"},
			map[string]string{"03": "r1"}},
		{"an id and a title that disagree", "101 102 103 104 0", []string{"01 - Dawn.mp3", "02 - Glass River.mp3", "03 - Nachtzug.mp3", "04 - Harbour.mp3", "05 - Night Train.mp3"},
			map[string]string{"05": "r4"}},
		{"ids of titles that are close to each other", "102 101", []string{"01 - Nite Trail.mp3", "02 - Nite Train.mp3"}, map[string]string{"01": "r2", "02": "r1"}},
		{"no ids, exact titles", "102 101", []string{"01 - Glass River.mp3", "02 - Dawn.mp3"}, nil},
	} {
		at := albumOf(fourSongs)
		if strings.HasPrefix(c.name, "ids of titles") {
			at = albumOf([]string{"Night Train", "Night Trail", "Dawn", "Noon"})
		}
		for i := range at.Tracks {
			at.Tracks[i].RecordingID = []string{"r1", "r2", "r3", "r4"}[i]
		}
		at.Tags = func(p string) (tags.Tags, error) {
			if id := c.ids[filepath.Base(p)[:2]]; id != "" {
				return tags.Tags{RecordingID: id}, nil
			}
			return tags.Tags{}, errors.New("no tags")
		}
		if got := planned(c.files, at); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
		// With tags unread the ids count for nothing.
		at.Tags = nil
		if c.name == "another order" {
			if got := planned(c.files, at); got != "101 102" {
				t.Errorf("tags unread: %s", got)
			}
		}
	}
	// An id beside an exact title takes nothing away from the title.
	inside := albumOf([]string{"Dawn", "Noon", "Love Song", "Love"})
	for i := range inside.Tracks {
		inside.Tracks[i].RecordingID = []string{"r1", "r2", "r3", "r4"}[i]
	}
	inside.Tags = func(p string) (tags.Tags, error) {
		return tags.Tags{RecordingID: map[string]string{"04": "r3", "05": "r4"}[filepath.Base(p)[:2]]}, nil
	}
	if got := planned([]string{"03 - Hidden Tune.mp3", "04 - Love Song.mp3", "05 - Love.mp3"}, inside); got != "0 103 104" {
		t.Errorf("a title inside a title, with ids: %s", got)
	}
	// One recording on two tracks names neither.
	at := albumOf([]string{"Dawn", "Noon", "Dusk"})
	at.Tracks[0].RecordingID, at.Tracks[1].RecordingID = "r1", "r1"
	at.Tags = func(string) (tags.Tags, error) { return tags.Tags{RecordingID: "r1"}, nil }
	if got := planned([]string{"03 - Other.mp3"}, at); got != "103" {
		t.Errorf("one recording on two tracks: %s", got)
	}
}

// A song that stands in a track's place may still be a missing track: the
// download is kept while one has no file (see PlanStep.Unread).
func TestNumbersMovedUpBonusIsKept(t *testing.T) {
	steps := PlanTracks([]Candidate{{Path: "/d/03 - Hidden Tune.mp3"}, {Path: "/d/04 - Night Train.mp3"}}, albumOf(fourSongs))
	if steps[0].Method != "skip" || !steps[0].Unread || steps[1].Method != "hardlink" {
		t.Fatalf("%+v", steps)
	}
}
