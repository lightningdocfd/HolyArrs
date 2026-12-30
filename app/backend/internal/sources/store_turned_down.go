package sources

import (
	"context"
	"database/sql"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// refusedContent says a failed download was ended for what it held, or by a
// person, so its name stays refused on every protocol. SABnzbd translates its
// reasons: one not known here counts as a failed transfer, and the other
// download's files get the same fake and dangerous checks.
func refusedContent(why string) bool {
	for _, p := range []string{"fake files", "dangerous files", "marked failed", "the Downloader says Marked bad", "the Downloader says Deleted in NZBGet by hand"} {
		if strings.HasPrefix(why, p) {
			return true
		}
	}
	return strings.Contains(strings.ToLower(why), "unwanted ext")
}

// turnedDownNamesSQL reads the turned-down Releases of the given Slots in one
// scan of the releases_turned_down partial index, which only the exact index
// condition reaches. A list of Slots in the verdict narrows the Release to
// those. No DISTINCT: it makes SQLite leave the index.
const turnedDownNamesSQL = `SELECT j.value, r.id, r.name, COALESCE(r.info_hash, ''), r.protocol, COALESCE(json_extract(r.verdict, '$.turned_down_reason'), '')
	FROM releases r
	JOIN json_each(COALESCE(json_extract(r.verdict, '$.turned_down_slot_ids'), r.matched_slot_ids)) j
	WHERE (r.state = 'turned_down' OR json_extract(r.verdict, '$.turned_down_slot_ids') IS NOT NULL)
	AND j.value IN (SELECT value FROM json_each(?))`

// turnedDownNames lists, for each Slot, the names and info hashes of Releases
// turned down for it, whole or for it alone. One whose download failed counts
// for its own protocol only, unless what it held was refused (refusedContent).
func turnedDownNames(ctx context.Context, db *sql.DB, slotIDs []int64) (map[int64][]string, error) {
	rows, err := db.QueryContext(ctx, turnedDownNamesSQL, jsonText(slotIDs))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[int64][]string, len(slotIDs))
	seen := map[[2]int64]bool{}
	for rows.Next() {
		var slotID, releaseID int64
		var n, h, protocol, why string
		if err := rows.Scan(&slotID, &releaseID, &n, &h, &protocol, &why); err != nil {
			return nil, err
		}
		k := [2]int64{slotID, releaseID}
		if seen[k] {
			continue // the Release lists the Slot twice
		}
		seen[k] = true
		if why, failed := strings.CutPrefix(why, "the download failed: "); failed && !refusedContent(why) {
			n = mediafiles.FailedOn(protocol, n)
		}
		out[slotID] = append(out[slotID], n)
		if h != "" {
			out[slotID] = append(out[slotID], h)
		}
	}
	return out, rows.Err()
}

// turnedDown lists names and info hashes turned down for the Slot.
func (s *Searcher) turnedDown(ctx context.Context, slotID int64) ([]string, error) {
	names, err := turnedDownNames(ctx, s.Store.Read(), []int64{slotID})
	return mediafiles.TurnedDownKeys(names[slotID]), err
}

// turnedDownFor answers turnedDown for the Slots of one search. All of them
// are read together the first time one is asked for, so a search that matches
// nothing reads nothing. A Slot not named, or a failed read, is asked alone.
func (s *Searcher) turnedDownFor(ctx context.Context, slotIDs []int64) func(int64) []string {
	var turned map[int64][]string
	return func(slotID int64) []string {
		if turned == nil {
			turned = make(map[int64][]string, len(slotIDs))
			if names, err := turnedDownNames(ctx, s.Store.Read(), slotIDs); err == nil {
				for _, id := range slotIDs {
					turned[id] = mediafiles.TurnedDownKeys(names[id])
				}
			}
		}
		l, ok := turned[slotID]
		if !ok {
			l, _ = s.turnedDown(ctx, slotID)
			turned[slotID] = l
		}
		return l
	}
}
