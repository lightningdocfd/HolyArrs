package sources

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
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

	// The channels joined and the connection's secrets, set before the
	// client starts and read only by its reader.
	channels []string
	secrets  []string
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
	keep, listed := map[int64]bool{}, true
	for _, err := range errs {
		slog.Warn("irc: a rule could not be read", "network", c.name, "error", err)
		var re *ircRuleError
		if !errors.As(err, &re) {
			listed = false
		} else if re.kept {
			keep[re.id] = true
		}
	}
	// Without the list of rules nothing is known to have changed.
	if !listed {
		return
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
	for _, l := range c.rules {
		if keep[l.Rule.ID] {
			live = append(live, l)
		}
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
	secrets := ircSecretTexts(cfg)
	c.secrets = secrets
	c.channels = nil
	for _, ch := range cfg.Channels {
		c.channels = append(c.channels, ch.Name)
	}
	w := c.newWriter(ctx, secrets)
	defer w.close()
	cfg.Dial = c.dial
	cfg.Timing = c.rt.Timing
	cfg.OnMessage = c.onMessage(w)
	cfg.OnEvent = func(ev irc.Event) {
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
	err = client.Run(ctx)
	switch {
	case ctx.Err() != nil:
		w.state("stopped", "")
		return nil
	case irc.IsFatal(err):
		w.state("failed", w.redact(err.Error()))
		<-ctx.Done()
		return nil
	}
	return err
}

// onMessage reads one channel message with every rule of the network. It
// runs on the connection's reader, so it only matches, logs and queues.
func (c *ircConn) onMessage(w *ircWriter) func(irc.Message) {
	return func(msg irc.Message) {
		defer func() {
			if p := recover(); p != nil {
				slog.Error("irc: reading a message crashed", "network", c.name, "type", fmt.Sprintf("%T", p))
			}
		}()
		rules := c.snapshot()
		entry, channel := c.logLine(msg, rules)
		logged := channel != ""
		heard, deaf := false, irc.OtherChannel
		for _, l := range rules {
			if h := l.Matcher.Hears(msg); h != irc.Heard {
				deaf = max(deaf, h)
				continue
			}
			heard = true
			e := entry
			e.Rule = l.Rule.Name
			c.readWith(w, l, msg, e, channel)
		}
		// A services bot answering in the channel is not an announce, so it is not logged.
		if heard || !logged || msg.Kind == irc.KindNotice && strings.HasSuffix(strings.ToLower(msg.Nick), "serv") {
			return
		}
		switch deaf {
		case irc.OtherNick:
			entry.Outcome = ircLogNick
		case irc.UnreadNotice:
			entry.Outcome = ircLogNotice
		default:
			entry.Outcome = ircLogNoRule
		}
		c.rt.addLog(c.id, channel, entry)
	}
}

// logLine is the redacted start of a log entry and the joined channel it
// belongs to. The channel is empty for any other message, which is never kept.
func (c *ircConn) logLine(msg irc.Message, rules []ircLiveRule) (IRCLogEntry, string) {
	c.mu.Lock()
	cm := c.cm
	c.mu.Unlock()
	i := slices.IndexFunc(c.channels, func(name string) bool { return cm.Equal(name, msg.Channel) })
	if i < 0 {
		return IRCLogEntry{}, ""
	}
	secrets := c.hidden(msg.Text, rules)
	return IRCLogEntry{At: time.Now().UTC(), Channel: ircRedact(msg.Channel, secrets), Nick: ircRedact(msg.Nick, secrets), Text: ircRedact(msg.Text, secrets)}, c.channels[i]
}

// hidden lists what must not be kept from a line: the connection's secrets,
// every rule's passkey and the key values the patterns capture from it.
func (c *ircConn) hidden(text string, rules []ircLiveRule) []string {
	out := slices.Clone(c.secrets)
	for _, l := range rules {
		out = append(out, l.passkey)
		out = append(out, l.Matcher.SecretValues(text)...)
	}
	return out
}

// readWith reads a message with a rule that listens to it.
func (c *ircConn) readWith(w *ircWriter, l ircLiveRule, msg irc.Message, e IRCLogEntry, channel string) {
	log := func(outcome string) uint64 {
		if channel == "" {
			return 0
		}
		e.Outcome = outcome
		if outcome != ircLogNoMatch {
			secrets := c.hidden(msg.Text, c.snapshot())
			e.Parts = ircLogParts(e.Text, l.Matcher.Marks(msg.Text), secrets)
		}
		return c.rt.addLog(c.id, channel, e)
	}
	rel, err := l.Matcher.Match(msg)
	switch {
	case err != nil:
		w.note(l.Rule.ID, "an announce could not be read: "+ircClip(err.Error(), 200))
		log(ircLogBad)
		return
	case rel == nil && l.Matcher.Waiting(msg):
		log(ircLogWaiting)
		return
	case rel == nil:
		log(ircLogNoMatch)
		return
	}
	secrets := c.hidden(msg.Text, c.snapshot())
	e.Title, e.Category = ircRedact(rel.Title, secrets), ircRedact(rel.Category, secrets)
	e.Size, e.Freeleech = rel.Size, rel.Freeleech
	// Filtered before the queue, so a dropped announce is neither stored nor counted as handled.
	if why := ircFilterOf(l.Rule).LeftOutBy(rel); why != "" {
		c.rt.filtered.Add(1)
		e.Filter = why
		log(ircLogFiltered)
		return
	}
	line := log(ircLogRead)
	if !c.rt.enqueue(announceJob{ruleID: l.Rule.ID, srcID: l.Source.ID, item: ircItem(l.IRCRuntimeRule, rel), keys: l.Keys(), net: c.id, line: line}, c.name) {
		c.rt.setLog(c.id, line, func(e *IRCLogEntry) { e.Outcome = ircLogDropped })
	}
}

// ircItem makes the feed item of an announced Release. The address holds the
// passkey, which cleanLink hides again before anything is stored.
func ircItem(r IRCRuntimeRule, rel *irc.Release) Item {
	it := Item{Title: rel.Title, GUID: rel.URL, Link: r.Link(rel), Size: rel.Size, Protocol: "torrent", Published: time.Now().UTC(), InfoHash: strings.ToLower(rel.InfoHash),
		Category: strings.TrimSpace(rel.Category)}
	// As an indexer flag, so Quality Rules score it like any Source's.
	if rel.Freeleech {
		it.addFlag(mediafiles.FlagFreeleech)
	}
	return it
}

// enqueue hands a job to the worker, or drops it when the queue is full so a
// slow Grab never holds up the reader.
func (r *IRCRuntime) enqueue(j announceJob, network string) bool {
	select {
	case r.queue <- j:
		return true
	default:
		if n := r.dropped.Add(1); n == 1 || n%100 == 0 {
			slog.Warn("irc: the announce queue is full, announces are dropped", "network", network, "dropped", n)
		}
		return false
	}
}

// work takes announces one at a time until ctx ends, and writes the rules'
// announce notes now and then; Run writes the last ones as it stops.
func (r *IRCRuntime) work(ctx context.Context) {
	every := r.NoteEvery
	if every <= 0 {
		every = defaultNoteEvery
	}
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			r.flushNotes(ctx)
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
	chosen, held := 0, 0
	jobs.Guard("irc_announce", func() { chosen, held, err = r.Search.OnAnnounce(jctx, j.srcID, j.item, j.keys) })
	result := ircResultPassed
	switch {
	case err != nil:
		result = ircResultFailed
	case chosen > 0:
		result = ircResultChosen
	case held > 0:
		result = ircResultHeld
	}
	r.setLog(j.net, j.line, func(e *IRCLogEntry) { e.Result = result })
	reason := ""
	if err != nil {
		text := err.Error()
		for _, secret := range append([]string{j.item.Link}, j.keys...) {
			if secret != "" {
				text = strings.ReplaceAll(text, secret, "***")
			}
		}
		reason = "an announce was not handled: " + ircClip(text, 200)
	}
	r.noteAnnounce(j.ruleID, reason)
}

// announceNote is when a rule last read an announce and why it could not, if so.
type announceNote struct {
	at     time.Time
	reason string
}

// noteAnnounce keeps a rule's note in memory until the next flush; a later
// note replaces an earlier one, as its write would have.
func (r *IRCRuntime) noteAnnounce(ruleID int64, reason string) {
	r.init()
	r.notesMu.Lock()
	r.notes[ruleID] = announceNote{at: time.Now().UTC(), reason: reason}
	r.notesMu.Unlock()
}

// PendingNote is a rule's note kept since the last flush.
func (r *IRCRuntime) PendingNote(ruleID int64) (time.Time, string, bool) {
	r.init()
	r.notesMu.Lock()
	defer r.notesMu.Unlock()
	n, ok := r.notes[ruleID]
	return n.at, n.reason, ok
}

// flushNotes writes the kept notes in one write. Notes that fail to write
// are kept for the next flush unless a newer one came meanwhile.
func (r *IRCRuntime) flushNotes(ctx context.Context) {
	r.init()
	r.notesMu.Lock()
	notes := r.notes
	r.notes = map[int64]announceNote{}
	r.notesMu.Unlock()
	if len(notes) == 0 {
		return
	}
	if err := r.Service.NoteAnnounces(ctx, notes); err != nil {
		r.notesMu.Lock()
		for id, n := range notes {
			if _, newer := r.notes[id]; !newer {
				r.notes[id] = n
			}
		}
		r.notesMu.Unlock()
		if ctx.Err() == nil {
			slog.Warn("irc: the rules' announce notes could not be written", "error", err)
		}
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
