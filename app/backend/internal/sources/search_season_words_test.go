package sources

import (
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Some Newznab sites find no season pack by its season number. A season that
// leaves a missing episode without a release is asked once more by words.
func TestSeasonWords(t *testing.T) {
	const pack = "Copper.Valley.S01.1080p.WEB-DL.H.264-QUILL"
	byWords := func(names ...string) func(url.Values) []string {
		return func(q url.Values) []string {
			if q.Get("t") == "search" && q.Get("q") == "Copper Valley S01" && !q.Has("season") {
				return names
			}
			return nil
		}
	}
	for _, c := range []struct {
		name   string
		answer func(url.Values) []string
		words  int
		taken  bool
	}{
		{"pack only found by words", byWords(pack), 1, true},
		{"another show and season are refused", byWords("Copper.Valley.Rising.S01.1080p.WEB-DL.H.264-QUILL", "Copper.Valley.S02.1080p.WEB-DL.H.264-QUILL"), 1, false},
		{"nothing anywhere", byWords(), 1, false},
		{"found by the normal search", func(url.Values) []string { return []string{pack} }, 0, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			ts := &tvServer{answer: c.answer}
			f := seedShow(t, ts.start(t), nil)
			j := searchSeasonOne(t, f, false)
			if n := seasonWordAsks(ts); n != c.words {
				t.Fatalf("want %d asks by words, got %d: %v", c.words, n, ts.queries)
			}
			for _, l := range []string{"S01E01", "S01E02", "S01E03"} {
				if st := f.state(t, l); (st == mediafiles.SlotChosen) != c.taken {
					t.Fatalf("%s is %s, taken should be %v: %v", l, st, c.taken, j.Result)
				}
			}
		})
	}
}

// By itself a season is asked by words about once a week. A person's search and
// list always ask, and a list does not use up the automatic one.
func TestSeasonWords_OnceAWeek(t *testing.T) {
	ts := &tvServer{answer: func(url.Values) []string { return nil }}
	f := seedShow(t, ts.start(t), nil)
	s := &Searcher{Store: f.s, PackReady: ready(true)}
	hand, list := map[string]any{"by_hand": true}, map[string]any{"by_hand": true, "choose": false}
	for i, c := range []struct {
		params map[string]any
		asks   int
	}{{list, 1}, {nil, 1}, {nil, 0}, {hand, 1}} {
		before := seasonWordAsks(ts)
		p := map[string]any{"version_id": f.verID}
		for k, v := range c.params {
			p[k] = v
		}
		runKind(t, f.fixture, s, jobs.KindSearchSeason, &domain.Subject{Type: "part", ID: f.parts[1]}, p)
		if n := seasonWordAsks(ts) - before; n != c.asks {
			t.Fatalf("search %d: want %d asks by words, got %d", i+1, c.asks, n)
		}
	}
}

// A person's list is topped up when it holds single episodes but no pack.
func TestSeasonWords_ListWithoutAPack(t *testing.T) {
	const one, pack = "Copper.Valley.S01E01.1080p.WEB-DL.H.264-QUILL", "Copper.Valley.S01.1080p.WEB-DL.H.264-QUILL"
	for _, first := range []string{one, pack} {
		ts := &tvServer{answer: func(q url.Values) []string {
			if q.Get("t") == "search" {
				return []string{one, pack}
			}
			return []string{first}
		}}
		f := seedShow(t, ts.start(t), nil)
		runKind(t, f.fixture, &Searcher{Store: f.s, PackReady: ready(true)}, jobs.KindSearchSeason, &domain.Subject{Type: "part", ID: f.parts[1]},
			map[string]any{"version_id": f.verID, "by_hand": true, "choose": false})
		relByName(t, f.fixture, pack)
		if n := seasonWordAsks(ts); (n == 1) != (first == one) {
			t.Fatalf("%s: %d asks by words", first, n)
		}
	}
}

// A season is asked by words only while an episode without a file has no pick,
// not to look for better copies. A pack found for a missing one is judged for
// the others like any pack.
func TestSeasonWords_OnlyForMissing(t *testing.T) {
	const pack = "Copper.Valley.S01.1080p.WEB-DL.H.264-QUILL"
	list := map[string]any{"by_hand": true, "choose": false}
	all := []string{"S01E01", "S01E02", "S01E03"}
	for _, c := range []struct {
		name    string
		files   []string
		gone    bool // the files are gone from disk
		params  map[string]any
		words   int
		missing bool // the episodes without a file are taken
	}{
		{"every episode has a file", all, false, nil, 0, false},
		{"every episode has a file, by hand", all, false, map[string]any{"by_hand": true}, 0, false},
		{"every episode has a file, a list", all, false, list, 1, false},
		{"one episode has none", all[:2], false, nil, 1, true},
		{"the files are gone from disk", all, true, map[string]any{"by_hand": true}, 1, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			ts := &tvServer{answer: func(q url.Values) []string {
				if q.Get("t") == "search" {
					return []string{pack}
				}
				return nil
			}}
			f := seedShow(t, ts.start(t), nil)
			for _, l := range c.files {
				addFile(t, f, f.slots[l], "Copper.Valley."+l+".720p.HDTV.x264-OXBOW")
				exec(t, f.fixture, "UPDATE slots SET state = 'better_wanted' WHERE id = ?", f.slots[l])
			}
			if c.gone {
				exec(t, f.fixture, "UPDATE files SET state = 'missing'")
				exec(t, f.fixture, "UPDATE slots SET state = 'in_library' WHERE file_id IS NOT NULL")
			}
			p := map[string]any{"version_id": f.verID}
			for k, v := range c.params {
				p[k] = v
			}
			j := runKind(t, f.fixture, &Searcher{Store: f.s, PackReady: ready(true)}, jobs.KindSearchSeason, &domain.Subject{Type: "part", ID: f.parts[1]}, p)
			if n := seasonWordAsks(ts); n != c.words {
				t.Errorf("want %d asks by words, got %d: %v", c.words, n, ts.queries)
			}
			st := func(l string) mediafiles.SlotState { return f.state(t, l) }
			for _, l := range all {
				had := !c.gone && slices.Contains(c.files, l)
				if had && c.missing && st(l) != mediafiles.SlotChosen {
					t.Errorf("%s is %s, the pack is better", l, st(l))
				}
				if !had && (st(l) == mediafiles.SlotChosen) != c.missing || had && c.words == 0 && st(l) != mediafiles.SlotBetterWanted {
					t.Errorf("%s is %s: %v", l, st(l), j.Result)
				}
			}
		})
	}
}

// Release names may number some episodes in another season: its pack is asked
// for by words as well.
func TestSeasonWords_ReleaseSeasons(t *testing.T) {
	ts := &tvServer{answer: func(q url.Values) []string {
		if q.Get("t") == "search" && q.Get("q") == "Copper Valley S03" {
			return []string{"Copper.Valley.S03.1080p.WEB-DL.H.264-QUILL"}
		}
		return nil
	}}
	f := seedShow(t, ts.start(t), nil)
	setAlt(t, f, "S01E03", 3, 1)
	s := &Searcher{Store: f.s, PackReady: ready(true)}
	p := map[string]any{"version_id": f.verID}
	j := runKind(t, f.fixture, s, jobs.KindSearchSeason, &domain.Subject{Type: "part", ID: f.parts[1]}, p)
	for l, taken := range map[string]bool{"S01E01": false, "S01E02": false, "S01E03": true} {
		if st := f.state(t, l); (st == mediafiles.SlotChosen) != taken {
			t.Errorf("%s is %s, taken should be %v: %v", l, st, taken, j.Result)
		}
	}
}

// With automatic downloads off, a pack found by words is listed and not taken,
// and it ends the search. After a failed copy the week is not waited for.
func TestSeasonWords_AutoOffAndAfterAFail(t *testing.T) {
	const pack = "Copper.Valley.S01.1080p.WEB-DL.H.264-QUILL"
	ts := &tvServer{answer: func(q url.Values) []string {
		if q.Get("t") == "search" {
			return []string{pack}
		}
		return nil
	}}
	f := seedShow(t, ts.start(t), nil)
	setSetting(t, f.fixture, SettingAutoDownloads, "false")
	s := &Searcher{Store: f.s, PackReady: ready(true)}
	search := func(want int) {
		t.Helper()
		before := seasonWordAsks(ts)
		runKind(t, f.fixture, s, jobs.KindSearchSeason, &domain.Subject{Type: "part", ID: f.parts[1]}, map[string]any{"version_id": f.verID})
		if n := seasonWordAsks(ts) - before; n != want {
			t.Fatalf("want %d asks by words, got %d", want, n)
		}
	}
	search(1)
	relByName(t, f.fixture, pack)
	if st := f.state(t, "S01E01"); st != mediafiles.SlotWanted {
		t.Fatalf("S01E01 is %s with automatic downloads off", st)
	}
	search(0)
	exec(t, f.fixture, "DELETE FROM jobs") // no episode search may run in between
	exec(t, f.fixture, "UPDATE slots SET state = 'failed' WHERE id = ?", f.slots["S01E02"])
	search(1)
}

// A single episode found by the normal search does not hide the pack the
// others need; once every missing episode has a pick, nothing more is asked.
func TestSeasonWords_SomeEpisodesFound(t *testing.T) {
	const pack = "Copper.Valley.S01.1080p.WEB-DL.H.264-QUILL"
	one := func(n string) string { return "Copper.Valley.S01E0" + n + ".720p.HDTV.x264-OXBOW" }
	for _, c := range []struct {
		name   string
		normal []string
		words  int
	}{
		{"one of three", []string{one("1")}, 1},
		{"all three", []string{one("1"), one("2"), one("3")}, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			ts := &tvServer{answer: func(q url.Values) []string {
				if q.Get("t") == "search" {
					return []string{one("1"), pack} // the stand-in tells items apart by place
				}
				return c.normal
			}}
			f := seedShow(t, ts.start(t), nil)
			j := searchSeasonOne(t, f, false)
			if n := seasonWordAsks(ts); n != c.words {
				t.Errorf("want %d asks by words, got %d: %v", c.words, n, ts.queries)
			}
			for _, l := range []string{"S01E01", "S01E02", "S01E03"} {
				if st := f.state(t, l); st != mediafiles.SlotChosen {
					t.Errorf("%s is %s: %v", l, st, j.Result)
				}
			}
		})
	}
}

func seasonWordAsks(ts *tvServer) int {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	n := 0
	for _, q := range ts.queries {
		if q.Get("t") == "search" && strings.HasSuffix(q.Get("q"), " S01") {
			n++
		}
	}
	return n
}
