package library

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func plusDays(day string, n int) string {
	at, _ := time.Parse(time.DateOnly, day)
	return at.AddDate(0, 0, n).Format(time.DateOnly)
}

// twoNights is day n of a show on Saturday and Sunday, every week.
func twoNights(n int) string { return plusDays("2021-01-02", 7*((n-1)/2)+(n-1)%2) }

// A show on two nights in a row, dated a day off by the old app: an old day is
// then another episode's here, and the season as a whole says the days are off.
// A season that does not agree says nothing.
func TestSeasonDatedADayOff(t *testing.T) {
	early := func(n int) OldEpisode {
		return OldEpisode{Season: 1, Number: n, Title: fmt.Sprintf("Episode %d", n), AirDate: plusDays(twoNights(n), -1)}
	}
	all := []int64{1, 2, 3, 4, 5, 6, 7, 8}
	for _, c := range []struct {
		name    string
		undated int // an episode here with no day
		old     func(n int) OldEpisode
		want    []int64
	}{
		{"a day early", 0, early, all},
		{"a day late", 0, func(n int) OldEpisode { o := early(n); o.AirDate = plusDays(o.AirDate, 2); return o }, all},
		{"same days", 0, func(n int) OldEpisode { o := early(n); o.AirDate = twoNights(n); return o }, all},
		{"numbered one off", 0, func(n int) OldEpisode {
			if n == 8 {
				return OldEpisode{}
			}
			return OldEpisode{Season: 1, Number: n + 1, Title: fmt.Sprintf("Episode %d", n+1), AirDate: twoNights(n)}
		}, nil},
		{"one on its own day", 0, func(n int) OldEpisode {
			o := early(n)
			if n == 5 {
				o.AirDate = twoNights(n)
			}
			return o
		}, []int64{1, 3, 5, 7}},
		{"a number not listed here", 0, func(n int) OldEpisode {
			o := early(n)
			if n == 8 {
				o.Number = 9
			}
			return o
		}, []int64{1, 3, 5, 7}},
		{"another episode's name", 0, func(n int) OldEpisode {
			o := early(n)
			if n == 8 {
				o.Title = "Episode 2"
			}
			return o
		}, []int64{1, 3, 5, 7}},
		{"a day not known here", 8, early, []int64{1, 3, 5, 7}},
	} {
		var eps []mediafiles.Item
		var files []mediafiles.File
		old := map[string][]OldEpisode{}
		for n := 1; n <= 8; n++ {
			day, name := twoNights(n), fmt.Sprintf("%d.mkv", n)
			if n == c.undated {
				day = ""
			}
			eps = append(eps, numbered(int64(n), 1, n, day, fmt.Sprintf("Episode %d", n)))
			files = append(files, mediafiles.File{ID: int64(n), RelativePath: name})
			if o := c.old(n); o.Number > 0 {
				old[name] = []OldEpisode{o}
			}
		}
		for _, fresh := range []bool{true, false} {
			want, free := planOldEpisodes(files, old, eps, nil, fresh)
			var got []int64
			for _, m := range want {
				if !slices.Equal(m.EpisodeIDs, []int64{m.FileID}) {
					t.Errorf("%s: file %d on %v", c.name, m.FileID, m.EpisodeIDs)
				}
				got = append(got, m.FileID)
			}
			if !slices.Equal(got, c.want) || len(free) != 0 {
				t.Errorf("%s: placed %v, want %v; let go %v", c.name, got, c.want, free)
			}
		}
		if old["1.mkv"][0] != c.old(1) {
			t.Errorf("%s: the old list was changed", c.name)
		}
	}
}

// One season dated a day off takes its days from here, a file of two episodes
// too; another season that does not agree stays as it is.
func TestSeasonDatedADayOffAlone(t *testing.T) {
	var eps []mediafiles.Item
	for n := 1; n <= 4; n++ {
		eps = append(eps, numbered(int64(n), 1, n, twoNights(n), fmt.Sprintf("Episode %d", n)),
			numbered(int64(10+n), 2, n, plusDays(twoNights(n), 364), fmt.Sprintf("Episode %d", n)))
	}
	early := func(season, n int) OldEpisode {
		return OldEpisode{Season: season, Number: n, Title: fmt.Sprintf("Episode %d", n), AirDate: plusDays(twoNights(n), 364*(season-1)-1)}
	}
	own := early(2, 1)
	own.AirDate = plusDays(own.AirDate, 1)
	files := []mediafiles.File{{ID: 1, RelativePath: "a"}, {ID: 3, RelativePath: "b"}, {ID: 4, RelativePath: "c"}, {ID: 11, RelativePath: "d"}, {ID: 12, RelativePath: "e"}}
	old := map[string][]OldEpisode{"a": {early(1, 1), early(1, 2)}, "b": {early(1, 3)}, "c": {early(1, 4)}, "d": {own}, "e": {early(2, 2)}}
	want, _ := planOldEpisodes(files, old, eps, nil, true)
	got := fmt.Sprint(want)
	if exp := fmt.Sprint([]LeftoverMatch{{FileID: 1, EpisodeIDs: []int64{1, 2}}, {FileID: 3, EpisodeIDs: []int64{3}}, {FileID: 4, EpisodeIDs: []int64{4}}, {FileID: 11, EpisodeIDs: []int64{11}}}); got != exp {
		t.Errorf("got %s, want %s", got, exp)
	}
}

// Files placed on another day than the old app's do not show that names and
// days compare: another season's good links, written and dated otherwise by the
// old app, stay.
func TestDayOffLetsNoOtherSeasonGo(t *testing.T) {
	weekly := func(n int) string { return plusDays("2021-01-04", 7*(n-1)) }
	for _, c := range []struct {
		name, title string
		day         func(int) string
	}{
		{"weekly, only counted", "Episode %d", weekly},
		{"two nights, only counted", "Episode %d", twoNights},
		{"two nights, named", "Pitch %d", twoNights},
	} {
		var eps []mediafiles.Item
		var files []mediafiles.File
		old, held := map[string][]OldEpisode{}, map[int64][]int64{}
		for n := 1; n <= 13; n++ {
			id, name := int64(n), fmt.Sprintf("%d.mkv", n)
			files = append(files, mediafiles.File{ID: id, RelativePath: name})
			if n <= 8 {
				eps = append(eps, numbered(id, 1, n, c.day(n), fmt.Sprintf("Episode %d", n)))
				old[name] = []OldEpisode{{Season: 1, Number: n, Title: fmt.Sprintf(c.title, n), AirDate: plusDays(c.day(n), -1)}}
				continue
			}
			day := plusDays("2022-01-03", 7*(n-9))
			eps = append(eps, numbered(id, 2, n-8, day, "Here "+string(rune('a'+n))))
			old[name] = []OldEpisode{{Season: 2, Number: n - 8, Title: "There " + string(rune('a'+n)), AirDate: plusDays(day, 3)}}
			held[id] = []int64{id}
		}
		want, free := planOldEpisodes(files, old, eps, held, true)
		if len(want) != 8 || len(free) != 0 {
			t.Errorf("%s: placed %d, want 8; let go %v", c.name, len(want), free)
		}
	}
}
