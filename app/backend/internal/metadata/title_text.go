package metadata

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/startup"
)

// A title page, Explore and the Library list show a title's name, synopsis
// and tagline in the language each person uses the app in. The texts come
// with the title's details (TMDB translations, one answer for every
// language) and are kept per title; an empty text shows the English one.
// The Library record stays English: matching and file names never use these.

// TitleText is a title's name, synopsis and tagline in one language; an
// empty field has no text there, and the English one is shown.
type TitleText struct {
	Name     string `json:"name,omitempty"`
	Overview string `json:"overview,omitempty"`
	Tagline  string `json:"tagline,omitempty"`
}

// Apply puts the text's name and synopsis on it, keeping the English ones
// where the text has none.
func (x TitleText) Apply(it *DiscoverItem) {
	if x.Name != "" {
		it.Name = x.Name
	}
	if x.Overview != "" {
		it.Overview = x.Overview
	}
}

// textLanguages are the languages the app is shown in.
var textLanguages = []string{"ar", "bg", "bn", "bs", "ca", "cs", "da", "de", "el", "en", "es", "es-419", "et", "eu", "fa", "fi", "fil", "fr", "he", "hi", "hr", "hu",
	"id", "is", "it", "ja", "ko", "lt", "lv", "ml", "ms", "nb", "nl", "pl", "pt-br", "pt-pt", "ro", "ru", "sk", "sl", "sr", "sv", "ta", "te", "th", "tr", "uk", "vi",
	"zh-cn", "zh-tw", "ur", "ps", "mr", "gu", "kn", "pa", "ne", "si", "my", "km", "am", "sw", "zu", "af", "uz", "kk", "az", "ka", "hy", "mn", "sq", "mk", "gl", "cy", "fr-ca",
	"be", "ga", "lb", "mt", "nn", "eo", "ku", "ky", "lo", "tg",
	"as", "ceb", "jv", "or", "su", "ht", "ckb", "mg", "gd", "sd", "ha", "ig", "so", "xh", "yo"}

// IsTextLanguage says whether lang is one of the app languages titles have
// texts in (de, pt-br, zh-tw).
func IsTextLanguage(lang string) bool { return slices.Contains(textLanguages, lang) }

// tmdbRegion is the country whose TMDB text a language reads first, where
// it is not the language code itself (de-DE, fr-FR).
var tmdbRegion = map[string]string{"en": "US", "es": "ES", "es-419": "MX", "eu": "ES", "pt-br": "BR", "pt-pt": "PT", "zh-cn": "CN", "zh-tw": "TW", "nb": "NO",
	"ar": "SA", "ja": "JP", "uk": "UA", "he": "IL", "el": "GR", "cs": "CZ", "da": "DK", "sv": "SE", "vi": "VN", "hi": "IN", "ko": "KR",
	"fil": "PH", "ca": "ES", "fa": "IR", "bn": "BD", "ta": "IN", "te": "IN", "ml": "IN", "ms": "MY", "sr": "RS", "et": "EE",
	"bs": "BA", "sl": "SI", "ur": "PK", "ps": "AF", "mr": "IN", "gu": "IN", "kn": "IN", "pa": "IN", "ne": "NP", "si": "LK", "my": "MM", "km": "KH", "am": "ET", "sw": "KE", "zu": "ZA", "af": "ZA", "uz": "UZ", "kk": "KZ", "az": "AZ", "ka": "GE", "hy": "AM", "mn": "MN", "sq": "AL", "mk": "MK", "gl": "ES", "cy": "GB", "fr-ca": "CA",
	"be": "BY", "ga": "IE", "lb": "LU", "nn": "NO", "ku": "TR", "ky": "KG", "lo": "LA", "tg": "TJ",
	"as": "IN", "ceb": "PH", "jv": "ID", "or": "IN", "su": "ID", "ckb": "IQ", "gd": "GB", "sd": "PK", "ha": "NG", "ig": "NG", "xh": "ZA", "yo": "NG", "so": "SO"}

// tmdbNext is the country read second, before the language's others.
var tmdbNext = map[string]string{"zh-cn": "SG", "zh-tw": "HK"}

// appLanguage maps a language tag (es, es-MX, pt-PT, zh-Hant-HK, no) to the
// app language it is shown in; "" when the app has none for it.
func appLanguage(tag string) string {
	parts := strings.Split(strings.ToLower(strings.ReplaceAll(strings.TrimSpace(tag), "_", "-")), "-")
	switch parts[0] {
	case "es":
		// Spain keeps es; every other region's Spanish reads Latin American.
		if len(parts) == 1 || slices.Contains([]string{"es", "ea", "ic", "gq"}, parts[len(parts)-1]) {
			return "es"
		}
		return "es-419"
	case "fr":
		if slices.Contains(parts[1:], "ca") {
			return "fr-ca"
		}
		return "fr"
	case "pt":
		if slices.Contains(parts[1:], "pt") {
			return "pt-pt"
		}
		return "pt-br"
	case "zh":
		for _, p := range parts[1:] {
			if p == "tw" || p == "hk" || p == "mo" || p == "hant" {
				return "zh-tw"
			}
		}
		return "zh-cn"
	case "no":
		return "nb"
	case "kmr":
		return "ku" // Firefox's code for Kurmanji
	case "ku":
		// Kurdish in Arabic letters is Sorani, another language.
		for _, p := range parts[1:] {
			if p == "arab" || p == "iq" || p == "ir" {
				return "ckb"
			}
		}
		return "ku"
	case "iw":
		return "he"
	case "in":
		return "id"
	case "jw":
		return "jv" // the old code for Javanese
	case "mo", "mol":
		return "ro"
	case "tl":
		return "fil"
	case "sh":
		return "sr"
	}
	if slices.Contains(textLanguages, parts[0]) {
		return parts[0]
	}
	return ""
}

// TextLanguage is the app language the asking page is shown in: the app
// sends it as X-HolyArrs-Language; without it (or an odd one) the
// browser's Accept-Language counts, else English.
func TextLanguage(r *http.Request) string {
	if l := appLanguage(r.Header.Get("X-HolyArrs-Language")); l != "" {
		return l
	}
	for _, part := range strings.Split(r.Header.Get("Accept-Language"), ",") {
		tag, _, _ := strings.Cut(part, ";")
		if l := appLanguage(tag); l != "" {
			return l
		}
	}
	return "en"
}

// tmdbParts are TMDB's language code and first country for an app language.
func tmdbParts(lang string) (code, country string) {
	code, _, _ = strings.Cut(lang, "-")
	switch code {
	case "nb", "nn":
		code = "no" // TMDB keeps one Norwegian for both written forms
	case "fil":
		code = "tl"
	}
	if country = tmdbRegion[lang]; country == "" {
		country = strings.ToUpper(code)
	}
	return code, country
}

// TMDBLanguage is TMDB's language parameter for an app language (es-ES). TMDB
// only takes codes of two letters: Cebuano and Sorani read English.
func TMDBLanguage(lang string) string {
	code, country := tmdbParts(lang)
	if len(code) != 2 {
		return "en-US"
	}
	return code + "-" + country
}

type searchLanguageKey struct{}

// SearchContext gives interactive name searches the language shown in the app.
// Background matching and title detail lookups keep their canonical names.
func SearchContext(ctx context.Context, r *http.Request) context.Context {
	if lang := TextLanguage(r); lang != "en" {
		return context.WithValue(ctx, searchLanguageKey{}, TMDBLanguage(lang))
	}
	return ctx
}

func searchQuery(ctx context.Context, q url.Values) url.Values {
	if lang, ok := ctx.Value(searchLanguageKey{}).(string); ok {
		q.Set("language", lang)
	}
	return q
}

// tmdbTranslation is one language of a title in TMDB's translations.
type tmdbTranslation struct {
	Lang    string `json:"iso_639_1"`
	Country string `json:"iso_3166_1"`
	Data    struct {
		Title    string `json:"title"` // movies
		Name     string `json:"name"`  // shows
		Overview string `json:"overview"`
		Tagline  string `json:"tagline"`
	} `json:"data"`
}

// titleTexts picks each app language's text from TMDB's translations: the
// language's first country, then its others, field by field. English is
// the record itself and is left out, as are languages with no text. A first
// country that is listed without a name gets no other country's, only the
// second country's: as on TMDB's own page, the title's English or original
// name is shown (#3346: France got Canada's).
func titleTexts(list []tmdbTranslation) map[string]TitleText {
	out := map[string]TitleText{}
	for _, lang := range textLanguages {
		if lang == "en" {
			continue
		}
		code, first := tmdbParts(lang)
		rank := func(tr tmdbTranslation) int {
			switch c := strings.ToUpper(tr.Country); {
			case c == first:
				return 0
			case c == tmdbNext[lang]:
				return 1
			}
			return 2
		}
		var same []tmdbTranslation
		for _, tr := range list {
			if l := strings.ToLower(tr.Lang); l == code || code == "no" && l == "nb" {
				same = append(same, tr)
			}
		}
		slices.SortStableFunc(same, func(a, b tmdbTranslation) int { return rank(a) - rank(b) })
		var x TitleText
		ownCountry := len(same) > 0 && rank(same[0]) == 0
		for _, tr := range same {
			if x.Name == "" && (!ownCountry || rank(tr) < 2) {
				x.Name = strings.TrimSpace(cmp.Or(tr.Data.Title, tr.Data.Name))
			}
			if x.Overview == "" {
				x.Overview = strings.TrimSpace(tr.Data.Overview)
			}
			if x.Tagline == "" {
				x.Tagline = strings.TrimSpace(tr.Data.Tagline)
			}
		}
		// An empty es-419 entry still counts as kept, else it borrows Spain's (textIn).
		if x != (TitleText{}) || lang == "es-419" && ownCountry {
			out[lang] = x
		}
	}
	return out
}

// withOriginal fills the name in the title's own language from its original
// name: TMDB leaves that translation's name empty, so a German film had no
// German name (#1357).
func withOriginal(texts map[string]TitleText, origLang, origName string) map[string]TitleText {
	origName = strings.TrimSpace(origName)
	if origName == "" || origLang == "" {
		return texts
	}
	// Searches ask the original name in any language (#1635), also one the
	// app has no texts in.
	if !strings.EqualFold(origLang, "en") {
		texts["original"] = TitleText{Name: origName}
	}
	own := strings.ToLower(origLang)
	if own == "cn" {
		own = "zh" // TMDB's code for Cantonese: its name is written in Chinese
	}
	for _, lang := range textLanguages {
		if code, _ := tmdbParts(lang); lang == "en" || code != own {
			continue
		}
		if x := texts[lang]; x.Name == "" {
			x.Name = origName
			texts[lang] = x
		}
	}
	return texts
}

func textKey(kind, tmdbID string) string { return "title_text|" + kind + "|" + tmdbID }

// keepTexts keeps a title's texts in memory and on Disk, as long as other
// kept details.
func (t *TMDB) keepTexts(ctx context.Context, kind, tmdbID string, texts map[string]TitleText) {
	texts[pickedKey] = TitleText{}
	t.rememberTexts(kind, tmdbID, texts)
	if t.Disk == nil {
		return
	}
	if b, err := json.Marshal(texts); err == nil {
		now := time.Now()
		_ = t.Disk.Put(context.WithoutCancel(ctx), textKey(kind, tmdbID), b, now, now.Add(keptOnDisk))
	}
}

func (t *TMDB) rememberTexts(kind, tmdbID string, texts map[string]TitleText) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.texts == nil || len(t.texts) >= startup.LowMemoryPick(maxCache, 200) {
		t.texts = map[string]map[string]TitleText{}
	}
	_, have := t.texts[kind+"|"+tmdbID][pickedKey]
	if _, fresh := texts[pickedKey]; have && !fresh {
		return // old texts read from Disk just before the new ones were kept
	}
	t.texts[kind+"|"+tmdbID] = texts
}

// borrows names the language whose kept text a newer app language shows
// while its own is not kept yet.
var borrows = map[string]string{"es-419": "es", "nn": "nb"}

// textIn is a title's kept text in lang. Texts kept before es-419 (or nn)
// existed have only es (or nb), which still beats English.
func textIn(texts map[string]TitleText, lang string) TitleText {
	if x, ok := texts[lang]; ok {
		return x
	}
	return texts[borrows[lang]]
}

// KeptText is a title's text in an app language, from what its details
// left (memory, then Disk); it never waits for an outside answer. ok is false when no
// details were read for the title yet; an empty text means English.
func (t *TMDB) KeptText(ctx context.Context, kind, tmdbID, lang string) (TitleText, bool) {
	t.mu.Lock()
	texts, ok := t.texts[kind+"|"+tmdbID]
	t.mu.Unlock()
	if !ok && t.Disk != nil {
		b, found, err := t.Disk.Get(ctx, textKey(kind, tmdbID), time.Now())
		if err == nil && found && json.Unmarshal(b, &texts) == nil {
			ok = true
			t.rememberTexts(kind, tmdbID, texts)
		}
	}
	if oldPick(texts, lang) {
		t.pickAgain([2]string{kind, tmdbID})
	}
	return textIn(texts, lang), ok
}

// batchCache reads many cache keys in one query (LookupCache implements it).
type batchCache interface {
	GetMany(ctx context.Context, keys []string, now time.Time) (map[string][]byte, error)
}

// KeptTexts reads many titles' kept texts in lang at once (memory, then a
// batched Disk read), so a Library list never runs one SQLite query per title.
// Only titles with non-empty text in lang appear in the returned map.
func (t *TMDB) KeptTexts(ctx context.Context, refs [][2]string, lang string) map[[2]string]TitleText {
	if lang == "" || lang == "en" || len(refs) == 0 {
		return nil
	}
	out := make(map[[2]string]TitleText)
	seen := make(map[[2]string]struct{}, len(refs))
	var missing, old [][2]string
	defer func() { t.pickAgain(old...) }()
	t.mu.Lock()
	for _, ref := range refs {
		if ref[0] == "" || ref[1] == "" {
			continue
		}
		if _, dup := seen[ref]; dup {
			continue
		}
		seen[ref] = struct{}{}
		if texts, ok := t.texts[ref[0]+"|"+ref[1]]; ok {
			if x := textIn(texts, lang); x != (TitleText{}) {
				out[ref] = x
			}
			if oldPick(texts, lang) {
				old = append(old, ref)
			}
			continue
		}
		missing = append(missing, ref)
	}
	t.mu.Unlock()
	if len(missing) == 0 || t.Disk == nil {
		return out
	}
	now := time.Now()
	loaded := make(map[string]map[string]TitleText)
	if bc, ok := t.Disk.(batchCache); ok {
		keys := make([]string, len(missing))
		byKey := make(map[string][2]string, len(missing))
		for i, ref := range missing {
			k := textKey(ref[0], ref[1])
			keys[i] = k
			byKey[k] = ref
		}
		if rows, err := bc.GetMany(ctx, keys, now); err == nil {
			for k, b := range rows {
				var texts map[string]TitleText
				if json.Unmarshal(b, &texts) != nil {
					continue
				}
				ref := byKey[k]
				loaded[ref[0]+"|"+ref[1]] = texts
				if oldPick(texts, lang) {
					old = append(old, ref)
				}
				if x := textIn(texts, lang); x != (TitleText{}) {
					out[ref] = x
				}
			}
		}
	} else {
		for _, ref := range missing {
			b, found, err := t.Disk.Get(ctx, textKey(ref[0], ref[1]), now)
			var texts map[string]TitleText
			if err == nil && found && json.Unmarshal(b, &texts) == nil {
				loaded[ref[0]+"|"+ref[1]] = texts
				if oldPick(texts, lang) {
					old = append(old, ref)
				}
				if x := textIn(texts, lang); x != (TitleText{}) {
					out[ref] = x
				}
			}
		}
	}
	if len(loaded) > 0 {
		t.rememberTextsMany(loaded)
	}
	return out
}

func (t *TMDB) rememberTextsMany(entries map[string]map[string]TitleText) {
	capLimit := startup.LowMemoryPick(maxCache, 200)
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.texts == nil {
		t.texts = map[string]map[string]TitleText{}
	}
	for k, texts := range entries {
		if _, exists := t.texts[k]; !exists && len(t.texts) >= capLimit {
			break
		}
		t.texts[k] = texts
	}
}

// SeasonText is one season's episode names and synopses in an app language,
// by episode number (only episodes with text). English asks nothing.
func (t *TMDB) SeasonText(ctx context.Context, tmdbID string, season int, lang string) (map[int]TitleText, error) {
	if lang == "" || lang == "en" {
		return nil, nil
	}
	n, err := strconv.ParseInt(tmdbID, 10, 64)
	if err != nil || n <= 0 || season < 0 || season > 999 {
		return nil, ErrNotFound
	}
	b, err := t.get(ctx, "/tv/"+strconv.FormatInt(n, 10)+"/season/"+strconv.Itoa(season), url.Values{"language": {TMDBLanguage(lang)}})
	if err != nil {
		return nil, err
	}
	var res struct {
		Episodes []struct {
			Number   int    `json:"episode_number"`
			Name     string `json:"name"`
			Overview string `json:"overview"`
		} `json:"episodes"`
	}
	if err := json.Unmarshal(b, &res); err != nil {
		return nil, fmt.Errorf("TMDB: odd answer: %w", err)
	}
	out := map[int]TitleText{}
	for _, e := range res.Episodes {
		if x := (TitleText{Name: strings.TrimSpace(e.Name), Overview: strings.TrimSpace(e.Overview)}); x != (TitleText{}) {
			out[e.Number] = x
		}
	}
	return out, nil
}

// Texter reads a title's kept text in an app language.
type Texter interface {
	KeptText(ctx context.Context, kind, tmdbID, lang string) (TitleText, bool)
}

// BatchTexter reads many titles' kept texts in one batch.
type BatchTexter interface {
	KeptTexts(ctx context.Context, refs [][2]string, lang string) map[[2]string]TitleText
}

// TexterFor returns the text surface selected for ctx, when the chosen
// provider has one.
func TexterFor(ctx context.Context, provider Provider) (Texter, bool) {
	if sw, ok := provider.(*Switch); ok {
		provider = sw.pick(ctx)
	}
	x, ok := provider.(Texter)
	return x, ok
}

// KeptNames gives the names kept in lang for refs (kind, TMDB id); a title
// without a kept name is left out.
func KeptNames(ctx context.Context, p Provider, refs [][2]string, lang string) map[[2]string]string {
	texter, ok := TexterFor(ctx, p)
	if !ok || len(refs) == 0 {
		return nil
	}
	out := map[[2]string]string{}
	if bt, ok := texter.(BatchTexter); ok {
		for ref, x := range bt.KeptTexts(ctx, refs, lang) {
			if x.Name != "" {
				out[ref] = x.Name
			}
		}
		return out
	}
	for _, ref := range refs {
		if x, ok := texter.KeptText(ctx, ref[0], ref[1], lang); ok && x.Name != "" {
			out[ref] = x.Name
		}
	}
	return out
}

// SeasonTexter reads a season's episode texts in an app language.
type SeasonTexter interface {
	SeasonText(ctx context.Context, tmdbID string, season int, lang string) (map[int]TitleText, error)
}

// SeasonTexterFor returns the season text surface selected for ctx.
func SeasonTexterFor(ctx context.Context, provider Provider) (SeasonTexter, bool) {
	if sw, ok := provider.(*Switch); ok {
		provider = sw.pick(ctx)
	}
	x, ok := provider.(SeasonTexter)
	return x, ok
}
