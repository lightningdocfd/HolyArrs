package shows

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// "E05-24" on a file is episode 5 of 24, so it never fills the 19 after it;
// "E01-E02" is one file with both.
func TestMapEpisodeFilesTakesNoBareRangeForMore(t *testing.T) {
	sh := metadata.Show{Name: "Some Drama"}
	for n := 1; n <= 24; n++ {
		sh.Episodes = append(sh.Episodes, metadata.Episode{Season: 1, Number: n})
	}
	for name, want := range map[string]int{"Some Drama E05-24 1080p.mkv": 1, "Some Drama E01-24 1080p.mkv": 1, "Some Drama E01-E02 1080p.mkv": 2,
		"Some Drama E01-24 1080p.strm": 1, "Some Drama E01-24 1080p.TS": 1, "Some.Drama.E03.E10.Protocol.mkv": 1} {
		if got := mapEpisodeFiles([]library.AdoptVideo{{Path: name, Size: 1 << 30}}, sh, "aired")[0]; len(got.Episodes) != want {
			t.Errorf("%s: %d episodes, want %d (%s)", name, len(got.Episodes), want, got.Why)
		}
	}
}
