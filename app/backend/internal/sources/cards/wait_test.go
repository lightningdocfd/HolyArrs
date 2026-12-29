package cards

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// With no list it looks at once, also with updates off, tries a failed look
// again after a short wait, and stops once it has one. With a list and nothing
// missing, updates off means no look at all.
func TestLooksWhileSomethingIsMissing(t *testing.T) {
	oldFirst, oldRetry := firstCheckAfter, retryAfter
	firstCheckAfter, retryAfter = time.Millisecond, []time.Duration{5 * time.Millisecond}
	t.Cleanup(func() {
		firstCheckAfter, retryAfter = oldFirst, oldRetry
		current.Store(nil)
		currentCounter.Store(0)
	})
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	body := sign(t, priv, []byte(`{"format":1,"counter":9,"cards":[`+good+`]}`))
	var hits atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if hits.Add(1) < 3 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = w.Write(body)
	}))
	defer srv.Close()
	run := func(u *Updater) {
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()
		u.Run(ctx)
		u.mu.Lock()
		busy := u.busy
		u.mu.Unlock()
		if busy != nil {
			<-busy
		}
	}
	updater := func() *Updater {
		return &Updater{URL: srv.URL, Dir: t.TempDir(), HTTP: srv.Client(), Keys: []ed25519.PublicKey{pub}, On: func() bool { return false }}
	}
	run(updater())
	if n := hits.Load(); n != 3 || len(Current()) != 1 {
		t.Fatalf("no list: %d looks, %d sites", n, len(Current()))
	}
	run(updater())
	if n := hits.Load(); n != 3 {
		t.Fatalf("updates off with a list: %d looks", n)
	}
	// A Source needs a site the list lacks: some more looks, then the daily wait.
	oldEvery, oldTries := lackingEvery, lackingTries
	lackingEvery, lackingTries = 5*time.Millisecond, 2
	t.Cleanup(func() { lackingEvery, lackingTries = oldEvery, oldTries })
	u := updater()
	u.Needed = func() bool { return true }
	run(u)
	if n := hits.Load(); n != 6 {
		t.Fatalf("a site the list lacks: %d looks", n)
	}
	// The config file starts to wait while the daily wait runs: that is heard at
	// once, also with updates off.
	u = updater()
	time.AfterFunc(100*time.Millisecond, func() { u.Want(true) })
	run(u)
	if n := hits.Load(); n != 9 {
		t.Fatalf("the config file waits for a site: %d looks", n)
	}
	u.Want(false)
	run(u)
	if n := hits.Load(); n != 9 {
		t.Fatalf("nothing waits any more: %d looks", n)
	}
}
