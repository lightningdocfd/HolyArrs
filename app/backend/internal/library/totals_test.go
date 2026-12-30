package library

import (
	"context"
	"database/sql"
	"reflect"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// TestAlbumsBatchMatchesOne: the batched Albums answers what AlbumOf
// answers album by album, and Totals adds up to the same counts.
func TestAlbumsBatchMatchesOne(t *testing.T) {
	svc, s, _, _ := musicService(t)
	id := addLabArtist(t, svc, AlbumsAll)
	ctx := context.Background()
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`UPDATE slots SET state = 'in_library' WHERE id = (SELECT min(id) FROM slots)`); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE slots SET state = 'searching' WHERE id = (SELECT max(id) FROM slots)`); err != nil {
			return err
		}
		// One more track whose file is gone from disk.
		var slot, version int64
		if err := tx.QueryRow(`SELECT id, version_id FROM slots WHERE state != 'in_library' ORDER BY id LIMIT 1`).Scan(&slot, &version); err != nil {
			return err
		}
		f := &mediafiles.File{SlotIDs: []int64{slot}, VersionID: version, RelativePath: "gone.flac", Size: 1, AddedAt: now, Languages: []string{},
			MediaInfo: map[string]any{}, Origin: "imported", PlacedBy: "hardlink", Role: "main", State: "missing"}
		if _, err := database.Insert(tx, "files", f, domain.System); err != nil {
			return err
		}
		_, err := tx.Exec(`UPDATE slots SET state = 'in_library', file_id = ? WHERE id = ?`, f.ID, slot)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	sums, err := Albums(ctx, s.Read(), id)
	if err != nil || len(sums) == 0 {
		t.Fatalf("albums %v %v", sums, err)
	}
	parts, err := database.Select[mediafiles.Part](ctx, s.Read(), "parts", "title_id = ? AND kind = 'album'", id)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[int64]mediafiles.Part{}
	for _, p := range parts {
		byID[p.ID] = p
	}
	var want ArtistTotals
	want.Albums = len(sums)
	for _, a := range sums {
		one, err := AlbumOf(ctx, s.Read(), byID[a.ID])
		if err != nil || !reflect.DeepEqual(one, a) {
			t.Fatalf("batched %+v, one by one %+v (%v)", a, one, err)
		}
		if a.Included {
			want.Included++
			if a.ReleaseDate != nil && a.ReleaseDate.After(now) && (want.NextRelease == nil || a.ReleaseDate.Before(*want.NextRelease)) {
				d := *a.ReleaseDate
				want.NextRelease = &d
			}
			if a.ReleaseDate != nil && !a.ReleaseDate.After(now) && (want.LastRelease == nil || a.ReleaseDate.After(*want.LastRelease)) {
				d := *a.ReleaseDate
				want.LastRelease = &d
			}
		}
		if !a.Included || a.Dropped {
			continue
		}
		want.Tracks += a.Tracks
		want.InLibrary += a.InLibrary
		want.FileMissing += a.FileMissing
		want.Missing += a.Missing
		want.NotOutYet += a.NotOutYet
		want.BetterWanted += a.BetterWanted
	}
	if want.InLibrary == 0 || want.Missing == 0 || want.FileMissing != 1 {
		t.Fatalf("test data too thin: %+v", want)
	}
	got, err := Totals(ctx, s.Read(), id, now)
	if err != nil {
		t.Fatal(err)
	}
	if (got.NextRelease == nil) != (want.NextRelease == nil) || (got.NextRelease != nil && !got.NextRelease.Equal(*want.NextRelease)) {
		t.Fatalf("next release %v, want %v", got.NextRelease, want.NextRelease)
	}
	if (got.LastRelease == nil) != (want.LastRelease == nil) || (got.LastRelease != nil && !got.LastRelease.Equal(*want.LastRelease)) {
		t.Fatalf("last release %v, want %v", got.LastRelease, want.LastRelease)
	}
	got.NextRelease, want.NextRelease, got.LastRelease, want.LastRelease = nil, nil, nil, nil
	if got != want {
		t.Fatalf("totals %+v, want %+v", got, want)
	}
}
