package irc

import (
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestParseLine(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want Line
		bad  bool
	}{
		{"plain", "PING :abc", Line{Command: "PING", Params: []string{"abc"}}, false},
		{"prefix and trailing", ":nick!u@h PRIVMSG #chan :hello world", Line{Prefix: "nick!u@h", Nick: "nick", Command: "PRIVMSG", Params: []string{"#chan", "hello world"}}, false},
		{"server prefix", ":irc.example.net 001 me :Welcome", Line{Prefix: "irc.example.net", Nick: "irc.example.net", Command: "001", Params: []string{"me", "Welcome"}}, false},
		{"lower case command", "ping x", Line{Command: "PING", Params: []string{"x"}}, false},
		{"crlf stripped", "PING x\r\n", Line{Command: "PING", Params: []string{"x"}}, false},
		{"repeated spaces", "MODE   #c    +o  me", Line{Command: "MODE", Params: []string{"#c", "+o", "me"}}, false},
		{"empty trailing", "TOPIC #c :", Line{Command: "TOPIC", Params: []string{"#c", ""}}, false},
		{"colon inside", "PRIVMSG #c :a:b :c", Line{Command: "PRIVMSG", Params: []string{"#c", "a:b :c"}}, false},
		{"tags", "@a=b;c;d=x\\:y\\sz\\\\ :n!u@h PRIVMSG #c :hi", Line{Tags: map[string]string{"a": "b", "c": "", "d": "x;y z\\"}, Prefix: "n!u@h", Nick: "n", Command: "PRIVMSG", Params: []string{"#c", "hi"}}, false},
		{"tag trailing backslash", "@a=b\\ PING x", Line{Tags: map[string]string{"a": "b"}, Command: "PING", Params: []string{"x"}}, false},
		{"tag unknown escape", "@a=\\q PING x", Line{Tags: map[string]string{"a": "q"}, Command: "PING", Params: []string{"x"}}, false},
		{"command only", "AWAY", Line{Command: "AWAY"}, false},
		{"empty", "", Line{}, true},
		{"only prefix", ":nick", Line{}, true},
		{"empty prefix", ": PING", Line{}, true},
		{"only tags", "@a=b", Line{}, true},
		{"bad command", "PI-NG x", Line{}, true},
		{"two digit numeric", "12 x", Line{}, true},
		{"four digit numeric", "1234 x", Line{}, true},
		{"mixed command", "P1NG x", Line{}, true},
		{"nul byte", "PING a\x00b", Line{}, true},
		{"invalid utf8", "PRIVMSG #c :a\xffb", Line{Command: "PRIVMSG", Params: []string{"#c", "a�b"}}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseLine(tc.in)
			if tc.bad {
				if err == nil {
					t.Fatalf("want error, got %+v", got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %+v\nwant %+v", got, tc.want)
			}
		})
	}
}

func TestParseLineParamLimit(t *testing.T) {
	l, err := ParseLine("CMD " + strings.TrimSpace(strings.Repeat("a ", 20)))
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Params) != maxParams {
		t.Fatalf("got %d params", len(l.Params))
	}
	if l.Params[maxParams-1] != "a a a a a a" {
		t.Fatalf("last param %q", l.Params[maxParams-1])
	}
}

func TestMessageFromLine(t *testing.T) {
	now := time.Unix(100, 0)
	tests := []struct {
		name string
		in   string
		ok   bool
		text string
		note bool
	}{
		{"channel privmsg", ":a!u@h PRIVMSG #c :hello", true, "hello", false},
		{"channel notice", ":a!u@h NOTICE #c :hello", true, "hello", true},
		{"private message", ":a!u@h PRIVMSG me :hello", false, "", false},
		{"ctcp version", ":a!u@h PRIVMSG #c :\x01VERSION\x01", false, "", false},
		{"action", ":a!u@h PRIVMSG #c :\x01ACTION waves\x01", true, "waves", false},
		{"other command", ":a!u@h JOIN #c", false, "", false},
		{"missing text", ":a!u@h PRIVMSG #c", false, "", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			l, err := ParseLine(tc.in)
			if err != nil {
				t.Fatal(err)
			}
			m, ok := messageFromLine(l, now, defaultChanTypes)
			if ok != tc.ok || m.Text != tc.text || (m.Kind == KindNotice) != tc.note {
				t.Fatalf("got %+v ok=%v", m, ok)
			}
			if ok && (m.Channel != "#c" || m.Nick != "a" || !m.Time.Equal(now)) {
				t.Fatalf("bad fields %+v", m)
			}
		})
	}
}

func TestMessageServerTime(t *testing.T) {
	l, _ := ParseLine("@time=2020-01-02T03:04:05.000Z :a!u@h PRIVMSG #c :x")
	m, ok := messageFromLine(l, time.Unix(0, 0), defaultChanTypes)
	if !ok || m.Time.Year() != 2020 {
		t.Fatalf("server time not used: %+v", m)
	}
}

func FuzzParseLine(f *testing.F) {
	for _, s := range []string{
		"", "PING :x", ":n!u@h PRIVMSG #c :hi", "@a=b;c :s 001 me :hi", "@", ":", "@ :", "::::", "\x00",
		"001", "1234 x", "CMD a b c d e f g h i j k l m n o p q", "@a=\\", ":p CAP * LS * :a b=c",
		"PRIVMSG #c :\xff\xfe", strings.Repeat("a ", 100),
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		l, err := ParseLine(s)
		if err != nil {
			return
		}
		if l.Command == "" || len(l.Params) > maxParams {
			t.Fatalf("bad parse %+v", l)
		}
		if l.Command != strings.ToUpper(l.Command) {
			t.Fatalf("command not upper: %q", l.Command)
		}
		for _, p := range append([]string{l.Prefix, l.Nick}, l.Params...) {
			if !utf8.ValidString(p) || strings.Contains(p, "\x00") {
				t.Fatalf("bad text %q", p)
			}
		}
		if strings.ContainsAny(l.Nick, "!@ ") {
			t.Fatalf("bad nick %q", l.Nick)
		}
	})
}
