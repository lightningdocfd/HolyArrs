package sources

import (
	"context"
	"database/sql"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// listIRCRules returns the rules of a network, or every rule when networkID is 0.
func listIRCRules(ctx context.Context, q database.Lister, networkID int64) ([]IRCRule, error) {
	if networkID == 0 {
		return database.Select[IRCRule](ctx, q, "irc_rules", "1=1 ORDER BY id")
	}
	return database.Select[IRCRule](ctx, q, "irc_rules", "network_id = ? ORDER BY id", networkID)
}

// getIRCRule returns one rule.
func getIRCRule(ctx context.Context, q database.Querier, id int64) (IRCRule, error) {
	var r IRCRule
	err := database.Get(ctx, q, "irc_rules", id, &r)
	return r, err
}

// ircRulesNamed counts the rules of a network with a name, ignoring case and one id.
func ircRulesNamed(ctx context.Context, tx *sql.Tx, networkID int64, name string, id int64) (int, error) {
	var n int
	err := tx.QueryRowContext(ctx, "SELECT count(*) FROM irc_rules WHERE network_id = ? AND name = ? COLLATE NOCASE AND id != ?", networkID, name, id).Scan(&n)
	return n, err
}

func insertIRCRuleTx(tx *sql.Tx, r *IRCRule, by domain.Actor) (int64, error) {
	id, err := database.Insert(tx, "irc_rules", r, by)
	if err == nil {
		r.ID = id
	}
	return id, err
}

func updateIRCRuleTx(tx *sql.Tx, r *IRCRule, by domain.Actor) error {
	return database.Update(tx, "irc_rules", r, by)
}

// deleteIRCRuleTx removes a rule row. The rule's Source is removed apart, by Remove.
func deleteIRCRuleTx(ctx context.Context, tx *sql.Tx, id int64) error {
	_, err := tx.ExecContext(ctx, "DELETE FROM irc_rules WHERE id = ?", id)
	return err
}

// noteIRCAnnounce records that a rule just read an announce, or why it could not.
func noteIRCAnnounce(ctx context.Context, tx *sql.Tx, id int64, at time.Time, reason string) error {
	_, err := tx.ExecContext(ctx, "UPDATE irc_rules SET last_announce_at = ?, last_error = ? WHERE id = ?", database.FormatTime(at), reason, id)
	return err
}
