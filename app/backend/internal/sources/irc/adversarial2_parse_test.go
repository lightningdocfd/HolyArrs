package irc

import (
	"encoding/json"
	"math"
	"math/big"
	"math/rand/v2"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// refSizeUnits is written from the behaviour spec, not from the code.
var refSizeUnits = map[string]int64{
	"": 1, "b": 1, "byte": 1, "bytes": 1,
	"k": 1000, "kb": 1000, "m": 1000000, "mb": 1000000,
	"g": 1000000000, "gb": 1000000000, "t": 1000000000000, "tb": 1000000000000,
	"pb":  1000000000000000,
	"kib": 1024, "mib": 1024 * 1024, "gib": 1024 * 1024 * 1024,
	"tib": 1024 * 1024 * 1024 * 1024, "pib": 1024 * 1024 * 1024 * 1024 * 1024,
}

var (
	refHead      = regexp.MustCompile(`(?s)^([0-9.,]*)(.*)$`)
	refPlain     = regexp.MustCompile(`^([0-9]*)(?:\.([0-9]*))?$`)
	refThousands = regexp.MustCompile(`^[0-9]{1,3}(?:,[0-9]{3})+(?:\.[0-9]*)?$`)
	refDecComma  = regexp.MustCompile(`^[0-9]+,[0-9]{1,2}$`)
)

// refParseSize reads a size with integer arithmetic only.
func refParseSize(s string) (int64, bool) {
	s = strings.TrimSpace(s)
	m := refHead.FindStringSubmatch(s)
	num, rest := m[1], m[2]
	if num == "" {
		return 0, false
	}
	var unit strings.Builder
	for _, r := range strings.TrimSpace(rest) {
		if r >= 'A' && r <= 'Z' {
			r += 'a' - 'A'
		}
		unit.WriteRune(r)
	}
	mult, ok := refSizeUnits[unit.String()]
	if !ok {
		return 0, false
	}
	switch {
	case refDecComma.MatchString(num):
		num = strings.Replace(num, ",", ".", 1)
	case refThousands.MatchString(num):
		num = strings.ReplaceAll(num, ",", "")
	case strings.Contains(num, ","):
		return 0, false
	}
	pm := refPlain.FindStringSubmatch(num)
	if pm == nil || (pm[1] == "" && pm[2] == "") {
		return 0, false
	}
	digits := pm[1] + pm[2]
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(len(pm[2]))), nil)
	n, _ := new(big.Int).SetString(digits, 10)
	n.Mul(n, big.NewInt(mult))
	// Round half up in integer arithmetic: floor((2n + scale) / (2 scale)).
	n.Lsh(n, 1)
	n.Add(n, scale)
	n.Div(n, new(big.Int).Lsh(scale, 1))
	if !n.IsInt64() {
		return math.MaxInt64, true
	}
	return n.Int64(), true
}

func randDigits(r *rand.Rand, lo, hi int) string {
	n := lo + r.IntN(hi-lo+1)
	b := make([]byte, n)
	for i := range b {
		b[i] = byte('0' + r.IntN(10))
	}
	return string(b)
}

func randSizeText(r *rand.Rand) string {
	var num string
	switch r.IntN(9) {
	case 0:
		num = randDigits(r, 1, 20)
	case 1:
		num = randDigits(r, 1, 6) + "." + randDigits(r, 1, 6)
	case 2:
		num = randDigits(r, 1, 3)
		for i := r.IntN(3) + 1; i > 0; i-- {
			num += "," + randDigits(r, 3, 3)
		}
		if r.IntN(2) == 0 {
			num += "." + randDigits(r, 1, 3)
		}
	case 3:
		num = randDigits(r, 1, 4) + "," + randDigits(r, 1, 3)
	case 4:
		num = randDigits(r, 1, 3) + "," + randDigits(r, 1, 2) + "," + randDigits(r, 1, 3)
	case 5:
		num = randDigits(r, 1, 3) + "." + randDigits(r, 1, 2) + "," + randDigits(r, 1, 2)
	case 6:
		num = randDigits(r, 1, 3) + "," + randDigits(r, 3, 3) + "." + randDigits(r, 1, 2) + "." + randDigits(r, 1, 2)
	case 7:
		num = []string{".5", "5.", ",5", "1,,000", "1,000,", "", ".", ","}[r.IntN(8)]
	default:
		num = randDigits(r, 15, 30)
	}
	units := []string{"", "B", "b", "KB", "kb", "Kb", "K", "k", "MB", "mB", "M", "GB", "G", "g", "TB", "T", "PB", "P", "KiB", "kib", "MiB", "GiB", "TiB", "PiB", "EB", "bytes", "Byte", "KBytes", "Mbit", "x"}
	sp := []string{"", " ", "  ", "\t"}
	return sp[r.IntN(len(sp))] + num + sp[r.IntN(len(sp))] + units[r.IntN(len(units))] + sp[r.IntN(len(sp))]
}

func TestAdv2ParseSizeDifferential(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for i := 0; i < 200000; i++ {
		s := randSizeText(r)
		gv, gok := ParseSize(s)
		wv, wok := refParseSize(s)
		if gv != wv || gok != wok {
			t.Fatalf("%q: ParseSize=(%d,%v) reference=(%d,%v)", s, gv, gok, wv, wok)
		}
	}
}

func FuzzAdv2ParseSizeDiff(f *testing.F) {
	for _, s := range []string{"1.5 GiB", "1,5 GB", "1,5,5 GB", "1.5,5", "1 000 MB", "0.5 B", "9999999999999999999 PB", ".5 GB", "5. GB", "1,234.5 MB", "12,34", "\u212a", "1 K"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > 4000 {
			return
		}
		gv, gok := ParseSize(s)
		wv, wok := refParseSize(s)
		if gv != wv || gok != wok {
			t.Fatalf("%q: ParseSize=(%d,%v) reference=(%d,%v)", s, gv, gok, wv, wok)
		}
		if gv < 0 {
			t.Fatalf("%q: negative size %d", s, gv)
		}
	})
}

// Specific hostile size texts. A text may be refused, but must never be
// read as a different number than it says.
func TestAdv2ParseSizeHostile(t *testing.T) {
	refused := []string{
		"1,5,5 GB", "1.5,5 GB", "1,5.5 GB", ",5 GB", "1,,000 MB", "1,2345 MB", "12345,678 MB",
		"-5 MB", "+5 MB", "- 5 MB", "1e3 MB", "1E3", "1.5e3 GB", "0x10 MB", "1_000 MB", "1/2 GB", "NaN", "Inf", "0b101",
		"\u0663 MB", "\uff11\uff12 MB", "1\u066b5 GB", "1\u202f000 MB", "1 000 MB", "1\t000 MB",
		"5 MB free", "5 MBB", "5 M B", "5 \u212aB", "5 \u0131B", "5MB\x00", "\x005MB", "5 EB", "5 P", "5 ZB", "1.5.5 GB", "1..5 GB",
		"", " ", "GB", ". GB", ", GB", "MB 5",
	}
	for _, s := range refused {
		if v, ok := ParseSize(s); ok {
			t.Errorf("%q read as %d", s, v)
		}
	}
	want := map[string]int64{
		"1,5 GB": 1500000000, "1,50 GB": 1500000000, "1,500 GB": 1500000000000, "1,234.5 MB": 1234500000,
		"1.5 GiB": 1610612736, "1 K": 1000, "1 k": 1000, "3 kib": 3072, "0.5 B": 1, "0.4 B": 0, "2.5 B": 3,
		"1 PB": 1000000000000000, "1 PiB": 1 << 50, "00012 MB": 12000000, "5\u00a0GB": 5000000000,
	}
	for s, w := range want {
		if v, ok := ParseSize(s); !ok || v != w {
			t.Errorf("%q: got (%d,%v) want %d", s, v, ok, w)
		}
	}
	// Saturation and big inputs finish quickly.
	start := time.Now()
	for _, s := range []string{strings.Repeat("9", 100000) + " PB", "0." + strings.Repeat("0", 100000) + "1 MB", strings.Repeat("9", 100000) + "." + strings.Repeat("9", 100000)} {
		ParseSize(s)
	}
	if d := time.Since(start); d > 2*time.Second*slowdown {
		t.Fatalf("long digit strings took %v", d)
	}
	if v, ok := ParseSize(strings.Repeat("9", 5000) + " PB"); !ok || v != math.MaxInt64 {
		t.Fatalf("saturation: %d %v", v, ok)
	}
}

// StripFormatting: idempotent, leaves no format byte, never grows, and the
// result is the input with some bytes removed.
func checkStrip(t *testing.T, s string) {
	t.Helper()
	once := StripFormatting(s)
	if twice := StripFormatting(once); twice != once {
		t.Fatalf("not idempotent: %q -> %q -> %q", s, once, twice)
	}
	for i := 0; i < len(once); i++ {
		if isFormatByte(once[i]) {
			t.Fatalf("format byte left in %q (from %q)", once, s)
		}
	}
	if len(once) > len(s) {
		t.Fatalf("grew: %q -> %q", s, once)
	}
	j := 0
	for i := 0; i < len(s) && j < len(once); i++ {
		if s[i] == once[j] {
			j++
		}
	}
	if j != len(once) {
		t.Fatalf("%q is not a subsequence of %q", once, s)
	}
	if utf8.ValidString(s) && !utf8.ValidString(once) {
		// Only bytes below 0x20 and digits and commas are removed, which are
		// single byte characters, so valid text stays valid.
		t.Fatalf("valid UTF-8 became invalid: %q -> %q", s, once)
	}
}

func TestAdv2StripFormattingProperties(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	alphabet := []string{"\x02", "\x03", "\x0f", "\x11", "\x16", "\x1d", "\x1e", "\x1f", "0", "1", "5", "9", ",", " ", "a", "\u00e9", "\u2603", "\x00", "\x1b", "\x7f", "\n"}
	for i := 0; i < 100000; i++ {
		var b strings.Builder
		for n := r.IntN(14); n > 0; n-- {
			b.WriteString(alphabet[r.IntN(len(alphabet))])
		}
		checkStrip(t, b.String())
	}
}

func FuzzAdv2StripFormatting(f *testing.F) {
	for _, s := range []string{"\x0304,05text", "\x03,5", "\x03\x033,4x", "\x031,\x02", "plain", "\x03123,456", "\x0f\x0f", "\xff\x03\xfe1"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) { checkStrip(t, s) })
}

// Template output never carries a byte the protocol or a URL parser would
// treat as a separator, whatever goes into the holes, and the values stay
// where the template put them.
func checkTemplate(t *testing.T, v, w string) {
	t.Helper()
	tpl, err := parseTemplate("https://dl.example/p/{v}?k={w}&x=1")
	if err != nil {
		t.Fatal(err)
	}
	out, err := tpl.expand(map[string]string{"v": v, "w": w})
	if err != nil {
		return
	}
	for i := 0; i < len(out); i++ {
		if out[i] <= ' ' || out[i] == 0x7f || out[i] >= 0x80 {
			t.Fatalf("byte %#x in %q (from %q, %q)", out[i], out, v, w)
		}
	}
	u, err := url.Parse(out)
	if err != nil {
		t.Fatalf("%q: %v", out, err)
	}
	if u.Scheme != "https" || u.Host != "dl.example" || u.User != nil || u.Fragment != "" || u.Opaque != "" {
		t.Fatalf("%q escaped the template (from %q, %q)", out, v, w)
	}
	if v != "." && v != ".." && u.Path != "/p/"+v {
		t.Fatalf("path %q does not carry %q", u.Path, v)
	}
	q := u.Query()
	if q.Get("k") != w || q.Get("x") != "1" || len(q) != 2 {
		t.Fatalf("query %q does not carry %q", u.RawQuery, w)
	}
}

func TestAdv2TemplateProperties(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	alphabet := []string{"a", "Z", "0", " ", "/", "?", "#", "&", "=", "%", "%2F", "%00", "..", ".", "@", ":", "\\", "\r", "\n", "\x00", "\t", "\u00e9", "\u2028", "\u200b", "\ufeff", "\u202e", "+", ";", "\x7f", "\xff", "{", "}", "|raw"}
	for i := 0; i < 100000; i++ {
		var a, b strings.Builder
		for n := r.IntN(8); n > 0; n-- {
			a.WriteString(alphabet[r.IntN(len(alphabet))])
		}
		for n := r.IntN(8); n > 0; n-- {
			b.WriteString(alphabet[r.IntN(len(alphabet))])
		}
		checkTemplate(t, a.String(), b.String())
	}
}

func FuzzAdv2TemplateProperties(f *testing.F) {
	for _, s := range []string{"a b", "../x", "%0d%0a", "x#y", "\u2028", "@evil.com", "..", "a/b?c=d"} {
		f.Add(s, s)
	}
	f.Fuzz(func(t *testing.T, v, w string) { checkTemplate(t, v, w) })
}

// A raw hole may carry an address, but never a space or control character.
func TestAdv2TemplateRawNeverHasSeparators(t *testing.T) {
	tpl, err := parseTemplate("{u|raw}")
	if err != nil {
		t.Fatal(err)
	}
	r := rand.New(rand.NewPCG(7, 8))
	alphabet := []string{"https://h.example/", "a", " ", "\t", "\r", "\n", "\x00", "\u00a0", "\u2028", "\u3000", "\u200b", "\x85", "%20", "?", "#"}
	for i := 0; i < 100000; i++ {
		var b strings.Builder
		for n := r.IntN(8) + 1; n > 0; n-- {
			b.WriteString(alphabet[r.IntN(len(alphabet))])
		}
		out, err := tpl.expand(map[string]string{"u": b.String()})
		if err != nil {
			continue
		}
		for i := 0; i < len(out); i++ {
			if out[i] <= ' ' || out[i] == 0x7f {
				t.Fatalf("%q from %q", out, b.String())
			}
		}
		if strings.ContainsAny(out, "\u00a0\u2028\u2029\u3000\u200b\u0085") {
			t.Fatalf("invisible character survived in %q", out)
		}
	}
}

// Arbitrary JSON into a Rule must never panic or hang, and a rule that loads
// must survive a message.
func FuzzAdv2RuleJSON(f *testing.F) {
	f.Add(`{"name":"n","channels":["#a"],"announcers":["b"],"lines":[{"pattern":"(?P<title>.+)"}],"url":"https://x/{title}"}`)
	f.Add(`{"lines":[{"pattern":"(?P<title>a{1000}){1000}"}],"channels":["#a"],"announcers":["b"],"url":"https://x/{title}"}`)
	f.Add(`{"multiline_timeout_ms":9223372036854775807,"accept_notice":true}`)
	f.Fuzz(func(t *testing.T, js string) {
		if len(js) > 8000 {
			return
		}
		var r Rule
		if json.Unmarshal([]byte(js), &r) != nil {
			return
		}
		start := time.Now()
		m, err := NewMatcher(r)
		if err != nil {
			return
		}
		for _, text := range []string{"", "hello world", strings.Repeat("a", 1999)} {
			for _, ch := range r.Channels {
				for _, nick := range r.Announcers {
					m.Match(Message{Channel: ch, Nick: nick, Text: text, Kind: KindNotice})
					m.Match(Message{Channel: ch, Nick: nick, Text: text})
				}
			}
		}
		if d := time.Since(start); d > 5*time.Second*slowdown {
			t.Fatalf("rule took %v", d)
		}
	})
}
