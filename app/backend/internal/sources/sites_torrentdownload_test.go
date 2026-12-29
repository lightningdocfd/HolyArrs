package sources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTorrentDownloadSearchAndFeed(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.URL.RequestURI())
		_, _ = w.Write([]byte(`<html><body><table class="table2"><tbody>
<tr>
  <td><div class="tt-name"><a href="/abcdef0123456789abcdef0123456789abcdef01/The-Matrix-1999">The.Matrix.1999.1080p.BluRay.x264-GRP</a><span class="smallish">Movies</span></div></td>
  <td>2 days ago</td>
  <td>2.00 GB</td>
  <td class="tdseed">1,250</td>
  <td class="tdleech">30</td>
</tr>
</tbody></table></body></html>`))
	}))
	defer srv.Close()

	c := siteClient(srv.URL, "torrentdownload", "")
	items, err := c.Search(context.Background(), Query{Title: "The Matrix", Year: 1999})
	if err != nil || len(items) != 1 {
		t.Fatalf("search err=%v len=%d", err, len(items))
	}
	it := items[0]
	if it.InfoHash != "abcdef0123456789abcdef0123456789abcdef01" || it.Size != 2<<30 ||
		*it.Seeders != 1250 || *it.Peers != 1280 ||
		!strings.HasPrefix(it.Link, "magnet:?xt=urn:btih:abcdef0123456789abcdef0123456789abcdef01") {
		t.Fatalf("unexpected item: %+v", it)
	}
	if seen[0] != "/search?q=The+Matrix+1999" {
		t.Fatalf("search uri = %q", seen[0])
	}

	feed, err := c.Feed(context.Background(), nil)
	if err != nil || len(feed) != 1 {
		t.Fatalf("feed err=%v len=%d", err, len(feed))
	}
	if seen[1] != "/" {
		t.Fatalf("feed uri = %q", seen[1])
	}
}

// A size in the release name is not the torrent's size, the upload age is
// read, and odd rows (no hash, zero hash, no size) are skipped.
func TestTorrentDownloadParseEdges(t *testing.T) {
	page := `<html><table class="table2">
<tr><th>Name</th></tr>
<tr><td><div class="tt-name"><a href="/abcdef0123456789abcdef0123456789abcdef01/x">Show S01 2GB Pack</a></div></td><td>3 days ago</td><td>700&nbsp;MB</td><td class="tdseed">5</td><td class="tdleech">1</td></tr>
<tr><td><div class="tt-name"><a href="/0000000000000000000000000000000000000000/x">Zero</a></div></td><td>1 day ago</td><td>1 GB</td></tr>
<tr><td><div class="tt-name"><a href="/abcdef0123456789abcdef0123456789abcdef02/x">No size</a></div></td><td>1 day ago</td><td>-</td></tr>
<tr><td><div class="tt-name"><a href="/nothex/x">Bad</a></div></td><td>1 GB</td></tr>
</table></html>`
	items, err := readPage(t, "torrentdownload", "https://x", page)
	if err != nil || len(items) != 1 {
		t.Fatalf("err=%v items=%+v", err, items)
	}
	it := items[0]
	if it.Size != 700<<20 || *it.Seeders != 5 || *it.Peers != 6 {
		t.Fatalf("item %+v", it)
	}
	if age := time.Since(it.Published); age < 71*time.Hour || age > 73*time.Hour {
		t.Fatalf("published %v", it.Published)
	}
	if _, err := readPage(t, "torrentdownload", "https://x", `{"error":"x"}`); err == nil {
		t.Fatal("a non-HTML answer must be an error")
	}
	if items, err := readPage(t, "torrentdownload", "https://x", `<html><body>No results</body></html>`); err != nil || len(items) != 0 {
		t.Fatalf("empty page err=%v items=%d", err, len(items))
	}
}

// A search with nothing to search for never asks for the home page.
func TestTorrentDownloadEmptySearch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected call %s", r.URL)
	}))
	defer srv.Close()
	c := siteClient(srv.URL, "torrentdownload", "")
	if _, err := c.Search(context.Background(), Query{Music: true}); err == nil {
		t.Fatal("want nothing-to-search error")
	}
}
