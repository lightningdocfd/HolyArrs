package releasename

import (
	"fmt"
	"slices"
	"testing"
)

func seq(a, b int) []int {
	out := make([]int, 0, b-a+1)
	for i := a; i <= b; i++ {
		out = append(out, i)
	}
	return out
}

func TestBareEpisodeRange(t *testing.T) {
	want16 := seq(1, 16)
	cases := []struct {
		name  string
		fix   int
		group string
	}{
		{"Some.Drama.E01-E16.1080p.WEB-DL-X", 0, "X"},
		{"Some.Drama.E01-16.1080p.WEB-DL-X", 0, "X"},
		{"Some Drama E01-16.END 1080p-X", 0, "X"},
		{"Some.Drama.E01~E16.1080p-X", 0, "X"},
		{"Some.Drama.EP01-EP16.1080p-X", 0, "X"},
		{"Some.Drama.EP01-16.1080p-X", 0, "X"},
		{"Some.Drama.E01-EP16.1080p-X", 0, "X"},
		{"Some.Drama.E01.to.E16.1080p-X", 0, "X"},
		{"Some.Drama.E01-E16END.1080p-X", 0, "X"},
		{"Some.Drama.E01v2-E16v2.1080p-X", 1, "X"},
		{"Some.Drama.E01–E16.1080p-X", 0, "X"},
		// Groupless endings must not strip the trailing episode number as a group.
		{"Some.Drama.E01-16", 0, ""},
		{"Some.Drama.E01-E16", 0, ""},
		{"Some.Drama.E01-EP16", 0, ""},
		{"Some.Drama.E01-E16END", 0, ""},
		{"Some.Drama.E01v2-E16v2", 1, ""},
	}
	for _, tc := range cases {
		r := Parse(tc.name, Hints{Show: true})
		if r.Kind.Value != KindMultiEpisode {
			t.Errorf("%s: kind = %q, want %q", tc.name, r.Kind.Value, KindMultiEpisode)
		}
		if r.Show == nil || !slices.Equal(r.Show.Seasons, []int{1}) || !slices.Equal(r.Show.Episodes, want16) {
			t.Errorf("%s: show = %+v, want season [1] episodes 1..16", tc.name, r.Show)
		}
		if r.Fix != tc.fix {
			t.Errorf("%s: fix = %d, want %d", tc.name, r.Fix, tc.fix)
		}
		if r.Group.Value != tc.group {
			t.Errorf("%s: group = %q, want %q", tc.name, r.Group.Value, tc.group)
		}
	}
}

func TestBareEpisodeSingleAndNegatives(t *testing.T) {
	cases := []struct {
		name string
		ep   int
	}{
		{"Some.Drama.E01.1080p.WEB-DL-X", 1},
		{"Some.Drama.E01-NEXT.1080p-X", 1},
		{"Some.Drama.E01-1080p-X", 1},
		{"Some.Drama.E01-3.Days.1080p-X", 1},
		{"Some.Drama.E01-5.1.1080p-X", 1},
		{"Some.Drama.E01-2026.1080p-X", 1},
		{"Some.Drama.E05-E02.1080p-X", 5},
		{"Some.Drama.E01-E9999.1080p-X", 1},
	}
	for _, tc := range cases {
		r := Parse(tc.name, Hints{Show: true})
		if r.Kind.Value != KindEpisode {
			t.Errorf("%s: kind = %q, want %q", tc.name, r.Kind.Value, KindEpisode)
		}
		if r.Show == nil || !slices.Equal(r.Show.Seasons, []int{1}) || !slices.Equal(r.Show.Episodes, []int{tc.ep}) {
			t.Errorf("%s: show = %+v, want season [1] episode [%d]", tc.name, r.Show, tc.ep)
		}
	}
	// Spaced " - 3 Days" is matched earlier by reAbsolute as a single number, never as a range.
	for _, name := range []string{"Some.Drama.E12 - 3 Days-X", "Some.Drama.E01 - 3 Days-X"} {
		r := Parse(name, Hints{Show: true})
		if r.Kind.Value == KindMultiEpisode || r.Show == nil || len(r.Show.Episodes) > 1 || len(r.Show.Absolute) > 1 {
			t.Errorf("%s: parsed as range: kind=%q show=%+v", name, r.Kind.Value, r.Show)
		}
	}
}

func TestBareEpisodeRangeAnimeAndNonShow(t *testing.T) {
	want16 := seq(1, 16)
	for _, name := range []string{
		"[Group] Show E01-E16 [1080p]",
		"[Group] Show E01-16 [1080p]",
	} {
		r := Parse(name, Hints{Show: true})
		if r.Kind.Value != KindAbsolute || r.Show == nil || !slices.Equal(r.Show.Absolute, want16) {
			t.Errorf("%s: got kind=%q show=%+v, want absolute 1..16", name, r.Kind.Value, r.Show)
		}
	}
	r := Parse("Some.Drama.E01-E16.1080p-X", Hints{})
	if r.Kind.Value != "movie" {
		t.Errorf("non-show mode: kind = %q, want movie", r.Kind.Value)
	}
}

// What a name with episodes and no season holds. A range that isn't certain
// stays the one episode it surely has, so no file is taken for more.
func TestBareEpisodesAreCertain(t *testing.T) {
	for _, tc := range []struct{ name, eps string }{
		// Both ends say they are episodes: a range however it is written.
		{"Some Drama E01 - E16 1080p WEB-DL", "1-16"},
		{"Some.Drama.E13-E24.1080p.WEB-DL-GRP", "13-24"},
		{"Some.Drama.E01-E480.1080p.WEB-DL-GRP", "1-480"},
		{"Some.Drama.E01-E16FIN.1080p-GRP", "1-16"},
		{"Some.Drama.E01-E02-E03.1080p-GRP", "1-3"},
		{"Some.Drama.E01E02.1080p-GRP", "1-2"},
		{"Some.Drama.E001-E600.1080p-GRP", "1-600"},
		{"Some.Drama.E01～E16.1080p-GRP", "1-16"},
		{"Some.Drama.E01-E04.E05-E12.1080p-GRP", "1-12"},
		{"Some.Drama.E01-E16.mkv", "1-16"},
		// The end is a bare number: only a whole run from the first episode.
		{"Some Drama E01 to 16 1080p", "1-16"},
		{"Some Drama E01-16 [Batch] 1080p", "1-16"},
		{"Some.Drama.E01-16.VIU.WEB-DL.1080p-GRP", "1-16"},
		{"Some.Drama.E01-16.Korean.1080p-GRP", "1-16"},
		// An episode whose name starts with a number.
		{"Some.Drama.E01-7.German.Spies.1080p-GRP", "1-1"},
		{"Some.Drama.E01-7.Final.Days.1080p-GRP", "1-1"},
		{"Some Drama E01-3 Complete Idiots 1080p", "1-1"},
		// An E and a number in the show's own name.
		{"Area E88 - 05 1080p", "5-5"},
		{"Agent E13 - 07 [1080p].mkv", "7-7"},
		// "Episode 5 of 24", or a pack: it can't be told, so episode 5.
		{"Some.Drama.E05-24.1080p.WEB-DL-GRP", "5-5"},
		{"[Group] Some Drama E05-24 [1080p]", "5-5"},
		// A file on disk called so is one episode of 16, not all of them.
		{"Some Drama E01-16 1080p.mkv", "1-1"},
		{"Some Drama E01-16 1080p.webm", "1-1"},
		{"Some Drama E01-16 1080p.strm", "1-1"},
		{"Some Drama E01-16 1080p.TS", "1-1"},
		// Another E and number may start the episode's name.
		{"Some.Drama.E03.E10.Protocol.1080p-GRP", "3-3"},
		{"Some.Drama.E01-3.Web.Of.Lies.1080p-GRP", "1-1"},
		{"Some.Drama.E01-16.Netflix.WEB-DL.1080p-GRP", "1-16"},
		{"Some.Drama.E01-16.KBS2.HDTV.1080p-GRP", "1-16"},
		{"Some.Drama.E01-36.HQ.WEB-DL.1080p-GRP", "1-36"},
		{"Some.Drama.E01-16.Coupang.Play.WEB-DL.1080p-GRP", "1-16"},
		{"[Group] Some Drama E01-16 [1080p].mkv", "1-1"},
		// The number after a spaced dash is the episode's name.
		{"Some.Drama.E12.-.3.Days.1080p-GRP", "12-12"},
		{"Some.Drama.E105.Episode.5.1080p-GRP", "105-105"},
	} {
		r := Parse(tc.name, Hints{Show: true})
		got := "nothing"
		if r.Show != nil {
			if eps := append(append([]int{}, r.Show.Episodes...), r.Show.Absolute...); len(eps) > 0 && len(eps) == eps[len(eps)-1]-eps[0]+1 {
				got = fmt.Sprintf("%d-%d", eps[0], eps[len(eps)-1])
			}
		}
		if got != tc.eps {
			t.Errorf("%s: episodes %s, want %s", tc.name, got, tc.eps)
		}
	}
	// Without a show expected these stay unread, as a single "E01" does:
	// ParseForShow tells a season that was written from an assumed one by it.
	if r := Parse("Some.Drama.E01E02.1080p-GRP", Hints{}); r.Show != nil {
		t.Errorf("read as a show with none expected: %+v", r.Show)
	}
}
