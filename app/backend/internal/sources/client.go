package sources

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/doctor"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

const (
	// Error kinds. They match the reasons a Source can be paused for.
	KindDown         = "down"
	KindRateLimited  = "rate_limited"
	KindLoginRefused = "login_refused"
	KindBroken       = "broken_definition"
	KindBlocked      = "blocked"
)

// Error is a failed request to a Source. It never holds the URL, so the
// Source's key cannot leak into logs.
type Error struct {
	Kind string
	// Detail names the kind of block when Kind is blocked.
	Detail     string
	RetryAfter time.Duration
	Msg        string
	cause      error
	// mainApp names Prowlarr or Jackett when its own main page answered an
	// address with no site in it.
	mainApp string
	// reason is the Source's own words for a slow-down or a refusal, and waitSaid
	// whether it named the wait (Retry-After); the test line shows both.
	reason   string
	waitSaid bool
	page     bool // a web page was the answer
	Plain    bool // Msg tells the person what to do, in HolyArrs's own words
}

// Error describes the failure without the URL.
func (e *Error) Error() string { return "source " + e.Kind + ": " + e.Msg }

// Unwrap returns the lower level error, if any.
func (e *Error) Unwrap() error { return e.cause }

// Code is the failure kind in the form the jobs queue records.
func (e *Error) Code() string { return "source_" + e.Kind }

// Config says how to reach one Source and how hard it may be used.
type Config struct {
	URL       string
	APIKey    string
	Protocol  string
	GapMS     int
	PerWindow int
	Window    time.Duration
	Timeout   time.Duration
	HTTP      *http.Client
	// AllowAddr is asked about every address a request would connect to. Nil
	// means public addresses only, or any but metadata ones when AllowLocal is set.
	AllowAddr func(net.IP) bool
	// AllowLocal lets this Source reach the local network.
	AllowLocal bool
	// Format is torznab, newznab or rss. An rss Source is read as it is: its URL
	// plus APIKey (the URL's query) is the whole feed.
	Format string
	// Proxy carries every request when set. Its address goes through the same
	// network policy as the Source unless ProxyAllowLocal is set.
	Proxy           *url.URL
	ProxyAllowLocal bool
	// Observe is told about every call that reached the network.
	Observe func(op string, took time.Duration, err error)
	// resolve looks names up; nil means the system resolver. Tests set it.
	resolve func(ctx context.Context, host string) ([]net.IP, error)
	// PathKeys are passkeys the URL holds in its path. They are never logged.
	PathKeys []string
	// Site names the built-in site a site-format Source reads (see sites.go).
	Site string
	// Named is set for a site whose card only names a reader.
	Named bool
	// SiteUser is the person's user id on that site, for a site that asks for one beside the key.
	SiteUser string
	// SiteLogin is how the Source signs in to that site: "cookie", or empty for user id + passkey.
	SiteLogin string
	// SiteAgent is the browser user agent sent with a cookie sign-in.
	SiteAgent string
	// BotCheckPin is the bot-check solver this Source's key was typed for (see bot_check_solver.go).
	BotCheckPin string
	// Login is set for a Source that signs in with a user name and a password.
	Login *siteLogin
}

// Client is a Torznab/Newznab client for one Source. It is safe for
// concurrent use, and requests are spaced by the Source's limits.
type Client struct {
	cfg  Config
	http *http.Client

	mu   sync.Mutex
	last time.Time
	hits []time.Time
	caps *Caps
	// wordsUntil is how long caps is only the words fallback of searchCaps; zero when the Source told them.
	wordsUntil time.Time
	// pass is, per host, what a bot-check solver's browser got past the check with.
	pass map[string]*clearance
	// nyaaRecent holds Nyaa's latest search answers, by address.
	nyaaRecent map[string]nyaaAnswer
}

// New makes a Client from cfg, filling in the defaults.
func New(cfg Config) *Client {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 30 * time.Second
	}
	if cfg.Window <= 0 {
		cfg.Window = time.Hour
	}
	if cfg.AllowAddr == nil {
		cfg.AllowAddr = outbound.PublicOnly
		if cfg.AllowLocal {
			cfg.AllowAddr = outbound.NotMetadata
		}
	}
	var h http.Client
	if cfg.HTTP != nil {
		h = *cfg.HTTP
	} else if id, ok := pluginSource(cfg.URL); ok {
		h = http.Client{Timeout: cfg.Timeout, Transport: pluginTransport(id)}
	} else {
		h = http.Client{Timeout: cfg.Timeout, Transport: transport(cfg)}
	}
	if h.CheckRedirect == nil {
		h.CheckRedirect = sameHostRedirect
	}
	return &Client{cfg: cfg, http: &h}
}

// scrub takes the key and the proxy password out of a message, in every
// spelling a URL may give them.
func (c *Client) scrub(msg string) string {
	hide := func(v string) {
		if v != "" {
			msg = strings.ReplaceAll(msg, v, "[hidden]")
			msg = strings.ReplaceAll(msg, url.QueryEscape(v), "[hidden]")
			msg = strings.ReplaceAll(msg, url.PathEscape(v), "[hidden]")
			_, user, _ := strings.Cut(url.UserPassword("", v).String(), ":")
			msg = strings.ReplaceAll(msg, user, "[hidden]")
		}
	}
	hide(c.cfg.APIKey)
	for _, v := range c.cfg.Login.hide() {
		hide(v)
	}
	if c.cfg.Format == "site" {
		for _, v := range secretValues(c.cfg) {
			hide(v)
		}
	}
	for _, k := range c.cfg.PathKeys {
		hide(k)
	}
	if c.cfg.Proxy != nil {
		pass, _ := c.cfg.Proxy.User.Password()
		hide(pass)
	}
	return msg
}

// wait spaces requests by the gap and refuses once the window is full.
func (c *Client) wait(ctx context.Context) error {
	c.mu.Lock()
	now := time.Now()
	if c.cfg.PerWindow > 0 {
		keep := c.hits[:0]
		for _, h := range c.hits {
			if now.Sub(h) < c.cfg.Window {
				keep = append(keep, h)
			}
		}
		c.hits = keep
		if len(c.hits) >= c.cfg.PerWindow {
			retry := c.cfg.Window - now.Sub(c.hits[0])
			c.mu.Unlock()
			return &Error{Kind: KindRateLimited, RetryAfter: retry, Msg: fmt.Sprintf("%d requests in the window already", c.cfg.PerWindow)}
		}
	}
	at := now
	if next := c.last.Add(time.Duration(c.cfg.GapMS) * time.Millisecond); next.After(now) {
		at = next
	}
	c.last = at
	if c.cfg.PerWindow > 0 {
		c.hits = append(c.hits, at)
	}
	c.mu.Unlock()
	if d := time.Until(at); d > 0 {
		t := time.NewTimer(d)
		defer t.Stop()
		select {
		case <-t.C:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

func (c *Client) get(ctx context.Context, op string, q url.Values) ([]byte, error) {
	return c.getWithObserver(ctx, op, q, c.cfg.Observe)
}

func (c *Client) getWithObserver(ctx context.Context, op string, q url.Values, observer func(string, time.Duration, error)) ([]byte, error) {
	if err := c.wait(ctx); err != nil {
		return nil, err
	}
	raw := feedAddress(c.cfg.URL)
	if c.cfg.Format == "rss" {
		raw = c.cfg.URL
		if c.cfg.APIKey != "" {
			raw += "?" + c.cfg.APIKey
		}
	} else {
		if c.cfg.APIKey != "" {
			q.Set("apikey", c.cfg.APIKey)
		}
		raw += "?" + q.Encode()
	}
	start := time.Now()
	body, err := c.fetch(ctx, raw)
	if observer != nil && ctx.Err() == nil {
		observer(op, time.Since(start), err)
	}
	return body, err
}

func (c *Client) fetch(ctx context.Context, raw string) ([]byte, error) {
	return c.send(ctx, http.MethodGet, raw, nil, nil)
}

// sendOnce makes one call to the Source: a GET, or a POST with a JSON body for a
// built-in site that asks for one. head adds headers, such as a site cookie.
func (c *Client) sendOnce(ctx context.Context, method, raw string, payload []byte, head http.Header) ([]byte, error) {
	identity := []string{c.cfg.URL, c.cfg.APIKey}
	if c.cfg.Proxy != nil {
		identity = append(identity, c.cfg.Proxy.String())
	}
	op, err := outbound.Begin(ctx, outbound.Target{Kind: "source", Identity: identity})
	if err != nil {
		if errors.Is(err, outbound.ErrSuppressed) {
			return nil, &Error{Kind: KindDown, Msg: err.Error(), cause: err}
		}
		return nil, err
	}
	outcome := outbound.Canceled
	defer func() { op.Finish(outcome) }()
	rctx, cancel := op.AttemptContext(ctx, c.cfg.Timeout)
	defer cancel()
	var reqBody io.Reader
	if payload != nil {
		reqBody = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(rctx, method, raw, reqBody)
	if err != nil {
		outcome = outbound.TerminalFailure
		return nil, &Error{Kind: KindBroken, Msg: "bad Source address"}
	}
	for k, vs := range head {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	pass := c.useClearance(req)
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", UserAgent)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		outcome = outbound.HTTPOutcome(0, err, ctx)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		if errors.Is(err, outbound.ErrMetadataRefused) {
			return nil, &Error{Kind: KindBlocked, Msg: "the address is a cloud metadata address, which HolyArrs never connects to"}
		}
		if errors.Is(err, outbound.ErrAddressRefused) {
			msg := err.Error()
			if msg == outbound.ErrAddressRefused.Error() {
				msg += ": the address is on the local network, which this Source may not reach"
			}
			return nil, &Error{Kind: KindBlocked, Msg: c.scrub(msg)}
		}
		return nil, &Error{Kind: KindDown, Msg: c.scrub(err.Error()), cause: err}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if closeErr := resp.Body.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		outcome = outbound.HTTPOutcome(resp.StatusCode, err, ctx)
		return nil, &Error{Kind: KindDown, Msg: "reading the answer failed"}
	}
	outcome = outbound.HTTPOutcome(resp.StatusCode, nil, ctx)
	if s := c.solver(botCheck(resp, body), method, head); s != nil {
		c.forget(req.URL.Host, pass)
		body, err := c.solve(ctx, s, raw)
		if err == nil {
			outcome = outbound.HTTPOutcome(http.StatusOK, nil, ctx)
		}
		return body, err
	}
	out, err := c.judge(req, resp, body)
	app := ""
	if !siteFeedPath(req.URL.Path) && !strings.Contains(req.URL.Path, avistazAPI) {
		app = map[string]string{"prowlarr": "Prowlarr", "jackett": "Jackett"}[doctor.Who(resp.Header, body)]
	}
	if app == "" {
		return out, err
	}
	if err == nil && strings.Contains(strings.ToLower(string(body[:min(len(body), 4096)])), "<html") {
		// Its web page, not a feed.
		err = &Error{Kind: KindBroken, Msg: "a web page answered", cause: doctor.Mark(doctor.WrongApp, nil)}
	}
	if se := (*Error)(nil); errors.As(err, &se) {
		se.mainApp = app
		return nil, err
	}
	return out, err
}

// judge reads a Source's answer as a feed or an error.
func (c *Client) judge(req *http.Request, resp *http.Response, body []byte) ([]byte, error) {
	if b := botCheck(resp, body); b != "" {
		return nil, &Error{Kind: KindBlocked, Detail: b, Msg: resp.Status + ": " + blockText[b]}
	}
	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		e := &Error{Kind: KindRateLimited, Msg: "the Source asked us to slow down", RetryAfter: Backoff(1), reason: slowReason(body)}
		if d := retryAfter(resp.Header.Get("Retry-After"), time.Now()); d > 0 {
			e.RetryAfter, e.waitSaid = d, true
		}
		return nil, e
	case (resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden) && siteFeedPath(req.URL.Path):
		// One site's feed in Prowlarr or Jackett: a refusal there is the key.
		return nil, &Error{Kind: KindLoginRefused, Msg: resp.Status}
	case (resp.StatusCode == 401 || resp.StatusCode == 403 || resp.StatusCode == 404) && doctor.Other(resp.Header, body, "prowlarr", "jackett", "nzbhydra") != nil:
		return nil, &Error{Kind: KindBroken, Msg: resp.Status, cause: doctor.Mark(doctor.WrongApp, nil)}
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return nil, &Error{Kind: KindLoginRefused, Msg: resp.Status, reason: jsonReason(body)}
	case resp.StatusCode >= 500:
		return nil, &Error{Kind: KindDown, Msg: resp.Status}
	case resp.StatusCode == http.StatusBadRequest && doctor.Answer(resp.StatusCode, body) != nil:
		return nil, &Error{Kind: KindDown, Msg: resp.Status, cause: doctor.Answer(resp.StatusCode, body)}
	case resp.StatusCode != http.StatusOK:
		return nil, &Error{Kind: KindBroken, Msg: resp.Status, reason: jsonReason(body), page: strings.Contains(strings.ToLower(string(body[:min(len(body), 4096)])), "<html")}
	}
	if err := feedError(body); err != nil {
		var se *Error
		if errors.As(err, &se) {
			clean := *se
			clean.Msg = c.scrub(clean.Msg)
			return nil, &clean
		}
		return nil, err
	}
	return body, nil
}

// Caps is what a Source says it can do.
type Caps struct {
	Search      bool
	MovieSearch bool
	TVSearch    bool
	MusicSearch bool
	Params      map[string][]string
	Categories  []int
	Max         int
}

// Supports says whether a search type takes a parameter.
func (c Caps) Supports(kind, param string) bool {
	for _, p := range c.Params[kind] {
		if p == param {
			return true
		}
	}
	return false
}

type capsSearch struct {
	Available string `xml:"available,attr"`
	Params    string `xml:"supportedParams,attr"`
}

func (s capsSearch) on() bool { return s.Available == "yes" }

func (s capsSearch) params() []string {
	var out []string
	for _, p := range strings.Split(s.Params, ",") {
		if p = strings.TrimSpace(strings.ToLower(p)); p != "" {
			out = append(out, p)
		}
	}
	return out
}

type capsXML struct {
	XMLName xml.Name
	Limits  struct {
		Max int `xml:"max,attr"`
	} `xml:"limits"`
	Searching struct {
		Search capsSearch `xml:"search"`
		Movie  capsSearch `xml:"movie-search"`
		TV     capsSearch `xml:"tv-search"`
		Music  capsSearch `xml:"music-search"`
		Audio  capsSearch `xml:"audio-search"`
	} `xml:"searching"`
	Categories []struct {
		ID   int `xml:"id,attr"`
		Subs []struct {
			ID int `xml:"id,attr"`
		} `xml:"subcat"`
	} `xml:"categories>category"`
}

// Caps reads what the Source can do and remembers it.
func (c *Client) Caps(ctx context.Context) (Caps, error) {
	return c.capsWith(ctx, c.cfg.Observe)
}

func (c *Client) capsWith(ctx context.Context, observer func(string, time.Duration, error)) (Caps, error) {
	if c.cfg.Format == "site" {
		return c.siteCaps()
	}
	body, err := c.getWithObserver(ctx, "caps", url.Values{"t": {"caps"}}, observer)
	if err != nil {
		return Caps{}, err
	}
	var x capsXML
	if err := outbound.UnmarshalNamesXML(body, &x); err != nil {
		return Caps{}, &Error{Kind: KindBroken, Msg: "caps are not valid XML: " + err.Error()}
	}
	if strings.EqualFold(x.XMLName.Local, "html") {
		return Caps{}, &Error{Kind: KindBroken, Msg: "caps are not valid XML: a web page answered"}
	}
	caps := Caps{
		Search: x.Searching.Search.on(), MovieSearch: x.Searching.Movie.on(), TVSearch: x.Searching.TV.on(),
		MusicSearch: x.Searching.Music.on() || x.Searching.Audio.on(),
		Params: map[string][]string{"search": x.Searching.Search.params(), "movie": x.Searching.Movie.params(), "tv": x.Searching.TV.params(),
			"music": append(x.Searching.Music.params(), x.Searching.Audio.params()...)},
		Max: x.Limits.Max,
	}
	for _, cat := range x.Categories {
		caps.Categories = append(caps.Categories, cat.ID)
		for _, s := range cat.Subs {
			caps.Categories = append(caps.Categories, s.ID)
		}
	}
	c.mu.Lock()
	c.caps, c.wordsUntil = &caps, time.Time{}
	c.mu.Unlock()
	return caps, nil
}

// Query is one movie search, or a show or album search when TV or Music is set.
type Query struct {
	Title      string
	Year       int
	IMDb       string
	TMDb       int
	Categories []int
	// TV makes it a tv search. Season 0 with no Episode asks for every season.
	// Episode is a number, or MM/DD for a daily show (Season is then the year).
	// Words replaces the numbers for a Source that only has a text search.
	TV      bool
	Season  int
	Episode string
	Words   string
	TVDB    int
	TVMaze  int
	// Aliases are other names of the title; an id search answered under one
	// of them is a real answer.
	Aliases []string
	// other is which of the Aliases a search by words also asks about.
	other nameAsk
	// Music makes it an album search by artist and album where the Source takes
	// them, otherwise a text search of both.
	Music  bool
	Artist string
	Album  string
	// feed asks a built-in site for its newest releases.
	feed bool
	// running is the running number the title ends in, for the second search of an episode in absolute order and the last try in others.
	running int
	// byName is the last try for an episode: words only, no season or ep.
	byName bool
	try    *lastTryRun // of the last try; nil for any other search
	// hand is a person's search: an id answer is topped up by a search by
	// words, so a release the site did not tag with the id is still listed.
	hand  bool
	pass  askPass // which Sources, see ask_reserve.go
	slots []int64 // the Slots an automatic search picks for, see feedLosers
	// drops, when set, counts the id answers a Source sent that were not
	// for the title, by Source name.
	drops *dropTally
}

// Item is one search result, before parsing and judging.
type Item struct {
	Title    string
	GUID     string
	Link     string
	Size     int64
	Protocol string
	Seeders  *int
	// ClaimedSeeders is the count the site gave, kept when trackers gave a different one (see realSeeders). nil: Seeders is still the site's.
	ClaimedSeeders *int
	Peers          *int
	// Flags are the indexer flags the site gave (mediafiles.IndexerFlags).
	// Freeleech and DoubleUpload are set with theirs; see addFlag.
	Flags                   []string
	Freeleech, DoubleUpload bool
	Published               time.Time
	InfoHash                string
	Files                   int
	// Fake says why the listing cannot be true, once that is known; see refuseFake.
	Fake string
	// MagnetName is the name in the magnet of a Source that links to a download address.
	MagnetName string
	// InfoURL is the release's own page on the Source; "" when it gives none.
	InfoURL string
	// TVDB, TMDb and IMDb are the ids the Source gives for the release's show or movie (IMDb as digits with no leading zeros); 0 and "" when it gives none.
	TVDB int
	TMDb int
	IMDb string
	// Languages are the audio languages the Source sends (Torznab/Newznab
	// "language"); see parseItem. AudioListed: they come from the file's report.
	Languages   []string
	AudioListed bool
	// Audio is the main track the Source's report names (UNIT3D); zero if none.
	Audio    releasename.Audio
	Category string // only an IRC announce sets it: the category it named
}

type rssXML struct {
	Items []struct {
		Title     string `xml:"title"`
		GUID      string `xml:"guid"`
		Link      string `xml:"link"`
		Comments  string `xml:"comments"`
		Size      int64  `xml:"size"`
		PubDate   string `xml:"pubDate"`
		Language  string `xml:"language"`
		Enclosure struct {
			URL    string `xml:"url,attr"`
			Length int64  `xml:"length,attr"`
			Type   string `xml:"type,attr"`
		} `xml:"enclosure"`
		Attrs []struct {
			Name  string `xml:"name,attr"`
			Value string `xml:"value,attr"`
		} `xml:"attr"`
	} `xml:"channel>item"`
}

// Search runs a movie search. It uses the ids the Source supports and falls
// back to a text search by title and year.
func (c *Client) Search(ctx context.Context, q Query) ([]Item, error) {
	items, _, err := c.search(ctx, q)
	return items, err
}

// ErrNothingToSearch is a search with no title and no id the Source takes. It
// is the title's fault, not the Source's, so it never pauses a Source.
var ErrNothingToSearch = errors.New("nothing to search for: no title and no id the Source takes")

// searchValues builds a search. withIDs false sends the title even where the
// Source takes an id. It refuses a search with neither a title nor an id the
// Source takes: a site answers that with its newest releases.
func searchValues(q Query, caps Caps, withIDs bool) (url.Values, bool, error) {
	v := url.Values{}
	ids := false
	switch {
	case q.Music && caps.MusicSearch:
		v.Set("t", "music")
		// Like an id: a reissue tagged another year misses it, so the retry by words drops it.
		if withIDs && q.Year > 0 && caps.Supports("music", "year") {
			v.Set("year", strconv.Itoa(q.Year))
			ids = true
		}
		named := false
		if caps.Supports("music", "artist") {
			if q.Artist != "" {
				v.Set("artist", q.Artist)
			}
			named = true
		}
		if q.Album != "" && caps.Supports("music", "album") {
			v.Set("album", q.Album)
		} else if named && q.Album != "" {
			v.Set("q", musicText(q.Album))
		}
		if !named {
			v.Set("q", musicText(q.Artist+" "+q.Album))
		}
	case q.Music && caps.Search:
		v.Set("t", "search")
		v.Set("q", musicText(q.Artist+" "+q.Album))
	case q.Music:
		return nil, false, &Error{Kind: KindBroken, Msg: "the Source offers no music search"}
	case q.TV && caps.TVSearch && !(q.byName && caps.Search):
		v.Set("t", "tvsearch")
		if withIDs && q.TVDB > 0 && caps.Supports("tv", "tvdbid") {
			v.Set("tvdbid", strconv.Itoa(q.TVDB))
			ids = true
		}
		if withIDs && q.TVMaze > 0 && caps.Supports("tv", "tvmazeid") {
			v.Set("tvmazeid", strconv.Itoa(q.TVMaze))
			ids = true
		}
		if id := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(q.IMDb)), "tt"); withIDs && id != "" && caps.Supports("tv", "imdbid") {
			v.Set("imdbid", id)
			ids = true
		}
		if withIDs && q.TMDb > 0 && caps.Supports("tv", "tmdbid") {
			v.Set("tmdbid", strconv.Itoa(q.TMDb))
			ids = true
		}
		if !ids {
			v.Set("q", textQuery(Query{Title: q.Title}))
		}
		if q.Season > 0 || q.Episode != "" {
			v.Set("season", strconv.Itoa(q.Season))
		}
		if q.Episode != "" {
			v.Set("ep", q.Episode)
		}
	case q.TV && caps.Search:
		v.Set("t", "search")
		if t := textQuery(Query{Title: q.Title}); t != "" {
			v.Set("q", strings.TrimSpace(t+" "+q.Words))
		}
	case q.TV:
		return nil, false, &Error{Kind: KindBroken, Msg: "the Source offers no show search"}
	case caps.MovieSearch:
		v.Set("t", "movie")
		if id := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(q.IMDb)), "tt"); withIDs && id != "" && caps.Supports("movie", "imdbid") {
			v.Set("imdbid", id)
			ids = true
		}
		if withIDs && q.TMDb > 0 && caps.Supports("movie", "tmdbid") {
			v.Set("tmdbid", strconv.Itoa(q.TMDb))
			ids = true
		}
		if !ids && textQuery(Query{Title: q.Title}) != "" {
			v.Set("q", textQuery(q))
		}
	case caps.Search:
		v.Set("t", "search")
		if textQuery(Query{Title: q.Title}) != "" {
			v.Set("q", textQuery(q))
		}
	default:
		return nil, false, &Error{Kind: KindBroken, Msg: "the Source offers no search"}
	}
	if !ids && strings.TrimSpace(v.Get("q")) == "" && v.Get("artist") == "" && v.Get("album") == "" {
		return nil, false, ErrNothingToSearch
	}
	return v, ids, nil
}

func (c *Client) searchWith(ctx context.Context, q Query, caps Caps, v url.Values) ([]Item, error) {
	if len(q.Categories) > 0 {
		cats := withSubCategories(q.Categories, caps.Categories)
		cs := make([]string, len(cats))
		for i, n := range cats {
			cs[i] = strconv.Itoa(n)
		}
		v.Set("cat", strings.Join(cs, ","))
	}
	if caps.Max > 0 {
		v.Set("limit", strconv.Itoa(caps.Max))
	}
	body, err := c.get(ctx, "search", v)
	if err != nil {
		return nil, err
	}
	return c.items(body)
}

// items reads a result answer. A link that names no server, as RundfunkArr's
// does, is read from the Source's own address, without the key in its query.
func (c *Client) items(body []byte) ([]Item, error) {
	items, err := parseItems(body, c.cfg.Protocol)
	if err != nil {
		return nil, err
	}
	for n := range items {
		items[n].Link = fullLink(c.cfg.URL, c.cfg.Format, items[n].Link)
	}
	return markSameSize(items), nil
}

// fullLink completes a link that names no server from its Source's address.
func fullLink(source, format, link string) string {
	ref, err := url.Parse(link)
	if err != nil || ref.Scheme != "" || link == "" || format == "site" {
		return link
	}
	if format != "rss" {
		source = feedAddress(source)
	}
	base, err := url.Parse(source)
	if err != nil || base.Host == "" {
		return link
	}
	return base.ResolveReference(ref).String()
}

// Feed reads the newest releases: an rss Source's feed as it is, or a
// Torznab/Newznab search with no words.
func (c *Client) Feed(ctx context.Context, categories []int) ([]Item, error) {
	return c.feed(ctx, categories, c.cfg.Observe)
}

// feedProbe reads the feed under the client's request limits without
// recording call health. A schedule probe must not write Source counters; the
// feed job records the call when work or recovery is needed.
func (c *Client) feedProbe(ctx context.Context, categories []int, observer func(string, time.Duration, error)) ([]Item, error) {
	return c.feed(ctx, categories, observer)
}

func (c *Client) feed(ctx context.Context, categories []int, observer func(string, time.Duration, error)) ([]Item, error) {
	if c.cfg.Format == "site" {
		return c.siteSearch(ctx, Query{Categories: categories, feed: true}, observer)
	}
	v := url.Values{}
	if c.cfg.Format != "rss" {
		v.Set("t", "search")
		if len(categories) > 0 {
			// Language sections (5100 TV - DE, 2100 Movies - DE) sit beside the
			// asked top-level ranges: widen the feed as a search does. A caps
			// failure leaves the categories as asked.
			c.mu.Lock()
			caps := c.caps
			c.mu.Unlock()
			if caps == nil {
				if got, err := c.capsWith(ctx, observer); err == nil {
					caps = &got
				}
			}
			if caps != nil {
				categories = withSubCategories(categories, caps.Categories)
			}
			cs := make([]string, len(categories))
			for i, n := range categories {
				cs[i] = strconv.Itoa(n)
			}
			v.Set("cat", strings.Join(cs, ","))
		}
	}
	body, err := c.getWithObserver(ctx, "feed", v, observer)
	if err != nil {
		return nil, err
	}
	return c.items(body)
}

// Test checks that the Source answers: its caps for Torznab and Newznab, its
// feed for rss. It returns how many releases the feed holds, 0 for caps.
func (c *Client) Test(ctx context.Context) (int, error) {
	if c.cfg.Format == "site" {
		return c.siteTest(ctx)
	}
	// A named site's caps answer without a key, so its Test reads the newest list.
	if c.cfg.Format == "rss" || c.cfg.Named {
		items, err := c.Feed(ctx, nil)
		return len(items), err
	}
	_, err := c.Caps(ctx)
	return 0, err
}
