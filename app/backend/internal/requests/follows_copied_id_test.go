package requests

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/alerts"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/shows"
)

// A Library show whose TMDB id only repeats its TVDB or TVmaze id is not the
// show TMDB has under that number: following that one never follows,
// unfollows or lands on the Library show.
func TestFollowsLeaveACopiedShowIDOut(t *testing.T) {
	for name, ids := range map[string]string{
		"TVDB":   `{"tmdb":"100","tvdb":"100"}`,
		"TVmaze": `{"tmdb":"100","tvdb":"9","tvmaze":"100"}`,
	} {
		t.Run(name, func(t *testing.T) {
			r := showRig(t)
			ctx := context.Background()
			tid, _, err := shows.New(r.svc.Library).AddShow(ctx, "tmdb:100", shows.ShowAddOptions{Seasons: "all"}, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			if err := r.st.Write(ctx, func(tx *sql.Tx) error {
				_, err := tx.Exec("UPDATE titles SET source_ids = ? WHERE id = ?", ids, tid)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			count := func(q string, args ...any) (n int) {
				t.Helper()
				if err := r.st.Read().QueryRow(q, args...).Scan(&n); err != nil {
					t.Fatal(err)
				}
				return n
			}

			// bo follows the Library show itself, not the other one.
			if err := r.svc.Follow(ctx, r.bo, tid); err != nil {
				t.Fatal(err)
			}
			if on, err := r.svc.IsFollowingShowTMDB(ctx, r.bo.UserID, "100"); err != nil || on {
				t.Errorf("the other show reads as followed: %v %v", on, err)
			}
			// ana follows the other show: the follow waits for that show.
			if id, err := r.svc.FollowShowTMDB(ctx, r.ana, "100"); err != nil || id != 0 {
				t.Errorf("followed title %d, %v", id, err)
			}
			if on, _ := r.svc.IsFollowing(ctx, r.ana.UserID, tid); on {
				t.Error("ana follows the Library show")
			}
			// The Library show is no arrival of the other one.
			if n, err := r.svc.LandTMDBFollows(ctx, tid); err != nil || n != 0 {
				t.Errorf("landed for %d, %v", n, err)
			}
			if n := count("SELECT count(*) FROM tmdb_follows WHERE user_id = ? AND tmdb_id = '100'", r.ana.UserID); n != 1 {
				t.Errorf("%d waiting follows, want ana's kept", n)
			}
			if n := count("SELECT count(*) FROM messages"); n != 0 {
				t.Errorf("%d messages say the other show is in the Library", n)
			}
			// Both follows of one person are listed, and stopping one keeps the other.
			if _, err := r.svc.FollowShowTMDB(ctx, r.bo, "100"); err != nil {
				t.Fatal(err)
			}
			if n := count("SELECT count(*) FROM ("+followingSQL2+")", r.bo.UserID, r.bo.UserID, r.bo.UserID); n != 1 {
				t.Errorf("%d waiting follows listed for bo, want 1", n)
			}
			if err := r.svc.UnfollowShowTMDB(ctx, r.bo.UserID, "100"); err != nil {
				t.Fatal(err)
			}
			if on, _ := r.svc.IsFollowing(ctx, r.bo.UserID, tid); !on {
				t.Error("stopping the other show's follow ended the Library show's")
			}
		})
	}
}

// The streaming clean-up offers to remove files, so it never checks a show by
// a copied TMDB id: on TMDB that number is another show, on its own services.
func TestCleanupLeavesACopiedShowIDOut(t *testing.T) {
	r := showRig(t)
	ctx := context.Background()
	want := map[string]bool{}
	for _, c := range []struct {
		kind, name, ids string
		listed          bool
	}{
		{"show", "TVDB copy", `{"tmdb":"501","tvdb":"501"}`, false},
		{"show", "TVmaze copy", `{"tmdb":"502","tvdb":"9","tvmaze":"502"}`, false},
		{"show", "Real", `{"tmdb":"503","tvdb":"9503"}`, true},
		{"show", "Only TMDB", `{"tmdb":"505"}`, true},
		{"movie", "Movie", `{"tmdb":"504","tvdb":"504"}`, true},
	} {
		id := withFile(t, r, c.name, "1", 10)
		if err := r.st.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE titles SET kind = ?, source_ids = ? WHERE id = ?", c.kind, c.ids, id)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if c.listed {
			want[c.name] = true
		}
	}
	got, err := mediafiles.TitlesOnDisk(ctx, r.st.Read())
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range got {
		if !want[x.Name] {
			t.Errorf("%s would be checked by another show's number %s", x.Name, x.TMDBID)
		}
		delete(want, x.Name)
	}
	if len(want) != 0 {
		t.Errorf("not checked: %v", want)
	}
}

// People waiting for the show under its real number land on the Library show
// once a refresh puts that number in place of the copied one; a refresh that
// changes nothing lands nobody.
func TestRefreshThatCorrectsACopiedIDLandsFollows(t *testing.T) {
	for _, c := range []struct {
		name, ids string
		land      bool
	}{
		{"corrected", `{"tmdb":"200","tvdb":"200","imdb":"tt0100"}`, true},
		{"already right", `{"tmdb":"100","tvdb":"200","imdb":"tt0100"}`, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := showRig(t)
			ctx := context.Background()
			sh := shows.New(r.svc.Library)
			tid, _, err := sh.AddShow(ctx, "tmdb:100", shows.ShowAddOptions{Seasons: "all"}, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			if err := r.st.Write(ctx, func(tx *sql.Tx) error {
				if _, err := tx.Exec("UPDATE titles SET source_ids = ? WHERE id = ?", c.ids, tid); err != nil {
					return err
				}
				_, err := tx.Exec("INSERT INTO tmdb_follows (user_id, kind, tmdb_id, created_at) VALUES (?, 'show', '100', '2026-01-01T00:00:00Z')", r.ana.UserID)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			r.svc.WatchTMDBFollows()
			for range 2 { // the second refresh finds nothing to correct
				if _, err := sh.RefreshShow(ctx, tid, domain.System, nil); err != nil {
					t.Fatal(err)
				}
				// Landing runs beside the refresh; it is done once its alert is out.
				for range 200 {
					if !c.land || r.fake.count(alerts.MomentNewEpisodes) > 0 {
						break
					}
					time.Sleep(20 * time.Millisecond)
				}
			}
			if on, _ := r.svc.IsFollowing(ctx, r.ana.UserID, tid); on != c.land {
				t.Errorf("follows the Library show: %v, want %v", on, c.land)
			}
			var told int
			_ = r.st.Read().QueryRow("SELECT count(*) FROM messages").Scan(&told)
			if (told == 1) != c.land || told > 1 {
				t.Errorf("%d messages", told)
			}
		})
	}
}
