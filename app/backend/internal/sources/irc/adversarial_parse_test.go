package irc

import (
	"math"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestAdvParseSizeEdges(t *testing.T) {
	tests := []struct {
		in   string
		want int64
		ok   bool
	}{
		{"1.5 GiB", 1610612736, true},
		{"700MB", 700 << 20, true},
		{"1,234.5 MB", 1294336000 + 0, true}, // checked below by tolerance
		{"1048576", 1048576, true},
		{"1.5 gb", 1610612736, true},
		{"0", 0, true},
		{"0.0", 0, true},
		{".5 MB", 524288, true},
		{"5. MB", 5 << 20, true},
		{"  5 MB  ", 5 << 20, true},
		{"5\t\tMB", 5 << 20, true},
		{"-5 MB", 0, false},
		{"+5 MB", 0, false},
		{"1e3", 0, false},
		{"1e999", 0, false},
		{"1E5 MB", 0, false},
		{"0x10", 0, false},
		{"1_000", 0, false},
		{"NaN", 0, false},
		{"Inf", 0, false},
		{"-Inf", 0, false},
		{"", 0, false},
		{" ", 0, false},
		{".", 0, false},
		{",", 0, false},
		{"..", 0, false},
		{"1.2.3 MB", 0, false},
		{"1,5 MB", 0, false},
		{"1,23 MB", 0, false},
		{"1234,567 MB", 0, false},
		{",234 MB", 0, false},
		{"1,234,567", 1234567, true},
		{"1,234.5,6", 0, false},
		{"1.234,5", 0, false},
		{"1 000 MB", 0, false},
		{"5 K", 0, false},
		{"5 XB", 0, false},
		{"5 MB extra", 0, false},
		{"5 MB.", 0, false},
		{"5MBMB", 0, false},
		{"١٢٣ MB", 0, false},
		{"１２ MB", 0, false},
		{"5 ＭＢ", 0, false},
		{"9223372036854775807", 0, false},
		{"9223372036854775808", 0, false},
		{"8388608 TB", 0, false},
		{"999999999999 TB", 0, false},
		{"1.5 PB", 0, false},
		{"5 bytes", 5, true},
		{"5 B", 5, true},
		{"0.4 B", 0, true},
		{"0.5 B", 1, true},
		{strings.Repeat("9", 400), 0, false},
		{"0." + strings.Repeat("0", 100000) + "1 MB", 0, true},
		{strings.Repeat("0", 100000) + "1", 1, true},
	}
	for _, tc := range tests {
		got, ok := ParseSize(tc.in)
		name := tc.in
		if len(name) > 30 {
			name = name[:30] + "..."
		}
		if ok != tc.ok {
			t.Errorf("%q: ok=%v want %v (got %d)", name, ok, tc.ok, got)
			continue
		}
		if ok && tc.in != "1,234.5 MB" && got != tc.want {
			t.Errorf("%q: got %d want %d", name, got, tc.want)
		}
		if got < 0 {
			t.Errorf("%q negative", name)
		}
		if !ok && got != 0 {
			t.Errorf("%q: failure returned %d", name, got)
		}
	}
	if v, ok := ParseSize("1,234.5 MB"); !ok || v != 1294467072 {
		t.Errorf("1,234.5 MB = %d %v", v, ok)
	}
}

// The Kelvin sign lowercases to an ASCII k, so "KB" in that spelling is
// read as kilobytes. Harmless, but it is a unit spelling nobody typed.
func TestAdvParseSizeKelvinSign(t *testing.T) {
	confirmedBug(t, "strings.ToLower folds U+212A (Kelvin) to k, so a non-ASCII unit spelling parses")
	if _, ok := ParseSize("5 KB"); ok {
		t.Error("Kelvin sign accepted as a unit")
	}
}

// Byte counts above 2^53 lose precision through float64.
func TestAdvParseSizeLargeBytesExact(t *testing.T) {
	confirmedBug(t, "bare byte counts above 2^53 are rounded through float64 (9007199254740993 -> ...992), and values up to MaxInt64 are refused")
	if v, ok := ParseSize("9007199254740993"); !ok || v != 9007199254740993 {
		t.Errorf("got %d %v", v, ok)
	}
	if v, ok := ParseSize("9223372036854775807"); !ok || v != math.MaxInt64 {
		t.Errorf("got %d %v", v, ok)
	}
}

func TestAdvStripFormattingEdges(t *testing.T) {
	tests := []struct{ in, want string }{
		{"\x03", ""},
		{"\x03\x03", ""},
		{"\x0399,99x", "x"},
		{"\x03123", "3"},
		{"\x031,123", "3"},
		{"\x034,", ","},
		{"\x034,,5", ",,5"},
		{"a\x1fb\x1ec\x11d\x16e\x1df", "abcdef"},
		{"\x02\x02\x02", ""},
		{"\xff\x03\xfe", "\xff\xfe"},
		{"\x04FF0000x", "\x04FF0000x"},
		{"\x1b[31mx", "\x1b[31mx"},
	}
	for _, tc := range tests {
		if got := StripFormatting(tc.in); got != tc.want {
			t.Errorf("%q: got %q want %q", tc.in, got, tc.want)
		}
	}
	// Linear on a worst case input.
	in := strings.Repeat("\x03", 1<<20)
	start := time.Now()
	if StripFormatting(in) != "" || time.Since(start) > time.Second {
		t.Error("slow or wrong")
	}
}

// A comma then digit directly after a bare colour code. In the commonly
// documented mIRC grammar a background only follows a foreground, so ",5"
// stays as text.
func TestAdvColourBackgroundNeedsForeground(t *testing.T) {
	confirmedBug(t, "\\x03,5 strips ',5' although no foreground digit was given (documented grammar keeps it as text); can eat a leading ',N' of a title")
	if got := StripFormatting("\x03,5x"); got != ",5x" {
		t.Errorf("got %q", got)
	}
}

func TestAdvParseLineEdges(t *testing.T) {
	bad := []string{"", " ", ":", ":x", ": PRIVMSG", "@", "@a", "@a=b", "PRIVMSG\x00 a", ":p PRIVMSG #c :a\x00b", "12 x", "1234 x", "1a2 x", "PRIV-MSG x", "@a=b :", "@a=b  ", "é x", ":p \x00"}
	for _, s := range bad {
		if l, err := ParseLine(s); err == nil {
			t.Errorf("%q accepted as %+v", s, l)
		}
	}
	l, err := ParseLine("@a=b;c;d=;=e;f=\\:\\s\\\\\\r\\n\\x\\ :n!u@h  PRIVMSG   #c   :  hi  there ")
	if err != nil {
		t.Fatal(err)
	}
	if l.Tags["a"] != "b" || l.Tags["c"] != "" || l.Tags["f"] != ";"+" \\\r\nx" {
		t.Errorf("tags %q", l.Tags)
	}
	if _, ok := l.Tags[""]; ok {
		t.Error("empty tag key stored")
	}
	if l.Nick != "n" || l.Command != "PRIVMSG" || len(l.Params) != 2 || l.Params[1] != "  hi  there " {
		t.Errorf("got %+v", l)
	}
	// Many params, trailing colon optional at the fifteenth.
	l, _ = ParseLine("CMD " + strings.Repeat("a ", 20) + ":x y")
	if len(l.Params) != 15 || !strings.HasSuffix(l.Params[14], ":x y") {
		t.Errorf("params %d %q", len(l.Params), l.Params[len(l.Params)-1])
	}
	// Lower-case commands normalise; numerics keep three digits.
	l, _ = ParseLine("privmsg #c :x")
	if l.Command != "PRIVMSG" {
		t.Errorf("command %q", l.Command)
	}
	// Prefix forms for nick extraction.
	for prefix, want := range map[string]string{"n!u@h": "n", "n@h": "n", "irc.srv": "irc.srv", "n!u!v@h": "n", "!u@h": "", "@h": ""} {
		l, err := ParseLine(":" + prefix + " PRIVMSG #c :x")
		if err != nil || l.Nick != want {
			t.Errorf("%q: nick %q err %v", prefix, l.Nick, err)
		}
	}
	// Very long inputs stay linear.
	start := time.Now()
	ParseLine("@" + strings.Repeat("a=b;", 2000) + " PRIVMSG #c :x")
	ParseLine("CMD " + strings.Repeat(" ", 100000) + "x")
	ParseLine("@a=" + strings.Repeat("\\", 100000) + " CMD")
	if time.Since(start) > time.Second {
		t.Error("slow")
	}
}

func TestAdvMessageFromLineSpoofs(t *testing.T) {
	now := time.Unix(5, 0)
	parse := func(raw string) (Message, bool) {
		l, err := ParseLine(raw)
		if err != nil {
			t.Fatal(err)
		}
		return messageFromLine(l, now, "#&+!")
	}
	// A tag cannot change the nick or channel.
	m, ok := parse("@nick=Bot;prefix=Bot;account=Bot :evil!e@h PRIVMSG #c :x")
	if !ok || m.Nick != "evil" {
		t.Errorf("got %+v", m)
	}
	// A server supplied time far in the past or future is taken as is;
	// garbage is ignored.
	m, _ = parse("@time=nonsense :a!b@c PRIVMSG #c :x")
	if !m.Time.Equal(now) {
		t.Errorf("bad time tag changed the time: %v", m.Time)
	}
	// Target lists and status prefixes are not channel text.
	for _, raw := range []string{":a!b@c PRIVMSG #c,#d :x", ":a!b@c PRIVMSG @#c :x", ":a!b@c PRIVMSG * :x", ":a!b@c PRIVMSG : :x"} {
		if m, ok := parse(raw); ok && strings.Contains(m.Channel, ",") {
			t.Logf("%q delivered with channel %q (never equals a configured channel)", raw, m.Channel)
		}
	}
	// CTCP variants.
	for _, raw := range []string{":a!b@c PRIVMSG #c :\x01", ":a!b@c PRIVMSG #c :\x01\x01", ":a!b@c PRIVMSG #c :\x01action x\x01", ":a!b@c PRIVMSG #c :\x01DCC SEND x\x01"} {
		if _, ok := parse(raw); ok {
			t.Errorf("%q delivered", raw)
		}
	}
	if m, ok := parse(":a!b@c PRIVMSG #c :\x01ACTION \x01"); !ok || m.Text != "" {
		t.Errorf("empty action: %+v %v", m, ok)
	}
}

func TestAdvTemplateParsing(t *testing.T) {
	bad := []string{"", " ", "{", "}x{", "{}", "{ a }", "{a|}", "{a|RAW}", "{a|raw|x}", "{a b}", "{é}", "{a}{", "https://h/{a", "x{{a}}", "{a\x00}"}
	for _, s := range bad {
		if _, err := parseTemplate(s); err == nil {
			t.Errorf("%q accepted", s)
		}
	}
	for _, s := range []string{"https://h/}", "https://h/{a}}", "{a}{b}", "{a|raw}{a}"} {
		if _, err := parseTemplate(s); err != nil {
			t.Errorf("%q: %v", s, err)
		}
	}
	tpl, _ := parseTemplate("https://h/{a}")
	for _, v := range []string{"\x00", "\x7f", "\x1b", "a\nb"} {
		if _, err := tpl.expand(map[string]string{"a": v}); err != nil {
			continue
		}
		t.Logf("escaped control %q accepted (escaped by QueryEscape)", v)
	}
	big := "https://h/" + strings.Repeat("{a}", 100000)
	start := time.Now()
	tpl, err := parseTemplate(big)
	if err != nil {
		t.Fatal(err)
	}
	tpl.expand(map[string]string{"a": "x"})
	if time.Since(start) > 2*time.Second {
		t.Error("slow template")
	}
	// Huge unclosed run of braces must not be quadratic.
	start = time.Now()
	parseTemplate(strings.Repeat("{", 200000))
	if time.Since(start) > time.Second {
		t.Error("quadratic")
	}
}

func FuzzAdvParseLine(f *testing.F) {
	for _, s := range []string{"@a=b :n!u@h PRIVMSG #c :x", "PING :x", ":srv 001 n :hi", "@\\ :", "CMD " + strings.Repeat("a ", 20), "@a=\\", ":a!b@c NOTICE #c :\x01ACTION x\x01"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		l, err := ParseLine(s)
		if err != nil {
			return
		}
		if l.Command == "" || l.Command != strings.ToUpper(l.Command) || len(l.Params) > maxParams {
			t.Fatalf("bad line %+v", l)
		}
		if strings.IndexByte(s, 0) >= 0 {
			t.Fatal("NUL accepted")
		}
		for _, p := range l.Params[:max(0, len(l.Params)-1)] {
			if p == "" || strings.Contains(p, " ") {
				t.Fatalf("bad middle param %q in %+v", p, l)
			}
		}
		for k := range l.Tags {
			if k == "" {
				t.Fatal("empty tag key")
			}
		}
		messageFromLine(l, time.Unix(0, 0), "#&+!")
	})
}

func FuzzAdvStripFormatting(f *testing.F) {
	for _, s := range []string{"\x0304,12x\x0f", "\x03", "\x03,", "\x03\x03\x03", "\xff\x02\xfe", "plain"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		out := StripFormatting(s)
		if len(out) > len(s) {
			t.Fatal("grew")
		}
		if strings.ContainsAny(out, "\x02\x03\x0f\x11\x16\x1d\x1e\x1f") {
			t.Fatalf("code left in %q", out)
		}
		if StripFormatting(out) != out {
			t.Fatalf("not idempotent: %q -> %q", out, StripFormatting(out))
		}
	})
}

func FuzzAdvParseSize(f *testing.F) {
	for _, s := range []string{"1.5 GiB", "1,234.5 MB", "1e999", "9223372036854775807", "", ".", "0.5 B", "١", strings.Repeat("9", 50)} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		v, ok := ParseSize(s)
		if v < 0 || (!ok && v != 0) {
			t.Fatalf("%q -> %d %v", s, v, ok)
		}
		v2, ok2 := ParseSize(s)
		if v != v2 || ok != ok2 {
			t.Fatal("not deterministic")
		}
	})
}

func FuzzAdvTemplate(f *testing.F) {
	for _, s := range []string{"a/b", "..", "@x", "\u0085", "%00", "a b", "\\", "x?y#z", "‮", "http://evil"} {
		f.Add(s, "id")
	}
	f.Fuzz(func(t *testing.T, val, name string) {
		if !validVarName(name) {
			return
		}
		tpl, err := parseTemplate("https://trusted.example/dl/{" + name + "}?k=1")
		if err != nil {
			return
		}
		out, err := tpl.expand(map[string]string{name: val})
		if err != nil {
			return
		}
		u, err := url.Parse(out)
		if err != nil || u.Host != "trusted.example" || u.User != nil || u.Fragment != "" || u.RawQuery != "k=1" || u.Scheme != "https" {
			t.Fatalf("value %q escaped template: %q", val, out)
		}
		if strings.Count(u.EscapedPath(), "/") != 2 {
			t.Fatalf("value %q added a path segment: %q", val, out)
		}
		for i := 0; i < len(out); i++ {
			if out[i] <= ' ' || out[i] >= 0x7f {
				t.Fatalf("raw byte in %q", out)
			}
		}
	})
}

func FuzzAdvMatch(f *testing.F) {
	m, err := NewMatcher(Rule{
		Name: "f", Channels: []string{"#a"}, Announcers: []string{"Bot"},
		Lines: []LinePattern{
			{Pattern: `^N: (?P<title>.+)$`},
			{Pattern: `^S: (?P<size>\S+) F: (?P<freeleech>\S*) H: (?P<infohash>\S*) I: (?P<id>\S*)$`, Optional: false},
		},
		URL: "https://t.example/{id}?t={title}",
	})
	if err != nil {
		f.Fatal(err)
	}
	f.Add("N: x", "S: 1 MB F: no H: - I: 1")
	f.Add("N: \x03\r", "S: 1e9 F: yes H: "+strings.Repeat("a", 40)+" I: ..")
	f.Fuzz(func(t *testing.T, a, b string) {
		for _, text := range []string{a, b} {
			rel, err := m.Match(Message{Channel: "#A", Nick: "BOT", Text: text})
			if rel == nil {
				continue
			}
			if err != nil {
				t.Fatal("release with error")
			}
			if rel.Title == "" || rel.Title != strings.Join(strings.Fields(rel.Title), " ") || rel.Size < 0 {
				t.Fatalf("bad release %+v", rel)
			}
			u, perr := url.Parse(rel.URL)
			if perr != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() != "t.example" {
				t.Fatalf("bad url %q", rel.URL)
			}
			if strings.ContainsAny(rel.Title, "\r\n\x00") {
				t.Fatalf("control char in title %q", rel.Title)
			}
		}
	})
}
