package irc

import (
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func identifyHarness(t *testing.T) (*harness, *fakeConn) {
	h := newHarness(t, func(c *Config) {
		c.NickServPassword = "nspw"
		c.Timing.NickServWait = time.Hour
	}).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expectExact("PRIVMSG NickServ :IDENTIFY nspw")
	return h, fc
}

func TestIdentifyNoticeWordingAndSender(t *testing.T) {
	cases := []struct {
		line string
		join bool
	}{
		{":NickServ!s@services NOTICE grab :You are now identified for grab", true},
		{":nickserv!x@evil.example NOTICE grab :YOU ARE NOW IDENTIFIED.", true},
		{":NICKSERV NOTICE #announce :Password accepted - you are now recognized.", true},
		{":NickServ!s@h NOTICE * :\x02Password accepted\x02", true},
		{"@time=2020-01-01T00:00:00Z;msgid=1 :NickServ!s@h NOTICE grab :password accepted", true},
		{":srv 900 grab grab!u@h grab :You are now logged in as grab", true},
		{":NickServ!s@h NOTICE grab :You are now logged in as grab.", false},
		{":NickServ!s@h NOTICE grab :You have successfully identified.", false},
		{":NickServ!s@h NOTICE grab :You are identified", false},
		{":NickServ!s@h NOTICE grab :You are now recognized.", false},
		{":NickServ!s@h NOTICE grab :Welcome back, grab.", false},
		{":NickServ!s@h PRIVMSG grab :You are now identified", false},
		{":Services!s@h NOTICE grab :You are now identified", false},
		{":ChanServ!s@h NOTICE grab :Password accepted", false},
		{":NickServ2!s@h NOTICE grab :Password accepted", false},
		{"NOTICE grab :You are now identified", false},
	}
	for _, tc := range cases {
		t.Run(tc.line, func(t *testing.T) {
			_, fc := identifyHarness(t)
			fc.send(tc.line)
			if tc.join {
				fc.expectExact("JOIN #announce")
				return
			}
			fc.send("PING :sync")
			fc.expectExact("PONG :sync")
			if fc.sawLine("JOIN") {
				t.Fatal("joined on a text that does not count")
			}
		})
	}
}

func TestIdentifyUnrecognisedWordingFallsBackToTimeout(t *testing.T) {
	h := newHarness(t, func(c *Config) { c.NickServPassword = "nspw" }).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expectExact("PRIVMSG NickServ :IDENTIFY nspw")
	fc.send(":NickServ!s@h NOTICE grab :Hello there")
	fc.expectExact("JOIN #announce")
	_ = h
}

func TestIdentifyFailureIsFatalAndQuits(t *testing.T) {
	cases := []struct{ line, want string }{
		{":NickServ!s@h NOTICE grab :Invalid password for grab.", "NickServ refused the password"},
		{":NickServ!s@h NOTICE grab :INVALID PASSWORD", "NickServ refused the password"},
		{":NickServ!s@h NOTICE grab :Password incorrect.", "NickServ refused the password"},
		{":nickserv!s@h NOTICE grab :password incorrect", "NickServ refused the password"},
		{":NickServ!s@h NOTICE grab :Your nick isn't registered.", "not registered"},
		{":NickServ!s@h NOTICE grab :grab is not a registered nickname", "not registered"},
	}
	for _, tc := range cases {
		t.Run(tc.line, func(t *testing.T) {
			h, fc := identifyHarness(t)
			fc.send(tc.line)
			fc.expect("QUIT :bye")
			select {
			case err := <-h.done:
				h.done <- err
				if !errors.Is(err, ErrFatal) || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "NickServ") {
					t.Fatalf("got %v", err)
				}
			case <-time.After(waitLimit):
				t.Fatal("Run did not stop")
			}
		})
	}
}

func TestIdentifyFailureTextFromOthersOrLaterIsIgnored(t *testing.T) {
	_, fc := identifyHarness(t)
	fc.send(":Services!s@h NOTICE grab :Invalid password")
	fc.send(":NickServ!s@h PRIVMSG grab :Password incorrect")
	fc.send(":NickServ!s@h NOTICE grab :Incorrect password")
	fc.send(":NickServ!s@h NOTICE grab :Password accepted")
	fc.expectExact("JOIN #announce")
	fc.send(":NickServ!s@h NOTICE grab :Invalid password")
	fc.send("PING :sync")
	fc.expect("PONG :sync")
}

func TestCaseMappingValues(t *testing.T) {
	for _, tc := range []struct {
		tok  string
		want CaseMapping
	}{
		{"CASEMAPPING=klingon", CaseASCII},
		{"CASEMAPPING=", CaseASCII},
		{"CASEMAPPING=ASCII", CaseASCII},
		{"CASEMAPPING=strict-rfc1459", CaseStrictRFC1459},
		{"CASEMAPPING=rfc1459", CaseRFC1459},
	} {
		h := newHarness(t, nil).start()
		fc := h.srv.accept()
		fc.register("grab")
		fc.send(":srv 005 grab " + tc.tok + " :are supported")
		fc.send("PING :s")
		fc.expect("PONG")
		if got := h.cl.CaseMapping(); got != tc.want {
			t.Errorf("%s: got %v want %v", tc.tok, got, tc.want)
		}
		h.cancel()
	}
}

func TestNoCaseMappingTokenMeansRFC1459(t *testing.T) {
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.send(":srv 005 grab NICKLEN=30 :are supported")
	fc.send("PING :s")
	fc.expect("PONG")
	if h.cl.CaseMapping() != CaseRFC1459 {
		t.Fatal("want the rfc1459 default")
	}
}

func TestFoldTable(t *testing.T) {
	for _, tc := range []struct {
		m    CaseMapping
		in   string
		want string
	}{
		{CaseRFC1459, "A[B]C\\D~E^F", "a{b}c|d^e^f"},
		{CaseStrictRFC1459, "A[B]C\\D~E^F", "a{b}c|d~e^f"},
		{CaseASCII, "A[B]C\\D~E^F", "a[b]c\\d~e^f"},
	} {
		if got := tc.m.Fold(tc.in); got != tc.want {
			t.Errorf("%v fold %q = %q want %q", tc.m, tc.in, got, tc.want)
		}
	}
	if CaseStrictRFC1459.Equal("a~", "a^") || !CaseRFC1459.Equal("Ann~Bot", "ann^bot") || CaseASCII.Equal("a{", "a[") {
		t.Error("equality across ~ and ^ differs from the mappings")
	}
	if !CaseRFC1459.Equal("#BR{1}", "#br[1]") || CaseASCII.Equal("#BR{1}", "#br[1]") {
		t.Error("channel names must fold like nicks")
	}
}

func TestLaterISupportAppliesAtOnce(t *testing.T) {
	h := newHarness(t, func(c *Config) { c.Channels = []Channel{{Name: "#br[1]"}} }).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expectExact("JOIN #br[1]")
	fc.send(":srv 005 grab CASEMAPPING=ascii :x")
	fc.send(":srv 005 grab CASEMAPPING=rfc1459 :x")
	fc.send(":grab!u@h JOIN #br[1]")
	fc.send(":Grab!u@h KICK #BR{1} grab :bye")
	h.event(EventKicked)
	fc.expectExact("JOIN #br[1]")
}

func TestLineReaderLimits(t *testing.T) {
	var dropped atomic.Uint64
	read := func(in string) []string {
		lr := newLineReader(strings.NewReader(in), &dropped)
		var got []string
		for {
			l, err := lr.next()
			if err != nil {
				return got
			}
			got = append(got, l)
		}
	}
	lf := strings.Repeat("a", 8703)
	if got := read(lf + "\n"); len(got) != 1 || got[0] != lf {
		t.Fatal("8703 bytes before a bare LF must be read")
	}
	if got := read(strings.Repeat("a", 8704) + "\n"); len(got) != 0 {
		t.Fatal("8704 bytes before LF must be dropped")
	}
	crlf := strings.Repeat("a", 8702)
	if got := read(crlf + "\r\n"); len(got) != 1 || got[0] != crlf {
		t.Fatal("8702 bytes plus CRLF must be read")
	}
	if got := read(strings.Repeat("a", 8703) + "\r\n"); len(got) != 0 {
		t.Fatal("8703 bytes plus CR before LF must be dropped")
	}
	before := dropped.Load()
	got := read("one\ntwo\rthree\nfour\r\r\nfive\n")
	want := []string{"one", "four", "five"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q", got)
	}
	if dropped.Load()-before != 1 {
		t.Fatal("the line with a bare CR must be counted as dropped")
	}
}

func TestInviteCommandForms(t *testing.T) {
	for _, in := range []string{"/msg ChanServ invite {channel}", "/MSG ChanServ invite {channel}", "msg ChanServ invite {channel}", "ChanServ invite {channel}"} {
		ic, err := parseInvite(in)
		if err != nil || ic.target != "ChanServ" || ic.expand("n", "#c") != "invite #c" {
			t.Errorf("%q: %+v %v", in, ic, err)
		}
	}
	ok := "ChanServ " + strings.Repeat("x", 492)
	if _, err := parseInvite(ok); err != nil {
		t.Errorf("501 characters must be accepted: %v", err)
	}
	if _, err := parseInvite(ok + "x"); err == nil || !strings.Contains(err.Error(), "502") {
		t.Errorf("502 characters must be refused with the length: %v", err)
	}
	if _, err := NewClient(Config{Server: "x:1", Nick: "n", Dial: nil, Channels: []Channel{{Name: "#a", InviteCommand: ok + "x"}}}); err == nil {
		t.Error("config must refuse an over-long invite command")
	}
}

func TestPingBeforeWelcomeIsAnswered(t *testing.T) {
	h := newHarness(t, nil).start()
	_ = h
	fc := h.srv.accept()
	fc.send("PING :1234567890")
	fc.expect("PONG :1234567890")
	fc.send("@time=x :srv PING abc123")
	fc.expect("PONG :abc123")
}
