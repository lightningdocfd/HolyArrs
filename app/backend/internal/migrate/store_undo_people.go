package migrate

import (
	"context"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// keptAdmin is the People page's own answer to an admin who deletes an admin.
const keptAdmin = "only the owner can delete an admin"

// mayRemovePerson follows the People page: a member may go in anyone's undo,
// an admin only in the owner's.
func (m *Mover) mayRemovePerson(ctx context.Context, id int64, by domain.Actor) bool {
	var ok bool
	err := m.Store.Read().QueryRowContext(ctx, `SELECT NOT EXISTS (SELECT 1 FROM users WHERE id = ? AND role != 'member')
		OR EXISTS (SELECT 1 FROM users WHERE id = ? AND role = 'owner')`, id, by.ID).Scan(&ok)
	return err == nil && ok
}
