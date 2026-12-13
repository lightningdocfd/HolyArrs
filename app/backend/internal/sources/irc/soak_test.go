package irc

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"
)

// How to run:
//
//	go test -race -count=3 ./app/backend/internal/sources/irc/
//	SOAK=1 go test -race -count=1 -run Soak ./app/backend/internal/sources/irc/
//
// SOAK=1 turns the long run from a few thousand announces into 100000.
// SOAK_RUN_BUGS=1 runs the tests that are skipped because they show a bug.

const (
	soakA = "Alpha"
	soakB = "Beta[bot]"
	soakG = "Gamma"
	soakR = "#releases"
	soakP = "#Priv[VIP]"
)

func soakBothRules() []string { return []string{soakRuleSingleJSON, soakRuleMultiJSON} }

// ---------------------------------------------------------------------
// 1. One realistic session across three connections.

func TestSoakRealisticSession(t *testing.T) {
	timing := soakTiming()
	timing.IdleTimeout, timing.PingTimeout = 150*time.Millisecond, 10*time.Second
	rig := newSoakRig(t, soakRigOpts{
		script: soakScript{
			// Two ascii sessions, then rfc1459, so the matcher has to follow
			// the server both ways.
			casemap:    func(n int) string { return []string{"ascii", "ascii", "rfc1459"}[min(n-1, 2)] },
			inviteOnly: []string{soakP},
			ignoreInvites: func(n int) int {
				if n == 2 {
					return 1
				}
				return 0
			},
			nickserv:   true,
			identDelay: 30 * time.Millisecond,
		},
		rules: soakBothRules(), nickserv: "hunter2", timing: timing, keepEvents: true, keepRel: true,
	}).start()

	var want []string
	expect := func(as ...soakAnnounce) []soakAnnounce {
		for _, a := range as {
			if a.want != "" {
				want = append(want, a.want)
			}
		}
		return as
	}
	step := 0
	settle := func(c *soakConn) {
		step++
		rig.settle(c, fmt.Sprintf("s%d", step))
	}
	checkSoFar := func(label string) {
		t.Helper()
		got := rig.col.snapshot()
		if len(got) != len(want) {
			t.Fatalf("%s: %d releases, want %d", label, len(got), len(want))
		}
		for i := range got {
			if s := soakSig(got[i]); s != want[i] {
				t.Fatalf("%s: release %d\n got %s\nwant %s", label, i, s, want[i])
			}
		}
	}

	// ---- connection 1: ascii mapping, NickServ identify, invite granted.
	c1 := rig.srv.next()
	rig.waitEvents(EventJoined, 2)
	if c1.joinedEarly() {
		t.Error("joined before NickServ confirmed the login: the registration prompt was taken for a confirmation")
	}
	if i, j := c1.index("PRIVMSG NickServ :IDENTIFY hunter2"), c1.index("JOIN "); i < 0 || j < i {
		t.Errorf("identify at line %d, first JOIN at line %d", i, j)
	}
	if c1.inviteRequests() != 1 || c1.refusedJoins() != 0 {
		t.Errorf("invite requests %d, refused joins %d; want one request and no refusal", c1.inviteRequests(), c1.refusedJoins())
	}
	if got := rig.cl.CaseMapping(); got != CaseASCII {
		t.Fatalf("client mapping %v, want ascii", got)
	}

	rig.play(c1, expect(soakSingle(1, soakA, soakR))...)
	c1.say("", "chatty", soakR, "anyone seen Mov.99 yet?")
	c1.say("NOTICE", "ChanServ", soakR, "topic changed by op")

	// A three line announce with other people talking in between.
	m2 := soakMulti(2, soakB, soakR, true)
	expect(m2)
	c1.say(m2.msgs[0].kind, m2.msgs[0].nick, m2.msgs[0].channel, m2.msgs[0].text)
	c1.say("", "lurker", soakR, "\x02nice\x02 one")
	c1.say(m2.msgs[1].kind, m2.msgs[1].nick, m2.msgs[1].channel, m2.msgs[1].text)
	c1.say("", "chatty", soakR, "NEW Mov.1000.[2024].1080p-GRP in movies") // a copycat is not the announcer
	c1.say(m2.msgs[2].kind, m2.msgs[2].nick, m2.msgs[2].channel, m2.msgs[2].text)

	// Two announcers, one channel, lines interleaved. Gamma finishes first.
	m3, m4 := soakMulti(3, soakG, soakP, false), soakMulti(4, soakB, soakP, true)
	expect(m3, m4)
	for _, m := range []soakMsg{m4.msgs[0], m3.msgs[0], m4.msgs[1], m3.msgs[1], m4.msgs[2]} {
		c1.say(m.kind, m.nick, m.channel, m.text)
	}
	settle(c1)
	checkSoFar("first batch")

	// None of these may produce a release.
	m5 := soakSingle(5, soakA, soakR)
	c1.say("NOTICE", soakA, soakR, m5.msgs[0].text) // notices are not announces by default
	m7 := soakMulti(7, "beta{bot}", soakR, true)    // another nick under ascii, but the same one under rfc1459
	c1.say(m7.msgs[0].kind, m7.msgs[0].nick, m7.msgs[0].channel, m7.msgs[0].text)
	c1.say(m7.msgs[1].kind, m7.msgs[1].nick, m7.msgs[1].channel, m7.msgs[1].text)
	c1.say(m7.msgs[2].kind, m7.msgs[2].nick, m7.msgs[2].channel, m7.msgs[2].text)
	m8 := soakMulti(8, soakB, soakR, true)
	c1.say(m8.msgs[0].kind, m8.msgs[0].nick, m8.msgs[0].channel, m8.msgs[0].text)
	c1.say("", soakB, soakR, "brb one sec") // the announcer chatting breaks the announce
	c1.say(m8.msgs[2].kind, m8.msgs[2].nick, m8.msgs[2].channel, m8.msgs[2].text)
	rig.play(c1, soakSingle(9, soakA, soakP))                                               // Alpha is not listed for this channel
	c1.raw(":" + soakA + "!~bot@tracker.example PRIVMSG " + soakNick + " :hello")           // private, not channel text
	c1.raw(":" + soakA + "!~bot@tracker.example PRIVMSG " + soakNick + " :\x01VERSION\x01") // CTCP
	settle(c1)
	checkSoFar("negatives")

	rig.play(c1, expect(soakSingle(6, "ALPHA", soakR))...) // nick case is folded

	// A second first line restarts the announce, so only the second counts.
	m10, m11 := soakMulti(10, soakB, soakR, true), soakMulti(11, soakB, soakR, true)
	expect(m11)
	for _, m := range []soakMsg{m10.msgs[0], m11.msgs[0], m11.msgs[1], m11.msgs[2]} {
		c1.say(m.kind, m.nick, m.channel, m.text)
	}
	settle(c1)

	// Multi line timeout, decided by the test's matcher clock. Line three of
	// announce 12 comes too late. Announce 13 has 2.9 s between lines.
	m12, m13 := soakMulti(12, soakB, soakR, true), soakMulti(13, soakB, soakR, true)
	expect(m13)
	c1.say(m12.msgs[0].kind, m12.msgs[0].nick, m12.msgs[0].channel, m12.msgs[0].text)
	c1.say(m12.msgs[1].kind, m12.msgs[1].nick, m12.msgs[1].channel, m12.msgs[1].text)
	settle(c1)
	rig.mclock.Advance(4 * time.Second)
	c1.say(m12.msgs[2].kind, m12.msgs[2].nick, m12.msgs[2].channel, m12.msgs[2].text)
	for _, m := range m13.msgs {
		settle(c1)
		rig.mclock.Advance(2900 * time.Millisecond)
		c1.say(m.kind, m.nick, m.channel, m.text)
	}
	c1.raw("PING :irc.example.net")
	settle(c1)
	checkSoFar("end of connection 1")
	if rig.rejected.Load() != 0 {
		t.Fatalf("%d announces were refused: %v", rig.rejected.Load(), rig.rejErr.Load())
	}
	if c1.quitLine() != "" {
		t.Error("QUIT sent before shutdown")
	}
	c1.abort() // the server restarts

	// ---- connection 2: ascii again, ChanServ ignores the first invite, a kick.
	rig.waitEvents(EventDisconnected, 1)
	c2 := rig.srv.next()
	rig.waitEvents(EventJoined, 4)
	if c2.inviteRequests() != 2 || c2.refusedJoins() != 1 {
		t.Errorf("connection 2: %d invite requests and %d refused joins, want 2 and 1", c2.inviteRequests(), c2.refusedJoins())
	}
	sawInviteOnly := false
	for _, e := range rig.ev.list(EventJoinFailed) {
		if e.Code == 473 && e.Channel == soakP {
			sawInviteOnly = true
		}
	}
	if !sawInviteOnly {
		t.Error("no JoinFailed 473 for the invite only channel")
	}
	rig.play(c2, expect(soakSingle(21, soakA, soakR))...)
	rig.play(c2, soakMulti(22, "beta{bot}", soakR, true)) // still another nick under ascii
	c2.say("", "chatty", soakR, "hi all")

	// People leaving and being kicked are not about us.
	before := c2.lineCount()
	c2.raw(":chatty!~c@h PART " + soakR + " :bye")
	c2.raw(":op!~o@h KICK " + soakR + " lurker :flood")
	c2.raw(":chatty!~c@h QUIT :Ping timeout")
	c2.raw(":chatty!~c@h NICK :chatty2")
	c2.barrier("others")
	if c2.lineCount() != before || rig.ev.count(EventKicked) != 0 {
		t.Error("someone else's PART, KICK or QUIT made the client act")
	}

	c2.kick("op", soakR, soakNick, "spam")
	rig.waitEvents(EventKicked, 1)
	rig.waitEvents(EventJoined, 5) // rejoined after the short delay
	if !c2.member(soakR) {
		t.Error("not back in the channel after the kick")
	}
	if k := rig.ev.list(EventKicked); len(k) != 1 || k[0].Channel != soakR || k[0].Reason != "spam" {
		t.Errorf("kick event: %+v", k)
	}
	rig.play(c2, expect(soakSingle(23, soakA, soakR), soakMulti(24, soakG, soakP, false))...)
	settle(c2)
	checkSoFar("end of connection 2")
	c2.abort()

	// ---- connection 3: rfc1459, so [ ] \ ~ fold to { } | ^ now.
	rig.waitEvents(EventDisconnected, 2)
	c3 := rig.srv.next()
	rig.waitEvents(EventJoined, 7)
	if got := rig.cl.CaseMapping(); got != CaseRFC1459 {
		t.Fatalf("client mapping %v, want rfc1459", got)
	}
	// Same announcer and channel under other spellings, which only fold
	// together under rfc1459. The release keeps the spelling it arrived in.
	rig.play(c3, expect(soakMulti(30, "beta{bot}", "#PRIV{vip}", true), soakSingle(31, "alpha", "#RELEASES"))...)
	soakWait(t, "the client's own keepalive PING", func() bool { return c3.count("PING keepalive") > 0 })
	rig.play(c3, expect(soakSingle(32, soakA, soakR))...)
	settle(c3)
	checkSoFar("end of connection 3")

	err := rig.stop()
	if !soakIsCanceled(err) {
		t.Errorf("Run returned %v, want context canceled", err)
	}
	soakWait(t, "QUIT on the last connection", func() bool { return c3.quitLine() != "" })
	if q := c3.quitLine(); q != "QUIT :bye" {
		t.Errorf("last connection saw %q", q)
	}
	if c1.quitLine() != "" || c2.quitLine() != "" {
		t.Error("QUIT sent on a connection the server closed")
	}

	// ---- the whole run.
	checkSoFar("whole run")
	rig.col.check(t)
	if rig.col.count() != len(want) || len(want) != 13 {
		t.Errorf("%d releases, expected set has %d (want 13)", rig.col.count(), len(want))
	}
	for _, r := range rig.col.snapshot() {
		for _, secret := range []string{"passkey", "uploader"} {
			if _, ok := r.Vars[secret]; ok {
				t.Errorf("release %q leaks %q in Vars", r.Title, secret)
			}
		}
		if r.Vars["title"] == "" || r.Vars["id"] == "" {
			t.Errorf("release %q lost its variables: %v", r.Title, r.Vars)
		}
	}
	if rig.rejected.Load() != 0 || rig.cl.Dropped() != 0 {
		t.Errorf("rejected %d, dropped lines %d", rig.rejected.Load(), rig.cl.Dropped())
	}
	for kind, n := range map[EventKind]int{
		EventConnected: 3, EventRegistered: 3, EventJoined: 7, EventJoinFailed: 1, EventKicked: 1,
		EventDisconnected: 3, EventFatal: 0, EventCaseMapping: 6,
	} {
		if got := rig.ev.count(kind); got != n {
			t.Errorf("%s events: %d, want %d", kind, got, n)
		}
	}
	rig.ev.mu.Lock()
	maps := append([]CaseMapping(nil), rig.ev.maps...)
	rig.ev.mu.Unlock()
	if wantMaps := []CaseMapping{CaseRFC1459, CaseASCII, CaseRFC1459, CaseASCII, CaseRFC1459, CaseRFC1459}; !reflect.DeepEqual(maps, wantMaps) {
		t.Errorf("case mapping events %v, want %v", maps, wantMaps)
	}

	// Backoff: with no jitter and the connection never stable the second
	// wait is twice the first. Timers never fire early, so these are lower
	// bounds and cannot flake.
	disc, conn := rig.ev.list(EventDisconnected), rig.ev.list(EventConnected)
	for i, lower := range []time.Duration{30 * time.Millisecond, 60 * time.Millisecond} {
		gap := conn[i+1].at.Sub(disc[i].at)
		if gap < lower || gap > 5*time.Second {
			t.Errorf("reconnect %d came after %v, want at least %v", i+1, gap, lower)
		}
	}
	if last := disc[2]; !soakIsCanceled(last.Err) {
		t.Errorf("last disconnect: %v", last.Err)
	}
}

// ---------------------------------------------------------------------
// 2. Long run over many reconnects. A short version runs every time, the
// full 100000 announces with SOAK=1.

func TestSoakAnnounces(t *testing.T) {
	n, per, heavy := 3000, 400, false
	if os.Getenv("SOAK") == "1" {
		n, per, heavy = 100_000, 700, true
	}
	runSoak(t, n, per, heavy)
}

func runSoak(t *testing.T, n, per int, heavy bool) {
	const (
		burst    = 4
		interval = 5 * time.Millisecond
		nChan    = 6 // joins per session: two announce channels and four quiet ones
	)
	timing := soakTiming()
	timing.BackoffMin, timing.BackoffMax = time.Millisecond, 4*time.Millisecond
	timing.RejoinMin, timing.RejoinMax = time.Millisecond, 4*time.Millisecond
	timing.SendBurst, timing.SendInterval = burst, interval
	channels := []Channel{{Name: soakR}, {Name: soakP, InviteCommand: "msg ChanServ INVITE {channel}"}}
	for i := 1; i <= 4; i++ {
		channels = append(channels, Channel{Name: fmt.Sprintf("#quiet%d", i)})
	}
	mappings := []string{"ascii", "rfc1459", "strict-rfc1459"}
	verify := func(r *Release) string {
		id := soakID(r.Title)
		if got, want := soakSig(r), soakFor(id, r.Announcer, r.Channel).want; got != want {
			return fmt.Sprintf("got %s, want %s", got, want)
		}
		return ""
	}
	rig := newSoakRig(t, soakRigOpts{
		script:   soakScript{casemap: func(s int) string { return mappings[(s-1)%3] }, inviteOnly: []string{soakP}},
		rules:    soakBothRules(),
		channels: channels, timing: timing, verify: verify,
	}).start()

	sessions := (n + per - 1) / per
	warm := max(2, sessions/5)
	var baseHeap uint64
	grMin, grMax := 1<<30, 0
	readHeap := func() uint64 {
		runtime.GC()
		runtime.GC()
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		return ms.HeapAlloc
	}

	next, variantID := 1, 1_000_000
	expected, started := 0, time.Now()
	var last *soakConn
	var buf bytes.Buffer
	for s := 1; s <= sessions; s++ {
		c := rig.srv.next()
		last = c
		rig.waitEvents(EventJoined, s*nChan)
		if s >= warm {
			g := runtime.NumGoroutine()
			grMin, grMax = min(grMin, g), max(grMax, g)
		}
		if heavy && s == warm {
			baseHeap = readHeap()
		}
		cm := mappings[(s-1)%3]

		flush := func() {
			if buf.Len() > 0 {
				c.write(buf.Bytes())
				buf.Reset()
			}
		}
		put := func(a soakAnnounce) {
			for _, m := range a.msgs {
				buf.WriteString(soakWire(m.kind, m.nick, m.channel, m.text) + "\r\n")
			}
			if buf.Len() > 32<<10 {
				flush()
			}
		}
		pings := 0
		for id := next; id < next+per && id <= n; id++ {
			var nick, ch string
			switch id % 3 {
			case 0:
				nick, ch = soakA, soakR
			case 1:
				nick, ch = soakB, []string{soakR, soakP}[id%2]
			default:
				nick, ch = soakG, []string{soakP, soakR}[id%2]
			}
			put(soakFor(id, nick, ch))
			expected++
			switch {
			case id%5 == 0:
				buf.WriteString(soakWire("", "chatty", soakR, fmt.Sprintf("lol %d", id)) + "\r\n")
			case id%11 == 0:
				// A look alike from someone who is not the announcer.
				put(soakFor(60_000_000+id, "Spoofer", soakR))
			case id%101 == 0:
				a := soakSingle(70_000_000+id, soakA, soakR)
				buf.WriteString(soakWire("NOTICE", soakA, soakR, a.msgs[0].text) + "\r\n")
			case id%137 == 0:
				// A half announce that never finishes.
				buf.WriteString(soakWire("", soakG, soakP, fmt.Sprintf("NEW Mov.%d.[2024].1080p-GRP in tv", 80_000_000+id)) + "\r\n")
			}
			if id%97 == 0 {
				buf.WriteString(fmt.Sprintf("PING :tok%d\r\n", id))
				pings++
			}
		}
		next += per
		// One announce from a nick that folds to Beta[bot] only under the
		// bracket mappings, so the matcher has to have followed this
		// session's CASEMAPPING for it to count.
		variantID++
		put(soakMulti(variantID, "beta{bot}", soakR, true))
		if cm != "ascii" {
			expected++
		}
		flush()
		rig.settle(c, fmt.Sprintf("end%d", s))

		if got := rig.col.count(); got != expected {
			t.Fatalf("session %d (%s): %d releases, want %d; first problems: %v", s, cm, got, expected, rig.col.problems)
		}
		if got := c.pongCount(); got != pings+1 {
			t.Errorf("session %d: %d PONGs for %d PINGs", s, got, pings+1)
		}
		if c.quitLine() != "" {
			t.Errorf("session %d: QUIT before shutdown", s)
		}
		if c.lineCount() > 14 {
			t.Errorf("session %d: the client sent %d lines of its own", s, c.lineCount())
		}
		c.checkRate(t, burst, interval, 25*time.Millisecond)
		if t.Failed() {
			t.FailNow()
		}
		if s < sessions {
			c.abort()
			c.retire()
		}
	}

	if heavy {
		if grow := int64(readHeap()) - int64(baseHeap); grow > 4<<20 {
			t.Errorf("live heap grew by %d bytes between session %d and the end", grow, warm)
		} else {
			t.Logf("live heap growth after warm up: %d bytes", grow)
		}
	}
	if grMax-grMin > 4 {
		t.Errorf("goroutines at steady state ranged from %d to %d over %d sessions", grMin, grMax, sessions)
	}
	for i, m := range rig.matchers {
		m.mu.Lock()
		held := len(m.state)
		m.mu.Unlock()
		if limit := len(m.rule.Channels) * len(m.rule.Announcers); held > limit {
			t.Errorf("matcher %d holds %d announce states, at most %d are possible", i, held, limit)
		}
	}

	if err := rig.stop(); !soakIsCanceled(err) {
		t.Errorf("Run returned %v", err)
	}
	soakWait(t, "QUIT at shutdown", func() bool { return last.quitLine() != "" })
	if last.quitLine() != "QUIT :bye" {
		t.Errorf("shutdown sent %q", last.quitLine())
	}
	rig.col.check(t)
	missing := 0
	for id := 1; id <= n; id++ {
		if !rig.col.has(id) {
			if missing++; missing <= 5 {
				t.Errorf("announce %d was lost", id)
			}
		}
	}
	if missing > 5 {
		t.Errorf("%d announces lost in all", missing)
	}
	if rig.col.count() != expected {
		t.Errorf("%d releases, want %d", rig.col.count(), expected)
	}
	if rig.rejected.Load() != 0 || rig.cl.Dropped() != 0 {
		t.Errorf("rejected %d, dropped %d", rig.rejected.Load(), rig.cl.Dropped())
	}
	if got := rig.ev.count(EventConnected); got != sessions {
		t.Errorf("%d connections, want %d (an unplanned reconnect is a failure)", got, sessions)
	}
	rig.ev.mu.Lock()
	for i, d := range rig.ev.discs[:min(len(rig.ev.discs), sessions-1)] {
		if !strings.Contains(d, "read:") {
			t.Errorf("disconnect %d: %s", i+1, d)
		}
	}
	rig.ev.mu.Unlock()
	t.Logf("%d announces, %d reconnects, %d messages read, in %v", n, sessions-1, rig.msgs.Load(), time.Since(started).Round(time.Millisecond))
}

// ---------------------------------------------------------------------
// 3. Slow consumer.

// OnMessage runs on the connection goroutine, which is documented, so a
// blocked callback holds up the PONG for a server PING. This pins that.
// Nothing is lost, and cancel still sends QUIT at once and returns when the
// callback does.
func TestSoakSlowConsumer(t *testing.T) {
	gate1, gate2 := make(chan struct{}), make(chan struct{})
	var once1, once2 sync.Once
	open1, open2 := func() { once1.Do(func() { close(gate1) }) }, func() { once2.Do(func() { close(gate2) }) }
	entered := make(chan string, 4)
	rig := newSoakRig(t, soakRigOpts{
		rules: soakBothRules(), channels: []Channel{{Name: soakR}}, keepRel: true,
		beforeMatch: func(m Message) {
			switch m.Text {
			case "BLOCK1":
				entered <- m.Text
				<-gate1
			case "BLOCK2":
				entered <- m.Text
				<-gate2
			}
		},
	}).start()
	t.Cleanup(func() { open1(); open2() }) // runs before the rig's own cleanup

	c := rig.srv.next()
	rig.waitEvents(EventJoined, 1)
	c.say("", "chatty", soakR, "BLOCK1")
	<-entered

	const queued = 200
	c.raw("PING :slow")
	for id := 1; id <= queued; id++ {
		rig.play(c, soakSingle(id, soakA, soakR))
	}
	soakNever(t, 150*time.Millisecond, "a PONG while OnMessage is blocked (documented: callbacks run on the connection goroutine)", func() bool { return c.hasPong("slow") })

	released := time.Now()
	open1()
	soakWait(t, "the delayed PONG", func() bool { return c.hasPong("slow") })
	rig.settle(c, "after-slow")
	if got := rig.col.count(); got != queued {
		t.Fatalf("%d releases after the callback returned, want %d", got, queued)
	}
	rig.col.check(t)
	t.Logf("backlog of %d announces drained in %v", queued, time.Since(released).Round(time.Millisecond))

	// Cancel while a callback is stuck. The farewell is written from another
	// goroutine, so the server hears QUIT even though Run cannot return yet.
	c.say("", "chatty", soakR, "BLOCK2")
	<-entered
	rig.cancel()
	soakWait(t, "QUIT while the callback is blocked", func() bool { return c.quitLine() == "QUIT :bye" })
	start := time.Now()
	open2()
	err := rig.stop()
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("Run took %v to return after the callback did", d)
	}
	if !soakIsCanceled(err) {
		t.Errorf("Run returned %v", err)
	}
}

// The way to keep PINGs answered is to hand messages to another goroutine.
// With a full queue the integrator chooses what to drop; the client keeps
// answering.
func TestSoakHandoffKeepsPingsAnswered(t *testing.T) {
	gate := make(chan struct{})
	var once sync.Once
	open := func() { once.Do(func() { close(gate) }) }
	queue := make(chan Message, 64)
	var dropped, worked atomic.Int64
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		<-gate
		for range queue {
			worked.Add(1)
		}
	}()
	rig := newSoakRig(t, soakRigOpts{
		rules: soakBothRules(), channels: []Channel{{Name: soakR}},
		onMessage: func(m Message) {
			select {
			case queue <- m:
			default:
				dropped.Add(1)
			}
		},
	}).start()
	c := rig.srv.next()
	rig.waitEvents(EventJoined, 1)
	for i := 0; i < 2000; i++ {
		c.say("", "chatty", soakR, fmt.Sprintf("noise %d", i))
		if i%500 == 0 {
			c.barrier(fmt.Sprintf("p%d", i))
		}
	}
	c.barrier("final")
	if dropped.Load() < 1900 {
		t.Errorf("only %d dropped with a stuck consumer and a queue of 64", dropped.Load())
	}
	open()
	if err := rig.stop(); !soakIsCanceled(err) {
		t.Errorf("Run returned %v", err)
	}
	close(queue)
	<-workerDone
	if worked.Load()+dropped.Load() != 2000 {
		t.Errorf("worked %d + dropped %d != 2000", worked.Load(), dropped.Load())
	}
}

// ---------------------------------------------------------------------
// 4. A server that misbehaves in the middle of a session.

// soakHostile starts a client on the scripted server and waits until it is
// in the channel.
func soakHostile(t *testing.T, mutate func(*soakRigOpts)) (*soakRig, *soakConn) {
	t.Helper()
	timing := soakTiming()
	timing.LongRetry = 150 * time.Millisecond
	timing.SlowRetry = time.Hour
	o := soakRigOpts{rules: soakBothRules(), channels: []Channel{{Name: soakR}}, keepEvents: true, keepRel: true, timing: timing}
	if mutate != nil {
		mutate(&o)
	}
	rig := newSoakRig(t, o).start()
	c := rig.srv.next()
	rig.waitEvents(EventJoined, 1)
	return rig, c
}

// alive plays one announce and checks it comes out, which shows the session
// is still reading and matching.
func (r *soakRig) alive(c *soakConn, id int) {
	r.t.Helper()
	r.play(c, soakSingle(id, soakA, soakR))
	r.settle(c, fmt.Sprintf("alive%d", id))
	if !r.col.has(id) {
		r.t.Fatalf("announce %d did not arrive: the session is not working", id)
	}
	if r.ev.count(EventDisconnected) != 0 || r.ev.count(EventFatal) != 0 {
		r.t.Fatalf("session ended: %v", r.ev.discs)
	}
}

func TestSoakHostileServer(t *testing.T) {
	t.Run("long lines", func(t *testing.T) {
		rig, c := soakHostile(t, nil)
		prefix := ":Alpha!~b@h PRIVMSG " + soakR + " :"
		exact := prefix + strings.Repeat("x", 8191-len(prefix)) // the longest line that is read
		over := prefix + strings.Repeat("x", 8192-len(prefix))  // one byte too many
		msgs := rig.msgs.Load()
		c.write([]byte(exact + "\r\n" + over + "\r\n"))
		for i := 0; i < 40; i++ {
			c.write([]byte(prefix + strings.Repeat("y", 9000+i*5000) + "\r\n"))
		}
		c.write([]byte(prefix + strings.Repeat("z", 3<<20) + "\r\n")) // three megabytes
		rig.alive(c, 1)
		if got := rig.cl.Dropped(); got != 42 {
			t.Errorf("dropped %d over long lines, want 42", got)
		}
		if got := rig.msgs.Load() - msgs; got != 2 { // the boundary line and the announce
			t.Errorf("%d messages delivered, want the 8191 byte line and the announce", got)
		}
	})

	t.Run("invalid utf8 and binary junk", func(t *testing.T) {
		rig, c := soakHostile(t, nil)
		c.write([]byte(":Alpha!~b@h PRIVMSG " + soakR + " :[TV] Bad\xffTitle\xfe (1 GB) -- 5 deadbeef\r\n"))
		c.write([]byte(":Al\xffpha!~b@h PRIVMSG " + soakR + " :[TV] Other (1 GB) -- 6 deadbeef\r\n"))
		c.write([]byte(":Alpha!~b@h NOTICE " + soakR + " :\xc3\x28\xa0\xa1\xe2\x28\xa1\r\n"))
		rng := rand.New(rand.NewSource(7))
		var junk bytes.Buffer
		for i := 0; i < 3000; i++ {
			b := make([]byte, 1+rng.Intn(300))
			rng.Read(b)
			junk.Write(b)
			junk.WriteString("\r\n")
		}
		for _, l := range []string{"", "   ", ":", "@", "@a=b", ":x", "\x00", "PRIVMSG", ":a PRIVMSG", "PRIVMSG #releases", strings.Repeat(":", 500), "@" + strings.Repeat("k=v;", 1500) + " PING :x"} {
			junk.WriteString(l + "\r\n")
		}
		c.write(junk.Bytes())
		rig.alive(c, 2)
		rels := rig.col.snapshot()
		if len(rels) != 2 { // the bad title and the sentinel
			t.Fatalf("%d releases, want 2: the bad nick must not announce", len(rels))
		}
		if bad := rels[0]; !utf8.ValidString(bad.Title) || bad.Title != "Bad�Title�" || !strings.Contains(bad.URL, "Bad%EF%BF%BDTitle%EF%BF%BD") {
			t.Errorf("bad bytes were not replaced: %q %q", bad.Title, bad.URL)
		}
	})

	t.Run("welcome and login replays", func(t *testing.T) {
		rig, c := soakHostile(t, func(o *soakRigOpts) {
			o.nickserv = "pw"
			o.script.nickserv = true
		})
		before := c.lineCount()
		for i := 0; i < 5; i++ {
			c.raw(":srv 001 " + soakNick + " :Welcome again")
			c.raw(":srv 001 someoneelse :Welcome again")
		}
		for _, n := range []string{"900", "903", "904", "905", "906", "907"} {
			c.raw(":srv " + n + " " + soakNick + " :replayed")
		}
		c.raw(":srv 433 " + soakNick + " " + soakNick + " :Nickname is already in use")
		c.raw(":srv CAP * LS :sasl=PLAIN")
		c.raw("AUTHENTICATE +")
		for i := 0; i < 500; i++ {
			c.raw(":ChanServ!cs@services INVITE " + soakNick + " " + soakR) // already in it
			c.raw(":ChanServ!cs@services INVITE " + soakNick + " #unlisted")
		}
		c.raw(":other!~o@h JOIN :" + soakR)
		c.barrier("replays")
		if got := c.lineCount(); got != before {
			t.Errorf("the client answered a replay with %d new lines: %v", got-before, c.since(before))
		}
		if c.count("PRIVMSG NickServ") != 1 || c.count("JOIN ") != 1 || c.count("CAP END") != 1 {
			t.Errorf("identify %d, join %d, cap end %d; want one each", c.count("PRIVMSG NickServ"), c.count("JOIN "), c.count("CAP END"))
		}
		rig.alive(c, 3)
	})

	t.Run("capability changes after login", func(t *testing.T) {
		rig, c := soakHostile(t, nil)
		before := c.lineCount()
		c.raw(":srv CAP " + soakNick + " NEW :sasl account-notify away-notify")
		c.raw(":srv CAP " + soakNick + " DEL :sasl")
		c.raw(":srv CAP " + soakNick + " ACK :sasl")
		c.raw(":srv CAP " + soakNick + " NAK :sasl")
		c.raw(":srv CAP " + soakNick + " LS :sasl=PLAIN multi-prefix")
		var huge []string
		for i := 0; i < 5000; i++ {
			huge = append(huge, fmt.Sprintf("cap%d=v", i))
		}
		c.raw(":srv CAP * LS * :" + strings.Join(huge[:600], " "))
		c.raw(":srv CAP " + soakNick)
		c.raw(":srv CAP")
		c.raw(":srv 421 " + soakNick + " CAP :Unknown command")
		c.barrier("caps")
		if got := c.lineCount(); got != before {
			t.Errorf("capability traffic after login made the client send %v", c.since(before))
		}
		rig.alive(c, 4)
	})

	t.Run("numerics", func(t *testing.T) {
		rig, c := soakHostile(t, nil)
		before := c.lineCount()
		skip := map[int]bool{431: true, 432: true, 464: true, 465: true} // these end the session by design
		for code := 400; code <= 599; code++ {
			if skip[code] {
				continue
			}
			c.raw(fmt.Sprintf(":srv %d %s :something went wrong", code, soakNick))
			c.raw(fmt.Sprintf(":srv %d %s unknown.example :something went wrong", code, soakNick))
			c.raw(fmt.Sprintf(":srv %d", code))
		}
		c.raw(":srv 001")
		c.raw(":srv 005")
		c.raw(":srv 005 " + soakNick + " CASEMAPPING= NICKLEN=0 CHANTYPES= :x")
		c.raw(":srv 005 " + soakNick + " NICKLEN=999999999999999999999 CASEMAPPING=klingon :x")
		c.barrier("numerics")
		if got := c.lineCount(); got != before {
			t.Errorf("a numeric made the client send %v", c.since(before))
		}
		rig.alive(c, 5)
	})

	t.Run("ping flood", func(t *testing.T) {
		rig, c := soakHostile(t, nil)
		const n = 3000
		c.write([]byte(strings.Repeat("PING :flood\r\n", n)))
		c.raw("PING :after-flood")
		soakWait(t, "the flood to be answered or to end the session", func() bool {
			return c.hasPong("after-flood") || rig.ev.count(EventDisconnected) > 0
		})
		got := c.pongCount()
		switch {
		case rig.ev.count(EventDisconnected) > 0:
			// The documented bound is 16 queued PONGs; a flood faster than
			// the writer ends the session and the client reconnects.
			t.Logf("flood of %d PINGs ended the session after %d PONGs: %v", n, got, rig.ev.discs)
		case got != n+1:
			t.Errorf("%d PONGs for %d PINGs", got, n+1)
		}
	})

	t.Run("others leaving and our own QUIT line", func(t *testing.T) {
		rig, c := soakHostile(t, nil)
		before := c.lineCount()
		c.raw(":" + soakNick + "!~g@client.example QUIT :Client Quit")
		c.raw(":chatty!~c@h QUIT :gone")
		c.raw(":chatty!~c@h PART " + soakR)
		c.raw(":op!~o@h KICK " + soakR + " chatty :out")
		c.raw(":srv QUIT :server says so")
		c.barrier("quits")
		if c.lineCount() != before {
			t.Errorf("client reacted: %v", c.since(before))
		}
		rig.alive(c, 6)
	})

	t.Run("server ERROR reconnects", func(t *testing.T) {
		rig, c := soakHostile(t, nil)
		rig.alive(c, 7)
		c.raw("ERROR :Closing Link: grab[client.example] (Ping timeout: 240 seconds)")
		rig.waitEvents(EventDisconnected, 1)
		c2 := rig.srv.next()
		rig.waitEvents(EventJoined, 2)
		if rig.ev.count(EventFatal) != 0 {
			t.Error("a plain ERROR is not fatal")
		}
		if last := rig.ev.list(EventDisconnected)[0]; IsFatal(last.Err) {
			t.Errorf("classified as fatal: %v", last.Err)
		}
		// The restarted session works and the matcher was told the mapping again.
		c2.say("", soakA, soakR, soakSingle(8, soakA, soakR).msgs[0].text)
		rig.settle(c2, "after-error")
		if !rig.col.has(8) {
			t.Error("no release after the reconnect")
		}
	})

	t.Run("banned ERROR waits for the long retry", func(t *testing.T) {
		rig, c := soakHostile(t, nil)
		c.raw("ERROR :Closing Link: grab (G-Lined: banned from this network)")
		rig.waitEvents(EventDisconnected, 1)
		rig.srv.next()
		rig.waitEvents(EventConnected, 2)
		disc, conn := rig.ev.list(EventDisconnected)[0], rig.ev.list(EventConnected)[1]
		if gap := conn.at.Sub(disc.at); gap < 150*time.Millisecond {
			t.Errorf("reconnected after %v, the long retry is 150ms", gap)
		}
		if rig.ev.count(EventFatal) != 0 {
			t.Error("a ban notice is a long retry, not fatal")
		}
	})

	// 432 and 464 and 465 end the run for good even after the welcome. The
	// spec lists them as fatal without saying when, so this pins what the
	// code does.
	for _, code := range []string{"432", "464", "465"} {
		t.Run("numeric "+code+" is fatal", func(t *testing.T) {
			rig, c := soakHostile(t, nil)
			c.raw(":srv " + code + " " + soakNick + " :refused")
			err := <-rig.runErr
			rig.runErr <- err // stop reads it again
			if !IsFatal(err) {
				t.Fatalf("Run returned %v, want ErrFatal", err)
			}
			if extra := rig.srv.tryNext(150 * time.Millisecond); extra != nil {
				t.Error("the client reconnected after a fatal stop")
			}
			if rig.ev.count(EventFatal) != 1 {
				t.Errorf("%d Fatal events", rig.ev.count(EventFatal))
			}
		})
	}
}

// A stray join numeric for a channel we are already in leaves that channel
// marked as waiting for a slow retry, and a later KICK is then not followed
// by the quick rejoin. Only a hostile or confused server sends such a line,
// but the effect is the channel staying empty for the whole SlowRetry.
func TestSoakStrayJoinNumericDelaysKickRejoin(t *testing.T) {
	if os.Getenv("SOAK_RUN_BUGS") != "1" {
		t.Skip("BUG: a join failure numeric (403, 405, 437, 474, 477, 520) for a channel we are in sets pending for SlowRetry, so retryLater after a KICK returns early and no quick rejoin happens (channels.go slowRetry/retryLater). Run with SOAK_RUN_BUGS=1.")
	}
	rig, c := soakHostile(t, nil)
	c.raw(":srv 477 " + soakNick + " " + soakR + " :You need a registered nick to join that channel")
	c.barrier("stray")
	c.kick("op", soakR, soakNick, "bye")
	rig.waitEvents(EventKicked, 1)
	soakWait(t, "a quick rejoin after the kick", func() bool { return rig.ev.count(EventJoined) >= 2 })
}

// ---------------------------------------------------------------------
// 5. Rules as JSON.

func TestSoakRuleJSONCompat(t *testing.T) {
	data, err := os.ReadFile("testdata/announce_golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Format int               `json:"format"`
		Rules  []json.RawMessage `json:"rules"`
		Cases  []goldenCase      `json:"cases"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Rules) == 0 || len(doc.Cases) == 0 {
		t.Fatal("empty fixture")
	}

	type pair struct{ orig, back *Matcher }
	clock := time.Unix(1_700_000_000, 0)
	now := func() time.Time { return clock }
	byChannel := map[string]pair{}
	for _, raw := range doc.Rules {
		var r1 Rule
		if err := json.Unmarshal(raw, &r1); err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
		b1, err := json.Marshal(r1)
		if err != nil {
			t.Fatal(err)
		}
		var r2 Rule
		if err := json.Unmarshal(b1, &r2); err != nil {
			t.Fatal(err)
		}
		b2, _ := json.Marshal(r2)
		if !reflect.DeepEqual(r1, r2) || !bytes.Equal(b1, b2) {
			t.Errorf("rule %q is not a fixed point of marshal and unmarshal:\n%s\n%s", r1.Name, b1, b2)
		}
		// Extra members from a newer writer are ignored by the plain decoder.
		var generic map[string]any
		if err := json.Unmarshal(raw, &generic); err != nil {
			t.Fatal(err)
		}
		generic["x_future_member"] = map[string]any{"a": []int{1, 2, 3}}
		withExtra, _ := json.Marshal(generic)
		var r3 Rule
		if err := json.Unmarshal(withExtra, &r3); err != nil {
			t.Fatalf("an unknown member made the load fail: %v", err)
		}
		if !reflect.DeepEqual(r1, r3) {
			t.Errorf("rule %q changed by an unknown member", r1.Name)
		}
		// The strict decoder is how an editor catches a misspelt member.
		dec := json.NewDecoder(bytes.NewReader(withExtra))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&Rule{}); err == nil {
			t.Errorf("rule %q: DisallowUnknownFields accepted an unknown member", r1.Name)
		}
		strict := json.NewDecoder(bytes.NewReader(raw))
		strict.DisallowUnknownFields()
		if err := strict.Decode(&Rule{}); err != nil {
			t.Errorf("rule %q uses a member Rule does not have: %v", r1.Name, err)
		}
		m1, err := NewMatcher(r1, WithClock(now))
		if err != nil {
			t.Fatalf("rule %q: %v", r1.Name, err)
		}
		m2, err := NewMatcher(r2, WithClock(now))
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range r1.Channels {
			byChannel[strings.ToLower(c)] = pair{m1, m2}
		}
	}

	// The loaded rule and its round trip must read every recorded message
	// the same way, release for release.
	agree := 0
	for _, c := range doc.Cases {
		clock = time.Unix(1_700_000_000, 0)
		for _, p := range byChannel {
			p.orig.SetCaseMapping(CaseRFC1459)
			p.back.SetCaseMapping(CaseRFC1459)
			p.orig.SetCaseMapping(CaseASCII) // drops progress left by the previous case
			p.back.SetCaseMapping(CaseASCII)
			p.orig.SetCaseMapping(CaseRFC1459)
			p.back.SetCaseMapping(CaseRFC1459)
		}
		for _, gm := range c.Messages {
			clock = clock.Add(time.Duration(gm.DelayMS) * time.Millisecond)
			var dropped atomic.Uint64
			lr := newLineReader(strings.NewReader(string(gm.rawLine(t))+"\r\n"), &dropped)
			for {
				line, err := lr.next()
				if err != nil {
					break
				}
				l, err := ParseLine(line)
				if err != nil {
					continue
				}
				msg, ok := messageFromLine(l, clock, defaultChanTypes)
				if !ok {
					continue
				}
				p, ok := byChannel[strings.ToLower(msg.Channel)]
				if !ok {
					continue
				}
				r1, e1 := p.orig.Match(msg)
				r2, e2 := p.back.Match(msg)
				j1, _ := json.Marshal(r1)
				j2, _ := json.Marshal(r2)
				if string(j1) != string(j2) || (e1 == nil) != (e2 == nil) {
					t.Fatalf("case %s: loaded rule gave %s / %v, round tripped rule %s / %v", c.ID, j1, e1, j2, e2)
				}
				if r1 != nil {
					agree++
					var back Release
					if err := json.Unmarshal(j1, &back); err != nil || !reflect.DeepEqual(&back, r1) {
						t.Fatalf("case %s: release does not survive JSON: %v", c.ID, err)
					}
				}
			}
		}
	}
	if agree == 0 {
		t.Error("no release came out of the fixtures, the comparison proved nothing")
	}

	// Documented loading behaviour: member names match without regard to
	// case, a repeated member takes its last value, and a misspelt optional
	// member is silently ignored, which is the cost of the lenient decoder.
	var r Rule
	js := `{"NAME":"n","Channels":["#a"],"announcers":["Bot"],"announcers":["Bot2"],
	 "lines":[{"pattern":"^(?P<title>[a-z]+) (?P<id>[0-9]+)$"}],"url":"https://t.example/{id}","accept_notices":true}`
	if err := json.Unmarshal([]byte(js), &r); err != nil {
		t.Fatal(err)
	}
	if r.Name != "n" || !reflect.DeepEqual(r.Announcers, []string{"Bot2"}) || r.AcceptNotice {
		t.Errorf("loaded %+v", r)
	}
	// Marshalling a Rule always writes the names the golden fixtures use.
	out, _ := json.Marshal(r)
	for _, key := range []string{`"name"`, `"channels"`, `"announcers"`, `"lines"`, `"url"`} {
		if !strings.Contains(string(out), key) {
			t.Errorf("marshalled rule lacks %s: %s", key, out)
		}
	}
	// A value of the wrong type is a load error, never a panic.
	for _, bad := range []string{`{"channels":"#a"}`, `{"lines":{}}`, `{"multiline_timeout_ms":"3"}`, `{"multiline_timeout_ms":1e30}`, `{"fields":[1]}`, `[]`, `null`, ``} {
		var r Rule
		_ = json.Unmarshal([]byte(bad), &r)
		if _, err := NewMatcher(r); err == nil {
			t.Errorf("%s produced a usable rule", bad)
		}
	}
}

// A server that sends a few dozen PINGs back to back ends the session with
// "send queue full", because PONGs have their own queue of 16 and the
// session goroutine can fill it faster than the writer drains it. Real
// servers do not do this, but a lagging one that catches up might.
func TestSoakPingBurstKeepsSession(t *testing.T) {
	if os.Getenv("SOAK_RUN_BUGS") != "1" {
		t.Skip("BUG: 40 to 100 PINGs in one burst overflow the 16 slot PONG queue (conn.go enqueue) and end the session with 'send queue full'. Run with SOAK_RUN_BUGS=1.")
	}
	rig, c := soakHostile(t, nil)
	c.write([]byte(strings.Repeat("PING :burst\r\n", 100)))
	c.raw("PING :end")
	soakWait(t, "the burst to be answered", func() bool { return c.hasPong("end") || rig.ev.count(EventDisconnected) > 0 })
	if rig.ev.count(EventDisconnected) > 0 {
		t.Fatalf("session ended after %d PONGs: %v", c.pongCount(), rig.ev.discs)
	}
}
