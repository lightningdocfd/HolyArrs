package sources

import (
	"errors"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
)

// A key typed for another site never goes to one that asks for none.
func TestNamedSiteThatAsksForNoKeyStoresNone(t *testing.T) {
	for _, uses := range []string{"torznab", "newznab"} {
		card, err := cards.Parse([]byte(`{"format":2,"uses":"` + uses + `","id":"open-one","name":"Open","about":"x","languages":["en"],"kinds":["tv"],"private":false,"addresses":["https://open.test"],"sign_in":{"type":"none"},"pacing":{"gap_ms":500,"per_hour":1,"timeout_ms":5000},"maintainers":["t"]}`))
		if err != nil {
			t.Fatal(err)
		}
		restore := cards.UseForTest(map[string]*cards.Card{card.ID: card})
		var src domain.Source
		key, _, err := fill(Input{Name: "Open", Format: "site", Site: card.ID, APIKey: "another-sites-key"}, &src, true)
		restore()
		if err != nil || key != "" {
			t.Errorf("%s: key %q, %v", uses, key, err)
		}
	}
}

// A new key for a saved rss site is never dropped without a word when its
// card no longer says where the key goes.
func TestNewKeyWhenTheCardIsNoFeedNow(t *testing.T) {
	was := namedCard(t, "rss", `,"feed":"/feed.xml?pass={key}"`)
	restore := cards.UseForTest(map[string]*cards.Card{was.ID: was})
	var src domain.Source
	if _, _, err := fill(Input{Name: "x", Format: "site", Site: was.ID, APIKey: "k"}, &src, true); err != nil {
		t.Fatal(err)
	}
	restore()
	now := namedCard(t, "torznab", "")
	defer cards.UseForTest(map[string]*cards.Card{was.ID: now})()
	if key, _, err := fill(Input{Name: "x", Format: "rss", APIKey: "new"}, &src, false); !errors.Is(err, ErrFeedKey) {
		t.Fatalf("key %q, %v", key, err)
	}
}

// A key changed in the config file sends the entry it was added with again: the
// Source keeps its type and address and gets the new key. Another named site is refused.
func TestSameNamedSiteAgainChangesItsKey(t *testing.T) {
	for uses, want := range map[string]string{"torznab": "new", "newznab": "new", "unit3d": "new", "rss": "cat=1&pass=new"} {
		extra := ""
		if uses == "rss" {
			extra = `,"feed":"/feed.xml?cat=1&pass={key}"`
		}
		card := namedCard(t, uses, extra)
		restore := cards.UseForTest(map[string]*cards.Card{card.ID: card})
		var src domain.Source
		in := Input{Name: "x", Format: "site", Site: card.ID, APIKey: "k"}
		if _, _, err := fill(in, &src, true); err != nil {
			t.Fatal(err)
		}
		format, address, kind := src.Format, src.URL, src.Extra[extraSiteKind]
		in.APIKey = "new"
		for _, in.URL = range []string{"", "https://named.test", "https://named.test/", address, "https://other.test"} {
			address := address
			if in.URL == "https://other.test" {
				address = strings.Replace(address, "named.test", "other.test", 1)
			}
			src := src
			key, _, err := fill(in, &src, false)
			if err != nil || key != want || src.Format != format || strings.TrimRight(src.URL, "/") != address || src.Extra[extraSiteKind] != kind {
				t.Errorf("%s %q: key %q %v, saved %s %s %v", uses, in.URL, key, err, src.Format, src.URL, src.Extra)
			}
		}
		src.Extra[extraNamedSite] = "another"
		if _, _, err := fill(in, &src, false); !errors.Is(err, ErrSite) {
			t.Errorf("%s as another site: %v", uses, err)
		}
		restore()
	}
}

// A card whose feed moved doesn't put a new key on the old path.
func TestNewKeyWhenTheFeedMoved(t *testing.T) {
	was := namedCard(t, "rss", `,"feed":"/feed.xml?pass={key}"`)
	restore := cards.UseForTest(map[string]*cards.Card{was.ID: was})
	var src domain.Source
	if _, _, err := fill(Input{Name: "x", Format: "site", Site: was.ID, APIKey: "k"}, &src, true); err != nil {
		t.Fatal(err)
	}
	restore()
	defer cards.UseForTest(map[string]*cards.Card{was.ID: namedCard(t, "rss", `,"feed":"/rss?token={key}"`)})()
	if key, _, err := fill(Input{Name: "x", Format: "rss", APIKey: "new"}, &src, false); !errors.Is(err, ErrFeedKey) {
		t.Fatalf("key %q, %v", key, err)
	}
}

// An rss site added with its whole feed address, as HolyArrs shows it, gets its feed once.
func TestNamedFeedAddedWithItsWholeAddress(t *testing.T) {
	card := namedCard(t, "rss", `,"feed":"/feed.xml?cat=1&pass={key}"`)
	defer cards.UseForTest(map[string]*cards.Card{card.ID: card})()
	for address, want := range map[string]string{
		"https://named.test":                   "cat=1&pass=k",
		"https://named.test/feed.xml/":         "cat=1&pass=k",
		"https://named.test/feed.xml?pass=own": "pass=own",
		"https://named.test/feed.xml?":         "cat=1&pass=k",
		"https://named.test/?":                 "cat=1&pass=k",
	} {
		var src domain.Source
		key, _, err := fill(Input{Name: "x", Format: "site", Site: card.ID, URL: address, APIKey: "k"}, &src, true)
		if err != nil || key != want || src.URL != "https://named.test/feed.xml" {
			t.Errorf("%s: %s, key %q, %v", address, src.URL, key, err)
		}
	}
}

// A bare ? at the end of the address says nothing about the key, and a feed path may end in a slash.
func TestNamedFeedOddAddresses(t *testing.T) {
	card := namedCard(t, "rss", `,"feed":"/rss/?cat=1&pass={key}"`)
	defer cards.UseForTest(map[string]*cards.Card{card.ID: card})()
	var src domain.Source
	if _, _, err := fill(Input{Name: "x", Format: "site", Site: card.ID, URL: "https://named.test/rss/", APIKey: "k"}, &src, true); err != nil || src.URL != "https://named.test/rss/" {
		t.Fatalf("%s %v", src.URL, err)
	}
	for _, in := range []Input{{Format: "rss"}, {Format: "site", Site: card.ID}} {
		in.Name, in.URL, in.APIKey = "x", "https://named.test/rss/?", "new"
		saved := src
		if key, _, err := fill(in, &saved, false); err != nil || key != "cat=1&pass=new" || saved.URL != src.URL {
			t.Errorf("%s: %s, key %q, %v", in.Format, saved.URL, key, err)
		}
	}
}
