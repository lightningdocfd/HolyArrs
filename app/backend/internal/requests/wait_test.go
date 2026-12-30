package requests

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/alerts"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/shows"
)

// A show lands while the app shuts down: Wait has begun, and only then the
// landing sends its alert. Both must end, with the alert sent.
func TestWaitWhileALandingStillSends(t *testing.T) {
	r := showRig(t)
	ctx := context.Background()
	if _, err := r.svc.FollowShowTMDB(ctx, r.bo, "100"); err != nil {
		t.Fatal(err)
	}
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	r.svc.Now = func() time.Time { // the landing reads the clock before it sends
		once.Do(func() { close(entered); <-release })
		return r.clock
	}
	r.svc.WatchTMDBFollows()
	if _, _, err := shows.New(r.svc.Library).AddShow(ctx, "tmdb:100", shows.ShowAddOptions{Seasons: "all"}, domain.System); err != nil {
		t.Fatal(err)
	}
	select {
	case <-entered:
	case <-time.After(30 * time.Second):
		t.Fatal("the landing never started")
	}
	done := make(chan struct{})
	go func() { r.svc.Wait(); close(done) }()
	select {
	case <-done:
		t.Fatal("Wait returned while a landing was running")
	case <-time.After(300 * time.Millisecond):
	}
	close(release)
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("Wait and the landing block each other")
	}
	if m := r.fake.last(); m.Subject != "Lab Show is in the Library" {
		t.Fatalf("alert %+v", m)
	}
}

// Alerts that start just as Wait sees the last one end must not trip it.
func TestWaitWhileAlertsKeepStarting(t *testing.T) {
	s := &Service{Alerts: &fakeAlerts{}}
	s.Wait() // nothing was ever sent
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 5000 {
				s.send(context.Background(), alerts.Message{Subject: "x"})
				s.Wait()
			}
		})
	}
	wg.Wait()
	s.Wait()
	if n := len(s.Alerts.(*fakeAlerts).moments()); n != 20000 {
		t.Fatalf("%d of 20000 alerts sent", n)
	}
}
