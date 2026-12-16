package sources

import (
	"context"
	"errors"
	htmlesc "html"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

var (
	x1337RowRE    = regexp.MustCompile(`(?is)<tr\b[^>]*>(.*?)</tr>`)
	x1337LinkRE   = regexp.MustCompile(`(?is)<td\s+class=["'][^"']*coll-1[^"']*["'][^>]*>.*?<a\s+href=["'](/torrent/[^"']+)["'][^>]*>(.*?)</a>`)
	x1337SeedRE   = regexp.MustCompile(`(?is)<td\s+class=["'][^"']*coll-2[^"']*["'][^>]*>\s*([0-9,]+)`)
	x1337LeechRE  = regexp.MustCompile(`(?is)<td\s+class=["'][^"']*coll-3[^"']*["'][^>]*>\s*([0-9,]+)`)
	x1337SizeRE   = regexp.MustCompile(`(?is)<td\s+class=["'][^"']*coll-4[^"']*["'][^>]*>(.*?)</td>`)
	x1337TagRE    = regexp.MustCompile(`(?is)<[^>]+>`)
	x1337HumanRE  = regexp.MustCompile(`(?i)([0-9]+(?:\.[0-9]+)?)\s*(TiB|GiB|MiB|KiB|TB|GB|MB|KB|B)`)
	x1337MagnetRE = regexp.MustCompile(`(?i)magnet:\?xt=urn:btih:[^"'\s<>]+`)
)

func needsDetailResolve(site string) bool {
	return site == "1337x" || site == "torrent9"
}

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
	m := x1337MagnetRE.FindString(htmlesc.UnescapeString(string(raw)))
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

// 1337x serves search and category listings in HTML tables; the magnet link is
// resolved lazily at grab time via GrabLink.
func (c *Client) search1337x(ctx context.Context, base, text string, q Query) ([]Item, error) {
	cat := "Movies"
	switch {
	case q.Music:
		cat = "Music"
	case q.TV:
		cat = "TV"
	}
	u := base + "/cat/" + cat + "/1/"
	if !q.feed && text != "" {
		u = base + "/category-search/" + url.PathEscape(text) + "/" + cat + "/1/"
	}
	raw, err := c.send(ctx, http.MethodGet, u, nil, nil)
	if err != nil {
		return nil, err
	}
	return parse1337x(raw, base)
}

func parse1337x(raw []byte, base string) ([]Item, error) {
	body := string(raw)
	if !strings.Contains(body, "<table") && !strings.Contains(body, "<html") {
		return nil, &Error{Kind: KindBroken, Msg: "1337x answered with something that is not its torrent list"}
	}
	var out []Item
	for _, rm := range x1337RowRE.FindAllStringSubmatch(body, -1) {
		row := rm[1]
		lm := x1337LinkRE.FindStringSubmatch(row)
		if len(lm) != 3 {
			continue
		}
		path := lm[1]
		title := strings.TrimSpace(htmlesc.UnescapeString(x1337TagRE.ReplaceAllString(lm[2], "")))
		if title == "" {
			continue
		}
		sm := x1337SizeRE.FindStringSubmatch(row)
		if len(sm) != 2 {
			continue
		}
		size := parse1337Size(htmlesc.UnescapeString(x1337TagRE.ReplaceAllString(sm[1], "")))
		if size <= 0 {
			continue
		}
		link := base + path
		it := Item{
			Title:    title,
			GUID:     link,
			Protocol: "torrent",
			Size:     size,
			Link:     link,
			InfoURL:  link,
		}
		if s := x1337SeedRE.FindStringSubmatch(row); len(s) == 2 {
			seeds, _ := strconv.Atoi(strings.ReplaceAll(s[1], ",", ""))
			seeds = max(0, seeds)
			leech := 0
			if l := x1337LeechRE.FindStringSubmatch(row); len(l) == 2 {
				leech, _ = strconv.Atoi(strings.ReplaceAll(l[1], ",", ""))
				leech = max(0, leech)
			}
			it.Seeders = intPtr(seeds)
			it.Peers = intPtr(seeds + leech)
		}
		out = append(out, it)
	}
	return out, nil
}

func parse1337Size(raw string) int64 {
	m := x1337HumanRE.FindStringSubmatch(strings.TrimSpace(raw))
	if len(m) != 3 {
		return 0
	}
	val, err := strconv.ParseFloat(m[1], 64)
	if err != nil || val <= 0 {
		return 0
	}
	var mult float64 = 1
	switch strings.ToUpper(m[2]) {
	case "KIB":
		mult = 1024
	case "MIB":
		mult = 1024 * 1024
	case "GIB":
		mult = 1024 * 1024 * 1024
	case "TIB":
		mult = 1024 * 1024 * 1024 * 1024
	case "KB":
		mult = 1000
	case "MB":
		mult = 1000 * 1000
	case "GB":
		mult = 1000 * 1000 * 1000
	case "TB":
		mult = 1000 * 1000 * 1000 * 1000
	}
	return int64(val * mult)
}

// grabWithSource finishes GrabLink once the Source is known: it puts the
// Source's key back into a hidden link and, for sites whose list holds only a
// page link, looks the magnet up on that page.
func grabWithSource(ctx context.Context, src domain.Source, sec SecretReader, linkRef string, hasHidden bool) (string, error) {
	siteID := src.Extra[extraSiteKind]
	unit3d := src.Format == "site" && siteID == siteUnit3D
	if !hasHidden && !unit3d && (src.Format != "site" || !needsDetailResolve(siteID)) {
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
	if src.Format == "site" && needsDetailResolve(siteID) {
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
