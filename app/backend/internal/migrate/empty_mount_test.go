package migrate

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// artistsByID answers any artist by the id asked for.
type artistsByID struct{ metadata.ArtistProvider }

func (artistsByID) Artist(_ context.Context, id string) (metadata.Artist, error) {
	return metadata.Artist{MBID: id, Name: "Artist " + id[len(id)-1:], Albums: []metadata.Album{}}, nil
}

// mountLab is an import of one title the old app has a file for (have) and one
// it only wants (want), out of the folder dir.
type mountLab struct {
	*moveLab
	kind, dir, have, want string
}

func newMountLab(t *testing.T, kind string) mountLab {
	t.Helper()
	l := newMoveLabWith(t, func(radarr, _, _ *Snapshot) {
		if kind != "movie" {
			radarr.Folders, radarr.Titles = nil, nil
			return
		}
		radarr.Titles[0].Files = []TitleFile{{Name: "The.Matrix.1999.1080p.mkv", Quality: "Bluray-1080p"}}
		radarr.Titles = append(radarr.Titles, Title{SourceID: 2, Kind: "movie", Name: "The Matrix Reloaded", Year: 2003,
			IDs: map[string]string{"tmdb": "604"}, Path: "/movies/The Matrix Reloaded (2003)", Monitored: true, ProfileID: 2})
	})
	if kind == "movie" {
		reloadedMeta(l)
		return mountLab{l, kind, l.movies, "title:movie:tmdb:603", reloaded}
	}
	dir := filepath.Join(t.TempDir(), kind)
	file := "Lab Show/Season 01/Lab.Show.S01E01.mkv"
	s := &Snapshot{Kind: Sonarr, Via: ViaAPI, Folders: []Folder{{Path: "/old"}}, Titles: []Title{
		{SourceID: 1, Kind: "show", Name: "Lab Show", IDs: map[string]string{"tvdb": "200"}, Path: "/old/Lab Show", Monitored: true,
			Files: []TitleFile{{Name: "Lab.Show.S01E01.mkv", Quality: "WEBDL-1080p"}}},
		{SourceID: 2, Kind: "show", Name: "Other Show", IDs: map[string]string{"tvdb": "201"}, Path: "/old/Other Show", Monitored: true}}}
	m := mountLab{l, kind, dir, "title:show:tvdb:200", "title:show:tvdb:201"}
	if kind == "show" {
		show := func(name, tvdb string) metadata.Show {
			return metadata.Show{Source: "tmdb", Name: name, Year: 2025, IDs: map[string]string{"tvdb": tvdb, "tmdb": "9" + tvdb}, Seasons: []metadata.Season{{Number: 1, Name: "Season 1"}},
				Episodes: []metadata.Episode{{Season: 1, Number: 1, Name: "Pilot", AirDay: "2025-01-05", ID: "tmdb-" + tvdb}}}
		}
		l.mv.Library.Shows = metadata.ShowSources{"tmdb": &manyShows{list: []metadata.Show{show("Lab Show", "200"), show("Other Show", "201")}}}
	} else {
		const a, b = "a0000000-0000-0000-0000-000000000001", "a0000000-0000-0000-0000-000000000002"
		l.mv.Library.Artists = artistsByID{}
		file = "Artist 1/Album (2001)/01 - Song.flac"
		s.Kind, s.Titles = Lidarr, []Title{
			{SourceID: 1, Kind: "artist", Name: "Artist 1", IDs: map[string]string{"musicbrainz": a}, Path: "/old/Artist 1", Monitored: true, Extra: map[string]any{"track_files": 1}},
			{SourceID: 2, Kind: "artist", Name: "Artist 2", IDs: map[string]string{"musicbrainz": b}, Path: "/old/Artist 2", Monitored: true}}
		m.have, m.want = "title:artist:mbid:"+a, "title:artist:mbid:"+b
	}
	onDiskFile(t, filepath.Join(dir, filepath.FromSlash(file)))
	s.finish()
	saved, err := Save(context.Background(), l.st, 1, s)
	if err != nil {
		t.Fatal(err)
	}
	l.snaps, l.rules = append(l.snaps, saved.ID), append(l.rules, PathRule{From: "/old", To: filepath.ToSlash(dir)})
	return m
}

func (m mountLab) addFolder(t *testing.T) {
	t.Helper()
	if _, err := library.AddFolder(context.Background(), m.st, library.FolderInput{Path: m.dir, Kind: m.kind}, nil, domain.System); err != nil {
		t.Fatal(err)
	}
}

// unmount leaves the empty, writable folder a share is mounted on; the
// returned func mounts the share again.
func unmount(t *testing.T, dir string) func() {
	t.Helper()
	share, under := dir+" share", dir+" under"
	step := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	step(os.Rename(dir, share))
	step(os.Mkdir(dir, 0o755))
	return func() {
		t.Helper()
		step(os.Rename(dir, under))
		step(os.Rename(share, dir))
	}
}

func (m mountLab) dry(t *testing.T) *Report {
	return m.mv.Run(context.Background(), 0, m.plan(t), true, domain.Actor{Kind: "user", ID: 1}, nil)
}

var mountKinds = []string{"movie", "show", "music"}

// A share that is not mounted leaves its mount point: a folder that is there,
// empty and writable. Titles added as wanted then would be downloaded again, so
// none comes over, the dry run says so first, and importing again once the share
// is back brings every title with its files. That holds for a Library folder
// that is here already and for one the import would add.
func TestImportAddsNothingToAnEmptyMountPoint(t *testing.T) {
	for _, kind := range mountKinds {
		for _, here := range []bool{true, false} {
			name := kind + " new folder"
			if here {
				name = kind + " folder here"
			}
			t.Run(name, func(t *testing.T) {
				m := newMountLab(t, kind)
				if here {
					m.addFolder(t)
				}
				mount := unmount(t, m.dir)
				check := func(stage string, rep *Report) {
					t.Helper()
					for _, key := range []string{m.have, m.want} {
						if got := lineOf(t, rep, key); got.Result != ResNotFound || !strings.Contains(got.Detail, "not mounted") {
							t.Errorf("%s %s: %s %q", stage, key, got.Result, got.Detail)
						}
					}
					if s := strings.Join(rep.Next, "\n"); !strings.Contains(s, "import again (nothing is added twice)") {
						t.Errorf("%s: nothing says to import again: %s", stage, s)
					}
				}
				check("dry", m.dry(t))
				check("move", m.move(t, Choices{}).Report)
				if n := m.count(t, "SELECT count(*) FROM titles"); n != 0 {
					t.Fatalf("%d titles added with no files", n)
				}
				if n := m.count(t, "SELECT count(*) FROM library_folders WHERE path = ?", m.dir); (n == 1) != here {
					t.Fatalf("%d Library folders, was here: %v", n, here)
				}
				if es, err := os.ReadDir(m.dir); err != nil || len(es) != 0 {
					t.Fatalf("left in the mount point: %v %v", es, err)
				}

				mount()
				rep := m.move(t, Choices{}).Report
				if got := lineOf(t, rep, m.have); got.Result != ResAdopted {
					t.Errorf("share back: %s %q", got.Result, got.Detail)
				}
				if got := lineOf(t, rep, m.want); got.Result != ResCreated {
					t.Errorf("share back, wanted title: %s %q", got.Result, got.Detail)
				}
			})
		}
	}
}

// A title the old app only wants comes over with no files when its Library
// folder is fine: one that holds other titles, and an empty one, new or here
// already, that no title of the old app has files in.
func TestImportAddsWantedTitlesToAHealthyFolder(t *testing.T) {
	for _, kind := range mountKinds {
		for _, c := range []string{"with titles", "empty and new", "empty and here"} {
			t.Run(kind+" "+c, func(t *testing.T) {
				m := newMountLab(t, kind)
				want := ResAdopted
				if c != "with titles" {
					want = ResCreated
					unmount(t, m.dir) // an empty folder
					if c == "empty and here" {
						m.addFolder(t) // a person says this empty folder is right
					} else {
						m.forgetFiles(t)
					}
				}
				// The dry run leaves artists out of a music folder it would add
				// itself; the import does not.
				if got := lineOf(t, m.dry(t), m.want); got.Result != ResCreate && (kind != "music" || c == "empty and here") {
					t.Errorf("dry: %s %q", got.Result, got.Detail)
				}
				rep := m.move(t, Choices{}).Report
				if got := lineOf(t, rep, m.want); got.Result != ResCreated {
					t.Errorf("wanted: %s %q", got.Result, got.Detail)
				}
				if got := lineOf(t, rep, m.have); got.Result != want {
					t.Errorf("other title: %s %q, want %s", got.Result, got.Detail, want)
				}
			})
		}
	}
}

// forgetFiles makes the old app have no file for any title.
func (m mountLab) forgetFiles(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	for i, id := range m.snaps {
		_, s, err := Get(ctx, m.st, id)
		if err != nil {
			t.Fatal(err)
		}
		for j := range s.Titles {
			s.Titles[j].Files = nil
			delete(s.Titles[j].Extra, "track_files")
		}
		saved, err := Save(ctx, m.st, 1, s)
		if err != nil {
			t.Fatal(err)
		}
		m.snaps[i] = saved.ID
	}
}

// A Lidarr backup does not say which artists have files, so an empty new
// folder is taken for the mount point then too.
func TestLidarrBackupAddsNothingToAnEmptyMountPoint(t *testing.T) {
	m := newMountLab(t, "music")
	m.forgetFiles(t)
	ctx := context.Background()
	last := len(m.snaps) - 1
	_, s, err := Get(ctx, m.st, m.snaps[last])
	if err != nil {
		t.Fatal(err)
	}
	s.Via = ViaBackup
	saved, err := Save(ctx, m.st, 1, s)
	if err != nil {
		t.Fatal(err)
	}
	m.snaps[last] = saved.ID
	unmount(t, m.dir)
	if got := lineOf(t, m.move(t, Choices{}).Report, m.have); got.Result != ResNotFound {
		t.Fatalf("%s %q", got.Result, got.Detail)
	}
}

// A merged movie whose 4K copy is on a share that is not mounted comes over
// without that copy: a 4K Version with no file would be downloaded again.
func TestImportLeavesA4KCopyOnAnEmptyMountPoint(t *testing.T) {
	for _, here := range []bool{true, false} {
		l, _, uhd := fourKLab(t, false)
		if here {
			mountLab{l, "movie", uhd, "", ""}.addFolder(t)
		}
		unmount(t, uhd)
		for stage, rep := range map[string]*Report{"dry": l.mv.Run(context.Background(), 0, l.plan(t), true, domain.Actor{Kind: "user", ID: 1}, nil), "move": l.move(t, Choices{}).Report} {
			if got := lineOf(t, rep, "title:movie:tmdb:603"); !strings.Contains(got.Detail, "is not mounted; once it is, add the 4K copy on the title page") {
				t.Errorf("here %v, %s: %s %q", here, stage, got.Result, got.Detail)
			}
		}
		if n := l.count(t, "SELECT count(*) FROM files WHERE state = 'present'"); n != 1 {
			t.Errorf("here %v: %d files, want the main copy's", here, n)
		}
		if n := l.count(t, "SELECT count(*) FROM versions WHERE four_k = 1"); n != 0 {
			t.Errorf("here %v: a 4K Version with no file was added", here)
		}
	}
}
