package downloads

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

func spaceSettings(ctx context.Context, db *sql.DB) (SpaceSettings, error) {
	defaults := SpaceSettings{Percent: 160, Paths: map[int64]SpacePaths{}}
	c := defaults
	raw, found, err := database.SettingFound(ctx, db, "links", "unpack_space")
	if err == nil && found {
		// A malformed saved value must still let the owner reopen Settings.
		if json.Unmarshal([]byte(raw), &c) != nil || !c.valid() {
			return SpaceSettings{Percent: defaults.Percent, Paths: map[int64]SpacePaths{}}, nil
		}
	}
	return c, err
}

// One snapshot covers both sides of the transaction that settles a send.
func spaceRows(ctx context.Context, db *sql.DB) ([]spaceRow, error) {
	rows, err := db.QueryContext(ctx, `SELECT d.id,d.external_id,d.downloader_id,r.id,r.name,r.size,d.progress,d.state,
 coalesce(d.finished_at,''),p.paused_at IS NOT NULL,dl.protocol,dl.path_map,coalesce(json_extract(d.slot_ids,'$[0]'),0),d.files_seen
 FROM downloads d JOIN (`+sources.DownloadReleaseSQL+`) r ON r.id=d.release_id JOIN downloaders dl ON dl.id=d.downloader_id
 LEFT JOIN download_space_pauses p ON p.download_id=d.id AND p.external_id=d.external_id
 WHERE d.state IN (`+activeStates+`) OR (d.state IN ('finished','seeding') AND d.id IN (`+mediafiles.ActiveDownloadIDsSQL+`))
 UNION ALL SELECT 0,'',a.downloader_id,r.id,r.name,r.size,0,'pending','',0,dl.protocol,dl.path_map,a.slot_id,'[]'
 FROM downloader_attempts a JOIN (`+sources.DownloadReleaseSQL+`) r ON r.id=a.release_id AND r.created_at=a.release_created_at
 JOIN downloaders dl ON dl.id=a.downloader_id WHERE a.state='pending' ORDER BY 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []spaceRow
	for rows.Next() {
		var r spaceRow
		var paths, seen string
		if err := rows.Scan(&r.id, &r.external, &r.client, &r.release, &r.name, &r.size, &r.progress, &r.state, &r.finished, &r.owned, &r.protocol, &paths, &r.slot, &seen); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(paths), &r.maps); err != nil {
			return nil, err
		}
		var files []File
		if json.Unmarshal([]byte(seen), &files) == nil {
			r.packed = packedOnly(files)
			r.media = hasMedia(files)
		}
		result = append(result, r)
	}
	return result, rows.Err()
}

func (m *Manager) markSpacePause(ctx context.Context, r spaceRow, on bool) error {
	return m.Store.WriteBookkeeping(ctx, func(tx *sql.Tx) error {
		if !on {
			_, err := tx.Exec("DELETE FROM download_space_pauses WHERE download_id=? AND external_id=?", r.id, r.external)
			return err
		}
		_, err := tx.Exec("INSERT OR REPLACE INTO download_space_pauses(download_id,external_id,paused_at) VALUES(?,?,?)", r.id, r.external, database.FormatTime(time.Now()))
		return err
	})
}

func (m *Manager) spaceWaits(ctx context.Context) []spaceNotice {
	m.diskSpace.mu.Lock()
	out := append([]spaceNotice{}, m.diskSpace.notices...)
	m.diskSpace.mu.Unlock()
	results, _ := jobs.LiveResults(ctx, m.Store.Read(), KindGrab)
	for _, raw := range results {
		var result struct {
			Wait *spaceNotice `json:"space_wait"`
		}
		if json.Unmarshal(raw, &result) == nil && result.Wait != nil {
			out = append(out, *result.Wait)
		}
	}
	return append(out, m.siteWaits(ctx)...)
}

// siteWaits are the Releases whose grab waits for their site's card.
func (m *Manager) siteWaits(ctx context.Context) []spaceNotice {
	var out []spaceNotice
	for id, why := range jobs.LiveNotes(ctx, m.Store.Read(), KindGrab, "release_id", "site_wait") {
		var rel domain.Release
		if database.Get(ctx, m.Store.Read(), "releases", id, &rel) == nil {
			out = append(out, spaceNotice{Name: rel.Name, Why: why})
		}
	}
	slices.SortFunc(out, func(a, b spaceNotice) int { return strings.Compare(a.Name, b.Name) })
	return out
}

func (m *Manager) manualSpace(ctx context.Context, id, client int64, external string) error {
	m.diskSpace.controls.Lock()
	defer m.diskSpace.controls.Unlock()
	return m.Store.WriteBookkeeping(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`DELETE FROM download_space_pauses WHERE download_id=? OR download_id IN
 (SELECT id FROM downloads WHERE downloader_id=? AND (?='' OR external_id=?))`, id, client, external, external)
		return err
	})
}

// Avoid reading the queue when the feature is off, unless a previous run
// still owns pauses that must be released.
func (m *Manager) hasSpacePauses(ctx context.Context) bool {
	var id int64
	return m.Store.Read().QueryRowContext(ctx, "SELECT download_id FROM download_space_pauses LIMIT 1").Scan(&id) == nil
}

func (m *Manager) stillOwned(ctx context.Context, r spaceRow) bool {
	var id int64
	return m.Store.Read().QueryRowContext(ctx, "SELECT download_id FROM download_space_pauses WHERE download_id=? AND external_id=?", r.id, r.external).Scan(&id) == nil
}
