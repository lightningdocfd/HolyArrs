package mediafiles

import (
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// A File scores its indexer flag traits as the Release it came from did, so
// the same release is never an upgrade over its own File.
func TestIndexerFlagTraits(t *testing.T) {
	t.Cleanup(func() { SetOwnTraits(nil) })
	SetOwnTraits([]OwnTrait{
		{Meta: database.Meta{ID: 1}, Name: "Internal", Match: MatchSpecs, Specs: []OwnSpec{{Kind: "indexer_flag", Value: FlagInternal}}},
		{Meta: database.Meta{ID: 2}, Name: "Not scene", Match: MatchSpecs, Specs: []OwnSpec{{Kind: "indexer_flag", Value: FlagScene, Negate: true}}},
		{Meta: database.Meta{ID: 3}, Name: "Free 1080p", Match: MatchSpecs, Specs: []OwnSpec{
			{Kind: "indexer_flag", Value: FlagFreeleech}, {Kind: "indexer_flag", Value: FlagHalfleech}, {Kind: "resolution", Value: "1080"}}},
	})
	rules := GoodEveryday()
	rules.Traits = []TraitPoints{{Trait: OwnTraitKey(1), Points: 100}, {Trait: OwnTraitKey(2), Points: 10}, {Trait: OwnTraitKey(3), Points: 1}}
	rules.GoodEnoughAt = "720p_web"
	const name = "Dune.Part.Two.2024.1080p.WEB-DL.H264-GRP"
	for _, c := range []struct {
		flags []string
		want  int
	}{
		{nil, 10},
		{[]string{FlagInternal}, 110},
		{[]string{FlagScene}, 0},
		{[]string{FlagHalfleech, FlagInternal}, 111},
		{[]string{FlagFreeleech75}, 10},
	} {
		p := releasename.Parse(name, releasename.Hints{})
		p.SourceFlags = c.flags
		if got := sumPoints(p, rules); got != c.want {
			t.Errorf("release with %v: %d points, want %d", c.flags, got, c.want)
		}
		info := map[string]any{"torrent_name": name}
		if c.flags != nil {
			info[SourceFlagsKey] = c.flags
		}
		f := File{RelativePath: "Dune.mkv", MediaInfo: info}
		cur := CurrentOfOwnedFile(f, name, Version{}, Title{}, rules)
		if cur.Points != c.want || ScoreOwnedFile(f, name, Version{}, Title{}, rules).Points != c.want {
			t.Errorf("file with %v: %d points, want %d", c.flags, cur.Points, c.want)
		}
		if Gains(ReleaseFacts{Name: name, Parse: p}, rules, &cur) {
			t.Errorf("%v: the release gains over its own file", c.flags)
		}
		min := 50
		rules.GoodEnoughPoints = &min
		want := c.want >= min
		if got, _ := ImportedFile(f, name, Version{}, Title{}, rules); got != want {
			t.Errorf("import with %v: good enough %v, want %v", c.flags, got, want)
		}
		if got := OwnedFileReachesGoodEnough(f, name, Version{}, Title{}, rules); got != want {
			t.Errorf("file with %v: good enough %v, want %v", c.flags, got, want)
		}
		rules.GoodEnoughPoints = nil
	}
}

func TestSourceFlags(t *testing.T) {
	for _, c := range []struct {
		facts map[string]any
		want  []string
	}{
		{nil, nil},
		{map[string]any{SourceFlagsKey: []any{"internal", "scene"}}, []string{"internal", "scene"}},
		{map[string]any{"freeleech": true, "double_upload": true}, []string{"freeleech", "double_upload"}},
		{map[string]any{"freeleech": true, SourceFlagsKey: []any{"freeleech", "internal"}}, []string{"freeleech", "internal"}},
	} {
		if got := SourceFlags(c.facts); !slices.Equal(got, c.want) {
			t.Errorf("%v: %v, want %v", c.facts, got, c.want)
		}
	}
}
