package metadata

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
)

// Names kept before #3346 may be another country's (French "Divisé" for
// Split), and a released movie's texts are seldom read again by themselves.
// Such a text is still shown at once; its title is then read again in the
// background, one at a time, as a fetch-ahead, and only the first time.

// pickedKey marks kept texts whose names were picked by today's rule.
const pickedKey = "picked"

// severalCountries are the languages TMDB keeps for more than one country,
// the only ones where a name could have been borrowed.
var severalCountries = []string{"ar", "de", "es", "fr", "nl", "pt", "zh"}

const (
	againMax   = 20000            // titles waiting at most
	againFails = 3                // failed reads in a row before stopping
	againPause = 10 * time.Minute // then, before asking again
)

// oldPick says whether texts' name in lang may be another country's.
func oldPick(texts map[string]TitleText, lang string) bool {
	if _, ok := texts[pickedKey]; ok || textIn(texts, lang).Name == "" {
		return false
	}
	code, _, _ := strings.Cut(lang, "-")
	return slices.Contains(severalCountries, code)
}

// pickAgain queues titles (kind, TMDB id) for a new read. It never waits.
func (t *TMDB) pickAgain(refs ...[2]string) {
	if len(refs) == 0 {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if time.Now().Before(t.againAfter) {
		return
	}
	if t.again == nil {
		t.again = map[[2]string]bool{}
	}
	for _, ref := range refs {
		if !t.againDone[ref] && len(t.again) < againMax {
			t.again[ref] = true
		}
	}
	if !t.againOn && len(t.again) > 0 {
		t.againOn = true
		go t.readAgain()
	}
}

// readAgain reads the waiting titles one by one, in no fixed order, until
// none is left. A title that fails is passed over; when several fail in a
// row (the server is down or asks us to wait) the rest are dropped. After a
// pause, both are queued again when they are next shown.
func (t *TMDB) readAgain() {
	var bad [][2]string // failed in this run
	failed := 0         // in a row
	for {
		t.mu.Lock()
		if len(t.again) == 0 || failed >= againFails {
			for _, ref := range bad {
				delete(t.againDone, ref)
			}
			if len(bad) > 0 {
				t.againAfter = time.Now().Add(againPause)
			}
			t.again, t.againOn = nil, false
			t.mu.Unlock()
			return
		}
		var ref [2]string
		for ref = range t.again {
			break
		}
		delete(t.again, ref)
		if t.againDone == nil {
			t.againDone = map[[2]string]bool{}
		}
		t.againDone[ref] = true
		t.mu.Unlock()

		// NoCache: an old answer would be served now and read again on its own,
		// thousands of titles at the same time.
		ctx, cancel := context.WithTimeout(NoCache(Ahead(context.Background())), tmdbRefreshWait)
		var err error
		if ref[0] == "show" {
			_, err = t.ShowSummary(ctx, "tmdb:"+ref[1])
		} else {
			_, err = t.Movie(ctx, "tmdb:"+ref[1])
		}
		cancel()
		switch {
		case err == nil:
			failed = 0
			t.mu.Lock()
			if _, ok := t.texts[ref[0]+"|"+ref[1]][pickedKey]; ok {
				delete(t.againDone, ref)
			}
			t.mu.Unlock()
		case errors.Is(err, ErrNotFound), errors.Is(err, ErrShowNotFound):
			failed = 0
		default:
			failed++
			bad = append(bad, ref)
		}
	}
}
