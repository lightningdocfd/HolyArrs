package library

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library/trashtest"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// TestApplyTrash: applying a profile makes synced traits with its points,
// keeps the person's own points, and a second sync updates in place.
func TestApplyTrash(t *testing.T) {
	st := open(t)
	ctx := context.Background()
	t.Cleanup(func() { mediafiles.SetOwnTraits(nil) })
	c := NewTrashGuides()
	c.Raw, c.API = trashtest.Serve(t, trashtest.Files)

	mine, err := CreateOwnTrait(ctx, st, OwnTraitInput{Name: "HEVC", Match: "name", Terms: []string{"hevc"}}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	body := mediafiles.GoodEveryday()
	body.Traits = append(body.Traits, mediafiles.TraitPoints{Trait: mediafiles.OwnTraitKey(mine.ID), Points: 7})
	p, err := CreatePickRules(ctx, st, PickRulesInput{Name: "Mine", Kinds: []string{"show"}, Body: body}, domain.System)
	if err != nil {
		t.Fatal(err)
	}

	res, err := ApplyTrash(ctx, st, c, p.ID, "sonarr", "p1", domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if res.Added != 4 || res.Updated != 0 || len(res.Skipped) != 1 {
		t.Fatalf("first sync: %+v", res)
	}
	b := res.PickRules.Body
	if b.Synced == nil || b.Synced.ProfileID != "p1" || b.MinPoints != 0 || b.GoodEnoughPoints == nil || *b.GoodEnoughPoints != 10000 || b.UpgradeMinPoints != 1 {
		t.Fatalf("rules: %+v", b)
	}
	points := map[string]int{}
	for _, tp := range b.Traits {
		points[tp.Trait] = tp.Points
	}
	if points[mediafiles.OwnTraitKey(mine.ID)] != 7 {
		t.Fatal("the person's own points were lost")
	}
	ts, _ := OwnTraits(ctx, st)
	names := map[string]bool{}
	for _, tr := range ts {
		names[tr.Name] = true
	}
	if !names["HEVC (shows)"] || !names["LQ"] {
		t.Fatalf("names: %v", names)
	}

	again, err := ApplyTrash(ctx, st, c, p.ID, "sonarr", "p1", domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if again.Added != 0 || again.Updated != 4 {
		t.Fatalf("re-sync: %+v", again)
	}
	if ts2, _ := OwnTraits(ctx, st); len(ts2) != len(ts) {
		t.Fatalf("re-sync made %d traits, had %d", len(ts2), len(ts))
	}
	if len(again.PickRules.Body.Traits) != len(b.Traits) {
		t.Fatalf("re-sync points list %d, was %d", len(again.PickRules.Body.Traits), len(b.Traits))
	}

	// A synced trait cannot be edited by hand.
	var synced mediafiles.OwnTrait
	for _, tr := range ts {
		if tr.Source == "trash" {
			synced = tr
		}
	}
	if _, err := UpdateOwnTrait(ctx, st, synced.ID, OwnTraitInput{Name: "X", Match: "name", Terms: []string{"x"}}, domain.System); err == nil {
		t.Fatal("a synced trait was edited")
	}
	if _, err := ApplyTrash(ctx, st, c, p.ID, "sonarr", "nope", domain.System); err != ErrTrashProfile {
		t.Fatalf("unknown profile: %v", err)
	}
}

// TestTrashResyncTakesMoreTests: a sync after an update that can run more
// tests adds the formats left out before and rewrites the traits already
// there in place, so their keys keep working in Quality Rules.
func TestTrashResyncTakesMoreTests(t *testing.T) {
	st := open(t)
	ctx := context.Background()
	t.Cleanup(func() { mediafiles.SetOwnTraits(nil) })
	c := NewTrashGuides()
	c.Raw, c.API = trashtest.Serve(t, map[string]string{
		"docs/json/radarr/quality-profiles/hd.json": `{"trash_id":"m1","name":"HD","cutoffFormatScore":100,"formatItems":{"Tier":"r1","Not original":"r2","Internal":"r3","AHD user":"r4"}}`,
		"docs/json/radarr/cf/tier.json": `{"trash_id":"r1","name":"Tier","trash_scores":{"default":1800},"specifications":[
			{"name":"BLURAY","implementation":"SourceSpecification","negate":false,"required":true,"fields":{"value":9}},
			{"name":"Not REMUX","implementation":"QualityModifierSpecification","negate":true,"required":true,"fields":{"value":5}}]}`,
		"docs/json/radarr/cf/orig.json": `{"trash_id":"r2","name":"Not original","trash_scores":{"default":-10000},"specifications":[
			{"name":"Not original","implementation":"LanguageSpecification","negate":true,"required":true,"fields":{"value":-2}}]}`,
		"docs/json/radarr/cf/internal.json": `{"trash_id":"r3","name":"Internal","trash_scores":{"default":25},"specifications":[
			{"name":"Internal","implementation":"IndexerFlagSpecification","negate":false,"required":true,"fields":{"value":32}}]}`,
		"docs/json/radarr/cf/ahd.json": `{"trash_id":"r4","name":"AHD user","trash_scores":{"default":10},"specifications":[
			{"name":"x264","implementation":"ReleaseTitleSpecification","negate":false,"required":true,"fields":{"value":"x264"}},
			{"name":"User","implementation":"IndexerFlagSpecification","negate":false,"required":false,"fields":{"value":1024}}]}`,
		"docs/json/radarr/cf-groups/none.json": `{"name":"None"}`,
	})
	var old int64
	if err := st.Write(ctx, func(tx *sql.Tx) (err error) {
		old, err = database.Insert(tx, "own_traits", &mediafiles.OwnTrait{Name: "Tier", Match: "name", Source: "trash", SourceID: "radarr:r1", Terms: []string{}, Specs: []mediafiles.OwnSpec{
			{Name: "BLURAY", Kind: "source", Value: "bluray,remux,disc_image", Required: true},
			{Name: "Not REMUX", Kind: "source", Value: "remux", Negate: true, Required: true}}}, domain.System)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	body := mediafiles.GoodEveryday()
	body.Traits = []mediafiles.TraitPoints{{Trait: mediafiles.OwnTraitKey(old), Points: 1800}}
	p, err := CreatePickRules(ctx, st, PickRulesInput{Name: "Movies", Kinds: []string{"movie"}, Body: body}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	res, err := ApplyTrash(ctx, st, c, p.ID, "radarr", "m1", domain.System)
	if err != nil || res.Added != 2 || res.Updated != 1 || len(res.Skipped) != 1 || res.Skipped[0].Name != "AHD user" {
		t.Fatalf("sync: %+v %v", res, err)
	}
	points := map[string]int{}
	for _, tp := range res.PickRules.Body.Traits {
		points[tp.Trait] = tp.Points
	}
	if len(points) != 3 || points[mediafiles.OwnTraitKey(old)] != 1800 {
		t.Fatalf("points: %v", points)
	}
	english := "en"
	ti := mediafiles.Title{OriginalLanguage: &english}
	for name, want := range map[string]int{
		"Film.2020.1080p.BluRay.x264-GRP":         1800,
		"Film.2020.1080p.BluRay.REMUX.AVC-GRP":    0,
		"Film.2020.1080p.WEB-DL.x264-GRP":         0,
		"Film.2020.GERMAN.1080p.BluRay.x264-GRP":  1800 - 10000,
		"Film.2020.FRENCH.1080p.WEB-DL.H264-GRP":  -10000,
		"Film.2020.ENGLISH.1080p.BluRay.x264-GRP": 1800,
	} {
		if got := mediafiles.CurrentOfTitleFile(name, 0, time.Time{}, nil, ti, res.PickRules.Body).Points; got != want {
			t.Errorf("%s: %d points, want %d", name, got, want)
		}
	}
	for want, info := range map[int]map[string]any{1825: {mediafiles.SourceFlagsKey: []any{"internal"}}, 1800: {}} {
		f := mediafiles.File{RelativePath: "Film.2020.1080p.BluRay.x264-GRP.mkv", MediaInfo: info}
		if got := mediafiles.ScoreOwnedFile(f, "Film.2020.1080p.BluRay.x264-GRP", mediafiles.Version{}, ti, res.PickRules.Body).Points; got != want {
			t.Errorf("file with %v: %d points, want %d", info, got, want)
		}
	}
}

// A TRaSH profile of 139 formats syncs them all; one of 300 keeps the 256
// strongest and names each one left out.
func TestApplyTrashManyFormats(t *testing.T) {
	for _, tc := range []struct{ n, kept, left int }{{139, 139, 0}, {300, 256, 44}} {
		files := map[string]string{}
		items := ""
		for i := 1; i <= tc.n; i++ {
			if i > 1 {
				items += ","
			}
			items += fmt.Sprintf(`"Format %03d":"f%d"`, i, i)
			files[fmt.Sprintf("docs/json/sonarr/cf/f%d.json", i)] = fmt.Sprintf(`{"trash_id":"f%d","name":"Format %03d","trash_scores":{"default":%d},
				"specifications":[{"name":"x","implementation":"ReleaseTitleSpecification","negate":false,"required":false,"fields":{"value":"\bTAG%03d\b"}}]}`, i, i, 10*i, i)
		}
		files["docs/json/sonarr/quality-profiles/big.json"] = `{"trash_id":"pb","name":"Big","minFormatScore":0,"cutoffFormatScore":10000,"minUpgradeFormatScore":1,"formatItems":{` + items + `}}`
		st := open(t)
		ctx := context.Background()
		t.Cleanup(func() { mediafiles.SetOwnTraits(nil) })
		c := NewTrashGuides()
		c.Raw, c.API = trashtest.Serve(t, files)
		body := mediafiles.GoodEveryday()
		body.Traits = nil
		p, err := CreatePickRules(ctx, st, PickRulesInput{Name: "Mine", Kinds: []string{"show"}, Body: body}, domain.System)
		if err != nil {
			t.Fatal(err)
		}
		res, err := ApplyTrash(ctx, st, c, p.ID, "sonarr", "pb", domain.System)
		if err != nil {
			t.Fatalf("%d formats: %v", tc.n, err)
		}
		if len(res.Scored) != tc.kept || len(res.Skipped) != tc.left {
			t.Fatalf("%d formats: scored %d (want %d), left out %d (want %d)", tc.n, len(res.Scored), tc.kept, len(res.Skipped), tc.left)
		}
	}
}
