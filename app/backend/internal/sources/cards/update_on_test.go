package cards

import (
	"context"
	"crypto/ed25519"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// With "Add-on updates" off and a list in use, Run never asks the list address.
func TestRunFetchesNothingWhileOff(t *testing.T) {
	defer UseForTest(shipped(t))()
	for _, on := range []bool{false, true} {
		var hits atomic.Int32
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1); http.NotFound(w, r) }))
		old := firstCheckAfter
		firstCheckAfter = time.Millisecond
		u := &Updater{URL: srv.URL + "/indexers.json", Dir: t.TempDir(), HTTP: srv.Client(),
			Keys: []ed25519.PublicKey{make([]byte, 32)}, On: func() bool { return on }}
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		u.Run(ctx)
		cancel()
		firstCheckAfter = old
		srv.Close()
		if got := hits.Load(); (got > 0) != on {
			t.Fatalf("on=%v: %d requests", on, got)
		}
	}
}
