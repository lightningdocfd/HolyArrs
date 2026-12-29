package library

import (
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func TestOldAppFlags(t *testing.T) {
	for _, c := range []struct {
		app  string
		bits int64
		want []string
	}{
		{"sonarr", 0, nil},
		{"sonarr", 1 | 8, []string{"freeleech", "internal"}},
		{"radarr", 8 | 32, []string{"golden", "internal"}},
		{"radarr", 64 | 1024, nil}, // Radarr's two retired flags
		{"radarr", 2048 | 1<<40, []string{"nuked"}},
		{"radarr", -1 << 62, nil},
		{"lidarr", 1, nil},
	} {
		if got := OldAppFlags(c.app, c.bits); !slices.Equal(got, c.want) {
			t.Errorf("%s %d: %v, want %v", c.app, c.bits, got, c.want)
		}
	}
}

// Only an adopted File without flags of its own takes the old app's.
func TestTakeOldReleaseFlags(t *testing.T) {
	name := "a"
	old := OldRelease{Flags: []string{"internal"}}
	for _, c := range []struct {
		why, origin string
		info        map[string]any
		want        []string
	}{
		{"adopted", "adopted", nil, []string{"internal"}},
		{"adopted with its own", "adopted", map[string]any{mediafiles.SourceFlagsKey: []any{"scene"}}, []string{"scene"}},
		{"imported", "imported", map[string]any{}, nil},
	} {
		f := mediafiles.File{Origin: c.origin, RelativePath: "a.mkv", ReleaseName: &name, MediaInfo: c.info}
		changed := takeOldRelease(&f, old)
		if got := mediafiles.SourceFlags(f.MediaInfo); !slices.Equal(got, c.want) || changed != (c.why == "adopted") {
			t.Errorf("%s: %v changed %v", c.why, got, changed)
		}
		if takeOldRelease(&f, old) {
			t.Errorf("%s: a second move changed it again", c.why)
		}
	}
}

// A file never renamed after its import that is swapped for one of another
// resolution does not keep the indexer flags of the file before it.
func TestSwappedFileLosesFlags(t *testing.T) {
	for header, kept := range map[string]bool{"2160p": false, "1080p": true, "": true} {
		name := "Film.2020.1080p.WEB-DL.H264-GRP"
		f := mediafiles.File{RelativePath: "Film (2020)/" + name + ".mkv", ReleaseName: &name}
		info := map[string]any{mediafiles.SourceFlagsKey: []any{"internal"}, "resolution": header}
		if namesOtherResolution(f, info) == kept {
			t.Errorf("%s: seen as swapped %v", header, kept)
		}
		dropStaleRelease(&f, info)
		if got := len(mediafiles.SourceFlags(info)) > 0; got != kept || *f.ReleaseName != name {
			t.Errorf("%s: flags kept %v, release %s", header, got, *f.ReleaseName)
		}
	}
}
