package sources

import (
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Like the older movie app, a search adds the title's names in the
// Version's wanted languages and the naming title language, so a French or
// German copy is found under its French or German name, for movies and shows.
func TestWantedNames(t *testing.T) {
	old := mediafiles.TitleNamer
	t.Cleanup(func() { mediafiles.TitleNamer = old })
	names := map[string]string{"fr": "Le Voyage de Chihiro", "de": "Chihiros Reise ins Zauberland", "pt-br": "A Viagem de Chihiro",
		"es": "El viaje de Chihiro", "ja": "千と千尋の神隠し", "ko": "센과 치히로의 행방불명", "ar": "المخطوفة", "hi": "स्पिरिटेड अवे",
		"th": "มิติวิญญาณมหัศจรรย์", "zh-cn": "千与千寻", "ru": "Унесённые призраками", "en": "Spirited Away"}
	mediafiles.TitleNamer = func(kind, tmdbID, lang string) string {
		if tmdbID != "129" {
			return ""
		}
		return names[lang]
	}
	for _, kind := range []string{"movie", "show"} {
		ti := mediafiles.Title{Kind: kind, Name: "Spirited Away", SourceIDs: map[string]string{"tmdb": "129"}}
		cases := []struct {
			langs     []string
			titleLang string
			want      []string
		}{
			{[]string{"fr"}, "", []string{"Le Voyage de Chihiro"}},
			{[]string{"en", "de"}, "fr", []string{"Chihiros Reise ins Zauberland", "Le Voyage de Chihiro"}},
			{[]string{"pt"}, "", []string{"A Viagem de Chihiro"}},
			{[]string{"zh"}, "", []string{"千与千寻"}},
			{nil, "es", []string{"El viaje de Chihiro"}},
			{[]string{"ja", "ko", "ar", "hi", "th", "ru"}, "", []string{"千と千尋の神隠し", "센과 치히로의 행방불명", "المخطوفة", "स्पिरिटेड अवे", "มิติวิญญาณมหัศจรรย์", "Унесённые призраками"}},
			{[]string{"en"}, "en", nil},
			{[]string{"fr"}, "fr", []string{"Le Voyage de Chihiro"}},
		}
		for _, tc := range cases {
			if got, _ := wantedNames(ti, tc.langs, tc.titleLang); !slices.Equal(got, tc.want) {
				t.Errorf("%s %v %q: %q, want %q", kind, tc.langs, tc.titleLang, got, tc.want)
			}
		}
	}
	// No TMDB id: no kept names.
	// A romaji-named show: its English name is asked first.
	mediafiles.TitleNamer = func(kind, tmdbID, lang string) string {
		return map[string]string{"en": "Star of Heaven", "fr": "Tengoku no Hoshi"}[lang]
	}
	romaji := mediafiles.Title{Kind: "show", Name: "Tengoku no Hoshi", SourceIDs: map[string]string{"tmdb": "4242"}}
	if got, en := wantedNames(romaji, []string{"ja"}, ""); !slices.Equal(got, []string{"Star of Heaven"}) || !en {
		t.Errorf("romaji show: %q english %v, want [Star of Heaven] true", got, en)
	}
	if got, _ := wantedNames(mediafiles.Title{Kind: "movie", Name: "X"}, []string{"fr"}, ""); got != nil {
		t.Errorf("no id: %q", got)
	}
}

// The wanted names go first and are asked even for an English title, whose
// other names are otherwise never asked.
func TestWithWanted(t *testing.T) {
	q := Query{Title: "Spirited Away", Aliases: []string{"Sen to Chihiro no Kamikakushi"}}
	q.other.n = 0
	withWanted(&q, []string{"Le Voyage de Chihiro"}, false)
	if q.other.n != 1 || q.other.wanted != 1 || q.Aliases[0] != "Le Voyage de Chihiro" || len(q.Aliases) != 2 {
		t.Fatalf("got n %d wanted %d aliases %q", q.other.n, q.other.wanted, q.Aliases)
	}
	q = Query{Title: "Spirited Away"}
	q.other.n = maxNameSearches
	withWanted(&q, []string{"a", "b", "c", "d"}, false)
	if q.other.n != maxNameSearches || q.other.wanted != maxNameSearches {
		t.Fatalf("cap: n %d wanted %d", q.other.n, q.other.wanted)
	}
	q = Query{Title: "Spirited Away", Aliases: []string{"x"}}
	withWanted(&q, nil, false)
	if q.other.n != 0 || len(q.Aliases) != 1 {
		t.Fatalf("none: %+v", q.other)
	}
	// The English name is asked on top of the other names: an automatic
	// search that asks one other name now asks the English name and that one.
	q = Query{Title: "Tengoku no Hoshi", Aliases: []string{"天国の星"}}
	q.other.n = maxAutoNameSearches
	withWanted(&q, []string{"Star of Heaven"}, true)
	if q.other.n != 2 || q.Aliases[0] != "Star of Heaven" || q.Aliases[1] != "天国の星" {
		t.Fatalf("english on top: n %d aliases %q", q.other.n, q.Aliases)
	}
	// With a wanted-language name too, only the English name is extra.
	q = Query{Title: "Tengoku no Hoshi", Aliases: []string{"天国の星"}}
	q.other.n = maxAutoNameSearches
	withWanted(&q, []string{"Star of Heaven", "L'Étoile du ciel"}, true)
	if q.other.n != 2 || q.other.wanted != 2 {
		t.Fatalf("english plus french: n %d wanted %d", q.other.n, q.other.wanted)
	}
}

// A show with a copied TMDB id is searched by its own name only: the kept
// names under that id are another show's.
func TestWantedNamesSkipCopiedShowID(t *testing.T) {
	old := mediafiles.TitleNamer
	t.Cleanup(func() { mediafiles.TitleNamer = old })
	mediafiles.TitleNamer = func(string, string, string) string { return "Fremd" }
	ja := "ja"
	for _, k := range []string{"tvdb", "tvmaze"} {
		ti := mediafiles.Title{Kind: "show", Name: "Dark", OriginalLanguage: &ja, SourceIDs: map[string]string{"tmdb": "7", k: "7"}}
		if got, _ := wantedNames(ti, []string{"fr"}, "de"); got != nil {
			t.Errorf("%s copy: wanted names %q", k, got)
		}
		if got := originalName(ti); got != "" {
			t.Errorf("%s copy: original name %q", k, got)
		}
		ti.SourceIDs[k] = "8"
		if got, _ := wantedNames(ti, []string{"fr"}, "de"); len(got) == 0 || originalName(ti) != "Fremd" {
			t.Errorf("real id: %q, original %q", got, originalName(ti))
		}
	}
}
