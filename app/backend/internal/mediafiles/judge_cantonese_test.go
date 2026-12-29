package mediafiles

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// TMDB writes Cantonese as "cn"; release names say Chinese or Cantonese, read as "zh".
func TestSameLanguageChinese(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"zh", "cn", true}, {"zh", "yue", true}, {"cn", "zh", true}, {"ja", "ja", true},
		{"zh", "ja", false}, {"en", "cn", false}, {"ko", "zh", false},
	} {
		if got := SameLanguage(c.a, c.b); got != c.want {
			t.Errorf("SameLanguage(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

// A Release with no language word on a Cantonese title ("cn") counts as Chinese,
// so rules that want Chinese take it, and it is not held as original-language only.
func TestBareNameOnCantoneseTitleIsChinese(t *testing.T) {
	cn := &TitleRef{OriginalLanguage: "cn"}
	bare := releasename.Parse("Some.Movie.2004.1080p.BluRay.x264-GRP", releasename.Hints{})

	b := GoodEveryday()
	b.Language = LanguageRule{Wanted: []string{"zh"}}
	var v Verdict
	v.language(bare, b, cn)
	if v.failed() {
		t.Fatalf("bare name on a Cantonese title refused by rules wanting Chinese: %+v", v.Reasons)
	}

	b.Language = LanguageRule{Wanted: []string{"zh"}, OriginalOK: true}
	v = Verdict{}
	v.language(bare, b, cn)
	if v.failed() || v.originalOnly {
		t.Fatalf("bare name on a Cantonese title marked original-only though Chinese is wanted: %+v", v.Reasons)
	}

	// Still refused when the wanted language is another one.
	b.Language = LanguageRule{Wanted: []string{"en"}}
	v = Verdict{}
	v.language(bare, b, cn)
	if !v.failed() {
		t.Fatal("bare name on a Cantonese title passed rules wanting English only")
	}
}

// The same fold everywhere else a title's "cn" meets "zh": synced rules, own
// language traits and the language upgrade.
func TestCantoneseTitleOtherLanguageChecks(t *testing.T) {
	zh := releasename.Parse("Some.Movie.2004.CHINESE.1080p.WEB-DL-GRP", releasename.Hints{})
	zh.OriginalLanguage = "cn"
	if hit, _ := (ownSpec{lang: "original"}).language(zh); !hit {
		t.Error("Chinese release is not read as the original language")
	}
	if hit, _ := (ownSpec{lang: "original", except: true}).language(zh); hit {
		t.Error("Chinese release read as other than the original language")
	}

	bare := releasename.Parse("Some.Movie.2004.1080p.BluRay.x264-GRP", releasename.Hints{})
	bare.OriginalLanguage = "cn"
	if hit, _ := (ownSpec{lang: "zh"}).language(bare); !hit {
		t.Error("bare name on a Cantonese title does not fit a Chinese trait")
	}
	rules := PickRulesBody{Language: LanguageRule{Wanted: []string{"zh"}, OriginalOK: true, WaitDays: 5}}
	if languageUpgrade(zh, rules, &Current{parse: &bare}) {
		t.Error("a bare Cantonese file was replaced for a Chinese one")
	}

	synced := PickRulesBody{Language: LanguageRule{Wanted: []string{"zh"}}, Synced: &SyncedProfile{From: "import"}}
	var v Verdict
	v.language(releasename.Parse("Some.Movie.2004.1080p.BluRay.x264-GRP", releasename.Hints{}), synced, &TitleRef{OriginalLanguage: "cn"})
	if v.failed() {
		t.Errorf("synced rules wanting Chinese refused a bare name: %+v", v.Reasons)
	}
}

// A title marked "mo", the old code for Moldavian, is a Romanian one (#2862).
func TestMoldavianTitleIsRomanian(t *testing.T) {
	b := GoodEveryday()
	b.Language = LanguageRule{OriginalOK: true}
	for name, refused := range map[string]bool{"Some.Movie.2004.Romanian.1080p.BluRay.x264-GRP": false, "Some.Movie.2004.Russian.1080p.BluRay.x264-GRP": true} {
		var v Verdict
		v.language(releasename.Parse(name, releasename.Hints{}), b, &TitleRef{OriginalLanguage: "mo"})
		if v.failed() != refused {
			t.Errorf("%s: refused %v, want %v: %+v", name, v.failed(), refused, v.Reasons)
		}
	}
}
