package mediafiles

import (
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// "Artist-Album" with no spaces at the hyphen: a tag in brackets on the album
// is no part of its title.
func TestMusicBracketTagOnHyphenatedName(t *testing.T) {
	const artist, album = "Coheed and Cambria", "Year of the Black Rainbow"
	for _, c := range []struct{ name, format string }{
		{artist + "-" + album + "[2010/FLAC/1000]", "flac"},
		{artist + "-" + album + " [2010/FLAC/1000]", "flac"},
		{artist + "-" + album + " [2010/FLAC]", "flac"},
		{artist + "-" + album + " [FLAC/1000]", "flac"},
		{artist + "-" + album + "[2010]", ""},
		{artist + "-" + album + "[FLAC]", "flac"},
		{artist + "-" + album + " [2010]", ""},
		{artist + "-" + album + " [FLAC]", "flac"},
		{artist + "-" + album + " [2010] [FLAC]", "flac"},
		{artist + " - " + album + "[2010/FLAC/1000]", "flac"},
		{artist + " - " + album + " [2010/FLAC/1000]", "flac"},
		{artist + " - " + album + "[2010]", ""},
		{artist + "-" + album + "[24-96]", ""},
		{artist + "-" + album + "[FLAC][16Bit-44.1kHz]", "flac"},
		{artist + "-" + album + " [Vinyl] (FLAC)", "flac"},
		{artist + "-" + album + "[2010/FLAC]-GRP", "flac"},
	} {
		if got := readMusic(c.name, artist, album); got != album {
			t.Errorf("%q: album %q, want a match", c.name, got)
		}
		p := releasename.Parse(c.name, releasename.Hints{Music: true})
		if p.Music.Format != c.format {
			t.Errorf("%q: format %q, want %q", c.name, p.Music.Format, c.format)
		}
		if y := p.Year.Value; strings.Contains(c.name, "2010") && y != 2010 {
			t.Errorf("%q: year %d, want 2010", c.name, y)
		}
	}
	for _, c := range []struct{ name, artist, album string }{
		{"Jay-Z-The Blueprint[2001/FLAC]", "Jay-Z", "The Blueprint"},
		{"a-ha-Hunting High and Low[FLAC]", "a-ha", "Hunting High and Low"},
		// Brackets that are part of the title stay usable.
		{"Artist-Album (Part One)[FLAC]", "Artist", "Album (Part One)"},
		{"Artist-Album [Deluxe Edition]", "Artist", "Album (Deluxe Edition)"},
		{"Artist-Album [Deluxe Edition]", "Artist", "Album"},
		{"Artist-MTV Unplugged (Live)", "Artist", "MTV Unplugged (Live)"},
		{"Artist-Album (CAT123)", "Artist", "Album (CAT123)"},
		{"Artist-Album-WEB-2010-GRP", "Artist", "Album"},
		{"Adele-19[2008/FLAC/1000]", "Adele", "19"},
		{"Taylor Swift-1989[2014/FLAC]-GRP", "Taylor Swift", "1989"},
		{"Blink-182-Enema of the State[1999/FLAC]", "Blink-182", "Enema of the State"},
	} {
		if got := readMusic(c.name, c.artist, c.album); got != c.album {
			t.Errorf("%q: album %q, want %q", c.name, got, c.album)
		}
	}
	// Words after a bracket keep it in the title.
	if got := readMusic("Artist-Album (Live) at Wembley", "Artist", "Album"); got != "" {
		t.Errorf("a longer title matched %q", got)
	}
}

// A live album is not filed as the studio one, with and without spaces at the
// hyphen; a year or an edition in brackets stays a tag.
func TestMusicLiveBracketIsItsOwnAlbum(t *testing.T) {
	albums := []AlbumRef{{PartID: 1, Name: "Album"}, {PartID: 2, Name: "Album (Live)"}}
	for _, sep := range []string{"-", " - "} {
		for name, want := range map[string]string{
			"Album (Live)[FLAC]":          "Album (Live)",
			"Album (Live) [2010] [FLAC]":  "Album (Live)",
			"Album[2010] (Live)[FLAC]":    "Album (Live)",
			"Album (Live 2010)[FLAC]":     "Album (Live)",
			"Album[Live/2010/FLAC]":       "Album (Live)",
			"Album [Live][2010/FLAC]-GRP": "Album (Live)",
			"Album[FLAC]":                 "Album",
			"Album [2010] [FLAC]":         "Album",
			"Album (Japan)[FLAC]":         "Album",
			"Album[FLAC][PMEDIA]":         "Album",
		} {
			p := releasename.Parse("Artist"+sep+name, releasename.Hints{Music: true})
			a, _, why := MatchAlbum(p, "Artist", albums)
			if a == nil || a.Name != want {
				t.Errorf("%q: got %+v (%s), want %q", "Artist"+sep+name, a, why, want)
			}
		}
		// A live album left out of the Library is not filed as the studio one.
		p := releasename.Parse("Artist"+sep+"Album (Live) [FLAC]", releasename.Hints{Music: true})
		if a, _, _ := MatchAlbum(p, "Artist", []AlbumRef{{PartID: 1, Name: "Album"}, {PartID: 2, Name: "Album (Live)", LeftOut: true}}); a == nil || a.PartID != 2 {
			t.Errorf("left-out live album: got %+v", a)
		}
		p = releasename.Parse("Artist"+sep+"Album (Deluxe Edition) (2010)[FLAC]", releasename.Hints{Music: true})
		if a, _, _ := MatchAlbum(p, "Artist", []AlbumRef{{PartID: 1, Name: "Album", Year: 2010}, {PartID: 2, Name: "Album (Deluxe Edition)", Year: 2015, LeftOut: true}}); a == nil || a.PartID != 1 {
			t.Errorf("left-out edition: got %+v", a)
		}
		p = releasename.Parse("Artist"+sep+"Album (2010)[FLAC]", releasename.Hints{Music: true})
		if a, _, _ := MatchAlbum(p, "Artist", []AlbumRef{{PartID: 1, Name: "Album", Year: 2010}, {PartID: 2, Name: "Album 2010", Year: 2011}}); a == nil || a.PartID != 1 {
			t.Errorf("year in brackets: got %+v", a)
		}
	}
	// Live tracks that come with the studio album do not make it the live one.
	dated := []AlbumRef{{PartID: 1, Name: "Album", Year: 2010, Type: "album"}, {PartID: 2, Name: "Album (Live)", Year: 2012, Type: "album", Variant: "live", Live: true, LeftOut: true}}
	for name, want := range map[string]int64{
		"Artist - Album (2010) [Deluxe Edition + Live Bonus Tracks] [FLAC]": 1,
		"Artist - Album (2010) [Deluxe + Live] [FLAC]":                      1,
		"Artist-Album(2010)[Live Bonus Tracks][FLAC]":                       1,
		"Artist - Album (Live at Wembley) (2012) [FLAC]":                    2,
		"Artist-Album(Live)[2012/FLAC]":                                     2,
		"Artist - Album (2010) [Deluxe Edition with Live Disc] [FLAC]":      1,
		"Artist - Album (Live + Demos) [FLAC]":                              2,
		"Artist-Album (Live at Wembley, bonus disc)[FLAC]":                  2,
		"Artist - Album (2012) Live FLAC+CUE":                               2,
	} {
		if a, _, why := MatchAlbum(releasename.Parse(name, releasename.Hints{Music: true}), "Artist", dated); a == nil || a.PartID != want {
			t.Errorf("%q: got %+v (%s), want album %d", name, a, why, want)
		}
	}
	// An album listed under the whole bracket is found as written.
	p := releasename.Parse("Artist - Album (Deluxe + Live) [FLAC]", releasename.Hints{Music: true})
	if a, _, _ := MatchAlbum(p, "Artist", []AlbumRef{{PartID: 1, Name: "Album"}, {PartID: 2, Name: "Album (Deluxe + Live)"}}); a == nil || a.PartID != 2 {
		t.Errorf("the title as written: got %+v", a)
	}
	for _, n := range []string{"Artist-Greatest Hits (1991-2003)-CD-2004-GRP", "Artist-Greatest Hits (1991-2003)[2004/FLAC]", "Artist-Album(1999)-CD-2004-GRP"} {
		if y := releasename.Parse(n, releasename.Hints{Music: true}).Year.Value; y != 2004 {
			t.Errorf("%q: year %d, want the release's 2004", n, y)
		}
	}
}
