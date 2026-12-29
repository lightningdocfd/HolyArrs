package library

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// The import, the scan and linking a folder by hand read the recording id of
// files whose names say another track than their numbers.
func TestRecordingNamesTheTrack(t *testing.T) {
	const want = "01 - Lied B.mp3 = Song m2; 02 - Lied A.mp3 = Song m1"
	for _, way := range []string{"import", "scan", "folder"} {
		i := bonusWorld(t, nil, false)
		for n, song := range map[string]string{"01 - Lied B": "Song m2", "02 - Lied A": "Song m1"} {
			rec := map[string]string{"Song m1": "00000001-0000-4000-8000-000000000001", "Song m2": "00000001-0000-4000-8000-000000000002"}[song]
			if err := i.s.Write(context.Background(), func(tx *sql.Tx) error {
				_, err := tx.Exec("UPDATE items SET recording_id = ? WHERE kind = 'track' AND name = ?", rec, song)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			id3File(t, filepath.Join(i.lf.Path, "Lab Band", "Middle (2018)", n+".mp3"), 100, [2]string{"TXXX", "MusicBrainz Track Id\x00" + rec})
		}
		switch way {
		case "import":
			i.run(t)
		case "scan":
			i.scan(t)
		case "folder":
			var part int64
			if err := i.s.Read().QueryRow("SELECT part_id FROM items WHERE kind = 'track' AND name = 'Song m1'").Scan(&part); err != nil {
				t.Fatal(err)
			}
			if _, err := i.svc.LinkAlbumFolder(context.Background(), part, "Middle (2018)", domain.System); err != nil {
				t.Fatal(err)
			}
		}
		if got := i.links(t); got != want {
			t.Errorf("%s:\n %s\nwant\n %s", way, got, want)
		}
	}
}
