package sources

import (
	"net/url"
	"strings"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
)

// A named site is one whose card only names a type HolyArrs reads anyway
// (cards.Uses). It is saved as an ordinary Source of that type, so it works
// like one added by hand, also when its card later changes or goes.

// extraNamedSite is the Extra key of the card a Source was added from.
const extraNamedSite = "named_site"

// useNamed fills a new Source on a named site and gives its card's id. site
// becomes the site the Source is read as: UNIT3D, or none for a feed.
func useNamed(in *Input, src *domain.Source, site *Site) (id string, err error) {
	key := strings.TrimSpace(in.APIKey)
	if site.SignIn == "key" && key == "" {
		return "", ErrSiteKey
	}
	if site.SignIn != "key" {
		// The site asks for none, so one typed for another site stays out.
		in.APIKey = ""
	}
	id, in.Protocol = site.ID, namedProtocol(*site)
	if site.Uses == siteUnit3D {
		site.ID = siteUnit3D
		return id, nil
	}
	src.Format, site.ID = site.Uses, ""
	if src.Format == "rss" {
		in.URL, in.APIKey = namedFeed(id, in.URL, key), ""
	}
	return id, nil
}

// sameNamed reads a change that names the site src was added as, as the config
// file sends it, as a change to the type it was saved as.
func sameNamed(in *Input, src *domain.Source) {
	id := src.Extra[extraNamedSite]
	if in.Format != "site" || id == "" || in.Site != id {
		return
	}
	in.Format, in.Site, in.Protocol = src.Format, src.Extra[extraSiteKind], ""
	u := strings.TrimRight(strings.TrimSpace(in.URL), "/?")
	if src.Format != "rss" || u == "" || strings.Contains(u, "?") {
		return
	}
	if strings.HasPrefix(src.URL+"/", u+"/") {
		// The site's own address, or the saved one: the feed stays where it is.
		in.URL = ""
		return
	}
	in.URL, _ = splitRSS(namedFeed(id, u, ""))
}

// namedProtocol is what a site's Releases are downloaded by.
func namedProtocol(s Site) string {
	if s.Uses == "newznab" {
		return "usenet"
	}
	return "torrent"
}

// namedFeed is the whole address of a named rss site: its address and its
// card's feed, with the key in the query, which fill stores as a secret.
func namedFeed(id, address, key string) string {
	c := cards.Current()[id]
	if c == nil {
		return address
	}
	address = strings.TrimRight(strings.TrimSpace(address), "/?")
	if strings.Contains(address, "?") {
		// The whole address with its own query, as pasted from the site.
		return address
	}
	path, _ := splitRSS(c.Feed)
	return strings.TrimSuffix(address, strings.TrimRight(path, "/")) + strings.ReplaceAll(c.Feed, "{key}", url.QueryEscape(key))
}

// namedKey is what a new key typed for src is stored as: for a named rss site
// the whole query its card asks for, else the key itself. Without the card a
// key alone doesn't say where it goes, so the whole address is asked for.
func namedKey(src *domain.Source, key, address string) (string, error) {
	id := src.Extra[extraNamedSite]
	if key == "" || id == "" || src.Format != "rss" || strings.Contains(strings.TrimRight(strings.TrimSpace(address), "?"), "?") {
		return key, nil
	}
	site, ok := SiteByID(id)
	if !ok || site.Uses != "rss" {
		return "", ErrFeedKey
	}
	if site.SignIn != "key" {
		// The feed asks for none, so there is nothing to store.
		return "", nil
	}
	path, q := splitRSS(namedFeed(id, "", key))
	if !strings.HasSuffix(src.URL, path) {
		// The site's feed moved, so the key doesn't fit the saved address.
		return "", ErrFeedKey
	}
	return q, nil
}
