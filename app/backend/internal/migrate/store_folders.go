package migrate

import (
	"context"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// libraryFolders reads this server's Library folders, in the order they were added.
func libraryFolders(ctx context.Context, st *database.Store) []FolderPlan {
	var out []FolderPlan
	if rows, err := st.Read().QueryContext(ctx, "SELECT path, kind FROM library_folders ORDER BY id"); err == nil {
		for rows.Next() {
			var f FolderPlan
			if rows.Scan(&f.Path, &f.Kind) == nil {
				out = append(out, f)
			}
		}
		rows.Close()
	}
	return out
}

// folderAt is the id of the Library folder at path here (0: none).
func (r *run) folderAt(lib string) int64 {
	return r.id("SELECT id FROM library_folders WHERE path = ?", lib)
}
