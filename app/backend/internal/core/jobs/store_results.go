package jobs

import (
	"context"
	"database/sql"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// ResultHeld says whether Jobs of kind keep value at a JSON path of their
// result: one that is still to run, and one that failed after since and whose
// work no later Job with its key and params has done.
func ResultHeld(ctx context.Context, q database.Querier, kind, path, value string, since time.Time) (live, failed bool, err error) {
	err = q.QueryRowContext(ctx, `SELECT COALESCE(max(state <> 'failed'), 0), COALESCE(max(state = 'failed'), 0) FROM jobs j
		WHERE kind = ? AND json_extract(result, ?) = ? AND (state IN ('queued', 'running') OR state = 'failed' AND updated_at > ?
		AND NOT EXISTS (SELECT 1 FROM jobs n WHERE n.dedupe_key = j.dedupe_key AND n.params = j.params AND n.id > j.id AND n.state = 'done'))`,
		kind, path, value, database.FormatTime(since)).Scan(&live, &failed)
	return live, failed, err
}

// LiveResults is what each queued or running Job of kind has kept so far,
// as stored, by the id of its subject.
func LiveResults(ctx context.Context, db *sql.DB, kind string) (map[int64][]byte, error) {
	rows, err := db.QueryContext(ctx, `SELECT json_extract(subject, '$.id'), result FROM jobs
		WHERE kind = ? AND state IN ('queued', 'running') AND subject IS NOT NULL AND result IS NOT NULL`, kind)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[int64][]byte{}
	for rows.Next() {
		var id int64
		var result []byte
		if err := rows.Scan(&id, &result); err != nil {
			return nil, err
		}
		out[id] = result
	}
	return out, rows.Err()
}

// LiveNote is one text of the last result of a queued or running Job of a
// kind, found by one of its params; "" for none, and once a later try failed
// for another reason.
func LiveNote(ctx context.Context, q database.Querier, kind, param string, value int64, note string) string {
	var out sql.NullString
	_ = q.QueryRowContext(ctx, `SELECT json_extract(result, '$.' || ?) FROM jobs WHERE kind = ? AND state IN ('queued', 'running') AND error IS NULL
		AND json_extract(params, '$.' || ?) = ? AND json_extract(result, '$.' || ?) IS NOT NULL LIMIT 1`, note, kind, param, value, note).Scan(&out)
	return out.String
}

// LiveNotes is LiveNote for every such Job, by the value of its param.
func LiveNotes(ctx context.Context, db *sql.DB, kind, param, note string) map[int64]string {
	out := map[int64]string{}
	rows, err := db.QueryContext(ctx, `SELECT json_extract(params, '$.' || ?), json_extract(result, '$.' || ?) FROM jobs
		WHERE kind = ? AND state IN ('queued', 'running') AND error IS NULL AND json_extract(result, '$.' || ?) IS NOT NULL`, param, note, kind, note)
	if err != nil {
		return out
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id sql.NullInt64
		var text string
		if rows.Scan(&id, &text) == nil {
			out[id.Int64] = text
		}
	}
	return out
}
