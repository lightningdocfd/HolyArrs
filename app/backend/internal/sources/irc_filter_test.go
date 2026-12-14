package sources

import (
	"context"
	"errors"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/irc"
)

func TestIRCGlobMatch(t *testing.T) {
	cases := []struct {
		pat, s string
		want   bool
	}{
		{"Movies", "movies", true},
		{"movies*", "Movies/HD", true},
		{"*HD", "Movies/HD", true},
		{"*/hd*", "Movies/HD/x265", true},
		{"TV-?", "TV-4", true},
		{"TV-?", "TV-", false},
		{"TV-?", "TV-44", false},
		{"*", "", true},
		{"?", "", false},
		{"", "", true},
		{"", "x", false},
		{"a*b*c", "aXbYc", true},
		{"a*b*c", "aXbY", false},
		{"Movies", "Movies/HD", false},
		{"*é*", "CAFÉ", true},
		{"a*a*a*a*a*a*a*b", strings.Repeat("a", 60), false},
	}
	for _, c := range cases {
		if got := globMatch(c.pat, c.s); got != c.want {
			t.Errorf("globMatch(%q, %q) = %v", c.pat, c.s, got)
		}
	}
}

func TestIRCFilterAllows(t *testing.T) {
	fl := &irc.Release{Freeleech: true, Category: "Movies/HD"}
	plain := &irc.Release{Category: "Movies/HD"}
	none := &irc.Release{Freeleech: true}
	cases := []struct {
		name string
		f    IRCFilter
		rel  *irc.Release
		want bool
	}{
		{"empty filter keeps all", IRCFilter{}, plain, true},
		{"empty filter keeps no category", IRCFilter{}, none, true},
		{"only drops not free", IRCFilter{FreeleechOnly: true}, plain, false},
		{"only keeps free", IRCFilter{FreeleechOnly: true}, fl, true},
		{"pattern match", IRCFilter{Categories: []string{"tv*", "movies/*"}}, plain, true},
		{"pattern miss", IRCFilter{Categories: []string{"tv*"}}, plain, false},
		{"patterns drop no category", IRCFilter{Categories: []string{"*"}}, none, false},
		{"exclusion wins", IRCFilter{Categories: []string{"movies*"}, Exclude: []string{"*/hd"}}, plain, false},
		{"exclusion alone", IRCFilter{Exclude: []string{"music*"}}, plain, true},
		{"exclusion alone, no category kept", IRCFilter{Exclude: []string{"music*"}}, none, true},
		{"both settings", IRCFilter{FreeleechOnly: true, Categories: []string{"movies*"}}, fl, true},
		{"both settings, not free", IRCFilter{FreeleechOnly: true, Categories: []string{"movies*"}}, plain, false},
	}
	for _, c := range cases {
		if got := c.f.Allows(c.rel); got != c.want {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
}

// Every spelling the engine reads as free is kept by "only"; others are not.
func TestIRCFilterFreeleechSpellings(t *testing.T) {
	def := irc.Rule{
		Channels: []string{"#a"}, Announcers: []string{"Bot"},
		Lines:  []irc.LinePattern{{Pattern: `^(?P<title>\S+) (?P<size>\S+) (?P<id>\d+) (?P<fl>\S*)$`}},
		URL:    "https://t.example/{id}",
		Fields: map[string]string{"freeleech": "fl"},
	}
	m, err := irc.NewMatcher(def)
	if err != nil {
		t.Fatal(err)
	}
	only := IRCFilter{FreeleechOnly: true}
	for spelling, want := range map[string]bool{"FL": true, "free": true, "Freeleech": true, "freeleech!": true, "yes": true, "On": true, "no": false, "-": false, "paid": false} {
		rel, err := m.Match(irc.Message{Channel: "#a", Kind: irc.KindPrivmsg, Nick: "Bot", Text: "Some.Title 1GiB 5 " + spelling})
		if err != nil || rel == nil {
			t.Fatalf("%q: %v %v", spelling, rel, err)
		}
		if got := only.Allows(rel); got != want {
			t.Errorf("spelling %q: kept %v", spelling, got)
		}
	}
}

func TestCleanIRCPatterns(t *testing.T) {
	got, err := cleanIRCPatterns([]string{" Movies* ", "", "  ", "movies*", "TV"})
	if err != nil || len(got) != 2 || got[0] != "Movies*" || got[1] != "TV" {
		t.Fatalf("%q %v", got, err)
	}
	if got, err := cleanIRCPatterns(nil); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("nil list: %v %v", got, err)
	}
	var many []string
	for i := 0; i <= ircPatternMax; i++ {
		many = append(many, strings.Repeat("a", 3)+string(rune('A'+i%26))+strings.Repeat("b", i))
	}
	bad := [][]string{many, {strings.Repeat("x", ircPatternChars+1)}, {"a\x00b"}, {"a\nb"}, {strings.Repeat("*", ircWildcardMax+1)}}
	for _, b := range bad {
		if _, err := cleanIRCPatterns(b); !errors.Is(err, ErrIRCCategory) {
			t.Errorf("%q: %v", b, err)
		}
	}
	if _, err := cleanIRCPatterns([]string{strings.Repeat("x", ircPatternChars)}); err != nil {
		t.Errorf("a pattern at the limit: %v", err)
	}
}

func TestIRCRuleFilterSaved(t *testing.T) {
	svc, _, n := ruleRig(t)
	ctx := context.Background()
	def := testRule()
	v, err := svc.AddRule(ctx, IRCRuleInput{NetworkID: n.ID, Name: "T", Definition: &def, Passkey: testPasskey}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if v.Freeleech != "any" || v.Categories == nil || len(v.Categories) != 0 || v.ExcludeCategories == nil || len(v.ExcludeCategories) != 0 {
		t.Fatalf("defaults %+v", v)
	}
	v, err = svc.ChangeRule(ctx, v.ID, IRCRuleInput{Freeleech: "Only", Categories: []string{" Movies* "}, ExcludeCategories: []string{"*XXX*"}}, domain.System)
	if err != nil || v.Freeleech != "only" || len(v.Categories) != 1 || v.Categories[0] != "Movies*" || len(v.ExcludeCategories) != 1 {
		t.Fatalf("saved %+v %v", v, err)
	}
	// An edit that leaves them out keeps them; an empty list clears one.
	v, err = svc.ChangeRule(ctx, v.ID, IRCRuleInput{Name: "T2"}, domain.System)
	if err != nil || v.Freeleech != "only" || len(v.Categories) != 1 {
		t.Fatalf("kept %+v %v", v, err)
	}
	v, err = svc.ChangeRule(ctx, v.ID, IRCRuleInput{Freeleech: "any", Categories: []string{}}, domain.System)
	if err != nil || v.Freeleech != "any" || len(v.Categories) != 0 || len(v.ExcludeCategories) != 1 {
		t.Fatalf("cleared %+v %v", v, err)
	}
	got, err := svc.GetRule(ctx, v.ID)
	if err != nil || got.Freeleech != "any" || len(got.ExcludeCategories) != 1 {
		t.Fatalf("read back %+v %v", got, err)
	}
	if _, err := svc.ChangeRule(ctx, v.ID, IRCRuleInput{Freeleech: "sometimes"}, domain.System); !errors.Is(err, ErrIRCFreeleech) {
		t.Fatalf("bad freeleech: %v", err)
	}
	if _, err := svc.ChangeRule(ctx, v.ID, IRCRuleInput{Categories: []string{"a\tb"}}, domain.System); !errors.Is(err, ErrIRCCategory) {
		t.Fatalf("bad category: %v", err)
	}
	if _, err := svc.AddRule(ctx, IRCRuleInput{NetworkID: n.ID, Name: "T3", Definition: &def, Passkey: testPasskey, Freeleech: "x"}, domain.System); !errors.Is(err, ErrIRCFreeleech) {
		t.Fatalf("bad freeleech on add: %v", err)
	}
}
