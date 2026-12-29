package sources

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
)

// A change that saves no new key leaves an old cookie known as one, so it is
// never sent as the key; and a kept secret never moves to a site that signs in
// another way.
func TestOldCookieStaysACookieUntilAKeyIsSaved(t *testing.T) {
	ctx := context.Background()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls.Add(1) }))
	t.Cleanup(srv.Close)
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	v, err := secrets.Open(ctx, s, make([]byte, secrets.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	by := domain.System
	ptr := func(x string) *string { return &x }
	local := true
	src, err := Add(ctx, s, v, Input{Name: "IPT", Format: "site", Site: "iptorrents", URL: srv.URL, AllowLocal: &local, APIKey: "oldcookie", SiteUser: ptr("5")}, by)
	if err != nil {
		t.Fatal(err)
	}
	err = s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE sources SET extra = json_set(extra, '$.site_login', 'cookie') WHERE id = ?`, src.ID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	search := func(x domain.Source) error {
		cfg, err := ConfigFor(ctx, x, v)
		if err != nil {
			t.Fatal(err)
		}
		_, err = New(cfg).Search(ctx, Query{Title: "x"})
		return err
	}
	for name, in := range map[string]Input{
		"site_login passkey": {Name: "IPT", SiteLogin: ptr("passkey")},
		"site_login empty":   {Name: "IPT", SiteLogin: ptr("")},
		"site_user":          {Name: "IPT", SiteUser: ptr("6")},
	} {
		x, err := Change(ctx, s, v, src.ID, in, by)
		if err != nil {
			t.Fatal(name, err)
		}
		var se *Error
		if err := search(x); !errors.As(err, &se) || se.Kind != KindLoginRefused || calls.Load() != 0 {
			t.Fatalf("%s: %v, %d requests", name, err, calls.Load())
		}
	}
	x, err := Change(ctx, s, v, src.ID, Input{Name: "IPT", APIKey: "newkey"}, by)
	if err != nil {
		t.Fatal(err)
	}
	_ = search(x) // the stand-in's empty answer is not a result list
	if calls.Load() == 0 {
		t.Fatal("a new key is not used")
	}
	// A key typed while the card is missing is a key when the card comes.
	mark := func() {
		if err := s.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec(`UPDATE sources SET extra = json_set(extra, '$.site_login', 'cookie') WHERE id = ?`, src.ID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	mark()
	restore := cards.EmptyForTest()
	x, err = Change(ctx, s, v, src.ID, Input{Name: "IPT", APIKey: "laterkey"}, by)
	restore()
	if err != nil || x.Extra[extraSiteLogin] != "" {
		t.Fatalf("typed with no card: %v %v", x.Extra, err)
	}
	// The other direction: a kept key never moves to a cookie site.
	if _, err := Change(ctx, s, v, src.ID, Input{Name: "IPT", Site: "iptorrents-cookie"}, by); !errors.Is(err, ErrLoginAgain) {
		t.Fatalf("a key moved to a cookie site: %v", err)
	}
}
