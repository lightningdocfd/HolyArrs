package importer

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A plugin that checks finished downloads decides before anything is
// placed: pass imports as usual, review holds the download in Review with
// its files untouched, reject turns the Release down and searches again, and
// no plugin (or nil Check) changes nothing.
func TestPluginCheckBeforeImport(t *testing.T) {
	cases := []struct {
		name       string
		check      func(CheckAsk) CheckAnswer
		state      mediafiles.SlotState
		placed     bool
		reason     string
		searched   bool
		discarded  bool
		releaseOff bool
	}{
		{"no plugin", nil, mediafiles.SlotInLibrary, true, "", false, false, false},
		{"pass", func(CheckAsk) CheckAnswer { return CheckAnswer{Answer: CheckPass} }, mediafiles.SlotInLibrary, true, "", false, false, false},
		{"review", func(CheckAsk) CheckAnswer { return CheckAnswer{Answer: CheckReview, Reason: "fp: 2 tracks short"} }, mediafiles.SlotNeedsADecision, false, "held for review by a plugin: fp: 2 tracks short", false, false, false},
		{"reject", func(CheckAsk) CheckAnswer { return CheckAnswer{Answer: CheckReject, Reason: "av: virus"} }, mediafiles.SlotRejected, false, "a plugin turned the download down: av: virus", true, true, true},
		{"reject, added outside", func(CheckAsk) CheckAnswer { return CheckAnswer{Answer: CheckReject, Reason: "av: virus"} }, mediafiles.SlotWanted, false, "a plugin turned the download down: av: virus", false, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := setup(t)
			ctx := context.Background()
			if !strings.HasSuffix(tc.name, "added outside") {
				sentByHolyArrs(t, w)
			}
			var asked CheckAsk
			im := &Importer{Store: w.s}
			if tc.check != nil {
				im.Check = func(_ context.Context, a CheckAsk) CheckAnswer { asked = a; return tc.check(a) }
			}
			var searched, discarded bool
			im.OnRejected = func(context.Context, int64) { searched = true }
			im.OnDownloadRejected = func(context.Context, int64) { discarded = true }
			imp, err := im.Import(ctx, w.dlID, false, domain.Actor{Kind: "job", ID: 1})
			if err != nil || imp == nil {
				t.Fatalf("import %+v err %v", imp, err)
			}
			var sl mediafiles.Slot
			if err := mediafiles.LoadSlot(ctx, w.s.Read(), w.slotID, &sl); err != nil {
				t.Fatal(err)
			}
			if sl.State != tc.state {
				t.Fatalf("slot %s (%v), want %s", sl.State, sl.LastReason, tc.state)
			}
			if entries, _ := os.ReadDir(w.lib); (len(entries) > 0) != tc.placed {
				t.Fatalf("library has %d entries", len(entries))
			}
			if _, err := os.Stat(filepath.Join(w.dl, relName+".mkv")); err != nil {
				t.Fatalf("the download's file moved: %v", err)
			}
			if tc.reason != "" && (sl.LastReason == nil || *sl.LastReason != tc.reason) {
				t.Fatalf("reason %v, want %q", sl.LastReason, tc.reason)
			}
			if searched != tc.searched || discarded != tc.discarded {
				t.Fatalf("searched %v discarded %v", searched, discarded)
			}
			if tc.check != nil && (asked.Download.ID != w.dlID || asked.Kind != "movie" || len(asked.Files) != 1 || !strings.HasSuffix(asked.Files[0], relName+".mkv")) {
				t.Fatalf("plugin was asked %+v", asked)
			}
			if tc.releaseOff {
				var state string
				_ = w.s.Read().QueryRow("SELECT state FROM releases WHERE id = (SELECT release_id FROM downloads WHERE id = ?)", w.dlID).Scan(&state)
				if state != "turned_down" {
					t.Fatalf("release is %q", state)
				}
			}
		})
	}
}

// Import again on a held download's card is the person deciding: that
// import (a job, woken with the held reason kept) skips the check, and the
// card offers Import again for it. Any other reason still asks.
func TestPluginCheckSkippedOnImportAgainOfHeld(t *testing.T) {
	if !CanImportAgain(ReviewHeldPrefix + ": fp: short") {
		t.Fatal("a held download's card offers no Import again")
	}
	for _, c := range []struct {
		reason string
		asked  int
	}{{ReviewHeldPrefix + ": fp: short", 0}, {"importing", 1}} {
		t.Run(c.reason, func(t *testing.T) {
			w := setup(t)
			ctx := context.Background()
			asks := 0
			im := &Importer{Store: w.s, Check: func(context.Context, CheckAsk) CheckAnswer { asks++; return CheckAnswer{Answer: CheckPass} }}
			if err := w.s.Write(ctx, func(tx *sql.Tx) error {
				_, err := tx.Exec("UPDATE slots SET last_reason = ? WHERE id = ?", c.reason, w.slotID)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			if _, err := im.Import(ctx, w.dlID, false, domain.Actor{Kind: "job", ID: 2}); err != nil {
				t.Fatal(err)
			}
			if asks != c.asked {
				t.Fatalf("plugin asked %d times, want %d", asks, c.asked)
			}
		})
	}
}

// A stop while a plugin looks is not an answer: the import ends with the
// stop and nothing is held or placed.
func TestPluginCheckStopping(t *testing.T) {
	w := setup(t)
	ctx, cancel := context.WithCancel(context.Background())
	im := &Importer{Store: w.s, Check: func(context.Context, CheckAsk) CheckAnswer { cancel(); return CheckAnswer{Answer: CheckPass} }}
	if _, err := im.Import(ctx, w.dlID, false, domain.Actor{Kind: "job", ID: 3}); err == nil {
		t.Fatal("import went on after the stop")
	}
	if entries, _ := os.ReadDir(w.lib); len(entries) > 0 {
		t.Fatal("placed after the stop")
	}
}

// A panic in the check must not unlock the files twice (a fatal error that
// takes the app down): it reaches the caller as a panic, and the next
// import still gets the lock.
func TestPluginCheckPanicKeepsLock(t *testing.T) {
	w := setup(t)
	ctx := context.Background()
	im := &Importer{Store: w.s, Check: func(context.Context, CheckAsk) CheckAnswer { panic("plugin bug") }}
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("no panic")
			}
		}()
		_, _ = im.Import(ctx, w.dlID, false, domain.Actor{Kind: "job", ID: 4})
	}()
	unlock := w.s.LockFiles()
	unlock()
}

// An album download: the plugin gets the album, its tracks in disc
// and track order with their lengths, and every file; review holds every
// track and reject turns the Release down for every track. The check still
// runs when the first track is no longer waiting but others are.
func TestPluginCheckAlbum(t *testing.T) {
	files := []string{"01 - Dawn.flac", "02 - Glass River.flac", "03 - Night Train.flac"}
	for _, c := range []struct {
		name      string
		answer    string
		firstDone bool
		want      mediafiles.SlotState
		placed    bool
	}{
		{"pass", CheckPass, false, mediafiles.SlotInLibrary, true},
		{"review holds every track", CheckReview, false, mediafiles.SlotNeedsADecision, false},
		{"reject turns every track down", CheckReject, false, mediafiles.SlotRejected, false},
		{"first track already done", CheckReview, true, mediafiles.SlotNeedsADecision, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			defer func(old bool) { canImportAlbums = old }(canImportAlbums)
			canImportAlbums = true
			w := albumSetup(t, 1, files...)
			ctx := context.Background()
			if err := w.s.Write(ctx, func(tx *sql.Tx) error {
				if _, err := tx.Exec("UPDATE items SET length_ms = 183400 WHERE id = ?", w.tracks[0]); err != nil {
					return err
				}
				if c.firstDone {
					_, err := tx.Exec("UPDATE slots SET state = 'in_library', active_download_id = NULL WHERE id = ?", w.slots[0])
					return err
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			var asked CheckAsk
			im := &Importer{Store: w.s, Check: func(_ context.Context, a CheckAsk) CheckAnswer {
				asked = a
				return CheckAnswer{Answer: c.answer, Reason: "fp: short"}
			}}
			if _, err := im.Import(ctx, w.dlID, false, domain.Actor{Kind: "job", ID: 1}); err != nil {
				t.Fatal(err)
			}
			if asked.Kind != "album" || asked.Album != "First Light" || asked.Title != "Lab Band" || len(asked.Files) != 3 || len(asked.Tracks) != 3 ||
				asked.Tracks[0] != (CheckTrack{Disc: 1, Number: 1, Title: "Dawn", Seconds: 183}) || asked.Tracks[2].Title != "Night Train" {
				t.Fatalf("plugin was asked %+v", asked)
			}
			from := 0
			if c.firstDone {
				from = 1
			}
			for i := from; i < len(w.slots); i++ {
				if st := w.state(t, i); st != c.want {
					t.Fatalf("track %d: %s, want %s", i+1, st, c.want)
				}
			}
			if got := exists(filepath.Join(w.lib, "Lab Band", "First Light (2020)", files[1])); got != c.placed {
				t.Fatalf("placed %v", got)
			}
			if c.answer == CheckReject {
				var state string
				_ = w.s.Read().QueryRow("SELECT state FROM releases WHERE id = ?", w.relID).Scan(&state)
				if state != "turned_down" {
					t.Fatalf("release %q", state)
				}
			}
		})
	}
}

// Import again on a held album: the person decided for the tracks that wait,
// also when the first one is already in. A track that was not held was never
// looked at, so then the plugin is asked for the album.
func TestImportAgainOfAHeldAlbum(t *testing.T) {
	defer func(old bool) { canImportAlbums = old }(canImportAlbums)
	canImportAlbums = true
	files := []string{"01 - Dawn.flac", "02 - Glass River.flac", "03 - Night Train.flac"}
	for _, c := range []struct {
		name   string
		track  int // the one that differs: its state and reason
		state  string
		reason string
		asks   int
		want   mediafiles.SlotState
	}{
		{"every track held", 0, "importing", ReviewHeldPrefix + ": fp: short", 0, mediafiles.SlotInLibrary},
		{"first track done", 0, "in_library", "imported", 0, mediafiles.SlotInLibrary},
		{"first track waits for something else", 0, "importing", SlowReadWhy, 1, mediafiles.SlotNeedsADecision},
		{"last track waits for something else", 2, "importing", SlowReadWhy, 1, mediafiles.SlotNeedsADecision},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := albumSetup(t, 1, files...)
			ctx := context.Background()
			if err := w.s.Write(ctx, func(tx *sql.Tx) error {
				if _, err := tx.Exec("UPDATE slots SET state = 'importing', last_reason = ?", ReviewHeldPrefix+": fp: short"); err != nil {
					return err
				}
				_, err := tx.Exec("UPDATE slots SET state = ?, last_reason = ? WHERE id = ?", c.state, c.reason, w.slots[c.track])
				return err
			}); err != nil {
				t.Fatal(err)
			}
			asks := 0
			im := &Importer{Store: w.s, Check: func(context.Context, CheckAsk) CheckAnswer {
				asks++
				return CheckAnswer{Answer: CheckReview, Reason: "fp: short"}
			}}
			if _, err := im.Import(ctx, w.dlID, false, domain.Actor{Kind: "job", ID: 1}); err != nil {
				t.Fatal(err)
			}
			if asks != c.asks || w.state(t, 1) != c.want || w.state(t, 2) != c.want {
				t.Fatalf("asked %d times, tracks %s and %s", asks, w.state(t, 1), w.state(t, 2))
			}
			if c.asks == 0 {
				return
			}
			// Held as a whole now: the next press lets every track in.
			if err := w.s.Write(ctx, func(tx *sql.Tx) error {
				_, err := tx.Exec("UPDATE slots SET state = 'importing' WHERE state = 'needs_a_decision'")
				return err
			}); err != nil {
				t.Fatal(err)
			}
			if _, err := im.Import(ctx, w.dlID, false, domain.Actor{Kind: "job", ID: 2}); err != nil {
				t.Fatal(err)
			}
			for i := range files {
				if st := w.state(t, i); asks != 1 || st != mediafiles.SlotInLibrary {
					t.Fatalf("asked %d times, track %d is %s", asks, i+1, st)
				}
			}
		})
	}
}

// The files are free while a plugin looks: a download removed meanwhile
// stops the import instead of placing from a stale read.
func TestPluginCheckDownloadChangedMeanwhile(t *testing.T) {
	w := setup(t)
	ctx := context.Background()
	im := &Importer{Store: w.s}
	im.Check = func(context.Context, CheckAsk) CheckAnswer {
		_ = w.s.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE downloads SET state = 'vanished' WHERE id = ?", w.dlID)
			return err
		})
		return CheckAnswer{Answer: CheckPass}
	}
	if _, err := im.Import(ctx, w.dlID, false, domain.Actor{Kind: "job", ID: 1}); err == nil || !strings.Contains(err.Error(), "changed while a plugin checked") {
		t.Fatalf("err %v", err)
	}
	if entries, _ := os.ReadDir(w.lib); len(entries) > 0 {
		t.Fatal("placed after the download changed")
	}
}

// A plugin is asked about the file inside rdt-client's same-named folder,
// not the folder itself (#1544).
func TestPluginCheckSeesFileInSameNamedFolder(t *testing.T) {
	w := setup(t)
	flat := filepath.Join(w.dl, relName+".mkv")
	b, err := os.ReadFile(flat)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(flat); err != nil {
		t.Fatal(err)
	}
	in := filepath.Join(flat, relName+".mkv")
	write(t, in, len(b))
	var asked CheckAsk
	im := &Importer{Store: w.s, Check: func(_ context.Context, a CheckAsk) CheckAnswer { asked = a; return CheckAnswer{Answer: CheckPass} }}
	imp, err := im.Import(context.Background(), w.dlID, false, domain.System)
	if err != nil || imp == nil || imp.State != "done" {
		t.Fatalf("import %+v err %v", imp, err)
	}
	if len(asked.Files) != 1 || asked.Files[0] != in {
		t.Fatalf("plugin was asked %q, want %q", asked.Files, in)
	}
}

// sentByHolyArrs gives the fixture download the Release it was sent for.
func sentByHolyArrs(t *testing.T, w world) {
	t.Helper()
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		src := &domain.Source{Name: "Lab", Protocol: "torrent", Format: "torznab", URL: "http://lab", Kinds: []string{}, Categories: map[string][]int{}, State: "enabled", Extra: map[string]string{}}
		if _, err := database.Insert(tx, "sources", src, domain.System); err != nil {
			return err
		}
		rel := &domain.Release{SourceID: src.ID, Name: relName, LinkRef: "http://lab/r", Protocol: "torrent", Flags: []string{}, Parsed: map[string]any{},
			MatchedSlotIDs: []int64{w.slotID}, Verdict: map[string]any{}, FoundBy: "auto_search", State: "chosen"}
		if _, err := database.Insert(tx, "releases", rel, domain.System); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE downloads SET release_id = ? WHERE id = ?", rel.ID, w.dlID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}
