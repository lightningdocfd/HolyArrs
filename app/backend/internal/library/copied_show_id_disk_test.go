package library

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A show with a copied TMDB id never takes the folder tagged with that id: it
// is another show's. Its own folder is still found by name or its real id.
func TestCopiedShowIDTakesNoOtherFolder(t *testing.T) {
	for _, c := range []struct {
		name, dir, want string
		ids             map[string]string
	}{
		{"another show's tag", "Other (2010) {tmdb-7}", "Dark (2017)", map[string]string{"tmdb": "7", "tvdb": "7"}},
		{"another show's tag, tvmaze copy", "Other (2010) {tmdb-7}", "Dark (2017)", map[string]string{"tmdb": "7", "tvmaze": "7", "tvdb": "8"}},
		{"its own name with the copied tag", "Dark (2017) {tmdb-7}", "Dark (2017) {tmdb-7}", map[string]string{"tmdb": "7", "tvdb": "7"}},
		{"its own real id", "Anything {tvdb-7}", "Anything {tvdb-7}", map[string]string{"tmdb": "7", "tvdb": "7"}},
		{"real TMDB id", "Anything {tmdb-7}", "Anything {tmdb-7}", map[string]string{"tmdb": "7", "tvdb": "8"}},
	} {
		root := t.TempDir()
		if err := os.Mkdir(filepath.Join(root, c.dir), 0o755); err != nil {
			t.Fatal(err)
		}
		show := mediafiles.Title{Kind: "show", Name: "Dark", SourceIDs: c.ids}
		if got := FindFolder(root, "Dark (2017)", TitleFacts(&show, 2017), func(string) bool { return false }); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// Files written from a copied id, the show's only one, are removed. One that a
// person or another app wrote stays, and so does the video.
func TestWriteIDFilesRemovesCopiedOnly(t *testing.T) {
	w := newShowWorld(t)
	sh := w.addShow(t, "Dark", 2017, "Dark", 1)
	dir := filepath.Join(w.lf.Path, "Dark")
	write := func() {
		t.Helper()
		if _, err := w.svc.WriteIDFiles(context.Background(), sh.id, IDFilesBoth); err != nil {
			t.Fatal(err)
		}
	}
	w.exec(t, `UPDATE titles SET source_ids = '{"tmdb":"7"}' WHERE id = ?`, sh.id)
	write()
	if b, _ := os.ReadFile(filepath.Join(dir, plexmatchName)); !strings.Contains(string(b), "TmdbId: 7") {
		t.Fatalf("no .plexmatch to begin with: %s", b)
	}
	writeFile(t, filepath.Join(dir, showNFOName), "<tvshow><title>Mine</title></tvshow>")
	w.exec(t, `UPDATE titles SET source_ids = '{"tmdb":"7","tvmaze":"7"}' WHERE id = ?`, sh.id)
	write()
	if _, err := os.Stat(filepath.Join(dir, plexmatchName)); err == nil {
		t.Error("the .plexmatch of another show stays")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, showNFOName)); !strings.Contains(string(b), "Mine") {
		t.Error("someone's own tvshow.nfo was removed")
	}
	if !w.exists(sh.files[0].RelativePath) {
		t.Error("the video is gone")
	}
}

// A 4K copy next to the HD one keeps its own folder and label.
func TestCopiedShowIDSecondCopyFolder(t *testing.T) {
	ns, year := mediafiles.NamingDefaults(), 2017
	ns.ShowFolderPattern = "{title} ({year}) {tmdb-{tmdb}}"
	show := mediafiles.Title{Kind: "show", Name: "Dark", Year: &year, SourceIDs: map[string]string{"tmdb": "7", "tvdb": "7"}}
	for v, want := range map[*mediafiles.Version]string{
		{IsMain: true, Label: "Main", FolderName: "Dark"}: "Dark (2017)", {Label: "4K", FolderName: "Dark [4K]"}: "Dark (2017) [4K]",
	} {
		if got := wantShowFolder(ns, show, *v); got != want {
			t.Errorf("%s: %q, want %q", v.Label, got, want)
		}
	}
}
