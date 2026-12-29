// Package cards loads and checks a site card, and builds its search request.
package cards

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards/readers"
)

// Version is the card format this code understands. HolyArrs skips cards
// with a higher number, so older installs never break on newer cards.
const Version = 2

// Uses are the types HolyArrs reads itself. A format 2 card names one with
// "uses" in place of its own search and reader.
var Uses = []string{"torznab", "newznab", "unit3d", "rss", "avistaz"}

// MaxBytes is the largest card file.
const MaxBytes = 32 << 10

// Card is one site, as data.
type Card struct {
	Schema string `json:"$schema,omitempty"`
	Format int    `json:"format"`
	// Uses is "" for a card with its own search and reader, else one of Uses
	// (format 2): the site is read as that type, and the card gives only its
	// name, address, sign-in and pacing.
	Uses string `json:"uses,omitempty"`
	// Feed is the path of the feed of a card that uses "rss". {key} may stand
	// in its query, never in its path, so the key is kept as a secret.
	Feed      string   `json:"feed,omitempty"`
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	About     string   `json:"about"`
	Languages []string `json:"languages"`
	Kinds     []string `json:"kinds"`
	Private   bool     `json:"private"`
	Addresses []string `json:"addresses"`
	SignIn    SignIn   `json:"sign_in"`
	Pacing    Pacing   `json:"pacing"`
	Search    Request  `json:"search"`
	// SearchText says what {text} holds: "" (title with the episode or
	// year), "title", "episode_number" (Show 05) or "imdb" (the IMDb id,
	// else the title), "imdb_then_title" (a movie by IMDb id, and by title
	// when that finds nothing) or "episode_plain" (as episode_number, but 05
	// where that asks for either of 05 and 5).
	SearchText string `json:"search_text,omitempty"`
	// CategoryJoin goes between the ids of {categories}; a comma without it.
	CategoryJoin string `json:"category_join,omitempty"`
	// MovedFrom are addresses the site left: a Source saved with one is called
	// at the first of Addresses.
	MovedFrom   []string            `json:"moved_from,omitempty"`
	Latest      *Request            `json:"latest,omitempty"`
	Categories  map[string][]string `json:"categories,omitempty"`
	Reader      readers.Spec        `json:"reader"`
	Maintainers []string            `json:"maintainers"`
}

// SignIn says what a person gives HolyArrs for this site. The values go
// into HolyArrs' secret store, never into the card.
type SignIn struct {
	Type string `json:"type"` // none, key, cookie, password
	// Name is what the site calls its key or cookie (or, for a password, the
	// user name), and Where says how to find it there. Both are optional and
	// need format 2.
	Name  string `json:"name,omitempty"`
	Where string `json:"where,omitempty"`
	// User is what the site calls a user id asked beside the key, which is not
	// a secret; it fills {user}.
	User string `json:"user,omitempty"`
	// Refused404 says the site answers a key it doesn't know with "404 Not Found".
	Refused404 bool `json:"refused_404,omitempty"`
	// Login is the site's sign-in page, for type "password" (see login.go).
	Login *Login `json:"login,omitempty"`
}

// Pacing keeps HolyArrs gentle with the site.
type Pacing struct {
	GapMS     int `json:"gap_ms"`
	PerHour   int `json:"per_hour"`
	TimeoutMS int `json:"timeout_ms"`
}

// Request is how to ask the site. Path, body and headers may hold slots
// such as {text}; see Slots.
type Request struct {
	Method  string            `json:"method,omitempty"` // GET (default) or POST
	Path    string            `json:"path"`
	Body    json.RawMessage   `json:"body,omitempty"` // JSON body for POST
	Headers map[string]string `json:"headers,omitempty"`
}

// Slots are the names a request may use.
var Slots = []string{"user", "text", "imdb", "imdb_number", "tmdb", "tvdb", "season", "episode", "category", "categories", "key", "cookie", "page", "limit"}

// Kinds are the kinds of media a site can hold.
var Kinds = []string{"movie", "tv", "music", "book"}

var idRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,38}[a-z0-9])?$`)
var slotRe = regexp.MustCompile(`\{([a-z_]+)\}`)

// Load reads and checks a card file.
func Load(path string) (*Card, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(b)
}

// Parse reads and checks a card. Unknown keys are refused, so a typo
// never goes unnoticed.
func Parse(b []byte) (*Card, error) { return parse(b, true) }

func parse(b []byte, strict bool) (*Card, error) {
	if len(b) > MaxBytes {
		return nil, fmt.Errorf("the card is %d KB; the most is %d KB", len(b)>>10, MaxBytes>>10)
	}
	d := json.NewDecoder(bytes.NewReader(b))
	if strict {
		d.DisallowUnknownFields()
	}
	var c Card
	if err := d.Decode(&c); err != nil {
		return nil, fmt.Errorf("not a card: %w", err)
	}
	if err := c.Check(); err != nil {
		return nil, err
	}
	return &c, nil
}

// Check lists every problem it finds, not just the first.
func (c *Card) Check() error {
	var errs []error
	bad := func(f string, a ...any) { errs = append(errs, fmt.Errorf(f, a...)) }
	if c.Format < 1 || c.Format > Version {
		bad("format must be 1 to %d", Version)
	}
	if c.Format == 1 && (c.Uses != "" || c.Feed != "" || c.SignIn.Name != "" || c.SignIn.Where != "") {
		bad("uses, feed, sign_in.name and sign_in.where need format 2")
	}
	if _, free := c.Reader.Fields["free"]; c.Format == 1 && (free || c.Reader.UTCOffset != 0 || c.Reader.ErrorFrom != "") {
		bad("reader: free, utc_offset and error_from need format 2")
	}
	if !idRe.MatchString(c.ID) {
		bad("id %q: use 1-40 lowercase letters, numbers and dashes", c.ID)
	}
	if strings.TrimSpace(c.Name) == "" || len(c.Name) > 60 {
		bad("name: 1-60 characters")
	}
	if strings.TrimSpace(c.About) == "" || len(c.About) > 160 {
		bad("about: one short line, up to 160 characters")
	}
	if len(c.Languages) == 0 {
		bad(`languages: at least one, such as "en"`)
	}
	if len(c.Kinds) == 0 {
		bad("kinds: at least one of %s", strings.Join(Kinds, ", "))
	}
	for _, k := range c.Kinds {
		if !has(Kinds, k) {
			bad("kinds: %q is not one of %s", k, strings.Join(Kinds, ", "))
		}
	}
	if len(c.Addresses) == 0 {
		bad("addresses: at least one")
	}
	for _, a := range c.Addresses {
		u, err := url.Parse(a)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.HasSuffix(a, "/") {
			bad("addresses: %q must be https://host or https://host/path, with no / at the end", a)
		}
	}
	switch c.SignIn.Type {
	case "none":
		if c.Private {
			bad("sign_in: a private site needs a sign-in type")
		}
	case "key", "cookie":
	case "password":
		if c.Uses == "" {
			c.checkLogin(bad)
		}
	default:
		bad(`sign_in.type: "none", "key", "cookie" or "password"`)
	}
	if c.SignIn.Type != "password" && c.SignIn.Login != nil {
		bad(`sign_in.login: only with type "password"`)
	}
	if len(c.SignIn.Name) > 40 || len(c.SignIn.Where) > 160 {
		bad("sign_in: name up to 40 characters, where up to 160")
	}
	if c.SignIn.Type == "none" && (c.SignIn.Name != "" || c.SignIn.Where != "") {
		bad("sign_in: name and where are for a site that asks for something")
	}
	if c.Pacing.GapMS < 500 || c.Pacing.GapMS > 600000 {
		bad("pacing.gap_ms: 500 to 600000")
	}
	if c.Pacing.PerHour < 1 || c.Pacing.PerHour > 3600 {
		bad("pacing.per_hour: 1 to 3600")
	}
	if c.Pacing.TimeoutMS < 2000 || c.Pacing.TimeoutMS > 60000 {
		bad("pacing.timeout_ms: 2000 to 60000")
	}
	if c.Uses == "" && c.Feed != "" {
		bad(`feed: only for a card that uses "rss"`)
	}
	if c.Uses != "" {
		c.checkUses(bad)
		if len(c.Maintainers) == 0 {
			bad("maintainers: at least one GitHub name")
		}
		return errors.Join(errs...)
	}
	need := map[string]bool{}
	checkReq := func(name string, r *Request) {
		if r.Method != "" && r.Method != "GET" && r.Method != "POST" {
			bad("%s.method: GET or POST", name)
		}
		if !strings.HasPrefix(r.Path, "/") {
			bad("%s.path: starts with /", name)
		}
		if len(r.Body) > 0 && r.Method != "POST" {
			bad("%s.body: only for POST", name)
		}
		texts := []string{r.Path, string(r.Body)}
		for k, v := range r.Headers {
			texts = append(texts, v)
			if strings.EqualFold(k, "host") || strings.EqualFold(k, "content-length") {
				bad("%s.headers: %s is set by HolyArrs", name, k)
			}
		}
		for _, t := range texts {
			for _, m := range slotRe.FindAllStringSubmatch(t, -1) {
				if !has(Slots, m[1]) {
					bad("%s: unknown slot {%s} (known: %s)", name, m[1], strings.Join(Slots, ", "))
				}
				need[m[1]] = true
			}
		}
	}
	if !has([]string{"", "title", "episode_number", "episode_plain", "imdb", "imdb_then_title"}, c.SearchText) {
		bad(`search_text: "title", "episode_number", "episode_plain", "imdb" or "imdb_then_title"`)
	}
	checkReq("search", &c.Search)
	if !strings.Contains(c.Search.Path+string(c.Search.Body), "{text}") && !strings.Contains(c.Search.Path+string(c.Search.Body), "{imdb") {
		bad("search: needs {text} or {imdb} somewhere")
	}
	if c.Latest != nil {
		checkReq("latest", c.Latest)
	}
	if need["user"] != (c.SignIn.User != "") || c.SignIn.User != "" && (c.SignIn.Type != "key" || len(c.SignIn.User) > 40) {
		bad(`{user} and sign_in.user (up to 40 characters) go together, with sign_in.type "key"`)
	}
	if need["key"] && c.SignIn.Type != "key" {
		bad(`{key} needs sign_in.type "key"`)
	}
	// A password is traded for the cookie the site then asks for.
	byCookie := c.SignIn.Type == "cookie" || c.SignIn.Type == "password"
	if need["cookie"] && !byCookie {
		bad(`{cookie} needs sign_in.type "cookie" or "password"`)
	}
	if c.SignIn.Type == "key" && !need["key"] {
		bad(`sign_in.type "key" but no request uses {key}`)
	}
	if byCookie && !need["cookie"] {
		bad(`sign_in.type %q but no request uses {cookie}`, c.SignIn.Type)
	}
	for k := range c.Categories {
		if !has(c.Kinds, k) {
			bad("categories: %q is not one of this card's kinds", k)
		}
	}
	if (need["category"] || need["categories"]) && len(c.Categories) == 0 {
		bad("{category} needs a categories list")
	}
	if len(c.Maintainers) == 0 {
		bad("maintainers: at least one GitHub name")
	}
	if len(c.Addresses) > 0 {
		if _, err := readers.Compile(c.Reader, c.Addresses[0]); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// checkUses checks what only a card that names a type must hold to.
func (c *Card) checkUses(bad func(string, ...any)) {
	if !has(Uses, c.Uses) {
		bad("uses: one of %s", strings.Join(Uses, ", "))
		return
	}
	if has(c.Kinds, "book") {
		bad("kinds: a card with uses has movie, tv or music")
	}
	if c.Uses == "rss" {
		_, query, _ := strings.Cut(c.Feed, "?")
		if !strings.HasPrefix(c.Feed, "/") || strings.Contains(c.Feed, "#") {
			bad("feed: the path of the feed, starting with /")
		}
		slots := slotRe.FindAllString(c.Feed, -1)
		if c.SignIn.Type == "key" && (len(slots) != 1 || !strings.Contains(query, "{key}")) || c.SignIn.Type == "none" && len(slots) > 0 {
			bad(`feed: {key} once, after the ?, with sign_in.type "key", and no slot without it`)
		}
	} else if c.Feed != "" {
		bad(`feed: only for a card that uses "rss"`)
	}
	if c.Uses == "avistaz" {
		if c.SignIn.Type != "password" || c.SignIn.Login != nil || c.SignIn.Name != "" {
			bad(`sign_in: "password" with no login and no name; HolyArrs knows how an avistaz site signs in, and where says where to find the PID`)
		}
	} else if c.SignIn.Type != "key" && (c.SignIn.Type != "none" || c.Uses == "unit3d") {
		bad("sign_in.type: a %s site takes a key", c.Uses)
	}
	if c.Search.Path != "" || c.Search.Method != "" || len(c.Search.Body) > 0 || len(c.Search.Headers) > 0 ||
		c.Latest != nil || c.SearchText != "" || len(c.Categories) > 0 || !reflect.DeepEqual(c.Reader, readers.Spec{}) {
		bad("a card with uses has no search, latest, search_text, categories or reader")
	}
}

// Query is what HolyArrs is looking for.
type Query struct {
	Text            string
	IMDb            string // tt0111161
	TMDB, TVDB      string
	Season, Episode int
	Kind            string // movie, tv, music, book
	// Kinds asks for several at once, as a newest list does.
	Kinds       []string
	Key, Cookie string // from the secret store
	User        string // the person's user id on the site
	Page, Limit int
}

// Built is a request ready to send.
type Built struct {
	Method, URL string
	Body        []byte
	Headers     map[string]string
}

// Build fills a request for one address.
func (c *Card) Build(r *Request, address string, q Query) (Built, error) {
	vals := c.values(q)
	fill := func(s string, esc func(string) string) string {
		return slotRe.ReplaceAllStringFunc(s, func(m string) string {
			// Each value is escaped on its own and joined with a plain comma,
			// as sites write a list of category ids in a path: 8,9 not 8%2C9.
			parts := vals[m[1:len(m)-1]]
			out := make([]string, len(parts))
			for i, v := range parts {
				out[i] = esc(v)
			}
			return strings.Join(out, c.join(m))
		})
	}
	path, query, hasQ := strings.Cut(r.Path, "?")
	path = fill(path, url.PathEscape)
	if hasQ {
		path += "?" + fill(query, url.QueryEscape)
	}
	out := Built{Method: r.Method, URL: address + dropEmpty(path), Headers: map[string]string{}}
	if out.Method == "" {
		out.Method = "GET"
	}
	for k, v := range r.Headers {
		out.Headers[k] = slotRe.ReplaceAllStringFunc(v, func(m string) string { return strings.Join(vals[m[1:len(m)-1]], ",") })
	}
	if len(r.Body) > 0 {
		var body any
		if err := json.Unmarshal(r.Body, &body); err != nil {
			return out, err
		}
		b, err := json.Marshal(fillJSON(body, vals))
		if err != nil {
			return out, err
		}
		out.Body = b
		out.Headers["Content-Type"] = "application/json"
	}
	return out, nil
}

// join is what goes between the values of one slot.
func (c *Card) join(slot string) string {
	if slot == "{categories}" && c.CategoryJoin != "" {
		return c.CategoryJoin
	}
	return ","
}

func (c *Card) values(q Query) map[string][]string {
	v := map[string][]string{"user": {q.User}, "text": {q.Text}, "key": {q.Key}, "cookie": {q.Cookie}, "tmdb": {q.TMDB}, "tvdb": {q.TVDB}}
	if n := readers.IMDb(q.IMDb); n != "" {
		v["imdb_number"] = []string{fmt.Sprintf("%07s", n)}
		v["imdb"] = []string{fmt.Sprintf("tt%07s", n)}
	}
	if q.Season > 0 {
		v["season"] = []string{strconv.Itoa(q.Season)}
	}
	if q.Episode > 0 {
		v["episode"] = []string{strconv.Itoa(q.Episode)}
	}
	if q.Page > 0 {
		v["page"] = []string{strconv.Itoa(q.Page)}
	}
	if q.Limit > 0 {
		v["limit"] = []string{strconv.Itoa(q.Limit)}
	}
	var cats []string
	for _, k := range append([]string{q.Kind}, q.Kinds...) {
		for _, id := range c.Categories[k] {
			if !has(cats, id) {
				cats = append(cats, id)
			}
		}
	}
	if len(cats) > 0 {
		v["categories"] = cats
		v["category"] = cats[:1]
	}
	return v
}

// fillJSON puts values into a body. A string that is only a slot takes the
// value's own type: numbers stay numbers, {categories} becomes a list, and
// an empty slot removes its key.
func fillJSON(v any, vals map[string][]string) any {
	switch x := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, e := range x {
			if f := fillJSON(e, vals); f != nil {
				out[k] = f
			}
		}
		return out
	case []any:
		out := make([]any, 0, len(x))
		for _, e := range x {
			if f := fillJSON(e, vals); f != nil {
				out = append(out, f)
			}
		}
		return out
	case string:
		if m := slotRe.FindStringSubmatch(x); m != nil && m[0] == x {
			got := vals[m[1]]
			if len(got) == 0 || (len(got) == 1 && got[0] == "") {
				return nil
			}
			typed := make([]any, len(got))
			for i, s := range got {
				typed[i] = s
				if n, err := strconv.ParseInt(s, 10, 64); err == nil && numeric[m[1]] {
					typed[i] = n
				}
			}
			if m[1] == "categories" {
				return typed
			}
			return typed[0]
		}
		return slotRe.ReplaceAllStringFunc(x, func(m string) string { return strings.Join(vals[m[1:len(m)-1]], ",") })
	}
	return v
}

// numeric slots are sent as numbers in a JSON body when they look like
// one (category ids included); all others, such as {key}, stay text.
var numeric = map[string]bool{"season": true, "episode": true, "page": true, "limit": true, "imdb_number": true, "tmdb": true, "tvdb": true, "category": true, "categories": true}

// dropEmpty removes query pairs whose value came out empty, so an unused
// slot such as {imdb} does not send "imdb=".
func dropEmpty(p string) string {
	path, query, ok := strings.Cut(p, "?")
	if !ok {
		return p
	}
	var keep []string
	for _, kv := range strings.Split(query, "&") {
		if k, v, ok := strings.Cut(kv, "="); ok && v == "" && k != "" {
			continue
		}
		keep = append(keep, kv)
	}
	if len(keep) == 0 {
		return path
	}
	return path + "?" + strings.Join(keep, "&")
}

func has(list []string, s string) bool { return slices.Contains(list, s) }
