package discover

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/startup"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
	engine "github.com/HolyArrs/holyarrs/app/backend/internal/suggest"
)

func makeExploreItems(prefix int, count int) []engine.Item {
	items := make([]engine.Item, 0, count)
	for i := range count {
		items = append(items, engine.Item{
			Kind:   "movie",
			TMDBID: strconv.Itoa(prefix + i),
			Name:   "Film " + strconv.Itoa(prefix+i),
		})
	}
	return items
}

// TestExploreHeadAndTailDoNotWaitForWriteLockWithRowTitleStats verifies that
// GET /api/v1/explore/head and /api/v1/explore/tail return immediately even
// when row_title_stats is enabled and SQLite's writer lock is held, that both
// row and layer "shown" counts persist asynchronously once released, and that
// POST /api/v1/explore/counts remains synchronous.
func TestExploreHeadAndTailDoNotWaitForWriteLockWithRowTitleStats(t *testing.T) {
	startup.RegisterHeldFeatures()
	t.Setenv("HOLYARRS_FLAGS", startup.RowTitleStats)

	s := homeStore(t)
	ctx := context.Background()
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	day := engine.Day(now)

	h := testHandlers(s, metadata.Lab())
	h.Explore.Clock = func() time.Time { return now }
	h.CardFresh = func(context.Context, metadata.DiscoverItem, int64) (*engine.Fresh, error) { return nil, nil }
	h.FillTrailerKeys = func(*http.Request, []ItemView) {}
	h.FillCardArt = func(*http.Request, []ItemView) {}

	pool := engine.Pool{
		Version: engine.PoolVersion,
		Member:  1,
		Switch:  "all",
		Date:    day,
		Built:   now,
	}
	rawPool, err := json.Marshal(pool)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO users (id, created_at, created_by, updated_at, updated_by, name, role, state, password_hash) VALUES (1, 't', '{}', 't', '{}', 'owner', 'owner', 'active', 'x')`); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO explore_pool (member_id, type_switch, day, built_at, stale, due, pool) VALUES (?, ?, ?, ?, 0, NULL, ?)`,
			1, "all", day, database.FormatTime(now), string(rawPool))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	h.Explore.KeepPage("1|all|", ExplorePage{
		At:    now,
		Built: now,
		Page: engine.Page{
			Head: []engine.Row{
				{ID: "h1", Type: engine.TypeTrending, Title: "Trending", Items: makeExploreItems(100, 12)},
				{ID: "h2", Type: engine.TypeGenre, Genre: "Drama", Title: "Drama", Layer: engine.LayerPlain, Items: makeExploreItems(200, 12)},
			},
			Tail: []engine.Row{
				{ID: "t1", Type: engine.TypeGenre, Genre: "Comedy", Title: "Comedy", Layer: engine.LayerPlain, Items: makeExploreItems(300, 12)},
			},
		},
	})

	// Warm the page and record today's templates so TitleExplore won't need to write.
	warmReq := httptest.NewRequest("GET", "/api/v1/explore/head?type=all", nil)
	if _, _, err := h.ExplorePageFor(ctx, warmReq, 1, "all"); err != nil {
		t.Fatalf("warm ExplorePageFor: %v", err)
	}
	// Reset counts written by anything prior.
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM explore_counts`); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM explore_title_counts`); err != nil {
			return err
		}
		return nil
	}); err != nil {
		t.Fatalf("clear counts: %v", err)
	}

	// Hold the single writer lock open.
	writeEntered := make(chan struct{})
	releaseWrite := make(chan struct{})
	writeDone := make(chan error, 1)
	go func() {
		writeDone <- s.Write(ctx, func(tx *sql.Tx) error {
			close(writeEntered)
			<-releaseWrite
			return nil
		})
	}()
	<-writeEntered

	assertFast200 := func(name string, fn http.HandlerFunc, target string) {
		t.Helper()
		done := make(chan int, 1)
		go func() {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest("GET", target, nil)
			fn(rec, req)
			done <- rec.Code
		}()
		select {
		case code := <-done:
			if code != http.StatusOK {
				t.Fatalf("%s status = %d, want 200", name, code)
			}
		case <-time.After(1 * time.Second):
			close(releaseWrite)
			t.Fatalf("%s blocked waiting for SQLite write lock", name)
		}
	}

	assertFast200("exploreHead", h.exploreHead, "/api/v1/explore/head?type=all")
	assertFast200("exploreTail", h.exploreTail, "/api/v1/explore/tail?type=all&page=0")

	close(releaseWrite)
	if err := <-writeDone; err != nil {
		t.Fatalf("write lock holder failed: %v", err)
	}

	// Both row counts and layer counts must persist asynchronously after release.
	deadline := time.Now().Add(2 * time.Second)
	for {
		rows, rerr := accounts.RowTotals(ctx, s.Read(), day)
		layers, lerr := accounts.LayerTotals(ctx, s.Read(), day)
		rowShown, layerShown := 0, 0
		for _, r := range rows {
			rowShown += r.Shown
		}
		for _, l := range layers {
			layerShown += l.Shown
		}
		if rerr == nil && lerr == nil && rowShown > 0 && layerShown > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("async counts did not persist: rows=%+v (err=%v) layers=%+v (err=%v)", rows, rerr, layers, lerr)
		}
		time.Sleep(15 * time.Millisecond)
	}

	// POST /api/v1/explore/counts stays synchronous.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/v1/explore/counts", strings.NewReader(`{"row_type":"trending","event":"open","title_layer":"plain"}`))
	h.exploreCounts(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("exploreCounts status = %d, want 204: %s", rec.Code, rec.Body.String())
	}
	layers, err := accounts.LayerTotals(ctx, s.Read(), day)
	if err != nil {
		t.Fatal(err)
	}
	opens := 0
	for _, l := range layers {
		if l.Layer == engine.LayerPlain {
			opens += l.Opens
		}
	}
	if opens != 1 {
		t.Fatalf("sync plain layer opens = %d, want 1", opens)
	}
}
