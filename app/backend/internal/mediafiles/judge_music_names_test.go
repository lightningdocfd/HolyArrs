package mediafiles

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// readMusic matches a release name against one artist and one album, as a
// search does, and gives the album it holds ("" when refused).
func readMusic(name, artist, album string) string {
	p := releasename.Parse(name, releasename.Hints{Music: true})
	if MatchRelease(p, []TitleRef{{ID: 1, Kind: "artist", Name: artist}}).Title == nil {
		return ""
	}
	a, _, _ := MatchAlbum(p, artist, []AlbumRef{{PartID: 1, Name: album}})
	if a == nil {
		return ""
	}
	return a.Name
}

func TestMusicNamesWithDotsAndCodes(t *testing.T) {
	for _, c := range []struct{ name, artist, album string }{
		{"ACDC.Rock.or.Bust.2014.FLAC[16bit.44.1kHz]-RmKv", "AC/DC", "Rock or Bust"},
		{"The.White.Stripes.Elephant.2003.CD-Rip.FLAC.[16bit.44.1kHz]-NOTAG", "The White Stripes", "Elephant"},
		{"Ang&egrave;le - Instinct.2026.MP3.[320kbps]-EICHBAUM", "Angèle", "Instinct"},
		{"ACDC - Rock or Bust (2014) FLAC", "AC/DC", "Rock or Bust"},
		{"AC.DC.Rock.or.Bust.2014.FLAC-GRP", "AC/DC", "Rock or Bust"},
		{"Simon &amp; Garfunkel - Bookends (1968) FLAC", "Simon & Garfunkel", "Bookends"},
		{"Simon &#38; Garfunkel - Bookends (1968) FLAC", "Simon & Garfunkel", "Bookends"},
		{"Florence.and.the.Machine.Lungs.2009.FLAC-GRP", "Florence + The Machine", "Lungs"},
		{"The.1975.Notes.On.A.Conditional.Form.2020.FLAC-GRP", "The 1975", "Notes on a Conditional Form"},
		{"Metallica.72.Seasons.2023.WEB.FLAC-GRP", "Metallica", "72 Seasons"},
		{"Blink.182.Enema.Of.The.State.1999.FLAC-GRP", "blink-182", "Enema of the State"},
		{"Blink182.Enema.Of.The.State.1999.FLAC-GRP", "blink-182", "Enema of the State"},
		{"Taylor.Swift.1989.2014.FLAC-GRP", "Taylor Swift", "1989"},
		{"Adele.25.2015.FLAC-GRP", "Adele", "25"},
		{"The_1975-Being_Funny-WEB-2022-GRP", "The 1975", "Being Funny"},
		{"Adele-25-WEB-2015-GRP", "Adele", "25"},
		{"Jay-Z-The_Blueprint-CD-FLAC-2001-GRP", "Jay-Z", "The Blueprint"},
		{"Heat_Wave-Central_Heating-WEB-FLAC-2019-GRP", "Heat Wave", "Central Heating"},
		{"Daft_Punk.Discovery.FLAC.WEB", "Daft Punk", "Discovery"},
		// The hyphen belongs to the group or to CD-Rip, not between artist and album.
		{"Simon_and_Garfunkel_Sounds_of_Silence_1970_FLAC-GRP", "Simon & Garfunkel", "Sounds of Silence"},
		{"Björk Fossora 2022 CD-Rip", "Björk", "Fossora"},
		// The artist's own name holds a hyphen.
		{"Blink-182.Enema.of.the.State.1999.FLAC-GRP", "blink-182", "Enema of the State"},
		{"blink-182-Enema_of_the_State-WEB-FLAC-1999-GRP", "blink-182", "Enema of the State"},
		{"JAY-Z.The.Blueprint.2001.CD-Rip.FLAC.[16bit.44.1kHz]-NOTAG", "JAY-Z", "The Blueprint"},
		{"a-ha Hunting High and Low 1985 FLAC", "a-ha", "Hunting High and Low"},
		// No format, or no year.
		{"ACDC.Rock.or.Bust.2014-GRP", "AC/DC", "Rock or Bust"},
		{"The.White.Stripes.Elephant.FLAC-GRP", "The White Stripes", "Elephant"},
		// The album's name is a year, or ends in a date.
		{"Van.Halen.1984.FLAC-GRP", "Van Halen", "1984"},
		{"Artist.Live.in.Berlin.12.05.2019.FLAC-GRP", "Artist", "Live in Berlin 12.05.2019"},
		{"Artist.Live.in.Berlin.12.05.2019.FLAC", "Artist", "Live in Berlin 12.05.2019"},
		// An edition without brackets.
		{"Adele.25.Deluxe.Edition.2015.FLAC-GRP", "Adele", "25"},
		{"Pink.Floyd.The.Wall.Remastered.2011.FLAC-GRP", "Pink Floyd", "The Wall"},
		// An album whose last word is also a format.
		{"alt-J.An.Awesome.Wave.2012.FLAC-GRP", "alt-J", "An Awesome Wave"},
		{"alt-J - An Awesome Wave (2012) [FLAC]", "alt-J", "An Awesome Wave"},
		{"alt-J - An Awesome Wave.2012.MP3.[320kbps]-EICHBAUM", "alt-J", "An Awesome Wave"},
		{"Eric Prydz - Opus (2016) [FLAC]", "Eric Prydz", "Opus"},
		{"Artist - Album Opus", "Artist", "Album"},
		{"Artist - Album OPUS 2019", "Artist", "Album"},
		// The format is the file's ending, with no group.
		{"JAY-Z.The.Blueprint.2001.WEB.FLAC", "JAY-Z", "The Blueprint"},
		{"Jay-Z.The.Black.Album.(2003).FLAC", "JAY-Z", "The Black Album"},
		{"Jay-Z.The.Black.Album.2003.320kbps-GRP", "JAY-Z", "The Black Album"},
		{"Linkin.Park.Meteora.20th.Anniversary.Edition.2023.FLAC-GRP", "Linkin Park", "Meteora"},
		{"Pink.Floyd.The.Wall.1979.2011.Digital.Remaster.CD.FLAC-GRP", "Pink Floyd", "The Wall"},
		{"Daft.Punk.Discovery.2001.Japanese.Edition.WEB.FLAC-GRP", "Daft Punk", "Discovery"},
		{"Radiohead.OK.Computer.1997.EAC.LOG.CUE.FLAC-GRP", "Radiohead", "OK Computer"},
		// Numbers next to each other.
		{"Rush.2112.2CD.1976.FLAC-GRP", "Rush", "2112"},
		{"Drake.Take.Care.2011.24-44.1.FLAC-GRP", "Drake", "Take Care"},
		{"Bruno Mars-24K Magic-2016 FLAC", "Bruno Mars", "24K Magic"},
		{"The 1975-Being Funny in a Foreign Language-2022 FLAC", "The 1975", "Being Funny in a Foreign Language"},
		// The year before the album, and a genre before the artist.
		{"Pink Floyd - 1979 - The Wall [FLAC]", "Pink Floyd", "The Wall"},
		{"Metallica - [2023] 72 Seasons (320)", "Metallica", "72 Seasons"},
		{"AC/DC - (2014) Rock or Bust [FLAC]", "AC/DC", "Rock or Bust"},
		{"(Rock) [CD] AC/DC - Rock or Bust - 2014, FLAC (tracks+.cue), lossless", "AC/DC", "Rock or Bust"},
		{"(Hed) P.E. - Broke (2000) [FLAC]", "(Hed) P.E.", "Broke"},
		{"Taylor Swift - 1989 - 2014 [FLAC]", "Taylor Swift", "1989"},
		{"Van Halen - 1984 - FLAC", "Van Halen", "1984"},
		{"Van Halen - 1984 (1984) [FLAC]", "Van Halen", "1984"},
		{"Van Halen - 1984 - 1984 [FLAC]", "Van Halen", "1984"},
		{"ACDC_-_Rock_or_Bust-WEB-FLAC-2014-GRP", "AC/DC", "Rock or Bust"},
		{"Queen_-_Queen_II_24-bit_FLAC-GRP", "Queen", "Queen II"},
		{"Eminem.-.The.Marshall.Mathers.LP.24-bit.FLAC", "Eminem", "The Marshall Mathers LP"},
		{"Taylor Swift - 1989 - Taylor's Version (2023) [FLAC]", "Taylor Swift", "1989 (Taylor’s Version)"},
		{"Pearl Jam - Live in Berlin 12.05.2019", "Pearl Jam", "Live in Berlin 12.05.2019"},
		{"Air.-.Moon.Safari.Opus.128-GRP", "Air", "Moon Safari"},
		{"Queen_Live_at_Wembley_86_[24-96]", "Queen", "Live at Wembley 86"},
		{"Minor.Threat.Complete.Discography.Vinyl.24bit.96kHz.FLAC", "Minor Threat", "Complete Discography"},
		// Tags of every kind end the album's name.
		{"Pink Floyd The Wall (50th Anniversary Edition) 2023 FLAC", "Pink Floyd", "The Wall"},
		{"Drake Take Care WEB V0 2011", "Drake", "Take Care"},
		{"Drake Take Care [320]", "Drake", "Take Care"},
		{"Drake_Views_[24-96]", "Drake", "Views"},
		{"Air.Moon.Safari.Opus.128", "Air", "Moon Safari"},
		{"Minor Threat Complete Discography 1989 FLAC", "Minor Threat", "Complete Discography"},
	} {
		if got := readMusic(c.name, c.artist, c.album); got != c.album {
			t.Errorf("%s: got %q, want %q", c.name, got, c.album)
		}
	}
}

// A looser reading must not take another artist's or album's release.
func TestMusicNamesStillRefused(t *testing.T) {
	for _, c := range []struct{ name, artist, album string }{
		{"Air.Supply.Lost.In.Love.1980.FLAC-GRP", "Air", "Lost in Love"},
		{"Air.Supply.Discography.1976-2010.FLAC-GRP", "Air", "Moon Safari"},
		{"ACDC.Back.In.Black.1980.FLAC-GRP", "AC/DC", "Rock or Bust"},
		{"ACDC.Rock.or.Bust.Live.2014.FLAC-GRP", "AC/DC", "Rock"},
		{"Me&not - Album (2020) FLAC", "Me", "Album"},
		{"Blink-182.Revival.Enema.of.the.State.1999.FLAC-GRP", "blink-182", "Enema of the State"},
		{"ACDC.Rock.or.Bust.Live.At.Wembley.2014-GRP", "AC/DC", "Rock or Bust"},
		{"Adele.25.Bonus.Disc.2015.FLAC-GRP", "Adele", "25"},
		{"ACDC_Revival-Rock_or_Bust-WEB-FLAC-2014-GRP", "AC/DC", "Rock or Bust"},
		{"The-1975-Notes_on_a_Conditional_Form-WEB-2020-GRP", "The 1975", "The 1975"},
		// Another recording, or a film, said after the year.
		{"Portishead.Dummy.1994.Live.At.Glastonbury.FLAC-GRP", "Portishead", "Dummy"},
		{"Slipknot.Iowa.Deluxe.Edition.Demos.2001.FLAC-GRP", "Slipknot", "Iowa"},
		{"Drake.Views.2016.Karaoke.FLAC-GRP", "Drake", "Views"},
		{"Pink.Floyd.The.Wall.1982.1080p.BluRay.FLAC.x264-GRP", "Pink Floyd", "The Wall"},
		{"Pink Floyd The Wall 1982 1080p BluRay x264-GRP", "Pink Floyd", "The Wall"},
		{"Taylor.Swift.1989.Tribute.2014.FLAC-GRP", "Taylor Swift", "1989"},
		{"Taylor.Swift.1989.Live.At.Wembley.2014-GRP", "Taylor Swift", "1989"},
		{"Portishead.Dummy.1994.Outtakes.FLAC-GRP", "Portishead", "Dummy"},
		{"Adele.21.2011.Acoustic.Sessions.FLAC-GRP", "Adele", "21"},
		{"Nirvana.In.Utero.1993.B-Sides.FLAC-GRP", "Nirvana", "In Utero"},
		{"Nirvana In Utero 1993 B-Sides FLAC", "Nirvana", "In Utero"},
		{"The.Killers.Hot.Fuss.2004.Lullaby.Renditions.FLAC-GRP", "The Killers", "Hot Fuss"},
		{"Radiohead.OK.Computer.1997.String.Quartet.FLAC-GRP", "Radiohead", "OK Computer"},
		{"Adele.21.2011.FLAC.Acoustic.Sessions-GRP", "Adele", "21"},
		{"Adele.21.Deluxe.Edition.Acoustic.2011.FLAC-GRP", "Adele", "21"},
		{"Queen.Greatest.Hits.1981.II.FLAC-GRP", "Queen", "Greatest Hits"},
		{"Pink.Floyd.The.Wall.1982.PAL.DVDR-GRP", "Pink Floyd", "The Wall"},
		{"Pink.Floyd.The.Wall.1982.WEB-DL.AAC.H.264-GRP", "Pink Floyd", "The Wall"},
		{"Eminem.Recovery.2010.Mixtape.WEB.MP3-GRP", "Eminem", "Recovery"},
		{"Artist.Hits.Tape.Two.2019.FLAC-GRP", "Artist", "Hits"},
		{"Artist.Special.Forces.2019.FLAC-GRP", "Artist", "Special"},
		{"Artist.First.Deluxe.Lounge.2019.FLAC-GRP", "Artist", "First"},
	} {
		if got := readMusic(c.name, c.artist, c.album); got != "" {
			t.Errorf("%s as %s - %s: taken as %q", c.name, c.artist, c.album, got)
		}
	}
}

func TestLongestArtistAtTheStartWins(t *testing.T) {
	p := releasename.Parse("Bad.Company.Straight.Shooter.1975.FLAC-GRP", releasename.Hints{Music: true})
	m := MatchRelease(p, []TitleRef{{ID: 1, Kind: "artist", Name: "Bad"}, {ID: 2, Kind: "artist", Name: "Bad Company"}})
	if m.Title == nil || m.Title.ID != 2 {
		t.Fatalf("matched %+v", m)
	}
}

// A discography names no album, so only the artist's own name may take it.
func TestDiscographyNeverForAShorterOrLookalikeArtist(t *testing.T) {
	for _, c := range []struct{ name, artist string }{
		{"Magnum.Opus.Discography.FLAC-GRP", "Magnum"},
		{"Magnum.Opus.Discography.FLAC", "Magnum"},
		{"Magnum_Opus_Trio-Discography-WEB-FLAC-2019-GRP", "Magnum"},
		{"Reflex - Discography (1990-2000) [FLAC]", "Re-Flex"},
	} {
		p := releasename.Parse(c.name, releasename.Hints{Music: true})
		if m := MatchRelease(p, []TitleRef{{ID: 1, Kind: "artist", Name: c.artist}}); m.Title != nil {
			t.Errorf("%s taken for %s (%s)", c.name, c.artist, m.Detail)
		}
	}
}

func TestArtistNameAsWrittenWins(t *testing.T) {
	lib := []TitleRef{{ID: 1, Kind: "artist", Name: "In-Grid"}, {ID: 2, Kind: "artist", Name: "Ingrid"}}
	for _, name := range []string{"Ingrid - Greatest Hits (2010) FLAC", "Ingrid.Greatest.Hits.2010.FLAC-GRP"} {
		m := MatchRelease(releasename.Parse(name, releasename.Hints{Music: true}), lib)
		if m.Title == nil || m.Title.ID != 2 {
			t.Errorf("%s: matched %+v", name, m)
		}
	}
}

// "Wave" in an album's name does not make an MP3 lossless.
func TestFormatNotReadFromTheAlbumName(t *testing.T) {
	for _, name := range []string{"alt-J - An Awesome Wave (2012) [MP3 320]", "The.Wave.Pictures.Instant.Coffee.Baby.2008.MP3.320-GRP", "ACDC.Rock.or.Bust.2014.MP3.320-GRP"} {
		p := releasename.Parse(name, releasename.Hints{Music: true})
		if m := p.Music; m.Format != "mp3" || m.Lossless || m.Bitrate != 320 {
			t.Errorf("%s: format %s, lossless %v, %d kbps", name, m.Format, m.Lossless, m.Bitrate)
		}
	}
	if m := releasename.Parse("Radiohead - Kid A Opus 2000 160kbps", releasename.Hints{Music: true}).Music; m.Format != "opus" {
		t.Errorf("format %q, want opus", m.Format)
	}
}

// Names from a listing can hold anything.
func TestMusicNamesOfOnlyMarks(t *testing.T) {
	for _, name := range []string{"{-{", "{}-{}", "-", "[-GRP", "...-GRP", "&#0;-&#1;", "1999-1999-1999"} {
		readMusic(name, "Artist", "Album")
	}
}

func TestNoGroupFromHalfATag(t *testing.T) {
	if g := releasename.Parse("Pink Floyd The Wall 1979 CD-Rip", releasename.Hints{Music: true}).Group.Value; g != "" {
		t.Fatalf("group %q", g)
	}
}

func TestHTMLCodesInShowAndMovieNames(t *testing.T) {
	p := releasename.Parse("Am&eacute;lie.2001.1080p.BluRay.x264-GRP", releasename.Hints{})
	if p.Title.Value != "Amélie" {
		t.Fatalf("title %q", p.Title.Value)
	}
}

func TestDottedDiscography(t *testing.T) {
	for _, name := range []string{"AC.DC.Discography.1975-2014.FLAC-GRP", "AC.DC.Discography.FLAC", "AC.DC.Discography.1975-2014.MP3.320-GRP",
		"AC DC (1975-2014) Discography FLAC", "AC DC 1975-2014 Lossless Discography", "AC DC (Rock) Discography FLAC", "AC DC 24bit Vinyl Discography", "AC DC Official Discography MP3", "AC.DC.Complete.Discography.1975-2014.FLAC-GRP"} {
		p := releasename.Parse(name, releasename.Hints{Music: true})
		m := MatchRelease(p, []TitleRef{{ID: 1, Kind: "artist", Name: "AC/DC"}})
		if p.Kind.Value != releasename.KindDiscography || m.Title == nil {
			t.Errorf("%s: kind %s, matched %+v", name, p.Kind.Value, m)
		}
	}
}

// The tags of a dotted name are read whatever hyphens its artist has.
func TestTagsOfDottedNames(t *testing.T) {
	for _, name := range []string{"Blink-182.Enema.of.the.State.Deluxe.Edition.1999.CD.FLAC-GRP", "Blink-182 Enema of the State Deluxe Edition 1999 CD FLAC-GRP",
		"ACDC.Rock.or.Bust.Deluxe.Edition.2014.CD-Rip.FLAC-GRP"} {
		p := releasename.Parse(name, releasename.Hints{Music: true})
		if m := p.Music; m.Format != "flac" || m.Source != "cd" || !hasEdition(m, "deluxe") || p.Year.Value == 0 || p.Group.Value != "GRP" {
			t.Errorf("%s: %+v, year %d, group %q", name, m, p.Year.Value, p.Group.Value)
		}
	}
}

// With two albums that fit, the longer name is the one meant.
func TestLongerAlbumNameWins(t *testing.T) {
	p := releasename.Parse("Artist.Live.2010.2011.FLAC-GRP", releasename.Hints{Music: true})
	a, _, why := MatchAlbum(p, "Artist", []AlbumRef{{PartID: 1, Name: "Live"}, {PartID: 2, Name: "Live 2010"}})
	if a == nil || a.PartID != 2 {
		t.Fatalf("%+v %s", a, why)
	}
}

// An album and its title track's single share a name, often a year too ("Rock
// or Bust"): a name that does not say single or EP means the album.
func TestAlbumAndSingleOfTheSameName(t *testing.T) {
	single := AlbumRef{PartID: 1, Name: "Rock or Bust", Year: 2014, Type: "single"}
	album := AlbumRef{PartID: 2, Name: "Rock or Bust", Year: 2014, Type: "album"}
	twin := AlbumRef{PartID: 3, Name: "Rock or Bust", Year: 2014, Type: "album"}
	live := AlbumRef{PartID: 4, Name: "Rock or Bust", Year: 2014, Type: "album", Variant: "live"}
	oldEP := AlbumRef{PartID: 5, Name: "Rock or Bust", Year: 1979, Type: "ep"}
	later := AlbumRef{PartID: 6, Name: "Rock or Bust", Year: 2020, Type: "album"}
	for _, c := range []struct {
		name   string
		albums []AlbumRef
		want   int64 // 0: refused
	}{
		{"AC/DC - Rock or Bust (2014) [FLAC]", []AlbumRef{single, album}, 2},
		{"ACDC.Rock.or.Bust.2014.FLAC[16bit.44.1kHz]-RmKv", []AlbumRef{single, album}, 2},
		{"ACDC.Rock.or.Bust.FLAC-GRP", []AlbumRef{single, album}, 2},
		{"AC/DC - Rock or Bust (2015) [FLAC]", []AlbumRef{single, album}, 2},
		{"AC/DC - Rock or Bust (2024 Remaster) [FLAC]", []AlbumRef{single, album}, 2},
		{"AC/DC - Rock or Bust (Single) (2014) [FLAC]", []AlbumRef{album, single}, 1},
		{"ACDC-Rock_or_Bust-(Single)-WEB-FLAC-2014-GRP", []AlbumRef{album, single}, 1},
		{"ACDC-Rock_or_Bust-(CDS)-FLAC-2014-GRP", []AlbumRef{album, single}, 1},
		{"AC/DC - Rock or Bust (2014) [2 CDs] [FLAC]", []AlbumRef{single, album}, 2},
		{"ACDC.Rock.or.Bust.2014.2CDs.FLAC-GRP", []AlbumRef{single, album}, 2},
		{"ACDC.Rock.or.Bust.2014.CDS.FLAC-GRP", []AlbumRef{album, single}, 1},
		{"ACDC-Rock_or_Bust-2014-CDS-FLAC-GRP", []AlbumRef{album, single}, 1},
		{"AC/DC - Rock or Bust 2014 CDS FLAC", []AlbumRef{album, single}, 1},
		// The year still decides first.
		{"AC/DC - Rock or Bust (1979) [FLAC]", []AlbumRef{album, oldEP}, 5},
		// The album listed twice with nothing to tell the two apart: the first.
		{"AC/DC - Rock or Bust (2014) [FLAC]", []AlbumRef{twin, album, single}, 3},
		{"ACDC.Rock.or.Bust.FLAC-GRP", []AlbumRef{twin, album, single}, 3},
		{"AC/DC - Rock or Bust (2014) [FLAC]", []AlbumRef{album, live}, 0},
		{"AC/DC - Rock or Bust [FLAC]", []AlbumRef{album, later}, 0},
	} {
		a, _, why := MatchAlbum(releasename.Parse(c.name, releasename.Hints{Music: true}), "AC/DC", c.albums)
		got := int64(0)
		if a != nil {
			got = a.PartID
		}
		if got != c.want {
			t.Errorf("%s: album %d, want %d (%s)", c.name, got, c.want, why)
		}
	}
}

// Of "Tubular Bells" and "Tubular Bells 2003", two years name the second.
func TestAlbumNameEndingInAYear(t *testing.T) {
	albums := []AlbumRef{{PartID: 1, Name: "Tubular Bells", Year: 1973}, {PartID: 2, Name: "Tubular Bells 2003", Year: 2003}}
	for _, name := range []string{"Mike Oldfield - Tubular Bells 2003.2003.MP3.[320kbps]-EICHBAUM", "Mike.Oldfield.Tubular.Bells.2003.2003.MP3.320-GRP",
		"Mike Oldfield - 2003 - Tubular Bells 2003 [FLAC]", "(Rock) [CD] Mike Oldfield - Tubular Bells 2003 - 2003, FLAC (image+.cue), lossless", "Mike Oldfield Tubular Bells 2003 Hi-Res 2003 FLAC"} {
		a, _, why := MatchAlbum(releasename.Parse(name, releasename.Hints{Music: true}), "Mike Oldfield", albums)
		if a == nil || a.PartID != 2 {
			t.Errorf("%s: %+v %s", name, a, why)
		}
	}
}

// An album and a new recording of it with a longer name.
func TestLongerNameOfARerecording(t *testing.T) {
	albums := []AlbumRef{{PartID: 1, Name: "Red", Year: 2012, Type: "album"}, {PartID: 2, Name: "Red (Taylor’s Version)", Year: 2021, Type: "album"}}
	for name, want := range map[string]int64{
		"(Pop) [WEB] Taylor Swift - Red (Taylor's Version) - 2021, FLAC (tracks), lossless": 2,
		"Taylor Swift - Red (Taylor's Version) (2021) [FLAC]":                               2,
		"Taylor.Swift.Red.Taylors.Version.2021.FLAC-GRP":                                    2,
		"(Pop) [CD] Taylor Swift - Red - 2012, FLAC (tracks), lossless":                     1,
		"Taylor.Swift.Red.2012.FLAC-GRP":                                                    1,
	} {
		a, _, why := MatchAlbum(releasename.Parse(name, releasename.Hints{Music: true}), "Taylor Swift", albums)
		if a == nil || a.PartID != want {
			t.Errorf("%s: %+v %s", name, a, why)
		}
	}
}

// Releases write "VA" for Various Artists; the album is still checked.
func TestVariousArtistsWrittenShort(t *testing.T) {
	lib := []TitleRef{{ID: 1, Kind: "artist", Name: "Various Artists"}, {ID: 2, Kind: "artist", Name: "Some Band"}}
	albums := []AlbumRef{{PartID: 1, Name: "Low Tide", Year: 2020}, {PartID: 2, Name: "Low Tide Vol. 2", Year: 2021}}
	for _, c := range []struct {
		name          string
		artist, album int64
	}{
		{"Various Artists - Low Tide (2020) [FLAC]", 1, 1},
		{"VA - Low Tide (2020) [FLAC]", 1, 1},
		{"V.A. - Low Tide (2020) [FLAC]", 1, 1},
		{"V/A - Low Tide (2020) [FLAC]", 1, 1},
		{"Various - Low Tide (2020) [FLAC]", 1, 1},
		{"VA-Low_Tide-WEB-2020-GRP", 1, 1},
		{"VA-Low_Tide_Vol._2-WEB-2021-GRP", 1, 2},
		{"VA Low Tide 2020 FLAC", 1, 1},
		{"VA - Other Thing (2020) [FLAC]", 1, 0},
		{"Some Band - Low Tide (2020) [FLAC]", 2, 0},
		{"Vader - Low Tide (2020) [FLAC]", 0, 0},
		{"VA - Discography (1990-2020) [FLAC]", 0, 0},
	} {
		p := releasename.Parse(c.name, releasename.Hints{Music: true})
		m := MatchTitle(p, lib)
		var artist, album int64
		if m.Title != nil {
			artist = m.Title.ID
		}
		if artist == 1 {
			if a, _, _ := MatchAlbum(p, m.Title.Name, albums); a != nil {
				album = a.PartID
			}
		}
		if artist != c.artist || album != c.album {
			t.Errorf("%s: artist %d, album %d; want %d, %d", c.name, artist, album, c.artist, c.album)
		}
	}
	// An artist really called so comes first.
	va := append(lib, TitleRef{ID: 3, Kind: "artist", Name: "VA"})
	if m := MatchTitle(releasename.Parse("VA - Low Tide (2020) [FLAC]", releasename.Hints{Music: true}), va); m.Title == nil || m.Title.ID != 3 {
		t.Errorf("an artist called VA: %+v", m)
	}
}
