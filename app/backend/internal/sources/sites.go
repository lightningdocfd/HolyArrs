package sources

import (
	"context"
	"errors"
	"fmt"
	htmlesc "html"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
)

// Built-in sites: a Source with format "site" reads one of these sites
// directly, with no Prowlarr or Jackett in between. Extra["site"] names it.
const extraSiteKind = "site"

// extraSiteUser is the Extra key of a person's user id on a built-in site
// that asks for one beside the key (IPTorrents). It is not a secret.
const extraSiteUser = "site_user"

// extraSiteLogin is the Extra key of how a Source signs in to IPTorrents:
// "cookie" for a browser cookie, empty for user id + passkey (the default,
// and what every Source saved before the choice existed uses).
const extraSiteLogin = "site_login"

// extraSiteAgent is the Extra key of the browser user agent sent with an
// IPTorrents cookie. A cookie made behind the site's bot check only works
// with the browser that made it. It is not a secret.
const extraSiteAgent = "site_agent"

// iptCookieGone is what the person sees when the site no longer takes the cookie.
const iptCookieGone = "IPTorrents no longer takes the cookie; copy a fresh one or switch to user ID + passkey"

func (c *Client) siteCaps() (Caps, error) {
	s, ok := SiteByID(c.cfg.Site)
	if !ok {
		return Caps{}, errSiteGone()
	}
	caps := Caps{Search: true, TVSearch: slices.Contains(s.Kinds, "tv"), MovieSearch: slices.Contains(s.Kinds, "movie"),
		MusicSearch: slices.Contains(s.Kinds, "music"), Params: map[string][]string{"search": {"q"}}}
	if card := siteCard(s.ID); s.ID == "thepiratebay" || card != nil && card.SearchText == "imdb" {
		if caps.MovieSearch {
			caps.Params["movie"] = []string{"q", "imdbid"}
		}
		if card != nil && caps.TVSearch {
			caps.Params["tv"] = []string{"q", "imdbid"}
		}
	}
	for _, k := range s.Kinds {
		caps.Categories = append(caps.Categories, DefaultCategories[k]...)
	}
	return caps, nil
}

// siteText is the words a built-in site is searched with: the title and, for
// a show, the season and episode (S01E02, S01, or a daily date); for a movie
// the year; for an album the artist and album.
func siteText(q Query) string {
	if q.feed {
		return ""
	}
	if q.Music {
		// Release names write "AC/DC" as "AC DC". A name of marks alone ("!!!")
		// goes as written: with no words a site lists its newest instead.
		written := strings.TrimSpace(q.Artist + " " + q.Album)
		if t := musicText(written); t != "" {
			return t
		}
		return written
	}
	t := textQuery(Query{Title: q.Title})
	if q.TV {
		if q.Words != "" {
			return strings.TrimSpace(t + " " + q.Words)
		}
		switch {
		case strings.Contains(q.Episode, "/"):
			return strings.TrimSpace(fmt.Sprintf("%s %d %s", t, q.Season, strings.ReplaceAll(q.Episode, "/", " ")))
		case q.Episode != "" && q.Season > 0:
			if n, err := strconv.Atoi(q.Episode); err == nil {
				return fmt.Sprintf("%s S%02dE%02d", t, q.Season, n)
			}
		case q.Season > 0:
			return fmt.Sprintf("%s S%02d", t, q.Season)
		}
		return t
	}
	if q.Year > 0 {
		return fmt.Sprintf("%s %d", t, q.Year)
	}
	return t
}

func (c *Client) siteSearch(ctx context.Context, q Query, observer func(string, time.Duration, error)) ([]Item, error) {
	op := "search"
	if q.feed {
		op = "feed"
	}
	base := strings.TrimRight(c.cfg.URL, "/")
	// A repeated search by episode number is answered before it waits or counts.
	if card := siteCard(c.cfg.Site); card != nil && card.SearchText == "episode_number" && !q.feed {
		if b, ok, _ := cardRequest(card, base, q, c.cfg.APIKey); ok {
			if items, ok := c.answerAgain(b.URL); ok {
				return markSameSize(items), nil
			}
		}
	}
	if err := c.wait(ctx); err != nil {
		return nil, err
	}
	text := siteText(q)
	start := time.Now()
	items, err := c.siteCall(ctx, base, text, q)
	if observer != nil && ctx.Err() == nil {
		observer(op, time.Since(start), err)
	}
	return markSameSize(items), err
}

func (c *Client) siteCall(ctx context.Context, base, text string, q Query) ([]Item, error) {
	if card := siteCard(c.cfg.Site); card != nil {
		return c.cardSearch(ctx, card, base, q)
	}
	switch c.cfg.Site {
	case siteUnit3D:
		return c.unit3dSearch(ctx, base, q)
	case "thepiratebay":
		return c.tpbSearch(ctx, base, text, q)
	case "limetorrents":
		return c.limeTorrentsSearch(ctx, base, text, q)
	case "tokyotoshokan":
		return c.tokyoToshokanSearch(ctx, base, q)
	case "bangumimoe":
		return c.bangumiMoeSearch(ctx, base, q)
	case "torrentdownload":
		return c.torrentDownloadSearch(ctx, base, text, q)
	case "1337x":
		return c.search1337x(ctx, base, text, q)
	case "torrent9":
		return c.torrent9Search(ctx, base, text, q)
	case "bigfangroup":
		return c.bigFanGroupSearch(ctx, base, q)
	case "iptorrents":
		if c.cfg.SiteLogin == "cookie" {
			cookie := iptCookie(c.cfg.APIKey)
			if cookie == "" {
				return nil, &Error{Kind: KindLoginRefused, Msg: "IPTorrents needs your browser cookie"}
			}
			raw, err := c.send(ctx, http.MethodGet, base+"/t?"+iptSearchValues(text).Encode(), nil, iptCookieHeader(cookie, c.cfg.SiteAgent))
			if err != nil {
				var se *Error
				if errors.As(err, &se) && se.Kind == KindLoginRefused {
					return nil, &Error{Kind: KindLoginRefused, Msg: iptCookieGone}
				}
				return nil, err
			}
			if iptSignIn(string(raw)) {
				return nil, &Error{Kind: KindLoginRefused, Msg: iptCookieGone}
			}
			return parseIPTorrents(raw, base, "")
		}
		k := iptKeys(c.cfg.APIKey, c.cfg.SiteUser)
		if k.uid != "" && k.passkey != "" {
			// The site's own RSS: the newest list of the wanted categories, or a search of them.
			addr := base + "/t.rss?u=" + url.QueryEscape(k.uid) + ";tp=" + url.QueryEscape(k.passkey)
			for _, n := range iptCategories(q) {
				addr += ";" + strconv.Itoa(n)
			}
			addr += ";download"
			if text != "" {
				addr += ";q=" + url.QueryEscape(text)
			}
			raw, err := c.send(ctx, http.MethodGet, addr, nil, nil)
			if err != nil {
				// The site answers a passkey it does not know with "404 Not Found".
				var se *Error
				if errors.As(err, &se) && se.Kind == KindBroken && strings.HasPrefix(se.Msg, "404") {
					return nil, &Error{Kind: KindLoginRefused, Msg: iptRefused}
				}
				return nil, err
			}
			return parseIPTorrentsFeed(raw)
		}
		if k.cookie() == "" {
			return nil, &Error{Kind: KindLoginRefused, Msg: "IPTorrents needs your user id and your passkey"}
		}
		// A Source saved with a browser cookie and no passkey still reads the site's search page.
		raw, err := c.send(ctx, http.MethodGet, base+"/t?"+iptSearchValues(text).Encode(), nil, http.Header{"Cookie": {k.cookie()}})
		if err != nil {
			return nil, err
		}
		return parseIPTorrents(raw, base, k.passkey)
	}
	return nil, errSiteGone()
}

func intPtr(n int) *int { return &n }

// magnetHash reads the info hash of a magnet's xt, in hex or base32.
func magnetHash(xt string) string {
	h, ok := strings.CutPrefix(strings.ToLower(xt), "urn:btih:")
	if !ok {
		return ""
	}
	if releasename.ValidInfoHash(h) {
		return h
	}
	if len(h) == 32 {
		const alpha = "abcdefghijklmnopqrstuvwxyz234567"
		var bits, n uint
		var out []byte
		for _, r := range h {
			i := strings.IndexRune(alpha, r)
			if i < 0 {
				return ""
			}
			bits = bits<<5 | uint(i)
			n += 5
			if n >= 8 {
				n -= 8
				out = append(out, byte(bits>>n))
				bits &= 1<<n - 1
			}
		}
		return fmt.Sprintf("%x", out)
	}
	return ""
}

// IPTorrents category numbers. Each one holds its sub-categories; anime has
// its own, apart from movies and shows.
const (
	iptMovies = 72
	iptTV     = 73
	iptMusic  = 75
	iptAnime  = 60
)

// iptCategories gives the site's categories for a query: the one media type a
// search is for, or for the newest list the types the Source's categories
// name (all of them when it names none). The site's RSS answers with nothing
// when no category is asked for and there are no search words.
func iptCategories(q Query) []int {
	var movie, tv, music bool
	switch {
	case !q.feed:
		music = q.Music
		tv = q.TV && !q.Music
		movie = !tv && !music
	default:
		for _, n := range q.Categories {
			switch n / 1000 {
			case 2:
				movie = true
			case 3:
				music = true
			case 5:
				tv = true
			}
		}
		if !movie && !tv && !music {
			movie, tv, music = true, true, true
		}
	}
	var out []int
	if movie {
		out = append(out, iptMovies)
	}
	if tv {
		out = append(out, iptTV)
	}
	if music {
		out = append(out, iptMusic)
	}
	if movie || tv {
		out = append(out, iptAnime)
	}
	return out
}

// iptKey is what a person gives for IPTorrents: their user id and their
// passkey. A Source saved before the two had their own fields holds one line
// instead, such as "u=1; tp=def" or a browser cookie "uid=1; pass=abc".
type iptKey struct {
	pairs   [][2]string
	uid     string
	passkey string
}

// iptKeys reads the stored key. user is the user id kept beside it.
func iptKeys(raw, user string) iptKey {
	user = strings.TrimSpace(user)
	k := iptKey{uid: user}
	if !strings.Contains(raw, "=") {
		k.passkey = strings.TrimSpace(raw)
		return k
	}
	if _, query, ok := strings.Cut(raw, "?"); ok && strings.Contains(raw, "://") {
		// A pasted RSS or download link from the site: read its query.
		raw = query
	}
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool { return r == ';' || r == '&' || r == '\n' }) {
		name, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		name, value = strings.TrimSpace(name), strings.TrimSpace(value)
		if !ok || name == "" || value == "" {
			continue
		}
		switch strings.ToLower(name) {
		case "tp", "torrent_pass", "passkey":
			k.passkey = value
		case "u":
			if user == "" {
				k.uid = value
			}
		default:
			if strings.EqualFold(name, "uid") && k.uid == "" {
				k.uid = value
			}
			k.pairs = append(k.pairs, [2]string{name, value})
		}
	}
	return k
}

// iptSearchValues is the search page's query: best seeded first for a search,
// newest first for the plain list.
func iptSearchValues(text string) url.Values {
	v := url.Values{"o": {"seeders"}}
	if text != "" {
		v.Set("q", text)
	} else {
		v.Set("o", "time")
	}
	return v
}

// iptCookie cleans a browser cookie as pasted: one line, without a leading
// "Cookie:" that some browsers copy along.
func iptCookie(raw string) string {
	s := strings.Join(strings.Fields(raw), " ")
	if len(s) > 7 && strings.EqualFold(s[:7], "cookie:") {
		s = strings.TrimSpace(s[7:])
	}
	return strings.Trim(s, "; ")
}

// iptCookieHeader is the Cookie header, with the browser's user agent when one was given.
func iptCookieHeader(cookie, agent string) http.Header {
	h := http.Header{"Cookie": {cookie}}
	if agent = strings.TrimSpace(agent); agent != "" {
		h.Set("User-Agent", agent)
	}
	return h
}

// cookie is the Cookie header, empty when no pass was given.
func (k iptKey) cookie() string {
	has := false
	parts := make([]string, 0, len(k.pairs))
	for _, p := range k.pairs {
		if strings.EqualFold(p[0], "pass") {
			has = true
		}
		parts = append(parts, p[0]+"="+p[1])
	}
	if !has {
		return ""
	}
	return strings.Join(parts, "; ")
}

var (
	iptTable = regexp.MustCompile(`(?is)<table\b[^>]*\bid\s*=\s*(?:"torrents"|'torrents'|torrents\b)[^>]*>(.*?)</table>`)
	iptRow   = regexp.MustCompile(`(?is)<tr[^>]*>(.*?)</tr>`)
	// The title link is the row's "hv" link; the site has pointed it at
	// /t/<id> and at /details.php?id=<id> over time, so either address counts.
	iptAnchor  = regexp.MustCompile(`(?is)<a\b([^>]*)>(.*?)</a>`)
	iptHref    = regexp.MustCompile(`(?is)\bhref\s*=\s*["']?([^"'\s>]+)`)
	iptHV      = regexp.MustCompile(`(?is)\bclass\s*=\s*["'][^"']*\bhv\b`)
	iptDetails = regexp.MustCompile(`(?i)^/(?:details\.php\?id=|t/)\d+`)
	iptDL      = regexp.MustCompile(`(?is)href="(/download\.php/[^"]+\.torrent)"`)
	iptCell    = regexp.MustCompile(`(?is)<td\b[^>]*>`)
	iptTooltip = regexp.MustCompile(`(?is)<div\b[^>]*\bclass\s*=\s*["'][^"']*\btTip\b[^"']*["'][^>]*>.*?</div>`)
	iptTags    = regexp.MustCompile(`(?s)<[^>]+>`)
	iptSizeRe  = regexp.MustCompile(`(?i)([\d.,]+)\s*([KMGT]i?B)`)
	iptSeeders = regexp.MustCompile(`(?is)class="[^"]*t_seeders[^"]*"[^>]*>\s*([\d,]+)`)
	iptLeech   = regexp.MustCompile(`(?is)class="[^"]*t_leechers[^"]*"[^>]*>\s*([\d,]+)`)
)

func cellText(s string) string {
	return strings.TrimSpace(htmlesc.UnescapeString(iptTags.ReplaceAllString(s, " ")))
}

// parseSize reads "1.4 GB" style sizes.
func parseSize(s string) int64 {
	// HTML sizes can separate the value and unit with &nbsp; (or a narrow
	// nonbreaking space), which regexp's ASCII-only \s does not match.
	s = strings.Join(strings.Fields(cellText(s)), " ")
	m := iptSizeRe.FindStringSubmatch(s)
	if m == nil {
		return 0
	}
	f, err := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", ""), 64)
	if err != nil {
		return 0
	}
	mult := map[byte]float64{'K': 1 << 10, 'M': 1 << 20, 'G': 1 << 30, 'T': 1 << 40}[strings.ToUpper(m[2])[0]]
	return int64(f * mult)
}

var iptSwarm = regexp.MustCompile(`\(S:\s*([\d,]+)\s+L:\s*([\d,]+)\)`)

const iptRefused = "IPTorrents refused the user id or the passkey; check both"

// iptSignIn says whether a page is the site's sign-in page, which it shows
// in place of an answer it refuses.
func iptSignIn(page string) bool {
	return strings.Contains(page, `name="password"`) || strings.Contains(strings.ToLower(page), "login.php") && !strings.Contains(page, "t_seeders")
}

// parseIPTorrentsFeed reads the site's RSS. Each item's description holds the
// size, the category and the swarm, as "1.46 GB; TV/x265 (S:12 L:3)"; the
// download link already carries the passkey.
func parseIPTorrentsFeed(raw []byte) ([]Item, error) {
	items, err := parseItems(raw, "torrent")
	if err != nil {
		if iptSignIn(string(raw)) {
			return nil, &Error{Kind: KindLoginRefused, Msg: iptRefused}
		}
		return nil, err
	}
	var x struct {
		Items []struct {
			Link      string `xml:"link"`
			Enclosure struct {
				URL string `xml:"url,attr"`
			} `xml:"enclosure"`
			Description string `xml:"description"`
		} `xml:"channel>item"`
	}
	if outbound.UnmarshalNamesXML(raw, &x) != nil {
		return items, nil
	}
	said := make(map[string]string, len(x.Items))
	for _, it := range x.Items {
		said[strings.TrimSpace(it.Link)] = it.Description
		if it.Enclosure.URL != "" {
			said[it.Enclosure.URL] = it.Description
		}
	}
	for i := range items {
		text := said[items[i].Link]
		if items[i].Size == 0 {
			items[i].Size = parseSize(text)
		}
		if m := iptSwarm.FindStringSubmatch(text); m != nil {
			seeders, _ := strconv.Atoi(strings.ReplaceAll(m[1], ",", ""))
			leechers, _ := strconv.Atoi(strings.ReplaceAll(m[2], ",", ""))
			items[i].Seeders, items[i].Peers = intPtr(seeders), intPtr(seeders+leechers)
		}
	}
	return items, nil
}

// parseIPTorrents reads the site's search page. Download links get the
// person's passkey when they gave one, so a Downloader can fetch them with no cookie.
func parseIPTorrents(raw []byte, base, passkey string) ([]Item, error) {
	page := string(raw)
	if iptSignIn(page) {
		return nil, &Error{Kind: KindLoginRefused, Msg: "IPTorrents shows its sign-in page; give the Source your user id and your passkey instead of a cookie"}
	}
	// Featured tables sit above the results and may omit their row endings.
	// Read the search table on full pages; keep accepting bare row samples.
	if table := iptTable.FindStringSubmatch(page); table != nil {
		page = table[1]
	}
	var out []Item
	links := 0
	for _, row := range iptRow.FindAllStringSubmatch(page, -1) {
		r := row[1]
		d := iptDL.FindStringSubmatch(r)
		if d == nil {
			continue
		}
		links++
		href, title := iptTitleLink(r)
		if href == "" {
			continue
		}
		it := Item{Title: title, GUID: base + href, Link: base + d[1], Protocol: "torrent"}
		if passkey != "" {
			it.Link += "?torrent_pass=" + url.QueryEscape(passkey)
		}
		// HTML permits </td> to be omitted. The browser adds it when copying
		// a row, but the original response may only contain the opening tags.
		cells := iptCell.Split(r, -1)[1:]
		for _, c := range cells {
			if n := parseSize(cellText(c)); n > 0 && it.Size == 0 && !strings.Contains(c, "details.php") && !iptHV.MatchString(c) {
				it.Size = n
			}
		}
		if m := iptSeeders.FindStringSubmatch(r); m != nil {
			n, _ := strconv.Atoi(strings.ReplaceAll(m[1], ",", ""))
			it.Seeders = intPtr(n)
			if l := iptLeech.FindStringSubmatch(r); l != nil {
				p, _ := strconv.Atoi(strings.ReplaceAll(l[1], ",", ""))
				it.Peers = intPtr(n + p)
			}
		}
		// Current pages use plain final columns: snatches, seeders, leechers.
		// The optional files column changes earlier indexes, not these two.
		if it.Seeders == nil && len(cells) >= 9 {
			seeds, se := strconv.Atoi(strings.ReplaceAll(cellText(cells[len(cells)-2]), ",", ""))
			leeches, le := strconv.Atoi(strings.ReplaceAll(cellText(cells[len(cells)-1]), ",", ""))
			if se == nil && le == nil && seeds >= 0 && leeches >= 0 {
				it.Seeders, it.Peers = intPtr(seeds), intPtr(seeds+leeches)
			}
		}
		if it.Title != "" {
			out = append(out, it)
		}
	}
	if links > 0 && len(out) == 0 {
		// Rows with files but no readable name: the page changed shape. Say so
		// rather than report an empty, healthy search.
		return nil, &Error{Kind: KindBroken, Msg: "IPTorrents answered with a list HolyArrs could not read"}
	}
	return out, nil
}

// iptTitleLink finds a row's title link: the link classed "hv", or else the
// first link to a details page. It gives the link's address and its text.
func iptTitleLink(row string) (href, title string) {
	var fallback [2]string
	for _, a := range iptAnchor.FindAllStringSubmatch(row, -1) {
		h := iptHref.FindStringSubmatch(a[1])
		if h == nil {
			continue
		}
		addr, text := htmlesc.UnescapeString(h[1]), cellText(iptTooltip.ReplaceAllString(a[2], ""))
		if text == "" || !strings.HasPrefix(addr, "/") || strings.HasPrefix(addr, "/download.php") {
			continue
		}
		if iptHV.MatchString(a[1]) {
			return addr, text
		}
		if fallback[0] == "" && iptDetails.MatchString(addr) {
			fallback = [2]string{addr, text}
		}
	}
	return fallback[0], fallback[1]
}

// siteTest reads the site's newest list; a site with none runs one small search.
func (c *Client) siteTest(ctx context.Context) (int, error) {
	q := Query{feed: true}
	if card := siteCard(c.cfg.Site); card != nil && card.Latest == nil && card.Uses == "" {
		q = Query{Title: "linux"}
	}
	items, err := c.siteSearch(ctx, q, c.cfg.Observe)
	return len(items), err
}

// FileHeader gives the headers src's own site needs to hand out a Release
// file: the IPTorrents sign-in cookie. Download links from a cookie-only
// search carry no passkey, so the Downloader could not fetch them; HolyArrs
// fetches the file with this cookie and sends the file instead. Nil for
// every other Source, and the cookie is never put in a link.
func FileHeader(ctx context.Context, src domain.Source, sec SecretReader) (http.Header, error) {
	if card := siteCard(src.Extra[extraSiteKind]); card != nil {
		switch card.SignIn.Type {
		case "password":
			if card.Uses == siteAvistaz {
				return nil, nil // Prowlarr and Jackett fetch these files by the link alone; not yet confirmed with an account
			}
			if passwordLogin(src) {
				return passwordFileHeader(ctx, card, src, sec)
			}
			return cookieFileHeader(ctx, src, sec)
		case "cookie":
			return cookieFileHeader(ctx, src, sec)
		case "key":
			return keyFileHeader(ctx, card, src, sec)
		}
	}
	if src.Extra[extraSiteKind] != "iptorrents" {
		return nil, nil
	}
	cfg, err := ConfigFor(ctx, src, sec)
	if err != nil {
		return nil, err
	}
	if cfg.SiteLogin == "cookie" {
		if c := iptCookie(cfg.APIKey); c != "" {
			return iptCookieHeader(c, cfg.SiteAgent), nil
		}
		return nil, nil
	}
	k := iptKeys(cfg.APIKey, cfg.SiteUser)
	if k.uid != "" && k.passkey != "" {
		// Links from the site's RSS carry the passkey; they need no cookie.
		return nil, nil
	}
	if c := k.cookie(); c != "" {
		return http.Header{"Cookie": {c}}, nil
	}
	return nil, nil
}

// cookieFileHeader is the cookie a site card that signs in by cookie needs
// for its files: such a site hands them out only to a signed-in browser.
func cookieFileHeader(ctx context.Context, src domain.Source, sec SecretReader) (http.Header, error) {
	cfg, err := ConfigFor(ctx, src, sec)
	if err != nil {
		return nil, err
	}
	if c := iptCookie(cfg.APIKey); c != "" {
		return iptCookieHeader(c, cfg.SiteAgent), nil
	}
	return nil, nil
}

// keyFileHeader is the headers of a card's search that hold its key, which
// such a site also asks for on the file. Nil when the key goes in the address.
func keyFileHeader(ctx context.Context, card *cards.Card, src domain.Source, sec SecretReader) (http.Header, error) {
	cfg, err := ConfigFor(ctx, src, sec)
	if err != nil || cfg.APIKey == "" {
		return nil, err
	}
	var head http.Header
	for name, v := range card.Search.Headers {
		if strings.Contains(v, "{key}") {
			if head == nil {
				head = http.Header{}
			}
			head.Set(name, strings.ReplaceAll(v, "{key}", cfg.APIKey))
		}
	}
	return head, nil
}

// FileHeaders is FileHeader reading keys from sec, as the grab step asks.
func FileHeaders(sec SecretReader) func(context.Context, domain.Source) (http.Header, error) {
	return func(ctx context.Context, src domain.Source) (http.Header, error) { return FileHeader(ctx, src, sec) }
}
