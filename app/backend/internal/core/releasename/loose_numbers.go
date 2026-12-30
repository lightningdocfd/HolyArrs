package releasename

import (
	"regexp"
	"slices"
	"strings"
)

// Number forms read only when nothing plainer in the name gives one.

var (
	// reAct is "- Act 2" at the end of a [group] name, right before its tags.
	reAct = regexp.MustCompile(`(?i)\s-\s+Act\s?(\d{1,2})\s*(?:[\[(]|$)`)
	// reGluedNumber is the number of a dotted name with nothing but its
	// dashes around it: "Tales.Of.Eternia-13-The.Departure".
	reGluedNumber = regexp.MustCompile(`(\p{L})-(\d{2,3})(v\d)?-(\p{L})`)
	// rePostCounter is the file counter of a Usenet subject: "[1/8]", "(01/13)".
	rePostCounter = regexp.MustCompile(`[\[(]\d{1,4}/\d{1,4}[\])]`)
	// reYearNext is a year right after a number: "Act 2 (1993)" is a movie.
	reYearNext = regexp.MustCompile(`^[\s\[(]*(?:19|20)\d\d\b`)
	// reExtraEnd is a name that ends in a kind of extra, or in a season: the
	// number after it is not an episode of the show's first season.
	reExtraEnd = regexp.MustCompile(`(?i)\b(?:OVA|OAD|SP|Specials?|Movie|(?:NC)?OP|(?:NC)?ED|PV|CM|Menu|II|III|IV|(?:\d(?:st|nd|rd|th)|Second|Third|Fourth|Final)[\s._]+Season)[\s._]*$`)
	// bareJoin joins two episodes: "-", " to ", "&", or nothing. Only a space or
	// a dot does not: "E03.E10.Protocol" is episode 3.
	bareJoin = `(?:` + sep + `?(?:[-~–—～&+]|to)` + sep + `?)?`
	// reBareEps is reBareEp and every later episode that has its own E: "E01-E16",
	// "E01 to E16", "E01E02", "E01-E16END".
	reBareEps  = regexp.MustCompile(`(?i)\b(?:E|Ep|Episode` + sep + `?)(\d{1,4})(?:v(\d))?(` + bareJoin + `Ep?\d{1,4}(?:v\d)?(?:(?:` + bareJoin + `|` + sep + `)Ep?\d{1,4}(?:v\d)?)*)(?:END|FIN)?\b`)
	reBareNext = regexp.MustCompile(`(?i)([-~–—～]|to)?` + sep + `?Ep?(\d{1,4})(?:v(\d))?`)
	// reBareTo is the last episode as a plain number: "-16", ".to.16", "-16END".
	reBareTo = regexp.MustCompile(`(?i)^(?:[-~–—～]|` + sep + `to` + sep + `)(\d{1,4})(?:v(\d))?(END|FIN)?\b`)
	// reRunWord is a word that may stand between a run and its tags: the end of
	// a batch, or the channel or service it came from.
	reRunWord    = regexp.MustCompile(`(?i)^(?:END|Fin|Final|Complete|Batch|Netflix|Disney(?:\+|Plus)?|Coupang|Play|KBS\d?|MBC|SBS|tvN|JTBC|OCN|ENA|HQ|VIU|Viki|TVING|Wavve|iQIYI|WeTV|Youku|Kocowa|Bilibili|Subbed|VOSTFR)$`)
	reQuotedFile = regexp.MustCompile(`"([^"]+)\.([A-Za-z0-9]{2,4})"`)
)

// actNumber reads "Show - Act 2 [1080p]" as part 2 of a mini-series, as
// "Part 2" is. "Sister Act 2" has no dash before it and stays a title.
func actNumber(s string, ok bool) (showHit, int, int, bool) {
	m := reAct.FindStringSubmatchIndex(s)
	if !ok || m == nil || atoi(s[m[2]:m[3]]) == 0 || reYearNext.MatchString(s[m[3]:]) || reExtraEnd.MatchString(s[:m[0]]) {
		return showHit{}, 0, 0, false
	}
	return episodeHit(1, []int{atoi(s[m[2]:m[3]])}), m[0], m[3], true
}

// spaceGluedNumber sets such a number in the title apart, so it reads as
// "- 13 -" does. The tags are left alone: "x265-10-bit" holds no episode.
func spaceGluedNumber(s string) string {
	title := s
	if i := strings.IndexAny(s, "[("); i >= 0 {
		title = s[:i]
	}
	m := reGluedNumber.FindStringSubmatchIndex(title)
	if m == nil || tagNumbers[atoi(title[m[4]:m[5]])] || HasTag(title[:m[3]]) || reExtraEnd.MatchString(title[:m[3]]) || strings.HasPrefix(strings.ToLower(title[m[8]:]), "bit") {
		return s
	}
	end := m[5]
	if m[7] > 0 {
		end = m[7]
	}
	return s[:m[3]] + " - " + s[m[4]:end] + " - " + s[m[8]:]
}

// QuotedFile is the video file a Usenet subject quotes next to its file
// counter ("[1/8] \"[Group] Show - 02 [1080p].mkv\""). The words around it
// win when they say anything the file's name does not ("Second Season").
func QuotedFile(name string) (string, bool) {
	c := rePostCounter.FindStringIndex(name)
	if c == nil || strings.Count(name, `"`) != 2 {
		return "", false
	}
	m := reQuotedFile.FindStringSubmatchIndex(name)
	if m == nil || c[0] > m[0] && c[0] < m[1] || !videoExt[strings.ToLower(name[m[4]:m[5]])] {
		return "", false
	}
	file := name[m[2]:m[5]]
	known := strings.Fields(CleanName("x " + file))
	for _, w := range strings.Fields(CleanName("x " + rePostCounter.ReplaceAllString(name[:m[0]]+" "+name[m[1]:], " "))) {
		if w != "yenc" && !slices.Contains(known, w) {
			return "", false
		}
	}
	return file, true
}

// bareEpisodes reads episodes with no season before them. "E01-E16" is a run,
// for each end says it is an episode. "E01-16" is one only when it starts at 1
// and the tags follow: "E05-24" may be episode 5 of 24, and the 3 of "E01-3",
// shorter than the 01, the start of its name. On a file, "E01-16" may
// be episode 1 of 16, and stays that one. fix is the highest version's.
func bareEpisodes(s string, file bool) (eps []int, fix, start, end int, ok bool) {
	m := reBareEp.FindStringSubmatchIndex(s)
	if r := reBareEps.FindStringSubmatchIndex(s); r != nil && (m == nil || r[0] <= m[0]) {
		eps, fix = []int{atoi(s[r[2]:r[3]])}, showHit{}.version(s, r[4:6]).fix
		for _, x := range reBareNext.FindAllStringSubmatch(s[r[6]:r[7]], -1) {
			last, n := eps[len(eps)-1], atoi(x[2])
			switch {
			case n <= last || n-eps[0] > 2000:
				continue
			case x[1] == "":
				last = n - 1
			}
			for ; last < n; last++ {
				eps = append(eps, last+1)
			}
			fix = max(fix, atoi(x[3])-1)
		}
		return eps, fix, r[0], r[1], true
	}
	if m == nil {
		return nil, 0, 0, 0, false
	}
	eps, fix, start, end = []int{atoi(s[m[2]:m[3]])}, showHit{}.version(s, m[4:6]).fix, m[0], m[1]
	t := reBareTo.FindStringSubmatchIndex(s[end:])
	if t == nil || file || eps[0] != 1 {
		return eps, fix, start, end, true
	}
	num, rest := s[end+t[2]:end+t[3]], s[end+t[1]:]
	last := atoi(num)
	if last < 2 || last > 500 || len(num) < m[3]-m[2] || isYearNum(num) || tagNumbers[last] || reListChannels.MatchString(rest) ||
		t[6] < 0 && !tagsNext(rest) {
		return eps, fix, start, end, true
	}
	return span(1, last), max(fix, showHit{}.version(s[end:], t[4:6]).fix), start, end + t[1], true
}

// tagsNext says the name ends here or goes on with its tags. A language or a
// run word may start an episode's name ("E01-7.German.Spies"), so the word
// after it decides.
func tagsNext(rest string) bool {
	for {
		rest = strings.TrimLeft(rest, " ._-[]()")
		w := reListNext.FindString(rest)
		if !reRunWord.MatchString(w) && !isLangWord(w) {
			return knownNext(rest)
		}
		rest = rest[len(w):]
	}
}
