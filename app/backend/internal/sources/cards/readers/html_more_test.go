package readers

import (
	"errors"
	"testing"
)

const rowsSpec = `{"type":"html","items":"tr","fields":{"title":"td.n a","link":{"from":"td.n a","attr":"href"},
	"size":"td:nth-child(2)","seeders":"td:nth-last-child(2)","leechers":"td:nth-last-child(1)"}}`

func readRaw(t *testing.T, s, raw string) ([]Item, error) {
	t.Helper()
	r, err := Compile(spec(t, s), "https://example.org")
	if err != nil {
		t.Fatal(err)
	}
	return r.Read([]byte(raw))
}

// Columns counted from the end stay right when one in the middle is left out,
// and rows sent with no table around them are read.
func TestHTMLCountsFromTheEnd(t *testing.T) {
	for _, page := range []string{
		`<table><tr><td class="n"><a href="/1">A</a></td><td>1 GB</td><td>files</td><td>7</td><td>3</td></tr></table>`,
		`<table><tr><td class="n"><a href="/1">A</a></td><td>1 GB</td><td>7</td><td>3</td></tr></table>`,
		`  <TR><td class="n"><a href="/1">A</a></td><td>1 GB</td><td>7</td><td>3</td></TR>`,
	} {
		items, err := readRaw(t, rowsSpec, page)
		if err != nil || len(items) != 1 || items[0].Seeders == nil || *items[0].Seeders != 7 || *items[0].Leechers != 3 {
			t.Errorf("%s: %+v %v", page, items, err)
		}
	}
	for _, bad := range []string{"td:nth-last-child(0)", "td:nth-last-child(2", "td:nth-last-child(x)"} {
		if _, err := parseSelector(bad); err == nil {
			t.Errorf("%s was taken", bad)
		}
	}
}

// Not a page, and rows that lost every name, are not "nothing found"; a page
// with no rows, only headings or a sentence is.
func TestHTMLBrokenIsNotEmpty(t *testing.T) {
	for _, raw := range []string{`{"error":"x"}`, ``, `Too many requests`,
		`<table><tr><td class="n"><a href="/1"></a></td><td>1 GB</td></tr><tr><td class="n"><a href="/2"> </a></td></tr></table>`} {
		if items, err := readRaw(t, rowsSpec, raw); !errors.Is(err, ErrNotList) {
			t.Errorf("%q: %v %v", raw, items, err)
		}
	}
	for _, raw := range []string{`<!DOCTYPE html><html><body>No results</body></html>`, `<table></table>`,
		`<table><tr><th><a href="?sort=1">Name</a></th></tr><tr><td colspan="9">Nothing found</td></tr></table>`} {
		if items, err := readRaw(t, rowsSpec, raw); err != nil || len(items) != 0 {
			t.Errorf("%q: %v %v", raw, items, err)
		}
	}
	// One nameless row among good ones is only left out.
	if items, err := readRaw(t, rowsSpec, `<table><tr><td class="n"><a href="/1"></a></td></tr><tr><td class="n"><a href="/2">B</a></td></tr></table>`); err != nil || len(items) != 1 {
		t.Errorf("%v %v", items, err)
	}
}

// A search word marked inside a name doesn't split it; other tags still part words.
func TestHTMLMarkedWords(t *testing.T) {
	items, err := readRaw(t, rowsSpec, `<table><tr><td class="n"><a href="/1">Big.<b>Movie</b>.2<wbr>024 <em>108</em>0p<span>x264</span><br>GRP</a></td></tr></table>`)
	if err != nil || len(items) != 1 || items[0].Title != "Big.Movie.2024 1080p x264 GRP" {
		t.Fatalf("%+v %v", items, err)
	}
}

func TestSizeZeroTakesTheOtherPlace(t *testing.T) {
	items, err := readRaw(t, `{"type":"rss","fields":{"title":"title","link":"link","size":{"from":"enclosure@length","else":"description","re":"([\\d.]+ ?[MG]?B?)"}}}`,
		`<rss><channel><item><title>A</title><link>https://x/1</link><enclosure url="https://x/1" length="0"/><description>2 MB</description></item></channel></rss>`)
	if err != nil || len(items) != 1 || items[0].Size != 2<<20 {
		t.Fatalf("%+v %v", items, err)
	}
}

func TestCountWithDots(t *testing.T) {
	for in, want := range map[string]int{"1.234": 1234, "12.345.678": 12345678, "1.0": 1, "7": 7, "1,204": 1204, "1 204": 1204, "1.23": 1} {
		if n := Count(in); n == nil || *n != want {
			t.Errorf("%q: %v, want %d", in, n, want)
		}
	}
}
