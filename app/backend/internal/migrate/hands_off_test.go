package migrate

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// waitKinds stand in for the searches, feed checks and list syncs an import
// pauses.
var waitKinds = []string{"search_missing", "feed_check", "sync_outside_lists"}

// restartLab is a move lab whose queue asks the real part switches.
type restartLab struct {
	*moveLab
	t    *testing.T
	c    *parts.Control
	runs atomic.Int32
	stop context.CancelFunc
}

func newRestartLab(t *testing.T, ml *moveLab) *restartLab {
	parts.Register()
	l := &restartLab{moveLab: ml, t: t}
	for _, k := range waitKinds {
		l.q.Handle(k, func(context.Context, *jobs.Run) error { l.runs.Add(1); return nil })
	}
	return l
}

// start is an app start: the switches are read again, moves are recovered and
// the queue picks up what waits.
func (l *restartLab) start() {
	l.t.Helper()
	ctx := context.Background()
	l.c = &parts.Control{Store: l.st, Reg: jobs.NewRegistry()}
	if err := l.c.Load(ctx); err != nil {
		l.t.Fatal(err)
	}
	l.q.SetGate(l.c)
	if err := l.mv.Recover(ctx); err != nil {
		l.t.Fatal(err)
	}
	app, stop := context.WithCancel(ctx)
	l.stop = stop
	if err := l.q.Start(app); err != nil {
		l.t.Fatal(err)
	}
	l.t.Cleanup(func() { stop(); l.q.Stop() })
}

func (l *restartLab) handsOff(on bool) {
	l.t.Helper()
	if err := parts.SetHandsOff(context.Background(), l.st, l.c, on, domain.System); err != nil {
		l.t.Fatal(err)
	}
}

func (l *restartLab) begin() int64 {
	l.t.Helper()
	mv, err := l.mv.Start(context.Background(), l.snaps, Choices{PathRules: l.rules, People: l.people}, PlanHash(l.plan(l.t)), domain.Actor{Kind: "user", ID: 1})
	if err != nil {
		l.t.Fatal(err)
	}
	return mv.ID
}

func (l *restartLab) until(what string, ok func() bool) {
	l.t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if ok() {
			return
		}
	}
	l.t.Fatal("never happened: " + what)
}

func (l *restartLab) state(id int64) Move {
	l.t.Helper()
	mv, err := GetMove(context.Background(), l.st, id)
	if err != nil {
		l.t.Fatal(err)
	}
	return mv
}

func (l *restartLab) queueOthers() {
	l.t.Helper()
	for _, k := range waitKinds {
		if _, _, err := l.q.Enqueue(context.Background(), k, nil, nil, "", domain.System); err != nil {
			l.t.Fatal(err)
		}
	}
}

// brought is what an import left in the Library: each title, its Slots and
// its files.
func (l *restartLab) brought(id int64) []string {
	l.t.Helper()
	out := []string{fmt.Sprint(l.state(id).Report.Counts)}
	for _, q := range []string{
		"SELECT 'title ' || kind || ' ' || name || ' ' || keep_up_to_date FROM titles",
		"SELECT 'slot ' || state || ' ' || good_enough FROM slots",
		"SELECT 'file ' || role || ' ' || state || ' ' || size FROM files",
	} {
		rows, err := l.st.Read().Query(q)
		if err != nil {
			l.t.Fatal(err)
		}
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				l.t.Fatal(err)
			}
			out = append(out, s)
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			l.t.Fatal(err)
		}
	}
	slices.Sort(out)
	return out
}

// onDisk is every file under the import's folders, with its bytes and time.
func (l *restartLab) onDisk() (out []string) {
	l.t.Helper()
	for _, r := range l.rules {
		if err := filepath.WalkDir(filepath.FromSlash(r.To), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || strings.HasPrefix(d.Name(), ".holyarrs-folder-") { // the mark every added Library folder gets
				return err
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			fi, err := d.Info()
			out = append(out, fmt.Sprintf("%s %x %s", p, sha256.Sum256(b), fi.ModTime()))
			return err
		}); err != nil {
			l.t.Fatal(err)
		}
	}
	return out
}

func musicLab(t *testing.T) *moveLab {
	const id = "a0000000-0000-0000-0000-000000000001"
	l := newMoveLab(t)
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "Artist", "Album (2001)"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Artist", "Album (2001)", "01 - Song.flac"), []byte("not really a song"), 0o644); err != nil {
		t.Fatal(err)
	}
	mbid := id
	l.mv.Library.Artists = mergingArtist{mbid: &mbid}
	lidarr := &Snapshot{Kind: Lidarr, Version: "2.9.6", Via: ViaAPI, Folders: []Folder{{Path: "/music"}},
		Titles: []Title{{SourceID: 1, Kind: "artist", Name: "Artist", IDs: map[string]string{"mbid": id}, Path: "/music/Artist", Monitored: true}}}
	lidarr.finish()
	saved, err := Save(context.Background(), l.st, 1, lidarr)
	if err != nil {
		t.Fatal(err)
	}
	l.snaps, l.rules = append(l.snaps, saved.ID), append(l.rules, PathRule{From: "/music", To: filepath.ToSlash(dir)})
	return l
}

// #3265: hands-off mode goes on while an import runs, or before a queued one
// starts, and the app restarts. The import finishes with the mode on, brings
// what it brings with the mode off, leaves every file as it was, and what it
// paused runs after it.
func TestImportFinishesInHandsOffModeAfterARestart(t *testing.T) {
	labs := map[string]func(t *testing.T) *moveLab{
		"movies": newMoveLab,
		"shows":  func(t *testing.T) *moveLab { return officeLab(t, nil, []string{"tmdb", "tvdb"}, 1, 9, 15) },
		"music":  musicLab,
	}
	for name, lab := range labs {
		for _, when := range []string{"at the first item", "with a title in", "before it starts"} {
			if when != "at the first item" && name != "movies" {
				continue // the kinds share one Job, so one of them is enough here
			}
			t.Run(name+" "+when, func(t *testing.T) {
				var want []string
				for _, on := range []bool{false, true} {
					l := newRestartLab(t, lab(t))
					before := l.onDisk()
					id := l.begin()
					switch when {
					case "at the first item":
						l.cutOff(on, func() bool { return true })
					case "with a title in":
						l.cutOff(on, func() bool { return l.count(t, "SELECT count(*) FROM titles") > 0 })
					default:
						l.handsOff(on)
					}
					l.queueOthers()
					l.start()
					l.until(fmt.Sprintf("the import ends with the mode on %v", on), func() bool { s := l.state(id).State; return s == "done" || s == "failed" })
					mv := l.state(id)
					if mv.State != "done" || mv.Report.Counts[ResFailed] != 0 {
						t.Fatalf("mode on %v: the import ended %s: %+v", on, mv.State, mv.Report)
					}
					l.until("the searches, feed checks and list syncs run", func() bool { return l.runs.Load() == int32(len(waitKinds)) })
					if after := l.onDisk(); !slices.Equal(before, after) {
						t.Fatalf("mode on %v: files changed:\n%v\n%v", on, before, after)
					}
					got := l.brought(id)
					if want == nil {
						want = got
					}
					if !slices.Equal(got, want) {
						t.Fatalf("mode on brought\n%v\nmode off\n%v", got, want)
					}
					if n := l.count(t, "SELECT count(*) FROM titles"); n < 1 {
						t.Fatal("nothing came over")
					}
				}
			})
		}
	}
}

// A Library folder that is not there after the restart (a share that comes up
// late) fails its titles with the mode on too: added as wanted, they would be
// downloaded again.
func TestImportInHandsOffModeAddsNothingToAMissingFolder(t *testing.T) {
	for kind, lab := range map[string]func(t *testing.T) *moveLab{
		"movie": newMoveLab,
		"show":  func(t *testing.T) *moveLab { return officeLab(t, nil, []string{"tmdb", "tvdb"}, 1, 9, 15) },
		"music": musicLab,
	} {
		t.Run(kind, func(t *testing.T) {
			for _, on := range []bool{false, true} {
				l := newRestartLab(t, lab(t))
				for _, r := range l.rules {
					k := kind
					if r.To == filepath.ToSlash(l.movies) {
						k = "movie"
					}
					if _, err := library.AddFolder(context.Background(), l.st, library.FolderInput{Path: filepath.FromSlash(r.To), Kind: k}, nil, domain.System); err != nil {
						t.Fatal(err)
					}
				}
				id := l.begin()
				l.handsOff(on)
				for _, r := range l.rules {
					if err := os.Rename(filepath.FromSlash(r.To), filepath.FromSlash(r.To)+" away"); err != nil {
						t.Fatal(err)
					}
				}
				l.start()
				l.until("the import ends", func() bool { s := l.state(id).State; return s == "done" || s == "failed" })
				if n := l.count(t, "SELECT count(*) FROM titles"); n != 0 {
					t.Fatalf("mode on %v: %d titles added with no files", on, n)
				}
				if rep := l.state(id).Report; rep == nil || rep.Counts[ResFailed] == 0 {
					t.Fatalf("mode on %v: nothing says it failed: %+v", on, rep)
				}
			}
		})
	}
}

// cutOff starts the import, turns the mode on (or not) once it is at the
// point to stop, and stops the app there.
func (l *restartLab) cutOff(on bool, at func() bool) {
	l.t.Helper()
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	was := l.mv.PartOn
	l.mv.PartOn = func(p string) bool {
		if at() {
			once.Do(func() { close(entered) })
			<-release
		}
		return was(p)
	}
	l.start()
	select {
	case <-entered:
	case <-time.After(20 * time.Second):
		l.t.Fatal("the import never started")
	}
	l.handsOff(on)
	l.stop()
	close(release)
	l.q.Stop()
}

// With the mode on, a folder that can take a title takes one: a look-only
// one too, and the stand-in for no Library folder, which is not on disk.
func TestHandsOffImportFolderThere(t *testing.T) {
	l := newRestartLab(t, newMoveLab(t))
	l.handsOff(true)
	ctx := context.Background()
	add := func(look bool) (string, int64) {
		t.Helper()
		dir := t.TempDir()
		lf, err := library.AddFolder(ctx, l.st, library.FolderInput{Path: dir, Kind: "movie", LookOnly: look}, nil, domain.System)
		if err != nil {
			t.Fatal(err)
		}
		return dir, lf.ID
	}
	_, fine := add(false)
	_, look := add(true)
	away, gone := add(false)
	if err := os.RemoveAll(away); err != nil {
		t.Fatal(err)
	}
	stand, err := mediafiles.StandInFolder(ctx, l.st, "movie", domain.System)
	if err != nil {
		t.Fatal(err)
	}
	r := &run{m: l.mv, ctx: ctx}
	for name, tc := range map[string]struct {
		id int64
		ok bool
	}{"fine": {fine, true}, "look-only": {look, true}, "stand-in": {stand.ID, true}, "gone": {gone, false}} {
		if err := r.folderThere(tc.id); (err == nil) != tc.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}
