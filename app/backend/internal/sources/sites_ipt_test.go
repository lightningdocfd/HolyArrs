package sources

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func iptClient(url, key, user string) *Client {
	return New(Config{URL: url, Format: "site", Site: "iptorrents", Protocol: "torrent", AllowLocal: true, APIKey: key, SiteUser: user})
}

func iptCookieClient(url, cookie, agent string) *Client {
	return New(Config{URL: url, Format: "site", Site: "iptorrents-cookie", Protocol: "torrent", AllowLocal: true, APIKey: cookie, SiteAgent: agent})
}

func TestIPTorrentsPasskey(t *testing.T) {
	t.Parallel()
	var seen []string
	srv := siteServer(t, "iptorrents.rss", func(r *http.Request, _ string) {
		if r.URL.Path != "/t.rss" || r.Header.Get("Cookie") != "" {
			t.Errorf("request %s cookie %q", r.URL, r.Header.Get("Cookie"))
		}
		seen = append(seen, r.URL.RawQuery)
	})
	c := iptClient(srv.URL, " rsskey1 ", "77")
	items, err := c.Search(context.Background(), Query{Title: "Sample Show", TV: true, Season: 1, Episode: "2"})
	if err != nil || len(items) != 2 {
		t.Fatalf("items %v err %v", items, err)
	}
	a, b := items[0], items[1]
	if a.Title != "Sample Show S01E02 1080p WEB h264-GROUP" || a.Protocol != "torrent" || a.Size != 1567663063 || a.Published.IsZero() ||
		a.Seeders == nil || *a.Seeders != 1204 || a.Peers == nil || *a.Peers != 1241 || a.GUID != "https://iptorrents.com/t/1001" ||
		a.Link != "https://iptorrents.com/download.php/1001/Sample.Show.S01E02.1080p.WEB.h264-GROUP.torrent?torrent_pass=rsskey1" {
		t.Fatalf("first %+v", a)
	}
	// With no enclosure the size comes from the description; no seeders is said, not left unknown.
	if b.Title != "Sample Film 2008 720p BluRay x264-OTHER & Co" || b.Size != 812<<20 || b.Seeders == nil || *b.Seeders != 0 || *b.Peers != 0 {
		t.Fatalf("second %+v", b)
	}
	// Stored links never keep the passkey.
	if l := hideKeys(a.Link, secretValues(c.cfg)); strings.Contains(l, "rsskey1") || !strings.Contains(l, hidden) {
		t.Fatalf("hidden link %s", l)
	}
	// Each call names the site's categories: the RSS is empty without them.
	for _, q := range []Query{{Title: "Sample Film", Year: 2008}, {Music: true, Artist: "Sample", Album: "Record"}} {
		if _, err := c.Search(context.Background(), q); err != nil {
			t.Fatal(err)
		}
	}
	for _, cats := range [][]int{nil, {5000, 5040}} {
		if _, err := c.Feed(context.Background(), cats); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{
		"u=77;tp=rsskey1;73;60;download;q=Sample+Show+S01E02",
		"u=77;tp=rsskey1;72;60;download;q=Sample+Film+2008",
		"u=77;tp=rsskey1;75;download;q=Sample+Record",
		"u=77;tp=rsskey1;72;60;73;75;download",
		"u=77;tp=rsskey1;73;60;download",
	}
	if !slices.Equal(seen, want) {
		t.Fatalf("calls\n got %q\nwant %q", seen, want)
	}
}

// A wrong user id or passkey is a refused sign-in, and a missing one asks nobody.
func TestIPTorrentsRefused(t *testing.T) {
	t.Parallel()
	calls := 0
	srv := siteServer(t, "iptorrents_login.html", func(*http.Request, string) { calls++ })
	gone := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(gone.Close)
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(502) }))
	t.Cleanup(down.Close)
	var se *Error
	for _, url := range []string{srv.URL, gone.URL} {
		if _, err := iptClient(url, "wrong", "77").Search(context.Background(), Query{Title: "x"}); !errors.As(err, &se) || se.Kind != KindLoginRefused {
			t.Fatalf("%s: err %v", url, err)
		}
	}
	if _, err := iptClient(down.URL, "rsskey1", "77").Search(context.Background(), Query{Title: "x"}); !errors.As(err, &se) || se.Kind == KindLoginRefused {
		t.Fatalf("502: %v", err)
	}
	// A key with no user id, such as an old one-line "u=..;tp=..", is never sent.
	calls = 0
	for _, c := range [][2]string{{"rsskey1", ""}, {"u=77; tp=rsskey1", ""}, {"", "77"}, {"uid=1; pass=topsecret", "77"}, {"u=77;tp=topsecret", "77"}, {"https://x/t.rss?topsecret", "77"}} {
		if _, err := iptClient(srv.URL, c[0], c[1]).Search(context.Background(), Query{Title: "x"}); !errors.As(err, &se) || se.Kind != KindLoginRefused || strings.Contains(err.Error(), "topsecret") {
			t.Fatalf("%q: err %v", c, err)
		}
	}
	if calls != 0 {
		t.Fatalf("%d requests were sent", calls)
	}
}

// The cookie card sends the pasted cookie and the browser's user agent.
func TestIPTorrentsCookie(t *testing.T) {
	t.Parallel()
	srv := siteServer(t, "iptorrents.html", func(r *http.Request, _ string) {
		if r.URL.Path != "/t" || r.URL.Query().Get("q") != "Sample Show S01E02" || r.Header.Get("Cookie") != "uid=1234; pass=cookiepass" || r.Header.Get("User-Agent") != "Mozilla/5.0 Test" {
			t.Errorf("request %s cookie %q agent %q", r.URL, r.Header.Get("Cookie"), r.Header.Get("User-Agent"))
		}
	})
	c := iptCookieClient(srv.URL, "Cookie: uid=1234; pass=cookiepass;\n", " Mozilla/5.0 Test ")
	items, err := c.Search(context.Background(), Query{Title: "Sample Show", TV: true, Season: 1, Episode: "2"})
	if err != nil || len(items) != 2 {
		t.Fatalf("items %v err %v", items, err)
	}
	a, b := items[0], items[1]
	if a.Title != "Sample Show S01E02 1080p WEB h264-GROUP" || *a.Seeders != 1204 || *a.Peers != 1241 || a.Size < 1500000000 || a.Size > 1600000000 ||
		a.Link != srv.URL+"/download.php/1001/Sample.Show.S01E02.1080p.WEB.h264-GROUP.torrent" {
		t.Fatalf("first %+v", a)
	}
	if b.Title != "Sample Film 2008 720p BluRay x264-OTHER & Co" || *b.Seeders != 9 || b.Size != 812<<20 {
		t.Fatalf("second %+v", b)
	}
	if a.GUID != srv.URL+"/t/1001" || b.GUID != srv.URL+"/details.php?id=1002" {
		t.Fatalf("guids %q %q", a.GUID, b.GUID)
	}
}

// The real pages: an outer table, rows with no end tags, a tooltip in the name.
func TestIPTorrentsCookieRealPages(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("testdata/sites/iptorrents_cookie.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, page := range []string{string(raw), strings.ReplaceAll(string(raw), "</td>", "")} {
		items, err := readPage(t, "iptorrents-cookie", "https://example.com", page)
		if err != nil || len(items) != 1 || items[0].Size != 3<<29 {
			t.Fatalf("cookie page: %+v, %v", items, err)
		}
		if items[0].Title != "Snoopy Presents 12 Days of Snoopy 2026 1080p DSNP WEB-DL DDP 5 1 H264-SPWEB" || items[0].Seeders == nil || *items[0].Seeders != 38 || *items[0].Peers != 39 {
			t.Fatalf("cookie page metadata: %+v", items[0])
		}
	}
	net, err := os.ReadFile("testdata/sites/iptorrents_cookie_raw.html")
	if err != nil {
		t.Fatal(err)
	}
	items, err := readPage(t, "iptorrents-cookie", "https://example.com", string(net))
	if err != nil || len(items) != 2 {
		t.Fatalf("network response: %+v, %v", items, err)
	}
	// Rows with files but no readable name are a changed page, not an empty search.
	odd := `<table id="torrents"><tr><td><a href="/x/9">Name</a></td><td><a href="/download.php/9/n.torrent"></a></td></tr></table>`
	var se *Error
	if _, err := readPage(t, "iptorrents-cookie", "https://example.com", odd); !errors.As(err, &se) || se.Kind != KindBroken {
		t.Fatalf("odd page err %v", err)
	}
	if got, err := readPage(t, "iptorrents-cookie", "https://example.com", `<table id="torrents"><tr><td>No Torrents Found!</td></tr></table>`); err != nil || len(got) != 0 {
		t.Fatalf("empty page %v %v", got, err)
	}
	for _, size := range []string{"1.5 GB", "1.5&nbsp;GB", "1.5\u00a0GB", "1.5\u202fGB", "1.5<br>GB"} {
		// No files column, and a size in the name that is not the torrent's.
		page := `<table id="torrents"><tr><td></td><td class="al"><a class="hv" href="/t/9">Sample 2GB x264</a></td><td></td><td><a href="/download.php/9/s.torrent"></a></td><td>0</td><td>` + size + `</td><td>102</td><td>38</td><td>1</td></tr></table>`
		got, err := readPage(t, "iptorrents-cookie", "https://example.com", page)
		if err != nil || len(got) != 1 || got[0].Size != 3<<29 || *got[0].Seeders != 38 || *got[0].Peers != 39 {
			t.Fatalf("no files column, %q: %+v, %v", size, got, err)
		}
	}
	for i, want := range []struct {
		id             string
		size           int64
		seeders, peers int
	}{{"7854327", 3 << 29, 38, 39}, {"7846350", 796 << 20, 49, 49}} {
		it := items[i]
		if it.GUID != "https://example.com/t/"+want.id || it.Size != want.size || *it.Seeders != want.seeders || *it.Peers != want.peers || !strings.Contains(it.Link, "/download.php/"+want.id+"/") {
			t.Fatalf("result %d: %+v", i, it)
		}
	}
}

func TestIPTorrentsCookieRefused(t *testing.T) {
	t.Parallel()
	srv := siteServer(t, "iptorrents_login.html", func(*http.Request, string) {})
	deny := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }))
	t.Cleanup(deny.Close)
	var se *Error
	for _, url := range []string{srv.URL, deny.URL} {
		_, err := iptCookieClient(url, "uid=1; pass=oldpass", "").Search(context.Background(), Query{Title: "x"})
		if !errors.As(err, &se) || se.Kind != KindLoginRefused || strings.Contains(err.Error(), "oldpass") {
			t.Fatalf("%s: err %v", url, err)
		}
	}
	if _, err := iptCookieClient(srv.URL, "", "").Search(context.Background(), Query{Title: "x"}); !errors.As(err, &se) || !strings.Contains(se.Msg, "needs your browser cookie") {
		t.Fatalf("empty err %v", err)
	}
}

// A cookie Source gives its cookie and agent for fetching a Release file, a
// passkey Source nothing: its links carry the passkey.
func TestFileHeaderIPTorrents(t *testing.T) {
	ref := int64(1)
	src := domain.Source{URL: "https://iptorrents.com", Format: "site", SecretRef: &ref,
		Extra: map[string]string{"site": "iptorrents-cookie", extraSiteAgent: "Mozilla/5.0 Test"}}
	h, err := FileHeader(context.Background(), src, oneSecret("uid=1; pass=cookiepass"))
	if err != nil || h.Get("Cookie") != "uid=1; pass=cookiepass" || h.Get("User-Agent") != "Mozilla/5.0 Test" {
		t.Fatalf("header %v, %v", h, err)
	}
	cfg, _ := ConfigFor(context.Background(), src, oneSecret("uid=1234; pass=cookiepass"))
	if s := secretValues(cfg); !slices.Contains(s, "cookiepass") {
		t.Fatalf("secrets %v", s)
	}
	src.Extra = map[string]string{"site": "iptorrents", extraSiteUser: "1234"}
	if h, _ := FileHeader(context.Background(), src, oneSecret("passkey99")); h != nil {
		t.Fatalf("passkey: %v", h)
	}
	src.Extra = map[string]string{"site": "knaben"}
	if h, _ := FileHeader(context.Background(), src, oneSecret("uid=1; pass=x")); h != nil {
		t.Fatalf("knaben: %v", h)
	}
}

func TestSiteUserIsKept(t *testing.T) {
	t.Parallel()
	srv, _ := sourceServer(t)
	raw := string(do(t, "POST", srv.URL+"/api/v1/sources", `{"name":"IPT C","format":"site","site":"iptorrents-cookie","site_agent":"Mozilla/5.0 Test","api_key":"uid=1; pass=secretcookie"}`, 201))
	var x SourceView
	if _ = json.Unmarshal([]byte(raw), &x); strings.Contains(raw, "secretcookie") || x.SiteAgent != "Mozilla/5.0 Test" || x.APIKey == "" {
		t.Fatalf("added %s", raw)
	}
	// The whole line is refused at the save too, and the old pair names the site to choose.
	for body, want := range map[string]string{
		`{"name":"P","format":"site","site":"iptorrents","site_user":"5","api_key":"u=5;tp=topsecret"}`:    "paste only the key",
		`{"name":"P","format":"site","site":"iptorrents","site_login":"cookie","api_key":"uid=1; pass=x"}`: "IPTorrents (cookie) (iptorrents-cookie)",
	} {
		if got := string(do(t, "POST", srv.URL+"/api/v1/sources", body, 400)); !strings.Contains(got, want) || strings.Contains(got, "topsecret") {
			t.Fatalf("want %q in %s", want, got)
		}
	}
	// The Test button says what is missing, not only that it was refused.
	raw = string(do(t, "POST", srv.URL+"/api/v1/sources", `{"name":"L","format":"site","site":"iptorrents","api_key":"barekey"}`, 201))
	x = SourceView{}
	_ = json.Unmarshal([]byte(raw), &x)
	if got := string(do(t, "POST", srv.URL+"/api/v1/sources/"+strconv.FormatInt(x.ID, 10)+"/test", "", 200)); !strings.Contains(got, "IPTorrents needs your user id and your passkey") {
		t.Fatalf("test %s", got)
	}
	do(t, "POST", srv.URL+"/api/v1/sources", `{"name":"K","format":"site","site":"knaben","site_login":"cookie"}`, 400)
}
