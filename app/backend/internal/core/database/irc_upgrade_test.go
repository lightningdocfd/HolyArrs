package database

import (
	"context"
	"io/fs"
	"strings"
	"testing"
)

// A database made before the first IRC migration's number gets every IRC
// migration, in an order where each finds the tables it changes. The numbers
// are read from the files, so this holds after they are renumbered. It does not
// cover a database already above them, which never runs them: each IRC number
// has to be higher than any that has shipped.
func TestIRCAnnounceUpgradeFromADatabaseBelowIt(t *testing.T) {
	src, _ := fs.Sub(embedded, "migrations/main")
	all, err := loadMigrations(src)
	if err != nil {
		t.Fatal(err)
	}
	first := 0
	for _, m := range all {
		if strings.Contains(m.name, "_irc_") {
			first = m.version
			break
		}
	}
	if first == 0 {
		t.Fatal("no IRC migration found")
	}
	dir := t.TempDir()
	old, err := Open(dir, Options{MainMigrations: upTo(t, first-1)})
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
