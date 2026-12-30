package library

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
)

// applyRenameLocked requires the Store file lock. Keeping the proof, journal,
// disk move and File update under one lock excludes imports and removals.
// progress, when set, hears after each File how many of all are through.
func (s *Service) applyRenameLocked(ctx context.Context, plan []RenameStep, jobID int64, by domain.Actor, progress func(done, total int)) (int, error) {
	type row struct {
		id        int64
		st        RenameStep
		proof     preparedFileProof
		subProofs []preparedFileProof
		subs      []int64 // the step ids of its subtitles, in order
		prepErr   error   // this File failed before its journal rows were written
	}
	var rows []row
	// Prepare every durable recovery proof (size and time, never a read of
	// the file) before opening the sole write transaction, then check each
	// file is still the same while inserting the journal rows.
	for _, st := range plan {
		if st.Skip != "" || st.To == "" {
			continue
		}
		from := filepath.Join(st.root, filepath.FromSlash(st.From))
		proof, err := prepareFileProof(from)
		if err != nil {
			rows = append(rows, row{st: st, prepErr: err})
			continue
		}
		rw := row{st: st, proof: proof}
		for _, m := range st.Subtitles {
			if m.Skip != "" || m.To == "" {
				continue
			}
			proof, err := prepareFileProof(filepath.Join(st.root, filepath.FromSlash(m.From)))
			if err != nil {
				rw.prepErr = err
				break
			}
			rw.subProofs = append(rw.subProofs, proof)
		}
		rows = append(rows, rw)
	}
	type folderRow struct {
		id       int64
		from, to string
	}
	var folders []folderRow
	err := s.Store.Write(ctx, func(tx *sql.Tx) error {
		for i := range rows {
			rw := &rows[i]
			st := rw.st
			if rw.prepErr != nil {
				continue
			}
			from := filepath.Join(st.root, filepath.FromSlash(st.From))
			if !proofSourceUnchanged(from, rw.proof) {
				rw.prepErr = fmt.Errorf("%s changed before its rename was recorded", from)
				continue
			}
			proofIndex := 0
			for _, m := range st.Subtitles {
				if m.Skip != "" || m.To == "" {
					continue
				}
				subFrom := filepath.Join(st.root, filepath.FromSlash(m.From))
				if !proofSourceUnchanged(subFrom, rw.subProofs[proofIndex]) {
					rw.prepErr = fmt.Errorf("%s changed before its rename was recorded", subFrom)
					break
				}
				proofIndex++
			}
		}
		// A show whose folder moves moves whole or not at all: one File
		// that cannot be recorded keeps every episode and the folder put.
		held := map[int64]bool{}
		for _, rw := range rows {
			if rw.prepErr != nil && rw.st.FolderTo != "" {
				held[rw.st.VersionID] = true
			}
		}
		for i := range rows {
			rw := &rows[i]
			st := rw.st
			if rw.prepErr == nil && held[st.VersionID] && st.FolderTo != "" {
				rw.prepErr = errors.New("another episode of this show cannot move, so its folder and files stay")
			}
			if rw.prepErr != nil {
				continue
			}
			from := filepath.Join(st.root, filepath.FromSlash(st.From))
			res, err := tx.Exec(`INSERT INTO rename_steps (created_at, job_id, file_id, from_path, to_path, to_rel, state, error) VALUES (?, ?, ?, ?, ?, ?, 'pending', ?)`,
				database.FormatTime(s.now()), nullID(jobID), st.FileID, from,
				filepath.Join(st.root, filepath.FromSlash(st.To)), st.To, rw.proof.value)
			if err != nil {
				return err
			}
			rw.id, _ = res.LastInsertId()
			proofIndex := 0
			for _, m := range st.Subtitles {
				if m.Skip != "" || m.To == "" {
					continue
				}
				subFrom := filepath.Join(st.root, filepath.FromSlash(m.From))
				proof := rw.subProofs[proofIndex]
				proofIndex++
				res, err := tx.Exec(`INSERT INTO rename_steps (created_at, job_id, file_id, from_path, to_path, to_rel, state, part, error) VALUES (?, ?, ?, ?, ?, ?, 'pending', 'subtitle', ?)`,
					database.FormatTime(s.now()), nullID(jobID), st.FileID, subFrom,
					filepath.Join(st.root, filepath.FromSlash(m.To)), m.To, proof.value)
				if err != nil {
					return err
				}
				sid, _ := res.LastInsertId()
				rw.subs = append(rw.subs, sid)
			}
		}
		// Each moving show folder gets one step, written after its files so
		// it runs (and is finished after a crash) once they moved.
		seen := map[int64]bool{}
		for _, rw := range rows {
			st := rw.st
			if rw.prepErr != nil || st.FolderTo == "" || seen[st.VersionID] {
				continue
			}
			seen[st.VersionID] = true
			fr := folderRow{from: filepath.Join(st.root, filepath.FromSlash(st.FolderFrom)), to: filepath.Join(st.root, filepath.FromSlash(st.FolderTo))}
			id, err := mediafiles.InsertFolderStep(tx, database.FormatTime(s.now()), nullID(jobID), st.FileID, fr.from, fr.to, st.FolderTo, st.FolderFrom)
			if err != nil {
				return err
			}
			fr.id = id
			folders = append(folders, fr)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	idx := map[int64]int{}
	for i, st := range plan {
		if st.Skip == "" && st.To != "" {
			idx[st.FileID] = i
		}
	}
	done, failed := 0, 0
	var firstErr error
	emptied := map[[2]string]string{} // root and old path of each moved file -> its new path
	for i, r := range rows {
		if progress != nil && i > 0 {
			progress(i, len(rows))
		}
		if r.prepErr != nil {
			plan[idx[r.st.FileID]].Result = "failed: " + r.prepErr.Error()
			failed++
			if firstErr == nil {
				firstErr = r.prepErr
			}
			continue
		}
		err := s.finishRename(ctx, r.id, r.st.FileID, filepath.Join(r.st.root, filepath.FromSlash(r.st.From)),
			filepath.Join(r.st.root, filepath.FromSlash(r.st.To)), r.st.To, by)
		if err != nil {
			plan[idx[r.st.FileID]].Result = "failed: " + err.Error()
			failed++
			if firstErr == nil {
				firstErr = err
			}
			// Its subtitles stay with it under the old name.
			s.dropSubtitleSteps(ctx, r.id, r.subs)
			continue
		}
		plan[idx[r.st.FileID]].Result = "renamed"
		done++
		emptied[[2]string{r.st.root, r.st.From}] = r.st.To
		step := &plan[idx[r.st.FileID]]
		k := 0
		for i, m := range step.Subtitles {
			if m.Skip != "" || m.To == "" {
				continue
			}
			sid := r.subs[k]
			k++
			if m.pair && step.Subtitles[i-1].Result != "renamed" {
				// The .idx of this VobSub pair did not move: the .sub stays.
				s.failStep(ctx, sid, "its other half did not move")
				step.Subtitles[i].Result = "failed: its other half did not move"
				continue
			}
			err := s.finishSubtitleRename(ctx, sid, r.st.FileID, filepath.Join(r.st.root, filepath.FromSlash(m.From)),
				filepath.Join(r.st.root, filepath.FromSlash(m.To)), m.To)
			if err != nil && m.pair {
				// Put the .idx back so the pair stays whole under the old name.
				prev := step.Subtitles[i-1]
				if moveFile(filepath.Join(r.st.root, filepath.FromSlash(prev.To)), filepath.Join(r.st.root, filepath.FromSlash(prev.From))) == nil {
					s.failStep(ctx, r.subs[k-2], "its other half did not move")
					step.Subtitles[i-1].Result = "failed: its other half did not move"
				}
			}
			if err != nil {
				step.Subtitles[i].Result = "failed: " + err.Error()
				failed++
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			step.Subtitles[i].Result = "renamed"
		}
	}
	for _, fr := range folders {
		if err := s.finishFolderStep(ctx, fr.id, by); err != nil {
			failed++
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	if progress != nil && len(rows) > 0 {
		progress(len(rows), len(rows))
	}
	for k, to := range emptied {
		root, od := k[0], path.Dir(k[1])
		nd := filepath.Join(root, filepath.FromSlash(path.Dir(to)))
		removeEmptiedFolders(root, k[1])
		// A movie folder that moved as a whole (Group by genre, or a new
		// name from the pattern), now holding only HolyArrs' own ID files
		// (written again in the new folder). The same folder under another
		// case (a case-only rename) is the live one and stays.
		if od == "." || od == path.Dir(to) {
			continue
		}
		if d := filepath.Join(root, filepath.FromSlash(od)); importer.InsideReal(root, d) {
			s.emptyOldMovieFolder(ctx, d, nd, to, false)
		}
	}
	if failed > 0 {
		return done, fmt.Errorf("%d of %d renames failed; the first: %w", failed, len(rows), firstErr)
	}
	return done, nil
}

// removeEmptiedFolders removes the folders a renamed file left empty, from
// its old folder up to (not including) its title's folder. A folder that
// still holds anything, or is a link, stays.
func removeEmptiedFolders(root, rel string) {
	parts := strings.Split(path.Dir(rel), "/")
	for i := len(parts); i > 1; i-- {
		d := filepath.Join(root, filepath.FromSlash(strings.Join(parts[:i], "/")))
		if fi, err := os.Lstat(d); err != nil || !fi.IsDir() || !importer.InsideReal(root, d) {
			return
		}
		if os.Remove(d) != nil {
			return
		}
	}
}

// dropSubtitleSteps marks the subtitle steps of a video that did not move
// as failed, so they are never carried out on their own. A video step
// still pending (cut off midway) keeps its subtitles pending too: the next
// run moves the video, then them.
func (s *Service) dropSubtitleSteps(ctx context.Context, videoStep int64, ids []int64) {
	var state string
	if s.Store.Read().QueryRowContext(ctx, "SELECT state FROM rename_steps WHERE id = ?", videoStep).Scan(&state) != nil || state != "failed" {
		return
	}
	for _, id := range ids {
		_ = s.Store.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE rename_steps SET state = 'failed', error = 'the video did not move' WHERE id = ? AND state = 'pending'", id)
			return err
		})
	}
}

// failStep marks a rename step failed with why.
func (s *Service) failStep(ctx context.Context, id int64, why string) {
	_ = s.Store.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE rename_steps SET state = 'failed', error = ? WHERE id = ?", why, id)
		return err
	})
}

// finishSubtitleRename moves one subtitle file after its video and moves
// its subtitle rows with it. Like finishRename it checks the Library
// folder again just before the move and never replaces a file.
func (s *Service) finishSubtitleRename(ctx context.Context, stepID, fileID int64, from, to, toRel string) error {
	var root string
	var proof sql.NullString
	if err := s.Store.Read().QueryRowContext(ctx, "SELECT error FROM rename_steps WHERE id = ?", stepID).Scan(&proof); err != nil {
		return err
	}
	err := s.Store.Read().QueryRowContext(ctx, `SELECT lf.path FROM files f JOIN versions v ON v.id = f.version_id
		JOIN library_folders lf ON lf.id = v.library_folder_id WHERE f.id = ?`, fileID).Scan(&root)
	switch {
	case err != nil:
		err = fmt.Errorf("the file's Library folder cannot be read: %w", err)
	case !importer.InsideReal(root, filepath.Dir(from)) || !importer.InsideReal(root, filepath.Dir(to)):
		err = errors.New("a link leads the subtitle or its new name outside the Library folder")
	default:
		err = moveRecordedFile(from, to, proof.String)
	}
	if err != nil {
		if _, terr := os.Lstat(from + caseTempSuffix); terr == nil {
			return fmt.Errorf("renaming %s: %w", filepath.Base(from), err)
		}
		_ = s.Store.Write(ctx, func(tx *sql.Tx) error {
			_, err2 := tx.Exec("UPDATE rename_steps SET state = 'failed', error = ? WHERE id = ?", err.Error(), stepID)
			return err2
		})
		return fmt.Errorf("renaming %s: %w", filepath.Base(from), err)
	}
	fromRel := ""
	if r, err := filepath.Rel(root, from); err == nil {
		fromRel = filepath.ToSlash(r)
	}
	return s.Store.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec("UPDATE subtitles SET relative_path = ?, updated_at = ? WHERE file_id = ? AND relative_path = ?",
			toRel, database.FormatTime(s.now()), fileID, fromRel); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE rename_steps SET state = 'done', error = NULL WHERE id = ?", stepID)
		return err
	})
}

// finishRename moves one file and records its new name. moveFile never
// replaces a file and takes a finished earlier move as done.
func (s *Service) finishRename(ctx context.Context, stepID, fileID int64, from, to, toRel string, by domain.Actor) error {
	if renameCrash != nil {
		if err := renameCrash("before_move"); err != nil {
			return err
		}
	}
	// Checked again just before the move: a folder swapped for a link
	// since the plan must not lead the move out of the Library folder.
	var root string
	var proof sql.NullString
	if err := s.Store.Read().QueryRowContext(ctx, "SELECT error FROM rename_steps WHERE id = ?", stepID).Scan(&proof); err != nil {
		return err
	}
	err := s.Store.Read().QueryRowContext(ctx, `SELECT lf.path FROM files f JOIN versions v ON v.id = f.version_id
		JOIN library_folders lf ON lf.id = v.library_folder_id WHERE f.id = ?`, fileID).Scan(&root)
	switch {
	case err != nil:
		err = fmt.Errorf("the file's Library folder cannot be read: %w", err)
	case !importer.InsideReal(root, filepath.Dir(from)) || !importer.InsideReal(root, filepath.Dir(to)):
		err = errors.New("a link leads the file or its new name outside the Library folder")
	default:
		err = moveRecordedFile(from, to, proof.String)
	}
	if err != nil {
		if _, terr := os.Lstat(from + caseTempSuffix); terr == nil {
			// Cut off between the two renames of a case-only rename: the
			// step stays pending and the next run finishes it.
			return fmt.Errorf("renaming %s: %w", filepath.Base(from), err)
		}
		_ = s.Store.Write(ctx, func(tx *sql.Tx) error {
			_, err2 := tx.Exec("UPDATE rename_steps SET state = 'failed', error = ? WHERE id = ?", err.Error(), stepID)
			return err2
		})
		return fmt.Errorf("renaming %s: %w", filepath.Base(from), err)
	}
	if renameCrash != nil {
		if err := renameCrash("after_move"); err != nil {
			return err
		}
	}
	var f mediafiles.File
	left := "" // the movie or album folder this File took along to a new name
	err = s.Store.Write(ctx, func(tx *sql.Tx) error {
		if err := database.Get(ctx, tx, "files", fileID, &f); err != nil {
			return err
		}
		if strings.Contains(strings.ToLower(f.RelativePath+toRel), "{edition-") { // a tag in the new name is our own
			info := mediafiles.WithEdition(f.RelativePath, f.MediaInfo)
			if _, err := tx.Exec(`UPDATE files SET media_info = json_set(CASE WHEN ?1 != '' THEN json_set(media_info, '$.edition', ?1) ELSE media_info END,
				'$.edition_source', ?2) WHERE id = ?3`, info["edition"], info["edition_source"], fileID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec("UPDATE files SET relative_path = ?, updated_at = ?, updated_by = ? WHERE id = ?",
			toRel, database.FormatTime(s.now()), ActorText(by), fileID); err != nil {
			return err
		}
		// The movie's whole folder moved (Group by genre, or a new folder
		// name from the pattern): the Version's folder follows it.
		// A folder renamed and grouped in one go leaves a top folder for a
		// grouped one; a season folder made inside a show's is neither.
		if od, nd := path.Dir(f.RelativePath), path.Dir(toRel); od != nd && (path.Base(od) == path.Base(nd) || path.Dir(od) == path.Dir(nd) || path.Dir(od) == "." && !strings.HasPrefix(nd, od+"/")) {
			// A show's folder moves only by its own folder step.
			res, err := tx.Exec(`UPDATE versions SET folder_name = ? WHERE id = ? AND folder_name = ?
				AND title_id NOT IN (SELECT id FROM titles WHERE kind = 'show')`, nd, f.VersionID, od)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n > 0 {
				left = filepath.Join(root, filepath.FromSlash(od))
			}
		}
		_, err := tx.Exec("UPDATE rename_steps SET state = 'done', error = NULL WHERE id = ?", stepID)
		return err
	})
	if err != nil {
		return err
	}
	var titleID int64
	var kind string
	_ = s.Store.Read().QueryRowContext(ctx, "SELECT t.id, t.kind FROM versions v JOIN titles t ON t.id = v.title_id WHERE v.id = ?", f.VersionID).Scan(&titleID, &kind)
	if album := leftAlbum(f.RelativePath, toRel); left == "" && kind == "artist" && album != "" {
		left = filepath.Join(root, filepath.FromSlash(album))
	}
	data := map[string]any{"file_id": fileID, "from": f.RelativePath, "to": toRel, "slot_ids": f.SlotIDs}
	if left != "" {
		data["old_folder"] = left
	}
	s.Emit(ctx, &domain.Event{Actor: by, Kind: domain.EventRenamed, TitleID: &titleID,
		Summary: "Renamed " + path.Base(f.RelativePath) + " to " + path.Base(toRel),
		Data:    data, GroupKey: GroupKey(titleID)})
	return nil
}

// RecoverRenames finishes the steps a cut-off rename left pending. It runs
// before every rename and at start. It returns how many it finished.
func (s *Service) RecoverRenames(ctx context.Context, by domain.Actor) (int, error) {
	unlock := s.Store.LockFiles()
	defer unlock()
	return s.recoverRenamesLocked(ctx, by)
}

// recoverRenamesLocked requires the Store file lock.
func (s *Service) recoverRenamesLocked(ctx context.Context, by domain.Actor) (int, error) {
	rows, err := s.Store.Read().QueryContext(ctx, "SELECT id, file_id, from_path, to_path, to_rel, part FROM rename_steps WHERE state = 'pending' ORDER BY id")
	if err != nil {
		return 0, err
	}
	type pending struct {
		id, fileID          int64
		from, to, rel, part string
	}
	var ps []pending
	for rows.Next() {
		var p pending
		if err := rows.Scan(&p.id, &p.fileID, &p.from, &p.to, &p.rel, &p.part); err != nil {
			rows.Close()
			return 0, err
		}
		ps = append(ps, p)
	}
	rows.Close()
	n := 0
	var firstErr error
	for _, p := range ps {
		if p.part == "folder" {
			if err := s.finishFolderStep(ctx, p.id, by); err != nil && firstErr == nil {
				firstErr = err
			}
			continue
		}
		if p.part == "subtitle" {
			// A subtitle follows only a video that moved. Its video step is
			// the File's last video step written before it; its state is
			// read from the database (a crash may have marked it failed
			// without reaching the subtitle steps). Pending video steps come
			// first in id order, so they have already run by now.
			var videoStep int64
			var state string
			var pairID int64
			var pairFrom, pairTo string
			err := s.Store.Read().QueryRowContext(ctx, `SELECT id, state FROM rename_steps
				WHERE file_id = ? AND part = 'video' AND id < ? ORDER BY id DESC LIMIT 1`, p.fileID, p.id).Scan(&videoStep, &state)
			if err == nil && state == "done" && strings.EqualFold(filepath.Ext(p.from), ".sub") {
				// The .sub of a VobSub pair moves only after its .idx did.
				var idxState string
				if s.Store.Read().QueryRowContext(ctx, `SELECT id, from_path, to_path, state FROM rename_steps WHERE file_id = ? AND part = 'subtitle' AND id < ?
					AND lower(from_path) = lower(?) ORDER BY id DESC LIMIT 1`, p.fileID, p.id,
					strings.TrimSuffix(p.from, filepath.Ext(p.from))+".idx").Scan(&pairID, &pairFrom, &pairTo, &idxState) == nil {
					state = idxState
				}
			}
			if err != nil || state != "done" {
				if err == nil && state == "pending" {
					continue // cut off midway: the next run moves the video, then this
				}
				_ = s.Store.Write(ctx, func(tx *sql.Tx) error {
					_, err := tx.Exec("UPDATE rename_steps SET state = 'failed', error = 'the video did not move' WHERE id = ? AND state = 'pending'", p.id)
					return err
				})
				continue
			}
			if err := s.finishSubtitleRename(ctx, p.id, p.fileID, p.from, p.to, p.rel); err != nil {
				if pairID != 0 && state == "done" {
					// Recovery can be cut off after the .idx was marked done. If
					// its .sub cannot move, put the .idx back just as the immediate
					// rename path does, so the usable pair keeps one basename.
					if rerr := moveFile(pairTo, pairFrom); rerr == nil {
						s.failStep(ctx, pairID, "its other half did not move")
					} else {
						err = errors.Join(err, fmt.Errorf("putting the VobSub index back: %w", rerr))
					}
				}
				if firstErr == nil {
					firstErr = err
				}
			}
			continue
		}
		if err := s.finishRename(ctx, p.id, p.fileID, p.from, p.to, p.rel, by); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		n++
	}
	s.catchUpMovieFolders(ctx)
	s.catchUpShowFolders(ctx)
	return n, firstErr
}

// Rename queues a rename Job for the given Titles (all when empty),
// limited to fileIDs when given.
func (s *Service) Rename(ctx context.Context, titleIDs, fileIDs []int64, planHash string, by domain.Actor) (int64, error) {
	return s.RenameWith(ctx, titleIDs, fileIDs, planHash, false, by)
}

// RenameWith is Rename that, with showFolders, also renames show folders.
func (s *Service) RenameWith(ctx context.Context, titleIDs, fileIDs []int64, planHash string, showFolders bool, by domain.Actor) (int64, error) {
	ts := make([]any, 0, len(titleIDs))
	for _, id := range titleIDs {
		ts = append(ts, id)
	}
	fs := make([]any, 0, len(fileIDs))
	for _, id := range fileIDs {
		fs = append(fs, id)
	}
	params := map[string]any{"title_ids": ts, "file_ids": fs, "plan_hash": planHash}
	if showFolders {
		params["show_folders"] = true
	}
	id, _, err := s.Queue.Enqueue(ctx, KindRename, nil, params, renameKey(titleIDs), by)
	return id, err
}

// renameKey is the Job's dedupe key: the whole Library, one Title, or one
// set of Titles. A set never shares a key with another set or the whole
// Library, so a rename is never folded into a Job for other files.
func renameKey(titleIDs []int64) string {
	ids := slices.Clone(titleIDs)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	switch len(ids) {
	case 0:
		return "rename_files"
	case 1:
		return "rename_files:" + strconv.FormatInt(ids[0], 10)
	}
	h := sha256.New()
	for _, id := range ids {
		fmt.Fprintf(h, "%d,", id)
	}
	return "rename_files:set:" + hex.EncodeToString(h.Sum(nil))[:16]
}

func idsParam(v any) []int64 {
	raw, _ := v.([]any)
	out := []int64{}
	for _, x := range raw {
		if f, ok := x.(float64); ok {
			out = append(out, int64(f))
		}
	}
	return out
}

// handleRename finishes any cut-off rename, then plans again with the same
// code the preview used and carries the plan out.
func (s *Service) handleRename(ctx context.Context, r *jobs.Run) error {
	by := JobActor(r)
	unlock := s.Store.LockFiles()
	defer unlock()
	// A recovery that fails marks its steps failed; it never blocks this run.
	_, recoverErr := s.recoverRenamesLocked(ctx, by)
	showFolders, _ := r.Job.Params["show_folders"].(bool)
	plan, hash, err := PlanRenameHashedWith(ctx, s.Store.Read(), idsParam(r.Job.Params["title_ids"]), showFolders)
	if err != nil {
		return err
	}
	if want, _ := r.Job.Params["plan_hash"].(string); want != hash {
		return jobError{code: "plan_changed", msg: "The plan changed since the preview: preview again.", final: true}
	}
	if only := idsParam(r.Job.Params["file_ids"]); len(only) > 0 {
		keep := map[int64]bool{}
		for _, id := range only {
			keep[id] = true
		}
		var sub []RenameStep
		split := map[int64]bool{} // a show folder moves with all its episodes or not at all
		for _, st := range plan {
			if keep[st.FileID] {
				sub = append(sub, st)
			} else if st.FolderTo != "" {
				split[st.VersionID] = true
			}
		}
		for i := range sub {
			if split[sub[i].VersionID] {
				sub[i].Skip, sub[i].To = "its show folder moves only with every episode", ""
			}
		}
		plan = sub
		keepSharedSound(plan, &planRows{}) // a copy that was not picked may need it
	}
	n, err := s.applyRenameLocked(ctx, plan, r.Job.ID, by, func(done, total int) {
		_ = r.Progress(ctx, float64(done)/float64(total), "")
	})
	res := map[string]any{"renamed": n, "steps": plan}
	if recoverErr != nil {
		res["recovery_error"] = recoverErr.Error()
	}
	r.SetResult(res)
	return err
}

func nullID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

// isPlainDir says d is a folder itself, not a link to one.
func isPlainDir(d string) bool {
	fi, err := os.Lstat(d)
	return err == nil && fi.IsDir()
}

// emptyOldMovieFolder moves what is left in a movie's old folder (d) to
// its new one (nd) once its video moved there, then removes d when empty.
// It acts only when the Version's folder is now nd (the movie folder moved
// as a whole) and d is a real folder other than nd. With onlyLeftovers
// (the catch-up after a cut-off run) it also needs d to hold nothing that
// keeps a folder (another video, a link), so a folder used again since is
// left alone.
func (s *Service) emptyOldMovieFolder(ctx context.Context, d, nd, toRel string, onlyLeftovers bool) {
	var lfID int64
	var root string
	if s.Store.Read().QueryRowContext(ctx, `SELECT v.library_folder_id, lf.path FROM files f JOIN versions v ON v.id = f.version_id
		JOIN library_folders lf ON lf.id = v.library_folder_id
		WHERE lower(f.relative_path) = lower(?) AND f.relative_path = ? AND v.folder_name = ? AND lf.kind = 'movie' LIMIT 1`,
		toRel, toRel, path.Dir(toRel)).Scan(&lfID, &root) != nil {
		return
	}
	if !importer.InsideReal(root, d) || !isPlainDir(d) || !isPlainDir(nd) {
		return
	}
	if a, err := os.Stat(d); err == nil {
		if b, err := os.Stat(nd); err == nil && os.SameFile(a, b) {
			return
		}
	}
	if onlyLeftovers {
		ents, err := os.ReadDir(d)
		if err != nil {
			return
		}
		for _, e := range ents {
			if ok, _ := movesWithMovie(d, e); !ok {
				return
			}
		}
	}
	// Files the library still lists in the old folder (a subtitle whose own
	// rename failed) stay where their rows say they are.
	rel, err := filepath.Rel(root, d)
	if err != nil {
		return
	}
	rel = filepath.ToSlash(rel)
	// A file a scan only noted (found, tied to nothing: an extra video in
	// an Extras folder) is no reason to stay: it moves with the folder and
	// its row follows.
	tracked := map[string]bool{}
	notes := map[int64]string{}
	esc := strings.NewReplacer(`!`, `!!`, "%", `!%`, "_", `!_`).Replace(rel)
	rows, err := s.Store.Read().QueryContext(ctx, `SELECT f.id, f.relative_path, f.origin = 'found' AND f.slot_ids = '[]' FROM files f JOIN versions v ON v.id = f.version_id
		WHERE v.library_folder_id = ? AND lower(f.relative_path) LIKE lower(?) ESCAPE '!'`, lfID, esc+"/%")
	if err != nil {
		return
	}
	for rows.Next() {
		var id int64
		var p string
		var note bool
		if rows.Scan(&id, &p, &note) == nil {
			if note {
				notes[id] = p
			} else if top, _, _ := strings.Cut(strings.TrimPrefix(p, rel+"/"), "/"); top != "" {
				tracked[strings.ToLower(top)] = true
			}
		}
	}
	rows.Close()
	moveSidecars(d, nd, tracked)
	if nrel, err := filepath.Rel(root, nd); err == nil && len(notes) > 0 {
		nrel = filepath.ToSlash(nrel)
		_ = s.Store.Write(ctx, func(tx *sql.Tx) error {
			for id, p := range notes {
				np := nrel + p[len(rel):]
				if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(np))); err != nil {
					continue // it stayed (its name was taken in the new folder)
				}
				if _, err := tx.Exec("UPDATE files SET relative_path = ? WHERE id = ?", np, id); err != nil {
					return err
				}
			}
			return nil
		})
	}
	removeIDFiles(d)
	_ = os.Remove(d) // only when empty
}

// catchUpMovieFolders finishes the folder moves a cut-off rename left half
// done: the video moved to its new movie folder (its step is done), but
// the app stopped before the rest of the old folder followed (#1502). Only
// the last 2000 steps of the last week are looked at (a key range, so it
// stays quick on a big library), and only old folders still there.
func (s *Service) catchUpMovieFolders(ctx context.Context) {
	rows, err := s.Store.Read().QueryContext(ctx, `SELECT from_path, to_path, to_rel FROM rename_steps
		WHERE id > (SELECT COALESCE(MAX(id), 0) - 2000 FROM rename_steps) AND state = 'done' AND part = 'video' AND created_at >= ?`,
		database.FormatTime(s.now().Add(-7*24*time.Hour)))
	if err != nil {
		return
	}
	type step struct{ from, to, rel string }
	var ss []step
	for rows.Next() {
		var st step
		if rows.Scan(&st.from, &st.to, &st.rel) == nil {
			ss = append(ss, st)
		}
	}
	rows.Close()
	for _, st := range ss {
		d, nd := filepath.Dir(st.from), filepath.Dir(st.to)
		if d == nd || filepath.Dir(filepath.ToSlash(st.rel)) == "." || !isPlainDir(d) {
			continue
		}
		s.emptyOldMovieFolder(ctx, d, nd, st.rel, true)
	}
}

// moveSidecars carries the rest of a movie folder (.nfo, artwork, an
// Extras folder, notes; see movesWithMovie) from its old folder to the new
// one after the video moved (#1502). Another video, a link, HolyArrs' own
// ID files and anything whose name is already taken in the new folder
// stay, so the old folder is then kept.
func moveSidecars(from, to string, keep map[string]bool) {
	ents, err := os.ReadDir(from)
	if err != nil {
		return
	}
	for _, e := range ents {
		if ok, _ := movesWithMovie(from, e); !ok || keep[strings.ToLower(e.Name())] || isOwnIDFile(filepath.Join(from, e.Name())) {
			continue
		}
		dst := filepath.Join(to, e.Name())
		if _, err := os.Lstat(dst); err == nil {
			continue
		}
		if err := os.Rename(filepath.Join(from, e.Name()), dst); err != nil {
			log.Printf("rename: %s stays in %s: %v", e.Name(), from, err)
		}
	}
}
