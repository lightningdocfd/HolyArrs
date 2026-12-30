package discover

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
	engine "github.com/HolyArrs/holyarrs/app/backend/internal/suggest"
)

// firstVisit is a member's Explore before any title was kept today. The
// returned clock may be moved.
func firstVisit(t *testing.T) (*Handlers, *database.Store, *time.Time) {
	t.Helper()
	s := homeStore(t)
	now := time.Date(2026, 6, 15, 9, 0, 0, 0, time.UTC)
	h := testHandlers(s, metadata.Lab())
	h.Explore.Clock = func() time.Time { return now }
	h.CardFresh = func(context.Context, metadata.DiscoverItem, int64) (*engine.Fresh, error) { return nil, nil }
	h.FillTrailerKeys = func(*http.Request, []ItemView) {}
	h.FillCardArt = func(*http.Request, []ItemView) {}
	raw, err := json.Marshal(engine.Pool{Version: engine.PoolVersion, Member: 1, Switch: "all", Date: engine.Day(now), Built: now})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO users (id, created_at, created_by, updated_at, updated_by, name, role, state, password_hash) VALUES (1, 't', '{}', 't', '{}', 'owner', 'owner', 'active', 'x')`); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO explore_pool (member_id, type_switch, day, built_at, stale, due, pool) VALUES (1, 'all', ?, ?, 0, NULL, ?)`,
			engine.Day(now), database.FormatTime(now), string(raw))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	row := func(id, genre string, from int) engine.Row {
		items := makeExploreItems(from, 12)
		for i := range items {
			items[i].Genres = []string{genre}
		}
		return engine.Row{ID: id, Type: engine.TypeGenre, Genre: genre, Title: genre, Items: items}
	}
	h.Explore.KeepPage("1|all|UTC", ExplorePage{At: now, Built: now, Page: engine.Page{
		Head: []engine.Row{row("h1", "Drama", 100)},
		Tail: []engine.Row{row("t1", "Comedy", 200), row("t2", "Crime", 300)},
	}})
	return h, s, &now
}

// exploreRowTitles asks for a page the way the app does and returns its row titles.
func exploreRowTitles(t *testing.T, fn http.HandlerFunc, target string) []string {
	t.Helper()
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn(rec, httptest.NewRequest("GET", target, nil))
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatalf("%s waited for another write", target)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("%s = %d: %s", target, rec.Code, rec.Body)
	}
	var got struct{ Head, Rows []ExploreRowView }
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, r := range append(got.Head, got.Rows...) {
		out = append(out, r.Title)
	}
	if len(out) == 0 {
		t.Fatalf("%s has no rows", target)
	}
	return out
}

const (
	exploreHeadURL = "/api/v1/explore/head?type=all&tz=UTC"
	exploreTailURL = "/api/v1/explore/tail?type=all&page=0&tz=UTC"
)

// The day's first visit must open while another write runs, show the same
// titles on every ask, and keep them for the rest of the day afterwards.
func TestExploreFirstVisitDoesNotWaitToKeepTitles(t *testing.T) {
	h, s, now := firstVisit(t)
	entered, release := make(chan struct{}), make(chan struct{})
	held := make(chan error, 1)
	go func() {
		held <- s.Write(context.Background(), func(*sql.Tx) error { close(entered); <-release; return nil })
	}()
	<-entered
	letGo := sync.OnceFunc(func() { close(release) })
	defer letGo()

	head, tail := exploreRowTitles(t, h.exploreHead, exploreHeadURL), exploreRowTitles(t, h.exploreTail, exploreTailURL)
	if again := exploreRowTitles(t, h.exploreHead, exploreHeadURL); !slices.Equal(again, head) {
		t.Fatalf("titles changed before they were kept: %q, then %q", head, again)
	}
	letGo()
	if err := <-held; err != nil {
		t.Fatal(err)
	}
	kept := 0
	for end := time.Now().Add(3 * time.Second); kept != 3 && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if err := s.Read().QueryRow(`SELECT COUNT(*) FROM explore_titles WHERE member_id = 1 AND day = '2026-06-15'`).Scan(&kept); err != nil {
			t.Fatal(err)
		}
	}
	if kept != 3 {
		t.Fatalf("%d titles kept, want 3", kept)
	}

	// Later the same day the page is put together again; the titles stay.
	pg, _ := h.Explore.Page("1|all|UTC")
	*now = now.Add(5 * time.Minute)
	pg.At = *now
	h.Explore.KeepPage("1|all|UTC", pg)
	if got := exploreRowTitles(t, h.exploreHead, exploreHeadURL); !slices.Equal(got, head) {
		t.Fatalf("head titles = %q, want %q", got, head)
	}
	if got := exploreRowTitles(t, h.exploreTail, exploreTailURL); !slices.Equal(got, tail) {
		t.Fatalf("tail titles = %q, want %q", got, tail)
	}
}

// Titles that cannot be kept never cost the member the page.
func TestExploreOpensWhenTitlesCannotBeKept(t *testing.T) {
	h, s, _ := firstVisit(t)
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`CREATE TRIGGER no_titles BEFORE INSERT ON explore_titles BEGIN SELECT RAISE(ABORT, 'disk full'); END`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	exploreRowTitles(t, h.exploreHead, exploreHeadURL)
	exploreRowTitles(t, h.exploreTail, exploreTailURL)
}
