package mediafiles

import (
	"context"
	"database/sql"
	"path"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// AdoptedFileOwner distinguishes an assigned copy from an unassigned note.
type AdoptedFileOwner struct {
	TitleID  int64
	Assigned bool
}

const adoptedOwnersQuery = `SELECT f.relative_path, v.title_id, json_array_length(f.slot_ids) > 0 FROM files f
		JOIN versions v ON v.id = f.version_id JOIN titles t ON t.id = v.title_id
		WHERE v.library_folder_id = ? AND t.state != 'removed' AND f.state IN ('present','missing')`

// AdoptedFileOwners identifies files independently of shared parent folders.
// An empty only lists assigned copies, and the parts of a split movie that
// has no File, in a folder shared with other movies. A targeted lookup also returns notes,
// so adoption cannot silently create a second record for the same file.
func AdoptedFileOwners(ctx context.Context, db database.Lister, libraryFolderID int64, fold bool, only string) (map[string]AdoptedFileOwner, error) {
	query, args := adoptedOwnersQuery, []any{libraryFolderID}
	if only != "" {
		query += " AND lower(f.relative_path) = lower(?)"
		args = append(args, only)
	} else {
		query += ` AND (json_array_length(f.slot_ids) > 0 OR v.shared_folder = 1 AND f.leftover_reason = 'movie_more_than_one'
			AND NOT EXISTS (SELECT 1 FROM slots s WHERE s.version_id = v.id AND s.file_id IS NOT NULL))`
	}
	return fileOwners(ctx, db, fold, query, args...)
}

// CopyFileOwners lists the files on record outside their Version's own folder:
// those of the extra folders a title was given. A rescan notes what lies inside
// a Version's folder by itself, which may be another title's.
func CopyFileOwners(ctx context.Context, db database.Lister, libraryFolderID int64, fold bool) (map[string]AdoptedFileOwner, error) {
	return fileOwners(ctx, db, fold, adoptedOwnersQuery+` AND CASE v.folder_name
		WHEN '' THEN json_array_length(f.slot_ids) = 0 AND instr(f.relative_path, '/') > 0
		ELSE lower(substr(f.relative_path, 1, length(v.folder_name) + 1)) != lower(v.folder_name || '/') END`, libraryFolderID)
}

// DropOthersNotes removes what scans noted for titles other than titleID about the files of
// folder (or of the one file it is), which was just brought in as a title's
// own. What a movie or an episode has as its File stays, and so do notes of a
// Version whose folder it is or holds. (A show's notes name their episode, so
// slot_ids alone doesn't tell them apart.)
func DropOthersNotes(tx *sql.Tx, libraryFolderID, titleID int64, folder string) error {
	note := ` f.state IN ('present','missing')
		AND lower(substr(f.relative_path || '/', 1, length(?1) + 1)) = lower(?1 || '/')
		AND f.version_id IN (SELECT id FROM versions WHERE library_folder_id = ?2 AND title_id != ?3
			AND lower(substr(folder_name || '/', 1, length(?1) + 1)) != lower(?1 || '/'))
		AND f.origin = 'found' AND NOT EXISTS (SELECT 1 FROM slots WHERE file_id = f.id)`
	// A person's protection goes along to the title's own File.
	if _, err := tx.Exec(`UPDATE files SET protected = 1 WHERE EXISTS (SELECT 1 FROM slots WHERE file_id = files.id)
		AND version_id IN (SELECT id FROM versions WHERE library_folder_id = ?2)
		AND relative_path IN (SELECT f.relative_path FROM files f WHERE f.protected = 1 AND`+note+`)`, folder, libraryFolderID, titleID); err != nil {
		return err
	}
	// Without such a File yet, the protected note stays.
	_, err := tx.Exec(`DELETE FROM files AS f WHERE`+note+` AND (f.protected = 0 OR EXISTS (SELECT 1 FROM files o JOIN slots s ON s.file_id = o.id
		JOIN versions v ON v.id = o.version_id WHERE v.library_folder_id = ?2 AND o.relative_path = f.relative_path AND o.protected = 1))`, folder, libraryFolderID, titleID)
	return err
}

func fileOwners(ctx context.Context, db database.Lister, fold bool, query string, args ...any) (map[string]AdoptedFileOwner, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]AdoptedFileOwner{}
	for rows.Next() {
		var rel string
		var owner AdoptedFileOwner
		if err := rows.Scan(&rel, &owner.TitleID, &owner.Assigned); err != nil {
			return nil, err
		}
		if fold {
			rel = strings.ToLower(rel)
		}
		// Prefer an assigned copy over an old unassigned discovery note.
		if old, ok := out[rel]; !ok || !old.Assigned {
			out[rel] = owner
		}
	}
	return out, rows.Err()
}

// ShareMovieAncestors prevents older folder imports from discovering sibling
// movies once a file inside that folder has been adopted independently.
func ShareMovieAncestors(ctx context.Context, tx *sql.Tx, libraryFolderID int64, folder string, fold bool) error {
	for dir := folder; ; dir = path.Dir(dir) {
		query := `UPDATE versions SET shared_folder = 1 WHERE shared_folder = 0
			AND library_folder_id = ? AND lower(folder_name) = lower(?)`
		args := []any{libraryFolderID, dir}
		if !fold {
			query += " AND folder_name = ?"
			args = append(args, dir)
		}
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return err
		}
		if dir == "." || path.Dir(dir) == dir {
			return nil
		}
	}
}
