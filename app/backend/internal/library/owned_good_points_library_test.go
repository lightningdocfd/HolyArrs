package library

import (
	"context"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A long show is checked in several writes. One that fails keeps what the
// writes before it cleared, and the next start does the rest.
func TestLongShowIsRecheckedInSteps(t *testing.T) {
	s, ctx := open(t), context.Background()
	rules := sizePoints(t, s, 100)
	seedShowRenameEpisodes(t, s, t.TempDir(), 120)
	runSQL(t, s, "UPDATE versions SET pick_rules_id = ?", rules)
	runSQL(t, s, "UPDATE files SET size = ?, release_name = 'Example.Show.S01E01.1080p.WEB-DL.H.264-GRP'", int64(4)<<30)
	runSQL(t, s, "UPDATE slots SET state = 'better_wanted', good_enough = 0, file_id = (SELECT f.id FROM files f WHERE f.slot_ids = '[' || slots.id || ']')")
	runSQL(t, s, "CREATE TRIGGER stop_here BEFORE UPDATE ON slots WHEN OLD.id = 80 BEGIN SELECT RAISE(ABORT, 'stop'); END")
	good := func(want int) {
		t.Helper()
		var n int
		if err := s.Read().QueryRow("SELECT count(*) FROM slots WHERE good_enough = 1 AND state = 'in_library'").Scan(&n); err != nil || n != want {
			t.Fatalf("%d episodes good enough, want %d, %v", n, want, err)
		}
	}
	svc := &Service{Store: s}
	if _, err := svc.RecheckTrackPoints(ctx); err == nil {
		t.Fatal("the stopped write gave no error")
	}
	good(50)
	runSQL(t, s, "DROP TRIGGER stop_here")
	if n, err := svc.RecheckTrackPoints(ctx); n != 70 || err != nil {
		t.Fatalf("%d changed, %v", n, err)
	}
	good(120)
	if n, err := svc.RecheckTrackPoints(ctx); n != 0 || err != nil {
		t.Fatalf("again: %d changed, %v", n, err)
	}
}

// Each Version is judged by its own rules, so the 4K copy may keep looking
// while the HD one is done.
func TestRecheckJudgesEachVersionByItsRules(t *testing.T) {
	s, ctx := open(t), context.Background()
	lf := addFolder(t, s)
	enough, more := sizePoints(t, s, 100), languageRules(t, s, "More points", nil)
	runSQL(t, s, `UPDATE pick_rules SET body = (SELECT json_set(body, '$.good_enough_points', 500) FROM pick_rules WHERE id = ?) WHERE id = ?`, enough, more)
	id := frenchDune(t, s, lf, enough)
	v, err := AddVersion(ctx, s, id, VersionInput{Label: "4K", LibraryFolderID: lf.ID, PickRulesID: more}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	runSQL(t, s, `INSERT INTO files (slot_ids, version_id, relative_path, size, added_at, quality, languages, media_info, release_name, origin, placed_by, role, state, created_at, created_by, updated_at, updated_by)
		SELECT '[]', ?, 'Dune 4K/Dune.Part.Two.2024.2160p.WEB-DL.H.265-GRP.mkv', size, added_at, quality, languages, media_info, 'Dune.Part.Two.2024.2160p.WEB-DL.H.265-GRP', origin, placed_by, role, state, created_at, created_by, updated_at, updated_by FROM files`, v.ID)
	runSQL(t, s, "UPDATE slots SET state = 'better_wanted', good_enough = 0, file_id = (SELECT id FROM files WHERE version_id = slots.version_id)")
	if n, err := (&Service{Store: s}).RecheckTrackPoints(ctx); n != 1 || err != nil {
		t.Fatalf("%d changed, %v", n, err)
	}
	for _, sl := range slotsOf(t, s, id) {
		if sl.GoodEnough != (sl.VersionID != v.ID) || (sl.State == mediafiles.SlotInLibrary) != sl.GoodEnough {
			t.Fatalf("slot %+v", sl)
		}
	}
}

// A File missing during the one check, such as on a drive that is off, loses its
// mark too, for the check never runs again. Its Slot keeps looking: the File may
// be gone for good.
func TestRecheckOfAMissingFileKeepsLooking(t *testing.T) {
	s := open(t)
	id := frenchDune(t, s, addFolder(t, s), sizePoints(t, s, 100))
	runSQL(t, s, "UPDATE slots SET state = 'better_wanted', good_enough = 0")
	runSQL(t, s, "UPDATE files SET state = 'missing'")
	if _, err := (&Service{Store: s}).RecheckTrackPoints(context.Background()); err != nil {
		t.Fatal(err)
	}
	if sl := slotsOf(t, s, id)[0]; sl.State != mediafiles.SlotBetterWanted || !sl.GoodEnough {
		t.Fatalf("slot %+v", sl)
	}
}

// A File still short keeps its Slot as it is, also with Keep up to date off, and
// a Slot whose hold ended after the check rests at the next read of the tracks.
func TestClearingMarksChangesNothingElse(t *testing.T) {
	s, ctx := open(t), context.Background()
	svc := &Service{Store: s}
	id := frenchDune(t, s, addFolder(t, s), sizePoints(t, s, 50))
	runSQL(t, s, "UPDATE slots SET state = 'better_wanted', good_enough = 0, last_reason = 'as it was'")
	runSQL(t, s, "UPDATE titles SET keep_up_to_date = 0")
	if n, err := svc.RecheckTrackPoints(ctx); n != 0 || err != nil {
		t.Fatalf("%d changed, %v", n, err)
	}
	if sl := slotsOf(t, s, id)[0]; sl.State != mediafiles.SlotBetterWanted || *sl.LastReason != "as it was" {
		t.Fatalf("slot %+v", sl)
	}
	runSQL(t, s, `UPDATE pick_rules SET body = json_set(body, '$.good_enough_points', 50)`)
	runSQL(t, s, "UPDATE slots SET good_enough = 1") // held during the check, then let go
	info := map[string]any{"inspection_status": "complete", "container": "mp4", "audio_languages": []string{"ja"}, "audio_tracks": 1, "first_audio_language": "ja"}
	if err := svc.updateFileInspection(ctx, *slotsOf(t, s, id)[0].FileID, info, domain.System); err != nil {
		t.Fatal(err)
	}
	wantSlot(t, s, id, true)
	if why := slotsOf(t, s, id)[0].LastReason; *why != "the points of its file were counted again" {
		t.Fatalf("reason %q", *why)
	}
}

// With only points asked, a new read of the tracks clears a mark and never
// sets one: a File the app was content with starts no search.
func TestNewTrackReadNeverStartsASearch(t *testing.T) {
	s, ctx := open(t), context.Background()
	id := frenchDune(t, s, addFolder(t, s), sizePoints(t, s, 100))
	mediafiles.SetOwnTraits([]mediafiles.OwnTrait{{Meta: database.Meta{ID: 1}, Name: "Japanese", Source: "import",
		Specs: []mediafiles.OwnSpec{{Name: "Japanese", Kind: "language", Value: "ja", Required: true}}}})
	runSQL(t, s, "UPDATE slots SET state = 'better_wanted', good_enough = 0")
	for _, c := range []struct {
		lang string
		good bool
	}{{"de", false}, {"ja", true}, {"de", true}} {
		info := map[string]any{"inspection_status": "complete", "container": "mp4", "audio_languages": []string{c.lang}, "audio_tracks": 1, "first_audio_language": c.lang}
		if err := (&Service{Store: s}).updateFileInspection(ctx, *slotsOf(t, s, id)[0].FileID, info, domain.System); err != nil {
			t.Fatal(err)
		}
		wantSlot(t, s, id, c.good)
	}
}
