package mediafiles

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// A file just placed gets the points of its stored group, as on later looks.
func TestImportedFileReadsTheStoredGroup(t *testing.T) {
	SetOwnTraits([]OwnTrait{{Meta: database.Meta{ID: 1}, Name: "Good groups", Match: "group", Terms: []string{"GOODA"}}})
	t.Cleanup(func() { SetOwnTraits(nil) })
	rules, need := GoodEveryday(), 50
	rules.GoodEnoughAt, rules.GoodEnoughPoints = "1080p_web", &need
	rules.Traits = []TraitPoints{{Trait: OwnTraitKey(1), Points: 100}}
	name, group := "Copper.Valley.S01E01 WEBDL-1080p", "GOODA"
	f := File{MediaInfo: map[string]any{}, Group: &group}
	later := OwnedFileReachesGoodEnough(f, name, Version{}, Title{}, rules)
	if ge, _ := ImportedFile(File{Group: &group, MediaInfo: f.MediaInfo}, name, Version{}, Title{}, rules); !ge || ge != later {
		t.Errorf("at import %v, later %v, want true", ge, later)
	}
	if ge, _ := ImportedFile(File{MediaInfo: f.MediaInfo}, name, Version{}, Title{}, rules); ge {
		t.Error("good enough without the group's points")
	}
}
