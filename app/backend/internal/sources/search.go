package sources

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasepolicy"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// Searcher runs the search jobs.
type Searcher struct {
	Store *database.Store
	Live  Publisher
	// OnChosen is told when a release is chosen for a Slot, to send it to a Downloader.
	OnChosen func(ctx context.Context, slotID, releaseID int64)
	// OnTurnedDown is told when a person turns a Release down, for Slots whose send still waits.
	OnTurnedDown func(ctx context.Context, releaseID int64, by domain.Actor)
	// SettleGone settles a Slot's download its Downloader no longer has, before a
	// pick by hand is refused for it. Nil means never.
	SettleGone func(ctx context.Context, slotID int64) bool
	// NoDownloadWaited is the SQL that is true when the Slot's Download column col
	// is one a missing search need not wait for. Nil means only an empty column.
	NoDownloadWaited func(col string) string
	// LiveTorrents lists the info hashes a send would refuse as another Download's, each with its Release. Nil means none.
	LiveTorrents func(ctx context.Context) (map[string]int64, error)
	// SharesTorrent says these Slots can join the running Download of a torrent. Nil means never.
	SharesTorrent func(ctx context.Context, slotIDs []int64, hash string) bool
	// DownloadLive says a Download is still in its Downloader. Nil means never.
	DownloadLive func(ctx context.Context, downloadID int64) bool
	// Secrets opens a Source's secret_ref, its API key. Nil means no keys.
	Secrets SecretReader
	// Queue takes the searches a missing search queues.
	Queue *jobs.Queue
	// PackReady says a qBittorrent HolyArrs may change takes a show's torrents,
	// so a season pack can be fetched a few episodes at a time. Nil means no.
	PackReady func(ctx context.Context, titleTags []string) bool
	// SourcesOn says the Sources part is on. Off, only searches a person asks
	// for run (see sourcesOff). Nil means on.
	SourcesOn func() bool
	// DeadRoutes says which protocols have no Downloader that is moving after a stall, and until when a Release for them waits. Nil means none.
	DeadRoutes func(ctx context.Context, now time.Time) (map[string]time.Time, error)
	// HasDownloader says a Downloader takes the protocol. Nil means yes.
	HasDownloader func(ctx context.Context, protocol string) bool
	// SendWait is how long a pick by hand waits for its send, so the page can
	// say whether the Downloader got it. Zero answers at once.
	SendWait time.Duration
	// Scrape asks trackers for the real seeder count of torrents before they are judged. Nil means a real UDP scrape.
	Scrape ScrapeFunc
	// ReleasePolicy asks a release-policy provider plugin (by plugin id) about one
	// batch of candidates; active is asked right before each job goes out, and a false stops the lookup. Nil means no provider is wired: every profile
	// follows the stock picker.
	ReleasePolicy func(ctx context.Context, provider string, req releasepolicy.Request, active func() bool) (releasepolicy.Answer, error)
	// ReleasePolicyLive says the provider is still installed, granted and
	// enabled. Checked just before a pick it shaped settles. Nil means yes.
	ReleasePolicyLive func(provider string) bool

	// SendOutside hands a Release from a followed group to a Downloader as an
	// outside download (0: the first that takes the protocol) and returns
	// that Downloader's name. Nil: such Releases cannot be sent.
	SendOutside func(ctx context.Context, downloaderID int64, protocol, name, link, infoHash string, src domain.Source) (string, error)

	// ReleaseFiles reads a torrent Release's file list from its .torrent,
	// for a release check's Files. Nil: the list cannot be read.
	ReleaseFiles func(ctx context.Context, rel domain.Release) (any, error)

	// SearchMovies looks films up by name and year, to tell apart films whose
	// names differ little. Nil: not looked up.
	SearchMovies func(ctx context.Context, name string, year int) ([]metadata.Movie, error)

	// OnRecovered is told when a failing Source answers again. Nil: no one.
	OnRecovered func(ctx context.Context)

	lastTries lastTries
	// discographyMu: see lockDiscography.
	discographyMu sync.Mutex

	// announceMu serialises OnAnnounce and guards the wanted Titles it keeps.
	announceMu      sync.Mutex
	announceRefs    *keptRefs
	announceRefsAt  time.Time
	announceRefsFor time.Duration // how long they are kept; 0: announceRefsFor
	mu              sync.Mutex
	clients         map[int64]*Client
	onAsk           func(name string)
	quietMu         sync.Mutex
	quietCalls      map[int64]*quietSourceCalls
	// names are the Library's show names kept for a short time (libraryNames).
	namesMu  sync.Mutex
	names    *sharedNames
	namesAt  time.Time
	namesFor time.Duration // how long they are kept; 0: sharedNamesFor
	// checks keeps the results of release checks (HandleCheck).
	checks checkStore
}

func (s *Searcher) publish(topic string, data any) {
	if s.Live != nil {
		s.Live.Publish(topic, data)
	}
}

// client keeps one Client per Source so its limits hold across jobs. A Source
// whose settings, key or proxy changed gets a new Client.
func (s *Searcher) client(ctx context.Context, src domain.Source) (*Client, error) {
	cfg, err := ConfigFor(ctx, src, s.Secrets)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if c := s.clients[src.ID]; c != nil && sameConfig(c.cfg, cfg) {
		return c, nil
	}
	c := s.newClient(src.ID, cfg, s.clients[src.ID])
	if s.clients == nil {
		s.clients = map[int64]*Client{}
	}
	s.clients[src.ID] = c
	return c, nil
}

func sameConfig(a, b Config) bool {
	// a went through New, which fills in a timeout and window; do the same to b.
	if b.Timeout <= 0 {
		b.Timeout = 30 * time.Second
	}
	if b.Window <= 0 {
		b.Window = time.Hour
	}
	proxy := func(c Config) string {
		if c.Proxy == nil {
			return ""
		}
		return c.Proxy.String()
	}
	return a.URL == b.URL && a.APIKey == b.APIKey && a.AllowLocal == b.AllowLocal && a.Format == b.Format && a.Protocol == b.Protocol &&
		a.GapMS == b.GapMS && a.PerWindow == b.PerWindow && a.Window == b.Window && a.Timeout == b.Timeout &&
		a.SiteUser == b.SiteUser && sameLogin(a.Login, b.Login) && proxy(a) == proxy(b) && a.ProxyAllowLocal == b.ProxyAllowLocal && a.Site == b.Site && a.BotCheckPin == b.BotCheckPin
}

func sameLogin(a, b *siteLogin) bool {
	if a == nil || b == nil {
		return a == b
	}
	// The marks too: the same password saved again is a new secret.
	return a.address == b.address && a.user == b.user && a.passMark == b.passMark && a.hasSecond == b.hasSecond && a.secondMark == b.secondMark
}

// hidden marks where a Source key was taken out of a stored link. The number
// says which key value and the letter which spelling: r as it is, q
// query-escaped, p path-escaped.
const hidden = "HOLYARRSKEY"

// secretValues lists the key values a result link may carry: a Torznab or
// Newznab apikey, or the values in an rss Source's key, then the passkeys its
// URL path holds.
func secretValues(cfg Config) []string {
	if cfg.APIKey == "" && len(cfg.PathKeys) == 0 {
		return nil
	}
	var out []string
	if cfg.Login != nil {
		// Whole: a password may hold & or ;, which part a key's values below.
		for _, v := range []string{cfg.Login.pass, cfg.Login.second} {
			if len(v) >= 4 && !slices.Contains(out, v) {
				out = append(out, v)
			}
		}
	} else if cfg.Format != "rss" && cfg.Format != "site" {
		if cfg.APIKey != "" {
			out = append(out, cfg.APIKey)
		}
	} else if cfg.Site == "iptorrents" && strings.Contains(cfg.APIKey, "://") {
		// A pasted IPTorrents link: only its passkey is secret, not its
		// path words, categories or search text.
		if v := iptKeys(cfg.APIKey, cfg.SiteUser).passkey; len(v) >= 4 {
			out = append(out, v)
		}
	} else {
		for _, part := range strings.FieldsFunc(cfg.APIKey, func(r rune) bool { return r == '&' || r == ';' }) {
			_, v, named := strings.Cut(part, "=")
			if !named {
				// A built-in site's key stored on its own, such as a passkey.
				v = strings.TrimSpace(part)
			}
			if u, err := url.QueryUnescape(v); err == nil {
				v = u
			}
			if len(v) >= 4 && !slices.Contains(out, v) {
				out = append(out, v)
			}
		}
	}
	// Path passkeys come after the others, so stored markers keep their number.
	for _, v := range cfg.PathKeys {
		if len(v) >= 4 && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

type spelling struct{ marker, value string }

// spellings lists every key value as it may be written in a link, longest
// first, each with its own marker.
func spellings(keys []string) []spelling {
	var out []spelling
	for i, k := range keys {
		for _, f := range []struct {
			tag string
			v   string
		}{{"r", k}, {"q", url.QueryEscape(k)}, {"p", url.PathEscape(k)}} {
			out = append(out, spelling{fmt.Sprintf("%s%d%s", hidden, i, f.tag), f.v})
		}
	}
	slices.SortStableFunc(out, func(a, b spelling) int { return len(b.value) - len(a.value) })
	return out
}

// cleanLink takes the Source's key values out of a result link, in the query
// or the path, so a stored release never holds the secret. A download key the
// site put in the link itself stays: the Downloader needs it to fetch the file.
// Messages hide it with the rest of the address.
func cleanLink(link string, keys []string) string {
	return hideKeys(strings.ReplaceAll(link, hidden, "HOLYARRS-KEY"), keys)
}

// hideKeys swaps the key values in a link for their markers and keeps the
// markers it already holds.
func hideKeys(link string, keys []string) string {
	for _, sp := range spellings(keys) {
		if sp.value != "" {
			link = strings.ReplaceAll(link, sp.value, sp.marker)
		}
	}
	return link
}

// revealLink puts the key values back into a link cleanLink cleaned.
func revealLink(link string, keys []string) (string, error) {
	if !strings.Contains(link, hidden) {
		return link, nil
	}
	sp := spellings(keys)
	for i := len(sp) - 1; i >= 0; i-- {
		link = strings.ReplaceAll(link, sp[i].marker, sp[i].value)
	}
	if strings.Contains(link, hidden) {
		return "", errors.New("the Release link needs a Source key that has changed or gone; search again")
	}
	return link, nil
}

// GrabLink is the link to hand a Downloader for a release: the stored link
// with the Source's key, read from the vault, put back.
func GrabLink(ctx context.Context, s *database.Store, sec SecretReader, rel domain.Release) (string, error) {
	hasHidden := strings.Contains(rel.LinkRef, hidden)
	if !hasHidden && (strings.HasPrefix(rel.LinkRef, "magnet:") || rel.SourceID == 0 || s == nil) {
		return rel.LinkRef, nil
	}
	var src domain.Source
	if err := database.Get(ctx, s.Read(), "sources", rel.SourceID, &src); err != nil {
		if !hasHidden && errors.Is(err, database.ErrNotFound) {
			return rel.LinkRef, nil // a plain link never needed its Source, so it outlives it
		}
		return "", fmt.Errorf("the Release's Source: %w", err)
	}
	// A Release stored by an older version may still hold a link that names no server.
	return grabWithSource(ctx, src, sec, fullLink(src.URL, src.Format, rel.LinkRef), hasHidden)
}

func toMap(v any) map[string]any {
	b, _ := json.Marshal(v)
	m := map[string]any{}
	_ = json.Unmarshal(b, &m)
	return m
}

type found struct {
	lost  bool // a stored Release that lost a pick before, see feedLosers
	src   domain.Source
	item  Item
	keys  []string
	relID int64
	// byID: a stored Release that was matched by the id its Source gave.
	byID    bool
	otherID string // why it was refused when that id was another show's; the id is not stored
	// taken: already chosen for another album of the same Version, so taking it for one more is no new download.
	taken bool
	// sameHash: the names of the listings of this torrent that dedupe left out.
	sameHash []string
}

// Handle searches every enabled Source for the job's Slot, judges each
// release with the Version's pick rules, stores them with their verdicts and
// moves the Slot to chosen, held or back to where it was.
//
// Params: by_hand (a person asked: the protocol wait is skipped, and the
// release gate with a warning), choose (default true; false only judges and
// stores, for a person to choose from), skip_gate (a bulk search while the
// gate setting is off).
func (s *Searcher) Handle(ctx context.Context, r *jobs.Run) error {
	if r.Job.Subject == nil || r.Job.Subject.Type != "slot" {
		return errors.New("search_slot needs a slot subject")
	}
	if s.sourcesOff(r) {
		return nil
	}
	slotID := r.Job.Subject.ID
	by := jobActor(r)
	c, err := s.loadSlot(ctx, slotID)
	if err != nil {
		return err
	}
	// An artist is searched through its albums.
	if c.ti.Kind == "artist" {
		return s.queueAlbumFor(ctx, r, c)
	}
	handSearch, _ := r.Job.Params["by_hand"].(bool)
	skipGate, _ := r.Job.Params["skip_gate"].(bool)
	show := false
	if v, ok := r.Job.Params["choose"].(bool); ok && !v {
		show = true
	}
	// A look-only Library folder never takes a download: only a search that lists Releases runs for it.
	if !show && mediafiles.SlotLookOnly(ctx, s.Store.Read(), slotID) {
		r.SetResult(map[string]any{"skipped": mediafiles.ErrLookOnly.Error()})
		return nil
	}
	from := c.sl.State
	// Only an automatic search about to look for an empty episode is held.
	if !handSearch && !show && (from == mediafiles.SlotWanted || from == mediafiles.SlotStalled || from == mediafiles.SlotFailed ||
		from == mediafiles.SlotRejected || from == mediafiles.SlotNotOutYet && skipGate) {
		if held, err := s.leftoverHolds(ctx, c); err != nil {
			return err
		} else if held != "" {
			s.touchSearched(ctx, c.it.ID)
			r.SetResult(map[string]any{"skipped": held})
			return nil
		}
	}
	// A person's search for a copy whose file is gone from disk looks for a
	// new one; searches HolyArrs runs on its own still leave it alone. A
	// protected copy is skipped: no Release may replace it.
	gone := false
	if handSearch && !show && from == mediafiles.SlotInLibrary {
		var protected bool
		gone, protected = s.copyGone(ctx, c.sl)
		if gone && protected {
			r.SetResult(map[string]any{"skipped": "the copy in this Slot is protected"})
			return nil
		}
	}
	switch {
	case show:
	case gone:
		if err := mediafiles.MoveSlot(ctx, s.Store, slotID, mediafiles.SlotSearching, searchingGone, by); err != nil {
			return err
		}
		s.publish("slot", map[string]any{"id": slotID, "state": mediafiles.SlotSearching})
	case from == mediafiles.SlotNotOutYet && (handSearch || skipGate),
		from == mediafiles.SlotWanted, from == mediafiles.SlotBetterWanted, from == mediafiles.SlotStalled && handSearch, from == mediafiles.SlotFailed, from == mediafiles.SlotRejected:
		if err := mediafiles.MoveSlot(ctx, s.Store, slotID, mediafiles.SlotSearching, "searching", by); err != nil {
			return err
		}
		s.publish("slot", map[string]any{"id": slotID, "state": mediafiles.SlotSearching})
	// A person chose to search again from a decision they had to make.
	case from == mediafiles.SlotNeedsADecision && handSearch:
		if err := mediafiles.MoveSlot(ctx, s.Store, slotID, mediafiles.SlotSearching, "searching again by hand", by); err != nil {
			return err
		}
		s.publish("slot", map[string]any{"id": slotID, "state": mediafiles.SlotSearching})
	case from == mediafiles.SlotSearching, from == mediafiles.SlotHeld && (handSearch || mediafiles.WaitsForLimit(c.sl)):
	default:
		r.SetResult(map[string]any{"skipped": "slot is " + string(from)})
		return nil
	}

	if !show {
		defer func() {
			ctx := context.WithoutCancel(ctx)
			to := s.restSlot(ctx, &c.sl, from, c.hasFile)
			if from == mediafiles.SlotNeedsADecision {
				to = from
			}
			_ = s.endSearch(ctx, slotID, to, "the search stopped before it finished", false, by)
		}()
	}

	now := time.Now().UTC()
	words := searchWords(r)
	withWords(&c.ti, words)
	ti := c.ti
	q := Query{Title: ti.SearchName(), IMDb: ti.SourceIDs["imdb"], Aliases: ti.SearchAliases()}
	if ti.Year != nil {
		q.Year = *ti.Year
	}
	q.TMDb, _ = strconv.Atoi(ti.SourceIDs["tmdb"])
	isShow := ti.Kind == "show"
	if !isShow && ti.Kind != "movie" {
		r.SetResult(map[string]any{"skipped": "a " + ti.Kind + " is not searched as a movie"})
		return nil
	}
	// out follows the Slot state, except that a person's search for an episode
	// whose air time is still ahead stays a not-out search even after a failed
	// try moved its Slot.
	out := from != mediafiles.SlotNotOutYet && !(handSearch && c.it.AirDate != nil && c.it.AirDate.After(now))
	var shows showSet
	var ep *epSlot
	if isShow {
		if shows, ep, err = s.episodeSet(ctx, c, out); err != nil {
			return err
		}
		q = showQuery(ti, ep.ref.Season, ep)
	}
	q.other = s.nameAsk(ctx, ti, handSearch)
	s.addNames(ctx, &q, ti, c.ver.AudioLanguages)
	pinWords(&q, words)
	q.drops = &dropTally{}
	if !show && !handSearch {
		q.slots = []int64{slotID}
	}
	jobID := r.Job.ID
	var rels []mediafiles.ReleaseFacts
	var vs []mediafiles.Verdict
	c.listing, shows.listing = show, show
	c.searched = true
	judge := func(all []found) error {
		var err error
		if isShow {
			rels, vs, err = s.judgeShow(ctx, shows, all, handSearch, skipGate, s.showRules(ctx))
		} else {
			rels, vs, err = s.judgeAll(ctx, c, all, out, handSearch, skipGate)
		}
		return err
	}
	// After a failed Download the last search's Releases are tried first; a
	// full search follows when none of them is picked.
	var all []found
	var answered, dropped int
	var droppedBy []string
	var note string
	winner := -1
	if reuse, _ := r.Job.Params[reuseParam].(bool); reuse && !show && !handSearch {
		if prev := s.recentFound(ctx, c, now); len(prev) > 0 {
			if err := judge(prev); err != nil {
				return err
			}
			if w := s.pickWinner(ctx, prev, vs, now); w >= 0 && !stallHeld(vs[w], now) && limitWhy(vs[w]) == "" && (vs[w].Outcome == "chosen" || vs[w].Outcome == "held") {
				all, winner, answered = prev, w, 0
				note = "picked from the last search's results"
			}
		}
	}
	if winner < 0 {
		// ask runs every search of this Slot against one pass of Sources.
		ask := func(pass askPass) (asked, error) {
			var a asked
			var err error
			pq := q
			pq.pass = pass
			a.found, a.failures, a.answered, a.skipped, a.note, err = s.askAll(ctx, r, pq, handSearch, isShow, ti, c.ver.ID, c.pr.Body.Tags)
			if err != nil || keptApart(a.note) {
				return a, err
			}
			alsoAs := func(x Query, tv bool) error {
				x.pass = pass
				more, _, n, _, _, err := s.askAll(ctx, r, x, handSearch, tv, ti, c.ver.ID, c.pr.Body.Tags)
				a.found, a.answered = append(a.found, more...), max(a.answered, n)
				return err
			}
			also := func(x Query) error { return alsoAs(x, true) }
			// An episode's other numbers are asked for too; a Source that failed
			// or was skipped is said once.
			if isShow && words == "" {
				for _, nq := range otherNumbers(q, ti, ep) {
					if err := also(nq); err != nil {
						return a, err
					}
				}
			}
			if err := askSaved(ti, q, words, func(x Query) error { return alsoAs(x, isShow) }); err != nil {
				return a, err
			}
			// A show named by one short word is also asked for with its year.
			if yq, ok := yearQuery(ti, q); isShow && ok && words == "" {
				if err := also(yq); err != nil {
					return a, err
				}
			}
			// A season with a name of its own is also asked for by it ("Some Show Rising").
			if isShow {
				for _, nq := range seasonNameQueries(shows, ep.ref.Season) {
					nq.drops = q.drops
					if err := also(nq); err != nil {
						return a, err
					}
				}
			}
			return a, nil
		}
		// A search that only lists Releases for a person asks every Source.
		pass := askFirst
		if show {
			pass = askEvery
		}
		got, err := ask(pass)
		if err != nil {
			return err
		}
		if keptApart(got.note) {
			note = got.note
			if !show && from != mediafiles.SlotHeld {
				_ = s.endSearch(ctx, slotID, s.restSlot(ctx, &c.sl, from, c.hasFile), note, false, by)
			}
			s.touchSearched(ctx, c.it.ID)
			s.keptApartDone(ctx, r, by, ti.ID, slotID, handSearch, note)
			return nil
		}
		judged := s.pickRulesView(ctx, c, isShow, shows, out, handSearch, skipGate)
		weigh := func() error {
			if err := judge(all); err != nil {
				return err
			}
			if !show {
				winner = s.unlessFollowed(ctx, slotID, vs, s.pickWinner(ctx, all, vs, now))
			}
			return nil
		}
		all = dedupe(got.found)
		s.realSeeders(ctx, all, judged)
		if err := weigh(); err != nil {
			return err
		}
		// Nothing to take: now the kept-back Sources are asked too.
		if !show && (winner < 0 || limitWhy(vs[winner]) != "" || vs[winner].Outcome != "chosen" && vs[winner].Outcome != "held") {
			kept, err := ask(askKept)
			if err != nil {
				return err
			}
			s.realSeeders(ctx, kept.found, judged)
			got = got.and(kept)
			if len(kept.found) > 0 {
				all = dedupe(append(all, kept.found...))
				if err := weigh(); err != nil {
					return err
				}
			}
		}
		// Still nothing for an episode with no file, or a person's list: the last try.
		if isShow && words == "" && got.answered > 0 && (show || gone || !c.hasFile) {
			q.try = &lastTryRun{lastTries: &s.lastTries, slotID: slotID, now: now, all: handSearch || show || needsAnother(from), list: show}
			done := func() bool {
				return (show || s.autoOff(ctx)) && anyPassed(vs) || winner >= 0 && (vs[winner].Outcome == "chosen" || vs[winner].Outcome == "held")
			}
			ask := func(x Query) ([]found, error) {
				more, _, _, _, _, err := s.askAll(ctx, r, x, handSearch, true, ti, c.ver.ID, c.pr.Body.Tags)
				return more, err
			}
			take := func(more []found) error {
				s.realSeeders(ctx, more, judged)
				all = dedupe(append(all, more...))
				return weigh()
			}
			if err := lastTry(lastTryQueries(ctx, ti, q, ep), show, done, ask, take); err != nil {
				return err
			}
		}
		answered, note = got.answered, got.note

		if reason, data, ok, failed := noAnswer(got.failures, answered, got.skipped); ok && winner < 0 {
			if !show && from != mediafiles.SlotHeld {
				_ = s.endSearch(ctx, slotID, s.restSlot(ctx, &c.sl, from, c.hasFile), reason, false, by)
			}
			return s.endNoAnswer(ctx, r, by, ti.ID, slotID, reason, noted(data, note), got.skipped, failed, handSearch || show, c.it.ID)
		}
		dropped, droppedBy = q.drops.total()
		if dropped > 0 {
			s.addEvent(ctx, by, &jobID, ti.ID, slotID, EventSearchDone, droppedLine(dropped, droppedBy),
				noted(map[string]any{"dropped": dropped, "dropped_sources": droppedBy}, note))
		}
	}
	pickSlots := []int64{slotID}
	if winner >= 0 && len(vs[winner].SlotIDs) > 1 {
		pickSlots = vs[winner].SlotIDs
	}
	foundBy := "auto_search"
	if handSearch {
		foundBy = "hand_search"
	}
	ids, err := s.storeAll(ctx, by, &jobID, foundBy, slotID, all, rels, vs, show)
	if err != nil {
		return err
	}
	_ = s.Store.Write(ctx, func(tx *sql.Tx) error { return mediafiles.TouchItemSearchedTx(tx, c.it.ID, now) })

	refused := 0
	for _, v := range vs {
		if v.Outcome == "refused" {
			refused++
		}
	}
	result := map[string]any{"releases": len(all), "refused": refused, "sources_answered": answered, "version_id": c.ver.ID, "pick_rules_id": c.ver.PickRulesID}
	if dropped > 0 {
		result["dropped"], result["dropped_sources"] = dropped, droppedBy
	}
	s.publish("releases", map[string]any{"slot_id": slotID, "count": len(all)})
	switch {
	case show:
		result["shown"] = true
		r.SetResult(result)
	case winner >= 0 && vs[winner].Outcome == "chosen":
		name := all[winner].item.Title
		if err := s.settleChosenMany(guarded(ctx, vs[winner]), pickSlots, ids[winner], name, by); errors.Is(err, ErrBusy) {
			result["skipped"] = err.Error()
			r.SetResult(result)
			return nil
		} else if err != nil {
			return s.holdFull(ctx, err, pickSlots, ids[winner], name, by)
		}
		result["chosen_release_id"] = ids[winner]
		data := map[string]any{"release_id": ids[winner]}
		if !out {
			data["warning"] = "the Release gate was skipped"
		}
		s.addEvent(ctx, by, &jobID, ti.ID, slotID, EventReleaseChosen, fmt.Sprintf("Chose %s out of %d Releases", name, len(all)), noted(data, note))
		s.publish("slot", map[string]any{"id": slotID, "state": mediafiles.SlotChosen, "reason": "chose " + name})
		r.SetResult(result)
		if s.OnChosen != nil {
			s.OnChosen(ctx, slotID, ids[winner])
		}
	case winner >= 0 && vs[winner].Outcome == "held":
		name := all[winner].item.Title
		if err := s.settleHeldFor(ctx, pickSlots, ids[winner], name, vs[winner], by); s.heldUnsettled(ctx, r, result, err, by, ti.ID, slotID, ids[winner], name, vs[winner].HoldUntil, note) {
			return nil
		} else if err != nil {
			return err
		}
		result["held_release_id"] = ids[winner]
		s.addEvent(ctx, by, &jobID, ti.ID, slotID, EventReleaseHeld, "Holding "+name, noted(heldData(ids[winner], vs[winner]), note))
		s.publish("slot", map[string]any{"id": slotID, "state": mediafiles.SlotHeld, "reason": holdingWhy(name, vs[winner])})
		r.SetResult(result)
	default:
		reason := fmt.Sprintf("no Release passed the Pick rules (%d found, %d refused)", len(all), refused)
		blocked := blockedWhy(vs)
		if blocked != "" {
			reason = blocked
		}
		if from != mediafiles.SlotHeld {
			to := s.restSlot(ctx, &c.sl, from, c.hasFile)
			// A failed download with no other release and no copy in place goes to a person,
			// unless the setting says to keep waiting: then it is wanted again and the feed
			// check and the nightly search keep looking. With a copy it keeps looking for a better one.
			if from == mediafiles.SlotFailed && !c.hasFile && blocked == "" {
				to = mediafiles.SlotNeedsADecision
				reason = "the download failed and no other Release passed the Pick rules (" + strconv.Itoa(len(all)) + " found, " + strconv.Itoa(refused) + " refused)"
				if Setting(ctx, s.Store.Read(), SettingFailedNothingPasses) == "wait" {
					to = mediafiles.SlotWanted
					reason += "; waiting for a new one (setting)"
				}
			}
			if from == mediafiles.SlotNeedsADecision {
				to = mediafiles.SlotNeedsADecision
			}
			if from == mediafiles.SlotNeedsADecision && blocked == "" {
				reason = "searched again and no Release passed the Pick rules (" + strconv.Itoa(len(all)) + " found, " + strconv.Itoa(refused) + " refused)"
			}
			// A failed download that leads to a decision is over: the Slot lets
			// it go, so the clean-up of Review rows whose download ended (#1070)
			// does not take this decision away again on the next sync.
			untie := from == mediafiles.SlotFailed && to == mediafiles.SlotNeedsADecision
			if err := s.endSearch(ctx, slotID, to, reason, untie, by); err != nil {
				return err
			}
		}
		s.addEvent(ctx, by, &jobID, ti.ID, slotID, EventSearchDone, reason, noted(refusedData(len(all), blocked), note))
		r.SetResult(result)
	}
	return nil
}

func jobActor(r *jobs.Run) domain.Actor { return domain.Actor{Kind: "job", ID: r.Job.ID} }

// turnedDown lists names and info hashes turned down for the Slot.
func (s *Searcher) turnedDown(ctx context.Context, slotID int64) ([]string, error) {
	names, err := turnedDownNames(ctx, s.Store.Read(), slotID)
	return mediafiles.TurnedDownKeys(names), err
}

// pauseQuietly puts the Source on its back-off pause without a History line.
func (s *Searcher) pauseQuietly(ctx context.Context, src domain.Source, cause error) (kind, detail string, n int, until time.Time, paused bool) {
	kind = KindDown
	var wait time.Duration
	var se *Error
	if errors.As(cause, &se) {
		kind, wait, detail = se.Kind, se.RetryAfter, se.Detail
	}
	_ = s.Store.Write(ctx, func(tx *sql.Tx) error {
		var err error
		n, until, paused, err = pauseSourceTx(tx, ctx, src.ID, kind, detail, wait)
		if err == nil && paused {
			err = setCauseTx(tx, ctx, src.ID, string(CauseOf(cause)))
		}
		return err
	})
	return kind, detail, n, until, paused
}

// pause puts a failing Source on a back-off pause. Only the health columns
// change, read fresh in the same write, so a key or proxy edited meanwhile
// stays and a Source the person turned off stays off.
func (s *Searcher) pause(ctx context.Context, src domain.Source, cause error) {
	kind, detail, n, until, paused := s.pauseQuietly(ctx, src, cause)
	if !paused {
		return
	}
	why := kind
	if detail != "" {
		why = detail
	}
	e := &domain.Event{Kind: "source_paused", Summary: fmt.Sprintf("Paused Source %s until %s (%s)", src.Name, until.Format(time.RFC3339), why),
		Data: map[string]any{"source_id": src.ID, "reason": kind, "failures": n}}
	if detail != "" {
		e.Data["block"] = detail
	}
	if s.Store.AddEvent(ctx, e) == nil {
		s.publish("event", e)
	}
}

// recovered moves a paused Source back to enabled after it answered and
// clears its failure count. A Source the person turned off stays off.
func (s *Searcher) recovered(ctx context.Context, src domain.Source) {
	if need, err := sourceNeedsRecovery(ctx, s.Store.Read(), src.ID); err != nil || !need {
		return
	}
	if s.Store.Write(ctx, func(tx *sql.Tx) error { return recoverSourceTx(tx, ctx, src.ID) }) != nil {
		return
	}
	// Drop the cached Settings answer before the live event triggers a read.
	if s.OnRecovered != nil {
		s.OnRecovered(ctx)
	}
	// An open Sources page turns green without a reload, as it turns red on a pause.
	var x domain.Source
	if database.Get(ctx, s.Store.Read(), "sources", src.ID, &x) == nil {
		s.publish("source", map[string]any{"id": x.ID, "health": HealthOf(x)})
	}
}

// SweepSearching puts Slots left searching longer than olderThan back to
// looking, after a crash cut a search off. It runs at start, before any job.
func (s *Searcher) SweepSearching(ctx context.Context, olderThan time.Duration) (int, error) {
	slots, err := mediafiles.SlotsSearchingBefore(ctx, s.Store.Read(), time.Now().Add(-olderThan))
	if err != nil {
		return 0, err
	}
	n := 0
	for _, sl := range slots {
		c, err := s.loadSlot(ctx, sl.ID)
		if err != nil {
			continue
		}
		from, why := mediafiles.SlotSearching, "a search was cut off; looking again"
		// A cut-off hand search for a copy gone from disk goes back In library,
		// so automatic searches still leave it alone.
		if c.sl.LastReason != nil && *c.sl.LastReason == searchingGone {
			from, why = mediafiles.SlotInLibrary, "a search was cut off; its file is still gone from disk"
		}
		to := s.restSlot(ctx, &c.sl, from, c.hasFile)
		if mediafiles.MoveSlot(ctx, s.Store, sl.ID, to, why, domain.System) == nil {
			n++
		}
	}
	return n, nil
}
