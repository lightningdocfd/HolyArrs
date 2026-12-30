package discover

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// waitingShowTTL is how long a followed show's episode list is kept, so the
// calendar does not ask the metadata source on every page open.
const waitingShowTTL = 6 * time.Hour

type waitingShow struct {
	at   time.Time
	show metadata.Show
	ok   bool
}

type waitingShows struct {
	mu sync.Mutex
	by map[string]waitingShow
}

func (c *waitingShows) get(ctx context.Context, src func(string) (metadata.ShowProvider, error), tmdb string) (metadata.Show, bool) {
	c.mu.Lock()
	w, hit := c.by[tmdb]
	c.mu.Unlock()
	if hit && time.Since(w.at) < waitingShowTTL {
		return w.show, w.ok
	}
	p, err := src("tmdb")
	if err != nil {
		return w.show, w.ok // keep an older answer when there is one
	}
	cctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	s, err := p.Show(cctx, "tmdb:"+tmdb)
	if err != nil {
		return w.show, w.ok
	}
	c.mu.Lock()
	if c.by == nil {
		c.by = map[string]waitingShow{}
	}
	c.by[tmdb] = waitingShow{at: time.Now(), show: s, ok: true}
	c.mu.Unlock()
	return s, true
}

// waitingShowCap is how many waiting shows the calendar reads at most; the
// viewer's own come first.
const waitingShowCap = 30

// waitingEpisodes are the episodes in [from, to) of shows people follow that
// are not in the Library yet (the follow waits for the show to be added),
// with who follows each, like Library rows. They have no title or item id;
// the show's TMDB id names them. kidMax hides shows above a Kid's limit.
func (h *Handlers) waitingEpisodes(ctx context.Context, from, to time.Time, kidMax metadata.View) []calendarRow {
	if h.ShowSource == nil || kidMax.Hides("show") {
		return nil
	}
	me := viewer(ctx)
	rows, err := h.Store.Read().QueryContext(ctx, `SELECT f.tmdb_id, u.id, u.name, (SELECT etag FROM user_avatars WHERE user_id = u.id)
		FROM tmdb_follows f JOIN users u ON u.id = f.user_id
		WHERE f.kind = 'show' AND u.state != 'disabled'
		AND NOT EXISTS (SELECT 1 FROM titles t WHERE t.kind = 'show' AND t.state != 'removed' AND json_extract(t.source_ids, '$.tmdb') = f.tmdb_id AND `+mediafiles.TrustedTMDBSQL+`)
		ORDER BY (u.id != ?), f.created_at, u.id`, me)
	if err != nil {
		return nil
	}
	var ids []string
	who := map[string][]calendarFollower{}
	for rows.Next() {
		var id string
		var uid int64
		var name string
		var etag sql.NullString
		if rows.Scan(&id, &uid, &name, &etag) != nil {
			continue
		}
		if _, seen := who[id]; !seen {
			if len(ids) == waitingShowCap {
				continue
			}
			ids = append(ids, id)
		}
		f := calendarFollower{ID: uid, Name: strings.TrimSpace(name), Me: uid == me}
		if etag.Valid && etag.String != "" {
			u := "/api/v1/users/" + strconv.FormatInt(uid, 10) + "/avatar?v=" + etag.String
			f.Avatar = &u
		}
		who[id] = append(who[id], f)
	}
	_ = rows.Close()
	var out []calendarRow
	for _, id := range ids {
		s, ok := h.waiting.get(ctx, h.ShowSource, id)
		if !ok || (kidMax.Max != "" && !kidMax.Allows("show", s.Rating)) {
			continue
		}
		mine := false
		for _, f := range who[id] {
			mine = mine || f.Me
		}
		year := s.Year
		perSeason, lastEp := map[int]int{}, map[int]int{}
		for _, ep := range s.Episodes {
			perSeason[ep.Season]++
			lastEp[ep.Season] = max(lastEp[ep.Season], ep.Number)
		}
		for _, ep := range s.Episodes {
			if ep.AirDate == nil && ep.AirDay == "" {
				continue
			}
			e := library.CalendarEntry{Name: s.Name, Kind: "episode", TMDB: id, Poster: s.Poster, Backdrop: s.Backdrop,
				Season: intp(ep.Season), Episode: intp(ep.Number), EpisodeName: ep.Name, AirDay: ep.AirDay, Timed: ep.Timed,
				Runtime: ep.Runtime, Network: s.Network, Still: ep.Still, SeasonTotal: perSeason[ep.Season], SeasonLast: lastEp[ep.Season]}
			if year > 0 {
				e.Year = &year
			}
			if e.Runtime == 0 {
				e.Runtime = s.Runtime
			}
			if ep.Timed && ep.AirDate != nil {
				e.Date = ep.AirDate.UTC()
				if e.AirDay == "" {
					e.AirDay = e.Date.Format("2006-01-02")
				}
			} else {
				d, err := time.Parse("2006-01-02", e.AirDay)
				if err != nil {
					continue
				}
				e.Date = d
			}
			end := e.Date
			if !e.Timed {
				end = e.Date.AddDate(0, 0, 1)
			}
			if !e.Date.Before(to) || !end.After(from) {
				continue
			}
			out = append(out, calendarRow{CalendarEntry: e, Following: mine, Followers: who[id]})
		}
	}
	return out
}

func intp(n int) *int { return &n }
