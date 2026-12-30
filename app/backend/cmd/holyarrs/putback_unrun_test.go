package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/backups"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/updates"
)

// start opens dir as a version that knows more migrations (nil: this build),
// and works on the data when it gets that far.
func start(t *testing.T, dir string, main, events map[string]string, works bool) {
	t.Helper()
	opt := database.Options{}
	if main != nil {
		opt.MainMigrations = mainWith(t, main)
	}
	if events != nil {
		opt.EventsMigrations = eventsWith(t, events)
	}
	s, err := database.Open(dir, opt)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if works {
		if err := s.MarkWork(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
}

func noHold() func() { return func() {} }

func TestPutBackUnrun(t *testing.T) {
	v1 := map[string]string{"9998_a.sql": "CREATE TABLE a(x);"}
	v2 := map[string]string{"9998_a.sql": "CREATE TABLE a(x);", "9999_b.sql": "CREATE TABLE b(x);"}
	ev := map[string]string{"9999_e.sql": "CREATE TABLE e(x);"}
	newest := func(t *testing.T, dir string) string {
		zips, _ := filepath.Glob(filepath.Join(dir, "backups", "holyarrs-backup-pre-update-*.zip"))
		if len(zips) == 0 {
			t.Fatal("no backup")
		}
		return zips[len(zips)-1]
	}
	adopt := func(t *testing.T, dir string) {
		_, unlock, err := backups.OpenDir(dir, version)
		if err != nil {
			t.Fatal(err)
		}
		unlock()
	}
	for name, c := range map[string]struct {
		do   func(t *testing.T, dir string)
		want bool
	}{
		"never worked": {func(t *testing.T, dir string) { start(t, dir, v1, nil, false) }, true},
		"never worked, three starts": {func(t *testing.T, dir string) {
			start(t, dir, v1, nil, false)
			start(t, dir, v1, nil, false)
			start(t, dir, v1, nil, false)
		}, true},
		"only the events data changed": {func(t *testing.T, dir string) { start(t, dir, nil, ev, false) }, true},
		"both changed":                 {func(t *testing.T, dir string) { start(t, dir, v1, ev, false) }, true},
		"worked":                       {func(t *testing.T, dir string) { start(t, dir, v1, nil, true) }, false},
		"worked, events data changed":  {func(t *testing.T, dir string) { start(t, dir, nil, ev, true) }, false},
		"worked once, then stopped":    {func(t *testing.T, dir string) { start(t, dir, v1, nil, true); start(t, dir, v1, nil, false) }, false},
		"worked, then a second update": {func(t *testing.T, dir string) { start(t, dir, v1, nil, true); start(t, dir, v2, nil, false) }, false},
		"two updates, neither worked":  {func(t *testing.T, dir string) { start(t, dir, v1, nil, false); start(t, dir, v2, nil, false) }, true},
		"no backup": {func(t *testing.T, dir string) {
			start(t, dir, v1, nil, false)
			if err := os.RemoveAll(filepath.Join(dir, "backups")); err != nil {
				t.Fatal(err)
			}
		}, false},
		"only an older backup is left": {func(t *testing.T, dir string) {
			start(t, dir, v1, nil, false)
			_, refused := database.Open(dir, database.Options{})
			if !putBackUnrun(dir, refused, noHold) {
				t.Fatal("first update not undone")
			}
			start(t, dir, nil, nil, true) // months of work
			time.Sleep(5 * time.Millisecond)
			start(t, dir, v1, nil, false)
			adopt(t, dir)
			if err := os.Remove(newest(t, dir)); err != nil {
				t.Fatal(err)
			}
		}, false},
		"the backup is damaged": {func(t *testing.T, dir string) {
			start(t, dir, v1, nil, false)
			adopt(t, dir)
			p := newest(t, dir)
			b, _ := os.ReadFile(p)
			if err := os.WriteFile(p, b[:len(b)/2], 0o600); err != nil {
				t.Fatal(err)
			}
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			start(t, dir, nil, nil, true)
			c.do(t, dir)
			before, _ := database.WorkMark(filepath.Join(dir, database.MainFile))
			_, refused := database.Open(dir, database.Options{})
			var nd *database.NewerDataError
			if !errors.As(refused, &nd) {
				t.Fatalf("got %v", refused)
			}
			kept := func() int {
				ds, _ := filepath.Glob(filepath.Join(dir, "backups", "before-restore-*"))
				return len(ds)
			}
			had := kept()
			if got := putBackUnrun(dir, refused, noHold); got != c.want {
				t.Fatalf("put back %v, want %v", got, c.want)
			}
			_, err := openVersion(t, dir)
			if (err == nil) != c.want {
				t.Fatalf("opens: %v", err)
			}
			if c.want && kept() != had+1 {
				t.Fatal("the newer data was not kept")
			}
			if now, _ := database.WorkMark(filepath.Join(dir, database.MainFile)); now != before {
				t.Fatal("the mark changed")
			}
		})
	}
}

// Data from a version before the mark has none, so the owner is asked.
func TestPutBackUnrunWithoutAMark(t *testing.T) {
	dir := t.TempDir()
	start(t, dir, nil, nil, false)
	start(t, dir, map[string]string{"9999_b.sql": "CREATE TABLE b(x);"}, nil, false)
	_, refused := database.Open(dir, database.Options{})
	if putBackUnrun(dir, refused, noHold) {
		t.Fatal("put back without a mark")
	}
}

// The slow part, which may make a big copy into a backup, is held.
func TestPutBackUnrunHoldsTheWatchdog(t *testing.T) {
	dir := t.TempDir()
	start(t, dir, nil, nil, true)
	start(t, dir, map[string]string{"9999_b.sql": "CREATE TABLE b(x);"}, nil, false)
	_, refused := database.Open(dir, database.Options{})
	held, released := false, false
	putBackUnrun(dir, refused, func() func() {
		if zips, _ := filepath.Glob(filepath.Join(dir, "backups", "*.zip")); len(zips) != 0 {
			t.Error("the backup was made before the hold")
		}
		held = true
		return func() { released = true }
	})
	if !held || !released {
		t.Fatalf("held %v, released %v", held, released)
	}
}

// The app itself opens on the old data with no code page, and marks its work.
func TestOlderVersionOpensByItself(t *testing.T) {
	dir := t.TempDir()
	start(t, dir, nil, nil, true)
	start(t, dir, map[string]string{"9999_b.sql": "CREATE TABLE b(x);"}, nil, false)
	before, _ := database.WorkMark(filepath.Join(dir, database.MainFile))
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := l.Addr().String()
	_ = l.Close()
	c, err := parseFlags([]string{"-config", dir, "-addr", addr}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- serve(ctx, c, runOpts{}) }()
	defer func() { cancel(); <-done }()
	for deadline := time.Now().Add(time.Minute); ; time.Sleep(100 * time.Millisecond) {
		resp, err := http.Get("http://" + addr + "/readyz")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("never ready: %v", err)
		}
	}
	if now, err := database.WorkMark(filepath.Join(dir, database.MainFile)); err != nil || now == 0 || now == before {
		t.Fatalf("mark %d, was %d, %v", now, before, err)
	}
}

// The mark is written before a start finishes moves and renames that a stop
// cut off, the first thing in it that changes files.
func TestWorkIsMarkedBeforeFilesMove(t *testing.T) {
	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	src = bytes.ReplaceAll(src, []byte("\r"), nil)
	mark := bytes.Index(src, []byte("s.MarkWork(ctx)"))
	for _, later := range []string{"mover.Recover(ctx)", "lib.RecoverRenames(ctx", "q.Start(ctx)", "pc.Start(ctx)"} {
		if at := strings.Index(string(src), later); mark < 0 || at < mark {
			t.Errorf("%s comes before the mark", later)
		}
	}
}

// eventsWith is this build's events migrations plus extra ones (name: SQL).
func eventsWith(t *testing.T, extra map[string]string) fstest.MapFS {
	t.Helper()
	ms, err := database.EmbeddedMigrations("migrations/events")
	if err != nil {
		t.Fatal(err)
	}
	out := fstest.MapFS{}
	for _, m := range ms {
		out[m.Name] = &fstest.MapFile{Data: []byte(m.SQL)}
	}
	for n, q := range extra {
		out[n] = &fstest.MapFile{Data: []byte(q)}
	}
	return out
}

// trialStart is the second start of a downloaded version in dir, checked for
// limit; a wait takes exactly this one off the count. ended gets the exit
// status when the check stops it; starts reads the record of its starts.
func trialStart(t *testing.T, dir string, limit time.Duration) (ended chan int, starts func() string) {
	t.Helper()
	t.Setenv("HOLYARRS_FROM_VOLUME", "1")
	pending := filepath.Join(dir, "app", "pending.json")
	if err := os.MkdirAll(filepath.Dir(pending), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pending, []byte(`{"version":"1.2.0","starts":2}`), 0o600); err != nil {
		t.Fatal(err)
	}
	ended = make(chan int, 1)
	was := updateRun
	t.Cleanup(func() { updateRun = was })
	updateRun = updates.StartRun(dir, "1.2.0", limit, func(code int) { ended <- code })
	return ended, func() string {
		b, _ := os.ReadFile(pending)
		return string(b)
	}
}

// Waiting on the page is no failed start, also when it ends in a kill.
func TestWaitingForAPersonIsNoFailedStart(t *testing.T) {
	ended, starts := trialStart(t, t.TempDir(), 300*time.Millisecond)
	waitForPerson(&database.NewerDataError{})
	select {
	case <-ended:
		t.Fatal("the watchdog ended the wait")
	case <-time.After(600 * time.Millisecond):
	}
	if s := starts(); !strings.Contains(s, `"starts":1`) {
		t.Fatalf("counted as a failed start: %s", s)
	}
}

// Jobs go on after the launcher's copy is made, so the copy no longer carries
// the mark of the data.
func TestTheLauncherCopyMayLackSomething(t *testing.T) {
	dir, to := t.TempDir(), t.TempDir()
	s, err := database.Open(dir, database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.MarkWork(context.Background()); err != nil {
		t.Fatal(err)
	}
	uc := &updates.Checker{Store: s, Version: version}
	wireInstaller(config{ConfigDir: dir}, s, uc, &backups.Manager{Store: s, Dir: dir}, func() {})
	if err := uc.Installer.Snapshot(to); err != nil {
		t.Fatal(err)
	}
	copied, err := database.WorkMark(filepath.Join(to, database.MainFile))
	now, err2 := database.WorkMark(filepath.Join(dir, database.MainFile))
	if err != nil || err2 != nil || copied == 0 || now == copied {
		t.Fatalf("copy %d %v, data %d %v", copied, err, now, err2)
	}
}
