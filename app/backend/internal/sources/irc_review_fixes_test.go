package sources

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// An IRC Source whose rule moved to another tracker never puts the new
// tracker's key into a link kept from the old one.
func TestGrabIRCLinkOfOtherTrackerRefused(t *testing.T) {
	ref := int64(7)
	const key = "newkey1234"
	src := domain.Source{Format: "irc", Protocol: "torrent", URL: "https://new.example", SecretRef: &ref}
	cfg, err := ConfigFor(context.Background(), src, fakeSecrets{7: key})
	if err != nil {
		t.Fatal(err)
	}
	keys := secretValues(cfg)
	old := cleanLink("https://old.example/dl/"+key+"/a.torrent", keys)
	if _, err := grabWithSource(context.Background(), src, fakeSecrets{7: key}, old, true); err == nil {
		t.Fatal("a link for the old tracker was filled with the new tracker's key")
	}
	same := cleanLink("https://new.example/dl/"+key+"/a.torrent", keys)
	got, err := grabWithSource(context.Background(), src, fakeSecrets{7: key}, same, true)
	if err != nil || strings.Contains(got, hidden) || !strings.Contains(got, key) {
		t.Fatalf("same tracker: %q %v", got, err)
	}
}

// A held Release judged again keeps what its announce said.
func TestStoredItemKeepsFreeleechAndCategory(t *testing.T) {
	var it Item
	it.readStored(map[string]any{freeleechKey: true, categoryKey: "Movies/HD"}, domain.Source{Format: "irc"})
	if !it.Freeleech || it.Category != "Movies/HD" {
		t.Fatalf("lost on reading back: %+v", it)
	}
	var other Item
	other.readStored(map[string]any{freeleechKey: true, categoryKey: "Movies/HD"}, domain.Source{Format: "torznab"})
	if other.Freeleech || other.Category != "" {
		t.Fatalf("another Source's Release took what only an announce says: %+v", other)
	}
}

// A rule's "Use it for" limits which kinds of Title an announce can fill.
func TestIRCRuleKindsLimitAnnounces(t *testing.T) {
	x := newIRCFix(t, 0)
	x.setFilter(IRCRuleInput{Kinds: []string{"tv"}})
	x.start()
	x.ready()
	x.srv.announce("#announce", "Bot", ircCatLine(ircWanted, 1, "Movies/HD", ""))
	x.quiet()
	x.settle(1)
	if x.releaseCount(ircWanted) != 0 || len(x.chosenCalls()) != 0 {
		t.Fatalf("a movie announce filled a TV only rule: stored %d chosen %v", x.releaseCount(ircWanted), x.chosenCalls())
	}
	x.setFilter(IRCRuleInput{Kinds: []string{"movie"}})
	x.quiet()
	x.srv.announce("#announce", "Bot", ircCatLine(ircWanted, 2, "Movies/HD", ""))
	waitFor(t, "the movie chosen", func() bool { return len(x.chosenCalls()) == 1 })
	if len(x.chosenCalls()) != 1 {
		t.Fatalf("a movie rule did not take its movie: %v", x.chosenCalls())
	}
}

// Saving an enabled rule brings back its Source when something else left it disabled.
func TestIRCSaveEnabledRuleRevivesDisabledSource(t *testing.T) {
	x := newIRCFix(t, 0)
	if err := x.f.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE sources SET state = 'disabled' WHERE format = 'irc'`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	x.setFilter(IRCRuleInput{Freeleech: "only"})
	var state string
	if err := x.f.s.Read().QueryRow(`SELECT state FROM sources WHERE format = 'irc'`).Scan(&state); err != nil || state != "enabled" {
		t.Fatalf("source state %q %v", state, err)
	}
}

func TestSameLinkHost(t *testing.T) {
	for _, c := range []struct {
		src, link string
		want      bool
	}{
		{"https://t.example", "https://t.example/dl/1", true},
		{"https://T.example", "https://t.example:443/dl/1", true},
		{"https://t.example", "https://t.example./dl/1", true},
		{"https://t.example", "http://t.example/dl/1", false},
		{"https://t.example", "https://cdn.example/dl/1", false},
		{"https://t.example:8443", "https://t.example/dl/1", false},
	} {
		if got := sameLinkHost(c.src, c.link); got != c.want {
			t.Errorf("sameLinkHost(%q, %q) = %v, want %v", c.src, c.link, got, c.want)
		}
	}
}

// A feed Source is never held back by the kinds check; an IRC rule is when its kinds leave the Title out.
func TestKindAllowed(t *testing.T) {
	irc := domain.Source{Format: "irc", Kinds: []string{"tv"}}
	if kindAllowed(irc, "movie") || !kindAllowed(irc, "show") {
		t.Fatal("an IRC rule for TV only should take shows and not movies")
	}
	if !kindAllowed(domain.Source{Format: "torznab", Kinds: []string{"tv"}}, "movie") {
		t.Fatal("a feed Source must not be limited here")
	}
}
