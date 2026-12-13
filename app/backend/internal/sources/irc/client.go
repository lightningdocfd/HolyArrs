// Package irc is a small IRC client that listens to tracker announce
// channels, and an engine that turns announcer messages into releases.
// It speaks RFC 1459 and RFC 2812 with IRCv3 capability negotiation and
// SASL PLAIN. It opens connections only through the injected dial function.
package irc

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// DialFunc opens a network connection. The caller supplies one that goes
// through the app's outbound policy.
type DialFunc func(ctx context.Context, network, addr string) (net.Conn, error)

// Channel is a channel to join.
type Channel struct {
	Name string `json:"name"`
	Key  string `json:"key,omitempty"`
	// InviteCommand is sent before joining, as "msg <target> <text>" with
	// {nick} and {channel} filled in, for networks where a services bot
	// must invite us first. The leading "msg" is optional.
	InviteCommand string `json:"invite_command,omitempty"`
}

// SASL holds PLAIN credentials. It is used when Account is not empty.
type SASL struct {
	Account  string
	Password string
}

// Timing holds the delays the client uses. Zero fields take the defaults;
// tests shrink them.
type Timing struct {
	IdleTimeout  time.Duration // silence before we send our own PING (4m)
	PingTimeout  time.Duration // further silence before we drop (2m)
	BackoffMin   time.Duration // first reconnect delay (5s)
	BackoffMax   time.Duration // reconnect delay cap (5m)
	StableAfter  time.Duration // uptime that resets the backoff (2m)
	RejoinMin    time.Duration // first rejoin delay (5s)
	RejoinMax    time.Duration // rejoin delay cap (5m)
	NickServWait time.Duration // wait for the identify notice (5s)
	CapWait      time.Duration // wait for the capability exchange (10s)
	SendInterval time.Duration // spacing of lines after a burst (500ms)
	SendBurst    int           // lines sent without spacing (4)
	InviteWait   time.Duration // wait for an INVITE before joining anyway (3s)
	JoinConfirm  time.Duration // wait for our JOIN to be echoed (45s)
	SlowRetry    time.Duration // retry delay for bans and similar refusals (15m)
	RegisterWait time.Duration // deadline for the welcome (120s)
	LongRetry    time.Duration // reconnect delay after a ban notice or nick clash (15m)
}

func (t Timing) withDefaults() Timing {
	d := func(v *time.Duration, def time.Duration) {
		if *v <= 0 {
			*v = def
		}
	}
	d(&t.IdleTimeout, 4*time.Minute)
	d(&t.PingTimeout, 2*time.Minute)
	d(&t.BackoffMin, 5*time.Second)
	d(&t.BackoffMax, 5*time.Minute)
	d(&t.StableAfter, 2*time.Minute)
	d(&t.RejoinMin, 5*time.Second)
	d(&t.RejoinMax, 5*time.Minute)
	d(&t.NickServWait, 5*time.Second)
	d(&t.CapWait, 10*time.Second)
	d(&t.SendInterval, 500*time.Millisecond)
	d(&t.InviteWait, 3*time.Second)
	d(&t.JoinConfirm, 45*time.Second)
	d(&t.SlowRetry, 15*time.Minute)
	d(&t.RegisterWait, 120*time.Second)
	d(&t.LongRetry, 15*time.Minute)
	if t.SendBurst <= 0 {
		t.SendBurst = 4
	}
	return t
}

// Config describes one server connection.
type Config struct {
	Server           string // host:port
	TLS              bool   // certificates are always verified
	Nick             string
	User             string
	RealName         string
	ServerPassword   string
	SASL             SASL
	NickServPassword string
	Channels         []Channel
	Dial             DialFunc

	// OnEvent and OnMessage run on the connection goroutine, so they must
	// return quickly; hand slow work to another goroutine.
	OnEvent   func(Event)
	OnMessage func(Message)

	Timing Timing
	Now    func() time.Time
	// Jitter returns a number in [0,1) used to spread reconnects.
	Jitter func() float64

	tlsRoots *x509.CertPool // tests only
}

// Client keeps one IRC connection alive.
type Client struct {
	cfg     Config
	tim     Timing
	invites map[string]inviteCmd
	dropped atomic.Uint64

	mu      sync.Mutex
	casemap CaseMapping
}

// NewClient checks the configuration. Every value that will be written to
// the server is checked here, so a bad one fails at setup and not mid
// session.
func NewClient(cfg Config) (*Client, error) {
	if cfg.Dial == nil {
		return nil, errors.New("irc: no dial function")
	}
	if _, _, err := net.SplitHostPort(cfg.Server); err != nil {
		return nil, fmt.Errorf("irc: server must be host:port: %w", err)
	}
	if cfg.Nick == "" || strings.ContainsAny(cfg.Nick, " \t") || cfg.Nick[0] == ':' {
		return nil, fmt.Errorf("irc: bad nick %q", cfg.Nick)
	}
	if cfg.User == "" {
		cfg.User = cfg.Nick
	}
	if cfg.RealName == "" {
		cfg.RealName = cfg.Nick
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Jitter == nil {
		cfg.Jitter = rand.Float64
	}
	if err := validateConfig(cfg); err != nil {
		return nil, err
	}
	c := &Client{cfg: cfg, tim: cfg.Timing.withDefaults(), invites: map[string]inviteCmd{}}
	for _, ch := range cfg.Channels {
		if ch.InviteCommand != "" {
			ic, err := parseInvite(ch.InviteCommand)
			if err != nil {
				return nil, fmt.Errorf("irc: channel %s: %w", ch.Name, err)
			}
			c.invites[ch.Name] = ic
		}
	}
	return c, nil
}

func validateConfig(cfg Config) error {
	if _, err := buildLine("NICK", cfg.Nick); err != nil || cfg.Nick == "" {
		return fmt.Errorf("irc: bad nick %q", cfg.Nick)
	}
	if _, err := buildTrailing("USER", cfg.User, "0", "*", cfg.RealName); err != nil {
		return fmt.Errorf("irc: bad user or real name: %w", err)
	}
	for name, v := range map[string]string{
		"server password": cfg.ServerPassword, "sasl account": cfg.SASL.Account,
		"sasl password": cfg.SASL.Password, "nickserv password": cfg.NickServPassword,
	} {
		if strings.ContainsAny(v, "\r\n\x00") {
			return fmt.Errorf("irc: %s has a control character", name)
		}
	}
	seen := map[string]bool{}
	for _, ch := range cfg.Channels {
		// Two names that fold together are one channel to the server, so
		// the second would silently replace the first one's key.
		f := CaseRFC1459.Fold(ch.Name)
		if seen[f] {
			return fmt.Errorf("irc: channel %q is listed twice", ch.Name)
		}
		seen[f] = true
		if ch.Name == "" || !strings.ContainsRune(defaultChanTypes, rune(ch.Name[0])) || strings.ContainsAny(ch.Name, ", \x07") {
			return fmt.Errorf("irc: bad channel name %q", ch.Name)
		}
		if _, err := buildLine("JOIN", ch.Name, ch.Key); err != nil || strings.ContainsAny(ch.Key, ", ") {
			return fmt.Errorf("irc: bad channel %q or key", ch.Name)
		}
	}
	return nil
}

// Dropped counts lines thrown away for being too long.
func (c *Client) Dropped() uint64 { return c.dropped.Load() }

// CaseMapping returns the mapping the server announced, or the default.
func (c *Client) CaseMapping() CaseMapping {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.casemap
}

func (c *Client) setCaseMapping(cm CaseMapping) {
	c.mu.Lock()
	c.casemap = cm
	c.mu.Unlock()
}

func (c *Client) emit(e Event) {
	if c.cfg.OnEvent != nil {
		c.cfg.OnEvent(e)
	}
}

// Run keeps a connection up until the context ends or a fatal condition
// stops it. It returns the context's error, or an error that wraps
// ErrFatal. Other failures are reported as Disconnected events and retried
// with backoff.
func (c *Client) Run(ctx context.Context) error {
	attempt := 0
	for {
		registered, err := c.runOnce(ctx)
		if ctx.Err() != nil {
			c.emit(Event{Kind: EventDisconnected, Err: ctx.Err()})
			return ctx.Err()
		}
		if IsFatal(err) {
			c.emit(Event{Kind: EventFatal, Err: err, Reason: err.Error()})
			return err
		}
		c.emit(Event{Kind: EventDisconnected, Err: err, Reason: err.Error()})
		// Uptime counts from the welcome, so a server that accepts and
		// then says nothing cannot keep the backoff short.
		if !registered.IsZero() && c.cfg.Now().Sub(registered) >= c.tim.StableAfter {
			attempt = 0
		}
		d := backoff(attempt, c.tim.BackoffMin, c.tim.BackoffMax, c.cfg.Jitter())
		d = max(d, retryAfter(err))
		attempt++
		if err := sleepCtx(ctx, d); err != nil {
			return err
		}
	}
}

// backoff doubles from min for each attempt up to max and adds up to a
// quarter on top so many clients do not reconnect in step.
// At the cap the jitter is taken off instead, so clients that have all
// reached the cap still spread out.
func backoff(attempt int, lo, hi time.Duration, r float64) time.Duration {
	d := lo
	for i := 0; i < attempt && d < hi; i++ {
		d *= 2
	}
	d = min(d, hi)
	j := time.Duration(float64(d) * r / 4)
	if d+j > hi {
		return hi - j
	}
	return d + j
}

// RunOnce makes one connection and serves it until it ends. A failure that
// a reconnect might fix is returned as is; one that cannot be fixed wraps
// ErrFatal.
func (c *Client) RunOnce(ctx context.Context) error {
	_, err := c.runOnce(ctx)
	return err
}

type dialResult struct {
	conn net.Conn
	err  error
}

// dial runs the injected dial function so that a cancelled context returns
// at once even if the function ignores it. A connection that arrives after
// that is closed.
func (c *Client) dial(ctx context.Context) (net.Conn, error) {
	ch := make(chan dialResult, 1)
	go func() {
		conn, err := c.cfg.Dial(ctx, "tcp", c.cfg.Server)
		ch <- dialResult{conn, err}
	}()
	select {
	case r := <-ch:
		if r.err == nil && r.conn == nil {
			return nil, errors.New("irc: dial returned no connection")
		}
		return r.conn, r.err
	case <-ctx.Done():
		go func() {
			if r := <-ch; r.conn != nil {
				_ = r.conn.Close()
			}
		}()
		return nil, ctx.Err()
	}
}

// runOnce is RunOnce that also reports when registration finished, or the
// zero time if it never did.
func (c *Client) runOnce(ctx context.Context) (registered time.Time, err error) {
	if err := ctx.Err(); err != nil {
		return time.Time{}, err
	}
	conn, err := c.dial(ctx)
	if err != nil {
		return time.Time{}, fmt.Errorf("irc: dial: %w", err)
	}
	if c.cfg.TLS {
		host, _, _ := net.SplitHostPort(c.cfg.Server)
		tc := tls.Client(conn, &tls.Config{ServerName: host, RootCAs: c.cfg.tlsRoots, MinVersion: tls.VersionTLS12})
		if err := tc.HandshakeContext(ctx); err != nil {
			_ = conn.Close()
			return time.Time{}, fmt.Errorf("irc: tls: %w", err)
		}
		conn = tc
	}
	// Closing the connection is what unblocks a read or write at once.
	quitDone := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(quitDone)
		quitAndClose(conn)
	})
	s := newSession(ctx, c, conn)
	// The cleanup is deferred so that a panicking callback still closes the
	// socket and stops the reader; the panic becomes an ordinary error.
	defer func() {
		// If the farewell has started, let it finish before the close below.
		// When the session loop wins the race against the callback, stop
		// cancels the pending farewell, so say it here instead.
		if !stop() {
			<-quitDone
		} else if ctx.Err() != nil {
			quitAndClose(conn)
		}
		_ = conn.Close()
		s.finish()
		registered = s.registeredAt
		if r := recover(); r != nil {
			err = fmt.Errorf("irc: callback panicked: %v", r)
		}
		if ctx.Err() != nil {
			err = ctx.Err()
		}
	}()
	c.emit(Event{Kind: EventConnected})
	return time.Time{}, s.run()
}

// quitWait bounds the farewell write so a stuck peer cannot delay shutdown.
const quitWait = 200 * time.Millisecond

// quitAndClose says goodbye on a best effort basis, so the server frees our
// nick at once instead of holding a ghost until it notices the reset.
func quitAndClose(conn net.Conn) {
	_ = conn.SetWriteDeadline(time.Now().Add(quitWait))
	_, _ = conn.Write([]byte("QUIT :bye\r\n"))
	_ = conn.Close()
}
