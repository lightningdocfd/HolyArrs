package sources

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/irc"
)

// The cases are made up, and each expected result follows from "Filter by
// freeleech and category" in the user guide for IRC announce. Each line goes
// through the matcher first, so the filters see what a real announce gives.
func TestIRCFilterCases(t *testing.T) {
	data, err := os.ReadFile("testdata/irc_filter_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name       string   `json:"name"`
		Freeleech  string   `json:"freeleech"`
		Categories []string `json:"categories"`
		Exclude    []string `json:"exclude_categories"`
		Line       string   `json:"line"`
		Kept       bool     `json:"kept"`
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	m, err := irc.NewMatcher(irc.Rule{
		Name: "Larkspur", Channels: []string{"#larkspur"}, Announcers: []string{"Crier"},
		Lines: []irc.LinePattern{{Pattern: `^\[(?P<category>[^\]]*)\] (?P<freeleech>FREE|PAID) (?P<title>\S+) (?P<id>\d+)$`}},
		URL:   "https://larkspur.example/get/{id}",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			rel, err := m.Match(irc.Message{Channel: "#larkspur", Nick: "Crier", Text: c.Line})
			if err != nil || rel == nil {
				t.Fatalf("the line was not read: %v", err)
			}
			freeleech, err := cleanIRCFreeleech(c.Freeleech)
			if err != nil {
				t.Fatal(err)
			}
			categories, err := cleanIRCPatterns(c.Categories)
			if err != nil {
				t.Fatal(err)
			}
			exclude, err := cleanIRCPatterns(c.Exclude)
			if err != nil {
				t.Fatal(err)
			}
			filter := ircFilterOf(IRCRule{Freeleech: freeleech, Categories: categories, ExcludeCategories: exclude})
			if got := filter.Allows(rel); got != c.Kept {
				t.Errorf("kept %v, want %v for %q", got, c.Kept, c.Line)
			}
		})
	}
}
