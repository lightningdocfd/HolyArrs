package metadata

import (
	"encoding/json"
	"testing"
)

// A first country listed without a name uses the original title: another
// country's name is not borrowed (#3346: French showed Canada's "Divisé").
func TestTitleTextsFirstCountryWithoutName(t *testing.T) {
	var list []tmdbTranslation
	if err := json.Unmarshal([]byte(`[
		{"iso_639_1":"fr","iso_3166_1":"CA","data":{"title":"Divisé","overview":"Canada","tagline":"Slogan"}},
		{"iso_639_1":"fr","iso_3166_1":"FR","data":{"title":"","overview":"France"}},
		{"iso_639_1":"de","iso_3166_1":"AT","data":{"title":"Zerrissen"}},
		{"iso_639_1":"pt","iso_3166_1":"BR","data":{"title":"Fragmentado"}},
		{"iso_639_1":"pt","iso_3166_1":"PT","data":{"title":"Fragmentado PT"}},
		{"iso_639_1":"es","iso_3166_1":"MX","data":{"title":""}},
		{"iso_639_1":"es","iso_3166_1":"ES","data":{"title":"Múltiple"}},
		{"iso_639_1":"zh","iso_3166_1":"CN","data":{"title":""}},
		{"iso_639_1":"zh","iso_3166_1":"SG","data":{"title":"分裂"}},
		{"iso_639_1":"zh","iso_3166_1":"TW","data":{"title":"分裂TW"}}
	]`), &list); err != nil {
		t.Fatal(err)
	}
	got := titleTexts(list)
	for lang, want := range map[string]TitleText{
		"fr":     {Overview: "France", Tagline: "Slogan"},
		"fr-ca":  {Name: "Divisé", Overview: "Canada", Tagline: "Slogan"},
		"de":     {Name: "Zerrissen"}, // Germany is not listed: Austria's
		"pt-br":  {Name: "Fragmentado"},
		"pt-pt":  {Name: "Fragmentado PT"},
		"es":     {Name: "Múltiple"},
		"es-419": {},
		"zh-cn":  {Name: "分裂"}, // Singapore is the second country
		"zh-tw":  {Name: "分裂TW"},
	} {
		if got[lang] != want {
			t.Errorf("%s: %+v, want %+v", lang, got[lang], want)
		}
	}
	if x := textIn(got, "es-419"); x.Name != "" {
		t.Errorf("es-419 borrowed Spain's name: %+v", x)
	}
	// A French film: the original name fills the gap.
	if x := withOriginal(got, "fr", "Original")["fr"]; x.Name != "Original" || x.Overview != "France" {
		t.Errorf("french original: %+v", x)
	}
}
