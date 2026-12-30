package library

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
)

// The parts beside a loose video are read inside the Library folder only. A
// linked part counts when links are followed, and not otherwise.
func TestPartsBesideALooseVideo(t *testing.T) {
	top := t.TempDir()
	root := filepath.Join(top, "library")
	store := filepath.Join(top, "store")
	for _, dir := range []string{root, store} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(p string) {
		t.Helper()
		if err := os.WriteFile(p, make([]byte, 64), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, "Heat CD1.mkv"))
	write(filepath.Join(store, "Heat CD2.mkv"))
	if err := os.Symlink(filepath.Join(store, "Heat CD2.mkv"), filepath.Join(root, "Heat CD2.mkv")); err != nil {
		t.Skip("no links here:", err)
	}
	before := importer.FollowLinks
	defer func() { importer.FollowLinks = before }()
	for follow, want := range map[bool]int{true: 2, false: 0} {
		importer.FollowLinks = follow
		if n, _ := splitOnDisk(context.Background(), nil, root, "Heat CD1.mkv", "Heat CD1.mkv", 0, "Heat"); n != want {
			t.Errorf("links followed %v: %d parts, want %d", follow, n, want)
		}
	}
	if got := videosBeside(root, "../store"); len(got) != 0 {
		t.Errorf("read outside the Library folder: %v", got)
	}
}
