package database

import (
	"context"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

// A database made by a build without IRC announce holds every other migration
// and none of its own. All of those must then run, in an order where each
// finds the tables it changes.
func TestIRCAnnounceUpgradeFromADatabaseWithoutIt(t *testing.T) {
	src, _ := fs.Sub(embedded, "migrations/main")
	all, err := loadMigrations(src)
	if err != nil {
		t.Fatal(err)
	}
	without := fstest.MapFS{}
	newest, firstIRC := 0, 0
	for _, m := range all {
		if strings.Contains(m.name, "_irc_") {
			if firstIRC == 0 {
				firstIRC = m.version
			}
			continue
		}
		without[m.name] = &fstest.MapFile{Data: []byte(m.sql)}
		newest = m.version
	}
	// A number at or below one already applied is never run.
	if firstIRC <= newest {
		t.Fatalf("IRC migration %d would be skipped on data at %d", firstIRC, newest)
	}
	dir := t.TempDir()
	old, err := Open(dir, Options{MainMigrations: without})
	if err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := Open(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.Read().QueryContext(context.Background(), "SELECT preset, preset_terms, freeleech FROM irc_rules"); err != nil {
		t.Fatal(err)
	}
}
