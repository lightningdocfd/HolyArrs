package irc

import (
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time          { return c.t }
func (c *fakeClock) advance(d time.Duration) { c.t = c.t.Add(d) }

func newTestMatcher(t *testing.T, r Rule, clk *fakeClock) *Matcher {
	t.Helper()
	m, err := NewMatcher(r, WithClock(clk.now))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func msg(nick, text string) Message {
	return Message{Channel: "#announce", Nick: nick, Text: text}
}

func TestMatchSingleLine(t *testing.T) {
	clk := &fakeClock{t: time.Unix(1000, 0)}
	m := newTestMatcher(t, baseRule(), clk)
	rel, err := m.Match(msg("Bot", "\x02New:\x02 Some  Show S01E01 1080p [1.5 GiB] id=77"))
	if err != nil || rel == nil {
		t.Fatalf("got %v, %v", rel, err)
	}
	// The bold code swallowed nothing: the pattern wants "New: " then text.
	if rel.Title != "Some Show S01E01 1080p" || rel.Size != 1610612736 || rel.SizeBad {
		t.Fatalf("bad release %+v", rel)
	}
	if rel.URL != "https://t.example/dl/77.torrent" || rel.Rule != "t1" || rel.Announcer != "Bot" {
		t.Fatalf("bad release %+v", rel)
	}
}

func TestMatchGate(t *testing.T) {
	clk := &fakeClock{t: time.Unix(1000, 0)}
	m := newTestMatcher(t, baseRule(), clk)
	good := "New: X [1 MB] id=1"
	tests := []struct {
		name string
		m    Message
		ok   bool
	}{
		{"match", msg("Bot", good), true},
		{"announcer case mapped", msg("bOT", good), true},
		{"channel case mapped", Message{Channel: "#ANNOUNCE", Nick: "Bot", Text: good}, true},
		{"other announcer", msg("Other", good), false},
		{"announcer substring", msg("Bot2", good), false},
		{"announcer prefix of ours", msg("Bo", good), false},
		{"other channel", Message{Channel: "#other", Nick: "Bot", Text: good}, false},
		{"channel substring", Message{Channel: "#announce2", Nick: "Bot", Text: good}, false},
		{"no pattern match", msg("Bot", "hello"), false},
		{"over 2000 bytes dropped", msg("Bot", "New: "+strings.Repeat("x", 2000)+" [1 MB] id=1"), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rel, err := m.Match(tc.m)
			if err != nil {
				t.Fatal(err)
			}
			if (rel != nil) != tc.ok {
				t.Fatalf("got %+v", rel)
			}
		})
	}
}

func TestMatchCaseMappingBrackets(t *testing.T) {
	r := baseRule()
	r.Announcers = []string{"Bot[1]"}
	clk := &fakeClock{t: time.Unix(1000, 0)}
	m := newTestMatcher(t, r, clk)
	if rel, _ := m.Match(msg("bot{1}", "New: X [1 MB] id=1")); rel == nil {
		t.Fatal("rfc1459 folding should match")
	}
	m.SetCaseMapping(CaseASCII)
	if rel, _ := m.Match(msg("bot{1}", "New: X [1 MB] id=1")); rel != nil {
		t.Fatal("ascii folding must not match")
	}
	if rel, _ := m.Match(msg("BOT[1]", "New: X [1 MB] id=1")); rel == nil {
		t.Fatal("ascii folding of letters should match")
	}
}

func multiRule() Rule {
	return Rule{
		Name: "multi", Channels: []string{"#announce"}, Announcers: []string{"BotA", "BotB"},
		Lines: []LinePattern{
			{Pattern: `^Name: (?P<title>.+)$`},
			{Pattern: `^Cat: (?P<category>.+) Free: (?P<freeleech>\S+)$`, Optional: true},
			{Pattern: `^Size: (?P<size>.+) Hash: (?P<infohash>\S+) Id: (?P<id>\d+)$`},
		},
		URL: "https://t.example/{id}",
	}
}

func TestMatchMultiline(t *testing.T) {
	const hash = "0123456789ABCDEF0123456789abcdef01234567"
	tests := []struct {
		name  string
		lines []string
		gaps  []time.Duration
		want  string // title or "" for no release
	}{
		{"all three", []string{"Name: Foo", "Cat: TV Free: yes", "Size: 1 GB Hash: " + hash + " Id: 5"}, nil, "Foo"},
		{"optional skipped", []string{"Name: Foo", "Size: 1 GB Hash: " + hash + " Id: 5"}, nil, "Foo"},
		{"junk between resets", []string{"Name: Foo", "chatter", "Size: 1 GB Hash: " + hash + " Id: 5"}, nil, ""},
		{"restart on new first line", []string{"Name: Old", "Name: New", "Size: 1 GB Hash: " + hash + " Id: 5"}, nil, "New"},
		{"timeout between lines", []string{"Name: Foo", "Size: 1 GB Hash: " + hash + " Id: 5"}, []time.Duration{0, 4 * time.Second}, ""},
		{"within timeout", []string{"Name: Foo", "Cat: TV Free: no", "Size: 1 GB Hash: " + hash + " Id: 5"}, []time.Duration{0, 2 * time.Second, 2 * time.Second}, "Foo"},
		{"last line first", []string{"Size: 1 GB Hash: " + hash + " Id: 5"}, nil, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			clk := &fakeClock{t: time.Unix(1000, 0)}
			m := newTestMatcher(t, multiRule(), clk)
			var got *Release
			for i, l := range tc.lines {
				if i < len(tc.gaps) {
					clk.advance(tc.gaps[i])
				}
				rel, err := m.Match(msg("BotA", l))
				if err != nil {
					t.Fatal(err)
				}
				if rel != nil {
					got = rel
				}
			}
			switch {
			case tc.want == "" && got != nil:
				t.Fatalf("unexpected release %+v", got)
			case tc.want != "" && (got == nil || got.Title != tc.want):
				t.Fatalf("got %+v want title %q", got, tc.want)
			}
		})
	}
}

func TestMatchMultilineFields(t *testing.T) {
	clk := &fakeClock{t: time.Unix(1000, 0)}
	m := newTestMatcher(t, multiRule(), clk)
	m.Match(msg("BotA", "Name: Foo"))
	m.Match(msg("BotA", "\x0304Cat: TV Free: yes\x03"))
	rel, err := m.Match(msg("BotA", "Size: 700MB Hash: 0123456789ABCDEF0123456789abcdef01234567 Id: 5"))
	if err != nil || rel == nil {
		t.Fatalf("got %v %v", rel, err)
	}
	if rel.Category != "TV" || !rel.Freeleech || rel.Size != 700000000 || rel.URL != "https://t.example/5" {
		t.Fatalf("bad release %+v", rel)
	}
	if rel.InfoHash != "0123456789abcdef0123456789abcdef01234567" {
		t.Fatalf("hash %q", rel.InfoHash)
	}
}

func TestMatchParallelAnnouncers(t *testing.T) {
	clk := &fakeClock{t: time.Unix(1000, 0)}
	m := newTestMatcher(t, multiRule(), clk)
	hash := strings.Repeat("a", 40)
	m.Match(msg("BotA", "Name: FromA"))
	m.Match(msg("BotB", "Name: FromB"))
	b, _ := m.Match(msg("BotB", "Size: 1 MB Hash: "+hash+" Id: 2"))
	a, _ := m.Match(msg("BotA", "Size: 1 MB Hash: "+hash+" Id: 1"))
	if a == nil || a.Title != "FromA" || a.URL != "https://t.example/1" {
		t.Fatalf("A got %+v", a)
	}
	if b == nil || b.Title != "FromB" || b.URL != "https://t.example/2" {
		t.Fatalf("B got %+v", b)
	}
	// Another channel from the same announcer keeps its own progress.
	m2 := newTestMatcher(t, func() Rule { r := multiRule(); r.Channels = []string{"#a", "#b"}; return r }(), clk)
	m2.Match(Message{Channel: "#a", Nick: "BotA", Text: "Name: InA"})
	if rel, _ := m2.Match(Message{Channel: "#b", Nick: "BotA", Text: "Size: 1 MB Hash: " + hash + " Id: 1"}); rel != nil {
		t.Fatalf("progress leaked across channels: %+v", rel)
	}
}

func TestMatchFirstNonEmptyWins(t *testing.T) {
	r := Rule{
		Name: "x", Channels: []string{"#announce"}, Announcers: []string{"Bot"}, URL: "https://t.example/{id}",
		Lines: []LinePattern{{Pattern: `^A (?P<title>\S+)(?: (?P<id>\S+))?$`}, {Pattern: `^B (?P<title>\S+) (?P<id>\S+)$`}},
	}
	clk := &fakeClock{t: time.Unix(1000, 0)}
	m := newTestMatcher(t, r, clk)
	m.Match(msg("Bot", "A first"))
	rel, err := m.Match(msg("Bot", "B second 9"))
	if err != nil || rel == nil || rel.Title != "first" || rel.URL != "https://t.example/9" {
		t.Fatalf("got %+v %v", rel, err)
	}
}

func TestMatchRejects(t *testing.T) {
	clk := &fakeClock{t: time.Unix(1000, 0)}
	r := baseRule()
	r.Lines[0].Pattern = `^(?P<title>.*?)\|(?P<size>.*?)\|(?P<id>.*?)\|(?P<host>.*)$`
	r.URL = "https://{host|raw}/dl/{id}"
	m := newTestMatcher(t, r, clk)
	tests := []struct{ name, text string }{
		{"empty title", " |1 MB|1|t.example"},
		{"url host from raw is empty", "T|1 MB|1|"},
		{"url with space", "T|1 MB|1|t.example/a b"},
		{"nul in variable", "T|1 MB|1\x00|t.example"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rel, err := m.Match(msg("Bot", tc.text))
			if rel != nil || !errors.Is(err, ErrRejected) {
				t.Fatalf("got %+v %v", rel, err)
			}
		})
	}
}

func TestMatchFields(t *testing.T) {
	clk := &fakeClock{t: time.Unix(1000, 0)}
	r := Rule{
		Name: "f", Channels: []string{"#announce"}, Announcers: []string{"Bot"}, URL: "https://t.example/{id}",
		Lines: []LinePattern{{Pattern: `^(?P<title>.+) \| (?P<sz>.*) \| (?P<id>\d+) \| (?P<fl>.*) \| (?P<pct>.*) \|\s*(?P<h>.*)$`}},
		Fields: map[string]string{
			"size": "sz", "freeleech": "fl", "freeleech_percent": "pct", "infohash": "h",
		},
	}
	m := newTestMatcher(t, r, clk)
	tests := []struct {
		name, line string
		size       int64
		bad, free  bool
		hash       string
	}{
		{"freeleech yes", "T | 1 MB | 1 | Yes |  | ", 1000000, false, true, ""},
		{"freeleech no", "T | 1 MB | 1 | No |  | ", 1000000, false, false, ""},
		{"freeleech dash", "T | 1 MB | 1 | - |  | ", 1000000, false, false, ""},
		{"freeleech zero", "T | 1 MB | 1 | 0 |  | ", 1000000, false, false, ""},
		{"freeleech false", "T | 1 MB | 1 | FALSE |  | ", 1000000, false, false, ""},
		{"freeleech empty", "T | 1 MB | 1 |  |  | ", 1000000, false, false, ""},
		{"percent 100", "T | 1 MB | 1 |  | 100% | ", 1000000, false, true, ""},
		{"percent 50", "T | 1 MB | 1 |  | 50 | ", 1000000, false, false, ""},
		{"bad size flagged", "T | lots | 1 |  |  | ", 0, true, false, ""},
		{"no size", "T |  | 1 |  |  | ", 0, false, false, ""},
		{"base32 hash", "T | 1 MB | 1 |  |  | ABCDEFGHIJKLMNOPQRSTUVWXYZ234567", 1000000, false, false, "00443214c74254b635cf84653a56d7c675be77df"},
		{"bad hash dropped", "T | 1 MB | 1 |  |  | not-a-hash", 1000000, false, false, ""},
		{"hex hash with bad digit", "T | 1 MB | 1 |  |  | " + strings.Repeat("g", 40), 1000000, false, false, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rel, err := m.Match(msg("Bot", tc.line))
			if err != nil || rel == nil {
				t.Fatalf("got %v %v", rel, err)
			}
			if rel.Size != tc.size || rel.SizeBad != tc.bad || rel.Freeleech != tc.free || rel.InfoHash != tc.hash {
				t.Fatalf("got %+v", rel)
			}
		})
	}
}

func TestMatchTextIsTrimmed(t *testing.T) {
	clk := &fakeClock{t: time.Unix(1000, 0)}
	m := newTestMatcher(t, baseRule(), clk)
	if rel, _ := m.Match(msg("Bot", "  \x02 New: X [1 MB] id=1  \x02 ")); rel == nil {
		t.Fatal("surrounding whitespace should not matter")
	}
}

func TestMatchURLEscapesTitleLikeValues(t *testing.T) {
	clk := &fakeClock{t: time.Unix(1000, 0)}
	r := baseRule()
	r.URL = "https://t.example/search?q={title}&id={id}"
	m := newTestMatcher(t, r, clk)
	rel, err := m.Match(msg("Bot", "New: a&id=999#x [1 MB] id=3"))
	if err != nil || rel == nil {
		t.Fatal(err)
	}
	if rel.URL != "https://t.example/search?q=a%26id%3D999%23x&id=3" {
		t.Fatalf("url %q", rel.URL)
	}
}

func FuzzMatch(f *testing.F) {
	for _, s := range []string{
		"", "New: X [1 MB] id=1", "\x02New:\x02 \x0304X\x03 [1,234.5 MB] id=9", "Name: Foo", "Cat: TV Free: yes",
		"Size: 1 GB Hash: " + strings.Repeat("a", 40) + " Id: 5", "Name: \x00", "Size: 99999999999999999999 TB Hash: x Id: 1",
		strings.Repeat("New: ", 400), "\x03,\x03,", "\xff\xfe",
	} {
		f.Add(s, true)
		f.Add(s, false)
	}
	clk := &fakeClock{t: time.Unix(1000, 0)}
	m1, _ := NewMatcher(baseRule(), WithClock(clk.now))
	m2, _ := NewMatcher(multiRule(), WithClock(clk.now))
	f.Fuzz(func(t *testing.T, text string, multi bool) {
		m := m1
		if multi {
			m = m2
		}
		clk.advance(100 * time.Millisecond)
		rel, err := m.Match(Message{Channel: "#announce", Nick: "BotA", Text: text})
		if err != nil && rel != nil {
			t.Fatal("both release and error")
		}
		if err == nil && rel == nil {
			return
		}
		if rel == nil {
			return
		}
		if rel.Title == "" || strings.ContainsAny(rel.URL, " \r\n\x00") || !strings.HasPrefix(rel.URL, "https://t.example/") || rel.Size < 0 {
			t.Fatalf("bad release %+v", rel)
		}
	})
}
