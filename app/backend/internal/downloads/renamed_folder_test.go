package downloads

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// renamedWorld is a grabbed download of kind k whose imports run for real.
func renamedWorld(t *testing.T, k unreadKind) unreadWorld {
	t.Helper()
	w, m := setup(t)
	id := grabbed(t, w, m)
	k.make(t, w)
	library := t.TempDir()
	w.exec(t, "UPDATE library_folders SET path = ?", library)
	w.exec(t, `INSERT INTO settings (grp, key, value, created_at, created_by, updated_at, updated_by) VALUES ('what_to_pick', 'import_size_floors', 'false', '2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}')
		ON CONFLICT (grp, key) DO UPDATE SET value = excluded.value`)
	m.SavePath, m.Now = t.TempDir(), time.Now // the import reads the real clock
	im := &importer.Importer{Store: w.s, SavePath: m.SavePath}
	m.OnFinished = func(ctx context.Context, id int64) {
		if _, err := im.Import(ctx, id, false, domain.System); err != nil {
			t.Errorf("import: %v", err)
		}
	}
	return unreadWorld{w, m, id, library}
}

// finish polls the job while it downloads from before with files, and again
// done in folder with no list, as Decypharr answers.
func (u unreadWorld) finish(t *testing.T, before, save, folder string, files ...File) {
	t.Helper()
	eng := &seedEngine{jobs: []Job{{ID: hash, Category: "holyarrs", State: StateDownloading, Detail: "downloading", Progress: 0.5,
		SavePath: before, ContentPath: before, Files: files}}}
	useEngine(u.m, eng)
	for range 2 {
		if _, err := u.m.SyncOnce(context.Background()); err != nil {
			t.Fatal(err)
		}
		j := &eng.jobs[0]
		j.State, j.Detail, j.Progress, j.SavePath, j.ContentPath, j.Files = StateFinished, "pausedUP", 1, save, folder, nil
	}
}

// stuck stores the row a version before this one left: the new folder with the
// names of the old one.
func (u unreadWorld) stuck(t *testing.T, j Job, savePath, name string, progress float64) {
	t.Helper()
	j.ID, j.Category, j.State, j.Detail, j.Progress = hash, "holyarrs", StateFinished, "pausedUP", 1
	useEngine(u.m, &seedEngine{jobs: []Job{j}})
	u.w.exec(t, "UPDATE downloads SET files_seen = ?, state = 'finished', progress = 1, save_path = ?, finished_at = '2026-01-01T00:00:00Z' WHERE id = ?",
		`[{"name":`+jsonStr(name)+`,"size":2048,"progress":`+strconv.FormatFloat(progress, 'f', -1, 64)+`}]`, savePath, u.id)
	u.w.exec(t, "UPDATE slots SET state = 'downloading', active_download_id = ? WHERE id = ?", u.id, u.w.slotID)
	u.m.OnFinished(context.Background(), u.id)
}

// retry is the try HolyArrs makes on its own every minute.
func (u unreadWorld) retry(t *testing.T) {
	t.Helper()
	if err := u.m.importAgainWith(context.Background(), u.id, domain.System, importer.RetriesOnItsOwn); err != nil {
		t.Fatal(err)
	}
}

func TestRenamedFolderImports(t *testing.T) {
	for _, k := range unreadKinds {
		for _, paired := range []bool{false, true} {
			name := k.name + map[bool]string{false: "/no pair", true: "/pair"}[paired]
			t.Run(name+"/at the finish", func(t *testing.T) {
				u, save := renamedWorld(t, k), completed(t)
				file := filepath.Join(save, k.folder, k.file)
				writeJobFile(t, file)
				if paired {
					u.addPair(t, save)
				}
				u.finish(t, save, save, filepath.Dir(file), File{Name: "magnet/" + k.file, Size: 2048, Progress: 0.5})
				u.wantImported(t, file)
			})
			t.Run(name+"/files come later", func(t *testing.T) {
				u, save := renamedWorld(t, k), completed(t)
				file := filepath.Join(save, k.folder, k.file)
				if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
					t.Fatal(err)
				}
				if paired {
					u.addPair(t, save)
				}
				u.finish(t, save, save, filepath.Dir(file), File{Name: "magnet/" + k.file, Size: 2048, Progress: 0.5})
				u.wantReason(t, importer.NotPresentYetWhy)
				writeJobFile(t, file)
				u.retry(t)
				u.wantImported(t, file)
			})
			t.Run(name+"/stuck before the update", func(t *testing.T) {
				u, save := renamedWorld(t, k), completed(t)
				file := filepath.Join(save, k.folder, k.file)
				writeJobFile(t, file)
				u.stuck(t, Job{SavePath: save, ContentPath: filepath.Dir(file)}, filepath.Dir(file), "magnet/"+k.file, 0)
				u.wantReason(t, importer.NotPresentYetWhy)
				if paired {
					u.addPair(t, save)
				}
				u.retry(t)
				u.wantImported(t, file)
			})
			// Noted part way, a file reads as switched off: Import again helps.
			t.Run(name+"/stuck part way", func(t *testing.T) {
				u, save := renamedWorld(t, k), completed(t)
				file := filepath.Join(save, k.folder, k.file)
				writeJobFile(t, file)
				u.stuck(t, Job{SavePath: save, ContentPath: filepath.Dir(file)}, filepath.Dir(file), "magnet/"+k.file, 0.5)
				if paired {
					u.addPair(t, save)
				}
				u.importAgain(t)
				u.wantImported(t, file)
			})
		}
	}
}

// The files got other names too: the card asks for a path pair, also for a
// download stuck before the update, and with the pair the files are read.
func TestRenamedFilesAskForAPathPair(t *testing.T) {
	k := unreadKinds[0]
	u, save := renamedWorld(t, k), completed(t)
	file := filepath.Join(save, k.folder, k.file)
	writeJobFile(t, file)
	u.stuck(t, Job{SavePath: save, ContentPath: filepath.Dir(file)}, filepath.Dir(file), "magnet/dune.mkv", 0)
	u.importAgain(t)
	if got := u.reason(t); !importer.NeedsPathPair(got) {
		t.Fatalf("reason %q", got)
	}
	u.addPair(t, save)
	u.importAgain(t)
	u.wantImported(t, file)
}

// A sync may take hours: every kind keeps trying on its own until the file is here.
func TestRenamedFolderWaitsForASlowSync(t *testing.T) {
	for _, k := range unreadKinds {
		t.Run(k.name, func(t *testing.T) {
			u, save := renamedWorld(t, k), completed(t)
			file := filepath.Join(save, k.folder, k.file)
			if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
				t.Fatal(err)
			}
			u.finish(t, save, save, filepath.Dir(file), File{Name: "magnet/" + k.file, Size: 2048, Progress: 0.5})
			u.w.exec(t, "UPDATE downloads SET finished_at = '2026-01-01T00:00:00Z' WHERE id = ?", u.id)
			u.retry(t)
			u.wantReason(t, importer.NotPresentYetWhy)
			writeJobFile(t, file)
			u.retry(t)
			u.wantImported(t, file)
		})
	}
}

// A Downloader that lists the files now is believed over the names noted.
func TestRenamedFilesListedByTheDownloader(t *testing.T) {
	k := unreadKinds[0]
	u, save := renamedWorld(t, k), completed(t)
	file := filepath.Join(save, k.folder, k.file)
	writeJobFile(t, file)
	u.stuck(t, Job{SavePath: save, ContentPath: filepath.Dir(file), Files: []File{{Name: k.folder + "/" + k.file, Size: 2048, Progress: 1}}},
		filepath.Dir(file), "magnet/"+k.file, 0)
	u.retry(t)
	u.wantImported(t, file)
}

// Files named in the job's own folder (Decypharr 1) are waited for, whatever
// else a slow share shows first.
func TestJobFolderNamesWaitForTheirFiles(t *testing.T) {
	k := unreadKinds[0]
	u, save := renamedWorld(t, k), completed(t)
	file := filepath.Join(save, k.folder, k.file)
	writeJobFile(t, filepath.Join(save, k.folder, "release.nfo"))
	u.finish(t, save, save, filepath.Dir(file), File{Name: k.file, Size: 2048})
	u.wantReason(t, importer.NotPresentYetWhy)
	writeJobFile(t, file)
	u.retry(t)
	u.wantImported(t, file)
}

// A half-copied file is waited for, by the size noted while it downloaded.
func TestRenamedFolderWaitsForAHalfCopiedFile(t *testing.T) {
	k := unreadKinds[0]
	u, save := renamedWorld(t, k), completed(t)
	file := filepath.Join(save, k.folder, k.file)
	writeJobFile(t, file)
	u.finish(t, save, save, filepath.Dir(file), File{Name: "magnet/" + k.file, Size: 9999999})
	u.wantReason(t, importer.CopyingWhy)
	u.retry(t)
	u.wantReason(t, importer.CopyingWhy)
}

// A torrent with no folder of its own sits in one that jobs share. Another
// job's file there, even of the same movie, is never taken as this one's.
func TestSharedFolderIsNotARenamedOne(t *testing.T) {
	u, shared := renamedWorld(t, unreadKinds[0]), t.TempDir()
	writeJobFile(t, filepath.Join(shared, "Dune.Part.Two.2024.1080p.WEB.H264-OTHER.mkv"))
	u.finish(t, "/data/incomplete", shared, shared, File{Name: "Dune.mkv", Size: 2048})
	u.addPair(t, shared)
	_ = u.m.ImportAgain(context.Background(), u.id, luis)
	if sl := u.w.slot(t); sl.State == mediafiles.SlotInLibrary {
		t.Fatal("another job's file was imported")
	}
	if d := u.w.download(t, u.id); len(d.FilesSeen) != 1 || d.FilesSeen[0].Name != "Dune.mkv" {
		t.Fatalf("list %+v", d.FilesSeen)
	}
}

// A small file or a sync's own file that comes first does not end the wait.
func TestRenamedFolderWaitsForItsVideo(t *testing.T) {
	k := unreadKinds[0]
	u, save := renamedWorld(t, k), completed(t)
	file := filepath.Join(save, k.folder, k.file)
	writeJobFile(t, filepath.Join(save, k.folder, "release.nfo"))
	u.finish(t, save, save, filepath.Dir(file), File{Name: "magnet/" + k.file, Size: 2048}, File{Name: "magnet/release.nfo", Size: 9})
	u.wantReason(t, importer.NotPresentYetWhy)
	u.retry(t)
	u.wantReason(t, importer.NotPresentYetWhy)
	writeJobFile(t, file)
	u.retry(t)
	u.wantImported(t, file)
}

// A folder HolyArrs may not enter tells nothing, so the list stays as it was.
func TestRenamedFolderItMayNotEnter(t *testing.T) {
	save := t.TempDir()
	dir := filepath.Join(save, "Movie")
	writeJobFile(t, filepath.Join(dir, "x.mkv"))
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	if _, err := os.Lstat(filepath.Join(dir, "x.mkv")); err == nil {
		t.Skip("this user may read every folder")
	}
	found, lost := inRenamedFolder([]domain.SeenFile{{Name: "m/x.mkv", Size: 5}}, Job{SavePath: save, ContentPath: dir}, domain.Downloader{Protocol: "torrent"})
	if found != nil || lost {
		t.Fatalf("found %v lost %v", found, lost)
	}
}

// Files switched off in qBittorrent keep saying so.
func TestRenamedFolderKeepsSwitchedOffFiles(t *testing.T) {
	save := t.TempDir()
	dir := filepath.Join(save, "Show")
	writeJobFile(t, filepath.Join(dir, "a.mkv"))
	found, _ := inRenamedFolder([]domain.SeenFile{{Name: "m/a.mkv", Priority: 1, Progress: 0.5}, {Name: "m/b.mkv"}},
		Job{SavePath: save, ContentPath: dir}, domain.Downloader{Protocol: "torrent"})
	if len(found) != 2 || found[0].Priority != 1 || found[1].Priority != 0 || found[1].Progress != 0 {
		t.Fatalf("found %+v", found)
	}
}

func TestInRenamedFolder(t *testing.T) {
	save := t.TempDir()
	dir := filepath.Join(save, "Show.S01")
	writeJobFile(t, filepath.Join(dir, "E01.mkv"))
	writeJobFile(t, filepath.Join(save, "secret.mkv"))
	job := Job{SavePath: save, ContentPath: dir}
	for name, c := range map[string]struct {
		job   Job
		proto string
		noted []string
		want  []string
		lost  bool
	}{
		"a pack half here keeps every file": {job, "torrent", []string{"m/E01.mkv", "m/E02.mkv"}, []string{"Show.S01/E01.mkv", "Show.S01/E02.mkv"}, false},
		"backslashes":                       {job, "torrent", []string{`m\E01.mkv`}, []string{"Show.S01/E01.mkv"}, false},
		"named in its own folder":           {job, "torrent", []string{"E01.mkv"}, []string{"Show.S01/E01.mkv"}, false},
		"slash after the paths":             {Job{SavePath: save + "/", ContentPath: dir + "/"}, "torrent", []string{"m/E01.mkv"}, []string{"Show.S01/E01.mkv"}, false},
		"other names":                       {job, "torrent", []string{"m/other.mkv"}, nil, true},
		"climbs out":                        {job, "torrent", []string{"m/../../secret.mkv"}, nil, false},
		"climbs out as it is":               {job, "torrent", []string{"../secret.mkv"}, nil, false},
		"not below the save folder":         {Job{SavePath: dir, ContentPath: dir}, "torrent", []string{"m/E01.mkv"}, nil, false},
		"folder away":                       {Job{SavePath: save, ContentPath: filepath.Join(save, "gone")}, "torrent", []string{"m/E01.mkv"}, nil, false},
		"no paths":                          {Job{}, "torrent", []string{"m/E01.mkv"}, nil, false},
		"nothing noted":                     {job, "torrent", nil, nil, false},
		"usenet":                            {job, "usenet", []string{"m/E01.mkv"}, nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			var noted []domain.SeenFile
			for _, n := range c.noted {
				noted = append(noted, domain.SeenFile{Name: n, Size: 5})
			}
			found, lost := inRenamedFolder(noted, c.job, domain.Downloader{Protocol: c.proto})
			if got := fileNames(found); !slices.Equal(got, c.want) && len(got)+len(c.want) > 0 || lost != c.lost {
				t.Fatalf("found %q lost %v", got, lost)
			}
			for _, f := range found {
				if f.Size != 5 {
					t.Fatalf("size %d", f.Size)
				}
			}
		})
	}
}
