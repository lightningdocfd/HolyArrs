package sources

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
)

const avistazCardJSON = `{"format":2,"uses":"avistaz","id":"tokensite","name":"TokenSite","about":"Test site that trades a password for a token.","languages":["en"],"kinds":["movie","tv","music"],"private":true,
"addresses":["https://tokensite.test"],"sign_in":{"type":"password"},"pacing":{"gap_ms":6000,"per_hour":100,"timeout_ms":30000},"maintainers":["test"]}`

// tokenSite is a made-up site of the AvistaZ kind.
type tokenSite struct {
	*httptest.Server
	mu      sync.Mutex
	token   int
	signIns int
	asked   []url.Values
	// list answers a search; "" is the site's "nothing found".
	list    func(url.Values) string
	status  int // the sign-in is answered with this status
	expired int // what an ended token is answered with
	forget  bool
	said    string
	cookies int
	// answer, when set, is a whole answer of its own to a search.
	answer func(w http.ResponseWriter)
}

func (s *tokenSite) set(f func()) { s.mu.Lock(); f(); s.mu.Unlock() }

func (s *tokenSite) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.Header.Get("Cookie") != "" {
		s.cookies++
	}
	switch r.URL.Path {
	case "/api/v1/jackett/auth":
		s.signIns++
		_ = r.ParseForm()
		f := r.PostForm
		if s.status == 0 && r.Method == http.MethodPost && f.Get("username") == madeUpUser && f.Get("password") == madeUpPass && f.Get("pid") == madeUpPin {
			s.token++
			fmt.Fprintf(w, `{"token":"made-up-session-%d"}`, s.token)
			return
		}
		w.WriteHeader(max(s.status, http.StatusUnauthorized))
		msg, _ := json.Marshal(s.said + " " + f.Get("password") + " " + f.Get("pid"))
		fmt.Fprintf(w, `{"message":%s}`, msg)
	case "/api/v1/jackett/torrents":
		if s.forget || r.Header.Get("Authorization") != fmt.Sprintf("Bearer made-up-session-%d", s.token) {
			w.WriteHeader(s.expired)
			return
		}
		s.asked = append(s.asked, r.URL.Query())
		if s.answer != nil {
			s.answer(w)
			return
		}
		out := s.list(r.URL.Query())
		if out == "" {
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"message":"none"}`)
			return
		}
		fmt.Fprint(w, out)
	default:
		w.WriteHeader(http.StatusTeapot)
	}
}

func avistazAnswer(name string) string {
	return fmt.Sprintf(`{"data":[{"url":"https://tokensite.test/torrent/1","download":"https://tokensite.test/rss/download/1/abc.torrent","file_name":%q,"info_hash":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA","file_size":"1500","file_count":2,"seed":3,"leech":4,"created_at_iso":"2026-12-01T10:00:00+08:00","download_multiply":0,"upload_multiply":2,"type":"TV-Show","audio":[{"language":"Korean"}],"movie_tv":{"imdb":"tt0012345","tmdb":"33238","tvdb":111}}]}`, name)
}

func avistazRig(t *testing.T) (*passwordRig, *tokenSite) {
	t.Helper()
	card, err := cards.Parse([]byte(avistazCardJSON))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cards.UseForTest(map[string]*cards.Card{card.ID: card}))
	s := &tokenSite{expired: http.StatusUnauthorized, list: func(url.Values) string { return avistazAnswer("Film.2001.1080p.WEB-DL-X.mkv") }}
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
	g := &passwordRig{t: t, st: st, v: v, url: routesServer(t, st, v).URL}
	g.src.ID = addAvistaz(g, s.URL, madeUpPin)
	return g, s
}

func addAvistaz(g *passwordRig, address, pid string) int64 {
	g.t.Helper()
	body, _ := json.Marshal(map[string]any{"name": "Made up " + pid, "format": "site", "site": "tokensite", "url": address, "site_user": madeUpUser, "api_key": madeUpPass, "site_secret": pid,
		"allow_local_network": true, "limits": map[string]int{"gap_ms": 1}})
	ans := do(g.t, "POST", g.url+"/api/v1/sources", string(body), 201)
	var view SourceView
	_ = json.Unmarshal(ans, &view)
	if view.APIKey != secrets.Masked || view.Site != "tokensite" || view.SiteLogin != "password" {
		g.t.Fatalf("view %+v", view)
	}
	signInStates.Delete(view.ID)
	return view.ID
}

// One token serves every search, also after a restart. One the site ended,
// said with either status it uses, is replaced once.
func TestAvistazKeepsAndRenewsToken(t *testing.T) {
	g, s := avistazRig(t)
	for range 3 {
		if err := g.search(); err != nil {
			t.Fatal(err)
		}
	}
	if s.signIns != 1 || s.cookies != 0 {
		t.Fatalf("%d sign-ins, %d calls with a cookie", s.signIns, s.cookies)
	}
	for i, status := range []int{http.StatusUnauthorized, http.StatusPreconditionFailed} {
		s.set(func() { s.token++; s.expired = status })
		g.old()
		if err := g.search(); err != nil || s.signIns != 2+i {
			t.Fatalf("%d: %v, %d sign-ins", status, err, s.signIns)
		}
	}
	if a := g.test(""); !a.OK {
		t.Fatalf("test %+v", a)
	}
}

// A refused sign-in says the site's reason without the secrets in it, and is
// not tried again until a person steps in.
func TestAvistazRefusedSaysWhyOnce(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusUnprocessableEntity} {
		g, s := avistazRig(t)
		s.set(func() { s.status = status; s.said = "Your rank is too low" })
		err := g.search()
		if !loginRefused(err) || !strings.Contains(err.Error(), "TokenSite refused the sign-in: Your rank is too low") {
			t.Fatalf("%d: %v", status, err)
		}
		g.clean(err.Error())
		for range 3 {
			if err := g.search(); !loginRefused(err) || !strings.Contains(err.Error(), "press Test") {
				t.Fatal(err)
			}
		}
		if s.signIns != 1 {
			t.Fatalf("%d sign-ins", s.signIns)
		}
		if a := g.test(""); a.OK || !strings.Contains(a.Text, "Your rank is too low") {
			t.Fatalf("test %+v", a)
		}
	}
}

// A busy or broken site is no refusal: the next search signs in by itself.
func TestAvistazBusyIsNotRefused(t *testing.T) {
	g, s := avistazRig(t)
	for status, kind := range map[int]string{http.StatusTooManyRequests: KindRateLimited, http.StatusBadGateway: KindDown} {
		s.set(func() { s.status = status })
		if err := g.search(); !isKind(err, kind) {
			t.Fatalf("%d: %v", status, err)
		}
	}
	s.set(func() { s.status = 0 })
	if err := g.search(); err != nil {
		t.Fatal(err)
	}
}

// A site that gives a token but takes none is not asked over and over.
func TestAvistazTokenNeverTaken(t *testing.T) {
	g, s := avistazRig(t)
	s.set(func() { s.forget = true })
	for range 4 {
		if err := g.search(); !loginRefused(err) {
			t.Fatal(err)
		}
	}
	if s.signIns != 1 {
		t.Fatalf("%d sign-ins", s.signIns)
	}
}

func TestAvistazNeedsPID(t *testing.T) {
	g, s := avistazRig(t)
	g.src.ID = addAvistaz(g, s.URL, "")
	if err := g.search(); !loginRefused(err) || !strings.Contains(err.Error(), "TokenSite needs your PID") || s.signIns != 0 {
		t.Fatalf("%v, %d sign-ins", err, s.signIns)
	}
}

func TestAvistazReadsRow(t *testing.T) {
	g, _ := avistazRig(t)
	items, err := g.client(false).Search(context.Background(), Query{Title: "Film"})
	if err != nil || len(items) != 1 {
		t.Fatal(items, err)
	}
	it := items[0]
	if it.Title != "Film.2001.1080p.WEB-DL-X.mkv" || it.Link != "https://tokensite.test/rss/download/1/abc.torrent" || it.InfoURL != "https://tokensite.test/torrent/1" ||
		it.InfoHash != strings.Repeat("a", 40) || it.Size != 1500 || it.Files != 2 || *it.Seeders != 3 || *it.Peers != 7 || !it.Freeleech || !it.DoubleUpload ||
		it.IMDb != "12345" || it.TMDb != 33238 || it.TVDB != 111 || !slices.Equal(it.Languages, []string{"ko"}) || it.Published.Format("2006-01-02T15") != "2026-12-01T02" || it.Protocol != "torrent" {
		t.Fatalf("%+v", it)
	}
	src := g.load()
	if head, err := FileHeader(context.Background(), src, g.v); err != nil || head != nil {
		t.Fatalf("the file is asked with %v, %v", head, err)
	}
}

// One odd field or row never loses the rest of the list.
func TestAvistazOddRows(t *testing.T) {
	got, err := parseAvistaz("TokenSite", []byte(`{"data":[
		{"file_name":"","release_title":"By Title 2020","download":"https://x.test/1","movie_tv":[],"audio":null,"seed":null,"download_multiply":null,"created_at_iso":"soon","info_hash":"zz"},
		{"file_name":"No link"},
		{"file_name":2020,"download":["x"]},
		"no row",
		{"file_name":"Half 2020","download":"https://x.test/2","movie_tv":{"imdb":null},"audio":{"a":1},"seed":"5","download_multiply":"0.5","file_size":1.5e9}]}`))
	if err != nil || len(got) != 2 {
		t.Fatal(got, err)
	}
	if a := got[0]; a.Title != "By Title 2020" || a.Freeleech || a.Seeders != nil || a.InfoHash != "" || !a.Published.IsZero() || a.GUID != "https://x.test/1" {
		t.Fatalf("%+v", a)
	}
	if b := got[1]; b.Freeleech || *b.Seeders != 5 || b.Size != 1500000000 {
		t.Fatalf("%+v", b)
	}
	if got, err := parseAvistaz("TokenSite", []byte(`{"data":[]}`)); err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
	for body, want := range map[string]string{`{"message":"Site closed"}`: "TokenSite says: Site closed", `<html>hi</html>`: "not its result list", ``: "not its result list", `{"data":{}}`: "not its result list", `{"data":[{"name":"Renamed","link":"x"}]}`: "not its result list", `{"data":[1,2]}`: "not its result list"} {
		if _, err := parseAvistaz("TokenSite", []byte(body)); !isKind(err, KindBroken) || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s: %v", body, err)
		}
	}
	if _, err := parseAvistaz("TokenSite", []byte(`<form><input type="password"></form>`)); !loginRefused(err) {
		t.Fatal(err)
	}
}

// What is asked, in order, when the site never finds anything.
func TestAvistazAsks(t *testing.T) {
	show := func(season int, ep string) Query {
		return Query{Title: "Some Drama", TV: true, IMDb: "0012345", TMDb: 5, TVDB: 6, Season: season, Episode: ep}
	}
	named := func(q Query) Query { q.IMDb, q.TMDb, q.TVDB = "", 0, 0; return q }
	for name, c := range map[string]struct {
		q    Query
		want []string
	}{
		"newest":           {Query{feed: true}, []string{"type=0"}},
		"newest shows":     {Query{feed: true, Categories: []int{5000, 5040}}, []string{"type=2"}},
		"newest two":       {Query{feed: true, Categories: []int{2000, 5000}}, []string{"type=0"}},
		"movie":            {Query{Title: "Film", Year: 2001, IMDb: "tt0012345", TMDb: 5}, []string{"imdb=tt0012345&type=1", "search=Film+2001&type=1"}},
		"movie by tmdb":    {Query{Title: "Film", TMDb: 5}, []string{"tmdb=5&type=1", "search=Film&type=1"}},
		"no title":         {Query{TMDb: 5}, []string{"tmdb=5&type=1"}},
		"album":            {Query{Music: true, Artist: "AC/DC", Album: "Back"}, []string{"search=AC+DC+Back&type=3"}},
		"later season":     {show(2, "3"), []string{"imdb=tt0012345&search=S02E03&type=2", "search=Some+Drama+S02E03&type=2"}},
		"first season":     {show(1, "323"), []string{"imdb=tt0012345&search=S01E323&type=2", "imdb=tt0012345&search=E323&type=2", "search=Some+Drama+E323&type=2"}},
		"special, by name": {named(show(0, "2")), []string{"search=Some+Drama+S00E02&type=2", "search=Some+Drama&type=2"}},
		"first, by name":   {named(show(1, "5")), []string{"search=Some+Drama+S01E05&type=2", "search=Some+Drama+E05&type=2"}},
		"first, a pack":    {show(1, ""), []string{"imdb=tt0012345&search=S01&type=2", "search=Some+Drama+S01&type=2"}},
		"later pack":       {show(2, ""), []string{"imdb=tt0012345&search=S02&type=2", "search=Some+Drama+S02&type=2"}},
		"special":          {show(0, "2"), []string{"imdb=tt0012345&search=S00E02&type=2", "imdb=tt0012345&type=2", "search=Some+Drama+S00E02&type=2"}},
		"nameless":         {Query{Title: "", TV: true, Season: 1, Episode: "2"}, nil},
		"daily":            {show(2024, "05/12"), []string{"search=Some+Drama+2024+05+12&type=2"}},
		"by other number":  {Query{Title: "Some Drama", TV: true, TVDB: 6, Season: 3, Episode: "4", Words: "88"}, []string{"search=Some+Drama+88&type=2"}},
		"last try":         {Query{Title: "Some Drama 88", TV: true, TVDB: 6, byName: true, running: 88}, []string{"search=Some+Drama+88&type=2"}},
		"tvdb only":        {Query{Title: "Some Drama", TV: true, TVDB: 6, Season: 2}, []string{"search=S02&tvdb=6&type=2", "search=Some+Drama+S02&type=2"}},
	} {
		t.Run(name, func(t *testing.T) {
			g, s := avistazRig(t)
			s.set(func() { s.list = func(url.Values) string { return "" } })
			items, err := g.client(false).siteSearch(context.Background(), c.q, nil)
			if c.want == nil {
				if !errors.Is(err, ErrNothingToSearch) {
					t.Fatal(err)
				}
				return
			}
			// A site whose whole newest list is not there is at another address.
			if whole := c.q.feed; len(items) != 0 || whole != isKind(err, KindBroken) || !whole && err != nil {
				t.Fatal(items, err)
			}
			var got []string
			for _, v := range s.asked {
				if v.Get("in") != "1" || v.Get("limit") != "50" {
					t.Fatalf("%v", v)
				}
				v.Del("in")
				v.Del("limit")
				got = append(got, v.Encode())
			}
			if !slices.Equal(got, c.want) {
				t.Fatalf("asked %q, want %q", got, c.want)
			}
		})
	}
}

// The first answer that holds something ends the search.
func TestAvistazStopsWhenFound(t *testing.T) {
	g, s := avistazRig(t)
	s.set(func() {
		s.list = func(v url.Values) string {
			if v.Get("search") == "E323" {
				return avistazAnswer("Some.Drama.E323.1080p.WEB-DL-X.mkv")
			}
			return ""
		}
	})
	items, err := g.client(false).Search(context.Background(), Query{Title: "Some Drama", TV: true, IMDb: "12345", Season: 1, Episode: "323"})
	if err != nil || len(items) != 1 || len(s.asked) != 2 {
		t.Fatal(items, err, s.asked)
	}
	show := releasename.Parse(items[0].Title, releasename.Hints{Show: true}).Show
	if show == nil || !slices.Equal(show.Seasons, []int{1}) || !slices.Equal(show.Episodes, []int{323}) {
		t.Fatalf("read as %+v", show)
	}
}

// Every way to ask belongs to the search, also late in a busy hour. A search
// the limit cuts short says so and never "nothing found".
func TestAvistazBusyHour(t *testing.T) {
	g, s := avistazRig(t)
	if err := g.search(); err != nil {
		t.Fatal(err)
	}
	s.set(func() { s.asked = nil; s.list = func(url.Values) string { return "" } })
	c := g.client(false)
	c.cfg.PerWindow = 100
	q := Query{Title: "Some Drama", TV: true, IMDb: "12345", Season: 1, Episode: "5"}
	for range 33 {
		if _, err := c.Search(context.Background(), q); err != nil {
			t.Fatal(err)
		}
	}
	if len(s.asked) != 99 {
		t.Fatalf("%d asks for 33 searches", len(s.asked))
	}
	if _, err := c.Search(context.Background(), q); !isKind(err, KindRateLimited) {
		t.Fatalf("cut short: %v", err)
	}
}

// Only the site's own "nothing found" is an empty answer. A moved search
// address is a fault, on a web page or for the whole newest list.
func TestAvistazWrongAddressIsNoEmptyAnswer(t *testing.T) {
	g, s := avistazRig(t)
	page := func(w http.ResponseWriter) {
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, "<!DOCTYPE html>\n<html><title>Page not found</title></html>")
	}
	s.set(func() { s.answer = page })
	if err := g.search(); !isKind(err, KindBroken) {
		t.Fatalf("a web page: %v", err)
	}
	s.set(func() { s.answer = func(w http.ResponseWriter) { w.WriteHeader(http.StatusNotFound) } })
	if err := g.search(); err != nil {
		t.Fatalf("an empty 404: %v", err)
	}
	if a := g.test(""); a.OK {
		t.Fatalf("Test says a site without a newest list works: %+v", a)
	}
}

// The site's API paths hold the word "jackett"; an answer that repeats one is
// not taken for that app.
func TestAvistazAnswerNamingItsPath(t *testing.T) {
	for _, status := range []int{http.StatusNotFound, http.StatusInternalServerError} {
		g, s := avistazRig(t)
		s.set(func() { s.status = status; s.said = "The route api/v1/jackett/auth could not be found." })
		if a := g.test(""); a.OK || strings.Contains(a.Text, "Jackett") {
			t.Fatalf("%d: %+v", status, a)
		}
	}
}

// A search refused right after a good sign-in says the site's reason too.
func TestAvistazSearchRefusedSaysWhy(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusPreconditionFailed} {
		g, s := avistazRig(t)
		s.set(func() {
			s.answer = func(w http.ResponseWriter) {
				w.WriteHeader(status)
				fmt.Fprintf(w, `{"message":"Your rank is too low %s made-up-session-1"}`, madeUpPin)
			}
		})
		err := g.search()
		if !loginRefused(err) || !strings.Contains(err.Error(), "TokenSite refused the sign-in: Your rank is too low") {
			t.Fatal(status, err)
		}
		g.clean(err.Error())
	}
}

// "E01-E16" is read as its 16 episodes and kept. "E01-NN" that may be a pack
// but reads as one episode is left out, so no search, by a person or not, takes
// it for that episode.
func TestAvistazEpisodeRanges(t *testing.T) {
	g, s := avistazRig(t)
	for name, kept := range map[string]bool{"Some.Drama.E01-E16.1080p.WEB-DL-X": true, "Some Drama E01-16.END 1080p-X": true, "Some.Drama.E01~E16.1080p-X": true,
		"Some.Drama.EP01-EP16.1080p-X": true, "Some.Drama.EP01-16.1080p-X": true, "Some.Drama.E01-EP16.1080p-X": true, "Some.Drama.E01.to.E16.1080p-X": true,
		"Some.Drama.E01-E16END.1080p-X": true, "Some.Drama.E01v2-E16v2.1080p-X": true, "Some.Drama.E01–E16.1080p-X": true,
		"Some.Drama.S01E01-E02.1080p-X": true, "Some.Drama.S01.E01-E02.1080p-X": true, "Some.Drama.E01.1080p.WEB-DL-X": true, "Some.Drama.E01-NEXT.1080p-X": true,
		"Some.Drama.E01-1080p-X": true, "Some.Drama.E12 - 3 Days-X": true,
		"Some.Drama.E05-24.1080p-X": false, "Some.Drama.E13～24.1080p-X": false, "Some.Drama.E01 - 16.1080p-X": false} {
		s.set(func() { s.list = func(url.Values) string { return avistazAnswer(name) } })
		for _, hand := range []bool{false, true} {
			got, err := g.client(false).Search(context.Background(), Query{Title: "Some Drama", TV: true, Season: 1, Episode: "1", hand: hand})
			if err != nil || (len(got) > 0) != kept {
				t.Errorf("%s, by hand %v: %d kept, %v", name, hand, len(got), err)
			}
		}
	}
}

// A cookie can't sign in to a token API, so it is neither offered nor taken.
func TestAvistazTakesNoCookie(t *testing.T) {
	g, _ := avistazRig(t)
	do(t, "PUT", fmt.Sprintf("%s/api/v1/sources/%d", g.url, g.src.ID), `{"name":"Made up","site_login":"cookie","api_key":"a=b"}`, 400)
	do(t, "POST", fmt.Sprintf("%s/api/v1/sources/%d/handoff", g.url, g.src.ID), "", 400)
	site, ok := SiteByID("tokensite")
	if !ok || site.SecondName != "PID" || site.SignIn != "password" || site.Uses != siteAvistaz {
		t.Fatalf("%+v", site)
	}
}

// The site's words in a search answer are cleaned and cut like those of a refusal.
func TestAvistazSearchWordsHoldNoSecret(t *testing.T) {
	g, s := avistazRig(t)
	said, _ := json.Marshal(map[string]string{"message": "Closed for " + madeUpUser + " " + madeUpPass + " " + madeUpPin + " made-up-session-1 " + strings.Repeat("x", 500)})
	s.set(func() { s.list = func(url.Values) string { return string(said) } })
	err := g.search()
	if !isKind(err, KindBroken) || !strings.Contains(err.Error(), "TokenSite says: Closed for") || len(err.Error()) > 300 {
		t.Fatal(err)
	}
	g.clean(err.Error())
}

// A download link that holds the PID is stored without it and whole again for
// the Downloader, with no token or cookie beside it.
func TestAvistazDownloadLink(t *testing.T) {
	g, _ := avistazRig(t)
	src := g.load()
	cfg, err := ConfigFor(context.Background(), src, g.v)
	if err != nil {
		t.Fatal(err)
	}
	link := src.URL + "/rss/download/1/" + madeUpPin + ".torrent"
	kept := cleanLink(link, secretValues(cfg))
	g.clean(kept)
	got, err := GrabLink(context.Background(), g.st, g.v, domain.Release{SourceID: src.ID, LinkRef: kept})
	if err != nil || got != link {
		t.Fatal(got, err)
	}
}
