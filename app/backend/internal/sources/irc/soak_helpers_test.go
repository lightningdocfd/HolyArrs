package irc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// The soak tests drive the package the way the sources module would: rules
// are loaded from JSON, one Matcher per rule, a Client with an injected dial
// function, OnMessage feeding every matcher, EventCaseMapping feeding
// SetCaseMapping and a consumer goroutine collecting releases. Everything
// here is a helper for that; the scenarios are in soak_test.go.

const soakNick = "grab"

// soakWait polls cond until it holds. The limit only matters when a test is
// about to fail, so it is generous.
func soakWait(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(200 * time.Microsecond)
	}
}

// soakNever fails if cond becomes true within d.
func soakNever(t *testing.T, d time.Duration, what string, cond func() bool) {
	t.Helper()
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		if cond() {
			t.Fatalf("unexpected: %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

// soakClock is a matcher clock the test moves by hand, so multi line
// timeouts are decided by the test and not by the machine's speed.
type soakClock struct{ ns atomic.Int64 }

func newSoakClock() *soakClock {
	c := &soakClock{}
	c.ns.Store(time.Unix(1_700_000_000, 0).UnixNano())
	return c
}

func (c *soakClock) Now() time.Time          { return time.Unix(0, c.ns.Load()) }
func (c *soakClock) Advance(d time.Duration) { c.ns.Add(int64(d)) }

// ---------------------------------------------------------------- server

// soakScript says how the scripted server behaves for each connection.
type soakScript struct {
	casemap       func(session int) string // CASEMAPPING value in 005, "" to leave it out
	inviteOnly    []string                 // channels that answer 473 until ChanServ invited us
	ignoreInvites func(session int) int    // invite requests ChanServ ignores at the start of a session
	nickserv      bool                     // prompt after 001 and confirm after IDENTIFY
	identDelay    time.Duration            // pause before the identify confirmation
}

type soakLine struct {
	at   time.Time
	text string
}

// soakConn is the server side of one client connection. A goroutine answers
// the handshake, joins, invites, identify and pings by itself, so a test only
// scripts what is interesting: channel text and misbehaviour.
type soakConn struct {
	srv    *soakServer
	fc     *fakeConn
	no     int // 1 based session number
	cmap   string
	closed chan struct{}

	mu            sync.Mutex
	lines         []soakLine // everything the client sent except PONG
	pongs         int
	lastPongs     []string // newest few PONG arguments
	joined        map[string]bool
	invited       map[string]bool
	ignoreInvites int
	inviteReqs    int
	rejected      int // JOINs answered with 473
	quit          string
	identReplied  bool
	joinBeforeAck bool // a JOIN arrived before the identify confirmation went out
}

type soakServer struct {
	t      *testing.T
	fs     *fakeServer
	script soakScript
	stop   chan struct{}
	wg     sync.WaitGroup
	newC   chan *soakConn

	mu    sync.Mutex
	conns []*soakConn
}

func newSoakServer(t *testing.T, script soakScript) *soakServer {
	t.Helper()
	s := &soakServer{t: t, fs: newFakeServer(t), script: script, stop: make(chan struct{}), newC: make(chan *soakConn, 1024)}
	s.wg.Add(1)
	go s.dispatch()
	t.Cleanup(func() {
		close(s.stop)
		s.mu.Lock()
		for _, c := range s.conns {
			c.fc.close()
		}
		s.mu.Unlock()
		s.wg.Wait()
	})
	return s
}

func (s *soakServer) dispatch() {
	defer s.wg.Done()
	no := 0
	for {
		select {
		case <-s.stop:
			return
		case fc := <-s.fs.conns:
			no++
			sc := &soakConn{srv: s, fc: fc, no: no, closed: make(chan struct{}), joined: map[string]bool{}, invited: map[string]bool{}}
			if s.script.casemap != nil {
				sc.cmap = s.script.casemap(no)
			}
			if s.script.ignoreInvites != nil {
				sc.ignoreInvites = s.script.ignoreInvites(no)
			}
			s.mu.Lock()
			s.conns = append(s.conns, sc)
			s.mu.Unlock()
			s.wg.Add(1)
			go func() {
				defer s.wg.Done()
				sc.serve()
			}()
			s.newC <- sc
		}
	}
}

// next waits for the client's next connection.
func (s *soakServer) next() *soakConn {
	s.t.Helper()
	select {
	case c := <-s.newC:
		return c
	case <-time.After(20 * time.Second):
		s.t.Fatal("client did not connect")
		return nil
	}
}

// tryNext is next with a short limit, nil when no connection comes.
func (s *soakServer) tryNext(d time.Duration) *soakConn {
	select {
	case c := <-s.newC:
		return c
	case <-time.After(d):
		return nil
	}
}

func (sc *soakConn) fold(s string) string {
	b := []byte(s)
	for i, c := range b {
		switch {
		case c >= 'A' && c <= 'Z':
			b[i] = c + 'a' - 'A'
		case sc.cmap == "ascii":
		case c == '[':
			b[i] = '{'
		case c == ']':
			b[i] = '}'
		case c == '\\':
			b[i] = '|'
		case c == '~' && sc.cmap != "strict-rfc1459":
			b[i] = '^'
		}
	}
	return string(b)
}

func (sc *soakConn) serve() {
	defer close(sc.closed)
	for line := range sc.fc.in {
		sc.react(line)
	}
}

func (sc *soakConn) react(line string) {
	rest := func(prefix string) string { return strings.TrimPrefix(line, prefix) }
	if strings.HasPrefix(line, "PONG ") {
		sc.mu.Lock()
		sc.pongs++
		sc.lastPongs = append(sc.lastPongs, strings.TrimPrefix(rest("PONG "), ":"))
		if len(sc.lastPongs) > 64 {
			sc.lastPongs = sc.lastPongs[1:]
		}
		sc.mu.Unlock()
		return
	}
	sc.mu.Lock()
	sc.lines = append(sc.lines, soakLine{time.Now(), line})
	sc.mu.Unlock()
	switch {
	case strings.HasPrefix(line, "CAP LS"):
		sc.raw(":srv CAP * LS :multi-prefix")
	case strings.HasPrefix(line, "USER "):
		sc.welcome()
	case strings.HasPrefix(line, "PING "):
		sc.raw(":srv PONG srv :" + strings.TrimPrefix(rest("PING "), ":"))
	case strings.HasPrefix(line, "JOIN "):
		sc.onJoin(strings.Fields(rest("JOIN "))[0])
	case strings.HasPrefix(line, "PART "):
		sc.mu.Lock()
		delete(sc.joined, sc.fold(strings.Fields(rest("PART "))[0]))
		sc.mu.Unlock()
	case strings.HasPrefix(line, "PRIVMSG NickServ :IDENTIFY "):
		if sc.srv.script.identDelay > 0 {
			time.Sleep(sc.srv.script.identDelay)
		}
		sc.mu.Lock()
		sc.joinBeforeAck = sc.fc.sawLine("JOIN ")
		sc.identReplied = true
		sc.mu.Unlock()
		sc.raw(":NickServ!NickServ@services NOTICE " + soakNick + " :You are now identified for " + soakNick + ".")
	case strings.HasPrefix(line, "PRIVMSG ChanServ :INVITE "):
		sc.onInviteRequest(rest("PRIVMSG ChanServ :INVITE "))
	case strings.HasPrefix(line, "QUIT"):
		sc.mu.Lock()
		sc.quit = line
		sc.mu.Unlock()
	}
}

func (sc *soakConn) welcome() {
	sc.raw(":srv 001 " + soakNick + " :Welcome to the test network")
	isup := "NICKLEN=30 CHANTYPES=#& "
	if sc.cmap != "" {
		isup = "CASEMAPPING=" + sc.cmap + " " + isup
	}
	sc.raw(":srv 005 " + soakNick + " " + isup + ":are supported by this server")
	if sc.srv.script.nickserv {
		// The prompt must not be mistaken for the confirmation.
		sc.raw(":NickServ!NickServ@services NOTICE " + soakNick + " :This nickname is registered. Please identify via /msg NickServ IDENTIFY <password>")
	}
}

func (sc *soakConn) onJoin(name string) {
	f := sc.fold(name)
	sc.mu.Lock()
	locked := false
	for _, io := range sc.srv.script.inviteOnly {
		if sc.fold(io) == f && !sc.invited[f] {
			locked = true
		}
	}
	if locked {
		sc.rejected++
		sc.mu.Unlock()
		sc.raw(":srv 473 " + soakNick + " " + name + " :Cannot join channel (+i)")
		return
	}
	sc.joined[f] = true
	sc.mu.Unlock()
	sc.raw(":" + soakNick + "!~g@client.example JOIN :" + name)
}

func (sc *soakConn) onInviteRequest(ch string) {
	sc.mu.Lock()
	sc.inviteReqs++
	if sc.ignoreInvites > 0 {
		sc.ignoreInvites--
		sc.mu.Unlock()
		return
	}
	sc.invited[sc.fold(ch)] = true
	sc.mu.Unlock()
	sc.raw(":ChanServ!ChanServ@services INVITE " + soakNick + " " + ch)
}

// raw sends one line to the client.
func (sc *soakConn) raw(s string) { sc.fc.send(s) }

// write sends bytes unchanged, for lines that are not well formed.
func (sc *soakConn) write(b []byte) {
	if _, err := sc.fc.c.Write(b); err != nil {
		sc.srv.t.Logf("fake write: %v", err)
	}
}

func (sc *soakConn) member(ch string) bool {
	sc.mu.Lock()
	defer sc.mu.Unlock()
	return sc.joined[sc.fold(ch)]
}

// line is the wire form of channel text from nick.
func soakWire(kind, nick, ch, text string) string {
	if kind == "" {
		kind = "PRIVMSG"
	}
	return ":" + nick + "!~bot@tracker.example " + kind + " " + ch + " :" + text
}

// say delivers channel text. A real server only does that for members, so a
// test that talks into a channel the client is not in has a bug.
func (sc *soakConn) say(kind, nick, ch, text string) {
	sc.srv.t.Helper()
	if !sc.member(ch) {
		sc.srv.t.Errorf("fake server: client is not in %s, message %q would never arrive", ch, text)
		return
	}
	sc.raw(soakWire(kind, nick, ch, text))
}

func (sc *soakConn) kick(by, ch, nick, reason string) {
	sc.mu.Lock()
	delete(sc.joined, sc.fold(ch))
	sc.mu.Unlock()
	sc.raw(":" + by + "!~o@op.example KICK " + ch + " " + nick + " :" + reason)
}

// barrier sends a PING and waits for its PONG. Lines are handled in order,
// so everything sent before it has been through OnMessage when this returns.
func (sc *soakConn) barrier(tag string) {
	sc.srv.t.Helper()
	sc.raw("PING :" + tag)
	soakWait(sc.srv.t, "PONG "+tag, func() bool { return sc.hasPong(tag) })
}

func (sc *soakConn) hasPong(tag string) bool {
	sc.mu.Lock()
	defer sc.mu.Unlock()
	for _, p := range sc.lastPongs {
		if p == tag {
			return true
		}
	}
	return false
}

func (sc *soakConn) pongCount() int {
	sc.mu.Lock()
	defer sc.mu.Unlock()
	return sc.pongs
}

// count returns how many lines the client sent that start with prefix.
func (sc *soakConn) count(prefix string) int {
	sc.mu.Lock()
	defer sc.mu.Unlock()
	n := 0
	for _, l := range sc.lines {
		if strings.HasPrefix(l.text, prefix) {
			n++
		}
	}
	return n
}

// own returns what the client sent, leaving out its keepalive PINGs, which
// come whenever a test is quiet for a moment and are not what a test checks.
func (sc *soakConn) own() []string {
	sc.mu.Lock()
	defer sc.mu.Unlock()
	var out []string
	for _, l := range sc.lines {
		if l.text != "PING keepalive" {
			out = append(out, l.text)
		}
	}
	return out
}

func (sc *soakConn) lineCount() int { return len(sc.own()) }

func (sc *soakConn) since(n int) []string {
	o := sc.own()
	if n > len(o) {
		return nil
	}
	return o[n:]
}

func (sc *soakConn) inviteRequests() int {
	sc.mu.Lock()
	defer sc.mu.Unlock()
	return sc.inviteReqs
}

func (sc *soakConn) refusedJoins() int {
	sc.mu.Lock()
	defer sc.mu.Unlock()
	return sc.rejected
}

func (sc *soakConn) joinedEarly() bool {
	sc.mu.Lock()
	defer sc.mu.Unlock()
	return sc.joinBeforeAck
}

func (sc *soakConn) index(prefix string) int {
	sc.mu.Lock()
	defer sc.mu.Unlock()
	for i, l := range sc.lines {
		if strings.HasPrefix(l.text, prefix) {
			return i
		}
	}
	return -1
}

func (sc *soakConn) quitLine() string {
	sc.mu.Lock()
	defer sc.mu.Unlock()
	return sc.quit
}

// abort is a server restart: the socket goes away without a word.
func (sc *soakConn) abort() {
	sc.fc.close()
	<-sc.closed
}

// retire frees what a finished connection recorded.
func (sc *soakConn) retire() {
	sc.srv.mu.Lock()
	for i, c := range sc.srv.conns {
		if c == sc {
			sc.srv.conns = append(sc.srv.conns[:i], sc.srv.conns[i+1:]...)
			break
		}
	}
	sc.srv.mu.Unlock()
	sc.mu.Lock()
	sc.lines = nil
	sc.mu.Unlock()
	sc.fc.mu.Lock()
	sc.fc.seen = nil
	sc.fc.mu.Unlock()
}

// checkRate checks the pacing of what the client sent. With a burst of b and
// an interval i, line k after line j can come no earlier than (k-j-(b-1))*i
// later. The server stamps lines when it reads them, so slack covers a
// reader that lags and then catches up.
func (sc *soakConn) checkRate(t *testing.T, burst int, interval, slack time.Duration) {
	t.Helper()
	sc.mu.Lock()
	var ts []time.Time
	for _, l := range sc.lines {
		if !strings.HasPrefix(l.text, "QUIT") {
			ts = append(ts, l.at)
		}
	}
	sc.mu.Unlock()
	for i := 0; i < len(ts); i++ {
		for j := i + burst; j < len(ts); j++ {
			need := time.Duration(j-i-(burst-1))*interval - slack
			if got := ts[j].Sub(ts[i]); got < need {
				t.Errorf("connection %d: lines %d..%d went out in %v, the limiter allows no fewer than %v", sc.no, i, j, got, need)
				return
			}
		}
	}
}

// ---------------------------------------------------------------- events

type soakEvent struct {
	Event
	at time.Time
}

type soakEvents struct {
	mu     sync.Mutex
	counts map[EventKind]int
	keep   bool
	all    []soakEvent
	discs  []string
	maps   []CaseMapping
}

func (e *soakEvents) add(ev Event) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.counts == nil {
		e.counts = map[EventKind]int{}
	}
	e.counts[ev.Kind]++
	if e.keep {
		e.all = append(e.all, soakEvent{ev, time.Now()})
	}
	switch ev.Kind {
	case EventDisconnected:
		if len(e.discs) < 1000 {
			e.discs = append(e.discs, fmt.Sprint(ev.Err))
		}
	case EventCaseMapping:
		if len(e.maps) < 1000 {
			e.maps = append(e.maps, ev.CaseMapping)
		}
	}
}

func (e *soakEvents) count(k EventKind) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.counts[k]
}

func (e *soakEvents) list(k EventKind) []soakEvent {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []soakEvent
	for _, ev := range e.all {
		if ev.Kind == k {
			out = append(out, ev)
		}
	}
	return out
}

// ---------------------------------------------------------------- collector

// soakCollector is the consumer side: it records releases, spots duplicates,
// losses and out of order delivery per announcer without keeping every
// release when keep is off.
type soakCollector struct {
	mu       sync.Mutex
	keep     bool
	all      []*Release
	n        int
	bits     []uint64     // ids below soakBitIDs, one bit each, so a long run stays small
	far      map[int]bool // any other id
	last     map[string]int
	problems []string
	verify   func(*Release) string
}

func newSoakCollector(keep bool, verify func(*Release) string) *soakCollector {
	return &soakCollector{keep: keep, bits: make([]uint64, soakBitIDs/64), far: map[int]bool{}, last: map[string]int{}, verify: verify}
}

const soakBitIDs = 1 << 20

func (c *soakCollector) mark(id int) (was bool) {
	if id >= 0 && id < soakBitIDs {
		w, b := id/64, uint64(1)<<(id%64)
		was = c.bits[w]&b != 0
		c.bits[w] |= b
		return was
	}
	was = c.far[id]
	c.far[id] = true
	return was
}

func (c *soakCollector) marked(id int) bool {
	if id >= 0 && id < soakBitIDs {
		return c.bits[id/64]&(uint64(1)<<(id%64)) != 0
	}
	return c.far[id]
}

func soakTitle(id int) string { return fmt.Sprintf("Mov.%d.[2024].1080p-GRP", id) }

// soakID reads the number back out of a title.
func soakID(title string) int {
	rest, ok := strings.CutPrefix(title, "Mov.")
	if !ok {
		return -1
	}
	num, _, _ := strings.Cut(rest, ".")
	n, err := strconv.Atoi(num)
	if err != nil {
		return -1
	}
	return n
}

func (c *soakCollector) problem(format string, args ...any) {
	if len(c.problems) < 20 {
		c.problems = append(c.problems, fmt.Sprintf(format, args...))
	}
}

func (c *soakCollector) add(r *Release) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.n++
	if c.keep {
		c.all = append(c.all, r)
	}
	id := soakID(r.Title)
	if id < 0 {
		c.problem("release with a title we never sent: %q", r.Title)
	} else {
		if c.mark(id) {
			c.problem("duplicate release %d (%s)", id, r.Announcer)
		}
		if id <= c.last[r.Announcer] {
			c.problem("announcer %s: release %d came after %d", r.Announcer, id, c.last[r.Announcer])
		}
		c.last[r.Announcer] = id
	}
	if c.verify != nil {
		if msg := c.verify(r); msg != "" {
			c.problem("release %d: %s", id, msg)
		}
	}
}

func (c *soakCollector) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.n
}

func (c *soakCollector) has(id int) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.marked(id)
}

func (c *soakCollector) snapshot() []*Release {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]*Release(nil), c.all...)
}

func (c *soakCollector) check(t *testing.T) {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, p := range c.problems {
		t.Error(p)
	}
}

// ---------------------------------------------------------------- announces

// The rules are loaded from JSON as the sources module would store them.
const soakRuleSingleJSON = `{
 "name": "single",
 "channels": ["#releases"],
 "announcers": ["Alpha"],
 "lines": [{"pattern": "^\\[(?P<category>[^\\]]+)\\] (?P<title>\\S+) \\((?P<size>[0-9.]+ ?[KMGT]i?B)\\) (?P<freeleech>FL|--) (?P<id>[0-9]+) (?P<passkey>[0-9a-f]{8})$"}],
 "url": "https://tracker.example/dl/{id}/{title}.torrent?passkey={passkey}",
 "fields": {"category": "category"}
}`

const soakRuleMultiJSON = `{
 "name": "multi",
 "channels": ["#releases", "#Priv[VIP]"],
 "announcers": ["Beta[bot]", "Gamma"],
 "lines": [
  {"pattern": "^NEW (?P<title>\\S+) in (?P<category>\\w+)(?: (?P<freeleech>FL))?$"},
  {"pattern": "^SIZE (?P<size>[0-9.]+ ?[KMGT]i?B)\\s+UPLOADER (?P<uploader>\\S+)$", "optional": true},
  {"pattern": "^URL (?P<id>[0-9]+) (?P<passkey>[0-9a-f]{8})$"}
 ],
 "multiline_timeout_ms": 3000,
 "url": "https://tracker.example/t/{id}?pk={passkey}&n={title}",
 "secret_fields": ["uploader"]
}`

var soakSizes = []struct {
	text  string
	bytes int64
}{
	{"1.5 GB", 1_500_000_000},
	{"700 MiB", 734_003_200},
	{"12.25 GiB", 13_153_337_344},
	{"350.5 MB", 350_500_000},
}

// soakEscTitle is what the url template makes of soakTitle: square brackets
// are not URL safe, so they are percent escaped.
func soakEscTitle(id int) string { return fmt.Sprintf("Mov.%d.%%5B2024%%5D.1080p-GRP", id) }

type soakMsg struct{ kind, nick, channel, text string }

// soakAnnounce is the text of one announce and the release it must produce.
type soakAnnounce struct {
	msgs []soakMsg
	want string // soakSig of the expected release, "" when none is expected
}

func soakSig(r *Release) string {
	return fmt.Sprintf("%s|%s|%s|%d|%t|%s|%s|%s", r.Channel, r.Announcer, r.Title, r.Size, r.Freeleech, r.Category, r.Uploader, r.URL)
}

// soakSingle is one line from the Alpha style rule, with colour and bold
// codes around the fields as trackers send them. The announcer and channel
// are spelled as given, which is how the release reports them.
func soakSingle(id int, nick, ch string) soakAnnounce {
	sz := soakSizes[id%len(soakSizes)]
	fl, wantFL := "--", false
	if id%2 == 0 {
		fl, wantFL = "FL", true
	}
	cat := []string{"Movies", "TV", "Music"}[id%3]
	pk := fmt.Sprintf("%08x", id*2654435761%0xffffffff)
	text := fmt.Sprintf("\x02\x0304[%s]\x0f \x0303%s\x03 (%s) \x1f%s\x0f %d %s", cat, soakTitle(id), sz.text, fl, id, pk)
	url := fmt.Sprintf("https://tracker.example/dl/%d/%s.torrent?passkey=%s", id, soakEscTitle(id), pk)
	want := soakSig(&Release{Channel: ch, Announcer: nick, Title: soakTitle(id), Size: sz.bytes, Freeleech: wantFL, Category: cat, URL: url})
	return soakAnnounce{msgs: []soakMsg{{"PRIVMSG", nick, ch, text}}, want: want}
}

// soakMulti is the Beta and Gamma style announce over two or three lines.
// Without a size the optional middle line is left out.
func soakMulti(id int, nick, ch string, withSize bool) soakAnnounce {
	cat := []string{"movies", "tv", "music"}[id%3]
	pk := fmt.Sprintf("%08x", id*40503%0xffffffff)
	fl, wantFL := "", false
	if id%4 == 0 {
		fl, wantFL = " FL", true
	}
	msgs := []soakMsg{{"PRIVMSG", nick, ch, fmt.Sprintf("\x02NEW\x02 \x0307%s\x03 in %s%s", soakTitle(id), cat, fl)}}
	var size int64
	uploader := ""
	if withSize {
		sz := soakSizes[id%len(soakSizes)]
		size = sz.bytes
		uploader = fmt.Sprintf("up%d", id%7)
		msgs = append(msgs, soakMsg{"PRIVMSG", nick, ch, fmt.Sprintf("\x0302SIZE %s  UPLOADER %s\x0f", sz.text, uploader)})
	}
	msgs = append(msgs, soakMsg{"PRIVMSG", nick, ch, fmt.Sprintf("URL %d %s", id, pk)})
	url := fmt.Sprintf("https://tracker.example/t/%d?pk=%s&n=%s", id, pk, soakEscTitle(id))
	want := soakSig(&Release{Channel: ch, Announcer: nick, Title: soakTitle(id), Size: size, Freeleech: wantFL, Category: cat, Uploader: uploader, URL: url})
	return soakAnnounce{msgs: msgs, want: want}
}

// soakFor builds the announce a given announcer would send, by nick.
func soakFor(id int, nick, ch string) soakAnnounce {
	switch l := strings.ToLower(nick); {
	case strings.HasPrefix(l, "alpha"):
		return soakSingle(id, nick, ch)
	case strings.HasPrefix(l, "beta"):
		return soakMulti(id, nick, ch, true)
	default:
		return soakMulti(id, nick, ch, false)
	}
}

// ---------------------------------------------------------------- rig

type soakRigOpts struct {
	script      soakScript
	rules       []string
	channels    []Channel
	timing      Timing
	nickserv    string
	keepEvents  bool
	keepRel     bool
	relBuf      int
	verify      func(*Release) string
	beforeMatch func(Message)
	onMessage   func(Message) // replaces the integrator's callback
}

// soakRig is the integrator: matchers from JSON rules, a client wired to the
// scripted server, and a consumer goroutine.
type soakRig struct {
	t        *testing.T
	srv      *soakServer
	matchers []*Matcher
	mclock   *soakClock
	cl       *Client
	ev       *soakEvents
	col      *soakCollector
	rels     chan *Release
	runErr   chan error
	cancel   context.CancelFunc
	consumed chan struct{}

	sent     atomic.Int64 // releases handed to the consumer
	msgs     atomic.Int64 // messages seen by OnMessage
	rejected atomic.Int64 // announces that matched but were refused
	rejErr   atomic.Value // last refusal
	stopOnce sync.Once
	stopErr  error
}

func newSoakRig(t *testing.T, o soakRigOpts) *soakRig {
	t.Helper()
	leakCheck(t)
	r := &soakRig{t: t, mclock: newSoakClock(), ev: &soakEvents{keep: o.keepEvents}, col: newSoakCollector(o.keepRel, o.verify)}
	for _, js := range o.rules {
		var rule Rule
		if err := json.Unmarshal([]byte(js), &rule); err != nil {
			t.Fatalf("rule json: %v", err)
		}
		m, err := NewMatcher(rule, WithClock(r.mclock.Now))
		if err != nil {
			t.Fatalf("rule %q: %v", rule.Name, err)
		}
		r.matchers = append(r.matchers, m)
	}
	r.srv = newSoakServer(t, o.script)
	buf := o.relBuf
	if buf == 0 {
		buf = 256
	}
	r.rels = make(chan *Release, buf)
	r.runErr = make(chan error, 1)
	r.consumed = make(chan struct{})

	channels := o.channels
	if channels == nil {
		channels = []Channel{{Name: "#releases"}, {Name: "#Priv[VIP]", InviteCommand: "msg ChanServ INVITE {channel}"}}
	}
	timing := o.timing
	if timing == (Timing{}) {
		timing = soakTiming()
	}
	cfg := Config{
		Server: r.srv.fs.addr(), Nick: soakNick, NickServPassword: o.nickserv,
		Channels: channels, Dial: r.srv.fs.dial, Timing: timing,
		Jitter: func() float64 { return 0 },
		OnEvent: func(e Event) {
			r.ev.add(e)
			if e.Kind == EventCaseMapping {
				// Reconnects reset the mapping, so every session start
				// reports it again and the matchers must follow.
				for _, m := range r.matchers {
					m.SetCaseMapping(e.CaseMapping)
				}
			}
		},
	}
	cfg.OnMessage = func(msg Message) {
		r.msgs.Add(1)
		if o.beforeMatch != nil {
			o.beforeMatch(msg)
		}
		if o.onMessage != nil {
			o.onMessage(msg)
			return
		}
		for _, m := range r.matchers {
			rel, err := m.Match(msg)
			if err != nil {
				r.rejected.Add(1)
				r.rejErr.Store(err.Error())
			}
			if rel != nil {
				r.sent.Add(1)
				r.rels <- rel
			}
		}
	}
	cl, err := NewClient(cfg)
	if err != nil {
		t.Fatal(err)
	}
	r.cl = cl
	go func() {
		defer close(r.consumed)
		for rel := range r.rels {
			r.col.add(rel)
		}
	}()
	t.Cleanup(func() { r.stop() })
	return r
}

// soakTiming is the fast clock: every delay is tens of milliseconds or less.
func soakTiming() Timing {
	return Timing{
		BackoffMin: 30 * time.Millisecond, BackoffMax: 120 * time.Millisecond,
		RejoinMin: 20 * time.Millisecond, RejoinMax: 80 * time.Millisecond,
		StableAfter: time.Hour, NickServWait: 10 * time.Second, CapWait: 10 * time.Second,
		SendInterval: time.Millisecond, SendBurst: 4, InviteWait: 15 * time.Millisecond,
		JoinConfirm: time.Hour, SlowRetry: time.Hour, LongRetry: time.Hour,
		IdleTimeout: time.Hour, PingTimeout: time.Hour, RegisterWait: 10 * time.Second,
	}
}

func (r *soakRig) start() *soakRig {
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel
	go func() { r.runErr <- r.cl.Run(ctx) }()
	return r
}

// stop cancels the client, waits for Run and the consumer, and returns what
// Run returned. It is safe to call twice.
func (r *soakRig) stop() error {
	r.stopOnce.Do(func() {
		if r.cancel == nil {
			close(r.rels)
			<-r.consumed
			return
		}
		r.cancel()
		select {
		case r.stopErr = <-r.runErr:
		case <-time.After(10 * time.Second):
			r.t.Error("Run did not return after cancel")
			return
		}
		close(r.rels)
		<-r.consumed
	})
	return r.stopErr
}

// settle waits until the server's PING came back, which means every earlier
// line went through OnMessage, and the consumer has taken every release.
func (r *soakRig) settle(sc *soakConn, tag string) {
	r.t.Helper()
	sc.barrier(tag)
	soakWait(r.t, "the consumer to catch up", func() bool { return r.sent.Load() == int64(r.col.count()) })
}

// waitEvents waits until n events of the kind have happened in all.
func (r *soakRig) waitEvents(k EventKind, n int) {
	r.t.Helper()
	soakWait(r.t, fmt.Sprintf("%d %s events", n, k), func() bool { return r.ev.count(k) >= n })
}

// play sends announces in order, one message after the other.
func (r *soakRig) play(sc *soakConn, anns ...soakAnnounce) {
	r.t.Helper()
	for _, a := range anns {
		for _, m := range a.msgs {
			sc.say(m.kind, m.nick, m.channel, m.text)
		}
	}
}

func soakIsCanceled(err error) bool { return errors.Is(err, context.Canceled) }
