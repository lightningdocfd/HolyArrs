package irc

import "testing"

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
	for in, want := range map[string]CaseMapping{"rfc1459": CaseRFC1459, "ascii": CaseASCII, "strict-rfc1459": CaseStrictRFC1459} {
		got, ok := ParseCaseMapping(in)
		if !ok || got != want || got.String() != in {
			t.Errorf("%s: got %v %v", in, got, ok)
		}
	}
	for _, in := range []string{"", "klingon"} {
		if got, ok := ParseCaseMapping(in); ok || got != CaseASCII {
			t.Errorf("%q: %v %v", in, got, ok)
		}
	}
	if got, ok := ParseCaseMapping("ASCII"); !ok || got != CaseASCII {
		t.Errorf("upper case ASCII: %v %v", got, ok)
	}
	if got, ok := ParseCaseMapping("unicode"); ok || got != CaseASCII {
		t.Errorf("unknown value: %v %v", got, ok)
	}
}
