package music

import (
	"context"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// TestArtistSearchAlbumsQueryPlan verifies artistSearchAlbumsSQL drives from
// the single artist's parts/items/slots and checks files by primary key
// instead of running a global slots_state MULTI-INDEX OR with full files scans.
func TestArtistSearchAlbumsQueryPlan(t *testing.T) {
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })

	rows, err := s.Read().QueryContext(context.Background(), "EXPLAIN QUERY PLAN "+artistSearchAlbumsSQL, 1)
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
	if !strings.Contains(joined, "parts_album") && !strings.Contains(joined, "parts_title") {
		t.Fatalf("expected parts_album or parts_title in query plan:\n%s", joined)
	}
	for _, want := range []string{"items_part", "sqlite_autoindex_slots_1", "SEARCH mf USING INTEGER PRIMARY KEY"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected %q in query plan:\n%s", want, joined)
		}
	}
	for _, bad := range []string{"SCAN files", "MULTI-INDEX OR", "slots_state"} {
		if strings.Contains(joined, bad) {
			t.Fatalf("unexpected %q in query plan:\n%s", bad, joined)
		}
	}
}
