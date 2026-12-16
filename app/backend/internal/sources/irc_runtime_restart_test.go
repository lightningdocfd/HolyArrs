package sources

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// A restart drops a connected network and the next pass connects it again
// with the stored settings; a restart of a network nobody runs only asks for
// a pass.
func TestIRCRestartReconnectsOneNetwork(t *testing.T) {
	x := newIRCFix(t, 0)
	x.start()
	x.ready()
	if !x.rt.IsRunning(x.netID) || x.rt.IsRunning(x.netID+100) {
		t.Fatal("IsRunning does not match the running networks")
	}
	x.rt.Restart(x.netID)
	waitFor(t, "second connection", func() bool { return x.srv.connections() >= 2 })
	x.ready()
	if !x.rt.IsRunning(x.netID) {
		t.Fatal("the network was not started again")
	}
	x.rt.Restart(x.netID + 100)
}

// While a restart waits for the old loop to end, a periodic pass must not
// start a second connection beside it.
func TestIRCRestartWaitsForTheOldLoop(t *testing.T) {
	x := newIRCFix(t, 0)
	ctx := context.Background()
	x.rt.init()
	old := make(chan struct{})
	x.rt.mu.Lock()
	x.rt.nets[x.netID] = &ircConn{id: x.netID, name: "Net", cancel: func() {}, done: old, rt: x.rt}
	x.rt.mu.Unlock()
	x.rt.Restart(x.netID)
	for range 3 {
		x.rt.reconcile(ctx)
	}
	if x.rt.IsRunning(x.netID) || x.srv.connections() != 0 {
		t.Fatalf("a pass started the network while its old loop was still running (%d connections)", x.srv.connections())
	}
	close(old)
	waitFor(t, "the restart to let go", func() bool {
		x.rt.mu.Lock()
		defer x.rt.mu.Unlock()
		_, waiting := x.rt.restarting[x.netID]
		return !waiting
	})
	x.rt.reconcile(ctx)
	t.Cleanup(x.rt.stopAll)
	if !x.rt.IsRunning(x.netID) {
		t.Fatal("the network was not started once the old loop ended")
	}
	x.ready()
}

// Restarts racing quick periodic passes end with one connection.
func TestIRCRestartRacesPasses(t *testing.T) {
	x := newIRCFix(t, 0)
	x.rt.ResyncEvery = time.Millisecond
	x.start()
	x.ready()
	var wg sync.WaitGroup
	for range 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 10 {
				x.rt.Restart(x.netID)
				time.Sleep(time.Millisecond)
			}
		}()
	}
	wg.Wait()
	waitFor(t, "one connection after the restarts", func() bool {
		x.srv.mu.Lock()
		open := len(x.srv.conns)
		x.srv.mu.Unlock()
		return open == 1 && x.rt.Running() == 1 && x.rt.IsRunning(x.netID)
	})
	x.ready()
}

// A renamed network's health entries take the new name, and a removed
// network's entries go.
func TestIRCHealthEntriesFollowTheNetwork(t *testing.T) {
	x := newIRCFix(t, 0)
	x.start()
	x.ready()
	link, stage := "link:irc:"+ircID(x.netID), jobsStage(x.netID)
	if _, ok := x.rt.Registry.Get(link); !ok {
		t.Fatal("no link entry")
	}
	ctx := context.Background()
	if _, err := x.svc.ChangeNetwork(ctx, x.netID, IRCNetworkInput{Name: "Renamed"}, domain.System); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "renamed entries", func() bool {
		l, ok1 := x.rt.Registry.Get(link)
		s, ok2 := x.rt.Registry.Get(stage)
		return ok1 && ok2 && l.Name == "Renamed" && s.Name == "IRC Renamed"
	})
	if err := x.svc.RemoveNetwork(ctx, x.netID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "removed entries", func() bool {
		_, ok1 := x.rt.Registry.Get(link)
		_, ok2 := x.rt.Registry.Get(stage)
		return !ok1 && !ok2
	})
}

// An announce that names nothing wanted reads the wanted Titles at most once
// in a few seconds, never every active Title, and writes nothing; the rule's
// last announce time is written by a flush, not per announce. A wanted one
// is still chosen from the kept Titles.
func TestIRCUnmatchedAnnounceCostsLittle(t *testing.T) {
	x := newIRCFix(t, 0)
	ctx := context.Background()
	var mu sync.Mutex
	reads := map[string]int{}
	onTitlesRead = func(what string) { mu.Lock(); reads[what]++; mu.Unlock() }
	t.Cleanup(func() { onTitlesRead = nil })
	before := x.f.s.WriteCount()
	for i := range 5 {
		it := Item{Title: fmt.Sprintf("Unknown.Film.%d.2020.1080p.WEB-DL-GRP", i), Link: "https://tracker.example/download/1", Protocol: "torrent", Published: time.Now()}
		if _, _, err := x.sr.OnAnnounce(ctx, x.srcID, it, nil); err != nil {
			t.Fatal(err)
		}
		x.rt.handle(ctx, announceJob{ruleID: x.ruleID, srcID: x.srcID, item: it})
	}
	mu.Lock()
	wanted, active := reads["wanted"], reads["active"]
	mu.Unlock()
	if wanted != 1 || active != 0 {
		t.Fatalf("Titles read %d times as wanted and %d as active", wanted, active)
	}
	if got := x.f.s.WriteCount(); got != before {
		t.Fatalf("%d writes for announces that name nothing", got-before)
	}
	lastAnnounce := func() sql.NullString {
		var at sql.NullString
		if err := x.f.s.Read().QueryRow(`SELECT last_announce_at FROM irc_rules WHERE id = ?`, x.ruleID).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	if lastAnnounce().Valid {
		t.Fatal("the last announce was written before a flush")
	}
	x.rt.flushNotes(ctx)
	if !lastAnnounce().Valid || x.f.s.WriteCount() != before+1 {
		t.Fatalf("the flush wrote %d times", x.f.s.WriteCount()-before)
	}
	it := Item{Title: ircWanted, Link: "https://tracker.example/download/2?pass=" + testPasskey, Protocol: "torrent", Published: time.Now()}
	chosen, _, err := x.sr.OnAnnounce(ctx, x.srcID, it, []string{testPasskey})
	if err != nil || chosen != 1 {
		t.Fatalf("a wanted announce: chosen %d, %v", chosen, err)
	}
}
