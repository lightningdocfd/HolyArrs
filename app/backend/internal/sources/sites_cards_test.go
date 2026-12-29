package sources

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
)

// The sites added as cards read a made-up answer of their own shape.
func TestNewCardSites(t *testing.T) {
	t.Parallel()
	const hash = "0123456789abcdef0123456789abcdef01234567"
	rss := func(item string) string {
		return `<rss version="2.0"><channel><item>` + item + `</item></channel></rss>`
	}
	for id, c := range map[string]struct{ raw, link string }{
		"acgrip": {rss(`<title>Copper Valley 05</title><link>https://acg.rip/t/1</link><guid>https://acg.rip/t/1</guid>
			<pubDate>Sat, 17 Oct 2026 08:42:45 -0700</pubDate><enclosure url="https://acg.rip/t/1.torrent"/><contentLength>2048</contentLength>`),
			"https://acg.rip/t/1.torrent"},
		"mikan": {rss(`<title>Copper Valley 05</title><link>https://mikanani.me/Home/Episode/` + hash + `</link>
			<pubDate>2026-10-17T23:42:00</pubDate><enclosure length="2048" url="https://mikanani.me/Download/1.torrent"/>`),
			"https://mikanani.me/Download/1.torrent"},
		"eztv": {`{"torrents":[{"title":"Copper Valley 05","hash":"` + hash + `","magnet_url":"magnet:?xt=urn:btih:` + hash + `",
			"size_bytes":"2048","seeds":3,"peers":1,"date_released_unix":1700000000,"imdb_id":"0000001"}]}`,
			"magnet:?xt=urn:btih:" + hash},
		"internetarchive": {`{"response":{"docs":[{"identifier":"copper-valley","title":"Copper Valley 05","btih":"` + hash + `",
			"item_size":2048,"publicdate":"2026-10-17T23:42:00Z"}]}}`,
			"https://archive.org/download/copper-valley/copper-valley_archive.torrent"},
	} {
		items, err := parseCard(testCard(t, id), "https://example.org", []byte(c.raw))
		if err != nil || len(items) != 1 {
			t.Errorf("%s: %+v %v", id, items, err)
			continue
		}
		it := items[0]
		if it.Title != "Copper Valley 05" || it.Link != c.link || it.Size != 2048 || it.Published.IsZero() || it.GUID == "" {
			t.Errorf("%s: %+v", id, it)
		}
	}
	// EZTV is asked by IMDb id only; without one there is no search.
	eztv := testCard(t, "eztv")
	if _, ok, _ := cardRequest(eztv, eztv.Addresses[0], Query{TV: true, Title: "Copper Valley"}, "", ""); ok {
		t.Error("eztv: searched without an IMDb id")
	}
	b, ok, err := cardRequest(eztv, eztv.Addresses[0], Query{TV: true, Title: "Copper Valley", IMDb: "903747"}, "", "")
	if !ok || err != nil || b.URL != "https://eztvx.to/api/get-torrents?limit=100&imdb_id=0903747" {
		t.Errorf("eztv: %q %v %v", b.URL, ok, err)
	}
}

// TorrentDay writes an apostrophe as \' (PHP addslashes), which strict JSON
// refuses. The whole page must still read, the other titles included.
func TestCardSiteBackslashApostrophe(t *testing.T) {
	t.Parallel()
	card, err := cards.Parse([]byte(`{"format":1,"id":"torrentday","name":"TorrentDay","about":"Private tracker.",
		"languages":["en"],"kinds":["movie","tv","music"],"private":true,"addresses":["https://www.torrentday.com"],
		"sign_in":{"type":"cookie"},"pacing":{"gap_ms":3000,"per_hour":60,"timeout_ms":30000},
		"search":{"path":"/t.json?q={text}","headers":{"Cookie":"{cookie}"}},
		"reader":{"type":"json","items":"*","fields":{"title":"name","link":"/download.php/{t}/{t}.torrent",
			"info":"/details.php?id={t}","size":"size","seeders":"seeders","leechers":"leechers","date":"ctime","id":"t"},
			"signed_out_if":["<html"]},"maintainers":["lightningdocfd"]}`))
	if err != nil {
		t.Fatal(err)
	}
	raw := `[{"t":101,"size":2048,"seeders":8,"leechers":1,"ctime":1777340600,"name":"Schindler\'s List 1993 1080p BluRay x264-GRP"},` +
		`{"t":102,"size":4096,"seeders":2,"leechers":0,"ctime":1777340700,"name":"Copper Valley S01E05 1080p WEB-DL"}]`
	items, err := parseCard(card, "https://www.torrentday.com", []byte(raw))
	if err != nil || len(items) != 2 {
		t.Fatalf("items %+v err %v", items, err)
	}
	a := items[0]
	if a.Title != "Schindler's List 1993 1080p BluRay x264-GRP" || a.Link != "https://www.torrentday.com/download.php/101/101.torrent" ||
		a.Size != 2048 || *a.Seeders != 8 || a.Published.IsZero() || items[1].Title != "Copper Valley S01E05 1080p WEB-DL" {
		t.Fatalf("items %+v", items)
	}
}
