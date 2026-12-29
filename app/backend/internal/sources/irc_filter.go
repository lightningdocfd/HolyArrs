package sources

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/irc"
)

// Freeleech settings of a rule: any reads every announce, only reads the ones
// the announcer marks free.
const (
	IRCFreeleechAny  = "any"
	IRCFreeleechOnly = "only"
)

const (
	// ircPatternMax and ircPatternChars keep a stored category pattern small.
	ircPatternMax   = 50
	ircPatternChars = 100
	// ircWildcardMax caps wildcards in one pattern so matching stays cheap.
	ircWildcardMax = 8
)

// ErrIRCFreeleech and ErrIRCCategory are shown to the person as they are.
var (
	ErrIRCFreeleech = errors.New("freeleech is any or only")
	ErrIRCCategory  = errors.New("a category is 1 to 100 characters with no control characters, at most 50 of them, and at most 8 wildcards (* or ?) each")
)

// IRCFilter is what a rule keeps from the announces it reads. Patterns are
// already cleaned: trimmed, with no blank entries.
type IRCFilter struct {
	FreeleechOnly bool
	Categories    []string
	Exclude       []string
}

// ircFilterOf is the filter a stored rule asks for.
func ircFilterOf(r IRCRule) IRCFilter {
	return IRCFilter{FreeleechOnly: r.Freeleech == IRCFreeleechOnly, Categories: r.Categories, Exclude: r.ExcludeCategories}
}

// Allows says whether an announced Release passes. An excluded category
// always loses. With patterns set, an announce that names no category is not
// kept, because nothing says it is one the person asked for.
func (f IRCFilter) Allows(rel *irc.Release) bool { return f.LeftOutBy(rel) == "" }

// LeftOutBy names the setting that leaves a Release out, freeleech or
// category, and is empty for one that passes.
func (f IRCFilter) LeftOutBy(rel *irc.Release) string {
	if f.FreeleechOnly && !rel.Freeleech {
		return "freeleech"
	}
	cat := strings.TrimSpace(rel.Category)
	if cat != "" && matchesAnyPattern(f.Exclude, cat) {
		return "category"
	}
	if len(f.Categories) == 0 || cat != "" && matchesAnyPattern(f.Categories, cat) {
		return ""
	}
	return "category"
}

func matchesAnyPattern(patterns []string, s string) bool {
	for _, p := range patterns {
		if globMatch(p, s) {
			return true
		}
	}
	return false
}

// globMatch compares without regard to case; * is any run of characters and
// ? is one character. It walks both strings once with a single backtrack
// point, so a pattern full of wildcards cannot make it slow.
func globMatch(pattern, s string) bool {
	p, t := []rune(strings.ToLower(pattern)), []rune(strings.ToLower(s))
	pi, ti, star, mark := 0, 0, -1, 0
	for ti < len(t) {
		switch {
		case pi < len(p) && p[pi] == '*':
			star, mark = pi, ti
			pi++
		case pi < len(p) && (p[pi] == '?' || p[pi] == t[ti]):
			pi++
			ti++
		case star >= 0:
			mark++
			pi, ti = star+1, mark
		default:
			return false
		}
	}
	for pi < len(p) && p[pi] == '*' {
		pi++
	}
	return pi == len(p)
}

// cleanIRCFreeleech returns the stored word for a freeleech setting; empty is any.
func cleanIRCFreeleech(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", IRCFreeleechAny:
		return IRCFreeleechAny, nil
	case IRCFreeleechOnly:
		return IRCFreeleechOnly, nil
	}
	return "", ErrIRCFreeleech
}

// cleanIRCPatterns trims each pattern, drops blanks and repeats (ignoring
// case) and checks the limits. It always returns a non-nil list.
func cleanIRCPatterns(in []string) ([]string, error) {
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, raw := range in {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		if utf8.RuneCountInString(p) > ircPatternChars || strings.Count(p, "*")+strings.Count(p, "?") > ircWildcardMax {
			return nil, ErrIRCCategory
		}
		for _, r := range p {
			if unicode.IsControl(r) {
				return nil, ErrIRCCategory
			}
		}
		key := strings.ToLower(p)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, p)
	}
	if len(out) > ircPatternMax {
		return nil, ErrIRCCategory
	}
	return out, nil
}

// nonNilStrings makes a list that stores and sends as [] rather than null.
func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
