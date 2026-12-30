package mediafiles

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// NameFits must answer as MatchTitle does with that one Title.
func TestNameFitsAsMatchTitle(t *testing.T) {
	lib := []TitleRef{
		{Name: "Dune: Part Two", Year: 2024, Aliases: []string{"Dune Part 2"}},
		{Name: "Dune", Year: 2021}, {Name: "The Beast", Year: 2023}, {Name: "Beast", Year: 2022},
		{Name: "Bø", Year: 2010}, {Name: "Boe", Year: 2011}, {Name: "[REC]", Year: 2007}, {Name: "ER", Year: 1994},
		{Name: "Rocky II", Year: 1979}, {Name: "S.W.A.T.", Year: 2017}, {Name: "Law & Order", Year: 1990},
		{Name: "Streghe", Year: 1998, Aliases: []string{"Charmed"}}, {Name: "Ichi the Killer", Year: 2001, Aliases: []string{"Koroshiya 1"}},
		{Name: "Kerberos: Panzer Cops", Year: 1991, Aliases: []string{"ケルベロス 地獄の番犬"}},
		{Name: "Ghost in the Shell Arise", Year: 2013}, {Name: "", Year: 0}, {Name: "???"}, {Name: "Dune Part Two", Year: 2024, Kind: "show"},
		{Name: "Dune Part Two", Kind: "artist"}, {Name: "Mononoke the Movie: The Phantom in the Rain", Year: 2024},
	}
	hits := 0
	for _, name := range []string{
		"Dune.Part.Two.1080p.BluRay.x264-GRP", "[G1] Dune Part Two [BD][1080p][x264]", "[G1] Dune Part Two MOVIE [BDrip]",
		"Dune.Part.Two.2024.1080p.WEB-DL", "Dune.2020.1080p", "Dune.1984.1080p", "Beast.1080p.WEB", "The.Beast.1080p.WEB",
		"Boe.1080p.WEB", "[REC].1080p.BluRay", "E.R.1080p", "Rocky.2.1080p.BluRay", "SWAT.1080p", "Law.amp.Order.1080p",
		"[ITA] Charmed Streghe 1080p", "Koroshiya 1 (Ichi the Killer) [BD 1080p]", "[Grp] Koroshiya 1 (Ichi the Killer) [BD][1080p]",
		"ケルベロス 地獄の番犬 Kerberos Panzer Cops (1991) [BD]", "ケルベロス 地獄の番犬 Panzer Cops (BD 1080p)", "Ghost in the Shell [Arise] [BD][1080p]",
		"Mononoke the Movie Phantom in the Rain 1080p", "Dune.Part.Two.S01E02.1080p", "Dune - Part Two (2024) [FLAC]", "", "[", "()", "[]()[", "1080p", "Дюна / Dune (BDRip 1080p)",
	} {
		for _, h := range []releasename.Hints{{}, {Show: true}, {Music: true}} {
			p := releasename.Parse(name, h)
			fits := NameFits(p)
			for _, o := range lib {
				want := MatchTitle(p, []TitleRef{o}).Title != nil
				if got := fits(o); got != want {
					t.Errorf("%q (%+v) and %q (%s): fits %v, MatchTitle %v", name, h, o.Name, o.Kind, got, want)
				}
				if want {
					hits++
				}
			}
		}
	}
	if hits < 30 {
		t.Fatalf("only %d pairs matched; the list no longer tests much", hits)
	}
}

// Asking about one more Title must not read the release name again: that made
// a search of a large library take a minute.
func TestNameFitsReadsTheNameOnce(t *testing.T) {
	p := releasename.Parse("[G1] Dune Part Two [BD][1080p][x264]", releasename.Hints{})
	fits, other := NameFits(p), TitleRef{Name: "Made Up Title 7", Aliases: []string{"Other Name 7"}}
	fits(other) // its name forms are kept from here on
	if n := testing.AllocsPerRun(100, func() { fits(other) }); n > 5 {
		t.Errorf("one more Title costs %v allocations, so the release name is read again", n)
	}
}
