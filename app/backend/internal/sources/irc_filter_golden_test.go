package sources

import (
	"encoding/json"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/irc"
)

// wantFilterDeviations is the number of recorded announces where our freeleech
// and category filters differ, on purpose, from what another announce program
// was recorded to do. A new difference, or one that goes away, must change this
// number and the fixture together.
const wantFilterDeviations = 36

type filterGolden struct {
	Filters map[string]struct {
		Freeleech  bool     `json:"freeleech"`
		Categories []string `json:"categories"`
		Exclude    []string `json:"exclude_categories"`
	} `json:"filters"`
	Cases []struct {
		ID        string   `json:"id"`
		Channel   string   `json:"channel"`
		Line      string   `json:"line"`
		Oracle    []string `json:"oracle"`
		Ours      []string `json:"ours"`
		Deviation string   `json:"deviation"`
	} `json:"cases"`
}

// goldenFilterRule reads one announce line shape per channel; the fields are
// the ones a rule maps for the filters to see.
func goldenFilterRule(channel string) irc.Rule {
	r := irc.Rule{Name: channel, Channels: []string{channel}, Announcers: []string{"AnnounceBot"}, URL: "{u|raw}"}
	switch channel {
	case "#announce":
		r.Lines = []irc.LinePattern{{Pattern: `^(?P<title>.+?) - (?P<size>\S+(?: [A-Za-z]+)?) - (?P<fl>\S*) - (?P<u>https?://\S+)(?: \[(?P<cat>[^\]]+)\])?$`}}
		r.Fields = map[string]string{"title": "title", "size": "size", "freeleech": "fl", "category": "cat"}
	case "#filt":
		r.Lines = []irc.LinePattern{{Pattern: `^(?P<title>[^|]+)\|fl=(?P<fl>[^|]*)\|pct=(?P<pct>[^|]*)\|dvf=(?P<dvf>[^|]*)\|cat=(?P<cat>[^|]*)\|tags=(?P<tags>[^|]*)\|(?P<u>\S+)$`}}
		r.Fields = map[string]string{"title": "title", "freeleech": "fl", "freeleech_percent": "pct", "category": "cat", "tags": "tags"}
	case "#filt2":
		r.Lines = []irc.LinePattern{{Pattern: `^(?P<title>[^|]+)\|cat=(?P<cat>[^|]*)\|(?P<u>\S+)$`}}
		r.Fields = map[string]string{"title": "title", "category": "cat"}
	default:
		r.Lines = []irc.LinePattern{{Pattern: `^(?P<title>[^|]+)\|cat=(?P<cat>[^|]*)\|sub=(?P<sub>[^|]*)\|(?P<u>\S+)$`}}
		r.Fields = map[string]string{"title": "title", "category": "cat"}
	}
	return r
}

func TestIRCFilterGolden(t *testing.T) {
	raw, err := os.ReadFile("testdata/irc_filter_golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var g filterGolden
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(g.Filters))
	for n := range g.Filters {
		names = append(names, n)
	}
	sort.Strings(names)
	deviations := 0
	for _, c := range g.Cases {
		m, err := irc.NewMatcher(goldenFilterRule(c.Channel))
		if err != nil {
			t.Fatal(c.ID, err)
		}
		rel, err := m.Match(irc.Message{Channel: c.Channel, Nick: "AnnounceBot", Text: c.Line, Time: time.Now(), Kind: irc.KindPrivmsg})
		if err != nil || rel == nil {
			t.Fatalf("%s: announce not read: %v", c.ID, err)
		}
		var got []string
		for _, n := range names {
			f := g.Filters[n]
			if (IRCFilter{FreeleechOnly: f.Freeleech, Categories: f.Categories, Exclude: f.Exclude}).Allows(rel) {
				got = append(got, n)
			}
		}
		want := c.Oracle
		if c.Deviation != "" {
			deviations++
			want = c.Ours
		} else if len(c.Ours) != 0 {
			t.Errorf("%s: has an ours list but no reason", c.ID)
		}
		if strings.Join(got, "\x00") != strings.Join(want, "\x00") {
			t.Errorf("%s %q: passes %v, want %v", c.ID, c.Line, got, want)
		}
	}
	if deviations != wantFilterDeviations {
		t.Errorf("deviations = %d, want %d", deviations, wantFilterDeviations)
	}
}
