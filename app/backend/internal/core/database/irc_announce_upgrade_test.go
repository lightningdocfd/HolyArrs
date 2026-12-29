package database

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
)

// The IRC tables update rebuilds sources. Starting from the migrations that
// were there before it, every column of a Source row must come through with its
// value, including columns a later migration added. The columns are read from
// the database, so one added from now on is checked without editing this test.
func TestIRCAnnounceUpgradeKeepsEverySourceColumn(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	old, err := Open(dir, Options{MainMigrations: upTo(t, 291)})
	if err != nil {
		t.Fatal(err)
	}
	const meta = `'2026-10-01T00:00:00.000000000Z', '{"kind":"system"}', '2026-10-01T00:00:00.000000000Z', '{"kind":"system"}'`
	err = old.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO sources (id, created_at, created_by, updated_at, updated_by, name, protocol, format, url,
			secret_ref, use_for, kinds, categories, min_seeders, limits, proxy_id, priority, state, pause_reason, paused_until, extra,
			allow_local_network, proxy_url, proxy_secret_ref, proxy_allow_local_network, path_secret_ref, tags, downloader_id,
			multi_languages, no_language_languages, site_secret_ref, session_secret_ref)
			VALUES (7, ` + meta + `, 'Every column', 'torrent', 'site', 'https://t.example',
			41, '{"feed":true}', '["movie"]', '{"movie":[2000]}', 3, '{"grabs_per_window":5}', 9, 11, 'paused', 'down', '2026-11-01T00:00:00.000000000Z', '{"site":"x"}',
			1, 'http://proxy.example', 42, 1, 43, '["a"]', 12,
			'["en"]', '["fr"]', 44, 45)`)
		return err
	})
	if err != nil {
		_ = old.Close()
		t.Fatal(err)
	}
	read := func(s *Store) map[string]string {
		rows, err := s.Read().Query(`SELECT * FROM sources WHERE id = 7`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		cols, err := rows.Columns()
		if err != nil {
			t.Fatal(err)
		}
		if !rows.Next() {
			t.Fatal("the Source is gone")
		}
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for i, c := range cols {
			out[c] = fmt.Sprintf("%T %v", vals[i], vals[i])
		}
		return out
	}
	before := read(old)
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	for c, v := range before {
		if v == "<nil> <nil>" {
			t.Errorf("give %s a value above, or this test cannot tell it was kept", c)
		}
	}

	s, err := Open(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	after := read(s)
	for c, v := range before {
		if got, ok := after[c]; !ok {
			t.Errorf("column %s is gone", c)
		} else if got != v {
			t.Errorf("%s: %s, was %s", c, got, v)
		}
	}
}
