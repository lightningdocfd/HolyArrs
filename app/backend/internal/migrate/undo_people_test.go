package migrate

import (
	"context"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// An undo follows the People page: an admin's undo takes the members out and
// leaves an admin the import made; the owner's takes both.
func TestUndoFollowsThePeoplePage(t *testing.T) {
	const alKey = "person:seerr:5"
	for name, c := range map[string]struct {
		by    int64
		stays int
	}{"owner": {1, 0}, "admin": {50, 1}} {
		t.Run(name, func(t *testing.T) {
			l := newMoveLabWith(t, func(_, _, seerr *Snapshot) {
				seerr.Users = append(seerr.Users, User{SourceID: 5, Name: "Al", Admin: true})
			})
			l.set(t, `INSERT INTO users (id, created_at, created_by, updated_at, updated_by, name, role, password_hash, state, perms)
				SELECT 50, created_at, created_by, updated_at, updated_by, 'Second', 'admin', 'x', state, perms FROM users WHERE id = 1`)
			mv := l.move(t, Choices{People: map[string]string{alKey: PersonAdmin}})
			if n := l.count(t, "SELECT count(*) FROM users WHERE name = 'Al' AND role = 'admin' AND state = 'disabled'"); mv.State != "done" || n != 1 {
				t.Fatalf("move %s, admins made %d", mv.State, n)
			}
			rep, err := l.mv.Undo(context.Background(), mv.ID, domain.Actor{Kind: "user", ID: c.by})
			if err != nil {
				t.Fatal(err)
			}
			if n := l.count(t, "SELECT count(*) FROM users WHERE name = 'Al'"); n != c.stays {
				t.Fatalf("Al after the undo: %d, want %d", n, c.stays)
			}
			if n := l.count(t, "SELECT count(*) FROM users WHERE name = 'Ana'"); n != 0 {
				t.Fatal("the member stayed")
			}
			if got := lineOf(t, rep, alKey); (got.Result == ResKept && got.Detail == keptAdmin) != (c.stays == 1) {
				t.Fatalf("report %+v", got)
			}
		})
	}
}

// Only the owner can be the old app's owner; an admin's import brings them
// over as a member, whatever the request says.
func TestOnlyTheOwnerIsTheOldOwner(t *testing.T) {
	t.Parallel()
	s := &Snapshot{Kind: Seerr, Users: []User{{SourceID: 1, Name: "luis", Admin: true, Owner: true}}}
	for limited, role := range map[bool]string{false: "owner", true: "member"} {
		p := BuildPlan([]Input{{1, s}}, Choices{Limited: limited, People: map[string]string{"person:seerr:1": PersonOwner}})
		if it := item(t, p, GroupPeople, "person:seerr:1"); it.Person.Role != role || limited && it.Why != "" {
			t.Fatalf("limited %v: %+v %+v", limited, it, it.Person)
		}
	}
}
