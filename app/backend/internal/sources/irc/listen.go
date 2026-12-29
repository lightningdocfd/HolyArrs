package irc

import (
	"slices"
	"strings"
)

// Hearing says whether a rule listens to a message, and if not why.
type Hearing int

const (
	// Heard means the rule reads the message against its line patterns.
	Heard Hearing = iota
	// OtherChannel means the rule does not read the message's channel.
	OtherChannel
	// OtherNick means the sender is not one of the rule's announcers.
	OtherNick
	// UnreadNotice means the rule does not read notices.
	UnreadNotice
)

// Hears says whether Match would read the message against the patterns.
func (m *Matcher) Hears(msg Message) Hearing {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch {
	case !m.channels[m.cm.Fold(msg.Channel)]:
		return OtherChannel
	case !m.nicks[m.cm.Fold(msg.Nick)]:
		return OtherNick
	case msg.Kind == KindNotice && !m.rule.AcceptNotice:
		return UnreadNotice
	}
	return Heard
}

// Waiting says a multi line announce from the message's sender is half read.
func (m *Matcher) Waiting(msg Message) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state[m.cm.Fold(msg.Channel)+" "+m.cm.Fold(msg.Nick)] != nil
}

// SecretValues returns what the rule's patterns capture from text under a
// name that holds a credential, so it can be hidden before the text is kept.
func (m *Matcher) SecretValues(text string) []string {
	listed := map[string]bool{}
	for _, n := range m.rule.SecretFields {
		listed[n] = true
	}
	text = strings.TrimSpace(StripFormatting(text))
	var out []string
	for _, re := range m.res {
		sub := re.FindStringSubmatch(text)
		for i, n := range re.SubexpNames() {
			if i < len(sub) && sub[i] != "" && (listed[n] || n != "" && secretName(n)) {
				out = append(out, sub[i])
			}
		}
	}
	return out
}

// Mark is a piece of a line that the rule picked out. Part is title, category,
// size, freeleech or address.
type Mark struct {
	Part  string
	Value string
}

// Marks returns what the first matching line pattern picks out of text, in the
// order it appears, so it can be shown within the line.
func (m *Matcher) Marks(text string) []Mark {
	parts := map[string]string{}
	for _, n := range m.tpl.names() {
		parts[n] = "address"
	}
	for _, f := range []string{"freeleech_percent", "freeleech", "size", "category", "title"} {
		part := f
		if f == "freeleech_percent" {
			part = "freeleech"
		}
		parts[m.rule.variable(f)] = part
	}
	text = strings.TrimSpace(StripFormatting(text))
	for _, re := range m.res {
		at := re.FindStringSubmatchIndex(text)
		if at == nil {
			continue
		}
		type found struct {
			start int
			mark  Mark
		}
		var all []found
		for i, n := range re.SubexpNames() {
			if part := parts[n]; n != "" && part != "" && at[2*i] >= 0 && at[2*i] < at[2*i+1] {
				all = append(all, found{at[2*i], Mark{part, text[at[2*i]:at[2*i+1]]}})
			}
		}
		slices.SortStableFunc(all, func(a, b found) int { return a.start - b.start })
		out := make([]Mark, len(all))
		for i, f := range all {
			out[i] = f.mark
		}
		return out
	}
	return nil
}
