package discover

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
	engine "github.com/HolyArrs/holyarrs/app/backend/internal/suggest"
)

// copiedCards is a Library with a show whose TMDB id is its TVDB id (501), one
// whose TMDB id is its TVmaze id (502), a show with real ids (503) and a movie
// whose ids happen to match (504). Each show has an episode out two days ago
// and one in 20 days.
type copiedCards struct {
	homeFixture
	h   *Handlers
	ids map[string]int64
	now time.Time
}

func newCopiedCards(t *testing.T) copiedCards {
	t.Helper()
	s := homeStore(t)
	c := copiedCards{homeFixture: homeFixture{t, s}, ids: map[string]int64{}, now: time.Now().UTC()}
	c.h = testHandlers(s, spanishText{metadata.Lab()})
	c.h.CardFresh = func(context.Context, metadata.DiscoverItem, int64) (*engine.Fresh, error) { return nil, nil }
	for i, x := range [][3]string{
		{"movie", "Movie", `{"tmdb":"504","tvdb":"504"}`},
		{"show", "Real", `{"tmdb":"503","tvdb":"9503"}`},
		{"show", "Tvdb copy", `{"tmdb":"501","tvdb":"501"}`},
		{"show", "Tvmaze copy", `{"tmdb":"502","tvmaze":"502"}`},
	} {
		title, v := c.title(x[0], x[1])
		c.ids[x[1]] = title.ID
		// The copies are the newest titles.
		c.exec(`UPDATE titles SET source_ids = ?, genres = '["Drama"]', rating = 'TV-Y', created_at = ? WHERE id = ?`, x[2],
			database.FormatTime(c.now.AddDate(0, 0, i-10)), title.ID)
		if x[0] != "show" {
			continue
		}
		n := 1
		season := c.part(title, "season", &n, "Season 1")
		for e, days := range []int{-2, 20} {
			at := c.now.AddDate(0, 0, days)
			c.item(mediafiles.Item{TitleID: title.ID, PartID: &season, Kind: "episode", AirDate: &at, Numbers: mediafiles.Numbers{Season: homeNum(1), Episode: homeNum(e + 2)}}, v, nil, "wanted")
		}
	}
	return c
}

// cards joins items as one row's cards, for a page in Spanish.
func (c copiedCards) cards(items []engine.Item) map[string]ItemView {
	c.t.Helper()
	r := httptest.NewRequest("GET", "/api/v1/explore/head", nil)
	r.Header.Set("X-HolyArrs-Language", "es")
	views, err := c.h.ExploreViews(r.Context(), r, []engine.Row{{Type: "np_rail", Items: items}})
	if err != nil || len(views) != 1 {
		c.t.Fatalf("views %+v, %v", views, err)
	}
	c.h.rowsText(r, views)
	out, seen := map[string]ItemView{}, map[string]bool{}
	for _, v := range views[0].Items {
		if v.TMDBID == "" || seen[v.TMDBID] {
			c.t.Errorf("card %q has no id of its own: %q", v.Name, v.TMDBID)
		}
		seen[v.TMDBID] = true
		out[v.Name] = v
	}
	return out
}

// libraryCards checks that items, built from the Library, are its three shows'
// own cards: marked, opening their page, and only the real id translated.
func (c copiedCards) libraryCards(items []engine.Item) {
	c.t.Helper()
	got := c.cards(items)
	for card, title := range map[string]string{"Título 503": "Real", "Tvdb copy": "Tvdb copy", "Tvmaze copy": "Tvmaze copy"} {
		v, ok := got[card]
		if !ok || !v.InLibrary || v.TitleID != c.ids[title] {
			c.t.Errorf("no Library card %q for %q: %+v", card, title, got)
		}
	}
	if len(got) != 3 {
		c.t.Errorf("%d cards, want 3", len(got))
	}
}

func TestCopiedIDCardsNewAndPopular(t *testing.T) {
	c := newCopiedCards(t)
	c.exec(`INSERT INTO users (id, name, role, state, created_at, updated_at, created_by, updated_by, password_hash) VALUES (7, 'member', 'member', 'active', 't', 't', '"system"', '"system"', '')`)
	c.exec(`INSERT INTO follows (user_id, title_id, created_at) VALUES (7, ?, 't')`, c.ids["Tvdb copy"])
	h := c.h.newHousehold(context.Background(), 7, c.now, "", "")
	if len(h.episodes) != 3 {
		t.Fatalf("%d episodes", len(h.episodes))
	}
	var shows []engine.Item
	for _, e := range h.episodes {
		shows = append(shows, e.show)
		if !h.owned[e.show.Key()] {
			t.Errorf("%s is not owned", e.show.Name)
		}
		if h.follows[e.show.Key()] != (e.show.Name == "Tvdb copy") {
			t.Errorf("%s: follows %v", e.show.Name, h.follows)
		}
	}
	c.libraryCards(shows)
	for key, want := range map[string]bool{"show:501": false, "show:502": false, "show:503": true, "movie:504": true} {
		if h.owned[key] != want {
			t.Errorf("owned %s = %v", key, !want)
		}
	}
	if h.follows["show:501"] {
		t.Error("the show that has TMDB id 501 counts as followed")
	}

	// The built page keeps all three on the This week rail.
	ResetNewPages()
	r := httptest.NewRequest("GET", "/api/v1/explore/new", nil)
	pg, _ := c.h.NewRows(r.Context(), r, 7, "shows")
	rail, err := c.h.newRailViews(r, pg.Rail)
	if err != nil {
		t.Fatal(err)
	}
	marked := 0
	for _, d := range rail {
		for _, v := range d.Items {
			if v.InLibrary && v.What != "" {
				marked++
			}
		}
	}
	if marked != 3 {
		t.Errorf("%d Library shows on the rail: %+v", marked, rail)
	}
}

// similarAsks records the titles Build asks for similar ones of.
type similarAsks struct{ refs []string }

func (s *similarAsks) List(_ context.Context, q engine.Request) ([]engine.Item, error) {
	if q.List == "similar" {
		s.refs = append(s.refs, q.Kind+":"+q.Ref)
	}
	return nil, nil
}

func TestCopiedIDCardsPool(t *testing.T) {
	c := newCopiedCards(t)
	ctx := context.Background()
	in, err := c.h.Explore.Input(ctx, ExploreMember{ID: 7}, "shows", c.now)
	if err != nil {
		t.Fatal(err)
	}
	c.libraryCards(in.Returning)
	for _, it := range in.Returning {
		if !in.Owned[it.Key()] {
			t.Errorf("%s is not owned", it.Name)
		}
	}
	if in.Owned["show:501"] || in.Owned["show:502"] || !in.Owned["show:503"] || !in.Owned["movie:504"] {
		t.Errorf("owned %v", in.Owned)
	}
	// The copies still count for the member's taste.
	if len(in.Seeds) != 4 {
		t.Errorf("%d seeds", len(in.Seeds))
	}
	in.Switch = "all"
	src := &similarAsks{}
	if _, err := engine.Build(ctx, src, in); err != nil {
		t.Fatal(err)
	}
	slices.Sort(src.refs)
	if !slices.Equal(src.refs, []string{"movie:504", "show:503"}) {
		t.Errorf("similar titles asked for %v", src.refs)
	}
}

func TestCopiedIDIsNoGenreSeedOrTasteLookup(t *testing.T) {
	c := newCopiedCards(t)
	r := httptest.NewRequest("GET", "/api/v1/explore/genre", nil)
	if it, ok := c.h.genreSeed(r.Context(), r, "show", "Drama"); !ok || it.TMDBID != "503" {
		t.Errorf("show seed %+v", it)
	}
	if it, ok := c.h.genreSeed(r.Context(), r, "movie", "Drama"); !ok || it.TMDBID != "504" {
		t.Errorf("movie seed %+v", it)
	}
	refs, err := c.h.stripTasteRefs(r.Context(), 7, false, c.now)
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 4 {
		t.Errorf("%d taste titles", len(refs))
	}
	for _, ref := range refs {
		if ref.tmdbID == "501" || ref.tmdbID == "502" || !slices.Equal(ref.genres, []string{"Drama"}) {
			t.Errorf("taste title %+v", ref)
		}
	}
}

// The cards of the shows that really have those TMDB ids are not the Library's.
func TestCopiedIDDoesNotMarkTheOtherShow(t *testing.T) {
	c := newCopiedCards(t)
	c.exec(`INSERT INTO never_add (kind, name, source_ids, created_at, updated_at, created_by, updated_by) VALUES ('show', 'Never', '{"tmdb":"505","tvdb":"505"}', 't', 't', '"system"', '"system"')`)
	got := c.cards([]engine.Item{{Kind: "show", TMDBID: "501"}, {Kind: "show", TMDBID: "502"}, {Kind: "show", TMDBID: "503"},
		{Kind: "movie", TMDBID: "504"}, {Kind: "show", TMDBID: "505"}})
	for name, title := range map[string]string{"Título 501": "", "Título 502": "", "Título 503": "Real", "Título 504": "Movie", "Título 505": ""} {
		v, ok := got[name]
		if !ok || v.InLibrary != (title != "") || v.TitleID != c.ids[title] {
			t.Errorf("%s: shown %v, %+v", name, ok, v)
		}
	}
}

// A Kid's limit reads a copy's own rating, and never uses it for the other show.
func TestCopiedIDCardsForAKid(t *testing.T) {
	c := newCopiedCards(t)
	c.h.KidMax = func(*http.Request) metadata.View { return metadata.View{Max: "TV-Y"} }
	items, err := ExploreReturning(context.Background(), c.s.Read(), c.now)
	if err != nil {
		t.Fatal(err)
	}
	c.libraryCards(items)
	allow := c.h.Explore.KidAllow(context.Background(), "TV-Y")
	for _, it := range items {
		if !allow(it) {
			t.Errorf("%s is hidden from the pool", it.Name)
		}
	}
	for id, want := range map[string]bool{"501": false, "502": false, "503": true} {
		if _, ok := c.h.LibraryRating(context.Background(), "show", id); ok != want {
			t.Errorf("Library rating for %s: %v", id, ok)
		}
	}
}

// A copy rated over a Kid's limit is hidden, from the pool and from the page.
func TestCopiedIDCardOverAKidsLimit(t *testing.T) {
	c := newCopiedCards(t)
	c.exec(`UPDATE titles SET rating = 'TV-MA' WHERE id = ?`, c.ids["Tvdb copy"])
	items, err := ExploreReturning(context.Background(), c.s.Read(), c.now)
	if err != nil || len(items) != 3 {
		t.Fatalf("%d items, %v", len(items), err)
	}
	c.h.KidMax = func(*http.Request) metadata.View { return metadata.View{Max: "TV-Y"} }
	allow := c.h.Explore.KidAllow(context.Background(), "TV-Y")
	for _, it := range items {
		if allow(it) == (it.Name == "Tvdb copy") {
			t.Errorf("%s: allowed %v", it.Name, allow(it))
		}
	}
	got := c.cards(items)
	if _, shown := got["Tvdb copy"]; shown || len(got) != 2 {
		t.Errorf("cards %+v", got)
	}
}

// A pool stored by an older build still has a copy's TMDB id, so it is not shown.
func TestCopiedIDOldPoolIsNotShown(t *testing.T) {
	for _, x := range []struct {
		version int
		shown   bool
	}{{engine.PoolVersion, true}, {engine.PoolVersion - 1, false}} {
		for _, daysAgo := range []int{0, 1} {
			c := newCopiedCards(t)
			c.h.ServiceTopCache = &ServiceTopCache{}
			ctx := context.Background()
			c.exec(`INSERT INTO users (id, name, role, state, created_at, updated_at, created_by, updated_by, password_hash) VALUES (7, 'member', 'member', 'active', 't', 't', '"system"', '"system"', 'x')`)
			row := engine.Row{ID: "returning", Type: engine.TypeReturning, Title: "Returning"}
			for i := range 12 {
				row.Items = append(row.Items, engine.Item{Kind: "show", TMDBID: strconv.Itoa(501 + i), Name: "Show"})
			}
			day := engine.Day(c.h.Explore.Now().AddDate(0, 0, -daysAgo))
			raw, err := json.Marshal(engine.Pool{Version: x.version, Member: 7, Switch: "shows", Date: day, Rows: []engine.Row{row}, Built: c.now})
			if err != nil {
				t.Fatal(err)
			}
			c.exec(`INSERT INTO explore_pool (member_id, type_switch, day, built_at, pool) VALUES (7, 'shows', ?, 't', ?)`, day, string(raw))
			pg, building, err := c.h.ExplorePageFor(ctx, httptest.NewRequest("GET", "/api/v1/explore/head", nil), 7, "shows")
			if err != nil {
				t.Fatal(err)
			}
			shown := false
			for _, r := range append(slices.Clone(pg.Head), pg.Tail...) {
				shown = shown || slices.ContainsFunc(r.Items, func(it engine.Item) bool { return it.TMDBID == "501" })
			}
			if shown != x.shown {
				t.Errorf("version %d, %d days old: shown %v", x.version, daysAgo, shown)
			}
			if !x.shown && !building {
				t.Errorf("version %d, %d days old: no new pool is asked for", x.version, daysAgo)
			}
		}
	}
}

// Nothing outside is asked about a copy's card, and it goes with its title.
func TestCopiedIDCardLookups(t *testing.T) {
	c := newCopiedCards(t)
	items, err := ExploreReturning(context.Background(), c.s.Read(), c.now)
	if err != nil {
		t.Fatal(err)
	}
	var views []ItemView
	for _, v := range c.cards(items) {
		views = append(views, v)
	}
	var warmed [][2]string
	FillTrailerKeys(httptest.NewRequest("GET", "/", nil), views, false, func(_ string, ts [][2]string) { warmed = ts },
		func(_ context.Context, _, id, _ string) string { return id })
	if !slices.Equal(warmed, [][2]string{{"show", "503"}}) {
		t.Errorf("warmed %v", warmed)
	}
	for _, v := range views {
		if v.TitleID != c.ids["Real"] && v.TrailerKey != "" {
			t.Errorf("%s has trailer %q", v.Name, v.TrailerKey)
		}
	}
	art := &CardArt{Store: func() *database.Store { return c.s }, running: true}
	art.QueueItems(context.Background(), items)
	for _, w := range art.want {
		if w.id != "503" {
			t.Errorf("card picture wanted for %q", w.id)
		}
	}
	if len(art.want) == 0 {
		t.Error("no card picture wanted for the real id")
	}

	c.exec(`UPDATE titles SET state = 'removed' WHERE id = ?`, c.ids["Tvdb copy"])
	if got := c.cards(items); len(got) != 2 {
		t.Errorf("a removed show still has a card: %+v", got)
	}
}
