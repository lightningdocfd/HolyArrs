package irc

import (
	"strings"
	"testing"
)

func TestCaseMapping(t *testing.T) {
	tests := []struct {
		cm   CaseMapping
		a, b string
		same bool
	}{
		{CaseRFC1459, "#Chan", "#chan", true},
		{CaseRFC1459, "Nick[x]", "nick{x}", true},
		{CaseRFC1459, "a\\b", "a|b", true},
		{CaseRFC1459, "a~b", "a^b", true},
		{CaseStrictRFC1459, "a\\b", "a|b", true},
		{CaseStrictRFC1459, "a~b", "a^b", false},
		{CaseASCII, "a[b", "a{b", false},
		{CaseASCII, "ABC", "abc", true},
		{CaseRFC1459, "abc", "abcd", false},
		{CaseRFC1459, "Ünï", "ünï", false},
		{CaseRFC1459, "Ünï", "Ünï", true},
		{CaseRFC1459, "", "", true},
	}
	for _, tc := range tests {
		if got := tc.cm.Equal(tc.a, tc.b); got != tc.same {
			t.Errorf("%v: Equal(%q,%q)=%v", tc.cm, tc.a, tc.b, got)
		}
	}
}

func TestParseCaseMapping(t *testing.T) {
	for _, tc := range []struct {
		in    string
		want  CaseMapping
		known bool
	}{
		{"rfc1459", CaseRFC1459, true},
		{"Rfc1459", CaseRFC1459, true},
		{"strict-rfc1459", CaseStrictRFC1459, true},
		{"Strict-RFC1459", CaseStrictRFC1459, true},
		{"ascii", CaseASCII, true},
		{"AsCiI", CaseASCII, true},
		{"", CaseASCII, false},
		{"latin-sharp", CaseASCII, false},
	} {
		got, known := ParseCaseMapping(tc.in)
		if got != tc.want || known != tc.known {
			t.Errorf("%q: got %v %v", tc.in, got, known)
		}
		// A known value is written back in the protocol's own spelling.
		if known && got.String() != strings.ToLower(tc.in) {
			t.Errorf("%q: spelled %q", tc.in, got.String())
		}
	}
}
