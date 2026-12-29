package mediafiles

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

var (
	germanOnly  = LanguageRule{Wanted: []string{"de"}}
	germanOrOwn = LanguageRule{Wanted: []string{"de"}, OriginalOK: true}
	// anyLanguage is how a Sonarr profile and Radarr's "Any" come over;
	// anyOfOld is the shorter list they came over as at first.
	anyLanguage = LanguageRule{Wanted: PickLanguages(), OriginalOK: true}
	anyOfOld    = LanguageRule{Wanted: slices.DeleteFunc(PickLanguages(), func(l string) bool {
		return !slices.Contains([]string{"ar", "bg", "cs", "da", "de", "el", "en", "es", "fi", "fr", "he", "hi", "hu", "it", "ja", "ko", "nl", "no", "pl", "pt", "ro", "ru", "sv", "th", "tr", "zh"}, l)
	}), OriginalOK: true}
)

// audioFacts are the inspected facts of a file with these audio tracks, as
// read back from the database. "?" is a track in an unknown language, "-" a
// Matroska track without any, which is stored as English, the format's default.
func audioFacts(tracks ...string) map[string]any {
	facts, list := map[string]any{"audio_unknown": slices.Contains(tracks, "?")}, []any{}
	for i, l := range tracks {
		switch {
		case l == "?":
			continue
		case l == "-":
			l = "en"
		case i == 0:
			facts["first_audio_language"] = l
		}
		list = append(list, l)
	}
	facts["audio_languages"] = list
	return facts
}

// bothKinds runs a test under rules made here and rules an old app sent.
func bothKinds(t *testing.T, l LanguageRule, test func(*testing.T, PickRulesBody)) {
	for name, synced := range map[string]*SyncedProfile{"own rules": nil, "imported rules": {From: "import"}} {
		t.Run(name, func(t *testing.T) {
			r := GoodEveryday()
			r.Language, r.Synced = l, synced
			test(t, r)
		})
	}
}

func TestFileHoldsTheAudioWanted(t *testing.T) {
	plain, german := "Troll.2022.1080p.WEB-DL.DDP5.1.H.264-AAA", "Troll.2022.German.1080p.WEB-DL.DDP5.1.H.264-AAA"
	for _, c := range []struct {
		why, name, original string
		rule                LanguageRule
		version             []string
		facts               map[string]any
		want                bool
	}{
		{"has the wanted language", plain, "en", germanOnly, nil, audioFacts("en", "de"), true},
		{"lacks it", plain, "en", germanOnly, nil, audioFacts("en"), false},
		{"lacks it, whatever its name says", german, "en", germanOnly, nil, audioFacts("en"), false},
		{"tracks not read yet", plain, "en", germanOnly, nil, nil, true},
		{"tracks not read yet, a word in its name", "Show.S01E05.The.French.Connection.1080p.WEB-DL.H.264-AAA", "en", germanOnly, nil, nil, true},
		{"no track names a language", plain, "en", germanOnly, nil, audioFacts("?"), true},
		{"one track names no language", plain, "en", germanOnly, nil, audioFacts("en", "?"), true},
		{"a track without a language is English", plain, "en", germanOnly, nil, audioFacts("-"), false},
		{"unless its name says another language", german, "en", germanOnly, nil, audioFacts("-"), true},
		{"or the movie is not an English one", plain, "de", germanOnly, nil, audioFacts("-"), true},
		{"in the original language, which is fine", plain, "en", germanOrOwn, nil, audioFacts("en"), true},
		{"neither wanted nor original", plain, "en", germanOrOwn, nil, audioFacts("fr"), false},
		{"the original language is fine but not known", plain, "", germanOrOwn, nil, audioFacts("en"), true},
		{"the original language is the wanted one", plain, "de", germanOnly, nil, audioFacts("en"), false},
		{"no language wanted", plain, "en", LanguageRule{OriginalOK: true}, nil, audioFacts("fr"), true},
		{"any language, one no list holds", plain, "eu", anyLanguage, nil, audioFacts("cy"), true},
		{"any language, the list of old", plain, "en", anyOfOld, nil, audioFacts("eu"), true},
		{"Norwegian tracks say nb", plain, "en", LanguageRule{Wanted: []string{"no"}}, nil, audioFacts("nb"), true},
		{"Norwegian tracks say nn", plain, "no", germanOrOwn, nil, audioFacts("nn"), true},
		{"Filipino tracks say fil", plain, "en", LanguageRule{Wanted: []string{"tl"}}, nil, audioFacts("fil"), true},
		{"the Version's language, not the rules'", plain, "en", germanOnly, []string{"it"}, audioFacts("it"), true},
		{"the rules' language, not the Version's", plain, "en", germanOnly, []string{"it"}, audioFacts("de"), false},
		{"one of the Version's two languages", plain, "en", germanOnly, []string{"it", "en"}, audioFacts("it"), false},
		{"both of them", plain, "en", germanOnly, []string{"it", "en"}, audioFacts("en", "it"), true},
	} {
		t.Run(c.why, func(t *testing.T) {
			bothKinds(t, c.rule, func(t *testing.T, r PickRulesBody) {
				title, v := Title{OriginalLanguage: &c.original}, Version{AudioLanguages: c.version}
				f := File{MediaInfo: c.facts, Size: 4 << 30}
				if got := OwnedFileReachesGoodEnough(f, c.name, v, title, r); got != c.want {
					t.Errorf("good enough %v, want %v", got, c.want)
				}
				if ge, holds := ImportedFile(File{MediaInfo: c.facts}, c.name, v, title, r); ge != c.want || holds != c.want {
					t.Errorf("at import: good enough %v, holds the audio %v, want %v", ge, holds, c.want)
				}
				// The Version's own line says it when the Version asks.
				if got, want := ScoreOwnedFile(f, c.name, v, title, r).MeetsLanguage, c.want || c.version != nil; got != want {
					t.Errorf("points view: meets language %v, want %v", got, want)
				}
			})
		})
	}
}

// The tracks never take away what the name's points give, or saving the rules
// would ask for a new copy of every dub that a "Not Original" format takes
// points from.
func TestGoodEnoughPointsStayThoseOfTheName(t *testing.T) {
	rules, zero := notOriginalRules(t), 0
	rules.GoodEnoughPoints = &zero
	name, facts := "The Apothecary Diaries - S01E01 - Maomao (1080p CR WEB-DL H264 AAC 2.0 - GRP)", audioFacts("en")
	if !OwnedReachesGoodEnoughFor(name, facts, titleIn("ja"), rules) {
		t.Error("in the Library: below good enough")
	}
	if ge, holds := ImportedFile(File{MediaInfo: facts}, name, Version{}, titleIn("ja"), rules); !ge || !holds {
		t.Errorf("at import: good enough %v, holds the audio %v", ge, holds)
	}
}

// Facts just read from a file are a []string, those from the database a []any.
func TestFileLanguagesFreshFacts(t *testing.T) {
	if got := FileLanguages(map[string]any{"audio_languages": []string{"en", "de"}}, nil); !slices.Equal(got, []string{"en", "de"}) {
		t.Fatalf("just inspected: %v", got)
	}
}

// judgeTroll judges a Release of a movie made in original.
func judgeTroll(name, original string, r PickRulesBody, cur *Current) Verdict {
	old := time.Now().Add(-90 * 24 * time.Hour)
	title := TitleRef{ID: 1, Name: "Troll", Kind: "movie", Year: 2022, OriginalLanguage: original, Runtime: 100}
	return Judge(ReleaseFacts{Name: name, Parse: releasename.Parse(name, releasename.Hints{}), Size: 4 << 30, PublishedAt: old},
		SlotSet{Match: Match{Title: &title, Conf: releasename.Sure, Detail: "test"}, SlotIDs: []int64{1}, RuntimeMinutes: 100, Out: true, OutSince: &old, Current: cur}, r)
}

func TestReleaseForTheAudioWanted(t *testing.T) {
	const tail = ".1080p.WEB-DL.DDP5.1.H.264-BBB"
	plain, german, dual := "Troll.2022"+tail, "Troll.2022.German"+tail, "Troll.2022.DUAL"+tail
	// A Version's languages are wanted beside the rules' when a Release is judged.
	italian := LanguageRule{Wanted: []string{"de", "it"}}
	english := LanguageRule{Wanted: []string{"en"}}
	japanese := LanguageRule{Wanted: []string{"ja"}}
	for _, c := range []struct {
		why, release, original string
		rule                   LanguageRule
		version                []string
		facts                  map[string]any
		// from is the Release the file came from, "" when it is not known.
		from string
		want bool
	}{
		{"wanted language", german, "en", germanOnly, nil, audioFacts("en"), "", true},
		{"a silent file, over a name like its own", plain, "en", english, nil,
			map[string]any{"inspection_status": "complete", "container": "matroska", "audio_tracks": float64(0), "audio_unknown": true},
			"Troll.2022.720p-AAA", true},
		{"wanted language beside the original", "Troll.2022.German.DL" + tail, "en", germanOnly, nil, audioFacts("en"), "", true},
		{"wanted language, over a plain name", german, "en", germanOnly, nil, audioFacts("en"), "Troll.2022.720p-AAA", true},
		{"no language word means the original", plain, "de", germanOnly, nil, audioFacts("en"), "", true},
		{"no language word, over a name with one", plain, "ja", japanese, nil, audioFacts("fr"), "Troll.2022.French.720p-AAA", true},
		{"no language word, over a name without", plain, "fr", germanOrOwn, nil, audioFacts("en"), "Troll.2022.720p-AAA", false},
		{"the original is fine", plain, "ko", germanOrOwn, nil, audioFacts("en"), "", true},
		{"the file has it", german, "en", germanOnly, nil, audioFacts("en", "de"), "", false},
		{"the file may have it", german, "en", germanOnly, nil, audioFacts("en", "?"), "", false},
		{"nothing read from the file", german, "en", germanOnly, nil, nil, "", false},
		{"another language", "Troll.2022.French" + tail, "en", germanOnly, nil, audioFacts("en"), "", false},
		{"MULTi names none", "Troll.2022.MULTi" + tail, "en", germanOrOwn, nil, audioFacts("fr"), "", false},
		{"Multi-Subs is not about the audio", "Troll.2022.Multi-Subs" + tail, "ja", japanese, nil, audioFacts("en"), "", true},
		{"DUAL names none", dual, "en", germanOnly, nil, audioFacts("en"), "", false},
		{"DUAL of a foreign movie adds English", dual, "ja", english, nil, audioFacts("ja"), "Troll.2022.720p-AAA", true},
		{"DUAL over another DUAL", dual, "ja", english, nil, audioFacts("ja"), "Troll.2022.DUAL.720p-AAA", false},
		{"a lower step", "Troll.2022.German.720p.WEB-DL.DDP5.1.H.264-BBB", "en", germanOnly, nil, audioFacts("en"), "", false},
		{"any language", plain, "no", anyLanguage, nil, audioFacts("nb"), "", false},
		{"any language, the list of old", plain, "eu", anyOfOld, nil, audioFacts("eu"), "", false},
		{"the Version's language", "Troll.2022.iTALiAN" + tail, "en", italian, []string{"it"}, audioFacts("en"), "", true},
		{"the rules' language, not the Version's", german, "en", italian, []string{"it"}, audioFacts("en"), "", false},
		{"the Version's two languages", "Troll.2022.iTA.ENG" + tail, "en", italian, []string{"it", "en"}, audioFacts("en"), "", true},
		{"one of the Version's two languages", "Troll.2022.iTALiAN" + tail, "en", italian, []string{"it", "en"}, audioFacts("en"), "", false},
		{"the Version's language is there", german, "en", italian, []string{"it"}, audioFacts("it"), "", false},
	} {
		t.Run(c.why, func(t *testing.T) {
			bothKinds(t, c.rule, func(t *testing.T, r PickRulesBody) {
				if r.Synced.OldApp() && c.release == dual {
					return // refused as such: an old app reads DUAL as the original language
				}
				// The copy in place has every point there is: it was good enough before.
				zero := 0
				r.Traits, r.GoodEnoughPoints = []TraitPoints{{Trait: "hdr10", Points: 75}}, &zero
				f := File{MediaInfo: map[string]any{"torrent_name": c.from}, Size: 4 << 30}
				maps.Copy(f.MediaInfo, c.facts)
				cur := CurrentOfOwnedFile(f, "Troll.2022.1080p.WEB-DL.DDP5.1.HDR.H.265-AAA", Version{AudioLanguages: c.version}, Title{OriginalLanguage: &c.original}, r)
				if cur.Points != 75 {
					t.Fatalf("the file in place has %d points", cur.Points)
				}
				v := judgeTroll(c.release, c.original, r, &cur)
				if got := hasCode(v, "better.language"); got != c.want || got != (v.Outcome == "chosen") {
					t.Fatalf("replaces for its audio %v, want %v: %s %+v", got, c.want, v.Outcome, v.Reasons)
				}
				// A pack is compared without knowing the original language.
				rel := ReleaseFacts{Name: c.release, Parse: releasename.Parse(c.release, releasename.Hints{}), Size: 4 << 30}
				if refused := hasCode(v, "hard.language") && v.Outcome == "refused"; !refused && Gains(rel, r, &cur) != c.want {
					t.Fatalf("in a pack: gains %v, want %v", !c.want, c.want)
				}
			})
		})
	}
}
