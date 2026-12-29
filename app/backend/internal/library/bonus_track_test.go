package library

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// bonusFolder holds a song the only Pressing (m1 to m4) lacks as number 3, so
// every later number is one too high.
var bonusFolder = []string{"01 - Song m1.mp3", "02 - Song m2.mp3", "03 - Hidden Tune.mp3", "04 - Song m3.mp3", "05 - Song m4.mp3"}

// bonusWorld adds the artist with the folder's files on disk and none linked.
func bonusWorld(t *testing.T, files []string, tagged bool) shortImport {
	t.Helper()
	svc, s, fm, lf := musicService(t)
	fm.pressings[rgMid] = []metadata.Pressing{{MBID: rgMid + "-4", Name: "Middle", Status: "official", Date: "2018", Formats: []string{"CD"}, Tracks: tracks("mid", "m1", "m2", "m3", "m4")}}
	for _, f := range files {
		p := filepath.Join(lf.Path, "Lab Band", "Middle (2018)", f)
		num, title, _ := strings.Cut(strings.TrimSuffix(f, ".mp3"), " - ")
		if tagged {
			id3File(t, p, 100, [2]string{"TALB", "Middle"}, [2]string{"TRCK", num}, [2]string{"TIT2", title})
		} else {
			writeFile(t, p, "audio "+f)
		}
	}
	a := &MusicAdoption{FolderName: "Lab Band"}
	id, _, err := svc.AddArtist(context.Background(), "mbid:"+labArtist, ArtistAddOptions{LibraryFolderID: lf.ID, WhyAdded: "import", Adopt: a}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RefreshArtist(context.Background(), id, domain.System, nil); err != nil {
		t.Fatal(err)
	}
	return shortImport{svc, s, lf, id, a}
}

func (i shortImport) scan(t *testing.T) {
	t.Helper()
	if _, err := i.svc.RescanTitle(context.Background(), i.id, domain.System); err != nil {
		t.Fatal(err)
	}
}

// links is the track each file fills, or why it fills none.
func (i shortImport) links(t *testing.T) string {
	t.Helper()
	return raceString(t, i.s, `SELECT group_concat(x, '; ') FROM (SELECT replace(f.relative_path, 'Lab Band/Middle (2018)/', '') || ' = ' ||
		coalesce((SELECT it.name FROM slots sl JOIN items it ON it.id = sl.item_id WHERE sl.file_id = f.id), f.leftover_reason, 'none') AS x FROM files f ORDER BY f.relative_path)`)
}

// The bonus song never becomes the file of the track whose number it has, in
// whatever order the import and the scan run, and stays listed.
func TestBonusTrackIsNotTheTrackOfItsNumber(t *testing.T) {
	want := "01 - Song m1.mp3 = Song m1; 02 - Song m2.mp3 = Song m2; 03 - Hidden Tune.mp3 = music_no_track; 04 - Song m3.mp3 = Song m3; 05 - Song m4.mp3 = Song m4"
	for name, c := range map[string]struct {
		order          string
		tagged, notags bool
		handsOff       bool
	}{
		"import then scan":              {order: "is"},
		"scan then import":              {order: "si"},
		"scan then import, tagged":      {order: "si", tagged: true},
		"import then scan, tags unread": {order: "is", tagged: true, notags: true},
		"import then scan, tagged":      {order: "is", tagged: true},
		"hands off":                     {order: "is", handsOff: true},
	} {
		t.Run(name, func(t *testing.T) {
			i := bonusWorld(t, bonusFolder, c.tagged)
			ctx := context.Background()
			if c.handsOff {
				if err := parts.SetHandsOff(ctx, i.s, nil, true, domain.System); err != nil {
					t.Fatal(err)
				}
			}
			if c.notags {
				ns, err := mediafiles.ReadNaming(ctx, i.s.Read())
				if err != nil {
					t.Fatal(err)
				}
				ns.MusicReadTags = false
				if err := mediafiles.PutNamingSettings(ctx, i.s, ns, domain.System); err != nil {
					t.Fatal(err)
				}
			}
			for _, step := range c.order + "s" {
				if step == 'i' {
					i.run(t)
				} else {
					i.scan(t)
				}
				t.Logf("%c: %s", step, i.links(t))
			}
			got := strings.ReplaceAll(i.links(t), importer.FoundUnsure, importer.FoundNoTrack)
			if got != want {
				t.Errorf("links:\n %s\nwant\n %s", got, want)
			}
			if n, _, err := i.svc.UnmatchedMusic(ctx); err != nil || n != 1 {
				t.Errorf("unmatched list: %d files, %v; want 1", n, err)
			}
			if n := raceString(t, i.s, "SELECT count(*) FROM slots WHERE file_id IS NULL AND item_id IN (SELECT id FROM items WHERE name LIKE 'Song m_')"); n != "0" {
				t.Errorf("%s tracks are shown as missing", n)
			}
			disk := []string{}
			for _, f := range bonusFolder {
				disk = append(disk, "Lab Band/Middle (2018)/"+f)
			}
			if got := filesUnder(t, i.lf.Path); !slices.Equal(got, disk) {
				t.Errorf("files on disk: %q", got)
			}
		})
	}
}

// Tracks of an artist that is in the Library already are linked by the next
// scan; the wrong link an older version made stays for a person to change.
func TestBonusTrackScanAfterAnOlderVersion(t *testing.T) {
	i := bonusWorld(t, bonusFolder[:3], false)
	i.scan(t)
	for _, f := range bonusFolder[3:] {
		writeFile(t, filepath.Join(i.lf.Path, "Lab Band", "Middle (2018)", f), "audio "+f)
	}
	for range 2 {
		i.scan(t)
		if got := i.links(t); !strings.HasSuffix(got, "03 - Hidden Tune.mp3 = Song m3; 04 - Song m3.mp3 = "+importer.FoundHasFile+"; 05 - Song m4.mp3 = Song m4") {
			t.Fatal(got)
		}
	}
}

// What the scan of a new folder shows is what adopting it does.
func TestBonusTrackPreviewIsTheImport(t *testing.T) {
	i := bonusWorld(t, bonusFolder, false)
	part := partOf(t, i.svc, i.id, rgMid)
	got, err := i.svc.PreviewAlbumFolder(context.Background(), part, "Middle (2018)")
	if err != nil {
		t.Fatal(err)
	}
	if got.Linked != 4 || len(got.Unknown) != 1 || !strings.Contains(got.Unknown[0], "03 - Hidden Tune.mp3") || got.Preview[3].Track != "track 03 Song m3" {
		t.Fatalf("%+v", got)
	}
	i.run(t)
	if len(i.a.Unknown) != 1 || i.a.Unknown[0] != got.Unknown[0] || !strings.Contains(i.links(t), "04 - Song m3.mp3 = Song m3") {
		t.Fatalf("%q, %s", i.a.Unknown, i.links(t))
	}
}

// A link that is there already, such as one made by hand, stays.
func TestBonusTrackRescanKeepsLinks(t *testing.T) {
	i := bonusWorld(t, bonusFolder[:3], false)
	i.run(t)
	was := i.links(t)
	if !strings.Contains(was, "03 - Hidden Tune.mp3 = Song m3") {
		t.Fatalf("with no other file for the track, the number counts: %s", was)
	}
	for _, f := range bonusFolder[3:] {
		writeFile(t, filepath.Join(i.lf.Path, "Lab Band", "Middle (2018)", f), "audio "+f)
	}
	i.scan(t)
	i.run(t)
	i.scan(t)
	if got := i.links(t); !strings.HasPrefix(got, was+";") {
		t.Fatalf("links: %s\nwere: %s", got, was)
	}
}

// The artist's name in file names is known wherever files are matched: in the
// plan of a takeover, the takeover, a folder linked by hand and a scan.
func TestBonusTrackArtistInTheName(t *testing.T) {
	ctx := context.Background()
	var files []string
	for _, f := range bonusFolder {
		files = append(files, strings.Replace(f, " - ", " - Lab Band - ", 1))
	}
	want := "03 - Lab Band - Hidden Tune.mp3 = music_no_track; 04 - Lab Band - Song m3.mp3 = Song m3; 05 - Lab Band - Song m4.mp3 = Song m4"
	for name, do := range map[string]func(shortImport) error{
		"takeover": func(i shortImport) error {
			return i.svc.adoptAlbums(ctx, i.lf, i.id, i.a, domain.System)
		},
		"scan": func(i shortImport) error {
			_, err := i.svc.RescanTitle(ctx, i.id, domain.System)
			return err
		},
		"by hand": func(i shortImport) error {
			_, err := i.svc.LinkAlbumFolder(ctx, partOf(t, i.svc, i.id, rgMid), "Middle (2018)", domain.System)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			i := bonusWorld(t, files, false)
			if err := do(i); err != nil {
				t.Fatal(err)
			}
			i.scan(t)
			if got := i.links(t); !strings.HasSuffix(got, want) {
				t.Errorf("links: %s\nwant: %s", got, want)
			}
		})
	}
	t.Run("plan", func(t *testing.T) {
		_, s, fm, lf := musicService(t)
		fm.pressings[rgMid] = []metadata.Pressing{{MBID: rgMid + "-4", Name: "Middle", Status: "official", Date: "2018", Formats: []string{"CD"}, Tracks: tracks("mid", "m1", "m2", "m3", "m4")}}
		for _, f := range files {
			writeFile(t, filepath.Join(lf.Path, "Lab Band", "Middle (2018)", f), "audio "+f)
		}
		p, err := PlanMusicAdoptFrom(ctx, s.Read(), fm, lf.ID, "")
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, fo := range p.Folders {
			for _, al := range fo.Albums {
				for _, f := range al.Files {
					if strings.HasSuffix(f.Path, files[3]) {
						found = true
						if al.Matched != 4 || f.Track != "track 03 Song m3" {
							t.Errorf("%d matched, %+v", al.Matched, f)
						}
					}
				}
			}
		}
		if !found {
			t.Fatalf("the file is not in the plan: %+v", p.Folders)
		}
	})
}

// A scan reads the title tags of files with only a number in their name, and
// leaves them unread when the setting says so.
func TestBonusTrackScanReadsTitleTags(t *testing.T) {
	ctx := context.Background()
	for read, want := range map[bool]string{
		true:  "01.mp3 = Song m1; 02.mp3 = Song m2; 03.mp3 = music_no_track; 04.mp3 = Song m3; 05.mp3 = Song m4",
		false: "01.mp3 = Song m1; 02.mp3 = Song m2; 03.mp3 = Song m3; 04.mp3 = Song m4; 05.mp3 = music_no_track",
	} {
		i := bonusWorld(t, nil, false)
		ns, err := mediafiles.ReadNaming(ctx, i.s.Read())
		if err != nil {
			t.Fatal(err)
		}
		ns.MusicReadTags = read
		if err := mediafiles.PutNamingSettings(ctx, i.s, ns, domain.System); err != nil {
			t.Fatal(err)
		}
		for _, f := range bonusFolder {
			num, title, _ := strings.Cut(strings.TrimSuffix(f, ".mp3"), " - ")
			id3File(t, filepath.Join(i.lf.Path, "Lab Band", "Middle (2018)", num+".mp3"), 100, [2]string{"TIT2", title})
		}
		i.scan(t)
		if got := i.links(t); got != want {
			t.Errorf("tags read %v:\n %s\nwant\n %s", read, got, want)
		}
	}
}

// Titles that only read differently keep matching by number.
func TestNumbersStillMatchOddTitles(t *testing.T) {
	files := []string{"01 - Lied Eins.mp3", "02 - Track 02.mp3", "03 - Песня.mp3", "04.mp3"}
	for _, order := range []string{"is", "si"} {
		i := bonusWorld(t, files, false)
		for _, step := range order {
			if step == 'i' {
				i.run(t)
			} else {
				i.scan(t)
			}
		}
		if got := i.links(t); got != "01 - Lied Eins.mp3 = Song m1; 02 - Track 02.mp3 = Song m2; 03 - Песня.mp3 = Song m3; 04.mp3 = Song m4" {
			t.Errorf("%s: %s", order, got)
		}
	}
}
