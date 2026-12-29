package sources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTokyoToshokanSearchAndFeed(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.URL.RequestURI())
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel><item>
  <title>[SubsPlease] Frieren - 05 (1080p).mkv</title>
  <link>https://www.tokyotosho.info/details.php?id=999</link>
  <guid>https://www.tokyotosho.info/details.php?id=999</guid>
  <pubDate>Mon, 09 Dec 2026 12:00:00 +0000</pubDate>
  <description><![CDATA[<a href="magnet:?xt=urn:btih:ABCDEF0123456789ABCDEF0123456789ABCDEF01&dn=Frieren">Magnet Link</a><br />Size: 1.50 GiB<br />Seeders: 25 | Leechers: 3]]></description>
</item></channel></rss>`))
	}))
	defer srv.Close()

	c := siteClient(srv.URL, "tokyotoshokan", "")
	items, err := c.Search(context.Background(), Query{TV: true, Title: "Frieren", Season: 1, Episode: "5"})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("got %d items, want 1", len(items))
	}
	it := items[0]
	if it.InfoHash != "abcdef0123456789abcdef0123456789abcdef01" || it.Size <= 0 ||
		*it.Seeders != 25 || *it.Peers != 28 ||
		!strings.HasPrefix(it.Link, "magnet:?xt=urn:btih:ABCDEF0123456789ABCDEF0123456789ABCDEF01") {
		t.Fatalf("unexpected item: %+v", it)
	}
	if !strings.Contains(seen[0], "terms=Frieren") {
		t.Fatalf("search query = %q", seen[0])
	}

	feed, err := c.Feed(context.Background(), nil)
	if err != nil || len(feed) != 1 {
		t.Fatalf("feed err=%v len=%d", err, len(feed))
	}
}

// Episodes 1 to 9 are asked for as "05": the site has no either-or form.
func TestTokyoToshokanEpisodeText(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Query().Get("terms")
		_, _ = w.Write([]byte(`<rss><channel></channel></rss>`))
	}))
	defer srv.Close()
	c := siteClient(srv.URL, "tokyotoshokan", "")
	items, err := c.Search(context.Background(), Query{TV: true, Title: "Frieren", Season: 1, Episode: "5"})
	if err != nil || len(items) != 0 || got != "Frieren 05" {
		t.Fatalf("terms=%q err=%v items=%d", got, err, len(items))
	}
}

// Odd rows are skipped; an answer that is not RSS is an error.
func TestTokyoToshokanParseEdges(t *testing.T) {
	feed := `<rss><channel>
<item><title>No hash</title><description>Size: 1 GB</description></item>
<item><title>Zero</title><description>magnet:?xt=urn:btih:0000000000000000000000000000000000000000 Size: 1 GB</description></item>
<item><title>No size</title><description>magnet:?xt=urn:btih:abcdef0123456789abcdef0123456789abcdef01</description></item>
<item><title>Good</title><pubDate>not a date</pubDate><description>magnet:?xt=urn:btih:abcdef0123456789abcdef0123456789abcdef02 Size: 1,024.5&#160;MiB</description></item>
</channel></rss>`
	items, err := readPage(t, "tokyotoshokan", "https://x", feed)
	if err != nil || len(items) != 1 || items[0].Size != int64(1024.5*(1<<20)) || !items[0].Published.IsZero() || items[0].Seeders != nil {
		t.Fatalf("err=%v items=%+v", err, items)
	}
	if _, err := readPage(t, "tokyotoshokan", "https://x", (`<html><body>502 Bad Gateway</body></html>`)); err == nil {
		t.Fatal("an HTML page must be an error")
	}
}

func TestTokyoToshokanSeedersWithCommas(t *testing.T) {
	items, err := readPage(t, "tokyotoshokan", "https://x", (`<rss><channel><item><title>A</title><description>magnet:?xt=urn:btih:abcdef0123456789abcdef0123456789abcdef02 Size: 1 GB Seeders: 1,234 | Leechers: 1,000</description></item></channel></rss>`))
	if err != nil || len(items) != 1 || *items[0].Seeders != 1234 || *items[0].Peers != 2234 {
		t.Fatalf("err=%v items=%+v", err, items)
	}
}
