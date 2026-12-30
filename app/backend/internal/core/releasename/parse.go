package releasename

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Confidence levels (pick-rules.md section 2.3).
const (
	Sure    Conf = "sure"
	Likely  Conf = "likely"
	Guess   Conf = "guess"
	Unknown Conf = "unknown"
)

// Kinds a parse can have besides "movie".
const (
	KindEpisode      = "episode"       // one episode: S01E02, 1x02, Part 2
	KindMultiEpisode = "multi_episode" // S01E02E03, S01E02-E04
	KindSeasonPack   = "season_pack"   // a whole season: S01, Season 1
	KindMultiSeason  = "multi_season"  // S01-S03
	KindComplete     = "complete"      // the whole show, no season numbers
	KindDaily        = "daily"         // by air date: 2026.03.14
	KindAbsolute     = "absolute"      // anime running number: - 112
	KindSpecial      = "special"       // season 0, episode 0, OVA 2
)

// All patterns are compiled once, at start.
var (
	reSitePrefix = regexp.MustCompile(`(?i)^(?:[\[(]\s*)?(www\.)?([-a-z0-9]{1,256})\.(?:[a-z]{2,6}\.[a-z]{2,6}|xn--[a-z0-9-]{4,}|[a-z]{2,})\b(?:\s*[\])]|[ -]{2,})[ -]*`)
	reLangCount  = regexp.MustCompile(`^\d+[xX]([A-Za-z]+)$`)
	reSeparators = regexp.MustCompile(`[\s._()\[\]]+`)
	reLastBrack  = regexp.MustCompile(`\[([^\[\]]+)\]\s*$`)
	reBitDepth   = regexp.MustCompile(`(?i)^(8|10|12)-bit,?$`)
	reCRC        = regexp.MustCompile(`\s*\[[0-9A-Fa-f]{8}\]\s*$`)
	reNumNext    = regexp.MustCompile(`(?i)^(?:EP?|[XS])?\d{1,4}(?:E\d{1,4}|v\d|END)?$`)
	reLeadBrack  = regexp.MustCompile(`^\[([^\[\]]+)\]\s*`) // a group name may hold spaces: [Lab Fansub]
	reResWord    = regexp.MustCompile(`^(480|576|720|1080|2160)[pi]$`)
	reYear       = regexp.MustCompile(`^(19|20)\d\d$`)
	reParenYear  = regexp.MustCompile(`\s\((19|20)\d\d\)(\s|$)`)
	reBrackYear  = regexp.MustCompile(`\s\[((?:19|20)\d\d),([^\[\]]*)\]`)
	// "(Carpenter,1982)", "(1982, Director)", "(2025-2026)": a year set off
	// by a comma from words with no numbers, or a year range. Without the
	// comma it is left alone: "(US 2005)", "(Remastered 2019)", "(12 May 2019)".
	reParenYearMixed = regexp.MustCompile(`[\s.]\((?:([^()0-9]*),\s*((?:19|20)\d\d)|((?:19|20)\d\d)(?:\s*,([^()0-9]*)|\s*[-–]\s*(?:19|20)?\d\d))\)`)
	reChannels       = regexp.MustCompile(`(?:^|[^0-9])([1-9]) ([01])(?:$|[^0-9])`)
	reH26x           = regexp.MustCompile(`\b[hx] ?26([45])\b`)
	reFix            = regexp.MustCompile(`^(proper|repack|rerip)(\d)?$`)
	reArticle        = regexp.MustCompile(`^(.*), (The|A|An)$`)
	reDDP            = regexp.MustCompile(`^(ddpa|ddp|dd\+|eac3|ac3|dd|dts|aac|truehd|flac|opus|mp3|lpcm)(\d)?$`)
)

// siteTags are sites whose tag ends a name in brackets.
var siteTags = setOf("rarbg", "eztv", "ettv", "tgx", "yts")

var videoExt = map[string]bool{"mkv": true, "mp4": true, "avi": true, "m4v": true, "wmv": true, "mov": true, "webm": true, "mpg": true, "mpeg": true, "strm": true}

var exeExt = setOf("exe", "scr", "bat", "cmd", "msi", "msp", "lnk", "js", "jse", "vbs", "vbe", "ps1", "psm1", "com", "pif",
	"hta", "jar", "wsf", "wsh", "cpl", "msc", "reg", "scf", "inf", "application", "gadget", "appref-ms", "dll", "sys")

// Tag words: a token that is one of these (or matches a tag pattern) ends the title.
var tagWords = setOf(
	"bluray", "blu-ray", "bdrip", "brrip", "bd", "remux", "bdremux", "uhdremux", "uhd", "4k",
	"web", "web-dl", "webdl", "webrip", "web-rip", "webhd", "web-hd", "hdtv", "pdtv", "dvdrip", "dvdip", "dvd", "hdcam", "cam", "camrip",
	"hdts", "ts", "telesync", "complete", "iso", "bdmv",
	"x264", "x265", "h264", "h265", "hevc", "avc", "av1", "xvid", "vc1", "vc-1", "mpeg2", "10bit", "8bit",
	"dv", "dovi", "hdr", "hdr10", "hdr10plus", "hdr10+", "hlg",
	"atmos", "truehd", "dts-hd", "ma", "aac", "ac3", "eac3", "ddp", "opus", "flac",
	"amzn", "nf", "dsnp", "hmax", "atvp",
	"directors", "extended", "theatrical", "remastered", "imax", "unrated", "anniversary",
	"3d", "sbs", "hsbs", "ou", "hou",
	"proper", "repack", "rerip", "real", "internal", "sample", "featurette", "featurettes", "extras", "trailer",
	"upscaled", "upscale", "aius", "uprez", "upsuhd", "upscaleduhd", "regrade", "regraded", "re-graded", "ai-enhanced", "ai-upscaled", "dubbed", "hc", "hardsub", "hardcoded", "korsub", "passworded", "password",
	"multi", "dl", "dual",
	"audiodescription", "audiodesc", "audiodescribed", "audio-description", "ad-fr", "ad-en",
	// Source, size, codec and audio words that are never title words.
	"uhdbd", "uhd-bd", "uhdbdrip", "bdlight", "hddvd", "hd-dvd", "hddvdrip", "bdmux", "brdisk", "bd25", "bd50", "bd66", "bd100",
	"webmux", "ituneshd", "amazonhd", "amazonsd", "amazonuhd", "netflixhd", "netflixuhd", "disneyhd", "hbomaxhd", "maxdomehd",
	"hdrip", "sdtv", "ahdtv", "uhdtv", "hdtvrip", "tvrip", "dsrip", "dvbrip", "rawhd", "dvdr", "dvd-r", "dvd5", "dvd9",
	"dvdscr", "dvdscreener", "bdscr", "telecine", "hdtc", "workprint", "vhsrip", "ldrip", "8k", "fhd",
	"vp9", "divx", "mpeg-2", "ma10p", "hi10", "hi10p", "dts-x", "dtsx", "dts-es", "lpcm", "ddpa",
)

var langWords = map[string]string{
	"english": "en", "eng": "en", "french": "fr", "truefrench": "fr", "vff": "fr", "vfq": "fr",
	"vf": "fr", "vf2": "fr", "vfi": "fr", "vof": "fr",
	"german": "de", "ger": "de", "italian": "it", "ita": "it", "spanish": "es", "spa": "es",
	"russian": "ru", "rus": "ru", "japanese": "ja", "jpn": "ja", "korean": "ko", "kor": "ko",
}

// moreLangWords are read as languages after the title, but never end a title,
// because many are ordinary title words ("My Big Fat Greek Wedding"). Short
// words that clash with names (fin, dan, tur, pol, chi, pl, nl) stay out; hun
// is common in Hungarian release names and needs a tag on both sides.
var moreLangWords = map[string]string{
	"polish": "pl", "dutch": "nl", "flemish": "nl", "portuguese": "pt", "swedish": "sv", "swe": "sv",
	"danish": "da", "norwegian": "no", "finnish": "fi", "czech": "cs", "cze": "cs", "hungarian": "hu", "hun": "hu",
	"greek": "el", "hebrew": "he", "heb": "he", "turkish": "tr", "arabic": "ar", "hindi": "hi",
	"chinese": "zh", "mandarin": "zh", "thai": "th", "vietnamese": "vi", "ukrainian": "uk", "ukr": "uk",
	// Scene words and codes for the same languages.
	"fre": "fr", "fra": "fr", "swissgerman": "de", "videomann": "de", "castellano": "es", "espanol": "es",
	"español": "es", "esp": "es", "latino": "es", "brazilian": "pt", "dublado": "pt", "pt-br": "pt", "por": "pt",
	"pldub": "pl", "pl-dub": "pl", "dub-pl": "pl", "lektor": "pl", "lek-pl": "pl", "pl-lek": "pl",
	"hundub": "hu", "hebdub": "he", "cantonese": "zh", "vie": "vi", "jap": "ja",
	// More languages, by full name and a few unmistakable scene words.
	"bulgarian": "bg", "bgaudio": "bg", "romanian": "ro", "rodubbed": "ro", "catalan": "ca", "latvian": "lv", "lav": "lv",
	"lithuanian": "lt", "slovak": "sk", "icelandic": "is", "persian": "fa", "farsi": "fa", "bengali": "bn",
	"tamil": "ta", "telugu": "te", "malayalam": "ml", "kannada": "kn", "georgian": "ka", "urdu": "ur",
	"estonian": "et", "serbian": "sr", "croatian": "hr", "slovenian": "sl", "indonesian": "id", "malay": "ms",
	"albanian": "sq", "afrikaans": "af", "marathi": "mr", "tagalog": "tl", "filipino": "tl", "macedonian": "mk",
	"bosnian": "bs", "punjabi": "pa", "gujarati": "gu",
	// The rest of Radarr's list, with its scene words.
	"romansh": "rm", "romansch": "rm", "rumantsch": "rm", "mongolian": "mn", "khalkha": "mn",
	"geo": "ka", "kat": "ka", "catalán": "ca", "català": "ca",
	"tel": "te",
}

// upperLangCodes count only when written in upper case ("CZ", not "cz"), so
// a lower-case word in a name is never read as a language.
var upperLangCodes = map[string]string{"LT": "lt", "CZ": "cs", "PL": "pl", "BG": "bg", "SK": "sk", "DE": "de"}

// listedLangCodes are also words in some languages ("EN", "ES"), so they
// count only in a list, beside a language the name gives as audio ("CZ/EN").
var listedLangCodes = map[string]string{"EN": "en", "FR": "fr", "ES": "es", "RU": "ru", "HU": "hu", "RO": "ro"}

var editions = []struct{ words, name string }{
	{"directors cut", "Directors Cut"}, {"extended", "Extended"}, {"theatrical", "Theatrical"},
	{"remastered", "Remastered"}, {"imax", "IMAX"}, {"unrated", "Unrated"}, {"anniversary", "Anniversary"},
	{"final cut", "Final Cut"}, {"special edition", "Special Edition"}, {"open matte", "Open Matte"},
	{"criterion", "Criterion"}, {"uncut", "Uncut"},
}

var nextYear = time.Now().Year() + 1

// Conf is how sure the parser is about one field.
type Conf string

// Field is one parsed value with its confidence.
type Field[T any] struct {
	Value T    `json:"value"`
	Conf  Conf `json:"conf"`
}

// Audio is the parsed audio track.
type Audio struct {
	Format   string `json:"format,omitempty"`   // aac, ac3, eac3, dts, dts_hd_ma, truehd, flac, mp3, opus
	Channels string `json:"channels,omitempty"` // "5.1", "7.1"
	Atmos    bool   `json:"atmos,omitempty"`
}

// Hints are what the Source sent besides the name.
type Hints struct {
	Size     int64
	FileList []string
	// Show says the name is judged for a show search: a bare "- 12" is then
	// a running number and "Part 2" before tags a mini-series part.
	Show bool
	// Music says the name is judged for an album search: it is read as
	// "Artist - Album (Year) [tags]" or a scene music name.
	Music bool
	// MultiLanguages are what MULTi means on the Source the name came from
	// (its per-Source list); a name with MULTi then carries them too.
	MultiLanguages []string
	// NoLanguage are the languages a name from that Source carries when it
	// shows none (its per-Source list).
	NoLanguage []string
	// tagCut says an edition or ID tag was taken out of the name, so a bare year
	// may now end it. No more tags are taken out then.
	tagCut bool
}

// Result is a parsed Release name.
type Result struct {
	Original string        `json:"original"`
	Kind     Field[string] `json:"kind"`
	Title    Field[string] `json:"title"`
	// KanaTitle is the title read a second way, with the kana of words that
	// mix Latin letters and kana spelled out ("Re:ゼロ" as "Re:zero"). Empty
	// when no word is like that.
	KanaTitle  string          `json:"-"`
	Year       Field[int]      `json:"year"`
	Resolution Field[int]      `json:"resolution"`
	Source     Field[string]   `json:"source"`
	Codec      Field[string]   `json:"codec"`
	HDR        Field[[]string] `json:"hdr"`
	Audio      Audio           `json:"audio"`
	Languages  []string        `json:"languages,omitempty"`
	Edition    []string        `json:"edition,omitempty"`
	Group      Field[string]   `json:"group"`
	Fix        int             `json:"fix,omitempty"`
	Flags      []string        `json:"flags,omitempty"` // sorted
	Notes      []string        `json:"notes,omitempty"`
	// Show holds the episode numbers of a show Release; nil for a movie.
	Show *ShowNumbers `json:"show,omitempty"`
	// Music holds what an album Release name says; nil for movies and shows.
	Music *MusicInfo `json:"music,omitempty"`
	// Size is the whole Release's size in bytes when the judge knows it
	// (0: not known). Parse leaves it unset.
	Size int64 `json:"-"`
	// OriginalLanguage is the matched title's original language and
	// AudioLanguages a library file's audio track languages, when the judge
	// knows them; Parse leaves both unset.
	OriginalLanguage string   `json:"-"`
	AudioLanguages   []string `json:"-"`
	// AudioUnlabelled says an audio track of a library file names no language,
	// and VersionLanguages are those the Version it is in asks for.
	AudioUnlabelled  bool     `json:"-"`
	VersionLanguages []string `json:"-"`
	// NoAudio says a library file was read in full and has no audio track.
	NoAudio bool `json:"-"`
	// SourceLanguages are the audio languages the Source sent.
	SourceLanguages []string `json:"source_languages,omitempty"`
	// SourceAudio is the main audio track the Source's own report named;
	// it fills Audio when the release name says none.
	SourceAudio *Audio `json:"source_audio,omitempty"`
	// SourceFlags are the indexer flags the Source sent (freeleech,
	// internal, scene). Parse leaves them unset.
	SourceFlags []string `json:"source_flags,omitempty"`
	// TitleYear is the matched title's year when the judge knows it (0:
	// not known); a year trait test reads it when the name has no year.
	TitleYear int `json:"-"`
}

// ShowNumbers are the numbers a show Release names.
type ShowNumbers struct {
	Seasons  []int  `json:"seasons,omitempty"`  // one season; several for a multi-season pack
	Episodes []int  `json:"episodes,omitempty"` // empty for a whole season
	AirDate  string `json:"air_date,omitempty"` // YYYY-MM-DD (daily shows)
	Absolute []int  `json:"absolute,omitempty"` // anime running numbers
	Special  bool   `json:"special,omitempty"`  // season 0, episode 0, OVA
	Conf     Conf   `json:"conf"`               // guess when a number may be something else
	// Name is the episode name a single-episode or daily name gives after its
	// numbers ("Show.S07E13.Ultimatum.1080p": "Ultimatum"); "" when none.
	Name string `json:"name,omitempty"`
	// SeasonByName says the season was given by its name ("Show Rising 05"),
	// so it is the show's own season, however releases number it.
	SeasonByName bool `json:"-"`
	// SeasonGiven is another season number beside that name ("Show Rising
	// S05"): it must be the one releases use for the season named. Beside
	// running numbers it is the season named, which must have all of them.
	SeasonGiven int `json:"-"`
}

// IsShow says whether the name is a show Release (any kind but movie).
func (r *Result) IsShow() bool { return r.Show != nil }

// Has reports whether the Result carries flag f.
func (r *Result) Has(f string) bool { return slices.Contains(r.Flags, f) }

// multiSubs is a MULTi about subtitles, which says nothing about the audio.
var (
	multiSubs  = regexp.MustCompile(`(?i)(^|[^a-z0-9])multi[ ._-]?sub(s|bed|titles?|titled)?($|[^a-z0-9])`)
	multiAudio = regexp.MustCompile(`(?i)(^|[^a-z0-9])multi($|[^a-z0-9])`)
)

// MoreAudio says the name promises audio besides the languages it shows:
// MULTi (not only Multi-Subs), dual, or the original language kept.
func (r *Result) MoreAudio() bool {
	onlySubs := multiSubs.MatchString(r.Original) && !multiAudio.MatchString(multiSubs.ReplaceAllString(r.Original, " "))
	return r.Has("dual") || r.Has("original") || r.Has("multi") && !onlySubs
}

// Parse reads a Release name.
func Parse(name string, h Hints) Result {
	if h.Music {
		return parseMusic(name, h)
	}
	if file, ok := QuotedFile(name); ok {
		r := Parse(file, h)
		r.Original = name
		return r
	}
	// An "{edition-…}" tag is the edition, and its words and those of a media
	// ID tag are no part of the title or the other facts. A cut in the rest of
	// the name goes before a tag that names none ("Extended {edition-4K}").
	// Tags left after that one pass (tags inside tags) stay in the name.
	if !h.tagCut {
		bare, editions := CutEditionTags(name)
		if bare = CutIDTags(bare); bare != name {
			h.tagCut = true
			r := Parse(bare, h)
			r.Original = name
			cut := slices.IndexFunc(r.Edition, NamesCut)
			switch {
			case editions == nil:
			case cut >= 0 && !NamesCut(KnownEdition(strings.Join(editions, " "))):
				r.Edition = r.Edition[cut : cut+1]
			default:
				r.Edition = editions
			}
			return r
		}
	}
	r := Result{Original: name, Kind: sure("movie")}
	flags := map[string]bool{}
	s := strings.TrimSpace(decodeHTMLCodes(name))

	if n := sitePrefixLen(s); n > 0 {
		s = s[n:]
		flags["site_prefix"] = true
	}

	// Known extensions at the end. A program extension after a video one hides a program.
	sawExe, tsOver, file := false, false, false
	for {
		i := strings.LastIndexByte(s, '.')
		if i < 0 {
			break
		}
		ext := strings.ToLower(s[i+1:])
		switch {
		case exeExt[ext]:
			sawExe = true
		case (ext == "ts" || ext == "m2ts") && (videoExt[strings.ToLower(s[strings.LastIndexByte(s[:i], '.')+1:i])] || s[i+1:] == ext):
			// "x.mkv.ts" and a lower-case "x.ts" file (#1615): the ".ts" is an
			// extension, not telesync; scene names write telesync as "TS".
			tsOver = true
		case videoExt[ext]:
			if sawExe {
				flags["double_extension"] = true
			}
		default:
			i = -1
			file = file || ext == "ts" || ext == "m2ts" // a file or telesync
		}
		if i < 0 {
			break
		}
		s, file = s[:i], true
	}
	if sawExe {
		flags["executable"] = true
	}
	for _, f := range h.FileList {
		lf := strings.ToLower(f)
		if j := strings.LastIndexByte(lf, '.'); j >= 0 && exeExt[lf[j+1:]] {
			flags["executable"] = true
		}
	}

	if loc := reCRC.FindStringIndex(s); loc != nil {
		s = s[:loc[0]]
		flags["crc"] = true
	}

	// Such a bracket ends the title like "(2003)" (#1618): the year (the
	// first of a range) is kept as "(YYYY)" and the words are read as tags.
	// A name that already has a plain "(YYYY)" keeps that year.
	if !reParenYear.MatchString(s) {
		s = reParenYearMixed.ReplaceAllStringFunc(s, func(m string) string {
			g := reParenYearMixed.FindStringSubmatch(m)
			return strings.TrimRight(" ("+g[2]+g[3]+") "+strings.ReplaceAll(strings.TrimSpace(g[1]+g[4]), ",", " "), " ")
		})
	}

	// A repost marker at the end is not the group: some posters send a scene
	// name on with "-xpost" after the release group. Drop it so the group
	// before it is read, and cut a CRC that follows the marker.
	// "-Obfuscated" and "-Scrambled" are posting tools' marks of the same kind.
	// A stray mark after the group ("-playWEB;") is not part of it.
	s = strings.TrimRight(s, ";,!")
	repost := false
	for {
		i := strings.LastIndexByte(s, '-')
		if i <= 0 || !repostMarks[strings.ToLower(s[i+1:])] {
			break
		}
		s = s[:i]
		repost = true
		if loc := reCRC.FindStringIndex(s); loc != nil {
			s = s[:loc[0]]
			flags["crc"] = true
		}
	}

	// A site's tag in brackets at the end ("[rarbg]", "[eztv.re]", "[TGx]")
	// is not the group; YTS names carry only their own ("[YTS.MX]").
	siteGroup := ""
	if m := reLastBrack.FindStringSubmatchIndex(s); m != nil {
		site, _, _ := strings.Cut(strings.ToLower(s[m[2]:m[3]]), ".")
		if siteTags[site] {
			if site == "yts" {
				siteGroup = "YTS"
			}
			s = strings.TrimRight(s[:m[0]], " ._-")
		}
	}

	// A leading [group] (anime) is the group; brackets at the end then hold
	// tags or a checksum ("[1080p][Multi-Subs]", "[HEVC-x265]").
	leadGroup := ""
	if m := reLeadBrack.FindStringSubmatch(s); m != nil && !slices.ContainsFunc(strings.Fields(m[1]), isTag) {
		leadGroup = m[1]
	}

	// Group: the text after the last hyphen, unless that hyphen joins a tag
	// (WEB-DL, DTS-HD) or the text after it is not a group.
	var trailing []string
	if leadGroup != "" {
		r.Group = sure(leadGroup)
	} else if i := strings.LastIndexByte(s, '-'); i > 0 && i < len(s)-1 && s[i-1] != ' ' && s[i+1] != ' ' {
		tail := s[i+1:]
		// "[DV.WEB-GROUP]": tags and the group in one last bracket. The
		// closing bracket is not a word after the group.
		// Only when a quality tag joins the group ("WEB-GROUP"), not a
		// language or a plain word ("Multi-Subs", "Cut-Edition").
		if m := reLastBrack.FindStringSubmatchIndex(s); m != nil && m[2] < i && strings.ContainsAny(s[m[2]:i], " .") {
			w := s[m[2]:i]
			w = w[strings.LastIndexAny(w, " ._")+1:]
			lw := strings.ToLower(w)
			if _, lang := langWords[lw]; isTag(w) && !lang && lw != "multi" && lw != "dual" {
				tail = s[i+1 : m[3]]
			}
		}
		after := reSeparators.Split(strings.Trim(tail, " ._"), -1)
		// "-FLUX.heb", "-FLUX heb": a Hebrew-subtitle upload of the group's
		// release. The suffix says nothing about the audio and is not part
		// of the group; the old apps do not read "heb" either.
		if len(after) == 2 && strings.EqualFold(after[1], "heb") {
			after = after[:1]
		}
		before := s[:i]
		if j := strings.LastIndexAny(before, " ._()[]"); j >= 0 {
			before = before[j+1:]
		}
		// A name whose marker was cut may have a hyphen inside its title
		// (Spider-Man); the words after it are then not a group.
		compound := tagWords[strings.ToLower(before+"-"+after[0])] || (repost && len(after) > 1) ||
			reBitDepth.MatchString(before+"-"+after[0]) // "[4K, SDR, 10-bit]"
		// "S01E01-02", "1x01-02", a date: a number after the hyphen
		// that the episode reader takes as part of the episode numbers is
		// not a group. One reader decides, so a new episode form needs no
		// second pattern here.
		if !compound && reNumNext.MatchString(after[0]) {
			if _, _, end, ok := findShow(strings.ReplaceAll(s, "_", " "), false, h.Show, file); ok && end > i {
				compound = true
			}
		}
		allTags := true
		for _, t := range after[1:] {
			allTags = allTags && isTag(t)
		}
		// "Spider-Man 1080p": only title words come before the hyphen, so it
		// is one in the title.
		if !repost && onlyTitleWords(s[:i]) && !strings.ContainsAny(s[i+1:i+2], "._") && !rePartOrYear.MatchString(after[0]) {
			compound = true
		}
		// "WEBDL-1080p", the old apps' quality word at the end of a Library
		// file name: the part after the hyphen is a tag, not a group.
		if !compound && allTags && after[0] != "" && !isTag(after[0]) {
			r.Group = sure(after[0])
			trailing = after[1:]
			s = s[:i]
		}
	}
	// "(2160p WEB-DL English - GROUP)": the group ends a bracket of tags. The
	// " - GROUP" part is cut so the tags before it still read.
	if r.Group.Value == "" {
		if g, start, end := creditGroup(s); g != "" {
			r.Group = sure(g)
			s = s[:start] + s[end:]
		}
	}
	bracketGroup := false
	if r.Group.Value == "" {
		if m := reLastBrack.FindStringSubmatchIndex(s); m != nil {
			inner := s[m[2]:m[3]]
			// "[Thai]" at the end is a language, not the group, "[Bluray-1080p]"
			// the quality, and "[H265/2160p]" or "[10-bit]" neither.
			allTags := !slices.ContainsFunc(strings.Split(inner, "-"), func(w string) bool { return !isTag(w) })
			if specList(inner) == nil && !reBitDepth.MatchString(inner) && !strings.ContainsAny(inner, " .") && !isTag(inner) && !allTags && !strings.EqualFold(inner, "ad") && !allLangWords(inner) {
				r.Group = sure(inner)
				bracketGroup = true
				s = s[:m[0]]
			} else if allTags && !isTag(inner) {
				// "[WEBDL-1080p]", "[DV-HDR10+]": read each tag on its own.
				s = s[:m[2]] + strings.ReplaceAll(inner, "-", " ") + s[m[3]:]
			} else if strings.ContainsAny(inner, "-+") && allLangWords(inner) {
				// "[Hindi-English]": read each language on its own.
				s = s[:m[2]] + strings.NewReplacer("-", " ", "+", " ").Replace(inner) + s[m[3]:]
			}
		}
	}
	if IsIDTagGroup(r.Group.Value) { // "-78}" as HolyArrs before 1.4.18 could write it
		r.Group.Value = ""
	}
	if r.Group.Value == "" && siteGroup != "" {
		r.Group = sure(siteGroup)
	}
	if r.Group.Value == "" {
		r.Group.Conf = Unknown
	}

	// A leading [group] (anime) and the episode numbers make a show Release.
	body, lead := s, ""
	if m := reLeadBrack.FindStringSubmatchIndex(s); m != nil && !slices.ContainsFunc(strings.Fields(s[m[2]:m[3]]), isTag) {
		body, lead = s[m[1]:], s[m[2]:m[3]]
	}
	// Underscores are word characters to the patterns; read them as spaces
	// (same length, so the places found stay right).
	body = strings.ReplaceAll(body, "_", " ")
	// "[Group].Title.-.05.[1080p]": a dotted anime name reads like a
	// spaced one (same length, so the places found stay right).
	dotted := lead != "" && !strings.Contains(strings.TrimSpace(body), " ")
	if dotted {
		body = strings.ReplaceAll(body, ".", " ")
	}
	sh, pre, kana, post, isShow, backwards := bracketTitleShow(body, lead != "", h.Show)
	if !isShow && !backwards {
		var start, end int
		if sh, start, end, isShow = findShow(body, lead != "", h.Show, file); isShow {
			pre, post = body[:start], body[end:]
		} else if glued := spaceGluedNumber(body); dotted && h.Show && glued != body {
			if sh, start, end, isShow = findShow(glued, true, true, file); isShow {
				pre, post = glued[:start], glued[end:]
			}
		}
	}
	if isShow {
		// An anime name puts its group first; a last bracket such as
		// "[Batch]" or "[Multi-Sub]" is then not the group.
		if lead != "" && (r.Group.Conf == Unknown || bracketGroup) {
			r.Group = sure(lead)
		}
		parseShow(&r, sh, pre, post, trailing, lead != "", flags, h)
		if kana != "" {
			r.KanaTitle = kana
		}
		for f := range flags {
			r.Flags = append(r.Flags, f)
		}
		slices.Sort(r.Flags)
		return r
	}

	// "Title [2003, Country, Genre, WEB-DL 2160p]" (RuTracker): a year
	// first in square brackets ends the title, like "(2003)"; the rest of
	// that bracket is tags split by commas.
	if m := reBrackYear.FindStringSubmatchIndex(s); m != nil {
		s = s[:m[0]] + " (" + s[m[2]:m[3]] + ") " + strings.ReplaceAll(s[m[4]:m[5]], ",", " ") + s[m[1]:]
	}
	toks := reSeparators.Split(strings.TrimSpace(s), -1)
	toks = slices.DeleteFunc(toks, func(t string) bool { return t == "" })
	toks = append(splitTagPairs(toks), trailing...)

	// Anchor: the first tag, and the last year before it. A year in
	// brackets, as the old apps name Library folders and files
	// ("Charlotte's Web (1973) Bluray-1080p"), ends the title, so title
	// words before it are never read as tags.
	titleUpTo := 0
	parenYear := false
	if m := reParenYear.FindStringIndex(s); m != nil {
		parenYear = true
		pre := reSeparators.Split(strings.TrimSpace(s[:m[0]]), -1)
		titleUpTo = len(slices.DeleteFunc(pre, func(t string) bool { return t == "" }))
	}
	first := len(toks)
	for i, t := range toks {
		if i > titleUpTo && isTag(t) && !titleTag(toks, i) && !langInTitle(toks, i) {
			first = i
			break
		}
	}
	yearAt := -1
	for i := 1; i < first; i++ {
		// A year that ends the name is read as part of the title
		// ("Show Name 1984"), unless brackets ("Show Name (2003).avi") or a
		// dash ("Title - 2003.avi") set it apart.
		last := i+1 == len(toks)
		// "*2005*": some anime names star the year.
		if t := strings.Trim(toks[i], "*"); reYear.MatchString(t) && (!last || tsOver || h.tagCut || parenYear && i == titleUpTo || toks[i-1] == "-") {
			if y, _ := strconv.Atoi(t); y <= nextYear {
				yearAt = i
			}
		}
	}
	end, toks := first, yearAfterLanguage(&r, toks, first, yearAt)
	if yearAt >= 0 {
		end = yearAt
		// "Title - 2003": the dash only sets the year apart.
		for end > 1 && toks[end-1] == "-" {
			end--
		}
		y, _ := strconv.Atoi(strings.Trim(toks[yearAt], "*"))
		r.Year = sure(y)
	} else if r.Year.Value == 0 {
		r.Year.Conf = Unknown
	}
	r.KanaTitle = kanaReading(toks[:end])
	title := strings.TrimRight(strings.Join(latinRun(toks[:end]), " "), " /") // "RU / EN / (2026)"
	if m := reArticle.FindStringSubmatch(title); m != nil {
		title = m[2] + " " + m[1]
	}
	r.Title = sure(title)
	if r.Year.Value == 0 && end == 1 && reNumber(toks[0]) {
		// "1871.1080p": the number is the title, the year is open.
		r.Year.Conf = Guess
		r.Title.Conf = Likely
	}

	tags := toks[end:]
	if yearAt >= 0 {
		tags = toks[yearAt+1:]
	}
	readTags(&r, tags, flags, h)
	// MULTi.CA names a Québec French dub, so French is one of its languages.
	if flags["multi"] && !slices.Contains(r.Languages, "fr") && FrenchVersion(name) != "" {
		r.Languages = append(r.Languages, "fr")
	}
	// ES-LAT, ES-ES and the like name Spanish without a word the tags read.
	if !slices.Contains(r.Languages, "es") && SpanishVersion(name) != "" {
		r.Languages = append(r.Languages, "es")
	}

	for f := range flags {
		r.Flags = append(r.Flags, f)
	}
	slices.Sort(r.Flags)
	return r
}

// sitePrefixLen is the length of a site's name in front of a Release name
// ("[ Torrent911.io ] ", "(site.org) ", "www.site.org - "), or 0. Without
// a bracket the domain needs "www.", so a dotted title before " - "
// ("Dr.Dre - 2001", "Mr.Robot - S01E01") stays. "[Naruto-Kun.Hu]" is an
// anime group, not a site.
func sitePrefixLen(s string) int {
	m := reSitePrefix.FindStringSubmatchIndex(s)
	if m == nil || s[0] != '[' && s[0] != '(' && m[2] < 0 || strings.EqualFold(s[m[4]:m[5]], "naruto-kun") {
		return 0
	}
	return m[1]
}

func setOf(words ...string) map[string]bool {
	m := make(map[string]bool, len(words))
	for _, w := range words {
		m[w] = true
	}
	return m
}

func isTag(tok string) bool {
	t := strings.ToLower(tok)
	if tagWords[t] || reResWord.MatchString(t) || reResAny.MatchString(t) || reResPixel.MatchString(t) && len(t) >= 7 || reGlued.MatchString(t) || reDDP.MatchString(t) || reFix.MatchString(t) {
		return true
	}
	if _, ok := langWords[t]; ok {
		return true
	}
	return false
}

// rePartOrYear is what a name may put after a title's hyphen itself:
// "Movie-2010", "Movie-cd1".
var rePartOrYear = regexp.MustCompile(`(?i)^(?:(?:19|20)\d\d|(?:cd|dis[ck]|part|pt)\d+)$`)

// onlyTitleWords says s ends in a word and has no digit and no word a release
// name adds to the title. In doubt it says no.
func onlyTitleWords(s string) bool {
	if strings.ContainsAny(s, "0123456789") || strings.TrimRight(s, " ._") != s || len(KnownEditions(s)) > 0 {
		return false
	}
	return !slices.ContainsFunc(reSeparators.Split(s, -1), func(w string) bool {
		return isTag(w) || slices.ContainsFunc(strings.FieldsFunc(w, func(r rune) bool { return r == '-' || r == '+' || r == '_' }), func(w string) bool {
			low := strings.ToLower(w)
			return isTag(w) || isLangWord(w) || notGroupWords[low] || low == "limited" || low == "nordic"
		})
	})
}

// IsTitleEnd says g is no group but the end of a title with a hyphen: "Man"
// of "Spider-Man 1080p".
func IsTitleEnd(name, g string) bool {
	before, after, ok := strings.Cut(name, "-"+g)
	return ok && g != "" && before != "" && onlyTitleWords(before) && !rePartOrYear.MatchString(g) &&
		(after == "" || strings.ContainsAny(after[:1], " ._([{"))
}

// HasTag says one of the words of s is a quality, source or language tag.
func HasTag(s string) bool {
	return slices.ContainsFunc(reSeparators.Split(s, -1), isTag)
}

func reNumber(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if !unicode.IsDigit(c) {
			return false
		}
	}
	return true
}

// StripSitePrefix drops a site's name in front of a Release name
// ("[www.site.org] - Name" gives "Name"); any other name stays as it is.
func StripSitePrefix(s string) string {
	t := strings.TrimSpace(s)
	if n := sitePrefixLen(t); n > 0 && n < len(t) {
		return t[n:]
	}
	return s
}
