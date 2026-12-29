package cards

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"strings"
	"testing"
)

// A made-up tracker; no real site announces like this.
const testAnnounce = `{"format":1,"id":"example","name":"Example Tracker","about":"A made-up tracker.","kinds":["movie"],
"network":{"name":"ExampleNet","server":"irc.example.org:6697","sign_in":"sasl"},
"channel":{"name":"#announce","invite_command":"ExampleBot enter {nick} {invite_key}"},
"announcers":["ExampleBot"],"lines":[{"pattern":"^New: (?P<title>.+) id=(?P<id>[0-9]+)$"}],
"url":"https://tracker.example.org/get/{id}?passkey={passkey}","source":"Made up for tests.","maintainers":["someone"]}`

func withAnnounce(t *testing.T, list []byte, entries ...string) []byte {
	t.Helper()
	var x map[string]any
	if err := json.Unmarshal(list, &x); err != nil {
		t.Fatal(err)
	}
	all := []json.RawMessage{}
	for _, e := range entries {
		all = append(all, json.RawMessage(e))
	}
	x["announce"] = all
	b, err := json.Marshal(x)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParseAnnounceRefusesWhatCouldBeUnsafe(t *testing.T) {
	if _, err := ParseAnnounce([]byte(testAnnounce)); err != nil {
		t.Fatal(err)
	}
	for what, swap := range map[string][2]string{
		"unknown key":         {`"format":1,`, `"format":1,"tls":false,`},
		"newer format":        {`"format":1,`, `"format":2,`},
		"address as server":   {"irc.example.org:6697", "192.168.1.2:6697"},
		"server with no port": {"irc.example.org:6697", "irc.example.org"},
		"local server":        {"irc.example.org:6697", "localhost:6697"},
		"unknown sign in":     {`"sasl"`, `"oauth"`},
		"announced host":      {"https://tracker.example.org/get/{id}", "https://{id}/get"},
		"plain http":          {"https://tracker", "http://tracker"},
		"no source":           {"Made up for tests.", " "},
	} {
		if _, err := ParseAnnounce([]byte(strings.Replace(testAnnounce, swap[0], swap[1], 1))); err == nil {
			t.Errorf("%s was accepted", what)
		}
	}
}

func TestAnnounceSectionLeavesCardsAlone(t *testing.T) {
	newer := strings.Replace(testAnnounce, `"format":1,"id":"example"`, `"format":2,"later":true,"id":"later"`, 1)
	raw := withAnnounce(t, bundle, testAnnounce, newer, `"nonsense"`)
	got, listed := openAnnounces(raw)
	if len(got) != 1 || got["example"] == nil || len(listed) != 2 {
		t.Fatalf("entries %v listed %v", got, listed)
	}
	var x map[string]any
	_ = json.Unmarshal(bundle, &x)
	x["announce"] = "a shape from some later version"
	odd, _ := json.Marshal(x)
	if got, _ := openAnnounces(odd); len(got) != 0 {
		t.Fatal("entries from an unknown shape")
	}
}

func TestDownloadedListBringsAnnounceEntries(t *testing.T) {
	t.Cleanup(func() { current.Store(nil); currentCounter.Store(0); currentAnnounces.Store(nil) })
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	u := &Updater{Keys: []ed25519.PublicKey{pub}}
	raw := withAnnounce(t, list(t, inUse()+1, "Renamed"), testAnnounce)
	if err := u.apply(sign(t, priv, raw)); err != nil {
		t.Fatal(err)
	}
	if Announces()["example"] == nil || Current()[firstID(t)].Name != "Renamed" {
		t.Fatal("the list's cards and entries are not both in use")
	}
	// The next list leaves the site out.
	if err := u.apply(sign(t, priv, list(t, inUse()+1, "Again"))); err != nil {
		t.Fatal(err)
	}
	if len(Announces()) != 0 {
		t.Fatalf("still listed: %v", Announces())
	}
}
