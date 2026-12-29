package metadata

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// splitTMDB answers Split (movie 5, show 8) as TMDB has it: France without a
// name, Canada with its own. While down is set it fails.
func splitTMDB(t *testing.T, hits *atomic.Int32, down *atomic.Bool) *httptest.Server {
	t.Helper()
	tr := func(field string) string {
		return `"translations":{"translations":[
			{"iso_639_1":"fr","iso_3166_1":"CA","data":{"` + field + `":"Divisé"}},
			{"iso_639_1":"fr","iso_3166_1":"FR","data":{"` + field + `":"","overview":"Kevin"}}]}`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch {
		case down.Load():
			w.WriteHeader(http.StatusServiceUnavailable)
		case r.URL.Path == "/3/movie/5":
			_, _ = w.Write([]byte(`{"id":5,"title":"Split","original_title":"Split","original_language":"en",` + tr("title") + `}`))
		case r.URL.Path == "/3/tv/8":
			_, _ = w.Write([]byte(`{"id":8,"name":"Split","original_name":"Split","original_language":"en",` + tr("name") + `}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func keepOld(t *testing.T, disk *memCache, kind, id, body string) {
	t.Helper()
	now := time.Now()
	if err := disk.Put(context.Background(), textKey(kind, id), []byte(body), now, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
}

func (t *TMDB) againIdle() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return !t.againOn
}

func waitIdle(t *testing.T, p *TMDB) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); !p.againIdle(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("still reading again")
		}
	}
}

const oldSplit = `{"fr":{"name":"Divisé","overview":"Kevin"},"fr-ca":{"name":"Divisé"},"pl":{"name":"Split PL"}}`

// A name kept by an older version is shown at once, never dropped, and is
// right after one background read: single reads (file names) and lists.
func TestOldKeptNameIsReadAgainOnce(t *testing.T) {
	ctx := context.Background()
	for _, list := range []bool{false, true} {
		for _, ref := range [][2]string{{"movie", "5"}, {"show", "8"}} {
			var hits atomic.Int32
			var down atomic.Bool
			disk := &memCache{}
			keepOld(t, disk, ref[0], ref[1], oldSplit)
			p := newTMDB(splitTMDB(t, &hits, &down), fakeCred)
			p.Disk = disk
			read := func(lang string) string {
				if list {
					return p.KeptTexts(ctx, [][2]string{ref}, lang)[ref].Name
				}
				x, _ := p.KeptText(ctx, ref[0], ref[1], lang)
				return x.Name
			}
			// Languages of one country, and English, ask nothing.
			if got := read("pl"); got != "Split PL" {
				t.Errorf("%v pl: %q", ref, got)
			}
			read("en")
			waitIdle(t, p)
			if n := hits.Load(); n != 0 {
				t.Errorf("%v: %d reads for pl and en", ref, n)
			}
			if got := read("fr"); got != "Divisé" {
				t.Errorf("%v list %v: first read %q", ref, list, got)
			}
			waitIdle(t, p)
			for range 3 {
				if got := read("fr"); got != "" { // the record's Split is shown
					t.Errorf("%v list %v: after the read %q", ref, list, got)
				}
			}
			if got := read("fr-ca"); got != "Divisé" {
				t.Errorf("%v: Canada lost its name: %q", ref, got)
			}
			waitIdle(t, p)
			if n := hits.Load(); n != 1 {
				t.Errorf("%v list %v: %d reads, want 1", ref, list, n)
			}
			// After a restart the right text comes from disk, unasked.
			q := newTMDB(splitTMDB(t, &hits, &down), fakeCred)
			q.Disk = disk
			if x, ok := q.KeptText(ctx, ref[0], ref[1], "fr"); !ok || x.Name != "" || x.Overview != "Kevin" {
				t.Errorf("%v restart: %+v %v", ref, x, ok)
			}
			if !q.againIdle() || hits.Load() != 1 {
				t.Errorf("%v: asked again after a restart", ref)
			}
		}
	}
}

// While the server is down the old name stays, a whole list asks only once,
// and it is tried again after the pause.
func TestOldKeptNameServerDown(t *testing.T) {
	ctx := context.Background()
	var hits atomic.Int32
	var down atomic.Bool
	down.Store(true)
	disk := &memCache{}
	refs := [][2]string{{"movie", "5"}, {"movie", "6"}, {"movie", "7"}, {"show", "8"}}
	for _, r := range refs {
		keepOld(t, disk, r[0], r[1], oldSplit)
	}
	p := newTMDB(splitTMDB(t, &hits, &down), fakeCred)
	p.Disk = disk
	for range 3 {
		if got := p.KeptTexts(ctx, refs, "fr"); len(got) != 4 || got[refs[0]].Name != "Divisé" {
			t.Fatalf("names lost while down: %+v", got)
		}
		waitIdle(t, p)
	}
	asked := hits.Load()
	if asked > 9 { // a few titles with their retries, then nothing
		t.Errorf("%d reads while down", asked)
	}
	down.Store(false)
	p.mu.Lock()
	p.againAfter = time.Time{}
	p.mu.Unlock()
	p.hold.mu.Lock()
	p.hold.until = time.Time{} // the server's own "wait" is over too
	p.hold.mu.Unlock()
	p.KeptTexts(ctx, refs, "fr")
	waitIdle(t, p)
	got := p.KeptTexts(ctx, refs, "fr")
	if got[refs[0]].Name != "" || got[refs[3]].Name != "" {
		t.Errorf("after it came back: %+v", got)
	}
	// Titles TMDB no longer has keep their old name and are not asked for ever.
	if got[refs[1]].Name != "Divisé" {
		t.Errorf("a gone title lost its name: %+v", got)
	}
	n := hits.Load()
	p.KeptTexts(ctx, refs, "fr")
	waitIdle(t, p)
	if hits.Load() != n {
		t.Error("a gone title is asked again on every read")
	}
}

// Titles whose details are kept but old are read one at a time, not all at
// once, and one title that always fails holds up none of the others.
func TestOldKeptNamesOneAtATime(t *testing.T) {
	ctx := context.Background()
	const n, bad = 40, 1
	var hits, now, most atomic.Int32
	var fixed atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		most.Store(max(most.Load(), now.Add(1)))
		defer now.Add(-1)
		time.Sleep(2 * time.Millisecond)
		id := strings.TrimPrefix(r.URL.Path, "/3/movie/")
		if id == strconv.Itoa(bad) {
			if !fixed.Load() {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
		}
		_, _ = fmt.Fprintf(w, `{"id":%s,"title":"Split","original_language":"en","translations":{"translations":[
			{"iso_639_1":"fr","iso_3166_1":"CA","data":{"title":"Divisé"}},{"iso_639_1":"fr","iso_3166_1":"FR","data":{"title":""}}]}}`, id)
	}))
	t.Cleanup(srv.Close)
	disk := &memCache{}
	first := newTMDB(srv, fakeCred)
	first.Disk = disk
	var refs [][2]string
	for i := 1; i <= n; i++ {
		id := strconv.Itoa(i)
		_, _ = first.Movie(ctx, "tmdb:"+id) // its details are on disk
		keepOld(t, disk, "movie", id, oldSplit)
		refs = append(refs, [2]string{"movie", id})
	}
	p := newTMDB(srv, fakeCred)
	p.Disk, p.TTL, p.AheadGap = disk, time.Nanosecond, time.Millisecond // all of them old
	most.Store(0)
	hits.Store(0)
	p.KeptTexts(ctx, refs, "fr")
	waitIdle(t, p)
	if most.Load() != 1 {
		t.Errorf("%d reads at the same time, want 1", most.Load())
	}
	if h := hits.Load(); h < n || h > n+3 { // the bad one may be retried
		t.Errorf("%d reads for %d titles", h, n)
	}
	for ref, x := range p.KeptTexts(ctx, refs, "fr") {
		if ref[1] != strconv.Itoa(bad) && x.Name != "" {
			t.Errorf("%v still %q", ref, x.Name)
		}
	}
	// The one that failed is asked again after the pause, without a restart.
	fixed.Store(true)
	hits.Store(0)
	p.KeptTexts(ctx, refs, "fr")
	waitIdle(t, p)
	if hits.Load() != 0 {
		t.Error("asked again during the pause")
	}
	p.mu.Lock()
	p.againAfter = time.Time{}
	p.mu.Unlock()
	p.KeptTexts(ctx, refs, "fr")
	waitIdle(t, p)
	if x, _ := p.KeptText(ctx, "movie", strconv.Itoa(bad), "fr"); x.Name != "" || hits.Load() != 1 {
		t.Errorf("the failed one after the pause: %q, %d reads", x.Name, hits.Load())
	}
}

// An answer without translations keeps the old name and is asked for once.
func TestOldKeptNameNoTranslations(t *testing.T) {
	ctx := context.Background()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte(`{"id":5,"title":"Split","original_language":"en"}`))
	}))
	t.Cleanup(srv.Close)
	p, disk := newTMDB(srv, fakeCred), &memCache{}
	p.Disk = disk
	keepOld(t, disk, "movie", "5", oldSplit)
	for range 5 {
		if x, _ := p.KeptText(ctx, "movie", "5", "fr"); x.Name != "Divisé" {
			t.Errorf("name lost: %q", x.Name)
		}
		waitIdle(t, p)
	}
	if hits.Load() != 1 {
		t.Errorf("%d reads, want 1", hits.Load())
	}
}

// Old texts read from Disk late never replace the new ones in memory.
func TestOldKeptNameNeverReplacesNew(t *testing.T) {
	ctx, p := context.Background(), &TMDB{}
	p.keepTexts(ctx, "movie", "5", map[string]TitleText{"fr": {Overview: "new"}})
	p.rememberTexts("movie", "5", map[string]TitleText{"fr": {Name: "Divisé"}})
	if x, _ := p.KeptText(ctx, "movie", "5", "fr"); x.Name != "" || x.Overview != "new" {
		t.Errorf("old text came back: %+v", x)
	}
}
