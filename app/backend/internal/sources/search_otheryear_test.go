package sources

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// otherYearRig is a wanted movie, Glass Orchard (1971), with one Source that
// answers a search by words with what lists holds for the words.
type otherYearRig struct {
	fixture
	ts    *tvServer
	s     *Searcher
	lists map[string][]string
	films []metadata.Movie
	err   error
}

func newOtherYear(t *testing.T) *otherYearRig {
	t.Helper()
	x := &otherYearRig{lists: map[string][]string{}, films: []metadata.Movie{film("500", "Glass Orchard", 1971)}}
	x.ts = &tvServer{answer: func(q url.Values) []string { return x.lists[q.Get("q")] }}
	x.fixture = seed(t, x.ts.start(t))
	exec(t, x.fixture, `UPDATE titles SET name = 'Glass Orchard', sort_name = 'glass orchard', year = 1971, original_language = 'en', source_ids = '{"imdb":"tt0500500","tmdb":"500"}'`)
	x.s = &Searcher{Store: x.fixture.s, SearchMovies: func(context.Context, string, int) ([]metadata.Movie, error) { return x.films, x.err }}
	return x
}

func film(tmdb, name string, year int) metadata.Movie {
	return metadata.Movie{Name: name, Year: year, IDs: map[string]string{"tmdb": tmdb}}
}

// search runs one search of the movie and gives the words it was asked by.
func (x *otherYearRig) search(t *testing.T, params map[string]any) (asked []string) {
	t.Helper()
	n := len(x.ts.queries)
	j := runKind(t, x.fixture, x.s, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: x.slotID}, params)
	if j.State != "done" {
		t.Fatalf("job %s %+v", j.State, j.Error)
	}
	for _, q := range x.ts.queries[n:] {
		if q.Has("q") {
			asked = append(asked, q.Get("q"))
		}
	}
	return asked
}

func (x *otherYearRig) slot(t *testing.T) mediafiles.SlotState {
	t.Helper()
	var sl mediafiles.Slot
	if err := database.Get(context.Background(), x.fixture.s.Read(), "slots", x.slotID, &sl); err != nil {
		t.Fatal(err)
	}
	return sl.State
}

func (x *otherYearRig) stored(t *testing.T, name string) bool {
	t.Helper()
	rs, err := database.Select[domain.Release](context.Background(), x.fixture.s.Read(), "releases", "name = ?", name)
	if err != nil {
		t.Fatal(err)
	}
	return len(rs) > 0
}

func (x *otherYearRig) addMovie(t *testing.T, name string, year int) {
	t.Helper()
	err := x.fixture.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := database.Insert(tx, "titles", &mediafiles.Title{Kind: "movie", GateDriver: "none", Name: name, SortName: name, Year: &year,
			Aliases: []string{}, SourceIDs: map[string]string{"tmdb": "900"}, MetadataSource: "local", NewPartsPolicy: "all", ReleaseGate: "released",
			MusicTypes: []string{}, WhyAdded: "by_hand", Artwork: []string{}, Status: "released", State: "active"}, domain.System)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

const (
	askOwn    = "Glass Orchard 1971"
	askBefore = "Glass Orchard 1970"
	askAfter  = "Glass Orchard 1972"
)

// A movie nothing is found for is asked again under the year before, then the
// year after. What that finds is taken only when its name carries a year one
// off the movie's and no other film can be meant.
func TestOtherYear(t *testing.T) {
	both := []string{askOwn, askBefore, askAfter}
	for _, c := range []struct {
		name, at, release string
		hand              bool // tried in a search by hand too
		set               func(*testing.T, *otherYearRig)
		asked             []string
		chosen, stored    bool
	}{
		{"the year before", askBefore, "Glass.Orchard.1970.1080p.BluRay.x264-QUILL", true, nil, both[:2], true, true},
		{"the year after", askAfter, "Glass.Orchard.1972.1080p.BluRay.x264-QUILL", true, nil, both, true, true},
		{"found by the normal search", askOwn, "Glass.Orchard.1971.1080p.BluRay.x264-QUILL", true, nil, both[:1], true, true},
		{"another year from the normal search", askOwn, "Glass.Orchard.1970.1080p.BluRay.x264-QUILL", false, nil, both[:1], true, true},
		{"nothing anywhere", "", "", false, nil, both, false, false},
		{"a remake", askBefore, "Glass.Orchard.1994.1080p.BluRay.x264-QUILL", false, nil, both, false, false},
		{"two years off", askBefore, "Glass.Orchard.1969.1080p.BluRay.x264-QUILL", false, nil, both, false, false},
		{"no year in the name", askBefore, "Glass.Orchard.1080p.BluRay.x264-QUILL", true, nil, both, false, false},
		{"a sequel", askAfter, "Glass.Orchard.2.1972.1080p.BluRay.x264-QUILL", false, nil, both, false, true},
		{"a longer name", askBefore, "Glass.Orchard.Returns.1970.1080p.BluRay.x264-QUILL", false, nil, both, false, true},
		{"another film of that name and year", askBefore, "Glass.Orchard.1970.1080p.BluRay.x264-QUILL", true, func(_ *testing.T, x *otherYearRig) {
			x.films = append(x.films, film("900", "Glass Orchard", 1970))
		}, both, false, true},
		{"another film as near to that year", askBefore, "Glass.Orchard.1970.1080p.BluRay.x264-QUILL", false, func(_ *testing.T, x *otherYearRig) {
			x.films = append(x.films, film("900", "The Glass Orchard", 1969))
		}, both, false, true},
		{"another film of a far year", askBefore, "Glass.Orchard.1970.1080p.BluRay.x264-QUILL", false, func(_ *testing.T, x *otherYearRig) {
			x.films = append(x.films, film("900", "Glass Orchard", 1994), film("901", "Glass Orchard Two", 1970))
		}, both[:2], true, true},
		{"another film in the library", askBefore, "Glass.Orchard.1970.1080p.BluRay.x264-QUILL", false, func(t *testing.T, x *otherYearRig) {
			x.addMovie(t, "Glass Orchard", 1970)
		}, both, false, true},
		{"another film's original name", askBefore, "Glass.Orchard.1970.1080p.BluRay.x264-QUILL", false, func(_ *testing.T, x *otherYearRig) {
			o := film("900", "The Greenhouse", 1970)
			o.OtherNames = []string{"Glass Orchard"}
			x.films = append(x.films, o)
		}, both, false, true},
		{"more films than one lookup gives", askBefore, "Glass.Orchard.1970.1080p.BluRay.x264-QUILL", false, func(_ *testing.T, x *otherYearRig) {
			for i := range filmsPage - 1 {
				x.films = append(x.films, film(fmt.Sprint(1000+i), "Glass Orchard", 1980+i))
			}
		}, both, false, true},
		{"another film with no year known", askBefore, "Glass.Orchard.1970.1080p.BluRay.x264-QUILL", false, func(_ *testing.T, x *otherYearRig) {
			x.films = append(x.films, film("900", "Glass Orchard", 0))
		}, both, false, true},
		{"the movie itself not looked up", askBefore, "Glass.Orchard.1970.1080p.BluRay.x264-QUILL", false, func(_ *testing.T, x *otherYearRig) {
			x.films = nil
		}, both, false, true},
		{"films not looked up", askBefore, "Glass.Orchard.1970.1080p.BluRay.x264-QUILL", false, func(_ *testing.T, x *otherYearRig) {
			x.films, x.err = nil, errors.New("down")
		}, both, false, true},
	} {
		for _, by := range []struct {
			name   string
			params map[string]any
		}{{"automatic", nil}, {"by hand", map[string]any{"by_hand": true}}} {
			if by.params != nil && !c.hand {
				continue
			}
			t.Run(c.name+"/"+by.name, func(t *testing.T) {
				x := newOtherYear(t)
				if c.at != "" {
					x.lists[c.at] = []string{c.release + "|6000"}
				}
				if c.set != nil {
					c.set(t, x)
				}
				if got := x.search(t, by.params); !slices.Equal(got, c.asked) {
					t.Errorf("asked %q, want %q", got, c.asked)
				}
				if st := x.slot(t); (st == mediafiles.SlotChosen) != c.chosen {
					t.Errorf("the Slot is %s", st)
				}
				if got := c.release != "" && x.stored(t, c.release); got != c.stored {
					t.Errorf("stored %v, want %v", got, c.stored)
				}
			})
		}
	}
}

// A person's list shows a release found under another year, and one another
// film may own is there to pick by hand.
func TestOtherYear_List(t *testing.T) {
	const name = "Glass.Orchard.1970.1080p.BluRay.x264-QUILL"
	for _, shared := range []bool{false, true} {
		x := newOtherYear(t)
		x.lists[askBefore] = []string{name + "|6000"}
		if shared {
			x.films = append(x.films, film("900", "Glass Orchard", 1970))
		}
		x.search(t, map[string]any{"by_hand": true, "choose": false})
		r := relByName(t, x.fixture, name)
		if got := slices.Contains(reasonCodes(r), "match.needs_hand_pick:fail"); got != shared || x.slot(t) != mediafiles.SlotWanted {
			t.Errorf("shared %v: %v, the Slot is %s", shared, reasonCodes(r), x.slot(t))
		}
	}
}

// HolyArrs asks each year by itself once a week; a person's list does not use
// that up, a search by hand always asks, and a corrected year asks both again,
// one of them the same as before.
func TestOtherYear_OnceAWeek(t *testing.T) {
	x := newOtherYear(t)
	for i, c := range []struct {
		params map[string]any
		year   int
		asks   int
	}{
		{map[string]any{"by_hand": true, "choose": false}, 1971, 3}, {nil, 1971, 3}, {nil, 1971, 1},
		{map[string]any{"by_hand": true}, 1971, 3}, {nil, 1973, 3}, {nil, 1973, 1},
	} {
		exec(t, x.fixture, `UPDATE titles SET year = ?`, c.year)
		if got := x.search(t, c.params); len(got) != c.asks {
			t.Fatalf("search %d: want %d asks by words, got %q", i+1, c.asks, got)
		}
	}
}

// A movie with a copy, one not out yet, a search for typed words and one with
// no metadata to tell films apart ask no other year.
func TestOtherYear_NotAsked(t *testing.T) {
	x := newOtherYear(t)
	exec(t, x.fixture, `UPDATE slots SET state = 'not_out_yet'`)
	if got := x.search(t, map[string]any{"by_hand": true}); !slices.Equal(got, []string{askOwn}) {
		t.Errorf("not out yet: asked %q", got)
	}
	x = newOtherYear(t)
	withFile := showFix{fixture: x.fixture}
	if err := x.fixture.s.Read().QueryRow("SELECT version_id FROM slots WHERE id = ?", x.slotID).Scan(&withFile.verID); err != nil {
		t.Fatal(err)
	}
	addFile(t, withFile, x.slotID, "Glass.Orchard.1971.720p.HDTV.x264-OXBOW")
	exec(t, x.fixture, `UPDATE slots SET state = 'better_wanted'`)
	if got := x.search(t, nil); !slices.Equal(got, []string{askOwn}) {
		t.Errorf("with a copy: asked %q", got)
	}
	x = newOtherYear(t)
	if got := x.search(t, map[string]any{"by_hand": true, "words": "orchard film"}); !slices.Equal(got, []string{"orchard film"}) {
		t.Errorf("typed words: asked %q", got)
	}
	x = newOtherYear(t)
	x.s.SearchMovies = nil
	if got := x.search(t, nil); !slices.Equal(got, []string{askOwn}) {
		t.Errorf("no metadata: asked %q", got)
	}
}

// A Source gets two requests a year at most, however many names a film has,
// and one when the movie's own name finds something there.
func TestOtherYear_OtherName(t *testing.T) {
	old := mediafiles.TitleNamer
	t.Cleanup(func() { mediafiles.TitleNamer = old })
	mediafiles.TitleNamer = func(_, _, lang string) string {
		return map[string]string{"original": "Frutteto di vetro", "fr": "Le verger de verre", "de": "Der Glasgarten"}[lang]
	}
	normal := []string{askOwn, "frutteto di vetro 1971"}
	extra := []string{askBefore, "frutteto di vetro 1970", askAfter, "frutteto di vetro 1972"}
	for _, c := range []struct {
		at, release string
		asked       []string
	}{
		{"", "", extra},
		{"frutteto di vetro 1970", "Frutteto.di.vetro.1970.1080p.BluRay.x264-QUILL", extra[:2]},
		{askBefore, "Glass.Orchard.1970.1080p.BluRay.x264-QUILL", extra[:1]},
	} {
		x := newOtherYear(t)
		exec(t, x.fixture, `UPDATE titles SET original_language = 'it', aliases = '["Frutteto di vetro","Le verger de verre","Der Glasgarten"]'`)
		if c.at != "" {
			x.lists[c.at] = []string{c.release + "|6000"}
		}
		if got := x.search(t, nil); !slices.Equal(got, append(slices.Clone(normal), c.asked...)) {
			t.Errorf("%q: asked %q", c.at, got)
		}
		if st := x.slot(t); (st == mediafiles.SlotChosen) != (c.release != "") {
			t.Errorf("%q: the Slot is %s", c.at, st)
		}
	}
}

// After a failed Download the last search's Releases are judged again: one
// another film may own is still not taken.
func TestOtherYear_JudgedAgain(t *testing.T) {
	const name = "Glass.Orchard.1970.1080p.BluRay.x264-QUILL"
	x := newOtherYear(t)
	x.lists[askBefore] = []string{name + "|6000"}
	x.films = append(x.films, film("900", "Glass Orchard", 1970))
	x.search(t, nil)
	x.lists = nil
	exec(t, x.fixture, `UPDATE slots SET state = 'failed'`)
	x.search(t, map[string]any{reuseParam: true})
	if r := relByName(t, x.fixture, name); r.State == "chosen" || x.slot(t) == mediafiles.SlotChosen {
		t.Fatalf("taken after a failed Download: %s %v", r.State, reasonCodes(r))
	}
}

// The id a Source gave is kept with the Release: one that is another film's is
// still not taken when it is judged again after a failed Download, whichever
// year it carries and whichever search found it.
func TestOtherYear_JudgedAgainKeepsID(t *testing.T) {
	for _, c := range []struct {
		at, wrong string
		marked    bool
	}{
		{askBefore, "Glass.Orchard.1970.1080p.WEB-DL.x264-OXBOW", true},
		{askBefore, "The.Glass.Orchard.1971.1080p.WEB-DL.x264-OXBOW", false},
		{askOwn, "The.Glass.Orchard.1971.1080p.WEB-DL.x264-OXBOW", false},
	} {
		t.Run(c.at+"/"+c.wrong, func(t *testing.T) { judgedAgainKeepsID(t, c.at, c.wrong, c.marked) })
	}
}

func judgedAgainKeepsID(t *testing.T, at, wrong string, marked bool) {
	const good = "Glass.Orchard.1970.1080p.BluRay.x264-QUILL"
	list := true
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("t") == "caps" {
			_, _ = w.Write([]byte(tvCaps))
			return
		}
		items := ""
		for i, it := range [][3]string{{good, "", askBefore}, {wrong, `<torznab:attr name="tmdbid" value="900"/><torznab:attr name="imdb" value="0900900"/>`, at}} {
			if list && q.Get("q") == it[2] {
				items += fmt.Sprintf(`<item><title>%s</title><enclosure url="http://src/%d.torrent" length="6291456000" type="application/x-bittorrent"/><torznab:attr name="seeders" value="50"/>%s</item>`, it[0], i, it[1])
			}
		}
		_, _ = w.Write([]byte(`<rss xmlns:torznab="http://torznab.com/schemas/2015/feed"><channel>` + items + `</channel></rss>`))
	})
	x := newOtherYear(t)
	exec(t, x.fixture, `UPDATE sources SET url = ?`, srv.URL+"/api")
	exec(t, x.fixture, `UPDATE titles SET cinema_date = '1971-03-21T00:00:00.000Z'`)
	x.search(t, nil)
	if r := relByName(t, x.fixture, good); r.State != "chosen" {
		t.Fatalf("%s: %s %v", good, r.State, reasonCodes(r))
	}
	list = false
	exec(t, x.fixture, `UPDATE releases SET state = 'turned_down' WHERE name = ?`, good)
	exec(t, x.fixture, `UPDATE slots SET state = 'failed'`)
	x.search(t, map[string]any{reuseParam: true})
	r := relByName(t, x.fixture, wrong)
	if r.State == "chosen" || x.slot(t) == mediafiles.SlotChosen {
		t.Fatalf("taken after a failed Download: %s %v", r.State, reasonCodes(r))
	}
	var it Item
	if it.readStored(r.Parsed, domain.Source{}); it.OtherYear != marked || it.TMDb != 900 || it.IMDb != "900900" {
		t.Errorf("read back %+v", it)
	}
}

// While films cannot be looked up, each name is tried once in a
// search, and the next automatic search asks the Sources again.
func TestOtherYear_LookupDown(t *testing.T) {
	x := newOtherYear(t)
	x.lists[askBefore] = []string{"Glass.Orchard.1970.1080p.BluRay.x264-QUILL|6000", "Glass.Orchard.1970.720p.BluRay.x264-OXBOW|5000"}
	x.lists[askAfter] = []string{"Glass.Orchard.1972.1080p.BluRay.x264-QUILL|6000"}
	tries := 0
	x.s.SearchMovies = func(context.Context, string, int) ([]metadata.Movie, error) { tries++; return x.films, x.err }
	x.err = errors.New("down")
	if x.search(t, nil); tries != 1 || x.slot(t) == mediafiles.SlotChosen {
		t.Fatalf("%d lookups, want 1; the Slot is %s", tries, x.slot(t))
	}
	x.err = nil
	if got := x.search(t, nil); !slices.Equal(got, []string{askOwn, askBefore}) || x.slot(t) != mediafiles.SlotChosen {
		t.Fatalf("next search asked %q, the Slot is %s", got, x.slot(t))
	}
}

// The id a Source gives settles whose the release is.
func TestOtherYearFilm_SourceID(t *testing.T) {
	year := 1971
	ti := mediafiles.Title{Kind: "movie", Name: "Glass Orchard", Year: &year, SourceIDs: map[string]string{"tmdb": "500"}}
	p := releasename.Parse("Glass.Orchard.1970.1080p.BluRay.x264-QUILL", releasename.Hints{})
	m := mediafiles.MatchRelease(p, []mediafiles.TitleRef{{Name: ti.Name, Year: year}})
	s := &Searcher{SearchMovies: func(context.Context, string, int) ([]metadata.Movie, error) {
		return []metadata.Movie{film("900", "Glass Orchard", 1970)}, nil
	}}
	for id, want := range map[int]releasename.Conf{0: releasename.Guess, 500: releasename.Likely, 900: releasename.Unknown} {
		got := s.otherYearFilm(context.Background(), map[string]filmLookup{}, ti, Item{TMDb: id, OtherYear: true}, p, m, nil, true)
		if got.Conf != want || (got.Title == nil) != (id == 900) {
			t.Errorf("id %d: %v %s", id, got.Conf, got.Detail)
		}
	}
}

// The year after is not asked while it is still to come.
func TestOtherYearQueries_YearToCome(t *testing.T) {
	s := &Searcher{SearchMovies: func(context.Context, string, int) ([]metadata.Movie, error) { return nil, nil }}
	ti := mediafiles.Title{Kind: "movie", SourceIDs: map[string]string{"tmdb": "500"}}
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	for year, want := range map[int][]int{2025: {2024, 2026}, 2026: {2025}, 0: nil} {
		var got []int
		for _, q := range s.otherYearQueries(ti, Query{Title: "Glass Orchard", Year: year, IMDb: "tt1", TMDb: 500}, now) {
			if got = append(got, q.Year); q.IMDb != "" || q.TMDb != 0 {
				t.Errorf("%d: asked by id", year)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%d: asked %v, want %v", year, got, want)
		}
	}
}

// A built-in site that is sent no year, and any Source near its limit, is left out.
func TestOtherYear_SourceLeftOut(t *testing.T) {
	q := Query{Title: "Glass Orchard", Year: 1970, byName: true}
	for site, want := range map[string]bool{"thepiratebay": true, "knaben": true, "unit3d": true, "nyaa": false, "bigfangroup": false} {
		if got := siteAsksYear(site); got != want {
			t.Errorf("%s: %v", site, got)
		}
	}
	full := New(Config{Format: "torznab", PerWindow: 10, Window: time.Hour})
	for range 3 {
		full.hits = append(full.hits, time.Now())
	}
	for name, c := range map[string]*Client{"no year": New(Config{Format: "site", Site: "bigfangroup"}), "near its limit": full} {
		if _, _, err := c.search(context.Background(), q); !errors.Is(err, errNotAsked) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
