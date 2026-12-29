package sources

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/irc"
)

// The list repo runs the same file, so it never publishes an entry this app
// hides, nor expects an address this app would write another way.
func TestIRCPresetSharedCases(t *testing.T) {
	b, err := os.ReadFile("cards/testdata/announce_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var x struct {
		Cases []struct {
			Name  string          `json:"name"`
			OK    bool            `json:"ok"`
			Entry json.RawMessage `json:"entry"`
		} `json:"cases"`
		Escapes [][2]string `json:"escapes"`
	}
	if err := json.Unmarshal(b, &x); err != nil {
		t.Fatal(err)
	}
	for _, c := range x.Cases {
		p, err := cards.ParseAnnounce(c.Entry)
		if err == nil {
			err = usablePreset(p)
		}
		if (err == nil) != c.OK {
			t.Errorf("%s: want ok %v, got %v", c.Name, c.OK, err)
		}
	}
	m, err := irc.NewMatcher(irc.Rule{Name: "r", Channels: []string{"#a"}, Announcers: []string{"bot"},
		Lines: []irc.LinePattern{{Pattern: "^(?P<title>.+)$"}}, URL: "https://t.example/{title}"})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range x.Escapes {
		rel, err := m.Match(irc.Message{Channel: "#a", Nick: "bot", Text: e[0]})
		if err != nil || rel == nil || rel.URL != "https://t.example/"+e[1] {
			t.Errorf("%q: %+v %v", e[0], rel, err)
		}
	}
}
