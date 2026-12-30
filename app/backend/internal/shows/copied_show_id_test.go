package shows

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// The show page and History keep the stored names of a show whose TMDB id is
// copied from its TVDB or TVmaze id, also when its details come from TMDB.
func TestShowPageAndHistoryCopiedID(t *testing.T) {
	_, s, _, _ := addShowService(t)
	ti := seedShow(t, s, labShow("tmdb", "100"), "all")
	ctx := context.Background()
	var item int64
	if err := s.Read().QueryRow(`SELECT id FROM items WHERE title_id = ? AND json_extract(numbers, '$.season') = 1
		AND json_extract(numbers, '$.episode') = 1`, ti.ID).Scan(&item); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	(&EpisodeHandlers{Store: s, Metadata: &germanText{failSeason: -1}, Trim: func(context.Context, map[int64][]EpisodeSlot) {},
		TitleID: func(http.ResponseWriter, *http.Request) (mediafiles.Title, bool) {
			var x mediafiles.Title
			err := mediafiles.LoadTitle(ctx, s.Read(), ti.ID, &x)
			return x, err == nil
		}}).Routes(mux)
	for _, c := range []struct {
		ids    string
		copied bool
	}{
		{`{"tmdb":"100","tvdb":"100"}`, true},
		{`{"tmdb":"100","tvmaze":"100"}`, true},
		{`{"tmdb":"100","tvdb":"200"}`, false},
	} {
		if err := s.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE titles SET source_ids = ? WHERE id = ?", c.ids, ti.ID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("GET", fmt.Sprintf("/api/v1/titles/%d/episodes", ti.ID), nil)
		r.Header.Set("X-HolyArrs-Language", "de")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "Folge eins") == c.copied {
			t.Errorf("%s: show page %d %s", c.ids, w.Code, w.Body)
		}
		p, err := LoadEventPage(ctx, s.Read(), []domain.Event{{TitleID: &ti.ID, Data: map[string]any{"item_id": float64(item)}}})
		if err != nil {
			t.Fatal(err)
		}
		p.localizeTitles(ctx, &germanText{failSeason: -1}, "de")
		title, episode := "Die Serie", "Folge eins"
		if c.copied {
			title, episode = "Lab Show", "Pilot"
		}
		if got := p.titles[ti.ID].name; got != title || p.items[item].Name != episode {
			t.Errorf("%s: History %q %q, want %q %q", c.ids, got, p.items[item].Name, title, episode)
		}
	}
}
