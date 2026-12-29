package mediaservers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// leavingLabel is the Plex label on titles leaving soon, as media_labels
// keeps it.
const leavingLabel = "leaving soon"

// leavingItem starts the media_labels row of one item HolyArrs put in a
// Jellyfin or Emby Leaving soon collection; the item's id follows.
const leavingItem = leavingLabel + ":"

// leavingSent goes before the id of an item whose add is not answered yet.
const leavingSent = "+"

// leavingShown says a switched-on server still shows something HolyArrs
// marked as leaving soon.
func leavingShown(ctx context.Context, q database.Querier) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM media_labels l JOIN media_servers s ON s.id = l.media_server_id
		WHERE s.enabled = 1 AND s.token_secret_id IS NOT NULL AND (l.label = ? OR instr(l.label, ?) = 1))`, leavingLabel, leavingItem).Scan(&n)
	return n == 1, err
}

// leavingItems lists the items HolyArrs put in a server's Leaving soon
// collection, each with its title.
func leavingItems(ctx context.Context, q database.Lister, serverID int64) (map[string]int64, error) {
	rows, err := q.QueryContext(ctx, "SELECT title_id, label FROM media_labels WHERE media_server_id = ? AND instr(label, ?) = 1", serverID, leavingItem)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var id int64
		var label string
		if err := rows.Scan(&id, &label); err != nil {
			return nil, err
		}
		out[strings.TrimPrefix(label, leavingItem)] = id
	}
	return out, rows.Err()
}

// cleanupMark is one title on the Leaving soon list.
type cleanupMark struct {
	TitleID  int64
	RuleID   int64
	Why      []string
	Bytes    int64
	MarkedAt time.Time
	LeavesAt time.Time
}

func listCleanupRules(ctx context.Context, q database.Lister) ([]CleanupRule, error) {
	return database.Select[CleanupRule](ctx, q, "cleanup_rules", "1 = 1 ORDER BY id")
}

func getCleanupRule(ctx context.Context, q database.Querier, id int64) (CleanupRule, error) {
	var r CleanupRule
	err := database.Get(ctx, q, "cleanup_rules", id, &r)
	if errors.Is(err, sql.ErrNoRows) {
		err = database.ErrNotFound
	}
	return r, err
}

// appliesTo fills in the scope of a rule made without one: whole titles,
// as every rule was before rules could apply to episodes.
func appliesTo(r *CleanupRule) {
	if r.AppliesTo == "" {
		r.AppliesTo = "titles"
	}
}

func insertCleanupRule(ctx context.Context, s *database.Store, r *CleanupRule, by domain.Actor) error {
	appliesTo(r)
	return s.Write(ctx, func(tx *sql.Tx) error {
		_, err := database.Insert(tx, "cleanup_rules", r, by)
		return err
	})
}

func updateCleanupRule(ctx context.Context, s *database.Store, r *CleanupRule, by domain.Actor) error {
	appliesTo(r)
	return s.Write(ctx, func(tx *sql.Tx) error {
		if err := database.Update(tx, "cleanup_rules", r, by); err != nil {
			return err
		}
		// Marks of a rule that is no longer on go at once.
		if r.State != "on" {
			if _, err := tx.Exec("DELETE FROM cleanup_marks WHERE rule_id = ?", r.ID); err != nil {
				return err
			}
			_, err := tx.Exec("DELETE FROM cleanup_episode_marks WHERE rule_id = ?", r.ID)
			return err
		}
		return nil
	})
}

func deleteCleanupRule(ctx context.Context, s *database.Store, id int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		res, err := tx.Exec("DELETE FROM cleanup_rules WHERE id = ?", id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return database.ErrNotFound
		}
		return nil
	})
}

// stampCleanupPreview notes that a rule was previewed. A preview can take a
// while: it does not count when the rule picks other titles by now.
func stampCleanupPreview(ctx context.Context, s *database.Store, seen CleanupRule, at time.Time) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		now, err := getCleanupRule(ctx, tx, seen.ID)
		if errors.Is(err, database.ErrNotFound) || (err == nil && !sameScope(seen, now)) {
			return nil
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec("UPDATE cleanup_rules SET previewed_at = ? WHERE id = ?", database.FormatTime(at), seen.ID)
		return err
	})
}

func listCleanupMarks(ctx context.Context, q database.Lister) (map[int64]cleanupMark, error) {
	rows, err := q.QueryContext(ctx, "SELECT title_id, rule_id, why, bytes, marked_at, leaves_at FROM cleanup_marks")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]cleanupMark{}
	for rows.Next() {
		var m cleanupMark
		var why, marked, leaves string
		if err := rows.Scan(&m.TitleID, &m.RuleID, &why, &m.Bytes, &marked, &leaves); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(why), &m.Why)
		m.MarkedAt, _ = time.Parse(time.RFC3339Nano, marked)
		m.LeavesAt, _ = time.Parse(time.RFC3339Nano, leaves)
		out[m.TitleID] = m
	}
	return out, rows.Err()
}

func putCleanupMark(tx *sql.Tx, m cleanupMark) error {
	why, _ := json.Marshal(m.Why)
	if m.Why == nil {
		why = []byte("[]")
	}
	_, err := tx.Exec(`INSERT INTO cleanup_marks(title_id, rule_id, why, bytes, marked_at, leaves_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (title_id) DO UPDATE SET rule_id = excluded.rule_id, why = excluded.why, bytes = excluded.bytes,
		marked_at = excluded.marked_at, leaves_at = excluded.leaves_at`,
		m.TitleID, m.RuleID, string(why), m.Bytes, database.FormatTime(m.MarkedAt), database.FormatTime(m.LeavesAt))
	return err
}

func dropCleanupMark(tx *sql.Tx, titleID int64) error {
	_, err := tx.Exec("DELETE FROM cleanup_marks WHERE title_id = ?", titleID)
	return err
}

// episodeMark is one episode on the Leaving soon list.
type episodeMark struct {
	ItemID   int64
	TitleID  int64
	RuleID   int64
	Why      []string
	Bytes    int64
	MarkedAt time.Time
	LeavesAt time.Time
}

func listEpisodeMarks(ctx context.Context, q database.Lister) (map[int64]episodeMark, error) {
	rows, err := q.QueryContext(ctx, "SELECT item_id, title_id, rule_id, why, bytes, marked_at, leaves_at FROM cleanup_episode_marks")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]episodeMark{}
	for rows.Next() {
		var m episodeMark
		var why, marked, leaves string
		if err := rows.Scan(&m.ItemID, &m.TitleID, &m.RuleID, &why, &m.Bytes, &marked, &leaves); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(why), &m.Why)
		m.MarkedAt, _ = time.Parse(time.RFC3339Nano, marked)
		m.LeavesAt, _ = time.Parse(time.RFC3339Nano, leaves)
		out[m.ItemID] = m
	}
	return out, rows.Err()
}

func putEpisodeMark(tx *sql.Tx, m episodeMark) error {
	why, _ := json.Marshal(m.Why)
	if m.Why == nil {
		why = []byte("[]")
	}
	_, err := tx.Exec(`INSERT INTO cleanup_episode_marks(item_id, title_id, rule_id, why, bytes, marked_at, leaves_at) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (item_id) DO UPDATE SET title_id = excluded.title_id, rule_id = excluded.rule_id, why = excluded.why, bytes = excluded.bytes,
		marked_at = excluded.marked_at, leaves_at = excluded.leaves_at`,
		m.ItemID, m.TitleID, m.RuleID, string(why), m.Bytes, database.FormatTime(m.MarkedAt), database.FormatTime(m.LeavesAt))
	return err
}

func dropEpisodeMark(tx *sql.Tx, itemID int64) error {
	_, err := tx.Exec("DELETE FROM cleanup_episode_marks WHERE item_id = ?", itemID)
	return err
}

// dropShowEpisodeMarks takes every episode of a show off the list.
func dropShowEpisodeMarks(tx *sql.Tx, titleID int64) error {
	_, err := tx.Exec("DELETE FROM cleanup_episode_marks WHERE title_id = ?", titleID)
	return err
}

// leavingLabelled lists the titles that carry the Leaving soon label on a
// server, as put on by HolyArrs.
func leavingLabelled(ctx context.Context, q database.Lister, serverID int64) (map[int64]bool, error) {
	rows, err := q.QueryContext(ctx, "SELECT title_id FROM media_labels WHERE media_server_id = ? AND label = ?", serverID, leavingLabel)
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

// unmarkLabel forgets that a label was put on a title on one server.
func unmarkLabel(ctx context.Context, s *database.Store, serverID, titleID int64, label string) error {
	return s.Write(context.WithoutCancel(ctx), func(tx *sql.Tx) error {
		_, err := tx.Exec("DELETE FROM media_labels WHERE media_server_id = ? AND title_id = ? AND label = ?", serverID, titleID, strings.ToLower(label))
		return err
	})
}
