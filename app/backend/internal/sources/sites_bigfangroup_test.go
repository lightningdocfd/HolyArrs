package sources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"golang.org/x/text/encoding/charmap"
)

func TestBigFANGroupSearchAndFeed(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.URL.RequestURI())
		html := `<table><tbody id="highlighted"><tr>
<td><a href="browse.php?cat=23">Sci-Fi</a></td>
<td><a href="details.php?id=9876">Матрица / The Matrix (1999) 1080p</a></td>
<td>col3</td><td>col4</td><td>col5</td>
<td>2.0 GB</td>
<td>34</td>
<td>6</td>
</tr></tbody></table>`
		enc, _ := charmap.Windows1251.NewEncoder().Bytes([]byte(html))
		_, _ = w.Write(enc)
	}))
	defer srv.Close()

	c := siteClient(srv.URL, "bigfangroup", "")
	items, err := c.Search(context.Background(), Query{Title: "The Matrix", Year: 1999})
	if err != nil || len(items) != 1 {
		t.Fatalf("search err=%v len=%d", err, len(items))
	}
	it := items[0]
	if !strings.Contains(it.Title, "Матрица") || it.Link != srv.URL+"/download.php?id=9876" ||
		it.InfoURL != srv.URL+"/details.php?id=9876" || it.Size != 2<<30 || *it.Seeders != 34 || *it.Peers != 40 {
		t.Fatalf("unexpected item: %+v", it)
	}
	if !strings.Contains(seen[0], "browse.php?") || !strings.Contains(seen[0], "search=The+Matrix") {
		t.Fatalf("search uri = %q", seen[0])
	}

	feed, err := c.Feed(context.Background(), nil)
	if err != nil || len(feed) != 1 || seen[1] != "/browse.php?ajax=1&year=1" {
		t.Fatalf("feed err=%v len=%d seen=%v", err, len(feed), seen)
	}
}

// Russian size units with a decimal comma, counts with thousands separators,
// and rows whose link is not a relative details page are skipped.
func TestBigFANGroupParseEdges(t *testing.T) {
	row := func(link, size, seeds, leech string) string {
		return `<tr><td><a href="browse.php?cat=1">c</a></td><td><a href="` + link + `">Фильм</a></td><td></td><td></td><td></td><td>` +
			size + `</td><td>` + seeds + `</td><td>` + leech + `</td></tr>`
	}
	html := `<table>` + row("details.php?id=1&amp;hit=1", "1,5 ГБ", "1,234", "1 005") +
		row("https://evil.example/details.php?id=2", "1 GB", "1", "1") +
		row("details.php?id=3", "unknown", "1", "1") + `</table>`
	enc, _ := charmap.Windows1251.NewEncoder().Bytes([]byte(html))
	items, err := readPage(t, "bigfangroup", "https://bigfangroup.org", string(enc))
	if err != nil || len(items) != 1 {
		t.Fatalf("err=%v items=%+v", err, items)
	}
	it := items[0]
	if it.Title != "Фильм" || it.Size != 3<<29 || *it.Seeders != 1234 || *it.Peers != 2239 ||
		it.Link != "https://bigfangroup.org/download.php?id=1&hit=1" {
		t.Fatalf("item %+v seeders %d peers %d", it, *it.Seeders, *it.Peers)
	}
	if _, err := readPage(t, "bigfangroup", "https://bigfangroup.org", `{"error":"x"}`); err == nil {
		t.Fatal("a non-list answer gave no error")
	}
	// The ajax answer may be rows alone.
	if items, err := readPage(t, "bigfangroup", "https://bigfangroup.org", row("details.php?id=4", "1 GB", "1.234", "0")); err != nil || len(items) != 1 || *items[0].Seeders != 1234 {
		t.Fatalf("bare rows: %+v %v", items, err)
	}
}

func TestBigFANGroupMusicAndEmpty(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.URL.Query().Get("search"))
		_, _ = w.Write([]byte(`<table></table>`))
	}))
	defer srv.Close()
	c := siteClient(srv.URL, "bigfangroup", "")
	if _, err := c.Search(context.Background(), Query{Music: true, Artist: "Kino", Album: "Gruppa krovi"}); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 1 || seen[0] != "Kino Gruppa krovi" {
		t.Fatalf("music search %v", seen)
	}
	if _, err := c.Search(context.Background(), Query{}); err == nil {
		t.Fatal("an empty search asked the site")
	}
}

// A page already in UTF-8 keeps its Cyrillic title as it is.
func TestBigFANGroupUTF8Page(t *testing.T) {
	html := `<table><tr><td><a href="browse.php?cat=1">c</a></td><td><a href="details.php?id=7">Матрица</a></td><td></td><td></td><td></td><td>700 МБ</td><td>3</td><td>1</td></tr></table>`
	items, err := readPage(t, "bigfangroup", "https://bigfangroup.org", html)
	if err != nil || len(items) != 1 || items[0].Title != "Матрица" || items[0].Size != 700<<20 {
		t.Fatalf("err=%v items=%+v", err, items)
	}
}
