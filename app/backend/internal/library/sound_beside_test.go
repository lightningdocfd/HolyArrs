package library

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func TestSoundBeside(t *testing.T) {
	for name, want := range map[string]bool{
		"Movie (2020).mka": true, "Movie (2020).ger.ac3": true, "movie (2020) - German.DTS": true, "Movie (2020)[fr].flac": true,
		"Movie (2020).srt": false, "Movie (2020)2.mka": false, "Other.mka": false, "theme.mp3": false, "Movie (2020).mkv": false,
	} {
		dir := t.TempDir()
		for _, f := range []string{"Movie (2020).mkv", name} {
			if err := os.WriteFile(filepath.Join(dir, f), nil, 0o666); err != nil {
				t.Fatal(err)
			}
		}
		if got, _, err := soundBeside(filepath.Dir(dir), filepath.Join(dir, "Movie (2020).mkv")); got != want || err != nil {
			t.Errorf("%s: %v %v", name, got, err)
		}
	}
	if _, _, err := soundBeside(os.TempDir(), filepath.Join(t.TempDir(), "gone", "Movie.mkv")); err == nil {
		t.Error("a folder that cannot be read says nothing")
	}
}

// silentDune is a French Dune in the Library whose file holds a picture and no
// sound, read as 1.4.17 did and taken for good enough then. It returns the
// video's path.
func silentDune(t *testing.T) (*Service, int64, string) {
	t.Helper()
	s := open(t)
	lf := addFolder(t, s)
	id := frenchDune(t, s, lf, languageRules(t, s, "French", []string{"fr"}))
	var f mediafiles.File
	if err := database.Get(context.Background(), s.Read(), "files", *slotsOf(t, s, id)[0].FileID, &f); err != nil {
		t.Fatal(err)
	}
	video := filepath.Join(lf.Path, filepath.FromSlash(f.RelativePath))
	raw := append(inspectionMP4Box("ftyp", []byte("isom\x00\x00\x00\x00isom")), inspectionMP4Box("moov", inspectionMP4Track("vide", "hvc1", "", "und"))...)
	if err := os.WriteFile(video, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	info, _ := InspectLibraryVideo(lf.Path, f.RelativePath, nil, false, "")
	if !mediafiles.NoAudioTrack(info) || importer.NeedsFacts(info) {
		t.Fatalf("the video is not silent: %+v", info)
	}
	svc := &Service{Store: s}
	if err := svc.updateFileInspection(context.Background(), f.ID, info, domain.System); err != nil {
		t.Fatal(err)
	}
	asBefore(t, s)
	return svc, id, video
}

// The one-time look after the update leaves a video alone whose sound lies
// beside it or that cannot be reached now, and a rescan follows what is on
// disk: the sound file, not the video, came or went.
func TestVideoWithItsSoundBesideStaysGoodEnough(t *testing.T) {
	ctx := context.Background()
	look := func(t *testing.T, svc *Service, id int64, good bool) {
		t.Helper()
		if _, err := svc.recheckWantedLanguage(ctx, domain.System); err != nil {
			t.Fatal(err)
		}
		wantSlot(t, svc.Store, id, good)
	}
	rescan := func(t *testing.T, svc *Service, id int64, good bool) {
		t.Helper()
		if _, err := svc.Rescan(ctx, domain.System); err != nil {
			t.Fatal(err)
		}
		wantSlot(t, svc.Store, id, good)
	}
	sound := func(video string) string { return video[:len(video)-len(filepath.Ext(video))] + ".fre.ac3" }
	put := func(t *testing.T, p string) {
		t.Helper()
		if err := os.WriteFile(p, []byte("x"), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("sound beside it, then gone", func(t *testing.T) {
		svc, id, video := silentDune(t)
		put(t, sound(video))
		look(t, svc, id, true)
		rescan(t, svc, id, true)
		if err := os.Remove(sound(video)); err != nil {
			t.Fatal(err)
		}
		rescan(t, svc, id, false)
	})
	t.Run("no sound, then some", func(t *testing.T) {
		svc, id, video := silentDune(t)
		look(t, svc, id, false)
		put(t, sound(video))
		rescan(t, svc, id, true)
	})
	t.Run("the drive is away, then back", func(t *testing.T) {
		svc, id, video := silentDune(t)
		away := filepath.Join(filepath.Dir(filepath.Dir(filepath.Dir(video))), "away")
		if err := os.Rename(filepath.Dir(video), away); err != nil {
			t.Fatal(err)
		}
		look(t, svc, id, true)
		if err := os.Rename(away, filepath.Dir(video)); err != nil {
			t.Fatal(err)
		}
		rescan(t, svc, id, false)
	})
}
