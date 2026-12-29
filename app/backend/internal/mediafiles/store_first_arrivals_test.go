package mediafiles

import (
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// Home asks this for each Item that arrived lately: it must go by index from
// those Titles and Items, never read all files or Slots.
func TestFirstArrivalsPlanUsesIndexes(t *testing.T) {
	t.Parallel()
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	rows, err := s.Read().Query("EXPLAIN QUERY PLAN "+firstArrivalsSQL, "[1,2]", "[3,4]")
	if err != nil {
		t.Fatal(err)
	}
	var plan []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	all := strings.Join(plan, " / ")
	// Each older copy must look its own Slot up. The other way round (every
	// Slot searching all older copies) took 7 s for a show of 2,000 episodes.
	if strings.Contains(all, "AUTOMATIC") || !strings.Contains(all, "SEARCH s USING INTEGER PRIMARY KEY (rowid=?)") {
		t.Errorf("searches the older copies once for each Slot: %s", all)
	}
	for _, d := range plan {
		for _, table := range []string{"SCAN v", "SCAN f", "SCAN s", "SCAN versions", "SCAN files", "SCAN slots"} {
			if d == table || strings.HasPrefix(d, table+" ") {
				t.Errorf("reads a whole table (%s): %s", d, all)
			}
		}
	}
	for _, want := range []string{"(title_id=?)", "(version_id=?)", "(item_id=?)"} {
		if !strings.Contains(all, want) {
			t.Errorf("plan lacks %s: %s", want, all)
		}
	}
}
