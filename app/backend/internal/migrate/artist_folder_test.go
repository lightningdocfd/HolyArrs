package migrate

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

const (
	folderArtist = "056e4f3e-d505-4dad-8ec1-d04f521cbb56"
	folderAlbum  = "11111111-1111-1111-1111-111111111111"
)

// oneAlbumArtist answers with one artist who has one album.
type oneAlbumArtist struct{ metadata.ArtistProvider }

func (oneAlbumArtist) Artist(context.Context, string) (metadata.Artist, error) {
	return metadata.Artist{MBID: folderArtist, Name: "Artist", Status: "running",
		Albums: []metadata.Album{{MBID: folderAlbum, Name: "Album", PrimaryType: "album", ReleaseDate: "2001-01-01"}}}, nil
}

func (oneAlbumArtist) Pressings(context.Context, string) ([]metadata.Pressing, error) {
	return []metadata.Pressing{}, nil
}

// lidarrFolderLab reads a Lidarr with one artist, whose music folder is on
// this server and not a Library folder yet.
func lidarrFolderLab(t *testing.T) (l *moveLab, music string) {
	t.Helper()
	l = newMoveLab(t)
	l.mv.Library.Artists = oneAlbumArtist{}
	music = filepath.Join(t.TempDir(), "songs")
	if err := os.MkdirAll(filepath.Join(music, "Artist", "Album (2001)"), 0o755); err != nil {
		t.Fatal(err)
	}
	lidarr := &Snapshot{Kind: Lidarr, Version: "3.1.0", Via: ViaAPI,
		Folders: []Folder{{Path: "/music"}},
		MetadataProfiles: []Named{{ID: 2, Name: "Standard", Settings: map[string]any{
			"primaryalbumtypes":   []any{map[string]any{"name": "Album", "allowed": true}},
			"secondaryalbumtypes": []any{map[string]any{"name": "Studio", "allowed": true}},
			"releasestatuses":     []any{map[string]any{"name": "Official", "allowed": true}},
		}}},
		Titles: []Title{{SourceID: 7, Kind: "artist", Name: "Artist", IDs: map[string]string{"musicbrainz": folderArtist},
			Path: "/music/Artist", Monitored: true, Extra: map[string]any{"new_albums": "new", "metadata_profile_id": int64(2)},
			MusicAlbums: []MusicAlbum{{MBID: folderAlbum, Monitored: false}}}},
	}
	lidarr.finish()
	saved, err := Save(context.Background(), l.st, 1, lidarr)
	if err != nil {
		t.Fatal(err)
	}
	l.snaps = append(l.snaps, saved.ID)
	l.rules = append(l.rules, PathRule{From: "/music", To: filepath.ToSlash(music)})
	return l, music
}

const folderArtistKey = "title:artist:mbid:" + folderArtist

// The music Library folder comes over in the same run as its artists: the
// plan and the dry run say the artist uses its folder, as the real run does,
// not that it is left out.
func TestDryRunArtistInAMusicFolderThisRunAdds(t *testing.T) {
	l, music := lidarrFolderLab(t)
	ctx := context.Background()
	p := l.plan(t)
	l.mv.PreviewTitles(ctx, p)
	dir := filepath.ToSlash(filepath.Join(music, "Artist"))
	if it := item(t, p, GroupTitles, folderArtistKey); !strings.Contains(it.Detail, "uses the folder "+dir) {
		t.Fatalf("plan: %s", it.Detail)
	}
	dry := lineOf(t, l.mv.Run(ctx, 0, p, true, domain.Actor{Kind: "user", ID: 1}, nil), folderArtistKey)
	if dry.Result != ResAdopt || dry.Attention != "" || !strings.Contains(dry.Detail, dir) {
		t.Fatalf("dry %+v", dry)
	}
	mv := l.move(t, Choices{})
	if got := lineOf(t, mv.Report, folderArtistKey); got.Result != ResAdopted || got.Attention != "" || !strings.Contains(got.Detail, dir) {
		t.Fatalf("move %+v", got)
	}
	if n := l.count(t, `SELECT count(*) FROM titles t JOIN versions v ON v.title_id = t.id JOIN library_folders lf ON lf.id = v.library_folder_id
		WHERE t.kind = 'artist' AND t.state = 'active' AND lf.kind = 'music' AND lf.path = ?`, music); n != 1 {
		t.Fatalf("%d artists in the music Library folder, want 1", n)
	}
}

// An artist stays behind in the plan, the dry run and the real run when its
// music folder does: that folder alone, or every Library folder.
func TestDryRunArtistUnderALeftFolderIsLeftOut(t *testing.T) {
	for name, ch := range map[string]Choices{
		"this folder":  {LeaveFolders: []string{"/music"}},
		"every folder": {Skip: []string{GroupFolders}},
	} {
		t.Run(name, func(t *testing.T) {
			l, music := lidarrFolderLab(t)
			ctx := context.Background()
			ch.PathRules, ch.People = l.rules, l.people
			p := l.planWith(t, ch)
			l.mv.PreviewTitles(ctx, p)
			if it := item(t, p, GroupTitles, folderArtistKey); !strings.Contains(it.Detail, "left out") {
				t.Fatalf("plan: %s", it.Detail)
			}
			dry := l.mv.Run(ctx, 0, p, true, domain.Actor{Kind: "user", ID: 1}, nil)
			mv := l.move(t, ch)
			for run, rep := range map[string]*Report{"dry": dry, "move": mv.Report} {
				if got := lineOf(t, rep, folderArtistKey); got.Result != ResSkipped || got.Attention != AttnUnchecked || got.Folder != filepath.ToSlash(music) {
					t.Fatalf("%s %+v", run, got)
				}
			}
			if n := l.count(t, "SELECT count(*) FROM titles WHERE kind = 'artist'"); n != 0 {
				t.Fatalf("%d artists added from a left folder", n)
			}
		})
	}
}
