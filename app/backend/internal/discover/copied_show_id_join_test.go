package discover

import (
	"context"
	"database/sql"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
	engine "github.com/HolyArrs/holyarrs/app/backend/internal/suggest"
)

// A TMDB show's page is not tied to the Library show that only has its number
// as a copied id.
func TestLibraryJoinCopiedShowID(t *testing.T) {
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	ctx := context.Background()
	h := testHandlers(s, &metadata.Static{})
	h.CardFresh = func(context.Context, metadata.DiscoverItem, int64) (*engine.Fresh, error) { return nil, nil }
	for _, c := range []struct {
		id, ids string
		found   bool
	}{{"1", `{"tmdb":"1","tvdb":"1"}`, false}, {"2", `{"tmdb":"2","tvmaze":"2","tvdb":"9"}`, false}, {"3", `{"tmdb":"3","tvdb":"9"}`, true}} {
		if err := s.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec(`INSERT INTO titles (created_at, created_by, updated_at, updated_by, kind, name, sort_name, metadata_source, source_ids, why_added)
				VALUES ('now', '{}', 'now', '{}', 'show', 'x', 'x', 'tmdb', ?, 'by_hand')`, c.ids)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if v, _, err := h.LibraryJoin(ctx, metadata.DiscoverItem{Kind: "show", TMDBID: c.id}, 1); err != nil || v.InLibrary != c.found {
			t.Errorf("%s: in library %v, %v", c.ids, v.InLibrary, err)
		}
	}
}
