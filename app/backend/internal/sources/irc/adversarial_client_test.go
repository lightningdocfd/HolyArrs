package irc

import (
	"context"
	"net"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// confirmedBug skips a test that documents a confirmed defect. Set
// ADV_RUN_BUGS=1 to run it and watch it fail.
func confirmedBug(t *testing.T, why string) {
	t.Helper()
	if os.Getenv("ADV_RUN_BUGS") != "" {
		return
	}
	t.Skip("BUG: " + why)
}

func (fc *fakeConn) countSeen(prefix string) int {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	n := 0
	for _, l := range fc.seen {
		if strings.HasPrefix(l, prefix) {
			n++
		}
	}
	return n
}

// syncPing makes sure the client has processed everything sent so far.
func (fc *fakeConn) syncPing(tok string) {
	fc.t.Helper()
	fc.send("PING :" + tok)
	fc.expect("PONG :" + tok)
}

// Expected: a channel that keeps failing backs off up to the cap and stays
// there. Actual: the attempt counter resets whenever the gap between two
// failures exceeds StableAfter, so once the delay passes StableAfter the
// delay drops back to RejoinMin (sawtooth, never reaches the 5 minute cap).
// Fix: reset only after the channel stayed joined for StableAfter.
func TestAdvRejoinBackoffNeverResetsWhileFailing(t *testing.T) {
	confirmedBug(t, "rejoin delay resets to RejoinMin once delay exceeds StableAfter, because lastFail measures time since last failure and not time joined")
	h := newHarness(t, func(c *Config) {
		c.Timing.RejoinMin = 20 * time.Millisecond
		c.Timing.RejoinMax = 2 * time.Second
		c.Timing.StableAfter = 250 * time.Millisecond
	}).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expect("JOIN #announce")
	var gaps []time.Duration
	for i := 0; i < 8; i++ {
		start := time.Now()
		fc.send(":srv 475 grab #announce :Cannot join channel (+k)")
		fc.expect("JOIN #announce")
		gaps = append(gaps, time.Since(start))
	}
	for i := 1; i < len(gaps); i++ {
		if gaps[i]+15*time.Millisecond < gaps[i-1] {
			t.Fatalf("delay shrank while the channel kept failing: %v", gaps)
		}
	}
}

// Same defect for KICK loops.
func TestAdvKickRejoinBackoffNeverResets(t *testing.T) {
	confirmedBug(t, "kick rejoin delay resets once delay exceeds StableAfter (same counter logic as join failures)")
	h := newHarness(t, func(c *Config) {
		c.Timing.RejoinMin = 20 * time.Millisecond
		c.Timing.RejoinMax = 2 * time.Second
		c.Timing.StableAfter = 250 * time.Millisecond
	}).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expect("JOIN #announce")
	var gaps []time.Duration
	for i := 0; i < 8; i++ {
		fc.send(":grab!u@h JOIN #announce")
		start := time.Now()
		fc.send(":op!u@h KICK #announce grab :no")
		fc.expect("JOIN #announce")
		gaps = append(gaps, time.Since(start))
	}
	for i := 1; i < len(gaps); i++ {
		if gaps[i]+15*time.Millisecond < gaps[i-1] {
			t.Fatalf("delay shrank under repeated kicks: %v", gaps)
		}
	}
}

// Expected: SASL that is slow to answer (services can take many seconds)
// still succeeds. Actual: the CapWait timer is an overall deadline for the
// whole registration and is fatal when SASL is wanted, so a login that
// takes longer than CapWait stops the client for good with ErrFatal.
// Fix: cancel the timer once CAP LS has been answered, or make that timer
// non fatal after the exchange began.
func TestAdvSlowSASLIsNotFatal(t *testing.T) {
	confirmedBug(t, "CapWait timer is fatal even after the server answered CAP LS; slow SASL (> CapWait) kills the client permanently")
	h := newHarness(t, func(c *Config) { c.SASL = SASL{"acct", "pw"} }).start() // CapWait 100ms
	fc := h.srv.accept()
	saslServer(t, fc, "sasl")
	fc.expectExact("AUTHENTICATE ")
	time.Sleep(300 * time.Millisecond)
	fc.send(":srv 903 grab :ok")
	fc.expectExact("CAP END")
}

// Expected: joins wait for the identify result. Actual: any NOTICE from
// NickServ ends the wait, including the "this nickname is registered"
// prompt that services send right after the welcome.
// Fix: look for the success wording / numerics, or wait a short settle time.
func TestAdvNickServPromptDoesNotTriggerJoin(t *testing.T) {
	confirmedBug(t, "first NickServ NOTICE (the identify prompt) releases joins before IDENTIFY is confirmed")
	h := newHarness(t, func(c *Config) {
		c.NickServPassword = "nspw"
		c.Timing.NickServWait = time.Hour
	}).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expectExact("PRIVMSG NickServ :IDENTIFY nspw")
	fc.send(":NickServ!s@services NOTICE grab :This nickname is registered. Please identify.")
	fc.syncPing("a")
	if fc.sawLine("JOIN") {
		t.Fatal("joined before services confirmed the identify")
	}
}

// Expected: jitter still spreads reconnects at the cap. Actual: the jitter
// is added and then clamped to the cap, so every client at the cap waits
// exactly the cap (thundering herd).
// Fix: apply jitter below the cap (subtract) or clamp before adding.
func TestAdvBackoffKeepsJitterAtCap(t *testing.T) {
	confirmedBug(t, "backoff() clamps jitter away at the 5 minute cap, so all clients reconnect in lockstep")
	a := backoff(20, 5*time.Second, 5*time.Minute, 0)
	b := backoff(20, 5*time.Second, 5*time.Minute, 0.9)
	if a == b {
		t.Fatalf("no jitter at cap: %v == %v", a, b)
	}
}

func TestAdvBackoffMonotoneAndBounded(t *testing.T) {
	prev := time.Duration(0)
	for i := 0; i < 200; i++ {
		d := backoff(i, 5*time.Second, 5*time.Minute, 0.999)
		if d < 5*time.Second || d > 5*time.Minute {
			t.Fatalf("attempt %d out of range: %v", i, d)
		}
		if d < prev {
			t.Fatalf("attempt %d shrank: %v < %v", i, d, prev)
		}
		prev = d
	}
	if d := backoff(0, 5*time.Second, 5*time.Minute, 0); d != 5*time.Second {
		t.Fatalf("first delay %v", d)
	}
}

// Expected: a panicking callback does not leave the socket open. Actual: the
// panic unwinds past RunOnce before the connection is closed and before
// session.finish, so the socket and the reader goroutine leak.
// Fix: defer conn.Close and s.finish in RunOnce, or recover in the session.
func TestAdvCallbackPanicClosesConnection(t *testing.T) {
	confirmedBug(t, "panic in OnMessage leaks the connection and reader goroutine (cleanup is not deferred)")
	h := newHarness(t, func(c *Config) { c.OnMessage = func(Message) { panic("boom") } })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	panicked := make(chan any, 1)
	go func() {
		defer func() { panicked <- recover() }()
		_ = h.cl.Run(ctx)
	}()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expect("JOIN #announce")
	fc.send(":Bot!b@h PRIVMSG #announce :hi")
	select {
	case <-panicked:
	case <-time.After(waitLimit):
		t.Fatal("no panic reached the caller")
	}
	fc.expectClosed()
}

// Expected: cancel returns Run within 1 s even if the injected Dial ignores
// its context. Actual: Run blocks inside Dial. Only a misbehaving Dial
// triggers it, so this is low severity.
// Fix: run Dial in a goroutine and select on ctx.Done.
func TestAdvCancelWhileDialIgnoresContext(t *testing.T) {
	confirmedBug(t, "Run cannot be cancelled while a Dial that ignores ctx is blocked")
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	cl, err := NewClient(Config{Server: "x:1", Nick: "grab", Dial: func(ctx context.Context, n, a string) (net.Conn, error) {
		<-release
		return nil, context.Canceled
	}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- cl.Run(ctx) }()
	time.Sleep(30 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run still blocked in Dial")
	}
}

// Expected: cancel while the peer never reads (write blocked) returns fast.
func TestAdvCancelWhileWriteBlocked(t *testing.T) {
	leakCheck(t)
	cs, ss := net.Pipe()
	t.Cleanup(func() { ss.Close() })
	cl, err := NewClient(Config{Server: "x:1", Nick: "grab", Timing: fastTiming(),
		Dial: func(ctx context.Context, n, a string) (net.Conn, error) { return cs, nil }})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- cl.Run(ctx) }()
	time.Sleep(50 * time.Millisecond)
	start := time.Now()
	cancel()
	select {
	case err := <-done:
		if err != context.Canceled {
			t.Fatalf("got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Run did not return with a blocked write")
	}
	if time.Since(start) > 500*time.Millisecond {
		t.Fatalf("slow: %v", time.Since(start))
	}
}

// Expected: cancel while the TLS handshake hangs returns fast.
func TestAdvCancelDuringTLSHandshake(t *testing.T) {
	h := newHarness(t, func(c *Config) { c.TLS = true })
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- h.cl.Run(ctx) }()
	fc := h.srv.accept() // accepts TCP, never speaks TLS
	_ = fc
	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run stuck in TLS handshake")
	}
}

// Expected: cancel while waiting for a SASL answer returns fast.
func TestAdvCancelDuringSASLWait(t *testing.T) {
	h := newHarness(t, func(c *Config) { c.SASL = SASL{"a", "b"}; c.Timing.CapWait = time.Hour }).start()
	fc := h.srv.accept()
	saslServer(t, fc, "sasl")
	fc.expectExact("AUTHENTICATE ")
	start := time.Now()
	h.cancel()
	select {
	case err := <-h.done:
		if err != context.Canceled {
			t.Fatalf("got %v", err)
		}
		h.done <- err
	case <-time.After(time.Second):
		t.Fatal("no return")
	}
	if time.Since(start) > 500*time.Millisecond {
		t.Fatal("slow")
	}
}

// Two concurrent Runs on one client must not race or deadlock.
func TestAdvDoubleRunConcurrent(t *testing.T) {
	h := newHarness(t, nil).start()
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); _ = h.cl.Run(ctx) }()
	a := h.srv.accept()
	b := h.srv.accept()
	a.register("grab")
	b.register("grab")
	_ = h.cl.CaseMapping()
	cancel()
	wg.Wait()
}

// Expected: a repeated 001 changes nothing. Actual (if bug): IDENTIFY is
// sent again and a second Registered event is emitted.
func TestAdvDuplicateWelcomeIsIdempotent(t *testing.T) {
	confirmedBug(t, "a second 001 re-sends NickServ IDENTIFY and emits Registered again")
	h := newHarness(t, func(c *Config) { c.NickServPassword = "pw" }).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expect("JOIN #announce")
	fc.welcome("grab")
	fc.syncPing("w")
	if n := fc.countSeen("PRIVMSG NickServ"); n != 1 {
		t.Fatalf("IDENTIFY sent %d times", n)
	}
	if n := fc.countSeen("JOIN "); n != 1 {
		t.Fatalf("JOIN sent %d times", n)
	}
}

// Expected: nothing but CAP/PASS goes out before registration. An INVITE
// during capability negotiation must not make the client JOIN yet.
func TestAdvInviteBeforeRegistration(t *testing.T) {
	confirmedBug(t, "INVITE received before 001 makes the client send JOIN before NICK/USER")
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.expect("CAP LS 302")
	fc.send(":x!u@h INVITE grab #announce")
	fc.send(":srv CAP * LS :a")
	for {
		l := fc.next()
		if strings.HasPrefix(l, "JOIN") {
			t.Fatalf("JOIN before registration: %q", l)
		}
		if strings.HasPrefix(l, "USER") {
			break
		}
	}
	_ = h
}

// Expected: a bogus PING with a CR inside is answered or ignored. Actual: the
// PONG is refused by the control character check and the session ends, so a
// server line makes us reconnect.
func TestAdvPingWithCRDoesNotKillSession(t *testing.T) {
	confirmedBug(t, "server PING whose argument contains CR makes the PONG fail validation and the connection is dropped")
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expect("JOIN #announce")
	fc.send("PING :a\rb")
	fc.send("PING :ok")
	fc.expect("PONG :ok")
	_ = h
}

// A PING longer than a line we may send (tags let the server send 8 KiB).
func TestAdvLongPingDoesNotKillSession(t *testing.T) {
	confirmedBug(t, "tagged PING with a 600 byte argument makes PONG exceed 510 bytes and the connection is dropped")
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expect("JOIN #announce")
	fc.send("PING :" + strings.Repeat("a", 600))
	fc.send("PING :ok")
	fc.expect("PONG :ok")
	_ = h
}

// Giant line without newline, then 1M tiny lines, then real traffic.
func TestAdvResourceAbuseStillResponsive(t *testing.T) {
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expect("JOIN #announce")
	fc.c.Write([]byte(strings.Repeat("A", 20<<20)))
	fc.c.Write([]byte("\r\n"))
	chunk := strings.Repeat("\r\n", 1<<16)
	for i := 0; i < 4; i++ { // 256k empty lines
		fc.c.Write([]byte(chunk))
	}
	small := strings.Repeat("x\r\n", 1<<16)
	for i := 0; i < 4; i++ { // 256k one-letter commands
		fc.c.Write([]byte(small))
	}
	start := time.Now()
	fc.send("PING :alive")
	for {
		select {
		case l := <-fc.in:
			if l == "PONG :alive" {
				t.Logf("responsive after %v", time.Since(start))
				goto done
			}
		case <-time.After(30 * time.Second):
			t.Fatal("no PONG within 30s")
		}
	}
done:
	if h.cl.Dropped() != 1 {
		t.Fatalf("dropped %d", h.cl.Dropped())
	}
}

// Slow drip: one byte at a time, line assembled, no early delivery.
func TestAdvSlowDripBytes(t *testing.T) {
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expect("JOIN #announce")
	raw := ":Bot!b@h PRIVMSG #announce :drip\r\n"
	for i := 0; i < len(raw); i++ {
		fc.c.Write([]byte{raw[i]})
		if i < len(raw)-2 {
			h.noMessage2()
		}
	}
	if m := h.message(); m.Text != "drip" {
		t.Fatalf("got %+v", m)
	}
}

func (h *harness) noMessage2() {
	select {
	case m := <-h.msgs:
		h.t.Fatalf("early message %+v", m)
	default:
	}
}

// Messages: CTCP, NOTICE, private messages, prefix-less lines.
func TestAdvMessageKinds(t *testing.T) {
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expect("JOIN #announce")
	fc.send(":Bot!b@h PRIVMSG #announce :\x01VERSION\x01")
	fc.send(":Bot!b@h PRIVMSG grab :private")
	fc.send(":Bot!b@h PRIVMSG @#announce :statusmsg")
	fc.send(":Bot!b@h PRIVMSG #announce")
	fc.send(":Bot!b@h NOTICE #announce :note")
	m := h.message()
	if m.Text != "note" || !m.Notice {
		t.Fatalf("got %+v", m)
	}
	fc.send(":Bot!b@h PRIVMSG #announce :\x01ACTION waves")
	if m := h.message(); m.Text != "waves" {
		t.Fatalf("got %+v", m)
	}
	h.noMessage()
}

// A server may set CHANTYPES so nick-like targets count as channels; make
// sure ordinary channel prefixes do not leak private messages.
func TestAdvPrivateMessageNeverDelivered(t *testing.T) {
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expect("JOIN #announce")
	fc.send(":Bot!b@h PRIVMSG grab :hello")
	fc.send(":Bot!b@h PRIVMSG #announce :ok")
	if m := h.message(); m.Text != "ok" {
		t.Fatalf("got %+v", m)
	}
}

// Reconnect storm: a server that accepts and drops at once must be met with
// growing delays.
func TestAdvReconnectStormBacksOff(t *testing.T) {
	leakCheck(t)
	var mu sync.Mutex
	var times []time.Time
	cl, err := NewClient(Config{Server: "x:1", Nick: "grab",
		Timing: Timing{BackoffMin: 10 * time.Millisecond, BackoffMax: 80 * time.Millisecond, StableAfter: time.Hour},
		Jitter: func() float64 { return 0 },
		Dial: func(ctx context.Context, n, a string) (net.Conn, error) {
			mu.Lock()
			times = append(times, time.Now())
			mu.Unlock()
			c, s := net.Pipe()
			s.Close()
			return c, nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 600*time.Millisecond)
	defer cancel()
	_ = cl.Run(ctx)
	mu.Lock()
	defer mu.Unlock()
	if len(times) < 5 {
		t.Fatalf("only %d dials", len(times))
	}
	if g := times[3].Sub(times[2]); g < 35*time.Millisecond {
		t.Fatalf("third gap %v did not grow", g)
	}
	if len(times) > 14 {
		t.Fatalf("%d dials in 600ms: no real backoff", len(times))
	}
}

// Expected: a connection that never registered does not count as stable.
// Actual: uptime is measured from dial, so a server that accepts and then
// idles past StableAfter resets the backoff on every cycle.
// Fix: count stability from registration (001).
func TestAdvUnregisteredConnectionNotStable(t *testing.T) {
	confirmedBug(t, "backoff resets after StableAfter of uptime even if the server never sent 001")
	var mu sync.Mutex
	var times []time.Time
	cl, err := NewClient(Config{Server: "x:1", Nick: "grab",
		Timing: Timing{BackoffMin: 20 * time.Millisecond, BackoffMax: time.Second, StableAfter: 30 * time.Millisecond, IdleTimeout: 40 * time.Millisecond, PingTimeout: 10 * time.Millisecond, CapWait: time.Hour},
		Jitter: func() float64 { return 0 },
		Dial: func(ctx context.Context, n, a string) (net.Conn, error) {
			mu.Lock()
			times = append(times, time.Now())
			mu.Unlock()
			c, s := net.Pipe()
			go func() { // swallow writes, say nothing
				buf := make([]byte, 4096)
				for {
					if _, err := s.Read(buf); err != nil {
						return
					}
				}
			}()
			return c, nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 900*time.Millisecond)
	defer cancel()
	_ = cl.Run(ctx)
	mu.Lock()
	defer mu.Unlock()
	if len(times) < 4 {
		t.Fatalf("%d dials", len(times))
	}
	// Each cycle is about 50ms of silence plus the delay; with growth the
	// fourth gap must clearly exceed the first.
	if g1, g3 := times[1].Sub(times[0]), times[3].Sub(times[2]); g3 < g1+30*time.Millisecond {
		t.Fatalf("backoff did not grow for silent server: %v then %v", g1, g3)
	}
}

// Expected: a Dial returning (nil, nil) is an error, not a panic.
func TestAdvDialNilConn(t *testing.T) {
	confirmedBug(t, "Dial returning (nil, nil) panics with a nil pointer instead of returning an error")
	cl, err := NewClient(Config{Server: "x:1", Nick: "grab",
		Dial: func(ctx context.Context, n, a string) (net.Conn, error) { return nil, nil }})
	if err != nil {
		t.Fatal(err)
	}
	if err := cl.RunOnce(context.Background()); err == nil {
		t.Fatal("no error")
	}
}

// Tens of thousands of channels must not make setup slow or quadratic.
func TestAdvManyChannelsSetup(t *testing.T) {
	var chans []Channel
	for i := 0; i < 20000; i++ {
		chans = append(chans, Channel{Name: "#c" + strings.Repeat("x", i%50) + string(rune('a'+i%26)) + itoa(i)})
	}
	start := time.Now()
	_, err := NewClient(Config{Server: "x:1", Nick: "n", Channels: chans, Dial: func(context.Context, string, string) (net.Conn, error) { return nil, nil }})
	if err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("slow: %v", time.Since(start))
	}
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b []byte
	for ; i > 0; i /= 10 {
		b = append([]byte{byte('0' + i%10)}, b...)
	}
	return string(b)
}

// Capability list from the server must not grow without bound.
// Expected: a cap on stored capabilities (or none stored after CAP END).
func TestAdvCapabilityListBounded(t *testing.T) {
	confirmedBug(t, "CAP LS entries are stored in an unbounded map and accepted even after registration (server can grow memory without limit)")
	c := &Client{cfg: Config{Nick: "n"}, tim: Timing{}.withDefaults(), invites: map[string]inviteCmd{}}
	cs, ss := net.Pipe()
	defer cs.Close()
	defer ss.Close()
	go func() {
		buf := make([]byte, 4096)
		for {
			if _, err := ss.Read(buf); err != nil {
				return
			}
		}
	}()
	s := newSession(context.Background(), c, cs)
	s.reg.capLS = map[string]string{}
	s.reg.registered = true
	n := 0
	for i := 0; i < 300; i++ {
		var b strings.Builder
		b.WriteString(":srv CAP * LS * :")
		for j := 0; j < 700; j++ {
			b.WriteString("c")
			b.WriteString(itoa(n))
			b.WriteString(" ")
			n++
		}
		_ = s.handleRaw(b.String())
	}
	if len(s.reg.capLS) > 10000 {
		t.Fatalf("%d capabilities stored", len(s.reg.capLS))
	}
}

// Colliding channel names under the default mapping: both configured names
// are the same channel for the server, so one JOIN suffices, but the key of
// the first one must not be silently lost.
func TestAdvChannelCollisionKeepsKey(t *testing.T) {
	confirmedBug(t, "channels that fold to the same name overwrite each other's state; the first config (and its key) is dropped")
	h := newHarness(t, func(c *Config) {
		c.Channels = []Channel{{Name: "#a[", Key: "k1"}, {Name: "#a{"}}
	}).start()
	fc := h.srv.accept()
	fc.register("grab")
	l := fc.expect("JOIN ")
	if !strings.Contains(l, "k1") {
		t.Fatalf("key lost: %q", l)
	}
}

// Server-supplied nick (from 001) goes into the invite text. A CR in it
// must be refused, not sent.
func TestAdvInviteNickFromServerWithCR(t *testing.T) {
	h := newHarness(t, func(c *Config) {
		c.Channels = []Channel{{Name: "#announce", InviteCommand: "msg Serv invite {nick} {channel}"}}
	}).start()
	fc := h.srv.accept()
	fc.expect("CAP LS 302")
	fc.send(":srv CAP * LS :a")
	fc.expect("USER ")
	fc.send(":srv 001 gr\rab :Welcome")
	e := h.event(EventJoinFailed)
	if e.Channel != "#announce" {
		t.Fatalf("got %+v", e)
	}
	fc.syncPing("z")
	if fc.sawLine("PRIVMSG Serv") {
		t.Fatal("injected text was sent")
	}
}

// Invite template tokens in a server nick are not expanded twice.
func TestAdvInviteTemplateSingleExpansion(t *testing.T) {
	ic, err := parseInvite("msg Serv invite {nick} {channel}")
	if err != nil {
		t.Fatal(err)
	}
	got := ic.expand("{channel}", "#x")
	if got != "invite {channel} #x" {
		t.Fatalf("got %q", got)
	}
}

func TestAdvInviteCommandInjection(t *testing.T) {
	for _, bad := range []string{
		"msg Serv hi\r\nQUIT", "msg Serv hi\nJOIN #x", "msg Serv\x00 hi", "msg :Serv hi", "msg  ", "", "msg Serv",
		"msg Serv " + strings.Repeat("a", 600),
	} {
		if _, err := parseInvite(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	for _, bad := range []string{"#a\r\nQUIT", "#a\nx", "#a\x00", "a", "#a b", "#a,#b", "#a\x07", "&"} {
		_, err := NewClient(Config{Server: "x:1", Nick: "n", Dial: func(context.Context, string, string) (net.Conn, error) { return nil, nil }, Channels: []Channel{{Name: bad}}})
		if err == nil && bad != "&" {
			t.Errorf("channel %q accepted", bad)
		}
	}
	for _, bad := range []string{"k\r\nQUIT", "k\nx", "k\x00", "a b", "a,b"} {
		_, err := NewClient(Config{Server: "x:1", Nick: "n", Dial: func(context.Context, string, string) (net.Conn, error) { return nil, nil }, Channels: []Channel{{Name: "#a", Key: bad}}})
		if err == nil {
			t.Errorf("key %q accepted", bad)
		}
	}
	for _, bad := range []string{"n\r\nQUIT", "n\x00", "n\nx", "a b", ""} {
		_, err := NewClient(Config{Server: "x:1", Nick: bad, Dial: func(context.Context, string, string) (net.Conn, error) { return nil, nil }})
		if err == nil {
			t.Errorf("nick %q accepted", bad)
		}
	}
}

// Nick with space is refused: it would be sent as a trailing parameter and
// the server would see a different nick than configured.
func TestAdvNickWithSpaceRejected(t *testing.T) {
	confirmedBug(t, "Nick containing a space passes validation and is sent as 'NICK :a b'")
	_, err := NewClient(Config{Server: "x:1", Nick: "a b", User: "u", Dial: func(context.Context, string, string) (net.Conn, error) { return nil, nil }})
	if err == nil {
		t.Fatal("accepted nick with a space")
	}
}

// Server password with a space is sent as a trailing parameter correctly.
func TestAdvServerPasswordTrailing(t *testing.T) {
	h := newHarness(t, func(c *Config) { c.ServerPassword = ":a b" }).start()
	fc := h.srv.accept()
	if l := fc.next(); l != "PASS ::a b" {
		t.Fatalf("got %q", l)
	}
}

// ERROR text that merely mentions a ban in other words must not be fatal,
// and a plain closing link must reconnect.
func TestAdvErrorReconnectsAndBanIsFatal(t *testing.T) {
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.send("ERROR :Closing Link: grab[h] (Ping timeout: 240 seconds)")
	fc.expectClosed()
	fc2 := h.srv.accept()
	fc2.register("grab")
	fc2.send("ERROR :Closing Link: grab[h] (You are banned from this server)")
	e := h.event(EventFatal)
	if !IsFatal(e.Err) {
		t.Fatal("not fatal")
	}
}

// A K-line style closing link is as final as a ban.
func TestAdvKLineIsFatal(t *testing.T) {
	confirmedBug(t, "ERROR with K-Lined/G-Lined/AKILL wording is treated as retryable, causing endless reconnects")
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.send("ERROR :Closing Link: grab[h] (K-Lined: spam)")
	e := h.event(EventFatal)
	if !IsFatal(e.Err) {
		t.Fatal("not fatal")
	}
}
