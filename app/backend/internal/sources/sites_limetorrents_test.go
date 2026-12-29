package sources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLimeTorrentsSearchAndFeed(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.URL.RequestURI())
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel><item>
  <title>The.Matrix.1999.1080p.BluRay.x264-GRP</title>
  <link>https://www.limetorrents.lol/The-Matrix-torrent-123.html</link>
  <pubDate>Mon, 09 Dec 2026 12:00:00 +0000</pubDate>
  <size>2147483648</size>
  <description>Seeds: 31 , Leechers 4, Size: 2.00 GB</description>
  <enclosure url="http://itorrents.org/torrent/ABCDEF0123456789ABCDEF0123456789ABCDEF01.torrent" length="2147483648" type="application/x-bittorrent" />
</item></channel></rss>`))
	}))
	defer srv.Close()

	c := siteClient(srv.URL, "limetorrents", "")
	items, err := c.Search(context.Background(), Query{Title: "The Matrix", Year: 1999})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("got %d items, want 1", len(items))
	}
	it := items[0]
	if it.InfoHash != "abcdef0123456789abcdef0123456789abcdef01" || it.Size != 2147483648 ||
		*it.Seeders != 31 || *it.Peers != 35 ||
		!strings.HasPrefix(it.Link, "magnet:?xt=urn:btih:abcdef0123456789abcdef0123456789abcdef01") {
		t.Fatalf("unexpected item: %+v", it)
	}
	if seen[0] != "/searchrss/movies/The%20Matrix%201999/" {
		t.Fatalf("search path = %q", seen[0])
	}

	feed, err := c.Feed(context.Background(), nil)
	if err != nil || len(feed) != 1 {
		t.Fatalf("feed err=%v len=%d", err, len(feed))
	}
	if seen[1] != "/rss/" {
		t.Fatalf("feed path = %q", seen[1])
	}
}

// Like the site, the stand-in sends an empty answer for a category whose
// letter case it does not know.
func TestLimeTorrentsSearchCategories(t *testing.T) {
	var seen string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.URL.Path
		for _, cat := range []string{"movies", "TV", "music"} {
			if strings.HasPrefix(r.URL.Path, "/searchrss/"+cat+"/") {
				_, _ = w.Write([]byte(`<rss><channel><item><title>A</title><size>9</size><enclosure url="http://x/abcdef0123456789abcdef0123456789abcdef01.torrent"/></item></channel></rss>`))
				return
			}
		}
	}))
	defer srv.Close()

	c := siteClient(srv.URL, "limetorrents", "")
	for name, tc := range map[string]struct {
		q    Query
		path string
	}{
		"movie": {Query{Title: "Dune"}, "/searchrss/movies/"},
		"show":  {Query{TV: true, Title: "Yellowstone"}, "/searchrss/TV/"},
		"music": {Query{Music: true, Artist: "Air", Album: "Moon Safari"}, "/searchrss/music/"},
	} {
		items, err := c.Search(context.Background(), tc.q)
		if err != nil || len(items) != 1 {
			t.Errorf("%s: got %d items, err %v, path %q", name, len(items), err, seen)
		}
		if !strings.HasPrefix(seen, tc.path) {
			t.Errorf("%s: path = %q, want it to start with %q", name, seen, tc.path)
		}
	}
}

func TestLimeTorrentsOddAnswers(t *testing.T) {
	h := "abcdef0123456789abcdef0123456789abcdef01"
	item := func(size, url string) string {
		return `<rss><channel><item><title>A</title>` + size + `<enclosure url="` + url + `" length="7"/></item></channel></rss>`
	}
	if _, err := readPage(t, "limetorrents", "https://x", (`<!DOCTYPE html><html><head><title>Just a moment</title></head><body><p>x</p></body></html>`)); err == nil {
		t.Fatal("a web page must be an error, not an empty list")
	}
	items, err := readPage(t, "limetorrents", "https://x", (item(`<size>1.5 GB</size>`, "http://itorrents.org/torrent/"+h+".torrent")))
	if err != nil || len(items) != 1 || items[0].Size != 3<<29 {
		t.Fatalf("text size: %+v %v", items, err)
	}
	items, err = readPage(t, "limetorrents", "https://x", (`<rss><channel><item><title>A</title><size>9</size><description>Seeds: 1,234 , Leechers 2,001</description><enclosure url="x/` + h + `.torrent"/></item></channel></rss>`))
	if err != nil || len(items) != 1 || *items[0].Seeders != 1234 || *items[0].Peers != 3235 {
		t.Fatalf("seeders with commas: %+v %v", items, err)
	}
	items, err = readPage(t, "limetorrents", "https://x", (item(``, "http://itorrents.org/torrent/"+h+".torrent")))
	if err != nil || len(items) != 1 || items[0].Size != 7 {
		t.Fatalf("length fallback: %+v %v", items, err)
	}
	items, err = readPage(t, "limetorrents", "https://x", (item(`<size>5</size>`, "http://x/"+h+"ff.torrent")))
	if err != nil || len(items) != 0 {
		t.Fatalf("a 42-digit name is not a hash: %+v %v", items, err)
	}
	if items, err := readPage(t, "limetorrents", "https://x", (`<rss><channel></channel></rss>`)); err != nil || len(items) != 0 {
		t.Fatalf("empty feed: %+v %v", items, err)
	}
	if _, err := siteClient("http://127.0.0.1:1", "limetorrents", "").Search(context.Background(), Query{}); err == nil {
		t.Fatal("an empty search must not return the newest list")
	}
}
