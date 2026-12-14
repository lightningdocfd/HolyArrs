package sources

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/irc"
)

// ircLiveRule is a rule being read, with the digest that says whether an
// edit changed it (an unchanged matcher keeps the multi line announce it is
// in the middle of).
type ircLiveRule struct {
	IRCRuntimeRule
	print string
}

// ircConn is one network's connection and what it needs to read announces.
type ircConn struct {
	id         int64
	name       string
	print      string
	allowLocal bool
	rt         *IRCRuntime
	cancel     context.CancelFunc
	done       <-chan struct{}

	mu    sync.Mutex
	rules []ircLiveRule
	cm    irc.CaseMapping
}

// stop ends the connection and waits for its loop.
func (c *ircConn) stop() {
	c.cancel()
	<-c.done
}

// rulePrint is a digest of what a matcher was built from.
func rulePrint(r IRCRuntimeRule) string {
	b, _ := json.Marshal(r.Rule.Definition)
	h := sha256.New()
	h.Write(b)
	f, _ := json.Marshal(ircFilterOf(r.Rule))
	fmt.Fprintf(h, "|%d|%d|%s|%s", r.Rule.ID, r.Source.ID, r.passkey, f)
	return hex.EncodeToString(h.Sum(nil))
}

// loadRules builds the matchers of the network's enabled rules, keeping the
// ones that did not change.
func (r *IRCRuntime) loadRules(ctx context.Context, c *ircConn) {
	rules, errs := r.Service.RuntimeRules(ctx, c.id)
	if ctx.Err() != nil {
		return
	}
	for _, err := range errs {
		slog.Warn("irc: a rule was left out", "network", c.name, "error", err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	old := map[int64]ircLiveRule{}
	for _, l := range c.rules {
		old[l.Rule.ID] = l
	}
	live := make([]ircLiveRule, 0, len(rules))
	for _, rr := range rules {
		p := rulePrint(rr)
		if o, ok := old[rr.Rule.ID]; ok && o.print == p {
			o.Source = rr.Source
			live = append(live, o)
			continue
		}
		rr.Matcher.SetCaseMapping(c.cm)
		live = append(live, ircLiveRule{IRCRuntimeRule: rr, print: p})
	}
	c.rules = live
}

func (c *ircConn) snapshot() []ircLiveRule {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.rules
}

func (c *ircConn) setCaseMapping(cm irc.CaseMapping) {
	c.mu.Lock()
	c.cm = cm
	rules := c.rules
	c.mu.Unlock()
	for _, l := range rules {
		l.Matcher.SetCaseMapping(cm)
	}
}

// dialer gives the function that opens connections: public addresses only,
// or any but cloud metadata ones when the network may use the local network.
func (r *IRCRuntime) dialer(allowLocal bool) irc.DialFunc {
	if r.Dial != nil {
		return r.Dial(allowLocal)
	}
	allow := outbound.PublicOnly
	if allowLocal {
		allow = outbound.NotMetadata
	}
	return outbound.PolicyDialer(allow).DialContext
}

// dial opens a connection through the policy. A refused address cannot be
// fixed by trying again, so it is marked fatal for the client.
func (c *ircConn) dial(ctx context.Context, network, addr string) (net.Conn, error) {
	conn, err := c.rt.dialer(c.allowLocal)(ctx, network, addr)
	if err != nil && errors.Is(err, outbound.ErrAddressRefused) {
		hint := ""
		if !c.allowLocal && !errors.Is(err, outbound.ErrMetadataRefused) {
			hint = " (a server on the local network needs that setting turned on)"
		}
		return nil, fmt.Errorf("%w: the network policy refused the server address%s", irc.ErrFatal, hint)
	}
	return conn, err
}

// badCertificate says the error is a failed check of the server's
// certificate, which no retry fixes.
func badCertificate(err error) bool {
	var cv *tls.CertificateVerificationError
	var ua x509.UnknownAuthorityError
	var he x509.HostnameError
	var ci x509.CertificateInvalidError
	return errors.As(err, &cv) || errors.As(err, &ua) || errors.As(err, &he) || errors.As(err, &ci)
}

// run is the network's loop body. It returns only when ctx ends; after a
// stop that no retry can fix it records the reason and waits, so the
// supervisor does not start it again against the same refusal. An edit
// restarts the loop.
func (c *ircConn) run(ctx context.Context) error {
	cfg, err := c.rt.Service.NetworkConfig(ctx, c.id)
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return fmt.Errorf("reading the stored settings: %w", err)
	}
	secrets := []string{cfg.ServerPassword, cfg.SASL.Password, cfg.NickServPassword}
	for _, ch := range cfg.Channels {
		secrets = append(secrets, ch.Key)
	}
	rctx, rcancel := context.WithCancel(ctx)
	defer rcancel()
	w := c.newWriter(ctx, secrets)
	defer w.close()
	var fatal sync.Once
	fatalStop := func(why string) {
		fatal.Do(func() {
			w.state("failed", why)
			rcancel()
		})
	}
	cfg.Dial = c.dial
	cfg.Timing = c.rt.Timing
	cfg.OnMessage = c.onMessage(w)
	cfg.OnEvent = func(ev irc.Event) {
		if ev.Kind == irc.EventDisconnected && badCertificate(ev.Err) {
			fatalStop("the server's certificate could not be checked")
			return
		}
		if ev.Kind == irc.EventCaseMapping {
			c.setCaseMapping(ev.CaseMapping)
			return
		}
		w.event(ev, ctx.Err() != nil)
	}
	client, err := irc.NewClient(cfg)
	if err != nil {
		w.state("failed", "the connection settings cannot be used")
		<-ctx.Done()
		return nil
	}
	w.state("connecting", "")
	err = client.Run(rctx)
	switch {
	case ctx.Err() != nil:
		w.state("stopped", "")
		return nil
	case irc.IsFatal(err):
		w.state("failed", w.redact(err.Error()))
		<-ctx.Done()
		return nil
	case rctx.Err() != nil:
		<-ctx.Done()
		return nil
	}
	return err
}

// onMessage reads one channel message with every rule of the network. It
// runs on the connection's reader, so it only matches and queues.
func (c *ircConn) onMessage(w *ircWriter) func(irc.Message) {
	return func(msg irc.Message) {
		defer func() {
			if p := recover(); p != nil {
				slog.Error("irc: reading a message crashed", "network", c.name, "type", fmt.Sprintf("%T", p))
			}
		}()
		for _, l := range c.snapshot() {
			rel, err := l.Matcher.Match(msg)
			if err != nil {
				w.note(l.Rule.ID, "an announce could not be read: "+ircClip(err.Error(), 200))
				continue
			}
			if rel == nil {
				continue
			}
			// Filtered before the queue, so a dropped announce is neither stored nor counted as handled.
			if !ircFilterOf(l.Rule).Allows(rel) {
				c.rt.filtered.Add(1)
				continue
			}
			c.rt.enqueue(announceJob{ruleID: l.Rule.ID, srcID: l.Source.ID, item: ircItem(l.IRCRuntimeRule, rel), keys: l.Keys()}, c.name)
		}
	}
}

// ircItem makes the feed item of an announced Release. The address holds the
// passkey, which cleanLink hides again before anything is stored.
func ircItem(r IRCRuntimeRule, rel *irc.Release) Item {
	return Item{Title: rel.Title, GUID: rel.URL, Link: r.Link(rel), Size: rel.Size, Protocol: "torrent", Published: time.Now().UTC(), InfoHash: strings.ToLower(rel.InfoHash),
		Freeleech: rel.Freeleech, Category: strings.TrimSpace(rel.Category)}
}

// enqueue hands a job to the worker, or drops it when the queue is full so a
// slow Grab never holds up the reader.
func (r *IRCRuntime) enqueue(j announceJob, network string) {
	select {
	case r.queue <- j:
	default:
		if n := r.dropped.Add(1); n == 1 || n%100 == 0 {
			slog.Warn("irc: the announce queue is full, announces are dropped", "network", network, "dropped", n)
		}
	}
}

// work takes announces one at a time until ctx ends.
func (r *IRCRuntime) work(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case j := <-r.queue:
			r.handle(ctx, j)
		}
	}
}

func (r *IRCRuntime) handle(ctx context.Context, j announceJob) {
	defer r.handled.Add(1)
	jctx, cancel := context.WithTimeout(ctx, announceJobTimeout)
	defer cancel()
	var err error
	jobs.Guard("irc_announce", func() { _, _, err = r.Search.OnAnnounce(jctx, j.srcID, j.item, j.keys) })
	reason := ""
	if err != nil {
		reason = "an announce was not handled: " + ircClip(err.Error(), 200)
	}
	if ctx.Err() == nil {
		_ = r.Service.NoteAnnounce(ctx, j.ruleID, reason)
	}
}

// ircClip cuts text to n bytes on a rune boundary.
func ircClip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

func utf8RuneStart(b byte) bool { return b&0xC0 != 0x80 }

func ircID(n int64) string { return strconv.FormatInt(n, 10) }
