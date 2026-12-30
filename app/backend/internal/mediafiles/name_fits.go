package mediafiles

import (
	"slices"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// NameFits asks what MatchTitle(p, one Title) asks, whether it names that
// Title, for a whole library: the release name is read once here, not again
// for every Title.
func NameFits(p releasename.Result) func(TitleRef) bool {
	if p.IsMusic() || p.IsShow() {
		return func(t TitleRef) bool { return MatchTitle(p, []TitleRef{t}).Title != nil }
	}
	names, again := titleReadings(p), secondReading(p)
	return func(t TitleRef) bool {
		if t.Kind == "show" || t.Kind == "artist" {
			return false
		}
		if d := t.Year - p.Year.Value; p.Year.Value != 0 && (d < -1 || d > 1) {
			return false
		}
		return goesBy(&t, names) || again(&t)
	}
}

// goesBy says one of the names a release gives (titleReadings) is t's.
func goesBy(t *TitleRef, names []string) bool {
	return slices.ContainsFunc(names, func(n string) bool { return nameMatch(t, n) })
}

// secondReading reads a movie name again for the Titles goesBy did not find:
// without its bracketed parts, or as a native name with a subtitle.
func secondReading(p releasename.Result) func(*TitleRef) bool {
	r, bracketed := readAgain(p.Original)
	head, native := nativeHead(p.Original)
	return func(t *TitleRef) bool {
		return t.Kind != "show" && t.Kind != "artist" && (bracketed && r.names(t) || native && nativeThenSubtitle(t, head))
	}
}
