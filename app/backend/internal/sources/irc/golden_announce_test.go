package irc

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// wantGoldenDeviations is the number of fixtures whose expected result
// differs, on purpose, from what another announce program was recorded to
// do. A new deviation, or one that goes away, must change this number and
// the fixture file together, so behaviour cannot drift unnoticed.
const wantGoldenDeviations = 41

type goldenFile struct {
	Rules []struct {
		Rule
		URLTemplate string `json:"url"`
	} `json:"rules"`
	Cases []goldenCase `json:"cases"`
}

type goldenCase struct {
	ID       string          `json:"id"`
	Group    string          `json:"group"`
	Name     string          `json:"name"`
	Messages []goldenMessage `json:"messages"`
	Expect   goldenExpect    `json:"expect"`
	// Deviation says why our result differs from the recorded one; empty
	// when they agree.
	Deviation string `json:"deviation"`
}

type goldenMessage struct {
	Channel string `json:"channel"`
	Nick    string `json:"nick"`
	Kind    string `json:"kind"`
	DelayMS int    `json:"delay_ms"`
	Line    string `json:"line"`
	LineB64 string `json:"text_b64"`
	RawB64  string `json:"raw_b64"`
}

type goldenExpect struct {
	Matched   bool   `json:"matched"`
	Count     int    `json:"count"`
	Title     string `json:"title"`
	Size      int64  `json:"size"`
	Freeleech bool   `json:"freeleech"`
	URLPath   string `json:"url_path"`
}

func (m goldenMessage) rawLine(t *testing.T) []byte {
	t.Helper()
	dec := func(s string) []byte {
		b, err := base64.StdEncoding.DecodeString(s)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	if m.RawB64 != "" {
		return dec(m.RawB64)
	}
	text := []byte(m.Line)
	if m.LineB64 != "" {
		text = dec(m.LineB64)
	}
	return append([]byte(":"+m.Nick+"!bot@host.example "+m.Kind+" "+m.Channel+" :"), text...)
}

func TestGoldenAnnounce(t *testing.T) {
	data, err := os.ReadFile("testdata/announce_golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var g goldenFile
	if err := json.Unmarshal(data, &g); err != nil {
		t.Fatal(err)
	}
	var clock time.Time
	now := func() time.Time { return clock }
	rules := map[string]Rule{}
	for _, r := range g.Rules {
		rule := r.Rule
		rule.URL = r.URLTemplate
		for _, c := range rule.Channels {
			rules[strings.ToLower(c)] = rule
		}
	}
	deviations := 0
	var withDeviation []string
	for _, c := range g.Cases {
		if c.Deviation != "" {
			deviations++
			withDeviation = append(withDeviation, c.ID)
		}
		t.Run(c.ID+" "+c.Name, func(t *testing.T) {
			clock = time.Unix(1700000000, 0)
			// One matcher per rule, each message going to the rule that
			// owns its channel, under the mapping a live client starts with.
			matchers := map[string]*Matcher{}
			for ch, rule := range rules {
				m, err := NewMatcher(rule, WithClock(now), WithCaseMapping(CaseRFC1459))
				if err != nil {
					t.Fatal(err)
				}
				matchers[ch] = m
			}
			var got []*Release
			for _, msg := range c.Messages {
				clock = clock.Add(time.Duration(msg.DelayMS) * time.Millisecond)
				raw := append(msg.rawLine(t), '\r', '\n')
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
					if err != nil && !errors.Is(err, ErrRejected) {
						t.Fatal(err)
					}
					if rel != nil {
						got = append(got, rel)
					}
				}
			}
			want := c.Expect
			if len(got) != want.Count || (len(got) > 0) != want.Matched {
				t.Fatalf("got %d releases, want %d", len(got), want.Count)
			}
			if len(got) == 0 {
				return
			}
			rel := got[0]
			u, err := url.Parse(rel.URL)
			if err != nil {
				t.Fatal(err)
			}
			if rel.Title != want.Title || rel.Size != want.Size || rel.Freeleech != want.Freeleech || u.RequestURI() != want.URLPath {
				t.Fatalf("got title=%q size=%d freeleech=%v url=%q\nwant %+v", rel.Title, rel.Size, rel.Freeleech, u.RequestURI(), want)
			}
		})
	}
	sort.Strings(withDeviation)
	if deviations != wantGoldenDeviations {
		t.Errorf("%d fixtures carry a deviation, want %d: %v", deviations, wantGoldenDeviations, withDeviation)
	}
}
