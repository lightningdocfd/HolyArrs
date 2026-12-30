package mediaservers

import (
	"fmt"
	"testing"
)

// Every mix of Plex's part, session and track decisions: the headline never
// hides a re-encoded track, and never says Transcode when both are copied.
func TestPlexMethodEveryDecision(t *testing.T) {
	words := []string{"", "directplay", "directstream", "copy", "transcode"}
	sent := func(session, stream string) string {
		if session != "" {
			return session
		}
		return stream
	}
	for _, part := range words {
		for _, video := range words {
			for _, audio := range words {
				for _, videoTrack := range words {
					for _, audioTrack := range words {
						body := fmt.Sprintf(`<MediaContainer size="1"><Video type="movie" ratingKey="1"><User id="1"/><Session id="s"/>`+
							`<TranscodeSession videoDecision="%s" audioDecision="%s"/><Media><Part decision="%s">`+
							`<Stream streamType="1" selected="1" decision="%s"/><Stream streamType="2" selected="1" decision="%s"/>`+
							`</Part></Media></Video></MediaContainer>`, video, audio, part, videoTrack, audioTrack)
						plays, err := parsePlayback([]byte(body))
						if err != nil || len(plays) != 1 {
							t.Fatal(len(plays), err)
						}
						v, a := sent(video, videoTrack), sent(audio, audioTrack)
						for _, play := range plays {
							want := ""
							switch {
							case v == "transcode" || a == "transcode":
								want = "transcode"
							case v == "" || a == "": // unknown tracks: TestPlexPlaybackMethod
								continue
							case part == "directplay" || part == "" && v == "directplay" && a == "directplay":
								want = "direct_play"
							default:
								want = "direct_stream"
							}
							if play.method != want {
								t.Errorf("part %q, video %q, audio %q: %s, want %s", part, v, a, play.method, want)
							}
						}
					}
				}
			}
		}
	}
}
