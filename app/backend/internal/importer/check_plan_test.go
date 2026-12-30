package importer

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// With no plugin that checks imports, the import does not plan twice.
func TestNoCheckingPluginSkipsThePlan(t *testing.T) {
	w := setup(t)
	asked := 0
	im := &Importer{Store: w.s, CheckOn: func() bool { return false }, Check: func(context.Context, CheckAsk) CheckAnswer {
		asked++
		return CheckAnswer{Answer: CheckPass}
	}}
	imp, err := im.Import(context.Background(), w.dlID, false, domain.System)
	if err != nil || imp.State != "done" {
		t.Fatalf("import %v %+v", err, imp)
	}
	if asked != 0 {
		t.Fatalf("asked %d times with no plugin checking", asked)
	}
}

func packedRel(t *testing.T) world {
	fakeDisk(t, 10<<30)
	return packedWorld(t, map[string][]byte{
		"Rel/" + relName + ".rar": rar4(relName+".mkv", video[:1500], len(video), false, true, false, true),
		"Rel/" + relName + ".r00": rar4(relName+".mkv", video[1500:], len(video), true, false, false, false),
	})
}

// A packed release gives the plugin the unpacked video, and the unpack is
// reused by the import and then removed.
func TestPluginIsGivenTheUnpackedVideo(t *testing.T) {
	w := packedRel(t)
	var given []string
	answer := CheckWait
	im := &Importer{Store: w.s, Check: func(_ context.Context, a CheckAsk) CheckAnswer {
		given = a.Import
		return CheckAnswer{Answer: answer, Waiting: []string{"enc"}}
	}}
	_, _ = im.Import(context.Background(), w.dlID, false, domain.System)
	if len(given) != 1 || !strings.Contains(given[0], ".holyarrs-unpack-") || filepath.Ext(given[0]) != ".mkv" {
		t.Fatalf("given %v", given)
	}
	if b, err := os.ReadFile(given[0]); err != nil || !bytes.Equal(b, video) {
		t.Fatalf("unpacked file not kept while waiting: %v", err)
	}
	answer = CheckPass
	imp, err := im.Import(context.Background(), w.dlID, false, domain.System)
	if err != nil || imp.State != "done" {
		t.Fatalf("import %v %+v", err, imp)
	}
	noLeftovers(t, w.dl)
}

func zippedRel(t *testing.T) world {
	fakeDisk(t, 10<<30)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	f, err := zw.Create(relName + ".mkv")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write(video); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return packedWorld(t, map[string][]byte{"Rel/" + relName + ".zip": buf.Bytes()})
}

// A zipped release gives the plugin the unpacked video too, kept while it
// works and reused by the import.
func TestPluginIsGivenTheUnzippedVideo(t *testing.T) {
	w := zippedRel(t)
	var given []string
	answer := CheckWait
	im := &Importer{Store: w.s, Check: func(_ context.Context, a CheckAsk) CheckAnswer {
		given = a.Import
		for _, p := range a.Import {
			if b, err := os.ReadFile(p); err != nil || !bytes.Equal(b, video) {
				t.Errorf("plugin was given %s, not readable: %v", p, err)
			}
		}
		return CheckAnswer{Answer: answer, Waiting: []string{"enc"}}
	}}
	_, _ = im.Import(context.Background(), w.dlID, false, domain.System)
	if len(given) != 1 || !strings.Contains(given[0], ".holyarrs-unpack-") || filepath.Ext(given[0]) != ".mkv" {
		t.Fatalf("given %v", given)
	}
	answer = CheckPass
	imp, err := im.Import(context.Background(), w.dlID, false, domain.System)
	if err != nil || imp.State != "done" {
		t.Fatalf("import %v %+v", err, imp)
	}
	noLeftovers(t, w.dl)
}

// A plugin that turns a zipped release down leaves no unpack behind.
func TestRejectedZippedReleaseLeavesNoUnpack(t *testing.T) {
	w := zippedRel(t)
	im := &Importer{Store: w.s, Check: func(context.Context, CheckAsk) CheckAnswer {
		return CheckAnswer{Answer: CheckReject, Reason: "bad audio"}
	}}
	_, _ = im.Import(context.Background(), w.dlID, false, domain.System)
	noLeftovers(t, w.dl)
}

// A plugin that turns a packed release down leaves no unpack behind.
func TestRejectedPackedReleaseLeavesNoUnpack(t *testing.T) {
	w := packedRel(t)
	im := &Importer{Store: w.s, Check: func(context.Context, CheckAsk) CheckAnswer {
		return CheckAnswer{Answer: CheckReject, Reason: "bad audio"}
	}}
	_, _ = im.Import(context.Background(), w.dlID, false, domain.System)
	noLeftovers(t, w.dl)
}

// A plugin that hands its own files back leaves no unpack behind either: the
// import that follows looks only at the plugin's folder.
func TestReplacedPackedReleaseLeavesNoUnpack(t *testing.T) {
	for name, rel := range map[string]func(*testing.T) world{"rar": packedRel, "zip": zippedRel} {
		t.Run(name, func(t *testing.T) {
			w := rel(t)
			out := mediaTemp(t)
			write(t, filepath.Join(out, relName+".mkv"), 512)
			var given []string
			im := &Importer{Store: w.s, Check: func(_ context.Context, a CheckAsk) CheckAnswer {
				given = a.Import
				return CheckAnswer{Answer: CheckReplace, Dir: out}
			}}
			imp, err := im.Import(context.Background(), w.dlID, false, domain.System)
			if err != nil || imp.State != "done" || imp.FromPath != out {
				t.Fatalf("import %v %+v", err, imp)
			}
			if len(given) != 1 || !strings.Contains(given[0], ".holyarrs-unpack-") {
				t.Fatalf("given %v", given)
			}
			noLeftovers(t, w.dl)
		})
	}
}

// An import of a plugin's files that fails is tried again, and the next try
// must find the very files the plugin looked at: the unpack stays for it.
func TestFailedReplacementKeepsTheUnpack(t *testing.T) {
	w := packedRel(t)
	out := mediaTemp(t)
	write(t, filepath.Join(out, relName+".mkv"), 512)
	var given []string
	im := &Importer{Store: w.s, Check: func(_ context.Context, a CheckAsk) CheckAnswer {
		given = a.Import
		return CheckAnswer{Answer: CheckReplace, Dir: out}
	}}
	defer func() { crashAt = nil }()
	crashAt = func(string) error { return errors.New("stopped") }
	if _, err := im.Import(context.Background(), w.dlID, false, domain.System); err == nil {
		t.Fatal("the import did not fail")
	}
	if len(given) != 1 || !exists(given[0]) {
		t.Fatalf("the unpack went with a failed import: %v", given)
	}
}

// Brackets in the download folder's own name are not a pattern to match.
func TestDropUnpackInABracketedFolder(t *testing.T) {
	root := filepath.Join(t.TempDir(), "[Group] Film (2020)")
	for _, dir := range []string{root, filepath.Join(root, "[CD1]")} {
		write(t, filepath.Join(dir, ".holyarrs-unpack-7", "set0", "film.mkv"), 10)
		write(t, filepath.Join(dir, ".holyarrs-unpack-8", "set0", "film.mkv"), 10)
	}
	dropUnpack(root, 7)
	for _, dir := range []string{root, filepath.Join(root, "[CD1]")} {
		if exists(filepath.Join(dir, ".holyarrs-unpack-7")) {
			t.Errorf("the unpack stayed in %s", dir)
		}
		if !exists(filepath.Join(dir, ".holyarrs-unpack-8")) {
			t.Errorf("another download's unpack went from %s", dir)
		}
	}
}
