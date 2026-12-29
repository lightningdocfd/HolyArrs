package downloads

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// usenetClient is a stand-in for a SABnzbd Downloader. With deletesAnyway set
// it deletes a job's files also when told to keep them, as Decypharr does.
type usenetClient struct {
	*diskEngine
	deletesAnyway, down bool
	asked               int
}

func (c *usenetClient) Get(ctx context.Context, id string) (Job, error) {
	c.asked++
	if c.down {
		return Job{}, errors.New("connection refused")
	}
	return c.diskEngine.Get(ctx, id)
}

func (c *usenetClient) Remove(ctx context.Context, id string, files bool) error {
	return c.diskEngine.Remove(ctx, id, files || c.deletesAnyway)
}

// linkedUsenet is linkedOnDisk on a Usenet Downloader. Without pair the path
// pair that placed the link was taken away since.
func linkedUsenet(t *testing.T, pair, deletesAnyway bool) (*world, *Manager, int64, *usenetClient, string) {
	t.Helper()
	w, m, id, disk, dlFile, libFile := linkedOnDisk(t)
	maps := `[]`
	if pair {
		dir := filepath.Dir(filepath.Dir(dlFile))
		b, err := json.Marshal([]domain.PathMap{{Theirs: dir, Ours: dir, Link: true}})
		if err != nil {
			t.Fatal(err)
		}
		maps = string(b)
	}
	w.exec(t, `UPDATE downloaders SET protocol = 'usenet', adapter = 'sabnzbd', clear_finished = 1, after_import = 'leave', path_map = ?`, maps)
	w.exec(t, `UPDATE downloads SET state = 'finished'`)
	c := &usenetClient{diskEngine: disk, deletesAnyway: deletesAnyway}
	useEngine(m, c)
	return w, m, id, c, libFile
}

func removalWaits(t *testing.T, w *world, id int64) bool {
	t.Helper()
	var pending sql.NullInt64
	if err := w.s.Read().QueryRow("SELECT removal_pending FROM downloads WHERE id = ?", id).Scan(&pending); err != nil {
		t.Fatal(err)
	}
	return pending.Valid
}

// asksAgain says a removal or a clear is still to be tried.
func asksAgain(t *testing.T, w *world, id int64) bool {
	t.Helper()
	var clear sql.NullString
	if err := w.s.Read().QueryRow("SELECT clear_retry_at FROM downloads WHERE id = ?", id).Scan(&clear); err != nil {
		t.Fatal(err)
	}
	return clear.Valid || removalWaits(t, w, id)
}

type wayOut struct {
	name string
	do   func(t *testing.T, w *world, m *Manager, id int64)
}

// waysOut are all the ways HolyArrs takes a Usenet job out of its Downloader.
func waysOut() []wayOut {
	ctx := context.Background()
	remove := func(state string, c RemoveChoice) func(*testing.T, *world, *Manager, int64) {
		return func(t *testing.T, w *world, m *Manager, id int64) {
			w.exec(t, `UPDATE downloads SET state = ?`, state)
			if err := m.Remove(ctx, id, c, luis, "luis"); err != nil {
				t.Fatal(err)
			}
		}
	}
	waiting := func(pending int) func(*testing.T, *world, *Manager, int64) {
		return func(t *testing.T, w *world, m *Manager, _ int64) {
			w.exec(t, `UPDATE downloads SET state = 'cleaned', removal_pending = ?`, pending)
			m.retryRemovals(ctx)
		}
	}
	return []wayOut{
		{"by hand with files", remove("finished", RemoveChoice{DeleteFiles: true})},
		{"by hand without files", remove("finished", RemoveChoice{})},
		{"running, with files", remove("downloading", RemoveChoice{DeleteFiles: true})},
		{"running, search again", remove("downloading", RemoveChoice{TurnDown: true, SearchAgain: true})},
		{"failed row", remove("failed", RemoveChoice{DeleteFiles: true})},
		{"later try without files", waiting(0)},
		{"later try with files", waiting(1)},
		{"later try, check first", waiting(removalCheckLater)},
		{"marked failed", func(t *testing.T, w *world, m *Manager, id int64) {
			w.exec(t, `UPDATE downloads SET state = 'downloading'`)
			if err := m.MarkFailed(ctx, id, luis, "luis"); err != nil {
				t.Fatal(err)
			}
		}},
		{"refused import", func(t *testing.T, w *world, m *Manager, id int64) {
			w.exec(t, `INSERT INTO imports (state, plan, result, from_path, kind, mode, created_at, created_by, updated_at, updated_by)
				SELECT 'done', plan, result, from_path, kind, mode, created_at, created_by, updated_at, updated_by FROM imports`)
			w.exec(t, `UPDATE imports SET state = 'rejected', result = '[]' WHERE download_id = ?`, id)
			if err := m.Discard(ctx, id); err != nil && err.Error() != cantReadFolders {
				t.Fatal(err)
			}
		}},
		{"clear finished", func(t *testing.T, w *world, m *Manager, id int64) {
			w.exec(t, `UPDATE slots SET active_download_id = NULL`)
			m.ClearFinished(ctx, id)
		}},
	}
}

// A Usenet job a Library file is a link into stays in its Downloader on every
// way out, since the files may go with it whatever is asked. HolyArrs does
// not ask again, and History says why.
func TestLinkedUsenetJobStays(t *testing.T) {
	for _, pair := range []bool{true, false} {
		for _, deletesAnyway := range []bool{true, false} {
			for _, way := range waysOut() {
				t.Run(fmt.Sprintf("pair %v, deletes anyway %v, %s", pair, deletesAnyway, way.name), func(t *testing.T) {
					w, m, id, c, libFile := linkedUsenet(t, pair, deletesAnyway)
					way.do(t, w, m, id)
					stillThere(t, libFile, way.name)
					if len(c.removed) != 0 {
						t.Fatalf("removed %v", c.removed)
					}
					if pair && way.name == "clear finished" {
						return // never cleared with such a pair, so nothing to say
					}
					if got := lastSummary(t, w, "download_changed", id); !strings.HasPrefix(got, "Left in ") || !strings.HasSuffix(got, " with its files: a Library file is a link to them") {
						t.Fatalf("History %q", got)
					}
					if removalWaits(t, w, id) {
						t.Fatal("still asked again")
					}
				})
			}
		}
	}
}

// Once a better copy took the link's place, the same ways out remove the job.
func TestUnlinkedUsenetJobGoes(t *testing.T) {
	for _, way := range waysOut() {
		t.Run(way.name, func(t *testing.T) {
			w, m, id, c, libFile := linkedUsenet(t, false, true)
			if err := os.Remove(libFile); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(libFile, []byte("the movie"), 0o644); err != nil {
				t.Fatal(err)
			}
			way.do(t, w, m, id)
			if len(c.removed) != 1 {
				t.Fatalf("removed %v", c.removed)
			}
			stillThere(t, libFile, way.name)
		})
	}
}

// A Library without any link costs no question to the Downloader and changes
// nothing about what it is asked.
func TestUsenetWithoutLinksIsRemovedAsBefore(t *testing.T) {
	for _, files := range []bool{true, false} {
		w, m, id, c, _ := linkedUsenet(t, false, false)
		w.exec(t, `UPDATE imports SET result = '[{"outcome":"placed","placed_by":"copy"}]'`)
		w.exec(t, `UPDATE downloads SET state = 'downloading'`)
		if err := m.Remove(context.Background(), id, RemoveChoice{DeleteFiles: files}, luis, "luis"); err != nil {
			t.Fatal(err)
		}
		want := hash + "|" + map[bool]string{true: "files", false: "keep"}[files]
		if len(c.removed) != 1 || c.removed[0] != want || c.asked != 0 {
			t.Fatalf("removed %v, want %s; asked %d times", c.removed, want, c.asked)
		}
	}
}

// While the Library's drive is away the link can't be seen, so the job stays.
// A removal by hand and a clear wait for the drive, and then find the link.
func TestLinkedUsenetJobStaysWhileTheLibraryIsAway(t *testing.T) {
	for _, way := range waysOut() {
		t.Run(way.name, func(t *testing.T) {
			w, m, id, c, libFile := linkedUsenet(t, false, true)
			lib := filepath.Dir(filepath.Dir(libFile))
			if err := os.Rename(lib, lib+"-away"); err != nil {
				t.Fatal(err)
			}
			way.do(t, w, m, id)
			if err := os.Rename(lib+"-away", lib); err != nil {
				t.Fatal(err)
			}
			stillThere(t, libFile, way.name)
			if len(c.removed) != 0 {
				t.Fatalf("removed %v", c.removed)
			}
			if once := way.name == "marked failed" || way.name == "refused import"; asksAgain(t, w, id) == once {
				t.Fatalf("asked again: %v", !once)
			}
			w.exec(t, `UPDATE downloads SET removal_retry_at = NULL, clear_retry_at = CASE WHEN clear_retry_at IS NULL THEN NULL ELSE '2026-01-01T00:00:00Z' END`)
			m.retryRemovals(context.Background())
			m.retryClears(context.Background())
			stillThere(t, libFile, "the drive is back")
			if len(c.removed) != 0 || asksAgain(t, w, id) {
				t.Fatalf("drive back: removed %v, or still asked again", c.removed)
			}
		})
	}
}

// A Downloader that can't say where the files are is asked again later; the
// job is not removed before that, and the asking ends once it answers.
func TestLinkedUsenetJobWhileUnreachable(t *testing.T) {
	ctx := context.Background()
	for _, files := range []bool{true, false} {
		w, m, id, c, libFile := linkedUsenet(t, false, true)
		c.down = true
		if err := m.Remove(ctx, id, RemoveChoice{DeleteFiles: files}, luis, "luis"); err != nil {
			t.Fatal(err)
		}
		if len(c.removed) != 0 || !removalWaits(t, w, id) {
			t.Fatalf("removed %v, or not asked again", c.removed)
		}
		c.down = false
		w.exec(t, `UPDATE downloads SET removal_retry_at = NULL`)
		m.retryRemovals(ctx)
		stillThere(t, libFile, "answers again")
		if len(c.removed) != 0 || removalWaits(t, w, id) {
			t.Fatalf("removed %v, or still asked again", c.removed)
		}
	}
}

// A job left in its Downloader can be removed from the page once no Library
// file needs it; before that the page is told why not.
func TestRemoveItemLinkedUsenetJob(t *testing.T) {
	x := seed41(t, mediafiles.SlotDownloading, "downloading")
	w := &world{s: x.s}
	root := t.TempDir()
	job, lib := filepath.Join(root, "downloads", "x"), filepath.Join(root, "media")
	dlFile, libFile := filepath.Join(job, "x.mkv"), filepath.Join(lib, "x.mkv")
	for _, d := range []string{job, lib} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(dlFile, []byte("the movie"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dlFile, libFile); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	w.exec(t, `UPDATE library_folders SET path = ?`, lib)
	w.exec(t, `INSERT INTO imports (state, plan, result, from_path, kind, mode, created_at, created_by, updated_at, updated_by)
		VALUES ('done', json_array(json_object('source_file', ?, 'target_path', ?, 'target_slot_ids', json('[]'))), '[{"outcome":"placed","linked":true}]', '/x', 'movie', 'auto', '2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}')`, dlFile, libFile)
	w.exec(t, `UPDATE downloaders SET protocol = 'usenet', adapter = 'sabnzbd'`)
	c := &usenetClient{diskEngine: &diskEngine{seedEngine: &seedEngine{jobs: []Job{{ID: "SABnzbd_nzo_x", State: StateFinished, ContentPath: job}}}}, deletesAnyway: true}
	useEngine(x.dl.Manager(), c)
	var did int64
	if err := x.s.Read().QueryRow("SELECT id FROM downloaders LIMIT 1").Scan(&did); err != nil {
		t.Fatal(err)
	}
	url := fmt.Sprintf("%s/api/v1/downloaders/%d/items/SABnzbd_nzo_x/remove", x.srv.URL, did)
	for _, body := range []string{`{"delete_files":true}`, `{"delete_files":false}`} {
		if got := string(do(t, "POST", url, body, 409)); !strings.Contains(got, "this stays in its Downloader with its files: a Library file is a link to them") {
			t.Fatalf("answered %s", got)
		}
		stillThere(t, libFile, body)
	}
	if err := os.Remove(libFile); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lib, "other.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	do(t, "POST", url, `{"delete_files":true}`, 200)
	if len(c.removed) != 1 {
		t.Fatalf("removed %v", c.removed)
	}
}

// A failed download whose Downloader or Library drive is away is not said to be
// removed: History says it could not be.
func TestFailedUsenetJobIsNotSaidRemovedWhileAway(t *testing.T) {
	for _, drive := range []bool{true, false} {
		w, m, id, c, libFile := linkedUsenet(t, false, true)
		lib := filepath.Dir(filepath.Dir(libFile))
		if c.down = !drive; drive {
			if err := os.Rename(lib, lib+"-away"); err != nil {
				t.Fatal(err)
			}
		}
		w.exec(t, `UPDATE downloads SET state = 'downloading'`)
		if err := m.MarkFailed(context.Background(), id, luis, "luis"); err != nil {
			t.Fatal(err)
		}
		if drive {
			if err := os.Rename(lib+"-away", lib); err != nil {
				t.Fatal(err)
			}
		}
		stillThere(t, libFile, "failed")
		if got := lastSummary(t, w, "download_not_removed", id); !strings.HasPrefix(got, "Could not remove the failed download from ") {
			t.Fatalf("drive away %v: History %q", drive, got)
		}
		var said int
		if err := w.s.ReadEvents().QueryRow("SELECT COUNT(*) FROM events WHERE download_id = ? AND summary LIKE 'Download removed%'", id).Scan(&said); err != nil || said != 0 {
			t.Fatalf("drive away %v: History also says it was removed (%v)", drive, err)
		}
	}
}
