package library

import (
	"context"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// takenFolder is the artist folder a takeover is busy with.
type takenFolder struct {
	libraryFolderID int64
	name            string
}

// takingOver marks an artist folder as being taken over until the returned
// func runs. Call it with the adopt gate held.
func (s *Service) takingOver(lf mediafiles.LibraryFolder, folder string) func() {
	s.takeover.Store(&takenFolder{lf.ID, folder})
	return func() { s.takeover.Store(nil) }
}

// waitTakeover waits while the title's own folder is being taken over: a scan
// in the middle records its files as found, and none is left to adopt. The
// move from another app takes folders over on a worker of its own, beside the
// scans. Scans of other titles don't wait.
func (s *Service) waitTakeover(ctx context.Context, titleID int64) error {
	f := s.takeover.Load()
	if f == nil {
		return nil
	}
	vs, err := database.Select[mediafiles.Version](ctx, s.Store.Read(), "versions", "title_id = ? AND library_folder_id = ? AND folder_name = ?",
		titleID, f.libraryFolderID, f.name)
	if err != nil || len(vs) == 0 {
		return err
	}
	open, err := s.lockAdopt(ctx)
	if err != nil {
		return err
	}
	open()
	return nil
}
