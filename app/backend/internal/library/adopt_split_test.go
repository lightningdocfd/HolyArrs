package library

import (
	"context"
	"encoding/binary"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

var splitTMDB = &metadata.Static{Movies: []metadata.Movie{
	{Name: "Heat", Year: 1995, Runtime: 170, IDs: map[string]string{"tmdb": "949"}, DigitalDate: d("1996-01-01")},
	{Name: "Dune Part 2", Year: 2024, Runtime: 166, IDs: map[string]string{"tmdb": "693134"}, DigitalDate: d("2024-04-16")},
}}

// lasting is the head of an MP4 file that plays secs seconds.
func lasting(secs int) string {
	mvhd := make([]byte, 20)
	binary.BigEndian.PutUint32(mvhd[12:16], 1)
	binary.BigEndian.PutUint32(mvhd[16:20], uint32(secs))
	box := func(typ string, body []byte) []byte {
		return append(append(binary.BigEndian.AppendUint32(nil, uint32(8+len(body))), typ...), body...)
	}
	return string(append(box("ftyp", []byte("isom\x00\x00\x02\x00isom")), box("moov", box("mvhd", mvhd))...))
}

func linkedFiles(t *testing.T, s *database.Store, titleID int64) []string {
	t.Helper()
	files, err := database.Select[mediafiles.File](context.Background(), s.Read(), "files",
		"version_id IN (SELECT id FROM versions WHERE title_id = ?) AND json_array_length(slot_ids) > 0 ORDER BY id", titleID)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, f := range files {
		out = append(out, f.RelativePath)
	}
	return out
}

func needsParts(t *testing.T, s *database.Store, titleID int64, files int) {
	t.Helper()
	sl := slotsOf(t, s, titleID)[0]
	if sl.State != mediafiles.SlotNeedsADecision || sl.FileID != nil || sl.LastReason == nil ||
		!strings.HasPrefix(*sl.LastReason, fmt.Sprintf("the movie came in %d files", files)) {
		t.Fatalf("slot %s, file %v, reason %v", sl.State, sl.FileID, sl.LastReason)
	}
	if got := linkedFiles(t, s, titleID); len(got) != 0 {
		t.Fatalf("linked %v", got)
	}
}

// Taking over a movie that lies in parts links none of them: it says so in
// the scan, and the movie waits in Review. Nothing on disk changes, and
// importing or rescanning again changes nothing more.
func TestTakeOverASplitMovie(t *testing.T) {
	for _, c := range []struct {
		name  string
		files []string // in the movie's folder, the first the biggest
		parts int
	}{
		{"cd1 and cd2", []string{"Heat.1995.cd1.avi", "Heat.1995.cd2.avi"}, 2},
		{"three parts", []string{"Heat pt1.avi", "Heat pt2.avi", "Heat pt3.avi"}, 3},
		{"a folder each", []string{"CD1/heat.avi", "CD2/heat.avi"}, 2},
		{"a part number in the movie's name too", []string{"Heat.Part.2.cd1.avi", "Heat.Part.2.cd2.avi"}, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := open(t)
			ctx := context.Background()
			lf := addFolder(t, s)
			for i, f := range c.files {
				writeFile(t, filepath.Join(lf.Path, "Heat (1995)", filepath.FromSlash(f)), strings.Repeat("x", 100-i))
			}
			before := snapshot(t, lf.Path)
			svc := &Service{Store: s, Metadata: splitTMDB, Now: func() time.Time { return now }}
			plan, err := PlanAdopt(ctx, s.Read(), splitTMDB, lf.ID)
			if err != nil {
				t.Fatal(err)
			}
			want := fmt.Sprintf("the movie is in %d files, and HolyArrs keeps one file for a movie", c.parts)
			if got := byFolder(plan)["Heat (1995)"]; got.Status != "matched" || got.Why != want {
				t.Fatalf("scan %+v", got)
			}
			choice := []AdoptChoice{{Folder: "Heat (1995)", TMDB: "949"}}
			res, err := svc.Adopt(ctx, lf.ID, choice, domain.System)
			if err != nil || res[0].Error != "" || res[0].File != "" {
				t.Fatalf("adopt %+v %v", res, err)
			}
			id := res[0].TitleID
			needsParts(t, s, id, c.parts)
			again, err := svc.Adopt(ctx, lf.ID, choice, domain.System)
			if err != nil || again[0].TitleID != id || again[0].Error != "" {
				t.Fatalf("again %+v %v", again, err)
			}
			if _, err := svc.Rescan(ctx, domain.System); err != nil {
				t.Fatal(err)
			}
			needsParts(t, s, id, c.parts)
			notes, _ := database.Select[mediafiles.File](ctx, s.Read(), "files", "origin = 'found' AND leftover_reason = 'movie_more_than_one'")
			if len(notes) != len(c.files) {
				t.Fatalf("notes %+v", notes)
			}
			// What a person chooses stands.
			sl := slotsOf(t, s, id)[0]
			if err := mediafiles.MoveSlot(ctx, s, sl.ID, mediafiles.SlotWanted, "stopped", domain.System); err != nil {
				t.Fatal(err)
			}
			if _, err := svc.Rescan(ctx, domain.System); err != nil {
				t.Fatal(err)
			}
			if got := slotsOf(t, s, id)[0].State; got != mediafiles.SlotWanted {
				t.Fatalf("after the choice %s", got)
			}
			if fmt.Sprint(snapshot(t, lf.Path)) != fmt.Sprint(before) {
				t.Fatal("files on disk changed")
			}
		})
	}
}

// What is one movie in one file is taken over as before: a part number in
// the movie's own name, one part with no other, a whole copy beside the
// parts, and a file as long as the movie beside one that looks like its
// other part.
func TestTakeOverAWholeMovieNamedLikeAPart(t *testing.T) {
	for _, c := range []struct {
		name, folder, tmdb string
		files              map[string]string
		linked             string
	}{
		{"Part 2", "Dune Part 2 (2024)", "693134", map[string]string{"Dune Part 2 (2024).mkv": "xxxx"}, "Dune Part 2 (2024).mkv"},
		{"cd1 alone", "Heat (1995)", "949", map[string]string{"Heat.cd1.avi": "xxxx"}, "Heat.cd1.avi"},
		{"a whole copy beside", "Heat (1995)", "949", map[string]string{"Heat.mkv": "xxxxxxxx", "Heat.cd1.avi": "xx", "Heat.cd2.avi": "xx"}, "Heat.mkv"},
		{"as long as the movie", "Heat (1995)", "949", map[string]string{"Heat disc 1.mp4": lasting(170 * 60), "Heat disc 2.mp4": "x"}, "Heat disc 1.mp4"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := open(t)
			ctx := context.Background()
			lf := addFolder(t, s)
			for f, body := range c.files {
				writeFile(t, filepath.Join(lf.Path, c.folder, f), body)
			}
			svc := &Service{Store: s, Metadata: splitTMDB, Now: func() time.Time { return now }}
			plan, err := PlanAdopt(ctx, s.Read(), splitTMDB, lf.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got := byFolder(plan)[c.folder]; strings.Contains(got.Why, "keeps one file") {
				t.Fatalf("scan %+v", got)
			}
			res, err := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: c.folder, TMDB: c.tmdb}}, domain.System)
			if err != nil || res[0].Error != "" || res[0].File != c.folder+"/"+c.linked {
				t.Fatalf("adopt %+v %v", res, err)
			}
			if _, err := svc.Rescan(ctx, domain.System); err != nil {
				t.Fatal(err)
			}
			if got := linkedFiles(t, s, res[0].TitleID); len(got) != 1 || got[0] != c.folder+"/"+c.linked {
				t.Fatalf("linked %v", got)
			}
		})
	}
}

// A movie already linked to one half keeps it: a rescan does not take the
// file away.
func TestRescanKeepsALinkedHalf(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	lf := addFolder(t, s)
	writeFile(t, filepath.Join(lf.Path, "Heat (1995)", "Heat.cd1.avi"), "xxxx")
	svc := &Service{Store: s, Metadata: splitTMDB, Now: func() time.Time { return now }}
	res, err := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Heat (1995)", TMDB: "949"}}, domain.System)
	if err != nil || res[0].Error != "" {
		t.Fatalf("adopt %+v %v", res, err)
	}
	before := slotsOf(t, s, res[0].TitleID)[0]
	writeFile(t, filepath.Join(lf.Path, "Heat (1995)", "Heat.cd2.avi"), "xx")
	if _, err := svc.Rescan(ctx, domain.System); err != nil {
		t.Fatal(err)
	}
	after := slotsOf(t, s, res[0].TitleID)[0]
	if after.State != before.State || after.FileID == nil || *after.FileID != *before.FileID {
		t.Fatalf("slot %+v, was %+v", after, before)
	}
}

// A second folder of a movie that holds it in parts comes in as a Version
// that waits in Review.
func TestTakeOverASplitMovieAsAnotherVersion(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	main := addFolder(t, s)
	other, err := AddFolder(ctx, s, FolderInput{Path: t.TempDir(), Kind: "movie", Label: "Old discs"}, nil, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(main.Path, "Heat (1995)", "Heat.mkv"), "whole")
	writeFile(t, filepath.Join(other.Path, "Heat (1995)", "Heat.cd1.avi"), "xxxx")
	writeFile(t, filepath.Join(other.Path, "Heat (1995)", "Heat.cd2.avi"), "xx")
	svc := &Service{Store: s, Metadata: splitTMDB, Now: func() time.Time { return now }}
	choice := []AdoptChoice{{Folder: "Heat (1995)", TMDB: "949"}}
	first, _ := svc.Adopt(ctx, main.ID, choice, domain.System)
	res, err := svc.Adopt(ctx, other.ID, choice, domain.System)
	if err != nil || res[0].Error != "" || res[0].TitleID != first[0].TitleID {
		t.Fatalf("adopt %+v %v", res, err)
	}
	sl := slotsOf(t, s, first[0].TitleID)
	if len(sl) != 2 || sl[0].FileID == nil || sl[1].State != mediafiles.SlotNeedsADecision || sl[1].FileID != nil {
		t.Fatalf("slots %+v", sl)
	}
}

// Loose parts directly in the Library folder, with or without a year in
// their names, are not taken over as the movie, and are kept on record.
func TestTakeOverLooseParts(t *testing.T) {
	for _, c := range []struct {
		names [2]string
		sizes [2]int
	}{
		{[2]string{"Heat (1995) cd1.avi", "Heat (1995) cd2.avi"}, [2]int{2, 4}},
		{[2]string{"Heat.cd1.avi", "Heat.cd2.avi"}, [2]int{4, 2}},
	} {
		names := c.names
		t.Run(names[0], func(t *testing.T) {
			s := open(t)
			ctx := context.Background()
			lf := addFolder(t, s)
			writeFile(t, filepath.Join(lf.Path, names[0]), strings.Repeat("x", c.sizes[0]))
			writeFile(t, filepath.Join(lf.Path, names[1]), strings.Repeat("x", c.sizes[1]))
			before := snapshot(t, lf.Path)
			svc := &Service{Store: s, Metadata: splitTMDB, Now: func() time.Time { return now }}
			choice := []AdoptChoice{{Folder: names[0], TMDB: "949"}}
			plan, err := PlanAdopt(ctx, s.Read(), splitTMDB, lf.ID)
			if err != nil {
				t.Fatal(err)
			}
			// Without a year in the name a person picks the movie.
			if got := byFolder(plan)[names[0]]; (got.Status == "matched") != strings.Contains(names[0], "(1995)") || got.Status == "matched" && !strings.Contains(got.Why, "in 2 files") {
				t.Fatalf("scan %+v", plan.Folders)
			}
			res, err := svc.Adopt(ctx, lf.ID, choice, domain.System)
			if err != nil || res[0].Error != "" || res[0].File != "" {
				t.Fatalf("adopt %+v %v", res, err)
			}
			needsParts(t, s, res[0].TitleID, 2)
			again, err := svc.Adopt(ctx, lf.ID, choice, domain.System)
			if err != nil || again[0].TitleID != res[0].TitleID {
				t.Fatalf("again %+v %v", again, err)
			}
			if _, err := svc.Rescan(ctx, domain.System); err != nil {
				t.Fatal(err)
			}
			needsParts(t, s, res[0].TitleID, 2)
			notes, _ := database.Select[mediafiles.File](ctx, s.Read(), "files", "origin = 'found' AND state = 'present'")
			if len(notes) != 2 {
				t.Fatalf("notes %+v", notes)
			}
			if fmt.Sprint(snapshot(t, lf.Path)) != fmt.Sprint(before) {
				t.Fatal("files on disk changed")
			}
		})
	}
}
