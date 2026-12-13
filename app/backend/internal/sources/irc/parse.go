package irc

import (
	"errors"
	"strings"
	"time"
)

// ErrBadLine is returned for a line that is not a well formed IRC message.
var ErrBadLine = errors.New("irc: malformed line")

// Line is one parsed protocol line.
type Line struct {
	Tags    map[string]string
	Prefix  string
	Nick    string // the part of Prefix before '!' or '@'
	Command string // upper case word or three digit numeric
	Params  []string
}

const maxParams = 15

// ParseLine parses one line as sent by a server, with or without its line
// ending. Invalid UTF-8 is replaced rather than rejected so a server with a
// legacy encoding still gets its text through.
func ParseLine(raw string) (Line, error) {
	s := strings.TrimRight(raw, "\r\n")
	s = strings.ToValidUTF8(s, "�")
	if strings.IndexByte(s, 0) >= 0 {
		return Line{}, ErrBadLine
	}
	var l Line
	if strings.HasPrefix(s, "@") {
		end := strings.IndexByte(s, ' ')
		if end < 0 {
			return Line{}, ErrBadLine
		}
		l.Tags = parseTags(s[1:end])
		s = strings.TrimLeft(s[end:], " ")
	}
	if strings.HasPrefix(s, ":") {
		end := strings.IndexByte(s, ' ')
		if end < 2 {
			return Line{}, ErrBadLine
		}
		l.Prefix = s[1:end]
		l.Nick = l.Prefix
		if i := strings.IndexAny(l.Prefix, "!@"); i >= 0 {
			l.Nick = l.Prefix[:i]
		}
		s = strings.TrimLeft(s[end:], " ")
	}
	cmd, rest, _ := strings.Cut(s, " ")
	if !validCommand(cmd) {
		return Line{}, ErrBadLine
	}
	l.Command = strings.ToUpper(cmd)
	for {
		rest = strings.TrimLeft(rest, " ")
		if rest == "" {
			break
		}
		// The fifteenth parameter takes the remainder, colon or not.
		if rest[0] == ':' || len(l.Params) == maxParams-1 {
			l.Params = append(l.Params, strings.TrimPrefix(rest, ":"))
			break
		}
		var p string
		p, rest, _ = strings.Cut(rest, " ")
		l.Params = append(l.Params, p)
	}
	return l, nil
}

func validCommand(c string) bool {
	if c == "" {
		return false
	}
	digits := 0
	for i := 0; i < len(c); i++ {
		ch := c[i]
		switch {
		case ch >= '0' && ch <= '9':
			digits++
		case (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z'):
		default:
			return false
		}
	}
	if digits == 0 {
		return true
	}
	return digits == 3 && len(c) == 3
}

func parseTags(s string) map[string]string {
	tags := map[string]string{}
	for _, part := range strings.Split(s, ";") {
		k, v, _ := strings.Cut(part, "=")
		if k == "" {
			continue
		}
		tags[k] = unescapeTag(v)
	}
	return tags
}

// unescapeTag undoes the IRCv3 tag value escapes. An unknown escape keeps
// the escaped character and a trailing lone backslash is dropped, as the
// specification asks.
func unescapeTag(v string) string {
	if !strings.Contains(v, `\`) {
		return v
	}
	var b strings.Builder
	for i := 0; i < len(v); i++ {
		c := v[i]
		if c != '\\' {
			b.WriteByte(c)
			continue
		}
		i++
		if i >= len(v) {
			break
		}
		switch v[i] {
		case ':':
			b.WriteByte(';')
		case 's':
			b.WriteByte(' ')
		case 'r':
			b.WriteByte('\r')
		case 'n':
			b.WriteByte('\n')
		default:
			b.WriteByte(v[i])
		}
	}
	return b.String()
}

// messageFromLine turns a PRIVMSG or NOTICE into a channel Message. It
// reports false for anything that is not channel text.
func messageFromLine(l Line, now time.Time, chantypes string) (Message, bool) {
	if (l.Command != "PRIVMSG" && l.Command != "NOTICE") || len(l.Params) < 2 {
		return Message{}, false
	}
	target := l.Params[0]
	if target == "" || !strings.ContainsRune(chantypes, rune(target[0])) {
		return Message{}, false
	}
	text := l.Params[1]
	if strings.HasPrefix(text, "\x01") {
		// CTCP requests are not announcements; an action is plain text.
		inner, ok := strings.CutPrefix(strings.TrimSuffix(text, "\x01"), "\x01ACTION ")
		if !ok {
			return Message{}, false
		}
		text = inner
	}
	m := Message{Channel: target, Nick: l.Nick, Text: text, Time: now, Tags: l.Tags, Notice: l.Command == "NOTICE"}
	if ts, ok := l.Tags["time"]; ok {
		if t, err := time.Parse(time.RFC3339Nano, ts); err == nil {
			m.Time = t
		}
	}
	return m, true
}
