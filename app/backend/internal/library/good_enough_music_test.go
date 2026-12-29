package library

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Music taken over, found by a scan or linked by hand counts the size of the
// file for good enough, as the next check of its Pick rules does.
func TestMusicCountsTheSizeForGoodEnough(t *testing.T) {
	mediafiles.SetOwnTraits([]mediafiles.OwnTrait{{Meta: database.Meta{ID: 1}, Name: "Up to 8 GB", Match: "size", Terms: []string{"-8"}}})
	t.Cleanup(func() { mediafiles.SetOwnTraits(nil) })
	ctx, need := context.Background(), 100
	rules := mediafiles.AnyMusic()
	rules.Traits, rules.GoodEnoughPoints = []mediafiles.TraitPoints{{Trait: mediafiles.OwnTraitKey(1), Points: 200}}, &need
	body, err := json.Marshal(rules)
	if err != nil {
		t.Fatal(err)
	}
	useRules := func(s *database.Store) { runSQL(t, s, "UPDATE pick_rules SET body = json(?)", string(body)) }
	check := func(t *testing.T, s *database.Store) {
		t.Helper()
		var files, good int
		if err := s.Read().QueryRow("SELECT count(*), COALESCE(sum(good_enough), 0) FROM slots WHERE file_id IN (SELECT id FROM files WHERE relative_path LIKE '%.flac')").Scan(&files, &good); err != nil || files == 0 || good != files {
			t.Fatalf("%d of %d lossless tracks good enough, %v", good, files, err)
		}
	}
	t.Run("taken over", func(t *testing.T) {
		svc, s, _, lf := musicService(t)
		useRules(s)
		labMusicFolder(t, lf.Path)
		if res, err := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Lab Band", ID: "mbid:" + labArtist}}, domain.System); err != nil || len(res) != 1 || res[0].Error != "" {
			t.Fatalf("%+v %v", res, err)
		}
		check(t, s)
	})
	t.Run("found by a scan", func(t *testing.T) {
		svc, s, lf, _ := reconcileWorld(t)
		useRules(s)
		flacFile(t, filepath.Join(lf.Path, "Reco Band", "Fifteen (2015)", "11 - Song Number 11.flac"), 200000, 100)
		if _, err := svc.Rescan(ctx, domain.System); err != nil {
			t.Fatal(err)
		}
		check(t, s)
	})
	t.Run("linked by hand", func(t *testing.T) {
		svc, s, lf, partID, _ := albumFolderWorld(t)
		useRules(s)
		flacFile(t, filepath.Join(lf.Path, "Charlotte Gainsbourg", "Unsorted 2006", "01 - AF607105.flac"), 200000, 100)
		if _, err := svc.Rescan(ctx, domain.System); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.LinkAlbumFolder(ctx, partID, "Unsorted 2006", domain.System); err != nil {
			t.Fatal(err)
		}
		check(t, s)
	})
}
