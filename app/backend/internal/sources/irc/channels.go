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
	attempts int
	joinedAt time.Time // when the current join succeeded, zero if not joined
	blocked  bool      // banned: not retried
}

func (s *session) refoldChannels() {
	m := map[string]*chanState{}
	for _, cs := range s.chans {
		m[s.cm.Fold(cs.cfg.Name)] = cs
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

// join sends the invite request, if any, and then JOIN. A bad template
// result is reported for that channel and does not stop the others.
func (s *session) join(cs *chanState) error {
	if cs == nil || cs.joined || cs.blocked {
		return nil
	}
	if ic, ok := s.c.invites[cs.cfg.Name]; ok {
		if err := s.w.sendTrailing("PRIVMSG", ic.target, ic.expand(s.nick, cs.cfg.Name)); err != nil {
			s.c.emit(Event{Kind: EventJoinFailed, Channel: cs.cfg.Name, Reason: err.Error()})
			return nil
		}
	}
	if cs.cfg.Key != "" {
		return s.w.send("JOIN", cs.cfg.Name, cs.cfg.Key)
	}
	return s.w.send("JOIN", cs.cfg.Name)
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
	cs.pending = true
	s.after(d, func() error {
		cs.pending = false
		return s.join(cs)
	})
}

func (s *session) handleChannelEvent(l Line) error {
	switch l.Command {
	case "JOIN":
		if len(l.Params) > 0 && s.cm.Equal(l.Nick, s.nick) {
			if cs := s.chans[s.cm.Fold(l.Params[0])]; cs != nil {
				cs.joined = true
				cs.joinedAt = s.c.cfg.Now()
			}
			s.c.emit(Event{Kind: EventJoined, Channel: l.Params[0]})
		}
	case "PART":
		if len(l.Params) > 0 && s.cm.Equal(l.Nick, s.nick) {
			if cs := s.chans[s.cm.Fold(l.Params[0])]; cs != nil {
				cs.joined = false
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
				s.retryLater(cs)
			}
		}
	case "INVITE":
		// Only channels we were configured for are joined, whoever asks.
		if s.reg.registered && len(l.Params) >= 2 && s.cm.Equal(l.Params[0], s.nick) {
			return s.join(s.chans[s.cm.Fold(l.Params[1])])
		}
	default:
		s.joinFailure(l)
	}
	return nil
}

// joinFailure reports a refused JOIN. A ban is final; a full channel, an
// invite only channel or a wrong key may clear up, so they are retried. A
// bad channel mask never can.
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
	switch code {
	case 471, 473, 475:
		s.retryLater(cs)
	case 474, 476:
		cs.blocked = true
	}
}
