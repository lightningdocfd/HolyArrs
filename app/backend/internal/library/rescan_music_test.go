package library

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A music file edited outside HolyArrs (new tags) gets its new size and
// modified time from a rescan of the Library and of its artist alone, and
// nothing else about it changes. Change path then accepts it. A track that
// did not change is not written.
func TestRescanStoresChangedMusicSize(t *testing.T) {
	const edited = "Lab Band/Old Days (2010)/CD1/01 - Song 1.flac"
	ctx := context.Background()
	for _, c := range []struct {
		name   string
		rescan func(*Service, mediafiles.LibraryFolder, int64) error
	}{
		{"whole Library", func(svc *Service, _ mediafiles.LibraryFolder, _ int64) error {
			_, err := svc.Rescan(ctx, domain.System)
			return err
		}},
		{"one artist", func(svc *Service, lf mediafiles.LibraryFolder, titleID int64) error {
			left := 0
			return svc.rescanFolder(ctx, lf, titleID, &RescanResult{}, &left, domain.System)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			svc, s, _, lf := musicService(t)
			labMusicFolder(t, lf.Path)
			res, err := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Lab Band", ID: "mbid:" + labArtist}}, domain.System)
			if err != nil || res[0].Error != "" {
				t.Fatalf("adopt: %+v %v", res, err)
			}
			tracks := func() map[string]mediafiles.File {
				t.Helper()
				fs, err := database.Select[mediafiles.File](ctx, s.Read(), "files", "origin = 'adopted'")
				if err != nil {
					t.Fatal(err)
				}
				m := map[string]mediafiles.File{}
				for _, f := range fs {
					m[f.RelativePath] = f
				}
				return m
			}
			// Later than the adoption, so a write shows in updated_at.
			at := svc.now()
			rescan := func() {
				t.Helper()
				at = at.Add(time.Hour)
				svc.Now = func() time.Time { return at }
				if err := c.rescan(svc, lf, res[0].TitleID); err != nil {
					t.Fatal(err)
				}
			}
			p := filepath.Join(lf.Path, filepath.FromSlash(edited))
			before := tracks()
			// Twice: the second edit is seen against the first one's stamp.
			for _, content := range []string{"audio with longer tags than it was adopted with", "audio, short tags"} {
				writeFile(t, p, content)
				rescan()
				fi, err := os.Stat(p)
				if err != nil {
					t.Fatal(err)
				}
				after := tracks()
				got := after[edited]
				if got.Size != fi.Size() || !videoFactsUnchanged(got.MediaInfo, fi) {
					t.Fatalf("stored size %d, facts %v; on disk %d bytes, modified %s", got.Size, got.MediaInfo,
						fi.Size(), strconv.FormatInt(fi.ModTime().UnixNano(), 10))
				}
				was := before[edited]
				if !reflect.DeepEqual(got.Quality, was.Quality) || !reflect.DeepEqual(got.Languages, was.Languages) ||
					!reflect.DeepEqual(got.SlotIDs, was.SlotIDs) || !reflect.DeepEqual(got.ReleaseName, was.ReleaseName) || got.State != "present" {
					t.Fatalf("more than the size changed:\n got %+v\nwant %+v", got, was)
				}
				for rel, f := range after {
					if rel != edited && !reflect.DeepEqual(f, before[rel]) {
						t.Fatalf("unchanged track written:\n got %+v\nwant %+v", f, before[rel])
					}
				}
			}
			stored := tracks()
			rescan()
			if again := tracks(); !reflect.DeepEqual(again, stored) {
				t.Fatalf("a rescan with nothing changed wrote a track:\n got %+v\nwant %+v", again, stored)
			}

			to := t.TempDir()
			if err := os.CopyFS(to, os.DirFS(lf.Path)); err != nil {
				t.Fatal(err)
			}
			_, err = ChangeFolderPath(ctx, s, lf.ID, to, nil, domain.System)
			if pe := (*PathFileError)(nil); errors.As(err, &pe) {
				t.Fatalf("Change path refused the edited track: %v", err)
			} else if err != nil {
				t.Fatal(err)
			}
		})
	}
}
