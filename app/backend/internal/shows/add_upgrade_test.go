package shows

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A show whose TMDB id only repeats its TVDB id is not on the server because
// another show with that number is.
func TestAddShowUpgradeCopiedID(t *testing.T) {
	svc, s, tmdb, maze := addShowService(t)
	ctx := context.Background()
	addShowFolder(t, s)
	sh := labShow("tmdb", "900")
	sh.IDs = map[string]string{"tmdb": "900", "tvdb": "900"}
	tmdb.set(sh, "tvdb:900", "tmdb:900")
	maze.set(sh, "tvdb:900")
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO media_servers(created_at, created_by, updated_at, updated_by, name, kind, url, enabled)
			VALUES ('2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}', 'Home', 'plex', 'http://plex', 1)`); err != nil {
			return err
		}
		return mediafiles.ReplaceServerCopies(tx, 1, []mediafiles.ServerCopyRow{{Kind: "show", Ref: "tmdb:900",
			Copy: mediafiles.ServerCopy{Season: 1, Episode: 1, Name: "Other.S01E01.HDTV", MediaInfo: map[string]any{"resolution": "720p"}}}})
	}); err != nil {
		t.Fatal(err)
	}
	id, _, err := svc.AddShow(ctx, "tvdb:900", ShowAddOptions{UpgradeOverServer: true}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	var ids string
	var n int
	if err := s.Read().QueryRow("SELECT source_ids, (SELECT count(*) FROM items WHERE title_id = titles.id AND keep_up_to_date = 1) FROM titles WHERE id = ?", id).Scan(&ids, &n); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ids, `"tmdb":"900"`) || !strings.Contains(ids, `"tvdb":"900"`) {
		t.Fatalf("not a copied id: %s", ids)
	}
	if n != 0 {
		t.Fatalf("%d episodes kept for another show's copies (ids %s)", n, ids)
	}
}

func TestAddShowUpgradeOverServerKeepsOnlyWeakCopies(t *testing.T) {
	svc, s, _, _ := addShowService(t)
	ctx := context.Background()
	addShowFolder(t, s)
	err := s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO media_servers(created_at, created_by, updated_at, updated_by, name, kind, url, enabled)
			VALUES ('2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}', 'Debrid Plex', 'plex', 'http://plex', 1)`); err != nil {
			return err
		}
		cp := func(e int, name, res string) mediafiles.ServerCopyRow {
			return mediafiles.ServerCopyRow{Kind: "show", Ref: "tvdb:200", Copy: mediafiles.ServerCopy{Season: 1, Episode: e, Name: name,
				MediaInfo: map[string]any{"resolution": res}}}
		}
		return mediafiles.ReplaceServerCopies(tx, 1, []mediafiles.ServerCopyRow{
			cp(1, "Lab.Show.S01E01.HDTV", "720p"), cp(2, "Lab.Show.S01E02.1080p.WEB-DL", "1080p")})
	})
	if err != nil {
		t.Fatal(err)
	}
	id, _, err := svc.AddShow(ctx, "tmdb:100", ShowAddOptions{UpgradeOverServer: true}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if !mediafiles.UpgradesOverServer(ctx, s.Read(), id) {
		t.Fatal("the show is not marked")
	}
	rows, err := s.Read().QueryContext(ctx, `SELECT json_extract(numbers, '$.season'), json_extract(numbers, '$.episode') FROM items
		WHERE title_id = ? AND keep_up_to_date = 1`, id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var kept [][2]int
	for rows.Next() {
		var k [2]int
		if err := rows.Scan(&k[0], &k[1]); err != nil {
			t.Fatal(err)
		}
		kept = append(kept, k)
	}
	if len(kept) != 1 || kept[0] != [2]int{1, 1} {
		t.Fatalf("kept %v, want only S01E01", kept)
	}
}
