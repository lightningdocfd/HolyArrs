// Package readers turns a site's answer into a list of releases.
//
// A site card names one reader (json, rss or html) and says where each
// field sits in the answer. Compile does the slow work once (splitting
// paths, parsing selectors, building patterns), so Read only walks the answer.
package readers

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	htmlesc "html"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

// Item is one release found on a site.
type Item struct {
	Title     string    `json:"title"`
	Link      string    `json:"link,omitempty"`
	InfoHash  string    `json:"info_hash,omitempty"`
	InfoURL   string    `json:"info_url,omitempty"`
	Category  string    `json:"category,omitempty"`
	Size      int64     `json:"size,omitempty"`
	Seeders   *int      `json:"seeders,omitempty"`
	Leechers  *int      `json:"leechers,omitempty"`
	Grabs     *int      `json:"grabs,omitempty"`
	Published time.Time `json:"published,omitzero"`
	IMDb      string    `json:"imdb,omitempty"`
	ID        string    `json:"id,omitempty"`
	Language  string    `json:"language,omitempty"`
	// Free says the download does not count against the person's ratio.
	Free bool `json:"free,omitempty"`
}

// The ways an answer can be wrong. HolyArrs shows each in plain words.
var (
	ErrNotList   = errors.New("the site answered with something that is not its result list")
	ErrSignedOut = errors.New("the site asks to sign in again")
	ErrBlocked   = errors.New("the site showed a bot check or a block page")
	ErrTooBig    = errors.New("the site's answer is larger than 8 MB")
)

// htmlEntity is a whole escape such as &amp; or &quot;. Go also reads some
// with no ";", which would turn "Salt&section" into "Salt§ion".
var htmlEntity = regexp.MustCompile(`&#?[0-9A-Za-z]+;`)

// Spec is the "reader" part of a card.
type Spec struct {
	Type        string           `json:"type"`
	Items       string           `json:"items"`
	Fields      map[string]Field `json:"fields"`
	SignedOutIf []string         `json:"signed_out_if,omitempty"`
	BlockedIf   []string         `json:"blocked_if,omitempty"`
	// DateOrder says how the site writes slashed dates: "dmy" (the
	// default) or "mdy".
	DateOrder string `json:"date_order,omitempty"`
	// Trackers go into a magnet built from the hash.
	Trackers []string `json:"trackers,omitempty"`
	// MagnetName takes the title from the magnet's name when it has one.
	MagnetName bool `json:"magnet_name,omitempty"`
	// SkipCategories drops results of these site categories.
	SkipCategories []string `json:"skip_categories,omitempty"`
	// UTCOffset is how many hours the site's written times are ahead of UTC,
	// for times that name no zone.
	UTCOffset int `json:"utc_offset,omitempty"`
	// ErrorFrom is where a json answer says why the site refused, such as "error".
	ErrorFrom string `json:"error_from,omitempty"`
	// Charset "windows-1251" reads a page that is not UTF-8 as that.
	Charset string `json:"charset,omitempty"`
	// PageLink says link is the release's page on the site: the magnet link is
	// looked up there when it is grabbed.
	PageLink bool `json:"page_link,omitempty"`
	// NeedSize leaves out a row with no size.
	NeedSize bool `json:"need_size,omitempty"`
}

// Field says where one value sits. In a card it is either a short string
// (a path, or a template when it holds "{") or an object.
type Field struct {
	From string `json:"from,omitempty"`
	Attr string `json:"attr,omitempty"`
	// Else is a second path, read when From gives nothing.
	Else     string            `json:"else,omitempty"`
	Template string            `json:"template,omitempty"`
	Re       string            `json:"re,omitempty"`
	Map      map[string]string `json:"map,omitempty"`
	// Prefix goes before a value that was found (after re and map).
	Prefix string `json:"prefix,omitempty"`
}

func (f *Field) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		if strings.Contains(s, "{") {
			f.Template = s
		} else {
			f.From = s
		}
		return nil
	}
	type plain Field
	var p plain
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(&p); err != nil {
		return err
	}
	*f = Field(p)
	return nil
}

// FieldNames are the fields a card may fill. Title, and a link or a hash, are required.
var FieldNames = []string{"title", "link", "hash", "info", "size", "seeders", "leechers", "grabs", "date", "category", "imdb", "id", "language", "free"}

// Types are the readers there are.
var Types = []string{"json", "rss", "html"}

// row is one entry of the answer, whatever its format.
type row interface {
	get(path string, attr string) (string, bool)
}

type field struct {
	path, attr string
	other      string
	tmpl       []part
	re         *regexp.Regexp
	mapping    map[string]string
	prefix     string
}

type part struct {
	lit, path string
	mapping   map[string]string
}

// Reader is a compiled card reader.
type Reader struct {
	spec   Spec
	base   *url.URL
	fields map[string]*field
	html   *htmlPlan
	json   []string
}

// Compile checks a reader spec and prepares it. base is the site's first
// address, used to make relative links whole.
func Compile(s Spec, base string) (*Reader, error) {
	r := &Reader{spec: s, fields: map[string]*field{}}
	u, err := url.Parse(base)
	if err != nil || u.Scheme == "" {
		return nil, fmt.Errorf("address %q is not a full web address", base)
	}
	r.base = u
	if _, ok := s.Fields["title"]; !ok {
		return nil, errors.New(`reader: "title" is required`)
	}
	_, link := s.Fields["link"]
	_, hash := s.Fields["hash"]
	if !link && !hash {
		return nil, errors.New(`reader: "link" or "hash" is required`)
	}
	for name, f := range s.Fields {
		if !contains(FieldNames, name) {
			return nil, fmt.Errorf("reader: unknown field %q (known: %s)", name, strings.Join(FieldNames, ", "))
		}
		cf, err := compileField(f)
		if err != nil {
			return nil, fmt.Errorf("reader: field %q: %w", name, err)
		}
		r.fields[name] = cf
	}
	if s.DateOrder != "" && s.DateOrder != "dmy" && s.DateOrder != "mdy" {
		return nil, errors.New(`reader: "date_order" is "dmy" or "mdy"`)
	}
	if s.UTCOffset < -12 || s.UTCOffset > 14 {
		return nil, errors.New(`reader: "utc_offset" is -12 to 14 hours`)
	}
	if s.Charset != "" && (s.Charset != "windows-1251" || s.Type != "html") {
		return nil, errors.New(`reader: "charset" is "windows-1251", for html`)
	}
	if s.ErrorFrom != "" && s.Type != "json" {
		return nil, errors.New(`reader: "error_from" is for json`)
	}
	switch s.Type {
	case "json":
		if s.Items == "" {
			return nil, errors.New(`reader: json needs "items", the path to the list`)
		}
		r.json = strings.Split(s.Items, ".")
	case "rss":
	case "html":
		if s.Items == "" {
			return nil, errors.New(`reader: html needs "items", the selector of one result row`)
		}
		p, err := planHTML(s.Items, r.fields)
		if err != nil {
			return nil, err
		}
		r.html = p
	default:
		return nil, fmt.Errorf("reader: unknown type %q (known: %s)", s.Type, strings.Join(Types, ", "))
	}
	return r, nil
}

func compileField(f Field) (*field, error) {
	cf := &field{path: f.From, attr: f.Attr, other: f.Else, mapping: f.Map, prefix: f.Prefix}
	if f.Template != "" {
		if f.From != "" {
			return nil, errors.New(`use "from" or "template", not both`)
		}
		t, err := parseTemplate(f.Template)
		if err != nil {
			return nil, err
		}
		cf.tmpl = t
	} else if f.From == "" {
		return nil, errors.New(`needs "from" or "template"`)
	}
	if f.Re != "" {
		re, err := regexp.Compile(f.Re)
		if err != nil {
			return nil, fmt.Errorf("pattern: %w", err)
		}
		if re.NumSubexp() != 1 {
			return nil, errors.New("pattern needs exactly one ( ) group: the part to keep")
		}
		cf.re = re
	}
	return cf, nil
}

// parseTemplate reads "{path} text {path|a=A,b=B}".
func parseTemplate(s string) ([]part, error) {
	var out []part
	for s != "" {
		i := strings.IndexByte(s, '{')
		if i < 0 {
			out = append(out, part{lit: s})
			break
		}
		if i > 0 {
			out = append(out, part{lit: s[:i]})
		}
		j := strings.IndexByte(s[i:], '}')
		if j < 0 {
			return nil, errors.New("template: a { has no }")
		}
		in := s[i+1 : i+j]
		p := part{path: in}
		if k := strings.IndexByte(in, '|'); k >= 0 {
			p.path, p.mapping = in[:k], map[string]string{}
			for _, kv := range strings.Split(in[k+1:], ",") {
				a, b, ok := strings.Cut(kv, "=")
				if !ok {
					return nil, fmt.Errorf("template: %q needs from=to", kv)
				}
				p.mapping[strings.TrimSpace(a)] = strings.TrimSpace(b)
			}
		}
		if p.path == "" {
			return nil, errors.New("template: empty {}")
		}
		out = append(out, p)
		s = s[i+j+1:]
	}
	return out, nil
}

func (f *field) value(rw row) string {
	var v string
	if f.tmpl != nil {
		var b strings.Builder
		for _, p := range f.tmpl {
			if p.path == "" {
				b.WriteString(p.lit)
				continue
			}
			x, _ := rw.get(p.path, "")
			if p.mapping != nil {
				x = p.mapping[strings.ToLower(x)]
			}
			b.WriteString(x)
		}
		v = strings.Join(strings.Fields(b.String()), " ")
	} else {
		v, _ = rw.get(f.path, f.attr)
		if strings.TrimSpace(v) == "" && f.other != "" {
			v, _ = rw.get(f.other, f.attr)
		}
	}
	if f.re != nil {
		m := f.re.FindStringSubmatch(v)
		if m == nil {
			return ""
		}
		v = m[1]
	}
	if f.mapping != nil {
		if m, ok := f.mapping[strings.ToLower(v)]; ok {
			v = m
		}
	}
	if v = strings.TrimSpace(v); v != "" {
		v = f.prefix + v
	}
	return v
}

// Read turns an answer into items.
// MaxAnswer is the largest answer Read accepts.
const MaxAnswer = 8 << 20

func (r *Reader) Read(raw []byte) ([]Item, error) {
	if len(raw) > MaxAnswer {
		return nil, ErrTooBig
	}
	if err := r.refusal(raw); err != nil {
		return nil, err
	}
	var rows []row
	var err error
	switch r.spec.Type {
	case "json":
		rows, err = jsonRows(raw, r.json)
	case "rss":
		rows, err = xmlRows(raw)
	case "html":
		if r.spec.Charset == "windows-1251" && !utf8.Valid(raw) {
			if decoded, err := charmap.Windows1251.NewDecoder().Bytes(raw); err == nil {
				raw = decoded
			}
		}
		rows, err = r.html.rows(raw)
	}
	if err != nil {
		return nil, err
	}
	if r.spec.Type == "html" && r.unnamed(rows) {
		return nil, ErrNotList
	}
	out := make([]Item, 0, len(rows))
	for _, rw := range rows {
		if it, ok := r.item(rw); ok {
			out = append(out, it)
		}
	}
	return out, nil
}

// unnamed says whether rows hold links but not one name: the page changed
// shape, which is not the same as finding nothing.
func (r *Reader) unnamed(rows []row) bool {
	links := false
	for _, rw := range rows {
		link := r.get("link", rw)
		if link == "" && r.get("hash", rw) == "" {
			continue // a heading, or "nothing found"
		}
		if r.get("title", rw) != "" || r.spec.MagnetName && strings.HasPrefix(link, "magnet:") {
			return false
		}
		links = true
	}
	return links
}

// refusal says why an answer is not results: a block or sign-in page, or the
// site's own reason. A json answer the card can read a reason from is judged
// by that reason alone, so a title that holds the same words is not.
func (r *Reader) refusal(raw []byte) error {
	if r.spec.ErrorFrom != "" {
		if top, err := decodeJSON(raw); err == nil {
			reason := reasonAt(top, r.spec.ErrorFrom)
			if reason == "" {
				return nil
			}
			if err := r.screen([]byte(reason)); err != nil {
				return err
			}
			return &SiteError{Reason: reason}
		}
	}
	return r.screen(raw)
}

func (r *Reader) screen(raw []byte) error {
	head := raw
	if len(head) > 64<<10 {
		head = head[:64<<10]
	}
	low := bytes.ToLower(head)
	for _, s := range r.spec.BlockedIf {
		if bytes.Contains(low, []byte(strings.ToLower(s))) {
			return ErrBlocked
		}
	}
	for _, s := range r.spec.SignedOutIf {
		if bytes.Contains(low, []byte(strings.ToLower(s))) {
			return ErrSignedOut
		}
	}
	return nil
}

func (r *Reader) get(name string, rw row) string {
	if f := r.fields[name]; f != nil {
		return f.value(rw)
	}
	return ""
}

func (r *Reader) item(rw row) (Item, bool) {
	title := r.get("title", rw)
	if r.spec.Type == "json" {
		// Some sites escape names as HTML inside their JSON.
		title = htmlEntity.ReplaceAllStringFunc(title, htmlesc.UnescapeString)
	}
	it := Item{Title: strings.Join(strings.Fields(title), " ")}
	it.Link = r.abs(r.get("link", rw))
	if r.spec.MagnetName && strings.HasPrefix(it.Link, "magnet:") {
		if u, err := url.Parse(it.Link); err == nil {
			if dn := strings.Join(strings.Fields(u.Query().Get("dn")), " "); dn != "" {
				it.Title = dn
			}
		}
	}
	it.Category = r.get("category", rw)
	if it.Title == "" || contains(r.spec.SkipCategories, it.Category) {
		return it, false
	}
	it.InfoHash = InfoHash(r.get("hash", rw))
	if it.InfoHash == "" && strings.HasPrefix(it.Link, "magnet:") {
		it.InfoHash = magnetHash(it.Link)
	}
	if strings.Contains(it.Link, "btih:"+strings.Repeat("0", 40)) {
		it.Link = "" // all zeros is "no hash"
	}
	// With trackers the card asks for a magnet; the link is the fallback.
	if (it.Link == "" || len(r.spec.Trackers) > 0 && !strings.HasPrefix(it.Link, "magnet:")) && it.InfoHash != "" {
		it.Link = "magnet:?xt=urn:btih:" + it.InfoHash + "&dn=" + url.QueryEscape(it.Title)
		for _, t := range r.spec.Trackers {
			it.Link += "&tr=" + url.QueryEscape(t)
		}
	}
	if it.Link == "" {
		return it, false
	}
	it.InfoURL = r.abs(r.get("info", rw))
	it.Size = Size(r.get("size", rw))
	if f := r.fields["size"]; it.Size == 0 && f != nil && f.other != "" {
		// "0" where the site doesn't fill the first place in.
		o := *f
		o.path, o.other = f.other, ""
		it.Size = Size(o.value(rw))
	}
	if r.spec.NeedSize && it.Size <= 0 {
		return it, false
	}
	it.Seeders = Count(r.get("seeders", rw))
	it.Leechers = Count(r.get("leechers", rw))
	it.Grabs = Count(r.get("grabs", rw))
	it.Published = siteDate(r.get("date", rw), r.spec.DateOrder, r.spec.UTCOffset)
	it.Free = yes(r.get("free", rw))
	it.IMDb = IMDb(r.get("imdb", rw))
	it.ID = r.get("id", rw)
	it.Language = r.get("language", rw)
	return it, true
}

func (r *Reader) abs(s string) string {
	if s == "" || strings.HasPrefix(s, "magnet:") {
		return s
	}
	u, err := url.Parse(s)
	if err != nil {
		return ""
	}
	u = r.base.ResolveReference(u)
	if u.Scheme != "https" && u.Scheme != "http" {
		return ""
	}
	return u.String()
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func sortedKeys(m map[string]any) []string {
	k := make([]string, 0, len(m))
	for x := range m {
		k = append(k, x)
	}
	sort.Strings(k)
	return k
}
