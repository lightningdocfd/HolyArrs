package health

import (
	"strings"
	"testing"
)

// A Library folder on another mount than the downloads is a warning that
// says what it costs and what to do, not an error.
func TestNoHardlinkSaysWhatToDo(t *testing.T) {
	w := newWorld(t)
	w.exec(t, "UPDATE library_folders SET health = 'no_hardlink'")
	c := w.run(t)["library_folder:1"]
	if c.State != Warning {
		t.Fatalf("state %s, want warning", c.State)
	}
	for _, want := range []string{"copied, not hardlinked", "one disk and one mount"} {
		if !strings.Contains(c.Message, want) {
			t.Fatalf("message %q does not say %q", c.Message, want)
		}
	}
}

// A folder where copying is marked as expected counts as fine.
func TestNoHardlinkExpectedIsFine(t *testing.T) {
	w := newWorld(t)
	w.exec(t, "UPDATE library_folders SET health = 'no_hardlink', copies_expected = 1")
	if c := w.run(t)["library_folder:1"]; c.State != OK {
		t.Fatalf("state %s (%q), want ok", c.State, c.Message)
	}
}

// A folder whose hardlinks could not be tested may be getting copies, so it
// warns and gives the reason, until copying is marked as expected.
func TestUntestedHardlinksWarn(t *testing.T) {
	w := newWorld(t)
	w.exec(t, "UPDATE library_folders SET health = 'unknown', health_reason = 'cannot write in /dl', health_checked_at = '2026-01-02T03:04:05Z'")
	c := w.run(t)["library_folder:1"]
	if c.State != Warning {
		t.Fatalf("state %s, want warning", c.State)
	}
	for _, want := range []string{"could not be tested", "imports may be copied", "cannot write in /dl"} {
		if !strings.Contains(c.Message, want) {
			t.Fatalf("message %q does not say %q", c.Message, want)
		}
	}
	w.exec(t, "UPDATE library_folders SET copies_expected = 1")
	if c := w.run(t)["library_folder:1"]; c.State != OK {
		t.Fatalf("copying expected: state %s (%q), want ok", c.State, c.Message)
	}
}

// A folder that was never checked holds the same state and says nothing.
func TestNeverCheckedFolderDoesNotWarn(t *testing.T) {
	w := newWorld(t)
	w.exec(t, "UPDATE library_folders SET health = 'unknown', health_checked_at = NULL")
	if c := w.run(t)["library_folder:1"]; c.State != OK {
		t.Fatalf("state %s (%q), want ok", c.State, c.Message)
	}
}
