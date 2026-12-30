package releasename

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// Show patterns, tried in this order; the first that fits wins. The order
// follows the old apps: the most specific forms first, the loose ones
// (a bare running number, a season alone, a part) last, so a plain S01E05
// is read by the first patterns and movie names never reach the loose ones.
var (
	sep = `[\s._]`
	// A season number: one to three digits, or a year (S2016E05, 2016x05).
	seasonNum = `(\d{1,3}|(?:19|20)\d\d)`
	// Between the season and the episode: nothing, one separator, "-" or " - ".
	seGap         = `(?:` + sep + `?-` + sep + `?|` + sep + `)?`
	reMultiSeason = regexp.MustCompile(`(?i)\bS(\d{1,2})` + sep + `?-` + sep + `?S(\d{1,2})\b`)
	// "S01-03", "S01.S02.S03", "Season 1-3", "Seasons 1 - 3", "Seasons 1 to 3".
	reSeasonRange = regexp.MustCompile(`(?i)\b(?:S(\d{1,2})-(\d{1,2})|S(\d{1,2})(?:[\s.]S\d{1,2})*[\s.]S(\d{1,2})|Season` + sep + `?(\d{1,2})-(\d{1,2})|Seasons` + sep + `?(\d{1,2})` + sep + `?(?:-|to)` + sep + `?(\d{1,2}))\b`)
	// "S01 and S02", "S01 & S02", "S01 + S02", "S01, S02 and S03",
	// "Season 1 and 2", "Seasons 1, 2 and 3": a list of seasons.
	seasonJoin     = `(?:` + sep + `*[,&+]` + sep + `*(?:and` + sep + `+)?|` + sep + `+and` + sep + `+)`
	reSeasonList   = regexp.MustCompile(`(?i)\b(?:S(\d{1,2})|Seasons?` + sep + `?(\d{1,2}))((?:` + seasonJoin + `(?:S\d{1,2}|Season` + sep + `?\d{1,2}|\d{1,2})\b)+)`)
	reListItem     = regexp.MustCompile(`(?i)(S|Season` + sep + `?)?(\d{1,2})`)
	reListChannels = regexp.MustCompile(`^[.,]\d(?:\D|$)`)
	// The word after a list that ends in a bare number.
	reListNext = regexp.MustCompile(`^[\s._\-\[(]*([^\s._\-\[\]()]*)`)
	// S01E05, S01.E05, S01-E05, S01 - E05, S01.Ep05, ValleyS01E05, S01E05a,
	// then more episodes: E06, -06, -E06, +E06, &E06, .S01E06, " - S01E06".
	reEpisodes = regexp.MustCompile(`(?i)(?:\b|(?-i:[a-z]))S` + seasonNum + seGap + `Ep?\.?(\d{1,4})(?-i:[ab])?((?:(?:` + sep + `?[-+&]?` + sep + `?|\s-\s)(?:S\d{1,4})?Ep?\d{1,4}|-\d{1,4})*)(?:v(\d))?\b`)
	reEpMore   = regexp.MustCompile(`(?i)(-)?` + sep + `?(?:S(\d{1,4}))?(?:Ep?)?(\d{1,4})`)
	// "Season 1 Episode 5".
	reSeasonEpisode = regexp.MustCompile(`(?i)\bSeason` + sep + `?(\d{1,3})` + sep + `?(?:-` + sep + `?)?Episode` + sep + `?(\d{1,4})(?:v(\d))?\b`)
	// 1x05, 1x5, 2016x05, then -06, x06, " - 1x06".
	// The second letter in [xх] is Cyrillic; Russian trackers write it.
	reCross      = regexp.MustCompile(`(?i)(?:^|[\s._\-\[(])(\d{1,2}|(?:19|20)\d\d)[xх](\d{1,3})((?:-[xх]?\d{1,3}|[xх]\d{1,3}|(?:\s?-\s?|[._])\d{1,2}[xх]\d{1,3})*)\b`)
	reCrossMore  = regexp.MustCompile(`\d{1,3}$`)
	reDailyYMD   = regexp.MustCompile(`\b((?:19|20)\d\d)[\s._-](\d\d)[\s._-](\d\d)\b`)
	reDailyDMY   = regexp.MustCompile(`\b(\d\d)[\s._-](\d\d)[\s._-]((?:19|20)\d\d)\b`)
	reDailyFlat  = regexp.MustCompile(`\b((?:19|20)\d\d)(0[1-9]|1[0-2])(0[1-9]|[12]\d|3[01])\b`)
	reDailyWord  = regexp.MustCompile(`(?i)\b(\d{1,2})(?:st|nd|rd|th)?` + sep + `(jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[a-z]*` + sep + `((?:19|20)\d\d)\b`)
	reComplete   = regexp.MustCompile(`(?i)\bcomplete` + sep + `(?:series|show)\b`)
	reOVA        = regexp.MustCompile(`(?i)\b(?:OVA|OAD|SP)` + sep + `?(\d{1,3})\b`)
	reSeasonDash = regexp.MustCompile(`(?i)\bS(\d{1,2})\s+-\s+(\d{1,4})\b`)
	// "Season 2 - 05" and "2nd Season - 05". The episode has two digits or
	// more, so "Season 1 - 2" (seasons) and "Season 2 - 1080p" stay out.
	reSeasonWordDash = regexp.MustCompile(`(?i)\b(?:Season` + sep + `?(\d{1,2})|(\d{1,2})(?:st|nd|rd|th)` + sep + `Season)\s+-\s+(\d{2,4})(?:v(\d))?(?:\s?[-~]\s?(\d{2,4}))?\b`)
	reAbsolute       = regexp.MustCompile(`\s[-~]\s(\d{1,4})(?:v(\d))?(?:\s?[-~]\s?(\d{1,4}))?(?:\s|$|[\[(])`)
	// Anime forms read only after a leading [group]: "Title 112 [1080p]",
	// "[05]", "[01-12]", "Title E112", "Title Episode 112", "- 01~12".
	reAnimeBare  = regexp.MustCompile(`\s(\d{2,4})(?:v(\d))?\s*(?:[\[(]|$)`)
	reAnimeBrack = regexp.MustCompile(`\[(\d{2,4})(?:-(\d{2,4}))?\]`)
	// reAnimeParen is a batch's range in round brackets: "Show (01-12) [Batch]".
	reAnimeParen = regexp.MustCompile(`\s\((\d{1,4})\s?[-~]\s?(\d{1,4})\)`)
	// reAnimeRange is a batch's range with no brackets, right before the tags
	// or the end: "Show 001-367 (Seasons 1-10) [1080p]", "Show 01 ~ 26". A
	// spaced dash stays out: in "Copper 13 - 25" the 13 is part of the title.
	// A version ("01-12v2") or an end word ("01-12 END") may follow it.
	reAnimeRange = regexp.MustCompile(`(?i)\s(\d{2,4})(?:-|\s?~\s?)(\d{2,4})(?:v\d)?(?:\s+(?:END|Fin|Final|Complete|Batch))?\s*(?:[\[(]|$)`)
	// A word that makes such a range count something else ("Season 01-03").
	reNotRange = regexp.MustCompile(`(?i)\b(?:Seasons?|Series|Episodes?|Eps?\.?|Parts?|Movies?|Films?|Vol(?:ume)?s?\.?|OVAs?|OADs?|Specials?|Dis[ck]s?|BD|DVD|CD)$`)
	// reSeasonBefore is a season named before such a range ("Show S2 (13-24)"),
	// which makes it a pack of that season instead.
	reSeasonBefore = regexp.MustCompile(`(?i)\b(?:S\d{1,2}|Season\s?\d{1,2}|\d{1,2}(?:st|nd|rd|th)\s+Season)\b`)
	// "E02", "Ep02", "Episode 2" with no season, "E02v2" for its second version.
	reBareEp = regexp.MustCompile(`(?i)\b(?:E|Ep|Episode` + sep + `?)(\d{1,4})(?:v(\d))?\b`)
	// "2of6", "2.of.6".
	reOf = regexp.MustCompile(`(?i)\b(\d{1,2})` + sep + `?of` + sep + `?(\d{1,2})\b`)
	// Spanish "[Cap.105]" (season 1, episode 05), Turkish "1.Sezon.05.Bolum".
	reCap = regexp.MustCompile(`(?i)\bCap[.\s]?(\d{1,2})(\d\d)(?:[_\s](\d{1,2})(\d\d))?\b`)
	// "Title - Temporada 1 [HDTV][Cap.101]": the season word before the brackets.
	reTemporadaEnd = regexp.MustCompile(`(?i)[-_.\s]+Temporada[-_.\s]+\d{1,2}[-_.\s]*$`)
	reSezon        = regexp.MustCompile(`(?i)\b(\d{1,2})` + sep + `Sezon` + sep + `(\d{1,4})` + sep + `B[oö]l[uü]m\b`)
	// A season alone; a year is a season only after an S (S2016), never
	// after a word ("The Season 2019" is a movie).
	reSeason = regexp.MustCompile(`(?i)\b(?:S(\d{1,2}|(?:19|20)\d\d)|(?:Season|Stagione|Saison|Temporada|Staffel|S[eé]ri[ea]|Sez[oó]na|Řada)` + sep + `?(\d{1,2}))\b`)
	// "Сезон: 1" (Russian trackers);  does not see Cyrillic letters.
	reSeasonCyr = regexp.MustCompile(`(?i)(?:^|[\s._/(\[-])Сезон[\s._:]*(\d{1,2})(?:\D|$)`)
	// "6 сезон" (Kinozal, NNM-Club, RuTor put the number first); checked
	// before "Сезон: 1", which would take the episode range after the colon.
	reSeasonCyrFirst = regexp.MustCompile(`(?i)(?:^|[\s._/(\[-])(\d{1,2})[\s._-]*сезон(?:[^\p{L}]|$)`)
	// Czech and Slovak put the number first: "4 série", "2.séria", "1.-3. série",
	// "II. série", "3. řada", "2. sezóna".
	reSeasonCzech = regexp.MustCompile(`(?i)(?:^|[\s._/(\[-])(\d{1,2}|(?-i:[IVX]{1,4}))(?:\.?\s?-\s?|\.\s?(?:a|&|\+)\s?)?(\d{1,2})?(\.)?[\s._]*(s[eé]ri[ea]|sez[oó]na|[řr]ada)(?:[^\p{L}\d]|$)`)
	// An episode after it: "05. díl", "díl 5", "epizoda 5", "časť 5", "- 05".
	reCzechEp = regexp.MustCompile(`(?i)^[\s._]*(?:(?:-[\s._]*)?(\d{1,3})\.?[\s._]*(?:d[ií]l|epiz[oó]d[ay]?|[cč]as[tť])|(?:d[ií]l|epiz[oó]d[ay]?|[cč]as[tť])[\s._]*(\d{1,3})|-[\s._]*(\d{2,3}))(?:[^\p{L}\d]|$)`)
	// A bare number after it, not "5.1" audio: "série 2" puts the number
	// last, unless an ordinal dot came first ("2. série 05" is episode 5).
	reCzechNum = regexp.MustCompile(`^[\s._]*(\d{1,2})(?:[\s_\[\]()]|$)`)
	// Italian football: "Serie A", "Serie B".
	// "01-08", "E01-E08" after it: those episodes of the season.
	reCzechEps = regexp.MustCompile(`(?i)^[\s._]*E?(\d{1,3})\.?\s?-\s?E?(\d{1,3})\.?(?:[\s._]*(?:d[ií]l[ůy]?|epiz[oó]d[ay]?))?(?:[^\p{L}\d]|$)`)
	// A Czech or Slovak tag anywhere: the name is Czech even without accents.
	reCzechTag = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:CZ|SK|CZE|SVK|CZECH|SLOVAK|CZ/EN|CZ/SK)(?:[^\p{L}]|$)`)
	// "1. a 2. a", "1., 2.": more seasons listed before the last.
	reCzechList = regexp.MustCompile(`(\d{1,2})\.\s?(?:,|a|&|\+)?\s*$`)
	reSerieAB   = regexp.MustCompile(`^[\s._-]*[AB]\b`)
	rePart      = regexp.MustCompile(`(?i)\b(?:Part|Pt)` + sep + `?(\d{1,2}|[IVX]{1,5}|one|two|three|four|five|six|seven|eight|nine|ten)\b`)
)

var roman = map[string]int{"ONE": 1, "TWO": 2, "THREE": 3, "FOUR": 4, "FIVE": 5, "SIX": 6, "SEVEN": 7, "EIGHT": 8, "NINE": 9, "TEN": 10, "I": 1, "II": 2, "III": 3, "IV": 4, "V": 5, "VI": 6, "VII": 7, "VIII": 8, "IX": 9, "X": 10,
	"XI": 11, "XII": 12, "XIII": 13, "XIV": 14, "XV": 15}

type showHit struct {
	kind string
	n    ShowNumbers
	fix  int
	note string
}

// version gives a hit the fix of the version glued to its episode number, at
// loc in s: "v2" is the first fix. loc is negative when there is none.
func (h showHit) version(s string, loc []int) showHit {
	if loc[0] >= 0 {
		h.fix = atoi(s[loc[0]:loc[1]]) - 1
	}
	return h
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

// span lists a to b. A range wider than 500 is no range: nil.
func span(a, b int) []int {
	if b < a {
		return []int{a}
	}
	if b-a > 500 {
		return nil
	}
	out := make([]int, 0, b-a+1)
	for i := a; i <= b; i++ {
		out = append(out, i)
	}
	return out
}

// czechSeason reads a season written number first in Czech or Slovak, and
// an episode named after it.
func czechSeason(s string) (showHit, int, int, bool) {
	m := reSeasonCzech.FindStringSubmatchIndex(s)
	if m == nil {
		return showHit{}, 0, 0, false
	}
	end, rest := m[1], s[m[1]:]
	if reSerieAB.MatchString(rest) {
		return showHit{}, 0, 0, false
	}
	// Without an ordinal dot, a Roman numeral ("Rocky II Serie") or a number
	// before a plain "serie" ("Terminator 2 Serie") may be the title's own;
	// it counts only after a dash or with the Czech spelling ("4 série").
	dot, word := m[6] >= 0, strings.ToLower(s[m[8]:m[9]])
	dashed := strings.HasSuffix(strings.TrimRight(s[:m[2]], " ._"), "-")
	first := s[m[2]:m[3]]
	a, err := strconv.Atoi(first)
	if err != nil {
		if !dot {
			return showHit{}, 0, 0, false
		}
		a = roman[first]
	}
	if !dot && !dashed && strings.IndexFunc(word, func(r rune) bool { return r > 127 }) < 0 && !reCzechTag.MatchString(s) {
		return showHit{}, 0, 0, false
	}
	b := a
	if m[4] >= 0 {
		b = atoi(s[m[4]:m[5]])
	}
	sp := span(a, b)
	if m[4] >= 0 && strings.ContainsAny(s[m[3]:m[4]], "aA&+") && b > a {
		sp = []int{a, b} // "1. a 3. série": those two, not a run
	}
	if dot && m[4] < 0 || dot && m[4] >= 0 && s[m[3]] == '.' {
		// "1. a 2. a 3. série", "1., 2. a 3. série": take the earlier ones too.
		for {
			l := reCzechList.FindStringSubmatchIndex(s[:m[2]])
			if l == nil || l[0] > 0 && !strings.ContainsAny(s[l[0]-1:l[0]], " ._(-[") {
				break
			}
			n := atoi(s[l[2]:l[3]])
			if n >= sp[0] {
				break
			}
			sp, m[2] = append([]int{n}, sp...), l[2]
		}
	}
	if sp == nil || a == 0 && len(sp) > 1 {
		return showHit{}, 0, 0, false
	}
	ep := -1
	if e := reCzechEps.FindStringSubmatchIndex(rest); e != nil && len(sp) == 1 {
		if eps := span(atoi(rest[e[2]:e[3]]), atoi(rest[e[4]:e[5]])); len(eps) > 1 && len(eps) <= 100 {
			return episodeHit(sp[0], eps), m[2], end + e[1], true
		}
	}
	if e := reCzechEp.FindStringSubmatchIndex(rest); e != nil {
		for g := 2; g < 8; g += 2 {
			if e[g] >= 0 {
				ep = atoi(rest[e[g]:e[g+1]])
			}
		}
		end += e[1]
	} else if e := reBareEp.FindStringSubmatchIndex(rest); e != nil {
		ep, end = atoi(rest[e[2]:e[3]]), end+e[1]
	} else if e := reCzechNum.FindStringSubmatchIndex(rest); e != nil {
		if m[6] < 0 || len(sp) > 1 {
			return showHit{}, 0, 0, false // "Studio 54 série 2": the number after is the season
		}
		ep, end = atoi(rest[e[2]:e[3]]), end+e[3]
	}
	switch {
	case ep >= 0 && len(sp) == 1:
		return episodeHit(sp[0], []int{ep}), m[2], end, true
	case len(sp) > 1:
		return showHit{kind: KindMultiSeason, n: ShowNumbers{Seasons: sp}}, m[2], end, true
	}
	return showHit{kind: KindSeasonPack, n: ShowNumbers{Seasons: sp, Special: sp[0] == 0}}, m[2], end, true
}

// seasonList reads seasons listed with "and", "&", "+" or commas. Each
// season must be higher than the one before. A number without its S or
// Season word counts only when it is the next season; when the list ends
// on one, the name must end there or go on with a year or a word the
// parser knows (a quality, source or language tag), so "S01 and 2 Specials"
// and "S04 & 5.1 Audio" stay one season.
func seasonList(s string) (showHit, int, int, bool) {
	m := reSeasonList.FindStringSubmatchIndex(s)
	// A season named before it: the list is not the release's numbers.
	if m == nil || reSeasonBefore.MatchString(s[:m[0]]) {
		return showHit{}, 0, 0, false
	}
	from, to := m[2], m[3]
	if from < 0 {
		from, to = m[4], m[5]
	}
	seasons, bare := []int{atoi(s[from:to])}, false
	for _, it := range reListItem.FindAllStringSubmatch(s[m[6]:m[7]], -1) {
		n, last := atoi(it[2]), seasons[len(seasons)-1]
		bare = it[1] == ""
		if n <= last || bare && n != last+1 {
			return showHit{}, 0, 0, false
		}
		seasons = append(seasons, n)
	}
	// "S04 & 5.1 Audio", "S01 & 2.0": channels, not a season.
	if rest := s[m[1]:]; bare && (reListChannels.MatchString(rest) || !knownNext(rest)) {
		return showHit{}, 0, 0, false
	}
	return showHit{kind: KindMultiSeason, n: ShowNumbers{Seasons: seasons}}, m[0], m[1], true
}

// containerWords are file kinds some names carry in place of a tag.
var containerWords = setOf("mp4", "mkv", "avi", "m4v")

// knownNext says the name ends here or its next word is a year or a tag.
func knownNext(rest string) bool {
	w := reListNext.FindStringSubmatch(rest)[1]
	return w == "" || isYearNum(w) || isTag(w) || isLangWord(w) || containerWords[strings.ToLower(w)]
}

// findShow looks for episode numbers in a name (group and extensions
// already taken off). It returns where the numbers start and end. anime
// says the name began with a [group]; show says it is judged for a show;
// file says it is a video file's.
func findShow(s string, anime, show, file bool) (showHit, int, int, bool) {
	h, start, end, ok := findNumbers(s, anime, show, file)
	// "2. série S02E05": the title ends before the Czech season.
	if _, from, _, cz := czechSeason(s); ok && cz && from < start {
		start = from
	}
	return h, start, end, ok
}

// bareRange reads the running numbers of a batch that writes them without
// brackets, and where they start and end in s. It returns nil for years, a
// range that runs backwards and one that follows a season, an episode or
// another count.
func bareRange(s string) (numbers []int, start, end int) {
	m := reAnimeRange.FindStringSubmatchIndex(s)
	if m == nil || isYearNum(s[m[2]:m[3]]) {
		return nil, 0, 0
	}
	before := strings.TrimSpace(s[:m[0]])
	a, b := atoi(s[m[2]:m[3]]), atoi(s[m[4]:m[5]])
	if b <= a || reSeasonBefore.MatchString(before) || reNotRange.MatchString(before) ||
		reEpisodes.MatchString(before) || reSeasonRange.MatchString(before) {
		return nil, 0, 0
	}
	return span(a, b), m[0], m[5]
}

func findNumbers(s string, anime, show, file bool) (showHit, int, int, bool) {
	if anime {
		if sp, start, end := bareRange(s); sp != nil {
			return showHit{kind: KindAbsolute, n: ShowNumbers{Absolute: sp}}, start, end, true
		}
	}
	if m := reMultiSeason.FindStringSubmatchIndex(s); m != nil {
		a, b := atoi(s[m[2]:m[3]]), atoi(s[m[4]:m[5]])
		if sp := span(a, b); sp != nil {
			start := m[0]
			// "S01-11 S01-S11": the title ends before the first of the two.
			for _, r := range reSeasonRange.FindAllStringIndex(s[:start], -1) {
				if strings.TrimSpace(s[r[1]:start]) == "" {
					start = r[0]
				}
			}
			return showHit{kind: KindMultiSeason, n: ShowNumbers{Seasons: sp}}, start, m[1], true
		}
	}
	if m := reSeasonRange.FindStringSubmatchIndex(s); m != nil {
		for g := 2; g < 18; g += 4 {
			if m[g] >= 0 {
				if sp := span(atoi(s[m[g]:m[g+1]]), atoi(s[m[g+2]:m[g+3]])); len(sp) > 1 {
					return showHit{kind: KindMultiSeason, n: ShowNumbers{Seasons: sp}}, m[0], m[1], true
				}
			}
		}
	}
	if m := reEpisodes.FindStringSubmatchIndex(s); m != nil {
		season, first := atoi(s[m[2]:m[3]]), atoi(s[m[4]:m[5]])
		if eps := episodeRun(s[m[6]:m[7]], season, first); eps != nil {
			// "S01E01v2": an anime group's second version of the episode.
			return episodeHit(season, eps).version(s, m[8:10]), m[2] - 1, m[1], true // m[2]-1: the S, not a title letter before it
		}
	}
	if m := reSeasonEpisode.FindStringSubmatchIndex(s); m != nil {
		return episodeHit(atoi(s[m[2]:m[3]]), []int{atoi(s[m[4]:m[5]])}).version(s, m[6:8]), m[0], m[1], true
	}
	for _, m := range reCross.FindAllStringSubmatchIndex(s, -1) {
		season, ep := atoi(s[m[2]:m[3]]), atoi(s[m[4]:m[5]])
		if ep == 264 || ep == 265 || season >= 1900 && season <= 1920 && ep >= 300 { // "5.1x264": channels then a codec; "1920x800": a frame size
			continue
		}
		if i := m[2]; season == 0 && i >= 2 && s[i-1] == '.' && s[i-2] >= '1' && s[i-2] <= '9' { // "2.0x2": two 2.0 tracks
			continue
		}
		h := showHit{kind: KindEpisode, n: ShowNumbers{Seasons: []int{season}, Episodes: []int{ep}}}
		// "1x01-02" / "1x01x02": the file holds every episode up to the last.
		if last := reCrossMore.FindString(s[m[6]:m[7]]); last != "" {
			if sp := span(ep, atoi(last)); len(sp) > 1 && len(sp) <= 100 {
				h.kind, h.n.Episodes = KindMultiEpisode, sp
			}
		}
		if season == 0 || ep == 0 {
			h.kind, h.n.Special = KindSpecial, true
		}
		return h, m[0], m[1], true
	}
	// After the episode forms, so a name with an episode of its own keeps it.
	if h, start, end, ok := seasonList(s); ok {
		return h, start, end, true
	}
	if m := reDailyYMD.FindStringSubmatchIndex(s); m != nil {
		y, mo, d := atoi(s[m[2]:m[3]]), atoi(s[m[4]:m[5]]), atoi(s[m[6]:m[7]])
		if mo >= 1 && mo <= 12 && d >= 1 && d <= 31 {
			return showHit{kind: KindDaily, n: ShowNumbers{AirDate: fmt.Sprintf("%04d-%02d-%02d", y, mo, d)}}, m[0], m[1], true
		}
	}
	if m := reDailyDMY.FindStringSubmatchIndex(s); m != nil {
		a, b, y := atoi(s[m[2]:m[3]]), atoi(s[m[4]:m[5]]), atoi(s[m[6]:m[7]])
		d, mo, conf := a, b, Likely // day first unless that cannot be
		if b > 12 && a <= 12 {
			d, mo, conf = b, a, Sure
		} else if a > 12 {
			conf = Sure
		}
		if mo >= 1 && mo <= 12 && d >= 1 && d <= 31 {
			h := showHit{kind: KindDaily, n: ShowNumbers{AirDate: fmt.Sprintf("%04d-%02d-%02d", y, mo, d), Conf: conf}}
			return h, m[0], m[1], true
		}
	}
	if m := reDailyFlat.FindStringSubmatchIndex(s); m != nil {
		return showHit{kind: KindDaily, n: ShowNumbers{AirDate: s[m[2]:m[3]] + "-" + s[m[4]:m[5]] + "-" + s[m[6]:m[7]]}}, m[0], m[1], true
	}
	if m := reDailyWord.FindStringSubmatchIndex(s); m != nil {
		d, mo := atoi(s[m[2]:m[3]]), months[strings.ToLower(s[m[4]:m[5]])]
		if d >= 1 && d <= 31 {
			return showHit{kind: KindDaily, n: ShowNumbers{AirDate: fmt.Sprintf("%s-%02d-%02d", s[m[6]:m[7]], mo, d)}}, m[0], m[1], true
		}
	}
	if m := reComplete.FindStringIndex(s); m != nil {
		return showHit{kind: KindComplete}, m[0], m[1], true
	}
	if m := reOVA.FindStringSubmatchIndex(s); m != nil {
		return showHit{kind: KindSpecial, n: ShowNumbers{Seasons: []int{0}, Episodes: []int{atoi(s[m[2]:m[3]])}, Special: true}}, m[0], m[1], true
	}
	if m := reSeasonDash.FindStringSubmatchIndex(s); m != nil {
		season, ep := atoi(s[m[2]:m[3]]), atoi(s[m[4]:m[5]])
		return showHit{kind: KindEpisode, n: ShowNumbers{Seasons: []int{season}, Episodes: []int{ep}}}, m[0], m[1], true
	}
	if m := reSeasonWordDash.FindStringSubmatchIndex(s); m != nil {
		season := m[2:4]
		if m[2] < 0 {
			season = m[4:6]
		}
		h := showHit{kind: KindEpisode, n: ShowNumbers{Seasons: []int{atoi(s[season[0]:season[1]])}, Episodes: []int{atoi(s[m[6]:m[7]])}}}
		if m[8] >= 0 {
			h.fix = atoi(s[m[8]:m[9]]) - 1
		}
		// "Season 2 - 01-12" is a batch of that season.
		if m[10] >= 0 {
			if sp := span(h.n.Episodes[0], atoi(s[m[10]:m[11]])); len(sp) > 1 {
				h.kind, h.n.Episodes = KindMultiEpisode, sp
			}
		}
		return h, m[0], m[1], true
	}
	// Before the running number, which would take "- 4 série".
	if h, from, end, ok := czechSeason(s); ok {
		return h, from, end, true
	}
	// A running number only for an anime name or a show search, never a year.
	if m := reAbsolute.FindStringSubmatchIndex(s); m != nil && (anime || show) && !isYearNum(s[m[2]:m[3]]) {
		a := atoi(s[m[2]:m[3]])
		h := showHit{kind: KindAbsolute, n: ShowNumbers{Absolute: []int{a}}}
		if m[4] >= 0 {
			h.fix = atoi(s[m[4]:m[5]]) - 1
		}
		if m[6] >= 0 {
			h.n.Absolute = span(a, atoi(s[m[6]:m[7]]))
		}
		if h.n.Absolute == nil {
			return showHit{}, 0, 0, false
		}
		if reResWord.MatchString(strconv.Itoa(a)+"p") && len(h.n.Absolute) == 1 {
			h.n.Conf = Guess
			h.note = fmt.Sprintf("%d may be the resolution or the episode number", a)
		}
		end := m[1]
		if end > m[0] && end <= len(s) && strings.ContainsAny(s[end-1:end], "[(") {
			end-- // keep the bracket for the tags
		}
		return h, m[0], end, true
	}
	if anime {
		if m := reAnimeBrack.FindStringSubmatchIndex(s); m != nil && !isYearNum(s[m[2]:m[3]]) && !tagNumbers[atoi(s[m[2]:m[3]])] {
			a, b := atoi(s[m[2]:m[3]]), atoi(s[m[2]:m[3]])
			if m[4] >= 0 {
				b = atoi(s[m[4]:m[5]])
			}
			if sp := span(a, b); sp != nil {
				return showHit{kind: KindAbsolute, n: ShowNumbers{Absolute: sp}}, m[0], m[1], true
			}
		}
		if m := reAnimeParen.FindStringSubmatchIndex(s); m != nil && !isYearNum(s[m[2]:m[3]]) && !isYearNum(s[m[4]:m[5]]) && !reSeasonBefore.MatchString(s[:m[0]]) {
			if a, b := atoi(s[m[2]:m[3]]), atoi(s[m[4]:m[5]]); b > a {
				if sp := span(a, b); sp != nil {
					return showHit{kind: KindAbsolute, n: ShowNumbers{Absolute: sp}}, m[0], m[1], true
				}
			}
		}
		if eps, fix, start, end, ok := bareEpisodes(s, file); ok {
			return showHit{kind: KindAbsolute, n: ShowNumbers{Absolute: eps}, fix: fix}, start, end, true
		}
		if m := reAnimeBare.FindStringSubmatchIndex(s); m != nil && !isYearNum(s[m[2]:m[3]]) && !tagNumbers[atoi(s[m[2]:m[3]])] {
			h := showHit{kind: KindAbsolute, n: ShowNumbers{Absolute: []int{atoi(s[m[2]:m[3]])}}}
			if m[4] >= 0 {
				h.fix = atoi(s[m[4]:m[5]]) - 1
			}
			end := m[1]
			if end > m[0] && strings.ContainsAny(s[end-1:end], "[(") {
				end--
			}
			return h, m[0], end, true
		}
	}
	if m := reCap.FindStringSubmatchIndex(s); m != nil {
		season, ep := atoi(s[m[2]:m[3]]), atoi(s[m[4]:m[5]])
		eps := []int{ep}
		// "[Cap.111_120]": episodes 11 to 20 of season 1.
		if m[6] >= 0 && atoi(s[m[6]:m[7]]) == season {
			if sp := span(ep, atoi(s[m[8]:m[9]])); sp != nil {
				eps = sp
			}
		}
		return episodeHit(season, eps), m[0], m[1], true
	}
	if m := reSezon.FindStringSubmatchIndex(s); m != nil {
		return episodeHit(atoi(s[m[2]:m[3]]), []int{atoi(s[m[4]:m[5]])}), m[0], m[1], true
	}
	// A mini-series episode with no season, only when a show is expected
	// and a title comes first (a file named just "E05" needs its folder).
	if show {
		if eps, fix, start, end, ok := bareEpisodes(s, file); ok && strings.TrimSpace(s[:start]) != "" {
			h := episodeHit(1, eps)
			h.fix = fix
			return h, start, end, true
		}
		if m := reOf.FindStringSubmatchIndex(s); m != nil && atoi(s[m[2]:m[3]]) <= atoi(s[m[4]:m[5]]) {
			return episodeHit(1, []int{atoi(s[m[2]:m[3]])}), m[0], m[1], true
		}
	}
	m := reSeason.FindStringSubmatchIndex(s)
	if m == nil {
		if m = reSeasonCyrFirst.FindStringSubmatchIndex(s); m != nil {
			m = []int{m[2], m[3], m[2], m[3], -1, -1} // the title ends before the number
		} else if m = reSeasonCyr.FindStringSubmatchIndex(s); m != nil {
			m = []int{m[0], m[3], m[2], m[3], -1, -1} // end at the number, not the letter after it
		}
	}
	if m != nil {
		g := m[2:4]
		if g[0] < 0 {
			g = m[4:6]
		}
		season := atoi(s[g[0]:g[1]])
		h := showHit{kind: KindSeasonPack, n: ShowNumbers{Seasons: []int{season}}}
		if season == 0 {
			h.n.Special = true
		}
		return h, m[0], m[1], true
	}
	if m := rePart.FindStringSubmatchIndex(s); m != nil {
		v := s[m[2]:m[3]]
		n, err := strconv.Atoi(v)
		if err != nil {
			n = roman[strings.ToUpper(v)]
		}
		// "Part 2 2024" is a movie with a year; a mini-series part has none.
		// Outside a show search, "Part 2" before tags is part of a movie title.
		rest := reSeparators.Split(strings.TrimSpace(s[m[1]:]), -1)
		rest = slices.DeleteFunc(rest, func(t string) bool { return t == "" || t == "-" })
		tagged := slices.ContainsFunc(rest, isTag)
		if n > 0 && (len(rest) == 0 || !reYear.MatchString(rest[0])) && (show || !tagged) {
			return showHit{kind: KindEpisode, n: ShowNumbers{Seasons: []int{1}, Episodes: []int{n}}}, m[0], m[1], true
		}
	}
	return actNumber(s, anime && show)
}

// latinRun drops the CJK alt-titles that fansub names put before, after or
// inside the Latin title ("新吊带袜天使 New Panty Stocking", "Sword Art Online
// アリシゼーション Alicization"). A word with any CJK character goes, and the
// Latin words keep their order. That includes words that mix both ("Re:ゼロ"),
// since the Latin half alone is no safe name; kanaReading covers those. A "&"
// beside a dropped word goes too. A title with no Latin-only word stays whole.
func latinRun(words []string) []string {
	if !slices.ContainsFunc(words, func(w string) bool { return strings.IndexFunc(w, isLatin) >= 0 && !isCJK(w) }) {
		return words
	}
	out := make([]string, 0, len(words))
	for i, w := range words {
		if isCJK(w) {
			continue
		}
		if w == "&" && (i == 0 || isCJK(words[i-1]) || i == len(words)-1 || isCJK(words[i+1])) {
			continue
		}
		out = append(out, w)
	}
	return out
}

// reBracketEpisodes matches the episode bracket of [Group][Title][01-12][tags]:
// a number, maybe a second one after a hyphen, a tilde or spaces (indexers
// turn the hyphen into a space), then anything.
var reBracketEpisodes = regexp.MustCompile(`^(\d{1,4})(?:v(\d))?(?:$|[\s~-])\s*[~-]?\s*(\d{1,4})?`)

// tagNumbers are resolutions and codec numbers, which are never episodes.
var tagNumbers = map[int]bool{480: true, 576: true, 720: true, 1080: true, 2160: true, 264: true, 265: true}

// bracketTagOnly says a bracket holds only tags, like "1080p" or "10bit".
func bracketTagOnly(s string) bool {
	f := strings.Fields(s)
	return len(f) > 0 && !slices.ContainsFunc(f, func(w string) bool { return !isTag(w) })
}

// bracketTitleShow reads the layout some fansub groups use, with the title in
// a bracket after the group and the episode numbers in the next one:
// "[Group][Title][01-12][1080p][BDRip]". body starts after the group. The
// numbers are a running count, so they are absolute. title is the bracket
// without its CJK alt-titles and kana its spelled-out reading (see
// kanaReading). Everything after the title, including text left in the
// episode bracket ("[03 1080P]"), goes to post as tags. Brackets that hold
// only tags between the two are skipped. If the second bracket does not start
// with an episode number (a resolution, a year, a codec) it is no match.
// backwards says the numbers were a range that runs backwards, which no other
// reading may take. A search for something other than a show needs a
// zero-padded number or a range to accept it.
func bracketTitleShow(body string, anime, show bool) (h showHit, title, kana, post string, ok, backwards bool) {
	if !anime {
		return h, "", "", "", false, false
	}
	t := reLeadBrack.FindStringSubmatchIndex(body)
	if t == nil {
		return h, "", "", "", false, false
	}
	rest := body[t[1]:]
	skipped := ""
	var e []int
	for {
		e = reLeadBrack.FindStringSubmatchIndex(rest)
		if e == nil {
			return h, "", "", "", false, false
		}
		if !bracketTagOnly(rest[e[2]:e[3]]) {
			break
		}
		skipped += rest[:e[1]]
		rest = rest[e[1]:]
	}
	inner := rest[e[2]:e[3]]
	m := reBracketEpisodes.FindStringSubmatchIndex(inner)
	if m == nil {
		return h, "", "", "", false, false
	}
	first := atoi(inner[m[2]:m[3]])
	if isYearNum(inner[m[2]:m[3]]) || tagNumbers[first] {
		return h, "", "", "", false, false
	}
	titleText := body[t[2]:t[3]]
	if slices.ContainsFunc(strings.Fields(titleText), isTag) {
		return h, "", "", "", false, false
	}
	h = showHit{kind: KindAbsolute, n: ShowNumbers{Absolute: []int{first}}}
	if m[4] >= 0 {
		h.fix = atoi(inner[m[4]:m[5]]) - 1
	}
	end := m[1]
	if m[6] >= 0 {
		end = m[6] // a second number is a tag unless it makes a range
		tok := inner[m[6]:]
		if i := strings.IndexAny(tok, " \t"); i >= 0 {
			tok = tok[:i]
		}
		digits := inner[m[6]:m[7]]
		tail := strings.TrimPrefix(tok, digits)
		last := atoi(digits)
		tagLike := isTag(tok) || tagNumbers[last] && tail == "" || tail != "" && strings.ContainsAny(tail[:1], ".kKxXpPiI") || strings.HasPrefix(strings.ToLower(tail), "bit")
		if !tagLike {
			if last < first {
				return h, "", "", "", false, true // runs backwards
			}
			end = m[7]
			if last > first {
				if sp := span(first, last); sp != nil {
					h.n.Absolute = sp
				}
			}
		}
	}
	isRange := len(h.n.Absolute) > 1
	zeroPadded := len(inner[m[2]:m[3]]) > 1 && inner[m[2]] == '0'
	if !show && !isRange && !zeroPadded {
		return h, "", "", "", false, false
	}
	post = skipped + " " + inner[end:] + " " + rest[e[1]:]
	return h, latinTitle(titleText), kanaReading(strings.Fields(titleText)), post, true, false
}

// latinTitle is a bracket title without its CJK alt-titles ("新吊带袜天使 New
// PANTY STOCKING" gives "New PANTY STOCKING").
func latinTitle(s string) string {
	return strings.Join(latinRun(strings.Fields(s)), " ")
}

func isLatin(c rune) bool { return unicode.Is(unicode.Latin, c) && unicode.IsLetter(c) }

// isCJK says a word has a Han, kana or Hangul character.
func isCJK(w string) bool {
	return strings.IndexFunc(w, func(c rune) bool {
		return unicode.In(c, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
	}) >= 0
}

// parseShow fills a Result for a show Release: the title is what comes
// before the numbers (with a year at its end, if any), the tags what comes
// after. anime says the name began with a [group].
func parseShow(r *Result, h showHit, pre, post string, trailing []string, anime bool, flags map[string]bool, hints Hints) {
	r.Kind = sure(h.kind)
	n := h.n
	if n.Conf == "" {
		n.Conf = Sure
	}
	r.Show = &n
	if h.note != "" {
		r.Notes = append(r.Notes, h.note)
	}
	pre, post = tagBracketsOut(pre, post)
	if loc := reTemporadaEnd.FindStringIndex(pre); loc != nil && loc[0] > 0 {
		pre = pre[:loc[0]]
	}
	toks := reSeparators.Split(strings.Trim(strings.TrimSpace(pre), "-"), -1)
	toks = slices.DeleteFunc(toks, func(t string) bool { return t == "" || t == "-" })
	r.Year.Conf = Unknown
	if k := len(toks); k > 1 && reYear.MatchString(toks[k-1]) {
		r.Year = sure(atoi(toks[k-1]))
		toks = toks[:k-1]
	}
	title := strings.TrimRight(strings.Join(latinRun(toks), " "), " /") // "RU / EN / S01"
	if m := reArticle.FindStringSubmatch(title); m != nil {
		title = m[2] + " " + m[1]
	}
	r.Title = sure(title)
	r.KanaTitle = kanaReading(toks)
	if h.kind == KindEpisode || h.kind == KindDaily {
		n.Name = episodeName(post)
	}
	// " - Episode Title" after the episode number is how the old apps name
	// Library files. Its words are the episode's title ("Charlotte's Web",
	// "TS-19"), not tags, unless a resolution says the name ends in quality.
	if strings.HasPrefix(post, " - ") && !slices.ContainsFunc(splitTagPairs(reSeparators.Split(post, -1)), func(t string) bool { return reResWord.MatchString(strings.ToLower(t)) }) {
		post = ""
	}
	tags := splitTagPairs(reSeparators.Split(strings.TrimSpace(post), -1))
	tags = slices.DeleteFunc(tags, func(t string) bool { return t == "" || t == "-" })
	tags = append(dropNameWords(h.kind, tags), trailing...)
	readTags(r, tags, flags, hints)
	r.Fix = max(r.Fix, h.fix)
	if anime && r.Source.Conf == Unknown {
		// Fan releases with a [group] in front are web copies unless they say otherwise.
		r.Source = likely("web_dl")
	}
}

// episodeName is the episode name in the words after a single episode's
// numbers: the words before the first tag ("Ultimatum" in
// ".Ultimatum.1080p.WEB-GRP"); "" when a tag comes first.
func episodeName(post string) string {
	var words []string
	for _, t := range reSeparators.Split(strings.TrimSpace(post), -1) {
		t = strings.Trim(t, "-")
		if t == "" {
			continue
		}
		if isTag(t) {
			break
		}
		words = append(words, t)
	}
	return strings.Join(words, " ")
}

// episodeRun reads the episodes after the first one (E03, -E04, -08,
// .S01E06). An episode of another season is left out. It is nil when a
// range is wider than 500.
func episodeRun(more string, season, first int) []int {
	eps := []int{first}
	for _, x := range reEpMore.FindAllStringSubmatch(more, -1) {
		if x[2] != "" && atoi(x[2]) != season {
			continue
		}
		n := atoi(x[3])
		if x[1] == "-" && n > eps[len(eps)-1] {
			sp := span(eps[len(eps)-1]+1, n)
			if sp == nil {
				return nil
			}
			eps = append(eps, sp...)
		} else if !slices.Contains(eps, n) {
			eps = append(eps, n)
		}
	}
	return eps
}

// episodeHit is one season's episodes; season or episode 0 is a special.
func episodeHit(season int, eps []int) showHit {
	h := showHit{kind: KindEpisode, n: ShowNumbers{Seasons: []int{season}, Episodes: eps}}
	switch {
	case season == 0 || eps[0] == 0:
		h.kind, h.n.Special = KindSpecial, true
	case len(eps) > 1:
		h.kind = KindMultiEpisode
	}
	return h
}

var months = map[string]int{"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6, "jul": 7, "aug": 8, "sep": 9, "oct": 10, "nov": 11, "dec": 12}

// isYearNum says a number reads as a year (1900 to 2099).
func isYearNum(v string) bool { return reYear.MatchString(v) }

// tagBracketsOut moves square brackets of tags that come after the title and
// before the episode numbers ("Los testamentos [HDTV 720p][Cap.110]") from
// the title to the tags (#1828). A bracket at the start, or one without a
// tag ("[Kanji]"), stays where it is.
func tagBracketsOut(pre, post string) (string, string) {
	for i := strings.Index(pre, "["); i > 0; {
		j := strings.Index(pre[i:], "]")
		if j < 0 {
			break
		}
		if slices.ContainsFunc(splitTagPairs(reSeparators.Split(pre[i+1:i+j], -1)), isTag) && strings.TrimSpace(pre[:i]) != "" {
			return pre[:i], pre[i:] + " " + post
		}
		k := strings.Index(pre[i+j:], "[")
		if k < 0 {
			break
		}
		i += j + k
	}
	return pre, post
}
