package subtitles

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// staleReference is the plain way: one sorted read of the whole library and
// WishFor on every row. staleFiles must name the same Files in the same order.
func staleReference(t *testing.T, s *Service, out []int64) []int64 {
	t.Helper()
	ctx, db := context.Background(), s.Store.Read()
	rows, err := db.Query(`SELECT f.id, i.title_id, f.version_id, i.id, l.wish, json_extract(f.media_info, '$.audio_languages'),
		json_extract(f.media_info, '$.audio_unknown'), ` + videoReplaced + ` FROM files f
		JOIN slots s ON s.file_id = f.id JOIN items i ON i.id = s.item_id
		JOIN titles t ON t.id = i.title_id LEFT JOIN subtitle_looks l ON l.file_id = f.id
		WHERE f.role = 'main' AND f.state = 'present' AND t.state != 'removed' AND i.kind IN ('movie', 'episode')
		ORDER BY l.looked_at IS NOT NULL, l.looked_at, f.id`)
	if err != nil {
		t.Fatal(err)
	}
	type row struct {
		file, title, version, item int64
		wish, audio                sql.NullString
		unknown                    sql.NullBool
		replaced                   bool
	}
	var all []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.file, &r.title, &r.version, &r.item, &r.wish, &r.audio, &r.unknown, &r.replaced); err != nil {
			t.Fatal(err)
		}
		all = append(all, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows.Close()
	for _, r := range all {
		if slices.Contains(out, r.file) {
			continue
		}
		if !r.replaced {
			w, err := WishFor(ctx, db, r.title, r.version, r.item)
			if err != nil {
				continue // a wish that cannot be read
			}
			var list []any
			_ = json.Unmarshal([]byte(r.audio.String), &list)
			info := map[string]any{"audio_languages": list}
			if r.unknown.Valid {
				info["audio_unknown"] = r.unknown.Bool
			}
			if len(w.Wants) == 0 || r.wish.Valid && r.wish.String == lookKey(w.Wants, audioOf(info)) {
				continue
			}
		}
		out = append(out, r.file)
	}
	return out
}

// #3440: the pass stops early and reads the wishes once, and still names the
// same Files in the same order as one sorted read of everything.
func TestStaleFilesSameAsFullRead(t *testing.T) {
	b := subPinSeed(t)
	ctx := context.Background()
	s := &Service{Store: b.f.st}
	total := 0
	check := func(name string) {
		t.Helper()
		total = len(staleReference(t, s, nil))
		for _, pre := range [][]int64{nil, {b.epFile[1], b.epFile[4]}} {
			full := staleReference(t, s, slices.Clone(pre))
			for _, limit := range []int{0, 1, 2, 50, 99, 100, 101, total - 1, total, total + 1} {
				seen := map[int64]bool{}
				for _, id := range pre {
					seen[id] = true
				}
				want := full[:min(len(full), max(limit, len(pre)))]
				got, err := s.staleFiles(ctx, limit, slices.Clone(pre), seen)
				if err != nil || fmt.Sprint(got) != fmt.Sprint(want) {
					t.Fatalf("%s, limit %d, %d given: got %d %v, want %d", name, limit, len(pre), len(got), err, len(want))
				}
			}
		}
	}
	check("one default language")
	if total < 500 {
		t.Fatalf("only %d stale Files, too few to test the limits", total)
	}

	// Files that hold two episodes, or 150 of them, are named once.
	subPinExec(t, b.f.st, "UPDATE slots SET file_id = ? WHERE item_id = ?", b.epFile[1], b.epItem[2])
	for _, it := range b.epItem[200:350] {
		subPinExec(t, b.f.st, "UPDATE slots SET file_id = ? WHERE item_id = ?", b.epFile[201], it)
	}
	check("Files with many episodes")

	// Wishes of a title, a Version and one episode inside the 150-episode File.
	for _, w := range []struct {
		title, ver, item int64
		wants            []Want
	}{
		{b.movies[0], 0, 0, []Want{}},
		{b.movies[1], 0, 0, []Want{{Language: "de", Audio: AudioMissing}}},
		{b.show, b.showVer, 0, []Want{}},
		{b.show, 0, b.epItem[340], []Want{{Language: "es"}}},
	} {
		if err := SetWish(ctx, b.f.st, w.title, w.ver, w.item, w.wants, false, domain.System); err != nil {
			t.Fatal(err)
		}
	}
	check("own wishes")
	if got, _ := s.staleFiles(ctx, 1<<30, nil, map[int64]bool{}); !slices.Contains(got, b.epFile[201]) {
		t.Fatal("the last episodes of a 150-episode File were not read")
	}

	// One wish that cannot be read leaves out its own title and no other.
	subPinExec(t, b.f.st, "UPDATE subtitle_wishes SET languages = '{}' WHERE title_id = ?", b.movies[1])
	check("a damaged wish")
	if got, err := s.staleFiles(ctx, 1<<30, nil, map[int64]bool{}); err != nil || slices.Contains(got, b.movieFile[1]) || !slices.Contains(got, b.movieFile[2]) {
		t.Fatalf("a damaged wish touched other titles, or its own was listed: %v", err)
	}

	// A look whose video was replaced since is listed with no wish at all, and
	// a title's own wish is still found when there is no default language.
	subPinExec(t, b.f.st, `UPDATE files SET updated_at = '2099-01-01T00:00:00Z', media_info = json_object('inspection_size', 9, 'inspection_modified', 9) WHERE id = ?`, b.epFile[8])
	wishAll(t, b.f)
	check("no default language")
	subPinExec(t, b.f.st, "DELETE FROM subtitle_wishes")
	check("nothing wanted anywhere")
	if total != 1 {
		t.Fatalf("%d stale Files with nothing wanted, want only the replaced video", total)
	}
}

// The never-looked read must not sort: that is what lets it stop early.
func TestStaleUnlookedReadsInOrder(t *testing.T) {
	b := subPinSeed(t)
	rows, err := b.f.st.Read().Query("EXPLAIN QUERY PLAN " + staleUnlookedSQL)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	usesSlotsFile := false
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(detail, "TEMP B-TREE") || strings.HasPrefix(detail, "SCAN s") {
			t.Fatalf("the read sorts or walks every slot: %s", detail)
		}
		usesSlotsFile = usesSlotsFile || strings.Contains(detail, "slots_file")
	}
	if err := rows.Err(); err != nil || !usesSlotsFile {
		t.Fatalf("slots_file index used: %v, %v", usesSlotsFile, err)
	}
}
