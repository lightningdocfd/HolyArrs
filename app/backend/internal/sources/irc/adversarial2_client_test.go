package irc

import (
	"context"
	"fmt"
	"net"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// knownBug skips a test that documents a confirmed defect. Setting
// ADV2_RUN_BUGS=1 runs the body so the failure can be reproduced.
func knownBug(t *testing.T, why string) {
	t.Helper()
	if os.Getenv("ADV2_RUN_BUGS") == "" {
		t.Skip("BUG: " + why)
	}
}

// waitSeen polls until the client has sent at least n lines with the prefix.
func (fc *fakeConn) waitSeen(prefix string, n int, d time.Duration) bool {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if fc.countSeen(prefix) >= n {
			return true
		}
		time.Sleep(2 * time.Millisecond)
	}
	return fc.countSeen(prefix) >= n
}

// drainEvents returns the events already queued.
func (h *harness) drainEvents() []Event {
	var out []Event
	for {
		select {
		case e := <-h.events:
			out = append(out, e)
		default:
			return out
		}
	}
}

// A refusal that arms the slow retry, followed by a join that succeeds
// anyway (an invite, or a server that joined us late), leaves the slow
// retry flag set. A later KICK then finds the flag and skips its own
// rejoin, so the channel stays empty until the slow timer runs out.
func TestAdv2StalePendingFlagSwallowsKickRejoin(t *testing.T) {
	knownBug(t, "slowRetry pending flag outlives a successful join, so a KICK is not rejoined until SlowRetry (15 min) passes")
	h := newHarness(t, func(c *Config) { c.Timing.SlowRetry = time.Hour }).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expect("JOIN #announce")
	fc.send(":srv 474 grab #announce :Cannot join channel (+b)")
	h.event(EventJoinFailed)
	fc.send(":grab!u@h JOIN #announce")
	h.event(EventJoined)
	fc.send(":op!u@h KICK #announce grab :bye")
	h.event(EventKicked)
	if !fc.waitSeen("JOIN #announce", 2, 700*time.Millisecond) {
		t.Fatal("no rejoin after a KICK: the stale slow retry flag swallowed it")
	}
}

// Same stale flag, reached through the join-not-confirmed timer and a late
// echo of our JOIN.
func TestAdv2StalePendingAfterLateEchoSwallowsKick(t *testing.T) {
	knownBug(t, "join-not-confirmed arms slowRetry; a late JOIN echo leaves pending set and a later KICK is not rejoined")
	h := newHarness(t, func(c *Config) {
		c.Timing.JoinConfirm = 20 * time.Millisecond
		c.Timing.SlowRetry = time.Hour
	}).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expect("JOIN #announce")
	h.event(EventJoinFailed)
	fc.send(":grab!u@h JOIN #announce")
	h.event(EventJoined)
	fc.send(":op!u@h KICK #announce grab :bye")
	h.event(EventKicked)
	if !fc.waitSeen("JOIN #announce", 2, 700*time.Millisecond) {
		t.Fatal("no rejoin after a KICK")
	}
}

// Every INVITE for a channel we are not in sends another JOIN, and every one
// also leaves a timer behind. Anyone who is in the channel can send the
// flood.
func TestAdv2InviteFloodDoesNotStormJoin(t *testing.T) {
	knownBug(t, "each INVITE for an unjoined configured channel writes another JOIN and arms another confirm timer")
	h := newHarness(t, func(c *Config) {
		c.Timing.JoinConfirm = time.Hour
		c.Timing.SlowRetry = time.Hour
	}).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expect("JOIN #announce")
	for i := 0; i < 50; i++ {
		fc.send(":x!u@h INVITE grab :#announce")
	}
	fc.syncPing("flood")
	if n := fc.countSeen("JOIN"); n > 2 {
		t.Fatalf("%d JOIN lines for one channel after an INVITE flood", n)
	}
}

// The writer blocks the session goroutine while the limiter spaces lines, so
// an INVITE flood also stops PONG replies and the server drops us.
func TestAdv2InviteFloodDoesNotStallPong(t *testing.T) {
	knownBug(t, "INVITE flood queues JOINs behind the send limiter on the session goroutine, delaying PONG")
	h := newHarness(t, func(c *Config) {
		c.Timing.JoinConfirm = time.Hour
		c.Timing.SendBurst = 2
		c.Timing.SendInterval = 40 * time.Millisecond
	}).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expect("JOIN #announce")
	for i := 0; i < 40; i++ {
		fc.send(":x!u@h INVITE grab :#announce")
	}
	start := time.Now()
	fc.send("PING :late")
	fc.expect("PONG :late")
	if d := time.Since(start); d > 500*time.Millisecond {
		t.Fatalf("PONG took %v behind an INVITE flood", d)
	}
}

// INVITE rules: only our nick, only configured channels, the configured key,
// the invite command is sent once however many INVITEs arrive.
func TestAdv2InviteRules(t *testing.T) {
	h := newHarness(t, func(c *Config) {
		c.Timing.InviteWait = time.Hour
		c.Timing.JoinConfirm = time.Hour
		c.Channels = []Channel{{Name: "#inv", Key: "sekrit", InviteCommand: "msg ChanServ invite {channel}"}}
	}).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expectExact("PRIVMSG ChanServ :invite #inv")
	fc.send(":x!u@h INVITE grab :#other")
	fc.send(":x!u@h INVITE someoneelse :#inv")
	fc.send(":x!u@h INVITE grab")
	fc.send(":x!u@h INVITE")
	fc.syncPing("a")
	if fc.sawLine("JOIN") {
		t.Fatal("joined on an INVITE that was not for a configured channel and our nick")
	}
	fc.send(":x!u@h INVITE grab :#INV")
	fc.expectExact("JOIN #inv sekrit")
	fc.syncPing("b")
	if n := fc.countSeen("PRIVMSG ChanServ"); n != 1 {
		t.Fatalf("invite command sent %d times", n)
	}
}

// An INVITE that arrives while the channel is blocked (476) must not join.
func TestAdv2InviteIgnoredForBlockedChannel(t *testing.T) {
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expect("JOIN #announce")
	fc.send(":srv 476 grab #announce :Bad Channel Mask")
	fc.syncPing("a")
	fc.send(":x!u@h INVITE grab :#announce")
	fc.syncPing("b")
	if n := fc.countSeen("JOIN"); n != 1 {
		t.Fatalf("%d JOIN lines for a blocked channel", n)
	}
}

// After the invite wait runs out the JOIN goes out once; a later INVITE for
// a channel we are already in does nothing.
func TestAdv2InviteAfterWaitOutDoesNotDoubleJoin(t *testing.T) {
	h := newHarness(t, func(c *Config) {
		c.Timing.JoinConfirm = time.Hour
		c.Channels = []Channel{{Name: "#inv", InviteCommand: "ChanServ invite {channel}"}}
	}).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expectExact("PRIVMSG ChanServ :invite #inv")
	fc.expectExact("JOIN #inv")
	fc.send(":grab!u@h JOIN #inv")
	h.event(EventJoined)
	for i := 0; i < 5; i++ {
		fc.send(":x!u@h INVITE grab :#inv")
	}
	fc.syncPing("a")
	if n := fc.countSeen("JOIN"); n != 1 {
		t.Fatalf("%d JOIN lines", n)
	}
	if n := fc.countSeen("PRIVMSG ChanServ"); n != 1 {
		t.Fatalf("%d invite commands", n)
	}
}

// serveRefusals answers every JOIN with the numeric for d, and returns the
// times at which JOIN lines arrived.
func serveRefusals(fc *fakeConn, code int, d time.Duration) []time.Time {
	var joins []time.Time
	end := time.After(d)
	for {
		select {
		case l, ok := <-fc.in:
			if !ok {
				return joins
			}
			if strings.HasPrefix(l, "JOIN ") {
				joins = append(joins, time.Now())
				fc.send(fmt.Sprintf(":srv %d grab #announce :refused", code))
			}
		case <-end:
			return joins
		}
	}
}

// A server that refuses every JOIN must see a bounded number of JOINs, with
// slow codes spaced by SlowRetry and growing codes not faster than doubling.
func TestAdv2JoinRefusalCodesSpacing(t *testing.T) {
	slow := []int{474, 477, 405, 403, 437, 520}
	fast := []int{471, 473, 475}
	for _, code := range append(append([]int{}, slow...), fast...) {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			h := newHarness(t, func(c *Config) {
				c.Timing.SlowRetry = 80 * time.Millisecond
				c.Timing.RejoinMin = 10 * time.Millisecond
				c.Timing.RejoinMax = 40 * time.Millisecond
			}).start()
			fc := h.srv.accept()
			fc.register("grab")
			joins := serveRefusals(fc, code, 350*time.Millisecond)
			isSlow := code != 471 && code != 473 && code != 475
			if isSlow {
				if len(joins) < 3 || len(joins) > 6 {
					t.Fatalf("code %d: %d JOINs in 350ms with an 80ms slow retry", code, len(joins))
				}
				for i := 1; i < len(joins); i++ {
					if g := joins[i].Sub(joins[i-1]); g < 70*time.Millisecond {
						t.Fatalf("code %d: gap %v is shorter than the slow retry", code, g)
					}
				}
				return
			}
			if len(joins) < 5 || len(joins) > 20 {
				t.Fatalf("code %d: %d JOINs in 350ms", code, len(joins))
			}
		})
	}
	t.Run("476", func(t *testing.T) {
		h := newHarness(t, func(c *Config) { c.Timing.SlowRetry = 50 * time.Millisecond }).start()
		fc := h.srv.accept()
		fc.register("grab")
		if joins := serveRefusals(fc, 476, 200*time.Millisecond); len(joins) != 1 {
			t.Fatalf("%d JOINs for a bad mask", len(joins))
		}
	})
}

// Timers armed in one connection must not act in the next one.
func TestAdv2RetryTimersDieWithTheConnection(t *testing.T) {
	h := newHarness(t, func(c *Config) {
		c.Timing.SlowRetry = 120 * time.Millisecond
		c.Timing.JoinConfirm = 100 * time.Millisecond
	}).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expect("JOIN #announce")
	fc.send(":srv 474 grab #announce :banned")
	h.event(EventJoinFailed)
	fc.close()
	h.event(EventDisconnected)
	h.drainEvents()
	fc2 := h.srv.accept()
	fc2.register("grab")
	fc2.expect("JOIN #announce")
	fc2.send(":grab!u@h JOIN #announce")
	h.event(EventJoined)
	time.Sleep(350 * time.Millisecond)
	if n := fc2.countSeen("JOIN"); n != 1 {
		t.Fatalf("%d JOINs on the second connection", n)
	}
	for _, e := range h.drainEvents() {
		if e.Kind == EventJoinFailed {
			t.Fatalf("stale timer reported %+v", e)
		}
	}
}

// A late echo after the join-not-confirmed report cancels the slow retry's
// effect: no second JOIN is written when the retry timer fires.
func TestAdv2LateEchoStopsSlowRetryJoin(t *testing.T) {
	h := newHarness(t, func(c *Config) {
		c.Timing.JoinConfirm = 20 * time.Millisecond
		c.Timing.SlowRetry = 80 * time.Millisecond
	}).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expect("JOIN #announce")
	if e := h.event(EventJoinFailed); e.Reason != "join not confirmed" {
		t.Fatalf("got %+v", e)
	}
	fc.send(":grab!u@h JOIN #announce")
	h.event(EventJoined)
	time.Sleep(250 * time.Millisecond)
	if n := fc.countSeen("JOIN"); n != 1 {
		t.Fatalf("%d JOINs", n)
	}
}

// JOIN confirm must not fire for a channel that confirmed under a different
// spelling, including after CASEMAPPING changed mid-session.
func TestAdv2CaseMappingChangeKeepsJoinConfirm(t *testing.T) {
	h := newHarness(t, func(c *Config) {
		c.Timing.JoinConfirm = 80 * time.Millisecond
		c.Channels = []Channel{{Name: "#Announce"}}
	}).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expect("JOIN #Announce")
	fc.send(":srv 005 grab CASEMAPPING=ascii :are supported")
	h.event(EventCaseMapping)
	fc.send(":grab!u@h JOIN #ANNOUNCE")
	h.event(EventJoined)
	time.Sleep(200 * time.Millisecond)
	for _, e := range h.drainEvents() {
		if e.Kind == EventJoinFailed {
			t.Fatalf("unexpected %+v", e)
		}
	}
	if n := fc.countSeen("JOIN"); n != 1 {
		t.Fatalf("%d JOINs", n)
	}
}

// Registration deadline: a welcome that arrives in time is never followed by
// a drop from the deadline timer.
func TestAdv2RegistrationDeadlineDoesNotFireAfterWelcome(t *testing.T) {
	h := newHarness(t, func(c *Config) { c.Timing.RegisterWait = 80 * time.Millisecond }).start()
	fc := h.srv.accept()
	fc.register("grab")
	h.event(EventRegistered)
	time.Sleep(250 * time.Millisecond)
	fc.syncPing("alive")
	for _, e := range h.drainEvents() {
		if e.Kind == EventDisconnected {
			t.Fatalf("dropped after registration: %+v", e)
		}
	}
}

// A capability list that arrives after CapWait is still honoured: NICK and
// USER go out once, CAP END follows, and the welcome completes registration.
func TestAdv2SlowCapListStillRegisters(t *testing.T) {
	h := newHarness(t, func(c *Config) {
		c.Timing.CapWait = 40 * time.Millisecond
		c.Timing.RegisterWait = 2 * time.Second
	}).start()
	fc := h.srv.accept()
	fc.expect("CAP LS 302")
	fc.expect("NICK ")
	fc.expect("USER ")
	fc.send(":srv CAP * LS :multi-prefix")
	fc.expect("CAP END")
	fc.welcome("grab")
	h.event(EventRegistered)
	fc.syncPing("a")
	if n := fc.countSeen("NICK "); n != 1 {
		t.Fatalf("NICK sent %d times", n)
	}
	if n := fc.countSeen("USER "); n != 1 {
		t.Fatalf("USER sent %d times", n)
	}
}

// A registration that sits at the deadline in the middle of SASL is dropped
// and retried, not left hanging.
func TestAdv2RegistrationDeadlineDuringSASL(t *testing.T) {
	h := newHarness(t, func(c *Config) {
		c.SASL = SASL{Account: "a", Password: "p"}
		c.Timing.RegisterWait = 150 * time.Millisecond
		c.Timing.CapWait = time.Hour
	}).start()
	fc := h.srv.accept()
	fc.expect("CAP LS 302")
	fc.send(":srv CAP * LS :sasl=PLAIN")
	fc.expect("CAP REQ")
	fc.send(":srv CAP grab ACK :sasl")
	fc.expect("AUTHENTICATE PLAIN")
	fc.send("AUTHENTICATE +")
	fc.expect("AUTHENTICATE ")
	e := h.event(EventDisconnected)
	if IsFatal(e.Err) || !strings.Contains(e.Err.Error(), "registration deadline") {
		t.Fatalf("got %v", e.Err)
	}
	h.srv.accept().expect("CAP LS 302")
}

// readAll collects every line until the server side sees the close.
func (fc *fakeConn) readAll() []string {
	var out []string
	timeout := time.After(waitLimit)
	for {
		select {
		case l, ok := <-fc.in:
			if !ok {
				return out
			}
			out = append(out, l)
		case <-timeout:
			fc.t.Fatal("client did not hang up")
		}
	}
}

// QUIT is the last thing sent, exactly once, with fixed text, whatever the
// configured values contain, and a second cancel changes nothing.
func TestAdv2QuitOnCancel(t *testing.T) {
	for _, phase := range []string{"before welcome", "after join", "limiter sleeping"} {
		t.Run(phase, func(t *testing.T) {
			h := newHarness(t, func(c *Config) {
				c.Nick = "gr\u00e4b;QUIT"
				c.ServerPassword = "pw :QUIT :evil"
				c.RealName = "real QUIT :x"
				c.Channels = []Channel{{Name: "#announce", Key: "QUIT"}}
				if phase == "limiter sleeping" {
					c.Timing.SendBurst = 2
					c.Timing.SendInterval = time.Hour
				}
			}).start()
			fc := h.srv.accept()
			switch phase {
			case "before welcome":
				fc.expect("CAP LS 302")
			case "after join":
				fc.expect("CAP LS 302")
				fc.send(":srv CAP * LS :")
				fc.expect("CAP END")
				fc.send(":srv 001 gr\u00e4b;QUIT :Welcome")
				fc.expect("JOIN #announce")
			case "limiter sleeping":
				fc.expect("PASS ")
				fc.expect("CAP LS 302")
				time.Sleep(30 * time.Millisecond)
			}
			start := time.Now()
			h.cancel()
			h.cancel()
			lines := fc.readAll()
			if time.Since(start) > time.Second {
				t.Fatalf("hang up took %v", time.Since(start))
			}
			quits := 0
			for i, l := range lines {
				if strings.Contains(l, "QUIT") && !strings.HasPrefix(l, "NICK ") && !strings.HasPrefix(l, "PASS ") && !strings.HasPrefix(l, "USER ") && !strings.HasPrefix(l, "JOIN ") {
					quits++
					if l != "QUIT :bye" || i != len(lines)-1 {
						t.Fatalf("QUIT line %q at %d of %d: %q", l, i, len(lines), lines)
					}
				}
			}
			if quits != 1 {
				t.Fatalf("%d QUIT lines: %q", quits, lines)
			}
		})
	}
}

// Cancel while a dial that ignores its context is stuck, then the dial
// returns a connection: that connection is closed and nothing is written.
func TestAdv2LateDialConnectionClosedWithoutWrites(t *testing.T) {
	leakCheck(t)
	cs, ss := net.Pipe()
	t.Cleanup(func() { ss.Close() })
	release := make(chan struct{})
	cl, err := NewClient(Config{Server: "x:1", Nick: "grab", Timing: fastTiming(),
		Dial: func(ctx context.Context, n, a string) (net.Conn, error) {
			<-release
			return cs, nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- cl.Run(ctx) }()
	time.Sleep(20 * time.Millisecond)
	cancel()
	cancel()
	if err := <-done; err != context.Canceled {
		t.Fatalf("got %v", err)
	}
	close(release)
	ss.SetReadDeadline(time.Now().Add(time.Second))
	buf := make([]byte, 64)
	n, err := ss.Read(buf)
	if n != 0 || err == nil {
		t.Fatalf("late connection received %q", buf[:n])
	}
}

// Five 433 replies and a ban notice both wait the long delay on every cycle,
// never less.
func TestAdv2LongRetryEveryCycle(t *testing.T) {
	h := newHarness(t, func(c *Config) { c.Timing.LongRetry = 250 * time.Millisecond }).start()
	fc := h.srv.accept()
	fc.expect("NICK grab")
	for i := 0; i < 6; i++ {
		fc.send(":srv 433 * x :in use")
	}
	h.event(EventDisconnected)
	start := time.Now()
	fc2 := h.srv.accept()
	if d := time.Since(start); d < 240*time.Millisecond {
		t.Fatalf("after 433 reconnected in %v", d)
	}
	fc2.register("grab")
	fc2.send("ERROR :Closing Link: host (K-Lined)")
	h.event(EventDisconnected)
	start = time.Now()
	h.srv.accept()
	if d := time.Since(start); d < 240*time.Millisecond {
		t.Fatalf("after a ban notice reconnected in %v", d)
	}
}

func TestAdv2CancelInterruptsLongRetry(t *testing.T) {
	h := newHarness(t, func(c *Config) { c.Timing.LongRetry = time.Hour }).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.send("ERROR :Closing Link: host (Banned)")
	h.event(EventDisconnected)
	time.Sleep(30 * time.Millisecond)
	start := time.Now()
	h.cancel()
	select {
	case err := <-h.done:
		if err != context.Canceled {
			t.Fatalf("got %v", err)
		}
		h.done <- err
	case <-time.After(time.Second):
		t.Fatal("Run did not leave the long retry wait")
	}
	if time.Since(start) > 500*time.Millisecond {
		t.Fatal("slow exit")
	}
}

// The long retry must not turn into a busy loop: while it waits, the server
// sees no connection attempts, even for repeated bans.
func TestAdv2LongRetryNoBusyLoop(t *testing.T) {
	var dials atomic.Int32
	h := newHarness(t, func(c *Config) {
		c.Timing.LongRetry = time.Hour
		inner := c.Dial
		c.Dial = func(ctx context.Context, n, a string) (net.Conn, error) {
			dials.Add(1)
			return inner(ctx, n, a)
		}
	}).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.send("ERROR :Closing Link: host (G-Lined)")
	h.event(EventDisconnected)
	time.Sleep(300 * time.Millisecond)
	if n := dials.Load(); n != 1 {
		t.Fatalf("%d dials during the long retry", n)
	}
}

// Callbacks that call back into the client must not deadlock.
func TestAdv2CallbacksReenterClient(t *testing.T) {
	var hp *harness
	var seen atomic.Int32
	h := newHarness(t, func(c *Config) {
		c.OnEvent = func(e Event) {
			if e.Kind == EventCaseMapping {
				_ = hp.cl.CaseMapping()
				_ = hp.cl.Dropped()
				seen.Add(1)
			}
			hp.events <- e
		}
		c.OnMessage = func(m Message) {
			_ = hp.cl.CaseMapping()
			hp.msgs <- m
		}
	})
	hp = h
	h.start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.send(":srv 005 grab CASEMAPPING=ascii :x")
	fc.send(":Bot!u@h PRIVMSG #announce :hello")
	h.message()
	fc.syncPing("a")
	if seen.Load() != 1 || h.cl.CaseMapping() != CaseASCII {
		t.Fatalf("case mapping callback not seen: %d", seen.Load())
	}
}

// A callback may cancel the context itself.
func TestAdv2CallbackCancelsContext(t *testing.T) {
	var hp *harness
	h := newHarness(t, func(c *Config) {
		c.OnMessage = func(m Message) { hp.cancel() }
	})
	hp = h
	h.start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.send(":Bot!u@h PRIVMSG #announce :stop")
	select {
	case err := <-h.done:
		if err != context.Canceled {
			t.Fatalf("got %v", err)
		}
		h.done <- err
	case <-time.After(time.Second):
		t.Fatal("Run did not return")
	}
	fc.expectClosed()
}

// A panic in OnEvent for a disconnect, which Run itself emits, must not
// take the process down like a panic inside a session does not.
func TestAdv2PanicInRunLevelEvent(t *testing.T) {
	knownBug(t, "a panic in OnEvent for Disconnected or Fatal, emitted by Run outside the session, is not recovered")
	h := newHarness(t, func(c *Config) {
		c.OnEvent = func(e Event) {
			if e.Kind == EventDisconnected {
				panic("boom")
			}
		}
	})
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	res := make(chan any, 1)
	go func() {
		defer func() { res <- recover() }()
		_ = h.cl.Run(ctx)
	}()
	fc := h.srv.accept()
	fc.register("grab")
	fc.close()
	select {
	case r := <-res:
		if r != nil {
			t.Fatalf("Run panicked: %v", r)
		}
	case <-time.After(time.Second):
	}
}

// Misuse: RunOnce with a cancelled context never dials; a client can be run
// again after Run returned.
func TestAdv2RunMisuse(t *testing.T) {
	var dials atomic.Int32
	h := newHarness(t, func(c *Config) {
		inner := c.Dial
		c.Dial = func(ctx context.Context, n, a string) (net.Conn, error) {
			dials.Add(1)
			return inner(ctx, n, a)
		}
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := h.cl.RunOnce(ctx); err != context.Canceled {
		t.Fatalf("got %v", err)
	}
	if err := h.cl.Run(ctx); err != context.Canceled {
		t.Fatalf("got %v", err)
	}
	if dials.Load() != 0 {
		t.Fatal("dialled with a cancelled context")
	}
	for i := 0; i < 2; i++ {
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() { done <- h.cl.Run(ctx) }()
		fc := h.srv.accept()
		fc.register("grab")
		h.event(EventRegistered)
		cancel()
		select {
		case err := <-done:
			if err != context.Canceled {
				t.Fatalf("run %d: %v", i, err)
			}
		case <-time.After(time.Second):
			t.Fatalf("run %d did not stop", i)
		}
	}
}
