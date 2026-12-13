package irc

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// This test compares the matcher with recorded results of another announce
// program. It only runs when ORACLE_DIR points at the recordings, and writes
// a JSON report to ORACLE_OUT. It asserts nothing: the report is read by a
// person.

type oracleMsg struct {
	Text    string `json:"text"`
	TextB64 string `json:"text_b64"`
	RawB64  string `json:"raw_line_b64"`
	Nick    string `json:"nick"`
	Channel string `json:"channel"`
	Kind    string `json:"kind"`
	DelayMS int    `json:"delay_ms"`
}

type oracleCase struct {
	ID       string      `json:"id"`
	Group    string      `json:"group"`
	Name     string      `json:"name"`
	Channel  string      `json:"channel"`
	Nick     string      `json:"nick"`
	Messages []oracleMsg `json:"messages"`
}

type oracleCapture struct {
	Title     string `json:"title"`
	Size      int64  `json:"size"`
	Freeleech bool   `json:"freeleech"`
	URL       string `json:"url"`
	Category  string `json:"category"`
}

type oracleResult struct {
	ID       string          `json:"id"`
	Matched  bool            `json:"matched"`
	Captures []oracleCapture `json:"captures"`
}

type oracleRuleFile struct {
	Rules []struct {
		Name               string        `json:"name"`
		Channels           []string      `json:"channels"`
		Announcers         []string      `json:"announcers"`
		Lines              []LinePattern `json:"lines"`
		MultilineTimeoutMS int           `json:"multiline_timeout_ms"`
		URLTemplate        string        `json:"url_template"`
		Fields             map[string]string
	} `json:"rules"`
}

type diffSide struct {
	Matched  bool          `json:"matched"`
	Count    int           `json:"count"`
	Releases []diffRelease `json:"releases,omitempty"`
	Rejected []string      `json:"rejected,omitempty"`
}

type diffRelease struct {
	Origin    string `json:"origin"`
	Title     string `json:"title"`
	Size      int64  `json:"size"`
	Freeleech bool   `json:"freeleech"`
	URL       string `json:"url"`
	Category  string `json:"category"`
}

type diffEntry struct {
	ID     string   `json:"id"`
	Group  string   `json:"group"`
	Name   string   `json:"name"`
	Same   bool     `json:"same"`
	Fields []string `json:"differing_fields,omitempty"`
	// Origin lists scheme and host differences. The recorded program swaps
	// them for a base address, so they do not count against Same.
	Origin []string `json:"origin_differs,omitempty"`
	Ours   diffSide `json:"ours"`
	Oracle diffSide `json:"oracle"`
}

func pathQuery(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "unparseable:" + raw
	}
	return u.RequestURI()
}

func originOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

func oracleBytes(m oracleMsg) []byte {
	if m.TextB64 != "" {
		b, _ := base64.StdEncoding.DecodeString(m.TextB64)
		return b
	}
	return []byte(m.Text)
}

func TestOracleCompare(t *testing.T) {
	dir := os.Getenv("ORACLE_DIR")
	if dir == "" {
		t.Skip("ORACLE_DIR not set")
	}
	read := func(name string, v any) {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, v); err != nil {
			t.Fatal(err)
		}
	}
	var corpus struct {
		Cases []oracleCase `json:"cases"`
	}
	var obs struct {
		Results []oracleResult `json:"results"`
	}
	var rf oracleRuleFile
	read("corpus.json", &corpus)
	read("oracle-observations.json", &obs)
	read("rule.json", &rf)
	byID := map[string]oracleResult{}
	for _, r := range obs.Results {
		byID[r.ID] = r
	}

	var clock time.Time
	now := func() time.Time { return clock }
	// The recorded rules write the whole address as {url}. Here a variable
	// is escaped unless it is marked raw, so the hole is marked raw to let
	// the announced address through as written.
	rules := map[string]Rule{}
	for _, r := range rf.Rules {
		rule := Rule{Name: r.Name, Channels: r.Channels, Announcers: r.Announcers, Lines: r.Lines,
			MultilineTimeoutMS: r.MultilineTimeoutMS, URL: strings.ReplaceAll(r.URLTemplate, "{url}", "{url|raw}"), Fields: r.Fields}
		for _, c := range r.Channels {
			rules[strings.ToLower(c)] = rule
		}
	}

	var out []diffEntry
	for _, c := range corpus.Cases {
		clock = time.Unix(1700000000, 0)
		// One matcher per rule, as an integrator would run them, and each
		// message goes to the rule that owns its channel. A live client
		// starts with the rfc1459 mapping until ISUPPORT says otherwise,
		// which is what the matcher defaults to as well.
		matchers := map[string]*Matcher{}
		for ch, rule := range rules {
			m, err := NewMatcher(rule, WithClock(now), WithCaseMapping(CaseRFC1459))
			if err != nil {
				t.Fatalf("%s: %v", c.ID, err)
			}
			matchers[ch] = m
		}
		var ours diffSide
		for _, msg := range c.Messages {
			clock = clock.Add(time.Duration(msg.DelayMS) * time.Millisecond)
			var raw []byte
			if msg.RawB64 != "" {
				raw, _ = base64.StdEncoding.DecodeString(msg.RawB64)
			} else {
				nick, ch, kind := msg.Nick, msg.Channel, msg.Kind
				if nick == "" {
					nick = c.Nick
				}
				if ch == "" {
					ch = c.Channel
				}
				if kind == "" {
					kind = "PRIVMSG"
				}
				raw = append([]byte(":"+nick+"!bot@host.example "+kind+" "+ch+" :"), oracleBytes(msg)...)
			}
			raw = append(raw, '\r', '\n')
			var dropped atomic.Uint64
			lr := newLineReader(strings.NewReader(string(raw)), &dropped)
			for {
				line, err := lr.next()
				if err != nil {
					break
				}
				l, err := ParseLine(line)
				if err != nil {
					continue
				}
				cm, ok := messageFromLine(l, clock, defaultChanTypes)
				if !ok {
					continue
				}
				m := matchers[strings.ToLower(cm.Channel)]
				if m == nil {
					continue
				}
				rel, err := m.Match(cm)
				if err != nil {
					if errors.Is(err, ErrRejected) {
						ours.Rejected = append(ours.Rejected, err.Error())
					} else {
						t.Fatalf("%s: %v", c.ID, err)
					}
				}
				if rel != nil {
					ours.Releases = append(ours.Releases, diffRelease{originOf(rel.URL), rel.Title, rel.Size, rel.Freeleech, pathQuery(rel.URL), rel.Category})
				}
			}
		}
		ours.Count = len(ours.Releases)
		ours.Matched = ours.Count > 0
		o := byID[c.ID]
		var theirs diffSide
		theirs.Matched, theirs.Count = o.Matched, len(o.Captures)
		for _, cp := range o.Captures {
			theirs.Releases = append(theirs.Releases, diffRelease{originOf(cp.URL), cp.Title, cp.Size, cp.Freeleech, pathQuery(cp.URL), cp.Category})
		}
		e := diffEntry{ID: c.ID, Group: c.Group, Name: c.Name, Ours: ours, Oracle: theirs}
		if ours.Matched != theirs.Matched {
			e.Fields = append(e.Fields, "matched")
		}
		if ours.Count != theirs.Count {
			e.Fields = append(e.Fields, "count")
		}
		for i := 0; i < ours.Count && i < theirs.Count; i++ {
			a, b := ours.Releases[i], theirs.Releases[i]
			add := func(n string, ne bool) {
				if ne {
					e.Fields = append(e.Fields, n)
				}
			}
			add("title", a.Title != b.Title)
			add("size", a.Size != b.Size)
			add("freeleech", a.Freeleech != b.Freeleech)
			add("url", a.URL != b.URL)
			add("category", a.Category != b.Category)
			if a.Origin != b.Origin {
				e.Origin = append(e.Origin, a.Origin+" vs "+b.Origin)
			}
		}
		e.Same = len(e.Fields) == 0
		out = append(out, e)
	}
	if p := os.Getenv("ORACLE_OUT"); p != "" {
		b, err := json.MarshalIndent(out, "", " ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	same := 0
	for _, e := range out {
		if e.Same {
			same++
		}
	}
	t.Logf("%d of %d cases agree", same, len(out))
}
