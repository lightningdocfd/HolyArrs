package mediaservers

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// watchGroup and watchKey hold the owner's "Read watch history" switch
// ("on"; anything else is off).
const watchGroup, watchKey = "links", "watch_history"

// watchReadKey starts the settings that keep when each media server's watch
// history was last read whole (the server's id follows it; "" for not since
// it was turned on). A pass that matches nothing in the Library leaves no
// rows, so the rows alone cannot say a read happened.
const watchReadKey = "watch_history_read:"

// WatchHistoryOn says whether the owner turned watch history on.
func WatchHistoryOn(ctx context.Context, q database.Querier) bool {
	return database.SettingOr(ctx, q, watchGroup, watchKey, "") == "on"
}

// SetWatchHistory turns watch history on or off; off deletes every row
// in the same step.
func SetWatchHistory(ctx context.Context, s *database.Store, on bool, by domain.Actor) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		v := "off"
		if on {
			v = "on"
		}
		if err := database.PutSetting(tx, watchGroup, watchKey, v, by, time.Now().UTC()); err != nil {
			return err
		}
		if on {
			return nil
		}
		if _, err := tx.Exec("DELETE FROM watch_state"); err != nil {
			return err
		}
		if _, err := tx.Exec("DELETE FROM trakt_watch_state"); err != nil {
			return err
		}
		if _, err := tx.Exec("DELETE FROM simkl_watch_state"); err != nil {
			return err
		}
		// Every Simkl read is forgotten too, so turning it back on reads again.
		if err := database.PutSetting(tx, watchGroup, simklSeenKey, "", by, time.Now().UTC()); err != nil {
			return err
		}
		var read []string
		if err := database.EachSetting(ctx, tx, watchGroup, func(k, _ string) {
			if strings.HasPrefix(k, watchReadKey) || strings.HasPrefix(k, watchMarkKey) {
				read = append(read, k)
			}
		}); err != nil {
			return err
		}
		for _, k := range read {
			if err := database.PutSetting(tx, watchGroup, k, "", by, time.Now().UTC()); err != nil {
				return err
			}
		}
		return nil
	})
}

// forgetWatchRead forgets how far and when a server's watch history was read,
// so a server at a new address, or a new one that gets its id, counts as never
// read.
func forgetWatchRead(ctx context.Context, tx *sql.Tx, serverID int64) error {
	for _, k := range []string{watchMarkKey, watchReadKey} {
		if err := database.PutSetting(tx, watchGroup, k+strconv.FormatInt(serverID, 10), "", domain.System, time.Now().UTC()); err != nil {
			return err
		}
	}
	return raiseMatchGen(ctx, tx) // a read going on now saves nothing
}

// forgetWatchIfMoved does that for a server with a new address: it may be
// another server.
func forgetWatchIfMoved(ctx context.Context, tx *sql.Tx, old, m domain.MediaServer) error {
	if m.URL == old.URL {
		return nil
	}
	return forgetWatchRead(ctx, tx, m.ID)
}

// watchStale is how old a media server's last whole watch history read may
// be before clean-up rules stop trusting it. It is read every half hour, so
// this lets a server or this app be off for a day.
const watchStale = 48 * time.Hour

// watchHistoryOld says why the watch history is too old to judge on, or ""
// when it is not: a media server HolyArrs reads it from has no read newer than
// limit, or there is no such server. One that is switched off or only told to
// refresh is never read (ReadWatchHistory), so waiting for it would never end.
func watchHistoryOld(ctx context.Context, q watchReader, now time.Time, limit time.Duration) (string, error) {
	ms, err := enabledServers(ctx, q)
	if err != nil {
		return "", err
	}
	why := "there is no media server to read it from"
	for _, m := range ms {
		if refreshOnly(m) {
			continue
		}
		at, err := time.Parse(database.TimeLayout, database.SettingOr(ctx, q, watchGroup, watchReadKey+strconv.FormatInt(m.ID, 10), ""))
		if err != nil {
			return m.Name + " has not been read yet", nil
		}
		if now.Sub(at) > limit {
			return fmt.Sprintf("%s has not been read for %d hours", m.Name, int(limit.Hours())), nil
		}
		why = ""
	}
	return why, nil
}

// watchRow is one thing one account watched.
type watchRow struct {
	account, name   string
	title           int64
	kind            string
	season, episode int
	plays           int
	last            *time.Time
}

// replaceWatchState swaps one server's rows for a whole pass, unless the
// owner turned watch history off while it was read.
func replaceWatchState(ctx context.Context, s *database.Store, serverID int64, rows []watchRow, at time.Time) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		if !keepWatchTx(ctx, tx) {
			return nil
		}
		return replaceWatchRows(tx, serverID, rows, at)
	})
}

// replaceWatchRows swaps one server's rows in tx.
func replaceWatchRows(tx *sql.Tx, serverID int64, rows []watchRow, at time.Time) error {
	if _, err := tx.Exec("DELETE FROM watch_state WHERE media_server_id = ?", serverID); err != nil {
		return err
	}
	return addWatchRows(tx, serverID, rows, at)
}

// addWatchRows adds plays to one server's rows and notes the read.
func addWatchRows(tx *sql.Tx, serverID int64, rows []watchRow, at time.Time) error {
	readAt := database.FormatTime(at)
	if err := database.PutSetting(tx, watchGroup, watchReadKey+strconv.FormatInt(serverID, 10), readAt, domain.System, at); err != nil {
		return err
	}
	st, err := tx.Prepare(`INSERT INTO watch_state(media_server_id, account_key, account_name, title_id, kind, season, episode, plays, last_watched_at, read_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(media_server_id, account_key, title_id, season, episode) DO UPDATE SET plays = plays + excluded.plays,
		account_name = excluded.account_name, read_at = excluded.read_at,
		last_watched_at = nullif(max(coalesce(last_watched_at, ''), coalesce(excluded.last_watched_at, '')), '')`)
	if err != nil {
		return err
	}
	defer st.Close()
	for _, r := range rows {
		var last any
		if r.last != nil {
			last = database.FormatTime(*r.last)
		}
		if _, err := st.Exec(serverID, r.account, r.name, r.title, r.kind, r.season, r.episode, r.plays, last, readAt); err != nil {
			return err
		}
	}
	return nil
}

// watchedOfTitle are a show's episodes anyone watched on one server.
func watchedOfTitle(ctx context.Context, q database.Lister, server, title int64) ([][2]int, error) {
	rows, err := q.QueryContext(ctx, "SELECT season, episode FROM watch_state WHERE media_server_id = ? AND title_id = ? AND kind = 'episode'", server, title)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out [][2]int
	for rows.Next() {
		var n [2]int
		if err := rows.Scan(&n[0], &n[1]); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// watchRowCount is how many rows one server's last kept pass left.
func watchRowCount(ctx context.Context, q database.Querier, serverID int64) (int, error) {
	at, err := database.Setting(ctx, q, watchGroup, watchReadKey+strconv.FormatInt(serverID, 10))
	if err != nil || at == "" {
		return 0, err // not read at this address yet: the rows are the old one's
	}
	var n int
	err = q.QueryRowContext(ctx, "SELECT count(*) FROM watch_state WHERE media_server_id = ?", serverID).Scan(&n)
	return n, err
}

// WatchedPerson is what one account on one media server watched.
type WatchedPerson struct {
	// Key is unique per row (server id and account id): names can repeat.
	Key        string `json:"key"`
	Server     string `json:"server"`
	ServerKind string `json:"server_kind"`
	// Name is the account's name on the media server.
	Name string `json:"name"`
	// Linked says the account belongs to a person here (UserID, UserName).
	Linked   bool   `json:"linked"`
	UserID   *int64 `json:"user_id,omitempty"`
	UserName string `json:"user_name,omitempty"`
	// Avatar is the address of that person's picture here, or else of the
	// account's own on the media server, which may turn out to have none.
	Avatar        *string `json:"avatar,omitempty"`
	Movies        int     `json:"movies"`
	Shows         int     `json:"shows"`
	Episodes      int     `json:"episodes"`
	Plays         int     `json:"plays"`
	LastWatchedAt *string `json:"last_watched_at,omitempty"`

	server  int64
	account string // the account's id on the server
	// provider is the kind its links are kept under (see linkKind).
	provider string
}

// WatchedSummary is who watched what, for people who manage the Library.
type WatchedSummary struct {
	Enabled bool            `json:"enabled"`
	ReadAt  *string         `json:"read_at,omitempty"`
	People  []WatchedPerson `json:"people"`
}

// watchReader reads rows and single values (a pool or a transaction).
type watchReader interface {
	database.Lister
	database.Querier
}

// watchedRows sums watch_state per account, most plays first.
func watchedRows(ctx context.Context, q watchReader) (WatchedSummary, error) {
	out := WatchedSummary{Enabled: WatchHistoryOn(ctx, q), People: []WatchedPerson{}}
	var readAt sql.NullString
	if err := q.QueryRowContext(ctx, "SELECT max(read_at) FROM (SELECT read_at FROM watch_state UNION ALL SELECT read_at FROM trakt_watch_state WHERE user_id = ?)", traktOwner(ctx, q)).Scan(&readAt); err != nil {
		return out, err
	}
	// The newest whole read of a server still here, rows or not.
	ms, err := listServers(ctx, q)
	if err != nil {
		return out, err
	}
	here := map[string]bool{traktReadKey: true}
	for _, m := range ms {
		here[watchReadKey+strconv.FormatInt(m.ID, 10)] = true
	}
	if err := database.EachSetting(ctx, q, watchGroup, func(k, v string) {
		if here[k] && v > readAt.String {
			readAt = sql.NullString{String: v, Valid: true}
		}
	}); err != nil {
		return out, err
	}
	if readAt.Valid {
		out.ReadAt = &readAt.String
	}
	rows, err := q.QueryContext(ctx, `SELECT ws.media_server_id, ms.name, ms.kind, ms.url, ws.account_key, max(ws.account_name),
		sum(ws.kind = 'movie'), count(DISTINCT CASE WHEN ws.kind = 'episode' THEN ws.title_id END), sum(ws.kind = 'episode'), sum(ws.plays), max(ws.last_watched_at)
		FROM watch_state ws JOIN media_servers ms ON ms.id = ws.media_server_id
		GROUP BY ws.media_server_id, ws.account_key ORDER BY 9 DESC, 5`)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var p WatchedPerson
		var last sql.NullString
		var addr string
		if err := rows.Scan(&p.server, &p.Server, &p.ServerKind, &addr, &p.account, &p.Name, &p.Movies, &p.Shows, &p.Episodes, &p.Plays, &last); err != nil {
			return out, err
		}
		p.Key = strconv.FormatInt(p.server, 10) + "/" + p.account
		p.provider = linkKind(domain.MediaServer{Kind: p.ServerKind, URL: addr})
		if last.Valid {
			p.LastWatchedAt = &last.String
		}
		out.People = append(out.People, p)
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	trakt, err := traktWatchedRows(ctx, q)
	out.People = append(out.People, trakt...)
	return out, err
}

// watchAccount is one account on one media server.
type watchAccount struct {
	server int64
	key    string
}

// accountName is the name watch_state keeps for an account ("" when it has
// no rows).
func accountName(ctx context.Context, q database.Querier, a watchAccount) (string, error) {
	var name string
	err := q.QueryRowContext(ctx, "SELECT account_name FROM watch_state WHERE media_server_id = ? AND account_key = ? LIMIT 1", a.server, a.key).Scan(&name)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return name, err
}

// eachWatchedBy calls fn for every movie (season and episode 0) and episode
// one account watched.
func eachWatchedBy(ctx context.Context, q database.Lister, a watchAccount, fn func(title int64, season, episode int)) error {
	rows, err := q.QueryContext(ctx, "SELECT title_id, season, episode FROM watch_state WHERE media_server_id = ? AND account_key = ?", a.server, a.key)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var title int64
		var season, episode int
		if err := rows.Scan(&title, &season, &episode); err != nil {
			return err
		}
		fn(title, season, episode)
	}
	return rows.Err()
}

// RecentShows lists the shows a person saw an episode of since a time, on
// their linked accounts, Trakt or Simkl. A play without a date counts. The
// owner's own extras (Kodi, marks set here) are left out.
func RecentShows(ctx context.Context, q watchReader, userID int64, since time.Time) ([]int64, error) {
	if userID == 0 || !WatchHistoryOn(ctx, q) {
		return nil, nil
	}
	mine, err := accountsOf(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	const recent = " AND episode > 0 AND (last_watched_at IS NULL OR last_watched_at >= ?)"
	day := since.UTC().Format("2006-01-02")
	query := "SELECT title_id FROM trakt_watch_state WHERE user_id = ?" + recent + " UNION SELECT title_id FROM simkl_watch_state WHERE user_id = ?" + recent
	args := []any{userID, day, userID, day}
	for _, a := range mine {
		query += " UNION SELECT title_id FROM watch_state WHERE media_server_id = ? AND account_key = ?" + recent
		args = append(args, a.server, a.key, day)
	}
	rows, err := q.QueryContext(ctx, query, args...)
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

// WatchedByAnyone lists the titles any account watched, linked here or not.
func WatchedByAnyone(ctx context.Context, q watchReader) (AnyoneWatched, error) {
	out := AnyoneWatched{Enabled: WatchHistoryOn(ctx, q), Titles: []int64{}}
	if !out.Enabled {
		return out, nil
	}
	rows, err := q.QueryContext(ctx, "SELECT title_id FROM watch_state UNION SELECT title_id FROM trakt_watch_state WHERE user_id = ? UNION SELECT title_id FROM watched_local WHERE watched = 1 ORDER BY title_id", traktOwner(ctx, q))
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return out, err
		}
		out.Titles = append(out.Titles, id)
	}
	return out, rows.Err()
}
