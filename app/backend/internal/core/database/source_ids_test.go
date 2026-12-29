package database

import (
	"context"
	"database/sql"
	"reflect"
	"testing"
)

func TestSourceIDsNeverReused(t *testing.T) {
	for _, name := range []string{"fresh", "upgrade empty", "upgrade populated"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			ctx := context.Background()
			if name != "fresh" {
				old, err := Open(dir, Options{MainMigrations: upTo(t, 186)})
				if err != nil {
					t.Fatal(err)
				}
				if name == "upgrade populated" {
					err = old.Write(ctx, func(tx *sql.Tx) error {
						_, err := tx.Exec(`INSERT INTO sources(id,created_at,created_by,updated_at,updated_by,name,protocol,format,url) VALUES(47,'t','{}','t','{}','Saved source','torrent','torznab','http://owned-source')`)
						return err
					})
				}
				_ = old.Close()
				if err != nil {
					t.Fatal(err)
				}
			}
			s, err := Open(dir, Options{})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = s.Close() }()
			add := func() int64 {
				t.Helper()
				var id int64
				if err := s.Write(ctx, func(tx *sql.Tx) error {
					r, err := tx.Exec(`INSERT INTO sources(created_at,created_by,updated_at,updated_by,name,protocol,format,url) VALUES('t','{}','t','{}','New source','torrent','torznab','http://owned-source')`)
					if err != nil {
						return err
					}
					id, err = r.LastInsertId()
					return err
				}); err != nil {
					t.Fatal(err)
				}
				return id
			}
			remove := func(q string, args ...any) {
				t.Helper()
				if err := s.Write(ctx, func(tx *sql.Tx) error {
					_, err := tx.Exec(q, args...)
					return err
				}); err != nil {
					t.Fatal(err)
				}
			}
			first := add()
			if name == "upgrade populated" && first <= 47 {
				t.Fatalf("new id %d did not exceed the saved id", first)
			}
			remove("DELETE FROM sources WHERE id = ?", first)
			second := add()
			if second <= first {
				t.Fatalf("deleted newest id %d reused as %d", first, second)
			}
			remove("DELETE FROM sources")
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			s, err = Open(dir, Options{})
			if err != nil {
				t.Fatal(err)
			}
			if third := add(); third <= second {
				t.Fatalf("id %d reused as %d after emptying and reopening", second, third)
			}
		})
	}
}

func TestSourceIDsReserveDeletedImportHistory(t *testing.T) {
	for _, tc := range []struct {
		name           string
		keptID, wantID int64
		run187         bool
		emptyAfter187  bool
	}{
		{"emptied before upgrade", 0, 84, false, false},
		{"deleted newest before upgrade", 7, 84, false, false},
		{"surviving newest", 120, 121, false, false},
		{"already upgraded empty", 0, 84, true, false},
		{"already upgraded populated", 7, 84, true, false},
		{"already upgraded then emptied", 120, 121, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			dir := t.TempDir()
			old, err := Open(dir, Options{MainMigrations: upTo(t, 186)})
			if err != nil {
				t.Fatal(err)
			}
			err = old.Write(ctx, func(tx *sql.Tx) error {
				for _, q := range []string{
					`INSERT INTO sources(id,created_at,created_by,updated_at,updated_by,name,protocol,format,url) VALUES(83,'t','{}','t','{}','Deleted source','torrent','torznab','http://owned-source')`,
					`INSERT INTO import_created(tbl,item_id,live) VALUES('sources',83,1),('downloaders',9999,0)`,
					`DELETE FROM sources WHERE id=83`,
				} {
					if _, err := tx.Exec(q); err != nil {
						return err
					}
				}
				if tc.keptID != 0 {
					_, err := tx.Exec(`INSERT INTO sources(id,created_at,created_by,updated_at,updated_by,name,protocol,format,url) VALUES(?,'t','{}','t','{}','Kept source','torrent','torznab','http://owned-source')`, tc.keptID)
					return err
				}
				return nil
			})
			_ = old.Close()
			if err != nil {
				t.Fatal(err)
			}
			if tc.run187 {
				migrated, err := Open(dir, Options{MainMigrations: upTo(t, 187)})
				if err != nil {
					t.Fatal(err)
				}
				if tc.emptyAfter187 {
					if err := migrated.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec(`DELETE FROM sources`); return err }); err != nil {
						_ = migrated.Close()
						t.Fatal(err)
					}
				}
				if err := migrated.Close(); err != nil {
					t.Fatal(err)
				}
			}
			s, err := Open(dir, Options{})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = s.Close() }()
			add := func(want int64) {
				t.Helper()
				if err := s.Write(ctx, func(tx *sql.Tx) error {
					r, err := tx.Exec(`INSERT INTO sources(created_at,created_by,updated_at,updated_by,name,protocol,format,url) VALUES('t','{}','t','{}','New source','torrent','torznab','http://owned-source')`)
					if err != nil {
						return err
					}
					id, err := r.LastInsertId()
					if err == nil && id != want {
						t.Errorf("new Source id = %d, want %d", id, want)
					}
					return err
				}); err != nil {
					t.Fatal(err)
				}
			}
			add(tc.wantID)
			if err := s.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec(`DELETE FROM sources`); return err }); err != nil {
				t.Fatal(err)
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			s, err = Open(dir, Options{})
			if err != nil {
				t.Fatal(err)
			}
			add(tc.wantID + 1)
		})
	}
}

func TestSourceIDsMigrationKeepsRows(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	old, err := Open(dir, Options{MainMigrations: upTo(t, 186)})
	if err != nil {
		t.Fatal(err)
	}
	err = old.Write(ctx, func(tx *sql.Tx) error {
		for _, q := range []string{
			`INSERT INTO sources(id,created_at,created_by,updated_at,updated_by,name,protocol,format,url,secret_ref,use_for,kinds,categories,min_seeders,limits,proxy_id,priority,state,pause_reason,paused_until,extra,allow_local_network,proxy_url,proxy_secret_ref,proxy_allow_local_network,path_secret_ref,tags,downloader_id,multi_languages,no_language_languages) VALUES(7,'a','{"kind":"user","id":1}','b','{}','Saved source','soulseek','site','http://owned-source',81,'{"feed":true}','["movie"]','{"movie":[2000]}',3,'{"per_hour":10}',4,9,'disabled','rate_limited','later','{"k":"v"}',1,'http://owned-proxy',81,1,81,'["4k"]',5,'["en"]','["fr"]')`,
			`INSERT INTO sources(id,created_at,created_by,updated_at,updated_by,name,protocol,format,url) VALUES(47,'c','{}','d','{}','Saved nzb','usenet','newznab','http://owned-nzb')`,
			`INSERT INTO releases(id,created_at,created_by,updated_at,updated_by,source_id,name,link_ref,protocol,found_by) VALUES(13,'a','{}','b','{}',7,'Owned.Release','owned-link','torrent','feed')`,
			`INSERT INTO source_calls(id,source_id,at,op,ok,ms) VALUES(5,7,'a','search',1,120)`,
			`INSERT INTO import_created(tbl,item_id,live) VALUES('sources',7,1),('sources',47,1)`,
		} {
			if _, err := tx.Exec(q); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		_ = old.Close()
		t.Fatal(err)
	}
	queries := []string{
		"SELECT * FROM sources ORDER BY id",
		"SELECT * FROM releases ORDER BY id",
		"SELECT * FROM source_calls ORDER BY id",
		"SELECT * FROM import_created ORDER BY tbl, item_id",
		"SELECT name, type, \"notnull\", dflt_value, pk FROM pragma_table_info('sources') ORDER BY cid",
		"SELECT name, sql FROM sqlite_master WHERE type IN ('index','trigger') AND tbl_name='sources' ORDER BY name",
		"SELECT * FROM pragma_foreign_key_list('releases')",
		"SELECT * FROM pragma_foreign_key_list('source_calls')",
	}
	before := make([][][]any, len(queries))
	for i, q := range queries {
		before[i] = downloaderRows(t, old.Read(), q)
	}
	_ = old.Close()
	s, err := Open(dir, Options{MainMigrations: upTo(t, 187)})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for i, q := range queries {
		if got := downloaderRows(t, s.Read(), q); !reflect.DeepEqual(got, before[i]) {
			t.Fatalf("changed by the rebuild: %s\n got %v\nwant %v", q, got, before[i])
		}
	}
	if got := downloaderRows(t, s.Read(), "PRAGMA foreign_key_check"); len(got) != 0 {
		t.Fatalf("foreign key violations: %v", got)
	}
	for _, q := range []string{
		`UPDATE sources SET format='unsupported' WHERE id=7`,
		`UPDATE sources SET protocol='bad_type' WHERE id=7`,
		`UPDATE sources SET tags='not json' WHERE id=7`,
		`UPDATE sources SET name='Saved nzb' WHERE id=7`,
		`UPDATE releases SET source_id=999 WHERE id=13`,
	} {
		if err := s.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec(q); return err }); err == nil {
			t.Fatalf("constraint lost: %s", q)
		}
	}
	for _, q := range []string{`UPDATE sources SET state='enabled' WHERE id=7`, `DELETE FROM sources WHERE id=47`, `DELETE FROM sources WHERE id=7`} {
		if err := s.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec(q); return err }); err != nil {
			t.Fatal(err)
		}
	}
	if got := downloaderRows(t, s.Read(), "SELECT live FROM import_created WHERE tbl='sources' ORDER BY item_id"); !reflect.DeepEqual(got, [][]any{{int64(0)}, {int64(0)}}) {
		t.Fatalf("import ownership triggers lost: %v", got)
	}
	for _, tbl := range []string{"releases", "source_calls"} {
		if got := downloaderRows(t, s.Read(), "SELECT id FROM "+tbl); len(got) != 0 {
			t.Fatalf("delete cascade lost for %s: %v", tbl, got)
		}
	}
}
