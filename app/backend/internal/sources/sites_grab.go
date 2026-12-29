package sources

import (
	"context"
	"errors"
	htmlesc "html"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

var pageMagnetRE = regexp.MustCompile(`(?i)magnet:\?xt=urn:btih:[^"'\s<>]+`)

func (c *Client) resolveDetailLink(ctx context.Context, detailURL string) (string, error) {
	if strings.HasPrefix(detailURL, "magnet:") {
		return detailURL, nil
	}
	page, err := detailPageOnSource(c.cfg.URL, detailURL)
	if err != nil {
		return "", err
	}
	raw, err := c.send(ctx, http.MethodGet, page, nil, nil)
	if err != nil {
		return "", err
	}
	m := pageMagnetRE.FindString(htmlesc.UnescapeString(string(raw)))
	if m == "" {
		return "", &Error{Kind: KindBroken, Msg: "the release's page on the site has no magnet link; it may have been removed, so search again"}
	}
	return m, nil
}

// detailPageOnSource puts a stored release page's path on the Source's own
// address, so the grab only ever asks the Source's site (also after its
// address moves to a mirror) and never a host a page or a stored link names.
func detailPageOnSource(base, detailURL string) (string, error) {
	b, err := url.Parse(strings.TrimRight(base, "/"))
	if err != nil || (b.Scheme != "http" && b.Scheme != "https") || b.Host == "" {
		return "", &Error{Kind: KindBroken, Msg: "bad Source address"}
	}
	d, err := url.Parse(detailURL)
	if err != nil || (d.Host != "" && d.Scheme != "http" && d.Scheme != "https") || !strings.HasPrefix(d.Path, "/") || strings.HasPrefix(d.Path, "//") {
		return "", &Error{Kind: KindBroken, Msg: "the release's page link is not a page on the Source's site; search again"}
	}
	out := *b
	prefix := b.Path
	if prefix != "" && strings.HasPrefix(d.Path, prefix+"/") {
		prefix = "" // the stored link already carries the Source's sub-path
	}
	out.Path = prefix + d.Path
	out.RawPath = ""
	if d.RawPath != "" {
		if prefix != "" {
			out.RawPath = b.EscapedPath() + d.RawPath
		} else {
			out.RawPath = d.RawPath
		}
	}
	out.RawQuery = d.RawQuery
	out.Fragment = ""
	return out.String(), nil
}

// grabWithSource finishes GrabLink once the Source is known: it puts the
// Source's key back into a hidden link and, for sites whose list holds only a
// page link, looks the magnet up on that page.
func grabWithSource(ctx context.Context, src domain.Source, sec SecretReader, linkRef string, hasHidden bool) (string, error) {
	if siteMissing(src) && !strings.HasPrefix(linkRef, "magnet:") {
		// Whether the link is a page, or needs a sign-in, only the card tells.
		return "", errSiteGone()
	}
	siteID := src.Extra[extraSiteKind]
	unit3d := src.Format == "site" && siteID == siteUnit3D
	pageLink := false
	if card := siteCard(siteID); src.Format == "site" && card != nil {
		pageLink = card.Reader.PageLink
	}
	if !hasHidden && !unit3d && !pageLink {
		return linkRef, nil
	}
	if hasHidden && src.Format == "irc" && !sameLinkHost(src.URL, linkRef) {
		return "", errors.New("the Release link is for a tracker this rule no longer reads; search again")
	}
	cfg, err := ConfigFor(ctx, src, sec)
	if err != nil {
		return "", err
	}
	link := linkRef
	if hasHidden {
		if link, err = revealLink(linkRef, secretValues(cfg)); err != nil {
			return "", err
		}
	}
	if unit3d {
		return New(cfg).unit3dGrabLink(ctx, link)
	}
	if pageLink {
		return New(cfg).resolveDetailLink(ctx, link)
	}
	return link, nil
}

// sameLinkHost is true when the link and the Source address name the same
// server over the same scheme, so a key never goes to another host or over a
// plainer scheme than the Source now uses.
func sameLinkHost(source, link string) bool {
	a, errA := url.Parse(source)
	b, errB := url.Parse(link)
	if errA != nil || errB != nil || a.Hostname() == "" || !strings.EqualFold(a.Scheme, b.Scheme) {
		return false
	}
	return linkAuthority(a) == linkAuthority(b)
}

// linkAuthority is host:port in lower case, without a trailing dot, with the scheme's usual port filled in.
func linkAuthority(u *url.URL) string {
	port := u.Port()
	if port == "" {
		port = "80"
		if strings.EqualFold(u.Scheme, "https") {
			port = "443"
		}
	}
	return strings.ToLower(strings.TrimSuffix(u.Hostname(), ".")) + ":" + port
}
