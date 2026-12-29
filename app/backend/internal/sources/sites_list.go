package sources

import (
	"errors"
	"slices"
	"strings"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
)

// Site describes one site for the add form.
type Site struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	URL     string `json:"url"`
	Private bool   `json:"private"`
	// SignIn is what the site asks for: "none", "key", "cookie" or "password"
	// (a user name and a password, or a cookie).
	SignIn string `json:"sign_in"`
	// User is what the site calls the user id it asks beside the key.
	User string `json:"user,omitempty"`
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

// genericSites are no one site: a card never takes their place.
var genericSites = []Site{
	{ID: siteUnit3D, Name: "UNIT3D", Private: true, SignIn: "key", Kinds: []string{"movie", "tv"}, GapMS: 2500, PerHour: 100, TimeoutMS: 30000},
}

func isGeneric(id string) bool {
	return slices.ContainsFunc(genericSites, func(s Site) bool { return s.ID == id })
}

// siteCard is the card a site is read with now; nil for a site saved as a type of its own (see sites_named.go) and for one the list doesn't have.
func siteCard(id string) *cards.Card {
	if isGeneric(id) {
		return nil
	}
	if c := cards.Current()[id]; c != nil && (c.Uses == "" || c.Uses == siteAvistaz) {
		return c
	}
	return nil
}

// Sites lists the sites that can be added now, in the order the add form
// shows them: by name.
func Sites() []Site {
	all := cards.Current()
	out := make([]Site, 0, len(all)+len(genericSites))
	out = append(out, genericSites...)
	for id, c := range all {
		if isGeneric(id) {
			continue
		}
		if s, ok := cardSite(c); ok {
			out = append(out, s)
		}
	}
	slices.SortFunc(out, func(a, b Site) int {
		if n := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); n != 0 {
			return n
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out
}

// SiteByID finds a site that can be added now.
func SiteByID(id string) (Site, bool) {
	for _, s := range genericSites {
		if s.ID == id {
			return s, true
		}
	}
	return cardSite(cards.Current()[id])
}

// siteAddress is the address src is called and shown at: its own, or the
// site's address of today when the saved one is where the site was before.
func siteAddress(src domain.Source) string {
	card := siteCard(src.Extra[extraSiteKind])
	if src.Format != "site" || card == nil || !slices.ContainsFunc(card.MovedFrom, func(old string) bool { return sameSiteURL(old, src.URL) }) {
		return src.URL
	}
	return card.Addresses[0]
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
	return Site{User: c.SignIn.User, SecondName: second, ID: c.ID, Name: c.Name, URL: c.Addresses[0], Private: c.Private, SignIn: c.SignIn.Type, Uses: c.Uses, KeyName: c.SignIn.Name, KeyWhere: c.SignIn.Where, Kinds: kinds,
		GapMS: c.Pacing.GapMS, PerHour: c.Pacing.PerHour, TimeoutMS: c.Pacing.TimeoutMS}, true
}

// noCard says why a site has no card: the list hasn't arrived (or only an old
// saved one is there), or it lacks it.
func noCard() string {
	if len(cards.Current()) == 0 || !cards.Fresh() {
		return BlockNoList
	}
	return BlockSiteGone
}

// errSiteGone answers a call to a Source whose site has no usable card now.
func errSiteGone() *Error {
	if noCard() == BlockNoList {
		return &Error{Kind: KindBlocked, Detail: BlockNoList, Msg: "HolyArrs has not got the newest site list yet"}
	}
	return &Error{Kind: KindBlocked, Detail: BlockSiteGone, Msg: "the site is not on the list of sites HolyArrs can read"}
}

// ErrNoList refuses to save a site while there is no site list.
var ErrNoList = errors.New(blockText[BlockNoList])

// errNoSite refuses to save a site there is no card for.
func errNoSite() error {
	if noCard() == BlockNoList {
		return ErrNoList
	}
	return ErrSite
}

// HasSite says whether a Source can be added on the site now.
func HasSite(id string) bool {
	_, ok := SiteByID(id)
	return ok
}

// siteMissing says whether src is on a site there is no card for now.
func siteMissing(src domain.Source) bool {
	id := src.Extra[extraSiteKind]
	return src.Format == "site" && id != "" && !isGeneric(id) && siteCard(id) == nil
}

// NoCard says whether err is a missing card: nothing was sent to the site,
// so it is not held against the Source.
func NoCard(err error) bool {
	var se *Error
	return errors.As(err, &se) && (se.Detail == BlockNoList || se.Detail == BlockSiteGone)
}

// WhyNoCard is why err is a missing card, in words for the person, and whether
// the site list still has to arrive; "" for any other error.
func WhyNoCard(err error) (why string, arrives bool) {
	var se *Error
	if !NoCard(err) || !errors.As(err, &se) {
		return "", false
	}
	return blockText[se.Detail], se.Detail == BlockNoList
}
