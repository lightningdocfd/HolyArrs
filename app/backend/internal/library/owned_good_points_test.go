package library

import (
	"context"
	"database/sql"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// sizePoints are rules whose good enough points a file reaches, or misses,
// by its size, which its name says nothing about.
func sizePoints(t *testing.T, s *database.Store, points int) int64 {
	t.Helper()
	mediafiles.SetOwnTraits([]mediafiles.OwnTrait{{Meta: database.Meta{ID: 1}, Name: "Full size", Source: "import",
		Specs: []mediafiles.OwnSpec{{Name: "Full size", Kind: "size", Value: "3-5", Required: true}}}})
	t.Cleanup(func() { mediafiles.SetOwnTraits(nil) })
	id := languageRules(t, s, "Size points", nil)
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		var p mediafiles.PickRules
		if err := database.Get(context.Background(), tx, "pick_rules", id, &p); err != nil {
			return err
		}
		need := 100
		p.Body.Traits = []mediafiles.TraitPoints{{Trait: mediafiles.OwnTraitKey(1), Points: points}}
		p.Body.GoodEnoughPoints = &need
		return database.Update(tx, "pick_rules", &p, domain.System)
	}); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestAdoptedFileCountsThePointsOfItsSize(t *testing.T) {
	for points, good := range map[int]bool{100: true, 50: false} {
		s := open(t)
		lf := addFolder(t, s)
		id := frenchDune(t, s, lf, sizePoints(t, s, points))
		wantSlot(t, s, id, good)
	}
}

// The indexer flag kept with a File counts at the one-time check, together
// with its size, and a later look at the rules leaves it good enough.
func TestRecheckCountsThePointsOfTheIndexerFlag(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	rules := sizePoints(t, s, 40)
	mediafiles.SetOwnTraits([]mediafiles.OwnTrait{
		{Meta: database.Meta{ID: 1}, Name: "Full size", Source: "import", Specs: []mediafiles.OwnSpec{{Name: "Full size", Kind: "size", Value: "3-5", Required: true}}},
		{Meta: database.Meta{ID: 2}, Name: "Internal", Match: mediafiles.MatchSpecs, Specs: []mediafiles.OwnSpec{{Kind: "indexer_flag", Value: mediafiles.FlagInternal}}}})
	id := frenchDune(t, s, addFolder(t, s), rules)
	wantSlot(t, s, id, false)
	var v mediafiles.Version
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		var p mediafiles.PickRules
		if err := database.Get(ctx, tx, "pick_rules", rules, &p); err != nil {
			return err
		}
		p.Body.Traits = append(p.Body.Traits, mediafiles.TraitPoints{Trait: mediafiles.OwnTraitKey(2), Points: 60})
		if err := database.Update(tx, "pick_rules", &p, domain.System); err != nil {
			return err
		}
		sl := slotsOf(t, s, id)[0]
		if err := database.Get(ctx, tx, "versions", sl.VersionID, &v); err != nil {
			return err
		}
		_, err := tx.Exec(`UPDATE files SET media_info = json_set(media_info, '$.source_flags', json('["internal"]')) WHERE id = ?`, *sl.FileID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := (&Service{Store: s}).RecheckTrackPoints(ctx); err != nil {
		t.Fatal(err)
	}
	wantSlot(t, s, id, true)
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := goodEnoughTx(ctx, tx, v, true, domain.System)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	wantSlot(t, s, id, true)
}

// Files marked by the name alone are judged once again after the update. Only
// marked files are: nothing new is searched for.
func TestGoodEnoughPointsAreRecheckedOnce(t *testing.T) {
	for _, c := range []struct {
		name         string
		points       int
		before, good bool
		state, after mediafiles.SlotState
	}{
		{"enough", 100, false, true, mediafiles.SlotBetterWanted, mediafiles.SlotInLibrary},
		{"enough, not looking", 100, false, true, mediafiles.SlotInLibrary, mediafiles.SlotInLibrary},
		{"short", 50, false, false, mediafiles.SlotBetterWanted, mediafiles.SlotBetterWanted},
		{"short, not looking", 50, false, false, mediafiles.SlotInLibrary, mediafiles.SlotInLibrary},
		{"already good", -100, true, true, mediafiles.SlotInLibrary, mediafiles.SlotInLibrary},
		{"on hold", 100, false, true, mediafiles.SlotHeld, mediafiles.SlotHeld},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := open(t)
			ctx := context.Background()
			id := frenchDune(t, s, addFolder(t, s), sizePoints(t, s, c.points))
			mark := func() {
				t.Helper()
				if err := s.Write(ctx, func(tx *sql.Tx) error {
					_, err := tx.Exec("UPDATE slots SET state = ?, good_enough = ?", string(c.state), c.before)
					return err
				}); err != nil {
					t.Fatal(err)
				}
			}
			mark()
			svc := &Service{Store: s}
			if _, err := svc.RecheckTrackPoints(ctx); err != nil {
				t.Fatal(err)
			}
			if sl := slotsOf(t, s, id)[0]; sl.State != c.after || sl.GoodEnough != c.good {
				t.Fatalf("slot %+v, want %s good enough %v", sl, c.after, c.good)
			}
			mark()
			if n, err := svc.RecheckTrackPoints(ctx); err != nil || n != 0 {
				t.Fatalf("asked for a second time: %d %v", n, err)
			}
		})
	}
}

// Tracks read after the file is in the Library clear a mark, and never set one.
func TestTracksReadLaterCountForGoodEnough(t *testing.T) {
	for _, c := range []struct {
		name   string
		read   []string
		good   bool
		before mediafiles.SlotState
		after  mediafiles.SlotState
	}{
		{"enough", []string{"en", "ja"}, true, mediafiles.SlotBetterWanted, mediafiles.SlotInLibrary},
		{"short", []string{"en"}, false, mediafiles.SlotBetterWanted, mediafiles.SlotBetterWanted},
		{"short, not looking", []string{"en"}, false, mediafiles.SlotInLibrary, mediafiles.SlotInLibrary},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := open(t)
			ctx := context.Background()
			mediafiles.SetOwnTraits([]mediafiles.OwnTrait{{Meta: database.Meta{ID: 1}, Name: "Japanese", Source: "import",
				Specs: []mediafiles.OwnSpec{{Name: "Japanese", Kind: "language", Value: "ja", Required: true}}}})
			t.Cleanup(func() { mediafiles.SetOwnTraits(nil) })
			rules := languageRules(t, s, "Points", nil)
			id := frenchDune(t, s, addFolder(t, s), rules)
			if err := s.Write(ctx, func(tx *sql.Tx) error {
				var p mediafiles.PickRules
				if err := database.Get(ctx, tx, "pick_rules", rules, &p); err != nil {
					return err
				}
				need := 100
				p.Body.Traits = []mediafiles.TraitPoints{{Trait: mediafiles.OwnTraitKey(1), Points: 100}}
				p.Body.GoodEnoughPoints = &need
				if err := database.Update(tx, "pick_rules", &p, domain.System); err != nil {
					return err
				}
				if _, err := tx.Exec("UPDATE titles SET keep_up_to_date = 1"); err != nil {
					return err
				}
				_, err := tx.Exec("UPDATE slots SET state = ?, good_enough = 0", string(c.before))
				return err
			}); err != nil {
				t.Fatal(err)
			}
			info := map[string]any{"audio_languages": c.read, "audio_unknown": false, "inspection_status": "complete"}
			if err := (&Service{Store: s}).updateFileInspection(ctx, *slotsOf(t, s, id)[0].FileID, info, domain.System); err != nil {
				t.Fatal(err)
			}
			if sl := slotsOf(t, s, id)[0]; sl.State != c.after || sl.GoodEnough != c.good {
				t.Fatalf("slot %+v, want %s good enough %v", sl, c.after, c.good)
			}
		})
	}
}
