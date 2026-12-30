package library

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// holds says the file at rel reads as body: moved there, or left alone.
func holds(t *testing.T, lf mediafiles.LibraryFolder, rel, body string) {
	t.Helper()
	if b, err := os.ReadFile(filepath.Join(lf.Path, filepath.FromSlash(rel))); err != nil || string(b) != body {
		t.Errorf("%s: %q %v, want %q", rel, b, err, body)
	}
}

const duneRelease = "Dune.Part.Two.2024.2160p.WEB-DL-HOLYARRS"

func TestRenameMovesSoundBesideTheVideo(t *testing.T) {
	svc, s, lf, id := renameWorld(t)
	ctx := context.Background()
	putFile(t, s, lf, id, subDir+"x.mkv", duneRelease, "adopted")
	newBase := subDir + "Dune - Part Two (2024) 2160p WEB"
	want := map[string]string{"x.mka": ".mka", "x.ger.ac3": ".ger.ac3", "x.fre.DTS": ".fre.DTS", "X - German.eac3": " - German.eac3", "x[ita].flac": "[ita].flac"}
	for n := range want {
		writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(subDir+n)), "sound:"+n)
	}
	others := []string{"x2.mka", "y.ger.ac3", "theme.mp3", "Audio/x.ger.ac3"}
	for _, n := range others {
		writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(subDir+n)), "other:"+n)
	}
	plan, hash, err := PlanRenameHashed(ctx, s.Read(), []int64{id})
	if err != nil || len(plan) != 1 || len(plan[0].Subtitles) != len(want) {
		t.Fatalf("plan %+v %v", plan, err)
	}
	for _, m := range plan[0].Subtitles {
		if newBase+want[filepath.Base(m.From)] != m.To || m.Skip != "" || !m.Sound {
			t.Errorf("move %+v", m)
		}
	}
	// A sound file that arrives after the preview changes the plan.
	late := filepath.Join(lf.Path, filepath.FromSlash(subDir+"x.spa.ac3"))
	writeFile(t, late, "late")
	if _, h2, _ := PlanRenameHashed(ctx, s.Read(), []int64{id}); h2 == hash {
		t.Error("a new sound file did not change the plan hash")
	}
	if err := os.Remove(late); err != nil {
		t.Fatal(err)
	}
	if n, err := svc.ApplyRename(ctx, plan, 0, domain.System); err != nil || n != 1 {
		t.Fatalf("renamed %d %v", n, err)
	}
	for n, end := range want {
		holds(t, lf, newBase+end, "sound:"+n)
		if onDisk(lf, subDir+n) {
			t.Errorf("%s stayed", n)
		}
	}
	for _, n := range others {
		holds(t, lf, subDir+n, "other:"+n)
	}
}

// In a flat Library folder a sound file named after a longer video is that
// video's, whatever follows the shorter name.
func TestRenameLeavesTheSoundOfAnotherVideo(t *testing.T) {
	svc, s, lf, id := renameWorld(t)
	ctx := context.Background()
	putFile(t, s, lf, id, "Up.mkv", duneRelease, "adopted")
	others := []string{"Up In The Air.mkv", "Up In The Air.ger.ac3", "Up In The Air.mka", "Up-2.mp4", "Up-2.mka"}
	for _, n := range others {
		writeFile(t, filepath.Join(lf.Path, n), "other:"+n)
	}
	writeFile(t, filepath.Join(lf.Path, "Up.ger.ac3"), "sound")
	plan, err := PlanRename(ctx, s.Read(), []int64{id})
	if err != nil || len(plan) != 1 || len(plan[0].Subtitles) != 1 || plan[0].Subtitles[0].From != "Up.ger.ac3" {
		t.Fatalf("plan %+v %v", plan, err)
	}
	if _, err := svc.ApplyRename(ctx, plan, 0, domain.System); err != nil {
		t.Fatal(err)
	}
	for _, n := range others {
		holds(t, lf, n, "other:"+n)
	}
}

func TestRenameNeverReplacesASoundFile(t *testing.T) {
	svc, s, lf, id := renameWorld(t)
	ctx := context.Background()
	putFile(t, s, lf, id, subDir+"x.mkv", duneRelease, "adopted")
	newBase := subDir + "Dune - Part Two (2024) 2160p WEB"
	writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(subDir+"x.ger.ac3")), "mine")
	writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(newBase+".ger.ac3")), "someone else's")
	plan, err := PlanRename(ctx, s.Read(), []int64{id})
	if err != nil || len(plan) != 1 || len(plan[0].Subtitles) != 1 || plan[0].Subtitles[0].Skip == "" {
		t.Fatalf("plan %+v %v", plan, err)
	}
	if n, err := svc.ApplyRename(ctx, plan, 0, domain.System); err != nil || n != 1 {
		t.Fatalf("renamed %d %v", n, err)
	}
	holds(t, lf, subDir+"x.ger.ac3", "mine")
	holds(t, lf, newBase+".ger.ac3", "someone else's")
}

func TestRenameCrashFinishesSoundFiles(t *testing.T) {
	svc, s, lf, id := renameWorld(t)
	ctx := context.Background()
	putFile(t, s, lf, id, subDir+"x.mkv", duneRelease, "adopted")
	writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(subDir+"x.ger.ac3")), "sound")
	plan, _ := PlanRename(ctx, s.Read(), []int64{id})
	renameCrash = func(at string) error {
		if at == "after_move" {
			return errors.New("power cut")
		}
		return nil
	}
	_, err := svc.ApplyRename(ctx, plan, 0, domain.System)
	renameCrash = nil
	if err == nil {
		t.Fatal("no crash")
	}
	if _, err := svc.RecoverRenames(ctx, domain.System); err != nil {
		t.Fatal(err)
	}
	holds(t, lf, subDir+"Dune - Part Two (2024) 2160p WEB.ger.ac3", "sound")
}

func TestRenameMovesAnEpisodesSoundFile(t *testing.T) {
	w := newShowWorld(t)
	ctx := context.Background()
	sh := w.addShow(t, "The Bear", 2022, "The Bear (2022)", 2)
	from := sh.files[0].RelativePath
	stem := from[:len(from)-len(".mkv")]
	writeFile(t, filepath.Join(w.lf.Path, filepath.FromSlash(stem+".ger.ac3")), "sound")
	plan, err := PlanRename(ctx, w.s.Read(), []int64{sh.id})
	if err != nil || len(plan) != 2 {
		t.Fatalf("plan %+v %v", plan, err)
	}
	if _, err := w.svc.ApplyRename(ctx, plan, 0, domain.System); err != nil {
		t.Fatal(err)
	}
	to := fileRow(t, w.s, sh.files[0].ID).RelativePath
	holds(t, w.lf, to[:len(to)-len(".mkv")]+".ger.ac3", "sound")
	if to == from {
		t.Fatal("the episode kept its name")
	}
}

// The next look at the disk still finds the sound of a renamed video.
func TestRenamedVideoKeepsItsSound(t *testing.T) {
	ctx := context.Background()
	svc, id, video := silentDune(t)
	if err := os.WriteFile(video[:len(video)-len(filepath.Ext(video))]+".fre.ac3", []byte("x"), 0o666); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.recheckWantedLanguage(ctx, domain.System); err != nil {
		t.Fatal(err)
	}
	plan, err := PlanRename(ctx, svc.Store.Read(), []int64{id})
	if err != nil || len(plan) != 1 || plan[0].To == "" {
		t.Fatalf("plan %+v %v", plan, err)
	}
	if _, err := svc.ApplyRename(ctx, plan, 0, domain.System); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Rescan(ctx, domain.System); err != nil {
		t.Fatal(err)
	}
	wantSlot(t, svc.Store, id, true)
}

// A movie that leaves a shared folder takes its sound files and, with them
// there, still its subtitles. The others keep theirs.
func TestMoveFromASharedFolderTakesTheSoundFiles(t *testing.T) {
	w := newShared(t, true)
	for _, n := range []string{"Alien.mka", "Alien.ger.ac3", "Aliens.ger.ac3", "Alien.3.mka"} {
		writeFile(t, w.at(w.from, coll+"/"+n), n)
	}
	w.move("Alien")
	w.only(w.to, append(of("Alien"), "Alien.mka", "Alien.ger.ac3")...)
	w.only(w.from, append(append(of("Aliens"), of("Alien.3")...), "Aliens.ger.ac3", "Alien.3.mka")...)
}

// The usual endings of a sound file: a language, the kind of track, or both.
// Anything else may be another title's in a shared folder, and stays.
func TestRenameTakesOnlyKnownSoundEndings(t *testing.T) {
	svc, s, lf, id := renameWorld(t)
	ctx := context.Background()
	putFile(t, s, lf, id, subDir+"x.mkv", duneRelease, "adopted")
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE versions SET shared_folder = 1 WHERE title_id = ?", id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	goes := []string{"x.mka", "X.GER.AC3", "x.eng.commentary.mka", "x - Commentary.mp3", "x (German).ac3", "x.fre_forced.dts", "x.pt-BR.eac3", "x - German.flac", "x [ita].m4a", "x.es-419.forced.ac3", "x.vi.mka", "x.zh-Hans.mka", "x.German.DTS.mka"}
	stays := []string{"x soundtrack.mp3", "x 2.mka", "x.2.0.mka", "x.1.mka", "x-trailer.mka", "x It Follows.mka", "x.ger.eng.mka", "x - theme song.mp3", "x.sample.mka", "x German.mka", "x_fre.dts", "x.it-follows.mka", "x.VI.mka", "x - VI.mka", "x.No-Way.mka", "x.It-2017.mka"}
	for _, n := range append(append([]string{}, goes...), stays...) {
		writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(subDir+n)), n)
	}
	plan, err := PlanRename(ctx, s.Read(), []int64{id})
	if err != nil || len(plan) != 1 {
		t.Fatalf("plan %+v %v", plan, err)
	}
	got := map[string]bool{}
	for _, m := range plan[0].Subtitles {
		got[filepath.Base(m.From)] = true
	}
	for _, n := range goes {
		if !got[n] {
			t.Errorf("%s is left behind", n)
		}
	}
	for _, n := range stays {
		if got[n] {
			t.Errorf("%s is taken", n)
		}
	}
	if _, err := svc.ApplyRename(ctx, plan, 0, domain.System); err != nil {
		t.Fatal(err)
	}
	for _, n := range stays {
		holds(t, lf, subDir+n, n)
	}
}

// renameUp renames Up.mkv in a flat folder and says the files named stay put.
func renameUp(t *testing.T, link []string, stay ...string) {
	t.Helper()
	svc, s, lf, id := renameWorld(t)
	ctx := context.Background()
	putFile(t, s, lf, id, "Up.mkv", duneRelease, "adopted")
	mount := filepath.Join(t.TempDir(), "m.mkv")
	writeFile(t, mount, "video")
	for _, n := range link {
		if err := os.Symlink(mount, filepath.Join(lf.Path, n)); err != nil {
			t.Fatal(err)
		}
	}
	for _, n := range stay {
		writeFile(t, filepath.Join(lf.Path, n), n)
	}
	plan, err := PlanRename(ctx, s.Read(), []int64{id})
	if err != nil || len(plan) != 1 {
		t.Fatalf("plan %+v %v", plan, err)
	}
	if _, err := svc.ApplyRename(ctx, plan, 0, domain.System); err != nil {
		t.Fatal(err)
	}
	for _, n := range stay {
		holds(t, lf, n, n)
	}
}

// Another movie was renamed before and its sound stayed under the old name.
func TestRenameLeavesTheSoundAnotherVideoLeftBehind(t *testing.T) {
	renameUp(t, nil, "Up 2.mka", "Up 2.ger.ac3")
}

// The longer video is a link, also where its name ends like a language.
func TestRenameLeavesTheSoundOfALinkedVideo(t *testing.T) {
	renameUp(t, []string{"Up In The Air.mkv", "Up.German.mkv"}, "Up In The Air.mka", "Up.German.mka")
}

// A sound file that is a link stays under its name.
func TestRenameLeavesALinkedSoundFile(t *testing.T) {
	svc, s, lf, id := renameWorld(t)
	ctx := context.Background()
	putFile(t, s, lf, id, "Up.mkv", duneRelease, "adopted")
	mount := filepath.Join(t.TempDir(), "m.mka")
	writeFile(t, mount, "sound")
	link := filepath.Join(lf.Path, "Up.mka")
	if err := os.Symlink(mount, link); err != nil {
		t.Fatal(err)
	}
	plan, err := PlanRename(ctx, s.Read(), []int64{id})
	if err != nil || len(plan) != 1 || len(plan[0].Subtitles) != 0 {
		t.Fatalf("plan %+v %v", plan, err)
	}
	if _, err := svc.ApplyRename(ctx, plan, 0, domain.System); err != nil {
		t.Fatal(err)
	}
	if to, err := os.Readlink(link); err != nil || to != mount {
		t.Fatalf("link %q %v", to, err)
	}
}

func TestMoveLeavesTheSoundOfOtherVideos(t *testing.T) {
	w := newShared(t, true)
	mount := filepath.Join(t.TempDir(), "m.mkv")
	writeFile(t, mount, "video")
	if err := os.Symlink(mount, w.at(w.from, coll+"/Alien.German.mkv")); err != nil {
		t.Fatal(err)
	}
	others := []string{"Alien.German.mka", "Alien 5.mka", "Alien Resurrection.mka"}
	for _, n := range append([]string{"Alien.ger.ac3"}, others...) {
		writeFile(t, w.at(w.from, coll+"/"+n), n)
	}
	w.move("Alien")
	w.only(w.to, append(of("Alien"), "Alien.ger.ac3")...)
	w.only(w.from, others...)
}

// Two copies of one name share the sound file: it moves with one of them.
func TestRenameMovesASharedSoundFileOnce(t *testing.T) {
	svc, s, lf, id := renameWorld(t)
	ctx := context.Background()
	putFile(t, s, lf, id, subDir+"x.mkv", duneRelease, "adopted")
	putFile(t, s, lf, id, subDir+"x.mp4", "Dune.Part.Two.2024.1080p.BluRay-HOLYARRS", "adopted")
	writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(subDir+"x.mka")), "sound")
	plan, err := PlanRename(ctx, s.Read(), []int64{id})
	if err != nil || len(plan) != 2 || len(plan[0].Subtitles)+len(plan[1].Subtitles) != 1 {
		t.Fatalf("plan %+v %v", plan, err)
	}
	if n, err := svc.ApplyRename(ctx, plan, 0, domain.System); err != nil || n != 2 {
		t.Fatalf("renamed %d %v", n, err)
	}
	for _, st := range plan {
		for _, m := range st.Subtitles {
			holds(t, lf, m.To, "sound")
		}
	}
}

// The other copy has its new name already, so the sound may be that one's.
func TestRenameLeavesTheSoundOfACopyThatKeepsItsName(t *testing.T) {
	svc, s, lf, id := renameWorld(t)
	ctx := context.Background()
	right := subDir + "Dune - Part Two (2024) 2160p WEB"
	putFile(t, s, lf, id, right+".mkv", duneRelease, "adopted")
	putFile(t, s, lf, id, right+".mp4", "Dune.Part.Two.2024.1080p.BluRay-HOLYARRS", "adopted")
	writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(right+".mka")), "sound")
	plan, err := PlanRename(ctx, s.Read(), []int64{id})
	if err != nil || len(plan) != 1 || len(plan[0].Subtitles) != 1 || plan[0].Subtitles[0].Skip == "" {
		t.Fatalf("plan %+v %v", plan, err)
	}
	if n, err := svc.ApplyRename(ctx, plan, 0, domain.System); err != nil || n != 1 {
		t.Fatalf("renamed %d %v", n, err)
	}
	holds(t, lf, right+".mka", "sound")
}
