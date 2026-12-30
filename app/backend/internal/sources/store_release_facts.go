package sources

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// ReleaseFacts is what the old apps' History and hooks tell of a Release.
type ReleaseFacts struct {
	Name        string
	Size        int64
	Protocol    string
	PublishedAt string // empty when unknown
	InfoHash    string // empty when unknown
	SourceName  string
	InfoURL     string // the release's page on its Source, http(s) only; empty when unknown
	// FromSource is false when the Release's Source is gone.
	FromSource bool
}

// ReleaseFactsOf reads the facts of these Releases, by id. It returns the
// rows read so far along with any error, so a caller that only wants what it
// can get may ignore the error.
func ReleaseFactsOf(ctx context.Context, q database.Lister, ids []int64) (map[int64]ReleaseFacts, error) {
	out := map[int64]ReleaseFacts{}
	if len(ids) == 0 {
		return out, nil
	}
	in, err := json.Marshal(ids)
	if err != nil {
		return out, err
	}
	rows, err := q.QueryContext(ctx, `SELECT r.id, r.name, r.size, r.protocol, COALESCE(r.published_at, ''), COALESCE(r.info_hash, ''),
		COALESCE(s.name, ''), s.id IS NOT NULL, COALESCE(json_extract(r.parsed, '$.info_url'), '')
		FROM releases r LEFT JOIN sources s ON s.id = r.source_id WHERE r.id IN (SELECT value FROM json_each(?))`, string(in))
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var f ReleaseFacts
		if err := rows.Scan(&id, &f.Name, &f.Size, &f.Protocol, &f.PublishedAt, &f.InfoHash, &f.SourceName, &f.FromSource, &f.InfoURL); err != nil {
			return out, err
		}
		f.InfoURL = webLink(f.InfoURL)
		out[id] = f
	}
	return out, rows.Err()
}

// DownloadReleaseSQL lets the send journal and active downloads read the
// same release details in a single snapshot.
const DownloadReleaseSQL = `SELECT id, created_at, name, size FROM releases`

// listingKey names a listing that carries no info hash.
type listingKey struct {
	sourceID int64
	name     string
	size     int64
}

// listingKeys reads the listings these Releases came from.
func listingKeys(ctx context.Context, q database.Lister, ids []int64) map[listingKey]bool {
	out := map[listingKey]bool{}
	in, _ := json.Marshal(ids)
	rows, err := q.QueryContext(ctx, `SELECT source_id, name, size FROM releases WHERE id IN (SELECT value FROM json_each(?))`, string(in))
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var k listingKey
		if rows.Scan(&k.sourceID, &k.name, &k.size) == nil {
			out[k] = true
		}
	}
	return out
}

// LearnInfoHashTx keeps the info hash a send read from the torrent of a Release
// whose listing came without one.
func LearnInfoHashTx(tx *sql.Tx, releaseID int64, hash string) error {
	_, err := tx.Exec("UPDATE releases SET info_hash = ? WHERE id = ? AND COALESCE(info_hash, '') = ''", strings.ToLower(hash), releaseID)
	return err
}

// AlsoMatchesTx notes that a Release also fills these Slots, which joined its
// Download, and its torrent's info hash when the listing came without one.
func AlsoMatchesTx(tx *sql.Tx, releaseID int64, slotIDs []int64, hash string) error {
	if _, err := tx.Exec(`UPDATE releases SET matched_slot_ids = (SELECT json_group_array(value) FROM (
		SELECT value FROM json_each(matched_slot_ids) UNION SELECT value FROM json_each(?))) WHERE id = ?`, jsonText(slotIDs), releaseID); err != nil {
		return err
	}
	return LearnInfoHashTx(tx, releaseID, hash)
}

// OtherListingsTx names the other listings of a torrent that matched one of
// these Slots.
func OtherListingsTx(tx *sql.Tx, hash, name string, slotIDs []int64) ([]string, error) {
	rows, err := tx.Query(`SELECT DISTINCT name FROM releases WHERE lower(info_hash) = lower(?) AND name <> ?
		AND EXISTS (SELECT 1 FROM json_each(matched_slot_ids) WHERE value IN (SELECT value FROM json_each(?)))`, hash, name, jsonText(slotIDs))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// learnedHashes lists the info hashes, in lower case, stored for a listing that
// carries none itself (see LearnInfoHashTx).
func learnedHashes(ctx context.Context, q database.Lister, k listingKey) []string {
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT lower(info_hash) FROM releases WHERE source_id = ? AND name = ? AND size = ? AND info_hash <> ''`,
		k.sourceID, k.name, k.size)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var h string
		if rows.Scan(&h) == nil {
			out = append(out, h)
		}
	}
	return out
}

// heldReleases reads those of the Releases that are held, oldest first.
func heldReleases(ctx context.Context, q database.Lister, ids []int64) ([]domain.Release, error) {
	return database.Select[domain.Release](ctx, q, "releases", "state = 'held' AND id IN (SELECT value FROM json_each(?)) ORDER BY id", jsonText(ids))
}

// foundByOtherYear says a search under another year found this name on the
// Source before.
func foundByOtherYear(ctx context.Context, q database.Querier, sourceID int64, name string) bool {
	var one int
	return q.QueryRowContext(ctx, `SELECT 1 FROM releases WHERE source_id = ? AND name = ?
		AND json_extract(parsed, '$.`+otherYearKey+`') = 1 LIMIT 1`, sourceID, name).Scan(&one) == nil
}

// updateFlagsTx keeps the indexer flags a stored Release was judged with, so
// the File imported from it scores the same: a site can start or end a
// freeleech between two reads of its feed.
func updateFlagsTx(tx *sql.Tx, releaseID int64, it Item) error {
	marks := map[string]any{mediafiles.SourceFlagsKey: nil, freeleechKey: nil, doubleUploadKey: nil}
	if len(it.Flags) > 0 {
		marks[mediafiles.SourceFlagsKey] = it.Flags
	}
	if it.Freeleech {
		marks[freeleechKey] = true
	}
	if it.DoubleUpload {
		marks[doubleUploadKey] = true
	}
	_, err := tx.Exec("UPDATE releases SET parsed = json_patch(parsed, json(?)) WHERE id = ?", jsonText(marks), releaseID)
	return err
}
