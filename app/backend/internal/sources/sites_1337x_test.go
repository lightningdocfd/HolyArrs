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

func Test1337xSearchFeedAndGrabResolve(t *testing.T) {
	const wantMagnet = "magnet:?xt=urn:btih:abcdef0123456789abcdef0123456789abcdef01&dn=The.Matrix"
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.URL.RequestURI())
		if r.URL.Path == "/torrent/12345/The-Matrix-1999/" {
			_, _ = w.Write([]byte(`<html><body><ul><li><a href="` + wantMagnet + `">Magnet Download</a></li></ul></body></html>`))
			return
		}
		_, _ = w.Write([]byte(`<html><body><table><tbody>
<tr>
  <td class="coll-1 name"><a href="/sub/54/0/" class="icon"></a><a href="/torrent/12345/The-Matrix-1999/">The.Matrix.1999.1080p.BluRay.x264-GRP</a></td>
  <td class="coll-2 seeds">88</td>
  <td class="coll-3 leeches">12</td>
  <td class="coll-4 size mob-uploader">2.0 GB<span class="seeds">88</span></td>
</tr>
</tbody></table></body></html>`))
	}))
	defer srv.Close()

	c := siteClient(srv.URL, "1337x", "")
	items, err := c.Search(context.Background(), Query{Title: "The Matrix", Year: 1999})
	if err != nil || len(items) != 1 {
		t.Fatalf("search err=%v len=%d", err, len(items))
	}
	if seen[0] != "/category-search/The%20Matrix%201999/Movies/1/" {
		t.Fatalf("search uri = %q", seen[0])
	}
	if items[0].Link != srv.URL+"/torrent/12345/The-Matrix-1999/" || items[0].Size != 2<<30 || *items[0].Seeders != 88 {
		t.Fatalf("unexpected item: %+v", items[0])
	}

	feed, err := c.Feed(context.Background(), nil)
	if err != nil || len(feed) != 1 || seen[1] != "/cat/Movies/1/" {
		t.Fatalf("feed err=%v len=%d seen=%v", err, len(feed), seen)
	}

	// Verify GrabLink lazily resolves the detail page URL to the magnet link.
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
		Name: "1337x", Format: "site", Site: "1337x", URL: srv.URL, AllowLocal: &allow,
	}, domain.System, func(*sql.Tx, int64) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	got, err := GrabLink(context.Background(), st, v, domain.Release{SourceID: src.ID, LinkRef: items[0].Link})
	if err != nil {
		t.Fatalf("GrabLink: %v", err)
	}
	if got != wantMagnet {
		t.Fatalf("GrabLink = %q, want %q", got, wantMagnet)
	}
}
