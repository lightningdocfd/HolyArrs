package discover

import (
	"context"
	"database/sql"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediaservers"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
	"github.com/HolyArrs/holyarrs/app/backend/internal/music"
)

// viewer is the signed-in person's id (1, the owner, when none: as api).
func viewer(ctx context.Context) int64 {
	if who, ok := webserver.From(ctx); ok {
		return who.UserID
	}
	return 1
}

// calendar lists cinema, digital and physical dates of Library movies in
// [from, to); dates are YYYY-MM-DD, default today to today + 30 days.
func (h *Handlers) calendar(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	from := time.Now().UTC().Truncate(24 * time.Hour)
	to := from.AddDate(0, 0, 30)
	var err error
	if v := q.Get("from"); v != "" {
		if from, err = time.Parse("2006-01-02", v); err != nil {
			webserver.Fail(w, http.StatusBadRequest, "from must be YYYY-MM-DD")
			return
		}
		if q.Get("to") == "" {
			to = from.AddDate(0, 0, 30)
		}
	}
	if v := q.Get("to"); v != "" {
		if to, err = time.Parse("2006-01-02", v); err != nil {
			webserver.Fail(w, http.StatusBadRequest, "to must be YYYY-MM-DD")
			return
		}
	}
	if !to.After(from) || to.Sub(from) > 366*24*time.Hour {
		webserver.Fail(w, http.StatusBadRequest, "to must be after from, at most a year later")
		return
	}
	titles, ok := CalendarTitles(q.Get("titles"))
	if !ok {
		webserver.Fail(w, http.StatusBadRequest, "titles must be all, movies, shows or music")
		return
	}
	out, mine, people, err := h.calendarDates(r, from, to, titles)
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	h.calendarArt(r, out)
	personal, _, err := h.personalView(r)
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	libraryEmpty := false
	if len(out) == 0 {
		var one int
		err := h.Store.Read().QueryRowContext(r.Context(), "SELECT 1 FROM titles WHERE state != 'removed' LIMIT 1").Scan(&one)
		if err != nil && err != sql.ErrNoRows {
			webserver.Internal(w, "api", err)
			return
		}
		libraryEmpty = err == sql.ErrNoRows
	}
	answer := map[string]any{"from": from.Format("2006-01-02"), "to": to.Format("2006-01-02"), "titles": titles, "dates": out,
		"my_follows": mine, "people": people, "library_empty": libraryEmpty}
	if personal {
		answer["personal"] = true
	}
	webserver.WriteJSON(w, http.StatusOK, answer)
}

// personalView reports whether the signed-in person sees only their own
// titles: what they follow, and the shows (by id) they watched in the past
// year, so someone who only watches still has dates and a dropped show goes.
func (h *Handlers) personalView(r *http.Request) (bool, []int64, error) {
	who, ok := webserver.From(r.Context())
	if !ok {
		return false, nil, nil
	}
	on, err := accounts.PersonalView(r.Context(), h.Store.Read(), who.UserID)
	if err != nil || !on {
		return false, nil, err
	}
	watching, err := mediaservers.RecentShows(r.Context(), h.Store.Read(), who.UserID, time.Now().AddDate(-1, 0, 0))
	return true, watching, err
}

// calendarDates is what the signed-in person may see in [from, to): the
// Calendar page and the calendar feed both read it.
func (h *Handlers) calendarDates(r *http.Request, from, to time.Time, titles string) ([]calendarRow, int, int, error) {
	es, err := library.Calendar(r.Context(), h.Store.Read(), from, to, titles)
	if err != nil {
		return nil, 0, 0, err
	}
	es = h.calendarPartsOn(es)
	if max := h.KidMax(r); max.Limited() {
		ids := make([]int64, len(es))
		for i, e := range es {
			ids[i] = e.TitleID
		}
		ok, err := h.AllowedTitleIDs(r.Context(), max, ids)
		if err != nil {
			return nil, 0, 0, err
		}
		kept := []library.CalendarEntry{}
		for _, e := range es {
			if ok[e.TitleID] {
				kept = append(kept, e)
			}
		}
		es = kept
	}
	for i := range es {
		if es[i].Poster != "" {
			es[i].Poster = ArtworkLinks([]string{es[i].Poster})[0]
		}
		// An album carries its artist's genres when already known (read at
		// start for every Library artist); the calendar never looks them up.
		if es[i].Kind == "album" && es[i].ArtistMBID != "" {
			es[i].Genres = h.KnownGenres(es[i].ArtistMBID)
		}
	}
	out, mine, people, err := h.calendarFollows(r.Context(), es)
	if err != nil {
		return nil, 0, 0, err
	}
	if titles == library.CalendarAll || titles == library.CalendarShows {
		if h.calendarKindOn("episode") {
			out = append(out, h.waitingEpisodes(r.Context(), from, to, h.KidMax(r))...)
		}
	}
	personal, watching, err := h.personalView(r)
	if err != nil {
		return nil, 0, 0, err
	}
	if personal {
		out = slices.DeleteFunc(out, func(e calendarRow) bool { return !e.Following && !slices.Contains(watching, e.TitleID) })
	}
	ids := make([]int64, 0, len(out))
	for _, e := range out {
		if e.Kind != "album" {
			ids = append(ids, e.TitleID)
		}
	}
	if names := h.localNames(r, ids); len(names) > 0 {
		for i := range out {
			if n, ok := names[out[i].TitleID]; ok && out[i].Kind != "album" {
				out[i].Name = n
			}
		}
	}
	h.localEpisodeNames(r, out)
	return out, mine, people, nil
}

// episodeNamesWait is how long the calendar waits for season texts not yet
// cached; a late answer is cached for the next read.
const episodeNamesWait = 2 * time.Second

// localEpisodeNames puts episode names in the asking page's language, from
// the season texts the show page reads; without one the English name stays.
func (h *Handlers) localEpisodeNames(r *http.Request, rows []calendarRow) {
	lang := metadata.TextLanguage(r)
	if lang == "en" || h.Metadata == nil {
		return
	}
	st, ok := metadata.SeasonTexterFor(r.Context(), h.Metadata)
	if !ok {
		return
	}
	type season struct {
		tmdb string
		n    int
	}
	wanted := map[season][]int{}
	for i, e := range rows {
		if e.TMDB != "" && e.Season != nil && e.Episode != nil && e.EpisodeName != "" {
			k := season{e.TMDB, *e.Season}
			wanted[k] = append(wanted[k], i)
		}
	}
	type answer struct {
		k     season
		texts map[int]metadata.TitleText
	}
	got := make(chan answer, len(wanted))
	ask := context.WithoutCancel(r.Context())
	gate := make(chan struct{}, 8)
	for k := range wanted {
		go func() {
			gate <- struct{}{}
			defer func() { <-gate }()
			texts, _ := st.SeasonText(ask, k.tmdb, k.n, lang)
			got <- answer{k, texts}
		}()
	}
	timer := time.NewTimer(episodeNamesWait)
	defer timer.Stop()
	for range wanted {
		select {
		case a := <-got:
			for _, i := range wanted[a.k] {
				if n := a.texts[*rows[i].Episode].Name; n != "" {
					rows[i].EpisodeName = n
				}
			}
		case <-timer.C:
			return
		case <-r.Context().Done():
			return
		}
	}
}

// calendarRow is a calendar date with who follows its title: following
// says the viewer does; followers are everyone who follows it.
type calendarRow struct {
	library.CalendarEntry
	Following bool               `json:"following,omitempty"`
	Followers []calendarFollower `json:"followers,omitempty"`
	// Banner is the List view's wide picture (textless when a logo goes
	// over it); Logo is the title or artist logo. Both may be empty.
	Banner string `json:"banner,omitempty"`
	Logo   string `json:"logo,omitempty"`
}

// calendarArt adds the List view's banner pictures. Movies and shows get
// the stored card pick (a textless backdrop and the title logo, from
// card_art); albums get the artist's wide picture and logo through our
// metadata server's picture route. Only stored data is read: no outside
// call on the request, and a title without a pick keeps its backdrop.
func (h *Handlers) calendarArt(r *http.Request, rows []calendarRow) {
	lang := metadata.TextLanguage(r)
	ids := map[int64]string{}
	var args []any
	for _, e := range rows {
		if e.Kind != "album" {
			if _, ok := ids[e.TitleID]; !ok {
				ids[e.TitleID] = ""
				args = append(args, e.TitleID)
			}
		}
	}
	db := h.Store.Read()
	for len(args) > 0 {
		chunk := args[:min(len(args), 500)]
		args = args[len(chunk):]
		q, err := db.QueryContext(r.Context(), `SELECT id, kind, COALESCE(CAST(json_extract(source_ids, '$.tmdb') AS TEXT), ''),
			COALESCE(CAST(json_extract(source_ids, '$.tvdb') AS TEXT), ''), COALESCE(CAST(json_extract(source_ids, '$.tvmaze') AS TEXT), '') FROM titles
			WHERE id IN (?`+strings.Repeat(", ?", len(chunk)-1)+`)`, chunk...)
		if err != nil {
			return
		}
		for q.Next() {
			var id int64
			var kind string
			var tmdb, tvdb, tvmaze string
			if q.Scan(&id, &kind, &tmdb, &tvdb, &tvmaze) == nil {
				ids[id] = kind + ":" + mediafiles.TrustedTMDB(kind, tmdb, tvdb, tvmaze)
			}
		}
		_ = q.Close()
	}
	var keys [][2]string
	for _, k := range ids {
		if kind, id, ok := strings.Cut(k, ":"); ok && id != "" && (kind == "movie" || kind == "show") {
			keys = append(keys, [2]string{kind, id})
		}
	}
	got := h.ReadCardArt(r.Context(), keys, lang)
	for i := range rows {
		e := &rows[i]
		if e.Kind == "album" {
			if e.ArtistMBID != "" {
				e.Banner = music.ArtPrefix + "wide/" + e.ArtistMBID
				e.Logo = music.ArtPrefix + "logo/" + e.ArtistMBID
			}
			continue
		}
		kind, id, _ := strings.Cut(ids[e.TitleID], ":")
		row, ok := got[CardKey(kind, id, lang)]
		if !ok {
			row, ok = got[CardKey(kind, id, "en")]
		}
		if !ok {
			continue
		}
		e.Logo = row.Logo
		// A backdrop with the title printed on it is never used under a logo.
		if row.Art != "" && !row.HasTitle {
			e.Banner = row.Art
		}
	}
}

type calendarFollower struct {
	ID     int64   `json:"id"`
	Name   string  `json:"name"`
	Avatar *string `json:"avatar,omitempty"`
	Me     bool    `json:"me,omitempty"`
}

// calendarFollows adds who follows each date's title, and says how many
// titles the viewer follows in all and how many people use this server.
func (h *Handlers) calendarFollows(ctx context.Context, es []library.CalendarEntry) ([]calendarRow, int, int, error) {
	db := h.Store.Read()
	me := viewer(ctx)
	var mine, people int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM follows f JOIN titles t ON t.id = f.title_id
		WHERE f.user_id = ? AND t.state != 'removed'`, me).Scan(&mine); err != nil {
		return nil, 0, 0, err
	}
	// Shows followed before they are in the Library count too: their dates are on the calendar.
	var waiting int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM tmdb_follows WHERE user_id = ? AND kind = 'show'", me).Scan(&waiting); err != nil {
		return nil, 0, 0, err
	}
	mine += waiting
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM users WHERE state = 'active'").Scan(&people); err != nil {
		return nil, 0, 0, err
	}
	type who struct {
		seen []calendarFollower
		me   bool
	}
	by := map[int64]*who{}
	var ids []any
	for _, e := range es {
		if by[e.TitleID] == nil {
			by[e.TitleID] = &who{}
			ids = append(ids, e.TitleID)
		}
	}
	for len(ids) > 0 {
		chunk := ids[:min(len(ids), 500)]
		ids = ids[len(chunk):]
		rows, err := db.QueryContext(ctx, `SELECT f.title_id, u.id, u.name, (SELECT etag FROM user_avatars WHERE user_id = u.id)
			FROM follows f JOIN users u ON u.id = f.user_id
			WHERE u.state != 'disabled' AND f.title_id IN (?`+strings.Repeat(", ?", len(chunk)-1)+`) ORDER BY f.created_at, u.id`, chunk...)
		if err != nil {
			return nil, 0, 0, err
		}
		for rows.Next() {
			var tid, uid int64
			var name string
			var etag sql.NullString
			if err := rows.Scan(&tid, &uid, &name, &etag); err != nil {
				rows.Close()
				return nil, 0, 0, err
			}
			w := by[tid]
			if uid == me {
				w.me = true
			}
			f := calendarFollower{ID: uid, Name: strings.TrimSpace(name), Me: uid == me}
			if etag.Valid && etag.String != "" {
				u := "/api/v1/users/" + strconv.FormatInt(uid, 10) + "/avatar?v=" + etag.String
				f.Avatar = &u
			}
			w.seen = append(w.seen, f)
		}
		if err := rows.Close(); err != nil {
			return nil, 0, 0, err
		}
	}
	out := make([]calendarRow, len(es))
	for i, e := range es {
		w := by[e.TitleID]
		out[i] = calendarRow{CalendarEntry: e, Following: w.me, Followers: w.seen}
	}
	return out, mine, people, nil
}

// calendarKindOn says whether the part a Calendar entry kind belongs to is
// on (or safe mode shows every part). Movie dates, episodes and albums
// belong to Movies, Shows and Music.
func (h *Handlers) calendarKindOn(kind string) bool {
	title := "movie"
	switch kind {
	case "episode":
		title = "show"
	case "album":
		title = "artist"
	}
	p, ok := parts.ForTitleKind(title)
	if !ok || h.PartOn == nil || h.PartOn(p) {
		return true
	}
	return h.Parts != nil && h.Parts.SafeMode
}

// calendarPartsOn drops the entries of a part that is turned off, so what
// was kept after it was switched off does not show on the Calendar or in
// its feed.
func (h *Handlers) calendarPartsOn(es []library.CalendarEntry) []library.CalendarEntry {
	return slices.DeleteFunc(es, func(e library.CalendarEntry) bool { return !h.calendarKindOn(e.Kind) })
}
