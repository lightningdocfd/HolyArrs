package importer

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// zipOf packs files of one size into a zip.
func zipOf(t *testing.T, names ...string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, n := range names {
		f, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write(video); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// zipDownload makes one zip the only file of a download.
func zipDownload(t *testing.T, s *database.Store, dl string, id int64, names ...string) string {
	t.Helper()
	fakeDisk(t, 10<<30)
	b := zipOf(t, names...)
	p := filepath.Join(dl, packName, "packed.zip")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		var d domain.Download
		if err := database.Get(context.Background(), tx, "downloads", id, &d); err != nil {
			return err
		}
		d.FilesSeen = []domain.SeenFile{{Name: packName + "/packed.zip", Size: int64(len(b))}}
		return database.Update(tx, "downloads", &d, domain.System)
	}); err != nil {
		t.Fatal(err)
	}
	return p
}

// handsBack is a plugin that answers with a copy of what it was asked for.
func handsBack(t *testing.T) func(context.Context, CheckAsk) CheckAnswer {
	out := mediaTemp(t)
	return func(_ context.Context, a CheckAsk) CheckAnswer {
		for _, f := range a.Import {
			write(t, filepath.Join(out, filepath.Base(f)), 512)
		}
		return CheckAnswer{Answer: CheckReplace, Dir: out}
	}
}

// Videos of a packed pack no episode fits wait in the unpack: it stays until
// the last of them is placed by hand, and goes before the download is cleared.
func TestReplacedPackKeepsTheUnpackedExtra(t *testing.T) {
	ctx := context.Background()
	extra, extra2 := "Copper.Valley.S01E05.1080p.WEB.H264-HOLYARRS.mkv", "Copper.Valley.S01E06.1080p.WEB.H264-HOLYARRS.mkv"
	w := showSetup(t, []int{1, 2})
	packed := zipDownload(t, w.s, w.dl, w.dlID, ep(1), ep(2), extra, extra2)
	cleared := 0
	im := &Importer{Store: w.s, SavePath: w.dl, Check: handsBack(t), OnImported: func(context.Context, int64) {
		cleared++
		noLeftovers(t, w.dl)
	}}
	imp, err := im.Import(ctx, w.dlID, false, domain.System)
	if err != nil || imp.State != "partly_done" {
		t.Fatalf("import %+v err %v", imp, err)
	}
	var waits []string
	for _, st := range imp.Plan {
		if st.Unmatched {
			waits = append(waits, st.SourceFile)
		}
	}
	if len(waits) != 2 || !exists(waits[0]) || !exists(waits[1]) {
		t.Fatalf("the videos that wait for a person are gone: %v", waits)
	}
	for i, p := range waits {
		rs, err := im.ImportByHand(ctx, []ByHandItem{{Path: p, SlotID: w.slots[3+i]}}, domain.System)
		if err != nil || rs[0].Outcome != "placed" {
			t.Fatalf("by hand %+v %v", rs, err)
		}
		if i == 0 && (!exists(waits[1]) || cleared != 0) {
			t.Fatalf("the second video went with the first, cleared %d times", cleared)
		}
	}
	if left, err := mediafiles.UnmatchedWaiting(ctx, w.s.Read(), []int64{w.dlID}); err != nil || len(left) != 0 || cleared != 1 {
		t.Fatalf("still waiting: %v %v, cleared %d times", left, err, cleared)
	}
	noLeftovers(t, w.dl)
	if !exists(packed) {
		t.Fatal("the archive went too")
	}
}

// With nothing waiting in it the unpack goes, for shows and albums too.
func TestReplacedPackLeavesNoUnpack(t *testing.T) {
	t.Run("show", func(t *testing.T) {
		w := showSetup(t, []int{1, 2})
		packed := zipDownload(t, w.s, w.dl, w.dlID, ep(1), ep(2))
		imp, err := (&Importer{Store: w.s, Check: handsBack(t)}).Import(context.Background(), w.dlID, false, domain.System)
		if err != nil || imp.State != "done" || !exists(packed) {
			t.Fatalf("import %+v err %v", imp, err)
		}
		noLeftovers(t, w.dl)
	})
	t.Run("album", func(t *testing.T) {
		w := albumSetup(t, 1)
		packed := zipDownload(t, w.s, w.dl, w.dlID, "01 - Dawn.flac", "02 - Glass River.flac", "03 - Night Train.flac")
		imp, err := (&Importer{Store: w.s, Check: handsBack(t)}).Import(context.Background(), w.dlID, false, domain.System)
		if err != nil || imp.State != "done" || !exists(packed) {
			t.Fatalf("import %+v err %v", imp, err)
		}
		noLeftovers(t, w.dl)
	})
	// One episode could not be placed: a person decides, and the archive has it.
	t.Run("partly done", func(t *testing.T) {
		w := showSetup(t, []int{1, 2})
		packed := zipDownload(t, w.s, w.dl, w.dlID, ep(1), ep(2))
		n := 0
		fail := func(string, string) error { return errors.New("no") }
		im := &Importer{Store: w.s, Check: handsBack(t), Ops: Ops{Link: fail, Copy: fail, Move: func(src, dst string) error {
			if n++; n > 1 {
				return errors.New("no")
			}
			return os.Rename(src, dst)
		}}}
		imp, err := im.Import(context.Background(), w.dlID, false, domain.System)
		if err != nil || imp.State != "partly_done" || !exists(packed) {
			t.Fatalf("import %+v err %v", imp, err)
		}
		noLeftovers(t, w.dl)
	})
}

// A plugin may work inside the unpack: what the import could not place from
// there stays, and goes once it is placed.
func TestReplacedPackInsideTheUnpack(t *testing.T) {
	for name, places := range map[string]int{"all placed": 2, "one placed": 1} {
		t.Run(name, func(t *testing.T) {
			w := showSetup(t, []int{1, 2})
			zipDownload(t, w.s, w.dl, w.dlID, ep(1), ep(2))
			var given []string
			n := 0
			fail := func(string, string) error { return errors.New("no") }
			im := &Importer{Store: w.s, Ops: Ops{Link: fail, Copy: fail, Move: func(src, dst string) error {
				if n++; n > places {
					return errors.New("no")
				}
				return os.Rename(src, dst)
			}}, Check: func(_ context.Context, a CheckAsk) CheckAnswer {
				given = a.Import
				return CheckAnswer{Answer: CheckReplace, Dir: filepath.Dir(a.Import[0])}
			}}
			imp, err := im.Import(context.Background(), w.dlID, false, domain.System)
			if err != nil || len(given) != 2 {
				t.Fatalf("import %+v err %v, given %v", imp, err, given)
			}
			if places == 2 {
				noLeftovers(t, w.dl)
			} else if imp.State != "partly_done" || !exists(given[0]) && !exists(given[1]) {
				t.Fatalf("%s: the file that was not placed is gone", imp.State)
			}
		})
	}
}

// The last file that waits may be placed with Replace: the unpack goes then,
// also when the Downloader names its folder by another path.
func TestReplacedPackDropsTheUnpackAfterReplace(t *testing.T) {
	ctx := context.Background()
	extra := "Copper.Valley.S01E05.1080p.WEB.H264-HOLYARRS.mkv"
	w := showSetup(t, []int{1, 2})
	zipDownload(t, w.s, w.dl, w.dlID, ep(1), ep(2), extra)
	if err := w.s.Write(ctx, func(tx *sql.Tx) error {
		var d domain.Download
		var dr domain.Downloader
		if err := database.Get(ctx, tx, "downloads", w.dlID, &d); err != nil {
			return err
		}
		if err := database.Get(ctx, tx, "downloaders", d.DownloaderID, &dr); err != nil {
			return err
		}
		d.SavePath, dr.PathMap = "/remote/tv", []domain.PathMap{{Theirs: "/remote/tv", Ours: w.dl}}
		if err := database.Update(tx, "downloads", &d, domain.System); err != nil {
			return err
		}
		return database.Update(tx, "downloaders", &dr, domain.System)
	}); err != nil {
		t.Fatal(err)
	}
	im := &Importer{Store: w.s, SavePath: w.dl, OnImported: func(context.Context, int64) {}}
	dry, err := im.Import(withCheckPlan(ctx), w.dlID, true, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range dry.Plan {
		if len(st.TargetSlotIDs) == 1 && st.TargetSlotIDs[0] == w.slots[2] {
			write(t, st.TargetPath, 700) // a file HolyArrs does not know is in the way
		}
	}
	im.Check = handsBack(t)
	imp, err := im.Import(ctx, w.dlID, false, domain.System)
	if err != nil || imp.State != "partly_done" {
		t.Fatalf("import %+v err %v", imp, err)
	}
	for _, st := range imp.Plan {
		if st.Unmatched {
			rs, err := im.ImportByHand(ctx, []ByHandItem{{Path: st.SourceFile, SlotID: w.slots[3]}}, domain.System)
			if err != nil || rs[0].Outcome != "placed" {
				t.Fatalf("by hand %+v %v", rs, err)
			}
		}
	}
	if r, err := im.ReplaceTaken(ctx, w.slots[2], w.dlID, domain.System); err != nil || r.Outcome != "placed" {
		t.Fatalf("replace %+v %v", r, err)
	}
	noLeftovers(t, w.dl)
}

// Only the unpack of the same download counts, and only for a file that waits.
func TestWaitsInUnpack(t *testing.T) {
	in := filepath.Join("dl", ".holyarrs-unpack-7", "set0", "a.mkv")
	for name, c := range map[string]struct {
		state string
		st    mediafiles.PlanStep
		want  bool
	}{
		"waits in it":        {"partly_done", mediafiles.PlanStep{SourceFile: in, Unmatched: true}, true},
		"not placed from it": {"failed", mediafiles.PlanStep{SourceFile: in}, true},
		"placed from it":     {"done", mediafiles.PlanStep{SourceFile: in}, false},
		"another download's": {"partly_done", mediafiles.PlanStep{SourceFile: filepath.Join("dl", ".holyarrs-unpack-77", "a.mkv"), Unmatched: true}, false},
		"next to it":         {"partly_done", mediafiles.PlanStep{SourceFile: filepath.Join("dl", "a.mkv"), Unmatched: true}, false},
	} {
		if got := waitsInUnpack(&mediafiles.Import{State: c.state, Plan: []mediafiles.PlanStep{c.st}}, 7); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
