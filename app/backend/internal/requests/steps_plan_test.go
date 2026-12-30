package requests

import (
	"context"
	"strings"
	"testing"
)

// The step of an ask starts from its title, not from every wanted Slot in the
// Library.
func TestAskStepNotKeptStartsFromTheTitle(t *testing.T) {
	rows, err := newRig(t).st.Read().QueryContext(context.Background(), "EXPLAIN QUERY PLAN "+stepNotKeptSQL, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan strings.Builder
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plan.WriteString(detail + "\n")
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if got := plan.String(); !strings.Contains(got, "items_title") || strings.Contains(got, "slots_state") {
		t.Fatalf("does not start from the one title:\n%s", got)
	}
}
