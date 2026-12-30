package shows

import (
	"context"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// InfosOf builds Info for many shows in a fixed number of queries instead of
// running per-show lookups in a loop.
func InfosOf(ctx context.Context, db database.Lister, ts []mediafiles.Title) (map[int64]*Info, error) {
	out := make(map[int64]*Info, len(ts))
	if len(ts) == 0 {
		return out, nil
	}
	now := time.Now()
	naming, namingErr := mediafiles.ReadNaming(ctx, db)

	allIDs := make([]int64, 0, len(ts))
	plainIDs := make([]int64, 0, len(ts))
	grouped := map[int64]bool{}
	for _, t := range ts {
		allIDs = append(allIDs, t.ID)
		if strOrEmpty(t.EpisodeGroupID) != "" {
			grouped[t.ID] = true
		} else {
			plainIDs = append(plainIDs, t.ID)
		}
	}

	seasonsByTitle := map[int64][]SeasonSummary{}
	if len(plainIDs) > 0 {
		partRows, err := mediafiles.ShowSeasonRows(ctx, db, plainIDs)
		if err != nil {
			return nil, err
		}
		partIdx := make(map[int64]struct {
			titleID int64
			idx     int
		}, len(partRows))
		for _, r := range partRows {
			ss := seasonsByTitle[r.TitleID]
			partIdx[r.ID] = struct {
				titleID int64
				idx     int
			}{titleID: r.TitleID, idx: len(ss)}
			seasonsByTitle[r.TitleID] = append(ss, SeasonSummary{Number: r.Number, Name: r.Name, OtherNames: r.OtherNames, KeepUpToDate: r.KeepUpToDate, Dropped: r.Dropped})
		}
		if len(partIdx) > 0 {
			epRows, err := mediafiles.ShowEpisodeRows(ctx, db, plainIDs)
			if err != nil {
				return nil, err
			}
			for _, ep := range epRows {
				loc, ok := partIdx[ep.PartID]
				if !ok {
					continue
				}
				ss := seasonsByTitle[loc.titleID]
				ss[loc.idx].tally(ep.AirDate, ep.AirDay, ep.KeepUpToDate, ep.SlotState, ep.HasFile, now)
				ss[loc.idx].countGone(ep.FileGone, ep.KeepUpToDate, ep.SlotState)
				ss[loc.idx].Issues = addStatusIssue(ss[loc.idx].Issues, ep.SlotState, ep.LastReason)
			}
		}
	}

	// Grouped shows use custom TMDB episode-group ordering; resolve them via
	// the single-show path so group ordering stays identical.
	for _, t := range ts {
		if !grouped[t.ID] {
			continue
		}
		ss, err := Seasons(ctx, db, t.ID, now)
		if err != nil {
			return nil, err
		}
		seasonsByTitle[t.ID] = ss
	}

	lastAired, err := mediafiles.ShowLastAired(ctx, db, allIDs, now)
	if err != nil {
		return nil, err
	}

	for _, t := range ts {
		ss := seasonsByTitle[t.ID]
		if ss == nil {
			ss = []SeasonSummary{}
		}
		si := &Info{DetailsSource: t.MetadataSource, EpisodeOrder: strOrEmpty(t.EpisodeOrder), SeasonChoice: strOrEmpty(t.SeasonChoice), NewSeasons: t.NewPartsPolicy, PackWindow: t.PackWindow,
			Status: t.Status, Network: strOrEmpty(t.Network), AirTime: strOrEmpty(t.AirTime), TimeZone: strOrEmpty(t.TimeZone), Seasons: ss}
		si.SeasonFolders = t.SeasonFolders
		if namingErr == nil {
			ns := naming
			si.NamingSeasonFolders = ns.SeasonFolders
			ns.SeasonFolders = true
			facts := mediafiles.NameFacts{Title: t.Name, TMDB: t.SourceIDs["tmdb"], TVDB: t.SourceIDs["tvdb"], TVmaze: t.SourceIDs["tvmaze"], IMDB: t.SourceIDs["imdb"]}
			if t.Year != nil {
				facts.Year = *t.Year
			}
			si.SeasonFolderName = mediafiles.SeasonFolder(ns, facts, 1)
		}
		if g := strOrEmpty(t.EpisodeGroupID); g != "" {
			si.EpisodeGroup = &EpisodeGroupRef{ID: g}
		}
		for _, s := range ss {
			if s.Number > 0 {
				si.SeasonCount++
			}
			if s.Number > 0 || s.KeepUpToDate {
				si.Episodes += s.Episodes
				si.NotOutYet += s.NotOutYet
				si.InLibrary += s.InLibrary
				si.FileMissing += s.FileMissing
				si.Gaps += s.Gaps
			}
			si.Missing += s.Missing
			si.BetterWanted += s.BetterWanted
			si.Downloading += s.Downloading
			si.Failed += s.Failed
			for _, issue := range s.Issues {
				si.Issues = addStatusIssue(si.Issues, issue.State, issue.Reason)
			}
			if s.NextAirDate != nil && (si.NextAirDate == nil || s.NextAirDate.Before(*si.NextAirDate)) {
				si.NextAirDate = s.NextAirDate
			}
		}
		si.LastAirDate = lastAired[t.ID]
		out[t.ID] = si
	}
	return out, nil
}
