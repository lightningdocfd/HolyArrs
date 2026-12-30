package downloads

import (
	"context"
	"database/sql"
	"net/http/httptest"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// Downloads keeps the stored episode names of a show whose TMDB id is copied
// from its TVDB or TVmaze id.
func TestLocalEpisodesCopiedShowID(t *testing.T) {
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	slots := map[int64]slotInfo{}
	want := map[int64]string{}
	for i, c := range []struct{ ids, name string }{
		{`{"tmdb":"501","tvdb":"501"}`, "Stored"},
		{`{"tmdb":"502","tvmaze":"502"}`, "Stored"},
		{`{"tmdb":"503","tvdb":"9503"}`, "Episode of 503"},
	} {
		ti := mediafiles.Title{Kind: "show", Name: "Show", SortName: "show", SourceIDs: map[string]string{}, MetadataSource: "tvdb",
			NewPartsPolicy: "all", WhyAdded: "by_hand", State: "active", ReleaseGate: "released", GateDriver: "none", Status: "running"}
		if err := s.Write(context.Background(), func(tx *sql.Tx) error {
			id, err := database.Insert(tx, "titles", &ti, domain.System)
			if err != nil {
				return err
			}
			slots[int64(i)] = slotInfo{titleID: id, kind: "show", full: true, line: EpisodeLine{Season: 1, Episode: 1, Name: "Stored"}}
			_, err = tx.Exec("UPDATE titles SET source_ids = ? WHERE id = ?", c.ids, id)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		want[int64(i)] = c.name
	}
	a := &Web{Metadata: metadata.Lab(), SeasonNames: func(_ context.Context, _ metadata.Provider, tmdbID, _ string, _ []int) map[[2]int]string {
		return map[[2]int]string{{1, 1}: "Episode of " + tmdbID}
	}}
	r := httptest.NewRequest("GET", "/api/v1/downloads", nil)
	r.Header.Set("X-HolyArrs-Language", "de")
	a.localEpisodes(r, s.Read(), slots)
	for slot, name := range want {
		if got := slots[slot].line.Name; got != name {
			t.Errorf("slot %d: %q, want %q", slot, got, name)
		}
	}
}
