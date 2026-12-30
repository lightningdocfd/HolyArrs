package requests

import (
	"context"
	"database/sql"
	"testing"
)

// Clearing some alerts reads only those, and never another person's.
func TestMarkTheseRead(t *testing.T) {
	ctx := context.Background()
	r := newRig(t)
	id := func(user int64) (n int64) {
		if err := r.st.Write(ctx, func(tx *sql.Tx) error {
			res, err := tx.Exec(tellSQL, "2026-12-22T20:00:00Z", user, "ready", "x", nil, nil)
			if err == nil {
				n, err = res.LastInsertId()
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return n
	}
	unread := func(user int64) int {
		_, n, err := Messages(ctx, r.st.Read(), user, 30)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	a1, a2, b1 := id(r.ana.UserID), id(r.ana.UserID), id(r.bo.UserID)
	for _, ids := range [][]int64{nil, {}, {0, -1, 999999}} {
		if err := MarkTheseRead(ctx, r.st, r.ana.UserID, ids); err != nil || unread(r.ana.UserID) != 2 {
			t.Fatalf("%v: err %v, unread %d", ids, err, unread(r.ana.UserID))
		}
	}
	if err := MarkTheseRead(ctx, r.st, r.ana.UserID, []int64{a1, a1, b1}); err != nil {
		t.Fatal(err)
	}
	if a, b := unread(r.ana.UserID), unread(r.bo.UserID); a != 1 || b != 1 {
		t.Fatalf("ana %d, bo %d unread, want 1 and 1", a, b)
	}
	if err := MarkTheseRead(ctx, r.st, r.ana.UserID, []int64{a2}); err != nil || unread(r.ana.UserID) != 0 {
		t.Fatalf("err %v, unread %d", err, unread(r.ana.UserID))
	}
}
