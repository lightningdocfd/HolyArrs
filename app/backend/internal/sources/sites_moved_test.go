package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/doctor"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
)

// A built-in site that moved is called, and shown, at its new address when a
// Source still has the old one. Any other address is the person's own.
func TestMovedSiteAddress(t *testing.T) {
	const moved = "https://www.limetorrents.fun"
	for _, tc := range []struct{ name, format, site, saved, want string }{
		{"the old address", "site", "limetorrents", "https://www.limetorrents.lol", moved},
		{"with a slash", "site", "limetorrents", "https://www.limetorrents.lol/", moved},
		{"in capitals", "site", "limetorrents", "https://WWW.LimeTorrents.lol", moved},
		{"the new address", "site", "limetorrents", moved, moved},
		{"a mirror", "site", "limetorrents", "https://limetorrents.example.org", "https://limetorrents.example.org"},
		{"a longer name", "site", "limetorrents", "https://www.limetorrents.lol.example.org", "https://www.limetorrents.lol.example.org"},
		{"a page of the old site", "site", "limetorrents", "https://www.limetorrents.lol/x", "https://www.limetorrents.lol/x"},
		{"no address", "site", "limetorrents", "", ""},
		{"another site", "site", "1337x", "https://www.limetorrents.lol", "https://www.limetorrents.lol"},
		{"a site that left the list", "site", "gone", "https://www.limetorrents.lol", "https://www.limetorrents.lol"},
		{"an ordinary feed", "torznab", "", "https://www.limetorrents.lol", "https://www.limetorrents.lol"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := domain.Source{Format: tc.format, URL: tc.saved, Extra: map[string]string{}}
			if tc.site != "" {
				src.Extra[extraSiteKind] = tc.site
			}
			cfg, err := ConfigFor(context.Background(), src, nil)
			if err != nil || cfg.URL != tc.want {
				t.Errorf("called at %q (%v), want %q", cfg.URL, err, tc.want)
			}
			if got := SourceViewOf(src, Summary{}).URL; got != tc.want {
				t.Errorf("shown as %q, want %q", got, tc.want)
			}
		})
	}
}

// An old address must never be a site's address of today, and a stored key or
// cookie must never follow a site to a new host by itself.
func TestOldAddressesAreNotCurrent(t *testing.T) {
	for id, c := range cards.Current() {
		if len(c.MovedFrom) > 0 && c.SignIn.Type != "none" {
			t.Errorf("%s signs in, so its new address needs the person", id)
		}
		for _, old := range c.MovedFrom {
			if sameSiteURL(old, c.Addresses[0]) {
				t.Errorf("%s: %s is both old and current", id, old)
			}
		}
	}
}

// Test and the test search call a moved site at its new address, look there
// again when that fails, and never touch the old one.
// route: POST /api/v1/sources/{id}/test
// route: POST /api/v1/sources/check
func TestMovedSiteIsTestedAtItsNewAddress(t *testing.T) {
	var mu sync.Mutex
	var hits []string
	hang := func(name string) string {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			mu.Lock()
			hits = append(hits, name)
			mu.Unlock()
			if c, _, err := w.(http.Hijacker).Hijack(); err == nil {
				_ = c.Close()
			}
		}))
		t.Cleanup(srv.Close)
		return srv.URL
	}
	before, now := hang("old"), hang("new")
	card := *testCard(t, "limetorrents")
	card.Addresses, card.MovedFrom = []string{now}, []string{before}
	oldDial := probeDialOf
	t.Cleanup(func() { probeDialOf = oldDial })
	t.Cleanup(cards.UseForTest(map[string]*cards.Card{card.ID: &card}))
	var looked []string
	probeDialOf = func(domain.Source) doctor.Dial {
		return func(ctx context.Context, network, addr string) (net.Conn, error) {
			looked = append(looked, addr)
			var d net.Dialer
			return d.DialContext(ctx, network, addr)
		}
	}
	srv, _ := sourceServer(t)
	var x SourceView
	_ = json.Unmarshal(do(t, "POST", srv.URL+"/api/v1/sources", `{"name":"Lime","format":"site","site":"limetorrents","url":"`+before+`","allow_local_network":true}`, 201), &x)
	if x.URL != now {
		t.Errorf("shown as %q, want %q", x.URL, now)
	}
	for _, path := range []string{fmt.Sprintf("/api/v1/sources/%d/test", x.ID), "/api/v1/sources/check"} {
		hits, looked = nil, nil
		_ = do(t, "POST", srv.URL+path, "", 200)
		mu.Lock()
		if len(hits) == 0 || slices.Contains(hits, "old") {
			t.Errorf("%s called %v, want only the new address", path, hits)
		}
		if want := strings.TrimPrefix(now, "http://"); len(looked) != 1 || looked[0] != want {
			t.Errorf("%s looked again at %v, want %s once", path, looked, want)
		}
		mu.Unlock()
	}
}
