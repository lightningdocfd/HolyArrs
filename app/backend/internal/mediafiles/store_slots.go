package mediafiles

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// EventNeedsDecision is the event kind written when a Slot moves to
// needs_a_decision.
const EventNeedsDecision = "needs_decision"

// MoveSlot moves a Slot to a new state, refusing moves that model.md
// section 4 does not allow. reason is kept as the Slot's last_reason.
func MoveSlot(ctx context.Context, s *database.Store, slotID int64, to SlotState, reason string, by database.Actor) error {
	return s.Write(ctx, func(tx *sql.Tx) error { return MoveSlotTx(tx, slotID, to, reason, by) })
}

// MoveSlotTx is MoveSlot inside a write transaction the caller already holds.
func MoveSlotTx(tx *sql.Tx, slotID int64, to SlotState, reason string, by database.Actor) error {
	var from string
	var was sql.NullString
	if err := tx.QueryRow("SELECT state, last_reason FROM slots WHERE id = ?", slotID).Scan(&from, &was); err != nil {
		if err == sql.ErrNoRows {
			return database.ErrNotFound
		}
		return err
	}
	if err := Transition(SlotState(from), to); err != nil {
		return err
	}
	var r any
	if reason != "" {
		r = reason
	}
	_, err := tx.Exec("UPDATE slots SET state = ?, last_reason = ?, updated_at = ?, updated_by = ? WHERE id = ?",
		string(to), r, database.FormatTime(time.Now()), actorJSON(by), slotID)
	// An import asked for again keeps the Slot's reason while it runs: landing
	// on that same reason is the card the person already knows, not a new one.
	again := from == string(SlotImporting) && was.Valid && was.String == reason
	if err == nil && to == SlotNeedsADecision && from != string(to) && !again {
		needsDecision(tx, slotID, reason, by)
	}
	return err
}

// needsDecision writes a needs_decision Event once the move to
// needs_a_decision has committed, so History and Alerts hear of it.
func needsDecision(tx *sql.Tx, slotID int64, reason string, by database.Actor) {
	s := database.StoreOf(tx)
	if s == nil {
		return
	}
	var titleID int64
	var name string
	_ = tx.QueryRow("SELECT t.id, t.name FROM slots s JOIN items i ON i.id = s.item_id JOIN titles t ON t.id = i.title_id WHERE s.id = ?", slotID).Scan(&titleID, &name)
	database.AfterCommit(tx, func() {
		e := &database.Event{Actor: by, Kind: EventNeedsDecision, SlotID: &slotID, Summary: "Needs a decision: " + name,
			Data: map[string]any{"reason": reason}, GroupKey: "slot:" + strconv.FormatInt(slotID, 10)}
		if titleID > 0 {
			e.TitleID = &titleID
		}
		if err := s.AddEvent(context.Background(), e); err != nil {
			log.Printf("needs a decision event: %v", err)
		}
	})
}

func actorJSON(a database.Actor) string {
	b, _ := json.Marshal(a)
	return string(b)
}

// ClearSlotDownloadTx unties a Slot from its download: the download is let go.
func ClearSlotDownloadTx(tx *sql.Tx, slotID int64) error {
	_, err := tx.Exec("UPDATE slots SET active_download_id = NULL WHERE id = ?", slotID)
	return err
}

// FollowedDownloads lists the downloads a Slot still follows: downloading,
// stalled, importing or waiting on a decision. Such a download is not over.
func FollowedDownloads(ctx context.Context, q database.Lister) (map[int64]bool, error) {
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT active_download_id FROM slots WHERE active_download_id IS NOT NULL
		AND state IN ('downloading', 'stalled', 'importing', 'needs_a_decision')`)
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

// OtherVersionSlots lists the other Slots of a Slot's Version.
func OtherVersionSlots(ctx context.Context, q database.Lister, slotID int64) ([]int64, error) {
	rows, err := q.QueryContext(ctx, "SELECT o.id FROM slots s JOIN slots o ON o.version_id = s.version_id AND o.id <> s.id WHERE s.id = ?", slotID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// SlotDownloadTx reads a Slot's state, the download it waits on and its
// file inside a write.
func SlotDownloadTx(tx *sql.Tx, slotID int64) (state string, active, file sql.NullInt64, err error) {
	err = tx.QueryRow("SELECT state, active_download_id, file_id FROM slots WHERE id = ?", slotID).Scan(&state, &active, &file)
	return state, active, file, err
}

// SlotFileGoodTx says whether a Slot has a present File and whether it is
// good enough, inside a write.
func SlotFileGoodTx(tx *sql.Tx, slotID int64) (hasFile, goodEnough bool, err error) {
	err = tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM files f WHERE f.id = s.file_id AND f.state = 'present'), s.good_enough
		FROM slots s WHERE s.id = ?`, slotID).Scan(&hasFile, &goodEnough)
	return hasFile, goodEnough, err
}

// SlotsOnDownload lists the Slots in a state that still wait on a download,
// as Slot id to download id.
func SlotsOnDownload(ctx context.Context, db *sql.DB, state SlotState) (map[int64]int64, error) {
	rows, err := db.QueryContext(ctx, `SELECT id, active_download_id FROM slots WHERE state = ? AND active_download_id IS NOT NULL`, string(state))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int64{}
	for rows.Next() {
		var sid, did int64
		if rows.Scan(&sid, &did) == nil {
			out[sid] = did
		}
	}
	return out, rows.Err()
}

// ShowVersions lists the Versions of the shows in the Library.
func ShowVersions(ctx context.Context, q database.Lister) ([]Version, error) {
	return database.Select[Version](ctx, q, "versions",
		"title_id IN (SELECT id FROM titles WHERE kind = 'show' AND state != 'removed') ORDER BY title_id")
}

// ShareFileTx puts the File that from holds on the empty Slot slotID, in
// the same state: one file holding both episodes.
func ShareFileTx(tx *sql.Tx, slotID int64, from Slot) error {
	state := SlotInLibrary
	if from.State == SlotBetterWanted {
		state = SlotBetterWanted
	}
	_, err := tx.Exec(`UPDATE slots SET file_id = ?, good_enough = ?, state = ?, last_reason = ?, held_release_id = NULL, active_download_id = NULL WHERE id = ?`,
		from.FileID, from.GoodEnough, string(state), from.LastReason, slotID)
	return err
}

// NotSentSlot is a wanted Slot whose Release never reached a Downloader, with
// the reason and the Download it is still tied to, if any.
type NotSentSlot struct {
	ID         int64
	Reason     string
	DownloadID sql.NullInt64
}

// NotSentSlots lists the wanted Slots whose last reason says the send failed,
// lowest id first.
func NotSentSlots(ctx context.Context, q database.Lister) ([]NotSentSlot, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, last_reason, active_download_id FROM slots
		WHERE state = 'wanted' AND last_reason LIKE 'not sent:%' ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []NotSentSlot
	for rows.Next() {
		var s NotSentSlot
		if err := rows.Scan(&s.ID, &s.Reason, &s.DownloadID); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// LimitWords are in the reason of every Slot that waits only because an
// indexer has no pick left; nothing else a held Slot says holds them.
const LimitWords = " is at its pick limit: "

// LimitWaitSQL picks those Slots, read as s. One a release policy holds since
// has no time to try again and is not one of them.
const LimitWaitSQL = "s.state = 'held' AND s.next_try_at IS NOT NULL AND s.last_reason LIKE '%" + LimitWords + "%'"

// WaitsForLimit is LimitWaitSQL for a Slot already read.
func WaitsForLimit(s Slot) bool {
	return s.State == SlotHeld && s.NextTryAt != nil && s.LastReason != nil && strings.Contains(*s.LastReason, LimitWords)
}

// SlotNotSent says the Slot is still wanted after a lost send: its last reason
// starts with "not sent:".
func SlotNotSent(ctx context.Context, q database.Querier, slotID int64) bool {
	var n int
	return q.QueryRowContext(ctx, "SELECT COUNT(*) FROM slots WHERE id = ? AND state = 'wanted' AND last_reason LIKE 'not sent:%'", slotID).Scan(&n) == nil && n > 0
}

// SlotActiveDownload is the Download a Slot is downloading or importing
// through, if any.
func SlotActiveDownload(ctx context.Context, q database.Querier, slotID int64) (int64, bool) {
	var id sql.NullInt64
	if q.QueryRowContext(ctx, `SELECT active_download_id FROM slots WHERE id = ? AND state IN ('downloading', 'importing')`, slotID).Scan(&id) != nil || !id.Valid {
		return 0, false
	}
	return id.Int64, true
}

// ChosenForRelease says a Slot, as created at createdAt, is chosen for the Release.
func ChosenForRelease(ctx context.Context, q database.Querier, slotID, releaseID int64, createdAt any) bool {
	var n int
	return q.QueryRowContext(ctx, `SELECT count(*) FROM slots WHERE id = ? AND state = 'chosen' AND chosen_release_id = ? AND created_at = ?`,
		slotID, releaseID, createdAt).Scan(&n) == nil && n > 0
}

// MarkedSlotIDs are the Slots of a Version whose File is not marked good enough,
// including those on hold or downloading a better one, or that look for one.
func MarkedSlotIDs(ctx context.Context, q database.Lister, versionID int64) ([]int64, error) {
	slots, err := database.Select[Slot](ctx, q, "slots", "version_id = ? AND file_id IS NOT NULL AND (good_enough = 0 OR state = 'better_wanted') ORDER BY id", versionID)
	ids := make([]int64, len(slots))
	for i, sl := range slots {
		ids[i] = sl.ID
	}
	return ids, err
}

// MarkSlotGoodTx marks the File of a Slot good enough.
func MarkSlotGoodTx(tx *sql.Tx, slotID int64) error {
	_, err := tx.Exec("UPDATE slots SET good_enough = 1 WHERE id = ?", slotID)
	return err
}
