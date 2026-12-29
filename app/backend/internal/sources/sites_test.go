package sources

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// siteServer serves one saved fixture and records each request.
func siteServer(t *testing.T, fixture string, check func(r *http.Request, body string)) *httptest.Server {
	t.Helper()
	data, err := os.ReadFile("testdata/sites/" + fixture)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		check(r, string(b))
		_, _ = w.Write(data)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func siteClient(url, site, key string) *Client {
	return New(Config{URL: url, Format: "site", Site: site, Protocol: "torrent", AllowLocal: true, APIKey: key})
}

func TestSiteText(t *testing.T) {
	t.Parallel()
	cases := []struct {
		q    Query
		want string
	}{
		{Query{Title: "Big Buck Bunny", Year: 2008}, "Big Buck Bunny 2008"},
		{Query{Title: "Show", TV: true, Season: 1, Episode: "2"}, "Show S01E02"},
		{Query{Title: "Show", TV: true, Season: 3}, "Show S03"},
		{Query{Title: "Daily", TV: true, Season: 2026, Episode: "11/12"}, "Daily 2026 11 12"},
		{Query{Music: true, Artist: "Artist", Album: "Album"}, "Artist Album"},
		{Query{feed: true, Title: "x"}, ""},
	}
	for _, c := range cases {
		if got := siteText(c.q); got != c.want {
			t.Errorf("siteText(%+v) = %q, want %q", c.q, got, c.want)
		}
	}
}

func TestKnabenSearch(t *testing.T) {
	t.Parallel()
	srv := siteServer(t, "knaben.json", func(r *http.Request, body string) {
		var b map[string]any
		_ = json.Unmarshal([]byte(body), &b)
		if r.Method != http.MethodPost || r.URL.Path != "/v1" || b["query"] != "Big Buck Bunny 2008" || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("request %s %s %s", r.Method, r.URL.Path, body)
		}
		if cats, _ := b["categories"].([]any); len(cats) != 1 || cats[0] != float64(3000000) {
			t.Errorf("categories %v", b["categories"])
		}
	})
	items, err := siteClient(srv.URL, "knaben", "").Search(context.Background(), Query{Title: "Big Buck Bunny", Year: 2008})
	if err != nil || len(items) != 3 {
		t.Fatalf("items %d err %v", len(items), err)
	}
	it := items[0]
	if it.Title != "Big Buck Bunny (2008) 720p Bluray nHD x264-NhaNc3" || it.Size != 219538056 || it.Seeders == nil ||
		!strings.HasPrefix(it.Link, "magnet:") || it.InfoHash != "a9df29de659e590a8ad3cb084407be38ec2ce4f2" || it.Published.IsZero() {
		t.Fatalf("item %+v", it)
	}
}

func TestTorrentsCSVSearch(t *testing.T) {
	t.Parallel()
	var calls int
	srv := siteServer(t, "torrentscsv.json", func(r *http.Request, _ string) {
		calls++
		if q := r.URL.Query().Get("q"); r.URL.Path != "/service/search" || q != "Show S01E02" && q != "linux" {
			t.Errorf("request %s", r.URL)
		}
	})
	c := siteClient(srv.URL, "torrentscsv", "")
	items, err := c.Search(context.Background(), Query{Title: "Show", TV: true, Season: 1, Episode: "2"})
	if err != nil || len(items) != 1 {
		t.Fatalf("items %v err %v", items, err)
	}
	it := items[0]
	if it.InfoHash != "dd8255ecdc7ca55fb0bbf81323d87062db1f6d1c" || *it.Seeders != 348 || *it.Peers != 403 || it.Size != 276445467 ||
		!strings.HasPrefix(it.Link, "magnet:?xt=urn:btih:dd8255") {
		t.Fatalf("item %+v", it)
	}
	// The site has no newest list, so the feed is empty and makes no call.
	if feed, err := c.Feed(context.Background(), nil); err != nil || len(feed) != 0 {
		t.Fatalf("feed %v %v", feed, err)
	}
	if n, err := c.Test(context.Background()); err != nil || n != 1 || calls != 2 {
		t.Fatalf("test %d %v calls %d", n, err, calls)
	}
}

func TestSubsPleaseSearch(t *testing.T) {
	t.Parallel()
	var seen []string
	srv := siteServer(t, "subsplease.json", func(r *http.Request, _ string) { seen = append(seen, r.URL.RawQuery) })
	c := siteClient(srv.URL, "subsplease", "")
	items, err := c.Search(context.Background(), Query{Title: "Sousou no Frieren", TV: true, Season: 1, Episode: "11"})
	if err != nil || len(items) == 0 {
		t.Fatalf("items %v err %v", items, err)
	}
	for _, it := range items {
		if !strings.HasPrefix(it.Title, "[SubsPlease]") || len(it.InfoHash) != 40 || it.Size <= 0 || it.Published.IsZero() {
			t.Fatalf("item %+v", it)
		}
	}
	if _, err := c.Feed(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 2 || !strings.Contains(seen[0], "f=search") || !strings.Contains(seen[0], "s=Sousou+no+Frieren") || !strings.Contains(seen[1], "f=latest") {
		t.Fatalf("calls %v", seen)
	}
	if got, _ := parseCard(testCard(t, "subsplease"), "https://example.org", []byte("[]")); len(got) != 0 {
		t.Fatal("empty answer")
	}
}

// route: GET /api/v1/sources/sites
func TestSiteSourceAdd(t *testing.T) {
	t.Parallel()
	srv, _ := sourceServer(t)
	var sites struct {
		Sites []Site `json:"sites"`
	}
	_ = json.Unmarshal(do(t, "GET", srv.URL+"/api/v1/sources/sites", "", 200), &sites)
	if len(sites.Sites) != 24 {
		t.Fatalf("sites %+v", sites)
	}
	var x SourceView
	_ = json.Unmarshal(do(t, "POST", srv.URL+"/api/v1/sources", `{"name":"Knaben","format":"site","site":"knaben"}`, 201), &x)
	if x.Format != "site" || x.Site != "knaben" || x.Protocol != "torrent" || x.URL != "https://api.knaben.org" ||
		x.Limits.GapMS != 2000 || x.Limits.SearchesPerWindow != 100 || !x.UseFor.AutoSearch {
		t.Fatalf("added %+v", x)
	}
	_ = json.Unmarshal(do(t, "POST", srv.URL+"/api/v1/sources", `{"name":"SP","format":"site","site":"subsplease"}`, 201), &x)
	if len(x.Kinds) != 1 || x.Kinds[0] != "tv" {
		t.Fatalf("subsplease kinds %v", x.Kinds)
	}
	_ = json.Unmarshal(do(t, "POST", srv.URL+"/api/v1/sources", `{"name":"TCSV","format":"site","site":"torrentscsv"}`, 201), &x)
	if x.UseFor.Feed || !x.UseFor.AutoSearch || !x.UseFor.HandSearch {
		t.Fatalf("torrentscsv use_for %+v", x.UseFor)
	}
	_ = json.Unmarshal(do(t, "POST", srv.URL+"/api/v1/sources", `{"name":"YTS","format":"site","site":"yts"}`, 201), &x)
	if x.Site != "yts" || x.URL != "https://movies-api.accel.li" || len(x.Kinds) != 1 || x.Kinds[0] != "movie" || x.Limits.GapMS != 2500 || !x.UseFor.Feed || !x.UseFor.AutoSearch || !x.UseFor.HandSearch {
		t.Fatalf("yts defaults %+v", x)
	}
	do(t, "POST", srv.URL+"/api/v1/sources", `{"name":"Nope","format":"site","site":"other"}`, 400)
	do(t, "POST", srv.URL+"/api/v1/sources", `{"name":"Nope","format":"site","site":"knaben","protocol":"usenet"}`, 400)
	raw := string(do(t, "POST", srv.URL+"/api/v1/sources", `{"name":"IPT","format":"site","site":"iptorrents","site_user":" 2134 ","api_key":"your-passkey"}`, 201))
	if strings.Contains(raw, "your-passkey") {
		t.Fatalf("key shown %s", raw)
	}
	// The user id is not a secret: it is shown, kept when not sent, and must be digits.
	if _ = json.Unmarshal([]byte(raw), &x); x.SiteUser != "2134" || x.APIKey == "" {
		t.Fatalf("added %+v", x)
	}
	id := strconv.FormatInt(x.ID, 10)
	_ = json.Unmarshal(do(t, "PUT", srv.URL+"/api/v1/sources/"+id, `{"name":"IPT 2"}`, 200), &x)
	if x.SiteUser != "2134" || x.Site != "iptorrents" {
		t.Fatalf("after a rename %+v", x)
	}
	_ = json.Unmarshal(do(t, "PUT", srv.URL+"/api/v1/sources/"+id, `{"name":"IPT 2","site_user":"99"}`, 200), &x)
	if x.SiteUser != "99" {
		t.Fatalf("after a new user id %+v", x)
	}
	do(t, "PUT", srv.URL+"/api/v1/sources/"+id, `{"name":"IPT 2","site_user":"me@example.org"}`, 400)
}

type oneSecret string

func (s oneSecret) Get(context.Context, int64) (string, error) { return string(s), nil }

// A feed read asks Knaben only for the kinds the feed wants, so its
// 100 newest items are not mostly games and music.
func TestKnabenFeedCategories(t *testing.T) {
	t.Parallel()
	cases := []struct {
		q    Query
		want []int
	}{
		{Query{feed: true, Categories: []int{2000}}, []int{3000000}},
		{Query{feed: true, Categories: []int{2000, 2040, 5000, 5040}}, []int{3000000, 2000000}},
		{Query{feed: true, Categories: []int{2000, 5000, 3000, 3040}}, []int{3000000, 2000000, 1000000}},
		{Query{feed: true, Categories: []int{3000}}, []int{1000000}},
		{Query{feed: true}, []int{3000000, 2000000, 1000000}},
		{Query{feed: true, Categories: []int{7000}}, []int{3000000, 2000000, 1000000}},
		{Query{TV: true, Title: "x"}, []int{2000000}},
		{Query{Music: true, Artist: "x"}, []int{1000000}},
		{Query{Title: "x"}, []int{3000000}},
	}
	knaben := testCard(t, "knaben")
	for _, c := range cases {
		b, _, err := cardRequest(knaben, "https://api.knaben.org", c.q, "", "")
		var body struct {
			Categories []int `json:"categories"`
		}
		if err == nil {
			err = json.Unmarshal(b.Body, &body)
		}
		slices.Sort(body.Categories)
		slices.Sort(c.want)
		if err != nil || !slices.Equal(body.Categories, c.want) {
			t.Errorf("%+v: got %v want %v (%v)", c.q, body.Categories, c.want, err)
		}
	}
}
