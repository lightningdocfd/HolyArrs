package migrate

import (
	"errors"
	"path/filepath"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// While a share is not mounted, its mount point can still be there: empty and
// writable. A title added with no files then would be downloaded again although
// the share has it, so the import leaves it out and says why.

// notMounted is the reason for a title or Library folder left out for that.
func notMounted(folder string) string {
	detail := "nothing is added to " + folder + ": it looks like its drive or share is not mounted. If the folder is right as it is, add it or select Use this drive in Settings › Libraries, then import again"
	return detail
}

// leaveOut is the line of a title or Library folder left out for that.
func (r *run) leaveOut(folder string) (string, string) {
	r.missing, r.attn, r.attnFolder = folder, "", ""
	return ResNotFound, notMounted(folder)
}

// otherDrive is the path of Library folder lfID when it is not on the drive
// HolyArrs used before (importer.FolderThere), else "". A folder that is not
// there at all is told by adding to it.
func (r *run) otherDrive(lfID int64) string {
	var lf mediafiles.LibraryFolder
	db := r.m.Store.Read()
	if lfID <= 0 || database.Get(r.ctx, db, "library_folders", lfID, &lf) != nil {
		return ""
	}
	var nt *importer.NotThereError
	if errors.As(importer.FolderThere(r.ctx, db, lf), &nt) && nt.OtherDrive {
		return filepath.ToSlash(lf.Path)
	}
	return ""
}

// fourKAway is notMounted for a merged title's 4K copy: importing again does
// not bring the copy of a title that is here by then.
func (r *run) fourKAway(lfID int64, lib string, fk *FourKPlan) string {
	if isDir(filepath.Join(lib, fk.Folder)) || !r.away[lib] && r.otherDrive(lfID) == "" {
		return ""
	}
	detail := "it looks like the drive or share of " + fk.Library + " is not mounted; once it is, add the 4K copy on the title page"
	return detail
}

// mountPoints finds the planned Library folders not here yet that are empty
// although the old app had files in them. They have no mark to tell the drive
// by, and adding one would mark the mount point as the right folder.
func (r *run) mountPoints(p *Plan) map[string]bool {
	files, out := map[string]bool{}, map[string]bool{}
	for _, g := range p.Groups {
		for _, it := range g.Items {
			t := it.Title
			if t == nil {
				continue
			}
			if t.hasFiles {
				files[filepath.Clean(filepath.FromSlash(t.Library))] = true
			}
			if fk := t.FourK; fk != nil && (fk.File != "" || len(fk.Qualities) > 0) {
				files[filepath.Clean(filepath.FromSlash(fk.Library))] = true
			}
		}
	}
	for _, g := range p.Groups {
		for _, it := range g.Items {
			if it.Folder == nil || g.Skipped || it.Folder.Left {
				continue
			}
			at := filepath.Clean(filepath.FromSlash(it.Folder.Path))
			if files[at] && isDir(at) && r.folderAt(at) == 0 && importer.OnlyOwnEntries(at) {
				out[at] = true
			}
		}
	}
	return out
}
