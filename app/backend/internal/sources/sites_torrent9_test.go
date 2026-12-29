package sources

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
)

func TestTorrent9SearchFeedAndGrabResolve(t *testing.T) {
	const wantMagnet = "magnet:?xt=urn:btih:1111222233334444555566667777888899990000&dn=Film"
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.URL.RequestURI())
		if r.URL.Path == "/torrent/the-matrix-1999" {
			_, _ = w.Write([]byte(`<html><body><a href="` + wantMagnet + `">Télécharger</a></body></html>`))
			return
		}
		_, _ = w.Write([]byte(`<html><body><table><tbody>
<tr>
  <td><a href="/torrent/the-matrix-1999">The.Matrix.1999.FRENCH.1080p.BluRay</a></td>
  <td>2.0 Go</td>
  <td>45</td>
  <td>5</td>
</tr>
</tbody></table></body></html>`))
	}))
	defer srv.Close()

	c := siteClient(srv.URL, "torrent9", "")
	items, err := c.Search(context.Background(), Query{Title: "The Matrix", Year: 1999})
	if err != nil || len(items) != 1 {
		t.Fatalf("search err=%v len=%d", err, len(items))
	}
	if seen[0] != "/search_torrent/The%20Matrix%201999" {
		t.Fatalf("search uri = %q", seen[0])
	}
	if items[0].Size != 2<<30 || *items[0].Seeders != 45 || *items[0].Peers != 50 {
		t.Fatalf("unexpected item: %+v", items[0])
	}

	feed, err := c.Feed(context.Background(), nil)
	if err != nil || len(feed) != 1 || seen[1] != "/home/" {
		t.Fatalf("feed err=%v len=%d seen=%v", err, len(feed), seen)
	}

	st, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	v, err := secrets.Open(context.Background(), st, make([]byte, secrets.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	allow := true
	src, err := Add(context.Background(), st, v, Input{
		Name: "Torrent9", Format: "site", Site: "torrent9", URL: srv.URL, AllowLocal: &allow,
	}, domain.System, func(*sql.Tx, int64) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	got, err := GrabLink(context.Background(), st, v, domain.Release{SourceID: src.ID, LinkRef: items[0].Link})
	if err != nil || got != wantMagnet {
		t.Fatalf("GrabLink = %q err=%v", got, err)
	}
}

func TestTorrent9CountsWithThousandsSeparators(t *testing.T) {
	raw := []byte(`<table><tbody><tr>
  <td><a href="/torrent/big-show">Big.Show.S01.FRENCH.1080p</a></td>
  <td>4.5 Go</td>
  <td><span>1,234</span></td>
  <td>2 345</td>
</tr></tbody></table>`)
	items, err := readPage(t, "torrent9", "https://t9.example", string(raw))
	if err != nil || len(items) != 1 {
		t.Fatalf("parse err=%v len=%d", err, len(items))
	}
	if *items[0].Seeders != 1234 || *items[0].Peers != 1234+2345 {
		t.Fatalf("seeders=%d peers=%d", *items[0].Seeders, *items[0].Peers)
	}
}
