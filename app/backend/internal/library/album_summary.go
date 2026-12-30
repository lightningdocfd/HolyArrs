package library

import (
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// summarise builds one album's summary from its pressings and track states.
func summarise(p mediafiles.Part, ps []domain.AlbumPressing, ts []trackState) AlbumSummary {
	a := AlbumSummary{ID: p.ID, MBID: p.SourceIDs["musicbrainz"], Name: p.Name, SecondaryTypes: p.SecondaryTypes, ReleaseDate: p.ReleaseDate,
		Included: p.Included, KeepUpToDate: p.KeepUpToDate, Dropped: p.DroppedAt != nil, Edition: p.Edition() != ""}
	if p.ReleaseType != nil {
		a.Type = *p.ReleaseType
	}
	if p.Disambiguation != nil {
		a.Disambiguation = *p.Disambiguation
	}
	if a.SecondaryTypes == nil {
		a.SecondaryTypes = []string{}
	}
	a.Pressings = len(ps)
	for _, pr := range ps {
		if pr.Chosen {
			a.Pressing, a.PressingID = pressingLabel(pr), pr.ID
		}
	}
	downloading, failed := 0, 0
	for _, t := range ts {
		// An included release no longer counts a track its edition dropped.
		// A release left out still shows what it holds (all of it dropped).
		if t.dropped && p.Included {
			continue
		}
		a.Tracks++
		switch mediafiles.SlotState(t.state) {
		case mediafiles.SlotInLibrary, mediafiles.SlotBetterWanted:
			if t.gone {
				a.FileMissing++
				if t.keep {
					a.FileMissingKept++
				}
			} else {
				a.InLibrary++
			}
			if t.state == string(mediafiles.SlotBetterWanted) {
				a.BetterWanted++
			}
		case mediafiles.SlotNotOutYet:
			a.NotOutYet++
		case mediafiles.SlotWanted, mediafiles.SlotSearching, mediafiles.SlotHeld, mediafiles.SlotRejected:
			if t.keep {
				a.Missing++
			}
		case mediafiles.SlotChosen, mediafiles.SlotDownloading, mediafiles.SlotStalled, mediafiles.SlotImporting:
			downloading++
		case mediafiles.SlotFailed, mediafiles.SlotNeedsADecision:
			failed++
		}
	}
	switch {
	case !a.Included:
		a.State = "not_included"
	case a.Tracks == 0:
		a.State = "no_tracks"
	case a.InLibrary == a.Tracks:
		a.State = "complete"
	case a.NotOutYet == a.Tracks:
		a.State = "not_out_yet"
	case !a.KeepUpToDate && a.InLibrary == 0:
		a.State = "not_kept"
	case a.InLibrary > 0:
		a.State = "partial"
	case a.Missing > 0 || a.FileMissing > 0: // "missing" always comes with a count
		a.State = "missing"
	case downloading > 0:
		a.State = "downloading"
	case failed > 0:
		a.State = "failed"
	case a.NotOutYet > 0:
		a.State = "not_out_yet"
	default:
		a.State = "not_kept"
	}
	return a
}
