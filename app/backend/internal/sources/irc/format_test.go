package irc

import (
	"strings"
	"testing"
)

func TestStripFormatting(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"plain", "hello", "hello"},
		{"bold", "\x02bold\x02 text", "bold text"},
		{"colour fg", "\x034red\x03 text", "red text"},
		{"colour two digits", "\x0304red\x03", "red"},
		{"colour fg bg", "\x0304,12red on blue\x0f", "red on blue"},
		{"colour bg one digit", "\x034,5x", "x"},
		{"digits after colour code kept", "\x03041234", "1234"},
		{"comma without digit is text", "\x034,x", ",x"},
		{"bare colour reset", "a\x03b", "ab"},
		{"colour at end", "a\x03", "a"},
		{"colour comma at end", "a\x034,", "a,"},
		{"reverse italic underline strike mono", "\x16a\x1db\x1fc\x1ed\x11e", "abcde"},
		{"reset", "a\x0fb", "ab"},
		{"utf8 kept", "\x02café\x02 日本", "café 日本"},
		{"empty", "", ""},
		{"only codes", "\x02\x03\x0f", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := StripFormatting(tc.in); got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}

func FuzzStripFormatting(f *testing.F) {
	for _, s := range []string{"", "plain", "\x02b\x02", "\x0304,12x\x0f", "\x03", "\x03,", "\x034,", "\x03\x03\x03", "café\x1f", "\xff\x02\xfe"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		out := StripFormatting(s)
		if len(out) > len(s) {
			t.Fatalf("output grew: %q -> %q", s, out)
		}
		if strings.ContainsAny(out, "\x02\x03\x0f\x11\x16\x1d\x1e\x1f") {
			t.Fatalf("code left in %q", out)
		}
		if StripFormatting(out) != out {
			t.Fatalf("not idempotent: %q", out)
		}
	})
}
