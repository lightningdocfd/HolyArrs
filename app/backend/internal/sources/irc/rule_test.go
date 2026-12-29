package irc

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func baseRule() Rule {
	return Rule{
		Name: "t1", Channels: []string{"#announce"}, Announcers: []string{"Bot"},
		Lines: []LinePattern{{Pattern: `^New: (?P<title>.+?) \[(?P<size>[^\]]+)\] id=(?P<id>\d+)$`}},
		URL:   "https://t.example/dl/{id}.torrent",
	}
}

func TestNewMatcherValidation(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Rule)
		bad    bool
	}{
		{"valid", func(r *Rule) {}, false},
		{"no lines", func(r *Rule) { r.Lines = nil }, true},
		{"bad regex", func(r *Rule) { r.Lines[0].Pattern = `(?P<title>` }, true},
		{"backreference refused by RE2", func(r *Rule) { r.Lines[0].Pattern = `(?P<title>a)\1` }, true},
		{"regex too long", func(r *Rule) { r.Lines[0].Pattern = `(?P<title>a)` + strings.Repeat("b", maxPatternBytes) }, true},
		{"regex at limit", func(r *Rule) {
			r.URL = "https://t.example/{title}"
			p := `(?P<title>a)`
			r.Lines[0].Pattern = p + strings.Repeat("b", maxPatternBytes-len(p))
		}, false},
		{"too many lines", func(r *Rule) {
			for len(r.Lines) <= maxRuleLines {
				r.Lines = append(r.Lines, LinePattern{Pattern: `x`})
			}
		}, true},
		{"twelve lines", func(r *Rule) {
			for len(r.Lines) < maxRuleLines {
				r.Lines = append(r.Lines, LinePattern{Pattern: `x`})
			}
		}, false},
		{"no title group", func(r *Rule) { r.Lines[0].Pattern = `(?P<name>.+)` }, true},
		{"title group on a later line", func(r *Rule) {
			r.URL = "https://t.example/{title}"
			r.Lines = []LinePattern{{Pattern: `^a$`}, {Pattern: `(?P<title>.+)`}}
		}, false},
		{"title mapped to another group", func(r *Rule) {
			r.URL = "https://t.example/{name}"
			r.Lines[0].Pattern = `(?P<name>.+)`
			r.Fields = map[string]string{"title": "name"}
		}, false},
		{"title mapped to missing group", func(r *Rule) { r.Fields = map[string]string{"title": "zzz"} }, true},
		{"url variable no pattern defines", func(r *Rule) { r.URL = "https://t.example/{nope}" }, true},
		{"empty announcer entry", func(r *Rule) { r.Announcers = []string{"Bot", ""} }, true},
		{"empty channel entry", func(r *Rule) { r.Channels = []string{" "} }, true},
		{"costly pattern", func(r *Rule) { r.Lines[0].Pattern = `(?P<title>(a|aa|aaa|aaaa){1000})(?P<id>x)` }, true},
		{"no url", func(r *Rule) { r.URL = "" }, true},
		{"unclosed url hole", func(r *Rule) { r.URL = "https://x/{id" }, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := baseRule()
			tc.mutate(&r)
			_, err := NewMatcher(r)
			if tc.bad {
				if !errors.Is(err, ErrInvalidRule) {
					t.Fatalf("want ErrInvalidRule, got %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestRuleJSONRoundTrip(t *testing.T) {
	r := baseRule()
	r.MultilineTimeoutMS = 500
	r.Fields = map[string]string{"category": "id"}
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var back Rule
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	b2, _ := json.Marshal(back)
	if string(b) != string(b2) {
		t.Fatalf("round trip changed rule:\n%s\n%s", b, b2)
	}
	if _, err := NewMatcher(back); err != nil {
		t.Fatal(err)
	}
}

func TestFreeWordLimits(t *testing.T) {
	long := strings.Repeat("w", maxFreeWordBytes+1)
	for name, words := range map[string][]string{"blank": {" "}, "long": {long}, "many": make([]string, maxFreeWords+1)} {
		r := multiRule()
		r.FreeWords = words
		if _, err := NewMatcher(r); !errors.Is(err, ErrInvalidRule) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
