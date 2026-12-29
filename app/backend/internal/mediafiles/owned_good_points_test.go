package mediafiles

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// A file in the Library with enough points shown for it is good enough: the
// audio tracks and the size count as well as the name. They take nothing away
// from a file its name makes good enough.
func TestOwnedFileGoodEnoughByThePointsShown(t *testing.T) {
	lang := func(code string, required bool) OwnSpec {
		return OwnSpec{Name: code, Kind: "language", Value: code, Required: required}
	}
	own := func(id int64, name string, specs ...OwnSpec) OwnTrait {
		return OwnTrait{Meta: database.Meta{ID: id}, Name: name, Source: "import", Specs: specs}
	}
	SetOwnTraits([]OwnTrait{
		own(1, "English", lang("en", true)),
		own(2, "English and Japanese", lang("en", true), lang("ja", true)),
		own(3, "English or Japanese", lang("en", false), lang("ja", false)),
		own(4, "German", lang("de", true)),
		own(5, "Small", OwnSpec{Name: "Small", Kind: "size", Value: "0-2", Required: true}),
	})
	t.Cleanup(func() { SetOwnTraits(nil) })
	both := []TraitPoints{{Trait: OwnTraitKey(1), Points: 200}, {Trait: OwnTraitKey(2), Points: 300}}
	name := "Show - S01E06 - Title Bluray-1080p"
	for _, c := range []struct {
		why     string
		name    string
		traits  []TraitPoints
		points  int // good enough points
		facts   map[string]any
		size    int64
		version []string
		shown   int
		good    bool
	}{
		{"both tracks", name, both, 400, audioFacts("en", "ja"), 0, nil, 500, true},
		{"the second track missing", name, both, 400, audioFacts("en"), 0, nil, 200, false},
		{"tracks not read", name, both, 400, nil, 0, nil, 0, false},
		{"a track in no known language", name, both, 400, audioFacts("?"), 0, nil, 0, false},
		{"either language is enough", name, []TraitPoints{{Trait: OwnTraitKey(3), Points: 400}}, 400, audioFacts("ja"), 0, nil, 400, true},
		{"good by the name, whatever the tracks say", "Show.S01E06.German.1080p.BluRay.x264-GRP",
			[]TraitPoints{{Trait: OwnTraitKey(4), Points: 500}}, 400, audioFacts("en"), 0, nil, 0, true},
		{"negative points from a track", name, []TraitPoints{{Trait: OwnTraitKey(1), Points: 500}, {Trait: OwnTraitKey(4), Points: -200}},
			400, audioFacts("en", "de"), 0, nil, 300, false},
		{"points from the size", name, []TraitPoints{{Trait: OwnTraitKey(5), Points: 500}}, 400, nil, 1 << 30, nil, 500, true},
		{"negative points from the size", name, []TraitPoints{{Trait: OwnTraitKey(1), Points: 500}, {Trait: OwnTraitKey(5), Points: -200}},
			400, audioFacts("en"), 1 << 30, nil, 300, false},
		{"the Version's audio is missing", name, []TraitPoints{{Trait: OwnTraitKey(1), Points: 500}}, 400, audioFacts("en"), 0, []string{"ja"}, 500, false},
		{"the Version's audio is there", name, both, 400, audioFacts("en", "ja"), 0, []string{"ja"}, 500, true},
		{"no good enough points", name, []TraitPoints{{Trait: OwnTraitKey(1), Points: -10}}, 0, audioFacts("en"), 0, nil, -10, true},
	} {
		rules := GoodEveryday()
		rules.Traits, rules.GoodEnoughPoints = c.traits, &c.points
		if c.points == 0 {
			rules.GoodEnoughPoints = nil
		}
		f := File{RelativePath: c.name + ".mkv", MediaInfo: c.facts, Size: c.size}
		v := Version{AudioLanguages: c.version}
		if got := ScoreOwnedFile(f, c.name, v, Title{}, rules).Points; got != c.shown {
			t.Errorf("%s: %d points shown, want %d", c.why, got, c.shown)
		}
		if got := OwnedFileReachesGoodEnough(f, c.name, v, Title{}, rules); got != c.good {
			t.Errorf("%s: good enough %v, want %v", c.why, got, c.good)
		}
	}
}
