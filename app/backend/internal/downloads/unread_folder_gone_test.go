package downloads

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// The Downloader cleared its history before the path pair was added. Import
// again still finds the job's own folder and imports it, whichever row an old
// or new version stored, and also when it was pressed before the pair was there.
func TestImportAgainAfterTheHistoryIsCleared(t *testing.T) {
	for _, k := range unreadKinds {
		for name, row := range map[string]func(u unreadWorld, done string){
			"as stored now":     func(unreadWorld, string) {},
			"the shared folder": func(u unreadWorld, done string) { u.w.exec(t, "UPDATE downloads SET save_path = ?", done) },
			"a folder as one file": func(u unreadWorld, done string) {
				u.w.exec(t, "UPDATE downloads SET files_seen = ?, save_path = ?", `[{"name":"`+k.folder+`","size":2048,"progress":1}]`, done)
			},
		} {
			for _, adapter := range []string{"nzbget", "sabnzbd"} {
				t.Run(k.name+"/"+name+"/"+adapter, func(t *testing.T) {
					done := completed(t)
					dir := filepath.Join(done, k.folder)
					writeJobFile(t, filepath.Join(dir, k.file))
					writeJobFile(t, filepath.Join(done, "Another.Job", "other"+filepath.Ext(k.file)))
					j := nzbgetDone(dir, k.folder)
					if adapter == "sabnzbd" {
						j = sabDone(dir, k.folder)
					}
					u := unreadJob(t, k, t.TempDir(), adapter, j)
					u.w.exec(t, "UPDATE releases SET name = ?", k.folder)
					row(u, done)
					useEngine(u.m, goneEngine{})
					u.importAgain(t)
					u.wantReason(t, unreadLine(done))
					u.addPair(t, done)
					u.importAgain(t)
					u.wantImported(t, filepath.Join(dir, k.file))
					for _, f := range u.w.download(t, u.id).FilesSeen {
						if strings.Contains(f.Name, "Another.Job") {
							t.Fatalf("read another job's file: %s", f.Name)
						}
					}
				})
			}
		}
	}
}

// With the job gone and no folder named like its Release, nothing is read: the
// stored folder may be the one every job shares.
func TestImportAgainNeverReadsTheSharedFolder(t *testing.T) {
	k := unreadKinds[0]
	done := completed(t)
	dir := filepath.Join(done, k.folder)
	writeJobFile(t, filepath.Join(dir, k.file))
	u := unreadJob(t, k, t.TempDir(), "sabnzbd", sabDone(dir, k.folder))
	u.w.exec(t, "UPDATE releases SET name = ?", k.folder)
	u.w.exec(t, "UPDATE downloads SET save_path = ?", done)
	if err := os.Rename(dir, filepath.Join(done, "Another.Movie.2024.1080p")); err != nil {
		t.Fatal(err)
	}
	useEngine(u.m, goneEngine{})
	u.addPair(t, done)
	u.importAgain(t)
	if d := u.w.download(t, u.id); len(d.FilesSeen) != 0 {
		t.Fatalf("files %v", d.FilesSeen)
	}
	u.reason(t)
}

// An unread job keeps its own folder, not the one all jobs share: the old-app
// API hands that path to other tools.
func TestUnreadJobKeepsItsOwnFolder(t *testing.T) {
	done := completed(t)
	for _, k := range unreadKinds {
		dir := filepath.Join(done, k.folder)
		writeJobFile(t, filepath.Join(dir, k.file))
		for _, j := range []Job{nzbgetDone(dir, k.folder), sabDone(dir, k.folder)} {
			if save, files := readFinished(j, []domain.PathMap{}, t.TempDir()); save != dir || len(files) != 0 {
				t.Errorf("%s: saved in %q, want %q, files %v", k.name, save, dir, files)
			}
		}
	}
}

type offlineEngine struct{ Engine }

// A card an old version left says that no file matched, or that the source is
// no file. Saving the pair imports it too, with nobody pressing Import again.
func TestSavingAPathPairImportsOldCards(t *testing.T) {
	noMatch := map[string]string{
		"movie": "no file in the download matched this movie; match the files by hand",
		"show":  "no file in the download matched an episode; match the files by hand",
		"music": "no file in the download matched a track; match the files by hand",
	}
	for _, k := range unreadKinds {
		for name, asFile := range map[string]bool{"no list": false, "a folder as one file": true} {
			t.Run(k.name+"/"+name, func(t *testing.T) {
				done := completed(t)
				dir := filepath.Join(done, k.folder)
				writeJobFile(t, filepath.Join(dir, k.file))
				u := unreadJob(t, k, t.TempDir(), "nzbget", nzbgetDone(dir, k.folder))
				u.w.exec(t, "UPDATE slots SET last_reason = ?", noMatch[k.name])
				if asFile {
					u.w.exec(t, "UPDATE downloads SET files_seen = ?, save_path = ?", `[{"name":"`+k.folder+`","size":2048,"progress":1}]`, done)
				}
				u.savePair(t, done)
				u.waitImported(t, filepath.Join(dir, k.file))
			})
		}
	}
}

// savePair saves folder as the Downloader's path pair, as Settings does.
func (u unreadWorld) savePair(t *testing.T, folder string) {
	t.Helper()
	srv := webRig(t, &Web{Store: u.w.s, Metadata: metadata.Lab(), Downloads: u.m})
	do(t, "PUT", srv.URL+"/api/v1/downloaders/"+itoa(u.w.download(t, u.id).DownloaderID), body(map[string]any{"name": "Paired",
		"path_map": []map[string]string{{"theirs": folder, "ours": folder}}}), 200)
}

func (offlineEngine) Get(context.Context, string) (Job, error) {
	return Job{}, errors.New("i/o timeout")
}

// A Downloader that only does not answer may be filling the folder again:
// nothing is read or stored until it says the job is done or gone.
func TestImportAgainReadsNothingWhileTheDownloaderIsAway(t *testing.T) {
	for _, k := range unreadKinds {
		for name, seen := range map[string]string{"no list": "[]", "a folder as one file": `[{"name":"` + k.folder + `","size":2048,"progress":1}]`} {
			t.Run(k.name+"/"+name, func(t *testing.T) {
				done := completed(t)
				dir := filepath.Join(done, k.folder)
				writeJobFile(t, filepath.Join(dir, k.file))
				u := unreadJob(t, k, t.TempDir(), "nzbget", nzbgetDone(dir, k.folder))
				u.w.exec(t, "UPDATE releases SET name = ?", k.folder)
				u.w.exec(t, "UPDATE downloads SET files_seen = ?, save_path = ?", seen, done)
				before := u.w.download(t, u.id)
				useEngine(u.m, offlineEngine{})
				u.addPair(t, done)
				card := u.w.slot(t)
				if err := u.m.ImportAgain(context.Background(), u.id, luis); !errors.Is(err, errNoAnswer) {
					t.Fatalf("error %v", err)
				}
				// The card still names the folder, and raised no new alert.
				if now := u.w.slot(t); *now.LastReason != *card.LastReason || now.UpdatedAt != card.UpdatedAt {
					t.Fatalf("the card changed to %q", *now.LastReason)
				}
				if d := u.w.download(t, u.id); len(d.FilesSeen) != len(before.FilesSeen) || d.SavePath != before.SavePath {
					t.Fatalf("stored %q %v", d.SavePath, d.FilesSeen)
				}
				// It answers again. A press while the one before still ends does nothing.
				for end := time.Now().Add(10 * time.Second); u.m.Rereading(u.id) && time.Now().Before(end); {
					time.Sleep(5 * time.Millisecond)
				}
				useEngine(u.m, &jobEngine{job: nzbgetDone(dir, k.folder)})
				u.importAgain(t)
				u.wantImported(t, filepath.Join(dir, k.file))
			})
		}
	}
}

// Import again while the drive is away keeps the job's own folder.
func TestImportAgainKeepsTheFolderWhileTheDriveIsAway(t *testing.T) {
	k := unreadKinds[0]
	done := completed(t)
	dir := filepath.Join(done, "A name of its own")
	writeJobFile(t, filepath.Join(dir, k.file))
	u := unreadJob(t, k, t.TempDir(), "sabnzbd", sabDone(dir, k.folder))
	if err := os.Rename(done, done+".away"); err != nil {
		t.Fatal(err)
	}
	u.importAgain(t)
	if d := u.w.download(t, u.id); d.SavePath != dir {
		t.Fatalf("saved in %q, want %q", d.SavePath, dir)
	}
}

// waitImported is wantImported for an import that runs in the background.
func (u unreadWorld) waitImported(t *testing.T, src string) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end) && u.w.slot(t).State != mediafiles.SlotInLibrary; {
		time.Sleep(50 * time.Millisecond)
	}
	u.wantImported(t, src)
}

// Saving a path pair imports what waited for it, with nobody pressing Import
// again; a pair for another folder leaves the card as it was.
func TestSavingAPathPairImportsWhatWaited(t *testing.T) {
	for _, k := range unreadKinds {
		t.Run(k.name, func(t *testing.T) {
			done := completed(t)
			dir := filepath.Join(done, k.folder)
			writeJobFile(t, filepath.Join(dir, k.file))
			u := unreadJob(t, k, t.TempDir(), "nzbget", nzbgetDone(dir, k.folder))
			u.wantReason(t, unreadLine(done))
			since := u.w.slot(t).UpdatedAt
			u.savePair(t, t.TempDir())
			time.Sleep(time.Second)
			// Not tried at all: the same line and the same time, so no new alert.
			u.wantReason(t, unreadLine(done))
			if u.w.slot(t).UpdatedAt != since {
				t.Fatal("a download the pair does not cover was tried again")
			}
			u.savePair(t, done)
			u.waitImported(t, filepath.Join(dir, k.file))
		})
	}
}

// A source that is no file may be a link that is not followed, which another
// import refuses again: a person's search goes on instead of retrying it.
func TestSearchGoesOnWhenTheSourceIsNoFile(t *testing.T) {
	k := unreadKinds[0]
	done := completed(t)
	dir := filepath.Join(done, k.folder)
	writeJobFile(t, filepath.Join(dir, k.file))
	u := unreadJob(t, k, t.TempDir(), "sabnzbd", sabDone(dir, k.folder))
	ask := func() bool { return u.m.RetryImportFirst(context.Background(), []int64{u.w.slotID}, luis)[u.w.slotID] }
	u.w.exec(t, "UPDATE slots SET last_reason = 'the file could not be placed: the source is not a plain file (a symlink or something else)'")
	if ask() {
		t.Error("the search stopped for an import that fails again")
	}
	u.w.exec(t, "UPDATE slots SET last_reason = 'no file in the download matched this movie; match the files by hand'")
	if !ask() {
		t.Error("an import that may work now was not tried first")
	}
}

// A download held for Review stays held when a path pair is saved, also with
// no file list or a folder listed as a file.
func TestSavingAPathPairLeavesAHeldDownload(t *testing.T) {
	k := unreadKinds[0]
	for name, seen := range map[string]string{"no list": "[]", "a folder as one file": `[{"name":"` + k.folder + `","size":2048,"progress":1}]`,
		"its files": `[{"name":"` + k.folder + "/" + k.file + `","size":2048,"progress":1}]`} {
		t.Run(name, func(t *testing.T) {
			done := completed(t)
			dir := filepath.Join(done, k.folder)
			writeJobFile(t, filepath.Join(dir, k.file))
			u := unreadJob(t, k, t.TempDir(), "nzbget", nzbgetDone(dir, k.folder))
			held := importer.ReviewHeldPrefix + ": checker: HOLYARRS_SAVE_PATH is not set"
			u.w.exec(t, "UPDATE slots SET last_reason = ?", held)
			u.w.exec(t, "UPDATE downloads SET files_seen = ?, save_path = ?", seen, done)
			since := u.w.slot(t).UpdatedAt
			u.savePair(t, done)
			time.Sleep(time.Second)
			u.wantReason(t, held)
			if u.w.slot(t).UpdatedAt != since {
				t.Fatal("the held download was tried again")
			}
		})
	}
}

// One held episode holds its whole pack: the others are not let in without
// the check either.
func TestSavingAPathPairLeavesAPackWithAHeldEpisode(t *testing.T) {
	for _, hold := range []bool{true, false} {
		w, m, id, ids := packWorld(t)
		done := t.TempDir()
		w.exec(t, "UPDATE downloads SET state = 'finished', progress = 1, files_seen = '[]', save_path = ? WHERE id = ?", done, id)
		w.exec(t, "UPDATE downloaders SET path_map = ?", `[{"theirs":"`+filepath.ToSlash(done)+`","ours":"`+filepath.ToSlash(done)+`"}]`)
		for i, sid := range ids {
			reason := unreadLine(done)
			if hold && i == 0 {
				reason = importer.ReviewHeldPrefix + ": checker: look at this"
			}
			w.exec(t, "UPDATE slots SET state = 'needs_a_decision', last_reason = ?, active_download_id = ? WHERE id = ?", reason, id, sid)
		}
		useEngine(m, goneEngine{})
		m.importUnreadAgain(context.Background(), w.download(t, id).DownloaderID, luis)
		time.Sleep(time.Second)
		for _, s := range slotStates(t, w, ids) {
			if left := s == string(mediafiles.SlotNeedsADecision); left != hold {
				t.Fatalf("held %v: slot %s", hold, s)
			}
		}
	}
}

// A search on one episode of a pack asks for its import again and leaves the
// episode a plugin held where it is: only its own button lets it in.
func TestSearchLeavesAHeldEpisodeOfThePack(t *testing.T) {
	w, m, id, ids := packWorld(t)
	w.exec(t, "UPDATE downloads SET state = 'finished', progress = 1 WHERE id = ?", id)
	for i, sid := range ids {
		reason := importer.SlowReadWhy
		if i == 1 {
			reason = importer.ReviewHeldPrefix + ": checker: look at this"
		}
		w.exec(t, "UPDATE slots SET state = 'needs_a_decision', last_reason = ?, active_download_id = ? WHERE id = ?", reason, id, sid)
	}
	asked := false
	m.QueueImport = func(context.Context, int64) error { asked = true; return nil }
	if got := m.RetryImportFirst(context.Background(), []int64{ids[0]}, luis); !got[ids[0]] || !asked {
		t.Fatalf("the import was not asked again: %v", got)
	}
	for i, s := range slotStates(t, w, ids) {
		if left := s == string(mediafiles.SlotNeedsADecision); left != (i == 1) {
			t.Fatalf("episode %d is %s", i+1, s)
		}
	}
}
