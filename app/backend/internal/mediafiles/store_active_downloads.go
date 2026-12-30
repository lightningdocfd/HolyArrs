package mediafiles

import (
	"context"
	"database/sql"
	"errors"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// ActiveDownloadIDsSQL selects the id of each Download a Slot still waits on
// (one still downloading, or done and not imported yet), for use inside
// another query as `id IN (...)`.
const ActiveDownloadIDsSQL = `SELECT active_download_id FROM slots
	WHERE active_download_id IS NOT NULL AND state IN ('chosen', 'downloading', 'stalled', 'importing', 'needs_a_decision')`

// ActiveDownloadFolders lists, for each Download a Slot still waits on (one
// still downloading, or done and not imported yet), the Library folders the
// Slots' Versions sit in: where its files will land.
// A Download that feeds several Versions in one folder names it once.
func ActiveDownloadFolders(ctx context.Context, q database.Lister) (map[int64][]int64, error) {
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT s.active_download_id, v.library_folder_id FROM slots s
		JOIN versions v ON v.id = s.version_id
		WHERE s.active_download_id IS NOT NULL AND s.state IN ('chosen', 'downloading', 'stalled', 'importing', 'needs_a_decision')
		ORDER BY s.active_download_id, v.library_folder_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]int64{}
	for rows.Next() {
		var dl, lf int64
		if err := rows.Scan(&dl, &lf); err != nil {
			return nil, err
		}
		out[dl] = append(out[dl], lf)
	}
	return out, rows.Err()
}

// SlotFolder returns the Library folder a Slot's files land in, and whether
// they are copied there, or may be: a folder whose hardlinks could not be
// tested counts too. The path is empty when the Slot is gone.
func SlotFolder(ctx context.Context, db database.Querier, slot int64) (path string, copies bool, err error) {
	err = db.QueryRowContext(ctx, `SELECT f.path, f.copies_expected OR f.health='no_hardlink' OR (f.health='unknown' AND f.health_checked_at IS NOT NULL) FROM slots s JOIN versions v ON v.id=s.version_id JOIN library_folders f ON f.id=v.library_folder_id
 WHERE s.id=?`, slot).Scan(&path, &copies)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return path, copies, err
}
