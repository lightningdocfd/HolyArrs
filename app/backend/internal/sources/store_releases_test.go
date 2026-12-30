package sources

import (
	"context"
	"fmt"
	"slices"
	"testing"
)

func TestTurnedDownNames(t *testing.T) {
	f := seed(t, "")
	ctx := context.Background()

	// 1. Not turned down and no turned_down_slot_ids -> must be excluded.
	addRelease(t, f, "Passed.Over.No.TurnDown", "passed_over")

	// 2. Whole release turned down for f.slotID -> name + info_hash included.
	idWhole := addRelease(t, f, "Turned.Down.Whole", "turned_down")
	exec(t, f, fmt.Sprintf(`UPDATE releases SET info_hash = 'deadbeef' WHERE id = %d`, idWhole))

	// 3. Slot-only turn-down (state != 'turned_down', verdict has turned_down_slot_ids) -> included.
	idSlotOnly := addRelease(t, f, "Turned.Down.SlotOnly", "passed_over")
	exec(t, f, fmt.Sprintf(`UPDATE releases SET verdict = '{"turned_down_slot_ids":[%d]}' WHERE id = %d`, f.slotID, idSlotOnly))

	// 4. Turned down for a different slot -> excluded.
	idOther := addRelease(t, f, "Turned.Down.OtherSlot", "turned_down")
	exec(t, f, fmt.Sprintf(`UPDATE releases SET matched_slot_ids = '[%d]' WHERE id = %d`, f.slotID+999, idOther))

	names, err := turnedDownNames(ctx, f.s.Read(), []int64{f.slotID})
	if err != nil {
		t.Fatalf("turnedDownNames: %v", err)
	}
	got := names[f.slotID]
	want := []string{"Turned.Down.Whole", "deadbeef", "Turned.Down.SlotOnly"}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("turnedDownNames = %v, want %v", got, want)
	}
}
