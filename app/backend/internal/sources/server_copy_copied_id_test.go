package sources

import (
	"context"
	"database/sql"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// The server's copy under a copied TMDB id is another show's, so an episode
// is not judged against it, alone or with its show.
func TestServerCopyCopiedShowID(t *testing.T) {
	s, _ := openStore(t)
	ctx := context.Background()
	season, episode := 1, 1
	show := &mediafiles.Title{Kind: "show", Name: "Dark", SortName: "dark", MetadataSource: "tvdb", NewPartsPolicy: "all", ReleaseGate: "released",
		GateDriver: "none", WhyAdded: "by_hand", Status: "running", State: "active", SourceIDs: map[string]string{"tmdb": "7", "tvdb": "8"}, Aliases: []string{}, MusicTypes: []string{}, Artwork: []string{}}
	it := &mediafiles.Item{Kind: "episode", Numbers: mediafiles.Numbers{Season: &season, Episode: &episode}}
	err := s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO media_servers(created_at, created_by, updated_at, updated_by, name, kind, url, enabled)
			VALUES ('2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}', 'Home', 'plex', 'http://plex', 1)`); err != nil {
			return err
		}
		if err := mediafiles.ReplaceServerCopies(tx, 1, []mediafiles.ServerCopyRow{{Kind: "show", Ref: "tmdb:7",
			Copy: mediafiles.ServerCopy{Season: 1, Episode: 1, Name: "Other.S01E01.720p.HDTV", MediaInfo: map[string]any{"resolution": "720p"}}}}); err != nil {
			return err
		}
		if _, err := database.Insert(tx, "titles", show, domain.System); err != nil {
			return err
		}
		it.TitleID = show.ID
		if _, err := database.Insert(tx, "items", it, domain.System); err != nil {
			return err
		}
		return mediafiles.SetUpgradeOverServer(tx, show.ID)
	})
	if err != nil {
		t.Fatal(err)
	}
	rules, err := mediafiles.DefaultRules(ctx, s.Read(), "show")
	if err != nil {
		t.Fatal(err)
	}
	slot := mediafiles.Slot{ItemID: it.ID}
	for tvdb, want := range map[string]bool{"8": true, "7": false} {
		ti := *show
		ti.SourceIDs = map[string]string{"tmdb": "7", "tvdb": tvdb}
		pr := mediafiles.PickRules{Body: rules}
		if cur, _ := currentOfFile(ctx, s.Read(), ti, slot, pr); (cur != nil) != want {
			t.Errorf("tvdb %s, one episode: %+v", tvdb, cur)
		}
		b := newSlotCurrentBatch(ctx, s.Read(), ti, mediafiles.Version{}, []mediafiles.Slot{slot}, pr)
		if cur, _ := b.of(ctx, s.Read(), *it, slot); (cur != nil) != want {
			t.Errorf("tvdb %s, with its show: %+v", tvdb, cur)
		}
	}
}
