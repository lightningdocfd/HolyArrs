package library

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// withRescanLocks runs fn while holding the adopt and file locks, releasing
// both via defer so panics and context cancellations never leak a lock.
func (s *Service) withRescanLocks(ctx context.Context, fn func() error) error {
	open, err := s.lockAdopt(ctx)
	if err != nil {
		return err
	}
	defer open()
	unlock, err := s.Store.LockFilesCtx(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	return fn()
}

// folderAway is unreachable, plus the rule imports use: a folder with nothing
// but HolyArrs's own folders left in it, while the Library knows files there,
// is a share that is not mounted.
func folderAway(ctx context.Context, db database.Querier, lf mediafiles.LibraryFolder, known int) (string, error) {
	if why := unreachable(lf.Path, known); why != "" || known == 0 {
		return why, nil
	}
	err := importer.FolderThere(ctx, db, lf)
	var away *importer.NotThereError
	if errors.As(err, &away) {
		return away.Reason, nil
	}
	return "", err
}

// offDisk says a recorded file is certainly not on disk.
func offDisk(root, rel string) bool {
	_, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
	return errors.Is(err, os.ErrNotExist)
}

// droppedSince says a file this rescan saw on disk is gone now: the share
// dropped while the rescan was looking, so what it found gone proves nothing.
func droppedSince(root, seen string) bool { return seen != "" && offDisk(root, seen) }

// lockFree marks a point where a rescan holds no lock; tests change things there.
func (s *Service) lockFree(stage string) {
	if s.rescanPaused != nil {
		s.rescanPaused(stage)
	}
}

// rescanBatch is how many files one lock window of a rescan writes.
const rescanBatch = 100

// unchangedFile reads f again and says whether it is as the rescan saw it:
// same state, path and facts, its Version still in Library folder lfID and
// its title not removed.
func (s *Service) unchangedFile(ctx context.Context, f mediafiles.File, lfID int64) (mediafiles.File, bool, error) {
	var cur mediafiles.File
	if err := database.Get(ctx, s.Store.Read(), "files", f.ID, &cur); err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return cur, false, nil
		}
		return cur, false, err
	}
	if cur.State != f.State || cur.RelativePath != f.RelativePath || !reflect.DeepEqual(cur.MediaInfo, f.MediaInfo) {
		return cur, false, nil
	}
	_, ok, err := s.stillIn(ctx, cur.VersionID, lfID)
	return cur, ok, err
}

// stillIn returns the Version when it is still in Library folder lfID and its
// title was not removed; both can happen while the locks are free.
func (s *Service) stillIn(ctx context.Context, versionID, lfID int64) (mediafiles.Version, bool, error) {
	var v mediafiles.Version
	var t mediafiles.Title
	err := database.Get(ctx, s.Store.Read(), "versions", versionID, &v)
	if err == nil {
		err = database.Get(ctx, s.Store.Read(), "titles", v.TitleID, &t)
	}
	if errors.Is(err, database.ErrNotFound) {
		return v, false, nil
	}
	return v, err == nil && v.LibraryFolderID == lfID && t.State != "removed", err
}

// rescanFolderChunked rescans one Library folder without holding the file lock
// across slow disk stat and directory walks. Every state mutation and newly
// found file is re-verified against the database and disk after re-acquiring
// the locks so concurrent adds, imports, renames, and removals stay safe.
func (s *Service) rescanFolderChunked(ctx context.Context, id int64, res *RescanResult, backfillLeft *int, by domain.Actor) error {
	var lf mediafiles.LibraryFolder
	var files []mediafiles.File
	var exists bool
	if err := s.withRescanLocks(ctx, func() error {
		db := s.Store.Read()
		if err := database.Get(ctx, db, "library_folders", id, &lf); err != nil {
			if errors.Is(err, database.ErrNotFound) {
				return nil
			}
			return err
		}
		if err := s.adoptFilledNotes(ctx, lf.ID, 0, by); err != nil {
			return err
		}
		var err error
		files, err = mediafiles.FolderRescanFiles(ctx, db, lf.ID)
		if err != nil {
			return err
		}
		exists = true
		return nil
	}); err != nil {
		return err
	}
	if !exists {
		return nil
	}
	res.Folders++

	// Phase 2: unlocked disk reachability, stat, and header inspection.
	why, err := folderAway(ctx, s.Store.Read(), lf, len(files))
	if err != nil {
		return err
	}
	if why != "" {
		res.Unreachable++
		s.Emit(ctx, &domain.Event{Actor: by, Kind: domain.EventFolderUnreachable,
			Summary: "Library folder " + lf.Label + " cannot be reached (" + why + "); no file was marked missing",
			Data:    map[string]any{"library_folder_id": lf.ID, "path": lf.Path, "reason": why}})
		return nil
	}

	if err := s.followCaseRenames(ctx, lf, files, func(fn func() error) error { return s.withRescanLocks(ctx, fn) }, by); err != nil {
		return err
	}

	type fileChange struct {
		f  mediafiles.File
		to string
	}
	type fileInspect struct {
		f        mediafiles.File
		info     map[string]any
		replaced bool
	}

	originals, err := mediafiles.OriginalLanguages(ctx, s.Store.Read(), lf.ID)
	if err != nil {
		return err
	}
	knownPaths := make(map[string]bool, len(files))
	hasUnlinkedFound := map[int64]bool{}
	var changes []fileChange
	var inspected []fileInspect
	present, seen := 0, ""

	for _, f := range files {
		s.lockFree("looking")
		if err := ctx.Err(); err != nil {
			return err
		}
		knownPaths[strings.ToLower(f.RelativePath)] = true
		fi, statErr := os.Stat(filepath.Join(lf.Path, filepath.FromSlash(f.RelativePath)))
		if (f.State == "present" || statErr == nil) && f.Origin == "found" && len(f.SlotIDs) == 0 && !f.Protected {
			hasUnlinkedFound[f.VersionID] = true
		}
		if lf.Kind != "music" && f.Role == "main" && statErr == nil {
			backfill := *backfillLeft > 0 && importer.NeedsFacts(f.MediaInfo)
			// An unchanged file with nothing to put right needs no second look.
			// The rest go through InspectLibraryVideo, which leaves alone what
			// is not a Library file (a link while links are not followed).
			_, tagged := withTagEdition(f.RelativePath, f.MediaInfo)
			if backfill || tagged || noSoundOfItsOwn(f.MediaInfo) || !videoFactsUnchanged(f.MediaInfo, fi) || namesOtherResolution(f, f.MediaInfo) {
				info, changed := InspectLibraryVideo(lf.Path, f.RelativePath, f.MediaInfo, backfill, originals[f.VersionID])
				replaced := changed && fileReplacedInPlace(f, info) || info != nil && namesOtherResolution(f, info)
				if changed || replaced {
					seen := f
					seen.State = "present" // a missing file found again is marked present first
					inspected = append(inspected, fileInspect{f: seen, info: info, replaced: replaced})
					if backfill {
						(*backfillLeft)--
					}
				}
			}
		}
		if lf.Kind == "music" && statErr == nil {
			if info := changedMusicFacts(lf.Path, f, fi); info != nil {
				seen := f
				seen.State = "present" // a missing file found again is marked present first
				inspected = append(inspected, fileInspect{f: seen, info: info})
			}
		}
		if f.State == "present" {
			present++
		}
		switch {
		case f.State == "present" && statErr == nil:
			seen = f.RelativePath
		case f.State == "present" && errors.Is(statErr, os.ErrNotExist):
			changes = append(changes, fileChange{f, "missing"})
		case f.State == "missing" && statErr == nil:
			changes = append(changes, fileChange{f, "present"})
		}
	}

	s.lockFree("looked")
	// The mass-gone guard is decided here, without the lock, from what was
	// just seen: re-checking can only lower the count, so a folder judged
	// safe stays safe, and a dropped share is never stat'ed under the lock.
	var goneFiles []mediafiles.File
	for _, c := range changes {
		if c.to == "missing" {
			goneFiles = append(goneFiles, c.f)
		}
	}
	gone := len(goneFiles)
	if gone >= 2 {
		gone -= replacedInPlace(lf, goneFiles, knownPaths)
	}
	if mostlyGone(gone, present) || len(goneFiles) > 0 && droppedSince(lf.Path, seen) {
		res.Unreachable++
		s.Emit(ctx, &domain.Event{Actor: by, Kind: domain.EventFolderUnreachable,
			Summary: fmt.Sprintf("Library folder %s: %d of %d files are gone at once; is a drive or share not mounted? No file was marked missing", lf.Label, gone, present),
			Data:    map[string]any{"library_folder_id": lf.ID, "path": lf.Path, "reason": "most files gone at once", "gone": gone, "known": present}})
		changes = slices.DeleteFunc(changes, func(c fileChange) bool { return c.to == "missing" })
	}

	s.lockFree("changes")
	// Writes go in short lock windows of rescanBatch files; each file is
	// read again there and skipped when anything about it moved meanwhile.
	for len(changes) > 0 || len(inspected) > 0 {
		nc, ni := min(len(changes), rescanBatch), min(len(inspected), max(rescanBatch-min(len(changes), rescanBatch), 0))
		batchC, batchI := changes[:nc], inspected[:ni]
		changes, inspected = changes[nc:], inspected[ni:]
		folderGone := false
		if err := s.withRescanLocks(ctx, func() error {
			var curLF mediafiles.LibraryFolder
			if err := database.Get(ctx, s.Store.Read(), "library_folders", lf.ID, &curLF); err != nil || curLF.Path != lf.Path {
				folderGone = err == nil || errors.Is(err, database.ErrNotFound)
				if folderGone {
					return nil
				}
				return err
			}
			for _, c := range batchC {
				cur, ok, err := s.unchangedFile(ctx, c.f, lf.ID)
				if err != nil {
					return err
				}
				_, statErr := os.Stat(filepath.Join(lf.Path, filepath.FromSlash(cur.RelativePath)))
				if !ok || c.to == "missing" && !errors.Is(statErr, os.ErrNotExist) || c.to == "present" && statErr != nil {
					continue
				}
				if c.to == "missing" {
					res.Missing++
				} else {
					res.Back++
				}
				if err := s.setFileState(ctx, cur, c.to, by); err != nil {
					return err
				}
				if c.to == "missing" {
					if err := s.unkeepDeleted(ctx, lf, cur, by); err != nil {
						return err
					}
					if err := s.lookAgainDeleted(ctx, lf, cur, by); err != nil {
						return err
					}
				}
			}
			for _, ins := range batchI {
				cur, ok, err := s.unchangedFile(ctx, ins.f, lf.ID)
				if err != nil || !ok || cur.State != "present" {
					if err != nil {
						return err
					}
					continue
				}
				update := s.updateFileInspection
				if ins.replaced {
					update = s.updateReplacedFile
				}
				if lf.Kind == "music" {
					update = s.updateMusicFile
				}
				if err := update(ctx, cur.ID, ins.info, by); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
		if folderGone {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}

	// Phase 4: discover unknown files per version without holding the file lock
	// across the whole folder.
	n, err := s.recordFoundChunked(ctx, lf, knownPaths, hasUnlinkedFound, by)
	if err != nil {
		return err
	}
	res.Found += n
	return nil
}

// recordFoundChunked discovers unknown files in lf while releasing the file
// lock between versions (and performing movie directory walks unlocked).
func (s *Service) recordFoundChunked(ctx context.Context, lf mediafiles.LibraryFolder, known map[string]bool, hasUnlinkedFound map[int64]bool, by domain.Actor) (int, error) {
	vs, err := mediafiles.FolderRescanVersions(ctx, s.Store.Read(), lf.ID)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, v := range vs {
		if err := ctx.Err(); err != nil {
			return n, err
		}
		if v.FolderName == "" || !filepath.IsLocal(v.FolderName) || v.SharedFolder && !mediafiles.CutsFolderScanner(ctx, s.Store.Read(), v) {
			continue
		}
		if lf.Kind == "music" || lf.Kind == "show" {
			err := s.withRescanLocks(ctx, func() error {
				var curLF mediafiles.LibraryFolder
				if err := database.Get(ctx, s.Store.Read(), "library_folders", lf.ID, &curLF); err != nil {
					if errors.Is(err, database.ErrNotFound) {
						return nil
					}
					return err
				}
				curV, ok, err := s.stillIn(ctx, v.ID, lf.ID)
				if err != nil || !ok || curLF.Path != lf.Path {
					return err
				}
				if lf.Kind == "music" {
					m, err := s.recordFoundTracks(ctx, curLF, curV, known, by)
					n += m
					if err != nil {
						return err
					}
					_, err = s.reconcileFoundTracks(ctx, curLF, curV, by)
					return err
				}
				m, err := s.showParts().RecordFound(ctx, curLF, curV, known, by)
				n += m
				return err
			})
			if err != nil {
				return n, err
			}
			continue
		}

		// Movie version: walk the folder unlocked and only acquire the locks
		// when unknown videos or unlinked found files need DB work.
		vids := withLookOnlyImages(lf, v, movieFolderVideos(lf.Path, v.FolderName, s.namesOf(ctx, v.TitleID)...))
		var unknown []AdoptVideo
		for _, vid := range vids {
			if !known[strings.ToLower(vid.Path)] {
				unknown = append(unknown, vid)
			}
		}
		if len(unknown) == 0 && !hasUnlinkedFound[v.ID] {
			continue
		}
		s.lockFree("found")
		if err := s.withRescanLocks(ctx, func() error {
			db := s.Store.Read()
			var curLF mediafiles.LibraryFolder
			if err := database.Get(ctx, db, "library_folders", lf.ID, &curLF); err != nil {
				if errors.Is(err, database.ErrNotFound) {
					return nil
				}
				return err
			}
			curV, ok, err := s.stillIn(ctx, v.ID, lf.ID)
			if err != nil || !ok || curLF.Path != lf.Path || curV.FolderName != v.FolderName {
				return err
			}
			// Re-check this version's current known paths under lock so a file
			// imported while unlocked is never recorded as found.
			curFiles, err := mediafiles.VersionRescanFiles(ctx, db, curV.ID)
			if err != nil {
				return err
			}
			verKnown := make(map[string]bool, len(curFiles))
			for _, cf := range curFiles {
				verKnown[strings.ToLower(cf.RelativePath)] = true
			}
			for _, vid := range unknown {
				low := strings.ToLower(vid.Path)
				if known[low] || verKnown[low] {
					continue
				}
				if mediafiles.TitleHasFile(ctx, db, vid.Path, curV.ID, curV.TitleID, curV.SharedFolder) {
					continue
				}
				if _, fi := libraryFile(curLF.Path, vid.Path); fi == nil {
					continue
				}
				release := strings.TrimSuffix(path.Base(vid.Path), path.Ext(vid.Path))
				info, _ := InspectLibraryVideo(curLF.Path, vid.Path, nil, false, mediafiles.OriginalLanguageOf(ctx, db, curV.ID))
				if info == nil {
					info = map[string]any{}
				}
				f := &mediafiles.File{SlotIDs: []int64{}, VersionID: curV.ID, RelativePath: vid.Path, Size: vid.Size, AddedAt: s.now(),
					Quality: mediafiles.OwnedQuality(release, info), Languages: []string{},
					MediaInfo: info, ReleaseName: &release, Origin: "found", PlacedBy: "none", Role: "main", State: "present"}
				f.Languages = InspectedLanguages(info)
				if err := s.Store.Write(ctx, func(tx *sql.Tx) error { _, err := database.Insert(tx, "files", f, by); return err }); err != nil {
					return err
				}
				n++
				known[low] = true
				verKnown[low] = true
			}
			return s.linkFoundMovie(ctx, curLF, curV, by)
		}); err != nil {
			return n, err
		}
	}
	return n, nil
}

// movieFolderVideos lists videos in a movie folder, only running the second
// feature-only walk when the first walk hit maxScanVideos (many extras).
func movieFolderVideos(root, folder string, names ...string) []AdoptVideo {
	vids := ListVideosN(root, folder, maxScanVideos, names...)
	if len(vids) >= maxScanVideos {
		for _, feature := range listVideosWhere(root, folder, maxScanVideos, func(rel string) bool { return !movieExtraIn(folder, rel) }, names...) {
			if !slices.ContainsFunc(vids, func(x AdoptVideo) bool { return x.Path == feature.Path }) {
				vids = append(vids, feature)
			}
		}
	}
	return vids
}
