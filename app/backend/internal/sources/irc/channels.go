package irc

import (
	"fmt"
	"strings"
	"time"
)

// inviteCmd is a parsed InviteCommand: a PRIVMSG target and a text template.
type inviteCmd struct {
	target string
	text   string
}

// maxInviteCommand keeps the whole command, bot name included, within the
// 512 byte line limit once "PRIVMSG", the separators and the line ending
// are added.
const maxInviteCommand = 501

func parseInvite(s string) (inviteCmd, error) {
	rest := strings.TrimSpace(s)
	first, after, _ := strings.Cut(rest, " ")
	if strings.EqualFold(first, "msg") || strings.EqualFold(first, "/msg") {
		rest = strings.TrimSpace(after)
	}
	target, text, _ := strings.Cut(rest, " ")
	text = strings.TrimSpace(text)
	if target == "" || text == "" {
		return inviteCmd{}, fmt.Errorf("invite command needs a target and text")
	}
	if n := len(target) + 1 + len(text); n > maxInviteCommand {
		return inviteCmd{}, fmt.Errorf("invite command is %d characters, the limit is %d", n, maxInviteCommand)
	}
	if _, err := buildLine("PRIVMSG", target, text); err != nil {
		return inviteCmd{}, err
	}
	return inviteCmd{target: target, text: text}, nil
}

func (ic inviteCmd) expand(nick, channel string) string {
	return strings.NewReplacer("{nick}", nick, "{channel}", channel).Replace(ic.text)
}

type chanState struct {
	cfg      Channel
	joined   bool
	pending  bool // a delayed join is scheduled
	retrySeq int  // numbers retry timers so a stale one does nothing
	attempts int
	joinedAt time.Time // when the current join succeeded, zero if not joined
	blocked  bool      // refused for good, such as a bad channel mask
	// inviteWait is set between sending the invite request and the INVITE
	// (or the wait running out), so only one JOIN follows.
	inviteWait bool
	joinSeq    int // counts JOIN lines so a stale confirm timer can tell
	// joinOutstanding is set from sending JOIN until it is echoed, refused
	// or given up on, so a flood of INVITEs cannot queue a JOIN each.
	joinOutstanding bool
}

// refoldChannels re-keys the channels after the mapping changed. The config
// check uses the coarsest mapping, so two names cannot fold together under a
// finer one; should it happen anyway the first in config order is kept and
// the other is reported instead of silently dropped.
func (s *session) refoldChannels() {
	byName := map[string]*chanState{}
	for _, cs := range s.chans {
		byName[cs.cfg.Name] = cs
	}
	m := map[string]*chanState{}
	for _, ch := range s.c.cfg.Channels {
		cs := byName[ch.Name]
		if cs == nil {
			continue
		}
		k := s.cm.Fold(ch.Name)
		if _, dup := m[k]; dup {
			s.c.emit(Event{Kind: EventJoinFailed, Channel: ch.Name, Reason: "same channel as an earlier one under the server's case mapping"})
			continue
		}
		m[k] = cs
	}
	s.chans = m
}

// startJoins joins every configured channel once registration is done.
func (s *session) startJoins() error {
	if s.joining {
		return nil
	}
	s.joining = true
	for _, ch := range s.c.cfg.Channels {
		if err := s.join(s.chans[s.cm.Fold(ch.Name)]); err != nil {
			return err
		}
	}
	return nil
}

// join starts one attempt. With an invite command it sends the request and
// then waits for the INVITE, joining anyway when the wait runs out; without
// one it just joins. A bad template result is reported for that channel and
// does not stop the others.
func (s *session) join(cs *chanState) error {
	if cs == nil || cs.joined || cs.blocked || cs.inviteWait || cs.joinOutstanding {
		return nil
	}
	ic, ok := s.c.invites[cs.cfg.Name]
	if !ok {
		return s.sendJoin(cs)
	}
	if err := s.w.sendTrailing("PRIVMSG", ic.target, ic.expand(s.nick, cs.cfg.Name)); err != nil {
		s.c.emit(Event{Kind: EventJoinFailed, Channel: cs.cfg.Name, Reason: err.Error()})
		s.retryLater(cs)
		return nil
	}
	cs.inviteWait = true
	s.after(s.c.tim.InviteWait, func() error {
		if !cs.inviteWait {
			return nil
		}
		cs.inviteWait = false
		return s.sendJoin(cs)
	})
	return nil
}

// sendJoin writes JOIN. A server may drop or hold it without any numeric to
// react to, so if our own JOIN has not come back within a minute the channel
// is reported as unanswered and tried again later.
func (s *session) sendJoin(cs *chanState) error {
	if cs.joined {
		return nil
	}
	var err error
	if cs.cfg.Key != "" {
		err = s.w.send("JOIN", cs.cfg.Name, cs.cfg.Key)
	} else {
		err = s.w.send("JOIN", cs.cfg.Name)
	}
	if err != nil {
		return err
	}
	cs.joinSeq++
	cs.joinOutstanding = true
	seq := cs.joinSeq
	s.after(s.c.tim.JoinConfirm, func() error {
		if cs.joinSeq != seq {
			return nil
		}
		cs.joinOutstanding = false
		if cs.joined || cs.pending || cs.blocked || cs.inviteWait {
			return nil
		}
		s.c.emit(Event{Kind: EventJoinFailed, Channel: cs.cfg.Name, Reason: "the server did not answer the join request"})
		s.slowRetry(cs)
		return nil
	})
	return nil
}

// slowRetry tries again after a long delay, for refusals that only clear
// when a person acts, such as a ban that expires or a nick that must be
// registered.
func (s *session) slowRetry(cs *chanState) {
	if cs.pending || cs.blocked {
		return
	}
	s.scheduleRetry(cs, s.c.tim.SlowRetry)
}

// scheduleRetry arms one join attempt. A later JOIN echo, or a newer retry,
// makes the timer do nothing, so a stale flag never blocks the next one.
func (s *session) scheduleRetry(cs *chanState, d time.Duration) {
	cs.pending = true
	cs.retrySeq++
	seq := cs.retrySeq
	s.after(d, func() error {
		if !cs.pending || cs.retrySeq != seq {
			return nil
		}
		cs.pending = false
		return s.join(cs)
	})
}

// retryLater schedules another join with exponential delay. The count
// starts over only when the channel had stayed joined for the stable
// period; a channel that keeps failing or keeps kicking us moves on to the
// cap and stays there.
func (s *session) retryLater(cs *chanState) {
	if cs.pending || cs.blocked {
		return
	}
	if !cs.joinedAt.IsZero() && s.c.cfg.Now().Sub(cs.joinedAt) >= s.c.tim.StableAfter {
		cs.attempts = 0
	}
	cs.joinedAt = time.Time{}
	d := s.c.tim.RejoinMin
	for i := 0; i < cs.attempts && d < s.c.tim.RejoinMax; i++ {
		d *= 2
	}
	d = min(d, s.c.tim.RejoinMax)
	cs.attempts++
	s.scheduleRetry(cs, d)
}

func (s *session) handleChannelEvent(l Line) error {
	switch l.Command {
	case "JOIN":
		if len(l.Params) > 0 && s.cm.Equal(l.Nick, s.nick) {
			if cs := s.chans[s.cm.Fold(l.Params[0])]; cs != nil {
				cs.joined = true
				cs.joinOutstanding = false
				cs.pending = false
				cs.retrySeq++
				cs.joinedAt = s.c.cfg.Now()
			}
			s.c.emit(Event{Kind: EventJoined, Channel: l.Params[0]})
		}
	case "PART":
		if len(l.Params) > 0 && s.cm.Equal(l.Nick, s.nick) {
			if cs := s.chans[s.cm.Fold(l.Params[0])]; cs != nil {
				cs.joined = false
				cs.joinOutstanding = false
				// Nothing of ours parts the channel, so someone made us
				// leave; come back the way a kick is handled.
				if s.joining {
					s.retryLater(cs)
				}
			}
		}
	case "NICK":
		if len(l.Params) > 0 && s.cm.Equal(l.Nick, s.nick) {
			s.nick = l.Params[0]
		}
	case "KICK":
		if len(l.Params) >= 2 && s.cm.Equal(l.Params[1], s.nick) {
			reason := ""
			if len(l.Params) > 2 {
				reason = l.Params[2]
			}
			s.c.emit(Event{Kind: EventKicked, Channel: l.Params[0], Reason: reason})
			if cs := s.chans[s.cm.Fold(l.Params[0])]; cs != nil {
				cs.joined = false
				cs.joinOutstanding = false
				s.retryLater(cs)
			}
		}
	case "INVITE":
		// Only channels we were configured for are joined, whoever asks.
		if s.reg.registered && len(l.Params) >= 2 && s.cm.Equal(l.Params[0], s.nick) {
			return s.onInvite(s.chans[s.cm.Fold(l.Params[1])])
		}
	default:
		s.joinFailure(l)
	}
	return nil
}

// onInvite joins at once. The invite request is not sent again, since this
// is the answer to it.
func (s *session) onInvite(cs *chanState) error {
	// Before joins start (the identify wait) the invite is ignored, since
	// startJoins sends the request and JOIN itself; while a JOIN is out a
	// repeated INVITE adds nothing.
	if !s.joining || cs == nil || cs.joined || cs.blocked || cs.joinOutstanding {
		return nil
	}
	cs.inviteWait = false
	return s.sendJoin(cs)
}

// joinFailure reports a refused JOIN. A full channel, an invite only
// channel or a wrong key may clear up soon, so they are retried with a
// growing delay. A ban, a nick that must be registered and similar refusals
// are retried slowly. A bad channel mask never clears.
func (s *session) joinFailure(l Line) {
	if len(l.Params) < 2 {
		return
	}
	code := codeOf(l.Command)
	name := l.Params[1]
	s.c.emit(Event{Kind: EventJoinFailed, Channel: name, Reason: lastParam(l), Code: code})
	cs := s.chans[s.cm.Fold(name)]
	if cs == nil {
		return
	}
	cs.joinOutstanding = false
	if cs.joined {
		// A stray refusal for a channel we are in changes nothing and must
		// not arm a slow retry that would hold back a later kick rejoin.
		return
	}
	switch code {
	case 471, 473, 475:
		s.retryLater(cs)
	case 474, 477, 405, 403, 437, 520:
		s.slowRetry(cs)
	case 476:
		cs.blocked = true
	}
}
