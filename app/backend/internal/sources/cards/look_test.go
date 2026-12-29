package cards

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
)

// withCards is the built-in list with a newer counter and more cards behind it.
func withCards(t *testing.T, counter uint64, more ...string) []byte {
	t.Helper()
	var x map[string]any
	if err := json.Unmarshal(bundle, &x); err != nil {
		t.Fatal(err)
	}
	x["counter"] = counter
	for _, m := range more {
		x["cards"] = append(x["cards"].([]any), json.RawMessage(m))
	}
	b, err := json.Marshal(x)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// lookRig serves body after wait, and counts the requests.
func lookRig(t *testing.T, body []byte, wait time.Duration) (*Updater, *atomic.Int32) {
	t.Helper()
	t.Setenv(outbound.EnvOffline, "")
	t.Cleanup(func() { current.Store(nil); currentCounter.Store(0) })
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	hits := &atomic.Int32{}
	raw := sign(t, priv, body)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		time.Sleep(wait)
		_, _ = w.Write(raw)
	}))
	t.Cleanup(srv.Close)
	return &Updater{URL: srv.URL + "/indexers.json", Dir: t.TempDir(), HTTP: srv.Client(), Keys: []ed25519.PublicKey{pub}}, hits
}

func waitFor(t *testing.T, c <-chan struct{}) {
	t.Helper()
	select {
	case <-c:
	case <-time.After(20 * time.Second):
		t.Fatal("nothing came")
	}
}

// Many people opening the page is one look, nobody waits for it, and the new
// site is there after it.
func TestOpenedLooksOnceAndNeverWaits(t *testing.T) {
	u, hits := lookRig(t, withCards(t, counterOf(bundle)+1, good), 300*time.Millisecond)
	came := make(chan struct{}, 99)
	u.Changed = func() { came <- struct{}{} }
	ctx, leave := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() { u.Opened(ctx) })
	}
	wg.Wait()
	if Current()["demo"] != nil {
		t.Fatal("opening the page waited for the look")
	}
	leave() // the page is closed again; the look goes on
	waitFor(t, came)
	if Current()["demo"] == nil {
		t.Fatal("the new site is not there")
	}
	u.Opened(context.Background())
	if err := u.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := hits.Load(); n != 1 || len(came) != 0 {
		t.Fatalf("%d looks, %d more news", n, len(came))
	}
}

func TestOpenedStaysQuietWhenItMay(t *testing.T) {
	u, hits := lookRig(t, withCards(t, counterOf(bundle)+1, good), 0)
	u.On = func() bool { return false }
	// With no list, opening the page looks also with updates off.
	defer UseForTest(shipped(t))()
	u.Opened(context.Background())
	t.Setenv(outbound.EnvOffline, "on")
	u.Opened(context.Background())
	if err := u.Refresh(context.Background()); !errors.Is(err, outbound.ErrOffline) {
		t.Fatalf("offline: %v", err)
	}
	if u.busy != nil || !u.looked.IsZero() || hits.Load() != 0 {
		t.Fatal("it looked while updates are off or offline")
	}
	// Refresh is a person asking: it looks with updates off too.
	t.Setenv(outbound.EnvOffline, "")
	if err := u.Refresh(context.Background()); err != nil || hits.Load() != 1 || Current()["demo"] == nil {
		t.Fatalf("refresh: %v, %d looks", err, hits.Load())
	}
}

// A look that fails keeps the list, says so to Refresh, and opening the page
// again does not hammer the address.
func TestFailedLook(t *testing.T) {
	u, hits := lookRig(t, withCards(t, counterOf(bundle)+1, good), 0)
	u.Keys = []ed25519.PublicKey{make([]byte, ed25519.PublicKeySize)}
	for range 2 {
		if err := u.Refresh(context.Background()); err == nil || !strings.Contains(err.Error(), "signature") {
			t.Fatalf("got %v", err)
		}
		u.Opened(context.Background())
	}
	if hits.Load() != 1 || len(Current()) != 0 {
		t.Fatalf("%d looks", hits.Load())
	}
}

// The saved list is in use before anything runs, so a Source on a site that
// came with it works from the start.
func TestLoadUsesTheSavedList(t *testing.T) {
	u, _ := lookRig(t, withCards(t, counterOf(bundle)+1, good), 0)
	if err := u.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	current.Store(nil)
	currentCounter.Store(0)
	u.Load()
	if Current()["demo"] == nil {
		t.Fatal("the saved site is gone after a restart")
	}
	current.Store(nil)
	currentCounter.Store(0)
	if err := os.WriteFile(filepath.Join(u.Dir, savedName), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if u.Load(); len(Current()) != 0 {
		t.Fatal("a damaged saved list was used")
	}
}

// One card this version cannot use never takes another site away.
func TestOneBadCardOnlyLosesItself(t *testing.T) {
	bad := map[string]string{
		"a key it doesn't know":    strings.Replace(good, `"format":1`, `"format":1,"needs":"1.5"`, 1),
		"a reader key it doesn't":  strings.Replace(good, `"type":"json"`, `"type":"json","am_pm":true`, 1),
		"a field key it doesn't":   strings.Replace(good, `"title":"t"`, `"title":{"from":"t","upper":true}`, 1),
		"a slot it doesn't know":   strings.Replace(good, `{text}`, `{text}&y={year}`, 1),
		"a sign-in it doesn't":     strings.Replace(good, `"type":"none"`, `"type":"oauth"`, 1),
		"a newer format":           strings.Replace(good, `"format":1`, fmt.Sprintf(`"format":%d`, Version+1), 1),
		"format 2, a reader key":   strings.Replace(strings.Replace(good, `"format":1`, `"format":2`, 1), `"type":"json"`, `"type":"json","am_pm":true`, 1),
		"an id that is a number":   strings.Replace(good, `"id":"demo"`, `"id":7`, 1),
		"no object at all":         `"demo"`,
		"an address with no https": strings.Replace(good, `https://demo`, `http://demo`, 1),
	}
	other := strings.Replace(good, `"id":"demo"`, `"id":"other"`, 1)
	for name, card := range bad {
		t.Run(name, func(t *testing.T) {
			u, _ := lookRig(t, withCards(t, counterOf(bundle)+1, card, other), 0)
			if err := u.Check(context.Background()); err != nil {
				t.Fatal(err)
			}
			if got := Current(); got["demo"] != nil || got["other"] == nil || len(got) != len(shipped(t))+1 {
				t.Fatalf("%d sites, want %d", len(got), len(shipped(t))+1)
			}
		})
	}
}

// Of two cards with one id the first counts, so a later one can't take a known site over.
func TestSecondCardWithTheSameIDIsLeftOut(t *testing.T) {
	twin := strings.Replace(good, `"id":"demo"`, `"id":"knaben"`, 1)
	u, _ := lookRig(t, withCards(t, counterOf(bundle)+1, twin), 0)
	if err := u.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := Current()["knaben"].Name; got != "Knaben" {
		t.Fatalf("knaben is now %q", got)
	}
}

// Open pages hear of a list the daily look brought, too.
func TestDailyLookTellsOpenPages(t *testing.T) {
	u, _ := lookRig(t, withCards(t, counterOf(bundle)+1, good), 0)
	came := make(chan struct{}, 9)
	u.Changed = func() { came <- struct{}{} }
	old := firstCheckAfter
	firstCheckAfter = time.Millisecond
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { u.Run(ctx); close(done) }()
	waitFor(t, came)
	stop()
	waitFor(t, done)
	firstCheckAfter = old
}
