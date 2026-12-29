package irc

import "strings"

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
