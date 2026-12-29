package sources

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
)

const passwordCardJSON = `{"format":2,"id":"passwordsite","name":"PasswordSite","about":"Test site that signs in with a password.","languages":["en"],"kinds":["movie","tv","music"],"private":true,
"addresses":["https://passwordsite.test"],"sign_in":{"type":"password","login":{"path":"/login","user":"username","password":"password","second":"pin","second_name":"PIN","fields":{"keeplogged":"1"},
"picture":"img.check","picture_field":"answer","code":"twofa","error":".warning","signed_in":"a[href^=/logout]"}},"pacing":{"gap_ms":500,"per_hour":60,"timeout_ms":30000},
"search":{"path":"/api?q={text}","headers":{"Cookie":"{cookie}"}},"latest":{"path":"/api?new=1","headers":{"Cookie":"{cookie}"}},
"reader":{"type":"json","items":"*","fields":{"title":"name","link":"/get/{id}.torrent"}},"maintainers":["test"]}`

// Made up for these tests; no site knows them.
const (
	madeUpUser = "made-up-person"
	madeUpPass = " p&s;s=é  wörd "
	madeUpPin  = "pin-31337"
)

// passwordSite is a made-up site behind a sign-in form.
type passwordSite struct {
	*httptest.Server
	mu       sync.Mutex
	picture  bool // the form shows a picture check
	refuse   bool // no password is right
	widget   bool // the form shows a check that needs a browser
	action   string
	agent    string // who asked for the list last
	down     bool
	forget   bool   // a session is never kept
	odd      int    // the form is answered with this status
	needCode string // the two-step code the account has
	posts    int
	opens    int
	session  int
	last     map[string]string
}

func (s *passwordSite) set(f func()) { s.mu.Lock(); f(); s.mu.Unlock() }

func (s *passwordSite) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	visit, _ := r.Cookie("visit")
	switch {
	case s.down:
		w.WriteHeader(http.StatusBadGateway)
	case r.URL.Path == "/login" && r.Method == http.MethodGet:
		s.opens++
		http.SetCookie(w, &http.Cookie{Name: "visit", Value: "v1", Path: "/"})
		body := `<html><head><meta charset="utf-8"></head><form action="/search"><input name="q"></form><form method="post" action="` + s.action + `"><input type="hidden" name="token" value="t&amp;1"><input name="username"><input type="password" name="password">`
		if s.picture {
			body += `<img class="check" src="check.png">`
		}
		if s.widget {
			body += `<div class="g-recaptcha"></div>`
		}
		fmt.Fprint(w, body+`<input type="submit" name="go" value="Sign in"></form></html>`)
	case r.URL.Path == "/check.png":
		if visit == nil {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		_ = png.Encode(w, image.NewGray(image.Rect(0, 0, 2, 2)))
	case r.URL.Path == "/do" && r.Method == http.MethodPost:
		s.posts++
		_ = r.ParseForm()
		s.last = map[string]string{}
		for k := range r.PostForm {
			s.last[k] = r.PostForm.Get(k)
		}
		f := s.last
		if s.odd == http.StatusFound {
			http.Redirect(w, r, "/loop", s.odd)
			return
		}
		if s.odd != 0 {
			w.WriteHeader(s.odd)
			return
		}
		ok := !s.refuse && visit != nil && f["token"] == "t&1" && f["go"] == "Sign in" && f["keeplogged"] == "1" && f["username"] == madeUpUser && f["password"] == madeUpPass && f["pin"] == madeUpPin &&
			(!s.picture || f["answer"] == "seven") && f["twofa"] == s.needCode
		if !ok {
			fmt.Fprintf(w, `<html><p class="warning">No: %s / %s / %s</p><form><input type="password" name="password"></form></html>`, f["username"], f["password"], f["pin"])
			return
		}
		s.session++
		http.SetCookie(w, &http.Cookie{Name: "session", Value: fmt.Sprintf("made-up-session-%d", s.session), Path: "/", HttpOnly: true})
		http.Redirect(w, r, "/home", http.StatusFound)
	case r.URL.Path == "/loop":
		http.Redirect(w, r, "/loop", http.StatusFound)
	case r.URL.Path == "/home":
		fmt.Fprint(w, `<html><a href="/logout?k=1">Sign out</a></html>`)
	case r.URL.Path == "/api":
		s.agent = r.UserAgent()
		if c, err := r.Cookie("session"); err != nil || s.forget || c.Value != fmt.Sprintf("made-up-session-%d", s.session) {
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}
		fmt.Fprintf(w, `[{"name":"Film 2001 1080p","id":"1?s=made-up-session-%d"}]`, s.session)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

type passwordRig struct {
	t    *testing.T
	site *passwordSite
	st   *database.Store
	v    *secrets.Vault
	url  string
	src  domain.Source
}

func (g *passwordRig) client(byHand bool) *Client {
	g.t.Helper()
	cfg, err := ConfigFor(context.Background(), g.load(), g.v)
	if err != nil {
		g.t.Fatal(err)
	}
	cfg.GapMS = 0
	cfg.Login.byHand = byHand
	return New(cfg)
}

func (g *passwordRig) load() (x domain.Source) {
	g.t.Helper()
	if err := database.Get(context.Background(), g.st.Read(), "sources", g.src.ID, &x); err != nil {
		g.t.Fatal(err)
	}
	return x
}

func (g *passwordRig) search() error {
	items, err := g.client(false).Search(context.Background(), Query{Title: "Film"})
	for _, it := range items {
		g.clean(it.Link + it.GUID + it.InfoURL)
	}
	return err
}

// old makes the last sign-in look long ago.
func (g *passwordRig) old() {
	s := signInStateOf(g.src.ID)
	s.mu.Lock()
	s.signedIn, s.worked = time.Time{}, time.Time{}
	s.mu.Unlock()
}

type testAnswer struct {
	OK     bool   `json:"ok"`
	Text   string `json:"text"`
	SignIn *struct {
		Step    string `json:"step"`
		Picture string `json:"picture"`
		Code    bool   `json:"code"`
	} `json:"sign_in"`
	Health Health `json:"health"`
}

func (g *passwordRig) test(body string) (a testAnswer) {
	g.t.Helper()
	raw := do(g.t, "POST", fmt.Sprintf("%s/api/v1/sources/%d/test", g.url, g.src.ID), body, 200)
	g.clean(string(raw))
	if err := json.Unmarshal(raw, &a); err != nil {
		g.t.Fatal(err)
	}
	return a
}

// clean fails when s holds anything secret.
func (g *passwordRig) clean(s string) {
	g.t.Helper()
	for _, v := range []string{madeUpPass, strings.TrimSpace(madeUpPass), "wörd", "p&s", madeUpPin, "made-up-session"} {
		if strings.Contains(s, v) {
			g.t.Fatalf("a secret shows in %s", s)
		}
	}
}

// signInRig adds a Source on the made-up site through the API. noCode takes
// the two-step box off the card.
func signInRig(t *testing.T, noCode bool) *passwordRig {
	t.Helper()
	raw := passwordCardJSON
	if noCode {
		raw = strings.Replace(raw, `"code":"twofa",`, "", 1)
	}
	card, err := cards.Parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cards.UseForTest(map[string]*cards.Card{card.ID: card}))
	s := &passwordSite{action: "/do"}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.Close)
	st, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	v, err := secrets.Open(context.Background(), st, make([]byte, secrets.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	g := &passwordRig{t: t, site: s, st: st, v: v, url: routesServer(t, st, v).URL}
	body, _ := json.Marshal(map[string]any{"name": "Made up", "format": "site", "site": card.ID, "url": s.URL, "site_user": madeUpUser, "api_key": madeUpPass, "site_secret": madeUpPin,
		"allow_local_network": true, "limits": map[string]int{"gap_ms": 1}})
	ans := do(t, "POST", g.url+"/api/v1/sources", string(body), 201)
	g.clean(string(ans))
	var view SourceView
	_ = json.Unmarshal(ans, &view)
	if view.APIKey != secrets.Masked || view.SiteSecret != secrets.Masked || view.SiteUser != madeUpUser {
		t.Fatalf("view %+v", view)
	}
	g.src.ID = view.ID
	signInStates.Delete(view.ID)
	return g
}

// One sign-in serves every search, also after a restart, and a session the
// site ended is renewed once without the person.
func TestPasswordSignInKeepsAndRenewsSession(t *testing.T) {
	g := signInRig(t, true)
	for range 3 {
		if err := g.search(); err != nil {
			t.Fatal(err)
		}
	}
	if g.site.posts != 1 {
		t.Fatalf("%d sign-ins for three searches", g.site.posts)
	}
	g.site.set(func() { g.site.session++ })
	g.old()
	if err := g.search(); err != nil || g.site.posts != 2 {
		t.Fatalf("after the session ended: %v, %d sign-ins", err, g.site.posts)
	}
}

// A refused password is tried once, not on every search, until a person steps in.
func TestPasswordRefusedIsNotTriedAgain(t *testing.T) {
	g := signInRig(t, true)
	g.site.set(func() { g.site.refuse = true })
	err := g.search()
	if !loginRefused(err) || !strings.Contains(err.Error(), "PasswordSite refused the sign-in: No:") {
		t.Fatalf("err %v", err)
	}
	g.clean(err.Error())
	for range 3 {
		if err := g.search(); !loginRefused(err) || !strings.Contains(err.Error(), "press Test") {
			t.Fatalf("err %v", err)
		}
	}
	if g.site.posts != 1 || g.site.opens != 1 {
		t.Fatalf("%d sign-ins, %d page opens", g.site.posts, g.site.opens)
	}
	// Test tries again for the person; so does a search once the password was changed.
	if a := g.test(""); a.OK || !strings.Contains(a.Text, "PasswordSite refused the sign-in: No:") || g.site.posts != 2 {
		t.Fatalf("test %+v, %d sign-ins", a, g.site.posts)
	}
	g.site.set(func() { g.site.refuse = false })
	body, _ := json.Marshal(map[string]any{"name": "Made up", "api_key": madeUpPass})
	do(t, "PUT", fmt.Sprintf("%s/api/v1/sources/%d", g.url, g.src.ID), string(body), 200)
	if err := g.search(); err != nil {
		t.Fatal(err)
	}
}

// A site that is down doesn't stop later sign-ins, and one that signs in but
// drops the session at once is not asked over and over.
func TestPasswordSiteDownAndSessionNotKept(t *testing.T) {
	g := signInRig(t, true)
	g.site.set(func() { g.site.down = true })
	if err := g.search(); !isKind(err, KindDown) {
		t.Fatalf("err %v", err)
	}
	g.site.set(func() { g.site.down = false })
	if err := g.search(); err != nil {
		t.Fatal(err)
	}
	g.site.set(func() { g.site.forget = true })
	g.old()
	for range 3 {
		if err := g.search(); !loginRefused(err) {
			t.Fatalf("err %v", err)
		}
	}
	if g.site.posts != 2 {
		t.Fatalf("%d sign-ins", g.site.posts)
	}
}

// The person sees the picture and answers it on the same visit. A search at
// night never submits a form with a picture.
func TestPasswordPictureIsForThePerson(t *testing.T) {
	g := signInRig(t, true)
	g.site.set(func() { g.site.picture = true })
	for range 2 {
		if err := g.search(); !loginRefused(err) {
			t.Fatalf("err %v", err)
		}
	}
	if g.site.posts != 0 || g.site.opens != 1 {
		t.Fatalf("%d sign-ins, %d opens without a person", g.site.posts, g.site.opens)
	}
	a := g.test("")
	if a.OK || a.SignIn == nil || !strings.HasPrefix(a.SignIn.Picture, "data:image/png;base64,") || a.SignIn.Code {
		t.Fatalf("test %+v", a)
	}
	wrong := g.test(fmt.Sprintf(`{"sign_in":{"step":%q,"answer":"six"}}`, a.SignIn.Step))
	if wrong.OK || g.site.posts != 1 {
		t.Fatalf("wrong answer %+v", wrong)
	}
	if again := g.test(fmt.Sprintf(`{"sign_in":{"step":%q,"answer":"seven"}}`, a.SignIn.Step)); again.OK || g.site.posts != 1 {
		t.Fatalf("a used step worked again: %+v", again)
	}
	a = g.test("")
	if a = g.test(fmt.Sprintf(`{"sign_in":{"step":%q,"answer":" seven "}}`, a.SignIn.Step)); !a.OK || a.Health.State != StateWorking {
		t.Fatalf("right answer %+v", a)
	}
	if err := g.search(); err != nil || g.site.posts != 2 {
		t.Fatalf("search %v, %d sign-ins", err, g.site.posts)
	}
}

// A two-step code is asked for once, never kept, and an account that uses one
// is never signed in without the person.
func TestPasswordTwoStepCode(t *testing.T) {
	g := signInRig(t, false)
	g.site.set(func() { g.site.needCode = "123456" })
	a := g.test("")
	if a.SignIn == nil || !a.SignIn.Code || a.SignIn.Picture != "" || g.site.posts != 0 {
		t.Fatalf("test %+v", a)
	}
	if a = g.test(fmt.Sprintf(`{"sign_in":{"step":%q,"code":"123456"}}`, a.SignIn.Step)); !a.OK {
		t.Fatalf("code %+v", a)
	}
	g.site.set(func() { g.site.session++ })
	g.old()
	opens := g.site.opens
	if err := g.search(); !loginRefused(err) || g.site.posts != 1 {
		t.Fatalf("err %v, %d sign-ins", err, g.site.posts)
	}
	// The redirect of the ended session is the only sign-in page it saw.
	if g.site.opens != opens+1 {
		t.Fatalf("%d page opens", g.site.opens-opens)
	}
}

// The password never goes to another site, and a check that needs a browser
// says to use the cookie.
func TestPasswordFormElsewhereAndBrowserCheck(t *testing.T) {
	var got int
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { got++ }))
	t.Cleanup(other.Close)
	g := signInRig(t, true)
	g.site.set(func() { g.site.action = other.URL + "/do" })
	if err := g.search(); !isKind(err, KindBroken) || got != 0 {
		t.Fatalf("err %v, %d calls elsewhere", err, got)
	}
	g.site.set(func() { g.site.action, g.site.widget = "/do", true })
	if a := g.test(""); a.OK || !strings.Contains(a.Text, "browser cookie instead") || g.site.posts != 0 {
		t.Fatalf("test %+v", a)
	}
}

// Searches side by side share one sign-in.
func TestPasswordSignsInOnceForManySearches(t *testing.T) {
	g := signInRig(t, true)
	var wg sync.WaitGroup
	for range 8 {
		c := g.client(false)
		wg.Go(func() {
			if _, err := c.Search(context.Background(), Query{Title: "Film"}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if g.site.posts != 1 {
		t.Fatalf("%d sign-ins", g.site.posts)
	}
}

// A grab long after the last search still gets a working session.
func TestPasswordFileHeaderRenews(t *testing.T) {
	g := signInRig(t, true)
	if err := g.search(); err != nil {
		t.Fatal(err)
	}
	g.site.set(func() { g.site.session++ })
	g.old()
	h, err := FileHeader(context.Background(), g.load(), g.v)
	if err != nil || !strings.Contains(h.Get("Cookie"), fmt.Sprintf("session=made-up-session-%d", g.site.session)) || strings.Contains(h.Get("Cookie"), madeUpPass) {
		t.Fatalf("header %v err %v", h, err)
	}
}

func (g *passwordRig) secretRows() (n int) {
	g.t.Helper()
	if err := g.st.Read().QueryRow("SELECT count(*) FROM secrets WHERE kind LIKE 'source%'").Scan(&n); err != nil {
		g.t.Fatal(err)
	}
	return n
}

// Saving something else keeps the session. A new address needs the password
// again, the cookie can take the password's place, and removing the Source
// leaves no secret behind. Nothing secret is stored in the clear.
func TestPasswordSaveAndRemove(t *testing.T) {
	g := signInRig(t, true)
	if err := g.search(); err != nil {
		t.Fatal(err)
	}
	put := func(body string, want int) string {
		return string(do(t, "PUT", fmt.Sprintf("%s/api/v1/sources/%d", g.url, g.src.ID), body, want))
	}
	put(fmt.Sprintf(`{"name":"Renamed","api_key":%q,"site_secret":%q,"site_user":%q,"site_login":"password"}`, secrets.Masked, secrets.Masked, madeUpUser), 200)
	if err := g.search(); err != nil || g.site.posts != 1 || g.secretRows() != 3 {
		t.Fatalf("after a rename: %v, %d sign-ins, %d secrets", err, g.site.posts, g.secretRows())
	}
	var extra string
	if err := g.st.Read().QueryRow("SELECT extra || url FROM sources WHERE id = ?", g.src.ID).Scan(&extra); err != nil {
		t.Fatal(err)
	}
	g.clean(extra)
	put(`{"name":"Renamed","url":"https://elsewhere.example"}`, 409)
	put(`{"name":"Renamed","allow_local_network":false}`, 400) // http in the open
	put(`{"name":"Renamed","site_login":"cookie"}`, 409)
	put(`{"name":"Renamed","site_user":"a\nb"}`, 400)
	put(fmt.Sprintf(`{"name":"Renamed","site_login":"cookie","api_key":"session=made-up-session-%d"}`, g.site.session), 200)
	if g.secretRows() != 1 {
		t.Fatalf("%d secrets with a cookie", g.secretRows())
	}
	cfg, err := ConfigFor(context.Background(), g.load(), g.v)
	if err != nil || cfg.Login != nil {
		t.Fatalf("cookie Source: %v %+v", err, cfg.Login)
	}
	if _, err := New(cfg).Search(context.Background(), Query{Title: "Film"}); err != nil || g.site.posts != 1 {
		t.Fatalf("cookie search: %v", err)
	}
	do(t, "DELETE", fmt.Sprintf("%s/api/v1/sources/%d", g.url, g.src.ID), "", 204)
	if g.secretRows() != 0 {
		t.Fatalf("%d secrets left", g.secretRows())
	}
}

func TestPasswordRemoveDropsSession(t *testing.T) {
	g := signInRig(t, true)
	if err := g.search(); err != nil {
		t.Fatal(err)
	}
	do(t, "DELETE", fmt.Sprintf("%s/api/v1/sources/%d", g.url, g.src.ID), "", 204)
	if g.secretRows() != 0 {
		t.Fatalf("%d secrets left", g.secretRows())
	}
}

// A save during a sign-in wins: the session made with the old password is not kept.
func TestPasswordChangedDuringSignIn(t *testing.T) {
	g := signInRig(t, true)
	c := g.client(false)
	do(t, "PUT", fmt.Sprintf("%s/api/v1/sources/%d", g.url, g.src.ID), `{"name":"Made up","api_key":"another made up one"}`, 200)
	if _, err := c.Search(context.Background(), Query{Title: "Film"}); !loginRefused(err) || g.secretRows() != 2 {
		t.Fatalf("err %v, %d secrets", err, g.secretRows())
	}
}

// A picture that waited while the password was changed is not sent any more:
// it holds the old password. The new one gets a page of its own.
func TestPasswordChangedWhileThePictureWaits(t *testing.T) {
	g := signInRig(t, true)
	g.site.set(func() { g.site.picture = true })
	a := g.test("")
	do(t, "PUT", fmt.Sprintf("%s/api/v1/sources/%d", g.url, g.src.ID), `{"name":"Made up","api_key":"another made up one","site_secret":"another pin"}`, 200)
	if a = g.test(fmt.Sprintf(`{"sign_in":{"step":%q,"answer":"seven"}}`, a.SignIn.Step)); a.OK || !strings.Contains(a.Text, "changed meanwhile") || g.site.posts != 0 {
		t.Fatalf("%+v, %d sign-ins", a, g.site.posts)
	}
	if a = g.test(""); a.SignIn == nil {
		t.Fatalf("no new picture: %+v", a)
	}
}

// After the password went out once, only a site that is down or busy gets it again.
func TestPasswordOddAnswerIsNotTriedAgain(t *testing.T) {
	for status, posts := range map[int]int{302: 1, 400: 1, 403: 1, 404: 1, 422: 1, 429: 3, 503: 3} {
		g := signInRig(t, true)
		g.site.set(func() { g.site.odd = status })
		for range 3 {
			if err := g.search(); err == nil {
				t.Fatalf("%d: signed in", status)
			}
		}
		if g.site.posts != posts {
			t.Errorf("%d: %d posts, want %d", status, g.site.posts, posts)
		}
	}
}

// The same password saved again: the searcher's kept client goes on, and
// renews the session when it ends, also soon after the save.
func TestPasswordSavedAgainStillRenews(t *testing.T) {
	g := signInRig(t, true)
	sr := &Searcher{Store: g.st, Secrets: g.v}
	search := func() error {
		c, err := sr.client(context.Background(), g.load())
		if err != nil {
			t.Fatal(err)
		}
		_, err = c.Search(context.Background(), Query{Title: "Film"})
		return err
	}
	if err := search(); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{"name": "Made up", "api_key": madeUpPass})
	do(t, "PUT", fmt.Sprintf("%s/api/v1/sources/%d", g.url, g.src.ID), string(body), 200)
	if err := search(); err != nil || g.site.posts != 2 {
		t.Fatalf("after the save: %v, %d sign-ins", err, g.site.posts)
	}
	g.site.set(func() { g.site.session++ })
	g.old()
	if err := search(); err != nil || g.site.posts != 3 {
		t.Fatalf("after the session ended: %v, %d sign-ins", err, g.site.posts)
	}
}

func TestPasswordNeedsHTTPSAndName(t *testing.T) {
	g := signInRig(t, true)
	add := func(more string, want int) {
		do(t, "POST", g.url+"/api/v1/sources", `{"format":"site","site":"passwordsite","api_key":"made up",`+more+`}`, want)
	}
	add(`"name":"a","site_user":"x","url":"http://site.example"`, 400)
	add(`"name":"b","site_user":"x","url":"Http://site.example"`, 400)
	add(`"name":"c","url":"https://site.example"`, 400)
	add(`"name":"d","site_user":"x","url":"HTTPS://site.example"`, 201)
}

// A Source saved with a cookie keeps using it when its card starts to take a
// password, and a password is never sent as a key or a cookie.
func TestPasswordCardChangesItsSignIn(t *testing.T) {
	g := signInRig(t, true)
	if err := g.search(); err != nil {
		t.Fatal(err)
	}
	put := func(body string) {
		do(t, "PUT", fmt.Sprintf("%s/api/v1/sources/%d", g.url, g.src.ID), body, 200)
	}
	put(`{"name":"Made up","site_login":"cookie","site_agent":"Browser/1","api_key":"session=made-up-session-1"}`)
	if err := g.st.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE sources SET extra = json_remove(extra, '$.site_login') WHERE id = ?", g.src.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	x := g.load()
	cfg, err := ConfigFor(context.Background(), x, g.v)
	if err != nil || cfg.Login != nil || SourceViewOf(x, Summary{}).SiteLogin != "cookie" {
		t.Fatalf("old cookie Source: %v %+v", err, cfg.Login)
	}
	if _, err := New(cfg).Search(context.Background(), Query{Title: "Film"}); err != nil || g.site.posts != 1 {
		t.Fatalf("cookie search: %v, %d sign-ins", err, g.site.posts)
	}
	// Back to the password: the cookie's browser name isn't sent with the session.
	body, _ := json.Marshal(map[string]any{"name": "Made up", "site_login": "password", "site_user": madeUpUser, "api_key": madeUpPass, "site_secret": madeUpPin})
	put(string(body))
	if err := g.search(); err != nil || g.site.agent == "Browser/1" {
		t.Fatalf("search as %q: %v", g.site.agent, err)
	}
	card := *cards.Current()["passwordsite"]
	card.SignIn = cards.SignIn{Type: "cookie"}
	t.Cleanup(cards.UseForTest(map[string]*cards.Card{card.ID: &card}))
	if cfg, err := ConfigFor(context.Background(), g.load(), g.v); err != nil || cfg.APIKey != "" || cfg.Login != nil {
		t.Fatalf("the password would go out as a cookie (%v)", err)
	}
	// A cookie typed then is used, and so is a key when the Source becomes a feed.
	put(`{"name":"Made up","api_key":"session=made-up-session-2"}`)
	if cfg, err = ConfigFor(context.Background(), g.load(), g.v); err != nil {
		t.Fatal(err)
	}
	if _, err := New(cfg).Search(context.Background(), Query{Title: "Film"}); err != nil {
		t.Fatalf("with a new cookie: %v", err)
	}
}

// A Source that becomes a feed uses the feed's key, not the password's place.
func TestPasswordSourceBecomesAFeed(t *testing.T) {
	g := signInRig(t, true)
	do(t, "PUT", fmt.Sprintf("%s/api/v1/sources/%d", g.url, g.src.ID), `{"name":"Made up","format":"torznab","api_key":"feed key"}`, 200)
	if cfg, err := ConfigFor(context.Background(), g.load(), g.v); err != nil || cfg.APIKey != "feed key" {
		t.Fatalf("key %q: %v", cfg.APIKey, err)
	}
}

func TestLinkWithoutSession(t *testing.T) {
	const cookie = "lang=torrents; sid=abc12345678; long=abcdefghijklmnopqrstuv"
	for in, want := range map[string]string{
		"https://abc12345678.test/torrents/get?s=abc12345678&id=1": "https://abc12345678.test/torrents/get?s=&id=1",
		"magnet:?xt=urn:btih:abc12345678":                          "magnet:?xt=urn:btih:abc12345678",
		"":                                                         "",
		"https://x.test/get?s=abcdefghijklmnopqrstuv": "https://x.test/get?s=",
	} {
		if got := linkWithoutSession(in, cookie); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
}

func TestPictureTypes(t *testing.T) {
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewGray(image.Rect(0, 0, 1, 1)))
	if pictureType(b.Bytes()) != "image/png" || pictureType([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><script/></svg>`)) != "" || pictureType([]byte("<html>")) != "" {
		t.Fatal("picture types")
	}
}
