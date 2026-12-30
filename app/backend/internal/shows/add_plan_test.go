package shows

import (
	"context"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// TestShowSeasonsByHandQueryPlan verifies seasonsToSearchSQL drives from the
// single show's parts/items/slots and checks files by primary key instead of
// running a global slots_state MULTI-INDEX OR with full files scans.
func TestShowSeasonsByHandQueryPlan(t *testing.T) {
	s := open(t)
	ctx := context.Background()

	check := func(name, query string, expectMF bool) {
		t.Helper()
		rows, err := s.Read().QueryContext(ctx, "EXPLAIN QUERY PLAN "+query, 1)
		if err != nil {
			t.Fatalf("%s: explain: %v", name, err)
		}
		defer rows.Close()
		var lines []string
		for rows.Next() {
			var id, parent, unused int
			var detail string
			if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
				t.Fatalf("%s: scan: %v", name, err)
			}
			lines = append(lines, detail)
		}
		if err := rows.Err(); err != nil {
			t.Fatalf("%s: rows err: %v", name, err)
		}
		joined := strings.Join(lines, "\n")
		for _, want := range []string{"parts_title", "items_part", "sqlite_autoindex_slots_1"} {
			if !strings.Contains(joined, want) {
				t.Fatalf("%s: expected %q in query plan:\n%s", name, want, joined)
			}
		}
		if expectMF && !strings.Contains(joined, "SEARCH mf USING INTEGER PRIMARY KEY") {
			t.Fatalf("%s: expected primary-key lookup on mf in query plan:\n%s", name, joined)
		}
		for _, bad := range []string{"SCAN files", "MULTI-INDEX OR", "slots_state"} {
			if strings.Contains(joined, bad) {
				t.Fatalf("%s: unexpected %q in query plan:\n%s", name, bad, joined)
			}
		}
	}

	check("ShowSeasonsByHand", seasonsToSearchSQL(mediafiles.GoneSlotSQL), true)
	check("ShowSeasonsToSearch", seasonsToSearchSQL("0"), false)
}
