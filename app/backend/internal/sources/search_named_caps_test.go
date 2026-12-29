package sources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A named site that doesn't say what it can do is searched by words, so its
// Test and its searches agree. A Source added by hand, a refused key and a
// site that is down still give their error.
func TestNamedSiteWithoutCaps(t *testing.T) {
	for _, s := range []struct {
		name, caps string
		status     int
		named, ok  bool
	}{
		{"missing", "", 404, true, true},
		{"unknown function", `<error code="202" description="No such function"/>`, 200, true, true},
		{"empty", `<caps/>`, 200, true, true},
		{"refused key", `<error code="100" description="Invalid key"/>`, 200, true, false},
		{"down", "", 500, true, false},
		{"added by hand", "", 404, false, false},
	} {
		t.Run(s.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Query().Get("t") == "caps" {
					w.WriteHeader(s.status)
					_, _ = w.Write([]byte(s.caps))
					return
				}
				_, _ = w.Write([]byte(`<rss><channel><item><title>Made Up</title><link>http://x.test/1</link></item></channel></rss>`))
			}))
			defer srv.Close()
			c := New(Config{Format: "torznab", Protocol: "torrent", URL: srv.URL, APIKey: "key1", AllowLocal: true, Named: s.named})
			for _, q := range []Query{{Title: "Made Up", Year: 2001}, {TV: true, Title: "Made Up", Season: 1, Episode: "2", Words: "S01E02"}, {Music: true, Artist: "Made", Album: "Up"}} {
				items, err := c.Search(context.Background(), q)
				if s.ok != (err == nil && len(items) == 1) {
					t.Fatalf("%+v: %d items, %v", q, len(items), err)
				}
			}
		})
	}
}

// One bad answer, such as a page shown during maintenance, doesn't leave a
// good site on words alone until a restart: it is asked again after a while.
func TestNamedSiteCapsComeBack(t *testing.T) {
	broken, asks := true, []string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		asks = append(asks, q.Get("t")+q.Get("imdbid"))
		if q.Get("t") != "caps" {
			_, _ = w.Write([]byte(`<rss><channel><item><title>Made Up 2001</title><link>http://x.test/1</link></item></channel></rss>`))
		} else if broken {
			_, _ = w.Write([]byte(`<html><body>Back soon</body></html>`))
		} else {
			_, _ = w.Write([]byte(`<caps><searching><search available="yes"/><movie-search available="yes" supportedParams="q,imdbid"/></searching></caps>`))
		}
	}))
	defer srv.Close()
	c := New(Config{Format: "torznab", Protocol: "torrent", URL: srv.URL, APIKey: "key1", AllowLocal: true, Named: true})
	search := func() {
		if _, err := c.Search(context.Background(), Query{Title: "Made Up", Year: 2001, IMDb: "tt0000123"}); err != nil {
			t.Fatal(err)
		}
	}
	search()
	broken = false
	search()
	if got := strings.Join(asks, " "); got != "caps search search" {
		t.Fatalf("asked too often: %s", got)
	}
	c.wordsUntil = time.Now().Add(-time.Second)
	search()
	c.wordsUntil = time.Time{}
	asks = nil
	search()
	if got := strings.Join(asks, " "); !strings.HasPrefix(got, "movie0000123") {
		t.Fatalf("still on words: %s", got)
	}
}
