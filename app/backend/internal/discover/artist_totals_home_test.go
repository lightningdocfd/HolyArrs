package discover

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// An artist's track counts and Home's say the same while a release is left
// out and once it is included again, before any refresh.
func TestArtistTotalsMatchHomeForAReleaseIncludedAgain(t *testing.T) {
	t.Parallel()
	s := homeStore(t)
	ctx := context.Background()
	var title mediafiles.Title
	var part mediafiles.Part
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		ins := func(table string, v any) error { _, err := database.Insert(tx, table, v, domain.System); return err }
		title = mediafiles.Title{Kind: "artist", Name: "Artist", SortName: "Artist", MetadataSource: "musicbrainz", WhyAdded: "by_hand", State: "active",
			NewPartsPolicy: "all", ReleaseGate: "released", GateDriver: "none", Status: "released"}
		if err := ins("titles", &title); err != nil {
			return err
		}
		v := mediafiles.Version{TitleID: title.ID, Label: "Main", IsMain: true, LibraryFolderID: 1, PickRulesID: 1, FolderName: "Artist"}
		if err := ins("versions", &v); err != nil {
			return err
		}
		part = mediafiles.Part{TitleID: title.ID, Kind: "album", Name: "Album", Included: false}
		if err := ins("parts", &part); err != nil {
			return err
		}
		pr := domain.AlbumPressing{PartID: part.ID, MBID: "p", Name: "Album", Chosen: true, ChosenBy: "auto", Formats: []string{}, TrackCount: 2,
			Tracks: []domain.PressingTrack{{ID: "t1", Disc: 1, Number: 1}, {ID: "t2", Disc: 1, Number: 2}}}
		if err := ins("pressings", &pr); err != nil {
			return err
		}
		// Three tracks with a file, all flagged: two of the chosen Pressing,
		// one an edition switch had dropped.
		for n := 1; n <= 3; n++ {
			disc, num, now := 1, n, time.Now()
			it := mediafiles.Item{TitleID: title.ID, PartID: &part.ID, Kind: "track", Numbers: mediafiles.Numbers{Disc: &disc, Track: &num},
				SourceIDs: map[string]string{"musicbrainz": fmt.Sprintf("t%d", n)}, DroppedAt: &now}
			if err := ins("items", &it); err != nil {
				return err
			}
			f := mediafiles.File{VersionID: v.ID, RelativePath: fmt.Sprintf("%d.flac", n), Size: 10, AddedAt: now, Origin: "imported", PlacedBy: "move", Role: "main", State: "present"}
			if err := ins("files", &f); err != nil {
				return err
			}
			if err := ins("slots", &mediafiles.Slot{ItemID: it.ID, VersionID: v.ID, State: mediafiles.SlotInLibrary, FileID: &f.ID}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	check := func(step string, want int) {
		t.Helper()
		home, err := homeLibraryCounts(ctx, s.Read(), "t.state != 'removed'", nil, time.Now(), []string{"artist"})
		if err != nil {
			t.Fatal(err)
		}
		tot, err := library.Totals(ctx, s.Read(), title.ID, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if h := home["artist"]; h.Items != want || h.OnDisk != want || tot.Tracks != want || tot.InLibrary != want {
			t.Errorf("%s: home %d/%d, artist %d/%d, want %d", step, h.OnDisk, h.Items, tot.InLibrary, tot.Tracks, want)
		}
	}
	check("left out", 0)
	svc := &library.Service{Store: s, Queue: jobs.New(s, jobs.Options{})}
	if err := svc.IncludeAlbums(ctx, title.ID, []int64{part.ID}, domain.System); err != nil {
		t.Fatal(err)
	}
	check("included again", 2)
}
