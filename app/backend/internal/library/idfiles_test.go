package library

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A movie folder gets a movie.nfo holding its ids and its TMDB address,
// written once, and never over an NFO someone else wrote.
func TestWriteIDFilesMovie(t *testing.T) {
	svc, _, lf, id := renameWorld(t)
	ctx := context.Background()
	putFile(t, svc.Store, lf, id, "Dune - Part Two (2024)/Dune - Part Two (2024).mkv", "Dune.Part.Two.2024.1080p.BluRay-HOLYARRS", "imported")
	dir := filepath.Join(lf.Path, "Dune - Part Two (2024)")
	n, err := svc.WriteIDFiles(ctx, id, IDFilesBoth)
	if err != nil || n != 1 {
		t.Fatalf("wrote %d: %v", n, err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, movieNFOName))
	for _, want := range []string{`<uniqueid type="tmdb" default="true">693134</uniqueid>`, "<movie>", "https://www.themoviedb.org/movie/693134"} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("movie.nfo lacks %q:\n%s", want, b)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, plexmatchName)); err == nil {
		t.Fatal("a movie got a .plexmatch")
	}
	if n, _ := svc.WriteIDFiles(ctx, id, IDFilesBoth); n != 0 {
		t.Fatalf("an unchanged file was written again (%d)", n)
	}
	writeFile(t, filepath.Join(dir, movieNFOName), "<movie><title>Mine</title></movie>")
	if n, _ := svc.WriteIDFiles(ctx, id, IDFilesNFO); n != 0 {
		t.Fatal("someone else's movie.nfo was replaced")
	}
	removeIDFiles(dir)
	if b, _ := os.ReadFile(filepath.Join(dir, movieNFOName)); string(b) != "<movie><title>Mine</title></movie>" {
		t.Fatal("someone else's movie.nfo was removed")
	}
}

// A show's .plexmatch replaces the one Sonarr left, but not one marked as
// a person's own; its tvshow.nfo marks TheTVDB's id the default.
func TestIDFilesShow(t *testing.T) {
	year := 2005
	show := mediafiles.Title{Kind: "show", Name: "The Office", Year: &year, SourceIDs: map[string]string{"tvdb": "73244", "tmdb": "2316", "imdb": "tt0386676"}}
	files := idFilesFor(show, IDFilesBoth)
	pm := string(files[plexmatchName])
	for _, want := range []string{"TmdbId: 2316\n", "ImdbId: tt0386676\n", "TvdbId: 73244\n", "Title: The Office\n", "Year: 2005\n"} {
		if !strings.Contains(pm, want) {
			t.Fatalf(".plexmatch lacks %q:\n%s", want, pm)
		}
	}
	if nfo := string(files[showNFOName]); !strings.Contains(nfo, `<uniqueid type="tvdb" default="true">73244</uniqueid>`) || strings.Contains(nfo, "<title>") {
		t.Fatalf("tvshow.nfo:\n%s", nfo)
	}
	if got := idFilesFor(show, IDFilesPlex); len(got) != 1 || got[plexmatchName] == nil {
		t.Fatalf("plex only wrote %v", got)
	}
	dir := t.TempDir()
	p := filepath.Join(dir, plexmatchName)
	writeFile(t, p, "Title: The Office (UK)\nTvdbId: 78107\nEpisode: S01E01: Season 01/old name.mkv\n")
	if ok, err := writeIDFile(p, files[plexmatchName]); !ok || err != nil {
		t.Fatalf("Sonarr's .plexmatch was kept: %v", err)
	}
	removeIDFiles(dir)
	writeFile(t, p, "# holyarrs: off\nTvdbId: 1\n")
	if ok, _ := writeIDFile(p, files[plexmatchName]); ok {
		t.Fatal("a .plexmatch marked as someone's own was replaced")
	}
	// A hand-written one whose episode lines name real files stays.
	writeFile(t, filepath.Join(dir, "Season 02", "a.mkv"), "x")
	writeFile(t, p, "TvdbId: 73244\nep: S02E01-E02: Season 02/a.mkv\n")
	if ok, _ := writeIDFile(p, files[plexmatchName]); ok {
		t.Fatal("a hand-written .plexmatch naming real files was replaced")
	}
	writeFile(t, p, "TvdbId: 73244\nEpisode: S02E01: ../../outside.mkv\nEpisode: S02E02: Season 02/gone.mkv\n")
	if ok, _ := writeIDFile(p, files[plexmatchName]); !ok {
		t.Fatal("a .plexmatch naming only missing files was kept")
	}
	if got := idFilesFor(mediafiles.Title{Kind: "show", Name: "No ids"}, IDFilesBoth); got != nil {
		t.Fatalf("a show with no id got %v", got)
	}
}

func TestFileRulesIDFiles(t *testing.T) {
	r := importer.DefaultFileRules()
	if r.IDFiles != IDFilesOff {
		t.Fatalf("default %q", r.IDFiles)
	}
	r.IDFiles = "kodi"
	if r.Validate() == nil {
		t.Fatal("an unknown id_files was taken")
	}
}

// A copied TMDB id would match the folder to another show, so neither file
// has it, and a file written with it before is corrected. A movie keeps its id.
func TestIDFilesCopiedID(t *testing.T) {
	for _, ids := range []map[string]string{{"tmdb": "7", "tvdb": "7", "imdb": "tt1"}, {"tmdb": "7", "tvmaze": "7", "tvdb": "8"}} {
		files := idFilesFor(mediafiles.Title{Kind: "show", Name: "Dark", SourceIDs: ids}, IDFilesBoth)
		pm, nfo := string(files[plexmatchName]), string(files[showNFOName])
		if strings.Contains(pm, "TmdbId") || !strings.Contains(pm, "TvdbId: "+ids["tvdb"]+"\n") {
			t.Errorf("%v .plexmatch:\n%s", ids, pm)
		}
		if strings.Contains(nfo, "tmdb") || strings.Contains(nfo, "themoviedb") || !strings.Contains(nfo, "thetvdb.com/?tab=series&id="+ids["tvdb"]) {
			t.Errorf("%v tvshow.nfo:\n%s", ids, nfo)
		}
		old := []byte("# " + idFileMark + " from its ids.\nTmdbId: 7\n")
		p := filepath.Join(t.TempDir(), plexmatchName)
		writeFile(t, p, string(old))
		if ok, err := writeIDFile(p, files[plexmatchName]); !ok || err != nil {
			t.Errorf("%v: the wrong file stays: %v", ids, err)
		}
	}
	movie := idFilesFor(mediafiles.Title{Kind: "movie", Name: "Dark", SourceIDs: map[string]string{"tmdb": "7", "tvdb": "7"}}, IDFilesNFO)
	if !strings.Contains(string(movie[movieNFOName]), "themoviedb.org/movie/7") {
		t.Errorf("movie.nfo:\n%s", movie[movieNFOName])
	}
}

// A file HolyArrs wrote is the person's own once it has the line its first
// comment names: neither written over nor removed.
func TestIDFilesTurnedOff(t *testing.T) {
	body := idFilesFor(mediafiles.Title{Kind: "show", Name: "Dark", SourceIDs: map[string]string{"tvdb": "8"}}, IDFilesPlex)[plexmatchName]
	dir := t.TempDir()
	p := filepath.Join(dir, plexmatchName)
	for _, off := range []string{"# holyarrs: off", "#HolyArrs: OFF\r"} {
		kept := string(body) + off + "\nTvdbId: 9\n"
		writeFile(t, p, kept)
		if ok, err := writeIDFile(p, body); ok || err != nil {
			t.Errorf("%q: written over (%v)", off, err)
		}
		removeIDFiles(dir)
		if b, _ := os.ReadFile(p); string(b) != kept {
			t.Errorf("%q: now %q", off, b)
		}
	}
	writeFile(t, p, string(body))
	removeIDFiles(dir)
	if _, err := os.Stat(p); err == nil {
		t.Error("HolyArrs' own file stays")
	}
}
