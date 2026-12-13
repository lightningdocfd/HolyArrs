package irc

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// ErrTemplate is returned for a URL template that cannot be used.
var ErrTemplate = errors.New("irc: bad url template")

type templatePart struct {
	lit  string
	name string // empty for literal text
	raw  bool
}

// template is a URL pattern with {name} and {name|raw} holes.
type template []templatePart

func parseTemplate(s string) (template, error) {
	if strings.TrimSpace(s) == "" {
		return nil, fmt.Errorf("%w: empty", ErrTemplate)
	}
	var t template
	for s != "" {
		open := strings.IndexByte(s, '{')
		if open < 0 {
			t = append(t, templatePart{lit: s})
			break
		}
		if open > 0 {
			t = append(t, templatePart{lit: s[:open]})
		}
		closeAt := strings.IndexByte(s[open:], '}')
		if closeAt < 0 {
			return nil, fmt.Errorf("%w: unclosed brace", ErrTemplate)
		}
		hole := s[open+1 : open+closeAt]
		name, mode, hasMode := strings.Cut(hole, "|")
		if !validVarName(name) || (hasMode && mode != "raw") {
			return nil, fmt.Errorf("%w: bad variable %q", ErrTemplate, hole)
		}
		t = append(t, templatePart{name: name, raw: hasMode})
		s = s[open+closeAt+1:]
	}
	return t, nil
}

func validVarName(n string) bool {
	if n == "" {
		return false
	}
	for i := 0; i < len(n); i++ {
		c := n[i]
		if !(c == '_' || isDigit(c) || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')) {
			return false
		}
	}
	return true
}

func (t template) names() []string {
	var out []string
	for _, p := range t {
		if p.name != "" {
			out = append(out, p.name)
		}
	}
	return out
}

// expand fills the holes. Values are escaped so that one variable can never
// add a path segment, query parameter or host to the URL. A missing variable
// becomes empty text.
func (t template) expand(vars map[string]string) (string, error) {
	var b strings.Builder
	for _, p := range t {
		switch {
		case p.name == "":
			b.WriteString(p.lit)
		case p.raw:
			b.WriteString(vars[p.name])
		default:
			b.WriteString(escapeValue(vars[p.name]))
		}
	}
	out := b.String()
	for i := 0; i < len(out); i++ {
		if out[i] <= ' ' || out[i] == 0x7f {
			return "", fmt.Errorf("%w: control or space in result", ErrTemplate)
		}
	}
	u, err := url.Parse(out)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrTemplate, err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return "", fmt.Errorf("%w: result is not an http or https address", ErrTemplate)
	}
	return out, nil
}

// escapeValue escapes everything outside the unreserved set and writes a
// space as %20, which is safe in both a path and a query.
func escapeValue(v string) string {
	return strings.ReplaceAll(url.QueryEscape(v), "+", "%20")
}
