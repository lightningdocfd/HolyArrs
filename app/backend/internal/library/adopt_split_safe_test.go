package library

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// Tidy leaves the parts of a movie that waits in Review where they are, in a
// folder of several movies too: "Heat (1995) cd1" moved to "Heat (1995)"
// would read as the whole movie. A scan doesn't offer them again.
func TestTidyLeavesThePartsOfASplitMovie(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	lf := addFolder(t, s)
	cd1, cd2 := "Marvel/Heat (1995) cd1.avi", "Marvel/Heat (1995) cd2.avi"
	writeFile(t, filepath.Join(lf.Path, cd1), "xxxx")
	writeFile(t, filepath.Join(lf.Path, cd2), "xx")
	writeFile(t, filepath.Join(lf.Path, "Marvel", "Alien (1979).mkv"), "x")
	svc := &Service{Store: s, Metadata: seriesTMDB}
	needsParts(t, s, takeOver(t, svc, lf.ID, cd1, "949").TitleID, 2)
	p, err := PlanTidy(ctx, s.Read(), lf.ID)
	if err != nil || len(p.Moves) != 1 || p.Moves[0].Year != 1979 || len(p.Blocked) != 0 {
		t.Errorf("tidy %+v %v", p, err)
	}
	plan, err := PlanAdopt(ctx, s.Read(), seriesTMDB, lf.ID)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, c := range plan.Folders {
		if c.Folder == cd1 || c.Folder == cd2 {
			seen++
			if c.Status != "in_library" {
				t.Errorf("offered again: %+v", c)
			}
		}
	}
	if seen != 2 {
		t.Errorf("%d of 2 parts in the scan: %+v", seen, plan.Folders)
	}
}

// Tidy moves the parts of a movie that is not in the Library yet, but they
// keep their own names: a take-over then still sees two halves.
func TestTidyKeepsTheNamesOfParts(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	lf := addFolder(t, s)
	writeFile(t, filepath.Join(lf.Path, "Heat (1995) cd1.avi"), "xxxx")
	writeFile(t, filepath.Join(lf.Path, "Heat (1995) cd1.srt"), "s")
	writeFile(t, filepath.Join(lf.Path, "Heat (1995) cd2.avi"), "xx")
	writeFile(t, filepath.Join(lf.Path, "Alien (1979) cd1.avi"), "x") // no other part
	p, err := PlanTidy(ctx, s.Read(), lf.ID)
	if err != nil {
		t.Fatal(err)
	}
	to := map[string]string{}
	for _, m := range p.Moves {
		for _, f := range append([]TidyFile{m.TidyFile}, m.Files...) {
			to[f.From] = f.To
		}
	}
	for from, want := range map[string]string{
		"Heat (1995) cd1.avi": "Heat (1995)/Heat (1995) cd1.avi", "Heat (1995) cd1.srt": "Heat (1995)/Heat (1995) cd1.srt",
		"Heat (1995) cd2.avi": "Heat (1995)/Heat (1995) cd2.avi", "Alien (1979) cd1.avi": "Alien (1979)/Alien (1979).avi",
	} {
		if to[from] != want {
			t.Errorf("%s goes to %q, want %q", from, to[from], want)
		}
	}
	if r, err := ApplyTidy(ctx, s, lf.ID, p.Hash, domain.System); err != nil || len(r.Failed) != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	r := takeOver(t, &Service{Store: s, Metadata: seriesTMDB}, lf.ID, "Heat (1995)", "949")
	if got := linkedFiles(t, s, r.TitleID); len(got) != 0 {
		t.Fatalf("a half is linked: %v", got)
	}
}

type noSearch struct{ *metadata.Static }

func (noSearch) Search(context.Context, string, int) ([]metadata.Movie, error) {
	return nil, errors.New("no answer")
}

// Without an answer about films of that name, "pt1" keeps the movie's File as
// before; cd1 needs no answer.
func TestTakeOverPartsWithoutASearch(t *testing.T) {
	for name, held := range map[string]bool{"cd": true, "pt": false} {
		s := open(t)
		lf := addFolder(t, s)
		writeFile(t, filepath.Join(lf.Path, "Heat (1995)", "Heat."+name+"1.avi"), "xxxx")
		writeFile(t, filepath.Join(lf.Path, "Heat (1995)", "Heat."+name+"2.avi"), "xx")
		svc := &Service{Store: s, Metadata: noSearch{splitTMDB}}
		res, err := svc.Adopt(context.Background(), lf.ID, []AdoptChoice{{Folder: "Heat (1995)", TMDB: "949"}}, domain.System)
		if err != nil || res[0].Error != "" {
			t.Fatalf("%+v %v", res, err)
		}
		if got := len(linkedFiles(t, s, res[0].TitleID)) == 0; got != held {
			t.Errorf("%s1: held %v, want %v", name, got, held)
		}
	}
}
