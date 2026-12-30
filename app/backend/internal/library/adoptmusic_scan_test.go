package library

import (
	"context"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// takeover marks the context of the takeover itself, which the queued jobs
// don't have.
type takeover struct{}

// stopMusic is the fake MusicBrainz with a stop: at runs before the first
// Pressings the takeover itself asks for, never for a queued job.
type stopMusic struct {
	*fakeMusic
	at func()
}

func (m *stopMusic) Pressings(ctx context.Context, mbid string) ([]metadata.Pressing, error) {
	if ctx.Value(takeover{}) != nil && m.at != nil {
		at := m.at
		m.at = nil
		at()
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	return m.fakeMusic.Pressings(ctx, mbid)
}

// runningMusic is musicService with a running queue that refreshes and scans.
func runningMusic(t *testing.T) (*Service, *database.Store, *stopMusic, mediafiles.LibraryFolder) {
	t.Helper()
	svc, s, fm, lf := musicService(t)
	m := &stopMusic{fakeMusic: fm}
	svc.Artists = m
	svc.Queue = jobs.New(s, jobs.Options{Workers: 2, PollInterval: 5 * time.Millisecond})
	svc.Queue.Handle(KindRefreshTitle, svc.handleRefreshTitle)
	svc.Queue.Handle(KindScanTitle, svc.handleScan)
	if err := svc.Queue.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(svc.Queue.Stop)
	return svc, s, m, lf
}

// jobsDone waits until every queued refresh and scan has ended, and returns
// how many scans there were.
func jobsDone(t *testing.T, s *database.Store) int {
	t.Helper()
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		var open, scans int
		if err := s.Read().QueryRow("SELECT COALESCE(sum(state IN ('queued', 'running')), 0), COALESCE(sum(kind = ?), 0) FROM jobs WHERE kind IN (?, ?)",
			KindScanTitle, KindScanTitle, KindRefreshTitle).Scan(&open, &scans); err != nil {
			t.Fatal(err)
		}
		if open == 0 {
			return scans
		}
	}
	t.Fatal("the queued jobs did not end")
	return 0
}

// recordedAndLinked checks that a scan has recorded all 8 files of the folder
// and linked 5 of the 6 in its albums. The bonus disc waits: without tags, only
// a takeover switches to the Pressing that has it.
func recordedAndLinked(t *testing.T, s *database.Store) {
	t.Helper()
	var files int
	var left string
	if err := s.Read().QueryRow(`SELECT count(*), (SELECT COALESCE(group_concat(relative_path, ' | '), '') FROM
		(SELECT relative_path FROM files WHERE state = 'present' AND slot_ids = '[]' ORDER BY relative_path)) FROM files WHERE state = 'present'`).Scan(&files, &left); err != nil {
		t.Fatal(err)
	}
	if want := "Lab Band/Old Days (2010)/CD2/01 - Song 4.flac | Lab Band/Unreleased Demos/demo.mp3 | Lab Band/intro.mp3"; files != 8 || left != want {
		t.Fatalf("%d files recorded, without a track: %s", files, left)
	}
}

// The jobs an added artist queues can all be through before the takeover
// comes to the files. It counts and adopts them all the same, and the folder
// is scanned after it.
func TestAdoptMusicBeforeTheScan(t *testing.T) {
	svc, s, m, lf := runningMusic(t)
	labMusicFolder(t, lf.Path)
	m.at = func() { jobsDone(t, s) }
	res, err := svc.Adopt(context.WithValue(context.Background(), takeover{}, true), lf.ID, []AdoptChoice{{Folder: "Lab Band", ID: "mbid:" + labArtist}}, domain.System)
	if err != nil || len(res) != 1 || res[0].Error != "" {
		t.Fatalf("%+v %v", res, err)
	}
	if res[0].Episodes != 6 || len(res[0].Unknown) != 2 {
		t.Fatalf("result %+v", res[0])
	}
	if n := jobsDone(t, s); n != 1 {
		t.Fatalf("%d folder scans", n)
	}
	var adopted, found int
	if err := s.Read().QueryRow("SELECT COALESCE(sum(origin = 'adopted'), 0), COALESCE(sum(origin = 'found'), 0) FROM files WHERE state = 'present'").Scan(&adopted, &found); err != nil {
		t.Fatal(err)
	}
	if adopted != 6 || found != 2 {
		t.Fatalf("%d adopted, %d found", adopted, found)
	}
}

// A takeover cut short after the artist was added still has its folder
// scanned after a refresh, so the files are recorded and linked.
func TestAdoptMusicCutShortIsScanned(t *testing.T) {
	svc, s, m, lf := runningMusic(t)
	labMusicFolder(t, lf.Path)
	ctx, cancel := context.WithCancel(context.WithValue(context.Background(), takeover{}, true))
	defer cancel()
	m.at = cancel
	res, _ := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Lab Band", ID: "mbid:" + labArtist}}, domain.System)
	if len(res) != 1 || res[0].Error == "" {
		t.Fatalf("not cut short: %+v", res)
	}
	if n := jobsDone(t, s); n != 1 {
		t.Fatalf("%d folder scans", n)
	}
	recordedAndLinked(t, s)
}

// HolyArrs stopped for good right after a takeover had added its artist: when
// the import runs again the folder is taken, and a refresh and a scan record and
// link its files. Run once more, nothing is counted twice.
func TestAdoptMusicAgainAfterAStop(t *testing.T) {
	svc, s, _, lf := runningMusic(t)
	labMusicFolder(t, lf.Path)
	id, _, err := svc.AddArtist(context.Background(), labArtist, ArtistAddOptions{LibraryFolderID: lf.ID, WhyAdded: "import",
		Adopt: &MusicAdoption{FolderName: "Lab Band"}, NoRefresh: true}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if n := jobsDone(t, s); n != 0 {
		t.Fatalf("%d folder scans before", n)
	}
	for i := range 2 {
		res, err := svc.Adopt(context.Background(), lf.ID, []AdoptChoice{{Folder: "Lab Band", ID: "mbid:" + labArtist}}, domain.System)
		if err != nil || len(res) != 1 || res[0].Error != "" || res[0].TitleID != id {
			t.Fatalf("%+v %v", res, err)
		}
		if n := jobsDone(t, s); n != i+1 {
			t.Fatalf("%d folder scans, want %d", n, i+1)
		}
		recordedAndLinked(t, s)
	}
}

// An artist added any other way, such as by a move from another app that
// keeps the old folder, has its folder scanned after the refresh as before.
func TestAddArtistKeepsItsScan(t *testing.T) {
	svc, s, _, lf := runningMusic(t)
	labMusicFolder(t, lf.Path)
	if _, _, err := svc.AddArtist(context.Background(), labArtist, ArtistAddOptions{LibraryFolderID: lf.ID, WhyAdded: "import",
		Adopt: &MusicAdoption{FolderName: "Lab Band"}}, domain.System); err != nil {
		t.Fatal(err)
	}
	if n := jobsDone(t, s); n != 1 {
		t.Fatalf("%d folder scans", n)
	}
	recordedAndLinked(t, s)
}
