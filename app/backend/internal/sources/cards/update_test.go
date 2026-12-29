package cards

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// list builds a card list from the built-in one with the given counter and
// one card renamed, so a swap can be seen.
func list(t *testing.T, counter uint64, name string) []byte {
	t.Helper()
	var x map[string]any
	if err := json.Unmarshal(bundle, &x); err != nil {
		t.Fatal(err)
	}
	x["counter"] = counter
	x["cards"].([]any)[0].(map[string]any)["name"] = name
	b, err := json.Marshal(x)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func sign(t *testing.T, priv ed25519.PrivateKey, payload []byte) []byte {
	t.Helper()
	b, _ := json.Marshal(signed{Payload: payload, Signature: ed25519.Sign(priv, payload)})
	return b
}

func firstID(t *testing.T) string {
	var x struct {
		Cards []struct {
			ID string `json:"id"`
		} `json:"cards"`
	}
	_ = json.Unmarshal(bundle, &x)
	return x.Cards[0].ID
}

func TestUpdaterSwapsSavesAndRefuses(t *testing.T) {
	t.Cleanup(func() { current.Store(nil); currentCounter.Store(0) })
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	var body []byte
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(body) }))
	defer srv.Close()
	dir := t.TempDir()
	u := &Updater{URL: srv.URL + "/indexers.json", Dir: dir, HTTP: srv.Client(), Keys: []ed25519.PublicKey{pub}}
	id := firstID(t)
	ctx := context.Background()
	base := inUse()

	body = sign(t, other, list(t, base+5, "Wrong key"))
	if err := u.Check(ctx); err == nil || !strings.Contains(err.Error(), "signature") {
		t.Fatalf("other key: %v", err)
	}
	if Current()[id] != nil {
		t.Fatal("unsigned list used")
	}

	body = sign(t, priv, list(t, base+5, "Five"))
	if err := u.Check(ctx); err != nil {
		t.Fatal(err)
	}
	if got := Current()[id].Name; got != "Five" {
		t.Fatalf("name %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, savedName)); err != nil {
		t.Fatal("not saved")
	}

	body = sign(t, priv, list(t, base+4, "Older"))
	if err := u.Check(ctx); err != nil {
		t.Fatal(err)
	}
	if got := Current()[id].Name; got != "Five" {
		t.Fatalf("older list used: %q", got)
	}
}

// A card the list names but this version cannot use gives no site, and takes
// no other one away.
func TestUnusableCardOnlyLosesItsOwnSite(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	u := &Updater{Keys: []ed25519.PublicKey{pub}}
	id := firstID(t)
	for name, change := range map[string]func(all []any) []any{
		"newer format": func(all []any) []any { all[0].(map[string]any)["format"] = Version + 1; return all },
		"broken card":  func(all []any) []any { all[0].(map[string]any)["addresses"] = []string{}; return all },
	} {
		t.Run(name, func(t *testing.T) {
			t.Cleanup(func() { current.Store(nil); currentCounter.Store(0) })
			var x map[string]any
			if err := json.Unmarshal(list(t, inUse()+1, "Downloaded"), &x); err != nil {
				t.Fatal(err)
			}
			all := x["cards"].([]any)
			other := all[1].(map[string]any)
			other["name"] = "Fixed"
			x["cards"] = change(all)
			payload, _ := json.Marshal(x)
			if err := u.apply(sign(t, priv, payload)); err != nil {
				t.Fatal(err)
			}
			if got := Current()[id]; got != nil {
				t.Fatalf("%s: want no card, got %+v", id, got)
			}
			if got := Current()[other["id"].(string)]; got == nil || got.Name != "Fixed" {
				t.Fatalf("the list's good cards must still be used, got %+v", got)
			}
		})
	}
}

// A site the signed list leaves out is turned off.
func TestSiteLeftOutOfTheListIsTurnedOff(t *testing.T) {
	t.Cleanup(func() { current.Store(nil); currentCounter.Store(0) })
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	u := &Updater{Keys: []ed25519.PublicKey{pub}}
	id := firstID(t)
	var x map[string]any
	if err := json.Unmarshal(list(t, inUse()+1, "Downloaded"), &x); err != nil {
		t.Fatal(err)
	}
	x["cards"] = x["cards"].([]any)[1:]
	payload, _ := json.Marshal(x)
	if err := u.apply(sign(t, priv, payload)); err != nil {
		t.Fatal(err)
	}
	if got := Current()[id]; got != nil {
		t.Fatalf("%s: left out of the list, want no card, got %+v", id, got)
	}
}

func TestUpdaterRefusesRedirectAndHTTP(t *testing.T) {
	srv := httptest.NewTLSServer(http.RedirectHandler("https://example.org/x", http.StatusFound))
	defer srv.Close()
	u := &Updater{URL: srv.URL, HTTP: srv.Client(), Keys: []ed25519.PublicKey{make([]byte, 32)}}
	if err := u.Check(context.Background()); err == nil {
		t.Fatal("redirect to another host followed")
	}
	u.URL = "http://example.org/indexers.json"
	if err := u.Check(context.Background()); err == nil {
		t.Fatal("plain http accepted")
	}
}

func TestNoKeysMeansNoSites(t *testing.T) {
	u := &Updater{URL: "https://example.invalid/"}
	if len(u.keys()) != 0 {
		t.Skip("pinned keys are set")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	u.Run(ctx)
	if current.Load() != nil {
		t.Fatal("list swapped with no keys")
	}
}
