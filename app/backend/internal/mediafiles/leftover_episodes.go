package mediafiles

import (
	"context"
	"path"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// RefOf gives an episode Item's numbers as an EpisodeRef.
func RefOf(it Item) EpisodeRef {
	r := EpisodeRef{ItemID: it.ID, Alias: it.Numbers.OtherNumber()}
	if it.Numbers.Season != nil {
		r.Season = *it.Numbers.Season
	}
	if it.Numbers.Episode != nil {
		r.Episode = *it.Numbers.Episode
	}
	if it.Numbers.Absolute != nil {
		r.Absolute = *it.Numbers.Absolute
	}
	if it.Numbers.AltSeason != nil && it.Numbers.AltEpisode != nil {
		r.AltSeason, r.AltEpisode = *it.Numbers.AltSeason, *it.Numbers.AltEpisode
	}
	if it.AirDay != nil {
		r.AirDay = *it.AirDay
	}
	if it.Name != nil {
		r.Name = *it.Name
	}
	return r
}

// LeftoverFilesSQL picks the files that may be leftovers (the ones that fill
// no Slot among them): found on disk, there, the main file, not dismissed.
const LeftoverFilesSQL = "origin = 'found' AND state = 'present' AND role = 'main' AND leftover_dismissed = 0"

// LeftoverEpisodes is the episodes (by Item id) the names of a Version's
// leftover files point at: videos found in its folder that fill no
// episode and that nobody dismissed. Such a file may well be that episode
// (in another language, or named by another numbering), so an automatic
// search leaves the episode alone until a person matches or dismisses it,
// rather than download a second copy beside it. Names are read the way
// import and adoption read them (MatchEpisodes, in the show's episode
// order), so running numbers, air days and the chosen order count too;
// a name that only guesses, or names whole seasons, holds nothing.
// refsOf gives the show's episodes; it is called only when a leftover
// needs them, so a folder with none costs one query.
func LeftoverEpisodes(ctx context.Context, q database.Lister, versionID int64, order string, refsOf func() ([]EpisodeRef, error)) (map[int64]bool, error) {
	fs, err := database.Select[File](ctx, q, "files", "version_id = ? AND "+LeftoverFilesSQL, versionID)
	if err != nil {
		return nil, err
	}
	out := map[int64]bool{}
	var refs []EpisodeRef
	var show TitleRef
	for _, f := range fs {
		if len(f.SlotIDs) > 0 {
			continue
		}
		base := path.Base(f.RelativePath)
		if refs == nil {
			// The show's episodes are read only once a leftover needs them.
			if refs, err = refsOf(); err != nil {
				return nil, err
			}
			show = ShowOfVersion(ctx, q, versionID)
		}
		// The reader takes ".TS" for telesync and only ".ts" for a file's ending.
		p := ParseForShow(strings.TrimSuffix(base, path.Ext(base))+strings.ToLower(path.Ext(base)), releasename.Hints{Size: f.Size}, show, nil, order, refs, NumberingUnsure)
		if p.Show == nil || p.Show.Conf == releasename.Guess || isPack(p) {
			continue
		}
		found, _ := MatchEpisodes(p, order, refs)
		if len(found) == 0 && p.Kind.Value == releasename.KindDaily {
			// It is one of that day's episodes, and the name does not say
			// which: hold them all.
			found = EpisodesOn(p.Show.AirDate, refs)
		}
		for _, e := range found {
			out[e.ItemID] = true
		}
	}
	return out, nil
}
