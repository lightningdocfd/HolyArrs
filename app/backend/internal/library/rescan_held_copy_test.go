package library

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// An import was cut off after it moved the old copy aside, and another file
// is at its place. A rescan stores that file's size, which does not make the
// old copy a spare: the clean-up still keeps it.
func TestCleanHoldingKeepsAHeldCopyAfterARescan(t *testing.T) {
	ctx := context.Background()
	check := func(t *testing.T, svc *Service, lf mediafiles.LibraryFolder, rel string) {
		t.Helper()
		p := filepath.Join(lf.Path, filepath.FromSlash(rel))
		held := importer.HoldingDir + "/" + svc.now().AddDate(0, 0, -10).Format("2006-01-02") + "/" + rel
		hp := filepath.Join(lf.Path, filepath.FromSlash(held))
		if err := os.MkdirAll(filepath.Dir(hp), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(p, hp); err != nil {
			t.Fatal(err)
		}
		writeFile(t, p, "bad")
		if _, err := svc.Rescan(ctx, domain.System); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.CleanHolding(ctx, domain.System); err != nil {
			t.Fatal(err)
		}
		if !onDisk(lf, held) {
			t.Fatal("the clean-up deleted the old copy")
		}
	}
	t.Run("music", func(t *testing.T) {
		svc, _, _, lf := musicService(t)
		labMusicFolder(t, lf.Path)
		if res, err := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Lab Band", ID: "mbid:" + labArtist}}, domain.System); err != nil || res[0].Error != "" {
			t.Fatal(res, err)
		}
		check(t, svc, lf, "Lab Band/Old Days (2010)/CD1/01 - Song 1.flac")
	})
	t.Run("movie", func(t *testing.T) {
		svc, s, lf, _, fs := deleteWorld(t)
		setFile(t, s, fs[0].ID, "UPDATE slots SET file_id = (SELECT id FROM files WHERE id = ?)")
		p := filepath.Join(lf.Path, filepath.FromSlash(fs[0].RelativePath))
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		setFile(t, s, fs[0].ID, "UPDATE files SET size = ? WHERE id = ?", fi.Size())
		if _, err := svc.Rescan(ctx, domain.System); err != nil { // the first stamp
			t.Fatal(err)
		}
		check(t, svc, lf, fs[0].RelativePath)
	})
}
