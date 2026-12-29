package sources

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
)

// Built-in sites: a Source with format "site" reads one of these sites
// directly, with no Prowlarr or Jackett in between. Extra["site"] names it.
const extraSiteKind = "site"

// extraSiteUser is the Extra key of a person's user id on a site that asks
// for one beside the key, or the user name of a password sign-in. It is not a secret.
const extraSiteUser = "site_user"

// extraSiteLogin is the Extra key of how a Source on a password site signs
// in: "password", or "cookie" for a browser cookie.
const extraSiteLogin = "site_login"

// extraSiteAgent is the Extra key of the browser user agent sent with a
// site cookie. A cookie made behind the site's bot check only works
// with the browser that made it. It is not a secret.
const extraSiteAgent = "site_agent"

func (c *Client) siteCaps() (Caps, error) {
	s, ok := SiteByID(c.cfg.Site)
	if !ok {
		return Caps{}, errSiteGone()
	}
	caps := Caps{Search: true, TVSearch: slices.Contains(s.Kinds, "tv"), MovieSearch: slices.Contains(s.Kinds, "movie"),
		MusicSearch: slices.Contains(s.Kinds, "music"), Params: map[string][]string{"search": {"q"}}}
	if card := siteCard(s.ID); card != nil && (card.SearchText == "imdb" || card.SearchText == "imdb_then_title") {
		if caps.MovieSearch {
			caps.Params["movie"] = []string{"q", "imdbid"}
		}
		if card.SearchText == "imdb" && caps.TVSearch {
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
		if b, ok, _ := cardRequest(card, base, q, c.cfg.APIKey, c.cfg.SiteUser); ok {
			if items, ok := c.answerAgain(b.URL); ok {
				return markSameSize(items), nil
			}
		}
	}
	if err := c.wait(ctx); err != nil {
		return nil, err
	}
	start := time.Now()
	items, err := c.siteCall(ctx, base, q)
	if observer != nil && ctx.Err() == nil {
		observer(op, time.Since(start), err)
	}
	return markSameSize(items), err
}

func (c *Client) siteCall(ctx context.Context, base string, q Query) ([]Item, error) {
	if card := siteCard(c.cfg.Site); card != nil {
		return c.cardSearch(ctx, card, base, q)
	}
	if c.cfg.Site == siteUnit3D {
		return c.unit3dSearch(ctx, base, q)
	}
	return nil, errSiteGone()
}

func intPtr(n int) *int { return &n }

// siteCookie cleans a browser cookie as pasted: one line, without a leading
// "Cookie:" that some browsers copy along.
func siteCookie(raw string) string {
	s := strings.Join(strings.Fields(raw), " ")
	if len(s) > 7 && strings.EqualFold(s[:7], "cookie:") {
		s = strings.TrimSpace(s[7:])
	}
	return strings.Trim(s, "; ")
}

// siteCookieHeader is the Cookie header, with the browser's user agent when one was given.
func siteCookieHeader(cookie, agent string) http.Header {
	h := http.Header{"Cookie": {cookie}}
	if agent = strings.TrimSpace(agent); agent != "" {
		h.Set("User-Agent", agent)
	}
	return h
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
// file, such as the sign-in cookie of a cookie site. Nil for every other
// Source, and the cookie is never put in a link.
func FileHeader(ctx context.Context, src domain.Source, sec SecretReader) (http.Header, error) {
	if siteMissing(src) {
		return nil, errSiteGone() // it may need a sign-in only the card tells
	}
	card := siteCard(src.Extra[extraSiteKind])
	if card == nil {
		return nil, nil
	}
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
		if notThisKey(card, src.Extra[extraSiteLogin]) {
			return nil, nil // the saved secret is a cookie, not this key
		}
		return keyFileHeader(ctx, card, src, sec)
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
	if c := siteCookie(cfg.APIKey); c != "" {
		return siteCookieHeader(c, cfg.SiteAgent), nil
	}
	return nil, nil
}

// keyFileHeader is the headers of a card's search that hold its key, which
// such a site also asks for on the file. Nil when the key goes in the address.
func keyFileHeader(ctx context.Context, card *cards.Card, src domain.Source, sec SecretReader) (http.Header, error) {
	cfg, err := ConfigFor(ctx, src, sec)
	if err != nil || cfg.APIKey == "" || wholeLine(card, cfg.APIKey) {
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
