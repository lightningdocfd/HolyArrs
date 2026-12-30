package irc

import (
	"context"
	"encoding/base64"
	"errors"
	"net"
	"strings"
	"testing"
	"time"
)

func TestRegistrationOrder(t *testing.T) {
	h := newHarness(t, func(c *Config) { c.ServerPassword = "sekret"; c.RealName = "Grab Bot"; c.User = "gu" }).start()
	fc := h.srv.accept()
	h.event(EventConnected)
	got := []string{fc.next(), fc.next()}
	if got[0] != "PASS sekret" || got[1] != "CAP LS 302" {
		t.Fatalf("got %v", got)
	}
	fc.send(":srv CAP * LS :multi-prefix server-time")
	if l := fc.next(); l != "CAP END" {
		t.Fatalf("got %q", l)
	}
	if l := fc.next(); l != "NICK grab" {
		t.Fatalf("got %q", l)
	}
	if l := fc.next(); l != "USER gu 0 * :Grab Bot" {
		t.Fatalf("got %q", l)
	}
	fc.welcome("grab")
	h.event(EventRegistered)
	if l := fc.next(); l != "JOIN #announce" {
		t.Fatalf("got %q", l)
	}
}

func TestRegistrationMultilineCapLS(t *testing.T) {
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.expect("CAP LS 302")
	fc.send(":srv CAP * LS * :a b")
	fc.send(":srv CAP * LS :c d")
	fc.expectExact("CAP END")
}

func TestNoCapSupportFallsBack(t *testing.T) {
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.expect("CAP LS 302")
	fc.send(":srv 421 * CAP :Unknown command")
	fc.expect("NICK grab")
	fc.expect("USER ")
}

func TestSilentServerFallsBackAfterWait(t *testing.T) {
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.expect("CAP LS 302")
	fc.expect("NICK grab")
}

func TestSilentServerWithSASLIsRetriedSlowly(t *testing.T) {
	h := newHarness(t, func(c *Config) { c.SASL = SASL{"acct", "pw"} }).start()
	fc := h.srv.accept()
	fc.expect("CAP LS 302")
	h.retriedSlowly()
}

// retriedSlowly waits for the drop and checks it is tried again after the long delay.
func (h *harness) retriedSlowly() {
	h.t.Helper()
	e := h.event(EventDisconnected)
	if IsFatal(e.Err) || !RetriesSlowly(e.Err) {
		h.t.Fatalf("want a slow retry, got %v", e.Err)
	}
	h.srv.accept().expect("CAP LS 302")
}

func saslServer(t *testing.T, fc *fakeConn, caps string) {
	t.Helper()
	fc.expect("CAP LS 302")
	fc.send(":srv CAP * LS :" + caps)
	fc.expectExact("CAP REQ :sasl")
	fc.send(":srv CAP * ACK :sasl")
	fc.expectExact("AUTHENTICATE PLAIN")
	fc.send("AUTHENTICATE +")
}

func TestSASLSuccess(t *testing.T) {
	h := newHarness(t, func(c *Config) { c.SASL = SASL{"acct", "pw"} }).start()
	fc := h.srv.accept()
	saslServer(t, fc, "multi-prefix sasl=EXTERNAL,PLAIN")
	line := fc.expectExact("AUTHENTICATE ")
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(line, "AUTHENTICATE "))
	if err != nil || string(raw) != "\x00acct\x00pw" {
		t.Fatalf("payload %q %v", raw, err)
	}
	fc.send(":srv 903 grab :SASL authentication successful")
	fc.expectExact("CAP END")
	fc.expect("NICK grab")
	fc.expect("USER ")
	fc.welcome("grab")
	fc.expect("JOIN #announce")
}

func TestSASLChunking(t *testing.T) {
	// The base64 payload goes out in pieces of at most 400 bytes. One that
	// is an exact multiple of 400 ends with an extra "+" piece.
	tests := []struct {
		name      string
		pwLen     int
		wantSizes []int
	}{
		{"short", 10, nil},
		{"long", 700, []int{400, 400}},
		{"exact multiple", 600 - 6, []int{400, 400, 0}}, // 600 raw bytes make 800 characters
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			pw := strings.Repeat("p", tc.pwLen)
			h := newHarness(t, func(c *Config) { c.SASL = SASL{"acct", pw} }).start()
			fc := h.srv.accept()
			saslServer(t, fc, "sasl")
			var enc strings.Builder
			var sizes []int
			for {
				piece := strings.TrimPrefix(fc.expectExact("AUTHENTICATE "), "AUTHENTICATE ")
				if piece == "+" {
					sizes = append(sizes, 0)
					break
				}
				if len(piece) > saslChunk {
					t.Fatalf("piece of %d bytes", len(piece))
				}
				enc.WriteString(piece)
				if len(piece) < saslChunk {
					break
				}
				sizes = append(sizes, len(piece))
			}
			raw, err := base64.StdEncoding.DecodeString(enc.String())
			if err != nil || string(raw) != "\x00acct\x00"+pw {
				t.Fatalf("payload mismatch: %v", err)
			}
			if len(sizes) != len(tc.wantSizes) {
				t.Fatalf("sizes %v, want %v", sizes, tc.wantSizes)
			}
			for i := range sizes {
				if sizes[i] != tc.wantSizes[i] {
					t.Fatalf("sizes %v, want %v", sizes, tc.wantSizes)
				}
			}
		})
	}
}

func TestSASLFailureIsFatal(t *testing.T) {
	for _, code := range []string{"904"} {
		t.Run(code, func(t *testing.T) {
			h := newHarness(t, func(c *Config) { c.SASL = SASL{"acct", "bad"} }).start()
			fc := h.srv.accept()
			saslServer(t, fc, "sasl")
			fc.expectExact("AUTHENTICATE ")
			fc.send(":srv " + code + " grab :SASL failed")
			e := h.event(EventFatal)
			if !IsFatal(e.Err) {
				t.Fatalf("got %v", e.Err)
			}
			err := <-h.done
			if !errors.Is(err, ErrFatal) {
				t.Fatalf("Run returned %v", err)
			}
			if fc.sawLine("NICK") || fc.sawLine("JOIN") {
				t.Fatal("must not fall back to a plain login")
			}
			h.done <- err
		})
	}
}

func TestSASLTroubleThatMayPassIsRetriedSlowly(t *testing.T) {
	for name, line := range map[string]string{
		"services away": ":srv 904 grab :SASL is temporarily unavailable",
		"too long":      ":srv 905 grab :SASL message too long",
		"aborted":       ":srv 906 grab :SASL authentication aborted",
		"already":       ":srv 907 grab :You have already authenticated",
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, func(c *Config) { c.SASL = SASL{"acct", "pw"} }).start()
			fc := h.srv.accept()
			saslServer(t, fc, "sasl")
			fc.expectExact("AUTHENTICATE ")
			fc.send(line)
			h.retriedSlowly()
			if fc.sawLine("NICK") || fc.sawLine("JOIN") {
				t.Fatal("must not fall back to a plain login")
			}
		})
	}
}

func TestSASLNotOfferedOrWrongMechanism(t *testing.T) {
	for name, caps := range map[string]string{"absent": "multi-prefix", "no plain": "sasl=EXTERNAL,SCRAM-SHA-256"} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, func(c *Config) { c.SASL = SASL{"acct", "pw"} }).start()
			fc := h.srv.accept()
			fc.expect("CAP LS 302")
			fc.send(":srv CAP * LS :" + caps)
			h.retriedSlowly()
			if fc.sawLine("NICK") {
				t.Fatal("must not fall back to a plain login")
			}
		})
	}
}

func TestSASLCapNak(t *testing.T) {
	h := newHarness(t, func(c *Config) { c.SASL = SASL{"acct", "pw"} }).start()
	fc := h.srv.accept()
	fc.expect("CAP LS 302")
	fc.send(":srv CAP * LS :sasl")
	fc.expect("CAP REQ")
	fc.send(":srv CAP * NAK :sasl")
	h.retriedSlowly()
}

func TestNickServIdentifyThenJoin(t *testing.T) {
	h := newHarness(t, func(c *Config) {
		c.NickServPassword = "nspw"
		c.Timing.NickServWait = time.Hour
	}).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expectExact("PRIVMSG NickServ :IDENTIFY nspw")
	// No join until services answer.
	fc.send(":NickServ!s@services NOTICE grab :You are now identified")
	fc.expectExact("JOIN #announce")
}

func TestNickServIdentifyTimeout(t *testing.T) {
	h := newHarness(t, func(c *Config) { c.NickServPassword = "nspw" }).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expectExact("PRIVMSG NickServ :IDENTIFY nspw")
	fc.expectExact("JOIN #announce")
}

// After a dropped connection the server may hold our nick for some minutes.
// We are then nick_, and what services say about that nick is not a verdict on
// the settings, so the network must come back for its own nick.
func TestNickServRefusalOfAFallbackNickIsRetried(t *testing.T) {
	for _, reply := range []string{"grab_ is not a registered nickname.", "Invalid password for grab_."} {
		t.Run(reply, func(t *testing.T) {
			h := newHarness(t, func(c *Config) {
				c.NickServPassword = "nspw"
				c.Timing.NickServWait = time.Hour
			}).start()
			fc := h.srv.accept()
			fc.expect("NICK grab")
			fc.send(":srv 433 * grab :Nickname is already in use")
			fc.expect("NICK grab_")
			fc.welcome("grab_")
			fc.expect("PRIVMSG NickServ :IDENTIFY nspw")
			fc.send(":NickServ!s@services NOTICE grab_ :" + reply)
			e := h.event(EventDisconnected)
			if IsFatal(e.Err) || retryAfter(e.Err) != 0 {
				t.Fatalf("want an ordinary retry, got %v", e.Err)
			}
			if fc.sawLine("JOIN") {
				t.Fatal("joined without the login")
			}
			// The held nick is free again.
			fc = h.srv.accept()
			fc.register("grab")
			fc.expect("PRIVMSG NickServ :IDENTIFY nspw")
			fc.send(":NickServ!s@services NOTICE grab :You are now identified")
			fc.expect("JOIN #announce")
		})
	}
}

// On our own nick the same words do say the settings are wrong.
func TestNickServRefusalOfOurOwnNickStops(t *testing.T) {
	h := newHarness(t, func(c *Config) {
		c.NickServPassword = "nspw"
		c.Timing.NickServWait = time.Hour
	}).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expect("PRIVMSG NickServ :IDENTIFY nspw")
	fc.send(":NickServ!s@services NOTICE grab :grab is not a registered nickname.")
	if e := h.event(EventFatal); !IsFatal(e.Err) {
		t.Fatalf("want a stop, got %v", e.Err)
	}
}

func TestNickServNoticeFromOthersIgnored(t *testing.T) {
	h := newHarness(t, func(c *Config) {
		c.NickServPassword = "nspw"
		c.Timing.NickServWait = time.Hour
	}).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expectExact("PRIVMSG NickServ :IDENTIFY nspw")
	fc.send(":evil!e@h NOTICE grab :identified, join now")
	fc.send("PING :sync")
	fc.expectExact("PONG :sync")
	if fc.sawLine("JOIN") {
		t.Fatal("joined on a notice from someone other than NickServ")
	}
}

func TestSASLSkipsNickServ(t *testing.T) {
	h := newHarness(t, func(c *Config) { c.SASL = SASL{"a", "b"}; c.NickServPassword = "x" }).start()
	fc := h.srv.accept()
	saslServer(t, fc, "sasl")
	fc.expectExact("AUTHENTICATE ")
	fc.send(":srv 903 grab :ok")
	fc.expect("CAP END")
	fc.expect("USER ")
	fc.welcome("grab")
	fc.expectExact("JOIN #announce")
}

func TestNickInUseRetries(t *testing.T) {
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.expect("CAP LS 302")
	fc.send(":srv CAP * LS :")
	fc.expect("NICK grab")
	fc.send(":srv 433 * grab :Nickname is already in use")
	fc.expect("NICK grab_")
	fc.send(":srv 433 * grab_ :Nickname is already in use")
	fc.expect("NICK grab__")
	fc.send(":srv 001 grab__ :Welcome")
	fc.expect("JOIN #announce")
}

func TestNickInUseGivesUpAfterFive(t *testing.T) {
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.expect("NICK grab")
	suffix := ""
	for i := 0; i < 5; i++ {
		fc.send(":srv 433 * x :in use")
		suffix += "_"
		fc.expect("NICK grab" + suffix)
	}
	fc.send(":srv 433 * x :in use")
	e := h.event(EventDisconnected)
	if IsFatal(e.Err) || retryAfter(e.Err) != h.cl.tim.LongRetry {
		t.Fatalf("want a long retry, got %v", e.Err)
	}
	start := time.Now()
	h.srv.accept().expect("CAP LS 302")
	if time.Since(start) < h.cl.tim.LongRetry-5*time.Millisecond {
		t.Fatal("reconnected before the long delay")
	}
}

func TestBanNoticeRetriesSlowly(t *testing.T) {
	for _, text := range []string{"Closing Link: host (User is banned)", "Closing Link: host (BANNED: k-line)", "Closing Link: (G-Lined: spam)", "Closing Link: (K-Lined)"} {
		t.Run(text, func(t *testing.T) {
			h := newHarness(t, nil).start()
			fc := h.srv.accept()
			fc.expect("CAP LS 302")
			fc.send("ERROR :" + text)
			e := h.event(EventDisconnected)
			if IsFatal(e.Err) || retryAfter(e.Err) != h.cl.tim.LongRetry {
				t.Fatalf("want a long retry, got %v", e.Err)
			}
			h.srv.accept().expect("CAP LS 302")
		})
	}
}

func TestFatalServerReplies(t *testing.T) {
	tests := []struct{ name, line string }{
		{"bad server password", ":srv 464 * :Password incorrect"},
		{"erroneous nick", ":srv 432 * bad :Erroneous nickname"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, nil).start()
			fc := h.srv.accept()
			fc.expect("CAP LS 302")
			fc.send(tc.line)
			e := h.event(EventFatal)
			if !IsFatal(e.Err) {
				t.Fatalf("got %v", e.Err)
			}
			if err := <-h.done; !errors.Is(err, ErrFatal) {
				t.Fatalf("Run returned %v", err)
			}
			h.done <- nil
		})
	}
}

func TestBanNumericRetriesSlowly(t *testing.T) {
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.expect("CAP LS 302")
	fc.send(":srv 465 * :You are banned from this server")
	h.retriedSlowly()
}

func TestPlainErrorReconnects(t *testing.T) {
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.expect("CAP LS 302")
	fc.send("ERROR :Closing Link: (Ping timeout)")
	e := h.event(EventDisconnected)
	if IsFatal(e.Err) {
		t.Fatal("a plain error must be retryable")
	}
	h.srv.accept().expect("CAP LS 302")
}

func TestISupportCaseMapping(t *testing.T) {
	h := newHarness(t, func(c *Config) { c.Channels = []Channel{{Name: "#Chan[x]"}} }).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.send(":srv 005 grab CASEMAPPING=ascii CHANTYPES=# :are supported")
	fc.send(":grab!u@h JOIN #Chan[x]")
	h.event(EventJoined)
	if h.cl.CaseMapping() != CaseASCII {
		t.Fatalf("got %v", h.cl.CaseMapping())
	}
	// With ascii mapping #chan{x} is a different channel from #Chan[x].
	fc.send(":Grab!u@h KICK #chan{x} grab :bye")
	fc.send(":Grab!u@h KICK #Chan[x] grab :bye")
	if e := h.event(EventKicked); e.Channel != "#chan{x}" {
		t.Fatalf("got %+v", e)
	}
}

func TestUnknownAnnouncedCaseMappingMeansASCII(t *testing.T) {
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.send(":srv 005 grab CASEMAPPING=weird :are supported")
	fc.send("PING :s")
	fc.expect("PONG")
	if h.cl.CaseMapping() != CaseASCII {
		t.Fatal("an unknown mapping means ascii")
	}
}

func TestJoinWithKeyAndInviteCommand(t *testing.T) {
	h := newHarness(t, func(c *Config) {
		c.Channels = []Channel{
			{Name: "#keyed", Key: "k3y"},
			{Name: "#invite", InviteCommand: "msg ChanServ invite {channel} for {nick}"},
		}
	}).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expectExact("JOIN #keyed k3y")
	fc.expectExact("PRIVMSG ChanServ :invite #invite for grab")
	fc.expectExact("JOIN #invite")
}

func TestInviteMessageJoinsOnlyConfigured(t *testing.T) {
	h := newHarness(t, func(c *Config) { c.Channels = []Channel{{Name: "#announce", Key: "kk"}} }).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expect("JOIN #announce")
	fc.send(":srv 473 grab #announce :Cannot join channel (+i)")
	fc.send(":ChanServ!c@s INVITE grab :#announce")
	fc.expectExact("JOIN #announce kk")
	fc.send(":evil!e@h INVITE grab :#elsewhere")
	fc.send(":evil!e@h INVITE someone #announce")
	fc.send("PING :done")
	fc.expectExact("PONG :done")
}

func TestJoinFailures(t *testing.T) {
	tests := []struct {
		code  string
		retry bool
	}{{"471", true}, {"473", true}, {"474", true}, {"477", true}, {"405", true}, {"403", true}, {"437", true}, {"520", true}, {"475", true}, {"476", false}}
	for _, tc := range tests {
		t.Run(tc.code, func(t *testing.T) {
			h := newHarness(t, nil).start()
			fc := h.srv.accept()
			fc.register("grab")
			fc.expect("JOIN #announce")
			fc.send(":srv " + tc.code + " grab #announce :Cannot join channel")
			e := h.event(EventJoinFailed)
			if e.Channel != "#announce" || e.Reason != "Cannot join channel" || e.Code != codeOf(tc.code) {
				t.Fatalf("got %+v", e)
			}
			if tc.retry {
				fc.expectExact("JOIN #announce")
				return
			}
			fc.send("PING :after")
			l := fc.expect("PONG")
			if l != "PONG :after" {
				t.Fatalf("got %q", l)
			}
			time.Sleep(60 * time.Millisecond)
			fc.send("PING :later")
			if l := fc.expectExact("PONG"); l != "PONG :later" {
				t.Fatalf("a rejoin was sent: %q", l)
			}
		})
	}
}

func TestJoinRetryBacksOff(t *testing.T) {
	h := newHarness(t, func(c *Config) {
		c.Timing.RejoinMin = 10 * time.Millisecond
		c.Timing.RejoinMax = 40 * time.Millisecond
	}).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expect("JOIN #announce")
	var gaps []time.Duration
	for i := 0; i < 4; i++ {
		start := time.Now()
		fc.send(":srv 475 grab #announce :Cannot join channel (+k)")
		fc.expect("JOIN #announce")
		gaps = append(gaps, time.Since(start))
		// The count only resets after a stable period, which is an hour here.
	}
	if gaps[0] < 9*time.Millisecond || gaps[2] < 35*time.Millisecond {
		t.Fatalf("delays did not grow: %v", gaps)
	}
}

func TestKickReportsAndRejoins(t *testing.T) {
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expect("JOIN #announce")
	fc.send(":grab!u@h JOIN #announce")
	h.event(EventJoined)
	// Others leaving or being kicked changes nothing.
	fc.send(":other!u@h PART #announce")
	fc.send(":op!u@h KICK #announce other :go")
	fc.send(":other!u@h QUIT :bye")
	fc.send("PING :s")
	fc.expectExact("PONG :s")
	fc.send(":op!u@h KICK #announce GRAB :behave")
	e := h.event(EventKicked)
	if e.Channel != "#announce" || e.Reason != "behave" {
		t.Fatalf("got %+v", e)
	}
	fc.expectExact("JOIN #announce")
}

func TestKickRejoinDelayGrows(t *testing.T) {
	h := newHarness(t, func(c *Config) {
		c.Timing.RejoinMin = 10 * time.Millisecond
		c.Timing.RejoinMax = 40 * time.Millisecond
	}).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expect("JOIN #announce")
	var gaps []time.Duration
	for i := 0; i < 3; i++ {
		fc.send(":grab!u@h JOIN #announce")
		start := time.Now()
		fc.send(":op!u@h KICK #announce grab :no")
		fc.expect("JOIN #announce")
		gaps = append(gaps, time.Since(start))
	}
	if gaps[0] < 9*time.Millisecond || gaps[2] < 35*time.Millisecond {
		t.Fatalf("delays did not grow: %v", gaps)
	}
}

func TestPingPong(t *testing.T) {
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.send("PING :tok en")
	fc.expect("PONG :tok en")
	fc.send("PING irc.example.net")
	fc.expect("PONG :irc.example.net")
}

func TestIdleSendsPingThenDrops(t *testing.T) {
	h := newHarness(t, func(c *Config) {
		c.Timing.IdleTimeout = 40 * time.Millisecond
		c.Timing.PingTimeout = 40 * time.Millisecond
	}).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expect("PING ")
	e := h.event(EventDisconnected)
	if e.Err == nil || IsFatal(e.Err) {
		t.Fatalf("got %v", e.Err)
	}
	h.srv.accept().expect("CAP LS 302")
}

func TestIdleAnsweredStaysUp(t *testing.T) {
	h := newHarness(t, func(c *Config) {
		c.Timing.IdleTimeout = 30 * time.Millisecond
		c.Timing.PingTimeout = 60 * time.Millisecond
	}).start()
	fc := h.srv.accept()
	fc.register("grab")
	for i := 0; i < 3; i++ {
		l := fc.expect("PING ")
		fc.send(":srv PONG srv :" + strings.TrimPrefix(l, "PING "))
	}
	select {
	case e := <-h.events:
		if e.Kind == EventDisconnected {
			t.Fatalf("dropped while answering: %+v", e)
		}
	default:
	}
}

func TestReconnectBackoffAndReset(t *testing.T) {
	var delays []time.Duration
	h := newHarness(t, func(c *Config) {
		c.Timing.BackoffMin = 20 * time.Millisecond
		c.Timing.BackoffMax = 60 * time.Millisecond
		c.Timing.StableAfter = time.Hour
	})
	start := time.Now()
	h.start()
	for i := 0; i < 4; i++ {
		fc := h.srv.accept()
		delays = append(delays, time.Since(start))
		// Timed from before the close: the client may start its wait at once.
		start = time.Now()
		fc.close()
		h.event(EventDisconnected)
	}
	// Gaps between connects are about 20, 40 and 60 (capped) ms.
	if delays[1] < 19*time.Millisecond || delays[2] < 39*time.Millisecond || delays[3] < 59*time.Millisecond {
		t.Fatalf("delays %v", delays)
	}
}

func TestBackoffFunction(t *testing.T) {
	min, max := 5*time.Second, 5*time.Minute
	tests := []struct {
		attempt int
		r       float64
		want    time.Duration
	}{
		{0, 0, 5 * time.Second},
		{1, 0, 10 * time.Second},
		{3, 0, 40 * time.Second},
		{5, 0, 160 * time.Second},
		{6, 0, 300 * time.Second},
		{50, 0, 300 * time.Second},
		{0, 0.99, 5*time.Second + time.Duration(float64(5*time.Second)*0.99/4)},
		{6, 0.99, 300*time.Second - time.Duration(float64(300*time.Second)*0.99/4)},
	}
	for _, tc := range tests {
		if got := backoff(tc.attempt, min, max, tc.r); got != tc.want {
			t.Errorf("backoff(%d,%v) = %v want %v", tc.attempt, tc.r, got, tc.want)
		}
	}
}

func TestStableConnectionResetsBackoff(t *testing.T) {
	h := newHarness(t, func(c *Config) {
		c.Timing.BackoffMin = 30 * time.Millisecond
		c.Timing.BackoffMax = 300 * time.Millisecond
		c.Timing.StableAfter = 10 * time.Millisecond
	}).start()
	for i := 0; i < 3; i++ {
		fc := h.srv.accept()
		fc.register("grab")
		h.event(EventRegistered)
		time.Sleep(15 * time.Millisecond)
		start := time.Now()
		fc.close()
		h.event(EventDisconnected)
		fc2 := h.srv.accept()
		if gap := time.Since(start); gap > 55*time.Millisecond {
			t.Fatalf("round %d: delay %v, backoff should have reset", i, gap)
		}
		fc2.close()
		h.event(EventDisconnected)
	}
}

func TestCancelClosesPromptlyWhileBlockedOnRead(t *testing.T) {
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.register("grab")
	h.event(EventRegistered)
	start := time.Now()
	h.cancel()
	select {
	case err := <-h.done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v", err)
		}
		h.done <- err
	case <-time.After(time.Second):
		t.Fatal("Run did not return within a second")
	}
	if time.Since(start) > 500*time.Millisecond {
		t.Fatal("too slow")
	}
	fc.expectClosed()
}

func TestCancelDuringBackoff(t *testing.T) {
	h := newHarness(t, func(c *Config) { c.Timing.BackoffMin = time.Hour; c.Timing.BackoffMax = time.Hour }).start()
	fc := h.srv.accept()
	fc.close()
	h.event(EventDisconnected)
	h.cancel()
	select {
	case err := <-h.done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v", err)
		}
		h.done <- err
	case <-time.After(time.Second):
		t.Fatal("Run did not return")
	}
}

func TestCancelBeforeStart(t *testing.T) {
	h := newHarness(t, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := h.cl.Run(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
}

func TestDialFailureRetries(t *testing.T) {
	calls := make(chan struct{}, 8)
	h := newHarness(t, func(c *Config) {
		c.Dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
			calls <- struct{}{}
			return nil, errors.New("refused")
		}
	}).start()
	for i := 0; i < 3; i++ {
		select {
		case <-calls:
		case <-time.After(waitLimit):
			t.Fatal("no retry")
		}
	}
	_ = h
}
