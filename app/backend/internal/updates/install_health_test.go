package updates_test

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/updates"
)

func pendingStarts(t *testing.T, v *volume) int {
	t.Helper()
	var p struct{ Starts int }
	b, err := os.ReadFile(v.app("pending.json"))
	if err != nil {
		return -1
	}
	_ = json.Unmarshal(b, &p)
	return p.Starts
}

func TestRunImageProgramDoesNothing(t *testing.T) {
	v := newVolume(t)
	r := updates.StartRun(v.cfg, "1.1.4", time.Millisecond, func(int) { t.Error("watchdog fired for the image program") })
	time.Sleep(20 * time.Millisecond)
	if !r.Healthy() {
		t.Fatal("image program should count as healthy")
	}
}

func TestRunHealthyRemovesPendingAndStopsWatchdog(t *testing.T) {
	t.Setenv("HOLYARRS_FROM_VOLUME", "1")
	v := newVolume(t)
	v.set("pending.json", map[string]any{"version": "1.2.0", "starts": 1, "since": time.Now()})
	r := updates.StartRun(v.cfg, "1.2.0", 50*time.Millisecond, func(int) { t.Error("watchdog fired after healthy") })
	r.Ready(time.Millisecond, func() bool { return true })
	time.Sleep(100 * time.Millisecond)
	if !r.Healthy() || v.exists("pending.json") {
		t.Fatal("not marked healthy")
	}
}

func TestRunHangTriggersWatchdog(t *testing.T) {
	t.Setenv("HOLYARRS_FROM_VOLUME", "1")
	v := newVolume(t)
	got := make(chan int, 1)
	updates.StartRun(v.cfg, "1.2.0", 10*time.Millisecond, func(c int) { got <- c })
	select {
	case c := <-got:
		if c == 0 {
			t.Fatal("watchdog exit status 0")
		}
	case <-time.After(time.Second):
		t.Fatal("watchdog did not fire")
	}
}

// Updating the data and backing it up take as long as the Library is big;
// that is no hang, so the watchdog waits and then gives its full time again.
func TestRunHoldStopsTheWatchdog(t *testing.T) {
	t.Setenv("HOLYARRS_FROM_VOLUME", "1")
	v := newVolume(t)
	const limit = 500 * time.Millisecond
	fired := make(chan time.Time, 1)
	r := updates.StartRun(v.cfg, "1.2.0", limit, func(int) { fired <- time.Now() })
	for range 2 {
		release := r.Hold()
		time.Sleep(limit + limit/2)
		select {
		case <-fired:
			t.Fatal("watchdog fired while the data was updated")
		default:
		}
		release()
	}
	began := time.Now()
	select {
	case at := <-fired:
		if at.Sub(began) < limit/2 {
			t.Fatalf("watchdog fired %s after the data was done", at.Sub(began))
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a hang after the data was done was not noticed")
	}
}

func TestRunHoldWithoutAWatchdog(t *testing.T) {
	var none *updates.Run
	none.Hold()()
	v := newVolume(t)
	updates.StartRun(v.cfg, "1.1.4", time.Millisecond, func(int) { t.Error("watchdog fired for the image program") }).Hold()()
	time.Sleep(20 * time.Millisecond)
}

// A busy machine may miss an answer; only never answering is a failed start.
func TestRunAsksAgainUntilItAnswers(t *testing.T) {
	t.Setenv("HOLYARRS_FROM_VOLUME", "1")
	v := newVolume(t)
	v.set("pending.json", map[string]any{"version": "1.2.0", "starts": 1, "since": time.Now()})
	r := updates.StartRun(v.cfg, "1.2.0", 10*time.Second, func(int) { t.Error("watchdog fired although it answered") })
	asked := 0
	healthy := make(chan struct{})
	r.Ready(time.Millisecond, func() bool {
		if asked++; asked == 3 {
			close(healthy)
		}
		return asked >= 3
	})
	select {
	case <-healthy:
	case <-time.After(5 * time.Second):
		t.Fatal("not asked again")
	}
	for end := time.Now().Add(5 * time.Second); v.exists("pending.json") && time.Now().Before(end); {
		time.Sleep(time.Millisecond)
	}
	if !r.Healthy() || v.exists("pending.json") {
		t.Fatal("not marked healthy")
	}
}

func TestRunCleanStopBeforeHealthyIsNotCounted(t *testing.T) {
	t.Setenv("HOLYARRS_FROM_VOLUME", "1")
	v := newVolume(t)
	v.set("pending.json", map[string]any{"version": "1.2.0", "starts": 1, "since": time.Now()})
	r := updates.StartRun(v.cfg, "1.2.0", time.Hour, nil)
	r.CleanStop()
	if n := pendingStarts(t, v); n != 0 {
		t.Fatalf("starts %d after a clean stop", n)
	}
}

// A version that changes the data goes back after one failed start. Starts
// that only waited (for the master key file) never add up to that, and one
// that really fails afterwards still goes back.
func TestWaitingStartsNeverGoBack(t *testing.T) {
	t.Setenv("HOLYARRS_FROM_VOLUME", "1")
	v := newVolume(t)
	cur := v.install("1.2.0", "new program")
	cur.Migrates = true
	v.set("current.json", cur)
	for i := range 4 {
		if got, ok := v.launcher().Pick(); !ok || got.Version != "1.2.0" {
			t.Fatalf("start %d: went back after a wait: %+v", i+1, v.status())
		}
		r := updates.StartRun(v.cfg, "1.2.0", time.Hour, nil)
		r.Hold()
		r.CleanStop()
	}
	if _, ok := v.launcher().Pick(); !ok {
		t.Fatal("not started after the wait")
	}
	if _, ok := v.launcher().Pick(); ok || v.exists("1.2.0") {
		t.Fatal("a version that failed to start after the wait was kept")
	}
}
