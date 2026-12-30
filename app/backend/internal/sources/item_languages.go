package sources

import (
	"regexp"
	"slices"
	"strings"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// languageSeparators are the ways Sources write a list in one value; a hyphen
// only separates with spaces around it, so "pt-BR" stays one language.
// bracketed is dropped before a value is split: what it holds is a note on a
// language, often the subtitle languages, never more audio.
var bracketed = regexp.MustCompile(`\([^)]*\)`)

var languageSeparators = strings.NewReplacer(" - ", ",", "/", ",", "|", ",", ";", ",", "+", ",")

// addLanguages adds the languages in one Source value ("French", "fr", "fre",
// or a list such as "English - German") that the reader knows.
func addLanguages(have []string, v string) []string {
	for _, part := range strings.Split(languageSeparators.Replace(bracketed.ReplaceAllString(v, "")), ",") {
		code := mediafiles.LanguageCode(part)
		if code == "" {
			base, _ := mediafiles.NormalizeLanguage(part)
			code = mediafiles.LanguageCode(base)
		}
		if code != "" && !slices.Contains(have, code) {
			have = append(have, code)
		}
	}
	return have
}

// parseItem reads a result's name. A language the name shows wins over the
// Source's tag, which nothing checks; the tag fills in when the name shows
// none or promises more audio than it names. Languages the Source read from
// the file's own report always win. lib is the shows the name may be of: a
// season named in it ("Show Rising 1-6") is read as that season.
func parseItem(it Item, h releasename.Hints, lib ...mediafiles.TitleRef) releasename.Result {
	if len(it.Languages) > 0 {
		h.NoLanguage = nil // the tag says it for this very release
	}
	p := withSourceAudio(mediafiles.ParseForLibrary(it.Title, h, lib), it)
	p.SourceFlags = slices.Clone(it.Flags)
	if len(it.Languages) == 0 {
		return p
	}
	p.SourceLanguages = slices.Clone(it.Languages)
	if len(p.Languages) > 0 && !p.MoreAudio() && !it.AudioListed {
		return p
	}
	p.Languages = slices.Clone(it.Languages)
	// Two or more listed languages say what this MULTi holds.
	if len(it.Languages) > 1 && p.Has("multi") && !p.Has("multi_known") {
		p.Flags = append(slices.Clone(p.Flags), "multi_known")
		slices.Sort(p.Flags)
	}
	return p
}

// withSourceAudio lets the Source's own report fill the audio the name leaves
// out (a name with no "DDP5.1" word still has an E-AC-3 track); a name that
// states its audio keeps it.
func withSourceAudio(p releasename.Result, it Item) releasename.Result {
	if it.Audio.Format == "" {
		return p
	}
	a := it.Audio
	p.SourceAudio = &a
	if p.Audio.Format == "" {
		p.Audio.Format = a.Format
		if p.Audio.Channels == "" {
			p.Audio.Channels = a.Channels
		}
	}
	if p.Audio.Format == a.Format && p.Audio.Channels == "" {
		p.Audio.Channels = a.Channels
	}
	if a.Atmos && p.Audio.Format == a.Format {
		p.Audio.Atmos = true
	}
	return p
}

// readStored takes back the languages, audio and indexer flags src sent for a
// stored Release, the ids it gave for a movie's, and whether a search under
// another year found it.
func (it *Item) readStored(parsed map[string]any, src domain.Source) {
	raw, _ := parsed["source_languages"].([]any)
	for _, v := range raw {
		if s, ok := v.(string); ok && s != "" {
			it.Languages = append(it.Languages, s)
		}
	}
	it.AudioListed = src.Extra[extraSiteKind] == siteUnit3D
	it.Audio = storedAudio(parsed)
	it.OtherYear = parsed[otherYearKey] == true
	it.readMovieIDs(parsed)
	for _, f := range mediafiles.SourceFlags(parsed) {
		it.addFlag(f)
	}
	// Only an IRC announce names a category.
	if src.Format == "irc" {
		it.Category = storedCategory(parsed)
	}
}

// asJudged gives a stored Release's name the audio track, languages and
// indexer flags it was judged with, which its Source may have sent beside the
// name.
func asJudged(p releasename.Result, parsed map[string]any) releasename.Result {
	p = withSourceAudio(p, Item{Audio: storedAudio(parsed)})
	p.SourceFlags = mediafiles.SourceFlags(parsed)
	var langs []string
	raw, _ := parsed["languages"].([]any)
	for _, v := range raw {
		if s, ok := v.(string); ok && s != "" {
			langs = append(langs, s)
		}
	}
	if len(langs) > 0 {
		p.Languages = langs
	}
	return p
}

// storedAudio takes back the audio track a Source's report named for a
// stored Release; the zero value when it named none.
func storedAudio(parsed map[string]any) releasename.Audio {
	var a releasename.Audio
	if m, ok := parsed["source_audio"].(map[string]any); ok {
		a.Format, _ = m["format"].(string)
		a.Channels, _ = m["channels"].(string)
		a.Atmos, _ = m["atmos"].(bool)
	}
	return a
}
