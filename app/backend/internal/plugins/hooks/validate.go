package hooks

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Card is a Home widget or a title page section: plain data that HolyArrs
// draws with its own parts. A plugin never sends markup or script.
type Card struct {
	Title string    `json:"title"`
	Rows  []CardRow `json:"rows"`
}

// CardRow is one line of a Card. Link is a page inside HolyArrs, or a
// website the owner approved for the plugin (its port, when the URL has
// one); the app marks such rows as leaving HolyArrs.
// Value, when set, is a short figure ("233", "12 TB", "98%") HolyArrs
// draws large in front of Text, the way its own Home tiles show a number,
// so a widget can read like them without sending any markup.
type CardRow struct {
	Value   string `json:"value,omitempty"`
	Text    string `json:"text"`
	Sub     string `json:"sub,omitempty"`
	TitleID int64  `json:"title_id,omitempty"`
	Link    string `json:"link,omitempty"`
}

// Tool is one assistant tool a plugin offers. Scopes are the plugin scopes
// the tool uses: it is listed only for people whose own rights cover them.
type Tool struct {
	Name   string         `json:"name"`
	About  string         `json:"about"`
	Scopes []string       `json:"scopes,omitempty"`
	Input  map[string]any `json:"input,omitempty"`
}

// Page is one plugin page, a file in the plugin's own pages folder.
type Page struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	File  string `json:"file"`
	// OnTitles also puts the page in the menu of titles of these kinds
	// ("movie", "show", "episode"), with Title as the label.
	OnTitles []string `json:"on_titles,omitempty"`
	// Sidebar is where the plugin suggests the page sits if the owner pins it.
	Sidebar *PageSidebar `json:"sidebar,omitempty"`
}

// PageSidebar is a plugin's suggested place for a pinned page. Section is one
// of HolyArrs' own (top, library, yours, activity, system) or a new one of the
// plugin's, which Heading names. Lower weights come first.
type PageSidebar struct {
	Section       string `json:"section"`
	Heading       string `json:"heading,omitempty"`
	SectionWeight *int   `json:"section_weight,omitempty"`
	Weight        *int   `json:"weight,omitempty"`
}

var ownSections = []string{"top", "library", "yours", "activity", "system"}

func checkSidebar(s *PageSidebar) error {
	if s == nil {
		return nil
	}
	if !pageRe.MatchString(s.Section) {
		return errors.New("sidebar section: use a-z, 0-9 and -")
	}
	own := slices.Contains(ownSections, s.Section)
	if err := plainText(s.Heading, !own); err != nil || len([]rune(s.Heading)) > headingMax {
		return fmt.Errorf("sidebar heading: a new section needs one of at most %d characters", headingMax)
	}
	for _, w := range []*int{s.Weight, s.SectionWeight} {
		if w != nil && (*w < 0 || *w > 1000) {
			return errors.New("sidebar weights go from 0 to 1000")
		}
	}
	return nil
}

const (
	textMax  = 200
	valueMax = 12 // a figure, not a sentence: it is drawn at the Home tiles' number size
	rowsMax  = 20
	toolsMax = 20
	pagesMax = 8
	// headingMax keeps a plugin's own sidebar heading to one short line.
	headingMax = 40
)

var (
	nameRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)
	pageRe = regexp.MustCompile(`^[a-z][a-z0-9-]{0,29}$`)
	linkRe = regexp.MustCompile(`^/[a-z0-9][a-z0-9/_\-?=&.]*$`)
)

// decodeStrict reads b into v, refusing unknown fields and trailing data.
func decodeStrict(b []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return fmt.Errorf("not valid: %w", err)
	}
	if d.More() {
		return errors.New("not valid: trailing data")
	}
	return nil
}

// plainText is short text with no markup.
func plainText(s string, need bool) error {
	switch {
	case need && strings.TrimSpace(s) == "":
		return errors.New("text is empty")
	case utf8.RuneCountInString(s) > textMax:
		return fmt.Errorf("text is over %d characters", textMax)
	case strings.ContainsAny(s, "<>"):
		return errors.New("text has markup")
	}
	return nil
}

// CheckCard reads a widget or section and refuses anything but plain data.
// Its links go to HolyArrs pages only.
func CheckCard(b []byte) (Card, error) {
	return CheckCardHost(b, nil)
}

// CheckCardHost is CheckCard with external links: hostOK says which
// websites a row may link to, and nil leaves links to HolyArrs pages only.
func CheckCardHost(b []byte, hostOK func(host string) bool) (Card, error) {
	var c Card
	if err := decodeStrict(b, &c); err != nil {
		return Card{}, err
	}
	if err := plainText(c.Title, true); err != nil {
		return Card{}, fmt.Errorf("title: %w", err)
	}
	if len(c.Rows) > rowsMax {
		return Card{}, fmt.Errorf("more than %d rows", rowsMax)
	}
	for i, r := range c.Rows {
		if err := plainText(r.Text, true); err != nil {
			return Card{}, fmt.Errorf("row %d: %w", i+1, err)
		}
		if err := plainText(r.Sub, false); err != nil {
			return Card{}, fmt.Errorf("row %d: %w", i+1, err)
		}
		if err := plainText(r.Value, false); err != nil {
			return Card{}, fmt.Errorf("row %d: value: %w", i+1, err)
		}
		if (r.Value != "" && strings.TrimSpace(r.Value) == "") || utf8.RuneCountInString(r.Value) > valueMax || strings.ContainsAny(r.Value, "\n\r\t") {
			return Card{}, fmt.Errorf("row %d: value is over %d characters or not one line", i+1, valueMax)
		}
		if r.Link != "" {
			if err := checkLink(r.Link, hostOK); err != nil {
				return Card{}, fmt.Errorf("row %d: %w", i+1, err)
			}
		}
		if r.TitleID < 0 {
			return Card{}, fmt.Errorf("row %d: bad title id", i+1)
		}
	}
	if c.Rows == nil {
		c.Rows = []CardRow{}
	}
	return c, nil
}

// linkBad is the one refusal for a row link that is neither a page inside
// HolyArrs nor a website the owner approved for the plugin.
const linkBad = "links go to a HolyArrs page or a website the owner approved for this plugin"

// checkLink checks one row link: a page inside HolyArrs, or an http/https
// URL whose host hostOK approves. A nil hostOK refuses every website. The
// host it hands to hostOK is lowercase, as written in the URL with its port
// when the URL has one; hostOK decides what a port means.
func checkLink(link string, hostOK func(host string) bool) error {
	if linkRe.MatchString(link) && !strings.Contains(link, "..") && link != "/api" && !strings.HasPrefix(link, "/api/") {
		return nil
	}
	if hostOK == nil || len(link) > 500 {
		return errors.New(linkBad)
	}
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Hostname() == "" {
		return errors.New(linkBad)
	}
	if !hostOK(strings.ToLower(u.Host)) {
		return errors.New(linkBad)
	}
	return nil
}

// CheckTools reads a plugin's tool list. valid says whether a scope name is
// known.
func CheckTools(b []byte, valid func(string) bool) ([]Tool, error) {
	var ts []Tool
	if err := decodeStrict(b, &ts); err != nil {
		return nil, err
	}
	if len(ts) > toolsMax {
		return nil, fmt.Errorf("more than %d tools", toolsMax)
	}
	seen := map[string]bool{}
	for _, t := range ts {
		if !nameRe.MatchString(t.Name) || seen[t.Name] {
			return nil, fmt.Errorf("tool name %q: use a-z, 0-9 and _, once each", clip(t.Name, 40))
		}
		seen[t.Name] = true
		if err := plainText(t.About, true); err != nil {
			return nil, fmt.Errorf("tool %s: %w", t.Name, err)
		}
		if len(t.Scopes) == 0 {
			return nil, fmt.Errorf("tool %s: list the permissions it uses", t.Name)
		}
		for _, s := range t.Scopes {
			if !valid(s) {
				return nil, fmt.Errorf("tool %s: unknown permission %q", t.Name, clip(s, 60))
			}
		}
	}
	return ts, nil
}

// CheckPages reads a plugin's page list.
func CheckPages(b []byte) ([]Page, error) {
	var ps []Page
	if err := decodeStrict(b, &ps); err != nil {
		return nil, err
	}
	if len(ps) > pagesMax {
		return nil, fmt.Errorf("more than %d pages", pagesMax)
	}
	seen := map[string]bool{}
	for _, p := range ps {
		if !pageRe.MatchString(p.ID) || seen[p.ID] {
			return nil, fmt.Errorf("page id %q: use a-z, 0-9 and -, once each", clip(p.ID, 30))
		}
		seen[p.ID] = true
		if err := plainText(p.Title, true); err != nil {
			return nil, fmt.Errorf("page %s: %w", p.ID, err)
		}
		if !safeFile(p.File) || path.Ext(p.File) != ".html" {
			return nil, fmt.Errorf("page %s: file must be an .html file inside the pages folder", p.ID)
		}
		if err := checkSidebar(p.Sidebar); err != nil {
			return nil, fmt.Errorf("page %s: %w", p.ID, err)
		}
		for i, k := range p.OnTitles {
			if k != "movie" && k != "show" && k != "episode" || slices.Contains(p.OnTitles[:i], k) {
				return nil, fmt.Errorf(`page %s: on_titles takes "movie", "show" and "episode", once each`, p.ID)
			}
		}
	}
	return ps, nil
}

// safeFile is a relative slash path that stays inside its folder.
func safeFile(f string) bool {
	if f == "" || strings.HasPrefix(f, "/") || strings.Contains(f, "\\") || strings.ContainsRune(f, 0) {
		return false
	}
	c := path.Clean(f)
	return c == f && c != "." && !strings.HasPrefix(c, "../") && c != ".."
}
