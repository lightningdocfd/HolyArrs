package library

import (
	"context"
	"database/sql"
	"log"
	"os"
	"path/filepath"
	"sync"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// repointRun cancels the recheck still running when a newer save starts
// one, so quick saves in a row never stack disk work (#1880).
var repointRun struct {
	sync.Mutex
	cancel context.CancelFunc
}

// readDir lists a folder; tests count the calls.
var readDir = os.ReadDir

// repointBatch is how many folder changes one short write saves.
const repointBatch = 200

// SaveNamingAndRepoint saves the naming settings, then rechecks missing
// folders in the background, so the save stays quick on a big Library
// (#1880). then runs in the save's transaction, like PutNamingSettings.
func SaveNamingAndRepoint(ctx context.Context, st *database.Store, ns mediafiles.NamingSettings, by database.Actor, then ...func(tx *sql.Tx) error) error {
	var gen int64
	then = append(then, func(*sql.Tx) error { gen = mediafiles.NamingGen(); return nil })
	if err := mediafiles.PutNamingSettings(ctx, st, ns, by, then...); err != nil {
		return err
	}
	rctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	repointRun.Lock()
	if repointRun.cancel != nil {
		repointRun.cancel()
	}
	repointRun.cancel = cancel
	repointRun.Unlock()
	go func() {
		defer cancel()
		if err := RepointMissingFolders(rctx, st, ns, gen); err != nil && rctx.Err() == nil {
			log.Printf("library: recheck folders after naming save: %v", err)
		}
	}()
	return nil
}

type repointMove struct {
	id       int64
	lfID     int64
	from, to string
}

// RepointMissingFolders makes a movie's or show's stored folder follow
// the saved naming settings when that folder is not on disk and holds no
// File yet: the name is built again from the settings, and a folder
// already there under that or a close name is used. Folders that exist
// keep their names, so nothing is moved. The disk is read outside the
// writer, each folder listed once, and the changes are saved in short
// writes; it stops when a naming save newer than gen is in (0: no check).
func RepointMissingFolders(ctx context.Context, st *database.Store, ns mediafiles.NamingSettings, gen int64) error {
	moves, err := planRepoint(ctx, st.Read(), ns)
	if err != nil {
		return err
	}
	for len(moves) > 0 {
		n := min(repointBatch, len(moves))
		batch := moves[:n]
		moves = moves[n:]
		stale := false
		err := st.Write(ctx, func(tx *sql.Tx) error {
			if gen != 0 && mediafiles.NamingGen() != gen {
				stale = true
				return nil
			}
			for _, m := range batch {
				// Only while nothing changed since the plan: same folder, no
				// File yet, and no other Version took the new name.
				if _, err := tx.ExecContext(ctx, `UPDATE versions SET folder_name = ? WHERE id = ? AND folder_name = ?
					AND NOT EXISTS (SELECT 1 FROM files WHERE files.version_id = versions.id)
					AND NOT EXISTS (SELECT 1 FROM versions o WHERE o.library_folder_id = ? AND o.id != ? AND lower(o.folder_name) = lower(?))`,
					m.to, m.id, m.from, m.lfID, m.id, m.to); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil || stale {
			return err
		}
	}
	return nil
}

// planRepoint works out the folder changes from the database and the
// disk, without holding the writer.
func planRepoint(ctx context.Context, db *sql.DB, ns mediafiles.NamingSettings) ([]repointMove, error) {
	vs, err := mediafiles.FolderlessVersions(ctx, db)
	if err != nil {
		return nil, err
	}
	lfs := map[int64]*mediafiles.LibraryFolder{}
	lfOK := map[int64]bool{}
	folds := map[string]bool{}
	takenBy := map[int64]map[string]bool{}
	lists := map[string]dirList{}
	listOnce := func(dir string) ([]os.DirEntry, error) {
		l, ok := lists[dir]
		if !ok {
			l.ents, l.err = readDir(dir)
			lists[dir] = l
		}
		return l.ents, l.err
	}
	var moves []repointMove
	for _, v := range vs {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		lf, ok := lfs[v.LibraryFolderID]
		if !ok {
			lf = &mediafiles.LibraryFolder{}
			if err := mediafiles.LoadLibraryFolder(ctx, db, v.LibraryFolderID, lf); err != nil {
				return nil, err
			}
			st, err := os.Stat(lf.Path)
			lfs[lf.ID], lfOK[lf.ID] = lf, err == nil && st.IsDir()
		}
		if !lfOK[lf.ID] {
			continue // a folder that is not there (a dropped mount) says nothing
		}
		if _, err := os.Stat(filepath.Join(lf.Path, filepath.FromSlash(v.FolderName))); err == nil || !os.IsNotExist(err) {
			continue // there, or not checkable: leave it
		}
		var t mediafiles.Title
		if err := mediafiles.LoadTitle(ctx, db, v.TitleID, &t); err != nil {
			return nil, err
		}
		year := 0
		if t.Year != nil {
			year = *t.Year
		}
		facts := mediafiles.NameFacts{Title: t.Name, Year: year, TMDB: t.SourceIDs["tmdb"], TVDB: t.SourceIDs["tvdb"], TVmaze: t.SourceIDs["tvmaze"], IMDB: t.SourceIDs["imdb"], Genre: firstGenre(t.Genres)}
		want := mediafiles.MovieFolder(ns, facts)
		if lf.Kind == "show" {
			want = mediafiles.ShowFolderIn(ns, facts)
		}
		fold, ok := folds[lf.Path]
		if !ok {
			fold = FoldsCase(lf.Path)
			folds[lf.Path] = fold
		}
		taken, ok := takenBy[lf.ID]
		if !ok {
			taken = map[string]bool{}
			names, err := mediafiles.VersionFolderNames(ctx, db, lf.ID)
			if err != nil {
				return nil, err
			}
			for _, n := range names {
				taken[FolderKey(n, fold)] = true
			}
			takenBy[lf.ID] = taken
		}
		delete(taken, FolderKey(v.FolderName, fold))
		to := findFolder(lf.Path, want, TitleFacts(&t, year), func(d string) bool { return taken[FolderKey(d, fold)] }, listOnce, folds)
		if to == "" || to == v.FolderName || taken[FolderKey(to, fold)] {
			taken[FolderKey(v.FolderName, fold)] = true
			continue
		}
		moves = append(moves, repointMove{id: v.ID, lfID: lf.ID, from: v.FolderName, to: to})
		taken[FolderKey(to, fold)] = true
	}
	return moves, nil
}

type dirList struct {
	ents []os.DirEntry
	err  error
}
