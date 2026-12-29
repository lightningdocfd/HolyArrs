package sources

import (
	"slices"
	"strings"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
)

// Site describes one built-in site for the add form.
type Site struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	URL     string `json:"url"`
	Private bool   `json:"private"`
	// SignIn is what the site asks for: "none", "key", "cookie", "password"
	// (a user name and a password, or a cookie), or "user_key" (a user id beside the key, or a cookie: IPTorrents).
	SignIn string `json:"sign_in"`
	// Kinds are the media types the site serves.
	Kinds []string `json:"kinds"`
	// Uses is the type a named site is read as: torznab, newznab, unit3d, rss or avistaz.
	Uses string `json:"uses,omitempty"`
	// KeyName is what the site calls its key or cookie, KeyWhere how to find it.
	KeyName  string `json:"key_name,omitempty"`
	KeyWhere string `json:"key_where,omitempty"`
	// SecondName is what the site calls the secret it asks beside a password.
	SecondName string `json:"second_name,omitempty"`
	// Limits are polite defaults: one call at a time with a gap, a cap per hour.
	GapMS     int `json:"gap_ms"`
	PerHour   int `json:"per_hour"`
	TimeoutMS int `json:"timeout_ms"`
}

// firstCards are the card sites the add form shows first, in this order.
var firstCards = []string{"knaben", "torrentscsv", "subsplease", "nyaa", "yts", "acgrip", "eztv", "internetarchive", "mikan", "torrentday", "torrentleech"}

// codedSites are read by code of their own; a card never takes their place.
var codedSites = []Site{
	{ID: "unit3d", Name: "UNIT3D", Private: true, SignIn: "key", Kinds: []string{"movie", "tv"}, GapMS: 2500, PerHour: 100, TimeoutMS: 30000},
	{ID: "iptorrents", Name: "IPTorrents", URL: "https://iptorrents.com", Private: true, SignIn: "user_key", Kinds: []string{"movie", "tv", "music"}, GapMS: 3000, PerHour: 60, TimeoutMS: 30000},
	{ID: "thepiratebay", Name: "The Pirate Bay", URL: "https://apibay.org", SignIn: "none", Kinds: []string{"movie", "tv", "music"}, GapMS: 2000, PerHour: 100, TimeoutMS: 20000},
	{ID: "limetorrents", Name: "LimeTorrents", URL: "https://www.limetorrents.fun", SignIn: "none", Kinds: []string{"movie", "tv", "music"}, GapMS: 2000, PerHour: 100, TimeoutMS: 20000},
	{ID: "tokyotoshokan", Name: "Tokyo Toshokan", URL: "https://www.tokyotosho.info", SignIn: "none", Kinds: []string{"movie", "tv"}, GapMS: 2000, PerHour: 100, TimeoutMS: 20000},
	{ID: "bangumimoe", Name: "Bangumi Moe", URL: "https://bangumi.moe", SignIn: "none", Kinds: []string{"movie", "tv"}, GapMS: 2000, PerHour: 100, TimeoutMS: 20000},
	{ID: "torrentdownload", Name: "TorrentDownload", URL: "https://www.torrentdownload.info", SignIn: "none", Kinds: []string{"movie", "tv", "music"}, GapMS: 2000, PerHour: 100, TimeoutMS: 20000},
	{ID: "1337x", Name: "1337x", URL: "https://1337x.to", SignIn: "none", Kinds: []string{"movie", "tv", "music"}, GapMS: 2000, PerHour: 100, TimeoutMS: 20000},
	{ID: "torrent9", Name: "Torrent9", URL: "https://www7.torrent9.to", SignIn: "none", Kinds: []string{"movie", "tv"}, GapMS: 2000, PerHour: 100, TimeoutMS: 20000},
	{ID: "bigfangroup", Name: "BigFANGroup", URL: "https://bigfangroup.org", SignIn: "none", Kinds: []string{"movie", "tv", "music"}, GapMS: 2000, PerHour: 100, TimeoutMS: 20000},
}

// oldAddresses are where a site was before it moved for good. A Source saved
// with one is called at the site's address of today.
var oldAddresses = map[string][]string{
	"limetorrents": {"https://www.limetorrents.lol"},
}

func isCoded(id string) bool {
	return slices.ContainsFunc(codedSites, func(s Site) bool { return s.ID == id })
}

// siteCard is the card a site is read with now; nil for a site read by code
// or saved as a type of its own (see sites_named.go) and for one the list doesn't have.
func siteCard(id string) *cards.Card {
	if isCoded(id) {
		return nil
	}
	if c := cards.Current()[id]; c != nil && (c.Uses == "" || c.Uses == siteAvistaz) {
		return c
	}
	return nil
}

// Sites lists the sites that can be added now, in the order the add form
// shows them: the known ones, then the rest of the card list by name.
func Sites() []Site {
	all := cards.Current()
	out := make([]Site, 0, len(all)+len(codedSites))
	for _, id := range firstCards {
		if s, ok := cardSite(all[id]); ok {
			out = append(out, s)
		}
	}
	out = append(out, codedSites...)
	known := len(out)
	for id, c := range all {
		if slices.Contains(firstCards, id) || isCoded(id) {
			continue
		}
		if s, ok := cardSite(c); ok {
			out = append(out, s)
		}
	}
	slices.SortFunc(out[known:], func(a, b Site) int {
		if n := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); n != 0 {
			return n
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out
}

// SiteByID finds a site that can be added now.
func SiteByID(id string) (Site, bool) {
	for _, s := range codedSites {
		if s.ID == id {
			return s, true
		}
	}
	return cardSite(cards.Current()[id])
}

// siteAddress is the address src is called and shown at: its own, or the
// site's address of today when the saved one is where the site was before.
func siteAddress(src domain.Source) string {
	id := src.Extra[extraSiteKind]
	if src.Format != "site" || !slices.ContainsFunc(oldAddresses[id], func(old string) bool { return sameSiteURL(old, src.URL) }) {
		return src.URL
	}
	if s, ok := SiteByID(id); ok {
		return s.URL
	}
	return src.URL
}

func sameSiteURL(a, b string) bool {
	return strings.EqualFold(strings.TrimRight(a, "/"), strings.TrimRight(b, "/"))
}

// cardSite is the add form's entry for a card. A card with no kind of media
// a Source can serve gives none.
func cardSite(c *cards.Card) (Site, bool) {
	if c == nil {
		return Site{}, false
	}
	var kinds []string
	for _, k := range c.Kinds {
		if slices.Contains(AllKinds, k) {
			kinds = append(kinds, k)
		}
	}
	if len(kinds) == 0 {
		return Site{}, false
	}
	second := ""
	if c.SignIn.Login != nil {
		second = c.SignIn.Login.SecondName
	} else if c.Uses == siteAvistaz {
		second = avistazPID
	}
	return Site{SecondName: second, ID: c.ID, Name: c.Name, URL: c.Addresses[0], Private: c.Private, SignIn: c.SignIn.Type, Uses: c.Uses, KeyName: c.SignIn.Name, KeyWhere: c.SignIn.Where, Kinds: kinds,
		GapMS: c.Pacing.GapMS, PerHour: c.Pacing.PerHour, TimeoutMS: c.Pacing.TimeoutMS}, true
}

// errSiteGone answers a call to a Source whose site has no usable card now.
func errSiteGone() *Error {
	return &Error{Kind: KindBlocked, Detail: BlockSiteGone, Msg: "the site is not on the list of built-in sites HolyArrs can read"}
}
