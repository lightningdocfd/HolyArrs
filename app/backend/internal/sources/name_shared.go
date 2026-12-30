package sources

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// nameShared takes a release whose name gives no year for the movie a search
// was for, as Radarr does, when no other Title in the library, movie or show,
// goes by that name. Then it is the searched movie, never surer than likely;
// otherwise it stays for a person to pick.
func nameShared(p releasename.Result, m mediafiles.Match, loadOthers func() []mediafiles.TitleRef) mediafiles.Match {
	if !sameArticle(p.Original, m.Title.Name) {
		return m // "Beast" for "The Beast" may be another film (#1911)
	}
	if looseBracket(p.Original) {
		return m // "[BD] [Returns]": a word set apart after the tags may name a sequel
	}
	others := loadOthers()
	if others == nil {
		m.Detail += "; the Library could not be read to see if another Title has that name"
		return m
	}
	fits := mediafiles.NameFits(p)
	for _, o := range others {
		if o.Kind == "artist" {
			continue
		}
		o.Kind = "" // a show of the same name counts as well
		if fits(o) && !mediafiles.SpelledCloser(p, *m.Title, o) {
			m.Detail = fmt.Sprintf("%s; %q is also called that", m.Detail, o.Name)
			return m
		}
	}
	m.Conf = releasename.Likely
	m.Detail = fmt.Sprintf("%s (%d) by name; the search was for this movie and no other Title has that name", m.Title.Name, m.Title.Year)
	return m
}

// sameArticle says the release name and the Title's own name both start
// with "the", "a" or "an", or both do not; an alias without the article does
// not count. A leading [group] is skipped.
func sameArticle(release, name string) bool {
	if strings.HasPrefix(release, "[") {
		if _, rest, ok := strings.Cut(release, "]"); ok {
			release = rest
		}
	}
	has := func(s string) bool {
		f := strings.Fields(strings.ToLower(strings.NewReplacer(".", " ", "_", " ").Replace(s)))
		return len(f) > 1 && (f[0] == "the" || f[0] == "a" || f[0] == "an")
	}
	return has(release) == has(name)
}

var reBracketPart = regexp.MustCompile(`\[[^\[\]]*\]|\([^()]*\)`)

// looseBracket says a bracketed part past the leading [group] holds words but
// no tag and stands apart: not glued to the bracket before it ("[BD][sxales]")
// and not after "Sub" ("Sub [MovingLines]"), the places fansub groups go.
func looseBracket(name string) bool {
	for i, loc := range reBracketPart.FindAllStringIndex(name, -1) {
		inner := name[loc[0]+1 : loc[1]-1]
		if i == 0 && loc[0] == 0 || releasename.HasTag(inner) || strings.IndexFunc(inner, unicode.IsLetter) < 0 {
			continue
		}
		before := strings.ToLower(strings.TrimRight(name[:loc[0]], " ._-"))
		if name[:loc[0]] != strings.TrimRight(name[:loc[0]], " ") && (strings.HasSuffix(before, "]") || strings.HasSuffix(before, ")")) {
			return true
		}
	}
	return false
}
