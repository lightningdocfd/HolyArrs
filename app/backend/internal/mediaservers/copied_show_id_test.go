package mediaservers

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// The server holds another show under the number a copied TMDB id has: its
// watched episodes don't count and it is nobody's new favourite. The same
// number as a real id does both.
func TestCopiedShowIDOnServer(t *testing.T) {
	for name, c := range map[string]struct {
		ids  map[string]string
		used bool
	}{
		"tvdb copy":   {map[string]string{"tmdb": "7", "tvdb": "7"}, false},
		"tvmaze copy": {map[string]string{"tmdb": "7", "tvmaze": "7", "tvdb": "8"}, false},
		"real id":     {map[string]string{"tmdb": "7", "tvdb": "8"}, true},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			ctx := context.Background()
			show, _ := packShow(t, w)
			setTitleIDs(t, w, show, c.ids)
			marked := false
			srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/FavoriteItems/other"):
					marked = true
				case r.URL.Path == "/System/Info":
					_, _ = rw.Write([]byte(`{"Id":"srv"}`))
				case r.URL.Path == "/Users":
					_, _ = rw.Write([]byte(`[{"Id":"u1"}]`))
				case r.URL.Path == "/Items":
					_, _ = rw.Write([]byte(`{"Items":[{"Id":"other","ProviderIds":{"Tmdb":"7"}}]}`))
				case r.URL.Path == "/Users/u1/Items":
					_, _ = rw.Write([]byte(`{"Items":[{"Id":"other","ParentIndexNumber":1,"IndexNumber":1,"UserData":{"IsFavorite":false}}]}`))
				default:
					rw.WriteHeader(http.StatusNotFound)
				}
			}))
			t.Cleanup(srv.Close)
			if _, err := Add(ctx, w.s, w.v, Input{Name: "Home", Kind: "jellyfin", URL: srv.URL, Token: tok}, domain.System); err != nil {
				t.Fatal(err)
			}
			if err := w.s.Write(ctx, func(tx *sql.Tx) error {
				if _, err := tx.Exec(`INSERT INTO users(id, created_at, created_by, updated_at, updated_by, name, role, password_hash) VALUES (7, 't', '{}', 't', '{}', 'Ana', 'member', '')`); err != nil {
					return err
				}
				_, err := tx.Exec("INSERT INTO user_links(user_id, provider, external_id, external_name, created_at) VALUES (7, 'jellyfin', 'u1', 'Ana', '')")
				return err
			}); err != nil {
				t.Fatal(err)
			}
			l := &Linker{Store: w.s, Vault: w.v}
			l.Favs.Wanted = func(context.Context) ([]Favourite, error) {
				return []Favourite{{UserID: 7, AskID: 1, TitleID: show}}, nil
			}
			got := advanced{}
			if err := l.AdvancePacks(ctx, []int64{show}, got.fn); err != nil {
				t.Fatal(err)
			}
			if err := l.FavouritePass(ctx); err != nil {
				t.Fatal(err)
			}
			if (len(got[show]) > 0) != c.used || marked != c.used {
				t.Fatalf("watched %v, favourite %v, want %v", got[show], marked, c.used)
			}
		})
	}
}
