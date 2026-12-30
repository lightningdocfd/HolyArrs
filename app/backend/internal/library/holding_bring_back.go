package library

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
)

// bringBackHeld looks through one day of the holding folder of lf before the
// clean-up empties it, and puts back the copies the Library still misses. An
// import moves the old copy aside before it places the better one. When it is
// cut off there (a crash, a power cut, a restart) and no later try finishes
// it, no row says where that copy went, and it is often the only one (#2899).
//
// It says whether the day may be emptied: not when a copy the Library may
// mean has to stay, or when the day could not be read. A copy never goes back
// over a file, nor into a folder somebody removed. One of a title that was
// removed before anybody could look (its drive was away, or an older version
// removed it) is not put back: Recently deleted lists it from here on (#3302).
// The caller holds the file lock and has checked that lf is there.
func (s *Service) bringBackHeld(ctx context.Context, lf mediafiles.LibraryFolder, day string, by domain.Actor) bool {
	db := s.Store.Read()
	prefix := importer.HoldingDir + "/" + day + "/"
	named, err := mediafiles.HeldPathsIn(ctx, db, lf.ID, prefix)
	if err != nil {
		log.Printf("library: reading what waits in %s: %v", prefix, err)
		return false
	}
	var loose []string // files no row names, as their old place
	err = filepath.WalkDir(filepath.Join(lf.Path, filepath.FromSlash(prefix)), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(lf.Path, p)
		if rel = filepath.ToSlash(rel); err == nil && !slices.Contains(named, rel) {
			loose = append(loose, strings.TrimPrefix(rel, prefix))
		}
		return err
	})
	if err != nil {
		log.Printf("library: looking through %s: %v", prefix, err)
		return false
	}
	slices.Reverse(loose) // name.1 before name: the newer one first
	empty := true
	for _, place := range loose {
		f, ok, err := missedAt(ctx, db, lf.ID, place, mediafiles.FileMissedAt)
		removed := err == nil && !ok
		if removed {
			f, ok, err = missedAt(ctx, db, lf.ID, place, mediafiles.RemovedFileMissedAt)
		}
		if err == nil && !ok {
			continue
		}
		to := filepath.Join(lf.Path, filepath.FromSlash(f.RelativePath))
		at := filepath.Join(lf.Path, filepath.FromSlash(prefix+place))
		// A later day may have a newer copy of it: that one counts.
		if newest, herr := newAsideLook().heldUnnamed(ctx, db, lf, f.RelativePath); err == nil && herr == nil && newest != "" {
			at = newest
		}
		// A rescan stores the size of whatever is at a file's place, so the
		// held copy needs that size too to be a spare.
		if fi, serr := os.Stat(to); err == nil && serr == nil {
			held, herr := os.Stat(at)
			if !removed && fi.Size() == f.Size && herr == nil && held.Size() == f.Size || importer.SameContent(at, to, fi.Size()) {
				continue // the Library has its file, this one is a spare
			}
		}
		if err == nil && removed {
			empty = false
			if err = s.listAside(ctx, lf, f, at, errors.New("its title had been removed by then"), by); err == nil {
				continue
			}
		}
		if err == nil {
			_, lerr := os.Lstat(to)
			_, derr := os.Stat(filepath.Dir(to))
			if errors.Is(lerr, os.ErrNotExist) && derr == nil && importer.InsideReal(lf.Path, filepath.Dir(to)) {
				err = moveFile(at, to)
			} else {
				err = errors.New("its old place is taken or gone")
			}
		}
		if err == nil {
			err = s.setFileState(ctx, f, "present", by)
		}
		if err != nil {
			log.Printf("library: %s stays in the holding folder: %v", prefix+place, err)
			empty = false
		}
	}
	return empty
}

// missedAt asks look for the File at place, the way a copy waits in a day of
// the holding folder, which adds .1 to a name it already has.
func missedAt(ctx context.Context, db database.Lister, libraryFolderID int64, place string,
	look func(context.Context, database.Lister, int64, string) (mediafiles.File, bool, error)) (mediafiles.File, bool, error) {
	f, ok, err := look(ctx, db, libraryFolderID, place)
	if i := strings.LastIndex(place, "."); err == nil && !ok && i > 0 {
		if _, nerr := strconv.Atoi(place[i+1:]); nerr == nil {
			return look(ctx, db, libraryFolderID, place[:i])
		}
	}
	return f, ok, err
}
