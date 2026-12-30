package library

import (
	"context"
	"encoding/json"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// CalendarEntry is one release date of a movie in the Library, or one
// episode's air time.
type CalendarEntry struct {
	TitleID int64     `json:"title_id"`
	Name    string    `json:"name"`
	Year    *int      `json:"year,omitempty"`
	Kind    string    `json:"kind"` // cinema, digital, physical, episode
	Date    time.Time `json:"date"`
	// An episode: Date is the exact air time (UTC) when Timed, else the
	// local air day at midnight UTC; AirDay is the day where it airs.
	ItemID      int64  `json:"item_id,omitempty"`
	Season      *int   `json:"season,omitempty"`
	Episode     *int   `json:"episode,omitempty"`
	EpisodeName string `json:"episode_name,omitempty"`
	// TMDB is the show's or movie's TMDB id, for reading its description.
	TMDB    string `json:"tmdb,omitempty"`
	AirDay  string `json:"air_day,omitempty"`
	Timed   bool   `json:"timed"`
	Runtime int    `json:"runtime,omitempty"` // minutes
	Network string `json:"network,omitempty"`
	// An episode: how many episodes its season lists, and how many of them
	// are in the Library in the main Version, counted as the show page counts them.
	SeasonTotal int `json:"season_total,omitempty"`
	SeasonHave  int `json:"season_have,omitempty"`
	// SeasonLast is the highest episode number its season lists: the finale.
	SeasonLast int `json:"season_last,omitempty"`
	// State is the main Version's Slot state of the episode. KeepUpToDate
	// says the title is kept up to date, and an episode or album too; it is
	// always sent, so a Library date not kept reads apart from a missing one.
	State        string `json:"state,omitempty"`
	KeepUpToDate bool   `json:"keep_up_to_date"`
	// Versions are every Version's Slot state of the episode (main first),
	// only when the show has more than one Version.
	Versions []VersionState `json:"versions,omitempty"`
	// An album: Name is the artist; the album, its kind, and how many of its
	// tracks are in the Library.
	PartID    int64  `json:"part_id,omitempty"`
	Album     string `json:"album,omitempty"`
	AlbumType string `json:"album_type,omitempty"`
	Tracks    int    `json:"tracks,omitempty"`
	Have      int    `json:"have,omitempty"`
	// Pictures: the title's poster (stored artwork, the API turns it into a
	// link) and wide backdrop, and an episode's still when known.
	Poster   string `json:"poster,omitempty"`
	Backdrop string `json:"backdrop,omitempty"`
	Still    string `json:"still,omitempty"`
	// A movie, for the words under its card: genres, length (Runtime),
	// directors, the top-billed cast, the movie series it belongs to, and
	// its cinema day and first day out to watch at home (digital or disc).
	Genres       []string   `json:"genres,omitempty"`
	Directors    []string   `json:"directors,omitempty"`
	Cast         []string   `json:"cast,omitempty"`
	Collection   string     `json:"collection,omitempty"`
	Studio       string     `json:"studio,omitempty"`
	CinemaDate   *time.Time `json:"cinema_date,omitempty"`
	DigitalDate  *time.Time `json:"digital_date,omitempty"`
	PhysicalDate *time.Time `json:"physical_date,omitempty"`
	HomeDate     *time.Time `json:"home_date,omitempty"`
	// An album: its length in minutes (every track with a known length),
	// and its place among the artist's releases of the same kind (1 for the
	// first album; extra kinds such as live or compilation are not counted).
	LengthMin int `json:"length_min,omitempty"`
	Nth       int `json:"nth,omitempty"`
	// ArtistMBID lets the API add the artist's genres it already knows.
	ArtistMBID string `json:"-"`
}

// maxCalendarCast is how many top-billed names a movie's date carries.
const maxCalendarCast = 3

// creditsOf splits a title's people into directors and the top-billed cast.
// Titles not refreshed since directors were kept on their own still list
// them after a full cast (the metadata keeps 10 cast names), so names past
// the tenth are read as directors.
func creditsOf(t mediafiles.Title) (directors, cast []string) {
	directors, people := t.Directors, t.People
	if len(directors) == 0 && len(people) > 10 {
		directors, people = people[10:], people[:10]
	}
	for _, p := range people {
		if len(cast) == maxCalendarCast {
			break
		}
		if !slices.Contains(directors, p) {
			cast = append(cast, p)
		}
	}
	return directors, cast
}

// movieDetails fills a movie date's words from its title and series.
func movieDetails(e *CalendarEntry, t mediafiles.Title, series map[int64]string) {
	e.Genres = t.Genres
	e.Runtime = t.RuntimeMinutes
	e.Directors, e.Cast = creditsOf(t)
	e.Collection = series[t.ID]
	e.Studio = t.Studio
	e.CinemaDate = t.CinemaDate
	e.DigitalDate = t.DigitalDate
	e.PhysicalDate = t.PhysicalDate
	for _, d := range []*time.Time{t.DigitalDate, t.PhysicalDate} {
		if d != nil && (e.HomeDate == nil || d.Before(*e.HomeDate)) {
			e.HomeDate = d
		}
	}
}

// movieSeries names the movie series each title belongs to.
func movieSeries(ctx context.Context, db Reader, ids []any) (map[int64]string, error) {
	out := map[int64]string{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := db.QueryContext(ctx, `SELECT ct.title_id, c.name FROM movie_collection_titles ct
		JOIN movie_collections c ON c.id = ct.collection_id WHERE ct.title_id IN (`+marks(len(ids))+`) ORDER BY c.id`, ids...)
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
		if out[id] == "" {
			out[id] = name
		}
	}
	return out, rows.Err()
}

// calendarState is a Slot's state for the calendar: one whose File is gone
// from disk is not in the Library, it is wanted.
const calendarState = `CASE WHEN s.state IN ('in_library', 'better_wanted') AND EXISTS (SELECT 1 FROM files mf WHERE mf.id = s.file_id AND mf.state = 'missing') THEN 'wanted' ELSE s.state END`

// calendarNoFile matches a calendar track Slot whose File is unset or missing,
// checked by primary key instead of scanning all missing files.
const calendarNoFile = `(s.file_id IS NULL OR EXISTS (SELECT 1 FROM files mf WHERE mf.id = s.file_id AND mf.state = 'missing'))`

const calendarAlbumStatsSQL = `SELECT i.part_id, count(*), count(CASE WHEN NOT ` + calendarNoFile + ` THEN 1 END), coalesce(sum(i.length_ms), 0)
		FROM items i LEFT JOIN slots s ON s.item_id = i.id
		AND s.version_id = (SELECT id FROM versions WHERE title_id = i.title_id AND is_main = 1)
		WHERE i.part_id IN (SELECT value FROM json_each(?)) AND i.kind = 'track' AND i.dropped_at IS NULL
		GROUP BY i.part_id`

func calendarEpisodeSlotStatesSQL(n int) string {
	return `SELECT s.item_id, v.label, ` + calendarState + ` FROM slots s JOIN versions v ON v.id = s.version_id
			WHERE s.item_id IN (` + marks(n) + `) ORDER BY s.item_id, v.is_main DESC, v.id`
}

func movieSlotStatesSQL(n int) string {
	return `SELECT i.title_id, v.label, ` + calendarState + ` FROM slots s JOIN items i ON i.id = s.item_id
		JOIN versions v ON v.id = s.version_id WHERE i.title_id IN (` + marks(n) + `) AND s.state != 'removed'
		ORDER BY i.title_id, v.is_main DESC, v.id`
}

// movieSlotStates reads each movie's Slot states, main Version first, so
// the calendar can say whether a movie is wanted, on its way, stuck or in
// the Library.
func movieSlotStates(ctx context.Context, db Reader, ids []any) (map[int64][]VersionState, error) {
	out := map[int64][]VersionState{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := db.QueryContext(ctx, movieSlotStatesSQL(len(ids)), ids...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var v VersionState
		if err := rows.Scan(&id, &v.Label, &v.State); err != nil {
			return nil, err
		}
		out[id] = append(out[id], v)
	}
	return out, rows.Err()
}

// posterOf is a title's first stored picture ("" when it has none).
func posterOf(t mediafiles.Title) string {
	if len(t.Artwork) > 0 {
		return t.Artwork[0]
	}
	return ""
}

// VersionState is one Version's Slot state of an episode.
type VersionState struct {
	Label string `json:"label"`
	State string `json:"state"`
}

// Which titles a calendar shows.
const (
	CalendarAll    = "all"
	CalendarMovies = "movies"
	CalendarShows  = "shows"
	CalendarMusic  = "music"
)

// Calendar lists the cinema, digital and physical dates in [from, to) of
// movies in the Library, the episodes of its shows airing then and the
// release days of its artists' albums, by date, then cinema, digital,
// physical, episode, album. titles narrows it to movies, shows or music
// ("" or all: every one).
func Calendar(ctx context.Context, db Reader, from, to time.Time, titles ...string) ([]CalendarEntry, error) {
	which := CalendarAll
	if len(titles) > 0 && titles[0] != "" {
		which = titles[0]
	}
	order := map[string]int{"cinema": 0, "digital": 1, "physical": 2, "episode": 3, "album": 4}
	out := []CalendarEntry{}
	if which == CalendarAll || which == CalendarShows {
		eps, err := CalendarEpisodes(ctx, db, from, to)
		if err != nil {
			return nil, err
		}
		out = append(out, eps...)
	}
	if which == CalendarAll || which == CalendarMusic {
		als, err := calendarAlbums(ctx, db, from, to)
		if err != nil {
			return nil, err
		}
		out = append(out, als...)
	}
	if which == CalendarShows || which == CalendarMusic {
		sortEntries(out, order)
		return out, nil
	}
	f, t := database.FormatTime(from), database.FormatTime(to)
	ts, err := database.Select[mediafiles.Title](ctx, db, "titles", `kind = 'movie' AND state != 'removed' AND (
		(cinema_date >= ? AND cinema_date < ?) OR (digital_date >= ? AND digital_date < ?) OR (physical_date >= ? AND physical_date < ?))`,
		f, t, f, t, f, t)
	if err != nil {
		return nil, err
	}
	ids := make([]any, len(ts))
	for i, ti := range ts {
		ids[i] = ti.ID
	}
	series, err := movieSeries(ctx, db, ids)
	if err != nil {
		return nil, err
	}
	slotStates, err := movieSlotStates(ctx, db, ids)
	if err != nil {
		return nil, err
	}
	for _, ti := range ts {
		for _, d := range []struct {
			kind string
			at   *time.Time
		}{{"cinema", ti.CinemaDate}, {"digital", ti.DigitalDate}, {"physical", ti.PhysicalDate}} {
			if d.at != nil && !d.at.Before(from) && d.at.Before(to) {
				e := CalendarEntry{TitleID: ti.ID, Name: ti.Name, Year: ti.Year, Kind: d.kind, Date: *d.at, TMDB: ti.SourceIDs["tmdb"],
					KeepUpToDate: ti.KeepUpToDate, Poster: posterOf(ti), Backdrop: ti.Backdrop}
				movieDetails(&e, ti, series)
				if vs := slotStates[ti.ID]; len(vs) > 0 {
					e.State = vs[0].State
					if len(vs) > 1 {
						e.Versions = vs
					}
				}
				out = append(out, e)
			}
		}
	}
	sortEntries(out, order)
	return out, nil
}

func sortEntries(es []CalendarEntry, order map[string]int) {
	sort.SliceStable(es, func(i, j int) bool {
		a, b := es[i], es[j]
		if !a.Date.Equal(b.Date) {
			return a.Date.Before(b.Date)
		}
		if a.Kind != b.Kind {
			return order[a.Kind] < order[b.Kind]
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		if a.Season != nil && b.Season != nil && *a.Season != *b.Season {
			return *a.Season < *b.Season
		}
		return a.Episode != nil && b.Episode != nil && *a.Episode < *b.Episode
	})
}

// calendarAlbums lists the included albums of artists in the Library whose
// release day falls in [from, to), each with how many of its tracks are in
// the Library.
func calendarAlbums(ctx context.Context, db Reader, from, to time.Time) ([]CalendarEntry, error) {
	// An album known only by month or year has no release day: left out.
	parts, err := database.Select[mediafiles.Part](ctx, db, "parts", `kind = 'album' AND included = 1 AND dropped_at IS NULL
		AND coalesce(release_date_precision, 'day') = 'day'
		AND release_date >= ? AND release_date < ? AND title_id IN (SELECT id FROM titles WHERE kind = 'artist' AND state != 'removed') ORDER BY id`,
		database.FormatTime(from), database.FormatTime(to))
	if err != nil {
		return nil, err
	}
	if len(parts) == 0 {
		return []CalendarEntry{}, nil
	}
	var titleIDs, partIDs []int64
	seenTitle := map[int64]bool{}
	needNth := false
	for _, p := range parts {
		partIDs = append(partIDs, p.ID)
		if !seenTitle[p.TitleID] {
			seenTitle[p.TitleID] = true
			titleIDs = append(titleIDs, p.TitleID)
		}
		if len(p.SecondaryTypes) == 0 {
			needNth = true
		}
	}
	rawTitleIDs, _ := json.Marshal(titleIDs)
	rawPartIDs, _ := json.Marshal(partIDs)
	artists := map[int64]mediafiles.Title{}
	ts, err := database.Select[mediafiles.Title](ctx, db, "titles", "id IN (SELECT value FROM json_each(?))", string(rawTitleIDs))
	if err != nil {
		return nil, err
	}
	for _, t := range ts {
		artists[t.ID] = t
	}
	type albumStats struct {
		tracks, have int
		ms           int64
	}
	stats := map[int64]albumStats{}
	sRows, err := db.QueryContext(ctx, calendarAlbumStatsSQL, string(rawPartIDs))
	if err != nil {
		return nil, err
	}
	for sRows.Next() {
		var pid int64
		var st albumStats
		if err := sRows.Scan(&pid, &st.tracks, &st.have, &st.ms); err != nil {
			_ = sRows.Close()
			return nil, err
		}
		stats[pid] = st
	}
	if err := sRows.Close(); err != nil {
		return nil, err
	}
	if err := sRows.Err(); err != nil {
		return nil, err
	}
	type plainPart struct {
		id          int64
		titleID     int64
		releaseType string
		releaseDate string
	}
	var plainByTitle map[int64][]plainPart
	if needNth {
		plainByTitle = map[int64][]plainPart{}
		pRows, err := db.QueryContext(ctx, `SELECT id, title_id, coalesce(release_type, ''), release_date FROM parts
			WHERE title_id IN (SELECT value FROM json_each(?)) AND kind = 'album' AND dropped_at IS NULL
			AND coalesce(secondary_types, '[]') = '[]' AND release_date IS NOT NULL`, string(rawTitleIDs))
		if err != nil {
			return nil, err
		}
		for pRows.Next() {
			var pp plainPart
			if err := pRows.Scan(&pp.id, &pp.titleID, &pp.releaseType, &pp.releaseDate); err != nil {
				_ = pRows.Close()
				return nil, err
			}
			plainByTitle[pp.titleID] = append(plainByTitle[pp.titleID], pp)
		}
		if err := pRows.Close(); err != nil {
			return nil, err
		}
		if err := pRows.Err(); err != nil {
			return nil, err
		}
	}
	out := []CalendarEntry{}
	for _, p := range parts {
		t, ok := artists[p.TitleID]
		if !ok {
			return nil, database.ErrNotFound
		}
		e := CalendarEntry{TitleID: t.ID, Name: t.Name, Kind: "album", Date: p.ReleaseDate.UTC(), PartID: p.ID, Album: p.Name, KeepUpToDate: p.KeepUpToDate && t.KeepUpToDate,
			Poster: posterOf(t), Backdrop: t.Backdrop}
		if p.ReleaseType != nil {
			e.AlbumType = *p.ReleaseType
		}
		y := p.ReleaseDate.Year()
		e.Year = &y
		st := stats[p.ID]
		e.Tracks, e.Have, e.LengthMin = st.tracks, st.have, int((st.ms+30000)/60000)
		e.ArtistMBID = strings.ToLower(t.SourceIDs["musicbrainz"])
		// Its place among the artist's releases of the same kind, by day
		// (a plain album, EP or single; live, compilation and the like are not counted).
		if len(p.SecondaryTypes) == 0 {
			rt := ""
			if p.ReleaseType != nil {
				rt = *p.ReleaseType
			}
			rd := database.FormatTime(*p.ReleaseDate)
			nth := 1
			for _, pp := range plainByTitle[p.TitleID] {
				if pp.id != p.ID && pp.releaseType == rt && pp.releaseDate < rd {
					nth++
				}
			}
			e.Nth = nth
		}
		out = append(out, e)
	}
	return out, nil
}

// CalendarEpisodes lists the episodes of shows in the Library airing in
// [from, to): by their exact air time, or by their air day when the time
// is unknown. An air day is a local date: it is listed when that day, in
// from's time zone, overlaps the range. The query reads a day either side
// and the exact test is made here.
func CalendarEpisodes(ctx context.Context, db Reader, from, to time.Time) ([]CalendarEntry, error) {
	items, err := database.Select[mediafiles.Item](ctx, db, "items", `kind = 'episode' AND dropped_at IS NULL
		AND title_id IN (SELECT id FROM titles WHERE kind = 'show' AND state != 'removed')
		AND ((air_timed = 1 AND air_date >= ? AND air_date < ?) OR ((air_timed = 0 OR air_date IS NULL) AND air_day >= ? AND air_day <= ?)) ORDER BY id`,
		database.FormatTime(from), database.FormatTime(to), from.AddDate(0, 0, -1).Format("2006-01-02"), to.AddDate(0, 0, 1).Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	// The shows and the Slots of every episode, one query each for the
	// whole range rather than per episode.
	shows := map[int64]mediafiles.Title{}
	states := map[int64][]VersionState{} // item -> its Slots, main Version first
	if len(items) > 0 {
		var titleIDs, itemIDs []any
		seen := map[int64]bool{}
		for _, it := range items {
			itemIDs = append(itemIDs, it.ID)
			if !seen[it.TitleID] {
				seen[it.TitleID] = true
				titleIDs = append(titleIDs, it.TitleID)
			}
		}
		ts, err := database.Select[mediafiles.Title](ctx, db, "titles", "id IN ("+marks(len(titleIDs))+")", titleIDs...)
		if err != nil {
			return nil, err
		}
		for _, t := range ts {
			shows[t.ID] = t
		}
		rows, err := db.QueryContext(ctx, calendarEpisodeSlotStatesSQL(len(itemIDs)), itemIDs...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id int64
			var v VersionState
			if err := rows.Scan(&id, &v.Label, &v.State); err != nil {
				_ = rows.Close()
				return nil, err
			}
			states[id] = append(states[id], v)
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
	}
	out := []CalendarEntry{}
	for _, it := range items {
		t, ok := shows[it.TitleID]
		if !ok {
			return nil, database.ErrNotFound
		}
		e := CalendarEntry{TitleID: t.ID, Name: t.Name, Year: t.Year, Kind: "episode", ItemID: it.ID, Season: it.Numbers.Season, Episode: it.Numbers.Episode,
			KeepUpToDate: it.KeepUpToDate && t.KeepUpToDate, Poster: posterOf(t), Backdrop: t.Backdrop, Still: it.Still, TMDB: t.TrustedTMDB()}
		if t.EpisodeGroupID != nil && *t.EpisodeGroupID != "" && it.Numbers.AltSeason != nil && it.Numbers.AltEpisode != nil {
			e.Season, e.Episode = it.Numbers.AltSeason, it.Numbers.AltEpisode // the show's chosen episode order
		}
		if it.Name != nil && !strings.EqualFold(*it.Name, "TBA") {
			e.EpisodeName = *it.Name
		}
		if it.AirDay != nil {
			e.AirDay = *it.AirDay
		}
		if it.Runtime != nil {
			e.Runtime = *it.Runtime
		}
		if t.Network != nil {
			e.Network = *t.Network
		}
		switch {
		case it.AirDate != nil && it.AirTimed:
			e.Date, e.Timed = it.AirDate.UTC(), true
			if e.AirDay == "" {
				e.AirDay = e.Date.Format("2006-01-02")
			}
		default:
			// Only the day is known: an all-day entry on it (an untimed
			// AirDate is the day's start, never a time to show).
			if e.AirDay == "" && it.AirDate != nil {
				e.AirDay = it.AirDate.UTC().Format("2006-01-02")
			}
			d, err := time.Parse("2006-01-02", e.AirDay)
			if err != nil {
				continue
			}
			start := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, from.Location())
			if !start.Before(to) || !start.AddDate(0, 0, 1).After(from) {
				continue // the day is outside the range
			}
			e.Date = d
		}
		if vs := states[it.ID]; len(vs) > 0 {
			e.State = vs[0].State
			if len(vs) > 1 {
				e.Versions = vs
			}
		}
		out = append(out, e)
	}
	if err := addSeasonCounts(ctx, db, out, shows); err != nil {
		return nil, err
	}
	return out, nil
}

// seasonCountsStandardSQL counts episodes for the requested (title_id, season)
// pairs using the items_episode partial index, computing each show's main
// version once per title instead of per episode row.
const seasonCountsStandardSQL = `WITH wanted(title_id, season) AS MATERIALIZED (
	SELECT json_extract(value, '$[0]'), json_extract(value, '$[1]')
	FROM json_each(?)
),
main_ver AS (
	SELECT title_id, id AS version_id FROM (
		SELECT title_id, id, ROW_NUMBER() OVER (PARTITION BY title_id ORDER BY is_main DESC, id) AS rn
		FROM versions
		WHERE title_id IN (SELECT DISTINCT title_id FROM wanted)
	) WHERE rn = 1
)
SELECT i.title_id, w.season,
	max(json_extract(i.numbers, '$.episode')),
	count(*),
	sum(CASE WHEN cf.id IS NOT NULL THEN 1 ELSE 0 END)
FROM wanted w
JOIN items i ON i.title_id = w.title_id
	AND json_extract(i.numbers, '$.season') = w.season
LEFT JOIN main_ver mv ON mv.title_id = i.title_id
LEFT JOIN slots s ON s.item_id = i.id AND s.version_id = mv.version_id
LEFT JOIN files cf ON cf.id = s.file_id AND cf.state = 'present'
WHERE i.kind = 'episode' AND i.dropped_at IS NULL
GROUP BY i.title_id, w.season`

// seasonCountsAltOrderSQL counts episodes for shows using an alternate episode
// group where season numbers come from alt_season when set.
const seasonCountsAltOrderSQL = `WITH ids(title_id) AS MATERIALIZED (
	SELECT value FROM json_each(?)
),
main_ver AS (
	SELECT title_id, id AS version_id FROM (
		SELECT title_id, id, ROW_NUMBER() OVER (PARTITION BY title_id ORDER BY is_main DESC, id) AS rn
		FROM versions
		WHERE title_id IN (SELECT title_id FROM ids)
	) WHERE rn = 1
)
SELECT i.title_id,
	CASE WHEN json_extract(i.numbers, '$.alt_season') IS NOT NULL AND json_extract(i.numbers, '$.alt_episode') IS NOT NULL
		THEN json_extract(i.numbers, '$.alt_season') ELSE json_extract(i.numbers, '$.season') END AS sn,
	max(CASE WHEN json_extract(i.numbers, '$.alt_season') IS NOT NULL AND json_extract(i.numbers, '$.alt_episode') IS NOT NULL
		THEN json_extract(i.numbers, '$.alt_episode') ELSE json_extract(i.numbers, '$.episode') END),
	count(*),
	sum(CASE WHEN cf.id IS NOT NULL THEN 1 ELSE 0 END)
FROM ids
JOIN items i ON i.title_id = ids.title_id
LEFT JOIN main_ver mv ON mv.title_id = i.title_id
LEFT JOIN slots s ON s.item_id = i.id AND s.version_id = mv.version_id
LEFT JOIN files cf ON cf.id = s.file_id AND cf.state = 'present'
WHERE i.kind = 'episode' AND i.dropped_at IS NULL
GROUP BY i.title_id, sn`

type seasonKey struct {
	title  int64
	season int
}

// addSeasonCounts sets each episode's SeasonTotal, SeasonHave and SeasonLast,
// counting seasons in the show's chosen episode order, as the entries are numbered.
func addSeasonCounts(ctx context.Context, db Reader, es []CalendarEntry, shows map[int64]mediafiles.Title) error {
	var stdPairs [][2]int64
	seenStd := map[seasonKey]bool{}
	var altIDs []int64
	seenAlt := map[int64]bool{}
	for _, e := range es {
		if e.Season == nil {
			continue
		}
		t := shows[e.TitleID]
		if t.EpisodeGroupID != nil && *t.EpisodeGroupID != "" {
			if !seenAlt[e.TitleID] {
				seenAlt[e.TitleID] = true
				altIDs = append(altIDs, e.TitleID)
			}
			continue
		}
		k := seasonKey{e.TitleID, *e.Season}
		if !seenStd[k] {
			seenStd[k] = true
			stdPairs = append(stdPairs, [2]int64{e.TitleID, int64(*e.Season)})
		}
	}
	if len(stdPairs) == 0 && len(altIDs) == 0 {
		return nil
	}
	counts := map[seasonKey][3]int{}
	if len(stdPairs) > 0 {
		raw, err := json.Marshal(stdPairs)
		if err != nil {
			return err
		}
		if err := querySeasonCounts(ctx, db, seasonCountsStandardSQL, string(raw), counts); err != nil {
			return err
		}
	}
	if len(altIDs) > 0 {
		raw, err := json.Marshal(altIDs)
		if err != nil {
			return err
		}
		if err := querySeasonCounts(ctx, db, seasonCountsAltOrderSQL, string(raw), counts); err != nil {
			return err
		}
	}
	for i := range es {
		if es[i].Season != nil {
			c := counts[seasonKey{es[i].TitleID, *es[i].Season}]
			es[i].SeasonTotal, es[i].SeasonHave, es[i].SeasonLast = c[0], c[1], c[2]
		}
	}
	return nil
}

func querySeasonCounts(ctx context.Context, db Reader, query, arg string, counts map[seasonKey][3]int) error {
	rows, err := db.QueryContext(ctx, query, arg)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id int64
		var season *int
		var last *int
		var total, have int
		if err := rows.Scan(&id, &season, &last, &total, &have); err != nil {
			_ = rows.Close()
			return err
		}
		if season != nil {
			l := 0
			if last != nil {
				l = *last
			}
			counts[seasonKey{id, *season}] = [3]int{total, have, l}
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	return rows.Close()
}

// marks is n SQL placeholders, comma separated.
func marks(n int) string { return strings.TrimSuffix(strings.Repeat("?,", n), ",") }
