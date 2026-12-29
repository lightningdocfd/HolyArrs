package metadata

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

func TestTextLanguage(t *testing.T) {
	cases := []struct{ header, accept, want string }{
		{"es", "", "es"},
		{"PT-BR", "", "pt-br"},
		{"pt-PT", "", "pt-pt"},
		{"pt", "", "pt-br"},
		{"zh-TW", "", "zh-tw"},
		{"zh-Hant-HK", "", "zh-tw"},
		{"zh", "", "zh-cn"},
		{"nn", "", "nn"},
		{"ha-NG", "", "ha"},
		{"ig-NG", "", "ig"},
		{"so-SO", "", "so"},
		{"xh-ZA", "", "xh"},
		{"yo-NG", "", "yo"},
		{"", "ha-Latn-NG,en;q=0.8", "ha"},
		{"", "kmr,tr;q=0.8", "ku"},
		{"ku-TR", "", "ku"},
		{"", "ku-Arab-IQ,ar;q=0.8", "ckb"},
		{"ku-IQ", "", "ckb"},
		{"", "tg-Cyrl-TJ,ru;q=0.8", "tg"},
		{"", "ky-KG", "ky"},
		{"", "as-IN,en;q=0.8", "as"},
		{"", "ceb-PH,fil;q=0.8", "ceb"},
		{"", "jw,id;q=0.8", "jv"},
		{"or-IN", "", "or"},
		{"", "su-Latn-ID,id;q=0.8", "su"},
		{"", "ckb-IQ,ar;q=0.8", "ckb"},
		{"", "ku-Arab,en;q=0.8", "ckb"},
		{"", "ku-IR,fa;q=0.8", "ckb"},
		{"", "sd-Arab-PK,ur;q=0.8", "sd"},
		{"", "ht-HT,fr;q=0.8", "ht"},
		{"nn-NO", "", "nn"},
		{"", "nn-NO,nn;q=0.9,nb;q=0.8", "nn"},
		{"no", "", "nb"},
		{"nb-NO", "", "nb"},
		{"be-BY", "", "be"},
		{"ga-IE", "", "ga"},
		{"lb-LU", "", "lb"},
		{"mt-MT", "", "mt"},
		{"en", "de-DE,de;q=0.9", "en"},
		// The header names what the page shows; an odd one falls back to the browser's.
		{"xx", "fr-CA,fr;q=0.9", "fr-ca"},
		{"", "gl,es;q=0.9", "gl"},
		// Every app language has its texts, old tags included.
		{"ca", "", "ca"},
		{"fil", "", "fil"},
		{"tl", "", "fil"},
		{"es-MX", "", "es-419"},
		{"es-419", "", "es-419"},
		{"es-ES", "", "es"},
		{"eu-ES", "", "eu"},
		{"iw", "", "he"},
		{"in", "", "id"},
		{"sh", "", "sr"},
		{"", "fa-IR,fa;q=0.9", "fa"},
		{"", "de-DE,de;q=0.9", "de"},
		{"", "", "en"},
		{"", "*", "en"},
	}
	for _, c := range cases {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		if c.header != "" {
			r.Header.Set("X-HolyArrs-Language", c.header)
		}
		if c.accept != "" {
			r.Header.Set("Accept-Language", c.accept)
		}
		if got := TextLanguage(r); got != c.want {
			t.Errorf("header %q accept %q: %q, want %q", c.header, c.accept, got, c.want)
		}
	}
}

func TestTMDBLanguage(t *testing.T) {
	for lang, want := range map[string]string{"en": "en-US", "es": "es-ES", "pt-br": "pt-BR", "pt-pt": "pt-PT", "zh-cn": "zh-CN", "zh-tw": "zh-TW",
		"nb": "no-NO", "ar": "ar-SA", "ja": "ja-JP", "uk": "uk-UA", "he": "he-IL", "el": "el-GR", "cs": "cs-CZ", "da": "da-DK", "sv": "sv-SE",
		"vi": "vi-VN", "hi": "hi-IN", "ko": "ko-KR", "fi": "fi-FI", "de": "de-DE",
		"fil": "tl-PH", "ca": "ca-ES", "fa": "fa-IR", "bn": "bn-BD", "ta": "ta-IN", "ms": "ms-MY", "sr": "sr-RS", "et": "et-EE", "sk": "sk-SK", "is": "is-IS", "bs": "bs-BA", "sl": "sl-SI", "te": "te-IN", "ml": "ml-IN", "es-419": "es-MX", "eu": "eu-ES", "ur": "ur-PK", "ps": "ps-AF", "mr": "mr-IN", "gu": "gu-IN", "kn": "kn-IN", "pa": "pa-IN", "ne": "ne-NP", "si": "si-LK", "my": "my-MM", "km": "km-KH", "am": "am-ET", "sw": "sw-KE", "zu": "zu-ZA", "af": "af-ZA", "uz": "uz-UZ", "kk": "kk-KZ", "az": "az-AZ", "ka": "ka-GE", "hy": "hy-AM", "mn": "mn-MN", "sq": "sq-AL", "mk": "mk-MK", "gl": "gl-ES", "cy": "cy-GB", "fr-ca": "fr-CA", "be": "be-BY", "ga": "ga-IE", "lb": "lb-LU", "mt": "mt-MT", "nn": "no-NO", "eo": "eo-EO", "ku": "ku-TR", "ky": "ky-KG", "lo": "lo-LA", "tg": "tg-TJ",
		"as": "as-IN", "ceb": "en-US", "jv": "jv-ID", "or": "or-IN", "su": "su-ID", "ht": "ht-HT", "ckb": "en-US", "mg": "mg-MG", "gd": "gd-GB", "sd": "sd-PK", "ha": "ha-NG", "ig": "ig-NG", "so": "so-SO", "xh": "xh-ZA", "yo": "yo-NG"} {
		if got := TMDBLanguage(lang); got != want {
			t.Errorf("%s: %q, want %q", lang, got, want)
		}
	}
}

// textTMDB answers a movie (5) and a show (8) with their translations, and
// season 1 of the show in English and in Spanish.
func textTMDB(t *testing.T, hits *atomic.Int32, asked *atomic.Value) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch {
		case strings.HasPrefix(r.URL.Path, "/3/genre/"):
			_, _ = w.Write([]byte(`{"genres":[]}`))
		case r.URL.Path == "/3/movie/5":
			asked.Store(r.URL.Query().Get("append_to_response"))
			_, _ = w.Write([]byte(`{"id":5,"title":"Five","overview":"English story","tagline":"Tag","original_language":"en",
				"translations":{"translations":[
				{"iso_639_1":"en","iso_3166_1":"US","data":{"title":"Five","overview":"English story","tagline":"Tag"}},
				{"iso_639_1":"es","iso_3166_1":"MX","data":{"title":"Cinco MX","overview":"Historia","tagline":""}},
				{"iso_639_1":"es","iso_3166_1":"ES","data":{"title":"Cinco","overview":"","tagline":""}},
				{"iso_639_1":"pt","iso_3166_1":"BR","data":{"title":"Cinco BR","overview":"História BR"}},
				{"iso_639_1":"fr","iso_3166_1":"FR","data":{"title":"","overview":" Histoire "}},
				{"iso_639_1":"tl","iso_3166_1":"PH","data":{"title":"Lima","overview":"Kuwento"}},
				{"iso_639_1":"xx","iso_3166_1":"XX","data":{"title":"Unknown","overview":"Unknown"}}]}}`))
		case r.URL.Path == "/3/tv/8":
			_, _ = w.Write([]byte(`{"id":8,"name":"Eight","overview":"Show story","translations":{"translations":[
				{"iso_639_1":"de","iso_3166_1":"DE","data":{"name":"Acht","overview":"Geschichte"}}]}}`))
		case r.URL.Path == "/3/tv/8/season/1" && r.URL.Query().Get("language") == "es-ES":
			_, _ = w.Write([]byte(`{"episodes":[{"episode_number":1,"name":"Piloto","overview":"Empieza"},{"episode_number":2,"name":"Dos","overview":""}]}`))
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestDetailsKeepTitleTexts(t *testing.T) {
	var hits atomic.Int32
	var asked atomic.Value
	disk := &memCache{}
	p := newTMDB(textTMDB(t, &hits, &asked), fakeCred)
	p.Disk = disk
	ctx := context.Background()
	if _, ok := p.KeptText(ctx, "movie", "5", "es"); ok {
		t.Fatal("text known before any lookup")
	}
	d, err := p.Details(ctx, "movie", "5")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(asked.Load().(string), "translations") {
		t.Fatalf("details did not ask for translations: %q", asked.Load())
	}
	// The record itself stays English: names, matching and file names use it.
	if d.Name != "Five" || d.Overview != "English story" || d.Tagline != "Tag" {
		t.Fatalf("details not English: %+v", d.DiscoverItem)
	}
	cases := map[string]TitleText{
		// es-ES first; its empty synopsis comes from es-MX.
		"es": {Name: "Cinco", Overview: "Historia"},
		// No French title: the English one is shown.
		"fr": {Overview: "Histoire"},
		// Portuguese from Portugal falls back to Brazil before English.
		"pt-pt": {Name: "Cinco BR", Overview: "História BR"},
		// Filipino is TMDB's tl.
		"fil": {Name: "Lima", Overview: "Kuwento"},
		// Kept, but nothing in German: English everywhere.
		"de": {},
	}
	for lang, want := range cases {
		got, ok := p.KeptText(ctx, "movie", "5", lang)
		if !ok || got != want {
			t.Errorf("%s: %+v %v, want %+v", lang, got, ok, want)
		}
	}
	// A restart: a new client over the same disk knows the texts without asking.
	q := newTMDB(textTMDB(t, &hits, &asked), fakeCred)
	q.Disk = disk
	if got, ok := q.KeptText(ctx, "movie", "5", "es"); !ok || got.Name != "Cinco" {
		t.Fatalf("after restart: %+v %v", got, ok)
	}
	if _, err := p.Details(ctx, "show", "8"); err != nil {
		t.Fatal(err)
	}
	if got, ok := p.KeptText(ctx, "show", "8", "de"); !ok || got != (TitleText{Name: "Acht", Overview: "Geschichte"}) {
		t.Fatalf("show: %+v %v", got, ok)
	}
	if _, ok := p.KeptText(ctx, "movie", "6", "es"); ok {
		t.Fatal("a title never looked up has kept text")
	}
}

// Adding, importing or refreshing a movie or show already asks TMDB for
// translations, so those texts are kept right away without waiting for a
// title page visit.
func TestMovieAndShowKeepTitleTexts(t *testing.T) {
	var hits atomic.Int32
	var asked atomic.Value
	s, _ := openTest(t, database.Options{})
	disk := LookupCache{Store: s}
	p := newTMDB(textTMDB(t, &hits, &asked), fakeCred)
	p.Disk = disk
	ctx := context.Background()

	m, err := p.Movie(ctx, "tmdb:5")
	if err != nil {
		t.Fatal(err)
	}
	if m.Name != "Five" || m.Overview != "English story" {
		t.Fatalf("movie record not English: %+v", m)
	}
	if got, ok := p.KeptText(ctx, "movie", "5", "es"); !ok || got != (TitleText{Name: "Cinco", Overview: "Historia"}) {
		t.Fatalf("movie kept text: %+v %v", got, ok)
	}
	sh, err := p.Show(ctx, "tmdb:8")
	if err != nil {
		t.Fatal(err)
	}
	if sh.Name != "Eight" {
		t.Fatalf("show record not English: %+v", sh)
	}
	if got, ok := p.KeptText(ctx, "show", "8", "de"); !ok || got != (TitleText{Name: "Acht", Overview: "Geschichte"}) {
		t.Fatalf("show kept text: %+v %v", got, ok)
	}

	// A fresh client reads both back in one batched disk lookup, skipping misses.
	q := newTMDB(textTMDB(t, &hits, &asked), fakeCred)
	q.Disk = disk
	batch := q.KeptTexts(ctx, [][2]string{{"movie", "5"}, {"movie", "5"}, {"show", "8"}, {"movie", "999"}}, "es")
	if len(batch) != 1 || batch[[2]string{"movie", "5"}] != (TitleText{Name: "Cinco", Overview: "Historia"}) {
		t.Fatalf("batch es: %+v", batch)
	}
	batchDE := q.KeptTexts(ctx, [][2]string{{"movie", "5"}, {"show", "8"}}, "de")
	if len(batchDE) != 1 || batchDE[[2]string{"show", "8"}] != (TitleText{Name: "Acht", Overview: "Geschichte"}) {
		t.Fatalf("batch de: %+v", batchDE)
	}
	if en := q.KeptTexts(ctx, [][2]string{{"movie", "5"}}, "en"); en != nil {
		t.Fatalf("English batch: %+v", en)
	}

	// A Movie answer without a translations object must not mark texts as kept.
	bare := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":9,"title":"Nine"}`))
	}))
	t.Cleanup(bare.Close)
	r := newTMDB(bare, fakeCred)
	if _, err := r.Movie(ctx, "tmdb:9"); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.KeptText(ctx, "movie", "9", "es"); ok {
		t.Fatal("movie without translations marked texts as kept")
	}
}

func TestSeasonText(t *testing.T) {
	var hits atomic.Int32
	var asked atomic.Value
	p := newTMDB(textTMDB(t, &hits, &asked), fakeCred)
	ctx := context.Background()
	got, err := p.SeasonText(ctx, "8", 1, "es")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[1] != (TitleText{Name: "Piloto", Overview: "Empieza"}) || got[2] != (TitleText{Name: "Dos"}) {
		t.Fatalf("season text %+v", got)
	}
	before := hits.Load()
	if got, err := p.SeasonText(ctx, "8", 1, "en"); err != nil || got != nil || hits.Load() != before {
		t.Fatalf("English asked out: %+v %v", got, err)
	}
}

func TestTitleTextApply(t *testing.T) {
	it := DiscoverItem{Name: "Five", Overview: "English story"}
	TitleText{Overview: "Historia"}.Apply(&it)
	if it.Name != "Five" || it.Overview != "Historia" {
		t.Fatalf("%+v", it)
	}
}

// Every language the app is shown in (its language list) has its texts.
func TestTextLanguageCoversAppLanguages(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "frontend", "src", "lib", "core", "i18n", "i18n.svelte.ts"))
	if err != nil {
		t.Skip("no app words here:", err)
	}
	codes := regexp.MustCompile(`\{ code: '([a-z0-9-]+)', name: `).FindAllStringSubmatch(string(src), -1)
	if len(codes) < 2 {
		t.Fatalf("found %d app languages", len(codes))
	}
	for _, c := range codes {
		if appLanguage(c[1]) != c[1] {
			t.Errorf("app language %q has no texts (%q)", c[1], appLanguage(c[1]))
		}
	}
}

func TestAppLanguageMoldavianMapsToRomanian(t *testing.T) {
	for in, want := range map[string]string{"mo": "ro", "MO": "ro", "mo-MD": "ro", "mol": "ro", "zh-MO": "zh-tw"} {
		if got := appLanguage(in); got != want {
			t.Errorf("appLanguage(%q) = %q, want %q", in, got, want)
		}
	}
}
