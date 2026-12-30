package library

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func putSounds(t *testing.T, lf mediafiles.LibraryFolder, dir string, names ...string) {
	t.Helper()
	for _, n := range names {
		writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(dir+n)), n)
	}
}

// HD and 4K in two Library folders often have the same names in both.
func TestRenameTakesTheSoundOfEveryVersion(t *testing.T) {
	svc, s, lf, id := renameWorld(t)
	ctx := context.Background()
	putFile(t, s, lf, id, subDir+"x.mkv", duneRelease, "adopted")
	other := addFolder(t, s)
	v, err := AddVersion(ctx, s, id, VersionInput{Label: "HD", LibraryFolderID: other.ID}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	release := "Dune.Part.Two.2024.1080p.BluRay-HOLYARRS"
	writeFile(t, filepath.Join(other.Path, filepath.FromSlash(subDir+"x.mkv")), "video")
	f := mediafiles.File{SlotIDs: []int64{slotsOf(t, s, id)[0].ID}, VersionID: v.ID, RelativePath: subDir + "x.mkv", Size: 5, AddedAt: now, Languages: []string{},
		MediaInfo: map[string]any{}, ReleaseName: &release, Origin: "adopted", PlacedBy: "none", Role: "main", State: "present"}
	if err := s.Write(ctx, func(tx *sql.Tx) error { _, err := database.Insert(tx, "files", &f, domain.System); return err }); err != nil {
		t.Fatal(err)
	}
	putSounds(t, lf, subDir, "x.ger.ac3")
	putSounds(t, other, subDir, "x.ger.ac3")
	plan, err := PlanRename(ctx, s.Read(), []int64{id})
	if err != nil || len(plan) != 2 {
		t.Fatalf("plan %+v %v", plan, err)
	}
	if _, err := svc.ApplyRename(ctx, plan, 0, domain.System); err != nil {
		t.Fatal(err)
	}
	for _, st := range plan {
		if len(st.Subtitles) != 1 || st.Subtitles[0].Result != "renamed" {
			t.Errorf("%s: %+v", st.To, st.Subtitles)
		}
	}
	if onDisk(lf, subDir+"x.ger.ac3") || onDisk(other, subDir+"x.ger.ac3") {
		t.Error("a sound file stayed under the old name")
	}
}

// In a folder no other title uses, what counted as the video's sound before a
// rename still does after it, however it is named.
func TestRenameTakesEverySoundFileInItsOwnFolder(t *testing.T) {
	names := []string{"x_fre.dts", "x German.mka", "x.5.1.ac3", "x-ger.ac3", "x.ger.eng.mka"}
	for _, shared := range []bool{false, true} {
		svc, s, lf, id := renameWorld(t)
		ctx := context.Background()
		putFile(t, s, lf, id, subDir+"x.mkv", duneRelease, "adopted")
		putSounds(t, lf, subDir, append(names, "y.mka", "x2.mka")...)
		if shared {
			if err := s.Write(ctx, func(tx *sql.Tx) error {
				_, err := tx.Exec("UPDATE versions SET shared_folder = 1 WHERE title_id = ?", id)
				return err
			}); err != nil {
				t.Fatal(err)
			}
		}
		plan, err := PlanRename(ctx, s.Read(), []int64{id})
		if err != nil || len(plan) != 1 {
			t.Fatalf("plan %+v %v", plan, err)
		}
		if _, err := svc.ApplyRename(ctx, plan, 0, domain.System); err != nil {
			t.Fatal(err)
		}
		for _, n := range names {
			if onDisk(lf, subDir+n) != shared {
				t.Errorf("shared %v: %s stayed: %v", shared, n, !shared)
			}
		}
		if !onDisk(lf, subDir+"y.mka") || !onDisk(lf, subDir+"x2.mka") {
			t.Error("another file's sound moved")
		}
	}
}

func TestDeleteHoldsTheSoundWithTheVideo(t *testing.T) {
	for _, atOnce := range []bool{false, true} {
		svc, s, lf, id := renameWorld(t)
		ctx := context.Background()
		putFile(t, s, lf, id, subDir+"x.mkv", duneRelease, "imported")
		mine, others := []string{"x.mka", "x.ger.ac3", "x.en.srt"}, []string{"x soundtrack.mp3", "y.mka"}
		putSounds(t, lf, subDir, append(append([]string{}, mine...), others...)...)
		if atOnce {
			rules, err := importer.ReadFileRules(ctx, s.Read())
			if err != nil {
				t.Fatal(err)
			}
			rules.DeleteAtOnce = true
			if err := importer.SaveFileRules(ctx, s, rules, domain.System); err != nil {
				t.Fatal(err)
			}
		}
		plan, err := svc.Remove(ctx, id, RemoveChoice{DeleteFiles: true}, true, domain.System)
		if err != nil || len(plan.Held) != 1 || plan.DeleteAtOnce != atOnce {
			t.Fatalf("plan %+v %v", plan, err)
		}
		for _, n := range mine {
			if onDisk(lf, subDir+n) {
				t.Errorf("%s stayed", n)
			}
		}
		for _, n := range others {
			holds(t, lf, subDir+n, n)
		}
		for _, m := range plan.Held[0].Subtitles {
			if m.Result != "held" || m.Sound != strings.HasSuffix(m.From, ".mka") && m.Sound != strings.HasSuffix(m.From, ".ac3") || onDisk(lf, m.To) == atOnce {
				t.Errorf("at once %v: %+v", atOnce, m)
			}
		}
	}
}

// A copy with the same name and another extension stays and needs its sound.
func TestDeleteLeavesTheSoundOfACopyThatStays(t *testing.T) {
	svc, s, lf, id := renameWorld(t)
	putFile(t, s, lf, id, subDir+"x.mkv", duneRelease, "imported")
	putSounds(t, lf, subDir, "x.mp4", "x.mka", "x.en.srt")
	if _, err := svc.Remove(context.Background(), id, RemoveChoice{DeleteFiles: true}, true, domain.System); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"x.mp4", "x.mka", "x.en.srt"} {
		holds(t, lf, subDir+n, n)
	}
}

// A sound file that names its language counts for a Version that asks for it.
func TestSoundBesideCountsForAVersionsLanguage(t *testing.T) {
	ctx := context.Background()
	svc, id, video := silentDune(t)
	if err := svc.Store.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE versions SET audio_languages = '["fr"]' WHERE title_id = ?`, id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	lf := mediafiles.LibraryFolder{Path: filepath.Dir(video)}
	base := strings.TrimSuffix(filepath.Base(video), filepath.Ext(video))
	for _, c := range []struct {
		put, gone string
		good      bool
	}{{".ger.ac3", "", false}, {".fre.commentary.ac3", "", false}, {".fre.ac3", "", true}, {"", ".fre.ac3", false}, {" - French.DTS.mka", "", true}} {
		if c.put != "" {
			putSounds(t, lf, "", base+c.put)
		}
		if c.gone != "" {
			if err := removeInPlace(lf.Path, base+c.gone); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := svc.Rescan(ctx, domain.System); err != nil {
			t.Fatal(err)
		}
		t.Logf("put %q gone %q", c.put, c.gone)
		wantSlot(t, svc.Store, id, c.good)
	}
}

// What the endings and folder names people use say about the language.
func TestSoundLanguages(t *testing.T) {
	for file, want := range map[string]string{"x.ger.5.1.ac3": "de", "x.5.1.ger.ac3": "de", "x.ger.DDP5.1.eac3": "de", "x.German.DTS-HD.MA.7.1.mka": "de", "x [fr].flac": "fr", "x.ger.eng.mka": "de en", "x.mka": "", "x.5.1.ac3": "",
		"x.ger.commentary.mka": "", "x.No-Way.mka": "", "x German Soundtrack.mka": "", "Rus Sound/[Group]/a.mka": "ru", "Audio/x.ger.mka": ""} {
		lf := mediafiles.LibraryFolder{Path: t.TempDir()}
		putSounds(t, lf, "", "x.mkv", file)
		if has, got, err := soundBeside(filepath.Dir(lf.Path), filepath.Join(lf.Path, "x.mkv")); strings.Join(got, " ") != want || !has || err != nil {
			t.Errorf("%s: %v %v %v, want %q", file, has, got, err, want)
		}
	}
}

// A shared folder: a layout alone may be another film's number.
func TestSharedFolderSoundWithALayout(t *testing.T) {
	for name, want := range map[string]bool{"x.ger.5.1.ac3": true, "x.DTS-HD.MA.5.1.mka": true, "x.5.1.ac3": false, "x.2.0.mka": false, "x.2.ger.mka": false, "x.2.0.German.mka": false, "x [2.0] German.mka": false, "x - 2.0 German.mka": false, "x.ger.DDP5.1.eac3": true, "x.DDP5.1.ger.eac3": true} {
		if got := ownSoundName("x", name); got != want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// Sound in a folder of its own, as many anime releases have it, is not looked
// for by name, so a rename changes nothing about it.
func TestSoundInAFolderBesideTheVideo(t *testing.T) {
	for file, want := range map[string]bool{"Audio/x.mka": true, "Rus Sound/[Group]/other name.mka": true, "sound/a.ac3": true, "English Audio/x.flac": true,
		"Soundtrack/x.flac": false, "Sound of Metal (2019)/theme.mp3": false, "Audio/notes.txt": false, "Extras/x.mka": false, "English/x.mka": false} {
		lf := mediafiles.LibraryFolder{Path: t.TempDir()}
		putSounds(t, lf, "", "x.mkv", file)
		if got, _, err := soundBeside(filepath.Dir(lf.Path), filepath.Join(lf.Path, "x.mkv")); got != want || err != nil {
			t.Errorf("%s: %v %v", file, got, err)
		}
	}
}

// Loose in the Library folder, an Audio folder is no one film's.
func TestSoundFolderInTheLibraryRoot(t *testing.T) {
	lf := mediafiles.LibraryFolder{Path: t.TempDir()}
	putSounds(t, lf, "", "x.mkv", "Audio/y.mka")
	if got, _, err := soundBeside(lf.Path, filepath.Join(lf.Path, "x.mkv")); got || err != nil {
		t.Errorf("%v %v", got, err)
	}
}

// A drive that fails for a moment must not make a video silent.
func TestSoundFolderThatCannotBeRead(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs a folder this user cannot read")
	}
	lf := mediafiles.LibraryFolder{Path: t.TempDir()}
	putSounds(t, lf, "", "x.mkv", "Audio/x.mka")
	dir := filepath.Join(lf.Path, "Audio")
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	silent := map[string]any{"container": "matroska", "inspection_status": "complete", "audio_tracks": 0, mediafiles.SoundBeside: true}
	if info, changed := withSoundBeside("", filepath.Join(lf.Path, "x.mkv"), silent); changed || info[mediafiles.SoundBeside] != true {
		t.Errorf("%v %v", info, changed)
	}
}

// A file with sound of its own took the silent one's place.
func TestSoundBesideIsForgottenForAVideoWithSound(t *testing.T) {
	lf := mediafiles.LibraryFolder{Path: t.TempDir()}
	putSounds(t, lf, "", "x.mkv", "x.ger.ac3")
	info := map[string]any{"container": "matroska", "inspection_status": "complete", "audio_tracks": 1, mediafiles.SoundBeside: true, mediafiles.SoundBesideLanguages: []string{"de"}}
	info, changed := withSoundBeside("", filepath.Join(lf.Path, "x.mkv"), info)
	if !changed || info[mediafiles.SoundBeside] != nil || len(mediafiles.SoundLanguages(info)) != 0 {
		t.Errorf("%v %v", info, changed)
	}
}

// Only one of two copies with the same old name is picked in the preview.
func TestRenameOfOneCopyLeavesTheSharedSound(t *testing.T) {
	s := open(t)
	lf := addFolder(t, s)
	svc, _, _ := runQueue(t, s, nil)
	ctx := context.Background()
	id, err := AddMovie(ctx, s, dune, AddOptions{}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	f := putFile(t, s, lf, id, subDir+"x.mkv", duneRelease, "adopted")
	putFile(t, s, lf, id, subDir+"x.mp4", "Dune.Part.Two.2024.1080p.BluRay-HOLYARRS", "adopted")
	putSounds(t, lf, subDir, "x.mka")
	_, hash, _ := PlanRenameHashed(ctx, s.Read(), []int64{id})
	if _, err := svc.Rename(ctx, []int64{id}, []int64{f.ID}, hash, domain.System); err != nil {
		t.Fatal(err)
	}
	if js := waitJobs(t, s, 1); js[0].State != "done" || js[0].Result["renamed"] != float64(1) {
		t.Fatalf("job %+v %+v", js[0], js[0].Error)
	}
	holds(t, lf, subDir+"x.mka", "x.mka")
}

// Delete and undo; the second delete of one day finds the held name taken.
func TestDeletedSoundComesBackAsSound(t *testing.T) {
	svc, s, lf, id := renameWorld(t)
	ctx := context.Background()
	f := putFile(t, s, lf, id, subDir+"x.mkv", duneRelease, "imported")
	putSounds(t, lf, subDir, "x.ger.ac3")
	writeFile(t, filepath.Join(lf.Path, importer.HoldingDir, now.UTC().Format("2006-01-02"), filepath.FromSlash(subDir+"x.ger.ac3")), "an earlier one")
	if _, err := svc.Remove(ctx, id, RemoveChoice{DeleteFiles: true}, true, domain.System); err != nil {
		t.Fatal(err)
	}
	if onDisk(lf, subDir+"x.ger.ac3") {
		t.Fatal("the sound file stayed")
	}
	if res, _, err := svc.RestoreHeld(ctx, []int64{f.ID}, "", domain.System); err != nil || len(res) != 1 || res[0].Result != "restored" {
		t.Fatalf("restore %+v %v", res, err)
	}
	if has, _, err := soundBeside(lf.Path, filepath.Join(lf.Path, filepath.FromSlash(subDir+"x.mkv"))); !has || err != nil {
		t.Errorf("no sound after undo: %v", err)
	}
}

// Picking a silent copy by hand counts the sound beside it.
func TestAdoptCopyCountsTheSoundBesideIt(t *testing.T) {
	ctx := context.Background()
	svc, id, video := silentDune(t)
	lf := addFolder(t, svc.Store)
	v, err := AddVersion(ctx, svc.Store, id, VersionInput{Label: "German", LibraryFolderID: lf.ID, AudioLanguages: []string{"de"}}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(video)
	if err != nil {
		t.Fatal(err)
	}
	dir := v.FolderName + "/"
	writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(dir+"x.mp4")), string(raw))
	in := CopyAdoption{RelativePath: dir + "x.mp4"}
	if _, err := svc.AdoptMovieCopy(ctx, id, v.ID, in, domain.System); !errors.Is(err, ErrCopyChoice) {
		t.Fatalf("without sound: %v", err)
	}
	putSounds(t, lf, dir, "x.ger.ac3")
	if _, err := svc.AdoptMovieCopy(ctx, id, v.ID, in, domain.System); err != nil {
		t.Fatal(err)
	}
}
