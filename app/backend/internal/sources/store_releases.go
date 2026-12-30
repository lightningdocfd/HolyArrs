package sources

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// slotsOfDownloadInSeason counts the Slots a Download filled in one Part
// (season) for one Version.
func slotsOfDownloadInSeason(ctx context.Context, q database.Querier, downloadID, partID, versionID int64) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT count(*) FROM downloads d, json_each(d.slot_ids) j JOIN slots s ON s.id = j.value
		JOIN items i ON i.id = s.item_id WHERE d.id = ? AND i.part_id = ? AND s.version_id = ?`, downloadID, partID, versionID).Scan(&n)
	return n, err
}

// collectLinksWith adds to links the id and link of each Release of the
// Source whose link holds key.
func collectLinksWith(ctx context.Context, tx *sql.Tx, sourceID int64, key string, links map[int64]string) error {
	rows, err := tx.QueryContext(ctx, "SELECT id, link_ref FROM releases WHERE source_id = ? AND instr(link_ref, ?) > 0", sourceID, key)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id int64
		var link string
		if err := rows.Scan(&id, &link); err != nil {
			rows.Close()
			return err
		}
		links[id] = link
	}
	rows.Close()
	return rows.Err()
}

// setReleaseLink replaces a Release's link.
func setReleaseLink(ctx context.Context, tx *sql.Tx, id int64, link string) error {
	_, err := tx.ExecContext(ctx, "UPDATE releases SET link_ref = ? WHERE id = ?", link, id)
	return err
}

// turnedDownList selects Releases on the Turned down list: turned down whole, or for some Slots only.
const turnedDownList = "(state = 'turned_down' OR json_extract(verdict, '$.turned_down_slot_ids') IS NOT NULL)"

// markChosenTx marks a Release chosen for a Slot and adds the Slot to the ones it matched.
func markChosenTx(tx *sql.Tx, releaseID, slotID int64, by domain.Actor) error {
	_, err := tx.Exec(`UPDATE releases SET state = 'chosen', hold_until = NULL,
			matched_slot_ids = CASE WHEN EXISTS (SELECT 1 FROM json_each(matched_slot_ids) WHERE value = ?) THEN matched_slot_ids
				ELSE json_insert(matched_slot_ids, '$[#]', ?) END,
			updated_at = ?, updated_by = ? WHERE id = ?`, slotID, slotID, database.FormatTime(time.Now()), actorText(by), releaseID)
	return err
}

// turnDownTx reads and rejects the same Release, returning its details for events after commit.
func turnDownTx(ctx context.Context, tx *sql.Tx, releaseID, slotID int64, reason string, by domain.Actor, rel *domain.Release) error {
	if err := database.Get(ctx, tx, "releases", releaseID, rel); err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return ErrNoRelease
		}
		return err
	}
	if slotID > 0 && len(rel.MatchedSlotIDs) > 0 && !slices.Contains(rel.MatchedSlotIDs, slotID) {
		return ErrNoSlot
	}
	if err := TurnDownWholeTx(tx, rel.ID, reason, by); err != nil {
		return err
	}
	only := TurnedDownSlots(*rel)
	if whole := rel.State == "turned_down" && len(only) == 0; slotID > 0 && !whole {
		if err := setTurnedDownSlotsTx(tx, rel.ID, append(only, slotID)); err != nil {
			return err
		}
	}
	return unholdTx(tx, rel.ID, "Held Release turned down", by)
}

// TurnDownWholeTx puts a Release on the Turned down list with the reason, for
// every Slot: an earlier turn-down for some of them no longer limits it.
func TurnDownWholeTx(tx *sql.Tx, releaseID int64, reason string, by domain.Actor) error {
	_, err := tx.Exec(`UPDATE releases SET state = 'turned_down', hold_until = NULL,
			verdict = json_remove(json_set(COALESCE(verdict, '{}'), '$.turned_down_reason', ?), '$.turned_down_slot_ids'),
			updated_at = ?, updated_by = ? WHERE id = ?`, reason, database.FormatTime(time.Now()), actorText(by), releaseID)
	return err
}

// setTurnedDownSlotsTx replaces the Slots a Release is turned down for, and clears the list when empty.
func setTurnedDownSlotsTx(tx *sql.Tx, releaseID int64, ids []int64) error {
	if len(ids) == 0 {
		_, err := tx.Exec("UPDATE releases SET verdict = json_remove(verdict, '$.turned_down_slot_ids') WHERE id = ?", releaseID)
		return err
	}
	_, err := tx.Exec("UPDATE releases SET verdict = json_set(verdict, '$.turned_down_slot_ids', json(?)) WHERE id = ?", jsonText(ids), releaseID)
	return err
}

// heldReleaseIDsTx lists the held Releases, or just id when it is above 0.
type heldRef struct {
	id   int64
	name string
}

func heldReleaseIDsTx(tx *sql.Tx, id int64) ([]heldRef, error) {
	q := "SELECT id, name FROM releases WHERE state = 'held'"
	args := []any{}
	if id > 0 {
		q += " AND id = ?"
		args = append(args, id)
	}
	rows, err := tx.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var refs []heldRef
	for rows.Next() {
		var h heldRef
		if err := rows.Scan(&h.id, &h.name); err != nil {
			return nil, err
		}
		refs = append(refs, h)
	}
	return refs, rows.Err()
}

// markRemovedByHandTx passes over a Release a person removed from the Held list.
func markRemovedByHandTx(tx *sql.Tx, releaseID int64, by domain.Actor) error {
	_, err := tx.Exec(`UPDATE releases SET state = 'passed_over', hold_until = NULL, verdict = json_set(COALESCE(verdict, '{}'), '$.removed_by_hand', json('true')),
				updated_at = ?, updated_by = ? WHERE id = ?`, database.FormatTime(time.Now()), actorText(by), releaseID)
	return err
}

// removeTurnedDownTx takes Releases off the Turned down list (one when id is
// above 0, else all) and returns how many it changed. Releases with a Download
// or a send attempt are kept as passed over or refused so their history stays;
// the others are deleted.
func removeTurnedDownTx(tx *sql.Tx, id int64, by domain.Actor) (int, error) {
	where := "state = 'turned_down'"
	args := []any{}
	if id > 0 {
		where += " AND id = ?"
		args = append(args, id)
	}
	n := 0
	res, err := tx.Exec(`UPDATE releases SET verdict = json_remove(verdict, '$.turned_down_slot_ids'), updated_at = ?, updated_by = ?
			WHERE state != 'turned_down' AND json_extract(verdict, '$.turned_down_slot_ids') IS NOT NULL`+strings.TrimPrefix(where, "state = 'turned_down'"),
		append([]any{database.FormatTime(time.Now()), actorText(by)}, args...)...)
	if err != nil {
		return 0, err
	}
	forgot, _ := res.RowsAffected()
	n += int(forgot)
	used := " AND (EXISTS (SELECT 1 FROM downloads d WHERE d.release_id = releases.id) OR EXISTS (SELECT 1 FROM downloader_attempts a WHERE a.release_id = releases.id))"

	res, err = tx.Exec(`UPDATE releases SET state = CASE WHEN json_extract(verdict, '$.outcome') = 'refused' AND EXISTS (SELECT 1 FROM json_each(verdict, '$.reasons') rr
				WHERE json_extract(rr.value, '$.effect') = 'fail' AND NOT (json_extract(rr.value, '$.step') = 'hard' AND json_extract(rr.value, '$.rule') = 'turned_down'))
				OR EXISTS (SELECT 1 FROM downloads dd WHERE dd.release_id = releases.id AND dd.state IN ('failed', 'cleaned') AND dd.state_reason LIKE 'dangerous files%')
				THEN 'refused' ELSE 'passed_over' END,
			verdict = json_set(COALESCE(verdict, '{}'), '$.taken_off_turned_down', json('true')),
			updated_at = ?, updated_by = ? WHERE `+where+used, append([]any{database.FormatTime(time.Now()), actorText(by)}, args...)...)
	if err != nil {
		return 0, err
	}
	kept, _ := res.RowsAffected()
	res, err = tx.Exec("DELETE FROM releases WHERE "+where, args...)
	if err != nil {
		return 0, err
	}
	k, _ := res.RowsAffected()
	n += int(k + kept)
	return n, nil
}

// listReleasesQuery returns the WHERE clause, args, and ORDER BY clause for a
// Release list state. Shared between listReleases and its query-plan test.
func listReleasesQuery(state string) (where string, args []any, order string) {
	where, args = "state = ?", []any{state}
	if state == "turned_down" {
		where, args = turnedDownList, nil
	}
	order = "updated_at DESC, id DESC"
	if state == "held" {
		order = "hold_until, id"
	}
	return where, args, order
}

// listReleases returns a page of Releases in a state, newest first (held ones
// by wait end), and the total before paging.
func listReleases(ctx context.Context, db *sql.DB, state string, limit, offset int) ([]domain.Release, int, error) {
	var total int
	where, args, order := listReleasesQuery(state)
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM releases WHERE "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rels, err := database.Select[domain.Release](ctx, db, "releases", where+" ORDER BY "+order+" LIMIT ? OFFSET ?", append(args, limit, offset)...)
	return rels, total, err
}

// sourceName is the name of a Source, "" when it is gone.
func sourceName(ctx context.Context, q database.Querier, id int64) string {
	var name string
	_ = q.QueryRowContext(ctx, "SELECT name FROM sources WHERE id = ?", id).Scan(&name)
	return name
}

// ReleaseNames returns the name of each Release in ids that still exists, in
// one read, for modules that keep a Release's id.
func ReleaseNames(ctx context.Context, q database.Lister, ids []int64) (map[int64]string, error) {
	return releaseNames(ctx, q, ids)
}

// releaseNames returns the name of each Release in ids that still exists,
// in one read.
func releaseNames(ctx context.Context, q database.Lister, ids []int64) (map[int64]string, error) {
	out := make(map[int64]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, "SELECT id, name FROM releases WHERE id IN (SELECT value FROM json_each(?))", string(raw))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = name
	}
	return out, rows.Err()
}

// sourceNames returns the name of each Source in ids that still exists.
func sourceNames(ctx context.Context, q database.Lister, ids []int64) (map[int64]string, error) {
	out := make(map[int64]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, "SELECT id, name FROM sources WHERE id IN (SELECT value FROM json_each(?))", string(raw))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = name
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// dangerousDownloadOf says whether a Download of the Release failed for dangerous files,
// also once it was closed with its removed Downloader.
func dangerousDownloadOf(ctx context.Context, q database.Querier, releaseID int64) bool {
	var n int
	_ = q.QueryRowContext(ctx, "SELECT count(*) FROM downloads WHERE release_id = ? AND state IN ('failed', 'cleaned') AND state_reason LIKE 'dangerous files%'", releaseID).Scan(&n)
	return n > 0
}

// dangerousPair is the hash and Release name of a Download that failed for dangerous files.
type dangerousPair struct{ hash, name string }

// dangerousDownloads lists every Download that failed for dangerous files.
func dangerousDownloads(ctx context.Context, db *sql.DB) ([]dangerousPair, error) {
	rows, err := db.QueryContext(ctx, `SELECT lower(d.external_id), COALESCE(r.name, '') FROM downloads d LEFT JOIN releases r ON r.id = d.release_id
		WHERE d.state IN ('failed', 'cleaned') AND d.state_reason LIKE 'dangerous files%'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []dangerousPair
	for rows.Next() {
		var p dangerousPair
		if rows.Scan(&p.hash, &p.name) == nil {
			out = append(out, p)
		}
	}
	return out, nil
}

// updateJudgedTx records a new verdict on a Release that is already stored:
// its state follows the verdict unless it is chosen, its verdict for this
// Slot is merged in, the Slots it matched are added to, and the Slots it was
// chosen or held for stay listed. A Release another Version or album still
// waits on keeps waiting: only what was judged for slotID is merged in.
func updateJudgedTx(tx *sql.Tx, releaseID, slotID int64, state string, hold *time.Time, v mediafiles.Verdict, bySlot map[string]any, by domain.Actor) error {
	if state != "held" {
		if _, waits, err := mediafiles.WaitersTx(tx, releaseID, slotID); err != nil {
			return err
		} else if waits {
			_, err := tx.Exec(`UPDATE releases SET verdict = json_set(verdict, '$.by_slot', json_patch(COALESCE(json_extract(verdict, '$.by_slot'), '{}'), json(?))),
				matched_slot_ids = (SELECT json_group_array(value) FROM (SELECT value FROM json_each(matched_slot_ids) UNION SELECT value FROM json_each(?))),
				updated_at = ?, updated_by = ? WHERE id = ?`, jsonText(bySlot), jsonText(nonNil(v.SlotIDs)), database.FormatTime(time.Now()), actorText(by), releaseID)
			return err
		}
	}
	_, err := tx.Exec(`UPDATE releases SET state = CASE WHEN state = 'chosen' THEN state ELSE ? END,
					hold_until = CASE WHEN state = 'chosen' THEN hold_until ELSE ? END,
					verdict = json_patch(json_patch(json_set(json(?), '$.by_slot', json_patch(COALESCE(json_extract(verdict, '$.by_slot'), '{}'), json(?))),
						CASE WHEN json_type(verdict, '$.pick_slot_ids') = 'array' THEN json_object('pick_slot_ids', json_extract(verdict, '$.pick_slot_ids')) ELSE '{}' END),
						CASE WHEN json_type(verdict, '$.policy_holds') = 'object' THEN json_object('policy_holds', json(json_extract(verdict, '$.policy_holds'))) ELSE '{}' END),
					matched_slot_ids = (SELECT json_group_array(value) FROM (SELECT value FROM json_each(matched_slot_ids) UNION SELECT value FROM json_each(?))),
					updated_at = ?, updated_by = ? WHERE id = ?`,
		state, timeOrNil(hold), jsonText(toMap(v)), jsonText(bySlot), jsonText(nonNil(v.SlotIDs)), database.FormatTime(time.Now()), actorText(by), releaseID)
	return err
}

// updateCountsTx sets a Release's seeders and peers when the Source sent them.
func updateCountsTx(tx *sql.Tx, releaseID int64, seeders, peers *int) error {
	if seeders == nil && peers == nil {
		return nil
	}
	_, err := tx.Exec(`UPDATE releases SET seeders = COALESCE(?, seeders), peers = COALESCE(?, peers) WHERE id = ?`, seeders, peers, releaseID)
	return err
}

// insertReleaseTx stores a new Release and returns its id.
func insertReleaseTx(tx *sql.Tx, rel *domain.Release, by domain.Actor) (int64, error) {
	return database.Insert(tx, "releases", rel, by)
}

// releaseStateTx reads a Release's state in the caller's transaction.
func releaseStateTx(tx *sql.Tx, releaseID int64) (string, error) {
	var st string
	err := tx.QueryRow("SELECT state FROM releases WHERE id = ?", releaseID).Scan(&st)
	return st, err
}

// sendAbandonedTx says whether sending the Release for the Slot's Version
// was given up on before.
func sendAbandonedTx(tx *sql.Tx, slotID, releaseID int64) (bool, error) {
	var abandoned bool
	err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM downloader_attempts a
			JOIN releases r ON r.id = a.release_id AND r.created_at = a.release_created_at
			JOIN versions v ON v.id = a.version_id AND v.created_at = a.version_created_at
			JOIN slots s ON s.version_id = v.id WHERE s.id = ? AND r.id = ? AND a.state = 'abandoned')`, slotID, releaseID).Scan(&abandoned)
	return abandoned, err
}

// passOverOpenTx passes over a Release that is still judged or held.
func passOverOpenTx(tx *sql.Tx, releaseID int64, by domain.Actor) error {
	_, err := tx.Exec(`UPDATE releases SET state = 'passed_over', hold_until = NULL, updated_at = ?, updated_by = ?
			WHERE id = ? AND state IN ('judged', 'held')`, database.FormatTime(time.Now()), actorText(by), releaseID)
	return err
}

// passOverHeldReleaseTx passes over a Release that is held.
func passOverHeldReleaseTx(tx *sql.Tx, releaseID int64, by domain.Actor) error {
	_, err := tx.Exec(`UPDATE releases SET state = 'passed_over', hold_until = NULL, updated_at = ?, updated_by = ?
			WHERE id = ? AND state = 'held'`, database.FormatTime(time.Now()), actorText(by), releaseID)
	return err
}

// markPickedTx marks a Release chosen or held for its Slots. The Slots it
// fills are added to the verdict's pick_slot_ids, which the Download reads;
// Slots of another Version picked for the same Release stay listed.
func markPickedTx(tx *sql.Tx, releaseID int64, state string, until *time.Time, slotIDs []int64, by domain.Actor) error {
	_, err := tx.Exec(`UPDATE releases SET state = ?, hold_until = ?,
		verdict = json_set(COALESCE(verdict, '{}'), '$.pick_slot_ids', (SELECT json_group_array(value) FROM (
			SELECT value FROM json_each(COALESCE(json_extract(verdict, '$.pick_slot_ids'), '[]')) UNION SELECT value FROM json_each(?)))),
		matched_slot_ids = (SELECT json_group_array(value) FROM (SELECT value FROM json_each(matched_slot_ids) UNION SELECT value FROM json_each(?))),
		updated_at = ?, updated_by = ? WHERE id = ?`,
		state, timeOrNil(until), jsonText(slotIDs), jsonText(slotIDs), database.FormatTime(time.Now()), actorText(by), releaseID)
	return err
}

// slotFilter narrows a Title's Slots by one column: cond is the SQL (using
// the aliases s for the Slot and i for the Item) and id its argument.
type slotFilter struct {
	cond string
	id   int64
}

// latestSearchJobsSQL is the query of latestSearchJobs; slotFilterSQL narrows
// the title's Slots.
//
// Each part starts from the releases or the jobs and checks the title's
// Slots (ts) from there. Joined the other way round, SQLite reads every
// Release again for each Slot of the title (matched_slot_ids is JSON, so no
// index leads from a Slot to its Releases), which takes minutes for a long
// show. The releases_job index holds every releases column read here.
//
// Jobs are found through jobs_subject. CROSS JOIN keeps the title's Slots
// outside, and the + drops the column's type, which the index needs.
func latestSearchJobsSQL(slotFilterSQL string) string {
	return `WITH ts AS MATERIALIZED (
			SELECT s.id AS id, s.version_id AS version_id, i.part_id AS part_id FROM slots s JOIN items i ON i.id = s.item_id
			WHERE i.title_id = ?` + slotFilterSQL + `)
	SELECT max(job_id) FROM (
		SELECT j.value AS slot, r.job_id AS job_id FROM releases r JOIN json_each(r.matched_slot_ids) j
			WHERE r.job_id IS NOT NULL AND r.found_by != 'feed' AND j.value IN (SELECT id FROM ts)
		UNION ALL
		SELECT ts.id, jb.id FROM ts CROSS JOIN jobs jb ON json_extract(jb.subject, '$.id') = +ts.id
			WHERE jb.kind = ? AND json_extract(jb.subject, '$.type') = 'slot'
			AND EXISTS (SELECT 1 FROM releases r WHERE r.job_id = jb.id)
		UNION ALL
		SELECT ts.id, jb.id FROM ts CROSS JOIN jobs jb ON json_extract(jb.subject, '$.id') = +ts.part_id
			AND ts.version_id = json_extract(jb.params, '$.version_id')
			WHERE jb.kind IN (?, ?) AND json_extract(jb.subject, '$.type') = 'part'
			AND EXISTS (SELECT 1 FROM releases r WHERE r.job_id = jb.id)
	) GROUP BY slot`
}

// latestSearchJobs lists the newest search Job of each Slot of a Title: one
// whose Releases matched the Slot, or a search of the Slot itself, so Releases
// that matched no Title are listed too.
func latestSearchJobs(ctx context.Context, db *sql.DB, titleID int64, filters []slotFilter) ([]any, error) {
	slotFilterSQL := ""
	var slotArg []any
	for _, f := range filters {
		slotFilterSQL += f.cond
		slotArg = append(slotArg, f.id)
	}
	args := append(append([]any{titleID}, slotArg...), jobs.KindSearchSlot, jobs.KindSearchSeason, jobs.KindSearchAlbum)
	rows, err := db.QueryContext(ctx, latestSearchJobsSQL(slotFilterSQL), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var jobIDs []any
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		jobIDs = append(jobIDs, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return jobIDs, nil
}

// filteredSlots lists the Title's Slots the filters keep.
func filteredSlots(ctx context.Context, db *sql.DB, titleID int64, filters []slotFilter) ([]int64, error) {
	q, args := "SELECT s.id FROM slots s JOIN items i ON i.id = s.item_id WHERE i.title_id = ?", []any{titleID}
	for _, f := range filters {
		q += f.cond
		args = append(args, f.id)
	}
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []int64{-1} // none kept still narrows the list
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// releasesOfJobs counts the Releases the Jobs found and returns one page of
// them: winners first, then passed over, then refused. With onlySlots (one
// episode asked for), Releases matched only to other Slots are left out;
// ones matched to none stay. A sourceID other than 0 keeps only that Source's.
func releasesOfJobs(ctx context.Context, db *sql.DB, jobIDs []any, onlySlots []int64, sourceID int64, limit, offset int) ([]domain.Release, int, error) {
	in, args := ofJobsSQL(jobIDs, onlySlots)
	if sourceID != 0 {
		in += " AND source_id = ?"
		args = append(args, sourceID)
	}
	var total int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM releases WHERE "+in, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rels, err := database.Select[domain.Release](ctx, db, "releases", in+` ORDER BY CASE state WHEN 'chosen' THEN 0 WHEN 'held' THEN 1
			WHEN 'judged' THEN 2 WHEN 'passed_over' THEN 3 WHEN 'turned_down' THEN 5 ELSE 4 END,
			COALESCE(json_extract(verdict, '$.rank'), 9999), id LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	return rels, total, err
}

// ReleaseSource is a Source that found Releases in a list.
type ReleaseSource struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// sourcesOfJobs lists the Sources of all the Releases releasesOfJobs pages
// through, by name.
func sourcesOfJobs(ctx context.Context, db *sql.DB, jobIDs []any, onlySlots []int64) ([]ReleaseSource, error) {
	in, args := ofJobsSQL(jobIDs, onlySlots)
	rows, err := db.QueryContext(ctx, "SELECT id, name FROM sources WHERE id IN (SELECT source_id FROM releases WHERE "+in+") ORDER BY name COLLATE NOCASE, id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ReleaseSource{}
	for rows.Next() {
		var x ReleaseSource
		if err := rows.Scan(&x.ID, &x.Name); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// ofJobsSQL is the condition for the Releases the Jobs found, and its arguments.
func ofJobsSQL(jobIDs []any, onlySlots []int64) (string, []any) {
	in := "job_id IN (" + strings.TrimSuffix(strings.Repeat("?,", len(jobIDs)), ",") + ")"
	args := append([]any{}, jobIDs...)
	if len(onlySlots) > 0 {
		in += " AND (COALESCE(json_array_length(matched_slot_ids), 0) = 0 OR EXISTS (SELECT 1 FROM json_each(matched_slot_ids) WHERE value IN (" +
			strings.TrimSuffix(strings.Repeat("?,", len(onlySlots)), ",") + ")))"
		for _, id := range onlySlots {
			args = append(args, id)
		}
	}
	return in, args
}

// runningSearchJobs lists the ids of the queued or running search Jobs of a Title.
func runningSearchJobs(ctx context.Context, db *sql.DB, titleID int64) []int64 {
	js, err := database.Select[domain.Job](ctx, db, "jobs", `state IN ('queued', 'running') AND (
		kind = ? AND json_extract(subject, '$.type') = 'slot'
			AND json_extract(subject, '$.id') IN (SELECT s.id FROM slots s JOIN items i ON i.id = s.item_id WHERE i.title_id = ?)
		OR kind IN (?, ?) AND json_extract(subject, '$.type') = 'part' AND json_extract(subject, '$.id') IN (SELECT id FROM parts WHERE title_id = ?)) ORDER BY id`,
		jobs.KindSearchSlot, titleID, jobs.KindSearchSeason, jobs.KindSearchAlbum, titleID)
	running := []int64{}
	if err == nil {
		for _, j := range js {
			running = append(running, j.ID)
		}
	}
	return running
}

var searchKinds = []any{jobs.KindSearchSlot, jobs.KindSearchMissing, jobs.KindFeedCheck, jobs.KindSearchSeason, jobs.KindSearchAlbum}

// searchJobs lists the search Jobs queued or running, oldest first, and the
// newest finished ones up to limit.
func searchJobs(ctx context.Context, db *sql.DB, limit int) (running, recent []domain.Job, err error) {
	kinds := "kind IN (?, ?, ?, ?, ?)"
	running, err = database.Select[domain.Job](ctx, db, "jobs", kinds+" AND state IN ('queued', 'running') ORDER BY id LIMIT 100", searchKinds...)
	if err != nil {
		return nil, nil, err
	}
	recent, err = database.Select[domain.Job](ctx, db, "jobs", kinds+" AND state IN ('done', 'failed') AND ended_at IS NOT NULL ORDER BY ended_at DESC, id DESC LIMIT ?",
		append(searchKinds, limit)...)
	return running, recent, err
}

// releaseName is the name of a Release, "" when it is gone.
func releaseName(ctx context.Context, q database.Querier, id int64) string {
	var name string
	_ = q.QueryRowContext(ctx, "SELECT name FROM releases WHERE id = ?", id).Scan(&name)
	return name
}

// packFetchingItems lists the episode Items of a show held by a season pack
// still fetched a few episodes at a time, switched on or not.
func packFetchingItems(ctx context.Context, db *sql.DB, titleID int64) (map[int64]bool, error) {
	rows, err := db.QueryContext(ctx, `SELECT DISTINCT it.value FROM downloads d, json_each(d.pack_files) f, json_each(json_extract(f.value, '$.items')) it
		JOIN items i ON i.id = it.value WHERE json_array_length(d.pack_files) > 0
		AND d.state IN ('sent', 'queued', 'downloading', 'stalled', 'paused', 'finished', 'seeding') AND i.title_id = ?`, titleID)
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

// freeStuckChoiceTx puts a stuck chosen Slot back to wanted so a Release can
// be chosen for it by hand. A Download still active for the Slot keeps it. It
// reports whether the Slot was freed.
func freeStuckChoiceTx(ctx context.Context, tx *sql.Tx, slotID int64, by domain.Actor) (bool, error) {
	var sl mediafiles.Slot
	if err := database.Get(ctx, tx, "slots", slotID, &sl); err != nil {
		return false, err
	}
	if !StuckChoice(sl, time.Now()) {
		return false, nil
	}
	var n int
	if err := tx.QueryRow(`SELECT count(*) FROM downloads WHERE state IN ('sent', 'queued', 'downloading', 'stalled', 'paused')
		AND EXISTS (SELECT 1 FROM json_each(slot_ids) WHERE value = ?)`, slotID).Scan(&n); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	if n > 0 {
		return false, nil
	}
	// A send of the old Release still waiting for an answer is abandoned, so a
	// late answer never fills the Slot and the Downloader is not held by it.
	if sl.ChosenReleaseID != nil {
		actor, err := json.Marshal(by)
		if err != nil {
			return false, err
		}
		if _, err := tx.Exec(`UPDATE downloader_attempts SET state = 'abandoned', abandoned_by = ?, updated_at = ? WHERE state = 'pending' AND release_id = ?
			AND EXISTS (SELECT 1 FROM json_each(slot_snapshots) j WHERE json_extract(j.value, '$.id') = ?)`,
			string(actor), time.Now().UTC().Format(time.RFC3339Nano), *sl.ChosenReleaseID, slotID); err != nil {
			return false, err
		}
	}
	if _, err := tx.Exec("UPDATE slots SET chosen_release_id = NULL WHERE id = ? AND state = 'chosen'", slotID); err != nil {
		return false, err
	}
	if err := mediafiles.MoveSlotTx(tx, slotID, mediafiles.SlotWanted, "", by); err != nil {
		return false, err
	}
	return true, nil
}

// LastSearch is the newest finished search of a Title (or of its filtered
// Slots), so a screen with no Releases can tell "never searched" from
// "searched and found nothing" and from "Sources sent only other titles".
type LastSearch struct {
	At        *time.Time `json:"at,omitempty"`
	Failed    bool       `json:"failed"`
	Found     int        `json:"found"`
	Dropped   int        `json:"dropped"`
	DroppedBy []string   `json:"dropped_sources,omitempty"`
}

// lastSearchWhere picks the Job lastSearch reads.
func lastSearchWhere(slotFilterSQL string) string {
	return `state IN ('done', 'failed') AND id = (
		WITH ts AS MATERIALIZED (SELECT s.id AS id, i.part_id AS part_id FROM slots s JOIN items i ON i.id = s.item_id WHERE i.title_id = ?` + slotFilterSQL + `)
		SELECT max(id) FROM (
			SELECT jb.id FROM ts CROSS JOIN jobs jb ON json_extract(jb.subject, '$.id') = +ts.id
				WHERE jb.kind = ? AND jb.state IN ('done', 'failed') AND json_extract(jb.subject, '$.type') = 'slot'
			UNION ALL
			SELECT jb.id FROM ts CROSS JOIN jobs jb ON json_extract(jb.subject, '$.id') = +ts.part_id
				WHERE jb.kind IN (?, ?) AND jb.state IN ('done', 'failed') AND json_extract(jb.subject, '$.type') = 'part'))`
}

// lastSearch reads the newest finished search Job of the Title's Slots or
// parts; nil when there is none.
func lastSearch(ctx context.Context, db *sql.DB, titleID int64, filters []slotFilter) *LastSearch {
	slotFilterSQL := ""
	var slotArg []any
	for _, f := range filters {
		slotFilterSQL += f.cond
		slotArg = append(slotArg, f.id)
	}
	args := append(append([]any{titleID}, slotArg...), jobs.KindSearchSlot, jobs.KindSearchSeason, jobs.KindSearchAlbum)
	js, err := database.Select[domain.Job](ctx, db, "jobs", lastSearchWhere(slotFilterSQL), args...)
	if err != nil || len(js) == 0 {
		return nil
	}
	j := js[0]
	if j.Result["skipped"] != nil {
		return nil
	}
	out := &LastSearch{At: j.EndedAt, Failed: j.State == "failed"}
	if n, ok := j.Result["releases"].(float64); ok {
		out.Found = int(n)
	}
	if n, ok := j.Result["dropped"].(float64); ok {
		out.Dropped = int(n)
	}
	if xs, ok := j.Result["dropped_sources"].([]any); ok {
		for _, x := range xs {
			if name, ok := x.(string); ok {
				out.DroppedBy = append(out.DroppedBy, name)
			}
		}
	}
	return out
}

// rulesChangedSince says whether the Pick rules behind the listed searches
// changed after the oldest of them: a rule set was saved since, or a Version
// now uses other Pick rules than the one its search judged with. Other
// Version edits (a grab, a folder move) do not count.
func rulesChangedSince(ctx context.Context, db *sql.DB, titleID int64, jobIDs []any) bool {
	in := strings.TrimSuffix(strings.Repeat("?,", len(jobIDs)), ",")
	var changed bool
	args := append(append(append([]any{}, jobIDs...), titleID), jobIDs...)
	err := db.QueryRowContext(ctx, `WITH s AS (SELECT min(created_at) AS at FROM jobs WHERE id IN (`+in+`))
		SELECT EXISTS (SELECT 1 FROM versions v JOIN pick_rules p ON p.id = v.pick_rules_id, s
			WHERE v.title_id = ? AND p.updated_at > s.at)
		OR EXISTS (SELECT 1 FROM jobs j JOIN versions v ON v.id = json_extract(j.result, '$.version_id')
			WHERE j.id IN (`+in+`) AND json_extract(j.result, '$.pick_rules_id') IS NOT NULL
			AND v.pick_rules_id != json_extract(j.result, '$.pick_rules_id'))`, args...).Scan(&changed)
	return err == nil && changed
}

// ReleasesOfJobs lists up to 1000 Releases the Jobs found, best first, as
// the app's hand search list orders them. Non-empty onlySlots leaves out
// Releases matched only to other Slots.
func ReleasesOfJobs(ctx context.Context, db *sql.DB, jobIDs, onlySlots []int64) ([]domain.Release, error) {
	if len(jobIDs) == 0 {
		return nil, nil
	}
	ids := make([]any, len(jobIDs))
	for i, id := range jobIDs {
		ids[i] = id
	}
	rels, _, err := releasesOfJobs(ctx, db, ids, onlySlots, 0, 1000, 0)
	return rels, err
}

// SourceNames maps each Source id to its name.
func SourceNames(ctx context.Context, db *sql.DB, ids []int64) (map[int64]string, error) {
	out := map[int64]string{}
	if len(ids) == 0 {
		return out, nil
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := db.QueryContext(ctx, "SELECT id, name FROM sources WHERE id IN ("+strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")+")", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = name
	}
	return out, rows.Err()
}
