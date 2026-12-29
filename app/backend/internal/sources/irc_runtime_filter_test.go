package sources

import (
	"context"
	"slices"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/irc"
)

// ircCategoryRule reads a category in brackets and an optional free marker.
func ircCategoryRule() irc.Rule {
	r := ircAnnounceRule()
	r.Lines = []irc.LinePattern{{Pattern: `^New: (?P<title>\S+) \[(?P<size>[^\]]+)\] id=(?P<id>\d+) cat=\[(?P<cat>[^\]]*)\](?: (?P<fl>\S+))?$`}}
	r.Fields = map[string]string{"freeleech": "fl", "category": "cat"}
	return r
}

func ircCatLine(title string, id int, cat, extra string) string {
	return ircLine(title, id, " cat=["+cat+"]"+extra)
}

func (x *ircFix) setFilter(in IRCRuleInput) {
	x.t.Helper()
	def := ircCategoryRule()
	in.Definition = &def
	if _, err := x.svc.ChangeRule(context.Background(), x.ruleID, in, domain.System); err != nil {
		x.t.Fatal(err)
	}
}

func (x *ircFix) quiet() {
	x.srv.say(":srv PING :sync")
	waitFor(x.t, "pong", func() bool { return x.srv.saw("PONG") })
}

func TestIRCFreeleechOnlyDropsPaidAnnounces(t *testing.T) {
	x := newIRCFix(t, 0)
	x.setFilter(IRCRuleInput{Freeleech: "only"})
	x.start()
	x.ready()
	x.srv.announce("#announce", "Bot", ircCatLine(ircOther, 1, "Movies/HD", ""))
	x.quiet()
	waitFor(t, "filtered", func() bool { return x.rt.Filtered() == 1 })
	if x.releaseCount(ircOther) != 0 || x.rt.Handled() != 0 || len(x.chosenCalls()) != 0 {
		t.Fatalf("a paid announce got through: stored %d handled %d", x.releaseCount(ircOther), x.rt.Handled())
	}
	x.srv.announce("#announce", "Bot", ircCatLine(ircWanted, 2, "Movies/HD", " Freeleech!"))
	x.settle(1)
	rel := relByName(t, x.f, ircWanted)
	if len(x.chosenCalls()) != 1 || x.rt.Filtered() != 1 {
		t.Fatalf("chosen %v filtered %d", x.chosenCalls(), x.rt.Filtered())
	}
	if rel.Parsed[freeleechKey] != true || !slices.Contains(mediafiles.SourceFlags(rel.Parsed), mediafiles.FlagFreeleech) || storedCategory(rel.Parsed) != "Movies/HD" {
		t.Fatalf("parsed %v", rel.Parsed)
	}
	v := releaseView(rel)
	if !v.Freeleech || v.Category != "Movies/HD" {
		t.Fatalf("view %+v", v)
	}
	if strings.Contains(x.logs.String(), testPasskey) || x.dbHolds(testPasskey) != "" {
		t.Fatal("the passkey leaked")
	}
}

func TestIRCFreeleechAnyKeepsPaidAnnounces(t *testing.T) {
	x := newIRCFix(t, 0)
	x.setFilter(IRCRuleInput{})
	x.start()
	x.ready()
	x.srv.announce("#announce", "Bot", ircCatLine(ircOther, 1, "Movies/HD", ""))
	x.settle(1)
	if x.rt.Filtered() != 0 || relByName(t, x.f, ircOther).Parsed[freeleechKey] == true {
		t.Fatalf("filtered %d, or a paid Release was marked free", x.rt.Filtered())
	}
}

func TestIRCCategoryPatternsAndExclusions(t *testing.T) {
	x := newIRCFix(t, 0)
	x.setFilter(IRCRuleInput{Categories: []string{" movies* "}, ExcludeCategories: []string{"*/sd"}})
	x.start()
	x.ready()
	// Dropped: wrong category, excluded category, and none at all.
	x.srv.announce("#announce", "Bot", ircCatLine("Dune.Part.Two.2024.720p.WEB-A", 1, "TV/HD", ""))
	x.srv.announce("#announce", "Bot", ircCatLine("Dune.Part.Two.2024.480p.WEB-B", 2, "Movies/SD", ""))
	x.srv.announce("#announce", "Bot", ircCatLine("Dune.Part.Two.2024.2160p.WEB-C", 3, "", ""))
	waitFor(t, "three filtered", func() bool { return x.rt.Filtered() == 3 })
	var n int
	_ = x.f.s.Read().QueryRow("SELECT count(*) FROM releases").Scan(&n)
	if n != 0 || x.rt.Handled() != 0 {
		t.Fatalf("stored %d handled %d", n, x.rt.Handled())
	}
	x.srv.announce("#announce", "Bot", ircCatLine(ircWanted, 4, "MOVIES/HD", ""))
	x.settle(1)
	if x.rt.Filtered() != 3 || storedCategory(relByName(t, x.f, ircWanted).Parsed) != "MOVIES/HD" {
		t.Fatalf("filtered %d", x.rt.Filtered())
	}
}

func TestIRCFilterEditTakesEffect(t *testing.T) {
	x := newIRCFix(t, 0)
	x.setFilter(IRCRuleInput{Categories: []string{"tv*"}})
	x.start()
	x.ready()
	x.srv.announce("#announce", "Bot", ircCatLine(ircWanted, 1, "Movies/HD", ""))
	waitFor(t, "filtered", func() bool { return x.rt.Filtered() == 1 })
	x.setFilter(IRCRuleInput{Categories: []string{"movies*"}})
	waitFor(t, "new filter loaded", func() bool {
		x.srv.announce("#announce", "Bot", ircCatLine(ircWanted, 2, "Movies/HD", ""))
		return x.rt.Handled() >= 1
	})
	x.settle(1)
}
