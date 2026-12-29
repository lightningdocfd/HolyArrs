package discover

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Home rows, in the words the web app keys on.
const (
	homeWelcome   = "welcome"
	homeAttention = "attention"
	homeArrived   = "arrived"
	homeApproval  = "approval"
	homeAsks      = "asks"
	homeNewSeason = "new_season"
	homeFollowing = "following"
	homeSoon      = "soon"
	homeDiscover  = "discover"
)

const (
	homeArrivedDays = 14 // Just arrived reaches back two weeks
	homeSeasonDays  = 30 // New season: a season that started or starts within a month
	homeCardsMax    = 20
)

// home answers GET /api/v1/home: the row order for the signed-in person
// and the rows only the server can fill (Just arrived, New season,
// Following, Coming soon).
func (h *Handlers) home(w http.ResponseWriter, r *http.Request) {
	h.homeAt(w, r, time.Now())
}

func (h *Handlers) homeAt(w http.ResponseWriter, r *http.Request, now time.Time) {
	who, signed := webserver.From(r.Context())
	max := h.KidMax(r)
	v := homeViewer{Owner: !signed || who.Has(webserver.PermManageLibrary), Approver: !signed || who.Has(webserver.PermApprove), Kid: max.Max != ""}
	if v.Kid {
		v.Owner, v.Approver = false, false
	}
	ctx, db := r.Context(), h.Store.Read()
	me := h.UserID(r)
	kinds := h.homeKinds()
	where, args := homeWhere(kinds, max)
	var revision, key string
	// Personal-view settings and watch history are covered by the store revision.
	// Translation text can reach the provider cache without a library write; the
	// minute in the key shows it within a minute, as before (#2227).
	revision = h.Store.HomeTag()
	if revision != "" {
		key = webserver.TagFor("home", revision,
			fmt.Sprintf("%t:%d:%t:%t:%t:%t", signed, me, v.Owner, v.Approver, v.Kid, !signed || who.Has(webserver.PermSettings)),
			max.Max, strings.Join(max.Hidden, ","), strings.Join(kinds, ","), metadata.TextLanguage(r),
			fmt.Sprint(now.UTC().Truncate(time.Minute).Unix()))
	}
	w.Header().Add("Vary", "Cookie, Authorization, X-Api-Key, X-Holyarrs-For-User, X-HolyArrs-Language, Accept-Language")
	if key != "" && webserver.Unchanged(w, r, key) {
		return
	}

	// The reads do not depend on each other: they run together.
	var (
		titles, asked, failed, sick int
		arrived, seasons            []HomeCard
		following, soon             = []HomeCard{}, []HomeCard{}
		progress                    map[string]homeProgress
		library                     map[string]homeLibraryKind
		wg                          sync.WaitGroup
		errMu                       sync.Mutex
		firstErr                    error
	)
	// With the personal view on, Coming this week is only their own titles.
	soonWhere, soonArgs := where, args
	personal, watching, err := h.personalView(r)
	if err != nil {
		webserver.Internal(w, "discover", err)
		return
	}
	if personal {
		ids, _ := json.Marshal(watching)
		soonWhere += " AND t.id IN (SELECT title_id FROM follows WHERE user_id = ? UNION SELECT value FROM json_each(?))"
		soonArgs = append(slices.Clone(args), me, string(ids))
	}
	run := func(f func() error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := f(); err != nil {
				errMu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				errMu.Unlock()
			}
		}()
	}
	run(func() error {
		return db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM titles WHERE state != 'removed')").Scan(&titles)
	})
	run(func() error { return db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM asks)").Scan(&asked) })
	run(func() (err error) { arrived, err = homeArrivals(ctx, db, where, args, now); return })
	run(func() (err error) { seasons, err = homeNewSeasons(ctx, db, where, args, now); return })
	if !v.Kid {
		run(func() (err error) { following, err = homeFollows(ctx, db, where, args, me); return })
		run(func() (err error) { soon, err = homeComingSoon(ctx, db, soonWhere, soonArgs, now); return })
	}
	run(func() (err error) { progress, err = homeAskProgress(ctx, db, me); return })
	if v.Owner {
		run(func() error {
			return db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM slots WHERE state = 'failed')").Scan(&failed)
		})
		if !signed || who.Has(webserver.PermSettings) {
			run(func() error {
				return db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM health_checks WHERE confirmed != 'ok')").Scan(&sick)
			})
		}
	}
	run(func() (err error) {
		library, err = h.cachedHomeLibraryCounts(ctx, where, args, now, kinds, max)
		return
	})
	wg.Wait()
	if firstErr != nil {
		webserver.Internal(w, "discover", firstErr)
		return
	}
	failed += sick
	// A show in New season is not repeated in Coming soon.
	inSeasons := map[int64]bool{}
	for _, c := range seasons {
		inSeasons[c.TitleID] = true
	}
	kept := soon[:0]
	for _, c := range soon {
		if !inSeasons[c.TitleID] {
			kept = append(kept, c)
		}
	}
	soon = kept
	h.homeNames(r, arrived, seasons, following, soon)
	has := homeHas{Empty: titles == 0 && asked == 0, Attention: failed > 0, Arrived: len(arrived) > 0, NewSeason: len(seasons) > 0, Following: len(following) > 0, Soon: len(soon) > 0}
	answer := map[string]any{
		"rows": homeRows(v, has), "owner": v.Owner, "kid": v.Kid,
		"arrived": arrived, "new_seasons": seasons, "following": following, "soon": soon,
		"ask_progress": progress, "library": library,
	}
	if personal {
		answer["personal"] = true
	}
	// The parallel queries use separate readers. If a relevant write landed
	// while building, the body can still be revalidated by its content hash.
	if key != "" && h.Store.HomeTag() != revision {
		key = ""
	}
	webserver.WriteKeyedJSON(w, r, key, answer)
}

// homeWhere limits Home to the titles of the parts that are on and, for a
// Kid, to the titles their limit allows (columns on alias t).
func homeWhere(kinds []string, max metadata.View) (string, []any) {
	var marks []string
	var args []any
	for _, kind := range kinds {
		marks = append(marks, "?")
		args = append(args, kind)
	}
	if len(marks) == 0 {
		return "0", nil
	}
	where := "t.state != 'removed' AND t.kind IN (" + strings.Join(marks, ",") + ")"
	if kid, kidArgs := mediafiles.KidSQL(max); kid != "" {
		where += " AND " + kid
		args = append(args, kidArgs...)
	}
	return where, args
}

// homeKinds are the title kinds whose part is on (every kind in safe mode).
func (h *Handlers) homeKinds() []string {
	var out []string
	for _, kind := range []string{"movie", "show", "artist"} {
		part, _ := parts.ForTitleKind(kind)
		if h.PartOn(part) || (h.Parts != nil && h.Parts.SafeMode) {
			out = append(out, kind)
		}
	}
	return out
}

// homeLibraryKind is what the Library holds of one kind, for Your Library
// on Home. Titles are movies, shows or artists; Parts are numbered seasons
// or included albums; Items are movies, episodes or tracks. OnDisk,
// Missing and Downloading count items of the main copy: on disk has a
// file, missing is out (kept up to date) with no file and nothing on the
// way (an episode is out once its air time has passed, as on the show page), downloading is on its way. Size is the bytes of those files.
type homeLibraryKind struct {
	Titles      int   `json:"titles"`
	Parts       int   `json:"parts"`
	Items       int   `json:"items"`
	OnDisk      int   `json:"on_disk"`
	Missing     int   `json:"missing"`
	Downloading int   `json:"downloading"`
	Size        int64 `json:"size"`
	// Better counts items under Good enough, for /metrics only.
	Better int `json:"-"`
}

// homeLibraryCounts counts the Library per kind in one query, for the kinds
// that are on (a kind that is on but empty is all zeros). Dropped seasons,
// albums and episodes, and albums left out of an artist, are not counted.
func homeLibraryCounts(ctx context.Context, db *sql.DB, where string, args []any, now time.Time, kinds []string) (map[string]homeLibraryKind, error) {
	out, _, err := homeLibraryCountsWithNextAir(ctx, db, where, args, database.FormatTime(now), kinds)
	return out, err
}

// homeLibraryCountsWithNextAir runs the Library count query at nowStr and also
// returns the earliest future episode air_date that can change Missing counts.
func homeLibraryCountsWithNextAir(ctx context.Context, db *sql.DB, where string, args []any, nowStr string, kinds []string) (map[string]homeLibraryKind, string, error) {
	out := map[string]homeLibraryKind{}
	for _, k := range kinds {
		out[k] = homeLibraryKind{}
	}
	// The main version per title and the counted items are worked out once,
	// not again for every item row (4x faster on a 30,000-item Library). The
	// part check is an EXISTS, not a join, so SQLite folds gi into the main
	// query and reaches items through items_title instead of copying every
	// item first (homeLibraryCounts about 40% faster, same numbers).
	rows, err := db.QueryContext(ctx, `WITH mv AS (
			SELECT title_id, id FROM (SELECT v.title_id, v.id, row_number() OVER (PARTITION BY v.title_id ORDER BY v.is_main DESC, v.id) AS rn FROM versions v) WHERE rn = 1),
		gi AS (
			SELECT i.id, i.title_id, i.part_id, i.kind, i.air_date, i.keep_up_to_date FROM items i
			WHERE i.dropped_at IS NULL AND (i.part_id IS NULL OR EXISTS (SELECT 1 FROM parts x WHERE x.id = i.part_id AND x.title_id = i.title_id AND x.dropped_at IS NULL AND (x.kind != 'album' OR x.included = 1))))
		SELECT t.kind, count(DISTINCT t.id),
			count(DISTINCT CASE WHEN (p.kind = 'season' AND p.number > 0) OR p.kind = 'album' THEN p.id END),
			count(i.id),
			COALESCE(sum(s.state IN ('in_library', 'better_wanted') AND f.state = 'present'), 0),
			COALESCE(sum((s.state IN ('wanted', 'chosen') AND i.keep_up_to_date = 1 AND (i.kind != 'episode' OR i.air_date <= ?)) OR s.state IN ('searching', 'held', 'failed', 'needs_a_decision', 'rejected')), 0),
			COALESCE(sum(s.state IN ('downloading', 'stalled', 'importing')), 0),
			-- A file that covers several episodes is one file: its size is added once, on its first slot.
			COALESCE(sum(CASE WHEN f.state = 'present' AND s.state IN ('in_library', 'better_wanted') AND NOT EXISTS (SELECT 1 FROM slots s2 JOIN gi i2 ON i2.id = s2.item_id WHERE s2.file_id = f.id AND s2.id < s.id AND s2.state IN ('in_library', 'better_wanted')) THEN f.size END), 0),
			COALESCE(sum(s.state = 'better_wanted'), 0),
			COALESCE(min(CASE WHEN s.state IN ('wanted', 'chosen') AND i.keep_up_to_date = 1 AND i.kind = 'episode' AND i.air_date > ? THEN i.air_date END), '')
		FROM titles t
		LEFT JOIN gi i ON i.title_id = t.id
		LEFT JOIN parts p ON p.id = i.part_id
		LEFT JOIN mv ON mv.title_id = t.id
		LEFT JOIN slots s ON s.item_id = i.id AND s.version_id = mv.id
		LEFT JOIN files f ON f.id = s.file_id
		WHERE `+where+`
		GROUP BY t.kind`, append([]any{nowStr, nowStr}, args...)...)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	nextAir := ""
	for rows.Next() {
		var kind, rowNext string
		var c homeLibraryKind
		if err := rows.Scan(&kind, &c.Titles, &c.Parts, &c.Items, &c.OnDisk, &c.Missing, &c.Downloading, &c.Size, &c.Better, &rowNext); err != nil {
			return nil, "", err
		}
		out[kind] = c
		if rowNext != "" && (nextAir == "" || rowNext < nextAir) {
			nextAir = rowNext
		}
	}
	return out, nextAir, rows.Err()
}

// homeArrivals is Just arrived: the latest additions, newest first, never
// empty while the Library has files (the row's title says how fresh). A show is one card that says what is new, an
// artist is one card with its new albums, a movie is one card. Each item goes
// by when its first file came, which a better copy keeps
// (homeRedateBetterCopies), and only those from the last two weeks count as
// new; an older title still fills the row with a plain line (Movie, Show,
// Music).
func homeArrivals(ctx context.Context, db *sql.DB, where string, args []any, now time.Time) ([]HomeCard, error) {
	cut := database.FormatTime(now.AddDate(0, 0, -homeArrivedDays))
	arrivalRows, err := homeFirstArrivals(ctx, db, where, args, cut)
	if err != nil {
		return nil, err
	}
	type part struct {
		number int
		name   string
		items  map[int64]bool
	}
	type group struct {
		card    HomeCard
		created string
		parts   map[int64]*part
		order   []int64
	}
	groups := map[int64]*group{}
	var order []int64
	for _, r := range arrivalRows {
		g := groups[r.TitleID]
		if g == nil {
			ha := homeArtOf(r.Backdrop, r.Logo, r.Art)
			c := HomeCard{
				TitleID:  r.TitleID,
				Kind:     r.Kind,
				Name:     r.Name,
				Year:     r.Year,
				Backdrop: ha.backdrop,
				Poster:   ha.poster,
				Logo:     ha.logo,
				At:       r.At,
			}
			g = &group{card: c, created: r.Created, parts: map[int64]*part{}}
			groups[r.TitleID] = g
			order = append(order, r.TitleID)
		}
		if r.At < cut {
			continue // an older file keeps its title on the row but is not new
		}
		p := g.parts[r.PartID]
		if p == nil {
			p = &part{number: r.Number, name: r.PartName, items: map[int64]bool{}}
			g.parts[r.PartID] = p
			g.order = append(g.order, r.PartID)
		}
		p.items[r.ItemID] = true
	}
	// Pre-fetch aired episode counts for all show cards in one query instead of
	// running one query per show card.
	if len(order) > homeCardsMax {
		order = order[:homeCardsMax]
	}
	topPartID := map[int64]int64{}
	var showPartIDs []int64
	for _, id := range order {
		g := groups[id]
		if g.card.Kind != "show" {
			continue
		}
		var topID int64
		var top *part
		for _, pid := range g.order {
			if p := g.parts[pid]; top == nil || p.number > top.number {
				top, topID = p, pid
			}
		}
		if top != nil && topID != 0 {
			topPartID[id] = topID
			showPartIDs = append(showPartIDs, topID)
		}
	}
	airedByPart := map[int64]int{}
	if len(showPartIDs) > 0 {
		raw, err := json.Marshal(showPartIDs)
		if err != nil {
			return nil, err
		}
		ar, err := db.QueryContext(ctx, `SELECT i.part_id, count(*) FROM items i
			WHERE i.part_id IN (SELECT value FROM json_each(?)) AND i.air_date IS NOT NULL AND i.air_date <= ?
			GROUP BY i.part_id`, string(raw), database.FormatTime(now))
		if err != nil {
			return nil, err
		}
		for ar.Next() {
			var pid int64
			var cnt int
			if err := ar.Scan(&pid, &cnt); err != nil {
				ar.Close()
				return nil, err
			}
			airedByPart[pid] = cnt
		}
		if err := ar.Err(); err != nil {
			ar.Close()
			return nil, err
		}
		ar.Close()
	}

	out := []HomeCard{}
	for _, id := range order {
		g := groups[id]
		c := g.card
		c.Key = fmt.Sprintf("a%d", id)
		c.Href = fmt.Sprintf("/library/%d", id)
		switch c.Kind {
		case "show":
			// The newest season with new episodes is the one the card names.
			var top *part
			for _, pid := range g.order {
				if p := g.parts[pid]; top == nil || p.number > top.number {
					top = p
				}
			}
			if top == nil {
				c.Line = "Show" // nothing new in the last two weeks
				break
			}
			aired := airedByPart[topPartID[id]]
			newCount := len(top.items)
			c.Season = top.number
			c.Href += fmt.Sprintf("?season=%d", top.number)
			c.Line = homeShowLine(g.created >= database.FormatTime(now.AddDate(0, 0, -homeArrivedDays)), top.number, newCount, aired)
		case "artist":
			var albums []homeAlbum
			for _, pid := range g.order {
				if pid != 0 {
					albums = append(albums, homeAlbum{ID: pid, Name: g.parts[pid].name, Cover: fmt.Sprintf("/api/v1/albums/%d/cover", pid)})
				}
			}
			c.Albums = albums
			c.Line = homeArtistLine(len(albums), albums)
			if len(g.order) == 0 {
				c.Line = "Music" // nothing new in the last two weeks
			}
		default:
			c.Line = "Movie"
			if c.At >= cut {
				c.Line = "New movie"
			}
		}
		out = append(out, c)
	}
	return out, nil
}

// homeNewSeasons is New season of a show you have: a later season of a
// Library show whose first episode aired in the last month or airs in the
// next one, newest first, one card per show.
func homeNewSeasons(ctx context.Context, db *sql.DB, where string, args []any, now time.Time) ([]HomeCard, error) {
	from, until := database.FormatTime(now.AddDate(0, 0, -homeSeasonDays)), database.FormatTime(now.AddDate(0, 0, homeSeasonDays))
	// The bare air_timed and air_day come from the first episode's row (the one min picks).
	// Pre-filter candidate season parts via items_air so SQLite does not group
	// every season of every show in the Library before applying HAVING.
	qArgs := make([]any, 0, len(args)+4)
	qArgs = append(qArgs, from, until)
	qArgs = append(qArgs, args...)
	qArgs = append(qArgs, from, until)
	rows, err := db.QueryContext(ctx, homeNewSeasonsSQL(where), qArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[int64]bool{}
	out := []HomeCard{}
	for rows.Next() {
		var c HomeCard
		var backdrop, logo, first string
		var art, airDay sql.NullString
		var timed sql.NullBool
		if err := rows.Scan(&c.TitleID, &c.Name, &c.Year, &backdrop, &logo, &art, &c.Season, &first, &timed, &airDay); err != nil {
			return nil, err
		}
		if seen[c.TitleID] || len(out) == homeCardsMax {
			continue
		}
		seen[c.TitleID] = true
		ha := homeArtOf(backdrop, logo, art)
		day, at := homeAirDay(first, timed.Bool, airDay.String, now.Location())
		c.Kind, c.Backdrop, c.Poster, c.Logo, c.At = "show", ha.backdrop, ha.poster, ha.logo, at
		c.Key = fmt.Sprintf("s%d", c.TitleID)
		c.Href = fmt.Sprintf("/library/%d?season=%d", c.TitleID, c.Season)
		c.Line = fmt.Sprintf("Season %d · out now", c.Season)
		if t, err := time.Parse(time.RFC3339, first); err == nil && t.After(now) {
			c.Line = fmt.Sprintf("Season %d · %s", c.Season, homeDayLabel(day))
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// homeNewSeasonsSQL is the query of homeNewSeasons, on its own so the test
// reads the plan of the query that really runs.
func homeNewSeasonsSQL(where string) string {
	return `SELECT t.id, t.name, t.year, t.backdrop, t.logo, t.artwork, p.number, min(i.air_date) AS first, i.air_timed, i.air_day
		FROM parts p JOIN titles t ON t.id = p.title_id JOIN items i ON i.part_id = p.id
		WHERE p.id IN (SELECT DISTINCT part_id FROM items WHERE kind = 'episode' AND part_id IS NOT NULL AND air_date >= ? AND air_date <= ?)
		AND p.kind = 'season' AND p.number > 1 AND t.kind = 'show' AND i.air_date IS NOT NULL AND ` + where + `
		GROUP BY p.id HAVING first >= ? AND first <= ?
		ORDER BY first DESC, t.id`
}

// homeFollows is Following: the shows and artists the person follows,
// most recently followed first.
func homeFollows(ctx context.Context, db *sql.DB, where string, args []any, userID int64) ([]HomeCard, error) {
	rows, err := db.QueryContext(ctx, `SELECT t.id, t.kind, t.name, t.year, t.backdrop, t.logo, t.artwork
		FROM follows f JOIN titles t ON t.id = f.title_id
		WHERE f.user_id = ? AND `+where+` ORDER BY f.created_at DESC, t.id LIMIT ?`, append(append([]any{userID}, args...), homeCardsMax)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []HomeCard{}
	for rows.Next() {
		var c HomeCard
		var backdrop, logo string
		var art sql.NullString
		if err := rows.Scan(&c.TitleID, &c.Kind, &c.Name, &c.Year, &backdrop, &logo, &art); err != nil {
			return nil, err
		}
		ha := homeArtOf(backdrop, logo, art)
		c.Backdrop, c.Poster, c.Logo = ha.backdrop, ha.poster, ha.logo
		c.Key = fmt.Sprintf("f%d", c.TitleID)
		c.Href = fmt.Sprintf("/library/%d", c.TitleID)
		out = append(out, c)
	}
	return out, rows.Err()
}

// homeProgress is the live download state of one asked title.
type homeProgress struct {
	Progress float64 `json:"progress"`
	State    string  `json:"state"`
	ETA      *int64  `json:"eta,omitempty"`
}

// homeAskProgress is the download progress of the titles the person asked
// for, by title id: the average over the title's active downloads, so
// Your asks shows live progress without the Downloads screen. The state is
// downloading while any of them moves, else stalled, paused or queued.
func homeAskProgress(ctx context.Context, db *sql.DB, userID int64) (map[string]homeProgress, error) {
	rows, err := db.QueryContext(ctx, `SELECT i.title_id, avg(d.progress), max(d.state = 'downloading'), max(d.state = 'stalled'), max(d.state = 'paused'), max(d.eta)
		FROM slots s JOIN items i ON i.id = s.item_id JOIN downloads d ON d.id = s.active_download_id
		WHERE d.state IN ('sent', 'queued', 'downloading', 'stalled', 'paused') AND i.title_id IN
			(SELECT k.title_id FROM asks k LEFT JOIN ask_people ap ON ap.ask_id = k.id
			 WHERE k.title_id IS NOT NULL AND (k.asked_by = ? OR ap.user_id = ?))
		GROUP BY i.title_id`, userID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]homeProgress{}
	for rows.Next() {
		var id int64
		var p homeProgress
		var moving, stalled, paused bool
		var eta sql.NullInt64
		if err := rows.Scan(&id, &p.Progress, &moving, &stalled, &paused, &eta); err != nil {
			return nil, err
		}
		switch {
		case moving:
			p.State = "downloading"
		case stalled:
			p.State = "stalled"
		case paused:
			p.State = "paused"
		default:
			p.State = "queued"
		}
		if eta.Valid {
			p.ETA = &eta.Int64
		}
		out[fmt.Sprint(id)] = p
	}
	return out, rows.Err()
}

// homeComingSoon is Coming soon: the next episode of each Library show and
// the next date of each Library movie in the coming month, soonest first.
// A movie already in the Library is out, so its later dates are left out.
func homeComingSoon(ctx context.Context, db *sql.DB, where string, args []any, now time.Time) ([]HomeCard, error) {
	from, until := database.FormatTime(now), database.FormatTime(now.AddDate(0, 0, homeSeasonDays))
	day := func(v string) string { return v[:min(len(v), 10)] }
	rows, err := db.QueryContext(ctx, homeComingSoonSQL(where), append(append([]any{from, until, day(from), until}, args...), homeCardsMax)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []HomeCard{}
	for rows.Next() {
		var c HomeCard
		var backdrop, logo, at string
		var art, airDay sql.NullString
		var season, episode sql.NullInt64
		var timed sql.NullBool
		if err := rows.Scan(&c.TitleID, &c.Kind, &c.Name, &c.Year, &backdrop, &logo, &art, &at, &season, &episode, &timed, &airDay); err != nil {
			return nil, err
		}
		ha := homeArtOf(backdrop, logo, art)
		c.Backdrop, c.Poster, c.Logo, c.At = ha.backdrop, ha.poster, ha.logo, at
		c.Key = fmt.Sprintf("c%d", c.TitleID)
		c.Href = fmt.Sprintf("/library/%d", c.TitleID)
		c.Line = "Out " + homeDayLabel(day(at))
		if season.Valid && episode.Valid {
			when, sent := homeAirDay(at, timed.Bool, airDay.String, now.Location())
			c.Season, c.At = int(season.Int64), sent
			c.Line = fmt.Sprintf("S%dE%d · %s", season.Int64, episode.Int64, homeDayLabel(when))
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// homeComingSoonSQL is Coming soon's query. The CROSS JOIN keeps SQLite
// reaching slots through items_title for each upcoming movie; a plain JOIN
// let it scan slots_state instead (22 s on a 44,000-title Library).
func homeComingSoonSQL(where string) string {
	return `SELECT t.id, t.kind, t.name, t.year, t.backdrop, t.logo, t.artwork, min(x.at), x.season, x.episode, x.timed, x.air_day FROM (
			SELECT i.title_id AS id, i.air_date AS at, json_extract(i.numbers, '$.season') AS season, json_extract(i.numbers, '$.episode') AS episode,
					i.air_timed AS timed, i.air_day AS air_day
				FROM items i WHERE i.kind = 'episode' AND i.air_date >= ? AND i.air_date <= ?
			UNION ALL SELECT md.id, md.d, NULL, NULL, NULL, NULL FROM (
				SELECT id, cinema_date AS d FROM titles UNION ALL SELECT id, digital_date FROM titles UNION ALL SELECT id, physical_date FROM titles) md
				WHERE md.d >= ? AND md.d <= ? AND NOT EXISTS (SELECT 1 FROM items mi CROSS JOIN slots ms ON ms.item_id = mi.id
					WHERE mi.title_id = md.id AND ms.state IN ('in_library', 'better_wanted'))
		) x JOIN titles t ON t.id = x.id WHERE ` + where + `
		GROUP BY t.id ORDER BY min(x.at), t.id LIMIT ?`
}

const (
	homeArrivalsLimit       = 2000
	homeArrivalsProbeFiles  = 4000
	homeArrivalsSampleFiles = 200
	homeArrivalsSelect      = `SELECT t.id, t.kind, t.name, t.year, t.backdrop, t.logo, t.artwork, t.created_at,
		i.id, COALESCE(p.id, 0), COALESCE(p.number, 0), COALESCE(p.name, ''), f.added_at`
	homeArrivalsCutoffSQL = `SELECT added_at FROM files WHERE state = 'present' AND role = 'main' ORDER BY added_at DESC LIMIT 1 OFFSET ?`
)

type homeArrivalRow struct {
	TitleID  int64
	Kind     string
	Name     string
	Year     *int
	Backdrop string
	Logo     string
	Art      sql.NullString
	Created  string
	ItemID   int64
	PartID   int64
	Number   int
	PartName string
	At       string
}

// homeArrivalsSampleSQL counts the view's rows among the newest files
// (added_at >= the sample cutoff).
func homeArrivalsSampleSQL(where string) string {
	return `SELECT count(*) FROM files f
		CROSS JOIN slots s ON s.file_id = f.id
		CROSS JOIN items i ON i.id = s.item_id
		CROSS JOIN titles t ON t.id = i.title_id
		WHERE f.added_at >= ? AND f.state = 'present' AND f.role = 'main' AND ` + where
}

func homeArrivalsExistsSQL(where string) string {
	return `SELECT 1 FROM titles t WHERE ` + where + ` LIMIT 1`
}

func homeArrivalsFilesSQL(where string, bounded bool) string {
	bound := ""
	if bounded {
		bound = "f.added_at > ? AND "
	}
	return homeArrivalsSelect + `
		FROM files f
		CROSS JOIN slots s ON s.file_id = f.id
		CROSS JOIN items i ON i.id = s.item_id
		CROSS JOIN titles t ON t.id = i.title_id
		LEFT JOIN parts p ON p.id = i.part_id
		WHERE ` + bound + `f.state = 'present' AND f.role = 'main' AND ` + where + `
		ORDER BY f.added_at DESC, s.id DESC LIMIT 2000`
}

func homeArrivalsTitlesSQL(where string) string {
	return homeArrivalsSelect + `
		FROM slots s JOIN files f ON f.id = s.file_id JOIN items i ON i.id = s.item_id
		JOIN titles t ON t.id = i.title_id LEFT JOIN parts p ON p.id = i.part_id
		WHERE f.state = 'present' AND f.role = 'main' AND ` + where + `
		ORDER BY f.added_at DESC, s.id DESC LIMIT 2000`
}

// homeArrivalsRows loads up to homeArrivalsLimit newest present main-file
// slot rows matching where, preferring a bounded files-first probe over the
// covering files_added_at index and falling back to titles-first when the
// filter is too narrow to fill 2000 rows from the newest 4000 files.
func homeArrivalsRows(ctx context.Context, db *sql.DB, where string, args []any) ([]homeArrivalRow, error) {
	var one int
	err := db.QueryRowContext(ctx, homeArrivalsExistsSQL(where), args...).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var cutAt string
	err = db.QueryRowContext(ctx, homeArrivalsCutoffSQL, homeArrivalsProbeFiles).Scan(&cutAt)
	if errors.Is(err, sql.ErrNoRows) {
		return scanHomeArrivalRows(ctx, db, homeArrivalsFilesSQL(where, false), args...)
	}
	if err != nil {
		return nil, err
	}

	// A view that matches few of the newest files (a Kid rating, Movies
	// only while shows keep arriving) would walk the whole probe for
	// nothing; a small sample of the newest files says so first.
	var sampleAt string
	if err := db.QueryRowContext(ctx, homeArrivalsCutoffSQL, homeArrivalsSampleFiles).Scan(&sampleAt); err != nil {
		return nil, err
	}
	var hits int
	if err := db.QueryRowContext(ctx, homeArrivalsSampleSQL(where), append([]any{sampleAt}, args...)...).Scan(&hits); err != nil {
		return nil, err
	}
	if hits*homeArrivalsProbeFiles < homeArrivalsLimit*homeArrivalsSampleFiles {
		return scanHomeArrivalRows(ctx, db, homeArrivalsTitlesSQL(where), args...)
	}

	boundedArgs := make([]any, 0, 1+len(args))
	boundedArgs = append(boundedArgs, cutAt)
	boundedArgs = append(boundedArgs, args...)
	rows, err := scanHomeArrivalRows(ctx, db, homeArrivalsFilesSQL(where, true), boundedArgs...)
	if err != nil {
		return nil, err
	}
	if len(rows) == homeArrivalsLimit {
		return rows, nil
	}
	return scanHomeArrivalRows(ctx, db, homeArrivalsTitlesSQL(where), args...)
}

func scanHomeArrivalRows(ctx context.Context, db *sql.DB, query string, args ...any) ([]homeArrivalRow, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	var out []homeArrivalRow
	for rows.Next() {
		var r homeArrivalRow
		if err := rows.Scan(&r.TitleID, &r.Kind, &r.Name, &r.Year, &r.Backdrop, &r.Logo, &r.Art, &r.Created, &r.ItemID, &r.PartID, &r.Number, &r.PartName, &r.At); err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, r)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
