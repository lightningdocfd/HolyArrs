package library

import (
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A name that only counts is in every season: the old app's own season and
// number say which is meant, on the same day or a day apart.
func TestSameEpisodeCountedInEverySeason(t *testing.T) {
	eps := indexEpisodes(append(countedSeasons(),
		numbered(9, 0, 7, "2019-05-02", "Episode 7"),
		numbered(10, 4, 1, "2023-01-02", "Episode 1"),
		numbered(11, 4, 2, "2023-01-03", "Episode 2")))
	names := map[string]int{"episode1": 2, "episode6": 3, "episode7": 3, "episode8": 3}
	old := func(season, number int, day, title string) OldEpisode {
		return OldEpisode{Season: season, Number: number, AirDate: day, Title: title}
	}
	for _, c := range []struct {
		name string
		old  OldEpisode
		want int64
	}{
		{"same day", old(2, 6, "2021-03-01", "Episode 6"), 2},
		{"a day earlier", old(2, 7, "2021-03-07", "Episode 7"), 3},
		{"a day earlier, two that night", old(2, 8, "2021-03-07", "Episode 8"), 4},
		{"a day later", old(2, 7, "2021-03-09", "Episode 7"), 3},
		{"two days apart", old(2, 7, "2021-03-06", "Episode 7"), 0},
		{"no season and number", old(0, 0, "2021-03-07", "Episode 7"), 0},
		{"no number", old(2, 0, "2021-03-07", "Episode 7"), 0},
		{"another name at that number", old(2, 8, "2021-03-07", "Episode 7"), 0},
		{"number not listed here", old(2, 9, "2021-03-07", "Episode 7"), 0},
		{"something here aired on the old day", old(4, 2, "2023-01-02", "Episode 2"), 0},
		{"a special", old(0, 7, "2019-05-01", "Episode 7"), 0},
	} {
		if got, part := sameEpisode(c.old, eps, names); got != c.want || part != 0 {
			t.Errorf("%s: got %d part %d, want %d", c.name, got, part, c.want)
		}
	}
	double := []OldEpisode{old(2, 7, "2021-03-07", "Episode 7"), old(2, 8, "2021-03-07", "Episode 8")}
	if ids, starts := sameEpisodes(double, eps, names); !slices.Equal(ids, []int64{3, 4}) || !starts {
		t.Errorf("one file of two episodes: %v %v", ids, starts)
	}
	// A show of one season has each name once, and the number says it too.
	one := indexEpisodes([]mediafiles.Item{numbered(1, 1, 7, "2020-01-13", "Episode 7"), numbered(2, 1, 8, "2020-01-20", "Episode 8")})
	once := map[string]int{"episode7": 1, "episode8": 1}
	if got, _ := sameEpisode(old(1, 7, "2020-01-12", "Episode 7"), one, once); got != 1 {
		t.Errorf("one season, a day earlier: got %d, want 1", got)
	}
	if got, _ := sameEpisode(old(1, 8, "2020-01-12", "Episode 7"), one, once); got != 0 {
		t.Errorf("one season, another number: got %d, want 0", got)
	}
}

func countedSeasons() []mediafiles.Item {
	return []mediafiles.Item{
		numbered(1, 1, 7, "2020-01-13", "Episode 7"),
		numbered(2, 2, 6, "2021-03-01", "Episode 6"),
		numbered(3, 2, 7, "2021-03-08", "Episode 7"),
		numbered(4, 2, 8, "2021-03-08", "Episode 8"),
		numbered(5, 3, 7, "2022-05-02", "Episode 7"),
	}
}
