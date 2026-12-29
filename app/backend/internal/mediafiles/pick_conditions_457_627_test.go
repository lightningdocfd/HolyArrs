package mediafiles

import (
	"slices"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// TestHandMadeConditions: a person builds a trait from conditions
// of every kind; bad ones are answered, never dropped.
func TestHandMadeConditions(t *testing.T) {
	good := OwnTrait{Name: "Kids Spain", Match: MatchSpecs, Terms: []string{"stale"}, Specs: []OwnSpec{
		{Kind: "language", Value: "es-es"},
		{Kind: "language", Value: "!original", Negate: false},
		{Kind: "source", Value: "web_dl,web_rip"},
		{Kind: "resolution", Value: "1080"},
		{Kind: "size", Value: "1-5"},
		{Kind: "release_type", Value: "season_pack"},
		{Kind: "year", Value: "1990-2030"},
		{Kind: "indexer_flag", Value: "internal"},
		{Kind: "name", Value: `(?<!AD[ ._-])\bCASTELLANO\b`},
	}}
	if err := CheckOwnTrait(&good); err != nil {
		t.Fatalf("a good trait was refused: %v", err)
	}
	if len(good.Terms) != 0 || good.Specs[0].Name == "" {
		t.Fatalf("terms not cleared or name not filled: %+v", good)
	}
	bad := [][]OwnSpec{
		nil,
		{{Kind: "language", Value: "klingon"}},
		{{Kind: "language", Value: "!any"}},
		{{Kind: "source", Value: "vhs"}},
		{{Kind: "resolution", Value: "1081"}},
		{{Kind: "size", Value: "8-2"}},
		{{Kind: "year", Value: "2030-1990"}},
		{{Kind: "name", Value: "("}},
		{{Kind: "name", Value: ""}},
		{{Kind: "flag", Value: "1"}},
		{{Kind: "indexer_flag", Value: "1"}},
		{{Kind: "indexer_flag", Value: ""}},
		make([]OwnSpec, SpecMaxHandTests+1),
	}
	for i, specs := range bad {
		tr := OwnTrait{Name: "x", Match: MatchSpecs, Specs: specs}
		if err := CheckOwnTrait(&tr); err == nil {
			t.Errorf("bad case %d was taken", i)
		}
	}
	// A name trait keeps no stray conditions.
	n := OwnTrait{Name: "n", Match: "name", Terms: []string{"x"}, Specs: []OwnSpec{{Kind: "name", Value: "y"}}}
	if err := CheckOwnTrait(&n); err != nil || n.Specs != nil {
		t.Fatalf("name trait: %v %+v", err, n.Specs)
	}
}

// TestHandMadeConditionsJudge: VO and Kids built by hand.
func TestHandMadeConditionsJudge(t *testing.T) {
	t.Cleanup(func() { SetOwnTraits(nil) })
	SetOwnTraits([]OwnTrait{
		{Meta: database.Meta{ID: 1}, Name: "Original", Match: MatchSpecs, Specs: []OwnSpec{{Name: "o", Kind: "language", Value: "original"}}},
		{Meta: database.Meta{ID: 2}, Name: "Latino", Match: MatchSpecs, Specs: []OwnSpec{{Name: "l", Kind: "language", Value: "es-419"}}},
		{Meta: database.Meta{ID: 3}, Name: "Castilian 1080p", Match: MatchSpecs, Specs: []OwnSpec{
			{Name: "c", Kind: "language", Value: "es-es"}, {Name: "r", Kind: "resolution", Value: "1080"}}},
		{Meta: database.Meta{ID: 4}, Name: "Not Latino", Match: MatchSpecs, Specs: []OwnSpec{{Name: "x", Kind: "language", Value: "!es-419"}}},
	})
	cases := []struct {
		id   int64
		name string
		want bool
	}{
		{1, "Movie.2020.1080p.WEB.H264-GRP", true},
		{1, "Movie.2020.FRENCH.1080p.WEB.H264-GRP", false},
		{2, "Movie.2020.LATINO.1080p.WEB.H264-GRP", true},
		{2, "Movie.2020.SPANISH.ES-LAT.1080p.WEB.H264-GRP", true},
		{2, "Movie.2020.CASTELLANO.1080p.WEB.H264-GRP", false},
		{2, "Movie.2020.SPANISH.1080p.WEB.H264-GRP", false},
		{3, "Movie.2020.CASTELLANO.1080p.WEB.H264-GRP", true},
		{3, "Movie.2020.CASTELLANO.2160p.WEB.H265-GRP", false},
		{3, "Movie.2020.DUAL.CASTELLANO.LATINO.1080p.WEB.H264-GRP", true},
		{4, "Movie.2020.CASTELLANO.1080p.WEB.H264-GRP", true},
		{4, "Movie.2020.LATINO.1080p.WEB.H264-GRP", false},
	}
	for _, c := range cases {
		p := releasename.Parse(c.name, releasename.Hints{})
		p.OriginalLanguage = "en"
		if got, why := ownMatches(c.id, p); got != c.want {
			t.Errorf("trait %d on %s = %v (%s), want %v", c.id, c.name, got, why, c.want)
		}
	}
}

// TestAudioDescriptionTrait: audio description is a trait for
// points, Never and Must have.
func TestAudioDescriptionTrait(t *testing.T) {
	for name, want := range map[string]bool{
		"Movie.2020.MULTi.AD.1080p.WEB.H264-GRP":          true,
		"Movie.2020.Audio.Description.1080p.WEB.H264-GRP": true,
		"Movie.2020.MULTi.1080p.WEB.H264-GRP":             false,
	} {
		if got, _ := traitMatches("audio_description", releasename.Parse(name, releasename.Hints{})); got != want {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
	r := GoodEveryday()
	r.Never = append(r.Never, "audio_description")
	if err := CheckPickRules("Kids", []string{"movie"}, r); err != nil {
		t.Fatalf("Never audio_description refused: %v", err)
	}
}

// TestSpanishVersions: Kids wants Spain's Spanish, not Latino.
func TestSpanishVersions(t *testing.T) {
	for name, want := range map[string]string{
		"Movie.2020.CASTELLANO.1080p":             releasename.SpanishSpain,
		"Movie.2020.ES-ES.1080p":                  releasename.SpanishSpain,
		"Movie.2020.LATINO.1080p":                 releasename.SpanishLatin,
		"Movie.2020.SPANISH.LAT.1080p":            releasename.SpanishLatin,
		"Movie.2020.ES-LAT.1080p":                 releasename.SpanishLatin,
		"Movie.2020.ES-419.1080p":                 releasename.SpanishLatin,
		"Movie.2020.DUAL.CASTELLANO.LATINO.1080p": releasename.SpanishBoth,
		"Movie.2020.SPANISH.1080p":                "",
		"La.La.Land.2016.1080p":                   "",
		"Movie.2020.ESP.1080p":                    "",
	} {
		if got := releasename.SpanishVersion(name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	if p := releasename.Parse("Movie.2020.ES-LAT.1080p.WEB.H264-GRP", releasename.Hints{}); !slices.Contains(p.Languages, "es") {
		t.Errorf("ES-LAT not read as Spanish: %v", p.Languages)
	}
	r := GoodEveryday()
	r.Language = LanguageRule{Wanted: []string{"es", "fr"}, OriginalOK: true, FrenchVersions: []string{"VFF"}, SpanishVersions: []string{releasename.SpanishSpain}}
	if err := CheckPickRules("Kids", []string{"movie"}, r); err != nil {
		t.Fatal(err)
	}
	bad := r
	bad.Language.SpanishVersions = []string{"MX"}
	if CheckPickRules("Kids", []string{"movie"}, bad) == nil {
		t.Error("unknown Spanish version taken")
	}
	for name, want := range map[string]string{
		"Movie.2020.CASTELLANO.1080p.WEB.H264-GRP":        "pass",
		"Movie.2020.LATINO.1080p.WEB.H264-GRP":            "fail",
		"Movie.2020.DUAL.CASTELLANO.LATINO.1080p.WEB-GRP": "pass",
		"Movie.2020.SPANISH.1080p.WEB.H264-GRP":           "warn",
		"Movie.2020.FRENCH.VFF.1080p.WEB.H264-GRP":        "",
	} {
		var v Verdict
		v.spanishVersion(releasename.Parse(name, releasename.Hints{}), r)
		got := ""
		if len(v.Reasons) > 0 {
			got = v.Reasons[0].Effect
		}
		if got != want {
			t.Errorf("%s: %q, want %q (%v)", name, got, want, v.Reasons)
		}
	}
	// A wanted version replaces an unknown one, never the other way.
	cur := CurrentOf("Movie.2020.SPANISH.1080p.WEB.H264-GRP", 0, time.Time{}, r)
	if spanishBetter(releasename.Parse("Movie.2020.CASTELLANO.1080p.WEB.H264-GRP", releasename.Hints{}), r, &cur) != 1 {
		t.Error("Castilian does not beat unknown Spanish")
	}
	cur = CurrentOf("Movie.2020.CASTELLANO.1080p.WEB.H264-GRP", 0, time.Time{}, r)
	if spanishBetter(releasename.Parse("Movie.2020.SPANISH.2160p.WEB.H265-GRP", releasename.Hints{}), r, &cur) != -1 {
		t.Error("unknown Spanish replaced Castilian")
	}
}
