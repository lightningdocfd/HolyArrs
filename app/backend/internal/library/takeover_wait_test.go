package library

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// appPools is runningMusic with the workers the app itself starts, and a move
// from another app that takes Lab Band over on the move's own worker.
func appPools(t *testing.T) (*Service, *database.Store, *stopMusic, func() AdoptResult) {
	t.Helper()
	svc, s, fm, lf := musicService(t)
	m := &stopMusic{fakeMusic: fm}
	labMusicFolder(t, lf.Path)
	svc.Artists = m
	svc.Queue = jobs.New(s, jobs.Options{Pools: jobs.DefaultPools, PollInterval: 5 * time.Millisecond})
	svc.Queue.Handle(KindRefreshTitle, svc.handleRefreshTitle)
	svc.Queue.Handle(KindScanTitle, svc.handleScan)
	svc.Queue.Handle(KindRescanTitle, svc.handleRescanTitle)
	done := make(chan AdoptResult, 1)
	svc.Queue.Handle("migrate_move", func(ctx context.Context, r *jobs.Run) error {
		res, err := svc.Adopt(context.WithValue(ctx, takeover{}, true), lf.ID, []AdoptChoice{{Folder: "Lab Band", ID: "mbid:" + labArtist, FromMove: true}}, JobActor(r))
		if err != nil {
			t.Error(err)
			res = make([]AdoptResult, 1)
		}
		done <- res[0]
		return nil
	})
	if err := svc.Queue.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(svc.Queue.Stop)
	return svc, s, m, func() AdoptResult {
		if _, _, err := svc.Queue.Enqueue(context.Background(), "migrate_move", nil, nil, "", domain.System); err != nil {
			t.Fatal(err)
		}
		select {
		case r := <-done:
			return r
		case <-time.After(60 * time.Second):
			t.Fatal("the move did not end")
			return AdoptResult{}
		}
	}
}

// adoptedOnce checks that the move counted all six tracks and that every file
// of the folder is recorded one time.
func adoptedOnce(t *testing.T, s *database.Store, r AdoptResult) {
	t.Helper()
	if r.Error != "" || r.Episodes != 6 || len(r.Unknown) != 2 {
		t.Fatalf("result %+v", r)
	}
	for end := time.Now().Add(30 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if raceString(t, s, "SELECT count(*) FROM jobs WHERE state IN ('queued', 'running') AND kind IN ('refresh_title', 'scan_title', 'rescan_title')") == "0" {
			break
		}
		if time.Now().After(end) {
			t.Fatal("the queued jobs did not end")
		}
	}
	got := raceString(t, s, `SELECT sum(origin = 'adopted') || ' ' || sum(origin = 'found') || ' ' || count(DISTINCT relative_path) || ' ' ||
		(SELECT count(*) FROM slots WHERE file_id IS NOT NULL) FROM files`)
	if got != "6 2 8 6" {
		t.Fatalf("adopted, found, paths, filled tracks: %s", got)
	}
}

// The refresh and scan of an added artist run on other workers than the move.
func TestMoveTakesAnArtistOverBesideTheScans(t *testing.T) {
	_, s, m, move := appPools(t)
	m.at = func() { jobsDone(t, s) }
	adoptedOnce(t, s, move())
}

// A scan started by hand in the middle of a takeover waits for its end.
func TestHandScanWaitsForTheTakeover(t *testing.T) {
	for _, kind := range []string{KindRescanTitle, KindScanTitle} {
		t.Run(kind, func(t *testing.T) {
			svc, s, m, move := appPools(t)
			m.at = func() {
				id, _ := strconv.ParseInt(raceString(t, s, "SELECT id FROM titles WHERE kind = 'artist'"), 10, 64)
				if _, _, err := svc.Queue.Enqueue(context.Background(), kind, &domain.Subject{Type: "title", ID: id}, nil, "by hand", domain.System); err != nil {
					t.Error(err)
				}
				for end := time.Now().Add(time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
					if raceString(t, s, "SELECT count(*) FROM jobs WHERE kind = '"+kind+"' AND state = 'done'") == "1" {
						return // it did not wait
					}
				}
			}
			adoptedOnce(t, s, move())
		})
	}
}

// Only the title being taken over waits, and a stop ends the wait.
func TestOnlyTheTakenTitleWaits(t *testing.T) {
	svc, s, _, lf := musicService(t)
	ctx := context.Background()
	id, _, err := svc.AddArtist(ctx, labArtist, ArtistAddOptions{LibraryFolderID: lf.ID, Adopt: &MusicAdoption{FolderName: "Lab Band"}}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	open, err := svc.lockAdopt(ctx)
	if err != nil {
		t.Fatal(err)
	}
	free := svc.takingOver(lf, "Lab Band")
	short, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	if err := svc.waitTakeover(short, id); err == nil {
		t.Fatal("the title's own scan did not wait")
	}
	if err := svc.waitTakeover(ctx, id+1); err != nil {
		t.Fatal(err)
	}
	free()
	open()
	if err := svc.waitTakeover(ctx, id); err != nil {
		t.Fatal(err)
	}
	if n := raceString(t, s, "SELECT count(*) FROM files"); n != "0" {
		t.Fatalf("files %s", n)
	}
}

// A deleted artist whose files were kept, imported again: its tracks count.
func TestDeletedArtistImportedAgainCountsItsTracks(t *testing.T) {
	svc, s, _, lf := musicService(t)
	labMusicFolder(t, lf.Path)
	ctx := context.Background()
	choice := []AdoptChoice{{Folder: "Lab Band", ID: "mbid:" + labArtist}}
	for range 2 {
		res, err := svc.Adopt(ctx, lf.ID, choice, domain.System)
		if err != nil || res[0].Error != "" || res[0].Episodes != 6 || len(res[0].Unknown) != 2 {
			t.Fatalf("%+v %v", res, err)
		}
		if n := raceString(t, s, "SELECT count(*) || ' ' || count(DISTINCT file_id) FROM slots WHERE file_id IS NOT NULL"); n != "6 6" {
			t.Fatalf("filled %s", n)
		}
		if _, err := svc.Remove(ctx, res[0].TitleID, RemoveChoice{}, true, domain.System); err != nil {
			t.Fatal(err)
		}
	}
}
