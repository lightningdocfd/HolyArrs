package subtitles

import "strings"

// language holds one language: its ISO 639-1 code, its ISO 639-2 codes (the
// bibliographic and terminology forms, which mostly match) and its English name.
type language struct {
	two, threeB, threeT, name string
}

var languages = []language{
	{"af", "afr", "afr", "Afrikaans"}, {"ar", "ara", "ara", "Arabic"}, {"as", "asm", "asm", "Assamese"}, {"be", "bel", "bel", "Belarusian"}, {"bg", "bul", "bul", "Bulgarian"},
	{"bn", "ben", "ben", "Bengali"}, {"bs", "bos", "bos", "Bosnian"}, {"ca", "cat", "cat", "Catalan"}, {"ceb", "ceb", "ceb", "Cebuano"},
	{"ckb", "ckb", "ckb", "Kurdish (Sorani)"}, {"cs", "cze", "ces", "Czech"}, {"cy", "wel", "cym", "Welsh"}, {"da", "dan", "dan", "Danish"},
	{"de", "ger", "deu", "German"}, {"el", "gre", "ell", "Greek"}, {"en", "eng", "eng", "English"},
	{"eo", "epo", "epo", "Esperanto"}, {"es", "spa", "spa", "Spanish"},
	{"es-419", "es-419", "es-419", "Spanish (Latin America)"}, {"et", "est", "est", "Estonian"},
	{"eu", "baq", "eus", "Basque"}, {"fa", "per", "fas", "Persian"}, {"fi", "fin", "fin", "Finnish"},
	{"fr", "fre", "fra", "French"},
	{"fr-ca", "fr-ca", "fr-ca", "French (Canada)"}, {"ga", "gle", "gle", "Irish"}, {"gd", "gla", "gla", "Scottish Gaelic"}, {"gl", "glg", "glg", "Galician"}, {"ha", "hau", "hau", "Hausa"},
	{"he", "heb", "heb", "Hebrew"}, {"hi", "hin", "hin", "Hindi"}, {"hr", "hrv", "hrv", "Croatian"},
	{"ht", "hat", "hat", "Haitian Creole"}, {"hu", "hun", "hun", "Hungarian"}, {"hy", "arm", "hye", "Armenian"}, {"id", "ind", "ind", "Indonesian"}, {"ig", "ibo", "ibo", "Igbo"},
	{"is", "ice", "isl", "Icelandic"}, {"it", "ita", "ita", "Italian"}, {"ja", "jpn", "jpn", "Japanese"}, {"jv", "jav", "jav", "Javanese"},
	{"ka", "geo", "kat", "Georgian"}, {"kk", "kaz", "kaz", "Kazakh"}, {"km", "khm", "khm", "Khmer"},
	{"ko", "kor", "kor", "Korean"}, {"ku", "kur", "kur", "Kurdish"}, {"ky", "kir", "kir", "Kyrgyz"}, {"lb", "ltz", "ltz", "Luxembourgish"}, {"lo", "lao", "lao", "Lao"}, {"lt", "lit", "lit", "Lithuanian"},
	{"lv", "lav", "lav", "Latvian"}, {"mg", "mlg", "mlg", "Malagasy"}, {"mk", "mac", "mkd", "Macedonian"}, {"ml", "mal", "mal", "Malayalam"},
	{"mn", "mon", "mon", "Mongolian"}, {"mr", "mar", "mar", "Marathi"}, {"kn", "kan", "kan", "Kannada"}, {"rm", "roh", "roh", "Romansh"}, {"ms", "may", "msa", "Malay"}, {"mt", "mlt", "mlt", "Maltese"}, {"my", "bur", "mya", "Burmese"},
	{"nb", "nob", "nob", "Norwegian Bokmål"}, {"ne", "nep", "nep", "Nepali"}, {"nl", "dut", "nld", "Dutch"},
	{"nn", "nno", "nno", "Norwegian Nynorsk"}, {"no", "nor", "nor", "Norwegian"}, {"or", "ori", "ori", "Odia"}, {"pa", "pan", "pan", "Punjabi"},
	{"pl", "pol", "pol", "Polish"}, {"pt", "por", "por", "Portuguese"}, {"pt-br", "pob", "pob", "Portuguese (Brazil)"},
	{"pt-pt", "pt-pt", "pt-pt", "Portuguese (Portugal)"},
	{"ro", "rum", "ron", "Romanian"},
	{"ru", "rus", "rus", "Russian"}, {"sd", "snd", "snd", "Sindhi"}, {"si", "sin", "sin", "Sinhala"}, {"sk", "slo", "slk", "Slovak"},
	{"sl", "slv", "slv", "Slovenian"}, {"so", "som", "som", "Somali"}, {"sq", "alb", "sqi", "Albanian"}, {"sr", "srp", "srp", "Serbian"}, {"su", "sun", "sun", "Sundanese"},
	{"sv", "swe", "swe", "Swedish"}, {"sw", "swa", "swa", "Swahili"}, {"ta", "tam", "tam", "Tamil"},
	{"te", "tel", "tel", "Telugu"}, {"tg", "tgk", "tgk", "Tajik"}, {"th", "tha", "tha", "Thai"}, {"tl", "tgl", "tgl", "Tagalog"},
	{"tr", "tur", "tur", "Turkish"}, {"uk", "ukr", "ukr", "Ukrainian"}, {"ur", "urd", "urd", "Urdu"},
	{"uz", "uzb", "uzb", "Uzbek"}, {"vi", "vie", "vie", "Vietnamese"}, {"xh", "xho", "xho", "Xhosa"}, {"yo", "yor", "yor", "Yoruba"}, {"zh", "chi", "zho", "Chinese"},
	{"zh-hans", "chs", "zh-hans", "Chinese (Simplified)"}, {"zh-hant", "cht", "zh-hant", "Chinese (Traditional)"},
	{"zh-yue", "yue", "yue", "Chinese (Cantonese)"},
}

// variantSpellings are the other names files, sites and players use for the
// regional and script kinds of a language. A plain base code (zh, pt, es, fr)
// still means any kind of that language.
var variantSpellings = map[string][]string{
	"ckb":     {"sorani", "central kurdish", "kurdish sorani", "ku-arab", "ku-iq", "ku-ir", "ku-arab-iq", "ku-arab-ir", "ku_iq", "ku_ir"},
	"ht":      {"haitian", "kreyol"},
	"gd":      {"gaelic (scottish)", "scots gaelic"},
	"pt-br":   {"pb", "ptbr", "pt_br", "br_pt", "br-pt", "brazilian", "brazilian portuguese", "portuguese (brazilian)", "pt-latn-br"},
	"pt-pt":   {"ptpt", "pt_pt", "european portuguese", "portuguese (european)"},
	"zh-hans": {"zh-cn", "zh-sg", "zh-my", "zhcn", "zh_cn", "simplified chinese", "chinese simplified", "chinese (simplified)", "zh-hans-cn", "zh-hans-sg"},
	"zh-hant": {"zh-tw", "zh-hk", "zh-mo", "zhtw", "zh_tw", "big5", "traditional chinese", "chinese traditional", "chinese (traditional)", "zh-hant-tw", "zh-hant-hk"},
	"zh-yue":  {"cantonese", "zh-ca", "yue-hk", "yue-hant", "yue-hans", "chinese (cantonese)"},
	"es-419":  {"es-la", "es-mx", "es-ar", "es-co", "es-cl", "es-pe", "es-ve", "es-us", "es_419", "es_mx", "latino", "spanish (latino)", "spanish (latin america)", "latin american spanish"},
	"fr-ca":   {"fr_ca", "frca", "canadian french", "french (canadian)"},
}

var byCode = func() map[string]language {
	m := map[string]language{}
	for _, l := range languages {
		m[l.two], m[l.threeB], m[l.threeT] = l, l, l
		m[strings.ToLower(l.name)] = l
	}
	// Extra spellings that files and sites use.
	for code, spellings := range variantSpellings {
		for _, s := range spellings {
			m[s] = m[code]
		}
	}
	m["iw"] = m["he"]
	m["kmr"] = m["ku"] // Kurmanji, the Kurdish the app speaks
	m["in"] = m["id"]
	m["jw"] = m["jv"]
	m["ory"], m["oriya"] = m["or"], m["or"]
	m["mo"] = m["ro"]
	m["mol"] = m["ro"]
	m["moldavian"] = m["ro"]
	m["moldovan"] = m["ro"]
	m["english"] = m["en"]
	return m
}()

// NormLanguage turns a language code or name into its code, so "eng", "en",
// "en-US" and "English" all give "en". The kinds in variantSpellings keep their
// own code (zh-TW gives zh-hant, es-MX gives es-419); every other region or
// script is dropped. It returns "" for unknown
// languages and for the special codes und, zxx, mul and mis.
func NormLanguage(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if len(s) > 40 {
		return ""
	}
	if l, ok := byCode[s]; ok {
		return l.two
	}
	i := strings.IndexAny(s, "-_")
	if i <= 0 {
		return ""
	}
	base := byCode[s[:i]].two
	if strings.Contains(base, "-") {
		return base // yue-HK: the first part already names the kind
	}
	for _, sub := range strings.FieldsFunc(s[i+1:], func(r rune) bool { return r == '-' || r == '_' }) {
		if l, ok := byCode[base+"-"+sub]; ok && base != "" && strings.HasPrefix(l.two, base+"-") {
			return l.two
		}
	}
	return base
}

// baseOf returns a language code without its region: pt-br gives pt.
func baseOf(code string) string {
	base, _, _ := strings.Cut(code, "-")
	return base
}

// wideOf is the wider wish a language also meets: pt for pt-br, ku for Sorani.
func wideOf(code string) string {
	if code == "ckb" {
		return "ku"
	}
	return baseOf(code)
}

// LangMatches reports whether a subtitle in language got meets a wish for
// want. A wish for a base language accepts its regional files, so a pt wish
// takes pt-br, while a pt-br wish needs pt-br. A Kurdish wish takes Sorani, as
// before Sorani had a code of its own here; a Sorani wish never takes Kurmanji.
func LangMatches(want, got string) bool {
	return want != "" && (want == got || (!strings.Contains(want, "-") && wideOf(got) == want))
}

// LanguageTag is the form a language takes in file names, as players read
// it: a region in capitals (pt-BR), a script with a capital first letter
// (zh-Hant), a number region as is (es-419), and Cantonese as yue.
func LanguageTag(code string) string {
	base, sub, ok := strings.Cut(code, "-")
	switch {
	case !ok:
		return code
	case code == "zh-yue":
		return "yue"
	case len(sub) == 4:
		return base + "-" + strings.ToUpper(sub[:1]) + sub[1:]
	}
	return base + "-" + strings.ToUpper(sub)
}

// LanguageName returns the English name for a two-letter code, or "" if unknown.
func LanguageName(code string) string {
	if l, ok := byCode[code]; ok {
		return l.name
	}
	return ""
}

// Language is one language the app knows, as shown in pickers.
type Language struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// Languages lists every language a wish can name.
func Languages() []Language {
	out := make([]Language, 0, len(languages))
	for _, l := range languages {
		out = append(out, Language{Code: l.two, Name: l.name})
	}
	return out
}

// ThreeLetter is a language's ISO 639-2 bibliographic code (eng, fre, ger),
// the form Jellyfin and Emby keep in their language settings; "" if unknown.
func ThreeLetter(code string) string {
	if code == "ckb" {
		return "kur" // ISO 639-2 has one code for all Kurdish
	}
	if l, ok := byCode[code]; ok {
		return l.threeB
	}
	return ""
}
