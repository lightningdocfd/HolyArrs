package downloads

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// apart names three folders that each count as a drive of their own: folders
// that don't exist never share one, and Windows goes by the drive letter.
func apart(t *testing.T) (dl, unpack, lib string) {
	if runtime.GOOS == "windows" {
		return `Q:\dl`, `R:\unpack`, `S:\lib`
	}
	gone := t.TempDir()
	return filepath.Join(gone, "dl"), filepath.Join(gone, "unpack"), filepath.Join(gone, "lib")
}

// The import copy is reserved on the drive it lands on.
func TestSpaceCopyGoesToTheLibraryDrive(t *testing.T) {
	const gb = 1 << 30
	one := t.TempDir()
	dl, unpack, lib := apart(t)
	for _, c := range []struct {
		name             string
		down, unpack, to string
		box, expected    bool
		health           string
		noRead           bool // the Library drive gives no free space
		want             map[string]int64
		unknown          bool
		torrent, links   bool
	}{
		{name: "box, Library elsewhere", down: dl, to: lib, box: true, expected: true, health: "ok", want: map[string]int64{dl: 26, lib: 16}},
		{name: "box, no hardlinks to the Library", down: dl, to: lib, box: true, health: "no_hardlink", want: map[string]int64{dl: 26, lib: 16}},
		{name: "no box, Library elsewhere", down: dl, to: lib, expected: true, health: "ok", want: map[string]int64{dl: 26, lib: 16}},
		{name: "three drives", down: dl, unpack: unpack, to: lib, box: true, expected: true, health: "ok", want: map[string]int64{dl: 10, unpack: 16, lib: 16}},
		{name: "box, Library on the same drive counts once", down: one, to: t.TempDir(), box: true, expected: true, health: "ok", want: map[string]int64{one: 42}},
		{name: "Usenet moves to another drive", down: dl, to: lib, health: "ok", want: map[string]int64{dl: 26, lib: 16}},
		{name: "Usenet moves to another drive, box", down: dl, to: lib, box: true, health: "ok", want: map[string]int64{dl: 26, lib: 16}},
		{name: "Usenet moves within the unpack drive", down: dl, unpack: unpack, to: unpack, health: "ok", want: map[string]int64{dl: 10, unpack: 16}},
		{name: "Usenet, drive without an answer never starts holding", down: dl, to: lib, health: "missing", noRead: true, want: map[string]int64{dl: 26}},
		{name: "Usenet links place no copy", down: dl, to: lib, health: "ok", links: true, want: map[string]int64{dl: 26}},
		{name: "torrent hardlinks", down: dl, to: lib, health: "ok", torrent: true, want: map[string]int64{dl: 10}},
		{name: "torrent hardlinks, box", down: dl, to: lib, box: true, health: "ok", torrent: true, want: map[string]int64{dl: 20}},
		{name: "torrent copies", down: dl, to: lib, health: "no_hardlink", torrent: true, want: map[string]int64{dl: 10, lib: 10}},
		{name: "torrent, hardlinks could not be tested", down: dl, to: lib, health: "unknown", torrent: true, want: map[string]int64{dl: 10, lib: 10}},
		{name: "box, Library can't be measured", down: dl, to: lib, box: true, expected: true, health: "ok", noRead: true, want: map[string]int64{dl: 42}},
		{name: "no box, Library can't be measured", down: dl, to: lib, expected: true, health: "ok", noRead: true, want: map[string]int64{dl: 26}, unknown: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, m := setup(t)
			w.exec(t, "UPDATE library_folders SET path=?,copies_expected=?,health=?,health_checked_at='2026-10-01T00:00:00Z'", c.to, c.expected, c.health)
			b := &spaceBudget{free: func(p string) (uint64, error) {
				if c.noRead && p == c.to {
					return 0, errors.New("no answer")
				}
				return 100 * gb, nil
			}}
			cfg := SpaceSettings{Enabled: true, Percent: 160, Paths: map[int64]SpacePaths{1: {Download: c.down, Unpack: c.unpack, Copy: c.box}}}
			row := spaceRow{client: 1, slot: w.slotID, size: 10 * gb, protocol: "usenet"}
			if c.torrent {
				row.protocol = "torrent"
			}
			if c.links {
				row.maps = []domain.PathMap{{Theirs: "/dl", Ours: c.down, Link: true}}
			}
			need, err := m.cost(context.Background(), b, cfg, row)
			if err != nil {
				t.Fatal(err)
			}
			got := map[string]int64{}
			for v, n := range need {
				if v == nil {
					if !c.unknown {
						t.Fatal("held for an unknown drive")
					}
					continue
				}
				got[v.path] = n / gb
			}
			if _, held := need[nil]; held != c.unknown {
				t.Fatalf("unknown drive: %v, want %v", held, c.unknown)
			}
			if len(got) != len(c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
			for p, n := range c.want {
				if got[p] != n {
					t.Fatalf("got %v, want %v", got, c.want)
				}
			}
		})
	}
}

// A Library folder that can't be looked up holds new grabs and leaves running
// downloads alone.
func TestSpaceFailedLibraryLookupHolds(t *testing.T) {
	t.Setenv("HOLYARRS_FLAGS", "unpack_space")
	w, m := setup(t)
	ctx := context.Background()
	w.exec(t, "UPDATE downloaders SET writable=1")
	setSpace(t, w, t.TempDir(), true)
	m.diskSpace.free = func(string) (uint64, error) { return 1 << 50, nil }
	send := func(slot int64) *spaceNotice {
		done, wait := m.reserveSend(ctx, domain.Downloader{Protocol: "torrent", Meta: domain.Meta{ID: 1}}, domain.Release{Name: "test", Size: 1 << 30}, slot)
		if done != nil {
			done()
		}
		return wait
	}
	if wait := send(w.slotID); wait != nil {
		t.Fatal(wait)
	}
	// A Slot that is gone has no copy to make.
	if wait := send(1 << 40); wait != nil {
		t.Fatal(wait)
	}
	w.exec(t, "ALTER TABLE library_folders RENAME TO unreadable_folders")
	if wait := send(w.slotID); wait == nil || !wait.Unknown {
		t.Fatalf("a failed lookup let the grab go: %+v", wait)
	}
	w.exec(t, "ALTER TABLE unreadable_folders RENAME TO library_folders")

	id, err := m.Grab(ctx, w.slotID, w.relID, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	w.fake.set(hash, map[string]any{"name": "Movie", "category": "holyarrs", "state": "downloading", "progress": 0.2})
	w.exec(t, "ALTER TABLE library_folders RENAME TO unreadable_folders")
	// Far too big to fit: only the failed lookup keeps it running.
	m.balanceSpace(ctx, map[int64]Job{id: {ID: hash, Size: 1 << 55, State: StateDownloading}})
	if m.hasSpacePauses(ctx) {
		t.Fatal("a failed lookup paused a running download")
	}
	if wait := send(w.slotID); wait == nil || !wait.Unknown {
		t.Fatalf("a failed lookup for a running download let the grab go: %+v", wait)
	}
}
