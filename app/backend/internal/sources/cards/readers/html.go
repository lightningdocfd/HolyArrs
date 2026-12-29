package readers

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

// The html reader takes a small part of CSS selectors, enough for result
// tables: tag, #id, .class, [attr], [attr=v], [attr*=v], [attr^=v],
// [attr$=v], :nth-child(n), :nth-last-child(n), :first-child, :last-child, a space between
// parts (anywhere inside) and > (directly inside). A field's "from" is
// a selector inside the row; "&" or "" is the row itself. "attr" picks
// an attribute instead of the text.

type compound struct {
	tag     string
	id      string
	classes []string
	attrs   []attrTest
	nth     int // 0 = any; below 0 counts from the end, -1 = last child
}

type attrTest struct{ name, op, val string }

type selector struct {
	parts []compound
	child []bool // child[i]: parts[i] is directly inside parts[i-1]
}

type htmlPlan struct {
	items *selector
	sel   map[string]*selector // field selectors by their text
}

func planHTML(items string, fields map[string]*field) (*htmlPlan, error) {
	s, err := parseSelector(items)
	if err != nil {
		return nil, fmt.Errorf("reader: items %q: %w", items, err)
	}
	p := &htmlPlan{items: s, sel: map[string]*selector{}}
	add := func(q string) error {
		if q == "" || q == "&" {
			return nil
		}
		if _, ok := p.sel[q]; ok {
			return nil
		}
		s, err := parseSelector(q)
		if err != nil {
			return fmt.Errorf("reader: %q: %w", q, err)
		}
		p.sel[q] = s
		return nil
	}
	for _, f := range fields {
		sel, _, _ := strings.Cut(f.path, "@")
		if err := add(sel); err != nil {
			return nil, err
		}
		other, _, _ := strings.Cut(f.other, "@")
		if err := add(other); err != nil {
			return nil, err
		}
		for _, t := range f.tmpl {
			sel, _, _ := strings.Cut(t.path, "@")
			if err := add(sel); err != nil {
				return nil, err
			}
		}
	}
	return p, nil
}

func parseSelector(s string) (*selector, error) {
	s = strings.TrimSpace(strings.ReplaceAll(s, ">", " > "))
	if s == "" {
		return nil, errors.New("empty selector")
	}
	out := &selector{}
	next := false
	for _, tok := range strings.Fields(s) {
		if tok == ">" {
			if len(out.parts) == 0 || next {
				return nil, errors.New("> needs a part on each side")
			}
			next = true
			continue
		}
		c, err := parseCompound(tok)
		if err != nil {
			return nil, err
		}
		out.parts = append(out.parts, c)
		out.child = append(out.child, next)
		next = false
	}
	if next {
		return nil, errors.New("> needs a part on each side")
	}
	if len(out.parts) > 8 {
		return nil, errors.New("selector: 8 parts at most")
	}
	return out, nil
}

func parseCompound(s string) (compound, error) {
	var c compound
	i := 0
	for i < len(s) && s[i] != '#' && s[i] != '.' && s[i] != '[' && s[i] != ':' {
		i++
	}
	c.tag = strings.ToLower(s[:i])
	if c.tag == "*" {
		c.tag = ""
	}
	for i < len(s) {
		switch s[i] {
		case '#', '.':
			j := i + 1
			for j < len(s) && s[j] != '#' && s[j] != '.' && s[j] != '[' && s[j] != ':' {
				j++
			}
			if j == i+1 {
				return c, fmt.Errorf("%q: empty name after %c", s, s[i])
			}
			if s[i] == '#' {
				c.id = s[i+1 : j]
			} else {
				c.classes = append(c.classes, s[i+1:j])
			}
			i = j
		case '[':
			j := strings.IndexByte(s[i:], ']')
			if j < 0 {
				return c, fmt.Errorf("%q: [ has no ]", s)
			}
			in := s[i+1 : i+j]
			t := attrTest{name: in}
			for _, op := range []string{"*=", "^=", "$=", "="} {
				if k := strings.Index(in, op); k > 0 {
					t = attrTest{name: in[:k], op: op, val: strings.Trim(in[k+len(op):], `"'`)}
					break
				}
			}
			if strings.ContainsAny(t.name, "~|!*^$= ") {
				return c, fmt.Errorf("%q: unknown test in [%s] (known: =, *=, ^=, $=)", s, in)
			}
			c.attrs = append(c.attrs, t)
			i += j + 1
		case ':':
			rest := s[i+1:]
			switch {
			case strings.HasPrefix(rest, "first-child"):
				c.nth, i = 1, i+1+len("first-child")
			case strings.HasPrefix(rest, "last-child"):
				c.nth, i = -1, i+1+len("last-child")
			case strings.HasPrefix(rest, "nth-child("), strings.HasPrefix(rest, "nth-last-child("):
				name, in, _ := strings.Cut(rest, "(")
				in, _, closed := strings.Cut(in, ")")
				if !closed {
					return c, fmt.Errorf("%q: %s( has no )", s, name)
				}
				n, err := strconv.Atoi(in)
				if err != nil || n < 1 {
					return c, fmt.Errorf("%q: %s needs a number from 1", s, name)
				}
				c.nth, i = n, i+1+len(name)+1+len(in)+1
				if name == "nth-last-child" {
					c.nth = -n
				}
			default:
				return c, fmt.Errorf("%q: unknown :%s (known: first-child, last-child, nth-child(n), nth-last-child(n))", s, rest)
			}
		default:
			return c, fmt.Errorf("%q: cannot read", s)
		}
	}
	return c, nil
}

func (c *compound) match(n *html.Node) bool {
	if n.Type != html.ElementNode {
		return false
	}
	if c.tag != "" && n.Data != c.tag {
		return false
	}
	if c.id != "" && attr(n, "id") != c.id {
		return false
	}
	if len(c.classes) > 0 {
		have := strings.Fields(attr(n, "class"))
		for _, want := range c.classes {
			if !contains(have, want) {
				return false
			}
		}
	}
	for _, t := range c.attrs {
		v, ok := attrOK(n, t.name)
		if !ok {
			return false
		}
		switch t.op {
		case "=":
			ok = v == t.val
		case "*=":
			ok = strings.Contains(v, t.val)
		case "^=":
			ok = strings.HasPrefix(v, t.val)
		case "$=":
			ok = strings.HasSuffix(v, t.val)
		}
		if !ok {
			return false
		}
	}
	if c.nth != 0 {
		pos, next := 1, func(s *html.Node) *html.Node { return s.PrevSibling }
		if c.nth < 0 {
			next = func(s *html.Node) *html.Node { return s.NextSibling }
		}
		for s := next(n); s != nil; s = next(s) {
			if s.Type == html.ElementNode {
				pos++
			}
		}
		if pos != max(c.nth, -c.nth) {
			return false
		}
	}
	return true
}

// matches reports whether n fits the whole selector, looking up no further than scope.
// A memo of (node, part) answers keeps matching linear in the page's depth.
func (s *selector) matches(n, scope *html.Node) bool {
	return s.matchAt(n, len(s.parts)-1, scope, map[memoKey]bool{})
}

type memoKey struct {
	n *html.Node
	i int
}

func (s *selector) matchAt(n *html.Node, i int, scope *html.Node, memo map[memoKey]bool) bool {
	k := memoKey{n, i}
	if v, ok := memo[k]; ok {
		return v
	}
	v := s.matchOnce(n, i, scope, memo)
	memo[k] = v
	return v
}

func (s *selector) matchOnce(n *html.Node, i int, scope *html.Node, memo map[memoKey]bool) bool {
	if !s.parts[i].match(n) {
		return false
	}
	if i == 0 {
		return true
	}
	if n == scope {
		return false
	}
	if s.child[i] {
		return n.Parent != nil && s.matchAt(n.Parent, i-1, scope, memo)
	}
	for p := n.Parent; p != nil; p = p.Parent {
		if s.matchAt(p, i-1, scope, memo) {
			return true
		}
		if p == scope {
			break
		}
	}
	return false
}

// all returns the matches under root, in page order.
func (s *selector) all(root *html.Node, scope *html.Node) []*html.Node {
	var out []*html.Node
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if s.matches(c, scope) {
				out = append(out, c)
			}
			visit(c)
		}
	}
	visit(root)
	return out
}

func (s *selector) first(root *html.Node) *html.Node {
	var found *html.Node
	var visit func(*html.Node) bool
	visit = func(n *html.Node) bool {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if s.matches(c, root) {
				found = c
				return true
			}
			if visit(c) {
				return true
			}
		}
		return false
	}
	visit(root)
	return found
}

// maxDepth bounds how deeply a page may nest; deeper pages are refused.
const maxDepth = 256

// safeToParse is a cheap first pass with the tokenizer: it refuses pages
// with far too many tags or far too deep nesting before the full parse,
// whose repair rules can be slow on hostile markup. Its limits are looser
// than maxDepth, since tags such as <p> and <li> often go unclosed.
func safeToParse(raw []byte) bool {
	const maxTokens, maxOpen = 400000, 4 * maxDepth
	z := html.NewTokenizer(bytes.NewReader(raw))
	var stack []string        // open tags, by name
	count := map[string]int{} // how many of each name are open
	for n := 0; ; n++ {
		if n > maxTokens {
			return false
		}
		switch z.Next() {
		case html.ErrorToken:
			return true
		case html.StartTagToken, html.SelfClosingTagToken: // "/>" does not close <div/>
			b, _ := z.TagName()
			if name := string(b); !voidTags[name] {
				stack = append(stack, name)
				count[name]++
				if len(stack) > maxOpen {
					return false
				}
			}
		case html.EndTagToken:
			b, _ := z.TagName()
			name := string(b)
			if count[name] == 0 {
				continue // closes nothing that is open
			}
			for { // pop up to and including the matching tag
				top := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				count[top]--
				if top == name {
					break
				}
			}
		}
	}
}

var voidTags = map[string]bool{"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true, "img": true, "input": true, "link": true, "meta": true, "source": true, "track": true, "wbr": true}

func tooDeep(root *html.Node) bool {
	type at struct {
		n *html.Node
		d int
	}
	stack := []at{{root, 0}}
	for len(stack) > 0 {
		x := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if x.d > maxDepth {
			return true
		}
		for c := x.n.FirstChild; c != nil; c = c.NextSibling {
			stack = append(stack, at{c, x.d + 1})
		}
	}
	return false
}

type htmlRow struct {
	n    *html.Node
	plan *htmlPlan
}

func (p *htmlPlan) rows(raw []byte) ([]row, error) {
	low := bytes.ToLower(raw)
	if !bytes.Contains(low, []byte("<html")) && !bytes.Contains(low, []byte("<table")) && !bytes.Contains(low, []byte("<tr")) {
		return nil, ErrNotList // not a page: an error in json, or nothing
	}
	if bytes.HasPrefix(bytes.TrimSpace(low), []byte("<tr")) {
		// Rows sent on their own: with no table around them they are dropped.
		raw = slices.Concat([]byte("<table>"), raw, []byte("</table>"))
	}
	if !safeToParse(raw) {
		return nil, ErrNotList
	}
	doc, err := html.Parse(bytes.NewReader(raw))
	if err != nil || tooDeep(doc) {
		return nil, ErrNotList
	}
	var out []row
	for _, n := range p.items.all(doc, nil) {
		out = append(out, htmlRow{n: n, plan: p})
	}
	return out, nil
}

// get reads "selector" or, inside a template, "selector@attr".
func (r htmlRow) get(path, at string) (string, bool) {
	if at == "" {
		if sel, a, ok := strings.Cut(path, "@"); ok {
			path, at = sel, a
		}
	}
	n := r.n
	if path == "" && at == "" {
		return "", false
	}
	if path != "" && path != "&" {
		s := r.plan.sel[path]
		if s == nil {
			return "", false
		}
		if n = s.first(r.n); n == nil {
			return "", false
		}
	}
	if at != "" {
		return attrOK(n, at)
	}
	return strings.Join(strings.Fields(textOf(n)), " "), true
}

// inline tags only style part of a word, so their text joins what is around it.
var inline = map[string]bool{"b": true, "i": true, "em": true, "strong": true, "u": true, "mark": true, "font": true, "wbr": true}

func textOf(n *html.Node) string {
	var b strings.Builder
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
			return
		}
		apart := !inline[n.Data]
		if apart {
			b.WriteByte(' ')
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			visit(c)
		}
		if apart {
			b.WriteByte(' ')
		}
	}
	visit(n)
	return b.String()
}

func attr(n *html.Node, k string) string {
	v, _ := attrOK(n, k)
	return v
}

func attrOK(n *html.Node, k string) (string, bool) {
	for _, a := range n.Attr {
		if a.Key == k {
			return a.Val, true
		}
	}
	return "", false
}
