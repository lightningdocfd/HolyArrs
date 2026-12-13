package irc

import (
	"context"
	"errors"
	"math"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestTLSHandshakeStallTimesOut(t *testing.T) {
	h := newHarness(t, func(c *Config) {
		c.TLS = true
		c.Timing.RegisterWait = 50 * time.Millisecond
		c.Dial = func(ctx context.Context, n, a string) (net.Conn, error) {
			client, server := net.Pipe()
			go func() { // accepts the connection and never answers
				buf := make([]byte, 4096)
				for {
					if _, err := server.Read(buf); err != nil {
						return
					}
				}
			}()
			return client, nil
		}
	}).start()
	e := h.event(EventDisconnected)
	if e.Err == nil || !strings.Contains(e.Err.Error(), "tls") {
		t.Fatalf("got %v", e.Err)
	}
}

func TestDialStallTimesOut(t *testing.T) {
	release := make(chan struct{})
	h := newHarness(t, func(c *Config) {
		c.Timing.RegisterWait = 30 * time.Millisecond
		c.Dial = func(ctx context.Context, n, a string) (net.Conn, error) {
			<-release
			return nil, errors.New("late")
		}
	}).start()
	t.Cleanup(func() { close(release) })
	e := h.event(EventDisconnected)
	if e.Err == nil || !strings.Contains(e.Err.Error(), "timed out") {
		t.Fatalf("got %v", e.Err)
	}
}

// A queue of paced joins must not hold up the answer to a server PING.
func TestLimiterDoesNotStarvePong(t *testing.T) {
	h := newHarness(t, func(c *Config) {
		c.Timing.SendBurst = 1
		c.Timing.SendInterval = 400 * time.Millisecond
		c.Channels = nil
		for _, n := range []string{"#a", "#b", "#c", "#d", "#e"} {
			c.Channels = append(c.Channels, Channel{Name: n})
		}
	}).start()
	fc := h.srv.accept()
	fc.register("grab")
	h.event(EventRegistered)
	start := time.Now()
	fc.send("PING :now")
	fc.expect("PONG :now")
	if d := time.Since(start); d > 250*time.Millisecond {
		t.Fatalf("PONG took %v behind queued joins", d)
	}
}

func TestPanickingEventHandlerEventuallyFatal(t *testing.T) {
	h := newHarness(t, func(c *Config) {
		c.OnEvent = func(e Event) {
			if e.Kind == EventDisconnected {
				panic("boom")
			}
		}
	})
	res := make(chan error, 1)
	go func() { res <- h.cl.Run(context.Background()) }()
	deadline := time.After(waitLimit * 2)
	var err error
loop:
	for {
		select {
		case err = <-res:
			break loop
		case fc := <-h.srv.conns:
			fc.close()
		case <-deadline:
			t.Fatal("Run kept going")
		}
	}
	var pe *panicError
	if !IsFatal(err) || !errors.As(err, &pe) || len(pe.Stack) == 0 {
		t.Fatalf("got %v", err)
	}
}

func TestRuleCopiedByNewMatcher(t *testing.T) {
	r := baseRule()
	r.Fields = map[string]string{"category": "id"}
	clk := &fakeClock{t: time.Unix(1000, 0)}
	m := newTestMatcher(t, r, clk)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			r.Channels[0] = "#other"
			r.Announcers[0] = "Mallory"
			r.Lines[0].Pattern = "zzz"
			r.Fields["title"] = "id"
		}
	}()
	for i := 0; i < 200; i++ {
		if rel, err := m.Match(msg("Bot", "New: X [1 MB] id=1")); rel == nil || err != nil {
			t.Fatalf("match %d: %v %v", i, rel, err)
		}
	}
	wg.Wait()
}

func TestRuleValidationRound5(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Rule)
	}{
		{"no channels", func(r *Rule) { r.Channels = nil }},
		{"no announcers", func(r *Rule) { r.Announcers = []string{} }},
		{"unknown field", func(r *Rule) { r.Fields = map[string]string{"titel": "title"} }},
		{"field target missing", func(r *Rule) { r.Fields = map[string]string{"category": "nope"} }},
		{"huge multiline timeout", func(r *Rule) { r.MultilineTimeoutMS = math.MaxInt }},
		{"bad secret field", func(r *Rule) { r.SecretFields = []string{"a b"} }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := baseRule()
			tc.mutate(&r)
			if _, err := NewMatcher(r); !errors.Is(err, ErrInvalidRule) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestSecretVarsLeftOutOfRelease(t *testing.T) {
	r := Rule{
		Name: "s", Channels: []string{"#announce"}, Announcers: []string{"Bot"},
		Lines:        []LinePattern{{Pattern: `^(?P<title>\S+) (?P<id>\d+) (?P<passkey>\w+) (?P<mine>\w+) (?P<note>\w+)$`}},
		URL:          "https://t.example/dl/{id}/{passkey}",
		SecretFields: []string{"mine"},
	}
	m := newTestMatcher(t, r, &fakeClock{t: time.Unix(1, 0)})
	rel, err := m.Match(msg("Bot", "T 5 abc123 hidden shown"))
	if err != nil || rel == nil {
		t.Fatalf("got %v %v", rel, err)
	}
	if rel.URL != "https://t.example/dl/5/abc123" {
		t.Fatalf("url %q", rel.URL)
	}
	if _, ok := rel.Vars["passkey"]; ok {
		t.Error("passkey kept in Vars")
	}
	if _, ok := rel.Vars["mine"]; ok {
		t.Error("secret field kept in Vars")
	}
	if rel.Vars["note"] != "shown" || rel.Vars["id"] != "5" {
		t.Errorf("vars %v", rel.Vars)
	}
	for _, n := range []string{"key", "Pass", "password", "api_token", "client_secret", "authkey", "torrent_passkey"} {
		if !secretName(n) {
			t.Errorf("%q not treated as secret", n)
		}
	}
	for _, n := range []string{"title", "size", "keyboard_id", "category"} {
		if secretName(n) {
			t.Errorf("%q treated as secret", n)
		}
	}
}

func TestInfoHashBase32BecomesHex(t *testing.T) {
	if got := normalizeInfoHash("ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"); got != "00443214c74254b635cf84653a56d7c675be77df" {
		t.Fatalf("got %q", got)
	}
	if got := normalizeInfoHash("abcdefghijklmnopqrstuvwxyz234567"); got != "00443214c74254b635cf84653a56d7c675be77df" {
		t.Fatalf("lower case: %q", got)
	}
	if got := normalizeInfoHash("ABCDEFGHIJKLMNOPQRSTUVWXYZ234561"); got != "" {
		t.Fatalf("bad digit accepted: %q", got)
	}
}

func TestUnknownKindAndNilClock(t *testing.T) {
	m, err := NewMatcher(baseRule(), WithClock(nil))
	if err != nil {
		t.Fatal(err)
	}
	good := "New: X [1 MB] id=1"
	if rel, _ := m.Match(Message{Channel: "#announce", Nick: "Bot", Text: good, Kind: "TAGMSG"}); rel != nil {
		t.Fatal("unknown kind matched")
	}
	if rel, _ := m.Match(Message{Channel: "#announce", Nick: "Bot", Text: good}); rel == nil {
		t.Fatal("zero kind should count as PRIVMSG")
	}
}

func TestMatcherReapsStaleProgress(t *testing.T) {
	clk := &fakeClock{t: time.Unix(1000, 0)}
	r := multiRule()
	r.Announcers = nil
	for i := 0; i < 50; i++ {
		r.Announcers = append(r.Announcers, "Bot"+itoa(i))
	}
	m := newTestMatcher(t, r, clk)
	for i := 0; i < 50; i++ {
		m.Match(msg("Bot"+itoa(i), "Name: X"))
	}
	if len(m.state) != 50 {
		t.Fatalf("state %d", len(m.state))
	}
	clk.advance(10 * time.Second)
	m.Match(msg("Bot0", "unrelated"))
	if len(m.state) != 0 {
		t.Fatalf("stale progress kept: %d", len(m.state))
	}
}

func TestJitterClamped(t *testing.T) {
	for _, r := range []float64{math.NaN(), -3, 0.5, 1, 7, math.Inf(1), math.Inf(-1)} {
		u := unit(r)
		if math.IsNaN(u) || u < 0 || u >= 1 {
			t.Errorf("unit(%v) = %v", r, u)
		}
		d := backoff(3, 5*time.Second, 5*time.Minute, u)
		if d < 5*time.Second || d > 5*time.Minute {
			t.Errorf("backoff with %v = %v", r, d)
		}
	}
}

func TestCaseMappingEventOnEverySessionStart(t *testing.T) {
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.send(":srv 005 grab CASEMAPPING=ascii :x")
	for {
		if e := h.event(EventCaseMapping); e.CaseMapping == CaseASCII {
			break
		}
	}
	fc.close()
	h.event(EventDisconnected)
	fc2 := h.srv.accept() // this server says nothing about its mapping
	_ = fc2
	e := h.event(EventCaseMapping)
	if e.CaseMapping != CaseRFC1459 || h.cl.CaseMapping() != CaseRFC1459 {
		t.Fatalf("mapping not reset for the new session: %+v", e)
	}
}

func TestUnknownCaseMappingReported(t *testing.T) {
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.send(":srv 005 grab CASEMAPPING=unicode :x")
	for {
		e := h.event(EventCaseMapping)
		if e.Err != nil {
			if e.CaseMapping != CaseRFC1459 || !strings.Contains(e.Err.Error(), "unicode") {
				t.Fatalf("got %+v", e)
			}
			return
		}
	}
}

func TestSASLWantedButWelcomeWithoutLogin(t *testing.T) {
	h := newHarness(t, func(c *Config) { c.SASL = SASL{"acct", "pw"} }).start()
	fc := h.srv.accept()
	fc.expect("CAP LS 302")
	fc.send(":srv CAP * LS :sasl")
	fc.expectExact("CAP REQ :sasl")
	fc.send(":srv CAP * ACK :sasl")
	fc.expectExact("AUTHENTICATE PLAIN")
	fc.send(":srv 001 grab :Welcome") // no 903
	e := h.event(EventFatal)
	if !IsFatal(e.Err) {
		t.Fatalf("got %v", e.Err)
	}
	if fc.sawLine("JOIN") {
		t.Fatal("joined without SASL")
	}
}

func TestReplayedSASLNumericsIgnoredAfterWelcome(t *testing.T) {
	h := newHarness(t, func(c *Config) { c.SASL = SASL{"acct", "pw"} }).start()
	fc := h.srv.accept()
	saslServer(t, fc, "sasl")
	fc.expectExact("AUTHENTICATE ")
	fc.send(":srv 903 grab :ok")
	fc.expect("USER ")
	fc.welcome("grab")
	fc.expect("JOIN #announce")
	fc.send(":srv 903 grab :again")
	fc.send(":srv 904 grab :late failure")
	fc.syncPing("r")
	if n := fc.countSeen("CAP END"); n != 1 {
		t.Fatalf("CAP END sent %d times", n)
	}
	select {
	case e := <-h.events:
		if e.Kind == EventFatal || e.Kind == EventDisconnected {
			t.Fatalf("replayed numeric ended the session: %+v", e)
		}
	default:
	}
}

func TestUnsolicitedSASLSuccessIgnored(t *testing.T) {
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.expect("CAP LS 302")
	fc.send(":srv 903 * :ok")
	fc.syncPing("u")
	if fc.sawLine("CAP END") {
		t.Fatal("903 without a login attempt ended capability negotiation")
	}
}

func TestNickGrowthRespectsNickLen(t *testing.T) {
	for _, tc := range []struct {
		base     string
		n, limit int
		want     string
	}{
		{"grab", 1, 30, "grab_"},
		{"grabbb", 1, 6, "grabb_"},
		{"grabbb", 3, 6, "gra___"},
		{"grab", 5, 6, "g_____"},
		{"grab", 9, 6, "g_________"},
		{"gréb", 1, 3, "gr_"},
	} {
		if got := growNick(tc.base, tc.n, tc.limit); got != tc.want {
			t.Errorf("growNick(%q,%d,%d) = %q want %q", tc.base, tc.n, tc.limit, got, tc.want)
		}
	}
	h := newHarness(t, func(c *Config) { c.Nick = "grabbb" }).start()
	fc := h.srv.accept()
	fc.expect("NICK grabbb")
	fc.send(":srv 005 grabbb NICKLEN=6 :are supported")
	fc.send(":srv 433 * grabbb :in use")
	fc.expect("NICK grabb_")
	fc.send(":srv 433 * grabb_ :in use")
	if l := fc.expect("NICK gra"); l != "NICK gra__" && l != "NICK grab__" {
		t.Fatalf("got %q", l)
	}
}

func TestOwnPartRejoins(t *testing.T) {
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expect("JOIN #announce")
	fc.send(":grab!u@h JOIN #announce")
	h.event(EventJoined)
	fc.send(":grab!u@h PART #announce :removed")
	fc.expectExact("JOIN #announce")
}

func TestInviteBeforeJoinsStartIsIgnored(t *testing.T) {
	h := newHarness(t, func(c *Config) {
		c.NickServPassword = "pw"
		c.Timing.NickServWait = time.Hour
		c.Channels = []Channel{{Name: "#inv", InviteCommand: "msg ChanServ invite {channel}"}}
	}).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expectExact("PRIVMSG NickServ :IDENTIFY pw")
	fc.send(":ChanServ!c@s INVITE grab :#inv")
	fc.syncPing("i")
	if fc.sawLine("JOIN") || fc.sawLine("PRIVMSG ChanServ") {
		t.Fatal("acted on an invite before the identify finished")
	}
	fc.send(":NickServ!s@services NOTICE grab :You are now identified")
	fc.expectExact("PRIVMSG ChanServ :invite #inv")
	fc.expectExact("JOIN #inv")
	fc.syncPing("j")
	if n := fc.countSeen("JOIN"); n != 1 {
		t.Fatalf("%d joins", n)
	}
}

func TestFailedInviteSendIsRetried(t *testing.T) {
	long := strings.Repeat("x", 470)
	h := newHarness(t, func(c *Config) {
		c.Channels = []Channel{{Name: "#" + strings.Repeat("c", 100), InviteCommand: "msg ChanServ " + long + " {channel}"}}
	}).start()
	fc := h.srv.accept()
	fc.register("grab")
	h.event(EventJoinFailed)
	h.event(EventJoinFailed) // the retry ran and failed the same way
	if fc.sawLine("JOIN") {
		t.Fatal("joined although the invite request could not be sent")
	}
}

func TestSessionTimersAreDropped(t *testing.T) {
	c, err := NewClient(Config{Server: "x:1", Nick: "n", Dial: func(context.Context, string, string) (net.Conn, error) { return nil, nil }})
	if err != nil {
		t.Fatal(err)
	}
	cs, ss := net.Pipe()
	defer cs.Close()
	defer ss.Close()
	s := newSession(context.Background(), c, cs)
	done := make(chan struct{}, 20)
	for i := 0; i < 20; i++ {
		s.after(time.Millisecond, func() error { done <- struct{}{}; return nil })
	}
	for i := 0; i < 20; i++ {
		select {
		case fn := <-s.jobs:
			_ = fn()
		case <-time.After(waitLimit):
			t.Fatal("timer did not fire")
		}
	}
	s.tmu.Lock()
	n := len(s.timers)
	s.tmu.Unlock()
	if n != 0 {
		t.Fatalf("%d fired timers kept", n)
	}
	s.finish()
}

func TestWriteDeadlineUsesInjectedClock(t *testing.T) {
	// The limiter reads the injected clock, so a fake clock paces lines
	// without any real waiting.
	clk := &fakeClock{t: time.Unix(1000, 0)}
	l := newLimiter(2, time.Second, clk.now)
	if d := l.delay(); d > 0 {
		t.Fatalf("first line delayed %v", d)
	}
	l.take()
	l.take()
	if d := l.delay(); d != time.Second {
		t.Fatalf("third line delay %v", d)
	}
	clk.advance(time.Second)
	if d := l.delay(); d > 0 {
		t.Fatalf("delay %v after the clock moved", d)
	}
}
