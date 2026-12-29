package discover

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// lookLibrary is a Library folder with titles t0, t1, ... of two files each.
func lookLibrary(t *testing.T, titles int) (root string, files [][]mediafiles.File) {
	t.Helper()
	root = t.TempDir()
	for i := range titles {
		var fs []mediafiles.File
		for j := range 2 {
			rel := fmt.Sprintf("t%d/%d.mkv", i, j)
			p := filepath.Join(root, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, nil, 0o644); err != nil {
				t.Fatal(err)
			}
			fs = append(fs, mediafiles.File{ID: int64(10*i + j), VersionID: int64(i), RelativePath: rel})
		}
		files = append(files, fs)
	}
	return root, files
}

func setLookStall(t *testing.T, d time.Duration) {
	old := lookStall
	lookStall = d
	t.Cleanup(func() { lookStall = old })
}

func TestLookFilesHanging(t *testing.T) {
	setLookStall(t, 300*time.Millisecond)
	root, titles := lookLibrary(t, maxLooks+2)
	release := make(chan struct{})
	var hung atomic.Int32
	var badOnly atomic.Bool
	badOnly.Store(true)
	folderOf := func(file string) (string, string, bool) {
		if !badOnly.Load() || strings.Contains(filepath.ToSlash(file), "/t0/") {
			hung.Add(1)
			<-release
			hung.Add(-1)
		}
		return "TV", filepath.Base(file), true
	}
	ctx := context.Background()
	timed := func(ctx context.Context, title int) (int, time.Duration) {
		start := time.Now()
		return len(lookFiles(ctx, root, titles[title], folderOf)), time.Since(start)
	}

	// One title hangs (a show linked onto a dead mount): the others answer.
	answers := make(chan int)
	for range 2 * maxLooks {
		go func() { n, _ := timed(ctx, 0); answers <- n }()
	}
	for range 2 * maxLooks {
		if n := <-answers; n != 0 {
			t.Fatalf("hanging title: %d files", n)
		}
	}
	for range 3 * maxLooks {
		if n, d := timed(ctx, 0); n != 0 || d >= lookStall {
			t.Fatalf("hanging title asked again: %d files after %s; want none at once", n, d)
		}
	}
	if n, _ := timed(ctx, 1); n != 2 || hung.Load() != 1 {
		t.Fatalf("title beside it: %d files, %d looks hanging; want 2 and 1", n, hung.Load())
	}

	// The whole share hangs: places run out, then answers come at once.
	badOnly.Store(false)
	for i := 1; i < maxLooks; i++ {
		if n, _ := timed(ctx, i); n != 0 {
			t.Fatalf("title %d: %d files from a share that is away", i, n)
		}
	}
	for i := maxLooks; i < len(titles); i++ {
		if n, d := timed(ctx, i); n != 0 || d >= lookStall {
			t.Fatalf("title %d: %d files after %s; want none at once", i, n, d)
		}
	}
	if n := hung.Load(); n != maxLooks {
		t.Fatalf("%d looks hanging; want %d", n, maxLooks)
	}
	other, files := lookLibrary(t, 1)
	if got := lookFiles(ctx, other, files[0], func(string) (string, string, bool) { return "TV", "x", true }); len(got) != 2 {
		t.Fatalf("another Library folder: %d files", len(got))
	}

	// The share is back.
	close(release)
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if n, _ := timed(ctx, 0); n == 2 {
			break
		}
		if time.Now().After(end) {
			t.Fatal("still no files after the share is back")
		}
	}
}

// A file that can't be found is missing from the result, whatever the reason:
// an unmounted share and a link into one say there is no such file.
func TestLookFilesNotFound(t *testing.T) {
	t.Parallel()
	root, titles := lookLibrary(t, 1)
	if err := os.Symlink("loop", filepath.Join(root, "loop")); err != nil {
		t.Skip("symlinks unavailable here")
	}
	if err := os.Symlink(filepath.Join(root, "nowhere"), filepath.Join(root, "away")); err != nil {
		t.Fatal(err)
	}
	files := append(titles[0], mediafiles.File{ID: 7, RelativePath: "gone.mkv"}, mediafiles.File{ID: 8, RelativePath: "loop"}, mediafiles.File{ID: 9, RelativePath: "away/a.mkv"})
	got := lookFiles(context.Background(), root, files, func(string) (string, string, bool) { return "TV", "a", true })
	if len(got) != 2 || got[0].id != 0 || got[0].pf == nil || got[1].id != 1 || got[1].pf == nil {
		t.Fatalf("got %+v; want the two files that are there", got)
	}
}

// A request that is given up ends at once: looking, or waiting for a place.
func TestLookFilesCancelled(t *testing.T) {
	setLookStall(t, time.Hour)
	root, titles := lookLibrary(t, maxLooks+1)
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	hang := func(string) (string, string, bool) { <-release; return "", "", false }
	for i := range titles {
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		start := time.Now()
		lookFiles(ctx, root, titles[i], hang)
		cancel()
		if d := time.Since(start); d > 10*time.Second {
			t.Fatalf("title %d: given up, but took %s", i, d)
		}
	}
}

// A slow disk that keeps answering loses no file, also when many ask at once
// and all of it takes longer than lookStall.
func TestLookFilesSlowKeepsAll(t *testing.T) {
	setLookStall(t, time.Second)
	root, titles := lookLibrary(t, 3*maxLooks)
	slow := func(string) (string, string, bool) { time.Sleep(200 * time.Millisecond); return "TV", "a", true }
	got := make(chan int)
	for _, files := range titles {
		var many []mediafiles.File
		for range 4 {
			many = append(many, files...)
		}
		go func() { got <- len(lookFiles(context.Background(), root, many, slow)) }()
	}
	for range titles {
		if n := <-got; n != 8 {
			t.Errorf("%d of 8 files", n)
		}
	}
}
