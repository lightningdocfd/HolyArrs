package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
	"github.com/HolyArrs/holyarrs/app/backend/internal/plugins/hooks"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

// playerPage is the plugin page the tests open: it asks the app's player to play
// file 7 and writes every message it gets back, so the test can read what the
// page was told.
const playerPage = `<!doctype html><meta charset="utf-8"><title>Player</title>
<pre id="out">[]</pre>
<script>
var log = [];
addEventListener('message', function (e) {
  log.push(e.data);
  document.getElementById('out').textContent = JSON.stringify(log);
});
parent.postMessage({ id: 1, player: 'play', file_id: 7 }, '*');
</script>`

// Pages with colours of their own: light text, light text that says it is dark
// in CSS or a meta tag, dark text, and dark text that fades to light in dark mode;
// and one that loads a file long after it opened.
var colourPages = map[string]string{
	"night.html": `<!doctype html><style>body{background:#15161c;color:#eceef4}input{background:#fff}</style><p>Night <input value="x">`,
	"own.html":   `<!doctype html><style>:root{color-scheme:dark}body{color:#eceef4}</style><p>Own <input value="x">`,
	"meta.html":  `<!doctype html><meta name="color-scheme" content="dark"><style>body{color:#eceef4}</style><p>Meta <input value="x">`,
	"paper.html": `<!doctype html><style>body{background:#f6f7fb;color:#161a24}</style><p>Paper`,
	// Loads a picture of its own on every click and writes down how it went.
	"late.html": `<!doctype html><button onclick="var i=new Image;i.onload=function(){out.textContent+='+'};i.onerror=function(){out.textContent+='-'};i.src='dot.svg?'+Math.random()">Load</button><p id="out"></p>`,
	"dot.svg":   `<svg xmlns="http://www.w3.org/2000/svg" width="1" height="1"/>`,
	"fade.html": `<!doctype html><style>body{color:#161a24;transition:color .3s}[data-ha-mode=dark] body{color:#eceef4}</style><p>Fade`,
}

// pageApp is a real HolyArrs router with a stub "player" plugin that has one
// page and may stream file 7, a 4 KB file.
type pageApp struct {
	srv  *httptest.Server
	reg  *hooks.Registry
	file string
}

func startPageApp(t *testing.T, ln net.Listener) *pageApp {
	t.Helper()
	st, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	v, err := secrets.Open(ctx, st, make([]byte, secrets.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	movie := filepath.Join(t.TempDir(), "dune.mkv")
	body := make([]byte, 4096)
	for i := range body {
		body[i] = byte(i)
	}
	if err := os.WriteFile(movie, body, 0o600); err != nil {
		t.Fatal(err)
	}
	// Title 1 (a movie) and 2 (a show), for the page's action in their menus. The show has episode 1 with a file and
	// episode 2 without one.
	if err := st.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO titles (created_at, created_by, updated_at, updated_by, kind, name, sort_name, year, source_ids, genres, metadata_source, why_added, state)
			VALUES ('2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}', 'movie', 'Dune', 'dune', 2021, '{}', '[]', 'local', 'by_hand', 'active'),
			('2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}', 'show', 'Silo', 'silo', 2023, '{}', '[]', 'local', 'by_hand', 'active')`)
		if err != nil {
			return err
		}
		_, err = tx.Exec(`
			INSERT INTO library_folders (created_at, created_by, updated_at, updated_by, path, kind, label, health, same_disk_as) VALUES ('2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}', ?, 'show', 'TV', 'ok', '[]');
			INSERT INTO parts (created_at, created_by, updated_at, updated_by, title_id, kind, number, name, keep_up_to_date, source_ids, pressings) VALUES ('2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}', 2, 'season', 1, 'Season 1', 1, '{}', '[]');
			INSERT INTO versions (created_at, created_by, updated_at, updated_by, title_id, label, pick_rules_id, library_folder_id, folder_name, is_main)
				SELECT '2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}', 2, 'Main', (SELECT min(id) FROM pick_rules), max(id), 'Silo (2023)', 1 FROM library_folders;
			INSERT INTO items (created_at, created_by, updated_at, updated_by, title_id, part_id, kind, numbers, name, keep_up_to_date, source_ids) VALUES
				('2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}', 2, 1, 'episode', '{"season":1,"episode":1}', 'One', 1, '{}'), ('2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}', 2, 1, 'episode', '{"season":1,"episode":2}', 'Two', 1, '{}');
			INSERT INTO files (created_at, created_by, updated_at, updated_by, slot_ids, version_id, relative_path, size, added_at, origin, placed_by) VALUES ('2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}', '[1]', 1, 'Silo (2023)/one.mkv', 1, '2026-01-01T00:00:00Z', 'imported', 'copy');
			INSERT INTO slots (created_at, created_by, updated_at, updated_by, item_id, version_id, state, file_id) VALUES ('2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}', 1, 1, 'in_library', 1), ('2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}', 2, 1, 'wanted', NULL)`, t.TempDir())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	reg := newPluginHooks()
	t.Cleanup(func() { sources.PluginTransport = nil })
	hub := webserver.NewLiveHub(webserver.LiveOptions{})
	hub.Tap(reg.Publish)
	au := accounts.New(st, accounts.Options{Vault: v})
	a := buildHandlers(services{Store: st, Queue: jobs.New(st, jobs.Options{Workers: 1}), Metadata: metadata.Lab(), Library: &library.Service{Store: st, Metadata: metadata.Lab()}, Version: "test", Auth: au, Secrets: v, Live: hub, PluginHooks: reg,
		PluginStreamFile: func(_ context.Context, pl string, id int64) (string, error) {
			if pl == "player" && id == 7 {
				return movie, nil
			}
			return "", errors.New("this file is not in a folder the plugin was given")
		}})
	srv := httptest.NewUnstartedServer(a.Handler())
	if ln != nil {
		_ = srv.Listener.Close()
		srv.Listener = ln
	}
	srv.Start()
	t.Cleanup(srv.Close)
	t.Cleanup(cancel) // the stub plugin stops before the server closes
	tok := accounts.IssuePluginToken("player", []string{"pages.add", "media.stream"})
	t.Cleanup(func() { accounts.RevokePluginToken("player"); reg.Drop("player") })
	p := stubPlugin{t: t, base: srv.URL, tok: tok}
	if code, b := p.do("PUT", "/api/v1/plugin-hooks/pages", []hooks.Page{{ID: "player", Title: "Player", File: "index.html", OnTitles: []string{"movie", "show", "episode"}},
		{ID: "night", Title: "Night", File: "night.html"}, {ID: "own", Title: "Own", File: "own.html"}, {ID: "meta", Title: "Meta", File: "meta.html"}, {ID: "paper", Title: "Paper", File: "paper.html"}, {ID: "fade", Title: "Fade", File: "fade.html"}, {ID: "late", Title: "Late", File: "late.html"}}); code != http.StatusNoContent {
		t.Fatalf("pages: %d %s", code, b)
	}
	p.serve(ctx, "pages", func(j hooks.Job) any {
		var in struct{ Path string }
		_ = json.Unmarshal(j.Payload, &in)
		if b, ok := colourPages[in.Path]; ok {
			return hooks.FeedAnswer{Status: 200, Body: []byte(b)}
		}
		return hooks.FeedAnswer{Status: 200, Body: []byte(playerPage)}
	})
	waitProvider(t, reg, hooks.Pages, "player")
	return &pageApp{srv: srv, reg: reg, file: movie}
}

// TestPluginPagePlayerStreamsForTheSignedInPerson walks the player's route: the
// signed-in app asks for the link for a page's file and its own video fetches
// ranges with the person's session. A page on its own (no cookie, opaque origin)
// never plays it, and the page's bridge never hands out a link.
func TestPluginPagePlayerStreamsForTheSignedInPerson(t *testing.T) {
	app := startPageApp(t, nil)
	jar, _ := cookiejar.New(nil)
	owner := &signedIn{t: t, base: app.srv.URL, c: &http.Client{Jar: jar}}
	var setup struct {
		CSRF string `json:"csrf"`
	}
	decodeJSON(t, owner.call("POST", "/api/v1/auth/setup", `{"name":"luis","password":"long enough pass 123"}`, 201), &setup)
	owner.csrf = setup.CSRF
	// The browser spec opens these pages; a plain test run says when their data can't be read.
	owner.call("GET", "/api/v1/titles/2", "", 200)
	owner.call("GET", "/api/v1/titles/2/episodes?season=1&files=1", "", 200)
	owner.call("POST", "/api/v1/plugin-pages/player/player/open", "", 200)

	var play struct{ URL string }
	decodeJSON(t, owner.call("POST", "/api/v1/plugin-pages/player/play", `{"file_id":7}`, 200), &play)
	owner.call("POST", "/api/v1/plugin-pages/player/play", `{"file_id":8}`, http.StatusForbidden)
	for _, path := range []string{"/api/v1/plugin-hooks/stream", "/api/v1/plugin-pages/player/play"} {
		b := owner.call("POST", "/api/v1/plugin-pages/player/call", `{"method":"POST","path":"`+path+`","body":{"file_id":7}}`, http.StatusNotFound)
		if strings.Contains(string(b), "plugin-stream") {
			t.Errorf("the bridge handed out %s", b)
		}
	}

	get := func(c *http.Client, h map[string]string) (*http.Response, []byte) {
		req, _ := http.NewRequest("GET", app.srv.URL+play.URL, nil)
		for k, v := range h {
			req.Header.Set(k, v)
		}
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp, b
	}
	resp, b := get(owner.c, map[string]string{"Sec-Fetch-Dest": "video", "Sec-Fetch-Site": "same-origin", "Range": "bytes=100-199"})
	if resp.StatusCode != http.StatusPartialContent || len(b) != 100 || b[0] != 100 || resp.Header.Get("Content-Range") != "bytes 100-199/4096" {
		t.Fatalf("range for the signed-in person: %d %s %d bytes", resp.StatusCode, resp.Header.Get("Content-Range"), len(b))
	}
	page := map[string]string{"Sec-Fetch-Dest": "video", "Sec-Fetch-Site": "cross-site", "Origin": "null", "Range": "bytes=0-9"}
	for name, h := range map[string]map[string]string{"the sandboxed page": page, "a plain client": nil, "a page with a made-up binding": page} {
		c := &http.Client{}
		if resp, _ := get(c, h); resp.StatusCode < 400 {
			t.Errorf("%s plays the link: %d", name, resp.StatusCode)
		}
	}
	if resp, _ := get(owner.c, map[string]string{"Sec-Fetch-Dest": "video", "X-Forwarded-For": "203.0.113.7"}); resp.StatusCode != http.StatusNotFound {
		t.Errorf("behind a proxy: %d", resp.StatusCode)
	}
	accounts.RevokePluginToken("player")
	app.reg.Drop("player")
	if resp, _ := get(owner.c, map[string]string{"Sec-Fetch-Dest": "video"}); resp.StatusCode != http.StatusNotFound {
		t.Errorf("link plays after the revoke: %d", resp.StatusCode)
	}
}

// TestServePluginPageForBrowser starts the same app on HOLYARRS_PLUGIN_PAGE_ADDR
// and keeps it up for the browser spec (tests/plugins/plugin-page-stream.spec.ts);
// skipped in an ordinary go test run.
func TestServePluginPageForBrowser(t *testing.T) {
	addr := os.Getenv("HOLYARRS_PLUGIN_PAGE_ADDR")
	if addr == "" {
		t.Skip("only for the browser spec")
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	startPageApp(t, ln)
	time.Sleep(30 * time.Minute)
}
