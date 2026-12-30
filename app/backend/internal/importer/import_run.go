package importer

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/logs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// Import places one download into the library, or only plans it when dryRun is set.
func (im *Importer) Import(ctx context.Context, downloadID int64, dryRun bool, by domain.Actor) (made *mediafiles.Import, importErr error) {
	unlock := im.Store.LockFiles()
	defer func() { unlock() }()
	if !dryRun {
		defer unpacking.Delete(downloadID)
		defer copying.Delete(downloadID)
	}
	db := im.Store.Read()
	var d domain.Download
	if err := database.Get(ctx, db, "downloads", downloadID, &d); err != nil {
		return nil, fmt.Errorf("download %d: %w", downloadID, err)
	}
	var dr domain.Downloader
	early := false
	if (d.State == "downloading" || d.State == "stalled") && len(d.SlotIDs) > 1 {
		// A torrent of several episodes that is still coming: the episodes
		// that finished may be placed (see earlyPack).
		if database.Get(ctx, db, "downloaders", d.DownloaderID, &dr) == nil {
			early = earlyPack(ctx, db, d, dr)
		}
	}
	if d.State != "finished" && d.State != "seeding" && !early {
		return nil, fmt.Errorf("download %d is %s, %w", downloadID, d.State, errNotFinished)
	}
	if len(d.SlotIDs) == 0 {
		return nil, fmt.Errorf("download %d has no Slot", downloadID)
	}
	if early && !dryRun && (im.checkOn() || parts.HandsOff(ctx, db)) {
		// A plugin check or hands-off mode answers for a whole download, not for
		// the episodes that happen to be done: they wait for the whole one.
		return nil, ErrPackWaiting
	}
	if imp, ok, err := im.handsOff(ctx, d, dryRun, by); ok {
		return imp, err
	}
	if err := database.Get(ctx, db, "downloaders", d.DownloaderID, &dr); err != nil {
		return nil, err
	}
	var sl mediafiles.Slot
	var ver mediafiles.Version
	var lf mediafiles.LibraryFolder
	var it mediafiles.Item
	var ti mediafiles.Title
	if err := database.Get(ctx, db, "slots", d.SlotIDs[0], &sl); err != nil {
		return nil, err
	}
	var kind, titleState string
	if err := db.QueryRowContext(ctx, "SELECT t.kind, t.state FROM items i JOIN titles t ON t.id = i.title_id WHERE i.id = ?", sl.ItemID).Scan(&kind, &titleState); err != nil {
		return nil, err
	}
	if early && kind != "show" {
		return nil, fmt.Errorf("download %d is %s, not finished", downloadID, d.State)
	}
	if titleState == "removed" || sl.State == mediafiles.SlotRemoved {
		return nil, errors.New("the title or item was removed; import stopped")
	}
	if !dryRun && im.Check != nil && !early { // early: no plugin would look (see above)
		checkKind := map[string]string{"artist": "album", "show": "show"}[kind]
		if checkKind == "" {
			checkKind = "movie"
		}
		// A check can take minutes: other imports must not wait behind it.
		unlock()
		unlock = func() {} // a panic in the check must not unlock twice
		seen := checkedFiles{}
		imp, handled, repl, err := im.checkBeforeImport(ctx, d, dr, sl, checkKind, by, seen)
		unlock = im.Store.LockFiles()
		if handled || err != nil {
			return imp, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err // stopping: the Slots stay for the next start
		}
		// The files were free while the plugin looked: the download and its Slot
		// may have changed. Stop and let the next attempt start from what is there.
		var d2 domain.Download
		var s2 mediafiles.Slot
		if database.Get(ctx, db, "downloads", d.ID, &d2) != nil || mediafiles.LoadSlot(ctx, db, sl.ID, &s2) != nil ||
			(d2.State != "finished" && d2.State != "seeding") || s2.State != sl.State ||
			(s2.ActiveDownloadID == nil) != (sl.ActiveDownloadID == nil) {
			return nil, errChangedDuringCheck
		}
		// Again under the lock, right before planning and placing.
		if !seen.same(nil) {
			return nil, errChangedDuringCheck
		}
		// Replacement files are smaller by design, so the originals answer
		// the check against the size the Release claimed.
		if repl != nil && im.originalsMatch(ctx, db, d) {
			// The import looks only at the plugin's folder, so the unpack kept for the
			// plugin goes here. After a failure it stays: the next try compares it.
			// It also stays while a file waits in it for a person (see dropKeptUnpack).
			if root, ok := domain.MapPath(d.SavePath, dr.PathMap); ok {
				defer func() {
					if importErr == nil && made != nil && !waitsInUnpack(made, d.ID) {
						dropUnpack(root, d.ID)
					}
				}()
			}
			repl.apply(&d, &dr)
			ctx = withReplacement(ctx, repl)
		}
	}
	// A dry run asked to judge a plugin's files plans those.
	if dryRun {
		replacementFrom(ctx).apply(&d, &dr)
	}
	if kind == "artist" {
		if !canImportAlbums {
			return nil, ErrAlbumImport
		}
		return im.importShow(ctx, d, dr, dryRun, by)
	}
	if kind == "show" {
		if !canImportEpisodes {
			return nil, ErrEpisodeImport
		}
		return im.importShow(ctx, d, dr, dryRun, by)
	}
	if !dryRun && sl.State != mediafiles.SlotDownloading && sl.State != mediafiles.SlotImporting {
		return nil, fmt.Errorf("slot %d is %s; nothing to import", sl.ID, sl.State)
	}
	if !dryRun && sl.ActiveDownloadID != nil && *sl.ActiveDownloadID != d.ID {
		return nil, fmt.Errorf("slot %d waits for download %d, not %d; nothing to import", sl.ID, *sl.ActiveDownloadID, d.ID)
	}
	for _, g := range []struct {
		table string
		id    int64
		dst   any
	}{{"versions", sl.VersionID, &ver}, {"items", sl.ItemID, &it}} {
		if err := database.Get(ctx, db, g.table, g.id, g.dst); err != nil {
			return nil, err
		}
	}
	if err := database.Get(ctx, db, "library_folders", ver.LibraryFolderID, &lf); err != nil {
		return nil, err
	}
	if lf.LookOnly {
		return nil, mediafiles.ErrLookOnly
	}
	if err := database.Get(ctx, db, "titles", it.TitleID, &ti); err != nil {
		return nil, err
	}
	year := 0
	if ti.Year != nil {
		year = *ti.Year
	}
	root, rootOK := domain.MapPath(d.SavePath, dr.PathMap)
	cands, bad := candidates(root, d.FilesSeen)
	if !rootOK {
		cands, bad = nil, []mediafiles.PlanStep{unpackStep(d.SavePath, "the Downloader reported a folder with \"..\" in it")}
	}
	ns, err := mediafiles.ReadNaming(ctx, db)
	if err != nil {
		return nil, err
	}
	folder := movieFolder(ns, ver, lf, ti.Name, year)
	rules, err := ReadFileRules(ctx, db)
	if err != nil {
		return nil, err
	}
	prior, err := database.Select[mediafiles.Import](ctx, db, "imports", "download_id = ? AND state = 'placing' ORDER BY id DESC LIMIT 1", d.ID)
	if err != nil {
		return nil, err
	}
	if len(prior) == 1 && !dryRun {
		im.restoreMoves(ctx, lf, &prior[0]) // first: one under a drive that is still away can be reached only now
		// Still away: what the first try wrote down stays as it is.
		if err := im.folderThere(ctx, lf, false, d.ID, by); err != nil {
			return nil, err
		}
	}
	sweepPlaces(ctx, db, placesOf(prior)) // what a run cut short left there, before any free space is counted
	// Release the global file lock while unpacking RAR archives (slow disk I/O),
	// then re-acquire and re-verify the download and slot state before placing.
	// The lock is kept when a cut-off run, of this download or of another one of the
	// title, may have set an old copy aside while the Library still names its old
	// place. A title removed meanwhile, files kept, would leave the only copy to the
	// clean-up of the holding folder.
	nothingAside := len(prior) == 0 && !copyAside(ctx, db, it.TitleID)
	if nothingAside {
		unlock()
		unlock = func() {}
	}
	unpacked, cleanup, unpackWhy := unpackRars(ctx, d.ID, root, cands, rules, dryRun, titleNames(ti)...)
	if nothingAside {
		unlock = im.Store.LockFiles()
	}
	defer cleanup()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if nothingAside && !dryRun {
		var d2 domain.Download
		var s2 mediafiles.Slot
		if database.Get(ctx, db, "downloads", d.ID, &d2) != nil || mediafiles.LoadSlot(ctx, db, sl.ID, &s2) != nil ||
			(d2.State != "finished" && d2.State != "seeding" && !early) || s2.State != sl.State ||
			(s2.ActiveDownloadID == nil) != (sl.ActiveDownloadID == nil) || s2.ActiveDownloadID != nil && *s2.ActiveDownloadID != d.ID {
			return nil, errChangedDuringUnpack
		}
		// Where the movie goes may have changed too: a path of the folder it had
		// then would put the file on the old drive.
		var v2 mediafiles.Version
		var lf2 mediafiles.LibraryFolder
		if database.Get(ctx, db, "versions", ver.ID, &v2) != nil || database.Get(ctx, db, "library_folders", v2.LibraryFolderID, &lf2) != nil ||
			lf2.ID != lf.ID || lf2.Path != lf.Path || lf2.LookOnly || v2.FolderName != ver.FolderName ||
			database.Get(ctx, db, "items", it.ID, &it) != nil {
			return nil, errChangedDuringUnpack
		}
		sl, ver = s2, v2 // with the item: Keep up to date may be off by now
	}
	if !dryRun && len(prior) == 0 && im.programsOnly(ctx, d, root, cands, unpacked, cleanup) {
		return nil, ErrProgramsOnly
	}
	cands = append(cands, unpacked...)
	t := Target{LibraryPath: lf.Path, FolderName: folder, TitleID: ti.ID, TitleName: ti.Name, Aliases: OtherNames(ti), Year: year, SlotIDs: d.SlotIDs, IDs: ti.SourceIDs, Naming: &ns, Edition: ver.Edition,
		Protocol: dr.Protocol, OriginalLanguage: ti.Original()}
	t.readGrab(ctx, im.Store, d.ReleaseID)
	t.oneVideo = videoFiles(cands, t.names()...) == 1
	if t.ReleaseName != "" {
		if t.Others, err = otherTitles(ctx, db, "movie", ti.ID); err != nil {
			return nil, err
		}
	}
	plan := append(append(Plan(cands, t), bad...), unpackSteps(root, unpackWhy)...)
	gone := sourcesGone(root, plan, dr.Protocol == "usenet")
	sweepPlaces(ctx, db, placesOf([]mediafiles.Import{{Plan: plan}}))
	lowSpace, release := im.guard(plan, lf.Path, cands, rules)
	lowSpace.unpackToo(unpacked)
	defer release()
	minutes := 0
	if it.Runtime != nil {
		minutes = *it.Runtime
	}
	original := ""
	if ti.OriginalLanguage != nil {
		original = *ti.OriginalLanguage
	}
	up, err := checkUpgrade(ctx, db, sl, ver, d, dr, root, plan, cands, im.refuseFakes(ctx, db).sparingHandPicks(ctx, im.Store, d.ReleaseID, by), minutes, original, t.names()...)
	if err != nil {
		return nil, err
	}
	im.markMoves(ctx, db, plan, dr, unpacked)
	markLinks(plan, dr)
	imp := &mediafiles.Import{DownloadID: &d.ID, FromPath: root, Kind: "movie", Plan: plan, Result: []mediafiles.PlaceResult{}, Mode: "dry_run", State: "planned"}
	if dryRun {
		return imp, nil
	}
	imp.Mode = "auto"
	if lowSpace != nil {
		im.lowSpace(ctx, lowSpace, sl.ID, ti.ID, d.ID, by)
	}
	recorded := "" // where an earlier run, cut short, set the old copy aside
	if len(prior) == 1 {
		for _, r := range prior[0].Result {
			if r.HeldAside != "" {
				recorded = r.HeldAside
			}
		}
	}
	if up.lie != "" && !hasMain(plan) && !gone {
		hasOld := up.old != nil
		if hasOld && recorded != "" {
			// The old copy stays, so it goes back to its spot first.
			if err := im.folderThere(ctx, lf, false, d.ID, by); err != nil {
				return imp, err
			}
			if held, err := putBackHeld(recorded, filepath.Join(lf.Path, filepath.FromSlash(up.old.RelativePath)), *up.old); err != nil {
				im.recordStuckHolds(ctx, lf.Path, ti.ID, sl.ID, []stuckHold{{up.old.ID, up.old.RelativePath, held, err}}, by)
				hasOld = false
			}
		}
		slotTo, err := im.reject(ctx, imp, sl, d, up.lie, by, hasOld, mediafiles.SlotKept(sl, it.KeepUpToDate, ver.KeepUpToDate))
		if err != nil {
			return imp, err
		}
		slotID, dlID, titleID := sl.ID, d.ID, ti.ID
		e := &domain.Event{Actor: by, Kind: "import_rejected", TitleID: &titleID, SlotID: &slotID, DownloadID: &dlID, Summary: "Import rejected: " + up.lie,
			Data: map[string]any{"import_id": imp.ID, "release_id": d.ReleaseID, "reason": up.lie}, GroupKey: "slot:" + strconv.FormatInt(slotID, 10)}
		if im.Store.AddEvent(ctx, e) == nil {
			im.publish("event", e)
		}
		im.publish("slot", map[string]any{"id": sl.ID, "state": slotTo, "reason": up.lie})
		im.publish("import", imp)
		// The download is named here, not read back from the Slot: reject
		// cleared the Slot's active download in the same write.
		// A download with no Release was added outside HolyArrs: it stays in
		// its Downloader and nothing is searched because of it.
		if d.ReleaseID != nil && im.OnDownloadRejected != nil {
			im.OnDownloadRejected(ctx, d.ID)
		}
		if d.ReleaseID != nil && im.OnRejected != nil {
			im.OnRejected(ctx, sl.ID)
		}
		return imp, nil
	}
	resumable := map[string]time.Time{}
	if len(prior) == 1 {
		imp.Meta = prior[0].Meta
		for _, r := range prior[0].Result {
			if r.Outcome == "placing" || r.Outcome == "placed" {
				resumable[r.SourceFile] = prior[0].CreatedAt
			}
		}
	}
	for _, st := range plan {
		logs.Verbosef("import: placing %s as %s (%s)", st.SourceFile, st.TargetPath, st.Method)
		r := mediafiles.PlaceResult{SourceFile: st.SourceFile, Outcome: "pending", PlacedBy: "none"}
		if st.Method == "hardlink" {
			r.Outcome = "placing"
		}
		imp.Result = append(imp.Result, r)
	}
	var before []mediafiles.PlaceResult
	if len(prior) == 1 {
		before = prior[0].Result
	}
	moveProof(plan, imp.Result, before)
	imp.Result = carryHeld(imp.Result, recorded)
	imp.State = "placing"
	moved := false
	if err := im.Store.Write(ctx, func(tx *sql.Tx) error {
		if sl.State == mediafiles.SlotDownloading {
			if err := mediafiles.MoveSlotTx(tx, sl.ID, mediafiles.SlotImporting, "importing", by); err != nil {
				return err
			}
			moved = true
		}
		if imp.ID > 0 {
			return database.Update(tx, "imports", imp, by)
		}
		_, err := database.Insert(tx, "imports", imp, by)
		return err
	}); err != nil {
		return nil, err
	}
	if moved {
		im.publish("slot", map[string]any{"id": sl.ID, "state": mediafiles.SlotImporting})
	}
	if err := im.folderThere(ctx, lf, len(prior) == 0, d.ID, by); err != nil {
		return imp, err
	}
	heldEarly, sameIdx, oldAbs := "", -1, ""
	if up.old != nil {
		oldAbs = filepath.Join(lf.Path, filepath.FromSlash(up.old.RelativePath))
		for i, st := range plan {
			if st.Method == "hardlink" && filepath.Clean(st.TargetPath) == filepath.Clean(oldAbs) {
				sameIdx = i
			}
		}
	}
	if sameIdx >= 0 {
		if _, err := os.Lstat(recorded); recorded != "" && err == nil {
			heldEarly = recorded
		} else if _, err := os.Lstat(oldAbs); err == nil {
			to := recorded
			if to == "" {
				if to, err = holdPath(lf.Path, up.old.RelativePath, time.Now()); err != nil {
					return imp, fmt.Errorf("moving the old copy aside: %w", err)
				}
			}
			imp.Result[sameIdx].HeldAside = to
			if err := im.Store.Write(ctx, func(tx *sql.Tx) error { return database.Update(tx, "imports", imp, by) }); err != nil {
				return imp, err
			}
			if err := moveFile(oldAbs, to); err != nil {
				return imp, fmt.Errorf("moving the old copy aside: %w", err)
			}
			heldEarly = to
		}
		if crashAt != nil {
			if err := crashAt("held"); err != nil {
				return imp, err
			}
		}
	}
	if err := im.placeFiles(ctx, lf, imp, plan, resumable); err != nil {
		return imp, err
	}
	im.copyRefused(ctx, imp, unpacked, sl.ID, ti.ID, d.ID, by)
	im.placeSideFiles(ctx, imp.FromPath, plan, imp.Result, false, nil)
	if heldEarly != "" {
		imp.Result[sameIdx].HeldAside = heldEarly
	}
	if err := im.stillThere(ctx, lf, imp, by); err != nil {
		return imp, err
	}
	replacedTo := heldEarly
	var stuckErr error // the old copy could not be put back (#1849)
	if up.old != nil {
		placedAny := placedSome(imp.Result)
		switch {
		case !placedAny && heldEarly != "":
			if err := moveFile(heldEarly, oldAbs); err != nil {
				log.Printf("importer: putting the old copy back from %s: %v", heldEarly, err)
				stuckErr = err
			} else {
				replacedTo = ""
				imp.Result[sameIdx].HeldAside = ""
			}
		case !placedAny && sameIdx < 0:
			// No step goes to the old copy's spot now (it was refused, or gets
			// another name), so a run cut short may have left the copy aside.
			if heldEarly, stuckErr = putBackHeld(recorded, oldAbs, *up.old); stuckErr != nil {
				log.Printf("importer: putting the old copy back from %s: %v", heldEarly, stuckErr)
			}
		case placedAny && heldEarly == "" && sameIdx < 0:
			to, err := recorded, error(nil)
			if _, lerr := os.Lstat(oldAbs); lerr != nil {
				if _, rerr := os.Lstat(recorded); recorded == "" || rerr != nil {
					to = ""
				}
			} else {
				if to == "" {
					to, err = holdPath(lf.Path, up.old.RelativePath, time.Now())
				}
				if err == nil {
					for i := range imp.Result {
						if imp.Result[i].Outcome == "placed" {
							imp.Result[i].HeldAside = to
							break
						}
					}
					err = im.Store.Write(ctx, func(tx *sql.Tx) error { return database.Update(tx, "imports", imp, by) })
				}
				if err == nil {
					err = moveFile(oldAbs, to)
				}
				if err == nil && crashAt != nil {
					if cerr := crashAt("held_late"); cerr != nil {
						return imp, cerr
					}
				}
			}
			if err != nil {
				to = ""
				log.Printf("importer: moving the replaced copy aside: %v", err)
				e := &domain.Event{Actor: by, Kind: "file_hold_failed", SlotID: &sl.ID, Summary: "Could not move the replaced copy aside: " + err.Error(),
					Data: map[string]any{"file_id": up.old.ID, "path": up.old.RelativePath}, GroupKey: "slot:" + strconv.FormatInt(sl.ID, 10)}
				if im.Store.AddEvent(ctx, e) == nil {
					im.publish("event", e)
				}
			}
			replacedTo = to
		}
	}
	sizes := make([]int64, len(plan))
	for i, r := range imp.Result {
		if r.Outcome == "placed" {
			if fi, err := os.Stat(plan[i].TargetPath); err == nil {
				sizes[i] = fi.Size()
			}
		}
	}
	how := ""
	for _, r := range imp.Result {
		if r.Outcome == "placed" {
			how = r.PlacedBy
			if r.FellBack {
				how += " (hardlink not possible)"
			}
		}
	}
	slotTo, reason := mediafiles.SlotNeedsADecision, waitForFiles(d, root, im.nothingPlaced(dr, d.FilesSeen, plan), time.Now())
	if why := notPlacedWhy(root, plan, imp.Result); why != "" {
		reason = why
	} else if why := im.unseenWhy(dr, d.SavePath, t.ReleaseName, d.FilesSeen, root, rootOK, plan, len(cands) == 0); why != "" {
		reason = why
	}
	if unpackWhy != "" {
		reason = unpackWhy
	}
	if up.copyWhy != "" {
		reason = up.copyWhy
	}
	for _, r := range imp.Result {
		if strings.HasPrefix(r.Error, "not enough free space") {
			reason = "nothing could be placed: not enough free space in the Library folder"
		}
	}
	if gone {
		// Another app imported the file and removed it: let the download
		// go, as Radarr does, and keep the movie wanted.
		markGone(imp.Result)
		slotTo, reason = mediafiles.SlotWanted, FilesGoneReason
		if sl.FileID != nil && stuckErr == nil {
			slotTo = mediafiles.SlotBetterWanted
		}
	}
	placed, failed := 0, 0
	var fileID int64
	oldRel := "" // where the replaced copy was, for a restore later
	if up.old != nil {
		oldRel = up.old.RelativePath
	}
	var newFile mediafiles.File
	now := time.Now().UTC()
	stuckRel := ""
	err = im.Store.Write(ctx, func(tx *sql.Tx) error {
		if stuckErr != nil {
			var err error
			if stuckRel, err = recordStuckHoldTx(tx, lf.Path, heldEarly, up.old.ID, by); err != nil {
				return err
			}
		}
		if up.old != nil && placedSome(imp.Result) {
			relPath := up.old.RelativePath
			if replacedTo != "" {
				if rp, err := filepath.Rel(lf.Path, replacedTo); err == nil {
					relPath = filepath.ToSlash(rp)
				}
			} else if sameIdx >= 0 {
				relPath += "#replaced-" + strconv.FormatInt(up.old.ID, 10)
			}
			if _, err := tx.Exec("UPDATE files SET state = 'replaced', relative_path = ?, updated_at = ?, updated_by = ? WHERE id = ?",
				relPath, database.FormatTime(now), actorText(by), up.old.ID); err != nil {
				return err
			}
		}
		for i, r := range imp.Result {
			switch r.Outcome {
			case "placed":
				placed++
			case "failed":
				failed++
				continue
			default:
				continue
			}
			step := plan[i]
			rel, err := filepath.Rel(lf.Path, step.TargetPath)
			if err != nil {
				return err
			}
			name, p := t.movieName(step.SourceFile, releasename.Parse(filepath.Base(step.SourceFile), releasename.Hints{}))
			p = withInspectedResolution(p, up.facts[step.SourceFile])
			size := sizes[i]
			f := &mediafiles.File{SlotIDs: step.TargetSlotIDs, VersionID: ver.ID, RelativePath: filepath.ToSlash(rel), Size: size, AddedAt: now,
				Quality:   mediafiles.Quality{Resolution: p.Resolution.Value, Source: p.Source.Value, Codec: p.Codec.Value, HDR: p.HDR.Value},
				Languages: InspectedLanguages(up.facts[step.SourceFile]), MediaInfo: map[string]any{"step": mediafiles.StepFor(p), "torrent_name": t.ReleaseName, "protocol": t.Protocol}, ReleaseName: &name, Origin: "imported", PlacedBy: r.PlacedBy,
				FellBack: r.FellBack, Role: "main", State: "present"}
			if f.Languages == nil {
				f.Languages = []string{}
			}
			for k, value := range up.facts[step.SourceFile] {
				f.MediaInfo[k] = value
			}
			keepGrabFlags(ctx, tx, d.ID, f.MediaInfo)
			mediafiles.RecordReleaseQuality(f.MediaInfo, name, p)
			if g := p.Group.Value; g != "" {
				f.Group = &g
			}
			newFile = *f
			if f.Protected, err = mediafiles.TakeNotesAtTx(ctx, tx, ver.ID, f.RelativePath); err != nil {
				return err
			}
			id, err := database.Insert(tx, "files", f, by)
			if err != nil {
				return err
			}
			fileID = id
		}
		switch {
		case placed > 0 && failed == 0:
			imp.State = "done"
		case placed > 0:
			imp.State = "partly_done"
		default:
			imp.State = "failed"
		}
		if err := database.Update(tx, "imports", imp, by); err != nil {
			return err
		}
		ge := false
		if fileID > 0 {
			var holdsAudio bool
			ge, holdsAudio = mediafiles.PlacedFile(newFile, *newFile.ReleaseName, ver, ti, up.rules)
			if _, err := tx.Exec("UPDATE slots SET file_id = ?, active_download_id = NULL, good_enough = ? WHERE id = ?", fileID, ge, sl.ID); err != nil {
				return err
			}
			if why := lessThanAsked(0, holdsAudio); why != "" && d.ReleaseID != nil {
				if err := notAgainForTx(tx, *d.ReleaseID, []int64{sl.ID}, why); err != nil {
					return err
				}
			}
			slotTo, reason = mediafiles.SlotInLibrary, "placed by "+how
			if up.old != nil {
				reason += "; replaced " + up.oldName
			}
		} else if gone {
			if err := mediafiles.ClearSlotDownloadTx(tx, sl.ID); err != nil {
				return err
			}
		}
		if err := mediafiles.MoveSlotTx(tx, sl.ID, slotTo, reason, by); err != nil {
			return err
		}
		if slotTo == mediafiles.SlotInLibrary && !ge && mediafiles.SlotKept(sl, it.KeepUpToDate, ver.KeepUpToDate) {
			slotTo = mediafiles.SlotBetterWanted
			return mediafiles.MoveSlotTx(tx, sl.ID, slotTo, reason+"; below good enough, so a better copy is sought", by)
		}
		return nil
	})
	if err != nil {
		return imp, err
	}
	if stuckErr != nil {
		im.stuckHoldEvents(ctx, ti.ID, sl.ID, up.old.ID, up.old.RelativePath, stuckRel, stuckErr, by)
	}
	im.publish("slot", map[string]any{"id": sl.ID, "state": slotTo, "reason": reason})
	summary := fmt.Sprintf("Import %s: %d placed", imp.State, placed)
	if how != "" {
		summary += " by " + how
	}
	if placed == 0 && imp.State == "failed" {
		summary = "Import failed: " + reason
	}
	slotID, dlID, titleID := sl.ID, d.ID, ti.ID
	e := &domain.Event{Actor: by, Kind: "import_" + imp.State, TitleID: &titleID, SlotID: &slotID, DownloadID: &dlID, Summary: summary,
		Data: map[string]any{"import_id": imp.ID, "result": imp.Result, "from": imp.FromPath, "paths": planPaths(imp.Plan)}, GroupKey: "slot:" + strconv.FormatInt(slotID, 10)}
	if up.old != nil && fileID > 0 {
		im.markUpgrade(ctx, e.Data, map[int64]int64{up.old.ID: fileID})
	}
	if im.Store.AddEvent(ctx, e) == nil {
		im.publish("event", e)
	}
	if up.old != nil && fileID > 0 {
		e := &domain.Event{Actor: by, Kind: "file_replaced", TitleID: &titleID, SlotID: &slotID, DownloadID: &dlID,
			Summary: "Replaced " + up.oldName + " with a better copy", Data: map[string]any{"old_file_id": up.old.ID, "new_file_id": fileID, "moved_to": replacedTo, "from": oldRel},
			GroupKey: "slot:" + strconv.FormatInt(slotID, 10)}
		im.upgradeFacts(ctx, e.Data, up.old.ID, fileID)
		oldInfo := statHeldOrRel(lf.Path, replacedTo, oldRel)
		oldSize := up.old.Size
		if oldInfo != nil {
			oldSize = oldInfo.Size()
		}
		dropReplaced(ctx, im.Store, up.old.ID, e.Data, by)
		if im.Store.AddEvent(ctx, e) == nil {
			im.publish("event", e)
		}
		if !dryRun {
			im.notifyReplaced(ctx, []ReplacedFile{{Root: lf.Path, Rel: oldRel, TitleID: titleID, Size: oldSize, Info: oldInfo}})
		}
	}
	im.publish("import", imp)
	if imp.State == "done" && !dryRun && im.OnImported != nil {
		im.OnImported(ctx, d.ID)
	}
	if gone && im.OnFilesGone != nil {
		im.OnFilesGone(ctx, ti.ID)
	}
	return imp, nil
}

func (im *Importer) importBackoff(ctx context.Context, downloadID int64) (bool, error) {
	var failed int
	var last sql.NullString
	err := im.Store.Read().QueryRowContext(ctx, `SELECT count(*), max(ended_at) FROM jobs WHERE kind = ? AND state = 'failed'
		AND json_extract(subject, '$.type') = 'download' AND json_extract(subject, '$.id') = ?`, KindImport, downloadID).Scan(&failed, &last)
	if err != nil || failed == 0 || !last.Valid {
		return false, err
	}
	end, err := time.Parse(time.RFC3339Nano, last.String)
	if err != nil {
		return false, nil
	}
	// The wait doubles per failure from ten minutes and stops at one day.
	wait := 24 * time.Hour
	if failed <= 8 {
		wait = min(wait, 10*time.Minute<<(failed-1))
	}
	return time.Since(end) < wait, nil
}

// In the lists below "= +d.id" lets SQLite find the jobs of a download by
// jobs_subject. Without the plus it reads every import job there ever was,
// once for each finished download.

// earlyLeftDownloads lists the finished downloads of several episodes with a
// Slot still downloading for them after an import placed others, and no
// import in progress or queued. The import asked for when the download
// finished is dropped while an early import still runs, and that one may
// have read the download before it finished.
func earlyLeftDownloads(ctx context.Context, db *sql.DB) ([]int64, error) {
	return idsOf(ctx, db, `SELECT DISTINCT d.id FROM slots s
		CROSS JOIN downloads d ON d.id = s.active_download_id
		WHERE s.state = 'downloading' AND d.state IN ('finished', 'seeding')
		AND EXISTS (SELECT 1 FROM json_each(d.slot_ids) j WHERE j.value = s.id)
		AND COALESCE(json_array_length(d.pack_files), 0) = 0 AND json_array_length(d.slot_ids) > 1
		AND EXISTS (SELECT 1 FROM imports x WHERE x.download_id = d.id AND x.state IN ('done', 'partly_done'))
		AND NOT EXISTS (SELECT 1 FROM imports x WHERE x.download_id = d.id AND x.state IN ('approved', 'placing', 'waiting_for_you'))
		AND NOT EXISTS (SELECT 1 FROM jobs q WHERE q.kind = ? AND q.state IN ('queued', 'running')
			AND json_extract(q.subject, '$.type') = 'download' AND json_extract(q.subject, '$.id') = +d.id)
		ORDER BY d.id`, KindImport)
}

// importingDownloads lists the finished downloads that have a Slot left
// importing while no import job waits or runs for them: the app stopped
// between waking the Slot and queueing its import, or the job was cancelled.
func importingDownloads(ctx context.Context, db *sql.DB) ([]int64, error) {
	var anyImporting int
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM slots WHERE state = 'importing')`).Scan(&anyImporting); err != nil {
		return nil, err
	}
	if anyImporting == 0 {
		return nil, nil
	}
	return idsOf(ctx, db, `SELECT DISTINCT d.id FROM downloads d, json_each(d.slot_ids) j JOIN slots s ON s.id = j.value
		WHERE d.state IN ('finished', 'seeding') AND s.state = 'importing' AND (s.active_download_id IS NULL OR s.active_download_id = d.id)
		AND NOT EXISTS (SELECT 1 FROM jobs q WHERE q.kind = ? AND q.state IN ('queued', 'running')
			AND json_extract(q.subject, '$.type') = 'download' AND json_extract(q.subject, '$.id') = +d.id)
		ORDER BY d.id`, KindImport)
}

// gaveUpDownloads lists the finished show and album downloads whose import
// gave up after it began placing: their Slots wait on that card, and a later
// try finishes what the fault cut short.
func gaveUpDownloads(ctx context.Context, db *sql.DB) ([]int64, error) {
	var anyGaveUp int
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM slots s JOIN items i ON i.id = s.item_id JOIN titles t ON t.id = i.title_id
		WHERE s.state = 'needs_a_decision' AND s.last_reason = ? AND t.kind IN ('show', 'artist'))`, gaveUpWhy).Scan(&anyGaveUp); err != nil {
		return nil, err
	}
	if anyGaveUp == 0 {
		return nil, nil
	}
	return idsOf(ctx, db, `SELECT DISTINCT d.id FROM downloads d, json_each(d.slot_ids) j JOIN slots s ON s.id = j.value
		JOIN items i ON i.id = s.item_id JOIN titles t ON t.id = i.title_id
		WHERE d.state IN ('finished', 'seeding') AND s.state = 'needs_a_decision' AND s.last_reason = ? AND t.kind IN ('show', 'artist')
		AND (s.active_download_id IS NULL OR s.active_download_id = d.id)
		AND (SELECT x.state FROM imports x WHERE x.download_id = d.id ORDER BY x.id DESC LIMIT 1) = 'placing'
		AND NOT EXISTS (SELECT 1 FROM jobs q WHERE q.kind = ? AND q.state IN ('queued', 'running')
			AND json_extract(q.subject, '$.type') = 'download' AND json_extract(q.subject, '$.id') = +d.id)
		ORDER BY d.id`, gaveUpWhy, KindImport)
}

// importingWithoutDownload lists the Slots left importing that no download
// still running or finished was grabbed for (it failed, vanished or was
// cleaned meanwhile) and no import job waits or runs for.
func importingWithoutDownload(ctx context.Context, db *sql.DB) ([]int64, error) {
	return idsOf(ctx, db, `SELECT s.id FROM slots s WHERE s.state = 'importing'
		AND NOT EXISTS (SELECT 1 FROM downloads d WHERE s.active_download_id IS NOT NULL AND d.id = s.active_download_id
			AND d.state IN ('finished', 'seeding', 'sent', 'queued', 'downloading', 'stalled', 'paused')
			AND EXISTS (SELECT 1 FROM json_each(d.slot_ids) j WHERE j.value = s.id))
		AND NOT EXISTS (SELECT 1 FROM downloads d, json_each(d.slot_ids) j WHERE s.active_download_id IS NULL AND j.value = s.id
			AND d.state IN ('finished', 'seeding', 'sent', 'queued', 'downloading', 'stalled', 'paused'))
		AND NOT EXISTS (SELECT 1 FROM jobs q CROSS JOIN downloads d ON d.id = json_extract(q.subject, '$.id')
			WHERE q.kind = ? AND q.state IN ('queued', 'running') AND json_extract(q.subject, '$.type') = 'download'
			AND EXISTS (SELECT 1 FROM json_each(d.slot_ids) j WHERE j.value = s.id))
		ORDER BY s.id`, KindImport)
}

func idsOf(ctx context.Context, db *sql.DB, q string, args ...any) ([]int64, error) {
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
