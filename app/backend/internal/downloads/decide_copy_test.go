package downloads

import (
	"encoding/json"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// The on-disk side reads a stored File the way the importer writes one:
// quality.audio is a word and the play length is in runtime_seconds.
func TestDecisionCopyReadsStoredFile(t *testing.T) {
	qual, err := json.Marshal(mediafiles.Quality{Resolution: 2160, Source: "bluray", Codec: "h265", HDR: []string{"dv"}, Audio: "dts_hd_ma"})
	if err != nil {
		t.Fatal(err)
	}
	info := `{"edition":"IMAX","runtime_seconds":9120,"audio_channels":"5.1","audio_codec":"dts"}`
	got := buildFileDecisionCopy("The.Dark.Knight.2008.IMAX.mkv", 35561900680, string(qual), info, "E")
	if got.Size != 35561900680 || got.Runtime != 152 {
		t.Fatalf("size/runtime = %d/%d", got.Size, got.Runtime)
	}
	r := got.Read
	if r == nil || r.Resolution != 2160 || r.Source != "bluray" || r.Channels != "5.1" || r.Group != "E" || len(r.Edition) != 1 || r.Edition[0] != "IMAX" {
		t.Fatalf("read = %+v", r)
	}
	// A file nobody inspected still shows what is known.
	if bare := buildFileDecisionCopy("x.mkv", 1, "{}", "{}", ""); bare.Runtime != 0 || bare.Name != "x.mkv" {
		t.Fatalf("bare = %+v", bare)
	}
}

// Only a card with arrived files compares them.
func TestDecisionCompareOnlyWhenDownloaded(t *testing.T) {
	id := int64(1)
	for why, want := range map[string]bool{"conflict": true, "not_replaced": true, "taken": true, "ran_out": false, "not_sent": false, "link_refused": false, "other": false} {
		if got := downloaded(DecisionView{Why: why, DownloadID: &id}); got != want {
			t.Errorf("%s: %v, want %v", why, got, want)
		}
		if downloaded(DecisionView{Why: why}) {
			t.Errorf("%s with no download compares", why)
		}
	}
}
