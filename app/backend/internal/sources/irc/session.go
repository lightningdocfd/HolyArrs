package irc

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const defaultChanTypes = "#&+!"

type readResult struct {
	line string
	err  error
}

// session is one connection from dial to close. Everything except the
// reader goroutine and timer callbacks runs on the goroutine that calls
// run, so its fields need no locks.
type session struct {
	c      *Client
	ctx    context.Context
	conn   net.Conn
	w      *lineWriter
	lines  chan readResult
	jobs   chan func() error
	done   chan struct{}
	wg     sync.WaitGroup
	tmu    sync.Mutex
	timers map[*time.Timer]struct{} // armed timers, dropped as they fire

	nick      string // our nick as the server knows it
	tryNick   string // the nick we last asked for
	nickTries int
	nicklen   int // longest nick the server accepts, from 005
	cm        CaseMapping
	chantypes string

	reg      regState
	chans    map[string]*chanState
	identing bool // waiting for the NickServ reply before joining
	joining  bool // joins have started
	ping     bool // our PING is outstanding

	registeredAt time.Time
}

// defaultNickLen is the nick length assumed until 005 says otherwise; it is
// the common modern limit, and the protocol minimum of 9 is far too small.
const defaultNickLen = 30

func newSession(ctx context.Context, c *Client, conn net.Conn) *session {
	done := make(chan struct{})
	lim := newLimiter(c.tim.SendBurst, c.tim.SendInterval, c.cfg.Now)
	s := &session{
		c: c, ctx: ctx, conn: conn,
		w:     newLineWriter(conn, lim, c.cfg.Now, done),
		lines: make(chan readResult), jobs: make(chan func() error, 16), done: done,
		nick: c.cfg.Nick, tryNick: c.cfg.Nick, cm: CaseRFC1459, chantypes: defaultChanTypes,
		chans: map[string]*chanState{}, timers: map[*time.Timer]struct{}{}, nicklen: defaultNickLen,
	}
	c.setCaseMapping(CaseRFC1459)
	for _, ch := range c.cfg.Channels {
		s.chans[s.cm.Fold(ch.Name)] = &chanState{cfg: ch}
	}
	return s
}

// finish stops timers and waits for the reader goroutine.
func (s *session) finish() {
	close(s.done)
	s.tmu.Lock()
	for t := range s.timers {
		t.Stop()
	}
	s.tmu.Unlock()
	s.wg.Wait()
}

// after runs fn on the session goroutine once d has passed.
func (s *session) after(d time.Duration, fn func() error) {
	// The lock is held until the timer is recorded, so a timer that fires at
	// once still finds itself in the set when it removes itself.
	s.tmu.Lock()
	defer s.tmu.Unlock()
	var t *time.Timer
	t = time.AfterFunc(d, func() {
		s.tmu.Lock()
		delete(s.timers, t)
		s.tmu.Unlock()
		select {
		case s.jobs <- fn:
		case <-s.done:
		}
	})
	s.timers[t] = struct{}{}
}

func (s *session) readLoop() {
	defer s.wg.Done()
	lr := newLineReader(s.conn, &s.c.dropped)
	for {
		line, err := lr.next()
		select {
		case s.lines <- readResult{line, err}:
		case <-s.done:
			return
		}
		if err != nil {
			return
		}
	}
}

func (s *session) run() error {
	s.wg.Add(2)
	go s.readLoop()
	go func() {
		defer s.wg.Done()
		s.w.loop()
	}()
	if err := s.startRegistration(); err != nil {
		return err
	}
	idle := time.NewTimer(s.c.tim.IdleTimeout)
	defer idle.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return s.ctx.Err()
		case r := <-s.lines:
			if r.err != nil {
				if werr := s.w.failure(); werr != nil {
					return fmt.Errorf("irc: write: %w", werr)
				}
				return fmt.Errorf("irc: read: %w", r.err)
			}
			s.ping = false
			idle.Reset(s.c.tim.IdleTimeout)
			if err := s.handleRaw(r.line); err != nil {
				return err
			}
		case fn := <-s.jobs:
			if err := fn(); err != nil {
				return err
			}
		case <-idle.C:
			if s.ping {
				return errors.New("irc: server stopped answering")
			}
			s.ping = true
			idle.Reset(s.c.tim.PingTimeout)
			if err := s.w.send("PING", "keepalive"); err != nil {
				return err
			}
		}
	}
}

func (s *session) handleRaw(raw string) error {
	l, err := ParseLine(raw)
	if err != nil {
		return nil // an unreadable line from the server is ignored
	}
	switch l.Command {
	case "PING":
		arg := ""
		if len(l.Params) > 0 {
			arg = l.Params[len(l.Params)-1]
		}
		// A server argument we may not echo (control bytes, or longer than
		// a line we may send) is skipped, not allowed to end the session.
		if err := s.w.sendTrailing("PONG", arg); err != nil && !errors.Is(err, ErrBadParam) {
			return err
		}
		return nil
	case "ERROR":
		return s.serverError(l)
	case "PRIVMSG", "NOTICE":
		return s.handleText(l)
	case "CAP", "AUTHENTICATE", "903", "904", "905", "906", "907", "421":
		return s.handleRegistration(l)
	case "900":
		if s.identing {
			s.identing = false
			return s.startJoins()
		}
	case "001":
		return s.handleWelcome(l)
	case "005":
		s.handleISupport(l)
	case "433":
		return s.handleNickInUse()
	case "432", "431":
		return fatalf("server refused the nick: %s", lastParam(l))
	case "464":
		return fatalf("server password refused")
	case "465":
		// A ban may lift or expire, so it is asked about again, slowly.
		return s.later("banned from the server: %s", lastParam(l))
	case "JOIN", "KICK", "INVITE", "NICK", "PART",
		"471", "473", "474", "475", "476", "477", "405", "403", "437", "520":
		return s.handleChannelEvent(l)
	}
	return nil
}

// retryError is a failure that is retried, but not before a long delay,
// such as a ban notice that may lift or a nick held by a ghost.
type retryError struct {
	err   error
	after time.Duration
}

func (e *retryError) Error() string { return e.err.Error() }
func (e *retryError) Unwrap() error { return e.err }

func retryAfter(err error) time.Duration {
	var re *retryError
	if errors.As(err, &re) {
		return re.after
	}
	return 0
}

// later is a failure that may pass without the settings changing, so the
// connection is tried again after the long delay rather than stopped.
func (s *session) later(format string, args ...any) error {
	return &retryError{fmt.Errorf("irc: "+format, args...), s.c.tim.LongRetry}
}

// RetriesSlowly says the failure is one that is tried again only after the
// long delay.
func RetriesSlowly(err error) bool { return retryAfter(err) > 0 }

func fatalf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrFatal, fmt.Sprintf(format, args...))
}

func lastParam(l Line) string {
	if len(l.Params) == 0 {
		return ""
	}
	return l.Params[len(l.Params)-1]
}

func (s *session) serverError(l Line) error {
	msg := lastParam(l)
	if lowered := strings.ToLower(msg); containsAny(lowered, "banned", "k-line", "g-line", "z-line", "akill") {
		return &retryError{fmt.Errorf("irc: server closed the link: %s", msg), s.c.tim.LongRetry}
	}
	return fmt.Errorf("irc: server error: %s", msg)
}

func containsAny(s string, words ...string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

// identifyConfirmed says whether a services notice reports a finished
// login. Only the two wordings services use for it count; the prompt that
// arrives right after the welcome ("this nickname is registered, please
// identify") must not, or joins would start before the login is done. Other
// wordings fall back to the NickServWait timeout.
func identifyConfirmed(text string) bool {
	t := strings.ToLower(StripFormatting(text))
	return containsAny(t, "you are now identified", "password accepted")
}

// identifyFailure classifies a NickServ notice that ends the login for good.
// It returns a message for the error, or "" when the text is not a failure.
func identifyFailure(text string) string {
	t := strings.ToLower(StripFormatting(text))
	switch {
	case containsAny(t, "invalid password", "password incorrect"):
		return "NickServ refused the password"
	case containsAny(t, "not registered", "isn't registered", "is not a registered", "isn't a registered"):
		return "NickServ says the nick is not registered"
	}
	return ""
}

func (s *session) handleText(l Line) error {
	if s.identing && l.Command == "NOTICE" && strings.EqualFold(l.Nick, "NickServ") {
		text := lastParam(l)
		if identifyConfirmed(text) {
			s.identing = false
			if err := s.startJoins(); err != nil {
				return err
			}
		} else if why := identifyFailure(text); why != "" {
			s.identing = false
			// While someone holds our nick, such as our own dropped
			// connection, we identify under another one, and services
			// refusing that says nothing about the settings. Coming back
			// later asks for our own nick again.
			if s.nickTries > 0 {
				return fmt.Errorf("irc: our nick is in use, and %s is not accepted for %s; trying again", s.nick, s.c.cfg.Nick)
			}
			return fatalf("%s: %s", why, text)
		}
	}
	if msg, ok := messageFromLine(l, s.c.cfg.Now(), s.chantypes); ok && s.c.cfg.OnMessage != nil {
		s.c.cfg.OnMessage(msg)
	}
	return nil
}

func (s *session) handleISupport(l Line) {
	for _, tok := range l.Params {
		k, v, _ := strings.Cut(tok, "=")
		switch k {
		case "CASEMAPPING":
			cm, known := ParseCaseMapping(strings.ToLower(v))
			if cm != s.cm {
				s.cm = cm
				s.refoldChannels()
			}
			s.c.setCaseMapping(cm)
			ev := Event{Kind: EventCaseMapping, CaseMapping: cm, Reason: cm.String()}
			if !known {
				ev.Err = fmt.Errorf("irc: unknown CASEMAPPING %q, using %s", v, cm)
			}
			s.c.emit(ev)
		case "NICKLEN":
			if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 200 {
				s.nicklen = n
			}
		case "CHANTYPES":
			if v != "" {
				s.chantypes = v
			}
		}
	}
}

func (s *session) handleWelcome(l Line) error {
	if s.reg.registered {
		return nil // a repeated welcome must not log in or join twice
	}
	if len(l.Params) > 0 && l.Params[0] != "" {
		s.nick = l.Params[0]
	}
	if s.saslWanted() && !s.reg.saslDone {
		// Joining now would run an unauthenticated session, which is the
		// fallback SASL users asked never to get.
		return s.later("server welcomed us without completing SASL")
	}
	s.reg.registered = true
	s.registeredAt = s.c.cfg.Now()
	s.c.emit(Event{Kind: EventRegistered})
	cfg := s.c.cfg
	if cfg.SASL.Account == "" && cfg.NickServPassword != "" {
		if err := s.w.sendTrailing("PRIVMSG", "NickServ", "IDENTIFY "+cfg.NickServPassword); err != nil {
			return err
		}
		s.identing = true
		s.after(s.c.tim.NickServWait, func() error {
			if !s.identing {
				return nil
			}
			s.identing = false
			return s.startJoins()
		})
		return nil
	}
	return s.startJoins()
}

func (s *session) handleNickInUse() error {
	if s.reg.registered {
		return nil
	}
	s.nickTries++
	if s.nickTries > maxNickRetries {
		return &retryError{fmt.Errorf("irc: nick in use after %d tries", maxNickRetries), s.c.tim.LongRetry}
	}
	s.tryNick = growNick(s.c.cfg.Nick, s.nickTries, s.nicklen)
	return s.w.send("NICK", s.tryNick)
}

// growNick appends n underscores to the nick, cutting the nick itself so
// the result still fits the server's length limit; an over-long nick would
// be refused as erroneous, which ends the session.
func growNick(base string, n, limit int) string {
	keep := max(limit-n, 1)
	for len(base) > keep {
		base = base[:keep]
	}
	for len(base) > 0 && !utf8.ValidString(base) {
		base = base[:len(base)-1]
	}
	return base + strings.Repeat("_", n)
}

const maxNickRetries = 5

func codeOf(cmd string) int {
	n, _ := strconv.Atoi(cmd)
	return n
}
