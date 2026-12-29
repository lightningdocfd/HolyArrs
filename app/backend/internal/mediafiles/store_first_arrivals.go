package mediafiles

import (
	"context"
	"database/sql"
	"encoding/json"
)

// firstArrivalsSQL: a present File is the one its Slot names; an older copy
// (replaced by an upgrade, gone after a replace by hand) keeps the Slots it
// filled in slot_ids, so only those are read from each Title's files. A
// deleted Slot's id can be given out again, so an older copy counts only for
// a Slot of its own Version that already existed when the copy was last
// written. That catches most reuse, not all: a later write to the old row,
// such as a clean-up of the holding folder, moves its time on. The CROSS JOIN
// and the + make each older copy look its own Slot up: left to choose, SQLite
// searched every older copy once for each Slot (7 s for 2,000 episodes).
const firstArrivalsSQL = `WITH held(slot_id, version_id, written, at) AS (
		SELECT j.value, f.version_id, f.updated_at, f.added_at FROM versions v JOIN files f ON f.version_id = v.id, json_each(f.slot_ids) j
		WHERE v.title_id IN (SELECT value FROM json_each(?1)) AND f.role = 'main' AND f.state != 'present'
		UNION ALL
		SELECT s.id, s.version_id, s.created_at, f.added_at FROM slots s JOIN files f ON f.id = s.file_id
		WHERE s.item_id IN (SELECT value FROM json_each(?2)) AND f.role = 'main')
	SELECT s.item_id, min(h.at) FROM held h CROSS JOIN slots s ON s.id = h.slot_id
	WHERE +s.item_id IN (SELECT value FROM json_each(?2)) AND s.version_id = h.version_id AND h.written >= s.created_at
	GROUP BY s.item_id`

// FirstArrivals says when each of these Items (of these Titles) got its first
// main File, in any Version, as the stored added_at text: a better copy
// replaces the File, not the arrival. An Item has no link back to an older
// copy whose slot_ids were cleared or trimmed: a found file that was taken
// off its Slot (a swap on disk, a match by hand that replaces, a download
// again after a delete made outside HolyArrs) or a file of several episodes
// that kept the others. Such an Item goes by its current File.
func FirstArrivals(ctx context.Context, db *sql.DB, titleIDs, itemIDs []int64) (map[int64]string, error) {
	titles, err := json.Marshal(titleIDs)
	if err != nil {
		return nil, err
	}
	items, err := json.Marshal(itemIDs)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, firstArrivalsSQL, string(titles), string(items))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	first := map[int64]string{}
	for rows.Next() {
		var item int64
		var at string
		if err := rows.Scan(&item, &at); err != nil {
			return nil, err
		}
		first[item] = at
	}
	return first, rows.Err()
}
