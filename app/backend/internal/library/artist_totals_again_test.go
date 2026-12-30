package library

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// An edition kept as its own album goes from the source's list and comes
// back: its files count at once, also when its editions can't be read then.
func TestArtistTotalsCountAKeptEditionListedAgain(t *testing.T) {
	svc, s, fm, _ := musicService(t)
	ctx := context.Background()
	id := addLabArtist(t, svc, AlbumsAll)
	main := albumsOf(t, s, id)[rgOld].ID
	e, err := svc.KeepEdition(ctx, main, pressingOf(t, s, main, relOldDx).ID, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	for i, tr := range tracksOf(t, s, e.ID) {
		holdTrackAs(t, s, id, tr, "Lab Band/kept "+string(rune('a'+i))+".flac")
	}
	refresh := func() {
		t.Helper()
		if _, err := svc.RefreshArtist(ctx, id, domain.System, nil); err != nil {
			t.Log("refresh:", err)
		}
	}
	fm.mu.Lock()
	all := fm.pressings[rgOld]
	fm.pressings[rgOld] = all[:2]
	fm.mu.Unlock()
	refresh()
	if tr := tracksOf(t, s, e.ID); len(tr) != 4 || !tr[0].Dropped {
		t.Fatalf("edition not dropped: %+v", tr)
	}
	fm.mu.Lock()
	fm.pressings[rgOld] = all
	fm.pressErr = map[string]error{rgOld: errors.New("busy")}
	fm.mu.Unlock()
	refresh()
	if tracks, have, state := albumCounts(t, s, id, e.ID); tracks != 4 || have != 4 || state != "complete" {
		t.Errorf("kept edition %d/%d %s, want 4/4 complete", have, tracks, state)
	}
}

// An included release the source no longer lists is not one whose tracks are
// still to come: the artist page would wait for them.
func TestArtistTotalsIncludedLeavesOutAnUnlistedRelease(t *testing.T) {
	svc, s, _, _ := musicService(t)
	ctx := context.Background()
	id := addLabArtist(t, svc, AlbumsAll)
	before, err := Totals(ctx, s.Read(), id, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE parts SET dropped_at = '2026-01-01T00:00:00.000Z' WHERE id = ?", albumsOf(t, s, id)[rgMid].ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	got, err := Totals(ctx, s.Read(), id, now)
	if err != nil || got.Albums != before.Albums || got.Included != before.Included-1 {
		t.Errorf("included %d of %d, before %d of %d (%v)", got.Included, got.Albums, before.Included, before.Albums, err)
	}
}

// A release left out with a download on its way and a second Version comes
// back with the download and both Versions' files as they were.
func TestIncludingAgainKeepsDownloadsAndVersions(t *testing.T) {
	svc, s, _, _ := musicService(t)
	ctx := context.Background()
	id := addLabArtist(t, svc, AlbumsAll)
	mid := albumsOf(t, s, id)[rgMid]
	trs := tracksOf(t, s, mid.ID)
	holdTrackAs(t, s, id, trs[0], "Lab Band/main.flac")
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		v, err := database.Select[mediafiles.Version](ctx, tx, "versions", "title_id = ?", id)
		if err != nil {
			return err
		}
		two := v[0]
		two.ID, two.Label, two.FolderName, two.IsMain = 0, "Second", "Second", false
		if _, err := database.Insert(tx, "versions", &two, domain.System); err != nil {
			return err
		}
		f := mediafiles.File{SlotIDs: []int64{}, VersionID: two.ID, RelativePath: "Second/one.flac", Languages: []string{}, Origin: "imported", PlacedBy: "hardlink", Role: "main", State: "present"}
		if _, err := database.Insert(tx, "files", &f, domain.System); err != nil {
			return err
		}
		sl := mediafiles.Slot{ItemID: trs[0].ItemID, VersionID: two.ID, State: "in_library", FileID: &f.ID}
		if _, err := database.Insert(tx, "slots", &sl, domain.System); err != nil {
			return err
		}
		_, err = tx.Exec("UPDATE slots SET state = 'downloading' WHERE id = ?", trs[1].SlotID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	slots := func() string {
		var out string
		if err := s.Read().QueryRowContext(ctx, `SELECT group_concat(x, ' ') FROM (SELECT s.id || ':' || s.state || ':' || COALESCE(s.file_id, 0) AS x FROM slots s
			JOIN items i ON i.id = s.item_id WHERE i.part_id = ? ORDER BY s.id)`, mid.ID).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	before := slots()
	off := false
	if _, err := svc.SetAlbum(ctx, mid.ID, &off, 0, domain.System); err != nil {
		t.Fatal(err)
	}
	saveKinds(t, svc, id, "ep")
	if got := trackCounts(t, s, id); got.InLibrary != 0 || got.Downloading != 0 {
		t.Errorf("left out %+v", got)
	}
	if err := svc.IncludeAlbums(ctx, id, []int64{mid.ID}, domain.System); err != nil {
		t.Fatal(err)
	}
	if got := slots(); got != before {
		t.Errorf("slots %s, before %s", got, before)
	}
	if got := trackCounts(t, s, id); got.InLibrary != 1 || got.Downloading != 1 {
		t.Errorf("included again %+v", got)
	}
}
