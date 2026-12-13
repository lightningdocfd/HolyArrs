package irc

import (
	"strings"
	"testing"
	"time"
)

func TestInviteFlowWaitsForInvite(t *testing.T) {
	h := newHarness(t, func(c *Config) {
		c.Timing.InviteWait = time.Hour
		c.Channels = []Channel{{Name: "#inv", Key: "k", InviteCommand: "msg ChanServ invite {channel}"}}
	}).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expectExact("PRIVMSG ChanServ :invite #inv")
	fc.syncPing("a")
	if fc.sawLine("JOIN") {
		t.Fatal("joined before the invite arrived")
	}
	fc.send(":ChanServ!c@s INVITE grab :#inv")
	fc.expectExact("JOIN #inv k")
	fc.syncPing("b")
	if n := fc.countSeen("PRIVMSG ChanServ"); n != 1 {
		t.Fatalf("invite command sent %d times", n)
	}
}

func TestInviteFlowJoinsWhenWaitRunsOut(t *testing.T) {
	h := newHarness(t, func(c *Config) {
		c.Channels = []Channel{{Name: "#inv", InviteCommand: "msg ChanServ invite {channel}"}}
	}).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expectExact("PRIVMSG ChanServ :invite #inv")
	fc.expectExact("JOIN #inv")
	fc.syncPing("c")
	if n := fc.countSeen("JOIN"); n != 1 {
		t.Fatalf("%d joins", n)
	}
}

func TestJoinConfirmTimeoutRetriesSlowly(t *testing.T) {
	h := newHarness(t, func(c *Config) { c.Timing.JoinConfirm = 20 * time.Millisecond }).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expectExact("JOIN #announce")
	e := h.event(EventJoinFailed)
	if e.Reason != "join not confirmed" {
		t.Fatalf("got %+v", e)
	}
	fc.expectExact("JOIN #announce") // after SlowRetry
}

func TestJoinConfirmedNoTimeoutEvent(t *testing.T) {
	h := newHarness(t, func(c *Config) { c.Timing.JoinConfirm = 20 * time.Millisecond }).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expectExact("JOIN #announce")
	fc.send(":grab!u@h JOIN #announce")
	h.event(EventJoined)
	time.Sleep(60 * time.Millisecond)
	fc.syncPing("d")
	if n := fc.countSeen("JOIN"); n != 1 {
		t.Fatalf("%d joins", n)
	}
}

func TestRegistrationDeadline(t *testing.T) {
	h := newHarness(t, func(c *Config) { c.Timing.RegisterWait = 30 * time.Millisecond }).start()
	fc := h.srv.accept()
	fc.expect("CAP LS 302")
	e := h.event(EventDisconnected)
	if e.Err == nil || !strings.Contains(e.Err.Error(), "registration deadline") {
		t.Fatalf("got %v", e.Err)
	}
	h.srv.accept().expect("CAP LS 302")
}

func TestQuitOnCancel(t *testing.T) {
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.register("grab")
	h.event(EventRegistered)
	h.cancel()
	fc.expect("QUIT :bye")
	fc.expectClosed()
}

func TestNoticeIgnoredUnlessAccepted(t *testing.T) {
	clk := &fakeClock{t: time.Unix(1000, 0)}
	good := "New: X [1 MB] id=1"
	for _, accept := range []bool{false, true} {
		r := baseRule()
		r.AcceptNotice = accept
		m := newTestMatcher(t, r, clk)
		rel, _ := m.Match(Message{Channel: "#announce", Nick: "Bot", Text: good, Kind: KindNotice})
		if (rel != nil) != accept {
			t.Fatalf("accept_notice=%v matched=%v", accept, rel != nil)
		}
		if rel, _ := m.Match(Message{Channel: "#announce", Nick: "Bot", Text: good, Kind: KindPrivmsg}); rel == nil {
			t.Fatal("privmsg must always match")
		}
	}
}

func TestFreeleechAllowlist(t *testing.T) {
	yes := []string{"FL", "free", "Freeleech", "YES", "y", "on", "1", "True", "VIP", "100", "100%", "★", "✓", "✔", "✅", "⭐", " fl "}
	no := []string{"", "no", "false", "0", "-", "none", "off", "50%", "neutral", "Free!", "freeleech!!", "FL100", "2", "1.0", "maybe"}
	for _, v := range yes {
		if !isFreeleech(v, "") {
			t.Errorf("%q should be freeleech", v)
		}
	}
	for _, v := range no {
		if isFreeleech(v, "") {
			t.Errorf("%q should not be freeleech", v)
		}
	}
	if !isFreeleech("", "100") || !isFreeleech("", "100%") || isFreeleech("", "50") {
		t.Error("freeleech_percent handling changed")
	}
}

// A first line seen again while an announce is half read starts a new
// announce instead of being lost with the old one.
func TestRepeatedFirstLineRestarts(t *testing.T) {
	clk := &fakeClock{t: time.Unix(1000, 0)}
	m := newTestMatcher(t, multiRule(), clk)
	hash := strings.Repeat("a", 40)
	m.Match(msg("BotA", "Name: Old"))
	m.Match(msg("BotA", "Name: New"))
	rel, err := m.Match(msg("BotA", "Size: 1 MB Hash: "+hash+" Id: 3"))
	if err != nil || rel == nil || rel.Title != "New" {
		t.Fatalf("got %+v %v", rel, err)
	}
}
