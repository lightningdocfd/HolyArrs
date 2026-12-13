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
	timers []*time.Timer

	nick      string // our nick as the server knows it
	tryNick   string // the nick we last asked for
	nickTries int
	cm        CaseMapping
	chantypes string

	reg      regState
	chans    map[string]*chanState
	identing bool // waiting for the NickServ reply before joining
	joining  bool // joins have started
	ping     bool // our PING is outstanding

	registeredAt time.Time
}

func newSession(ctx context.Context, c *Client, conn net.Conn) *session {
	lim := newLimiter(c.tim.SendBurst, c.tim.SendInterval)
	s := &session{
		c: c, ctx: ctx, conn: conn,
		w:     &lineWriter{conn: conn, lim: lim, ctx: ctx},
		lines: make(chan readResult), jobs: make(chan func() error, 16), done: make(chan struct{}),
		nick: c.cfg.Nick, tryNick: c.cfg.Nick, cm: CaseRFC1459, chantypes: defaultChanTypes,
		chans: map[string]*chanState{},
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
	for _, t := range s.timers {
		t.Stop()
	}
	s.tmu.Unlock()
	s.wg.Wait()
}

// after runs fn on the session goroutine once d has passed.
func (s *session) after(d time.Duration, fn func() error) {
	t := time.AfterFunc(d, func() {
		select {
		case s.jobs <- fn:
		case <-s.done:
		}
	})
	s.tmu.Lock()
	s.timers = append(s.timers, t)
	s.tmu.Unlock()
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
	s.wg.Add(1)
	go s.readLoop()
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
		return fatalf("banned from the server: %s", lastParam(l))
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
// login. The prompt that arrives right after the welcome ("this nickname is
// registered, please identify") must not count, or joins would start before
// the login is done.
func identifyConfirmed(text string) bool {
	t := strings.ToLower(text)
	if containsAny(t, "not identified", "please identify", "not logged in", "invalid", "incorrect", "denied") {
		return false
	}
	return containsAny(t, "now identified", "now recognized", "now logged in", "password accepted", "successfully identified", "you are identified")
}

func (s *session) handleText(l Line) error {
	if s.identing && l.Command == "NOTICE" && strings.EqualFold(l.Nick, "NickServ") && identifyConfirmed(lastParam(l)) {
		s.identing = false
		if err := s.startJoins(); err != nil {
			return err
		}
	}
	if msg, ok := messageFromLine(l, s.c.cfg.Now(), s.chantypes); ok && s.c.cfg.OnMessage != nil {
		s.c.cfg.OnMessage(msg)
	}
	return nil
}

func (s *session) handleISupport(l Line) {
	for _, tok := range l.Params {
		k, v, ok := strings.Cut(tok, "=")
		if !ok {
			continue
		}
		switch k {
		case "CASEMAPPING":
			cm, _ := ParseCaseMapping(strings.ToLower(v))
			if cm != s.cm {
				s.cm = cm
				s.refoldChannels()
			}
			s.c.setCaseMapping(cm)
			s.c.emit(Event{Kind: EventCaseMapping, CaseMapping: cm, Reason: cm.String()})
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
	s.tryNick += "_"
	return s.w.send("NICK", s.tryNick)
}

const maxNickRetries = 5

func codeOf(cmd string) int {
	n, _ := strconv.Atoi(cmd)
	return n
}
