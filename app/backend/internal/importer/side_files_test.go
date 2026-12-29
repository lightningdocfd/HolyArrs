package importer

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func targetsOf(sf []sideFile) string {
	var out []string
	for _, f := range sf {
		out = append(out, filepath.Base(f.target))
	}
	return strings.Join(out, ",")
}

func TestSideFilesNameRule(t *testing.T) {
	dir := "/dl/Movie.2020.1080p"
	video := dir + "/Movie.2020.1080p.mkv"
	got := sideFilesFor(video, "/lib/Movie (2020)/Movie (2020).mkv", []string{
		dir + "/Movie.2020.1080p.eng.srt", dir + "/Movie.2020.1080p.fr.forced.srt", dir + "/Other.srt", dir + "/Movie.2020.1080p.nfo",
	}, false, false, []string{"srt"})
	if targetsOf(got) != "Movie (2020).en.srt,Movie (2020).fr.forced.srt" {
		t.Fatalf("got %s", targetsOf(got))
	}
}

func TestSideFilesEpisodeRuleAndLanguageOnlyPack(t *testing.T) {
	dir := "/dl/Show.S01.1080p"
	video := dir + "/Show.S01E02.1080p.mkv"
	cands := []string{dir + "/Show.S01E02.English.srt", dir + "/Show.S01E03.English.srt", dir + "/English.srt"}
	got := sideFilesFor(video, "/lib/Show/Season 01/Show - S01E02.mkv", cands, false, true, []string{"srt"})
	if targetsOf(got) != "Show - S01E02.en.srt" {
		t.Fatalf("got %s", targetsOf(got))
	}
}

func TestSideFilesSingleVideoAndSubsFolder(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"Movie.mkv", "Sample/movie-sample.mkv", "Subs/2_English.srt", "Subs/3_English.srt", "Subs/4_French.srt", "readme.txt"} {
		p := filepath.Join(dir, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(f), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cands, real, all := sideCandidates(dir, nil)
	if real != 1 || all != 1 {
		t.Fatalf("videos %d of %d", real, all) // the Sample folder is not walked
	}
	got := sideFilesFor(filepath.Join(dir, "Movie.mkv"), "/lib/M/M.mkv", cands, true, false, []string{"srt"})
	if targetsOf(got) != "M.en.srt,M.en.1.srt,M.fr.srt" {
		t.Fatalf("got %s", targetsOf(got))
	}
	// Without the single-video rule, names that do not match are not taken.
	if got := sideFilesFor(filepath.Join(dir, "Movie.mkv"), "/lib/M/M.mkv", cands, false, false, []string{"srt"}); len(got) != 0 {
		t.Fatalf("got %s", targetsOf(got))
	}
}

// "Be", "Lo", "Sun" or "So" in a name are words, not Belarusian, Lao, Sundanese or Somali (#2954 to #2958).
func TestSideFilesTitleWordIsNoLanguage(t *testing.T) {
	for _, c := range [][3]string{
		{"How.to.Be.Single.2016.1080p.mkv", "How.to.Be.Single.2016.eng.srt", "M.en.srt"},
		{"How.to.Be.Single.2016.1080p.mkv", "How.to.Be.Single.2016.srt", "M.srt"},
		{"Mt. Example (2020) 1080p.mkv", "mt example 2020 french forced.srt", "M.fr.forced.srt"},
		{"Movie.2016.1080p.mkv", "Movie.2016.be.srt", "M.be.srt"},
		{"How.to.Be.Single.2016.mkv", "How.to.Be.Single.2016.be.srt", "M.be.srt"},
		{"Movie.2016.mkv", "2_mt.srt", "M.mt.srt"},
		{"Lo.Example.2012.1080p.mkv", "Lo.Example.2012.es.srt", "M.es.srt"},
		{"Kir.Royal.S01.1080p.mkv", "Kir.Royal.S01.de.srt", "M.de.srt"},
		{"Movie.2016.1080p.mkv", "Movie.2016.lo.srt", "M.lo.srt"},
		{"Movie.2016.1080p.mkv", "3_kir.srt", "M.ky.srt"},
		{"The.Impossible.2012.1080p.mkv", "Lo.imposible.2012.es.srt", "M.es.srt"},
		{"Movie.2016.1080p.mkv", "[TG] Movie.2016.eng.srt", "M.en.srt"},
		{"Lo-Fi.2023.1080p.mkv", "Lo-Fi.2023.en.srt", "M.en.srt"},
		{"Lo-Fi.2023.1080p.mkv", "Lo-Fi.2023.srt", "M.srt"},
		{"EO.2022.1080p.mkv", "EO.2022.eng.srt", "M.en.srt"},
		{"Movie.2020.KU.1080p.mkv", "2_ku.srt", "M.ku.srt"},
		{"Movie.2016.1080p.mkv", "[TG] Movie.2016.srt", "M.srt"},
		{"The.Impossible.2012.mkv", "Lo.imposible.2012.srt", "M.srt"},
		{"Movie.2016.1080p.mkv", "Movie.2016.1080p.lo.forced.srt", "M.lo.forced.srt"},
		{"Movie.2020.EO.mkv", "2_eo.srt", "M.eo.srt"},
		{"Movie.2016.mkv", "Movie.2016.lo-LA.srt", "M.lo.srt"},
		{"Movie.2016.mkv", "Movie.2016.so-SO.srt", "M.so.srt"},
		{"Movie.2016.1080p.mkv", "Movie.2016.mt_MT.srt", "M.mt.srt"},
		{"3f9a1c.mkv", "So-Called.Example.srt", "M.srt"},
		{"As.Good.as.It.Gets.1997.1080p.mkv", "As.Good.as.It.Gets.1997.en.srt", "M.en.srt"},
		{"As.Good.as.It.Gets.1997.1080p.mkv", "As.Good.as.It.Gets.1997.srt", "M.srt"},
		{"As.Good.as.It.Gets.1997.1080p.mkv", "As.Good.as.It.Gets.1997.as.srt", "M.as.srt"},
		{"3f9a1c.mkv", "As.Good.as.It.Gets.1997.en.srt", "M.en.srt"},
		{"3f9a1c.mkv", "Do.or.Die.srt", "M.srt"},
		{"3f9a1c.mkv", "Empire.of.the.Sun.srt", "M.srt"},
		{"3f9a1c.mkv", "Rising.Sun.1993.french.srt", "M.fr.srt"},
		{"Or.2004.1080p.mkv", "or.srt", "M.srt"},
		{"3f9a1c.mkv", "As-Is.2019.en.srt", "M.en.srt"},
		{"Show.S01E05.mkv", "Show.S01E05.As.You.Were.en.srt", "M.en.srt"},
		{"Show.S01E05.mkv", "Show.S01E05.Do.or.Die.srt", "M.srt"},
		{"Show.S01E05.mkv", "Show.S01E05.or.forced.srt", "M.or.forced.srt"},
		{"Movie.mkv", "Movie.as.srt", "M.as.srt"},
		{"3f9a1c.mkv", "K\u0131rm\u0131z\u0131.Su.srt", "M.srt"},
		{"3f9a1c.mkv", "As-Is.srt", "M.srt"},
		{"Movie.2016.1080p.mkv", "Movie.2016.or.forced.srt", "M.or.forced.srt"},
		{"Movie.2016.1080p.mkv", "Movie.2016.1080p.as.srt", "M.as.srt"},
		{"Movie.2016.1080p.mkv", "2_sun.srt", "M.su.srt"},
		{"Movie.2016.1080p.mkv", "asm.srt", "M.as.srt"},
		{"Movie.2016.1080p.mkv", "Movie.2016.ceb.srt", "M.ceb.srt"},
		{"The.Hat.2016.1080p.mkv", "The.Hat.2016.eng.srt", "M.en.srt"},
		{"The.Hat.2016.1080p.mkv", "The.Hat.2016.srt", "M.srt"},
		{"The.Hat.2016.1080p.mkv", "The.Hat.2016.1080p.hat.srt", "M.ht.srt"},
		{"3f9a1c.mkv", "The.Hat.srt", "M.srt"},
		{"3f9a1c.mkv", "The.Hat.2016.en.srt", "M.en.srt"},
		{"3f9a1c.mkv", "The.Haitian.2016.en.srt", "M.en.srt"},
		{"3f9a1c.mkv", "Show.S01E05.Hat-Trick.en.srt", "M.en.srt"},
		{"3f9a1c.mkv", "Show.S01E05.Dad's.Hat.srt", "M.srt"},
		{"3f9a1c.mkv", "Hat-Trick.srt", "M.srt"},
		{"3f9a1c.mkv", "gd-movie-1080p.srt", "M.srt"},
		{"3f9a1c.mkv", "2_hat.srt", "M.ht.srt"},
		{"3f9a1c.mkv", "Haitian Creole [SDH].srt", "M.ht.hi.srt"},
		{"3f9a1c.mkv", "2_sd_forced.srt", "M.sd.forced.srt"},
		{"3f9a1c.mkv", "3_ckb.srt", "M.ckb.srt"},
		{"Movie.2016.480p.mkv", "Movie.2016.SD.srt", "M.srt"},
		{"Movie.2016.480p.mkv", "Movie.2016.480p.SD.x264.srt", "M.srt"},
		{"Movie.2016.480p.mkv", "Movie.2016.SD.fr.srt", "M.fr.srt"},
		{"Movie.2016.480p.mkv", "Movie.2016.SD-GRP.en.srt", "M.en.srt"},
		{"Movie.2016.480p.mkv", "Movie.2016.snd.srt", "M.sd.srt"},
		{"Movie.2016.mkv", "Movie.2016.SD.en.srt", "M.en.srt"},
		{"Movie.2016.mkv", "Movie.2016.MG.en.srt", "M.en.srt"},
		{"Movie.2016.mkv", "Movie.2016.gd.srt", "M.gd.srt"},
		{"Movie.2016.1080p.mkv", "Movie.2016.1080p.ht.1.srt", "M.ht.srt"},
		{"Movie.2016.1080p.mkv", "Movie.2016.1080p.ht_HT.srt", "M.ht.srt"},
		{"Movie.2016.1080p.mkv", "Movie.2016.1080p.sd_PK.forced.srt", "M.sd.forced.srt"},
		{"Movie.2016.1080p.mkv", "Movie.2016.1080p.sd_IN.srt", "M.sd.srt"}, // "in" is also an old code of Indonesian
		{"Movie.2016.1080p.mkv", "Movie.2016.1080p.mg.default.srt", "M.mg.srt"},
		{"Movie.2016.1080p.mkv", "Movie.2016.ht.srt", "M.srt"}, // not the video's whole name: could be a group
		{"3f9a1c.mkv", "Hat.2016.srt", "M.srt"},
		{"Movie.2016.1080p-MG.mkv", "Movie.2016.1080p-MG.srt", "M.srt"},
		{"Movie.2016.1080p-MG.mkv", "Movie 2016 1080p MG.srt", "M.srt"},
		{"Movie.2016.1080p.mkv", "Movie.2016.1080p.WEB-DL.H.264.MG.srt", "M.srt"},
		{"So.I.Married.an.Example.1993.1080p.mkv", "So.I.Married.an.Example.1993.srt", "M.srt"},
		{"So.I.Married.an.Example.1993.1080p.mkv", "So.I.Married.an.Example.1993.en.srt", "M.en.srt"},
		{"So.I.Married.an.Example.1993.1080p.mkv", "So.I.Married.an.Example.1993.som.srt", "M.so.srt"},
		{"a1b2c3.mkv", "So.I.Married.an.Example.1993.en.srt", "M.en.srt"},
		{"a1b2c3.mkv", "Ha.Ha.Example.1993.srt", "M.srt"},
		{"a1b2c3.mkv", "Yo-Yo.Example.fr.srt", "M.fr.srt"},
		{"Yo-Yo.1993.mkv", "yo-yo.srt", "M.srt"},
		{"Yor.Example.1983.mkv", "Yor.Example.1983.fr.srt", "M.fr.srt"},
		{"Man.som.exempel.2009.mkv", "Man.som.exempel.2009.sv.srt", "M.sv.srt"},
		{"Movie.2016.mkv", "Movie.2016.so.srt", "M.so.srt"},
		{"Movie.2016.mkv", "Movie.2016.so.forced.srt", "M.so.forced.srt"},
		{"Movie.2016.1080p.mkv", "Movie.2016.yo.1.srt", "M.yo.srt"},
		{"Movie.mkv", "Movie.so.1.srt", "M.so.srt"},
		{"Movie.2016.1080p.mkv", "2_som.srt", "M.so.srt"},
		{"Movie.2016.1080p.mkv", "4_ha.sdh.srt", "M.ha.hi.srt"},
		{"The.Somali.Captain.2013.1080p.mkv", "The.Somali.Captain.2013.en.srt", "M.en.srt"},
		{"The.Somali.Captain.2013.1080p.mkv", "The.Somali.Captain.2013.srt", "M.srt"},
		{"Movie.2016.1080p.mkv", "2_Somali.srt", "M.so.srt"},
		{"So.Example.1993.1080p.mkv", "So.Example.1993.so.srt", "M.so.srt"},
		{"Artist - So (1986) 1080p.mkv", "Artist - So.srt", "M.srt"},
		{"a1b2c3.mkv", "Artist - So.srt", "M.srt"},
		{"Movie.2016.mkv", "Movie.2016.ha-NG.srt", "M.ha.srt"},
		{"Movie.2016.mkv", "Movie.2016.so.default.srt", "M.so.srt"},
		{"Movie.Name.2016.1080p.mkv", "Movie.Name.be.srt", "M.be.srt"},
		{"Movie.Name.2016.1080p.mkv", "Movie.Name.2016.BluRay.be.srt", "M.be.srt"},
		{"Movie.Name.2016.1080p.mkv", "Movie.Name.2016.WEB-DL.mt.srt", "M.mt.srt"},
		{"Movie.Name.2016.1080p.mkv", "Movie.Name.2016.1080p.BluRay.x264.GRP.eo.forced.srt", "M.eo.forced.srt"},
		{"Movie.Name.2016.1080p.mkv", "Movie.Name.lo.srt", "M.lo.srt"},
		{"Movie.Name.2016.1080p.mkv", "Movie.Name.2016.1080p.BluRay-GRP.be.srt", "M.be.srt"},
		{"Movie.Name.2016.mkv", "Movie.Name.2016.WEB.be.srt", "M.be.srt"},
		{"Movie.Name.2016.mkv", "Movie.Name.2016.YTS.be.srt", "M.be.srt"},
		{"Movie.Name.2016.mkv", "Movie.Name.2016.EXTENDED.eo.srt", "M.eo.srt"},
		{"Movie.Name.2016.mkv", "Movie.Name.2016.Directors.Cut.mt.srt", "M.mt.srt"},
		{"Show.S01E05.mkv", "Show.S01E05.Born.to.Be.srt", "M.srt"},
		{"3f9a1c.mkv", "1917.Born.to.Be.srt", "M.srt"},
		{"Movie.Name.2016.1080p.mkv", "subtitle_be.srt", "M.be.srt"},
		{"Movie.Name.2016.1080p.mkv", "sub.eo.srt", "M.eo.srt"},
		{"Movie.Name.2016.1080p.mkv", "Movie.Name.2016.1080p.be.full.srt", "M.be.srt"},
		{"Movie.Name.2016.1080p.mkv", "02_be_full.srt", "M.be.srt"},
		{"Movie.Name.2016.1080p.mkv", "Movie.Name.2016.be.signs.srt", "M.be.srt"},
		{"Movie.Name.2016.1080p.mkv", "Movie.Name.2016.som.Somali.srt", "M.so.srt"},
		{"Born.to.Be.1970.1080p.mkv", "Born.to.Be.srt", "M.srt"},
		{"3f9a1c.mkv", "Born.to.Be.srt", "M.srt"},
		{"3f9a1c.mkv", "Show.2016.S01E05.Born.to.Be.srt", "M.srt"},
		{"Born.to.Be.1970.1080p.mkv", "Born.to.Be.be.srt", "M.be.srt"},
		{"How.to.Be.Single.2016.1080p.mkv", "How.to.Be.srt", "M.srt"},
		{"Movie.Name.2016.1080p.mkv", "Movie.Name.Extended.be-BY.srt", "M.be.srt"},
		{"Be-By.2016.1080p.mkv", "be-by.srt", "M.srt"},
		{"3f9a1c.mkv", "Just.So-So.srt", "M.srt"},
		{"3f9a1c.mkv", "Lo-Fi.srt", "M.srt"},
		{"Mo.Money.1992.1080p.mkv", "Mo.Money.eng.srt", "M.en.srt"}, // "mo" and "mol" are also old codes of Romanian (#2862)
		{"Mo.Money.1992.1080p.mkv", "Mo.Money.srt", "M.srt"},
		{"Mo.Money.1992.1080p.mkv", "Mo.Money.mo.srt", "M.ro.srt"},
		{"3f9a1c.mkv", "Little.Mo.srt", "M.srt"},
		{"Moldovan.Job.2010.mkv", "Moldovan.Job.eng.srt", "M.en.srt"},
		{"Movie.2001.1080p.mkv", "Movie.2001.mol.srt", "M.ro.srt"},
		{"Movie.2001.1080p.mkv", "Movie.2001.mo_MD.forced.srt", "M.ro.forced.srt"},
		{"Movie.2001.1080p.mkv", "2_Moldavian.srt", "M.ro.srt"},
	} {
		if got := targetsOf(sideFilesFor("/d/"+c[0], "/lib/M/M.mkv", []string{"/d/" + c[1]}, true, false, []string{"srt"})); got != c[2] {
			t.Errorf("%s beside %s: got %s, want %s", c[1], c[0], got, c[2])
		}
	}
	for _, c := range [][2]string{{"Show.S01E02.So.Long.en.srt", "M.en.srt"}, {"Show.S01E02.So.Long.srt", "M.srt"}, {"Show.S01E02.Den.som.vet.sv.srt", "M.sv.srt"}, {"Show.S01E02.som.srt", "M.so.srt"}, {"Show.S01E02.Yo-Yo.srt", "M.srt"}, {"Show.S01E02.Title.be-BY.srt", "M.be.srt"}, {"Show - S01E02 - So.srt", "M.srt"}, {"Show - S01E02.so.srt", "M.so.srt"}, {"Mo.S01E02.eng.srt", "M.en.srt"}, {"Mo.S01E02.ara.forced.srt", "M.ar.forced.srt"}, {"Mo.S01E02.srt", "M.srt"}, {"Mo.S01E02.mo.srt", "M.ro.srt"}} {
		if got := targetsOf(sideFilesFor("/d/Show.S01E02.1080p.mkv", "/lib/M/M.mkv", []string{"/d/" + c[0]}, false, true, []string{"srt"})); got != c[1] {
			t.Errorf("%s: got %s, want %s", c[0], got, c[1])
		}
	}
}

// Common languages are title words too ("It", "No", "My"), and a region, a
// site or "Latin" after the language is not another language.
func TestSideFilesTitleIsNoCommonLanguage(t *testing.T) {
	if languageOf("it") != "it" || languageOf("Burmese") != "my" {
		t.Fatal("not the real language list")
	}
	for _, c := range [][3]string{
		{"It.2017.1080p.mkv", "It.2017.eng.srt", "M.en.srt"},
		{"No.Time.to.Die.2021.1080p.mkv", "No.Time.to.Die.eng.srt", "M.en.srt"},
		{"My.Movie.2020.1080p.mkv", "My.Movie.eng.srt", "M.en.srt"},
		{"3f9a1c.mkv", "It.2017.eng.srt", "M.en.srt"},
		{"3f9a1c.mkv", "No.Time.to.Die.eng.srt", "M.en.srt"},
		{"3f9a1c.mkv", "My.Movie.en.srt", "M.en.srt"},
		{"3f9a1c.mkv", "My.Movie.en.forced.srt", "M.en.forced.srt"},
		{"3f9a1c.mkv", "It.2017.srt", "M.srt"},
		{"It.2017.1080p.mkv", "It.en.srt", "M.en.srt"},
		{"It.2017.1080p.mkv", "It.2017.it.srt", "M.it.srt"},
		{"It.2017.1080p.mkv", "2_it.srt", "M.it.srt"},
		{"It.2017.1080p.mkv", "it.srt", "M.it.srt"},
		{"It.2017.1080p.mkv", "it.forced.srt", "M.it.forced.srt"},
		{"My.Movie.2020.1080p.mkv", "My.Movie.srt", "M.srt"},
		{"My.Movie.2020.1080p.mkv", "My.Movie.my.srt", "M.my.srt"},
		{"No.So.Bad.2020.1080p.mkv", "No.So.eng.srt", "M.en.srt"},
		{"The.French.Dispatch.2021.1080p.mkv", "The.French.Dispatch.2021.en.srt", "M.en.srt"},
		{"The.French.Dispatch.2021.1080p.mkv", "The.French.Dispatch.srt", "M.srt"},
		{"French.Dispatch.2021.1080p.mkv", "French.forced.srt", "M.fr.forced.srt"},
		{"3f9a1c.mkv", "As.Good.as.It.Gets.1997.srt", "M.srt"},
		{"Movie.2016.1080p.mkv", "2_English_Track.srt", "M.en.srt"},
		{"Movie.2016.1080p.mkv", "Movie.2016.fr.GRP.srt", "M.fr.srt"},
		{"Movie.FRENCH.DVDRip.x264.mkv", "Movie.FRENCH.DVDRip.srt", "M.fr.srt"},
		{"Movie.2016.1080p.mkv", "Movie.2016.pt_BR.srt", "M.pt.srt"},
		{"Movie.2016.1080p.mkv", "Movie.2016.fr_CA.srt", "M.fr.srt"},
		{"Movie.2016.1080p.mkv", "Movie.2016.English.YTS.LT.srt", "M.en.srt"},
		{"Movie.2016.1080p.mkv", "Movie.2016.en.from.my.site.srt", "M.en.srt"},
		{"Movie.2016.1080p.mkv", "Spanish (Latin American).srt", "M.es.srt"},
		{"3f9a1c.mkv", "My.Show.S01E05.srt", "M.srt"},
		{"3f9a1c.mkv", "Show.S01E05.No.Way.eng.srt", "M.en.srt"},
	} {
		if got := targetsOf(sideFilesFor("/d/"+c[0], "/lib/M/M.mkv", []string{"/d/Subs/" + c[1]}, true, false, []string{"srt"})); got != c[2] {
			t.Errorf("%s beside %s: got %s, want %s", c[1], c[0], got, c[2])
		}
	}
}

func sideStore(t *testing.T) *database.Store {
	t.Helper()
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestSideFilesSettings(t *testing.T) {
	ctx := context.Background()
	s := sideStore(t)
	if got := ReadSideFiles(ctx, s.Read()); got.On || strings.Join(got.Types, ",") != "srt" {
		t.Fatalf("default %+v", got)
	}
	if _, err := SaveSideFiles(ctx, s, SideFiles{On: true, Types: []string{"SRT", ".ass", "srt"}}, domain.System); err != nil {
		t.Fatal(err)
	}
	if got := ReadSideFiles(ctx, s.Read()); !got.On || strings.Join(got.Types, ",") != "srt,ass" {
		t.Fatalf("saved %+v", got)
	}
	for _, bad := range [][]string{{}, {"mkv"}, {"s/rt"}, {"toolongtype"}} {
		if _, err := SaveSideFiles(ctx, s, SideFiles{Types: bad}, domain.System); !errors.Is(err, ErrSideFileTypes) {
			t.Fatalf("%v: %v", bad, err)
		}
	}
}

// Placing: off does nothing; on links or copies each side file beside its
// video and never replaces a file already in the Library.
func TestPlaceSideFiles(t *testing.T) {
	ctx := context.Background()
	s := sideStore(t)
	dl, lib := t.TempDir(), t.TempDir()
	video := filepath.Join(dl, "Movie.2020.mkv")
	for _, f := range []string{video, filepath.Join(dl, "Movie.2020.en.srt"), filepath.Join(dl, "Movie.2020.fr.srt")} {
		if err := os.WriteFile(f, []byte(filepath.Base(f)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	target := filepath.Join(lib, "Movie (2020).mkv")
	if err := os.WriteFile(target, []byte("video"), 0o644); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(lib, "Movie (2020).fr.srt")
	if err := os.WriteFile(keep, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	copied := 0
	im := &Importer{Store: s, Ops: Ops{Link: func(string, string) error { return errors.New("another disk") }, Copy: func(src, dst string) error {
		copied++
		return copyFile(src, dst)
	}}}
	plan := []mediafiles.PlanStep{{SourceFile: video, TargetPath: target, Method: "hardlink"}}
	res := []mediafiles.PlaceResult{{SourceFile: video, Outcome: "placed", PlacedBy: "copy"}}
	im.placeSideFiles(ctx, dl, plan, res, false, nil)
	if _, err := os.Stat(filepath.Join(lib, "Movie (2020).en.srt")); err == nil {
		t.Fatal("placed while off")
	}
	if _, err := SaveSideFiles(ctx, s, SideFiles{On: true, Types: []string{"srt"}}, domain.System); err != nil {
		t.Fatal(err)
	}
	im.placeSideFiles(ctx, dl, plan, res, false, nil)
	if b, err := os.ReadFile(filepath.Join(lib, "Movie (2020).en.srt")); err != nil || string(b) != "Movie.2020.en.srt" {
		t.Fatalf("en %q %v", b, err)
	}
	if b, _ := os.ReadFile(keep); string(b) != "mine" {
		t.Fatalf("the Library file was replaced: %q", b)
	}
	if copied != 1 {
		t.Fatalf("copied %d", copied)
	}
	// On the same disk it is linked.
	linked := 0
	im.Ops = Ops{Link: func(a, b string) error { linked++; return os.Link(a, b) }}
	_ = os.Remove(filepath.Join(lib, "Movie (2020).en.srt"))
	im.placeSideFiles(ctx, dl, plan, res, false, nil)
	if linked != 1 {
		t.Fatalf("linked %d", linked)
	}
}

// #1615: subtitles named after "x" still go with "x.mkv.ts" in a pack.
func TestSideFilesInnerExtension1615(t *testing.T) {
	dir := "/dl/Movie.2020"
	got := sideFilesFor(dir+"/Movie.2020.mkv.ts", "/lib/Movie (2020)/Movie (2020).mkv", []string{
		dir + "/Movie.2020.en.srt", dir + "/Movie.2020.mkv.fr.srt", dir + "/Other.srt",
	}, false, false, []string{"srt"})
	if targetsOf(got) != "Movie (2020).en.srt,Movie (2020).fr.srt" {
		t.Fatalf("got %s", targetsOf(got))
	}
}
