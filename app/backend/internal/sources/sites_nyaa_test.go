package sources

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	nyaaAnime   = "1_0"
	nyaaTracker = "http://nyaa.tracker.wf:7777/announce"
)

func TestNyaaText(t *testing.T) {
	t.Parallel()
	cases := []struct {
		q    Query
		want string
	}{
		// Anime episodes are named "Show - 05", so the number goes without S01E.
		// 1 to 9 are written "05" or "5": both in one call.
		{Query{Title: "Copper Valley", TV: true, Season: 1, Episode: "5"}, "Copper Valley (05|5)"},
		{Query{Title: "Copper Valley", TV: true, Season: 1, Episode: "12"}, "Copper Valley 12"},
		{Query{Title: "Copper Valley 05", TV: true, running: 5}, "Copper Valley (05|5)"},
		{Query{Title: "Copper Valley 112", TV: true, running: 112}, "Copper Valley 112"},
		// A title that only ends in a number is searched as it is.
		{Query{Title: "Area 01", TV: true}, "Area 01"},
		{Query{Title: "Copper Valley", TV: true, Season: 1, Episode: "0"}, "Copper Valley"},
		{Query{Title: "Copper Valley", TV: true, Season: 2, Episode: "112"}, "Copper Valley 112"},
		// A season, a movie (no year) and the absolute search, whose title has the number already.
		{Query{Title: "Copper Valley", TV: true, Season: 2}, "Copper Valley"},
		{Query{Title: "Copper Valley: The Movie", Year: 2005}, "Copper Valley The Movie"},
		{Query{Title: "Copper Valley 17", TV: true}, "Copper Valley 17"},
		{Query{Title: "Daily", TV: true, Season: 2026, Episode: "11/12"}, "Daily"},
		{Query{feed: true, Title: "x"}, ""},
	}
	for _, c := range cases {
		if got := nyaaText(c.q); got != c.want {
			t.Errorf("nyaaText(%+v) = %q, want %q", c.q, got, c.want)
		}
	}
}

func TestNyaaSearchAndFeed(t *testing.T) {
	t.Parallel()
	var seen []url.Values
	srv := siteServer(t, "nyaa.rss", func(r *http.Request, _ string) { seen = append(seen, r.URL.Query()) })
	c := siteClient(srv.URL, "nyaa", "")
	items, err := c.Search(context.Background(), Query{Title: "Copper Valley", TV: true, Season: 1, Episode: "5"})
	if err != nil {
		t.Fatal(err)
	}
	// The anime music video is left out; the other three come back.
	if len(items) != 3 {
		t.Fatalf("items %+v", items)
	}
	ep := items[0]
	hash := "0123456789abcdef0123456789abcdef01234567"
	if ep.Title != "[SubGrp] Copper Valley - 05 (1080p) [ABCD1234].mkv" || ep.InfoHash != hash || ep.Protocol != "torrent" ||
		ep.Seeders == nil || *ep.Seeders != 42 || ep.Peers == nil || *ep.Peers != 45 || ep.Size != 1503238553 /* 1.4 GiB */ ||
		ep.InfoURL != "https://nyaa.si/view/1900001" || ep.GUID != "https://nyaa.si/view/1900001" ||
		!ep.Published.Equal(time.Date(2026, 12, 3, 18, 30, 0, 0, time.UTC)) {
		t.Fatalf("episode %+v", ep)
	}
	m, err := url.Parse(ep.Link)
	if err != nil || m.Scheme != "magnet" || m.Query().Get("xt") != "urn:btih:"+hash ||
		m.Query().Get("dn") != ep.Title || m.Query().Get("tr") != nyaaTracker {
		t.Fatalf("magnet %q", ep.Link)
	}
	// Upper-case hashes are read; a dead release keeps its zero.
	if items[1].InfoHash != "89abcdef0123456789abcdef0123456789abcdef" || items[1].Seeders == nil || *items[1].Seeders != 0 || items[1].Size != 367211315 /* 350.2 MiB */ {
		t.Fatalf("second %+v", items[1])
	}
	// No valid info hash: the torrent file link stands in for the magnet.
	if b := items[2]; b.InfoHash != "" || b.Link != "https://nyaa.si/download/1900004.torrent" || *b.Seeders != 120 {
		t.Fatalf("batch %+v", b)
	}

	if _, err := c.Feed(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 2 {
		t.Fatalf("calls %v", seen)
	}
	s, f := seen[0], seen[1]
	if s.Get("page") != "rss" || s.Get("c") != nyaaAnime || s.Get("f") != "0" || s.Get("q") != "Copper Valley (05|5)" || s.Get("s") != "seeders" || s.Get("o") != "desc" {
		t.Fatalf("search %v", s)
	}
	// The newest list asks for no words and keeps Nyaa's newest-first order.
	if f.Get("page") != "rss" || f.Get("c") != nyaaAnime || f.Has("q") || f.Has("s") {
		t.Fatalf("feed %v", f)
	}
}

func TestNyaaSameSearchOnce(t *testing.T) {
	t.Parallel()
	var seen []string
	srv := siteServer(t, "nyaa.rss", func(r *http.Request, _ string) { seen = append(seen, r.URL.Query().Get("q")) })
	c := siteClient(srv.URL, "nyaa", "")
	ctx := context.Background()
	// Episode 5 of the first season, then its running number: the same words.
	first, err := c.Search(ctx, Query{Title: "Copper Valley", TV: true, Season: 1, Episode: "5"})
	if err != nil {
		t.Fatal(err)
	}
	first[0].Title = "changed by the caller"
	again, err := c.Search(ctx, Query{Title: "Copper Valley 05", TV: true, running: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(seen) != 1 || len(again) != 3 || again[0].Title == "changed by the caller" {
		t.Fatalf("calls %q, answer %+v", seen, again)
	}
	// Other words, and the newest list, are asked for each time.
	if _, err := c.Search(ctx, Query{Title: "Copper Valley", TV: true, Season: 1, Episode: "6"}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := c.Feed(ctx, nil); err != nil {
			t.Fatal(err)
		}
	}
	if len(seen) != 4 || seen[1] != "Copper Valley (06|6)" {
		t.Fatalf("calls %q", seen)
	}
	// Past nyaaRepeat the same words are asked again.
	c.mu.Lock()
	for k, a := range c.nyaaRecent {
		a.at = time.Now().Add(-nyaaRepeat)
		c.nyaaRecent[k] = a
	}
	c.mu.Unlock()
	if _, err := c.Search(ctx, Query{Title: "Copper Valley", TV: true, Season: 1, Episode: "6"}); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 5 {
		t.Fatalf("calls %q", seen)
	}
}

func TestNyaaOddAnswers(t *testing.T) {
	t.Parallel()
	// A page in place of the RSS (the site down, or a check page in front of it).
	_, err := parseCard(testCard(t, "nyaa"), "https://example.org", []byte("<!DOCTYPE html><html><body>Checking your browser</body></html>"))
	var se *Error
	if !errors.As(err, &se) || se.Kind != KindBroken {
		t.Fatalf("html: %v", err)
	}
	// A search with no hit is an empty channel.
	items, err := parseCard(testCard(t, "nyaa"), "https://example.org", []byte(`<?xml version="1.0"?><rss version="2.0" xmlns:nyaa="https://nyaa.si/xmlns/nyaa"><channel><title>Nyaa</title></channel></rss>`))
	if err != nil || len(items) != 0 {
		t.Fatalf("empty %v %v", items, err)
	}
	// Music is not on the anime categories: no call at all.
	c := siteClient("http://127.0.0.1:1", "nyaa", "")
	if items, err := c.siteSearch(context.Background(), Query{Music: true, Artist: "a", Album: "b"}, nil); err != nil || items != nil {
		t.Fatalf("music %v %v", items, err)
	}
}

func TestNyaaSourceAdd(t *testing.T) {
	t.Parallel()
	srv, _ := sourceServer(t)
	var x SourceView
	_ = json.Unmarshal(do(t, "POST", srv.URL+"/api/v1/sources", `{"name":"Nyaa","format":"site","site":"nyaa"}`, 201), &x)
	if x.Site != "nyaa" || x.Protocol != "torrent" || x.URL != "https://nyaa.si" || !slices.Equal(x.Kinds, []string{"movie", "tv"}) ||
		x.Limits.GapMS != 5000 || x.Limits.SearchesPerWindow != 200 || !x.UseFor.Feed || !x.UseFor.AutoSearch || !x.UseFor.HandSearch {
		t.Fatalf("nyaa defaults %+v", x)
	}
	if s, ok := SiteByID("nyaa"); !ok || s.Name != "Nyaa" || s.Private || !strings.HasPrefix(s.URL, "https://") {
		t.Fatalf("site %+v", s)
	}
}

// A repeated search is answered before the gap and the hourly count, even
// with a search under another name in between.
func TestNyaaRepeatSpendsNothing(t *testing.T) {
	t.Parallel()
	var seen []string
	srv := siteServer(t, "nyaa.rss", func(r *http.Request, _ string) { seen = append(seen, r.URL.Query().Get("q")) })
	c := New(Config{URL: srv.URL, Format: "site", Site: "nyaa", Protocol: "torrent", AllowLocal: true, PerWindow: 2, Window: time.Hour, GapMS: 60000})
	ctx := context.Background()
	start := time.Now()
	for _, q := range []Query{
		{Title: "Copper Valley", TV: true, Season: 1, Episode: "5"},
		{Title: "Copper Valley 05", TV: true, running: 5},
		{Title: "Copper Valley", TV: true, Season: 1, Episode: "5"},
	} {
		if _, err := c.Search(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if len(seen) != 1 || len(c.hits) != 1 || time.Since(start) > 30*time.Second {
		t.Fatalf("calls %q, counted %d, took %v", seen, len(c.hits), time.Since(start))
	}
	c.cfg.GapMS = 0
	if _, err := c.Search(ctx, Query{Title: "Dou no Tani", TV: true, Season: 1, Episode: "5"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Search(ctx, Query{Title: "Copper Valley", TV: true, Season: 1, Episode: "5"}); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 2 {
		t.Fatalf("calls %q", seen)
	}
}
