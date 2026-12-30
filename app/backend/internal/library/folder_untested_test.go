package library

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// otherDisk makes a hardlink from any of the folders fail as one across
// disks does. The returned func makes them link again.
func otherDisk(t *testing.T, folders ...string) func() {
	t.Helper()
	was := linkFile
	linkFile = func(from, to string) error {
		for _, f := range folders {
			if strings.HasPrefix(from, f+string(filepath.Separator)) {
				return &os.LinkError{Op: "link", Old: from, New: to, Err: syscall.EXDEV}
			}
		}
		return was(from, to)
	}
	back := func() { linkFile = was }
	t.Cleanup(back)
	return back
}

// noProbe is a Downloader folder no probe file can be made in, also not by
// root: it is a file.
func noProbe(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "downloads")
	if err := os.WriteFile(p, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// Imports are only called copies when a hardlink was tried and failed. When
// the test could not run, the folder says it was not checked, and why.
func TestCheckFolderTellsUntestedFromCopied(t *testing.T) {
	lib, same, other, untested := t.TempDir(), t.TempDir(), t.TempDir(), noProbe(t)
	otherDisk(t, other)
	gone := filepath.Join(t.TempDir(), "gone")
	for _, c := range []struct {
		name  string
		paths []string
		want  string
		why   []string
	}{
		{"no path pair", nil, "ok", nil},
		{"same disk", []string{same}, "ok", nil},
		{"another disk", []string{other}, "no_hardlink", []string{"no hardlinks from " + other}},
		{"no probe file", []string{untested}, "unknown", []string{"cannot write in the Downloader folder " + untested}},
		{"folder not there", []string{gone}, "unknown", []string{"cannot write in the Downloader folder " + gone}},
		{"one links, one untested", []string{same, untested}, "unknown", []string{untested}},
		{"a copy after an untested one", []string{untested, other}, "no_hardlink", []string{untested, other}},
		{"a copy before an untested one", []string{other, untested}, "no_hardlink", []string{untested, other}},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := CheckFolder(lib, c.paths)
			if h.State != c.want || !h.Usable() {
				t.Fatalf("state %q (%s), usable %v; want %q, usable", h.State, h.Reason, h.Usable(), c.want)
			}
			if (len(c.why) == 0) != (h.Reason == "") {
				t.Fatalf("reason %q", h.Reason)
			}
			for _, w := range c.why {
				if !strings.Contains(h.Reason, w) {
					t.Fatalf("reason %q does not say %q", h.Reason, w)
				}
			}
		})
	}
}

// A folder that could not be checked can be added, keeps that answer over a
// timed run like the other working states, and is tested again on request.
func TestUntestedFolderIsKeptUntilTestedAgain(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	lib, dl := t.TempDir(), noProbe(t)
	lf, err := AddFolder(ctx, s, FolderInput{Path: lib, Kind: "movie"}, []string{dl}, domain.System)
	if err != nil || lf.Health != "unknown" || lf.HealthReason == "" {
		t.Fatalf("add: %v %q %q", err, lf.Health, lf.HealthReason)
	}
	if markerFiles(t, lib) != 1 {
		t.Fatal("the folder got no drive marker")
	}
	if err := os.Remove(dl); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dl, 0o750); err != nil {
		t.Fatal(err)
	}
	got, changed, err := RecheckFolder(ctx, s, lf.ID, []string{dl}, domain.System, true)
	if err != nil || changed || got.Health != "unknown" {
		t.Fatalf("timed run: %v changed %v %q", err, changed, got.Health)
	}
	got, _, err = RecheckFolder(ctx, s, lf.ID, []string{dl}, domain.System, false)
	if err != nil || got.Health != "ok" || got.HealthReason != "" {
		t.Fatalf("full test: %v %q %q", err, got.Health, got.HealthReason)
	}
}
