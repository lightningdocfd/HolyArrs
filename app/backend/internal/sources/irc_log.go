package sources

import (
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/irc"
)

// The announce log shows a person which lines their rules read. It is kept in
// memory only, so a restart of the app clears it.
const (
	ircLogLines = 200
	ircLogRunes = 400
)

// What happened to a logged line.
const (
	ircLogRead      = "read"
	ircLogWaiting   = "waiting"    // part of a several line announce
	ircLogNoRule    = "no_rule"    // no rule reads the channel
	ircLogNick      = "nick"       // the sender is not an announcer
	ircLogNotice    = "notice"     // a notice, which the rule does not read
	ircLogNoMatch   = "no_match"   // no line pattern matched
	ircLogFiltered  = "filtered"   // left out by the rule's filters
	ircLogDropped   = "dropped"    // the queue was full
	ircLogBad       = "unreadable" // matched, but the Release could not be built
	ircResultChosen = "chosen"
	ircResultHeld   = "held"
	ircResultPassed = "not_picked"
	ircResultFailed = "failed"
)

// IRCLogEntry is one channel line and what one rule made of it. Every text is
// redacted before it is stored.
type IRCLogEntry struct {
	At      time.Time `json:"at"`
	Channel string    `json:"channel"`
	Nick    string    `json:"nick"`
	Text    string    `json:"text"`
	Outcome string    `json:"outcome"`
	Rule    string    `json:"rule,omitempty"`
	// Filter is which setting left the line out: freeleech or category.
	Filter    string `json:"filter,omitempty"`
	Title     string `json:"title,omitempty"`
	Category  string `json:"category,omitempty"`
	Size      int64  `json:"size,omitempty"`
	Freeleech bool   `json:"freeleech,omitempty"`
	// Result is what became of a read announce, once it has been judged.
	Result string `json:"result,omitempty"`

	seq uint64
}

// addLog keeps an entry for a network and returns the number to find it by.
func (r *IRCRuntime) addLog(network int64, e IRCLogEntry) uint64 {
	r.logMu.Lock()
	defer r.logMu.Unlock()
	if r.logs == nil {
		r.logs = map[int64][]IRCLogEntry{}
	}
	r.logSeq++
	e.seq = r.logSeq
	l := append(r.logs[network], e)
	if len(l) > ircLogLines {
		l = slices.Delete(l, 0, len(l)-ircLogLines)
	}
	r.logs[network] = l
	return e.seq
}

// setLog changes a kept entry; one already pushed out is let go.
func (r *IRCRuntime) setLog(network int64, seq uint64, change func(*IRCLogEntry)) {
	r.logMu.Lock()
	defer r.logMu.Unlock()
	l := r.logs[network]
	for i := len(l) - 1; i >= 0; i-- {
		if l[i].seq == seq {
			change(&l[i])
			return
		}
	}
}

// Log is a network's kept lines, newest first.
func (r *IRCRuntime) Log(network int64) []IRCLogEntry {
	r.logMu.Lock()
	defer r.logMu.Unlock()
	out := slices.Clone(r.logs[network])
	slices.Reverse(out)
	if out == nil {
		out = []IRCLogEntry{}
	}
	return out
}

// ForgetLog drops the lines of a removed network.
func (r *IRCRuntime) ForgetLog(network int64) {
	r.logMu.Lock()
	defer r.logMu.Unlock()
	delete(r.logs, network)
}

// keepLogs drops the lines of networks that are no longer stored.
func (r *IRCRuntime) keepLogs(stored map[int64]string) {
	r.logMu.Lock()
	defer r.logMu.Unlock()
	for id := range r.logs {
		if _, ok := stored[id]; !ok {
			delete(r.logs, id)
		}
	}
}

var (
	// A value given to a parameter or path part that trackers use for a key.
	reIRCKeyParam = regexp.MustCompile(`(?i)\b((?:passkey|authkey|torrent_pass|torrentpass|pass|key|apikey|api_key|rss_key|rsskey|token|secret|pk|auth|sid)=)[^&;#\s"'<>]+`)
	reIRCKeyPath  = regexp.MustCompile(`(?i)(/(?:passkey|authkey|torrent_pass|torrentpass|rsskey|apikey|token)/)[^/?#\s"'<>]+`)
	// A word that is, or is part of, an address.
	reIRCAddress = regexp.MustCompile(`[^\s|]*[/?=][^\s|]*`)
)

const ircHidden = "***"

// ircRedact makes channel text safe to keep and show: control and style codes
// go, then every known secret and any part of an address that reads like a
// key, and only then is it cut, so a cut cannot leave part of a secret behind.
func ircRedact(text string, secrets []string) string {
	text = strings.Map(func(c rune) rune {
		if unicode.IsControl(c) || unicode.Is(unicode.Cf, c) {
			return ' '
		}
		return c
	}, irc.StripFormatting(text))
	all := make([]string, 0, 2*len(secrets))
	for _, s := range secrets {
		if len(s) >= 3 {
			all = append(all, s, url.QueryEscape(s))
		}
	}
	// Longest first, so a shorter secret inside a longer one leaves none of it.
	slices.SortFunc(all, func(a, b string) int { return len(b) - len(a) })
	for _, s := range all {
		text = strings.ReplaceAll(text, s, ircHidden)
	}
	text = reIRCKeyParam.ReplaceAllString(text, "${1}"+ircHidden)
	text = reIRCKeyPath.ReplaceAllString(text, "${1}"+ircHidden)
	// Outside an address a long run is left alone: it is often an info hash,
	// which is public.
	text = reIRCAddress.ReplaceAllStringFunc(text, func(address string) string {
		return reIRCWords.ReplaceAllStringFunc(address, func(w string) string {
			if ircKeyWord(w) {
				return ircHidden
			}
			return w
		})
	})
	if runes := []rune(text); len(runes) > ircLogRunes {
		text = string(runes[:ircLogRunes]) + "…"
	}
	return text
}
