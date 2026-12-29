package database

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"
)

// 0306 widens the Source format check for IRC rules without touching a Source
// or Release that is already stored, and adds the network, channel and rule
// tables with their checks and cascades.
func TestIRCAnnounceMigration(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	old, err := Open(dir, Options{MainMigrations: upTo(t, 305)})
	if err != nil {
		t.Fatal(err)
	}
	const meta = `'2026-10-01T00:00:00.000000000Z', '{"kind":"system"}', '2026-10-01T00:00:00.000000000Z', '{"kind":"system"}'`
	err = old.Write(ctx, func(tx *sql.Tx) error {
		for _, q := range []string{
			`INSERT INTO sources (id, created_at, created_by, updated_at, updated_by, name, protocol, format, url, secret_ref, tags, downloader_id)
				VALUES (7, ` + meta + `, 'Old', 'torrent', 'torznab', 'http://x/api', 41, '["a"]', 3)`,
			`INSERT INTO sources (id, created_at, created_by, updated_at, updated_by, name, protocol, format, url)
				VALUES (30, ` + meta + `, 'Gone', 'torrent', 'torznab', 'http://x/gone')`,
			`DELETE FROM sources WHERE id = 30`,
			`INSERT INTO releases (id, created_at, created_by, updated_at, updated_by, source_id, name, link_ref, protocol, found_by)
				VALUES (9, ` + meta + `, 7, 'Name', 'http://x/1', 'torrent', 'feed')`,
		} {
			if _, err := tx.Exec(q); err != nil {
				return fmt.Errorf("%w: %s", err, q)
			}
		}
		return nil
	})
	_ = old.Close()
	if err != nil {
		t.Fatal(err)
	}
	s, err := Open(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	db := s.Read()

	var name, tags string
	var ref, dl int64
	if err := db.QueryRow(`SELECT name, secret_ref, tags, downloader_id FROM sources WHERE id = 7`).Scan(&name, &ref, &tags, &dl); err != nil ||
		name != "Old" || ref != 41 || tags != `["a"]` || dl != 3 {
		t.Fatalf("source after: %q %d %q %d %v", name, ref, tags, dl, err)
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM releases WHERE source_id = 7`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("releases after: %d %v", n, err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type = 'trigger' AND name IN ('import_created_source_resumed', 'import_created_source_gone')`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("source triggers: %d %v", n, err)
	}

	// A Source id handed out before is never handed out again, as since the id history migration.
	var next int64
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		r, err := tx.Exec(`INSERT INTO sources (created_at, created_by, updated_at, updated_by, name, protocol, format, url) VALUES (` + meta + `, 'Next', 'torrent', 'torznab', 'http://x/next')`)
		if err != nil {
			return err
		}
		next, err = r.LastInsertId()
		return err
	}); err != nil || next <= 30 {
		t.Fatalf("new Source id %d after id 30 was removed: %v", next, err)
	}

	exec := func(q string, args ...any) error {
		return s.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec(q, args...); return err })
	}
	const src = `INSERT INTO sources (id, created_at, created_by, updated_at, updated_by, name, protocol, format, url) VALUES (%d, ` + meta + `, '%s', 'torrent', '%s', 'https://t.example')`
	if err := exec(fmt.Sprintf(src, 20, "Tracker (IRC)", "irc")); err != nil {
		t.Fatalf("irc format refused: %v", err)
	}
	if err := exec(fmt.Sprintf(src, 21, "Bad", "ftp")); err == nil {
		t.Fatal("an unknown format was accepted")
	}

	const net = `INSERT INTO irc_networks (id, created_at, created_by, updated_at, updated_by, name, server, nick%s) VALUES (%d, ` + meta + `, '%s', 'irc.example:6697', 'me'%s)`
	if err := exec(fmt.Sprintf(net, "", 1, "Net", "")); err != nil {
		t.Fatal(err)
	}
	for what, q := range map[string]string{
		"same name in another case": fmt.Sprintf(net, "", 2, "NET", ""),
		"bad tls":                   fmt.Sprintf(net, ", tls", 3, "Net3", ", 2"),
		"bad state":                 fmt.Sprintf(net, ", state", 4, "Net4", ", 'bogus'"),
		"empty name":                fmt.Sprintf(net, "", 5, "", ""),
	} {
		if err := exec(q); err == nil {
			t.Errorf("%s was accepted", what)
		}
	}
	var tls int
	var state string
	if err := db.QueryRow(`SELECT tls, state FROM irc_networks WHERE id = 1`).Scan(&tls, &state); err != nil || tls != 1 || state != "idle" {
		t.Fatalf("network defaults: %d %q %v", tls, state, err)
	}

	const ch = `INSERT INTO irc_channels (created_at, created_by, updated_at, updated_by, network_id, name) VALUES (` + meta + `, 1, '%s')`
	if err := exec(fmt.Sprintf(ch, "#announce")); err != nil {
		t.Fatal(err)
	}
	if err := exec(fmt.Sprintf(ch, "#ANNOUNCE")); err == nil || !strings.Contains(err.Error(), "UNIQUE") {
		t.Fatalf("a channel twice in another case: %v", err)
	}
	const rule = `INSERT INTO irc_rules (created_at, created_by, updated_at, updated_by, network_id, source_id, name, definition) VALUES (` + meta + `, 1, %d, 'Rule', '%s')`
	if err := exec(fmt.Sprintf(rule, 20, `not json`)); err == nil {
		t.Fatal("a definition that is not JSON was accepted")
	}
	if err := exec(fmt.Sprintf(rule, 20, `{}`)); err != nil {
		t.Fatal(err)
	}
	if err := exec(`DELETE FROM sources WHERE id = 20`); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM irc_rules`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("rules after their Source went: %d %v", n, err)
	}
	if err := exec(`DELETE FROM irc_networks WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM irc_channels`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("channels after their network went: %d %v", n, err)
	}
}

// A Source table with no rows left still keeps its id counter through 0306.
func TestIRCAnnounceMigrationKeepsCounterWithNoSources(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	old, err := Open(dir, Options{MainMigrations: upTo(t, 305)})
	if err != nil {
		t.Fatal(err)
	}
	const meta = `'2026-10-01T00:00:00.000000000Z', '{"kind":"system"}', '2026-10-01T00:00:00.000000000Z', '{"kind":"system"}'`
	err = old.Write(ctx, func(tx *sql.Tx) error {
		for _, q := range []string{
			`INSERT INTO sources (id, created_at, created_by, updated_at, updated_by, name, protocol, format, url) VALUES (40, ` + meta + `, 'Gone', 'torrent', 'torznab', 'http://x/gone')`,
			`DELETE FROM sources WHERE id = 40`,
		} {
			if _, err := tx.Exec(q); err != nil {
				return fmt.Errorf("%w: %s", err, q)
			}
		}
		return nil
	})
	_ = old.Close()
	if err != nil {
		t.Fatal(err)
	}
	s, err := Open(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var next int64
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		r, err := tx.Exec(`INSERT INTO sources (created_at, created_by, updated_at, updated_by, name, protocol, format, url) VALUES (` + meta + `, 'Next', 'torrent', 'torznab', 'http://x/next')`)
		if err != nil {
			return err
		}
		next, err = r.LastInsertId()
		return err
	}); err != nil || next <= 40 {
		t.Fatalf("new Source id %d after id 40 was removed from an empty table: %v", next, err)
	}
}
