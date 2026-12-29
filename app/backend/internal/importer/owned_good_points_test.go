package importer

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// japanesePoints makes the rules ask for points only a Japanese audio track
// gives a file whose name mentions no language.
func japanesePoints(t *testing.T, s *database.Store) {
	t.Helper()
	mediafiles.SetOwnTraits([]mediafiles.OwnTrait{{Meta: database.Meta{ID: 1}, Name: "Japanese", Source: "import",
		Specs: []mediafiles.OwnSpec{{Name: "Japanese", Kind: "language", Value: "ja", Required: true}}}})
	t.Cleanup(func() { mediafiles.SetOwnTraits(nil) })
	ctx := context.Background()
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		var id int64
		if err := tx.QueryRow("SELECT pick_rules_id FROM versions LIMIT 1").Scan(&id); err != nil {
			return err
		}
		var p mediafiles.PickRules
		if err := database.Get(ctx, tx, "pick_rules", id, &p); err != nil {
			return err
		}
		need := 100
		p.Body = mediafiles.GoodEveryday()
		p.Body.Traits = []mediafiles.TraitPoints{{Trait: mediafiles.OwnTraitKey(1), Points: 100}}
		p.Body.GoodEnoughPoints = &need
		return database.Update(tx, "pick_rules", &p, domain.System)
	}); err != nil {
		t.Fatal(err)
	}
}

func goodByPoints(t *testing.T, s *database.Store, slotID int64) {
	t.Helper()
	var sl mediafiles.Slot
	if err := database.Get(context.Background(), s.Read(), "slots", slotID, &sl); err != nil {
		t.Fatal(err)
	}
	if sl.FileID == nil || !sl.GoodEnough || sl.State != mediafiles.SlotInLibrary {
		t.Fatalf("slot %+v, want good enough in the Library", sl)
	}
}

func japaneseMovie(t *testing.T, w world) string {
	t.Helper()
	data, err := os.ReadFile(mkvFile(t, "tracks.mkv", "eng", "jpn"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(w.dl, relName+".mkv")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE downloads SET files_seen = json_array(json_object('name', ?, 'size', ?)) WHERE id = ?`, relName+".mkv", len(data), w.dlID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestImportCountsThePointsOfTheTracks(t *testing.T) {
	w := setup(t)
	japaneseMovie(t, w)
	japanesePoints(t, w.s)
	if _, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	goodByPoints(t, w.s, w.slotID)
}

// The indexer flag of the grabbed Release counts at import, alone or with the
// tracks, and again when the stored File is judged later.
func TestImportCountsThePointsOfTheIndexerFlag(t *testing.T) {
	for need, good := range map[int]bool{60: true, 100: true, 101: false} {
		w := setup(t)
		ctx := context.Background()
		japaneseMovie(t, w)
		japanesePoints(t, w.s)
		mediafiles.SetOwnTraits([]mediafiles.OwnTrait{
			{Meta: database.Meta{ID: 1}, Name: "Japanese", Source: "import", Specs: []mediafiles.OwnSpec{{Name: "Japanese", Kind: "language", Value: "ja", Required: true}}},
			{Meta: database.Meta{ID: 2}, Name: "Internal", Match: mediafiles.MatchSpecs, Specs: []mediafiles.OwnSpec{{Kind: "indexer_flag", Value: mediafiles.FlagInternal}}}})
		rules := mediafiles.GoodEveryday()
		rules.Traits = []mediafiles.TraitPoints{{Trait: mediafiles.OwnTraitKey(1), Points: 40}, {Trait: mediafiles.OwnTraitKey(2), Points: 60}}
		rules.GoodEnoughPoints = &need
		if err := w.s.Write(ctx, func(tx *sql.Tx) error {
			var id int64
			if err := tx.QueryRow("SELECT pick_rules_id FROM versions LIMIT 1").Scan(&id); err != nil {
				return err
			}
			var p mediafiles.PickRules
			if err := database.Get(ctx, tx, "pick_rules", id, &p); err != nil {
				return err
			}
			p.Body = rules
			if err := database.Update(tx, "pick_rules", &p, domain.System); err != nil {
				return err
			}
			src := &domain.Source{Name: "S", Protocol: "torrent", Format: "torznab", URL: "http://s", Kinds: []string{"movie"}, Categories: map[string][]int{}, State: "enabled", Extra: map[string]string{}}
			if _, err := database.Insert(tx, "sources", src, domain.System); err != nil {
				return err
			}
			rel := &domain.Release{SourceID: src.ID, Name: relName, Protocol: "torrent", FoundBy: "feed", State: "chosen", MatchedSlotIDs: []int64{w.slotID},
				Parsed: map[string]any{mediafiles.SourceFlagsKey: []string{mediafiles.FlagInternal}}, Verdict: map[string]any{}}
			if _, err := database.Insert(tx, "releases", rel, domain.System); err != nil {
				return err
			}
			_, err := tx.Exec("UPDATE downloads SET release_id = ? WHERE id = ?", rel.ID, w.dlID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := (&Importer{Store: w.s}).Import(ctx, w.dlID, false, domain.System); err != nil {
			t.Fatal(err)
		}
		var sl mediafiles.Slot
		if err := database.Get(ctx, w.s.Read(), "slots", w.slotID, &sl); err != nil {
			t.Fatal(err)
		}
		if sl.FileID == nil || sl.GoodEnough != good {
			t.Fatalf("%d points asked: slot %+v, want good enough %v", need, sl, good)
		}
		var f mediafiles.File
		if err := database.Get(ctx, w.s.Read(), "files", *sl.FileID, &f); err != nil {
			t.Fatal(err)
		}
		if later := mediafiles.OwnedFileReachesGoodEnough(f, *f.ReleaseName, mediafiles.Version{}, mediafiles.Title{}, rules); later != good {
			t.Errorf("%d points asked: good enough %v later, want %v", need, later, good)
		}
	}
}

func TestImportByHandCountsThePointsOfTheTracks(t *testing.T) {
	w := setup(t)
	path := japaneseMovie(t, w)
	japanesePoints(t, w.s)
	// A file is placed by hand only when no download is on its way.
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE slots SET state = 'wanted' WHERE id = ?", w.slotID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	rs, err := (&Importer{Store: w.s, SavePath: w.dl}).ImportByHand(context.Background(), []ByHandItem{{Path: path, SlotID: w.slotID}}, domain.System)
	if err != nil || len(rs) != 1 || rs[0].Outcome != "placed" {
		t.Fatalf("%+v %v", rs, err)
	}
	goodByPoints(t, w.s, w.slotID)
}

func TestShowImportCountsThePointsOfTheTracks(t *testing.T) {
	w := showSetup(t, []int{1}, ep(1))
	replaceShowDownloadWithAudioMP4(t, w, ep(1), "en", "ja")
	japanesePoints(t, w.s)
	if _, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	goodByPoints(t, w.s, w.slots[1])
}

// The name says H264 and earns the points with it; the file says AV1.
func TestPlacedFileKeepsThePointsOfItsName(t *testing.T) {
	for _, byHand := range []bool{false, true} {
		w := setup(t)
		path := filepath.Join(w.dl, relName+".mkv")
		sizedMKV(t, path, 1920, 1080)
		fi, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		japanesePoints(t, w.s)
		mediafiles.SetOwnTraits([]mediafiles.OwnTrait{{Meta: database.Meta{ID: 1}, Name: "H264", Source: "import",
			Specs: []mediafiles.OwnSpec{{Name: "H264", Kind: "name", Value: `\bH264\b`, Required: true}}}})
		state := "downloading"
		if byHand {
			state = "wanted"
		}
		if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
			if _, err := tx.Exec("UPDATE downloads SET files_seen = json_array(json_object('name', ?, 'size', ?))", relName+".mkv", fi.Size()); err != nil {
				return err
			}
			_, err := tx.Exec("UPDATE slots SET state = ?", state)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		im := &Importer{Store: w.s, SavePath: w.dl}
		if byHand {
			_, err = im.ImportByHand(context.Background(), []ByHandItem{{Path: path, SlotID: w.slotID}}, domain.System)
		} else {
			_, err = im.Import(context.Background(), w.dlID, false, domain.System)
		}
		if err != nil {
			t.Fatal(err)
		}
		goodByPoints(t, w.s, w.slotID)
	}
}
