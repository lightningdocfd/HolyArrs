package sources

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
)

// A secret saved for another way of signing in is never sent as a key: a
// browser cookie (also after a backup restore or an import brought the old
// pair back), or a whole line where a user id is missing beside the key.
func TestSecretIsNeverSentTheWrongWay(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		seen = append(seen, r.URL.String()+" "+r.Header.Get("Cookie"))
	}))
	t.Cleanup(srv.Close)
	ref := int64(1)
	for _, c := range []struct {
		login, user, secret string
	}{
		{"cookie", "5", "uid=1; pass=topsecret"},
		{"", "5", "uid=1; pass=topsecret"},
		{"cookie", "5", "topsecretbare"},
		{"", "", "u=5;tp=topsecret"},
		{"", "", "topsecretbare"},
	} {
		src := domain.Source{URL: srv.URL, Format: "site", Protocol: "torrent", AllowLocal: true, SecretRef: &ref,
			Extra: map[string]string{extraSiteKind: "iptorrents", extraSiteLogin: c.login, extraSiteUser: c.user}}
		cfg, err := ConfigFor(context.Background(), src, oneSecret(c.secret))
		if err != nil {
			t.Fatal(err)
		}
		client := New(cfg)
		var se *Error
		_, err = client.Search(context.Background(), Query{Title: "x"})
		if !errors.As(err, &se) || se.Kind != KindLoginRefused || strings.Contains(err.Error(), "topsecret") {
			t.Errorf("%+v: search %v", c, err)
		}
		if _, err = client.Feed(context.Background(), nil); err == nil {
			t.Errorf("%+v: feed worked", c)
		}
		if h, err := FileHeader(context.Background(), src, oneSecret(c.secret)); h != nil || err != nil {
			t.Errorf("%+v: header %v %v", c, h, err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(seen) != 0 {
		t.Fatalf("requests sent: %q", seen)
	}
}

// A saved Source says why while there is no list (a new install) or the saved
// one lacks its site (an upgrade from 1.4.20), and nothing is held against it.
// When the list arrives it searches, and still does after a restart offline.
func TestSourceWaitsForTheSiteList(t *testing.T) {
	ctx := context.Background()
	var calls atomic.Int32
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(`[]`))
	}))
	t.Cleanup(site.Close)
	src := domain.Source{URL: site.URL, Format: "site", State: "enabled", Extra: map[string]string{extraSiteKind: "thepiratebay"}}
	search := func() error {
		_, err := New(Config{URL: site.URL, Format: "site", Site: "thepiratebay", Protocol: "torrent", AllowLocal: true}).Search(ctx, Query{Title: "x"})
		return err
	}
	waits := func(block string) {
		t.Helper()
		err := search()
		if h := HealthOf(src); h.State != StateUnreachable || h.Block != block || h.Text != blockText[block] || !NoCard(err) || calls.Load() != 0 {
			t.Fatalf("want %s: %+v, %v, %d requests", block, h, err, calls.Load())
		}
	}
	r, u := newListRig(t)
	restart := cards.EmptyForTest()
	defer restart()
	waits(BlockNoList)
	// The list saved by 1.4.20 lacks the sites that were written into the app.
	r.put("thepiratebay limetorrents tokyotoshokan bangumimoe torrentdownload 1337x torrent9 bigfangroup iptorrents iptorrents-cookie")
	if err := u.Check(ctx); err != nil {
		t.Fatal(err)
	}
	waits(BlockSiteGone)
	// Started again the same day that look still counts. A list saved by an
	// older version has no note of a look, and may just be old.
	cards.EmptyForTest()
	(&cards.Updater{Dir: u.Dir, Keys: u.Keys}).Load()
	waits(BlockSiteGone)
	if err := os.Remove(filepath.Join(u.Dir, "looked")); err != nil {
		t.Fatal(err)
	}
	cards.EmptyForTest()
	(&cards.Updater{Dir: u.Dir, Keys: u.Keys}).Load()
	waits(BlockNoList)
	r.put("")
	if err := u.Check(ctx); err != nil {
		t.Fatal(err)
	}
	if err := search(); err != nil || calls.Load() == 0 || HealthOf(src).State != StateWorking {
		t.Fatalf("with the list: %v", err)
	}
	cards.EmptyForTest()
	(&cards.Updater{Dir: u.Dir, Keys: u.Keys}).Load()
	if err := search(); err != nil || HealthOf(src).State != StateWorking {
		t.Fatalf("after a restart with no network: %v", err)
	}
}
