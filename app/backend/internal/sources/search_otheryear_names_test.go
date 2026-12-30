package sources

import (
	"context"
	"errors"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

const yearBefore = "Glass.Orchard.1970.1080p.BluRay.x264-QUILL"

// feed runs one feed check with the names given in the Source's feed.
func (x *otherYearRig) feed(t *testing.T, names ...string) {
	t.Helper()
	feedOn(t, x.fixture)
	x.lists[""] = nil
	for _, n := range names {
		x.lists[""] = append(x.lists[""], n+"|6000")
	}
	if j := runKind(t, x.fixture, x.s, jobs.KindFeedCheck, nil, nil); j.State != "done" {
		t.Fatalf("feed job %s %+v", j.State, j.Error)
	}
}

// Whichever way a release with another year comes in, one another film may own
// waits for a person, and a clear one is taken. Films that cannot be looked up
// stop only what the search under another year found, also when a feed brings
// it again.
func TestOtherYear_EveryWayIn(t *testing.T) {
	for _, c := range []struct {
		name   string
		films  []metadata.Movie
		down   bool
		chosen bool
	}{
		{"no other film", nil, false, true},
		{"another film of a far year", []metadata.Movie{film("900", "Glass Orchard", 1994)}, false, true},
		{"another film of that year", []metadata.Movie{film("900", "Glass Orchard", 1970)}, false, false},
		{"films not looked up", nil, true, true},
	} {
		for way, in := range map[string]func(*testing.T, *otherYearRig){
			"normal search": func(t *testing.T, x *otherYearRig) {
				x.lists[askOwn] = []string{yearBefore + "|6000"}
				x.search(t, nil)
			},
			"feed": func(t *testing.T, x *otherYearRig) { x.feed(t, yearBefore) },
			"held by a search, then in the feed": func(t *testing.T, x *otherYearRig) {
				x.lists[askBefore] = []string{yearBefore + "|6000"}
				x.search(t, nil)
				x.feed(t, yearBefore)
			},
		} {
			t.Run(c.name+"/"+way, func(t *testing.T) {
				x := newOtherYear(t)
				x.films = append(x.films, c.films...)
				if c.down {
					x.films, x.err = nil, errors.New("down")
				}
				in(t, x)
				want := c.chosen && !(c.down && way == "held by a search, then in the feed")
				if st := x.slot(t); (st == mediafiles.SlotChosen) != want {
					t.Errorf("the Slot is %s", st)
				}
			})
		}
	}
}

// A release with the movie's own year is not looked up again, whichever way it
// comes in, and is taken while films cannot be looked up.
func TestOtherYear_OwnYearUntouched(t *testing.T) {
	x := newOtherYear(t)
	x.films, x.err = nil, errors.New("down")
	x.feed(t, "Glass.Orchard.1971.1080p.BluRay.x264-QUILL")
	if st := x.slot(t); st != mediafiles.SlotChosen {
		t.Errorf("the Slot is %s", st)
	}
}

// A lookup finds films by translated names it does not show. A film of a near
// year that came up without such a name on show may be the one released.
func TestOtherYear_NameNotShown(t *testing.T) {
	const local = "Der.Glasgarten.1970.1080p.BluRay.x264-QUILL"
	for _, c := range []struct {
		name, release string
		film          metadata.Movie
		chosen        bool
	}{
		{"a shared translated name", local, film("900", "Winter Harvest", 1970), false},
		{"a shared translated name, no year known", local, film("900", "Winter Harvest", 0), false},
		{"a shared translated name, a far year", local, film("900", "Winter Harvest", 1994), true},
		{"the movie's own name is another's translated one", yearBefore, film("900", "Winter Harvest", 1970), false},
		{"another film's name without its subtitle", yearBefore, film("900", "Glass Orchard: A Winter Story", 1970), false},
		{"another film's name before or", yearBefore, film("900", "Glass Orchard or (The Quiet Harvest)", 1970), false},
		{"its words in another order", yearBefore, film("900", "Orchard of Glass", 1970), true},
		{"a longer name on show", yearBefore, film("900", "Glass Orchard Two", 1970), true},
		{"a longer translated name on show", local, film("900", "Der Glasgarten Zwei", 1970), true},
	} {
		t.Run(c.name, func(t *testing.T) {
			x := newOtherYear(t)
			exec(t, x.fixture, `UPDATE titles SET aliases = '["Der Glasgarten"]'`)
			x.films = append(x.films, c.film)
			x.lists[askBefore] = []string{c.release + "|6000"}
			x.search(t, nil)
			if st := x.slot(t); (st == mediafiles.SlotChosen) != c.chosen {
				t.Errorf("the Slot is %s", st)
			}
		})
	}
}

// Only a movie's release one year off is looked into, and only when films can
// be looked up; a movie added without an id is judged as before.
func TestYearOff(t *testing.T) {
	year, look := 1971, func(context.Context, string, int) ([]metadata.Movie, error) { return nil, nil }
	movie := mediafiles.Title{Kind: "movie", Name: "Glass Orchard", Year: &year, SourceIDs: map[string]string{"tmdb": "500"}}
	noID, noYear, show := movie, movie, movie
	noID.SourceIDs, noYear.Year, show.Kind = nil, nil, "show"
	for _, c := range []struct {
		name, release string
		ti            mediafiles.Title
		s             *Searcher
		want          bool
	}{
		{"one year off", yearBefore, movie, &Searcher{SearchMovies: look}, true},
		{"its own year", "Glass.Orchard.1971.1080p.BluRay.x264-QUILL", movie, &Searcher{SearchMovies: look}, false},
		{"no year in the name", "Glass.Orchard.1080p.BluRay.x264-QUILL", movie, &Searcher{SearchMovies: look}, false},
		{"another film", "Winter.Harvest.1970.1080p.BluRay.x264-QUILL", movie, &Searcher{SearchMovies: look}, false},
		{"no id", yearBefore, noID, &Searcher{SearchMovies: look}, false},
		{"no year known", yearBefore, noYear, &Searcher{SearchMovies: look}, false},
		{"a show", yearBefore, show, &Searcher{SearchMovies: look}, false},
		{"no metadata", yearBefore, movie, &Searcher{}, false},
	} {
		p := releasename.Parse(c.release, releasename.Hints{})
		m := mediafiles.MatchRelease(p, []mediafiles.TitleRef{{Name: movie.Name, Year: year}})
		if got := c.s.yearOff(c.ti, p, m); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

// After an upgrade, a Release an older version stored is judged by its name
// alone, and still waits when another film may own it.
func TestOtherYear_StoredByAnOlderVersion(t *testing.T) {
	x := newOtherYear(t)
	x.films = append(x.films, film("900", "Glass Orchard", 1970))
	x.lists[askBefore] = []string{yearBefore + "|6000"}
	x.search(t, nil)
	x.lists = nil
	exec(t, x.fixture, `UPDATE releases SET parsed = json_remove(parsed, '$.movie_ids')`)
	exec(t, x.fixture, `UPDATE slots SET state = 'failed'`)
	x.search(t, map[string]any{reuseParam: true})
	if st := x.slot(t); st == mediafiles.SlotChosen {
		t.Error("taken after a failed Download")
	}
}

// Two names in one, a tag before the name and words a person searched by are
// not a film's name. The movie's own name is looked up then.
func TestOtherYear_NameNoFilmHas(t *testing.T) {
	for _, release := range []string{
		"Frutteto.di.Vetro.AKA.Glass.Orchard.1970.1080p.BluRay.x264-QUILL",
		"[ITA] Glass Orchard 1970 1080p BluRay x264-QUILL",
		"Orchard.Film.1970.1080p.BluRay.x264-QUILL",
	} {
		for _, other := range []bool{false, true} {
			for _, at := range []string{askOwn, askBefore} {
				x := newOtherYear(t)
				exec(t, x.fixture, `UPDATE titles SET aliases = '["Frutteto di Vetro","Orchard Film"]'`)
				if other {
					x.films = append(x.films, film("900", "Glass Orchard", 1970))
				}
				x.s.SearchMovies = func(_ context.Context, name string, _ int) ([]metadata.Movie, error) {
					if releasename.CleanName(name) == "glass orchard" {
						return x.films, nil
					}
					return nil, nil
				}
				x.lists[at] = []string{release + "|6000"}
				x.search(t, nil)
				if st := x.slot(t); (st == mediafiles.SlotChosen) == other {
					t.Errorf("%s at %q, another film %v: the Slot is %s", release, at, other, st)
				}
			}
		}
	}
}

// A Release that waits out its time stays held when films cannot be looked up
// at the next feed check, and is let go when another film turns out to exist.
func TestOtherYear_HeldKept(t *testing.T) {
	for _, down := range []bool{true, false} {
		x := newOtherYear(t)
		waitMinutes(t, x.fixture, 600)
		x.lists[askBefore] = []string{yearBefore + "|6000"}
		x.search(t, nil)
		if st := x.slot(t); st != mediafiles.SlotHeld {
			t.Fatalf("after the search the Slot is %s", st)
		}
		if down {
			x.films, x.err = nil, errors.New("down")
		} else {
			x.films = append(x.films, film("900", "Glass Orchard", 1970))
		}
		x.feed(t, "Glass.Orchard.1971.480p.DVDRip.x264-OXBOW")
		r := relByName(t, x.fixture, yearBefore)
		if (r.State == "held") != down {
			t.Errorf("down %v: the Release is %s %v", down, r.State, reasonCodes(r))
		}
	}
}

// A name is read in every way releases write it: one shown with an apostrophe
// or an umlaut is not taken for a name that is not shown.
func TestMayBeCalled(t *testing.T) {
	for _, c := range []struct {
		film, name string
		want       bool
	}{
		{"Orchard's Eleven", "Orchards Eleven", true},
		{"The Making of Orchard's Eleven", "Orchards Eleven", false},
		{"The Making of Orchard's Eleven", "Orchard s Eleven", false},
		{"Der Müller von nebenan", "Mueller", false},
		{"Dr. Orchard or: How I Learned to Prune", "Dr Orchard", true},
		{"Orchard \u2014 A Life", "Orchard", true},
		{"Orchard 2", "Orchard", false},
		{"Winter Harvest", "Orchard", true},
	} {
		if got := mayBeCalled(film("900", c.film, 1970), c.name); got != c.want {
			t.Errorf("%q for %q: %v", c.film, c.name, got)
		}
	}
}
