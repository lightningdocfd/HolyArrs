package sources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTPBSearchAndFeed(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.URL.RequestURI())
		switch r.URL.Path {
		case "/q.php":
			if r.URL.Query().Get("q") == "empty" {
				_, _ = w.Write([]byte(`[{"id":"0","name":"No results returned","info_hash":"0000000000000000000000000000000000000000","leechers":"0","seeders":"0","size":"0","added":"0","category":"0","imdb":""}]`))
				return
			}
			_, _ = w.Write([]byte(`[
				{"id":"101","name":"The.Matrix.1999.1080p.BluRay.x264-GRP","info_hash":"ABCDEF0123456789ABCDEF0123456789ABCDEF01","leechers":"5","seeders":"42","size":"2147483648","added":"1700000000","category":"207","imdb":"tt0133093"}
			]`))
		case "/precompiled/data_top100_recent.json":
			_, _ = w.Write([]byte(`[
				{"id":"102","name":"Show.S01E01.1080p.WEB-DL-GRP","info_hash":"1111111111111111111111111111111111111111","leechers":"3","seeders":"18","size":"1073741824","added":"1700001000","category":"208","imdb":""},
				{"id":"103","name":"Some.App.v1.0","info_hash":"2222222222222222222222222222222222222222","leechers":"1","seeders":"2","size":"500000","added":"1700001000","category":"301","imdb":""}
			]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := siteClient(srv.URL, "thepiratebay", "")
	items, err := c.Search(context.Background(), Query{Title: "The Matrix", Year: 1999, IMDb: "133093"})
	if err != nil {
		t.Fatalf("movie search: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("got %d items, want 1", len(items))
	}
	it := items[0]
	if it.InfoHash != "abcdef0123456789abcdef0123456789abcdef01" || it.IMDb != "133093" ||
		it.Size != 2147483648 || *it.Seeders != 42 || *it.Peers != 47 ||
		!strings.HasPrefix(it.Link, "magnet:?xt=urn:btih:abcdef0123456789abcdef0123456789abcdef01") {
		t.Fatalf("unexpected item: %+v", it)
	}
	if seen[0] != "/q.php?cat=200&q=tt0133093" {
		t.Fatalf("movie query = %q", seen[0])
	}

	empty, err := c.Search(context.Background(), Query{Title: "empty"})
	if err != nil {
		t.Fatalf("empty search: %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("expected 0 items for sentinel row, got %+v", empty)
	}

	feed, err := c.Feed(context.Background(), nil)
	if err != nil {
		t.Fatalf("feed: %v", err)
	}
	if len(feed) != 1 || feed[0].Title != "Show.S01E01.1080p.WEB-DL-GRP" {
		t.Fatalf("unexpected feed items: %+v", feed)
	}

	caps, err := siteClient("https://apibay.org", "thepiratebay", "").Caps(context.Background())
	if err != nil || !caps.MovieSearch || !caps.TVSearch || !caps.MusicSearch {
		t.Fatalf("unexpected caps: %+v err=%v", caps, err)
	}
}

func TestTPBOddAnswers(t *testing.T) {
	h := "abcdef0123456789abcdef0123456789abcdef01"
	items, err := readPage(t, "thepiratebay", "https://x", `[{"id":101,"name":"A","info_hash":"`+h+`","seeders":4,"leechers":1,"size":1000,"added":1700000000,"category":201}]`)
	if err != nil || len(items) != 1 || *items[0].Seeders != 4 || items[0].Size != 1000 {
		t.Fatalf("bare numbers: %+v %v", items, err)
	}
	for name, raw := range map[string]string{"empty": `[]`, "missing": `[{"id":"1","name":"A"}]`,
		"bad numbers": `[{"id":"1","name":"A","info_hash":"` + h + `","size":"1e3"}]`} {
		if items, err := readPage(t, "thepiratebay", "https://x", raw); err != nil || len(items) != 0 {
			t.Fatalf("%s: %+v %v", name, items, err)
		}
	}
	if _, err := readPage(t, "thepiratebay", "https://x", `<html>blocked</html>`); err == nil {
		t.Fatal("a web page must be an error")
	}
}

func TestTPBIMDbFallsBackToTitle(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.URL.Query().Get("q"))
		if strings.HasPrefix(r.URL.Query().Get("q"), "tt") {
			_, _ = w.Write([]byte(`[{"id":"0","name":"No results returned","info_hash":"0000000000000000000000000000000000000000","size":"0"}]`))
			return
		}
		_, _ = w.Write([]byte(`[
			{"id":"1","name":"Heat.1995.1080p","info_hash":"1111111111111111111111111111111111111111","size":"10","seeders":"1","imdb":""},
			{"id":"2","name":"Heat.1995.Other","info_hash":"2222222222222222222222222222222222222222","size":"10","seeders":"1","imdb":"tt9999999"}]`))
	}))
	defer srv.Close()
	items, err := siteClient(srv.URL, "thepiratebay", "").Search(context.Background(), Query{Title: "Heat", Year: 1995, IMDb: "113277"})
	if err != nil || len(items) != 1 || items[0].Title != "Heat.1995.1080p" {
		t.Fatalf("items %+v err %v", items, err)
	}
	if len(seen) != 2 || seen[0] != "tt0113277" || seen[1] != "Heat 1995" {
		t.Fatalf("queries %q", seen)
	}
	if _, err := siteClient(srv.URL, "thepiratebay", "").Search(context.Background(), Query{}); err == nil {
		t.Fatal("an empty search must not return the newest list")
	}
}
