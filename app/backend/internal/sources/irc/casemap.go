package irc

import "strings"

// CaseMapping says which characters count as the same letter in nicks and
// channel names. It matters because an announcer is trusted by nick alone:
// folding too much would let another user's nick pass for the announcer's,
// and folding too little would ignore the real one.
type CaseMapping int

const (
	// CaseRFC1459 folds A-Z and also [ ] \ ~ onto { } | ^, the historic
	// default when a server says nothing.
	CaseRFC1459 CaseMapping = iota
	// CaseStrictRFC1459 folds A-Z and [ ] \ but leaves ~ and ^ alone.
	CaseStrictRFC1459
	// CaseASCII folds A-Z only.
	CaseASCII
)

// ParseCaseMapping reads a CASEMAPPING value in any letter case. An empty or
// unknown value reports false and gives ascii, which folds the fewest
// characters, so fewer nicks can pass for an announcer's. A server that
// announces no mapping keeps the rfc1459 one from the protocol.
func ParseCaseMapping(v string) (CaseMapping, bool) {
	switch strings.ToLower(v) {
	case "rfc1459":
		return CaseRFC1459, true
	case "strict-rfc1459":
		return CaseStrictRFC1459, true
	case "ascii":
		return CaseASCII, true
	}
	return CaseASCII, false
}

// String returns the ISUPPORT spelling.
func (m CaseMapping) String() string {
	switch m {
	case CaseStrictRFC1459:
		return "strict-rfc1459"
	case CaseASCII:
		return "ascii"
	}
	return "rfc1459"
}

// Fold returns s in the mapping's lower case form. Bytes above 0x7F pass
// through untouched, so UTF-8 names fold only in their ASCII part, which is
// what servers do.
func (m CaseMapping) Fold(s string) string {
	need := false
	for i := 0; i < len(s); i++ {
		if m.fold(s[i]) != s[i] {
			need = true
			break
		}
	}
	if !need {
		return s
	}
	b := []byte(s)
	for i, c := range b {
		b[i] = m.fold(c)
	}
	return string(b)
}

// Equal reports whether a and b are the same name under the mapping.
func (m CaseMapping) Equal(a, b string) bool {
	return len(a) == len(b) && m.Fold(a) == m.Fold(b)
}

func (m CaseMapping) fold(c byte) byte {
	switch {
	case c >= 'A' && c <= 'Z':
		return c + 'a' - 'A'
	case m == CaseASCII:
		return c
	}
	switch c {
	case '[':
		return '{'
	case ']':
		return '}'
	case '\\':
		return '|'
	case '~':
		if m == CaseRFC1459 {
			return '^'
		}
	}
	return c
}
