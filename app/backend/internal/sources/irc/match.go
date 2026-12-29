package irc

import (
	"encoding/base32"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// ErrRejected is returned when an announce matched every line but its
// fields were not usable, for example a missing title or a bad address.
var ErrRejected = errors.New("irc: announce rejected")

// Release is what a finished announce says.
type Release struct {
	Rule      string            `json:"rule"`
	Channel   string            `json:"channel"`
	Announcer string            `json:"announcer"`
	Title     string            `json:"title"`
	Size      int64             `json:"size"`
	SizeBad   bool              `json:"size_bad,omitempty"` // a size was given but not readable
	URL       string            `json:"url"`
	Freeleech bool              `json:"freeleech"`
	Category  string            `json:"category,omitempty"`
	Indexer   string            `json:"indexer,omitempty"`
	Uploader  string            `json:"uploader,omitempty"`
	Tags      string            `json:"tags,omitempty"`
	InfoHash  string            `json:"infohash,omitempty"`
	Vars      map[string]string `json:"vars,omitempty"`
}

// MatcherOption adjusts a Matcher.
type MatcherOption func(*Matcher)

// WithClock replaces the clock used for the multi line timeout. A nil clock
// is ignored.
func WithClock(now func() time.Time) MatcherOption {
	return func(m *Matcher) {
		if now != nil {
			m.now = now
		}
	}
}

// WithCaseMapping sets how channel and nick names are compared.
func WithCaseMapping(cm CaseMapping) MatcherOption {
	return func(m *Matcher) { m.cm = cm }
}

type progress struct {
	next     int
	vars     map[string]string
	deadline time.Time
}

// Matcher applies one Rule to incoming messages. It keeps separate progress
// for each announcer and channel, and is safe for concurrent use.
//
// Trust is by nick only: any user who holds an announcer's nick while the
// real bot is away is believed. The message carries no host or account, so
// a deployment that cares must make the network enforce nick ownership, or
// check the sender before calling Match.
//
// The matcher is not tied to a Client. After the server announces its case
// mapping (EventCaseMapping, or Client.CaseMapping), call SetCaseMapping.
type Matcher struct {
	rule     Rule
	lastReap time.Time
	res      []*regexp.Regexp
	tpl      template
	timeout  time.Duration
	now      func() time.Time
	mu       sync.Mutex
	cm       CaseMapping
	channels map[string]bool
	nicks    map[string]bool
	state    map[string]*progress
}

// NewMatcher validates the rule and returns a matcher for it.
func NewMatcher(r Rule, opts ...MatcherOption) (*Matcher, error) {
	r = r.clone() // the caller may keep editing its copy
	res, tpl, err := r.compile()
	if err != nil {
		return nil, err
	}
	m := &Matcher{rule: r, res: res, tpl: tpl, now: time.Now}
	for _, o := range opts {
		o(m)
	}
	ms := r.MultilineTimeoutMS
	if ms <= 0 {
		ms = defaultMultiline
	}
	m.timeout = time.Duration(ms) * time.Millisecond
	m.rebuild()
	return m, nil
}

// SetCaseMapping changes name comparison, for example once the server has
// announced its mapping. Progress of a half read announce is dropped.
func (m *Matcher) SetCaseMapping(cm CaseMapping) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if cm == m.cm {
		return // the server repeating its mapping must not cost progress
	}
	m.cm = cm
	m.rebuild()
}

func (m *Matcher) rebuild() {
	m.channels = map[string]bool{}
	for _, c := range m.rule.Channels {
		m.channels[m.cm.Fold(c)] = true
	}
	m.nicks = map[string]bool{}
	for _, n := range m.rule.Announcers {
		m.nicks[m.cm.Fold(n)] = true
	}
	m.state = map[string]*progress{}
}

// Match feeds one message to the rule. It returns a release when the
// message completes an announce, and nil while an announce is unfinished or
// the message is not for this rule. A complete announce with unusable fields
// returns an error that wraps ErrRejected.
func (m *Matcher) Match(msg Message) (*Release, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ch, nick := m.cm.Fold(msg.Channel), m.cm.Fold(msg.Nick)
	if !m.channels[ch] || !m.nicks[nick] {
		return nil, nil
	}
	switch msg.Kind {
	case "", KindPrivmsg:
	case KindNotice:
		if !m.rule.AcceptNotice {
			return nil, nil
		}
	default:
		return nil, nil
	}
	if len(msg.Text) > maxMessageBytes {
		// A line we refuse to read breaks the sequence, so a half read
		// announce cannot continue as if it had never happened.
		delete(m.state, ch+" "+nick)
		return nil, nil
	}
	text := strings.TrimSpace(StripFormatting(msg.Text))
	key := ch + " " + nick
	now := m.now()
	m.reap(now)
	st := m.state[key]
	if st != nil && now.After(st.deadline) {
		st = nil
	}
	start := 0
	if st != nil {
		start = st.next
	}
	idx, vars := m.matchFrom(start, text)
	if idx < 0 && st != nil {
		// A line that breaks the sequence may still begin the next one.
		st = nil
		idx, vars = m.matchFrom(0, text)
	}
	if idx < 0 {
		delete(m.state, key)
		return nil, nil
	}
	if st == nil {
		st = &progress{vars: map[string]string{}}
	}
	for k, v := range vars {
		if st.vars[k] == "" {
			st.vars[k] = v
		}
	}
	st.next = idx + 1
	st.deadline = now.Add(m.timeout)
	if m.restOptional(st.next) {
		delete(m.state, key)
		return m.finish(msg, st.vars)
	}
	m.state[key] = st
	return nil, nil
}

// reap drops progress whose deadline passed, at most once per timeout, so
// state does not outlive the announces it belongs to.
func (m *Matcher) reap(now time.Time) {
	if now.Sub(m.lastReap) < m.timeout {
		return
	}
	m.lastReap = now
	for k, p := range m.state {
		if now.After(p.deadline) {
			delete(m.state, k)
		}
	}
}

// matchFrom tries the pattern at from and, while patterns are optional, the
// ones after it. It returns the index that matched and its named groups.
func (m *Matcher) matchFrom(from int, text string) (int, map[string]string) {
	for i := from; i < len(m.res); i++ {
		if sub := m.res[i].FindStringSubmatch(text); sub != nil {
			vars := map[string]string{}
			for j, n := range m.res[i].SubexpNames() {
				if n != "" && sub[j] != "" && vars[n] == "" {
					vars[n] = sub[j]
				}
			}
			return i, vars
		}
		if !m.rule.Lines[i].Optional {
			break
		}
	}
	return -1, nil
}

// restOptional says whether nothing but optional lines remain. A finished
// announce is not held back waiting for trailing optional lines, because
// there is no later event to release it.
func (m *Matcher) restOptional(from int) bool {
	for _, lp := range m.rule.Lines[from:] {
		if !lp.Optional {
			return false
		}
	}
	return true
}

func (m *Matcher) finish(msg Message, vars map[string]string) (*Release, error) {
	for k, v := range vars {
		if strings.ContainsAny(v, "\r\n\x00") {
			return nil, fmt.Errorf("%w: variable %q has a control character", ErrRejected, k)
		}
	}
	get := func(field string) string { return vars[m.rule.variable(field)] }
	title := strings.Join(strings.Fields(get("title")), " ")
	if title == "" {
		return nil, fmt.Errorf("%w: no title", ErrRejected)
	}
	rel := &Release{
		Rule: m.rule.Name, Channel: msg.Channel, Announcer: msg.Nick, Title: title,
		Category: get("category"), Indexer: get("indexer"), Uploader: get("uploader"), Tags: get("tags"),
		Freeleech: isFreeleech(get("freeleech"), get("freeleech_percent"), m.rule.FreeWords),
		InfoHash:  normalizeInfoHash(get("infohash")),
		Vars:      m.publicVars(vars),
	}
	if s := get("size"); s != "" {
		var ok bool
		if rel.Size, ok = ParseSize(s); !ok {
			rel.SizeBad = true
		}
	}
	tvars := map[string]string{}
	for _, n := range m.tpl.names() {
		tvars[n] = vars[n]
	}
	u, err := m.tpl.expand(tvars)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrRejected, err)
	}
	rel.URL = u
	return rel, nil
}

// publicVars copies the variables without the ones that may hold a
// credential, so a release can be logged or shown safely.
func (m *Matcher) publicVars(vars map[string]string) map[string]string {
	secret := map[string]bool{}
	for _, n := range m.rule.SecretFields {
		secret[n] = true
	}
	out := make(map[string]string, len(vars))
	for k, v := range vars {
		if !secret[k] && !secretName(k) {
			out[k] = v
		}
	}
	return out
}

// isFreeleech says whether an announce marked its Release free: a percentage
// of 100 is the whole size, and a flag is free when it is one of the default
// words or one the rule names. Anything else, such as a part discount, is not,
// because a wrong yes costs upload ratio.
func isFreeleech(flag, percent string, more []string) bool {
	if strings.TrimSuffix(strings.TrimSpace(percent), "%") == "100" {
		return true
	}
	flag = strings.TrimSpace(flag)
	if flag == "" {
		return false
	}
	same := func(word string) bool { return strings.EqualFold(flag, strings.TrimSpace(word)) }
	return slices.ContainsFunc(freeWords, same) || slices.ContainsFunc(more, same)
}

// freeWords are the values that say free in plain English: the two names for
// it, and the two ways of answering yes to "is it free?". A tracker's own
// words and marks vary, so a rule names those itself.
var freeWords = []string{"freeleech", "free", "yes", "true"}

// normalizeInfoHash returns the hash as 40 lower case hex digits, or ""
// when the text is neither 40 hex digits nor 32 base32 characters.
func normalizeInfoHash(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	switch len(s) {
	case 40:
		for i := 0; i < len(s); i++ {
			if !isDigit(s[i]) && (s[i] < 'a' || s[i] > 'f') {
				return ""
			}
		}
		return s
	case 32:
		raw, err := base32.StdEncoding.DecodeString(strings.ToUpper(s))
		if err != nil {
			return ""
		}
		return hex.EncodeToString(raw)
	}
	return ""
}
