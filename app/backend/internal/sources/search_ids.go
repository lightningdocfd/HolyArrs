package sources

import (
	"cmp"
	"context"
	"errors"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// search is Search that also says whether the Source was asked by an id,
// which names the title however a release is named.
//
// A Source asked by an id answers with that title, under whatever name a
// release carries (a French site names a movie in French). Its answer is kept
// when a release carries the asked id, or names the title under one of its
// names. Otherwise the site may have ignored the id and sent its newest
// releases, so it is asked again by the title's words: what that finds is
// kept in place of the id answer when it names the title or every id
// answer carries an id that is not the asked one, and beside it otherwise. When the word search finds nothing or
// fails, the id answer is kept and the judge says which releases are not the
// title, unless every release carries an id and none is the asked one: then
// the site plainly ignored the id, and its answer is dropped and counted.
func (c *Client) search(ctx context.Context, q Query) ([]Item, bool, error) {
	// The last try is an extra search: it leaves the Source's limit alone. A
	// built-in site searches by words as it is; only the running number is new to
	// it, or another year when it is sent one.
	if q.byName && !c.hasRoom() {
		return nil, false, errNotAsked
	}
	if c.cfg.Format == "site" {
		if q.byName && (q.TV && q.running == 0 || !q.TV && !siteAsksYear(c.cfg.Site)) {
			return nil, false, errNotAsked
		}
		items, err := c.siteSearch(ctx, q, c.cfg.Observe)
		return items, false, err
	}
	c.mu.Lock()
	caps := c.caps
	if !c.wordsUntil.IsZero() && time.Now().After(c.wordsUntil) {
		caps = nil
	}
	c.mu.Unlock()
	if caps == nil {
		got, err := c.searchCaps(ctx)
		if err != nil {
			return nil, false, err
		}
		caps = &got
	}
	// A Source with no show search was already asked for the number in words.
	if q.byName && q.TV && q.running == 0 && !(caps.TVSearch && caps.Search) {
		return nil, false, errNotAsked
	}
	v, ids, err := searchValues(q, *caps, true)
	if err != nil {
		return nil, false, err
	}
	asked := askedIDs(v)
	items, err := c.searchWith(ctx, q, *caps, v)
	if err != nil || !ids {
		return items, false, err
	}
	if len(items) == 0 {
		// A site that needs every id to match may answer nothing: ask by words.
		wv, _, werr := searchValues(q, *caps, false)
		if werr != nil {
			return items, true, nil
		}
		byName, err := c.searchWith(ctx, q, *caps, wv)
		return byName, false, err
	}
	verdict := idAnswer(items, asked)
	if verdict == idsMatch || verdict == idsUnknown && namesTitle(q, items) {
		return c.withWords(ctx, q, *caps, items), true, nil
	}
	wrong := verdict == idsOther
	if wv, _, werr := searchValues(q, *caps, false); werr == nil {
		byName, err := c.searchWith(ctx, q, *caps, wv)
		if ctx.Err() != nil {
			return nil, false, ctx.Err()
		}
		if err == nil && len(byName) > 0 {
			if !wrong && !namesTitle(q, byName) {
				// Nothing names the title either way and a word search is
				// loose: keep both and let the judge decide.
				return append(items, byName...), false, nil
			}
			q.drops.add("", len(items))
			return byName, false, nil
		}
	}
	if wrong {
		q.drops.add("", len(items))
		return nil, true, nil
	}
	return items, true, nil
}

// withWords tops up a good id answer for a person's search: a site often
// tags only some releases with the id, and a person expects to see every
// release the site lists. What the search by words finds is added when it is
// not in the id answer already; the judge says which are not the title. A
// failing or rate-limited extra search keeps the id answer.
func (c *Client) withWords(ctx context.Context, q Query, caps Caps, items []Item) []Item {
	if !q.hand || !c.hasRoom() {
		return items
	}
	wv, _, err := searchValues(q, caps, false)
	if err != nil {
		return items
	}
	more, err := c.searchWith(ctx, q, caps, wv)
	if err != nil {
		return items
	}
	have := map[string]bool{}
	key := func(it Item) string {
		if it.InfoHash != "" {
			return "h:" + it.InfoHash
		}
		return "l:" + cmp.Or(strings.TrimSpace(it.GUID), strings.TrimSpace(it.Link))
	}
	for _, it := range items {
		have[key(it)] = true
	}
	for _, it := range more {
		if k := key(it); !have[k] {
			have[k] = true
			items = append(items, it)
		}
	}
	return items
}

// idVerdict is what the ids on an id search's answers say.
type idVerdict int

const (
	idsUnknown idVerdict = iota // no release carries an id the search asked
	idsMatch                    // a release carries an asked id
	idsOther                    // every release carries ids, none an asked one
)

// askedIDs are the ids an id search sends, keyed imdb, tmdb and tvdb, with
// IMDb as digits with no leading zeros, as parseItems reads them.
func askedIDs(v url.Values) map[string]string {
	out := map[string]string{}
	if id := strings.TrimLeft(v.Get("imdbid"), "0"); id != "" {
		out["imdb"] = id
	}
	for _, k := range []string{"tmdb", "tvdb"} {
		if id := strings.TrimLeft(v.Get(k+"id"), "0"); id != "" {
			out[k] = id
		}
	}
	return out
}

func idAnswer(items []Item, asked map[string]string) idVerdict {
	if len(asked) == 0 {
		return idsUnknown
	}
	all := true
	for _, it := range items {
		have := map[string]string{"imdb": it.IMDb}
		if it.TMDb > 0 {
			have["tmdb"] = strconv.Itoa(it.TMDb)
		}
		if it.TVDB > 0 {
			have["tvdb"] = strconv.Itoa(it.TVDB)
		}
		carries := false
		for k, id := range asked {
			if have[k] == "" {
				continue
			}
			carries = true
			if have[k] == id {
				return idsMatch
			}
		}
		all = all && carries
	}
	if all {
		return idsOther
	}
	return idsUnknown
}

// namesTitle says whether a release names the title or one of its other names.
func namesTitle(q Query, items []Item) bool {
	name := nameWords(q.Title)
	if len(name) == 0 {
		return true
	}
	names := [][]string{name}
	for _, a := range q.Aliases {
		if w := nameWords(a); len(w) > 0 {
			names = append(names, w)
		}
	}
	for _, it := range items {
		for _, n := range names {
			if namesAll(it.Title, n) {
				return true
			}
		}
	}
	return false
}

// dropTally counts, by Source name, the answers dropped as not the title. A
// Client adds under "", and askAll moves that under the Source's name.
type dropTally struct {
	mu sync.Mutex
	by map[string]int
}

func (d *dropTally) add(source string, n int) {
	if d == nil || n <= 0 {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.by == nil {
		d.by = map[string]int{}
	}
	d.by[source] += n
}

// take gives the count under "" and clears it.
func (d *dropTally) take() int {
	if d == nil {
		return 0
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	n := d.by[""]
	delete(d.by, "")
	return n
}

// total is how many answers were dropped, and the Sources that sent them.
func (d *dropTally) total() (int, []string) {
	if d == nil {
		return 0, nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	n, names := 0, make([]string, 0, len(d.by))
	for k, v := range d.by {
		n += v
		names = append(names, k)
	}
	sort.Strings(names)
	return n, names
}

// withSubCategories adds to each parent category asked (2000, 5000: a whole
// thousand) the sub-categories the Source lists under it. Some sites match
// categories exactly, so asking only for Movies misses a release filed under
// Movies/SD; the older apps send the whole range for the same reason.
// Sub-categories a person chose stay as chosen.
func withSubCategories(asked, offered []int) []int {
	out := slices.Clone(asked)
	for _, p := range asked {
		if p <= 0 || p%1000 != 0 || p >= 100000 {
			continue
		}
		for _, c := range offered {
			if c > p && c < p+1000 && !slices.Contains(out, c) {
				out = append(out, c)
			}
		}
	}
	return out
}

// wordsFor is how long a named site is searched by words before it is asked
// again what it can do, so one bad answer doesn't last until a restart.
const wordsFor = time.Hour

// searchCaps is what a search may ask for. A named site that answers but tells
// no usable list of what it can do is searched by words, which every Torznab
// and Newznab site takes. A refused key or a site that is down stays an error.
func (c *Client) searchCaps(ctx context.Context) (Caps, error) {
	caps, err := c.Caps(ctx)
	var se *Error
	if !c.cfg.Named || err != nil && !(errors.As(err, &se) && se.Kind == KindBroken) ||
		err == nil && (caps.Search || caps.MovieSearch || caps.TVSearch || caps.MusicSearch) {
		return caps, err
	}
	caps = Caps{Search: true, Params: map[string][]string{"search": {"q"}}}
	c.mu.Lock()
	c.caps, c.wordsUntil = &caps, time.Now().Add(wordsFor)
	c.mu.Unlock()
	return caps, nil
}
