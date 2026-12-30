package library

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// lock takes the write permission from folders until the test ends.
func lock(t *testing.T, folders ...string) {
	t.Helper()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs folders this user cannot write in")
	}
	for _, f := range folders {
		if err := os.Chmod(f, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(f, 0o755) })
	}
}

// When a mapped folder takes no test file (often a share only root may write
// in), the folders in it are tested. They answer only when they agree, and
// Library folders are left alone.
func TestLockedDownloadFolderIsTestedBelow(t *testing.T) {
	var many []string
	for i := range maxBelow + 1 {
		many = append(many, fmt.Sprintf("d%02d", i))
	}
	for _, c := range []struct {
		name    string
		folders []string
		libs    []string // the first is the one checked; a "!" one is look-only
		locked  []string
		gone    []string // on another disk
		links   map[string]string
		want    string
		why     string // the folder the reason names, "" for the locked top
	}{
		{name: "downloads beside the Library folders", folders: []string{"downloads"}, libs: []string{"movies", "shows"}, want: "ok"},
		{name: "library deeper down", folders: []string{"torrents"}, libs: []string{"media/movies"}, want: "ok"},
		{name: "system folders are left out", folders: []string{"downloads", "lost+found", "@eaDir"}, libs: []string{"movies"}, locked: []string{"lost+found", "@eaDir"}, want: "ok"},
		{name: "a look-only folder on another disk", folders: []string{"downloads"}, libs: []string{"movies", "!shows"}, gone: []string{"shows"}, want: "ok"},
		{name: "downloads on another disk", folders: []string{"downloads"}, libs: []string{"movies", "shows"}, gone: []string{"downloads"}, want: "no_hardlink", why: "downloads"},
		{name: "downloads link, backups do not", folders: []string{"backup", "downloads"}, libs: []string{"movies"}, gone: []string{"backup"}, want: "unknown"},
		{name: "backups link, downloads do not", folders: []string{"backup", "downloads"}, libs: []string{"movies"}, gone: []string{"downloads"}, want: "unknown"},
		{name: "downloads locked too", folders: []string{"backup", "downloads"}, libs: []string{"movies"}, locked: []string{"downloads"}, want: "unknown"},
		{name: "downloads is a link to another disk", folders: []string{"backup", "disk2/x"}, libs: []string{"movies"}, links: map[string]string{"downloads": "disk2/x"}, gone: []string{"downloads"}, want: "unknown"},
		{name: "downloads is a link to nowhere", folders: []string{"backup"}, libs: []string{"movies"}, links: map[string]string{"downloads": "nowhere"}, want: "unknown"},
		{name: "only Library folders", libs: []string{"movies", "shows"}, want: "unknown"},
		{name: "only the folder around the Library folder", libs: []string{"media/movies"}, want: "unknown"},
		{name: "too many folders", folders: many, libs: []string{"movies"}, want: "unknown"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := open(t)
			ctx := context.Background()
			top := t.TempDir()
			at := func(names []string) (out []string) {
				for _, n := range names {
					out = append(out, filepath.Join(top, filepath.FromSlash(strings.TrimPrefix(n, "!"))))
				}
				return out
			}
			libs := at(c.libs)
			for _, p := range append(at(c.folders), libs...) {
				if err := os.MkdirAll(p, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			for name, to := range c.links {
				if err := os.Symlink(at([]string{to})[0], at([]string{name})[0]); err != nil {
					t.Skip(err)
				}
			}
			for i, l := range libs {
				if _, err := AddFolder(ctx, s, FolderInput{Path: l, Kind: "movie", Label: c.libs[i], LookOnly: c.libs[i][0] == '!'}, nil, domain.System); err != nil {
					t.Fatal(err)
				}
			}
			addMappedDownloader(t, s, "transmission", []string{top})
			otherDisk(t, at(c.gone)...)
			lock(t, append(at(c.locked), top)...)
			before := map[string]int64{}
			for _, l := range libs[1:] {
				before[l] = modTime(t, l).UnixNano()
			}

			h := CheckFolder(libs[0], LinkPaths(ctx, s.Read(), libs[0], []string{top}, nil))

			if h.State != c.want {
				t.Fatalf("state %q (%s), want %q", h.State, h.Reason, c.want)
			}
			if c.want == "ok" && h.Reason != "" || c.want != "ok" && !strings.Contains(h.Reason, " "+filepath.Join(top, c.why)+" ") {
				t.Fatalf("reason %q", h.Reason)
			}
			for l, at := range before {
				if modTime(t, l).UnixNano() != at {
					t.Errorf("wrote in the other Library folder %s", l)
				}
			}
			_ = filepath.WalkDir(top, func(p string, _ fs.DirEntry, _ error) error {
				if strings.HasPrefix(filepath.Base(p), ".holyarrs-link-") {
					t.Errorf("left behind: %s", p)
				}
				return nil
			})
		})
	}
}

// One Downloader with several mapped folders needs hardlinks from one of
// them, also when that one is locked at the top.
func TestLockedFolderCountsForItsDownloader(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	root := t.TempDir()
	top, other, lib := filepath.Join(root, "data"), filepath.Join(root, "other"), filepath.Join(root, "data", "movies")
	for _, p := range []string{lib, other, filepath.Join(top, "downloads")} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	addMappedDownloader(t, s, "qbit", []string{other, top})
	otherDisk(t, other)
	lock(t, top)
	if h := CheckFolder(lib, LinkPaths(ctx, s.Read(), lib, []string{other, top}, nil)); h.State != "ok" {
		t.Fatalf("state %q (%s)", h.State, h.Reason)
	}
}

// A "copies" answer kept from before turns fine on the next full test.
func TestLockedTopHealsAnOldAnswer(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	top := t.TempDir()
	lib, dl := filepath.Join(top, "movies"), filepath.Join(top, "downloads")
	for _, p := range []string{lib, dl} {
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	addMappedDownloader(t, s, "transmission", []string{top})
	back := otherDisk(t, top)
	lf, err := AddFolder(ctx, s, FolderInput{Path: lib, Kind: "movie"}, []string{top}, domain.System)
	if err != nil || lf.Health != "no_hardlink" {
		t.Fatalf("add: %v %q", err, lf.Health)
	}
	back()
	lock(t, top)
	got, _, err := RecheckFolder(ctx, s, lf.ID, []string{top}, domain.System, false)
	if err != nil || got.Health != "ok" || got.HealthReason != "" {
		t.Fatalf("recheck: %v %q %q", err, got.Health, got.HealthReason)
	}
}
