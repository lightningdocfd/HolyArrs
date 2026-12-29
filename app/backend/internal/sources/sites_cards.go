package sources

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards/readers"
)

// Sites read through a site card: the card says how to ask and where each
// value sits, and the calls go out under the Source's own network rules.

// queryKinds are the card kinds a call is for: the one a search wants, or
// for the newest list those the Source's categories name (all when none).
func queryKinds(card *cards.Card, q Query) []string {
	if !q.feed {
		kind := "movie"
		switch {
		case q.Music:
			kind = "music"
		case q.TV:
			kind = "tv"
		}
		if !slices.Contains(card.Kinds, kind) {
			return nil
		}
		return []string{kind}
	}
	var out []string
	for _, n := range q.Categories {
		kind := map[int]string{2: "movie", 3: "music", 5: "tv"}[n/1000]
		if slices.Contains(card.Kinds, kind) && !slices.Contains(out, kind) {
			out = append(out, kind)
		}
	}
	if len(out) == 0 {
		return card.Kinds
	}
	return out
}

// cardText is what the site is searched with; "" reads its newest list.
func cardText(card *cards.Card, q Query) string {
	if q.feed {
		return ""
	}
	switch card.SearchText {
	case "title":
		// A name of marks alone ("!!!") has no cleaned text and sends nothing:
		// Internet Archive answers those marks with an error.
		if t := textQuery(Query{Title: q.Title}); t != "" || !q.Music {
			return t
		}
		return musicText(q.Artist + " " + q.Album)
	case "episode_number":
		return nyaaText(q)
	case "episode_plain":
		return episodeEither.ReplaceAllString(nyaaText(q), "$1")
	case "imdb_then_title":
		if id := fullIMDb(q.IMDb); id != "" && !q.TV && !q.Music {
			return id
		}
	case "imdb":
		if id := fullIMDb(q.IMDb); id != "" {
			return id
		}
		return textQuery(Query{Title: q.Title})
	}
	return siteText(q)
}

// episodeEither is Nyaa's "(05|5)" either-number form, which other sites
// would look for as words.
var episodeEither = regexp.MustCompile(`\((\d{2})\|\d\)$`)

// cardRequest builds the call for q; ok is false when the site has nothing
// to ask for it.
func cardRequest(card *cards.Card, base string, q Query, secret, user string) (b cards.Built, ok bool, err error) {
	kinds := queryKinds(card, q)
	if len(kinds) == 0 {
		return b, false, nil
	}
	text := cardText(card, q)
	// These sites are asked by name alone, so with no name there is no search.
	// And a search with nothing to search for never reads the newest list.
	if !q.feed && text == "" && (card.SearchText == "episode_number" || card.SearchText == "imdb" || card.Latest != nil) {
		return b, false, ErrNothingToSearch
	}
	r := &card.Search
	if text == "" {
		if r = card.Latest; r == nil {
			return b, false, nil
		}
	}
	// A site searched only by IMDb id has nothing to ask without one.
	if !q.feed && q.IMDb == "" && !strings.Contains(r.Path+string(r.Body), "{text}") {
		return b, false, nil
	}
	cq := cards.Query{Text: text, IMDb: q.IMDb, Kinds: kinds, User: strings.TrimSpace(user)}
	switch card.SignIn.Type {
	case "key":
		cq.Key = strings.TrimSpace(secret)
	case "cookie", "password":
		cq.Cookie = siteCookie(secret)
	}
	b, err = card.Build(r, base, cq)
	return b, err == nil, err
}

// cardSignIn is what the person sees when a site that signs in with a cookie
// or a key has none saved, or no longer takes it. Both are empty for a site
// that asks for nothing. byCookie is a password site used with a cookie.
func cardSignIn(card *cards.Card, byCookie bool) (missing, refused string) {
	switch {
	case card.SignIn.Type == "password" && !byCookie:
		return signInWords(card)
	case card.SignIn.Type == "cookie", card.SignIn.Type == "password":
		return card.Name + " needs your browser cookie", card.Name + " no longer takes the cookie; copy a fresh one"
	case card.SignIn.Type == "key":
		key := keyName(card)
		if u := card.SignIn.User; u != "" {
			return card.Name + " needs your " + u + " and your " + key, card.Name + " refused your " + u + " or your " + key + "; check both on the site"
		}
		return card.Name + " needs your " + key, card.Name + " refused your " + key + "; check it on the site and paste it again"
	}
	return "", ""
}

func (c *Client) cardSearch(ctx context.Context, card *cards.Card, base string, q Query) ([]Item, error) {
	if c.cfg.Login != nil {
		return c.passwordSearch(ctx, card, base, q)
	}
	items, err := c.cardAsk(ctx, card, base, q, c.cfg.APIKey)
	id := fullIMDb(q.IMDb)
	if card.SearchText != "imdb_then_title" || q.feed || q.TV || q.Music || id == "" || err == nil && len(items) > 0 {
		return items, err
	}
	if err != nil {
		return nil, err
	}
	// Many uploads carry no IMDb tag, so an empty id search asks by title,
	// and drops what is tagged as a different movie.
	by := q
	by.IMDb = ""
	items, err = c.cardAsk(ctx, card, base, by, c.cfg.APIKey)
	wanted := readers.IMDb(id)
	return slices.DeleteFunc(items, func(it Item) bool { return it.IMDb != "" && it.IMDb != wanted }), err
}

// notThisKey says whether the saved secret is a browser cookie where the
// site's card asks for a key now, so it must not be sent as one.
func notThisKey(card *cards.Card, login string) bool {
	return card != nil && card.SignIn.Type == "key" && login == "cookie"
}

// wholeLine says whether secret is a cookie, a link or a "u=..;tp=.." line
// where a site that takes a user id wants the bare key beside it.
func wholeLine(card *cards.Card, secret string) bool {
	return card.SignIn.User != "" && (strings.ContainsAny(secret, "=;") || strings.Contains(secret, "://"))
}

func keyName(card *cards.Card) string { return cmp.Or(card.SignIn.Name, "API key") }

// cookieTwin is the site that reads the same place with a browser cookie, by
// the list's naming: "<id>-cookie".
func cookieTwin(id string) *cards.Card {
	if c := siteCard(id + "-cookie"); c != nil && c.SignIn.Type == "cookie" {
		return c
	}
	return nil
}

// cardAsk asks the site once, signed in with secret: its key or its cookie.
func (c *Client) cardAsk(ctx context.Context, card *cards.Card, base string, q Query, secret string) ([]Item, error) {
	if card.Uses == siteAvistaz {
		return c.avistazAsk(ctx, card, base, q, secret)
	}
	cookieSite := card.SignIn.Type == "cookie" || card.SignIn.Type == "password"
	if notThisKey(card, c.cfg.SiteLogin) {
		msg := card.Name + " now signs in with your " + keyName(card) + ": remove this Source and add the site again"
		if by := cookieTwin(card.ID); by != nil {
			msg = card.Name + " takes no browser cookie: remove this Source and add " + by.Name + " instead"
		}
		return nil, &Error{Kind: KindLoginRefused, Msg: msg, Plain: true}
	}
	if wholeLine(card, secret) {
		return nil, &Error{Kind: KindLoginRefused, Msg: card.Name + " needs only your " + keyName(card) + ", not a whole link or cookie; paste just that", Plain: true}
	}
	missing, refused := cardSignIn(card, c.cfg.Login == nil)
	if cookieSite && siteCookie(secret) == "" || missing != "" && strings.TrimSpace(secret) == "" || card.SignIn.User != "" && strings.TrimSpace(c.cfg.SiteUser) == "" {
		return nil, &Error{Kind: KindLoginRefused, Msg: missing, Plain: true}
	}
	b, ok, err := cardRequest(card, base, q, secret, c.cfg.SiteUser)
	if !ok {
		return nil, err
	}
	head := http.Header{}
	for k, v := range b.Headers {
		head.Set(k, v)
	}
	if agent := strings.TrimSpace(c.cfg.SiteAgent); cookieSite && c.cfg.Login == nil && agent != "" {
		// A cookie made behind a bot check only works with the browser that made it.
		head.Set("User-Agent", agent)
	}
	raw, err := c.send(ctx, b.Method, b.URL, b.Body, head)
	var se *Error
	if refused != "" && errors.As(err, &se) && (se.Kind == KindLoginRefused || card.SignIn.Refused404 && se.Kind == KindBroken && strings.HasPrefix(se.Msg, "404")) {
		return nil, &Error{Kind: KindLoginRefused, Msg: refused}
	}
	if err != nil {
		return nil, err
	}
	if l := card.SignIn.Login; l != nil && bytes.Contains(raw, []byte("<input")) {
		// A site that ended the session answers with its sign-in page.
		if page, err := readers.ParsePage(raw, "", &url.URL{}); err == nil && page.AsksPassword(l.Password) && !page.Has(l.SignedIn) {
			return nil, &Error{Kind: KindLoginRefused, Msg: refused}
		}
	}
	items, err := parseCard(card, base, raw)
	if errors.As(err, &se) {
		// The site's own words could repeat what it was sent, and run long.
		// The key goes first, so a cut never leaves part of it.
		said := c.scrub(se.Msg)
		if c.cfg.Login != nil {
			said = withoutSession(said, secret)
		}
		msg := []rune(said)
		se.Msg = string(msg[:min(len(msg), 200)])
	}
	if refused != "" && errors.As(err, &se) && se.Kind == KindLoginRefused {
		return nil, &Error{Kind: KindLoginRefused, Msg: refused}
	}
	if err != nil {
		return nil, err
	}
	if id := fullIMDb(q.IMDb); card.SearchText == "imdb" && !q.feed && id != "" {
		// Do not accept an unrelated newest list if the site ignores the id.
		items = slices.DeleteFunc(items, func(it Item) bool { return it.IMDb != readers.IMDb(id) })
	}
	if card.SearchText == "episode_number" && !q.feed {
		c.keepAnswer(b.URL, items)
	}
	return items, nil
}

// parseCard reads a site's answer with its card; base is the Source's address.
func parseCard(card *cards.Card, base string, raw []byte) ([]Item, error) {
	r, err := readers.Compile(card.Reader, base)
	if err != nil {
		return nil, &Error{Kind: KindBroken, Msg: card.Name + " has a site card HolyArrs cannot use"}
	}
	got, err := r.Read(raw)
	var said *readers.SiteError
	switch {
	case errors.As(err, &said):
		return nil, &Error{Kind: KindBroken, Msg: card.Name + " says: " + said.Reason}
	case errors.Is(err, readers.ErrBlocked):
		return nil, &Error{Kind: KindBlocked, Msg: card.Name + " showed a bot check or a block page"}
	case errors.Is(err, readers.ErrSignedOut):
		return nil, &Error{Kind: KindLoginRefused, Msg: card.Name + " asks to sign in again"}
	case err != nil:
		return nil, &Error{Kind: KindBroken, Msg: card.Name + " answered with something that is not its result list"}
	}
	out := make([]Item, 0, len(got))
	for _, g := range got {
		it := Item{Title: g.Title, Link: g.Link, InfoHash: g.InfoHash, InfoURL: webLink(g.InfoURL), Size: g.Size,
			Published: g.Published, IMDb: g.IMDb, Protocol: "torrent", Languages: addLanguages(nil, g.Language)}
		if g.Free {
			it.addFlag(mediafiles.FlagFreeleech)
		}
		it.GUID = g.ID
		if h := strings.ToLower(g.ID); releasename.ValidInfoHash(h) {
			it.GUID = h
		}
		for _, next := range []string{g.InfoURL, g.InfoHash, g.Link} {
			if it.GUID == "" {
				it.GUID = next
			}
		}
		if g.Seeders != nil {
			leechers := 0
			if g.Leechers != nil {
				leechers = *g.Leechers
			}
			it.Seeders, it.Peers = intPtr(*g.Seeders), intPtr(*g.Seeders+leechers)
		}
		out = append(out, it)
	}
	return out, nil
}

// fullIMDb restores IMDb's prefix and leading zeros from HolyArrs' numeric ids.
func fullIMDb(id string) string {
	id = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(id)), "tt")
	if len(id) > 12 {
		return ""
	}
	n, err := strconv.ParseUint(id, 10, 64)
	if err != nil || n == 0 {
		return ""
	}
	s := strconv.FormatUint(n, 10)
	return "tt" + strings.Repeat("0", max(0, 7-len(s))) + s
}
