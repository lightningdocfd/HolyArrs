package mediaservers

import (
	"bytes"
	"context"
	"crypto/tls"
	"database/sql"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

func testPicture(t *testing.T) []byte {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAIAAAACCAIAAAD91JpzAAAAFklEQVR4nGNk+M/AwMDAxMDAwMDAAAAZ5wEEtUNqgwAAAABJRU5ErkJggg==")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// watchedBy keeps one play for each account of a server.
func watchedBy(t *testing.T, w *world, server int64, accounts ...string) {
	t.Helper()
	watchTitles(t, w)
	watchOn(t, w, true)
	var title int64
	if err := w.s.Read().QueryRow("SELECT min(id) FROM titles").Scan(&title); err != nil {
		t.Fatal(err)
	}
	var rows []watchRow
	for _, a := range accounts {
		rows = append(rows, watchRow{account: a, name: "name of " + a, title: title, kind: "movie", plays: 1})
	}
	if err := replaceWatchState(t.Context(), w.s, server, rows, time.Now()); err != nil {
		t.Fatal(err)
	}
}

func pictureRoutes(w *world) http.Handler {
	h := Handlers{Store: w.s, Vault: w.v, Linker: &Linker{Store: w.s, Vault: w.v}}
	mux := http.NewServeMux()
	h.Routes(mux)
	return mux
}

func askPicture(t *testing.T, routes http.Handler, address string) *httptest.ResponseRecorder {
	t.Helper()
	ctx := webserver.ContextWith(t.Context(), webserver.Caller{Role: webserver.RoleOwner, Via: "session"})
	rec := httptest.NewRecorder()
	routes.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, address, nil))
	return rec
}

// Plex names each account's picture at plex.tv, which sends it on to another
// address. It is read here, without the server's token, and the accounts are
// asked for once for the whole page.
func TestWatchedPicturePlex(t *testing.T) {
	w := newWorld(t)
	pic := testPicture(t)
	var lists, tokens, broken atomic.Int32
	web := httptest.NewTLSServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Plex-Token") != "" {
			tokens.Add(1)
		}
		switch r.Host + r.URL.Path {
		case "plex.tv/users/ana/avatar":
			http.Redirect(rw, r, "https://assets.plex.tv/avatars/ana.jpg?1", http.StatusFound)
		case "assets.plex.tv/avatars/ana.jpg":
			_, _ = rw.Write(pic)
		case "plex.tv/users/down/avatar":
			http.Redirect(rw, r, "http://assets.plex.tv/avatars/ana.jpg", http.StatusFound)
		case "plex.tv/users/page/avatar":
			_, _ = rw.Write([]byte("<html><script>alert(1)</script></html>"))
		case "plex.tv/users/big/avatar":
			_, _ = rw.Write(append(bytes.Clone(pic), make([]byte, maxPicture)...))
		case "plex.tv/users/broken/avatar":
			broken.Add(1)
			rw.WriteHeader(http.StatusBadGateway)
		default:
			http.NotFound(rw, r)
		}
	}))
	defer web.Close()
	was := *plexPictureClient
	defer func() { *plexPictureClient = was }()
	plexPictureClient.Transport = &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, // the test's own certificate
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, web.Listener.Addr().String())
		},
	}
	plex := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/accounts" || r.Header.Get("X-Plex-Token") != tok {
			http.NotFound(rw, r)
			return
		}
		lists.Add(1)
		_, _ = rw.Write([]byte(`<MediaContainer><Account id="0" name=""/><Account id="1" name="none"/>
			<Account id="22" name="ana" thumb="https://plex.tv/users/ana/avatar?c=1&amp;d=2"/>
			<Account id="23" name="page" thumb="https://plex.tv/users/page/avatar"/>
			<Account id="24" name="plain" thumb="http://plex.tv/users/ana/avatar"/>
			<Account id="25" name="down" thumb="https://plex.tv/users/down/avatar"/>
			<Account id="26" name="big" thumb="https://plex.tv/users/big/avatar"/>
			<Account id="27" name="odd" thumb="/accounts/27/thumb"/>
			<Account id="28" name="broken" thumb="https://plex.tv/users/broken/avatar"/>
			<Account id="99" name="never watched" thumb="https://plex.tv/users/ana/avatar"/></MediaContainer>`))
	}))
	defer plex.Close()
	m, err := Add(t.Context(), w.s, w.v, Input{Name: "Plex", Kind: "plex", URL: plex.URL, Token: tok}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	watchedBy(t, w, m.ID, "1", "22", "23", "24", "25", "26", "27", "28")
	routes := pictureRoutes(w)
	// A page of people asks for every picture at the same moment.
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			if rec := askPicture(t, routes, *serverPicture(m.ID, "22")); rec.Code != 200 {
				t.Errorf("at the same time: %d", rec.Code)
			}
		})
	}
	wg.Wait()
	for account, want := range map[string]int{"22": 200, "1": 404, "23": 404, "24": 404, "25": 404, "26": 404, "27": 404, "28": 404, "99": 404, "nobody": 404} {
		rec := askPicture(t, routes, *serverPicture(m.ID, account))
		if rec.Code != want {
			t.Errorf("account %s: %d, want %d", account, rec.Code, want)
		}
		if want == 200 && (rec.Header().Get("Content-Type") != "image/png" || !bytes.Equal(rec.Body.Bytes(), pic)) {
			t.Errorf("account %s: %s, %d bytes", account, rec.Header().Get("Content-Type"), rec.Body.Len())
		}
	}
	// One that failed is not tried again on the next visit.
	before := broken.Load()
	if rec := askPicture(t, routes, *serverPicture(m.ID, "28")); rec.Code != 404 || broken.Load() != before || before != 1 {
		t.Fatalf("a broken picture: %d, read %d times then %d", rec.Code, before, broken.Load())
	}
	if lists.Load() != 1 || tokens.Load() != 0 {
		t.Fatalf("%d account lists, want 1; the token went out %d times", lists.Load(), tokens.Load())
	}
	for _, address := range []string{*serverPicture(m.ID+50, "22"), "/api/v1/library/stats/watched/x/22/picture"} {
		if rec := askPicture(t, routes, address); rec.Code != 404 {
			t.Errorf("%s: %d", address, rec.Code)
		}
	}
	// Watch history off: its people are gone, and so are their pictures.
	watchOn(t, w, false)
	if rec := askPicture(t, routes, *serverPicture(m.ID, "22")); rec.Code != 404 {
		t.Fatalf("watch history off: %d", rec.Code)
	}
}

// Jellyfin and Emby keep the picture themselves. An account without one is
// known from the list, so the server is never asked for a missing picture.
func TestWatchedPictureJellyfinAndEmby(t *testing.T) {
	for _, kind := range []string{"jellyfin", "emby"} {
		t.Run(kind, func(t *testing.T) {
			w := newWorld(t)
			pic := testPicture(t)
			var odd atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/Users":
					_, _ = rw.Write([]byte(`[{"Id":"aa","Name":"Ana","PrimaryImageTag":"t 1"},{"Id":"bb","Name":"Bo"}]`))
				case "/Users/aa/Images/Primary":
					if r.URL.Query().Get("tag") != "t 1" || r.URL.Query().Get("maxWidth") != "256" {
						odd.Add(1)
					}
					_, _ = rw.Write(pic)
				default:
					odd.Add(1)
					http.NotFound(rw, r)
				}
			}))
			defer srv.Close()
			m, err := Add(t.Context(), w.s, w.v, Input{Name: "Home", Kind: kind, URL: srv.URL, Token: tok}, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			watchedBy(t, w, m.ID, "aa", "bb")
			routes := pictureRoutes(w)
			if rec := askPicture(t, routes, *serverPicture(m.ID, "aa")); rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), pic) {
				t.Fatalf("aa: %d", rec.Code)
			}
			if rec := askPicture(t, routes, *serverPicture(m.ID, "bb")); rec.Code != 404 {
				t.Fatalf("bb: %d", rec.Code)
			}
			if odd.Load() != 0 {
				t.Fatalf("%d unexpected requests", odd.Load())
			}
		})
	}
}

// A server that does not answer is asked once, not once per person.
func TestWatchedPictureServerDown(t *testing.T) {
	w := newWorld(t)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		rw.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()
	m, err := Add(t.Context(), w.s, w.v, Input{Name: "Plex", Kind: "plex", URL: srv.URL, Token: tok}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	watchedBy(t, w, m.ID, "1", "2", "3")
	routes := pictureRoutes(w)
	for _, a := range []string{"1", "2", "3"} {
		if rec := askPicture(t, routes, *serverPicture(m.ID, a)); rec.Code != 404 {
			t.Fatalf("%s: %d", a, rec.Code)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("asked %d times, want 1", calls.Load())
	}
}

// A HolyArrs picture comes first, then the account's own on the media
// server. Other sources (a plugin, Kodi) have none to show.
func TestWatchedPictureOrder(t *testing.T) {
	w := newWorld(t)
	m, err := Add(t.Context(), w.s, w.v, Input{Name: "Plex", Kind: "plex", URL: "http://127.0.0.1:1", Token: tok}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	watchedBy(t, w, m.ID, "21", "22", "23")
	if err := w.s.Write(t.Context(), func(tx *sql.Tx) error {
		for _, q := range []string{
			`INSERT INTO users(id, created_at, created_by, updated_at, updated_by, name, role, password_hash) VALUES (7, 't', '{}', 't', '{}', 'Ana', 'member', ''), (8, 't', '{}', 't', '{}', 'Bo', 'member', '')`,
			`INSERT INTO user_avatars(user_id, jpeg, etag, updated_at) VALUES (7, x'00', 'pic1', 't')`,
			`INSERT INTO user_links(user_id, provider, external_id, external_name, created_at) VALUES (7, 'plex', '21', 'ana', 't'), (8, 'plex', '22', 'bo', 't')`,
		} {
			if _, err := tx.Exec(q); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	sum, err := Watched(t.Context(), w.s.Read())
	if err != nil || len(sum.People) != 3 {
		t.Fatalf("%+v %v", sum, err)
	}
	want := map[string]string{"21": "/api/v1/users/7/avatar?v=pic1", "22": *serverPicture(m.ID, "22"), "23": *serverPicture(m.ID, "23")}
	for _, p := range sum.People {
		if p.Avatar == nil || *p.Avatar != want[p.account] {
			t.Errorf("%s: %v, want %s", p.account, p.Avatar, want[p.account])
		}
	}
	for _, kind := range []string{"kodi", "silo", "plugin", "subsonic", "trakt"} {
		if hasPictures(kind) {
			t.Errorf("%s has no account pictures", kind)
		}
	}
}

// Plex account pictures are never read from the local network.
func TestPlexPictureRefusesLocalAddresses(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer srv.Close()
	for _, address := range []string{srv.URL, "https://169.254.169.254/latest", "https://user:pw@plex.tv/x", "file:///etc/passwd", ""} {
		if _, err := plexPicture(t.Context(), address); err == nil {
			t.Errorf("%q was read", address)
		}
	}
	if _, err := plexPicture(t.Context(), srv.URL); !errors.Is(err, outbound.ErrAddressRefused) || hits.Load() != 0 {
		t.Fatalf("local address: %v, %d hits", err, hits.Load())
	}
}

// A new token is used at once; a server that is switched off shows
// no pictures; a page that closed early says nothing about the server.
func TestWatchedPictureServerChanges(t *testing.T) {
	w := newWorld(t)
	pic := testPicture(t)
	var good atomic.Value
	good.Store("new-token")
	closed, closePage := context.WithCancel(webserver.ContextWith(t.Context(), webserver.Caller{Role: webserver.RoleOwner, Via: "session"}))
	defer closePage()
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Emby-Token") != good.Load() {
			rw.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/Users" {
			if closed.Err() == nil { // the page closes while the list is read
				closePage()
				<-r.Context().Done()
				return
			}
			_, _ = rw.Write([]byte(`[{"Id":"aa","PrimaryImageTag":"t"}]`))
			return
		}
		_, _ = rw.Write(pic)
	}))
	defer srv.Close()
	in := Input{Name: "Home", Kind: "emby", URL: srv.URL, Token: tok}
	m, err := Add(t.Context(), w.s, w.v, in, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	watchedBy(t, w, m.ID, "aa")
	routes, address := pictureRoutes(w), *serverPicture(m.ID, "aa")
	if rec := askPicture(t, routes, address); rec.Code != 404 {
		t.Fatalf("wrong token: %d", rec.Code)
	}
	in.Token = "new-token"
	if _, err := Change(t.Context(), w.s, w.v, m.ID, in, domain.System); err != nil {
		t.Fatal(err)
	}
	routes.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(closed, http.MethodGet, address, nil))
	if rec := askPicture(t, routes, address); rec.Code != 200 {
		t.Fatalf("new token: %d", rec.Code)
	}
	off := false
	in.Enabled = &off
	if _, err := Change(t.Context(), w.s, w.v, m.ID, in, domain.System); err != nil {
		t.Fatal(err)
	}
	if rec := askPicture(t, routes, address); rec.Code != 404 {
		t.Fatalf("switched off: %d", rec.Code)
	}
}
