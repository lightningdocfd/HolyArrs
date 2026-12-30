package sources

import (
	"context"
	"database/sql"
	"net/http"
	"net/url"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

const emptyFeed = `<?xml version="1.0"?><rss version="2.0"><channel><title>lab</title></channel></rss>`

func keepBack(t *testing.T, f fixture, id int64) {
	t.Helper()
	if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE sources SET extra = '{"only_if_empty":"1"}' WHERE id = ?`, id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// #1041: a kept-back Source is asked only when the others give no Release to
// take, or none of them answers.
func TestHandle_KeptBackSource(t *testing.T) {
	cases := []struct {
		name  string
		first http.HandlerFunc
		asked bool
	}{
		{"the others have a Release", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(duneFeed)) }, false},
		{"the others have nothing", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(emptyFeed)) }, true},
		{"the others are down", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusInternalServerError) }, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			first := serve(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Query().Get("t") == "caps" {
					_, _ = w.Write(file(t, "caps.xml"))
					return
				}
				c.first(w, r)
			})
			var kept atomic.Int32
			f := seed(t, first.URL+"/api")
			keepBack(t, f, addSource(t, f.s, "Capped", torznab(t, duneFeed, &kept).URL+"/api", 1, "enabled"))
			sr := &Searcher{Store: f.s}
			var order []string
			sr.onAsk = func(name string) { order = append(order, name) }
			if j := runSearch(t, f, sr); j.State != "done" {
				t.Fatalf("job %+v", j)
			}
			if got := slices.Contains(order, "Capped"); got != c.asked || (kept.Load() > 0) != c.asked || order[0] != "Test" {
				t.Fatalf("asked %v, kept-back hits %d", order, kept.Load())
			}
			var state string
			_ = f.s.Read().QueryRow("SELECT state FROM slots WHERE id = ?", f.slotID).Scan(&state)
			if state != string(mediafiles.SlotChosen) {
				t.Fatalf("slot %s", state)
			}
		})
	}
}

// A season search follows the same rule; a search that only lists Releases for
// a person asks every Source.
func TestSeason_KeptBackSource(t *testing.T) {
	for _, c := range []struct {
		name   string
		first  []string
		params map[string]any
		asked  bool
	}{
		{"a pack from the others", []string{"Copper.Valley.S01.1080p.WEB.H264-A"}, nil, false},
		{"one episode from the others", []string{"Copper.Valley.S01E01.1080p.WEB.H264-A"}, map[string]any{"alone": 0}, false}, // no episode search of its own
		{"nothing from the others", nil, nil, true},
		{"listing for a person", []string{"Copper.Valley.S01.1080p.WEB.H264-A"}, map[string]any{"choose": false, "by_hand": true}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			main := &tvServer{answer: func(url.Values) []string { return c.first }}
			spare := &tvServer{answer: func(url.Values) []string { return []string{"Copper.Valley.S01.1080p.WEB.H264-B"} }}
			f := seedShow(t, main.start(t), nil)
			id := addSource(t, f.s, "Capped", spare.start(t), 1, "enabled")
			if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
				_, err := tx.Exec(`UPDATE sources SET kinds = '["tv"]', categories = '{"tv":[5000]}' WHERE id = ?`, id)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			keepBack(t, f.fixture, id)
			params := map[string]any{"version_id": f.verID}
			for k, v := range c.params {
				params[k] = v
			}
			runKind(t, f.fixture, &Searcher{Store: f.s}, jobs.KindSearchSeason, &domain.Subject{Type: "part", ID: f.parts[1]}, params)
			if got := len(spare.queries) > 0; got != c.asked {
				t.Fatalf("kept-back asked %v, queries %v", got, spare.queries)
			}
		})
	}
}

// An album search follows the same rule.
func TestAlbum_KeptBackSource(t *testing.T) {
	for _, c := range []struct {
		name  string
		first []string
		asked bool
	}{
		{"the others have the album", []string{flac}, false},
		{"the others have nothing", nil, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			main := &musicServer{answer: func(url.Values) []string { return c.first }}
			spare := &musicServer{answer: func(url.Values) []string { return []string{flac} }}
			f := seedArtist(t, main.start(t))
			id := addSource(t, f.s, "Capped", spare.start(t), 1, "enabled")
			if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
				_, err := tx.Exec(`UPDATE sources SET kinds = '["music"]', categories = '{"music":[3000]}' WHERE id = ?`, id)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			keepBack(t, f.fixture, id)
			f.albumJob(t, &Searcher{Store: f.s}, lta, nil)
			if got := len(spare.queries) > 0; got != c.asked {
				t.Fatalf("kept-back asked %v", got)
			}
			if st := f.state(t, ltaTracks[0]); st != mediafiles.SlotChosen {
				t.Fatalf("track %s", st)
			}
		})
	}
}
