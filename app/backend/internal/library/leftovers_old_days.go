package library

import (
	"path"
	"slices"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// onDaysHere is the old app's list for files (by file base name), with the
// days of a season it dates one day off set to the days here. A show on two
// nights in a row then has an old day that is another episode's here, and one
// episode alone cannot say whether its day or its number is off. The season
// can: every episode of it that only counts here is off by the same one day,
// two of them on days nothing here aired. Anything else there leaves the season
// as it is: one on its own day, a number or a day not known here (as in a season
// still on air), a name that is another episode's. The list given is not changed.
func onDaysHere(files []mediafiles.File, old map[string][]OldEpisode, eps episodeIndex) map[string][]OldEpisode {
	type season struct {
		days  int             // the old days lie this many before the ones here
		free  map[string]bool // old days nothing here aired on
		mixed bool
	}
	seasons := map[int]*season{}
	of := func(n int) *season {
		if seasons[n] == nil {
			seasons[n] = &season{free: map[string]bool{}}
		}
		return seasons[n]
	}
	for number, e := range eps.number {
		if airDay(e) == "" {
			of(number[0]).mixed = true
		}
	}
	// counted is the episode of the old one's number, if it only counts here.
	counted := func(o OldEpisode) (e mediafiles.Item, listed, counts bool) {
		e, listed = eps.number[[2]int{o.Season, o.Number}]
		return e, listed, listed && nameOf(e) != "" && reCountingName.MatchString(nameOf(e))
	}
	for _, f := range files {
		for _, o := range old[path.Base(f.RelativePath)] {
			e, listed, counts := counted(o)
			if listed && !counts {
				continue
			}
			s, name, days := of(o.Season), plainName(o.Title), 0
			if x, err := time.Parse(time.DateOnly, o.AirDate); err == nil && listed {
				if y, err := time.Parse(time.DateOnly, airDay(e)); err == nil {
					days = int(y.Sub(x).Hours() / 24)
				}
			}
			if days != 1 && days != -1 || s.days != 0 && s.days != days || name != nameOf(e) && len(eps.name[name]) > 0 {
				s.mixed = true
				continue
			}
			s.days = days
			if len(eps.day[o.AirDate]) == 0 {
				s.free[o.AirDate] = true
			}
		}
	}
	out := make(map[string][]OldEpisode, len(files))
	for _, f := range files {
		base := path.Base(f.RelativePath)
		var list []OldEpisode
		for _, o := range old[base] {
			if e, _, counts := counted(o); counts && o.Season > 0 && !of(o.Season).mixed && len(of(o.Season).free) > 1 {
				o.AirDate = airDay(e)
			}
			list = append(list, o)
		}
		out[base] = list
	}
	return out
}

// onlyCounted says a file found an episode by season and number a day apart,
// the name on both lists being just that count: that does not show that the
// names and days of the two lists compare.
func onlyCounted(ids []int64, old []OldEpisode, eps episodeIndex) bool {
	return slices.ContainsFunc(old, func(o OldEpisode) bool {
		e, ok := eps.number[[2]int{o.Season, o.Number}]
		return ok && slices.Contains(ids, e.ID) && nameOf(e) == plainName(o.Title) && reCountingName.MatchString(nameOf(e)) && airDay(e) != o.AirDate
	})
}
