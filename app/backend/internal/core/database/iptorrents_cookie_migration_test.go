package database

import (
	"context"
	"database/sql"
	"testing"
)

// 0291 moves a saved IPTorrents cookie Source to the cookie site and leaves
// its secret, user agent and address, and every other Source.
func TestIPTorrentsCookieSourceMoves(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	old, err := Open(dir, Options{MainMigrations: upTo(t, 290)})
	if err != nil {
		t.Fatal(err)
	}
	err = old.Write(ctx, func(tx *sql.Tx) error {
		for _, q := range []string{
			`INSERT INTO secrets(id,created_at,created_by,updated_at,updated_by,kind,value) VALUES(81,'t','{}','t','{}','source_secret','v1:synthetic')`,
			`INSERT INTO sources(id,created_at,created_by,updated_at,updated_by,name,protocol,format,url,secret_ref,extra) VALUES
				(1,'t','{}','t','{}','Cookie','torrent','site','https://owned-site',81,'{"site":"iptorrents","site_login":"cookie","site_agent":"A","site_user":"5"}'),
				(2,'t','{}','t','{}','Passkey','torrent','site','https://owned-site',81,'{"site":"iptorrents","site_user":"5"}'),
				(3,'t','{}','t','{}','Other','torrent','site','https://other-site',81,'{"site":"immortalseed","site_login":"cookie"}')`,
		} {
			if _, err := tx.Exec(q); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// One damaged row must not stop the start.
	err = old.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`PRAGMA ignore_check_constraints = ON`)
		if err == nil {
			_, err = tx.Exec(`INSERT INTO sources(id,created_at,created_by,updated_at,updated_by,name,protocol,format,url,secret_ref,extra) VALUES
				(4,'t','{}','t','{}','Damaged','torrent','site','https://damaged',81,'{"site":')`)
		}
		return err
	})
	_ = old.Close()
	if err != nil {
		t.Fatal(err)
	}
	s, err := Open(dir, Options{MainMigrations: upTo(t, 291)})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for id, want := range map[int]string{
		1: `{"site":"iptorrents-cookie","site_agent":"A","site_user":"5"}`,
		2: `{"site":"iptorrents","site_user":"5"}`,
		3: `{"site":"immortalseed","site_login":"cookie"}`,
		4: `{"site":`,
	} {
		var extra, url string
		var ref int
		if err := s.Read().QueryRow("SELECT extra, url, secret_ref FROM sources WHERE id = ?", id).Scan(&extra, &url, &ref); err != nil || extra != want || ref != 81 {
			t.Errorf("source %d: %s %s %d %v", id, extra, url, ref, err)
		}
	}
}
