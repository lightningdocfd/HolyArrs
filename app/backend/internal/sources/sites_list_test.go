package sources

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
)

// listRig serves the routes with a signed card list of the test's own.
type listRig struct {
	t      *testing.T
	srv    *httptest.Server
	key    ed25519.PrivateKey
	list   []byte
	topics []string
}

// lastCounter keeps each list a test puts newer than the one before it.
var lastCounter uint64

func (r *listRig) Publish(topic string, _ any) uint64 { r.topics = append(r.topics, topic); return 0 }

// put signs the sample cards but those in drop, with more behind them.
func (r *listRig) put(drop string, more ...string) {
	r.t.Helper()
	files, err := filepath.Glob("testdata/cards/*.json")
	if err != nil || len(files) == 0 {
		r.t.Fatal("no sample cards", err)
	}
	cardsOf := []json.RawMessage{}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			r.t.Fatal(err)
		}
		if !slices.Contains(strings.Fields(drop), strings.TrimSuffix(filepath.Base(f), ".json")) {
			cardsOf = append(cardsOf, raw)
		}
	}
	for _, m := range more {
		cardsOf = append(cardsOf, json.RawMessage(m))
	}
	lastCounter++
	payload, _ := json.Marshal(map[string]any{"format": 1, "counter": lastCounter, "cards": cardsOf})
	r.list, _ = json.Marshal(map[string][]byte{"payload": payload, "signature": ed25519.Sign(r.key, payload)})
}

func newListRig(t *testing.T) (*listRig, *cards.Updater) {
	t.Helper()
	t.Setenv("HOLYARRS_OFFLINE", "")
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	r := &listRig{t: t, key: priv}
	from := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(r.list) }))
	t.Cleanup(from.Close)
	u := &cards.Updater{URL: from.URL, Dir: t.TempDir(), HTTP: from.Client(), Keys: []ed25519.PublicKey{pub}}
	st, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	v, err := secrets.Open(context.Background(), st, make([]byte, secrets.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	sr := &Searcher{Store: st, Secrets: v}
	h := &Handlers{Store: st, Vault: v, Search: func() *Searcher { return sr }, Catalog: rigCatalog{}, OldApps: rigOldApps{},
		PartOn: func(parts.Part) bool { return true }, Live: r, Cards: u}
	u.Changed = h.sitesChanged
	rt := webserver.NewRouter()
	h.Routes(rt)
	r.srv = httptest.NewServer(rt)
	t.Cleanup(r.srv.Close)
	// The shipped cards come back for the tests after this one.
	t.Cleanup(func() {
		r.put("")
		if err := u.Check(context.Background()); err != nil {
			t.Error(err)
		}
	})
	return r, u
}

func (r *listRig) sites(path string) (ids []string, by map[string]Site) {
	r.t.Helper()
	var x struct{ Sites []Site }
	if err := json.Unmarshal(do(r.t, "GET", r.srv.URL+path, "", 200), &x); err != nil {
		r.t.Fatal(err)
	}
	by = map[string]Site{}
	for _, s := range x.Sites {
		ids, by[s.ID] = append(ids, s.ID), s
	}
	return ids, by
}

func reCard(id, name string) string {
	return strings.NewReplacer(`"id":"cookiesite"`, `"id":"`+id+`"`, `"name":"CookieSite"`, `"name":"`+name+`"`).Replace(cookieCardJSON)
}

// route: GET /api/v1/sources/sites
//
// A site that comes with a newer signed list can be added with no update; one
// that goes away again leaves the Source on it as the person set it.
func TestNewSiteComesAndGoes(t *testing.T) {
	r, u := newListRig(t)
	var before []string
	for _, s := range Sites() {
		if s.ID != "immortalseed" && s.ID != "hd-space" && s.ID != "iptorrents" { // left out below, so only the test's own sites are new
			before = append(before, s.ID)
		}
	}
	r.put("immortalseed hd-space iptorrents",
		reCard("zeta", "zeta"), strings.Replace(reCard("cookiesite", "CookieSite"), `"languages":["en"]`, `"languages":["pl","en","pl"]`, 1),
		reCard("iptorrents", "New IPTorrents"), reCard("unit3d", "Not UNIT3D"),
		strings.Replace(reCard("readsonly", "Books"), `"kinds":["movie","tv","music"]`, `"kinds":["book"]`, 1),
		strings.Replace(reCard("mixed", "Mixed"), `"kinds":["movie","tv","music"]`, `"kinds":["movie","book"]`, 1),
		strings.Replace(reCard("athome", "At Home"), `https://cookiesite.test`, `https://192.168.1.10`, 1))
	if err := u.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	ids, by := r.sites("/api/v1/sources/sites")
	want, got := append(slices.Clone(before), "athome", "cookiesite", "iptorrents", "mixed", "zeta"), slices.Clone(ids)
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("sites\n%v\nwant\n%v", got, want)
	}
	if by["unit3d"].SignIn != "key" || by["unit3d"].Name != "UNIT3D" || siteCard("unit3d") != nil {
		t.Fatalf("a card took over a generic type: %+v", by["unit3d"])
	}
	if s := by["cookiesite"]; s.SignIn != "cookie" || !s.Private || s.GapMS != 3000 || len(by["mixed"].Kinds) != 1 {
		t.Fatalf("site %+v, mixed %+v", s, by["mixed"])
	}

	// A language named twice would stop the whole list from being drawn.
	if got := siteFacts()["cookiesite"].Languages; strings.Join(got, " ") != "pl en" {
		t.Fatalf("languages %v", got)
	}

	var x SourceView
	add := func(body string) SourceView {
		t.Helper()
		x = SourceView{}
		_ = json.Unmarshal(do(t, "POST", r.srv.URL+"/api/v1/sources", body, 201), &x)
		return x
	}
	add(`{"name":"Mixed","format":"site","site":"mixed"}`)
	// A home address stays refused until the person allows it.
	home := add(`{"name":"Home","format":"site","site":"athome","api_key":"uid=1"}`)
	if got := string(do(t, "POST", r.srv.URL+"/api/v1/sources/"+strconv.FormatInt(home.ID, 10)+"/test", "", 200)); !strings.Contains(got, "local_network") {
		t.Fatalf("home address: %s", got)
	}
	add(`{"name":"Mine","format":"site","site":"cookiesite","api_key":"uid=1; pass=x","url":"https://moved.test","limits":{"gap_ms":9000,"searches_per_window":7,"window_seconds":3600}}`)
	at := r.srv.URL + "/api/v1/sources/" + strconv.FormatInt(x.ID, 10)

	r.put("yts")
	if err := u.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, by = r.sites("/api/v1/sources/sites"); by["cookiesite"].ID != "" || by["yts"].ID != "" || by["knaben"].ID == "" {
		t.Fatalf("sites %v", by)
	}
	do(t, "POST", r.srv.URL+"/api/v1/sources", `{"name":"Late","format":"site","site":"cookiesite"}`, 400)
	if got := string(do(t, "POST", at+"/test", "", 200)); !strings.Contains(got, "taken off the list of built-in sites") {
		t.Fatalf("test says %s", got)
	}
	do(t, "PUT", r.srv.URL+"/api/v1/sources/"+strconv.FormatInt(home.ID, 10), `{"name":"Home","site":"yts"}`, 400)
	_ = json.Unmarshal(do(t, "PUT", at, `{"name":"Mine 2","format":"site","site":"cookiesite"}`, 200), &x)
	if x.Name != "Mine 2" || x.Site != "cookiesite" || x.URL != "https://moved.test" || x.Limits.GapMS != 9000 || x.Limits.SearchesPerWindow != 7 || x.APIKey == "" {
		t.Fatalf("the Source changed: %+v", x)
	}
	if _, err := New(Config{URL: "https://moved.test", Format: "site", Site: "cookiesite"}).Caps(context.Background()); err == nil {
		t.Fatal("no error for a site that is gone")
	}

	r.put("", reCard("cookiesite", "CookieSite"))
	if err := u.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	var list struct{ Sources []SourceView }
	_ = json.Unmarshal(do(t, "GET", r.srv.URL+"/api/v1/sources", "", 200), &list)
	for _, s := range list.Sources {
		if s.ID == x.ID && (s.URL != "https://moved.test" || s.Limits.GapMS != 9000) {
			t.Fatalf("the card changed the person's own address or limits: %+v", s)
		}
	}
}

// Refresh waits for the newest list and tells open pages; offline it says why not.
func TestRefreshSites(t *testing.T) {
	r, _ := newListRig(t)
	r.put("", reCard("cookiesite", "CookieSite"))
	if _, by := r.sites("/api/v1/sources/sites?refresh=1"); by["cookiesite"].ID == "" {
		t.Fatal("the new site is not in the answer")
	}
	if len(r.topics) != 1 || r.topics[0] != "source_sites" {
		t.Fatalf("told %v", r.topics)
	}
	t.Setenv("HOLYARRS_OFFLINE", "on")
	if got := string(do(t, "GET", r.srv.URL+"/api/v1/sources/sites?refresh=1", "", 409)); !strings.Contains(got, "Offline mode is on") {
		t.Fatal(got)
	}
	r.sites("/api/v1/sources/sites")
}

func TestRefreshSitesFails(t *testing.T) {
	r, _ := newListRig(t)
	r.list = []byte("not a list")
	do(t, "GET", r.srv.URL+"/api/v1/sources/sites?refresh=1", "", 502)
	if ids, _ := r.sites("/api/v1/sources/sites"); len(ids) != 24 {
		t.Fatalf("%d sites", len(ids))
	}
}
