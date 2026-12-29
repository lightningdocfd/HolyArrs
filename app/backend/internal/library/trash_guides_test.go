package library

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/library/trashtest"
)

// TestBuild: a profile brings its own formats and its default groups'
// ones; scores past the Pick rules bound are cut; a format with a test
// kind HolyArrs cannot run is skipped and named, never half-taken.
func TestBuild(t *testing.T) {
	c := NewTrashGuides()
	c.Raw, c.API = trashtest.Serve(t, trashtest.Files)
	d, err := c.Load(context.Background(), "sonarr")
	if err != nil {
		t.Fatal(err)
	}
	p, ok := d.Profile("p1")
	if !ok || p.Description != "Line one line two" || p.CutoffScore != 10000 {
		t.Fatalf("profile: %+v %v", p, ok)
	}
	plan := d.Build(p)
	got := map[string]int{}
	for _, pl := range plan.Traits {
		got[pl.Trait.Name] = pl.Points
		if pl.Trait.Source != "trash" || pl.Trait.SourceID == "" || len(pl.Trait.Specs) == 0 {
			t.Errorf("trait %+v lacks its source or tests", pl.Trait)
		}
	}
	want := map[string]int{"HEVC": -500, "Good group": 1700, "LQ": -20000, "Lang only": -10000}
	if len(got) != len(want) {
		t.Fatalf("traits %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %d, want %d", k, got[k], v)
		}
	}
	if len(plan.Skipped) != 1 || plan.Skipped[0].Name != "Old HD" || len(plan.Skipped[0].Kinds) != 1 || plan.Skipped[0].Kinds[0] != "year" {
		t.Fatalf("skipped: %+v", plan.Skipped)
	}
	for _, pl := range plan.Traits {
		if pl.Trait.Name == "Good group" {
			if s := pl.Trait.Specs[1]; s.Kind != "source" || s.Value != "web_dl" {
				t.Errorf("source test: %+v", s)
			}
		}
	}
}

// TestLoadUnknownApp refuses apps other than sonarr and radarr.
func TestLoadUnknownApp(t *testing.T) {
	if _, err := NewTrashGuides().Load(context.Background(), "lidarr"); err == nil {
		t.Fatal("lidarr was accepted")
	}
}

// TestTrashConvertKinds: language ids are read with each app's numbering,
// and release type, year and edition tests are taken only from the app that
// has them. An id with no language leaves the whole format out.
func TestTrashConvertKinds(t *testing.T) {
	cases := []struct{ app, impl, fields, kind, value, skip string }{
		{"sonarr", "LanguageSpecification", `{"value":-2}`, "language", "original", ""},
		{"sonarr", "LanguageSpecification", `{"value":4,"exceptLanguage":true}`, "language", "!de", ""},
		{"sonarr", "LanguageSpecification", `{"value":26}`, "language", "ar", ""},
		{"radarr", "LanguageSpecification", `{"value":26}`, "language", "hi", ""},
		{"radarr", "LanguageSpecification", `{"value":-1}`, "language", "any", ""},
		{"radarr", "LanguageSpecification", `{"value":37}`, "language", "es-419", ""},
		{"sonarr", "LanguageSpecification", `{"value":0}`, "", "", "language"},
		{"sonarr", "LanguageSpecification", `{"value":999}`, "", "", "language"},
		{"sonarr", "ReleaseTypeSpecification", `{"value":3}`, "release_type", "season_pack", ""},
		{"radarr", "ReleaseTypeSpecification", `{"value":3}`, "", "", "release type"},
		{"radarr", "YearSpecification", `{"min":1990,"max":1999}`, "year", "1990-1999", ""},
		{"radarr", "EditionSpecification", `{"value":"IMAX"}`, "edition", "IMAX", ""},
		{"sonarr", "IndexerFlagSpecification", `{"value":8}`, "indexer_flag", "internal", ""},
		{"radarr", "IndexerFlagSpecification", `{"value":32}`, "indexer_flag", "internal", ""},
		{"radarr", "IndexerFlagSpecification", `{"value":1024}`, "", "", "indexer flag"},
	}
	for _, c := range cases {
		var s TrashSpec
		if err := json.Unmarshal([]byte(`{"name":"x","implementation":"`+c.impl+`","fields":`+c.fields+`}`), &s); err != nil {
			t.Fatal(err)
		}
		name := TrashSpec{Name: "HEVC", Implementation: "ReleaseTitleSpecification"}
		name.Fields.Value = json.RawMessage(`"HEVC"`)
		specs, kinds := trashConvert(c.app, []TrashSpec{name, s})
		if c.skip != "" {
			if len(kinds) != 1 || kinds[0] != c.skip {
				t.Errorf("%s %s %s: skipped %v, want %s", c.app, c.impl, c.fields, kinds, c.skip)
			}
			continue
		}
		if len(kinds) != 0 || len(specs) != 2 || specs[1].Kind != c.kind || specs[1].Value != c.value {
			t.Errorf("%s %s %s: %+v %v, want %s=%s", c.app, c.impl, c.fields, specs, kinds, c.kind, c.value)
		}
	}
}
