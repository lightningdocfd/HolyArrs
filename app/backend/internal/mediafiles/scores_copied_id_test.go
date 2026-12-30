package mediafiles

import (
	"context"
	"database/sql"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// Another show's page never shows the scores of a Library show that only
// carries its number as a copied id.
func TestKeptScoresSkipCopiedShowID(t *testing.T) {
	ctx := context.Background()
	st, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	for _, c := range []struct {
		kind, tmdb, ids string
		found           bool
	}{
		{"show", "1", `{"tmdb":"1","tvdb":"1"}`, false},
		{"show", "2", `{"tmdb":"2","tvmaze":"2","tvdb":"9"}`, false},
		{"show", "3", `{"tmdb":"3","tvdb":"9"}`, true},
		{"show", "4", `{"tmdb":"4"}`, true},
		{"movie", "5", `{"tmdb":"5","tvdb":"5"}`, true},
	} {
		if err := st.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec(`INSERT INTO titles (created_at, created_by, updated_at, updated_by, kind, name, sort_name, metadata_source, source_ids, why_added, imdb_rating, trakt_rating)
				VALUES ('2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}', ?, 'x', 'x', 'tmdb', ?, 'by_hand', 7.5, 8.1)`, c.kind, c.ids)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if _, ok, err := OMDbScoresByTMDB(ctx, st.Read(), c.kind, c.tmdb); err != nil || ok != c.found {
			t.Errorf("OMDb %s %s: %v %v", c.kind, c.ids, ok, err)
		}
		if _, _, ok, err := TraktRatingByTMDB(ctx, st.Read(), c.kind, c.tmdb); err != nil || ok != c.found {
			t.Errorf("Trakt %s %s: %v %v", c.kind, c.ids, ok, err)
		}
	}
}
