package library

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// An artist's track counts cover only included releases and tracks, neither of
// them dropped. Each case holds a file on a track, takes the track out
// of the artist through the app's own paths, then puts it in every state.

// holdTrack puts a file on a track, so that leaving it out keeps its row.
func holdTrack(t *testing.T, s *database.Store, titleID int64, tr trackRow) {
	t.Helper()
	holdTrackAs(t, s, titleID, tr, "Lab Band/held.flac")
}

func holdTrackAs(t *testing.T, s *database.Store, titleID int64, tr trackRow, path string) {
	t.Helper()
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		var vid int64
		if err := tx.QueryRow("SELECT id FROM versions WHERE title_id = ?", titleID).Scan(&vid); err != nil {
			return err
		}
		f := mediafiles.File{SlotIDs: []int64{tr.SlotID}, VersionID: vid, RelativePath: path, Languages: []string{},
			Origin: "imported", PlacedBy: "hardlink", Role: "main", State: "present"}
		if _, err := database.Insert(tx, "files", &f, domain.System); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE slots SET file_id = ?, state = 'in_library' WHERE id = ?", f.ID, tr.SlotID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// sumCounted adds up the track counts of the included, listed albums.
func sumCounted(t *testing.T, s *database.Store, titleID int64) ArtistTotals {
	t.Helper()
	sums, err := Albums(context.Background(), s.Read(), titleID)
	if err != nil {
		t.Fatal(err)
	}
	var n ArtistTotals
	for _, a := range sums {
		if !a.Included || a.Dropped {
			continue
		}
		n.Tracks += a.Tracks
		n.InLibrary += a.InLibrary
		n.Missing += a.Missing
		n.NotOutYet += a.NotOutYet
		n.BetterWanted += a.BetterWanted
	}
	return n
}

// trackCounts is Totals without its album counts and dates.
func trackCounts(t *testing.T, s *database.Store, titleID int64) ArtistTotals {
	t.Helper()
	n, err := Totals(context.Background(), s.Read(), titleID, now)
	if err != nil {
		t.Fatal(err)
	}
	n.Albums, n.Included, n.NextRelease, n.LastRelease = 0, 0, nil, nil
	return n
}

// checkLeftOut: whatever state the left out track is in, the counts are want.
func checkLeftOut(t *testing.T, s *database.Store, titleID int64, out trackRow, want ArtistTotals) {
	t.Helper()
	for _, state := range []string{"in_library", "better_wanted", "wanted", "not_out_yet", "downloading", "failed"} {
		if err := s.Write(context.Background(), func(tx *sql.Tx) error {
			if _, err := tx.Exec("UPDATE items SET keep_up_to_date = 1 WHERE id = ?", out.ItemID); err != nil {
				return err
			}
			_, err := tx.Exec("UPDATE slots SET state = ? WHERE id = ?", state, out.SlotID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if got := trackCounts(t, s, titleID); got != want {
			t.Errorf("left out track %s: totals %+v, want %+v", state, got, want)
		}
		if got := sumCounted(t, s, titleID); got.Tracks != want.Tracks || got.InLibrary != want.InLibrary || got.Missing != want.Missing ||
			got.NotOutYet != want.NotOutYet || got.BetterWanted != want.BetterWanted {
			t.Errorf("left out track %s: albums sum %+v, want %+v", state, got, want)
		}
	}
}

// saveKinds saves the artist's album kinds and runs the refresh that follows.
func saveKinds(t *testing.T, svc *Service, titleID int64, types ...string) {
	t.Helper()
	if _, _, err := svc.SetArtistChoices(context.Background(), titleID, ArtistChoices{AlbumTypes: types}, domain.System); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RefreshArtist(context.Background(), titleID, domain.System, nil); err != nil {
		t.Fatal(err)
	}
}

func TestArtistTotalsSkipAReleaseLeftOut(t *testing.T) {
	svc, s, fm, _ := musicService(t)
	ctx := context.Background()
	fm.pressings[rgSingle] = []metadata.Pressing{{MBID: "20000000-0000-0000-0000-000000000007", Name: "One Song", Status: "official",
		Date: "2019-06-01", Formats: []string{"Digital Media"}, Tracks: tracks("si", "s1")}}
	id := addLabArtist(t, svc, AlbumsAll)
	// Nothing is left out: Old Days 3, Middle 2, Short 1.
	want := trackCounts(t, s, id)
	if want != (ArtistTotals{Tracks: 6, Missing: 6}) || sumCounted(t, s, id) != want {
		t.Fatalf("totals before %+v, albums %+v", want, sumCounted(t, s, id))
	}
	kinds := func(types ...string) {
		t.Helper()
		saveKinds(t, svc, id, types...)
	}
	kinds("album", "ep", "single")
	single := albumsOf(t, s, id)[rgSingle]
	held := tracksOf(t, s, single.ID)
	if len(held) != 1 || trackCounts(t, s, id).Tracks != 7 {
		t.Fatalf("included single %+v %+v", held, trackCounts(t, s, id))
	}
	holdTrack(t, s, id, held[0])
	off := false
	if _, err := svc.SetAlbum(ctx, single.ID, &off, 0, domain.System); err != nil {
		t.Fatal(err)
	}
	kinds("album", "ep")
	held = tracksOf(t, s, single.ID)
	if albumsOf(t, s, id)[rgSingle].Included || len(held) != 1 || !held[0].Dropped {
		t.Fatalf("single left out %+v", held)
	}
	// Its own row still shows what it holds.
	sums, err := Albums(ctx, s.Read(), id)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range sums {
		if a.ID == single.ID && (a.Tracks != 1 || a.InLibrary != 1) {
			t.Errorf("left out single %+v", a)
		}
	}
	checkLeftOut(t, s, id, held[0], want)
	// A track not flagged dropped does not count either on a release left out.
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE items SET dropped_at = NULL WHERE id = ?", held[0].ItemID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	checkLeftOut(t, s, id, held[0], want)
}

func TestArtistTotalsSkipARemovedRelease(t *testing.T) {
	svc, s, fm, _ := musicService(t)
	id := addLabArtist(t, svc, AlbumsAll)
	mid := albumsOf(t, s, id)[rgMid]
	held := tracksOf(t, s, mid.ID)
	holdTrack(t, s, id, held[0])
	fm.mu.Lock()
	a := fm.artists[labArtist]
	var albums []metadata.Album
	for _, x := range a.Albums {
		if x.MBID != rgMid {
			albums = append(albums, x)
		}
	}
	a.Albums = albums
	fm.artists[labArtist] = a
	fm.mu.Unlock()
	if _, err := svc.RefreshArtist(context.Background(), id, domain.System, nil); err != nil {
		t.Fatal(err)
	}
	if got := albumsOf(t, s, id)[rgMid]; !got.Dropped || !got.Included {
		t.Fatalf("Middle %+v", got)
	}
	// Old Days 3 and Short 1 are left.
	checkLeftOut(t, s, id, held[0], ArtistTotals{Tracks: 4, Missing: 4})
}

func TestArtistTotalsSkipTracksAnEditionSwitchDropped(t *testing.T) {
	svc, s, fm, _ := musicService(t)
	ctx := context.Background()
	id := addLabArtist(t, svc, AlbumsAll)
	old := albumsOf(t, s, id)[rgOld]
	want := trackCounts(t, s, id)
	if ok, err := svc.ChooseEdition(ctx, old.ID, relOldDx, domain.System); err != nil || !ok {
		t.Fatal(ok, err)
	}
	deluxe := tracksOf(t, s, old.ID)
	if len(deluxe) != 4 || trackCounts(t, s, id).Tracks != want.Tracks+1 {
		t.Fatalf("deluxe %+v", deluxe)
	}
	holdTrack(t, s, id, deluxe[3])
	// MusicBrainz no longer lists the deluxe: the refresh picks another
	// edition and keeps the held fourth track, flagged.
	fm.mu.Lock()
	fm.pressings[rgOld] = fm.pressings[rgOld][:2]
	fm.mu.Unlock()
	if _, err := svc.RefreshArtist(ctx, id, domain.System, nil); err != nil {
		t.Fatal(err)
	}
	after := tracksOf(t, s, old.ID)
	if len(after) != 4 || !after[3].Dropped {
		t.Fatalf("after the switch back %+v", after)
	}
	checkLeftOut(t, s, id, after[3], want)
	var p mediafiles.Part
	if err := database.Get(ctx, s.Read(), "parts", old.ID, &p); err != nil {
		t.Fatal(err)
	}
	one, err := AlbumOf(ctx, s.Read(), p)
	if err != nil || one.Tracks != 3 {
		t.Errorf("Old Days counts %d (%v), want 3", one.Tracks, err)
	}
}

// albumCounts is one release's row: its tracks and those with a file.
func albumCounts(t *testing.T, s *database.Store, titleID, partID int64) (int, int, string) {
	t.Helper()
	sums, err := Albums(context.Background(), s.Read(), titleID)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range sums {
		if a.ID == partID {
			return a.Tracks, a.InLibrary, a.State
		}
	}
	t.Fatalf("no album %d", partID)
	return 0, 0, ""
}

// TestArtistTotalsCountAReleaseIncludedAgain: a release with two files is
// left out and included again, by itself or through the album kinds. Its
// files count at once, and stay counted through a refresh that reads no
// Pressings and a normal one.
func TestArtistTotalsCountAReleaseIncludedAgain(t *testing.T) {
	for _, way := range []string{"single release", "album kinds"} {
		t.Run(way, func(t *testing.T) {
			svc, s, fm, _ := musicService(t)
			ctx := context.Background()
			id := addLabArtist(t, svc, AlbumsAll)
			mid := albumsOf(t, s, id)[rgMid]
			for i, tr := range tracksOf(t, s, mid.ID) {
				holdTrackAs(t, s, id, tr, fmt.Sprintf("Lab Band/held %d.flac", i))
			}
			before := trackCounts(t, s, id)
			if before != (ArtistTotals{Tracks: 6, InLibrary: 2, Missing: 4}) {
				t.Fatalf("before %+v", before)
			}
			refresh := func() {
				t.Helper()
				if _, err := svc.RefreshArtist(ctx, id, domain.System, nil); err != nil {
					t.Fatal(err)
				}
			}
			kinds := func(types ...string) {
				t.Helper()
				saveKinds(t, svc, id, types...)
			}
			off := false
			for _, a := range albumsOf(t, s, id) {
				if _, err := svc.SetAlbum(ctx, a.ID, &off, 0, domain.System); err != nil {
					t.Fatal(err)
				}
			}
			// Leaving the albums out of the kinds drops their held tracks.
			fm.mu.Lock()
			kept := fm.pressings
			fm.pressings = map[string][]metadata.Pressing{}
			fm.mu.Unlock()
			kinds("ep")
			for _, tr := range tracksOf(t, s, mid.ID) {
				if !tr.Dropped {
					t.Fatalf("not left out %+v", tr)
				}
			}
			check := func(step string) {
				t.Helper()
				tracks, have, state := albumCounts(t, s, id, mid.ID)
				if tracks != 2 || have != 2 || state != "complete" {
					t.Errorf("%s: Middle %d/%d %s, want 2/2 complete", step, have, tracks, state)
				}
				got, sum := trackCounts(t, s, id), sumCounted(t, s, id)
				if got.InLibrary != 2 || got.Tracks != sum.Tracks || got.InLibrary != sum.InLibrary || got.Missing != sum.Missing {
					t.Errorf("%s: totals %+v, albums %+v", step, got, sum)
				}
			}
			if way == "single release" {
				if err := svc.IncludeAlbums(ctx, id, []int64{mid.ID}, domain.System); err != nil {
					t.Fatal(err)
				}
				check("before a refresh")
				refresh()
			} else {
				// The kinds only take effect through a refresh; this one reads no Pressings.
				kinds("album", "ep")
			}
			check("after a refresh without Pressings")
			fm.mu.Lock()
			fm.pressings = kept
			fm.mu.Unlock()
			refresh()
			check("after a normal refresh")
		})
	}
}

// TestIncludingAgainKeepsAnEditionsDrop: a track an edition switch dropped
// stays dropped when its release is left out and included again.
func TestIncludingAgainKeepsAnEditionsDrop(t *testing.T) {
	svc, s, fm, _ := musicService(t)
	ctx := context.Background()
	id := addLabArtist(t, svc, AlbumsAll)
	old := albumsOf(t, s, id)[rgOld]
	if ok, err := svc.ChooseEdition(ctx, old.ID, relOldDx, domain.System); err != nil || !ok {
		t.Fatal(ok, err)
	}
	for i, tr := range tracksOf(t, s, old.ID) {
		holdTrackAs(t, s, id, tr, fmt.Sprintf("Lab Band/held %d.flac", i))
	}
	fm.mu.Lock()
	fm.pressings[rgOld] = fm.pressings[rgOld][:2]
	fm.mu.Unlock()
	refresh := func() {
		t.Helper()
		if _, err := svc.RefreshArtist(ctx, id, domain.System, nil); err != nil {
			t.Fatal(err)
		}
	}
	refresh()
	off := false
	if _, err := svc.SetAlbum(ctx, old.ID, &off, 0, domain.System); err != nil {
		t.Fatal(err)
	}
	saveKinds(t, svc, id, "ep")
	if err := svc.IncludeAlbums(ctx, id, []int64{old.ID}, domain.System); err != nil {
		t.Fatal(err)
	}
	after := tracksOf(t, s, old.ID)
	if len(after) != 4 || after[0].Dropped || after[1].Dropped || after[2].Dropped || !after[3].Dropped {
		t.Fatalf("included again %+v", after)
	}
	if tracks, have, state := albumCounts(t, s, id, old.ID); tracks != 3 || have != 3 || state != "complete" {
		t.Errorf("Old Days %d/%d %s, want 3/3 complete", have, tracks, state)
	}
}

// leftOutMiddle is the lab artist with a file on both tracks of Middle, which
// is then left out by the album kinds.
func leftOutMiddle(t *testing.T) (*Service, *database.Store, *fakeMusic, int64, int64) {
	t.Helper()
	svc, s, fm, _ := musicService(t)
	id := addLabArtist(t, svc, AlbumsAll)
	mid := albumsOf(t, s, id)[rgMid]
	for i, tr := range tracksOf(t, s, mid.ID) {
		holdTrackAs(t, s, id, tr, fmt.Sprintf("Lab Band/held %d.flac", i))
	}
	off := false
	if _, err := svc.SetAlbum(context.Background(), mid.ID, &off, 0, domain.System); err != nil {
		t.Fatal(err)
	}
	saveKinds(t, svc, id, "ep")
	held := tracksOf(t, s, mid.ID)
	if len(held) != 2 || !held[0].Dropped || !held[1].Dropped {
		t.Fatalf("not left out %+v", held)
	}
	return svc, s, fm, id, mid.ID
}

// wantMiddle: Middle's row and the artist's counts show its two files.
func wantMiddle(t *testing.T, s *database.Store, titleID, partID int64, step string) {
	t.Helper()
	tracks, have, state := albumCounts(t, s, titleID, partID)
	got, sum := trackCounts(t, s, titleID), sumCounted(t, s, titleID)
	if tracks != 2 || have != 2 || state != "complete" || got.InLibrary != 2 || got.Tracks != sum.Tracks || got.Missing != sum.Missing {
		t.Errorf("%s: Middle %d/%d %s, totals %+v, albums %+v", step, have, tracks, state, got, sum)
	}
}

// Applying the Music defaults without monitoring includes a release again
// with its files, unmonitored, and the refresh that follows keeps it so.
func TestArtistTotalsCountAReleaseTheDefaultsInclude(t *testing.T) {
	svc, s, _, id, mid := leftOutMiddle(t)
	ctx := context.Background()
	if _, err := svc.ApplyMusicDefaults(ctx, []int64{id}, false, domain.System); err != nil {
		t.Fatal(err)
	}
	check := func(step string) {
		t.Helper()
		wantMiddle(t, s, id, mid, step)
		for _, tr := range tracksOf(t, s, mid) {
			if tr.Keep || tr.Dropped {
				t.Errorf("%s: track %+v", step, tr)
			}
		}
	}
	check("before a refresh")
	if _, err := svc.RefreshArtist(ctx, id, domain.System, nil); err != nil {
		t.Fatal(err)
	}
	check("after a refresh")
}

// With no chosen Pressing to tell an edition's drop apart, every held track
// comes back.
func TestIncludingAgainWithNoChosenEdition(t *testing.T) {
	svc, s, _, id, mid := leftOutMiddle(t)
	ctx := context.Background()
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE pressings SET chosen = 0 WHERE part_id = ?", mid)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := svc.IncludeAlbums(ctx, id, []int64{mid}, domain.System); err != nil {
		t.Fatal(err)
	}
	wantMiddle(t, s, id, mid, "included again")
}

// An edition switched while the release is left out is the one that counts
// when it is included again.
func TestIncludingAgainAfterAnEditionSwitchWhileLeftOut(t *testing.T) {
	svc, s, _, _ := musicService(t)
	ctx := context.Background()
	id := addLabArtist(t, svc, AlbumsAll)
	old := albumsOf(t, s, id)[rgOld]
	for i, tr := range tracksOf(t, s, old.ID) {
		holdTrackAs(t, s, id, tr, fmt.Sprintf("Lab Band/held %d.flac", i))
	}
	off := false
	if _, err := svc.SetAlbum(ctx, old.ID, &off, 0, domain.System); err != nil {
		t.Fatal(err)
	}
	saveKinds(t, svc, id, "ep")
	if ok, err := svc.ChooseEdition(ctx, old.ID, relOldDx, domain.System); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if got := trackCounts(t, s, id); got.Tracks != 3 || got.InLibrary != 0 {
		t.Errorf("still left out: %+v", got)
	}
	if err := svc.IncludeAlbums(ctx, id, []int64{old.ID}, domain.System); err != nil {
		t.Fatal(err)
	}
	tracks, have, _ := albumCounts(t, s, id, old.ID)
	got, sum := trackCounts(t, s, id), sumCounted(t, s, id)
	if tracks != 4 || have != 3 || got.InLibrary != 3 || got.Tracks != sum.Tracks || got.Missing != sum.Missing {
		t.Errorf("included again: Old Days %d/%d, totals %+v, albums %+v", have, tracks, got, sum)
	}
}

// A file deleted from disk while its release is left out reads, once the
// release is included again, as it does on a release never left out.
func TestIncludingAgainAfterAFileWasDeleted(t *testing.T) {
	counts := func(leftOut bool) string {
		t.Helper()
		svc, lf, id := adoptedLabBand(t)
		ctx := context.Background()
		mid := partOf(t, svc, id, rgMid)
		s := svc.Store
		// Keep up to date off for both: the disk check then leaves the Slot of
		// a deleted file as it is, left out or not.
		off := false
		if _, err := svc.SetAlbum(ctx, mid, &off, 0, domain.System); err != nil {
			t.Fatal(err)
		}
		if leftOut {
			saveKinds(t, svc, id, "ep")
		}
		if err := os.Remove(filepath.Join(lf.Path, "Lab Band", "Lab Band - Middle (2018)", "02 - Song m2.mp3")); err != nil {
			t.Fatal(err)
		}
		if res, err := svc.Rescan(ctx, domain.System); err != nil || res.Missing != 1 {
			t.Fatalf("%+v %v", res, err)
		}
		if err := svc.IncludeAlbums(ctx, id, []int64{mid}, domain.System); err != nil {
			t.Fatal(err)
		}
		tracks, have, state := albumCounts(t, s, id, mid)
		got, sum := trackCounts(t, s, id), sumCounted(t, s, id)
		if got.Tracks != sum.Tracks || got.InLibrary != sum.InLibrary || got.Missing != sum.Missing {
			t.Errorf("left out %v: totals %+v, albums %+v", leftOut, got, sum)
		}
		var slots string
		for _, tr := range tracksOf(t, s, mid) {
			slots += fmt.Sprintf(" %s dropped=%v", tr.State, tr.Dropped)
		}
		return fmt.Sprintf("%d/%d %s:%s", have, tracks, state, slots)
	}
	never, again := counts(false), counts(true)
	t.Logf("never left out %s", never)
	if never != again {
		t.Errorf("included again %s, never left out %s", again, never)
	}
}
