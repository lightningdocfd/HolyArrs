package releasename

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// reDottedYear is a year set off by dots ("Album.2026.MP3"): in that word
// dots stand for spaces, although the rest of the name has real ones.
var reDottedYear = regexp.MustCompile(`\.(?:19|20)\d\d(?:\.|$)`)

// reDottedDate is a word that is a date ("12.05.2019").
var reDottedDate = regexp.MustCompile(`^\d{1,2}\.\d{1,2}\.\d{4}$`)

// spaceDottedWords spaces out the words of a name that are written with dots
// around a year.
func spaceDottedWords(s string) string {
	if !reDottedYear.MatchString(s) {
		return s
	}
	words := strings.Fields(s)
	for i, w := range words {
		if reDottedYear.MatchString(w) && !reDottedDate.MatchString(w) {
			words[i] = dotsToSpaces(w)
		}
	}
	return strings.Join(strings.Fields(strings.Join(words, " ")), " ")
}

// dotsToSpaces turns dots into spaces; the dot of a sample rate (44.1) stays.
func dotsToSpaces(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c == '.' && !rateDot(b, i) {
			b[i] = ' '
		}
	}
	return string(b)
}

func rateDot(b []byte, i int) bool {
	digit := func(k int) bool { return k >= 0 && k < len(b) && b[k] >= '0' && b[k] <= '9' }
	if !digit(i+1) || digit(i+2) {
		return false
	}
	k := i
	for digit(k - 1) {
		k--
	}
	switch string(b[k:i]) {
	case "44", "88", "176", "352":
		return true
	}
	return false
}

// headFormats are the format words that are never part of an artist's name
// ("Wave", "Ape" and "Opus" can be).
var headFormats = setOf("flac", "alac", "mp3", "aac", "m4a", "ogg", "wavpack", "dsd")

// strongFormat says a lower-case word starts with a format ("flac", "flac[16bit").
func strongFormat(w string) bool {
	w, _, _ = strings.Cut(strings.Trim(w, "()[]{},;:"), "[")
	return headFormats[w]
}

// sceneHeadHasTags says the first hyphen piece of a name is not a bare artist:
// it holds a format, or a year with words after it, so the hyphen belongs to
// "-GROUP" or "CD-Rip" and the name has no clear split.
func sceneHeadHasTags(head string) bool {
	words := strings.Fields(strings.ToLower(head))
	for i, w := range words {
		if i > 0 && (strongFormat(w) || isYearWord(strings.Trim(w, "()[]{},;:")) && i < len(words)-1) {
			return true
		}
	}
	return false
}

// endsInYear says a piece holds an artist, an album and then a year
// ("Artist.Album.2014-GRP").
func endsInYear(seg string) bool {
	words := strings.Fields(seg)
	return len(words) > 2 && isYearWord(strings.Trim(words[len(words)-1], "()[]{}"))
}

// tagsSetOff says the words after a name's first hyphen end in tags that dots
// or spaces set off ("182.Album.1999.FLAC" of "Blink-182.Album.1999.FLAC"):
// the hyphen is part of a word and does not split artist from album.
func tagsSetOff(seg string) bool {
	words := strings.Fields(strings.ToLower(seg))
	if len(words) > 0 && discographyWord(words[0]) {
		return false
	}
	for i, w := range words {
		if i > 0 && (strongFormat(w) || isYearWord(strings.Trim(w, "()[]{}")) && (i == len(words)-1 || musicAllTags(strings.Join(words[i+1:], " ")))) {
			return true
		}
	}
	return false
}

// spaceHyphens turns hyphens into spaces; one between digits (24-96,
// 1975-2014) stays.
func spaceHyphens(s string) string {
	digit := func(i int) bool { return i >= 0 && i < len(s) && s[i] >= '0' && s[i] <= '9' }
	b := []byte(s)
	for i, c := range b {
		if c == '-' && !(digit(i-1) && digit(i+1)) {
			b[i] = ' '
		}
	}
	return string(b)
}

// sceneGroup is the last hyphen piece of a name when it reads as a group.
func sceneGroup(segs []string) string {
	if len(segs) < 2 {
		return ""
	}
	last := segs[len(segs)-1]
	// "CD-Rip", "WEB-DL" and "Hi-Res" are not a group.
	if l := strings.ToLower(last); l == "rip" || l == "dl" || l == "res" || strings.ContainsAny(last, " ()[]") || musicAllTags(last) {
		return ""
	}
	return last
}

// cutLeadingYear takes the year off "1979 - The Wall" and "[1979] The Wall". A
// year with only tags after it is the album's name ("1984 - FLAC").
func cutLeadingYear(s string) (rest, year string) {
	inner, after, ok := musicBracket(s)
	if !ok {
		inner, after, ok = strings.Cut(s, " - ")
	}
	if inner = strings.TrimSpace(inner); !ok || !isYearWord(inner) || after == "" || musicAllTags(after) || musicTagStart(after) {
		return s, ""
	}
	return after, inner
}

// maxMusicReadings bounds the readings of a name full of years.
const maxMusicReadings = 12

var readingBreaks = strings.NewReplacer("-", " ", "(", " ", ")", " ", "[", " ", "]", " ", "{", " ", "}", " ")

// otherRecording are words that name another recording than the album itself:
// whatever was read before one is not the whole name.
var otherRecording = setOf("live", "demo", "demos", "karaoke", "remix", "remixes", "tribute", "tour", "vol", "volume",
	"instrumental", "instrumentals", "bootleg", "concert", "covers", "outtakes", "mixtape",
	"acoustic", "commentary", "sessions")

// videoWords make a name a film or a concert video.
var videoWords = setOf("480p", "576p", "720p", "1080p", "1080i", "2160p", "bluray", "bdrip", "brrip", "dvdrip", "x264", "x265", "h264", "h265", "hevc", "xvid", "dvdr", "pal", "ntsc", "mkv", "ac3")

// releaseWords may stand between the year and the format of the album itself.
// Any other word there ("Acoustic Sessions", "B-Sides") makes it another
// recording, or belongs to a longer album name.
var releaseWords = setOf("version", "rip", "dl", "hi", "res", "bits", "khz", "master", "mastered", "digital", "stereo", "mono",
	"retail", "promo", "advance", "explicit", "clean", "int", "us", "uk", "eu", "jp", "shm", "mfsl", "mofi", "eac", "log", "cue", "super", "for", "disc", "discs", "cds")

// releaseWord says a word after the year is a tag or tells of the release.
func releaseWord(w string) bool {
	return releaseWords[w] || hardMusicTag(w) || musicTagWord(w) || reNumber(strings.ReplaceAll(w, ".", "")) || reOrdinal.MatchString(w) ||
		reMusicDepth.MatchString(w) || reMusicRate.MatchString(w) || reMusicDiscWord.MatchString(w) || reMusicDiscCountWord.MatchString(w)
}

var reOrdinal = regexp.MustCompile(`^\d{1,3}(?:st|nd|rd|th)$`)

// musicReadings gives the words a name without a clear split may spend on its
// artist and album, the longest first: up to each year (and with it when only
// tags follow, "Taylor Swift 1989 2014"), up to an edition or a source, up to
// the first format, and region, the words before the first tag. The matcher
// knows the artists and their albums, so it can tell which one is meant.
func musicReadings(s, region, group string) []string {
	words := strings.Fields(readingBreaks.Replace(s))
	var out []string
	add := func(r string) {
		if r != "" && len(out) < maxMusicReadings && !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	upTo := func(n int) string { return strings.Join(words[:max(n, 0)], " ") }
	end := len(words)
	if group != "" {
		end-- // the group is no word of the name
	}
	ended, other, dated := false, false, false
	for i := 1; i < end; i++ {
		w, next := musicWordAt(words, i), musicWordAt(words, i+1)
		switch {
		case videoWords[w] || w == "h" && (next == "264" || next == "265"):
			return nil
		case otherRecording[w] || dated && !ended && !releaseWord(w):
			out, other = nil, true
		case ended:
		case headFormats[w] || kbpsWord(w) || reMusicDepth.MatchString(w) || reMusicDiscCountWord.MatchString(w) || reMusicDiscWord.MatchString(w):
			add(upTo(i))
			ended = true
		case isYearWord(w):
			dated = true
			add(upTo(i))
			if hardMusicTag(next) || editionStart(next, musicWordAt(words, i+2)) {
				add(upTo(i + 1))
			}
		case editionStart(w, next) || musicTagBefore(w, next):
			add(upTo(i))
		}
	}
	if !ended {
		add(upTo(end))
		add(upTo(len(words)))
	}
	// A name with neither hyphen nor group was always read this way.
	if !other || group == "" && spaceHyphens(s) == s {
		add(region)
	}
	slices.SortStableFunc(out, func(a, b string) int { return len(b) - len(a) })
	return out
}

// kbpsWord says a word is a bit rate: "320kbps", "320k", not "24K".
func kbpsWord(w string) bool {
	m := reMusicKbps.FindStringSubmatch(w)
	if m == nil {
		return false
	}
	n, _ := strconv.Atoi(m[1])
	return musicBitrates[n] || !strings.HasSuffix(w, "k")
}

func musicWordAt(words []string, i int) string {
	if i >= len(words) {
		return ""
	}
	return strings.ToLower(strings.Trim(words[i], ",;:"))
}

// musicTagBefore says w is a source or a format, going by the word after it:
// "Tape", "Wave" and "Opus" are also words of names.
func musicTagBefore(w, next string) bool {
	_, source := musicSources[w]
	_, format := musicFormats[w]
	return (source || format) && (next == "rip" || next == "dl" || hardMusicTag(next))
}

// hardMusicTag says a word is a year, a format, a source or a bit rate, or
// that the name ends here.
func hardMusicTag(w string) bool {
	_, source := musicSources[w]
	_, format := musicFormats[w]
	n, _ := strconv.Atoi(w)
	return w == "" || w == "hi" || w == "24" || n >= 128 && musicBitrates[n] || source || format || isYearWord(w) || kbpsWord(w) || reMusicDepth.MatchString(w)
}

// editionStart says an edition of the same album starts at w ("Deluxe
// Edition", "Remastered 2011", "20th Anniversary Edition"). Live and bonus may name
// another recording and stay in the name.
func editionStart(w, next string) bool {
	switch w {
	case "super":
		return next == "deluxe"
	case "deluxe", "expanded", "remaster", "remastered", "reissue", "limited", "special", "collectors":
		return next == "edition" || next == "version" || hardMusicTag(next)
	}
	return next == "anniversary" && reOrdinal.MatchString(w)
}

// nameWord says a format word is part of a name: "Wave", "Ape" and "Opus" are
// when they start it or a plain word follows them, and "Wave" when it ends the
// words before the year.
func nameWord(w, next string, first bool) bool {
	if w != "Wave" && w != "Ape" && w != "Opus" {
		return false
	}
	next, _, _ = strings.Cut(next, "-") // "Opus.128-GRP"
	return first || !hardMusicTag(next) || w == "Wave" && (next == "" || isYearWord(next))
}

// cutEdition takes an edition off the end of the words before the tags.
func cutEdition(s string) (name, edition string) {
	words := strings.Fields(s)
	for i := 1; i < len(words); i++ {
		if editionStart(musicWordAt(words, i), musicWordAt(words, i+1)) {
			return strings.Join(words[:i], " "), strings.Join(words[i:], " ")
		}
	}
	return s, ""
}

var (
	reMusicBrackets = regexp.MustCompile(`\([^()]*\)|\[[^\[\]]*\]`)
	// discographyLeadIns are the words between an artist and "Discography".
	discographyLeadIns = setOf("complete", "full", "entire", "whole", "mega", "huge", "studio", "album", "albums", "the", "band", "official")
)

// cutDiscography gives the artist of a discography with no clear split: the
// words before "Discography", without brackets, years and words such as
// "Complete". "Complete Discography" with no range of years may be an album.
func cutDiscography(s string) (string, bool) {
	words := strings.Fields(reMusicBrackets.ReplaceAllString(s, " "))
	for i := 1; i < len(words); i++ {
		if !discographyWord(musicWordAt(words, i)) {
			continue
		}
		if musicWordAt(words, i-1) == "complete" && !reMusicYearRange.MatchString(s) {
			return "", false
		}
		for i > 1 {
			w := musicWordAt(words, i-1)
			tag := musicTagWord(w) && !nameWord(words[i-1], musicWordAt(words, i), false) || reMusicDepth.MatchString(w) || reMusicYearRange.MatchString(w) ||
				isYearWord(w) && (i > 2 || !strings.EqualFold(words[0], "the")) // not of "The 1975"
			if !tag && !discographyLeadIns[w] {
				break
			}
			i--
		}
		return strings.Join(words[:i], " "), true
	}
	return "", false
}

func discographyWord(w string) bool {
	return w == "discography" || w == "discografia" || w == "diskografie"
}

// cutTagBrackets takes the brackets off the end of s from the first that holds
// a tag on, and gives their insides; one that starts s stays.
func cutTagBrackets(s string) (rest string, tags []string) {
	open := map[byte]byte{')': '(', ']': '[', '}': '{'}
	rest = s
	n := 0
	for s != "" {
		o, ok := open[s[len(s)-1]]
		if !ok {
			break
		}
		i := strings.LastIndexByte(s, o)
		if i <= 0 {
			break
		}
		inner := s[i+1 : len(s)-1]
		tags = append(tags, inner)
		s = strings.TrimSpace(s[:i])
		if musicTagText(inner) {
			rest, n = s, len(tags)
		}
	}
	tags = tags[:n]
	slices.Reverse(tags)
	return rest, tags
}

// dropTitleYears takes a range of years ("Greatest Hits (1991-2003)[2004/FLAC]")
// out of the brackets when they, or a later segment, give the release's year.
func dropTitleYears(brackets, segs []string) []string {
	out := make([]string, len(brackets))
	for i, b := range brackets {
		out[i] = reMusicYearRange.ReplaceAllString(b, " ")
	}
	if slices.ContainsFunc(out, hasYearWord) || slices.ContainsFunc(segs, hasYearWord) {
		return out
	}
	return brackets
}

// musicSaysLive says a tag names a live recording: it starts with "Live", after
// any year. "Deluxe Edition + Live Tracks" and "Live Bonus Tracks" are extras.
func musicSaysLive(s string) bool {
	ws := musicTagWords(s)
	for len(ws) > 0 && isYearWord(ws[0]) {
		ws = ws[1:]
	}
	return len(ws) > 0 && ws[0] == "live" && (len(ws) == 1 || ws[1] != "bonus" && ws[1] != "tracks" && ws[1] != "disc")
}

func musicTagWords(s string) []string { return reMusicWord.FindAllString(strings.ToLower(s), -1) }
