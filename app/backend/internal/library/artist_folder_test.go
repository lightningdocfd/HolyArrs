package library

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

const (
	twinArtist = "a0000000-0000-0000-0000-000000000011"
	restArtist = "a0000000-0000-0000-0000-000000000012"
)

func makeDirs(t *testing.T, root string, names ...string) {
	t.Helper()
	for _, n := range names {
		if err := os.MkdirAll(filepath.Join(root, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func dirsIn(t *testing.T, root string) string {
	t.Helper()
	ents, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range ents {
		if !strings.HasPrefix(e.Name(), ".holy") {
			names = append(names, e.Name())
		}
	}
	return strings.Join(names, " | ")
}

// An artist added without a folder of its own choice uses the one folder on
// disk that has its name, however that is spelled, and no folder that may be
// another artist's.
func TestAddArtistFindsItsFolder(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name, artist string
		disk         string // folders on disk, separated by ";"
		want         string
	}{
		{"dots", "Lab Band", "Lab.Band", "Lab.Band"},
		{"letter case", "Lab Band", "LAB band", "LAB band"},
		{"accents", "Björk", "Bjork", "Bjork"},
		{"and", "Simon & Garfunkel", "Simon and Garfunkel", "Simon and Garfunkel"},
		{"The at the end", "The Beatles", "Beatles, The", "Beatles, The"},
		{"a number that looks like a year", "The 1975", "the 1975", "the 1975"},
		{"the folder the naming setup makes comes first", "Lab Band", "Lab.Band;Lab Band", "Lab Band"},
		{"two fit", "Lab Band", "Lab.Band;LAB BAND", "Lab Band"},
		{"without The", "The Beat", "Beat", "The Beat"},
		{"with The", "Beat", "The Beat;Beat, The;A Beat", "Beat"},
		{"named apart", "Nirvana", "Nirvana (UK);Nirvana [60s]", "Nirvana"},
		{"named apart by a year", "Nirvana", "Nirvana (1967);Nirvana 1967", "Nirvana"},
		{"another number", "Boyz II Men", "Boyz 2 Men", "Boyz II Men"},
		{"letters apart", "MIA", "M.I.A.", "MIA"},
		{"a short name without its mark", "Mø", "Mo", "Mø"},
		{"a short name without its sign", "A+", "A", "A+"},
		{"a short name in other case", "U2", "u2", "u2"},
		{"only signs", "!!!", "---", "!!!"},
		{"Hindi vowels", "मीरा", "मोरी", "मीरा"},
		{"Hindi vowels, other way", "मोरी", "मीरा", "मोरी"},
		{"Hindi vowels added", "किरन", "कोरन", "किरन"},
		{"Hindi vowels added, other way", "कोरन", "किरन", "कोरन"},
		{"Tamil vowels", "கமலி", "கமலா", "கமலி"},
		{"Tamil vowels, other way", "கமலா", "கமலி", "கமலா"},
		{"Thai vowels", "มาลี", "มาลู", "มาลี"},
		{"Thai vowels, other way", "มาลู", "มาลี", "มาลู"},
		{"Japanese sound mark", "ハント", "ハント\u3099", "ハント"},
		{"Japanese sound mark, other way", "ハント\u3099", "ハント", "ハント\u3099"},
		{"Japanese, its own folder with separate marks", "ハンド", "ハント\u3099", "ハント\u3099"},
		{"Russian, its own folder with separate marks", "Йорш", "И\u0306орш", "И\u0306орш"},
		{"Russian, other way", "И\u0306орш", "Йорш", "Йорш"},
		{"accents as separate marks", "Björk", "Bjo\u0308rk", "Bjo\u0308rk"},
		{"a hidden folder", "Trash", ".Trash", "Trash"},
		{"a folder of the server", "Recycle", "#recycle", "Recycle"},
	} {
		t.Run(c.name, func(t *testing.T) {
			svc, s, fm, lf := musicService(t)
			fm.artists[labArtist] = metadata.Artist{MBID: labArtist, Name: c.artist, Type: "group", Status: "running"}
			makeDirs(t, lf.Path, strings.Split(c.disk, ";")...)
			before := dirsIn(t, lf.Path)
			id, _, err := svc.AddArtist(ctx, labArtist, ArtistAddOptions{}, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			if got := mainFolderOf(t, s, id); got != c.want {
				t.Errorf("folder %q, want %q", got, c.want)
			}
			if after := dirsIn(t, lf.Path); after != before {
				t.Errorf("on disk %s, was %s", after, before)
			}
		})
	}
}

// Every add without a folder of its own looks for one: by hand, by a request
// and by an import. One that brings its folder keeps that name.
func TestAddArtistWaysIn(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		why   string
		adopt *MusicAdoption
		want  string
	}{
		{"by_hand", nil, "Lab.Band"},
		{"ask", nil, "Lab.Band"},
		{"import", nil, "Lab.Band"},
		{"import", &MusicAdoption{}, "Lab.Band"},
		{"import", &MusicAdoption{FolderName: "Old App Name"}, "Old App Name"},
	} {
		svc, s, _, lf := musicService(t)
		makeDirs(t, lf.Path, "Lab.Band")
		id, _, err := svc.AddArtist(ctx, labArtist, ArtistAddOptions{WhyAdded: c.why, Adopt: c.adopt}, domain.System)
		if err != nil {
			t.Fatal(err)
		}
		if got := mainFolderOf(t, s, id); got != c.want {
			t.Errorf("%s %+v: folder %q, want %q", c.why, c.adopt, got, c.want)
		}
	}
}

// A folder of another artist is never taken, whether that artist is in the
// Library or was deleted with its files kept.
func TestAddArtistTakesNobodyElsesFolder(t *testing.T) {
	ctx := context.Background()
	for _, remove := range []bool{false, true} {
		svc, s, fm, lf := musicService(t)
		fm.artists[twinArtist] = metadata.Artist{MBID: twinArtist, Name: "Lab Band", Type: "group", Status: "running", Disambiguation: "another one"}
		makeDirs(t, lf.Path, "Lab.Band")
		first, _, err := svc.AddArtist(ctx, twinArtist, ArtistAddOptions{WhyAdded: "import", Adopt: &MusicAdoption{FolderName: "Lab.Band"}}, domain.System)
		if err != nil {
			t.Fatal(err)
		}
		if remove {
			if _, err := svc.Remove(ctx, first, RemoveChoice{}, true, domain.System); err != nil {
				t.Fatal(err)
			}
		}
		id, _, err := svc.AddArtist(ctx, labArtist, ArtistAddOptions{}, domain.System)
		if err != nil {
			t.Fatal(err)
		}
		if got := mainFolderOf(t, s, id); got != "Lab Band" {
			t.Errorf("deleted %v: folder %q", remove, got)
		}
	}
}

// An artist deleted with its files kept gets its old folder back while the name
// fits and nobody else has it, added by hand as a new title or by an import that
// brings the old row back.
func TestAddArtistAgainAfterADelete(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name, artist string
		old          string // the folder it had
		gone         bool   // that folder is not on disk any more
		more         string // another folder on disk at the second add
		taken        bool   // another artist has since taken the folder
		twin         bool   // another artist of that name has the folder of the naming setup
		merged       bool   // MusicBrainz gave the artist another id since
		other        bool   // the second add is another artist of that name
		change       string // to the first artist, before it is deleted
		want         string
	}{
		{name: "same name", artist: "Lab Band", old: "Lab.Band", want: "Lab.Band"},
		{name: "without The", artist: "The Lab", old: "Lab", want: "Lab"},
		{name: "with more words", artist: "Lab Band", old: "Lab Band (2010)", want: "Lab Band (2010)"},
		{name: "a name that no longer fits", artist: "Lab Band", old: "Someone Else", want: "Lab Band"},
		{name: "a folder that is gone", artist: "Lab Band", old: "Lab.Band", gone: true, want: "Lab Band"},
		{name: "a free folder beside it", artist: "Lab Band", old: "Lab.Band", more: "LAB BAND", want: "LAB BAND"},
		{name: "the folder of the naming setup beside it", artist: "Lab Band", old: "Lab.Band", more: "Lab Band", want: "Lab Band"},
		{name: "taken since", artist: "Lab Band", old: "Lab.Band", taken: true, want: "Lab Band"},
		{name: "a twin in the folder of the naming setup", artist: "Lab Band", old: "Lab.Band", twin: true, want: "Lab.Band"},
		{name: "merged since", artist: "Lab Band", old: "Lab.Band", merged: true, want: "Lab.Band"},
		{name: "another artist without The", artist: "The Lab", old: "Lab", other: true, want: "The Lab"},
		{name: "a shared folder", artist: "Lab Band", old: "Lab.Band", want: "Lab Band",
			change: "UPDATE versions SET shared_folder = 1 WHERE title_id = ?"},
	} {
		for _, why := range []string{"by_hand", "import"} {
			t.Run(c.name+" "+why, func(t *testing.T) {
				svc, s, fm, lf := musicService(t)
				a := metadata.Artist{MBID: labArtist, Name: c.artist, Type: "group", Status: "running"}
				fm.artists[labArtist] = a
				fm.artists[restArtist] = metadata.Artist{MBID: restArtist, Name: "The Rest", Type: "group", Status: "running"}
				a.MBID = twinArtist
				fm.artists[twinArtist] = a
				makeDirs(t, lf.Path, c.old)
				keep := func(mbid string) int64 {
					t.Helper()
					id, _, err := svc.AddArtist(ctx, mbid, ArtistAddOptions{WhyAdded: "import", Adopt: &MusicAdoption{FolderName: c.old}}, domain.System)
					if err != nil {
						t.Fatal(err)
					}
					return id
				}
				first := keep(labArtist)
				if c.change != "" {
					if err := s.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec(c.change, first); return err }); err != nil {
						t.Fatal(err)
					}
				}
				if _, err := svc.Remove(ctx, first, RemoveChoice{}, true, domain.System); err != nil {
					t.Fatal(err)
				}
				if c.taken {
					keep(restArtist)
				}
				if c.twin {
					makeDirs(t, lf.Path, c.artist)
					if _, _, err := svc.AddArtist(ctx, twinArtist, ArtistAddOptions{}, domain.System); err != nil {
						t.Fatal(err)
					}
				}
				if c.gone {
					if err := os.Remove(filepath.Join(lf.Path, c.old)); err != nil {
						t.Fatal(err)
					}
				}
				if c.more != "" {
					makeDirs(t, lf.Path, c.more)
				}
				if c.merged {
					fm.artists[labArtist] = a // the old id answers the new one
				}
				mbid := labArtist
				if c.other {
					mbid = twinArtist
				}
				id, _, err := svc.AddArtist(ctx, mbid, ArtistAddOptions{WhyAdded: why}, domain.System)
				if err != nil {
					t.Fatal(err)
				}
				if back := id == first; back != (why == "import" && !c.other) {
					t.Errorf("title %d, first %d", id, first)
				}
				if got := mainFolderOf(t, s, id); got != c.want {
					t.Errorf("folder %q, want %q", got, c.want)
				}
			})
		}
	}
}

// Folders of one Library folder say nothing about another.
func TestAddArtistLooksInItsOwnLibraryFolder(t *testing.T) {
	ctx := context.Background()
	svc, s, _, lf := musicService(t)
	two, err := AddFolder(ctx, s, FolderInput{Path: t.TempDir(), Kind: "music", Label: "More music"}, nil, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	makeDirs(t, two.Path, "Lab.Band")
	add := func(lfID int64, want string) {
		t.Helper()
		id, _, err := svc.AddArtist(ctx, labArtist, ArtistAddOptions{LibraryFolderID: lfID}, domain.System)
		if err != nil {
			t.Fatal(err)
		}
		if got := mainFolderOf(t, s, id); got != want {
			t.Errorf("folder %q, want %q", got, want)
		}
		if _, err := svc.Remove(ctx, id, RemoveChoice{}, true, domain.System); err != nil {
			t.Fatal(err)
		}
	}
	add(lf.ID, "Lab Band")
	add(two.ID, "Lab.Band")
	add(lf.ID, "Lab Band")
	add(two.ID, "Lab.Band")
}

// The music in the folder found is on its tracks after the scan, at the first
// add and when the artist is deleted with its files kept and added again.
func TestAddArtistAgainFindsItsMusic(t *testing.T) {
	ctx := context.Background()
	svc, s, _, lf := musicService(t)
	song := filepath.Join(lf.Path, "Lab.Band", "Middle (2018)", "01 - Song m1.mp3")
	writeFile(t, song, "audio")
	for run := range 3 {
		id, _, err := svc.AddArtist(ctx, labArtist, ArtistAddOptions{}, domain.System)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.RefreshArtist(ctx, id, domain.System, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.RescanTitle(ctx, id, domain.System); err != nil {
			t.Fatal(err)
		}
		var n int
		if err := s.Read().QueryRow("SELECT count(*) FROM slots WHERE file_id IS NOT NULL AND state != 'removed' AND version_id IN (SELECT id FROM versions WHERE title_id = ?)", id).Scan(&n); err != nil || n != 1 {
			t.Errorf("run %d: %d tracks have a file (%v), want 1", run, n, err)
		}
		if _, err := svc.Remove(ctx, id, RemoveChoice{}, true, domain.System); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(song); err != nil {
			t.Fatal(err)
		}
	}
}

// The Library folder is listed while others can write, and not at all for an
// artist that is refused or brings its folder.
func TestAddArtistListsOutsideTheWrite(t *testing.T) {
	ctx := context.Background()
	svc, s, fm, _ := musicService(t)
	fm.artists[twinArtist] = metadata.Artist{MBID: twinArtist, Name: "Twin", Type: "group", Status: "running"}
	fm.artists[restArtist] = metadata.Artist{MBID: restArtist, Name: "The Rest", Type: "group", Status: "running"}
	listed := 0
	was := listForAdd
	t.Cleanup(func() { listForAdd = was })
	listForAdd = func(root, want string) FolderList {
		listed++
		if err := s.Write(ctx, func(*sql.Tx) error { return nil }); err != nil {
			t.Error(err)
		}
		return was(root, want)
	}
	if _, _, err := svc.AddArtist(ctx, labArtist, ArtistAddOptions{}, domain.System); err != nil || listed != 1 {
		t.Fatalf("listed %d times, err %v", listed, err)
	}
	var dup *ArtistAlreadyAddedError
	if _, _, err := svc.AddArtist(ctx, labArtist, ArtistAddOptions{}, domain.System); !errors.As(err, &dup) {
		t.Fatalf("already added: %v", err)
	}
	execAll(t, s, `INSERT INTO never_add (created_at, created_by, updated_at, updated_by, kind, source_ids, name) VALUES ('t','{}','t','{}','artist','{"musicbrainz":"`+twinArtist+`"}','x')`)
	if _, _, err := svc.AddArtist(ctx, twinArtist, ArtistAddOptions{}, domain.System); !errors.Is(err, ErrArtistNeverAdd) {
		t.Fatalf("never add: %v", err)
	}
	if _, _, err := svc.AddArtist(ctx, restArtist, ArtistAddOptions{WhyAdded: "import", Adopt: &MusicAdoption{FolderName: "Rest"}}, domain.System); err != nil {
		t.Fatal(err)
	}
	if listed != 1 {
		t.Fatalf("listed %d times", listed)
	}
}

// The files of a folder with a similar name say whose it is: by the ids in their
// tags, else by the names. Without tags the name of the folder decides.
func TestAddArtistReadsTheTagsOfASimilarFolder(t *testing.T) {
	ctx := context.Background()
	const theirID, ourID, various = "MUSICBRAINZ_ALBUMARTISTID=" + twinArtist, "MUSICBRAINZ_ALBUMARTISTID=" + labArtist, "MUSICBRAINZ_ALBUMARTISTID=" + variousArtistsID
	for _, c := range []struct {
		name, artist, disk string
		albums             []string // the tags of each album's file, separated by "|"
		loose              bool     // the files are not in album folders
		noTags             bool     // reading tags is off
		merged             bool     // the tags have the id asked for, MusicBrainz answers another
		theirs             bool
	}{
		{name: "their id", artist: "Lab Band", disk: "Lab Band!", albums: []string{theirID}, theirs: true},
		{name: "their id, our name", artist: "AIR", disk: "Air", albums: []string{theirID + "|ALBUMARTIST=AIR"}, theirs: true},
		{name: "their id, files loose", artist: "Lab Band", disk: "Lab Band!", albums: []string{theirID}, loose: true, theirs: true},
		{name: "our id", artist: "Lab Band", disk: "Lab.Band", albums: []string{ourID}},
		{name: "our id from before a merge", artist: "Lab Band", disk: "Lab.Band", albums: []string{ourID}, merged: true},
		{name: "our id, another name", artist: "Lab Band", disk: "Lab.Band", albums: []string{ourID + "|ALBUMARTIST=Old Name"}},
		{name: "our id beside a guest's", artist: "Lab Band", disk: "Lab.Band", albums: []string{ourID + " " + twinArtist}},
		{name: "mostly ours", artist: "Lab Band", disk: "Lab.Band", albums: []string{ourID, theirID, ourID}},
		{name: "half ours", artist: "Lab Band", disk: "Lab.Band", albums: []string{ourID, theirID}, theirs: true},
		{name: "their id on one of two", artist: "Lab Band", disk: "Lab.Band", albums: []string{"", theirID}, theirs: true},
		{name: "a compilation", artist: "Lab Band", disk: "Lab.Band", albums: []string{various + "|ARTIST=Someone"}},
		{name: "a compilation by name", artist: "Lab Band", disk: "Lab.Band", albums: []string{"ALBUMARTIST=Various Artists|ARTIST=Someone"}},
		{name: "their name has a sign", artist: "Live", disk: "Live!", albums: []string{"ALBUMARTIST=Live!"}, theirs: true},
		{name: "our name has a sign", artist: "Live!", disk: "Live", albums: []string{"ARTIST=Live"}, theirs: true},
		{name: "their name has an accent", artist: "Mother", disk: "Møther", albums: []string{"ARTIST=Møther"}, theirs: true},
		{name: "our name without its accents", artist: "Björk", disk: "Bjork", albums: []string{"ARTIST=Bjork"}},
		{name: "our name in other case", artist: "Lab Band", disk: "LAB BAND", albums: []string{"ARTIST=LAB BAND"}},
		{name: "our name with a guest", artist: "Lab Band", disk: "Lab.Band", albums: []string{"ARTIST=Lab Band feat. Someone"}},
		{name: "our name with a guest in brackets", artist: "Lab Band", disk: "Lab.Band", albums: []string{"ARTIST=Lab Band (ft. Someone)"}},
		{name: "straight quotes and hyphens", artist: "Lab’s Jay\u2010Z & Co", disk: "Labs Jay-Z and Co;Lab's Jay-Z and Co", albums: []string{"ARTIST=Lab's Jay-Z and Co"}},
		{name: "no tags", artist: "Live", disk: "Live!", albums: []string{""}},
		{name: "no files", artist: "Live", disk: "Live!"},
		{name: "reading tags is off", artist: "Lab Band", disk: "Lab Band!", albums: []string{theirID}, noTags: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			svc, s, fm, lf := musicService(t)
			a := metadata.Artist{MBID: labArtist, Name: c.artist, Type: "group", Status: "running"}
			if c.merged {
				a.MBID = restArtist
			}
			fm.artists[labArtist] = a
			if c.noTags {
				ns := mediafiles.NamingDefaults()
				ns.MusicReadTags = false
				if err := mediafiles.PutNamingSettings(ctx, s, ns, domain.System); err != nil {
					t.Fatal(err)
				}
			}
			disk := strings.Split(c.disk, ";")
			folder := disk[len(disk)-1]
			makeDirs(t, lf.Path, disk...)
			for i, tags := range c.albums {
				p := filepath.Join(lf.Path, folder, fmt.Sprintf("Album %d", i), "01.flac")
				if c.loose {
					p = filepath.Join(lf.Path, folder, "01.flac")
				}
				flacFile(t, p, 200000, 0, append([]string{"TITLE=Song"}, strings.Split(tags, "|")...)...)
			}
			id, _, err := svc.AddArtist(ctx, labArtist, ArtistAddOptions{}, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			got := mainFolderOf(t, s, id)
			if c.theirs && got == folder || !c.theirs && got != folder {
				t.Errorf("folder %q, on disk %q", got, folder)
			}
		})
	}
}

// A folder that can't be read is not taken for a similar name.
func TestAddArtistLeavesAFolderItCannotRead(t *testing.T) {
	if os.Geteuid() <= 0 {
		t.Skip("needs a user that folder permissions hold back")
	}
	svc, s, _, lf := musicService(t)
	makeDirs(t, lf.Path, "Lab.Band")
	dir := filepath.Join(lf.Path, "Lab.Band")
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	id, _, err := svc.AddArtist(context.Background(), labArtist, ArtistAddOptions{}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if got := mainFolderOf(t, s, id); got != "Lab Band" {
		t.Errorf("folder %q", got)
	}
}

// Another artist's tagged music, in a folder with a similar name, stays where it
// is when the artist added changes an album's Pressing and is deleted with its
// files. The artist's own tagged music is found and follows those choices.
func TestAddArtistLeavesOthersMusicAlone(t *testing.T) {
	ctx := context.Background()
	for _, own := range []bool{false, true} {
		t.Run(fmt.Sprintf("own=%v", own), func(t *testing.T) {
			svc, s, _, lf := musicService(t)
			folder, mbid := "Lab Band!", twinArtist
			if own {
				mbid = labArtist
			}
			var songs []string
			for i, f := range []string{"CD1/01 - Song 1.flac", "CD1/02 - Song 2.flac", "CD1/03 - Song 3.flac", "CD2/01 - Song 4.flac"} {
				p := filepath.Join(lf.Path, folder, "Old Days (2010)", filepath.FromSlash(f))
				flacFile(t, p, 200000, 0, "MUSICBRAINZ_ALBUMARTISTID="+mbid, fmt.Sprintf("TITLE=Song %d", i+1))
				songs = append(songs, p)
			}
			there := func() (n int) {
				for _, p := range songs {
					if _, err := os.Stat(p); err == nil {
						n++
					}
				}
				return n
			}
			id, _, err := svc.AddArtist(ctx, labArtist, ArtistAddOptions{}, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := svc.RefreshArtist(ctx, id, domain.System, nil); err != nil {
				t.Fatal(err)
			}
			if _, err := svc.RescanTitle(ctx, id, domain.System); err != nil {
				t.Fatal(err)
			}
			var linked int
			if err := s.Read().QueryRow("SELECT count(*) FROM slots WHERE file_id IS NOT NULL").Scan(&linked); err != nil || own != (linked > 0) {
				t.Fatalf("%d tracks linked (%v)", linked, err)
			}
			album := partOf(t, svc, id, rgOld)
			for _, mbid := range []string{relOldDx, relOldUS} {
				var pressing int64
				if err := s.Read().QueryRow("SELECT id FROM pressings WHERE part_id = ? AND mbid = ?", album, mbid).Scan(&pressing); err != nil {
					t.Fatal(err)
				}
				if _, err := svc.SetAlbum(ctx, album, nil, pressing, domain.System); err != nil {
					t.Fatal(err)
				}
				if n := there(); !own && n != 4 {
					t.Fatalf("%d of 4 songs left after a Pressing switch", n)
				}
			}
			if _, err := svc.Remove(ctx, id, RemoveChoice{DeleteFiles: true}, true, domain.System); err != nil {
				t.Fatal(err)
			}
			if n := there(); !own && n != 4 {
				t.Fatalf("%d of 4 songs left after the delete", n)
			}
		})
	}
}

// The folder of the naming setup is kept when it is a link, also with a real
// folder of a similar name beside it.
func TestAddArtistKeepsALinkedFolder(t *testing.T) {
	svc, s, _, lf := musicService(t)
	makeDirs(t, lf.Path, "LAB BAND")
	if err := os.Symlink(t.TempDir(), filepath.Join(lf.Path, "Lab Band")); err != nil {
		t.Skip(err)
	}
	id, _, err := svc.AddArtist(context.Background(), labArtist, ArtistAddOptions{}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if got := mainFolderOf(t, s, id); got != "Lab Band" {
		t.Errorf("folder %q", got)
	}
}

// A folder that holds another artist's folder is not taken for a similar name.
func TestAddArtistLeavesAFolderOfFolders(t *testing.T) {
	ctx := context.Background()
	svc, s, fm, lf := musicService(t)
	fm.artists[twinArtist] = metadata.Artist{MBID: twinArtist, Name: "ROCK", Type: "group", Status: "running"}
	makeDirs(t, lf.Path, "Rock/Lab Band")
	if _, _, err := svc.AddArtist(ctx, labArtist, ArtistAddOptions{WhyAdded: "import", Adopt: &MusicAdoption{FolderName: "Rock/Lab Band"}}, domain.System); err != nil {
		t.Fatal(err)
	}
	id, _, err := svc.AddArtist(ctx, twinArtist, ArtistAddOptions{}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if got := mainFolderOf(t, s, id); got != "ROCK" {
		t.Errorf("folder %q", got)
	}
}
