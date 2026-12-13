package irc

import (
	"encoding/json"
	"fmt"
	"math"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func adv2Msg(ch, nick, text string, kind MessageKind) Message {
	return Message{Channel: ch, Nick: nick, Text: text, Kind: kind}
}

// A NOTICE flood from the announcer does not touch a half read announce when
// notices are not accepted, and creates no state of its own.
func TestAdv2NoticeFloodLeavesProgressAlone(t *testing.T) {
	clk := &fakeClock{t: time.Unix(1, 0)}
	m := newTestMatcher(t, advMulti(), clk)
	m.Match(adv2Msg("#announce", "Bot", "Line one: Title", KindPrivmsg))
	for i := 0; i < 5000; i++ {
		m.Match(adv2Msg("#announce", "Bot", "Line two: 7", KindNotice))
		m.Match(adv2Msg("#announce", "Bot", fmt.Sprint("garbage ", i), KindNotice))
	}
	rel, err := m.Match(adv2Msg("#announce", "Bot", "Line two: 7", KindPrivmsg))
	if err != nil || rel == nil || rel.Title != "Title" {
		t.Fatalf("got %+v %v", rel, err)
	}
	if len(m.state) != 0 {
		t.Fatalf("%d states left", len(m.state))
	}
}

// With notices accepted PRIVMSG and NOTICE share one progress per announcer
// and channel, so an announce may continue across the two kinds, and a
// notice from another nick or channel does not mix in.
func TestAdv2AcceptNoticeSharesProgress(t *testing.T) {
	r := advMulti()
	r.AcceptNotice = true
	r.Announcers = []string{"Bot", "Bot2"}
	clk := &fakeClock{t: time.Unix(1, 0)}
	m := newTestMatcher(t, r, clk)
	m.Match(adv2Msg("#announce", "Bot", "Line one: A", KindPrivmsg))
	m.Match(adv2Msg("#announce", "Bot2", "Line one: B", KindNotice))
	rel, _ := m.Match(adv2Msg("#announce", "Bot", "Line two: 1", KindNotice))
	if rel == nil || rel.Title != "A" {
		t.Fatalf("got %+v", rel)
	}
	rel, _ = m.Match(adv2Msg("#announce", "Bot2", "Line two: 2", KindPrivmsg))
	if rel == nil || rel.Title != "B" {
		t.Fatalf("got %+v", rel)
	}
}

// Four interleaved announces (two announcers, two channels, mixed case),
// with noise in between, all complete with their own title.
func TestAdv2InterleavedStreams(t *testing.T) {
	r := advMulti()
	r.Channels = []string{"#a", "#b"}
	r.Announcers = []string{"BotA", "BotB"}
	clk := &fakeClock{t: time.Unix(1, 0)}
	m := newTestMatcher(t, r, clk)
	type stream struct{ ch, nick, title string }
	streams := []stream{{"#a", "BotA", "AA"}, {"#a", "BotB", "AB"}, {"#B", "boTA", "BA"}, {"#b", "BOTB", "BB"}}
	for _, s := range streams {
		m.Match(adv2Msg(s.ch, s.nick, "Line one: "+s.title, KindPrivmsg))
		clk.advance(50 * time.Millisecond)
		m.Match(adv2Msg("#a", "Stranger", "Line two: 9", KindPrivmsg))
		m.Match(adv2Msg(s.ch, s.nick, "hello", KindNotice))
	}
	got := map[string]bool{}
	for i := len(streams) - 1; i >= 0; i-- {
		s := streams[i]
		clk.advance(10 * time.Millisecond)
		rel, err := m.Match(adv2Msg(s.ch, s.nick, "Line two: "+fmt.Sprint(i), KindPrivmsg))
		if err != nil || rel == nil || rel.Title != s.title || !strings.HasSuffix(rel.URL, "/"+fmt.Sprint(i)) {
			t.Fatalf("stream %v: %+v %v", s, rel, err)
		}
		got[rel.Title] = true
	}
	if len(got) != 4 {
		t.Fatal("streams mixed")
	}
}

// 1M messages from 100k nicks: only nicks on the allowlist may leave state,
// so memory is bounded by the rule, not by traffic.
func TestAdv2MatcherStateBoundedUnderNickFlood(t *testing.T) {
	r := advMulti()
	r.Announcers = nil
	for i := 0; i < 1000; i++ {
		r.Announcers = append(r.Announcers, fmt.Sprint("ann", i))
	}
	clk := &fakeClock{t: time.Unix(1, 0)}
	m := newTestMatcher(t, r, clk)
	nicks := make([]string, 100000)
	for i := range nicks {
		nicks[i] = fmt.Sprint("ann", i) // the first 1000 are allowed
	}
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	for i := 0; i < 1000000; i++ {
		clk.advance(time.Millisecond)
		m.Match(adv2Msg("#announce", nicks[(i*7919)%len(nicks)], "Line one: x", KindPrivmsg))
	}
	if len(m.state) > 1000 {
		t.Fatalf("%d states for 1000 announcers", len(m.state))
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	if grown := int64(after.HeapAlloc) - int64(before.HeapAlloc); grown > 8<<20 {
		t.Fatalf("heap grew by %d bytes", grown)
	}
	// A second burst from nicks that are not allowed adds nothing.
	n := len(m.state)
	for i := 1000; i < 100000; i++ {
		m.Match(adv2Msg("#announce", nicks[i], "Line one: x", KindPrivmsg))
	}
	if len(m.state) != n {
		t.Fatal("state grew for nicks outside the rule")
	}
}

// A mapping set to the value it already has is not a change, and must not
// throw away a half read announce. EventCaseMapping is raised for every 005
// that carries CASEMAPPING, so integrators that call SetCaseMapping on each
// event would otherwise lose announces.
func TestAdv2SetCaseMappingSameValueKeepsProgress(t *testing.T) {
	knownBug(t, "SetCaseMapping rebuilds and drops all progress even when the mapping did not change")
	clk := &fakeClock{t: time.Unix(1, 0)}
	m := newTestMatcher(t, advMulti(), clk)
	m.Match(adv2Msg("#announce", "Bot", "Line one: T", KindPrivmsg))
	m.SetCaseMapping(CaseRFC1459)
	rel, _ := m.Match(adv2Msg("#announce", "Bot", "Line two: 1", KindPrivmsg))
	if rel == nil {
		t.Fatal("progress lost on a no-op mapping update")
	}
}

// SetCaseMapping racing with Match: single line announces are never lost
// to the race, and the race detector stays quiet.
func TestAdv2SetCaseMappingConcurrent(t *testing.T) {
	m, err := NewMatcher(advRule())
	if err != nil {
		t.Fatal(err)
	}
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		cms := []CaseMapping{CaseRFC1459, CaseASCII, CaseStrictRFC1459}
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
				m.SetCaseMapping(cms[i%3])
			}
		}
	}()
	var hits atomic.Int64
	var mw sync.WaitGroup
	for g := 0; g < 4; g++ {
		mw.Add(1)
		go func() {
			defer mw.Done()
			for i := 0; i < 2000; i++ {
				if rel, _ := m.Match(adv2Msg("#ANNOUNCE", "bot", "New: X [1 MB] id=1", KindPrivmsg)); rel != nil {
					hits.Add(1)
				}
			}
		}()
	}
	mw.Wait()
	close(stop)
	wg.Wait()
	if hits.Load() != 8000 {
		t.Fatalf("%d of 8000 announces matched", hits.Load())
	}
}

// The mapping announced after the matcher was built decides equality from
// then on: [Bot] and {bot} are one nick under rfc1459 only.
func TestAdv2CaseMappingAppliesToLaterMessages(t *testing.T) {
	r := advRule()
	r.Announcers = []string{"[Bot]"}
	m := advMatcher(t, r)
	line := "New: X [1 MB] id=1"
	if rel, _ := m.Match(adv2Msg("#announce", "{bot}", line, KindPrivmsg)); rel == nil {
		t.Fatal("rfc1459 default should fold [ and {")
	}
	m.SetCaseMapping(CaseASCII)
	if rel, _ := m.Match(adv2Msg("#announce", "{bot}", line, KindPrivmsg)); rel != nil {
		t.Fatal("ascii mapping must not fold [ and {")
	}
	if rel, _ := m.Match(adv2Msg("#announce", "[BOT]", line, KindPrivmsg)); rel == nil {
		t.Fatal("ascii mapping still folds letters")
	}
}

// A huge multiline_timeout_ms wraps around in the Duration product, giving
// a zero or negative timeout, so a two line announce can never complete.
func TestAdv2HugeMultilineTimeout(t *testing.T) {
	knownBug(t, "multiline_timeout_ms is multiplied into a Duration without a bound; 1<<60 gives 0 and MaxInt64 gives -1ms")
	for _, ms := range []int{1 << 60, math.MaxInt64, 9300000000000, 1 << 55} {
		r := advMulti()
		r.MultilineTimeoutMS = ms
		clk := &fakeClock{t: time.Unix(1, 0)}
		m, err := NewMatcher(r, WithClock(clk.now))
		if err != nil {
			continue // refusing the rule is as good as clamping it
		}
		m.Match(adv2Msg("#announce", "Bot", "Line one: T", KindPrivmsg))
		clk.advance(time.Millisecond)
		if rel, _ := m.Match(adv2Msg("#announce", "Bot", "Line two: 1", KindPrivmsg)); rel == nil {
			t.Errorf("timeout %d ms: announce 1 ms apart did not complete", ms)
		}
	}
}

func TestAdv2NegativeAndZeroMultilineTimeoutUseDefault(t *testing.T) {
	for _, ms := range []int{0, -1, math.MinInt64} {
		r := advMulti()
		r.MultilineTimeoutMS = ms
		clk := &fakeClock{t: time.Unix(1, 0)}
		m := newTestMatcher(t, r, clk)
		m.Match(adv2Msg("#announce", "Bot", "Line one: T", KindPrivmsg))
		clk.advance(2900 * time.Millisecond)
		if rel, _ := m.Match(adv2Msg("#announce", "Bot", "Line two: 1", KindPrivmsg)); rel == nil {
			t.Errorf("ms=%d: default timeout not applied", ms)
		}
	}
}

// Hostile and odd JSON for a rule.
func TestAdv2RuleJSON(t *testing.T) {
	base := `"channels":["#a"],"announcers":["Bot"],"url":"https://t.example/{id}"`
	lines := `"lines":[{"pattern":"^(?P<title>[a-z]+) (?P<id>[0-9]+)$"}]`
	ok := []string{
		`{"name":"n",` + base + `,` + lines + `}`,
		`{"name":"x","name":"n",` + base + `,` + lines + `}`,                                // duplicate key, last wins
		`{"name":"n","surprise":{"deep":[1,2,3]},` + base + `,` + lines + `}`,               // unknown field
		`{"name":"n",` + base + `,` + lines + `,"fields":null,"multiline_timeout_ms":null}`, // nulls
		`{"name":null,` + base + `,` + lines + `}`,
	}
	for _, js := range ok {
		var r Rule
		if err := json.Unmarshal([]byte(js), &r); err != nil {
			t.Errorf("%s: %v", js, err)
			continue
		}
		m, err := NewMatcher(r)
		if err != nil {
			t.Errorf("%s: %v", js, err)
			continue
		}
		if rel, _ := m.Match(adv2Msg("#a", "Bot", "hello 5", KindPrivmsg)); rel == nil || rel.URL != "https://t.example/5" {
			t.Errorf("%s: got %+v", js, rel)
		}
	}
	bad := []string{
		`{"channels":null,"announcers":null,"lines":null,"url":"https://t/{id}"}`,
		`{` + base + `,"lines":[null]}`,
		`{` + base + `,"lines":[{"pattern":null}]}`,
		`{"channels":[null],"announcers":["Bot"],"url":"https://t/{id}",` + lines + `}`,
		`{"channels":["#a"],"announcers":[null],"url":"https://t/{id}",` + lines + `}`,
		`{` + base + `,"lines":[{"pattern":"^(?P<title>a)(?P<id>b)$"}],"fields":{"title":null}}`,
	}
	for _, js := range bad {
		var r Rule
		if err := json.Unmarshal([]byte(js), &r); err != nil {
			continue
		}
		if m, err := NewMatcher(r); err == nil {
			// A rule that loads must at least not match a null-built line.
			if rel, _ := m.Match(adv2Msg("#a", "Bot", "hello 5", KindPrivmsg)); rel != nil {
				t.Errorf("%s: odd rule accepted and matched %+v", js, rel)
			}
		}
	}
	for _, js := range []string{`{"lines":"x"}`, `{"multiline_timeout_ms":1e400}`, `{"accept_notice":"yes"}`, `[1]`} {
		var r Rule
		if json.Unmarshal([]byte(js), &r) == nil && js != `{"accept_notice":"yes"}` {
			t.Errorf("%s decoded", js)
		}
	}
}

// Round trip: marshalling and loading a rule gives a matcher that behaves
// the same, including the flags that are omitted when empty.
func TestAdv2RuleRoundTrip(t *testing.T) {
	r := advMulti()
	r.AcceptNotice = true
	r.MultilineTimeoutMS = 1234
	r.Fields = map[string]string{"size": "sz"}
	r.Lines = append(r.Lines, LinePattern{Pattern: `^(?P<sz>\d+ MB)$`, Optional: true})
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var back Rule
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	again, _ := json.Marshal(back)
	if string(raw) != string(again) {
		t.Fatalf("not stable:\n%s\n%s", raw, again)
	}
	if !back.AcceptNotice || back.MultilineTimeoutMS != 1234 || len(back.Lines) != 3 || !back.Lines[2].Optional || back.Fields["size"] != "sz" {
		t.Fatalf("lost fields: %+v", back)
	}
}

// A rule with very many channels and announcers loads and matches quickly.
func TestAdv2HugeRuleArrays(t *testing.T) {
	r := advRule()
	r.Channels = nil
	r.Announcers = nil
	for i := 0; i < 200000; i++ {
		r.Channels = append(r.Channels, fmt.Sprint("#c", i))
		r.Announcers = append(r.Announcers, fmt.Sprint("n", i))
	}
	r.Channels = append(r.Channels, "#announce")
	r.Announcers = append(r.Announcers, "Bot")
	start := time.Now()
	m, err := NewMatcher(r)
	if err != nil {
		t.Fatal(err)
	}
	if rel, _ := m.Match(adv2Msg("#announce", "Bot", "New: X [1 MB] id=1", KindPrivmsg)); rel == nil {
		t.Fatal("no match")
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("took %v", d)
	}
	r.Lines = make([]LinePattern, 1000000)
	if _, err := NewMatcher(r); err == nil {
		t.Fatal("a million lines accepted")
	}
}

// Cost limit: whatever a rule says, a worst case 2000 byte message costs a
// bounded amount per line and per rule.
func TestAdv2RuleCostBypasses(t *testing.T) {
	deep := strings.Repeat("(?:", 900) + "a" + strings.Repeat(")", 900)
	pats := map[string]string{
		"nested repeats":      `(?:(?:(?:a{10}){10}){10})`,
		"nested star":         `((((a*)*)*)*)*`,
		"repeat of class":     `[\p{L}\p{N}\p{M}]{1000}`,
		"unicode fold":        `(?i)(?:\pL){900}`,
		"many alternatives":   "(?:" + strings.Repeat("ab|", 600) + "c)",
		"many captures":       strings.Repeat("(a*)", 120),
		"empty captures":      strings.Repeat("()", 900),
		"deep nesting":        deep,
		"nested counted":      `(?:(?:a{1,30}){1,30}){1,30}`,
		"greedy dots":         strings.Repeat(".*", 400),
		"alt of repeats":      `(?:a{1,500}|b{1,500}|c{1,500})`,
		"huge counted range":  `a{0,1000}`,
		"repeat over capture": `(a{1,1000}){1,1}`,
	}
	text := strings.Repeat("a", 1999) + "b"
	for name, p := range pats {
		t.Run(name, func(t *testing.T) {
			r := Rule{Name: "c", Channels: []string{"#a"}, Announcers: []string{"b"},
				Lines: []LinePattern{{Pattern: "(?P<title>x)?" + p + "c"}}, URL: "https://x/{title}"}
			m, err := NewMatcher(r)
			if err != nil {
				return
			}
			start := time.Now()
			m.Match(adv2Msg("#a", "b", text, KindPrivmsg))
			if d := time.Since(start); d > 150*slowdown*time.Millisecond {
				t.Fatalf("one line took %v", d)
			}
		})
	}
	// Eight heavy optional lines, so every message tries all of them.
	heavy := "(?P<title>x)?" + strings.Repeat("(a*)", 120) + "c"
	r := Rule{Name: "c", Channels: []string{"#a"}, Announcers: []string{"b"}, URL: "https://x/{title}"}
	for i := 0; i < 8; i++ {
		r.Lines = append(r.Lines, LinePattern{Pattern: heavy, Optional: i < 7})
	}
	m, err := NewMatcher(r)
	if err != nil {
		return
	}
	start := time.Now()
	m.Match(adv2Msg("#a", "b", text, KindPrivmsg))
	if d := time.Since(start); d > 500*slowdown*time.Millisecond {
		t.Fatalf("one message cost %v across the rule", d)
	}
}

// Freeleech: the allowlist is by whole value; look-alikes do not count and
// the `!` spelling is only the one listed.
func TestAdv2FreeleechSpellings(t *testing.T) {
	yes := []string{"Freeleech!", "FREELEECH!", "  VIP\t", "\u2605"}
	no := []string{"freeleech !", "!freeleech", "free leech", "FL\u200b", "yes!", "100.0", "100%%", "+100", "\uff10", "\u2606", "x100%"}
	for _, v := range no {
		if isFreeleech(v, "") {
			t.Errorf("%q counted as freeleech", v)
		}
	}
	for _, v := range yes {
		if !isFreeleech(v, "") {
			t.Errorf("%q not counted as freeleech", v)
		}
	}
	// The percent field wins over a negative flag, and the flag over a
	// partial percent.
	if !isFreeleech("no", "100%") || !isFreeleech("fl", "50%") || isFreeleech("neutral", "50%") {
		t.Error("flag and percent combination changed")
	}
}
