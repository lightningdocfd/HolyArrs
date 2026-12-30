package library

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// TestCalendarMissingFileQueryPlans verifies that calendarState and
// calendarNoFile queries look up files by primary key instead of scanning all
// missing files via files_added_at.
func TestCalendarMissingFileQueryPlans(t *testing.T) {
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })

	cases := []struct {
		name string
		sql  string
		args []any
	}{
		{"movieSlotStates", movieSlotStatesSQL(3), []any{1, 2, 3}},
		{"calendarEpisodeSlotStates", calendarEpisodeSlotStatesSQL(3), []any{1, 2, 3}},
		{"calendarAlbumStats", calendarAlbumStatsSQL, []any{"[1,2,3]"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rows, err := s.Read().QueryContext(context.Background(), "EXPLAIN QUERY PLAN "+tc.sql, tc.args...)
			if err != nil {
				t.Fatalf("explain: %v", err)
			}
			defer rows.Close()
			var lines []string
			for rows.Next() {
				var id, parent, unused int
				var detail string
				if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
					t.Fatalf("scan: %v", err)
				}
				lines = append(lines, detail)
			}
			if err := rows.Err(); err != nil {
				t.Fatalf("rows err: %v", err)
			}
			joined := strings.Join(lines, "\n")
			if !strings.Contains(joined, "SEARCH mf USING INTEGER PRIMARY KEY") {
				t.Fatalf("expected primary-key lookup on mf:\n%s", joined)
			}
			if strings.Contains(joined, "SCAN files") {
				t.Fatalf("unexpected SCAN files:\n%s", joined)
			}
		})
	}
}

func TestCalendarMissingFileStateParity(t *testing.T) {
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	ctx := context.Background()

	var presentMovie, missingMovie, wantedMovie int64
	var lfID, prID int64

	day := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		var err error
		prID, err = database.Insert(tx, "pick_rules", &mediafiles.PickRules{Name: "Any", Body: mediafiles.PickRulesBody{}}, domain.System)
		if err != nil {
			return err
		}
		lfID, err = database.Insert(tx, "library_folders", &mediafiles.LibraryFolder{Kind: "movie", Path: t.TempDir(), Label: "Movies", Health: "ok", SameDiskAs: []int64{}, NewTitleTags: []string{}, NewTitleAudio: []string{}}, domain.System)
		if err != nil {
			return err
		}
		seedMovie := func(name, slotState, fileState string) int64 {
			ti := &mediafiles.Title{
				Kind: "movie", GateDriver: "none", Name: name, SortName: strings.ToLower(name),
				Aliases: []string{}, SourceIDs: map[string]string{}, MetadataSource: "local",
				NewPartsPolicy: "all", ReleaseGate: "released", MusicTypes: []string{},
				WhyAdded: "by_hand", Artwork: []string{}, Status: "released", State: "active",
				DigitalDate: &day,
			}
			tid, err := database.Insert(tx, "titles", ti, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			vid, err := database.Insert(tx, "versions", &mediafiles.Version{TitleID: tid, Label: "Main", PickRulesID: prID, LibraryFolderID: lfID, FolderName: name, KeepUpToDate: true, IsMain: true}, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			iid, err := database.Insert(tx, "items", &mediafiles.Item{TitleID: tid, Kind: "movie", Name: &name, KeepUpToDate: true}, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			var fid *int64
			if fileState != "" {
				id, err := database.Insert(tx, "files", &mediafiles.File{
					VersionID: vid, RelativePath: name + ".mkv", Role: "main", State: fileState,
					Origin: "imported", PlacedBy: "move", Size: 100, AddedAt: day, Languages: []string{}, SlotIDs: []int64{}, MediaInfo: map[string]any{},
				}, domain.System)
				if err != nil {
					t.Fatal(err)
				}
				fid = &id
			}
			if _, err := database.Insert(tx, "slots", &mediafiles.Slot{ItemID: iid, VersionID: vid, State: mediafiles.SlotState(slotState), FileID: fid}, domain.System); err != nil {
				t.Fatal(err)
			}
			return tid
		}
		presentMovie = seedMovie("Present", "in_library", "present")
		missingMovie = seedMovie("Missing", "in_library", "missing")
		wantedMovie = seedMovie("Wanted", "failed", "missing")

		seedArtistAlbum := func(name, fileState string) {
			tid, err := database.Insert(tx, "titles", &mediafiles.Title{
				Kind: "artist", GateDriver: "none", Name: name, SortName: strings.ToLower(name),
				Aliases: []string{}, SourceIDs: map[string]string{}, MetadataSource: "musicbrainz",
				NewPartsPolicy: "all", ReleaseGate: "released", MusicTypes: []string{"album"},
				WhyAdded: "by_hand", Artwork: []string{}, Status: "released", State: "active",
			}, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			vid, err := database.Insert(tx, "versions", &mediafiles.Version{TitleID: tid, Label: "Main", PickRulesID: prID, LibraryFolderID: lfID, FolderName: name, KeepUpToDate: true, IsMain: true}, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			pid, err := database.Insert(tx, "parts", &mediafiles.Part{TitleID: tid, Kind: "album", Name: name, Included: true, ReleaseDate: &day, KeepUpToDate: true, SourceIDs: map[string]string{}, Pressings: []mediafiles.Pressing{}, SecondaryTypes: []string{}}, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			iid, err := database.Insert(tx, "items", &mediafiles.Item{TitleID: tid, PartID: &pid, Kind: "track", Name: &name, KeepUpToDate: true}, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			var fid *int64
			if fileState != "" {
				id, err := database.Insert(tx, "files", &mediafiles.File{
					VersionID: vid, RelativePath: name + ".flac", Role: "main", State: fileState,
					Origin: "imported", PlacedBy: "move", Size: 10, AddedAt: day, Languages: []string{}, SlotIDs: []int64{}, MediaInfo: map[string]any{},
				}, domain.System)
				if err != nil {
					t.Fatal(err)
				}
				fid = &id
			}
			if _, err := database.Insert(tx, "slots", &mediafiles.Slot{ItemID: iid, VersionID: vid, State: "in_library", FileID: fid}, domain.System); err != nil {
				t.Fatal(err)
			}
		}
		seedArtistAlbum("Present Album", "present")
		seedArtistAlbum("Missing Album", "missing")
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	gotMovies, err := movieSlotStates(ctx, s.Read(), []any{presentMovie, missingMovie, wantedMovie})
	if err != nil {
		t.Fatal(err)
	}
	if got := gotMovies[presentMovie][0].State; got != "in_library" {
		t.Fatalf("presentMovie state = %q, want in_library", got)
	}
	if got := gotMovies[missingMovie][0].State; got != "wanted" {
		t.Fatalf("missingMovie state = %q, want wanted", got)
	}
	if got := gotMovies[wantedMovie][0].State; got != "failed" {
		t.Fatalf("wantedMovie state = %q, want failed", got)
	}

	albEntries, err := calendarAlbums(ctx, s.Read(), day.AddDate(0, 0, -1), day.AddDate(0, 0, 2))
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]CalendarEntry{}
	for _, e := range albEntries {
		byName[e.Name] = e
	}
	if len(byName) != 2 {
		t.Fatalf("albums on the calendar: %+v, want both", albEntries)
	}
	if got := byName["Present Album"].Have; got != 1 {
		t.Fatalf("Present Album Have = %d, want 1", got)
	}
	if got := byName["Missing Album"].Have; got != 0 {
		t.Fatalf("Missing Album Have = %d, want 0", got)
	}
}
