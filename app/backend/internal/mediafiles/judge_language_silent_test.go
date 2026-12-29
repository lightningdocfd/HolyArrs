package mediafiles

import "testing"

// #3089: a file read in full that has no audio track holds no language. A
// read that may have missed a track leaves the file as it is.
func TestSilentFileHoldsNoLanguage(t *testing.T) {
	name := "Troll.2022.1080p.WEB-DL.H.264-AAA"
	facts := func(change map[string]any) map[string]any {
		f := map[string]any{"inspection_status": "complete", "container": "matroska",
			"audio_languages": []any{}, "audio_tracks": float64(0), "audio_unknown": true}
		for k, v := range change {
			f[k] = v
		}
		return f
	}
	italian := []string{"it"}
	for _, c := range []struct {
		why     string
		rule    LanguageRule
		version []string
		facts   map[string]any
		want    bool
	}{
		{"silent matroska", germanOnly, nil, facts(nil), false},
		{"silent mp4, fresh from the read", germanOnly, nil, facts(map[string]any{"container": "mp4", "audio_tracks": 0}), false},
		{"silent webm", germanOrOwn, nil, facts(map[string]any{"container": "webm"}), false},
		{"silent, only the Version asks", LanguageRule{}, italian, facts(nil), false},
		{"silent, nothing asked", LanguageRule{}, nil, facts(nil), true},
		{"partial read", germanOnly, nil, facts(map[string]any{"inspection_status": "partial"}), true},
		{"failed read", germanOnly, nil, facts(map[string]any{"inspection_status": "error"}), true},
		{"unsupported", germanOnly, nil, facts(map[string]any{"inspection_status": "unsupported"}), true},
		{"AVI can miss a track", germanOnly, nil, facts(map[string]any{"container": "avi"}), true},
		{"TS can miss a track", germanOnly, nil, facts(map[string]any{"container": "mpegts"}), true},
		{"old facts without a count", germanOnly, nil, map[string]any{"inspection_status": "complete", "container": "matroska", "audio_unknown": true}, true},
		{"an untagged track", germanOnly, nil, facts(map[string]any{"audio_tracks": float64(1)}), true},
	} {
		t.Run(c.why, func(t *testing.T) {
			bothKinds(t, c.rule, func(t *testing.T, rules PickRulesBody) {
				en := "en"
				ver, title := Version{AudioLanguages: c.version}, Title{OriginalLanguage: &en}
				if got := fileMeetsLanguage(name, c.facts, ver, title, rules); got != c.want {
					t.Errorf("fileMeetsLanguage = %v, want %v", got, c.want)
				}
				good, holds := ImportedFile(File{MediaInfo: c.facts}, name, ver, title, rules)
				if holds != c.want || good && !holds {
					t.Errorf("ImportedFile = %v, %v, want holds %v", good, holds, c.want)
				}
				shown := ScoreOwnedFile(File{MediaInfo: c.facts}, name, ver, title, rules).MeetsLanguage
				if shown != c.want {
					t.Errorf("MeetsLanguage shown = %v, want %v", shown, c.want)
				}
			})
		})
	}
}
