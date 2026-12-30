package mediafiles

import (
	"context"
	"database/sql"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// TitleFile reads one File of a title that is still known on disk (present
// or missing). ok is false when the File is not that title's, or is already
// gone or replaced.
func TitleFile(ctx context.Context, db database.Lister, titleID, fileID int64) (File, bool, error) {
	fs, err := database.Select[File](ctx, db, "files",
		"id = ? AND state IN ('present', 'missing') AND version_id IN (SELECT id FROM versions WHERE title_id = ?)", fileID, titleID)
	if err != nil || len(fs) == 0 {
		return File{}, false, err
	}
	return fs[0], true, nil
}

// EmptySlotsOfFileTx makes the Slots a deleted File filled want a copy
// again, with the reason. The File's own row is left to the caller.
func EmptySlotsOfFileTx(ctx context.Context, tx *sql.Tx, fileID int64, reason string, now time.Time, by database.Actor) error {
	_, err := tx.ExecContext(ctx, `UPDATE slots SET file_id = NULL, good_enough = 0, state = 'wanted', last_reason = ?, updated_at = ?, updated_by = ?
		WHERE file_id = ? AND state IN ('in_library', 'better_wanted')`, reason, database.FormatTime(now), actorJSON(by), fileID)
	return err
}

// GoneSlotSQL matches a Slot (s) In library whose File is gone from disk and
// not protected: what a person's search takes besides the Slots looking.
// Unary + keeps SQLite from turning OR against s.state into a global slots_state scan.
const GoneSlotSQL = `(+s.state = 'in_library' AND EXISTS (SELECT 1 FROM files mf WHERE mf.id = s.file_id AND mf.state = 'missing' AND mf.protected = 0))`

// NoFileSQL matches a Slot (s) with no File on disk, as far as is known.
// Kept as IN (...) so full-library Missing lists can use MULTI-INDEX OR on slots_file.
const NoFileSQL = `(s.file_id IS NULL OR s.file_id IN (SELECT id FROM files WHERE state = 'missing'))`

// MissingFileIDs are a title's files the disk check recorded as missing.
func MissingFileIDs(ctx context.Context, db database.Lister, titleID int64) (map[int64]bool, error) {
	rows, err := db.QueryContext(ctx, "SELECT id FROM files WHERE state = 'missing' AND version_id IN (SELECT id FROM versions WHERE title_id = ?)", titleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// EndFileTx ends what a File deleted with its episodes or tracks filled: they
// stop being kept up to date and their Slots are empty. A Slot's own "keep"
// wins over its episode's switch, so it goes too; the Slots of other Files,
// such as another Version's copy, are not touched. The File's own row is left
// to the caller.
func EndFileTx(ctx context.Context, tx *sql.Tx, fileID int64, now time.Time, by database.Actor) error {
	at, who := database.FormatTime(now), actorJSON(by)
	if _, err := tx.ExecContext(ctx, `UPDATE items SET keep_up_to_date = 0, updated_at = ?, updated_by = ?
		WHERE id IN (SELECT item_id FROM slots WHERE file_id = ?)`, at, who, fileID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE slots SET keep_up_to_date = NULL, updated_at = ?, updated_by = ? WHERE file_id = ? AND keep_up_to_date = 1",
		at, who, fileID); err != nil {
		return err
	}
	return EmptySlotsOfFileTx(ctx, tx, fileID, "its file was deleted", now, by)
}

// EndAbsentFileTx is EndFileTx for a File that was already gone from disk. No
// copy is held, so its row becomes a missing found note, as UnlinkMissingTx
// leaves it, and the file can come back. A Slot busy with a download keeps
// naming the File, whose row is then only marked missing.
func EndAbsentFileTx(ctx context.Context, tx *sql.Tx, fileID int64, now time.Time, by database.Actor) error {
	if err := EndFileTx(ctx, tx, fileID, now, by); err != nil {
		return err
	}
	at, who := database.FormatTime(now), actorJSON(by)
	if _, err := tx.ExecContext(ctx, "UPDATE files SET state = 'missing', protected = 0, checked_at = ?, updated_at = ?, updated_by = ? WHERE id = ?",
		at, at, who, fileID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE files SET slot_ids = '[]', origin = 'found', leftover_reason = 'missing_from_disk'
		WHERE id = ? AND NOT EXISTS (SELECT 1 FROM slots WHERE file_id = files.id)`, fileID)
	return err
}
