package irc

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode"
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
// add a path segment, query parameter or host to the URL. An empty variable
// is an error because it would leave a truncated address that still looks
// valid. A raw value may not carry any control, space or invisible format
// character, in any script.
func (t template) expand(vars map[string]string) (string, error) {
	var b strings.Builder
	for _, p := range t {
		if p.name != "" && vars[p.name] == "" {
			return "", fmt.Errorf("%w: variable %q is empty", ErrTemplate, p.name)
		}
		switch {
		case p.name == "":
			b.WriteString(p.lit)
		case p.raw:
			if strings.IndexFunc(vars[p.name], invisibleRune) >= 0 {
				return "", fmt.Errorf("%w: variable %q has a space or control character", ErrTemplate, p.name)
			}
			b.WriteString(vars[p.name])
		default:
			b.WriteString(escapeValue(vars[p.name]))
		}
	}
	out := b.String()
	// The passkey is put in later where %00 stands in the template's own text.
	// An announced raw value must not write one, or add to one.
	written := 0
	for _, p := range t {
		written += strings.Count(p.lit, "%00")
	}
	if strings.Count(out, "%00") != written {
		return "", fmt.Errorf("%w: a value writes %%00", ErrTemplate)
	}
	for i := 0; i < len(out); i++ {
		if out[i] <= ' ' || out[i] == 0x7f {
			return "", fmt.Errorf("%w: control or space in result", ErrTemplate)
		}
	}
	u, err := url.Parse(out)
	if err != nil {
		// The parse error quotes the whole address, which may hold a key.
		return "", fmt.Errorf("%w: result is not an address that can be read", ErrTemplate)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return "", fmt.Errorf("%w: result is not an http or https address", ErrTemplate)
	}
	return out, nil
}

func invisibleRune(r rune) bool {
	return unicode.IsSpace(r) || unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == '\u2028' || r == '\u2029'
}

// escapeValue escapes everything outside the unreserved set and writes a
// space as %20, which is safe in both a path and a query.
// A value made only of dots is escaped too, because a "." or ".." path
// segment would let a variable climb out of the directory the template names.
func escapeValue(v string) string {
	switch v {
	case ".":
		return "%2E"
	case "..":
		return "%2E%2E"
	}
	return strings.ReplaceAll(url.QueryEscape(v), "+", "%20")
}
