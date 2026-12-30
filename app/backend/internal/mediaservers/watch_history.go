package mediaservers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Watch history: what every account on Plex (the owner token's history of
// every account, as Tautulli reads it), Jellyfin and Emby watched, for the
// Library titles. Read on a schedule only while the owner keeps it on, and
// never sent to /live, Activity, alerts or Job results.

// watchStateKey is one row of a pass, before plays are added up.
type watchStateKey struct {
	account         string
	title           int64
	season, episode int
}

// watchPass adds up one server's answers into rows.
type watchPass struct {
	names map[string]string
	rows  map[watchStateKey]*watchRow
}

func newWatchPass() *watchPass {
	return &watchPass{names: map[string]string{}, rows: map[watchStateKey]*watchRow{}}
}

func (p *watchPass) add(account string, title int64, season, episode, plays int, at *time.Time) {
	k := watchStateKey{account, title, season, episode}
	r := p.rows[k]
	if r == nil {
		kind := "movie"
		if season != 0 || episode != 0 {
			kind = "episode"
		}
		r = &watchRow{account: account, title: title, kind: kind, season: season, episode: episode}
		p.rows[k] = r
	}
	r.plays += max(plays, 1)
	if at != nil && (r.last == nil || at.After(*r.last)) {
		r.last = at
	}
}

func (p *watchPass) list() []watchRow {
	out := make([]watchRow, 0, len(p.rows))
	for _, r := range p.rows {
		r.name = p.names[r.account]
		out = append(out, *r)
	}
	return out
}

// ReadWatchHistory reads every switched-on media server's watch history and
// keeps it in watch_state, a whole pass per server: a server with a failed
// or too-big page keeps the rows of its last whole pass.
func (l *Linker) ReadWatchHistory(ctx context.Context) error {
	ctx = background(ctx)
	for !l.reading.TryLock() { // another read is going
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
	defer l.reading.Unlock()
	if !WatchHistoryOn(ctx, l.Store.Read()) {
		return nil
	}
	ctx = withMatchGen(ctx, l.Store.Read())
	ms, err := enabledServers(ctx, l.Store.Read())
	if err != nil {
		return err
	}
	trakt, err := l.Trakt.Readers(ctx)
	if err != nil {
		return err
	}
	if err := keepTraktWatchState(ctx, l.Store, trakt); err != nil {
		return err
	}
	simkl, err := l.Simkl.Readers(ctx)
	if err != nil {
		return err
	}
	if err := keepSimklWatchState(ctx, l.Store, simkl); err != nil {
		return err
	}
	if len(ms) == 0 && len(trakt) == 0 && len(simkl) == 0 {
		return nil
	}
	keys, err := mediafiles.TitlesBySourceID(ctx, l.Store.Read())
	if err != nil {
		return err
	}
	var errs []error
	for _, m := range ms {
		if isPlugin(m) {
			if err := l.readPluginWatch(ctx, m, keys); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				log.Printf("media servers: %s: watch history: %v", m.Name, err)
				errs = append(errs, fmt.Errorf("%s: %w", m.Name, err))
			}
			continue
		}
		if m.TokenSecretID == nil || refreshOnly(m) {
			continue
		}
		var p *watchPass
		if m.Kind == "plex" {
			err = l.readPlexWatch(ctx, m, keys)
		} else if m.Kind == "silo" {
			p, err = l.siloWatchPass(ctx, m, keys)
		} else if m.Kind == "kodi" {
			p, err = l.kodiWatchPass(ctx, m, keys)
		} else {
			p, err = l.jellyWatchPass(ctx, m, keys)
		}
		if err == nil && p != nil {
			err = replaceWatchState(ctx, l.Store, m.ID, p.list(), time.Now().UTC())
		}
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			log.Printf("media servers: %s: watch history: %v", m.Name, err)
			errs = append(errs, fmt.Errorf("%s: %w", m.Name, err))
		}
	}
	// Each person's Trakt history on its own: one person's failure keeps
	// everyone else's rows.
	for _, person := range trakt {
		if err := l.readTraktHistory(ctx, person, keys); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			log.Printf("media servers: Trakt (person %d): watch history: %v", person, err)
			errs = append(errs, fmt.Errorf("Trakt: %w", err))
		}
	}
	for _, person := range simkl {
		if err := l.readSimklHistory(ctx, person, keys); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			log.Printf("media servers: Simkl (person %d): watch history: %v", person, err)
			errs = append(errs, fmt.Errorf("Simkl: %w", err))
		}
	}
	return errors.Join(errs...)
}

// ReadWatchHistorySoon reads the watch history now, in the background, so
// turning it on or adding a media server does not wait for the next
// scheduled read. Stop ends it; Wait waits for it.
func (l *Linker) ReadWatchHistorySoon() {
	if l.Paused {
		return
	}
	l.mu.Lock()
	if l.stopped { // shutting down: Wait would wait for it
		l.mu.Unlock()
		return
	}
	if l.stopRead != nil {
		l.stopRead() // a newer read replaces one still going
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	l.stopRead = cancel
	l.wg.Add(1)
	l.mu.Unlock()
	go func() {
		defer l.wg.Done()
		defer cancel()
		jobs.Guard("media_servers", func() {
			if err := l.ReadWatchHistory(ctx); err != nil && ctx.Err() == nil {
				log.Printf("media servers: watch history: %v", err)
			}
		})
	}()
}

// readWatchFirst reads the watch history before a run of rules that use it,
// when the last read is not from just now: this app or a server was off, and
// the next scheduled read may come after the run. When a server cannot be
// read, its old rows count until they are watchStale.
func (c *Cleanup) readWatchFirst(ctx context.Context) {
	l, q := c.linker.Load(), c.Store.Read()
	if l == nil || !WatchHistoryOn(ctx, q) {
		return
	}
	rules, err := listCleanupRules(ctx, q)
	if err != nil || !slices.ContainsFunc(rules, func(r CleanupRule) bool { return r.State == "on" && readsWatch(r) }) {
		return
	}
	if why, err := watchHistoryOld(ctx, q, c.now(), keptFresh); err == nil && why == "" {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute) // imports wait behind this Job
	defer cancel()
	if err := l.ReadWatchHistory(ctx); err != nil {
		log.Printf("clean-up rules: watch history: %v", err)
	}
}

// Watched sums what each account watched, most plays first. An account
// linked to a person here carries that person and their picture; any other
// keeps only its media-server name.
func Watched(ctx context.Context, q watchReader) (WatchedSummary, error) {
	out, err := watchedRows(ctx, q)
	if err != nil {
		return out, err
	}
	links := map[string]map[string]accounts.LinkedPerson{}
	var names map[int64]string
	for i := range out.People {
		p := &out.People[i]
		if p.ServerKind == "trakt" { // linked by the Trakt sign-in
			if names == nil {
				if names, err = accounts.UserNames(ctx, q); err != nil {
					return out, err
				}
			}
			p.UserName = names[*p.UserID]
			continue
		}
		byID, ok := links[p.provider]
		if !ok {
			if byID, err = accounts.LinkedPeople(ctx, q, p.provider); err != nil {
				return out, err
			}
			links[p.provider] = byID
		}
		lp, ok := byID[p.account]
		if !ok && p.ServerKind == "plex" && p.account == "1" {
			// The server's own owner is account 1 there, not the plex.tv id
			// the link keeps; their Plex name still matches.
			lp, ok = byPlexName(byID, p.Name)
		}
		if ok {
			p.Linked, p.UserID, p.UserName = true, &lp.ID, lp.Name
		}
	}
	pictures, err := accounts.AvatarURLs(ctx, q)
	if err != nil {
		return out, err
	}
	for i := range out.People {
		if p := &out.People[i]; p.UserID != nil {
			p.Avatar = pictures[*p.UserID]
		}
		if p := &out.People[i]; p.Avatar == nil && hasPictures(p.ServerKind) {
			p.Avatar = serverPicture(p.server, p.account)
		}
	}
	return out, nil
}

// byPlexName is the one Plex link with this Plex name.
func byPlexName(links map[string]accounts.LinkedPerson, name string) (accounts.LinkedPerson, bool) {
	var found accounts.LinkedPerson
	n := 0
	for _, lp := range links {
		if name != "" && strings.EqualFold(lp.ExtName, name) {
			found, n = lp, n+1
		}
	}
	return found, n == 1
}

// plexTitleKeys maps the ratingKey of every movie and show on the server to
// its Library title, by the ids in its Guid tags (and old agents' guid).
func (l *Linker) plexTitleKeys(ctx context.Context, m domain.MediaServer, keys map[string]int64) (movies, shows map[string]int64, err error) {
	movies, shows = map[string]int64{}, map[string]int64{}
	err = l.plexItems(ctx, m, keys, func(kind string, it plexItem, title int64) {
		if kind == "show" {
			shows[it.ratingKey] = title
		} else {
			movies[it.ratingKey] = title
		}
	})
	if err != nil {
		return nil, nil, err
	}
	return movies, shows, nil
}

// jellyItem is one played movie or episode in a Jellyfin or Emby answer.
type jellyItem struct {
	Type              string            `json:"Type"`
	ProviderIDs       map[string]string `json:"ProviderIds"`
	SeriesID          string            `json:"SeriesId"`
	ParentIndexNumber *int
	IndexNumber       *int
	UserData          struct {
		PlayCount      int    `json:"PlayCount"`
		LastPlayedDate string `json:"LastPlayedDate"`
	} `json:"UserData"`
}

// jellyWatchPass reads a Jellyfin or Emby server's series, its users and
// each user's played movies and episodes, a page at a time.
func (l *Linker) jellyWatchPass(ctx context.Context, m domain.MediaServer, keys map[string]int64) (*watchPass, error) {
	// Every copy counts: a show in two libraries is two series here, each
	// with its own episodes.
	seriesTitle := map[string]int64{}
	if err := l.jellyWalk(ctx, m, "", "Series", func(item string, ids []string) {
		seriesTitle[item] = titleOfIDs("show", ids, keys)
	}); err != nil {
		return nil, err
	}
	b, err := l.do(ctx, m, http.MethodGet, "/Users", nil)
	if err != nil {
		return nil, err
	}
	var us []struct {
		ID   string `json:"Id"`
		Name string `json:"Name"`
	}
	if err := json.Unmarshal(b, &us); err != nil {
		return nil, errors.New("the server's answer was not a user list")
	}
	p := newWatchPass()
	for _, u := range us {
		p.names[u.ID] = u.Name
		for start := 0; ; start += watchPage {
			b, err := l.do(ctx, m, http.MethodGet, "/Users/"+url.PathEscape(u.ID)+"/Items?Recursive=true&IncludeItemTypes=Movie,Episode&IsPlayed=true&Fields=ProviderIds&EnableImages=false"+
				"&StartIndex="+strconv.Itoa(start)+"&Limit="+strconv.Itoa(watchPage), nil)
			if err != nil {
				return nil, err
			}
			var r struct{ Items []jellyItem }
			if err := json.Unmarshal(b, &r); err != nil {
				return nil, errors.New("the server's answer was not a played list")
			}
			for _, it := range r.Items {
				var at *time.Time
				if t, err := time.Parse(time.RFC3339Nano, it.UserData.LastPlayedDate); err == nil {
					t = t.UTC()
					at = &t
				}
				switch it.Type {
				case "Movie":
					if id := titleOfIDs("movie", jellyIDs(it.ProviderIDs), keys); id != 0 {
						p.add(u.ID, id, 0, 0, it.UserData.PlayCount, at)
					}
				case "Episode":
					if id := seriesTitle[it.SeriesID]; id != 0 && it.ParentIndexNumber != nil && it.IndexNumber != nil && *it.IndexNumber > 0 {
						p.add(u.ID, id, *it.ParentIndexNumber, *it.IndexNumber, it.UserData.PlayCount, at)
					}
				}
			}
			if len(r.Items) < watchPage {
				break
			}
		}
	}
	return p, nil
}
