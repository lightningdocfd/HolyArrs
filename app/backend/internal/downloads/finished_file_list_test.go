package downloads

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
)

// Decypharr names a torrent's folder after the magnet while it downloads and
// after the real torrent once it is done, and lists no files then. The names
// noted before must not outlive that: outside the save folder and every path
// pair the card names the folder, and with a pair the real files are imported.
func TestFinishedTorrentForgetsItsEarlierFileList(t *testing.T) {
	const name = "Dune.Part.Two.2024.1080p.WEB.H264-HOLYARRS"
	for _, paired := range []bool{false, true} {
		w, m := setup(t)
		id := grabbed(t, w, m)
		save, library := completed(t), t.TempDir()
		folder := filepath.Join(save, name)
		file := filepath.Join(folder, name+".mkv")
		writeJobFile(t, file)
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
		u := unreadWorld{w, m, id, library}
		if paired {
			u.addPair(t, save)
		}
		eng := &seedEngine{jobs: []Job{{ID: hash, Category: "holyarrs", State: StateDownloading, Detail: "downloading", Progress: 0.5, SavePath: save,
			ContentPath: filepath.Join(save, "Dune.Part.Tw"), Files: []File{{Name: "Dune.Part.Tw/dune.mkv", Size: 2048}}}}}
		useEngine(m, eng)
		if _, err := m.SyncOnce(context.Background()); err != nil {
			t.Fatal(err)
		}
		if d := w.download(t, id); len(d.FilesSeen) != 1 {
			t.Fatalf("paired %v: while downloading: %+v", paired, d.FilesSeen)
		}
		// A poll without a list before the end changes nothing, moved or not.
		moved := t.TempDir()
		eng.jobs[0].SavePath, eng.jobs[0].ContentPath, eng.jobs[0].Files = moved, moved, nil
		if _, err := m.SyncOnce(context.Background()); err != nil {
			t.Fatal(err)
		}
		if d := w.download(t, id); len(d.FilesSeen) != 1 {
			t.Fatalf("paired %v: no list while downloading: %+v", paired, d.FilesSeen)
		}
		eng.jobs[0].State, eng.jobs[0].Detail, eng.jobs[0].Progress = StateFinished, "pausedUP", 1
		eng.jobs[0].SavePath, eng.jobs[0].ContentPath = save, folder
		if _, err := m.SyncOnce(context.Background()); err != nil {
			t.Fatal(err)
		}
		if !paired {
			// The folder may still be filling: only a later try gives the names up.
			u.wantReason(t, importer.NotPresentYetWhy)
			m.Now = func() time.Time { return time.Now().Add(lostWait + time.Minute) }
			u.retry(t)
			if d := w.download(t, id); len(d.FilesSeen) != 0 {
				t.Fatalf("kept the earlier names: %+v", d.FilesSeen)
			}
			if got := u.reason(t); !importer.NeedsPathPair(got) || !strings.Contains(got, save) {
				t.Fatalf("reason %q", got)
			}
			u.addPair(t, save)
			u.importAgain(t)
		}
		u.wantImported(t, file)
	}
}

// Any other finish without a list keeps the earlier one, which may be the only
// one: a client that names no folder, one that moved the torrent, a folder a
// sync has not filled yet, where the sizes tell a part copy, and Decypharr 1,
// which names the files in the job's own folder.
func TestFinishedTorrentKeepsItsFileList(t *testing.T) {
	save, empty, shared := t.TempDir(), t.TempDir(), t.TempDir() // shared has no path pair
	if err := os.MkdirAll(filepath.Join(save, "Dune"), 0o755); err != nil {
		t.Fatal(err)
	}
	job := filepath.Join(shared, "job")
	writeJobFile(t, filepath.Join(job, "Dune", "Dune.mkv"))
	for name, c := range map[string]struct{ before, after, content string }{
		"no content path":            {before: "/data/x", after: "/data/x"},
		"moved":                      {before: "/data/incomplete", after: "/data/complete"},
		"no paths at all":            {before: "/data/x"},
		"not synced yet":             {before: save + "/", after: save + "/", content: filepath.Join(save, "Dune")},
		"synced to the root":         {before: empty + "/", after: empty + "/", content: empty},
		"moved to the root, no sync": {before: "/data/incomplete", after: empty, content: empty},
		"files in the shared folder": {before: shared, after: shared, content: shared + "/"},
		"names in the job's folder":  {before: shared, after: shared, content: job},
	} {
		t.Run(name, func(t *testing.T) {
			w, m := setup(t)
			id := grabbed(t, w, m)
			w.exec(t, "UPDATE downloaders SET path_map = ?", `[{"theirs":`+jsonStr(save)+`,"ours":`+jsonStr(save)+`},{"theirs":`+jsonStr(empty)+`,"ours":`+jsonStr(empty)+`}]`)
			eng := &seedEngine{jobs: []Job{{ID: hash, Category: "holyarrs", State: StateDownloading, Detail: "downloading", Progress: 0.5,
				SavePath: c.before, ContentPath: c.content, Files: []File{{Name: "Dune/Dune.mkv", Size: 2048}}}}}
			useEngine(m, eng)
			if _, err := m.SyncOnce(context.Background()); err != nil {
				t.Fatal(err)
			}
			j := &eng.jobs[0]
			j.State, j.Detail, j.Progress, j.SavePath, j.Files = StateFinished, "pausedUP", 1, c.after, nil
			if _, err := m.SyncOnce(context.Background()); err != nil {
				t.Fatal(err)
			}
			if d := w.download(t, id); d.State != "finished" || len(d.FilesSeen) != 1 || d.FilesSeen[0].Size != 2048 {
				t.Fatalf("%s %+v", d.State, d.FilesSeen)
			}
		})
	}
}
