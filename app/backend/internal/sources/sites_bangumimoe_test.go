package sources

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBangumiMoeSearchAndFeed(t *testing.T) {
	var methods, paths []string
	var sentQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		methods = append(methods, r.Method)
		paths = append(paths, r.URL.Path)
		if r.Method == http.MethodPost {
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			sentQuery = body["query"]
		}
		_, _ = w.Write([]byte(`{"torrents":[{
			"_id":"61592e2d2525b000076089ee",
			"title":"[SubGroup] Frieren - 05 [1080p][MKV]",
			"infoHash":"51706ab0d9a45c009d4a56022a9adfc51157ec75",
			"magnet":"magnet:?xt=urn:btih:51706ab0d9a45c009d4a56022a9adfc51157ec75&dn=Frieren",
			"size":"450.5 MB",
			"publish_time":"2026-06-01T00:00:00.000Z"
		}]}`))
	}))
	defer srv.Close()

	c := siteClient(srv.URL, "bangumimoe", "")
	items, err := c.Search(context.Background(), Query{TV: true, Title: "Frieren", Season: 1, Episode: "5"})
	if err != nil || len(items) != 1 {
		t.Fatalf("search err=%v len=%d", err, len(items))
	}
	if methods[0] != http.MethodPost || paths[0] != "/api/v2/torrent/search" || !strings.Contains(sentQuery, "Frieren") {
		t.Fatalf("unexpected search request: %s %s %q", methods[0], paths[0], sentQuery)
	}
	if items[0].InfoHash != "51706ab0d9a45c009d4a56022a9adfc51157ec75" || items[0].Size <= 0 {
		t.Fatalf("unexpected item: %+v", items[0])
	}

	feed, err := c.Feed(context.Background(), nil)
	if err != nil || len(feed) != 1 {
		t.Fatalf("feed err=%v len=%d", err, len(feed))
	}
	if methods[1] != http.MethodGet || paths[1] != "/api/torrent/page/1" {
		t.Fatalf("unexpected feed request: %s %s", methods[1], paths[1])
	}
}

// Episodes 1 to 9 go as "05", seeders are read, odd rows are skipped and an
// answer that is not the torrent list is an error.
func TestBangumiMoeEdges(t *testing.T) {
	var sent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		sent = body["query"]
		_, _ = w.Write([]byte(`{"torrents":[
			{"title":"Good","infoHash":"51706ab0d9a45c009d4a56022a9adfc51157ec75","size":"1.5 GB","seeders":7,"leechers":2,"publish_time":"bad"},
			{"title":"Zero","infoHash":"0000000000000000000000000000000000000000","size":"1 GB"},
			{"title":"Bad hash","infoHash":"xyz","size":"1 GB"},
			{"title":"No size","infoHash":"51706ab0d9a45c009d4a56022a9adfc51157ec76","size":""},
			{"title":"","infoHash":"51706ab0d9a45c009d4a56022a9adfc51157ec77","size":"1 GB"}]}`))
	}))
	defer srv.Close()
	c := siteClient(srv.URL, "bangumimoe", "")
	items, err := c.Search(context.Background(), Query{TV: true, Title: "Frieren", Season: 1, Episode: "5"})
	if err != nil || sent != "Frieren 05" || len(items) != 1 || *items[0].Seeders != 7 || *items[0].Peers != 9 ||
		items[0].Size != int64(1.5*(1<<30)) || !strings.HasPrefix(items[0].Link, "magnet:?xt=urn:btih:51706ab0") {
		t.Fatalf("sent=%q err=%v items=%+v", sent, err, items)
	}
	for _, raw := range []string{`<html>502</html>`, `[]`, ``} {
		if _, err := readPage(t, "bangumimoe", "https://x", raw); err == nil {
			t.Fatalf("%q must be an error", raw)
		}
	}
	if items, err := readPage(t, "bangumimoe", "https://x", `{"torrents":[]}`); err != nil || len(items) != 0 {
		t.Fatalf("empty list err=%v", err)
	}
}
