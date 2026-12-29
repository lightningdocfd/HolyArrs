package migrate

import (
	"context"
	"database/sql"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// lidarrGoneLab is lidarrFolderLab with the old music folder not on this
// server at all, and a music Library folder here to come over into.
func lidarrGoneLab(t *testing.T, lookOnly bool) (l *moveLab, here string) {
	t.Helper()
	l, _ = lidarrFolderLab(t)
	l.rules = l.rules[:len(l.rules)-1] // /music leads nowhere
	here = filepath.Join(t.TempDir(), "here")
	if err := os.MkdirAll(here, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := library.AddFolder(context.Background(), l.st, library.FolderInput{Path: here, Kind: "music", Label: "here", LookOnly: lookOnly}, nil, domain.System); err != nil {
		t.Fatal(err)
	}
	return l, here
}

// artistLines are the artist's lines in the plan's preview, the dry run
// and the real run.
func artistLines(t *testing.T, l *moveLab) (plan string, dry, moved Line, mv Move) {
	t.Helper()
	ctx := context.Background()
	p := l.plan(t)
	l.mv.PreviewTitles(ctx, p)
	plan = item(t, p, GroupTitles, folderArtistKey).Detail
	dry = lineOf(t, l.mv.Run(ctx, 0, p, true, domain.Actor{Kind: "user", ID: 1}, nil), folderArtistKey)
	mv = l.move(t, Choices{})
	return plan, dry, lineOf(t, mv.Report, folderArtistKey), mv
}

// An artist whose old music folder this server cannot see comes over as
// wanted into the music Library folder here, needing attention, as movies
// and shows do. A folder of the same name already here is not touched, and
// Lidarr's album choices are kept. Undo takes the artist out again.
func TestArtistUnderUnreachableRootComesOverWanted(t *testing.T) {
	l, here := lidarrGoneLab(t, false)
	song := filepath.Join(here, "Artist", "Album (2001)", "01 Song.flac")
	if err := os.MkdirAll(filepath.Dir(song), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(song, []byte("song"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan, dry, got, mv := artistLines(t, l)
	if !strings.Contains(plan, "needs attention") || plan != dry.Detail {
		t.Fatalf("plan says %q, the dry run %q", plan, dry.Detail)
	}
	for run, line := range map[string]Line{ResCreate: dry, ResCreated: got} {
		if line.Result != run || line.Attention != AttnUnreachable || line.Folder != "/music" || !strings.Contains(line.Detail, filepath.ToSlash(here)) {
			t.Fatalf("want %s: %+v", run, line)
		}
	}
	const inHere = `SELECT count(*) FROM titles t JOIN versions v ON v.title_id = t.id JOIN library_folders lf ON lf.id = v.library_folder_id
		WHERE t.kind = 'artist' AND t.state = 'active' AND lf.path = ?`
	if n := l.count(t, inHere, here); n != 1 {
		t.Fatalf("%d artists in the music Library folder here, want 1", n)
	}
	if n := l.count(t, "SELECT count(*) FROM parts WHERE kind = 'album' AND keep_up_to_date = 1"); n != 0 {
		t.Fatalf("%d albums wanted that Lidarr did not watch", n)
	}
	l.undo(t, mv.ID)
	if n := l.count(t, inHere, here); n != 0 {
		t.Fatalf("%d artists after undo", n)
	}
	if b, err := os.ReadFile(song); err != nil || string(b) != "song" {
		t.Fatalf("the song already here changed: %q %v", b, err)
	}
}

// With only a look-only music folder here, the artist comes over and is
// never searched for.
func TestArtistUnderUnreachableRootInLookOnlyFolder(t *testing.T) {
	l, _ := lidarrGoneLab(t, true)
	_, dry, got, _ := artistLines(t, l)
	if dry.Result != ResCreate || got.Result != ResCreated {
		t.Fatalf("dry %+v, move %+v", dry, got)
	}
	if n := l.count(t, "SELECT count(*) FROM versions WHERE keep_up_to_date = 1"); n != 0 {
		t.Fatalf("%d copies kept up to date in a look-only folder", n)
	}
}

// A music folder this same run adds takes the artist too: the dry run
// counts it, as the real run then finds it.
func TestArtistUnderUnreachableRootUsesAComingMusicFolder(t *testing.T) {
	l, music := lidarrFolderLab(t)
	gone := &Snapshot{Kind: Lidarr, Version: "3.1.0", Via: ViaAPI, Folders: []Folder{{Path: "/music"}, {Path: "/gone"}},
		Titles: []Title{{SourceID: 7, Kind: "artist", Name: "Artist", IDs: map[string]string{"musicbrainz": folderArtist}, Path: "/gone/Artist", Monitored: true}}}
	gone.finish()
	saved, err := Save(context.Background(), l.st, 1, gone)
	if err != nil {
		t.Fatal(err)
	}
	l.snaps[len(l.snaps)-1] = saved.ID
	_, dry, got, _ := artistLines(t, l)
	if dry.Result != ResCreate || got.Result != ResCreated || !strings.Contains(dry.Detail, filepath.ToSlash(music)) || !strings.Contains(got.Detail, filepath.ToSlash(music)) {
		t.Fatalf("dry %+v, move %+v", dry, got)
	}
}

// With no music folder here the artist stays behind, and the line names the
// folder kind to add.
func TestArtistWithNoMusicFolderHereIsNotFound(t *testing.T) {
	l, _ := lidarrFolderLab(t)
	l.rules = l.rules[:len(l.rules)-1] // /music leads nowhere
	_, dry, got, _ := artistLines(t, l)
	for _, line := range []Line{dry, got} {
		if line.Result != ResNotFound || !strings.Contains(line.Detail, "there is no music Library folder here") {
			t.Fatalf("%+v", line)
		}
	}
	if n := l.count(t, "SELECT count(*) FROM titles WHERE kind = 'artist'"); n != 0 {
		t.Fatalf("%d artists added with no music folder", n)
	}
}

// manyKinds answers with an artist who has an album and an EP.
type manyKinds struct{ oneAlbumArtist }

const folderEP = "22222222-2222-2222-2222-222222222222"

func (m manyKinds) Artist(ctx context.Context, id string) (metadata.Artist, error) {
	a, err := m.oneAlbumArtist.Artist(ctx, id)
	a.Albums = append(a.Albums, metadata.Album{MBID: folderEP, Name: "Extra", PrimaryType: "ep", ReleaseDate: "2002-01-01"})
	return a, err
}

// An EP is not wanted when Lidarr's profile took albums only, now or after
// the next refresh.
func TestWantedArtistKeepsLidarrsAlbumKinds(t *testing.T) {
	l, _ := lidarrGoneLab(t, false)
	l.mv.Library.Artists = manyKinds{}
	artistLines(t, l)
	const eps = "SELECT count(*) FROM parts WHERE json_extract(source_ids, '$.musicbrainz') = ? AND (keep_up_to_date = 1 OR included = 1)"
	if n := l.count(t, eps, folderEP); n != 0 {
		t.Fatal("the EP is wanted after the import")
	}
	id := int64(l.count(t, "SELECT id FROM titles WHERE kind = 'artist'"))
	if _, err := l.mv.Library.RefreshArtist(context.Background(), id, domain.System, nil); err != nil {
		t.Fatal(err)
	}
	if n := l.count(t, eps, folderEP); n != 0 {
		t.Fatal("the EP is wanted after a refresh")
	}
}

// relinkLab is an artist brought in as wanted, whose real folder is then
// made visible with a path rule, as the report advises.
func relinkLab(t *testing.T) (l *moveLab, found string) {
	t.Helper()
	l, _ = lidarrGoneLab(t, false)
	artistLines(t, l)
	found = filepath.Join(t.TempDir(), "real")
	onDiskFile(t, filepath.Join(found, "Artist", "Album (2001)", "01 Song.flac"))
	l.rules = append(l.rules, PathRule{From: "/music", To: filepath.ToSlash(found)})
	return l, found
}

const artistsIn = `SELECT count(*) FROM titles t JOIN versions v ON v.title_id = t.id JOIN library_folders lf ON lf.id = v.library_folder_id
	WHERE t.kind = 'artist' AND t.state = 'active' AND v.folder_name = 'Artist' AND lf.path = ?`

// "Fix its folder or add a path rule" and import again: the empty artist
// takes its real folder, and the dry run says so first.
func TestWantedArtistTakesItsFolderOnTheNextImport(t *testing.T) {
	l, found := relinkLab(t)
	_, dry, got, _ := artistLines(t, l)
	dir := filepath.ToSlash(filepath.Join(found, "Artist"))
	if dry.Result != ResAdopt || !strings.Contains(dry.Detail, dir) || got.Result != ResAdopted || !strings.Contains(got.Detail, dir) || got.Attention != "" {
		t.Fatalf("dry %+v, move %+v", dry, got)
	}
	if n := l.count(t, artistsIn, found); n != 1 {
		t.Fatalf("%d artists in the real folder, want 1", n)
	}
	if n := l.count(t, "SELECT count(*) FROM titles WHERE kind = 'artist'"); n != 1 {
		t.Fatalf("%d artists, want 1", n)
	}
}

// A real folder another artist here owns is never taken over.
func TestWantedArtistNeverTakesAnotherArtistsFolder(t *testing.T) {
	l, found := relinkLab(t)
	ctx := context.Background()
	lf, err := library.AddFolder(ctx, l.st, library.FolderInput{Path: found, Kind: "music", Label: "real"}, nil, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	err = l.st.Write(ctx, func(tx *sql.Tx) error {
		id, err := database.Insert(tx, "titles", &mediafiles.Title{Kind: "artist", Name: "Other", SortName: "other", Aliases: []string{},
			SourceIDs: map[string]string{"musicbrainz": "a0000000-0000-0000-0000-000000000002"}, MetadataSource: "musicbrainz",
			NewPartsPolicy: "all", ReleaseGate: "released", MusicTypes: []string{}, MusicSecondary: []string{}, MusicStatuses: []string{},
			WhyAdded: "import", Artwork: []string{}, Status: "running", State: "active", GateDriver: "none"}, domain.System)
		if err != nil {
			return err
		}
		var rules int64
		if err := tx.QueryRow("SELECT id FROM pick_rules LIMIT 1").Scan(&rules); err != nil {
			return err
		}
		_, err = database.Insert(tx, "versions", &mediafiles.Version{TitleID: id, Label: "Main", PickRulesID: rules, LibraryFolderID: lf.ID, FolderName: "Artist", IsMain: true}, domain.System)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	r := &run{m: l.mv, ctx: ctx}
	id := r.id("SELECT id FROM titles WHERE name = 'Artist'")
	if vid, _ := r.emptyMain(id, &TitlePlan{Kind: "artist", Library: filepath.ToSlash(found), Folder: "Artist"}); id == 0 || vid != 0 {
		t.Fatalf("artist %d would take another artist's folder (version %d)", id, vid)
	}
}

// oneSong answers with an album that has one track.
type oneSong struct{ oneAlbumArtist }

func (oneSong) Pressings(context.Context, string) ([]metadata.Pressing, error) {
	return []metadata.Pressing{{MBID: "33333333-3333-3333-3333-333333333333", Name: "Album", Status: "official", Date: "2001-01-01",
		Tracks: []metadata.Track{{ID: "55555555-5555-5555-5555-555555555555", RecordingID: "44444444-4444-4444-4444-444444444444", Disc: 1, Number: 1, Position: 1, Name: "Song", LengthMS: 1000}}}}, nil
}

// The songs in the real folder are linked where they are on the next
// import, unchanged, and a third import leaves the artist alone.
func TestWantedArtistsSongsAreLinkedOnTheNextImport(t *testing.T) {
	l, _ := lidarrGoneLab(t, false)
	l.mv.Library.Artists = oneSong{}
	artistLines(t, l)
	found := filepath.Join(t.TempDir(), "found")
	song := filepath.Join(found, "Artist", "Album (2001)", "01 Song.flac")
	onDiskFile(t, song)
	was, _ := os.ReadFile(song)
	l.rules = append(l.rules, PathRule{From: "/music", To: filepath.ToSlash(found)})
	_, _, got, _ := artistLines(t, l)
	if got.Result != ResAdopted {
		t.Fatalf("%+v", got)
	}
	const songs = `SELECT count(*) FROM files f JOIN versions v ON v.id = f.version_id JOIN titles t ON t.id = v.title_id
		WHERE t.kind = 'artist' AND f.state = 'present' AND f.role = 'main' AND json_array_length(f.slot_ids) = 1`
	if n := l.count(t, songs); n != 1 {
		t.Fatalf("%d songs linked, want 1", n)
	}
	if b, err := os.ReadFile(song); err != nil || string(b) != string(was) {
		t.Fatalf("the song changed: %v", err)
	}
	if _, _, got, _ = artistLines(t, l); got.Result != ResAlready {
		t.Fatalf("third import: %+v", got)
	}
	if n := l.count(t, songs); n != 1 {
		t.Fatalf("%d songs after the third import, want 1", n)
	}
}

// A movie brought in as wanted takes its real folder the same way.
func TestWantedMovieTakesItsFolderOnTheNextImport(t *testing.T) {
	l := newMoveLabWith(t, func(radarr, _, _ *Snapshot) {
		radarr.Folders = append(radarr.Folders, Folder{Path: "/movies-other"})
		radarr.Titles = append(radarr.Titles, Title{SourceID: 2, Kind: "movie", Name: "The Matrix Reloaded", Year: 2003,
			IDs: map[string]string{"tmdb": "604"}, Path: "/movies-other/The Matrix Reloaded (2003)", Monitored: true, ProfileID: 2})
	})
	reloadedMeta(l)
	if got := lineOf(t, l.move(t, Choices{}).Report, reloaded); got.Attention != AttnUnreachable {
		t.Fatalf("first %+v", got)
	}
	found := filepath.Join(t.TempDir(), "found")
	onDiskFile(t, filepath.Join(found, "The Matrix Reloaded (2003)", "The.Matrix.Reloaded.2003.1080p.mkv"))
	l.rules = append(l.rules, PathRule{From: "/movies-other", To: filepath.ToSlash(found)})
	dry := lineOf(t, l.mv.Run(context.Background(), 0, l.plan(t), true, domain.Actor{Kind: "user", ID: 1}, nil), reloaded)
	got := lineOf(t, l.move(t, Choices{}).Report, reloaded)
	if dry.Result != ResAdopt || got.Result != ResAdopted || !strings.Contains(got.Detail, filepath.ToSlash(found)) {
		t.Fatalf("dry %+v, move %+v", dry, got)
	}
	if n := l.count(t, linkedReloaded); n != 1 {
		t.Fatalf("%d files linked, want 1", n)
	}
	if got := lineOf(t, l.move(t, Choices{}).Report, reloaded); got.Result != ResAlready {
		t.Fatalf("third %+v", got)
	}
}

// So does a show.
func TestWantedShowTakesItsFolderOnTheNextImport(t *testing.T) {
	l, _, _ := mediaLab(t)
	l.mv.Library.Shows = metadata.ShowSources{"tmdb": &manyShows{list: []metadata.Show{{Source: "tmdb", Name: "Severance", Year: 2022,
		IDs: map[string]string{"tmdb": "95396", "tvdb": "371980"}, Episodes: []metadata.Episode{{Season: 1, Number: 1, Name: "Good News About Hell", ID: "e1"}}}}}}
	if got := lineOf(t, l.move(t, Choices{PathRules: []PathRule{}, People: l.people}).Report, severance); got.Attention != AttnUnreachable {
		t.Fatalf("first %+v", got)
	}
	folder := path.Base(filepath.ToSlash(titleFolder(t, l, severance)))
	found := filepath.Join(t.TempDir(), "found")
	onDiskFile(t, filepath.Join(found, folder, "Season 01", "Severance S01E01.mkv"))
	ch := Choices{PathRules: []PathRule{{From: "/old/tv", To: filepath.ToSlash(found)}}, People: l.people}
	dry := lineOf(t, l.mv.Run(context.Background(), 0, l.planWith(t, ch), true, domain.Actor{Kind: "user", ID: 1}, nil), severance)
	got := lineOf(t, l.move(t, ch).Report, severance)
	if dry.Result != ResAdopt || got.Result != ResAdopted || !strings.Contains(got.Detail, filepath.ToSlash(found)) {
		t.Fatalf("dry %+v, move %+v", dry, got)
	}
	if n := l.count(t, `SELECT count(*) FROM files f JOIN versions v ON v.id = f.version_id JOIN titles t ON t.id = v.title_id
		WHERE t.kind = 'show' AND f.state = 'present' AND json_array_length(f.slot_ids) = 1`); n != 1 {
		t.Fatalf("%d episodes linked, want 1", n)
	}
}

// titleFolder is the old app's folder name of a title in the plan.
func titleFolder(t *testing.T, l *moveLab, key string) string {
	t.Helper()
	return item(t, l.planWith(t, Choices{People: l.people}), GroupTitles, key).Title.Folder
}

// An old folder with no media in it never moves a title away from the
// Library folder it is in, which the owner may have picked since.
func TestWantedMovieStaysWhenItsOldFolderIsEmpty(t *testing.T) {
	l, _, movies := mediaLab(t)
	if got := lineOf(t, l.move(t, Choices{PathRules: []PathRule{}, People: l.people}).Report, reloaded); got.Attention != AttnUnreachable {
		t.Fatalf("first %+v", got)
	}
	found := filepath.Join(t.TempDir(), "found")
	if err := os.MkdirAll(filepath.Join(found, "The Matrix Reloaded (2003)"), 0o755); err != nil {
		t.Fatal(err)
	}
	ch := Choices{PathRules: []PathRule{{From: "/old/movies", To: filepath.ToSlash(found)}}, People: l.people}
	dry := lineOf(t, l.mv.Run(context.Background(), 0, l.planWith(t, ch), true, domain.Actor{Kind: "user", ID: 1}, nil), reloaded)
	if got := lineOf(t, l.move(t, ch).Report, reloaded); got.Result != ResAlready || dry.Result != ResAlready {
		t.Fatalf("dry %+v, move %+v", dry, got)
	}
	if n := l.count(t, `SELECT count(*) FROM titles t JOIN versions v ON v.title_id = t.id JOIN library_folders lf ON lf.id = v.library_folder_id
		WHERE json_extract(t.source_ids, '$.tmdb') = '604' AND lf.path = ?`, movies); n != 1 {
		t.Fatal("the movie left its Library folder")
	}
}
