package importer

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/logs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func (im *Importer) importShow(ctx context.Context, d domain.Download, dr domain.Downloader, dryRun bool, by domain.Actor) (*mediafiles.Import, error) {
	if !dryRun {
		mu, _ := im.runs.LoadOrStore(d.ID, &sync.Mutex{})
		mu.(*sync.Mutex).Lock()
		defer mu.(*sync.Mutex).Unlock()
		if showImportEntered != nil {
			showImportEntered(d.ID)
		}
		if err := im.reload(ctx, &d, &dr); err != nil {
			return nil, err
		}
	}
	db := im.Store.Read()
	slots, ver, ti, err := readShowSlots(ctx, db, d)
	if err != nil {
		return nil, err
	}
	early := earlyPack(ctx, db, d, dr)
	if !early && !dryRun && d.PackFiles == nil && d.State != "finished" && d.State != "seeding" {
		return nil, ErrPackWaiting // it changed since Import read it: its files may be unfinished
	}
	files, waiting := packReady(d, dr, early)
	for id := range waiting {
		if ss := slots[id]; ss != nil && ss.live && !dryRun {
			ss.live = false // its file is switched on but not finished: it stays downloading
		} else {
			delete(waiting, id)
		}
	}
	liveAny := anyLive(slots)
	if !dryRun && !liveAny && len(waiting) > 0 {
		if err := reopenPack(ctx, im.Store, d.ID); err != nil {
			return nil, err
		}
		return nil, ErrPackWaiting
	}
	if !dryRun && !liveAny && !im.doneEarly(ctx, d, dr, ti) {
		return nil, im.noneLive(ctx, d, dr, early)
	}
	var lf mediafiles.LibraryFolder
	if err := database.Get(ctx, db, "library_folders", ver.LibraryFolderID, &lf); err != nil {
		return nil, err
	}
	if lf.LookOnly {
		return nil, mediafiles.ErrLookOnly
	}
	var pr mediafiles.PickRules
	if err := database.Get(ctx, db, "pick_rules", ver.PickRulesID, &pr); err != nil {
		return nil, err
	}
	ns, err := mediafiles.ReadNaming(ctx, db)
	if err != nil {
		return nil, err
	}
	rules, err := ReadFileRules(ctx, db)
	if err != nil {
		return nil, err
	}
	music := ti.Kind == "artist"
	itemWhere := "title_id = ? AND kind = 'episode' AND dropped_at IS NULL"
	args := []any{ti.ID}
	if music {
		part := slots[d.SlotIDs[0]].it.PartID
		if part == nil {
			return nil, fmt.Errorf("download %d: its first track belongs to no album; an album import needs one", d.ID)
		}
		itemWhere = "title_id = ? AND kind = 'track' AND dropped_at IS NULL AND part_id = ?"
		args = append(args, *part)
	}
	items, err := database.Select[mediafiles.Item](ctx, db, "items", itemWhere, args...)
	if err != nil {
		return nil, err
	}
	verSlots, err := database.Select[mediafiles.Slot](ctx, db, "slots", "version_id = ?", ver.ID)
	if err != nil {
		return nil, err
	}
	slotOf := map[int64]int64{}
	for _, s := range verSlots {
		slotOf[s.ItemID] = s.ID
	}
	year := 0
	if ti.Year != nil {
		year = *ti.Year
	}
	relName := ""
	if d.ReleaseID != nil {
		_ = db.QueryRowContext(ctx, "SELECT name FROM releases WHERE id = ?", *d.ReleaseID).Scan(&relName)
	}
	showNaming := ns.ForShow(ti)
	t := ShowTarget{LibraryPath: lf.Path, Show: mediafiles.WithSeasonNames(ctx, db, mediafiles.TitleRef{ID: ti.ID, Name: ti.Name, Aliases: OtherNames(ti), Year: year, Kind: "show"}),
		IDs: ti.SourceIDs, Order: mediafiles.OrderAired, ReleaseName: relName, Protocol: dr.Protocol, Naming: &showNaming, ByOrder: ti.EpisodeGroupID != nil && *ti.EpisodeGroupID != "", OriginalLanguage: ti.Original()}
	if ti.EpisodeOrder != nil && *ti.EpisodeOrder != "" {
		t.Order = *ti.EpisodeOrder
	}
	t.FolderName = showFolder(ns, ver.FolderName, ti.Name, year, ti.SourceIDs)
	if relName != "" && !music {
		if t.Others, err = otherTitles(ctx, db, "show", ti.ID); err != nil {
			return nil, err
		}
	}
	t.Episodes = append(t.Episodes, showEpisodes(items, slotOf, slots, dryRun)...)
	root, rootOK := domain.MapPath(d.SavePath, dr.PathMap)
	if early {
		files = onDisk(root, files) // a file still in qBittorrent's folder for incomplete torrents waits
	}
	cands, bad := candidates(root, files)
	if !rootOK {
		cands, bad = nil, []mediafiles.PlanStep{unpackStep(d.SavePath, "the Downloader reported a folder with \"..\" in it")}
	}
	prior, err := database.Select[mediafiles.Import](ctx, db, "imports", "download_id = ? AND state = 'placing' ORDER BY id DESC LIMIT 1", d.ID)
	if err != nil {
		return nil, err
	}
	if len(prior) == 1 && !dryRun {
		im.restoreMoves(ctx, lf, &prior[0])
		if err := im.folderThere(ctx, lf, false, d.ID, by); err != nil {
			return nil, err
		}
	}
	sweepPlaces(ctx, db, placesOf(prior)) // what a run cut short left there, before any free space is counted
	unpacked, cleanup, unpackWhy := unpackRars(ctx, d.ID, root, cands, rules, dryRun, t.names()...)
	defer cleanup()
	if !dryRun && !early && len(waiting) == 0 && len(prior) == 0 && im.programsOnly(ctx, d, root, cands, unpacked, cleanup) {
		return nil, ErrProgramsOnly
	}
	cands = append(cands, unpacked...)
	bad = append(bad, unpackSteps(root, unpackWhy)...)
	var plan []mediafiles.PlanStep
	if music {
		at, err := albumTarget(ctx, db, lf, ver, ti, items, slotOf, slots, dryRun, ns)
		if err != nil {
			return nil, err
		}
		plan = PlanTracks(cands, at)
	} else {
		if err := im.joinWanted(ctx, showJoin{d: &d, dr: dr, t: &t, root: root, cands: cands, ver: ver, ti: ti, items: items, slotOf: slotOf, slots: slots, early: early, dryRun: dryRun, by: by}); err != nil {
			return nil, err
		}
		t.videosComing, t.seen, t.placed = videosComing(d, cands, early, t.names()...), seenCands(d), placedBefore(ctx, db, d.ID)
		t.oneVideo = videoFiles(cands, t.names()...)+t.videosComing == 1
		t.spares = map[string][]int64{}
		plan = PlanEpisodes(cands, t)
	}
	plan = append(plan, bad...)
	gone := sourcesGone(root, plan, dr.Protocol == "usenet")
	plan = keepLeft(ctx, plan)
	sweepPlaces(ctx, db, placesOf([]mediafiles.Import{{Plan: plan}}))
	lowSpace, release := im.guard(plan, lf.Path, cands, rules)
	defer release()
	if music {
		wholeAlbumSpace(plan, lowSpace)
	} else if lowSpace != nil {
		lowSpace.Rest = 0 // an episode is placed without the others
	}
	lowSpace.unpackToo(unpacked)

	moving := map[int][]int64{} // plan step to the other episodes whose copy it replaces too
	olds := map[int][]mediafiles.File{}
	inspected := map[string]map[string]any{}
	fakes := im.refuseFakes(ctx, db).sparingHandPicks(ctx, im.Store, d.ReleaseID, by)
	var claimed int64
	if d.ReleaseID != nil {
		_ = db.QueryRowContext(ctx, "SELECT COALESCE(size, 0) FROM releases WHERE id = ?", *d.ReleaseID).Scan(&claimed)
	}
	claimedSet := claimSet(d, dr, cands, early)
	mismatch := anotherAlbum(ctx, db, fakes.claimMismatch(claimed, claimedSet), cands, items, ns.MusicReadTags)
	pack := !music && relName != "" && videoFiles(claimedSet, t.names()...) > 1 &&
		(len(d.SlotIDs) > 1 || mediafiles.IsPack(releasename.Parse(relName, releasename.Hints{Show: true})))
	lower := map[int]int{} // plan step to the real size of a pack's lower file
	for i := range plan {
		if plan[i].Method != "hardlink" {
			continue
		}
		if sourceNotPresent(root, cands, plan[i].SourceFile) {
			plan[i].Method, plan[i].TargetPath = "refuse", ""
			plan[i].Why = append(plan[i].Why, NotPresentYetWhy)
			continue
		}
		if copyInProgress(cands, plan[i].SourceFile) {
			plan[i].Method, plan[i].TargetPath = "refuse", ""
			plan[i].Why = append(plan[i].Why, CopyingWhy)
			continue
		}
		seen := map[int64]bool{}
		for _, id := range plan[i].TargetSlotIDs {
			ss := slots[id]
			if ss == nil || ss.sl.FileID == nil || seen[*ss.sl.FileID] {
				continue
			}
			seen[*ss.sl.FileID] = true
			var f mediafiles.File
			if err := database.Get(ctx, db, "files", *ss.sl.FileID, &f); err == nil && f.State == "present" {
				olds[i] = append(olds[i], f)
			}
		}
		copyWhy := ""
		for _, old := range olds[i] {
			if old.Protected {
				copyWhy = "the copy in place is protected; choose another Version for an upgrade"
			}
		}
		if !music && copyWhy == "" {
			facts := InspectFacts(plan[i].SourceFile, ti.Original())
			inspected[plan[i].SourceFile] = facts
			copyWhy = unreadOr(copyRefusal(ver, filepath.Base(plan[i].SourceFile), relName, "", facts), facts, plan[i].SourceFile)
		}
		if copyWhy != "" {
			if w := fakes.wrongAudioWhy(copyWhy, plan[i].SourceFile, inspected[plan[i].SourceFile], ver.AudioLanguages); w != "" {
				copyWhy = w
				markLied(slots, plan[i].TargetSlotIDs, w)
			}
			plan[i].Method, plan[i].TargetPath = "refuse", ""
			plan[i].Why = append(plan[i].Why, copyWhy)
			delete(olds, i)
			continue
		}
		minutes := 0
		for _, id := range plan[i].TargetSlotIDs {
			if ss := slots[id]; ss != nil && ss.it.Runtime != nil && minutes >= 0 {
				minutes += *ss.it.Runtime
			} else {
				minutes = -1
			}
		}
		if !music && sampleByLength(inspected[plan[i].SourceFile], fakes.lengthMinutes(max(minutes, 0))) {
			plan[i].Method, plan[i].TargetPath = "refuse", ""
			plan[i].Why = append(plan[i].Why, "a sample, not the full video (it plays "+lengthWords(factInt(inspected[plan[i].SourceFile], "runtime_seconds"))+")")
			delete(olds, i)
			continue
		}
		if w := wholeAlbumFile(music, plan[i], slots, cands); w != "" {
			markLied(slots, allSlotIDs(slots), w) // the whole download is the wrong shape, not this one track
			plan[i].Method, plan[i].TargetPath = "refuse", ""
			plan[i].Why = append(plan[i].Why, w)
			delete(olds, i)
			continue
		}
		why, err := fakes.fakeFileOf(plan[i].SourceFile, music, max(minutes, 0), relName)
		if err != nil {
			plan[i].Method, plan[i].TargetPath = "refuse", ""
			plan[i].Why = append(plan[i].Why, unreadable(plan[i].SourceFile, err))
			continue
		}
		if why == "" {
			why = mismatch
		}
		if why != "" {
			markLied(slots, plan[i].TargetSlotIDs, why)
			plan[i].Method, plan[i].TargetPath = "refuse", ""
			plan[i].Why = append(plan[i].Why, why)
			continue
		}
		name := releaseStem(plan[i].SourceFile)
		oldName := ""
		if len(olds[i]) > 0 {
			oldName = fileName(olds[i][0])
		}
		why, smaller := lieWhy(name, relName, len(olds[i]) > 0, oldName, pr.Body, inspected[plan[i].SourceFile])
		if why != "" && pack && !fakes.silent(inspected[plan[i].SourceFile]) {
			_, p := t.episodeName(plan[i].SourceFile, releasename.Parse(filepath.Base(plan[i].SourceFile), releasename.Hints{Show: true}))
			if lower[i], why = packSmaller(why, smaller, p, pr, inspected[plan[i].SourceFile], olds[i]); lower[i] > 0 {
				plan[i].TargetPath = sizedPath(plan[i].TargetPath, lower[i])
				plan[i].Why = append(plan[i].Why, fmt.Sprintf("imported as %dp, the pack's name says more", lower[i]))
			}
		}
		if why == "" && music && len(olds[i]) > 0 {
			why = lossyOverLossless(plan[i].SourceFile, relName, olds[i][0], filepath.Join(lf.Path, filepath.FromSlash(olds[i][0].RelativePath)), pr.Body)
		}
		if why != "" {
			markLied(slots, plan[i].TargetSlotIDs, why)
			plan[i].Method, plan[i].TargetPath = "refuse", ""
			plan[i].Why = append(plan[i].Why, why)
			delete(olds, i)
			continue
		}
		if fakes.holdSilent(&plan[i], inspected[plan[i].SourceFile]) {
			delete(olds, i)
			continue
		}
		if moving[i], err = t.claimName(ctx, db, &plan[i], ver.ID, olds[i], verSlots, slots, items); err != nil {
			return nil, err
		}
		if plan[i].Method != "hardlink" {
			delete(olds, i)
			continue
		}
		noteReplaces(&plan[i], olds[i])
	}
	filled := hardlinkedSlots(plan, moving)
	for i, st := range plan {
		for _, id := range st.TargetSlotIDs {
			if ss := slots[id]; ss != nil && st.Method == "hardlink" {
				ss.step = i
			}
		}
	}
	if early && !dryRun && !im.earlySlots(slots, d.SlotIDs, root, plan) {
		return nil, ErrPackWaiting // no episode of this torrent has finished that a Slot waits for
	}
	im.markMoves(ctx, db, plan, dr, unpacked)
	markLinks(plan, dr)
	imp := &mediafiles.Import{DownloadID: &d.ID, FromPath: root, Kind: map[bool]string{false: "episodes", true: "tracks"}[music], Plan: plan, Result: []mediafiles.PlaceResult{}, Mode: "dry_run", State: "planned"}
	if dryRun {
		return imp, nil
	}
	imp.Mode = "auto"
	firstSlot := d.SlotIDs[0]
	if lowSpace != nil {
		im.lowSpace(ctx, lowSpace, firstSlot, ti.ID, d.ID, by)
	}

	resumable := map[string]time.Time{}
	recorded := setAsideBefore(prior)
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
	imp.Result = carryAllHeld(imp.Result, recorded) // this try can be cut short too
	imp.State = "placing"
	var moved []int64
	if err := im.Store.Write(ctx, func(tx *sql.Tx) error {
		for _, id := range d.SlotIDs {
			if ss := slots[id]; ss.live && ss.sl.State == mediafiles.SlotDownloading {
				if err := mediafiles.MoveSlotTx(tx, id, mediafiles.SlotImporting, "importing", by); err != nil {
					return err
				}
				moved = append(moved, id)
			}
		}
		if imp.ID > 0 {
			return database.Update(tx, "imports", imp, by)
		}
		_, err := database.Insert(tx, "imports", imp, by)
		return err
	}); err != nil {
		return nil, err
	}
	for _, id := range moved {
		im.publish("slot", map[string]any{"id": id, "state": mediafiles.SlotImporting})
	}
	if err := im.folderThere(ctx, lf, len(prior) == 0, d.ID, by); err != nil {
		return imp, err
	}
	whole := func(f mediafiles.File) bool { return allIn(f.SlotIDs, filled) }
	abs := func(f mediafiles.File) string { return filepath.Join(lf.Path, filepath.FromSlash(f.RelativePath)) }
	save := func() error {
		return im.Store.Write(ctx, func(tx *sql.Tx) error { return database.Update(tx, "imports", imp, by) })
	}
	heldFirst := map[int]string{}
	for i, fs := range olds {
		for _, f := range fs {
			if !whole(f) || !covers(slices.Concat(plan[i].TargetSlotIDs, moving[i]), f) || filepath.Clean(abs(f)) != filepath.Clean(plan[i].TargetPath) {
				continue
			}
			if r := heldFrom(recorded, f.RelativePath); r != "" {
				heldFirst[i], imp.Result[i].HeldAside = r, r
				continue
			}
			if _, err := os.Lstat(abs(f)); err != nil {
				continue
			}
			to, err := holdPath(lf.Path, f.RelativePath, time.Now())
			if err != nil {
				return imp, fmt.Errorf("moving the old copy aside: %w", err)
			}
			imp.Result[i].HeldAside = to
			if err := save(); err != nil {
				return imp, err
			}
			if err := moveFile(abs(f), to); err != nil {
				return imp, fmt.Errorf("moving the old copy aside: %w", err)
			}
			heldFirst[i] = to
		}
	}
	if crashAt != nil && len(heldFirst) > 0 {
		if err := crashAt("held"); err != nil {
			return imp, err
		}
	}
	if err := im.placeFiles(ctx, lf, imp, plan, resumable); err != nil {
		return imp, err
	}
	im.copyRefused(ctx, imp, unpacked, firstSlot, ti.ID, d.ID, by)
	im.placeSideFiles(ctx, imp.FromPath, plan, imp.Result, true, sideReady(root, d, early))
	im.lateSideFiles(ctx, d, imp.ID)
	for i, to := range heldFirst {
		imp.Result[i].HeldAside = to
	}
	if err := im.stillThere(ctx, lf, imp, by); err != nil {
		return imp, err
	}
	placedSlot := placedSlots(plan, moving, imp.Result)
	wholePlaced := func(f mediafiles.File) bool { return allIn(f.SlotIDs, placedSlot) }
	replacedTo := map[int64]string{}
	var stuck []stuckHold         // old copies that could not be put back (#1849)
	oldRels := map[int64]string{} // where each replaced copy was, for a restore later
	for i, fs := range olds {
		placed := imp.Result[i].Outcome == "placed"
		for _, f := range fs {
			if !whole(f) {
				continue
			}
			sameSpot := filepath.Clean(abs(f)) == filepath.Clean(plan[i].TargetPath)
			switch {
			case sameSpot && !placed:
				if to := heldFirst[i]; to != "" {
					if err := moveFile(to, abs(f)); err != nil {
						log.Printf("importer: putting the old copy back from %s: %v", to, err)
						stuck = append(stuck, stuckHold{f.ID, f.RelativePath, to, err})
					} else {
						imp.Result[i].HeldAside = ""
					}
				}
			case sameSpot:
				replacedTo[f.ID] = heldFirst[i]
			case placed && !wholePlaced(f): // it stays for the episodes whose step failed (keepOldCopies)
			case placed:
				if _, done := replacedTo[f.ID]; done {
					// A copy that holds two episodes is listed under both
					// steps. The first one set it aside; keep where it went.
					break
				}
				to := heldFrom(recorded, f.RelativePath)
				if _, err := os.Lstat(abs(f)); err == nil && to == "" {
					var herr error
					if to, herr = holdPath(lf.Path, f.RelativePath, time.Now()); herr == nil {
						imp.Result[i].HeldAsideMore = append(imp.Result[i].HeldAsideMore, to)
						if herr = save(); herr == nil {
							herr = moveFile(abs(f), to)
						}
					}
					if herr != nil {
						to = ""
						log.Printf("importer: moving the replaced copy aside: %v", herr)
						e := &domain.Event{Actor: by, Kind: "file_hold_failed", SlotID: &firstSlot, Summary: "Could not move the replaced copy aside: " + herr.Error(),
							Data: map[string]any{"file_id": f.ID, "path": f.RelativePath}, GroupKey: "download:" + strconv.FormatInt(d.ID, 10)}
						if im.Store.AddEvent(ctx, e) == nil {
							im.publish("event", e)
						}
					}
				}
				replacedTo[f.ID] = to
			}
		}
	}
	stuck = keepOldCopies(slotFiles(ctx, db, slots), imp.CreatedAt, stuck, slots, recorded, wholePlaced, abs)
	if crashAt != nil && len(replacedTo) > 0 {
		if err := crashAt("held_late"); err != nil {
			return imp, err
		}
	}

	matched := false
	for _, st := range plan {
		matched = matched || len(st.TargetSlotIDs) > 0
	}
	for _, ss := range slots {
		if !ss.live {
			continue
		}
		switch {
		case ss.step >= 0 && imp.Result[ss.step].Outcome == "placed":
			ss.outcome = "placed"
		case gone:
			// Another app imported the files and removed them: let the
			// download go, as Sonarr does, and keep the episode wanted.
			ss.outcome, ss.reason = "gone", FilesGoneReason
		case ss.lie != "":
			ss.outcome, ss.reason = "lied", ss.lie
		case ss.step >= 0:
			ss.outcome = "stuck"
			ss.reason = episodeNotPlacedWhy(root, plan[ss.step], imp.Result[ss.step])
		case matched:
			ss.outcome, ss.reason = "missing", "the download did not hold "+refLabel(ss.it)
			if why, ok := slotWaitsWhy(root, ss.it, plan, ss.sl); ok {
				ss.outcome, ss.reason = "stuck", why
			}
		default:
			ss.outcome, ss.reason = "stuck", waitForFiles(d, root, im.nothingMatchedIn(dr, d.SavePath, relName, d.FilesSeen, music, root, rootOK, plan, len(cands) == 0), time.Now())
			if unpackWhy != "" {
				ss.reason = unpackWhy
			}
			for _, r := range imp.Result {
				if strings.HasPrefix(r.Error, "not enough free space") {
					ss.reason = "nothing could be placed: not enough free space in the Library folder"
				}
			}
		}
		ss.reason = sameNoRoom(ss.sl.LastReason, ss.reason)
	}
	if gone {
		markGone(imp.Result)
	}
	kept := func(ss *showSlot) bool {
		return ti.KeepUpToDate && mediafiles.SlotKept(ss.sl, ss.it.KeepUpToDate, ver.KeepUpToDate)
	}
	placed, failed := 0, 0
	for _, r := range imp.Result {
		switch r.Outcome {
		case "placed":
			placed++
		case "failed":
			failed++
		}
	}
	var lookAgain, shared []int64
	newFiles := map[int64]int64{}
	now := time.Now().UTC()
	err = im.writeWithStuck(ctx, lf.Path, ti.ID, firstSlot, stuck, by, func(tx *sql.Tx) error {
		for i, fs := range olds {
			if imp.Result[i].Outcome != "placed" {
				continue
			}
			for _, f := range fs {
				// A copy that kept some of its episodes stays in place and holds just those.
				if !wholePlaced(f) {
					rest := notIn(f.SlotIDs, placedSlot)
					if _, err := tx.Exec("UPDATE files SET slot_ids = ?, updated_at = ?, updated_by = ? WHERE id = ?",
						jsonIDs(rest), database.FormatTime(now), actorText(by), f.ID); err != nil {
						return err
					}
					continue
				}
				rel := f.RelativePath
				oldRels[f.ID] = f.RelativePath
				if to := replacedTo[f.ID]; to != "" {
					if rp, err := filepath.Rel(lf.Path, to); err == nil {
						rel = filepath.ToSlash(rp)
					}
				} else {
					rel += "#replaced-" + strconv.FormatInt(f.ID, 10)
				}
				if _, err := tx.Exec("UPDATE files SET state = 'replaced', relative_path = ?, updated_at = ?, updated_by = ? WHERE id = ?",
					rel, database.FormatTime(now), actorText(by), f.ID); err != nil {
					return err
				}
			}
		}
		short, shortWhy := []int64(nil), ""
		for i, r := range imp.Result {
			if r.Outcome != "placed" {
				continue
			}
			step := plan[i]
			spares, err := t.sparesTx(ctx, tx, step, ver.ID, slots, moving[i], olds[i])
			if err != nil {
				return err
			}
			plan[i].TargetSlotIDs = slices.Concat(step.TargetSlotIDs, spares)
			rel, err := filepath.Rel(lf.Path, step.TargetPath)
			if err != nil {
				return err
			}
			var size int64
			if fi, err := os.Stat(step.TargetPath); err == nil {
				size = fi.Size()
			}
			p := releasename.Parse(filepath.Base(step.SourceFile), releasename.Hints{Show: !music})
			name := strings.TrimSuffix(filepath.Base(step.SourceFile), filepath.Ext(step.SourceFile))
			if music && relName != "" {
				name = relName
			} else if !music {
				name, p = t.episodeName(step.SourceFile, p)
				p = withInspectedResolution(p, inspected[step.SourceFile])
				if real := lower[i]; real > 0 {
					name, p.Resolution.Value = sizedName(name, real), real
				}
			}
			f := &mediafiles.File{SlotIDs: plan[i].TargetSlotIDs, VersionID: ver.ID, RelativePath: filepath.ToSlash(rel), Size: size, AddedAt: now,
				Quality:   mediafiles.Quality{Resolution: p.Resolution.Value, Source: p.Source.Value, Codec: p.Codec.Value, HDR: p.HDR.Value},
				Languages: p.Languages, MediaInfo: map[string]any{"step": mediafiles.StepFor(p), "torrent_name": t.ReleaseName, "protocol": t.Protocol}, ReleaseName: &name, Origin: "imported", PlacedBy: r.PlacedBy,
				FellBack: r.FellBack, Role: "main", State: "present"}
			maps.Copy(f.MediaInfo, inspected[step.SourceFile])
			keepGrabFlags(ctx, tx, d.ID, f.MediaInfo)
			if !music {
				f.Languages = InspectedLanguages(inspected[step.SourceFile])
				mediafiles.RecordReleaseQuality(f.MediaInfo, name, p)
			}
			if music {
				f.Quality = mediafiles.Quality{Source: strings.TrimPrefix(strings.ToLower(filepath.Ext(step.SourceFile)), ".")}
			}
			if f.Languages == nil {
				f.Languages = []string{}
			}
			if g := p.Group.Value; g != "" {
				f.Group = &g
			}
			if f.Protected, err = mediafiles.TakeNotesAtTx(ctx, tx, ver.ID, f.RelativePath); err != nil {
				return err
			}
			id, err := database.Insert(tx, "files", f, by)
			if err != nil {
				return err
			}
			for _, o := range olds[i] {
				if wholePlaced(o) { // one that stays, or is stuck, was not replaced
					newFiles[o.ID] = id
				}
			}
			ge, holdsAudio := mediafiles.ImportedFile(*f, name, ver, ti, pr.Body)
			if why := lessThanAsked(lower[i], holdsAudio); why != "" {
				short, shortWhy = append(short, f.SlotIDs...), why
			}
			if err := fillSlotsTx(tx, step.TargetSlotIDs, slots, id, ge, placedHow(r, olds[i]), kept, by); err != nil {
				return err
			}
			if err := shareTx(ctx, tx, spares, items, slots, id, ge, r, olds[i], kept); err != nil {
				return err
			}
			shared = append(shared, spares...)
		}
		var downFor []int64
		for _, id := range d.SlotIDs {
			ss := slots[id]
			if !ss.live || ss.outcome == "placed" {
				continue
			}
			hasFile := ss.sl.FileID != nil
			switch ss.outcome {
			case "lied", "missing":
				downFor = append(downFor, id)
				if _, err := tx.Exec("UPDATE slots SET active_download_id = NULL WHERE id = ?", id); err != nil {
					return err
				}
				switch {
				case ss.outcome == "lied" && !hasFile:
					ss.to = mediafiles.SlotRejected
					if d.ReleaseID == nil {
						ss.to = mediafiles.SlotWanted // added outside: nothing would take it out of Rejected
					}
				case ss.outcome == "lied":
					ss.to = mediafiles.SlotInLibrary
				case hasFile:
					ss.to = mediafiles.SlotBetterWanted
				default:
					ss.to = mediafiles.SlotWanted
				}
				if err := mediafiles.MoveSlotTx(tx, id, ss.to, ss.reason, by); err != nil {
					return err
				}
				if ss.to == mediafiles.SlotInLibrary && kept(ss) && !ss.sl.GoodEnough {
					ss.to = mediafiles.SlotBetterWanted
					if err := mediafiles.MoveSlotTx(tx, id, ss.to, ss.reason+"; the copy in place stays and a better one is sought", by); err != nil {
						return err
					}
				}
				if ss.to != mediafiles.SlotInLibrary {
					lookAgain = append(lookAgain, id)
				}
			case "gone":
				if err := mediafiles.ClearSlotDownloadTx(tx, id); err != nil {
					return err
				}
				ss.to = mediafiles.SlotWanted
				if hasFile {
					ss.to = mediafiles.SlotBetterWanted
				}
				if err := mediafiles.MoveSlotTx(tx, id, ss.to, ss.reason, by); err != nil {
					return err
				}
			default:
				ss.to = mediafiles.SlotNeedsADecision
				if err := mediafiles.MoveSlotTx(tx, id, ss.to, ss.reason, by); err != nil {
					return err
				}
			}
		}
		if len(downFor) > 0 && d.ReleaseID != nil {
			if err := turnDownForTx(tx, *d.ReleaseID, downFor, downReason(slots, downFor, music), by); err != nil {
				return err
			}
		}
		if len(short) > 0 && d.ReleaseID != nil {
			if err := notAgainForTx(tx, *d.ReleaseID, short, shortWhy); err != nil {
				return err
			}
		}
		switch {
		case placed > 0 && failed == 0 && len(downFor) == 0 && !anyStuck(slots) && !refusedEarly(ctx, tx, d, slots) && len(unmatchedFiles(plan)) == 0:
			imp.State = "done"
		case placed > 0:
			imp.State = "partly_done"
		case len(downFor) > 0 && !anyStuck(slots):
			imp.State = "rejected"
		default:
			imp.State = "failed"
		}
		return database.Update(tx, "imports", imp, by)
	})
	if err != nil {
		return imp, err
	}
	titleID, dlID := ti.ID, d.ID
	group := "download:" + strconv.FormatInt(d.ID, 10)
	allIDs := slices.Concat(d.SlotIDs, shared)
	im.publishSlotOutcomes(ctx, d, allIDs, slots, imp.ID, titleID, by)
	summary, placedIDs := showImportSummary(imp.State, placed, unpackWhy, allIDs, slots)
	e := &domain.Event{Actor: by, Kind: "import_" + imp.State, TitleID: &titleID, SlotID: &firstSlot, DownloadID: &dlID, Summary: summary,
		Data: map[string]any{"import_id": imp.ID, "result": imp.Result, "from": imp.FromPath, "paths": planPaths(imp.Plan), "slot_ids": allIDs,
			"placed_slot_ids": placedIDs}, GroupKey: group}
	noteUnmatched(e, imp.Plan)
	if imp.State == "partly_done" {
		im.noteCleanupWait(ctx, d, slots, e)
	}
	im.markShowUpgrade(ctx, e.Data, newFiles, len(placedIDs)-len(shared))
	if im.Store.AddEvent(ctx, e) == nil {
		im.publish("event", e)
	}
	var replacedBatch []ReplacedFile
	for oldID, newID := range newFiles {
		var f mediafiles.File
		if database.Get(ctx, im.Store.Read(), "files", oldID, &f) != nil || f.State != "replaced" {
			continue
		}
		e := &domain.Event{Actor: by, Kind: "file_replaced", TitleID: &titleID, SlotID: &firstSlot, DownloadID: &dlID, GroupKey: group,
			Summary: "Replaced " + fileName(f) + " with a better copy", Data: map[string]any{"old_file_id": oldID, "new_file_id": newID, "moved_to": replacedTo[oldID], "from": oldRels[oldID]}}
		im.upgradeFacts(ctx, e.Data, oldID, newID)
		rf := replacedFileBefore(lf.Path, replacedTo[oldID], oldRels[oldID], titleID, f.Size)
		dropReplaced(ctx, im.Store, oldID, e.Data, by)
		if im.Store.AddEvent(ctx, e) == nil {
			im.publish("event", e)
		}
		if !dryRun {
			replacedBatch = append(replacedBatch, rf)
		}
	}
	if !dryRun {
		im.notifyReplaced(ctx, replacedBatch)
	}
	im.publish("import", imp)
	if len(waiting) > 0 {
		if err := reopenPack(ctx, im.Store, d.ID); err != nil {
			log.Printf("importer: download %d back to downloading: %v", d.ID, err)
		}
	}
	if imp.State == "done" && !dryRun && im.OnImported != nil {
		im.OnImported(ctx, d.ID)
	}
	// Nothing of the download was placed and every slot refused it: it may
	// leave its Downloader (a placed file or a pack still arriving keeps it).
	// Only a refusal on quality counts: an episode the download did not seem
	// to hold may be there under an odd name, for an import by hand.
	if imp.State == "rejected" && !dryRun && len(waiting) == 0 && !anyMissing(d.SlotIDs, slots) && d.ReleaseID != nil && im.OnDownloadRejected != nil {
		im.OnDownloadRejected(ctx, d.ID)
	}
	if d.ReleaseID != nil && im.OnRejected != nil {
		for _, id := range lookAgain {
			im.OnRejected(ctx, id)
		}
	}
	if gone && im.OnFilesGone != nil {
		im.OnFilesGone(ctx, ti.ID)
	}
	return imp, nil
}
