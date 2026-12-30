package sources

import (
	"context"
	"database/sql"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A leftover file named S01E02 sits in the show's folder: it may be that
// episode (named in another language, or by another numbering). Automatic
// searches and the feed leave S01E02 alone until a person matches or
// dismisses the file; the other episodes are looked for as before.
func TestAutomaticSearchLeavesAnEpisodeALeftoverNames(t *testing.T) {
	f := seedShow(t, "http://127.0.0.1:1/api", nil)
	ctx := context.Background()
	addLeftover := func(dismissed bool) {
		t.Helper()
		reason, release := "name_disagrees", "Copper Valley - S01E02 - Un autre nom 2160p"
		err := f.s.Write(ctx, func(tx *sql.Tx) error {
			_, err := database.Insert(tx, "files", &mediafiles.File{SlotIDs: []int64{}, VersionID: f.verID, RelativePath: "Copper Valley/Season 01/" + release + ".mkv",
				Size: 1 << 30, AddedAt: time.Now().UTC(), Languages: []string{}, MediaInfo: map[string]any{}, ReleaseName: &release, Origin: "found",
				PlacedBy: "none", Role: "main", State: "present", LeftoverReason: &reason, LeftoverDismissed: dismissed}, domain.System)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	addLeftover(false)

	held, err := leftoverHeld(t, f)
	if err != nil || len(held) != 1 || !held[f.items["S01E02"]] {
		t.Fatalf("leftover episodes %v %v", held, err)
	}

	var ti mediafiles.Title
	var ver mediafiles.Version
	if err := database.Get(ctx, f.s.Read(), "titles", f.titleID, &ti); err != nil {
		t.Fatal(err)
	}
	if err := database.Get(ctx, f.s.Read(), "versions", f.verID, &ver); err != nil {
		t.Fatal(err)
	}
	set, err := (&Searcher{Store: f.s}).loadShow(ctx, ti, ver)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range set.eps {
		if e.sl == nil || e.sl.State != mediafiles.SlotWanted {
			continue
		}
		if want := !(e.ref.Season == 1 && e.ref.Episode == 2); e.kept != want {
			t.Errorf("S%02dE%02d kept %v, want %v", e.ref.Season, e.ref.Episode, e.kept, want)
		}
	}

	j := runKind(t, f.fixture, &Searcher{Store: f.s}, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slots["S01E02"]}, nil)
	if j.State != "done" {
		t.Fatalf("%s %+v", j.State, j.Error)
	}
	if skipped, _ := j.Result["skipped"].(string); !strings.Contains(skipped, "leftover file in the folder names S01E02") {
		t.Fatalf("result %+v, want skipped for the leftover", j.Result)
	}
	if st := f.state(t, "S01E02"); st != mediafiles.SlotWanted {
		t.Fatalf("S01E02 is %s, want wanted", st)
	}
	var searched sql.NullString
	if err := f.s.Read().QueryRow("SELECT last_searched_at FROM items WHERE id = ?", f.items["S01E02"]).Scan(&searched); err != nil || !searched.Valid {
		t.Fatalf("S01E02 not noted as searched (%v), so the nightly search would take it first every night", err)
	}

	// Dismissed, the file no longer holds the episode back.
	exec(t, f.fixture, "UPDATE files SET leftover_dismissed = 1 WHERE version_id = ?", f.verID)
	if held, _ := leftoverHeld(t, f); len(held) != 0 {
		t.Fatalf("a dismissed leftover still holds %v", held)
	}
}

func leftoverHeld(t *testing.T, f showFix) (map[int64]bool, error) {
	t.Helper()
	ctx := context.Background()
	var ti mediafiles.Title
	if err := database.Get(ctx, f.s.Read(), "titles", f.titleID, &ti); err != nil {
		t.Fatal(err)
	}
	its, err := mediafiles.EpisodesOfTitle(ctx, f.s.Read(), f.titleID)
	if err != nil {
		t.Fatal(err)
	}
	refs := make([]mediafiles.EpisodeRef, len(its))
	for i, it := range its {
		refs[i] = mediafiles.RefOf(it)
	}
	return mediafiles.LeftoverEpisodes(ctx, f.s.Read(), f.verID, *ti.EpisodeOrder, func() ([]mediafiles.EpisodeRef, error) { return refs, nil })
}

func addLeftoverFile(t *testing.T, f showFix, release string) {
	t.Helper()
	reason, ending := "name_disagrees", ".mkv"
	if strings.HasSuffix(release, ".TS") {
		ending = ""
	}
	err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := database.Insert(tx, "files", &mediafiles.File{SlotIDs: []int64{}, VersionID: f.verID, RelativePath: "Copper Valley/" + release + ending,
			Size: 1 << 30, AddedAt: time.Now().UTC(), Languages: []string{}, MediaInfo: map[string]any{}, ReleaseName: &release, Origin: "found",
			PlacedBy: "none", Role: "main", State: "present", LeftoverReason: &reason}, domain.System)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// A leftover is read the way import and adoption read names: in the show's
// chosen episode order, by running number, by air day; a name that only
// guesses or names a whole season holds nothing.
func TestLeftoverHoldReadsNamesLikeImport(t *testing.T) {
	cases := []struct {
		name, file string
		setup      func(t *testing.T, f showFix)
		want       []string
	}{
		{"chosen order: the file's S01E03 is stored S01E02", "Copper Valley - S01E03 - Nom 1080p", func(t *testing.T, f showFix) {
			exec(t, f.fixture, `UPDATE items SET numbers = json_set(numbers, '$.alt_season', 1, '$.alt_episode', 3) WHERE id = ?`, f.items["S01E02"])
			exec(t, f.fixture, `UPDATE items SET numbers = json_set(numbers, '$.alt_season', 1, '$.alt_episode', 2) WHERE id = ?`, f.items["S01E03"])
		}, []string{"S01E02"}},
		{"running number in absolute order", "[Group] Copper Valley - 05 [1080p]", func(t *testing.T, f showFix) {
			exec(t, f.fixture, `UPDATE titles SET episode_order = 'absolute' WHERE id = ?`, f.titleID)
			exec(t, f.fixture, `UPDATE items SET numbers = json_set(numbers, '$.absolute', 5) WHERE id = ?`, f.items["S02E01"])
		}, []string{"S02E01"}},
		{"running number before a .TS ending", "[Group] Copper Valley - 05.TS", func(t *testing.T, f showFix) {
			exec(t, f.fixture, `UPDATE titles SET episode_order = 'absolute' WHERE id = ?`, f.titleID)
			exec(t, f.fixture, `UPDATE items SET numbers = json_set(numbers, '$.absolute', 5) WHERE id = ?`, f.items["S02E01"])
		}, []string{"S02E01"}},
		{"air day", "", nil, []string{"S01E01"}},
		{"air day of two episodes holds both", "", func(t *testing.T, f showFix) {
			exec(t, f.fixture, `UPDATE items SET air_day = (SELECT air_day FROM items WHERE id = ?) WHERE id = ?`, f.items["S01E01"], f.items["S01E02"])
		}, []string{"S01E01", "S01E02"}},
		{"double episode", "Copper Valley S01E02E03 1080p", nil, []string{"S01E02", "S01E03"}},
		{"episode 1 of 3 holds no other", "Copper Valley E01-03 1080p", nil, []string{"S01E01"}},
		{"whole season name holds nothing", "Copper Valley S01 1080p WEB", nil, nil},
		{"no numbers holds nothing", "Copper Valley behind the scenes", nil, nil},
		{"an episode the show lacks holds nothing", "Copper Valley S09E01 1080p", nil, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := seedShow(t, "http://127.0.0.1:1/api", nil)
			if tc.setup != nil {
				tc.setup(t, f)
			}
			file := tc.file
			if file == "" {
				var day string
				if err := f.s.Read().QueryRow("SELECT air_day FROM items WHERE id = ?", f.items["S01E01"]).Scan(&day); err != nil {
					t.Fatal(err)
				}
				file = "Copper Valley " + day + " 1080p"
			}
			addLeftoverFile(t, f, file)
			held, err := leftoverHeld(t, f)
			if err != nil {
				t.Fatal(err)
			}
			if len(held) != len(tc.want) {
				t.Fatalf("held %v, want %v", held, tc.want)
			}
			for _, w := range tc.want {
				if !held[f.items[w]] {
					t.Fatalf("held %v, want %v", held, tc.want)
				}
			}
		})
	}
}

// A leftover that gives its season by name holds that season's episode back.
func TestLeftoverReadsSeasonNames(t *testing.T) {
	f := seedShow(t, "http://127.0.0.1:1/api", nil)
	if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE parts SET name = 'Rising' WHERE title_id = ? AND number = 1", f.titleID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	addLeftoverFile(t, f, "[Grp] Copper Valley Rising - E02 (1080p)")
	if held, err := leftoverHeld(t, f); err != nil || len(held) != 1 || !held[f.items["S01E02"]] {
		t.Fatalf("held %v %v", held, err)
	}
}

// Leftover files may be all of season 1, so its own search would skip it.
// The missing search leaves it out and gives its places under the cap to
// the next episodes: the scheduled search, Search all missing and a search
// of the one show alike. Season 1 of another copy with no leftovers is
// still searched. Once the files are dismissed, season 1 is searched again.
func TestMissingSearchGivesLeftoverEpisodesPlacesToTheNext(t *testing.T) {
	f := seedShow(t, "http://127.0.0.1:1/api", nil)
	ctx := context.Background()
	seasonOneLeftovers(t, f)
	// The movie was searched an hour ago, so the never-searched episodes come first.
	exec(t, f.fixture, "UPDATE items SET last_searched_at = ? WHERE id = (SELECT item_id FROM slots WHERE id = ?)",
		database.FormatTime(time.Now().Add(-time.Hour)), f.slotID)
	exec(t, f.fixture, "UPDATE settings SET value = '2' WHERE grp = 'what_to_pick' AND key = 'missing_search_count'")
	exec(t, f.fixture, `INSERT INTO settings (grp, key, value, created_at, created_by, updated_at, updated_by)
		VALUES ('what_to_pick', 'bulk_search_cap', '2', '2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}')`)
	sr := &Searcher{Store: f.s}
	run := func(params map[string]any) (slots []int64, seasons int) {
		t.Helper()
		exec(t, f.fixture, "DELETE FROM jobs WHERE kind IN (?, ?)", jobs.KindSearchSlot, jobs.KindSearchSeason)
		if j := runKind(t, f.fixture, sr, jobs.KindSearchMissing, nil, params); j.State != "done" {
			t.Fatalf("%v: job %s %v", params, j.State, j.Error)
		}
		if err := f.s.Read().QueryRow("SELECT COUNT(*) FROM jobs WHERE kind = ?", jobs.KindSearchSeason).Scan(&seasons); err != nil {
			t.Fatal(err)
		}
		return queuedSearches(t, f.fixture), seasons
	}
	for _, params := range []map[string]any{{"scheduled": true}, {"which": "missing"}} {
		if got, seasons := run(params); len(got) != 2 || got[0] != f.slots["S02E01"] || got[1] != f.slotID || seasons != 0 {
			t.Fatalf("%v: queued %v and %d season searches, want S02E01 %d and the movie %d", params, got, seasons, f.slots["S02E01"], f.slotID)
		}
	}
	if got, seasons := run(map[string]any{"title_id": float64(f.titleID)}); len(got) != 1 || got[0] != f.slots["S02E01"] || seasons != 0 {
		t.Fatalf("one show: queued %v and %d season searches, want only S02E01", got, seasons)
	}

	// A 4K copy has no leftover files: its season 1 takes a place, first in episode order.
	var uhd []int64
	err := f.s.Write(ctx, func(tx *sql.Tx) error {
		var pr, lf int64
		if err := tx.QueryRow("SELECT pick_rules_id, library_folder_id FROM versions WHERE id = ?", f.verID).Scan(&pr, &lf); err != nil {
			return err
		}
		v := &mediafiles.Version{TitleID: f.titleID, Label: "4K", PickRulesID: pr, LibraryFolderID: lf, FolderName: "Copper Valley 4K", KeepUpToDate: true}
		if _, err := database.Insert(tx, "versions", v, domain.System); err != nil {
			return err
		}
		sl := &mediafiles.Slot{ItemID: f.items["S01E01"], VersionID: v.ID, State: mediafiles.SlotWanted}
		if _, err := database.Insert(tx, "slots", sl, domain.System); err != nil {
			return err
		}
		uhd = append(uhd, sl.ID)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, seasons := run(map[string]any{"scheduled": true}); len(got) != 2 || got[0] != uhd[0] || got[1] != f.slots["S02E01"] || seasons != 0 {
		t.Fatalf("with a 4K copy: queued %v and %d season searches, want the 4K S01E01 %d and S02E01 %d", got, seasons, uhd[0], f.slots["S02E01"])
	}
	exec(t, f.fixture, "DELETE FROM slots WHERE id = ?", uhd[0])

	exec(t, f.fixture, "UPDATE files SET leftover_dismissed = 1 WHERE version_id = ?", f.verID)
	if _, seasons := run(map[string]any{"scheduled": true}); seasons != 1 {
		t.Fatalf("%d season searches after the leftovers were dismissed, want season 1", seasons)
	}
}

// A show whose only never-searched episodes sit behind leftover files takes
// none of the places kept for approved requests: its search would skip them.
func TestApprovedAskSkipsShowHeldByLeftovers(t *testing.T) {
	f := seedShow(t, "http://127.0.0.1:1/api", nil)
	seasonOneLeftovers(t, f)
	exec(t, f.fixture, "UPDATE items SET last_searched_at = ? WHERE id IN (?, ?)",
		database.FormatTime(time.Now().Add(-time.Hour)), f.items["S02E01"], f.items["S02E02"])
	askFor(t, f.fixture, f.titleID, "approved", "2026-10-31T17:07:51Z")
	j := runKind(t, f.fixture, &Searcher{Store: f.s}, jobs.KindSearchMissing, nil, nil)
	if j.State != "done" {
		t.Fatalf("%s %+v", j.State, j.Error)
	}
	if n, _ := j.Result["asks"].(float64); n != 0 || wantedJobs(t, f.fixture, f.titleID) != 0 {
		t.Fatalf("the held show took an approved-request place: %+v", j.Result)
	}
}

// A leftover file named like an episode that already has a file holds it
// back from nothing: the scheduled run still looks for a better copy of it.
func TestLeftoverLeavesEpisodeWithAFileToTheBetterSearch(t *testing.T) {
	f := seedShow(t, "http://127.0.0.1:1/api", nil)
	seasonOneLeftovers(t, f)
	exec(t, f.fixture, "UPDATE settings SET value = '10' WHERE grp = 'what_to_pick' AND key = 'missing_search_count'")
	exec(t, f.fixture, "DELETE FROM settings WHERE grp = 'what_to_pick' AND key = 'missing_search_better'")
	exec(t, f.fixture, `INSERT INTO settings (grp, key, value, created_at, created_by, updated_at, updated_by)
		VALUES ('what_to_pick', 'missing_search_better', 'true', '2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}')`)
	release := "Copper Valley - S01E02 1080p"
	err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		file := &mediafiles.File{SlotIDs: []int64{f.slots["S01E02"]}, VersionID: f.verID, RelativePath: "Copper Valley/Season 01/" + release + ".mkv",
			Size: 1 << 30, AddedAt: time.Now().UTC(), Languages: []string{}, MediaInfo: map[string]any{}, ReleaseName: &release, Origin: "found",
			PlacedBy: "none", Role: "main", State: "present"}
		if _, err := database.Insert(tx, "files", file, domain.System); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE slots SET file_id = ?, state = ? WHERE id = ?", file.ID, mediafiles.SlotBetterWanted, f.slots["S01E02"])
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if j := runKind(t, f.fixture, &Searcher{Store: f.s}, jobs.KindSearchMissing, nil, map[string]any{"scheduled": true}); j.State != "done" {
		t.Fatalf("job %s %v", j.State, j.Error)
	}
	if got := queuedSearches(t, f.fixture); !slices.Contains(got, f.slots["S01E02"]) {
		t.Fatalf("queued %v, want S01E02 %d for a better copy", got, f.slots["S01E02"])
	}
}

// seasonOneLeftovers puts a leftover file for each episode of season 1 in the
// show's folder, named so it may be that episode.
func seasonOneLeftovers(t *testing.T, f showFix) {
	t.Helper()
	err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		for _, ep := range []string{"S01E01", "S01E02", "S01E03"} {
			reason, release := "name_disagrees", "Copper Valley - "+ep+" - Un autre nom 2160p"
			if _, err := database.Insert(tx, "files", &mediafiles.File{SlotIDs: []int64{}, VersionID: f.verID, RelativePath: "Copper Valley/Season 01/" + release + ".mkv",
				Size: 1 << 30, AddedAt: time.Now().UTC(), Languages: []string{}, MediaInfo: map[string]any{}, ReleaseName: &release, Origin: "found",
				PlacedBy: "none", Role: "main", State: "present", LeftoverReason: &reason}, domain.System); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
