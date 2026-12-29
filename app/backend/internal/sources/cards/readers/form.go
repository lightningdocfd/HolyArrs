package readers

import (
	"bytes"
	"errors"
	"net/url"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/htmlindex"
)

// ErrNoForm is a page without the form that was looked for.
var ErrNoForm = errors.New("the page has no such form")

// Page is one parsed web page, for reading a sign-in form.
type Page struct {
	doc  *html.Node
	at   *url.URL
	text encoding.Encoding
}

// CheckSelector says what is wrong with a selector, nil when it can be used.
func CheckSelector(s string) error {
	_, err := parseSelector(s)
	return err
}

// ParsePage reads a page that came from at. contentType is its header, which
// can name the page's text encoding.
func ParsePage(raw []byte, contentType string, at *url.URL) (*Page, error) {
	if len(raw) > MaxAnswer {
		return nil, ErrTooBig
	}
	if !safeToParse(raw) {
		return nil, ErrNotList
	}
	enc, name, _ := charset.DetermineEncoding(raw, contentType)
	if name == "windows-1252" && !bytes.Contains(bytes.ToLower(raw[:min(len(raw), 1024)]), []byte("charset")) && !strings.Contains(strings.ToLower(contentType), "charset") {
		// Nothing names an encoding and this is only the fallback for a page
		// with no odd letters in its first part; browsers of today send UTF-8.
		enc, _ = htmlindex.Get("utf-8")
	}
	if text, err := enc.NewDecoder().Bytes(raw); err == nil {
		raw = text
	}
	doc, err := html.Parse(bytes.NewReader(raw))
	if err != nil || tooDeep(doc) {
		return nil, ErrNotList
	}
	return &Page{doc: doc, at: at, text: enc}, nil
}

func (p *Page) find(sel string) *html.Node {
	s, err := parseSelector(sel)
	if err != nil {
		return nil
	}
	return s.first(p.doc)
}

// Has says whether something on the page fits sel.
func (p *Page) Has(sel string) bool { return p.find(sel) != nil }

// Text is the words of the first thing that fits sel.
func (p *Page) Text(sel string) string {
	n := p.find(sel)
	if n == nil {
		return ""
	}
	return strings.Join(strings.Fields(textOf(n)), " ")
}

// Source is the address in src of the first thing that fits sel, made whole.
func (p *Page) Source(sel string) string {
	n := p.find(sel)
	if n == nil || strings.TrimSpace(attr(n, "src")) == "" {
		return ""
	}
	u, err := p.at.Parse(strings.TrimSpace(attr(n, "src")))
	if err != nil {
		return ""
	}
	return u.String()
}

// AsksPassword says whether the page has a password box with this name.
func (p *Page) AsksPassword(name string) bool { return p.passwordBox(p.doc, name) }

func (p *Page) passwordBox(root *html.Node, name string) bool {
	return firstTag(root, func(n *html.Node) bool {
		return n.Data == "input" && strings.EqualFold(attr(n, "type"), "password") && attr(n, "name") == name
	}) != nil
}

// firstTag gives the first element under root that fits.
func firstTag(root *html.Node, fits func(*html.Node) bool) *html.Node {
	for c := root.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && fits(c) {
			return c
		}
		if n := firstTag(c, fits); n != nil {
			return n
		}
	}
	return nil
}

// Form is a form filled in as the site sent it.
type Form struct {
	// Action is where the form goes, "" when it doesn't say.
	Action string
	names  []string
	vals   map[string]string
	text   encoding.Encoding
}

// Form reads the form that fits sel, or with no sel the one that holds the
// password box. Hidden values and ticked boxes come along as they are.
func (p *Page) Form(sel, password string) (*Form, error) {
	var n *html.Node
	if sel != "" {
		n = p.find(sel)
	} else {
		n = firstTag(p.doc, func(n *html.Node) bool { return n.Data == "form" && p.passwordBox(n, password) })
	}
	if n == nil {
		return p.EmptyForm(), ErrNoForm
	}
	f := p.EmptyForm()
	if a := strings.TrimSpace(attr(n, "action")); a != "" {
		u, err := p.at.Parse(a)
		if err != nil {
			return f, ErrNoForm
		}
		f.Action = u.String()
	} else {
		f.Action = p.at.String()
	}
	sent := false
	firstTag(n, func(n *html.Node) bool {
		name := attr(n, "name")
		if _, off := attrOK(n, "disabled"); name == "" || off {
			return false
		}
		switch n.Data {
		case "input":
			switch strings.ToLower(attr(n, "type")) {
			case "checkbox", "radio":
				if _, on := attrOK(n, "checked"); on {
					v, ok := attrOK(n, "value")
					if !ok {
						v = "on"
					}
					f.Set(name, v)
				}
			case "submit":
				// A browser sends only the button that was pressed.
				if !sent {
					sent = true
					f.Set(name, attr(n, "value"))
				}
			case "button", "reset", "image", "file":
			default:
				f.Set(name, attr(n, "value"))
			}
		case "button":
			if t := strings.ToLower(attr(n, "type")); !sent && (t == "" || t == "submit") {
				sent = true
				f.Set(name, attr(n, "value"))
			}
		case "select":
			f.Set(name, chosen(n))
		}
		return false
	})
	return f, nil
}

// chosen is the value of a list as a browser would send it.
func chosen(n *html.Node) string {
	option := firstTag(n, func(o *html.Node) bool { _, on := attrOK(o, "selected"); return o.Data == "option" && on })
	if option == nil {
		option = firstTag(n, func(o *html.Node) bool { return o.Data == "option" })
	}
	if option == nil {
		return ""
	}
	if v, ok := attrOK(option, "value"); ok {
		return v
	}
	return strings.TrimSpace(textOf(option))
}

// EmptyForm is a form with no boxes, in the page's own text encoding.
func (p *Page) EmptyForm() *Form { return &Form{vals: map[string]string{}, text: p.text} }

// Set fills a box; one the form doesn't have is added.
func (f *Form) Set(name, value string) {
	if _, ok := f.vals[name]; !ok {
		f.names = append(f.names, name)
	}
	f.vals[name] = value
}

// Encode writes the form as a browser would: in the page's own text encoding,
// so a password with an accent arrives as the site stored it.
func (f *Form) Encode() string {
	esc := func(s string) string {
		if out, err := encoding.HTMLEscapeUnsupported(f.text.NewEncoder()).String(s); err == nil {
			s = out
		}
		return url.QueryEscape(s)
	}
	parts := make([]string, 0, len(f.names))
	for _, n := range f.names {
		parts = append(parts, esc(n)+"="+esc(f.vals[n]))
	}
	return strings.Join(parts, "&")
}
