package library

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A replaced file's name facts are dropped only when they name another
// resolution than its header.
func TestDropStaleRelease(t *testing.T) {
	cases := []struct {
		release, recorded, header string
		wantRelease, wantRecorded string
	}{
		{"Show.S01E02.1080p.WEB-DL-GRP", "WEBDL-1080p", "2160p", "Show - S01E02", ""},
		{"Show.S01E02.1080p.WEB-DL-GRP", "WEBDL-1080p", "1080p", "Show.S01E02.1080p.WEB-DL-GRP", "WEBDL-1080p"},
		{"Show.S01E02.WEB-DL-GRP", "WEBDL", "2160p", "Show.S01E02.WEB-DL-GRP", "WEBDL"},
		{"Show - S01E02", "DVD", "576p", "Show - S01E02", "DVD"},
		{"Show.S01E02.1080p.WEB-DL-GRP", "WEBDL-1080p", "", "Show.S01E02.1080p.WEB-DL-GRP", "WEBDL-1080p"},
	}
	for _, c := range cases {
		release, group := c.release, "GRP"
		f := mediafiles.File{RelativePath: "Show/Season 1/Show - S01E02.mkv", ReleaseName: &release, Group: &group}
		info := map[string]any{mediafiles.RecordedQualityKey: c.recorded, mediafiles.SourceFlagsKey: []any{"internal"}}
		if c.header != "" {
			info["resolution"] = c.header
		}
		dropStaleRelease(&f, info)
		rec, _ := info[mediafiles.RecordedQualityKey].(string)
		if *f.ReleaseName != c.wantRelease || rec != c.wantRecorded {
			t.Errorf("%+v: release %q recorded %q", c, *f.ReleaseName, rec)
		}
		if dropped := c.wantRecorded == ""; dropped != (f.Group == nil) {
			t.Errorf("%+v: group %v", c, f.Group)
		} else if _, kept := info[mediafiles.SourceFlagsKey]; kept == dropped {
			t.Errorf("%+v: indexer flags kept %v", c, kept)
		}
	}
}

// Which reads count as a file replaced in place (#1184).
func TestFileReplacedInPlace(t *testing.T) {
	stamp := func(size int64, mod string, res string) map[string]any {
		m := map[string]any{"inspection_size": size, "inspection_modified": mod}
		if res != "" {
			m["resolution"] = res
		}
		return m
	}
	cases := []struct {
		name    string
		old     map[string]any
		quality int
		fresh   map[string]any
		want    bool
	}{
		{"stamped, same file", stamp(10, "1", "1080p"), 1080, stamp(10, "1", "1080p"), false},
		{"stamped, new size", stamp(10, "1", "1080p"), 1080, stamp(20, "1", "1080p"), true},
		{"stamped, new time", stamp(10, "1", "1080p"), 1080, stamp(10, "2", "1080p"), true},
		{"no stamp, header 1080p to 2160p", map[string]any{"resolution": "1080p"}, 1080, stamp(20, "2", "2160p"), true},
		{"no stamp, same resolution", map[string]any{"resolution": "1080p"}, 1080, stamp(20, "2", "1080p"), false},
		{"no stamp, no header, quality 1080 to 2160p", map[string]any{}, 1080, stamp(20, "2", "2160p"), true},
		{"no stamp, no header, unknown quality", map[string]any{}, 0, stamp(20, "2", "2160p"), false},
		{"no stamp, SD 576 vs 480p", map[string]any{"resolution": "576p"}, 576, stamp(20, "2", "480p"), false},
		{"no stamp, new read has no header", map[string]any{"resolution": "1080p"}, 1080, stamp(20, "2", ""), false},
		{"nil facts", nil, 1080, stamp(20, "2", "2160p"), true},
	}
	for _, c := range cases {
		f := mediafiles.File{MediaInfo: c.old, Quality: mediafiles.Quality{Resolution: c.quality}}
		if got := fileReplacedInPlace(f, c.fresh); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

// Name facts that name another resolution than the header mark a stuck
// swapped file; a file's own name, or matching facts, do not.
func TestNamesOtherResolution(t *testing.T) {
	rel := "Show/Season 1/Show - S01E02.mkv"
	cases := []struct {
		release, recorded, header string
		want                      bool
	}{
		{"Show.S01E02.1080p.WEB-DL-GRP", "WEBDL-1080p", "2160p", true},
		{"Show.S01E02.1080p.WEB-DL-GRP", "", "2160p", true},
		{"Show - S01E02", "WEBDL-1080p", "2160p", true},
		{"Show.S01E02.1080p.WEB-DL-GRP", "WEBDL-1080p", "1080p", false},
		{"Show - S01E02", "", "2160p", false},
		{"Show.S01E02.WEB-DL-GRP", "WEBDL", "2160p", false},
		{"Show.S01E02.1080p.WEB-DL-GRP", "WEBDL-1080p", "", false},
	}
	for _, c := range cases {
		release := c.release
		f := mediafiles.File{RelativePath: rel, ReleaseName: &release}
		info := map[string]any{}
		if c.recorded != "" {
			info[mediafiles.RecordedQualityKey] = c.recorded
		}
		if c.header != "" {
			info["resolution"] = c.header
		}
		if got := namesOtherResolution(f, info); got != c.want {
			t.Errorf("%+v: got %v", c, got)
		}
		if *f.ReleaseName != c.release || len(info) == 0 && c.recorded != "" {
			t.Errorf("%+v: inputs were changed", c)
		}
	}
}
