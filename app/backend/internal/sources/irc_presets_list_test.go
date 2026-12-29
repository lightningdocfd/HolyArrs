package sources

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/irc"
)

// The whole way of a site: a signed list is fetched, its entry is set up with
// only what is the person's own, and an announce becomes a release.
func TestIRCPresetFromASignedListToARelease(t *testing.T) {
	cards.ForgetDownloadedForTest()
	t.Cleanup(cards.ForgetDownloadedForTest)
	shared, err := os.ReadFile("cards/testdata/announce_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var x struct {
		Cases []struct {
			Entry json.RawMessage `json:"entry"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(shared, &x); err != nil {
		t.Fatal(err)
	}
	built, err := os.ReadFile("cards/cards.json")
	if err != nil {
		t.Fatal(err)
	}
	var list map[string]any
	if err := json.Unmarshal(built, &list); err != nil {
		t.Fatal(err)
	}
	list["counter"] = list["counter"].(float64) + 1
	list["announce"] = []json.RawMessage{x.Cases[0].Entry}
	payload, err := json.Marshal(list)
	if err != nil {
		t.Fatal(err)
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signed, err := json.Marshal(map[string][]byte{"payload": payload, "signature": ed25519.Sign(priv, payload)})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(signed) }))
	defer srv.Close()
	ctx := context.Background()
	u := &cards.Updater{URL: srv.URL, Dir: t.TempDir(), HTTP: srv.Client(), Keys: []ed25519.PublicKey{pub}}
	if err := u.Check(ctx); err != nil {
		t.Fatal(err)
	}

	svc, _ := ircRig(t)
	rule, err := svc.SetupPreset(ctx, "example", examplePresetInput, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	run, errs := svc.RuntimeRules(ctx, rule.NetworkID)
	if len(run) != 1 || len(errs) != 0 {
		t.Fatalf("rules %v %v", run, errs)
	}
	rel, err := run[0].Matcher.Match(irc.Message{Channel: "#announce", Nick: "ExampleBot", Text: "New: Some.Movie.2020.1080p-GRP id=42"})
	if err != nil || rel == nil {
		t.Fatalf("release %v %v", rel, err)
	}
	if rel.Title != "Some.Movie.2020.1080p-GRP" || run[0].Link(rel) != "https://tracker.example.org/get/42?passkey=a-passkey-1234" {
		t.Fatalf("release %q %q", rel.Title, strings.ReplaceAll(run[0].Link(rel), "a-passkey-1234", "<passkey>"))
	}
}
