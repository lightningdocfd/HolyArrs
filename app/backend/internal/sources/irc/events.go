package irc

import (
	"errors"
	"time"
)

// ErrFatal marks a stop that a reconnect cannot fix: a refused server
// password, account or nick.
var ErrFatal = errors.New("irc: fatal")

// ErrCertificate marks a connection dropped because the server's certificate
// failed its check. It is retried after the long delay.
var ErrCertificate = errors.New("irc: the server's certificate failed its check")

// IsFatal reports whether err says not to reconnect.
func IsFatal(err error) bool { return errors.Is(err, ErrFatal) }

// EventKind names a connection event.
type EventKind int

const (
	EventConnected EventKind = iota
	EventRegistered
	EventJoined
	EventJoinFailed
	EventKicked
	EventDisconnected
	EventFatal
	// EventCaseMapping reports the server's CASEMAPPING. Matcher is not tied
	// to the client, so an integrator listens for this event (or reads
	// Client.CaseMapping) and calls Matcher.SetCaseMapping, otherwise names
	// with [ ] \ ~ would compare under the wrong mapping.
	EventCaseMapping
)

func (k EventKind) String() string {
	switch k {
	case EventConnected:
		return "connected"
	case EventRegistered:
		return "registered"
	case EventJoined:
		return "joined"
	case EventJoinFailed:
		return "join_failed"
	case EventKicked:
		return "kicked"
	case EventDisconnected:
		return "disconnected"
	case EventFatal:
		return "fatal"
	case EventCaseMapping:
		return "case_mapping"
	}
	return "unknown"
}

// Event reports something that happened on the connection.
type Event struct {
	Kind    EventKind
	Channel string
	Reason  string
	Err     error
	// Code is the numeric reply behind a join failure, 0 otherwise.
	Code int
	// CaseMapping is set on EventCaseMapping.
	CaseMapping CaseMapping
}

// MessageKind says whether channel text came as PRIVMSG or NOTICE. Services
// and other bots speak in notices, so the matcher ignores them unless a
// rule asks for them.
type MessageKind string

const (
	KindPrivmsg MessageKind = "PRIVMSG"
	KindNotice  MessageKind = "NOTICE"
)

// Message is channel text from PRIVMSG or NOTICE.
type Message struct {
	Channel string
	Nick    string
	Text    string
	Time    time.Time
	Tags    map[string]string
	Kind    MessageKind
}
