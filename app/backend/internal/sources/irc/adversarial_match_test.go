package irc

import (
	"errors"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

func advRule() Rule {
	return Rule{
		Name: "adv", Channels: []string{"#announce"}, Announcers: []string{"Bot"},
		Lines: []LinePattern{{Pattern: `^New: (?P<title>.+?) \[(?P<size>[^\]]+)\] id=(?P<id>[^ ]*)$`}},
		URL:   "https://t.example/dl/{id}",
	}
}

func advMulti() Rule {
	return Rule{
		Name: "advm", Channels: []string{"#announce"}, Announcers: []string{"Bot"},
		Lines: []LinePattern{
			{Pattern: `^Line one: (?P<title>.+)$`},
			{Pattern: `^Line two: (?P<id>\d+|y)$`},
		},
		URL: "https://t.example/{id}",
	}
}

func advMatcher(t *testing.T, r Rule, opts ...MatcherOption) *Matcher {
	t.Helper()
	m, err := NewMatcher(r, opts...)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestAdvAnnouncerSpoofing(t *testing.T) {
	m := advMatcher(t, advRule())
	text := "New: x [1 MB] id=1"
	for _, nick := range []string{"Bot_", "_Bot", "Bot2", "xBot", "Bo", "Bot ", " Bot", "Bot\x00", "Bot\u200b", "B\u043et", "BOT\u212a", "Bot.evil", "bot|", ""} {
		rel, err := m.Match(Message{Channel: "#announce", Nick: nick, Text: text})
		if rel != nil || err != nil {
			t.Errorf("nick %q accepted: %v %v", nick, rel, err)
		}
	}
	for _, ch := range []string{"#announce2", "#Announce ", "announce", "#announc\u0435", "#announce\x00", ""} {
		rel, _ := m.Match(Message{Channel: ch, Nick: "Bot", Text: text})
		if rel != nil && ch != "#Announce " {
			t.Errorf("channel %q accepted", ch)
		}
	}
	for _, ch := range []string{"#Announce", "#ANNOUNCE"} {
		if rel, _ := m.Match(Message{Channel: ch, Nick: "bOT", Text: text}); rel == nil {
			t.Errorf("case variant %q refused", ch)
		}
	}
}

func TestAdvCaseMappingTricks(t *testing.T) {
	r := advRule()
	r.Announcers = []string{"[Bot]~"}
	text := "New: x [1 MB] id=1"
	tests := []struct {
		cm   CaseMapping
		nick string
		want bool
	}{
		{CaseRFC1459, "{bot}^", true},
		{CaseRFC1459, "[BOT]~", true},
		{CaseRFC1459, "{bot}~", true},
		{CaseStrictRFC1459, "{bot}~", true},
		{CaseStrictRFC1459, "{bot}^", false},
		{CaseASCII, "{bot}~", false},
		{CaseASCII, "[bot]~", true},
		{CaseASCII, "[Bot]~", true},
		{CaseRFC1459, "|bot]~", false},
		{CaseRFC1459, "\\bot]~", false},
	}
	for _, tc := range tests {
		m := advMatcher(t, r, WithCaseMapping(tc.cm))
		rel, _ := m.Match(Message{Channel: "#announce", Nick: tc.nick, Text: text})
		if (rel != nil) != tc.want {
			t.Errorf("%v %q: got match=%v want %v", tc.cm, tc.nick, rel != nil, tc.want)
		}
	}
}

// Switching the mapping drops half read announces so progress made under one
// mapping cannot be completed by a different nick under the other.
func TestAdvSetCaseMappingDropsProgress(t *testing.T) {
	r := advMulti()
	r.Announcers = []string{"[Bot]"}
	clk := &fakeClock{t: time.Unix(1, 0)}
	m := advMatcher(t, r, WithClock(clk.now), WithCaseMapping(CaseRFC1459))
	m.Match(Message{Channel: "#announce", Nick: "[Bot]", Text: "Line one: x"})
	m.SetCaseMapping(CaseASCII)
	rel, _ := m.Match(Message{Channel: "#announce", Nick: "{bot}", Text: "Line two: y"})
	if rel != nil {
		t.Fatal("progress survived mapping change")
	}
}

// A prefix-less line has an empty nick. A rule with an empty announcer
// entry (for example a trailing blank in a form) would accept it.
func TestAdvEmptyAnnouncerEntryRejected(t *testing.T) {
	confirmedBug(t, "NewMatcher accepts empty strings in Announcers and Channels; an empty announcer matches prefix-less lines")
	r := advRule()
	r.Announcers = []string{"Bot", ""}
	if _, err := NewMatcher(r); err == nil {
		t.Fatal("empty announcer accepted")
	}
	r = advRule()
	r.Channels = []string{""}
	if _, err := NewMatcher(r); err == nil {
		t.Fatal("empty channel accepted")
	}
}

func TestAdvRuleWithoutChannelsOrAnnouncersNeverMatches(t *testing.T) {
	r := advRule()
	r.Announcers = nil
	m, err := NewMatcher(r)
	if err != nil {
		return
	}
	if rel, _ := m.Match(Message{Channel: "#announce", Nick: "", Text: "New: x [1 MB] id=1"}); rel != nil {
		t.Fatal("matched with no announcers")
	}
}

func TestAdvTemplateUnknownVariableRejected(t *testing.T) {
	confirmedBug(t, "URL template may reference a variable no pattern defines; the rule compiles and every URL silently loses that part")
	r := advRule()
	r.URL = "https://t.example/dl/{nope}"
	if _, err := NewMatcher(r); err == nil {
		t.Fatal("accepted")
	}
}

func TestAdvEmptyVariableMakesTruncatedURL(t *testing.T) {
	confirmedBug(t, "an empty or unmatched template variable yields a truncated URL (https://t.example/dl/) instead of rejecting the announce")
	m := advMatcher(t, advRule())
	rel, err := m.Match(Message{Channel: "#announce", Nick: "Bot", Text: "New: x [1 MB] id="})
	if rel != nil {
		t.Fatalf("accepted URL %q", rel.URL)
	}
	if !errors.Is(err, ErrRejected) {
		t.Fatalf("got %v", err)
	}
}

func TestAdvDotSegmentValueEscapesPath(t *testing.T) {
	confirmedBug(t, "values '.' and '..' are not escaped, so https://t.example/dl/{id} with id=.. resolves to /")
	m := advMatcher(t, advRule())
	for _, id := range []string{"..", "."} {
		rel, _ := m.Match(Message{Channel: "#announce", Nick: "Bot", Text: "New: x [1 MB] id=" + id})
		if rel != nil && !strings.Contains(rel.URL, "%2E") {
			t.Errorf("dot segment kept: %s", rel.URL)
		}
	}
}

func TestAdvURLHostileValues(t *testing.T) {
	m := advMatcher(t, func() Rule {
		r := advRule()
		r.Lines = []LinePattern{{Pattern: `^(?P<title>T) (?P<id>.*)$`}}
		r.URL = "https://trusted.example/dl/{id}?k=1"
		return r
	}())
	vals := []string{"a/b", "a?b=c#d", "@evil.example", "evil.example@", "\\evil", "%2e%2e/", "a b", "x\u2028y", "\u202e", "%00", "%0d%0a", "../../x",
		"a;b", "a:b", "//evil.example", "https://evil.example", "javascript:alert(1)", "\u00e9", "\ufeff", "[::1]", "a\\@evil", "a%", "%", "&k=2", "\u0085", "\u00a0", "x\ty"}
	for _, v := range vals {
		rel, err := m.Match(Message{Channel: "#announce", Nick: "Bot", Text: "T " + v})
		if err != nil || rel == nil {
			continue // rejecting is fine
		}
		u, perr := url.Parse(rel.URL)
		if perr != nil {
			t.Errorf("%q: unparsable %q", v, rel.URL)
			continue
		}
		if u.Host != "trusted.example" || u.User != nil || u.Fragment != "" || u.RawQuery != "k=1" || strings.Count(u.EscapedPath(), "/") != 2 {
			t.Errorf("%q escaped the template: %q (host %q path %q query %q)", v, rel.URL, u.Host, u.EscapedPath(), u.RawQuery)
		}
		for i := 0; i < len(rel.URL); i++ {
			if rel.URL[i] <= ' ' || rel.URL[i] >= 0x7f {
				t.Errorf("%q: raw byte %#x in %q", v, rel.URL[i], rel.URL)
				break
			}
		}
	}
}

func TestAdvRawVariableSchemeTricks(t *testing.T) {
	mk := func(tpl string) *Matcher {
		r := advRule()
		r.Lines = []LinePattern{{Pattern: `^(?P<title>T) (?P<id>.*)$`}}
		r.URL = tpl
		return advMatcher(t, r)
	}
	rejects := []struct{ tpl, val string }{
		{"{id|raw}", "javascript:alert(1)"},
		{"{id|raw}", "file:///etc/passwd"},
		{"{id|raw}", "ftp://h/x"},
		{"{id|raw}", "data:text/html,x"},
		{"{id|raw}", "//evil.example/x"},
		{"{id|raw}", "/etc/passwd"},
		{"{id|raw}", "http:///x"},
		{"{id|raw}", "http://"},
		{"{id|raw}", "http:evil.example"},
		{"{id|raw}", "https://@/x"},
		{"{id|raw}", "https://:80/"},
		{"{id|raw}", "http://a b/"},
		{"{id|raw}", "http://a\tb/"},
		{"{id|raw}", "http://[::1/"},
		{"{id|raw}", "http://%zz/"},
		{"{id|raw}", "  http://a/"},
		{"http://t.example/{id|raw}", "x y"},
		{"https://{id|raw}", "/x"},
		{"https://{id|raw}", "?x"},
		{"https://{id|raw}", "#x"},
		{"https://{id|raw}", ":80"},
		{"https://{id|raw}", "\\x"},
		{"https://{id|raw}", "%"},
	}
	for _, tc := range rejects {
		rel, err := mk(tc.tpl).Match(Message{Channel: "#announce", Nick: "Bot", Text: "T " + tc.val})
		if rel != nil {
			t.Errorf("%s with %q accepted as %q", tc.tpl, tc.val, rel.URL)
		} else if err == nil {
			t.Errorf("%s with %q: no error", tc.tpl, tc.val)
		}
	}
	// Raw may change the host only when the template lets it; check the
	// documented userinfo trick is visible in the parsed result.
	rel, _ := mk("https://t.example@{id|raw}/x").Match(Message{Channel: "#announce", Nick: "Bot", Text: "T evil.example"})
	if rel == nil {
		t.Fatal("expected accepted")
	}
	if u, _ := url.Parse(rel.URL); u.Hostname() != "evil.example" {
		t.Fatalf("host %q", u.Hostname())
	}
}

// Go's parser accepts a backslash and unicode in places browsers treat
// differently; at least make sure the result keeps one clear host.
func TestAdvURLBackslashAndUnicodeHosts(t *testing.T) {
	for _, tc := range []struct {
		tpl string
		ok  bool
	}{
		{"https://t.example\\@evil.example/x", true},
		{"https://ex\u00e4mple.example/x", true},
		{"https://t.example\u3002evil/x", true},
		{"https://t.example/x\u00a0y", true},
		{"HTTPS://T.EXAMPLE/x", true},
		{"https://t.example:99999/x", true},
		{"https://t.example:abc/x", false},
		{"https://user:pw@t.example/x", true},
	} {
		r := advRule()
		r.URL = tc.tpl
		m, err := NewMatcher(r)
		if err != nil {
			if tc.ok {
				t.Logf("%q refused at rule level: %v", tc.tpl, err)
			}
			continue
		}
		rel, _ := m.Match(Message{Channel: "#announce", Nick: "Bot", Text: "New: x [1 MB] id=1"})
		t.Logf("%q -> accepted=%v", tc.tpl, rel != nil)
		if rel != nil && !tc.ok {
			t.Errorf("%q accepted", tc.tpl)
		}
	}
}

// Raw values can carry C1 controls and unicode spaces into the URL.
func TestAdvRawRejectsExoticWhitespace(t *testing.T) {
	confirmedBug(t, "{x|raw} lets U+0085, U+00A0, U+2028 and other non-ASCII whitespace/control through (only bytes <= 0x20 and 0x7f are refused)")
	r := advRule()
	r.Lines = []LinePattern{{Pattern: `^(?P<title>T) (?P<id>.*)$`}}
	r.URL = "https://t.example/{id|raw}"
	m := advMatcher(t, r)
	for _, v := range []string{"a\u0085b", "a\u00a0b", "a\u2028b", "a\u200bb"} {
		if rel, _ := m.Match(Message{Channel: "#announce", Nick: "Bot", Text: "T " + v}); rel != nil {
			t.Errorf("%q accepted: %q", v, rel.URL)
		}
	}
}

func TestAdvControlCharsInVariablesRejected(t *testing.T) {
	m := advMatcher(t, advRule())
	for _, text := range []string{"New: a\rb [1 MB] id=1", "New: a [1\rMB] id=1", "New: a\x00b [1 MB] id=1"} {
		rel, err := m.Match(Message{Channel: "#announce", Nick: "Bot", Text: text})
		if rel != nil {
			t.Errorf("%q accepted", text)
		}
		_ = err
	}
	// CR inside an unused variable still rejects the announce, which is
	// stricter than needed but safe.
	r := advRule()
	r.Lines[0].Pattern = `^New: (?P<title>.+?) \[(?P<size>[^\]]+)\] id=(?P<id>\d+)(?P<extra>.*)$`
	m = advMatcher(t, r)
	rel, err := m.Match(Message{Channel: "#announce", Nick: "Bot", Text: "New: a [1 MB] id=1 \rz"})
	if rel != nil || !errors.Is(err, ErrRejected) {
		t.Fatalf("got %v %v", rel, err)
	}
}

// TrimSpace trims the CR, but CR inside the text must still be seen.
func TestAdvTitleNormalisation(t *testing.T) {
	m := advMatcher(t, advRule())
	rel, _ := m.Match(Message{Channel: "#announce", Nick: "Bot", Text: "\x02\x0304New:\x0f  A \u00a0 B\u3000C\t D  [1 MB] id=7  "})
	if rel == nil || rel.Title != "A B C D" {
		t.Fatalf("got %+v", rel)
	}
	rel, err := m.Match(Message{Channel: "#announce", Nick: "Bot", Text: "New: \u00a0 \u3000 [1 MB] id=7"})
	if rel != nil || !errors.Is(err, ErrRejected) {
		t.Fatalf("whitespace-only title accepted: %+v %v", rel, err)
	}
}

func TestAdvMessageSizeLimit(t *testing.T) {
	r := advRule()
	r.Lines = []LinePattern{{Pattern: `^(?P<title>.*)$`}}
	r.URL = "https://t.example/{title}"
	m := advMatcher(t, r)
	if rel, _ := m.Match(Message{Channel: "#announce", Nick: "Bot", Text: strings.Repeat("a", 2000)}); rel == nil {
		t.Error("2000 bytes refused")
	}
	if rel, _ := m.Match(Message{Channel: "#announce", Nick: "Bot", Text: strings.Repeat("a", 2001)}); rel != nil {
		t.Error("2001 bytes accepted")
	}
	// Formatting bytes inflate the size but the cap is on the raw text.
	if rel, _ := m.Match(Message{Channel: "#announce", Nick: "Bot", Text: strings.Repeat("\x02", 1990) + "ab"}); rel == nil {
		t.Error("formatted line within cap refused")
	}
}

// An oversize line in the middle of an announce must not let the announce
// continue as if nothing happened.
func TestAdvOversizeLineBreaksMultiline(t *testing.T) {
	confirmedBug(t, "a >2000 byte line returns before touching state, so it neither completes nor resets a half read multi line announce")
	clk := &fakeClock{t: time.Unix(1, 0)}
	m := advMatcher(t, advMulti(), WithClock(clk.now))
	m.Match(Message{Channel: "#announce", Nick: "Bot", Text: "Line one: x"})
	m.Match(Message{Channel: "#announce", Nick: "Bot", Text: strings.Repeat("z", 3000)})
	if rel, _ := m.Match(Message{Channel: "#announce", Nick: "Bot", Text: "Line two: y"}); rel != nil {
		t.Fatal("announce continued across an oversize line")
	}
}

func TestAdvMultilineIsolation(t *testing.T) {
	clk := &fakeClock{t: time.Unix(1, 0)}
	r := advMulti()
	r.Announcers = []string{"Bot", "Bot2"}
	r.Channels = []string{"#announce", "#other"}
	m := advMatcher(t, r, WithClock(clk.now))
	send := func(ch, nick, text string) *Release {
		rel, _ := m.Match(Message{Channel: ch, Nick: nick, Text: text})
		return rel
	}
	send("#announce", "Bot", "Line one: x")
	// Same announcer, other channel and other announcer cannot finish it.
	if send("#other", "Bot", "Line two: y") != nil || send("#announce", "Bot2", "Line two: y") != nil {
		t.Fatal("progress leaked across keys")
	}
	// Other announcer's noise must not reset ours.
	send("#announce", "Bot2", "garbage")
	send("#announce", "stranger", "garbage")
	if send("#announce", "Bot", "Line two: y") == nil {
		t.Fatal("independent noise broke progress")
	}
}

func TestAdvMultilineDeadlineEdges(t *testing.T) {
	clk := &fakeClock{t: time.Unix(1, 0)}
	m := advMatcher(t, advMulti(), WithClock(clk.now))
	m.Match(Message{Channel: "#announce", Nick: "Bot", Text: "Line one: x"})
	clk.advance(m.timeout) // exactly at the deadline is still in time
	if rel, _ := m.Match(Message{Channel: "#announce", Nick: "Bot", Text: "Line two: y"}); rel == nil {
		t.Error("announce at exactly the timeout refused")
	}
	m.Match(Message{Channel: "#announce", Nick: "Bot", Text: "Line one: x"})
	clk.advance(m.timeout + time.Nanosecond)
	if rel, _ := m.Match(Message{Channel: "#announce", Nick: "Bot", Text: "Line two: y"}); rel != nil {
		t.Error("late line accepted")
	}
	// Clock stepping backwards must not wedge anything.
	m.Match(Message{Channel: "#announce", Nick: "Bot", Text: "Line one: x"})
	clk.advance(-time.Hour)
	m.Match(Message{Channel: "#announce", Nick: "Bot", Text: "Line two: y"})
}

// The state map is keyed by channel and announcer, both from the rule, so a
// flood of other names cannot grow it.
func TestAdvMatcherStateBounded(t *testing.T) {
	m := advMatcher(t, advMulti())
	for i := 0; i < 20000; i++ {
		m.Match(Message{Channel: "#announce", Nick: "n" + itoa(i), Text: "Line one: x"})
		m.Match(Message{Channel: "#c" + itoa(i), Nick: "Bot", Text: "Line one: x"})
	}
	m.mu.Lock()
	n := len(m.state)
	m.mu.Unlock()
	if n != 0 {
		t.Fatalf("state grew to %d", n)
	}
}

func TestAdvMatcherRace(t *testing.T) {
	m := advMatcher(t, advRule())
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 500; j++ {
				if i%4 == 0 {
					m.SetCaseMapping(CaseMapping(j % 3))
				}
				m.Match(Message{Channel: "#announce", Nick: "Bot", Text: "New: x [1 MB] id=1"})
			}
		}(i)
	}
	wg.Wait()
}

func TestAdvRuleLimits(t *testing.T) {
	ok := advRule()
	ok.Lines = []LinePattern{{Pattern: "(?P<title>a)" + strings.Repeat("b?", 998)}} // 2000 bytes... 12+1996=2008
	if len(ok.Lines[0].Pattern) <= maxPatternBytes {
		if _, err := NewMatcher(ok); err != nil {
			t.Errorf("pattern within limit refused: %v", err)
		}
	}
	exact := advRule()
	pad := maxPatternBytes - len("(?P<title>a)")
	exact.Lines = []LinePattern{{Pattern: "(?P<title>a)" + strings.Repeat("b", pad)}}
	if _, err := NewMatcher(exact); err != nil {
		t.Errorf("2000 byte pattern refused: %v", err)
	}
	exact.Lines[0].Pattern += "b"
	if _, err := NewMatcher(exact); !errors.Is(err, ErrInvalidRule) {
		t.Errorf("2001 byte pattern: %v", err)
	}
	many := advRule()
	many.Lines = nil
	for i := 0; i < 13; i++ {
		many.Lines = append(many.Lines, LinePattern{Pattern: "(?P<title>a)"})
	}
	if _, err := NewMatcher(many); !errors.Is(err, ErrInvalidRule) {
		t.Errorf("13 lines: %v", err)
	}
	many.Lines = many.Lines[:12]
	if _, err := NewMatcher(many); err != nil {
		t.Errorf("12 lines: %v", err)
	}
	// Title through Fields only.
	f := advRule()
	f.Fields = map[string]string{"title": "nothere"}
	if _, err := NewMatcher(f); !errors.Is(err, ErrInvalidRule) {
		t.Errorf("fields to missing group: %v", err)
	}
}

// Pathological patterns: compile cost and match cost on the biggest message.
func TestAdvPathologicalRegexCost(t *testing.T) {
	patterns := []string{
		"(?P<title>(a*)*b)",
		"(?P<title>(a+)+$)",
		"(?P<title>" + strings.Repeat(`\pL{1000}`, 200) + ")",
		"(?P<title>" + strings.Repeat(`(?i)[a-z\pL]{500}`, 100) + ")",
		"(?P<title>(?:" + strings.Repeat("a|", 900) + "a){1000})",
		"(?P<title>(?:\\pL|\\pN|\\pP|\\pS|\\pZ){1000})",
		"(?P<title>((((a{10}){10}){10}){10}))",
		"(?P<title>.{1000}.{1000})",
		"(?P<title>(?s).*.*.*.*.*.*.*.*x)",
	}
	text := strings.Repeat("a", 2000)
	for i, p := range patterns {
		r := advRule()
		var lines []LinePattern
		for j := 0; j < 12; j++ {
			lines = append(lines, LinePattern{Pattern: p, Optional: j < 11})
		}
		r.Lines = lines
		if len(p) > maxPatternBytes {
			continue
		}
		start := time.Now()
		m, err := NewMatcher(r)
		compile := time.Since(start)
		if err != nil {
			t.Logf("pattern %d refused: %.60v", i, err)
			continue
		}
		start = time.Now()
		for k := 0; k < 3; k++ {
			m.Match(Message{Channel: "#announce", Nick: "Bot", Text: text})
		}
		t.Logf("pattern %d: compile %v, 3 matches %v", i, compile, time.Since(start))
		if compile > 5*time.Second || time.Since(start) > 5*time.Second {
			t.Errorf("pattern %d too costly: compile %v match %v", i, compile, time.Since(start))
		}
	}
}

func TestAdvFreeleechAndInfoHash(t *testing.T) {
	r := advRule()
	r.Lines = []LinePattern{{Pattern: `^(?P<title>T) (?P<freeleech>\S*) (?P<freeleech_percent>\S*) (?P<infohash>\S*)$`}}
	r.URL = "https://t.example/x"
	m := advMatcher(t, r)
	hex40 := strings.Repeat("aB", 20)
	cases := []struct {
		fl, pct, ih string
		wantFL      bool
		wantIH      string
	}{
		{"No", "", "-", false, ""},
		{"FALSE", "", "-", false, ""},
		{"-", "-", "-", false, ""},
		{"yes", "", hex40, true, strings.ToLower(hex40)},
		{"-", "100%", "-", true, ""},
		{"-", "100", "-", true, ""},
		{"-", "50", "-", false, ""},
		{"-", "1000", "-", false, ""},
		{"-", "0100", "-", false, ""},
		{"-", "100.0", "-", false, ""},
		{"-", "-", strings.Repeat("g", 40), false, ""},
		{"-", "-", strings.Repeat("a", 39), false, ""},
		{"-", "-", strings.Repeat("A", 32), false, strings.Repeat("a", 32)},
		{"-", "-", strings.Repeat("1", 32), false, ""},
	}
	for _, tc := range cases {
		rel, err := m.Match(Message{Channel: "#announce", Nick: "Bot", Text: "T " + tc.fl + " " + tc.pct + " " + tc.ih})
		if err != nil || rel == nil {
			t.Fatalf("%+v: %v", tc, err)
		}
		if rel.Freeleech != tc.wantFL || rel.InfoHash != tc.wantIH {
			t.Errorf("%+v: got freeleech=%v hash=%q", tc, rel.Freeleech, rel.InfoHash)
		}
	}
}

// Spec: freeleech false for no/false/0/-. Anything else, including "none",
// "n", "off" and "0%", counts as freeleech.
func TestAdvFreeleechNegativeSpellings(t *testing.T) {
	confirmedBug(t, "freeleech='None'/'n'/'off'/'0%'/'No ' variants are treated as true; only the exact words no,false,0,- are false (spec-literal, but a common false positive)")
	for _, v := range []string{"none", "n", "off", "0%", "null"} {
		if isFreeleech(v, "") {
			t.Errorf("%q is freeleech", v)
		}
	}
}

// A stored rule can make one 2000 byte message expensive: all optional
// lines are tried in turn and each may cost tens of milliseconds even with
// RE2. Expected: a per message budget (for example a cap on total repeat
// size across the rule, or a match deadline).
func TestAdvRuleCostPerMessage(t *testing.T) {
	confirmedBug(t, "no per-rule cost limit: 12 short patterns make one 2000 byte message cost about 0.7 s CPU (without -race) and compile memory is about 28 MB per 2000 byte pattern, about 340 MB per rule")
	r := advRule()
	r.Lines = nil
	for i := 0; i < 11; i++ {
		r.Lines = append(r.Lines, LinePattern{Pattern: `(?s)^(a|aa|aaa|aaaa){1000}[^a]`, Optional: true})
	}
	r.Lines = append(r.Lines, LinePattern{Pattern: `^(?P<title>x)$`})
	m := advMatcher(t, r)
	start := time.Now()
	m.Match(Message{Channel: "#announce", Nick: "Bot", Text: strings.Repeat("a", 2000)})
	d := time.Since(start)
	t.Logf("one hostile message cost %v", d)
	if d > 300*time.Millisecond {
		t.Fatalf("message cost %v", d)
	}
}
