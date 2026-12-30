package library

import (
	"context"
	"os"
	"path/filepath"
	"slices"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// maxBelow is the most folders tried in a Downloader folder.
const maxBelow = 20

// testFolders lists the folders to test hardlinks from for the Downloader
// folder p: p itself, or the folders in it when p takes no test file (often
// a share only root may write in). Which of them the downloads land in is not
// known, and each may be a mount of its own, so they stand in for p only when
// all of them link or none does. Nothing is written in a Library folder, or
// in a folder a NAS or OS keeps for itself.
func testFolders(ctx context.Context, db database.Lister, p, lib string) []string {
	self := []string{p}
	if _, tried, _ := canLink(p, lib); tried {
		return self
	}
	libs, err := database.Select[mediafiles.LibraryFolder](ctx, db, "library_folders", "")
	if err != nil {
		return self
	}
	entries, err := os.ReadDir(p)
	if err != nil {
		return self
	}
	var out []string
	links := false
	for _, e := range entries {
		sub := filepath.Join(p, e.Name())
		if NasSystemDir(e.Name()) || overlaps(sub, lib) || slices.ContainsFunc(libs, func(lf mediafiles.LibraryFolder) bool { return overlaps(sub, lf.Path) }) {
			continue
		}
		st, err := os.Stat(sub)
		if err != nil || len(out) == maxBelow {
			return self
		}
		if !st.IsDir() {
			continue
		}
		ok, tried, _ := canLink(sub, lib)
		if !tried || len(out) > 0 && ok != links {
			return self
		}
		links = ok
		out = append(out, sub)
	}
	if len(out) == 0 {
		return self
	}
	return out
}
