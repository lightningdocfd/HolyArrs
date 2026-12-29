package downloads

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// A client shared with other apps: with own_only on, no category is
// taken from it, whatever its name, or the other app's torrents would count as
// HolyArrs's own. Without it they are picked, as someone who moves over wants.
func TestOwnOnlyLeavesOtherAppsCategories(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		ownOnly              bool
		cats                 []string
		movies, shows, music string
	}{
		{true, []string{"Sonarr", "radarr", "lidarr"}, "", "", ""},
		{true, []string{"tv", "movies", "music"}, "", "", ""},
		{true, []string{"TV-Sonarr", "Movie", "series"}, "", "", ""},
		{false, []string{"Sonarr", "radarr", "music"}, "radarr", "Sonarr", "music"},
	} {
		srv, _ := dlServer(t)
		fake, u := startFake(t)
		fake.listCats, fake.cats = true, slices.Clone(c.cats)
		var d DownloaderView
		check := func(when string) {
			t.Helper()
			if d.Category != "holyarrs" || d.CategoryMovies != c.movies || d.CategoryShows != c.shows || d.CategoryMusic != c.music {
				t.Errorf("%s, own_only %v, client has %v: movies %q shows %q music %q", when, c.ownOnly, c.cats, d.CategoryMovies, d.CategoryShows, d.CategoryMusic)
			}
		}
		_ = json.Unmarshal(do(t, "POST", srv.URL+"/api/v1/downloaders", body(map[string]any{"name": "Shared", "kind": "qbittorrent", "url": u,
			"category": "holyarrs", "own_only": c.ownOnly, "allow_local_network": true}), 201), &d)
		check("added")
		at := srv.URL + "/api/v1/downloaders/" + itoa(d.ID)
		_ = json.Unmarshal(do(t, "PUT", at, body(map[string]any{"name": "Shared", "priority": 2}), 200), &d)
		check("changed")
		// The page fills its empty fields in with these.
		var out struct {
			Listed bool              `json:"listed"`
			Picks  map[string]string `json:"picks"`
		}
		_ = json.Unmarshal(do(t, "GET", at+"/categories", "", 200), &out)
		if !out.Listed || out.Picks["movie"] != c.movies || out.Picks["show"] != c.shows || out.Picks["artist"] != c.music {
			t.Errorf("own_only %v, client has %v: list %+v", c.ownOnly, c.cats, out)
		}
	}
}

// Turning own_only on later keeps the categories already set, as HolyArrs's
// own downloads may be in them.
func TestOwnOnlyTurnedOnKeepsCategories(t *testing.T) {
	t.Parallel()
	srv, _ := dlServer(t)
	fake, u := startFake(t)
	fake.listCats, fake.cats = true, []string{"tv"}
	var d DownloaderView
	_ = json.Unmarshal(do(t, "POST", srv.URL+"/api/v1/downloaders", body(map[string]any{"name": "Shared", "kind": "qbittorrent", "url": u,
		"category": "holyarrs", "category_movies": "films", "allow_local_network": true}), 201), &d)
	_ = json.Unmarshal(do(t, "PUT", srv.URL+"/api/v1/downloaders/"+itoa(d.ID), body(map[string]any{"name": "Shared", "own_only": true}), 200), &d)
	if !d.OwnOnly || d.CategoryMovies != "films" || d.CategoryShows != "tv" {
		t.Fatalf("after turning it on: %+v", d)
	}
}

// An imported Downloader is fitted again at every start; with own_only on that
// takes nothing either.
func TestSettleImportedOwnOnlyPicksNothing(t *testing.T) {
	t.Parallel()
	_, s := dlServer(t)
	fake, u := startFake(t)
	fake.listCats, fake.cats = true, []string{"tv-old", "tv", "movies", "music"}
	var id int64
	if err := s.Write(context.Background(), func(tx *sql.Tx) (err error) {
		id, err = database.Insert(tx, "downloaders", &domain.Downloader{Name: "Shared", Adapter: "qbittorrent", Protocol: "torrent", URL: u, Category: "tv-old",
			CategoryShows: "tv-old", CategoriesImported: []string{"tv-old"}, State: "ok", AfterImport: "leave", OwnOnly: true, AllowLocal: true}, database.System)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	m := &Manager{Store: s, Engine: func(domain.Downloader) (Engine, error) { return NewQbittorrent(u, nil), nil }}
	m.settleImported(context.Background())
	var d domain.Downloader
	if err := database.Get(context.Background(), s.Read(), "downloaders", id, &d); err != nil {
		t.Fatal(err)
	}
	if !m.wasSettled(id) || d.CategoryShows != "tv-old" || d.CategoryMovies != "" || d.CategoryMusic != "" {
		t.Fatalf("settled %v, movies %q shows %q music %q", m.wasSettled(id), d.CategoryMovies, d.CategoryShows, d.CategoryMusic)
	}
}
