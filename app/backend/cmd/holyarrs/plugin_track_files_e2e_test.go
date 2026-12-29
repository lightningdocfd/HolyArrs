package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// #1071 over HTTP: a plugin with a folder grant reads the album's tracks and
// finds where the linked file is (folder and path) plus its size; the owner,
// a member and a plugin with no grant see no plugin_file.
func TestPluginTrackFilesOverHTTP(t *testing.T) {
	e := t10Setup(t)
	_, _, show, episode, _, album := t10Seed(t, e)
	ctx := context.Background()
	var root string
	var slot, ver, fid int64
	const rel = "Artist/Album/01 One.flac"
	err := e.store.Write(ctx, func(tx *sql.Tx) error {
		var title int64
		if err := tx.QueryRow(`SELECT p.title_id, v.id, lf.path FROM parts p JOIN versions v ON v.title_id = p.title_id
			JOIN library_folders lf ON lf.id = v.library_folder_id WHERE p.id = ? ORDER BY v.is_main DESC LIMIT 1`, album).Scan(&title, &ver, &root); err != nil {
			return err
		}
		disc, num, name := 1, 1, "One"
		it := &mediafiles.Item{TitleID: title, PartID: &album, Kind: "track", Numbers: mediafiles.Numbers{Disc: &disc, Track: &num}, Name: &name, KeepUpToDate: true, SourceIDs: map[string]string{}}
		if _, err := database.Insert(tx, "items", it, domain.System); err != nil {
			return err
		}
		sl := &mediafiles.Slot{ItemID: it.ID, VersionID: ver, State: mediafiles.SlotInLibrary}
		if _, err := database.Insert(tx, "slots", sl, domain.System); err != nil {
			return err
		}
		slot = sl.ID
		ts, by := database.FormatTime(time.Now().UTC()), `{"kind":"system"}`
		res, err := tx.Exec(`INSERT INTO files (created_at, created_by, updated_at, updated_by, slot_ids, version_id, relative_path, size, added_at, origin, placed_by, state)
			VALUES (?, ?, ?, ?, ?, ?, ?, 4321, ?, 'imported', 'copy', 'present')`, ts, by, ts, by, fmt.Sprintf("[%d]", slot), ver, rel, ts)
		if err != nil {
			return err
		}
		fid, _ = res.LastInsertId()
		_, err = tx.Exec("UPDATE slots SET file_id = ? WHERE id = ?", fid, slot)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "Artist", "Album"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(rel)), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	realRoot, _ := filepath.EvalSymlinks(root)
	e.api.s.PluginFoldersOf = func(plugin string) func(string) (string, string, bool) {
		if plugin != "checks" {
			return nil
		}
		return func(file string) (string, string, bool) {
			r, err := filepath.Rel(realRoot, file)
			if err != nil || !filepath.IsLocal(r) {
				return "", "", false
			}
			return "MUSIC", filepath.ToSlash(r), true
		}
	}
	type slotOut struct {
		FileID *int64 `json:"file_id"`
		File   *struct {
			Size         int64
			RelativePath string
		} `json:"file"`
		PluginFile *struct{ Folder, Path string } `json:"plugin_file"`
	}
	find := func(b []byte) *slotOut {
		var out struct {
			Tracks []struct {
				Slots []slotOut `json:"slots"`
			} `json:"tracks"`
		}
		if err := json.Unmarshal(b, &out); err != nil {
			t.Fatalf("%v: %s", err, b)
		}
		for _, tr := range out.Tracks {
			for i := range tr.Slots {
				if tr.Slots[i].FileID != nil && *tr.Slots[i].FileID == fid {
					return &tr.Slots[i]
				}
			}
		}
		t.Fatalf("slot with file %d not in %s", fid, b)
		return nil
	}
	path := fmt.Sprintf("/api/v1/albums/%d/tracks", album)
	asPlugin := func(id string, scopes ...string) *slotOut {
		tok := accounts.IssuePluginToken(id, scopes)
		t.Cleanup(func() { accounts.RevokePluginToken(id) })
		req, _ := http.NewRequest("GET", e.srv.URL+path, nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != 200 {
			t.Fatalf("plugin %s: %d %s", id, resp.StatusCode, b)
		}
		return find(b)
	}
	got := asPlugin("checks", "library.music.read")
	if got.PluginFile == nil || got.PluginFile.Folder != "MUSIC" || got.PluginFile.Path != rel {
		t.Fatalf("granted plugin: plugin_file %+v; want MUSIC %s", got.PluginFile, rel)
	}
	if got.File == nil || got.File.Size != 4321 || got.File.RelativePath != "" {
		t.Fatalf("granted plugin: file %+v; want size 4321 and no Library path", got.File)
	}
	if other := asPlugin("other", "library.music.read"); other.PluginFile != nil || other.File != nil {
		t.Fatalf("plugin with no grant: %+v %+v", other.PluginFile, other.File)
	}
	for name, c := range map[string]t10Client{"owner": e.owner, "member": e.member} {
		st, b := e.call(c, "GET", path, "")
		if st != 200 {
			t.Fatalf("%s: %d %s", name, st, b)
		}
		if s := find(b); s.PluginFile != nil || strings.Contains(string(b), "plugin_file") {
			t.Fatalf("%s saw plugin_file: %s", name, b)
		}
	}
	// The same for a show's episode.
	var eslot, ever, efid int64
	var eroot string
	const erel = "Show/Season 01/S01E01.mkv"
	err = e.store.Write(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRow(`SELECT s.id, s.version_id, lf.path FROM slots s JOIN versions v ON v.id = s.version_id
			JOIN library_folders lf ON lf.id = v.library_folder_id WHERE s.item_id = ? ORDER BY s.id LIMIT 1`, episode).Scan(&eslot, &ever, &eroot); err != nil {
			return err
		}
		ts, by := database.FormatTime(time.Now().UTC()), `{"kind":"system"}`
		res, err := tx.Exec(`INSERT INTO files (created_at, created_by, updated_at, updated_by, slot_ids, version_id, relative_path, size, added_at, origin, placed_by, state)
			VALUES (?, ?, ?, ?, ?, ?, ?, 777, ?, 'imported', 'copy', 'present')`, ts, by, ts, by, fmt.Sprintf("[%d]", eslot), ever, erel, ts)
		if err != nil {
			return err
		}
		efid, _ = res.LastInsertId()
		_, err = tx.Exec("UPDATE slots SET file_id = ? WHERE id = ?", efid, eslot)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(eroot, "Show", "Season 01"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(eroot, filepath.FromSlash(erel)), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	realRoot, _ = filepath.EvalSymlinks(eroot)
	tok := accounts.IssuePluginToken("checks", []string{"library.read"})
	req, _ := http.NewRequest("GET", e.srv.URL+fmt.Sprintf("/api/v1/titles/%d/episodes", show), nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("episodes: %d %s", resp.StatusCode, b)
	}
	want := fmt.Sprintf(`"plugin_file":{"folder":"MUSIC","path":%q}`, erel)
	if !strings.Contains(string(b), want) || !strings.Contains(string(b), `"Size":777`) {
		t.Fatalf("episodes: want %s and size 777 in %s", want, b)
	}
	if st, b := e.call(e.owner, "GET", fmt.Sprintf("/api/v1/titles/%d/episodes?files=1", show), ""); st != 200 || strings.Contains(string(b), "plugin_file") {
		t.Fatalf("owner episodes: %d %s", st, b)
	}
	// #2018: a subtitle file beside the episode shows in its details, with where it comes from.
	if err := e.store.Write(ctx, func(tx *sql.Tx) error {
		ts := database.FormatTime(time.Now().UTC())
		_, err := tx.Exec(`INSERT INTO subtitles (created_at, created_by, updated_at, updated_by, file_id, language, place, origin, state, relative_path)
			VALUES (?, '{}', ?, '{}', ?, 'de', 'beside', 'found', 'present', 'Show/Season 01/x.de.srt')`, ts, ts, efid)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if st, b := e.call(e.owner, "GET", fmt.Sprintf("/api/v1/titles/%d/episodes?files=1", show), ""); st != 200 ||
		!strings.Contains(string(b), `"subtitle_languages":["de"]`) || !strings.Contains(string(b), `"place":"beside"`) {
		t.Fatalf("episode subtitles: %d %s", st, b)
	}
}
