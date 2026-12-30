package library

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

var seriesTMDB = &metadata.Static{Movies: []metadata.Movie{
	{Name: "The Hunger Games: Mockingjay - Part 1", Year: 2014, Runtime: 123, IDs: map[string]string{"tmdb": "131631"}, DigitalDate: d("2015-02-17")},
	{Name: "The Hunger Games: Mockingjay - Part 2", Year: 2015, Runtime: 137, IDs: map[string]string{"tmdb": "131634"}, DigitalDate: d("2016-03-08")},
	{Name: "Dune", Year: 2021, Runtime: 155, IDs: map[string]string{"tmdb": "438631"}, DigitalDate: d("2021-10-22")},
	{Name: "Dune: Part Two", Year: 2024, Runtime: 166, IDs: map[string]string{"tmdb": "693134"}, DigitalDate: d("2024-04-16")},
	{Name: "Heat", Year: 1995, Runtime: 170, IDs: map[string]string{"tmdb": "949"}, DigitalDate: d("1996-01-01")},
	{Name: "Alien", Year: 1979, Runtime: 117, IDs: map[string]string{"tmdb": "348"}, DigitalDate: d("1999-01-01")},
}}

func takeOver(t *testing.T, svc *Service, lf int64, folder, tmdb string) AdoptResult {
	t.Helper()
	res, err := svc.Adopt(context.Background(), lf, []AdoptChoice{{Folder: folder, TMDB: tmdb}}, domain.System)
	if err != nil || res[0].Error != "" {
		t.Fatalf("adopt %s: %+v %v", folder, res, err)
	}
	return res[0]
}

// Two films of a series are not the halves of one movie: each comes in with
// its own file, loose in the Library folder and in a folder of several movies.
func TestTakeOverTwoFilmsOfASeries(t *testing.T) {
	for _, c := range []struct {
		name, one, two   string
		tmdbOne, tmdbTwo string
		body             string
	}{
		{"part in the movie's name", "Mockingjay - Part 1.mp4", "Mockingjay - Part 2.mp4", "131631", "131634", "xxxx"},
		{"a longer cut", "Mockingjay - Part 1.mp4", "Mockingjay - Part 2.mp4", "131631", "131634", lasting(123 * 60 * 108 / 100)},
		{"only the second film is named a part", "Dune Part 1.mkv", "Dune Part 2.mkv", "438631", "693134", "xxxx"},
	} {
		for _, dir := range []string{"", "Collection/"} {
			t.Run(c.name+" "+dir, func(t *testing.T) {
				s := open(t)
				lf := addFolder(t, s)
				writeFile(t, filepath.Join(lf.Path, dir, c.one), c.body)
				writeFile(t, filepath.Join(lf.Path, dir, c.two), "x")
				if dir != "" {
					writeFile(t, filepath.Join(lf.Path, dir, "Heat (1995).mkv"), "x")
					writeFile(t, filepath.Join(lf.Path, dir, "Alien (1979).mkv"), "x")
				}
				svc := &Service{Store: s, Metadata: seriesTMDB, Now: func() time.Time { return now }}
				one, two := takeOver(t, svc, lf.ID, dir+c.one, c.tmdbOne), takeOver(t, svc, lf.ID, dir+c.two, c.tmdbTwo)
				if one.TitleID == two.TitleID || one.File != dir+c.one || two.File != dir+c.two {
					t.Fatalf("one %+v, two %+v", one, two)
				}
				if _, err := svc.Rescan(context.Background(), domain.System); err != nil {
					t.Fatal(err)
				}
				for id, want := range map[int64]string{one.TitleID: dir + c.one, two.TitleID: dir + c.two} {
					if got := linkedFiles(t, s, id); fmt.Sprint(got) != fmt.Sprint([]string{want}) {
						t.Fatalf("title %d linked %v, want %s", id, got, want)
					}
				}
			})
		}
	}
}

// In a movie's own folder the biggest video stays the movie's file when the
// part numbers are those of films; a rescan does not put it in Review.
func TestTakeOverAFolderWithTwoFilmsOfASeries(t *testing.T) {
	for _, c := range []struct{ folder, tmdb, one, two string }{
		{"Mockingjay - Part 1 (2014)", "131631", "Mockingjay - Part 1.mp4", "Mockingjay - Part 2.mp4"},
		{"Dune (2021)", "438631", "Dune Part 1.mkv", "Dune Part 2.mkv"},
	} {
		t.Run(c.folder, func(t *testing.T) {
			s := open(t)
			lf := addFolder(t, s)
			writeFile(t, filepath.Join(lf.Path, c.folder, c.one), "xxxx")
			writeFile(t, filepath.Join(lf.Path, c.folder, c.two), "x")
			svc := &Service{Store: s, Metadata: seriesTMDB, Now: func() time.Time { return now }}
			plan, err := PlanAdopt(context.Background(), s.Read(), seriesTMDB, lf.ID)
			if err != nil || strings.Contains(byFolder(plan)[c.folder].Why, "keeps one file") {
				t.Fatalf("scan %+v %v", plan, err)
			}
			r := takeOver(t, svc, lf.ID, c.folder, c.tmdb)
			if got := linkedFiles(t, s, r.TitleID); fmt.Sprint(got) != fmt.Sprint([]string{c.folder + "/" + c.one}) {
				t.Fatalf("linked %v", got)
			}
		})
	}
}

// The halves of a film that has a part number in its name still wait.
func TestTakeOverAFilmOfASeriesInHalves(t *testing.T) {
	for _, names := range [][2]string{
		{"Mockingjay - Part 1 cd1.avi", "Mockingjay - Part 1 cd2.avi"},
		{"Mockingjay - Part 1 pt1.avi", "Mockingjay - Part 1 pt2.avi"},
		{"CD1/Mockingjay part1.avi", "CD2/Mockingjay part2.avi"},
	} {
		t.Run(names[0], func(t *testing.T) {
			s := open(t)
			lf := addFolder(t, s)
			folder := "Mockingjay - Part 1 (2014)"
			writeFile(t, filepath.Join(lf.Path, folder, names[0]), "xxxx")
			writeFile(t, filepath.Join(lf.Path, folder, names[1]), "xx")
			svc := &Service{Store: s, Metadata: seriesTMDB, Now: func() time.Time { return now }}
			needsParts(t, s, takeOver(t, svc, lf.ID, folder, "131631").TitleID, 2)
		})
	}
}

// A split movie in a folder of several movies comes in once: importing again,
// or choosing its other half, answers with the same Title.
func TestTakeOverASplitMovieInACollectionTwice(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	lf := addFolder(t, s)
	cd1, cd2 := "Collection/Heat (1995) cd1.avi", "Collection/Heat (1995) cd2.avi"
	writeFile(t, filepath.Join(lf.Path, cd1), "xxxx")
	writeFile(t, filepath.Join(lf.Path, cd2), "xx")
	writeFile(t, filepath.Join(lf.Path, "Collection", "Alien (1979).mkv"), "x")
	svc := &Service{Store: s, Metadata: seriesTMDB, Now: func() time.Time { return now }}
	id := takeOver(t, svc, lf.ID, cd1, "949").TitleID
	for _, f := range []string{cd1, cd2, cd1} {
		if r := takeOver(t, svc, lf.ID, f, "949"); r.TitleID != id || r.File != "" {
			t.Fatalf("again %s: %+v, title %d", f, r, id)
		}
		if _, err := svc.Rescan(ctx, domain.System); err != nil {
			t.Fatal(err)
		}
		needsParts(t, s, id, 2)
	}
	if notes, _ := database.Select[mediafiles.File](ctx, s.Read(), "files", "origin = 'found'"); len(notes) != 2 {
		t.Fatalf("notes %+v", notes)
	}
	res, err := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: cd2, TMDB: "348"}}, domain.System)
	if err != nil || res[0].Error == "" {
		t.Fatalf("a half taken over as another movie: %+v %v", res, err)
	}
}

// DVD5 and DVD9 are sizes of a disc: two copies of a movie, the bigger one
// becomes its file.
func TestTakeOverDVD5AndDVD9Copies(t *testing.T) {
	s := open(t)
	lf := addFolder(t, s)
	writeFile(t, filepath.Join(lf.Path, "Heat (1995)", "Heat.1995.DVD9.mkv"), "xxxx")
	writeFile(t, filepath.Join(lf.Path, "Heat (1995)", "Heat.1995.DVD5.mkv"), "xx")
	writeFile(t, filepath.Join(lf.Path, "Alien.1979.DVD9.mkv"), "xxxx")
	writeFile(t, filepath.Join(lf.Path, "Alien.1979.DVD5.mkv"), "xx")
	svc := &Service{Store: s, Metadata: seriesTMDB, Now: func() time.Time { return now }}
	if r := takeOver(t, svc, lf.ID, "Heat (1995)", "949"); r.File != "Heat (1995)/Heat.1995.DVD9.mkv" {
		t.Fatalf("folder %+v", r)
	}
	if r := takeOver(t, svc, lf.ID, "Alien.1979.DVD5.mkv", "348"); r.File != "Alien.1979.DVD9.mkv" {
		t.Fatalf("loose %+v", r)
	}
}

// In a look-only Library folder the way out is on disk: with one joined file
// in place of the parts, a rescan links it.
func TestJoinedFileInALookOnlyFolderIsLinked(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	lf := addFolder(t, s)
	runSQL(t, s, "UPDATE library_folders SET look_only = 1 WHERE id = ?", lf.ID)
	dir := filepath.Join(lf.Path, "Heat (1995)")
	writeFile(t, filepath.Join(dir, "Heat.cd1.avi"), "xxxx")
	writeFile(t, filepath.Join(dir, "Heat.cd2.avi"), "xx")
	svc := &Service{Store: s, Metadata: seriesTMDB, Now: func() time.Time { return now }}
	id := takeOver(t, svc, lf.ID, "Heat (1995)", "949").TitleID
	needsParts(t, s, id, 2)
	for _, f := range []string{"Heat.cd1.avi", "Heat.cd2.avi"} {
		if err := os.Remove(filepath.Join(dir, f)); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(dir, "Heat.mkv"), "xxxxxx")
	if _, err := svc.Rescan(ctx, domain.System); err != nil {
		t.Fatal(err)
	}
	if got := linkedFiles(t, s, id); fmt.Sprint(got) != "[Heat (1995)/Heat.mkv]" {
		t.Fatalf("linked %v, slot %+v", got, slotsOf(t, s, id)[0])
	}
}
