package sources

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/irc"
)

// ircOp is one record to write about a network, a channel or a rule.
type ircOp struct {
	kind    byte // 'n' network state, 'c' channel, 'r' rule note, 'x' all channels left
	state   string
	reason  string
	channel string
	joined  bool
	ruleID  int64
}

// ircWriter writes what happens on a connection to the store, off the
// reader's goroutine, so a slow write never delays a ping or an announce.
// Its queue is bounded: a later state replaces an earlier one anyway, so a
// full queue drops the new record.
type ircWriter struct {
	c       *ircConn
	ctx     context.Context
	ops     chan ircOp
	done    chan struct{}
	secrets []string

	mu       sync.Mutex
	channels map[string]int64
}

func (c *ircConn) newWriter(ctx context.Context, secrets []string) *ircWriter {
	w := &ircWriter{c: c, ctx: context.WithoutCancel(ctx), ops: make(chan ircOp, 64), done: make(chan struct{}), secrets: secrets}
	go w.loop()
	return w
}

func (w *ircWriter) close() {
	close(w.ops)
	<-w.done
}

func (w *ircWriter) put(o ircOp) {
	defer func() { _ = recover() }() // a send after close during shutdown
	select {
	case w.ops <- o:
	default:
		slog.Debug("irc: a status record was dropped", "network", w.c.name)
	}
}

func (w *ircWriter) state(state, reason string) {
	w.put(ircOp{kind: 'n', state: state, reason: reason})
}
func (w *ircWriter) note(rule int64, reason string) {
	w.put(ircOp{kind: 'r', ruleID: rule, reason: reason})
}

// redact takes any stored password or key out of text before it is kept, so
// an error that quotes one cannot reach the store or the log.
func (w *ircWriter) redact(s string) string {
	for _, sec := range w.secrets {
		if sec != "" {
			s = strings.ReplaceAll(s, sec, "***")
		}
	}
	return ircClip(s, 300)
}

// ircSecretTexts lists the texts redact takes out for a network: its
// passwords, the channel keys and the invite commands. An invite command may
// carry a tracker key, so it is listed as typed, as sent with the nick and
// channel filled in, and word by word for the longer words of its text, since
// a server may quote only the key.
func ircSecretTexts(cfg irc.Config) []string {
	out := []string{cfg.ServerPassword, cfg.SASL.Password, cfg.NickServPassword}
	for _, ch := range cfg.Channels {
		out = append(out, ch.Key)
		if ch.InviteCommand == "" {
			continue
		}
		sent := strings.NewReplacer("{nick}", cfg.Nick, "{channel}", ch.Name).Replace(ch.InviteCommand)
		out = append(out, ch.InviteCommand, sent)
		words := strings.Fields(sent)
		if len(words) > 0 && (strings.EqualFold(words[0], "msg") || strings.EqualFold(words[0], "/msg")) {
			words = words[1:]
		}
		// The bot's nick, our nick and the channel are not secret, and hiding them would hide why a join failed.
		for i, word := range words {
			if i > 0 && len(word) >= 8 && !strings.EqualFold(word, cfg.Nick) && !strings.EqualFold(word, ch.Name) {
				out = append(out, word)
			}
		}
	}
	// Longest first, so a shorter secret inside a longer one does not leave part of it.
	slices.SortFunc(out, func(a, b string) int { return len(b) - len(a) })
	return out
}

// event turns an engine event into records.
func (w *ircWriter) event(ev irc.Event, stopping bool) {
	switch ev.Kind {
	case irc.EventConnected:
		w.state("connecting", "")
	case irc.EventRegistered:
		w.state("connected", "")
	case irc.EventJoined:
		w.put(ircOp{kind: 'c', channel: ev.Channel, joined: true})
	case irc.EventJoinFailed:
		w.put(ircOp{kind: 'c', channel: ev.Channel, reason: "could not join: " + w.redact(ev.Reason)})
	case irc.EventKicked:
		w.put(ircOp{kind: 'c', channel: ev.Channel, reason: "removed from the channel: " + w.redact(ev.Reason)})
	case irc.EventDisconnected:
		w.put(ircOp{kind: 'x'})
		if stopping || errors.Is(ev.Err, context.Canceled) {
			return
		}
		switch {
		case errors.Is(ev.Err, irc.ErrCertificate):
			w.state("failed", "the server's certificate could not be checked")
		case irc.RetriesSlowly(ev.Err):
			// Shown as failed, though the connection is tried again later.
			w.state("failed", w.redact(ev.Reason))
		default:
			w.state("connecting", "disconnected: "+w.redact(ev.Reason))
		}
	case irc.EventFatal:
		w.put(ircOp{kind: 'x'})
		w.state("failed", w.redact(ev.Reason))
	}
}

func (w *ircWriter) loop() {
	defer close(w.done)
	for o := range w.ops {
		func() {
			defer func() {
				if p := recover(); p != nil {
					slog.Error("irc: writing a status record crashed", "network", w.c.name)
				}
			}()
			ctx, cancel := context.WithTimeout(w.ctx, 10*time.Second)
			defer cancel()
			w.write(ctx, o)
		}()
	}
}

func (w *ircWriter) channelID(name string) (int64, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.channels == nil {
		ids, err := w.c.rt.Service.ChannelIDs(w.ctx, w.c.id)
		if err != nil {
			return 0, false
		}
		w.channels = ids
	}
	id, ok := w.channels[foldIRC(name)]
	return id, ok
}

func (w *ircWriter) write(ctx context.Context, o ircOp) {
	svc := w.c.rt.Service
	switch o.kind {
	case 'n':
		_ = svc.SetNetworkState(ctx, w.c.id, o.state, o.reason)
		w.c.rt.Registry.Set("link:irc:"+ircID(w.c.id), "irc_network", w.c.rt.networkName(w.c.id, w.c.name), linkState(o.state, o.reason), o.reason)
	case 'c':
		if id, ok := w.channelID(o.channel); ok {
			_ = svc.SetChannelState(ctx, id, o.joined, o.reason)
		}
	case 'x':
		w.mu.Lock()
		ids := make([]int64, 0, len(w.channels))
		for _, id := range w.channels {
			ids = append(ids, id)
		}
		w.mu.Unlock()
		for _, id := range ids {
			_ = svc.SetChannelState(ctx, id, false, "")
		}
	case 'r':
		w.c.rt.noteAnnounce(o.ruleID, o.reason)
	}
}

// linkState maps a stored network state to the health page's.
func linkState(state, reason string) jobs.State {
	switch state {
	case "connected":
		return jobs.Running
	case "failed":
		return jobs.Failed
	case "stopped", "idle":
		return jobs.Off
	}
	if reason != "" {
		return jobs.Retrying
	}
	return jobs.Starting
}
