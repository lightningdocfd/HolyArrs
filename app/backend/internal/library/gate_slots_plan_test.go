package library

import (
	"context"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// Each title's gate check reads its own slots, never every wanted slot: a refresh of all titles runs it once per title (#1982).
func TestGateSlotsStartFromTheTitle(t *testing.T) {
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	for _, where := range []string{gateSlotsSQL, lookingSlotsSQL} {
		rows, err := s.Read().QueryContext(context.Background(), "EXPLAIN QUERY PLAN "+"SELECT id FROM slots WHERE "+where, 1)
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
		_ = rows.Close()
		if len(plan) == 0 {
			t.Fatal("no plan")
		}
		for _, step := range plan {
			if strings.Contains(step, "slots_state") {
				t.Fatalf("the plan walks every slot by state:\n%s", strings.Join(plan, "\n"))
			}
		}
	}
}
