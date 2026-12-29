package mediafiles

import (
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// artistPunctuation is what release names drop from an artist's name by
// running its letters together ("ACDC" for AC/DC, "Blink182").
var artistPunctuation = strings.NewReplacer("/", "", "⚡", "", "-", "", "‐", "")

// artistForms are the clean forms of an artist's name, its punctuation
// dropped as well as written apart.
func artistForms(name string) []string {
	forms := releasename.NameForms(name)
	if extra := punctuationForms(name); len(extra) > 0 {
		return append(slices.Clone(forms), extra...)
	}
	return forms
}

// punctuationForms are the forms NameForms does not have, kept per name since a
// feed is matched with every artist.
func punctuationForms(name string) []string {
	if strings.EqualFold(name, "Various Artists") {
		return variousForms
	}
	if !strings.ContainsAny(name, "/-+") && !strings.Contains(name, "⚡") && !strings.Contains(name, "‐") {
		return nil
	}
	if f, ok := punctuationKept.Load(name); ok {
		return f.([]string)
	}
	var out []string
	// "+" is written "and" ("Florence + The Machine").
	for _, other := range []string{artistPunctuation.Replace(name), strings.ReplaceAll(name, "+", " and ")} {
		if c := releasename.CleanName(other); other != name && len([]rune(c)) > 2 && !slices.Contains(releasename.NameForms(name), c) {
			out = append(out, c)
		}
	}
	punctuationKept.Store(name, out)
	return out
}

// variousForms are how releases shorten Various Artists.
var variousForms = []string{"va", "v a", "various"}

var punctuationKept sync.Map // name -> []string

// artistNamed finds the library artist a clean name calls, by name or alias,
// and the alias used ("" for the name). A name as written wins over one with
// its punctuation dropped ("Ingrid" before "In-Grid"), and a discography, with
// no album to check, takes only the name as written.
func artistNamed(lib []TitleRef, want string, discography bool) (*TitleRef, string) {
	passes := []func(string, string) bool{releasename.SameName, func(name, want string) bool { return slices.Contains(punctuationForms(name), want) }}
	if discography {
		passes = passes[:1]
	}
	for _, same := range passes {
		for i := range lib {
			t := &lib[i]
			if t.Kind != "artist" {
				continue
			}
			if same(t.Name, want) {
				return artistSpelled(lib, t, want), ""
			}
			for _, a := range t.Aliases {
				if same(a, want) {
					if o := artistSpelled(lib, t, want); o != t {
						return o, ""
					}
					return t, a
				}
			}
		}
	}
	return nil, ""
}

// sameArtist is releasename.SameName for an artist's name.
func sameArtist(name, want string) bool {
	return releasename.SameName(name, want) || slices.Contains(punctuationForms(name), want)
}

// artistAtStart finds the artist whose name starts a name with no clear
// split, the longest name first ("Bad Company" before "Bad"). The album after
// it is checked by MatchAlbum; a discography names none, so it is never
// matched this way.
func artistAtStart(p releasename.Result, lib []TitleRef) *TitleRef {
	if len(p.Music.Readings) == 0 || p.Kind.Value == releasename.KindDiscography {
		return nil
	}
	whole := releasename.CleanName(p.Music.Readings[0]) + " "
	var best *TitleRef
	longest, form := 0, ""
	for i := range lib {
		t := &lib[i]
		if t.Kind != "artist" {
			continue
		}
		for _, n := range artistForms(t.Name) {
			// Of two equally long, the name as written wins.
			shorter := len(n) < longest || len(n) == longest && !slices.Contains(releasename.NameForms(t.Name), n)
			if n != "" && !shorter && strings.HasPrefix(whole, n+" ") {
				best, longest, form = t, len(n), n
			}
		}
	}
	if best == nil {
		return nil
	}
	return artistSpelled(lib, best, form)
}

// albumsAfter are the words that follow the artist in each reading of a name
// with no clear split.
func albumsAfter(readings []string, artist string) []string {
	forms := artistForms(artist)
	var out []string
	for _, r := range readings {
		whole := releasename.CleanName(r)
		for _, n := range forms {
			if rest, ok := strings.CutPrefix(whole, n+" "); ok && n != "" {
				out = append(out, rest)
				break
			}
		}
	}
	return out
}

var (
	reSaysSingle = regexp.MustCompile(`(?i)(?:^|[^a-z])(?:single|cds|cdm)(?:[^a-z]|$)`)
	reDiscs      = regexp.MustCompile(`(?i)(?:^|\D)\d{1,2}[ ._-]?cds`) // "2CDs" is no single
	reSaysEP     = regexp.MustCompile(`(?i)(?:^|[^a-z])ep(?:[^a-z]|$)`)
)

// ofNamedType keeps, of same-named albums, singles and EPs, the kind the name
// means: the album unless it says single or EP. When a type is unknown or none
// is of that kind, all are kept.
func ofNamedType(same []*AlbumRef, name string) []*AlbumRef {
	if len(same) < 2 {
		return same
	}
	want := "album"
	if reSaysSingle.MatchString(reDiscs.ReplaceAllString(name, "")) {
		want = "single"
	} else if reSaysEP.MatchString(name) {
		want = "ep"
	}
	var out []*AlbumRef
	for _, a := range same {
		if a.Type == "" {
			return same
		}
		if a.Type == want {
			out = append(out, a)
		}
	}
	if len(out) == 0 {
		return same
	}
	return out
}

// firstTwin keeps the first when all are the same album listed more than once:
// the same year and nothing to tell them apart.
func firstTwin(same []*AlbumRef) []*AlbumRef {
	if len(same) < 2 || slices.ContainsFunc(same, func(a *AlbumRef) bool { return a.Type != "album" || a.Variant != "" || a.Year != same[0].Year }) {
		return same
	}
	return same[:1]
}
