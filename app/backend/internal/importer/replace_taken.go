package importer

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Why Replace it could not run.
const (
	takenGoneWhy  = "the file in the way is not there any more; import again"
	takenKnownWhy = "HolyArrs knows the file in the way; import again"
)

// TargetTaken says whether a card's reason is the one of a file HolyArrs did
// not place sitting where the import puts its file (with the full stop the
// card adds).
func TargetTaken(reason string) bool {
	return strings.EqualFold(strings.TrimSuffix(strings.TrimSpace(reason), "."), targetTakenWhy)
}

// TakenStep is the step of the download's last import that stopped for
// slotID because a file HolyArrs did not place sits at its target. ok is
// false when there is none.
func (im *Importer) TakenStep(ctx context.Context, slotID, downloadID int64) (mediafiles.PlanStep, bool) {
	imps, err := database.Select[mediafiles.Import](ctx, im.Store.Read(), "imports", "download_id = ? AND instr(result, ?) > 0 ORDER BY id DESC", downloadID, targetTakenWhy)
	if err != nil {
		return mediafiles.PlanStep{}, false
	}
	for _, imp := range imps {
		for i, st := range imp.Plan {
			if i < len(imp.Result) && imp.Result[i].Error == targetTakenWhy && slices.Contains(st.TargetSlotIDs, slotID) {
				return st, true
			}
		}
	}
	return mediafiles.PlanStep{}, false
}

// ReplaceTaken puts the downloaded file for slotID in place of a file
// HolyArrs did not place that blocks it. The file in the way is never written
// over or deleted: it is recorded and moved to the holding folder (Recently
// deleted), whatever the delete-at-once setting says, and it comes back when
// the import fails. A Look-only folder, a protected file and a file
// HolyArrs knows are refused.
func (im *Importer) ReplaceTaken(ctx context.Context, slotID, downloadID int64, by domain.Actor) (ByHandResult, error) {
	refuse := func(why string) (ByHandResult, error) {
		return ByHandResult{Outcome: "refused", Error: why, SlotID: slotID}, nil
	}
	st, ok := im.TakenStep(ctx, slotID, downloadID)
	if !ok {
		return refuse(takenGoneWhy)
	}
	defer byHandStarts()()
	unlock := im.Store.LockFiles()
	defer unlock()
	db := im.Store.Read()
	var sl mediafiles.Slot
	var ver mediafiles.Version
	var lf mediafiles.LibraryFolder
	var item mediafiles.Item
	if err := database.Get(ctx, db, "slots", slotID, &sl); err != nil {
		return ByHandResult{}, err
	}
	if err := database.Get(ctx, db, "versions", sl.VersionID, &ver); err != nil {
		return ByHandResult{}, err
	}
	if err := database.Get(ctx, db, "library_folders", ver.LibraryFolderID, &lf); err != nil {
		return ByHandResult{}, err
	}
	if err := database.Get(ctx, db, "items", sl.ItemID, &item); err != nil {
		return ByHandResult{}, err
	}
	if lf.LookOnly {
		return refuse(mediafiles.ErrLookOnly.Error())
	}
	if err := FolderThere(ctx, db, lf); err != nil {
		return refuse(err.Error())
	}
	target := filepath.Clean(st.TargetPath)
	rel, err := filepath.Rel(lf.Path, target)
	if err != nil || !under(lf.Path, target) || !insideReal(lf.Path, filepath.Dir(target)) {
		return refuse("the new path would leave the Library folder")
	}
	rel = filepath.ToSlash(rel)
	fi, err := os.Lstat(target)
	if errors.Is(err, os.ErrNotExist) {
		return refuse(takenGoneWhy)
	} else if err != nil {
		return refuse(placeWhy(err, err.Error(), st.SourceFile))
	}
	if !fi.Mode().IsRegular() && fi.Mode()&os.ModeSymlink == 0 {
		return refuse("the thing in the way is a folder, not a file")
	}
	// A file HolyArrs knows (placed, adopted or found) is the Slot's own
	// matter: protection and upgrades decide, not this button.
	var known int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM files f JOIN versions v ON v.id = f.version_id
		WHERE v.library_folder_id = ? AND lower(f.relative_path) = lower(?) AND f.state = 'present'`, lf.ID, rel).Scan(&known); err != nil {
		return ByHandResult{}, err
	}
	if known > 0 {
		return refuse(takenKnownWhy)
	}
	now := time.Now()
	held, err := holdPath(lf.Path, rel, now)
	if err != nil {
		return refuse(err.Error())
	}
	heldRel, _ := filepath.Rel(lf.Path, held)
	heldRel = filepath.ToSlash(heldRel)
	release := filepath.Base(rel)
	f := &mediafiles.File{SlotIDs: []int64{}, VersionID: ver.ID, RelativePath: heldRel, Size: fi.Size(), AddedAt: now, Languages: []string{},
		MediaInfo: map[string]any{}, ReleaseName: &release, Origin: "found", PlacedBy: "none", Role: "main", State: "replaced"}
	// The row comes first, so a crash after the move still lists the file
	// in Recently deleted instead of hiding it in the holding folder.
	if err := im.Store.Write(ctx, func(tx *sql.Tx) error { _, err := database.Insert(tx, "files", f, by); return err }); err != nil {
		return ByHandResult{}, err
	}
	dropRow := func() {
		if err := im.Store.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec("DELETE FROM files WHERE id = ?", f.ID); return err }); err != nil {
			log.Printf("importer: replace: dropping the held row %d: %v", f.ID, err)
		}
	}
	// undo returns the file in the way to where it was. When it cannot, as with
	// the drive away, its row stays, so Recently deleted lists it and the
	// clean-up keeps it.
	undo := func() {
		if err := moveFile(held, target); err != nil {
			log.Printf("importer: putting the file in the way back from %s: %v", held, err)
			im.recordStuckHolds(ctx, lf.Path, item.TitleID, slotID, []stuckHold{{f.ID, rel, held, err}}, by)
			return
		}
		dropRow()
	}
	if err := moveFile(target, held); err != nil {
		dropRow()
		return refuse("the file in the way could not be moved to the holding folder: " + err.Error())
	}
	ns, err := mediafiles.ReadNaming(ctx, db)
	if err != nil {
		undo()
		return ByHandResult{}, err
	}
	folders, err := database.Select[mediafiles.LibraryFolder](ctx, db, "library_folders", "1 = 1")
	if err != nil {
		undo()
		return ByHandResult{}, err
	}
	it := ByHandItem{Path: st.SourceFile, SlotID: slotID, fromDownload: downloadID}
	r, err := im.importOneByHand(ctx, db, ns, folders, st.SourceFile, it, by)
	if err != nil || r.Outcome != "placed" {
		undo()
		if err != nil {
			log.Printf("importer: replace for slot %d: %v", slotID, err)
			r.Outcome, r.Error = "failed", wentWrongWhy
		}
		if r.Error != "" {
			_ = im.Store.Write(ctx, func(tx *sql.Tx) error { return mediafiles.SetWaitingSlotReasonTx(tx, slotID, couldNotPlace(r.Error)) })
		}
		return r, nil
	}
	if filepath.Clean(r.Target) != target {
		// Placed under another name: the file in the way was never in it.
		undo()
		return r, nil
	}
	var ti mediafiles.Title
	_ = database.Get(ctx, db, "titles", item.TitleID, &ti)
	im.noteAside(ctx, ti.ID, f.ID, rel, heldRel, false, by)
	im.dropKeptUnpack(context.WithoutCancel(ctx), downloadID)
	if im.OnImported != nil {
		im.OnImported(ctx, downloadID)
	}
	return r, nil
}
