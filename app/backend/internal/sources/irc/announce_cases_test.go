package irc

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"
)

type announceCase struct {
	Name     string `json:"name"`
	Rule     string `json:"rule"`
	Messages []struct {
		Channel string `json:"channel"`
		Nick    string `json:"nick"`
		Text    string `json:"text"`
		Kind    string `json:"kind"`
		AfterMS int    `json:"after_ms"`
	} `json:"messages"`
	Releases []struct {
		Title     string `json:"title"`
		URL       string `json:"url"`
		Size      int64  `json:"size"`
		SizeBad   bool   `json:"size_bad"`
		Category  string `json:"category"`
		Uploader  string `json:"uploader"`
		Freeleech bool   `json:"freeleech"`
	} `json:"releases"`
	Rejected int `json:"rejected"`
}

// The cases are made up, and each expected result follows from the user guide
// for IRC announce and the Rule format.
func TestAnnounceCases(t *testing.T) {
	data, err := os.ReadFile("testdata/announce_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Rules map[string]Rule `json:"rules"`
		Cases []announceCase  `json:"cases"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	for _, c := range file.Cases {
		t.Run(c.Name, func(t *testing.T) {
			rule, ok := file.Rules[c.Rule]
			if !ok {
				t.Fatalf("no rule %q", c.Rule)
			}
			now := time.Unix(0, 0)
			m, err := NewMatcher(rule, WithClock(func() time.Time { return now }))
			if err != nil {
				t.Fatal(err)
			}
			var got []*Release
			rejected := 0
			for _, in := range c.Messages {
				now = now.Add(time.Duration(in.AfterMS) * time.Millisecond)
				msg := Message{Channel: in.Channel, Nick: in.Nick, Text: in.Text}
				if in.Kind == "NOTICE" {
					msg.Kind = KindNotice
				}
				rel, err := m.Match(msg)
				switch {
				case errors.Is(err, ErrRejected):
					rejected++
				case err != nil:
					t.Fatal(err)
				case rel != nil:
					got = append(got, rel)
				}
			}
			if rejected != c.Rejected {
				t.Errorf("%d announces rejected, want %d", rejected, c.Rejected)
			}
			if len(got) != len(c.Releases) {
				t.Fatalf("%d releases, want %d: %+v", len(got), len(c.Releases), got)
			}
			for i, w := range c.Releases {
				g := got[i]
				if g.Title != w.Title || g.URL != w.URL || g.Size != w.Size || g.SizeBad != w.SizeBad ||
					g.Category != w.Category || g.Uploader != w.Uploader || g.Freeleech != w.Freeleech {
					t.Errorf("release %d: got %+v, want %+v", i, *g, w)
				}
			}
		})
	}
}
