package sources

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// unreadable makes every read of the other show fail; readable mends it.
const (
	unreadable = `UPDATE titles SET year = 'broken' WHERE year = 2001`
	readable   = `UPDATE titles SET year = 2001 WHERE year = 'broken'`
)

// A failed read of the Library says nothing about who else has the name: the
// release stays for a person, and the next one reads again.
func TestNamesakesWhenTheReadFails(t *testing.T) {
	f, sr, set := twoShows(t, [3]string{}, [3]string{})
	exec(t, f.fixture, unreadable)
	if got := doubtOf(t, sr, set, found{item: Item{Title: "Copper.Valley.S01E02.1080p.WEB-DL.H.264-JOD"}}); got == "" {
		t.Error("a search took a release though the other shows could not be read")
	}
	why := sr.namesakes(context.Background(), set.ref())
	ask := func(name string) string {
		return why(found{item: Item{Title: name}}, releasename.Parse(name, releasename.Hints{Show: true}), false).rule
	}
	if got := ask("Copper.Valley.S01E02.1080p.WEB-JOD"); got != unreadRule {
		t.Errorf("while the read fails: rule %q, want %q", got, unreadRule)
	}
	exec(t, f.fixture, readable)
	if got := ask("Copper.Valley.S01E01.1080p.WEB-JOD"); got != "namesake" {
		t.Errorf("the next release: rule %q, want namesake", got)
	}
}

// The same for the names of the seasons and the episodes of the other show.
func TestNamesakesWhenItsNamesCannotBeRead(t *testing.T) {
	names := [3]string{"One Morning in Copper Valley", "Two Mornings in Copper Valley", "Three Mornings in Copper Valley"}
	f, sr, set := twoShows(t, names, [3]string{"A Day Out", "", ""})
	const name = "Copper.Valley.S01E01.One.Morning.in.Copper.Valley.1080p.WEB-DL.H.264-JOD"
	why := sr.namesakes(context.Background(), set.ref())
	ask := func() string {
		return why(found{item: Item{Title: name}}, releasename.Parse(name, releasename.Hints{Show: true}), false).rule
	}
	exec(t, f.fixture, `UPDATE items SET source_ids = '[]' WHERE name = 'A Day Out'`)
	if got := ask(); got != unreadRule {
		t.Errorf("episodes not read: rule %q, want %q", got, unreadRule)
	}
	exec(t, f.fixture, `UPDATE items SET source_ids = '{}' WHERE name = 'A Day Out'`)
	if got := ask(); got != "" {
		t.Errorf("episodes read: rule %q, want none", got)
	}

	exec(t, f.fixture, "UPDATE parts SET name = 'Kyoto Arc' WHERE id = ?", f.parts[2])
	set, err := sr.loadShow(context.Background(), mustTitle(t, f), mustVersion(t, f))
	if err != nil {
		t.Fatal(err)
	}
	why = sr.namesakes(context.Background(), set.ref())
	exec(t, f.fixture, `UPDATE parts SET source_ids = '[]' WHERE id = ?`, f.parts[2])
	if got := ask(); got != unreadRule {
		t.Errorf("season names not read: rule %q, want %q", got, unreadRule)
	}
	exec(t, f.fixture, `UPDATE parts SET source_ids = '{}' WHERE id = ?`, f.parts[2])
	if got := ask(); got != "" {
		t.Errorf("season names read: rule %q, want none", got)
	}
}

// A release that waits keeps waiting while the other shows can't be read,
// through a feed check and past the end of its wait. Once they can be, it is
// chosen, or passed over when another show does have the name.
func TestHeldKeepsWaitingWhenTheReadFails(t *testing.T) {
	const rel = "Copper.Valley.S01E01.1080p.WEB-DL.H.264-OXBOW"
	for _, shared := range []bool{false, true} {
		f := seedShow(t, heldServer(t, func() (string, int) { return rel, 0 }), nil)
		waitMinutes(t, f.fixture, 60)
		sr := &Searcher{Store: f.s}
		runKind(t, f.fixture, sr, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slots["S01E01"]}, nil)
		addNamesake(t, f, map[bool]string{false: "Copper Hills", true: "Copper Valley"}[shared], 2001)
		exec(t, f.fixture, unreadable)
		waits := func(when string) {
			t.Helper()
			if st, rs := f.state(t, "S01E01"), relByName(t, f.fixture, rel).State; st != mediafiles.SlotHeld || rs != "held" {
				t.Fatalf("shared %v, %s: slot %s, release %s, want both held", shared, when, st, rs)
			}
		}
		waits("after the search")
		runKind(t, f.fixture, sr, jobs.KindFeedCheck, nil, nil)
		waits("after a feed check")
		waitOver(t, f.fixture)
		runKind(t, f.fixture, sr, jobs.KindGrabHeld, nil, nil)
		waits("after the wait")
		exec(t, f.fixture, readable)
		runKind(t, f.fixture, sr, jobs.KindGrabHeld, nil, nil)
		if st, want := f.state(t, "S01E01"), map[bool]mediafiles.SlotState{false: mediafiles.SlotChosen, true: mediafiles.SlotWanted}[shared]; st != want {
			t.Errorf("shared %v, once read: slot %s, want %s", shared, st, want)
		}
	}
}

// A show whose own names can't be read is not known to have changed either.
func TestHeldKeepsWaitingWhenItsShowCannotBeRead(t *testing.T) {
	const rel = "Copper.Valley.S01E01.1080p.WEB-DL.H.264-OXBOW"
	f := seedShow(t, heldServer(t, func() (string, int) { return rel, 0 }), nil)
	sr := &Searcher{Store: f.s}
	sl := mediafiles.Slot{ItemID: f.items["S01E01"]}
	for _, table := range []string{"parts", "titles"} {
		exec(t, f.fixture, `UPDATE `+table+` SET source_ids = '[]'`)
		if miss, unread := sr.heldShowMiss(context.Background(), sl, domain.Release{Name: rel}); miss || !unread {
			t.Errorf("%s not read: miss %v, unread %v", table, miss, unread)
		}
		exec(t, f.fixture, `UPDATE `+table+` SET source_ids = '{}'`)
	}
	if miss, unread := sr.heldShowMiss(context.Background(), sl, domain.Release{Name: rel}); miss || unread {
		t.Errorf("read: miss %v, unread %v", miss, unread)
	}
}

// A feed release left because of a failed read is taken by the next feed check.
func TestFeedTakesItOnceTheReadWorks(t *testing.T) {
	const name = "Copper.Valley.S01E03.1080p.WEB.h264-EDITH"
	lf := &liveFeed{}
	lf.set(feedOf(item(name, time.Now().Add(-time.Hour), 50, "")))
	f := seedShow(t, lf.url(t), func(label string, sl *mediafiles.Slot) {
		if label != "S01E03" {
			sl.State = mediafiles.SlotInLibrary
		}
	})
	addNamesake(t, f, "Copper Hills", 2001)
	exec(t, f.fixture, unreadable)
	sr := &Searcher{Store: f.s}
	j := runKind(t, f.fixture, sr, jobs.KindFeedCheck, nil, nil)
	if j.State != "done" || f.state(t, "S01E03") == mediafiles.SlotChosen {
		t.Errorf("while the read fails: job %s, slot %s", j.State, f.state(t, "S01E03"))
	}
	exec(t, f.fixture, readable)
	runKind(t, f.fixture, sr, jobs.KindFeedCheck, nil, nil)
	if st := f.state(t, "S01E03"); st != mediafiles.SlotChosen {
		t.Errorf("once read: slot %s, want chosen", st)
	}
}

// A person sees why it was left and can still take it.
func TestPersonTakesItWhenTheReadFails(t *testing.T) {
	_, sr, rel := seasonSearchRel(t, "Copper.Valley.S01.1080p.WEB-DL.H.264-QUILL", func(f showFix) {
		addNamesake(t, f, "Copper Hills", 2001)
		exec(t, f.fixture, unreadable)
	})
	var nf *NeedsForceError
	_, err := sr.Choose(context.Background(), rel.ID, 0, false, domain.System)
	if !errors.As(err, &nf) || !strings.Contains(strings.Join(nf.Reasons, " "), "could not be read") {
		t.Errorf("without force: %v", err)
	}
	if ch, err := sr.Choose(context.Background(), rel.ID, 0, true, domain.System); err != nil || !ch.Forced {
		t.Errorf("forced: %+v %v", ch, err)
	}
}
