package metadata

import "testing"

// A title in its own language takes its original name: TMDB leaves that
// translation's name empty (#1357: a German film had no German name).
func TestWithOriginal(t *testing.T) {
	for _, c := range []struct {
		name           string
		texts          map[string]TitleText
		lang, orig     string
		want, wantOver string
		key            string
	}{
		{"german film, empty de name", map[string]TitleText{"de": {Overview: "Elser plant"}}, "de", "Elser", "Elser", "Elser plant", "de"},
		{"no de text at all", map[string]TitleText{}, "de", "Elser", "Elser", "", "de"},
		{"kept translation wins", map[string]TitleText{"de": {Name: "Elser – Er hätte die Welt verändert"}}, "de", "Elser", "Elser – Er hätte die Welt verändert", "", "de"},
		{"english original adds nothing", map[string]TitleText{}, "en", "13 Minutes", "", "", "en"},
		{"both portuguese", map[string]TitleText{}, "pt", "Cidade de Deus", "Cidade de Deus", "", "pt-br"},
		{"cantonese film, zh-cn without a name", map[string]TitleText{"zh-cn": {Overview: "x"}}, "cn", "食神", "食神", "x", "zh-cn"},
		{"cantonese film, taiwan's name wins", map[string]TitleText{"zh-tw": {Name: "食神TW"}}, "cn", "食神", "食神TW", "", "zh-tw"},
		{"norwegian nb", map[string]TitleText{}, "no", "Trolljegeren", "Trolljegeren", "", "nb"},
		{"norwegian nn", map[string]TitleText{}, "no", "Trolljegeren", "Trolljegeren", "", "nn"},
		{"empty original", map[string]TitleText{}, "de", "  ", "", "", "de"},
		{"original kept as written", map[string]TitleText{}, "ml", "ദൃശ്യം", "ദൃശ്യം", "", "original"},
		{"other language untouched", map[string]TitleText{}, "de", "Elser", "", "", "fr"},
	} {
		got := withOriginal(c.texts, c.lang, c.orig)
		if x := got[c.key]; x.Name != c.want || x.Overview != c.wantOver {
			t.Errorf("%s: %+v", c.name, x)
		}
	}
}
