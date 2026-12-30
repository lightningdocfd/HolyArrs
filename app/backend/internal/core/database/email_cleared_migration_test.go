package database

import (
	"context"
	"database/sql"
	"testing"
)

// 0338 remembers an email that was taken out. Emails that are there stay, and
// an empty one from before counts as never typed.
func TestEmailClearedMigration(t *testing.T) {
	dir := t.TempDir()
	old, err := Open(dir, Options{MainMigrations: upTo(t, 337)})
	if err != nil {
		t.Fatal(err)
	}
	err = old.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO users(id, created_at, created_by, updated_at, updated_by, name, role, password_hash) VALUES
			(1, 't', '{}', 't', '{}', 'maria', 'member', 'HASH'), (2, 't', '{}', 't', '{}', 'jo', 'member', 'HASH')`)
		if err == nil {
			_, err = tx.Exec(`INSERT INTO user_ask_settings (user_id, email) VALUES (1, 'maria@example.test'), (2, '')`)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = old.Close()

	s, err := Open(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var emails string
	var cleared int
	if err := s.Read().QueryRow("SELECT group_concat(email, '|' ORDER BY user_id), sum(email_cleared) FROM user_ask_settings").Scan(&emails, &cleared); err != nil || emails != "maria@example.test|" || cleared != 0 {
		t.Errorf("emails %q, %d taken out: %v", emails, cleared, err)
	}
}
