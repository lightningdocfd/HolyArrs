package importer

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// After a real upgrade the item's first arrival is still its old copy's, so
// Home's Just arrived does not call it new, whether or not the old copy is
// deleted at once.
func TestUpgradeKeepsFirstArrival(t *testing.T) {
	ctx := context.Background()
	for _, atOnce := range []bool{false, true} {
		t.Run(fmt.Sprintf("movie, delete at once %v", atOnce), func(t *testing.T) {
			w, _, _ := upgradeWorld(t, "Dune.Part.Two.2024.1080p.WEB.H264-HOLYARRS", "Dune.Part.Two.2024.1080p.WEB.H264-HOLYARRS",
				"Dune.Part.Two.2024.720p.HDTV.x264-OTHER")
			importAtOnce(t, w.s, w.dlID, atOnce)
			checkFirstArrival(t, w.s, w.slotID)
		})
		t.Run(fmt.Sprintf("episode, delete at once %v", atOnce), func(t *testing.T) {
			e := showSetup(t, []int{1}, ep(1))
			old := "Copper.Valley.S01E01.720p.HDTV.x264-OLD"
			rel := "Copper Valley (2025)/Season 1/" + old + ".mkv"
			write(t, filepath.Join(e.lib, filepath.FromSlash(rel)), 100)
			if err := e.s.Write(ctx, func(tx *sql.Tx) error {
				f := &mediafiles.File{SlotIDs: []int64{e.slots[1]}, VersionID: e.vID, RelativePath: rel, Size: 100, AddedAt: time.Now().Add(-time.Hour),
					Languages: []string{}, MediaInfo: map[string]any{}, ReleaseName: &old, Origin: "imported", PlacedBy: "hardlink", Role: "main", State: "present"}
				id, err := database.Insert(tx, "files", f, domain.System)
				if err != nil {
					return err
				}
				_, err = tx.Exec("UPDATE slots SET file_id = ? WHERE id = ?", id, e.slots[1])
				return err
			}); err != nil {
				t.Fatal(err)
			}
			importAtOnce(t, e.s, e.dlID, atOnce)
			checkFirstArrival(t, e.s, e.slots[1])
		})
		// A file of two episodes replaced whole: both keep its date.
		t.Run(fmt.Sprintf("two-episode file, delete at once %v", atOnce), func(t *testing.T) {
			d := showSetup(t, []int{1, 2}, ep(1), ep(2))
			oldDouble(t, d, "Copper.Valley.S01E01E02.720p.HDTV.x264-OLD")
			importAtOnce(t, d.s, d.dlID, atOnce)
			checkFirstArrival(t, d.s, d.slots[1])
			checkFirstArrival(t, d.s, d.slots[2])
		})
	}
}

// importAtOnce imports the download with delete at once on or off.
func importAtOnce(t *testing.T, s *database.Store, dlID int64, atOnce bool) {
	t.Helper()
	ctx := context.Background()
	rules := DefaultFileRules()
	rules.DeleteAtOnce = atOnce
	if err := SaveFileRules(ctx, s, rules, domain.System); err != nil {
		t.Fatal(err)
	}
	if imp, err := (&Importer{Store: s}).Import(ctx, dlID, false, domain.System); err != nil || imp.State != "done" {
		t.Fatalf("%v %+v", err, imp)
	}
}

// checkFirstArrival fails unless the Slot's item first arrived with the
// oldest other main file of its Version, before its current one.
func checkFirstArrival(t *testing.T, s *database.Store, slotID int64) {
	t.Helper()
	ctx := context.Background()
	var item, title, vID, fileID int64
	var newAt string
	if err := s.Read().QueryRowContext(ctx, `SELECT s.item_id, v.title_id, v.id, f.id, f.added_at
		FROM slots s JOIN versions v ON v.id = s.version_id JOIN files f ON f.id = s.file_id WHERE s.id = ?`, slotID).
		Scan(&item, &title, &vID, &fileID, &newAt); err != nil {
		t.Fatal(err)
	}
	var oldAt sql.NullString
	if err := s.Read().QueryRowContext(ctx, "SELECT min(added_at) FROM files WHERE version_id = ? AND role = 'main' AND id != ?",
		vID, fileID).Scan(&oldAt); err != nil {
		t.Fatal(err)
	}
	first, err := mediafiles.FirstArrivals(ctx, s.Read(), []int64{title}, []int64{item})
	if err != nil {
		t.Fatal(err)
	}
	if !oldAt.Valid || first[item] != oldAt.String || oldAt.String >= newAt {
		t.Errorf("first arrival %q, want the old copy's %v (new copy %q)", first[item], oldAt, newAt)
	}
}
