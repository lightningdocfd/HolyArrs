package subtitles

import (
	"context"
	"database/sql"
	"net/http"
	"net/url"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/subtitles/sites/fakesite"
)

// A show's TMDB id that only repeats its TVDB or TVmaze id is another show's on
// TMDB, so no subtitle search sends it. A movie's ids have nothing to do with
// each other and it keeps its own.
func TestSearch_CopiedTMDBIDIsNotSent(t *testing.T) {
	for _, c := range []struct {
		name, ids, tmdb string
		movie           bool
	}{
		{name: "show copied from TVDB", ids: `{"tvdb":"555","tmdb":"555","imdb":"tt0555"}`},
		{name: "show copied from TVmaze", ids: `{"tvdb":"555","tvmaze":"888","tmdb":"888","imdb":"tt0555"}`},
		{name: "show with its own ids", ids: `{"tvdb":"555","tvmaze":"888","tmdb":"777","imdb":"tt0555"}`, tmdb: "777"},
		{name: "movie with matching numbers", ids: `{"tvdb":"101","tvmaze":"101","tmdb":"101","imdb":"tt0101"}`, tmdb: "101", movie: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFix(t)
			ctx := context.Background()
			title, file := f.show, f.ep1File
			if c.movie {
				title, file = f.movie, f.movieFile
			}
			if err := f.st.Write(ctx, func(tx *sql.Tx) error {
				_, err := tx.Exec("UPDATE titles SET source_ids = ? WHERE id = ?", c.ids, title)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			wishAll(t, f, Want{Language: "en"})
			s, _ := svc(t, f, &fakesite.Site{})
			var asked []url.Values
			s.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
				asked = append(asked, r.URL.Query())
				return http.DefaultTransport.RoundTrip(r)
			})}
			sent := func(path string) {
				t.Helper()
				if len(asked) != 1 {
					t.Fatalf("%s: %d calls to the site", path, len(asked))
				}
				if got := asked[0].Get("tmdb"); got != c.tmdb || asked[0].Get("imdb") == "" || asked[0].Get("tvdb") == "" {
					t.Errorf("%s: sent tmdb %q, want %q (%s)", path, got, c.tmdb, asked[0].Encode())
				}
				asked = nil
			}
			if _, err := s.Search(ctx, file, SearchOptions{Show: true}, domain.System); err != nil {
				t.Fatal(err)
			}
			sent("search")
			fc, err := s.load(ctx, file)
			if err != nil {
				t.Fatal(err)
			}
			s.siteSource(ctx, fc, TranslateRequest{Language: "pt-br", From: "en"}, Want{Language: "pt-br"})
			sent("translation source")
		})
	}
}
