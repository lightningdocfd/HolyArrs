package sources

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// yearEnd is the year a Library name carries to stand apart from another
// show of the same name ("Some Show (2023)"); release names often leave it out.
var yearEnd = regexp.MustCompile(`\s*\((?:19|20)\d\d\)$`)

// lastTryQueries are the extra searches for an episode the normal search
// found nothing usable for. Newznab sites filter season and ep by their own
// tags, which for anime are often wrong or missing, so the number is asked in
// the text alone. The running number is asked too in aired and other orders
// (absolute order asks it in the first search; a daily show has none to ask).
// It is asked under the show's own name when that is plain letters, and not at
// all when another Library show carries the name: "Name - 02" says nothing
// about which of the two it is. A year in the name stays in the text: the name
// has it because another show goes by the same name, in the Library or not.
func lastTryQueries(ctx context.Context, ti mediafiles.Title, q Query, ep *epSlot) []Query {
	named := q // with its other names: an anime is often listed under its romanised one
	named.byName, named.slots = true, nil
	out := []Query{named}
	// Words a person saved on the show are always asked, not only when they are
	// among the few other names. The callback never fails.
	_ = askSaved(ti, named, "", func(x Query) error { out = append(out, x); return nil })
	if ti.EpisodeOrder != nil && (*ti.EpisodeOrder == "absolute" || *ti.EpisodeOrder == "daily") {
		return out
	}
	rq, ok := runningQuery(ti, ep)
	if !ok {
		return out
	}
	name := strings.TrimSuffix(rq.Title, fmt.Sprintf(" %02d", rq.running))
	if own := shortShowName(ti); plainName(own) != "" {
		name, rq.Title = own, fmt.Sprintf("%s %02d", own, rq.running)
	}
	if q.other.shared != nil {
		if shared, _ := q.other.shared(ctx, yearEnd.ReplaceAllString(name, "")); shared {
			return out
		}
	}
	rq.byName, rq.drops, rq.try = true, q.drops, q.try
	number := fmt.Sprintf(" %02d", rq.running)
	for _, a := range q.Aliases {
		if plain := plainName(a); len(strings.ReplaceAll(plain, " ", "")) >= minNameLetters {
			rq.Aliases = append(rq.Aliases, plain+number)
		}
	}
	rq.other.n = q.other.n
	if q.other.shared != nil {
		rq.other.shared = func(ctx context.Context, name string) (bool, bool) {
			shared, _ := q.other.shared(ctx, strings.TrimSuffix(name, number))
			return shared, shared // a shared name is not asked at all, as above
		}
	}
	return append(out, rq)
}

// lastTryEvery is how long an automatic search waits before it puts the same
// question to the same Source again: a week, less the few hours a nightly run
// drifts.
const lastTryEvery = 7*24*time.Hour - 12*time.Hour

// lastTries is when each question of a last try was last asked, so a movie or
// episode no Source has does not cost its extra requests every night. It is kept
//   - by Slot: each Version of an episode is searched for itself;
//   - by Source and question: one that was down or near its limit, or is new,
//     does not wait a week because something else was answered.
//
// It is only kept in memory: after a restart each has one try more.
type lastTries struct {
	mu sync.Mutex
	at map[slotAsk]time.Time
}

type slotAsk struct {
	slot, source int64
	words        string
	year, own    int // the year asked and the movie's own, which may be corrected; 0 for an episode
}

// askOf is the question q asks a Source.
func (t *lastTryRun) askOf(q Query, sourceID int64) slotAsk {
	return slotAsk{t.slotID, sourceID, q.Title + " " + q.Words, q.Year, t.year}
}

// forget lets the next automatic search of a Slot ask every Source.
func (l *lastTries) forget(slotID int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	maps.DeleteFunc(l.at, func(k slotAsk, _ time.Time) bool { return k.slot == slotID })
}

// needsAnother says a Slot's copy failed or was turned down.
func needsAnother(st mediafiles.SlotState) bool {
	return st == mediafiles.SlotFailed || st == mediafiles.SlotRejected
}

// lastTryRun is the last try of one search of a Slot. Any other search
// has none: it asks every Source and notes nothing.
type lastTryRun struct {
	*lastTries
	slotID int64
	year   int // the movie's
	now    time.Time
	all    bool // ask every Source: a person asks, or a copy failed and another is needed now
	cut    bool // the question now asked was cut short: another name of the show was left out or not answered
	list   bool // for a person's list, which takes nothing: the next automatic search still has to look
}

// due says whether the Source is asked this query of a last try: the first
// time, then once a week.
func (q Query) due(sourceID int64) bool {
	t := q.try
	if t == nil {
		return true
	}
	if t.cut = false; t.all {
		return true
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	at, made := t.at[t.askOf(q, sourceID)]
	return !made || t.now.Sub(at).Abs() >= lastTryEvery
}

// cutShort says another name of the show was left out, or not answered: the
// question is asked again next time.
func (q Query) cutShort() {
	if q.try != nil {
		q.try.cut = true
	}
}

// made notes that the Source was asked the query, and forgets what is long past.
func (q Query) made(sourceID int64) {
	t := q.try
	if t == nil || t.list || t.cut {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.at == nil {
		t.at = map[slotAsk]time.Time{}
	}
	maps.DeleteFunc(t.at, func(_ slotAsk, at time.Time) bool { return t.now.Sub(at) >= lastTryEvery })
	t.at[t.askOf(q, sourceID)] = t.now
}

// errNotAsked is a last try a Source was left out of: nothing was sent, so it
// neither answered nor failed.
var errNotAsked = errors.New("not asked: nothing new to ask, or its search limit is near")

// slowsDown says a Source asked to be left alone: it limits or blocks searches.
func slowsDown(err error) bool {
	var se *Error
	return errors.As(err, &se) && (se.Kind == KindRateLimited || se.Kind == KindBlocked)
}

// lastTry asks them one at a time, the kept-back Sources last, and stops as
// soon as done says something can be taken. A person's list (show) asks every
// Source at once.
func lastTry(queries []Query, show bool, done func() bool, ask func(Query) ([]found, error), take func([]found) error) error {
	passes := []askPass{askFirst, askKept}
	if show {
		passes = []askPass{askEvery}
	}
	for _, p := range passes {
		for _, q := range queries {
			if done() {
				return nil
			}
			q.pass = p
			more, err := ask(q)
			if err != nil {
				return err
			}
			if len(more) > 0 {
				if err := take(more); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// anyPassed says whether any Release passed, for a list a person chooses from.
func anyPassed(vs []mediafiles.Verdict) bool {
	return slices.ContainsFunc(vs, func(v mediafiles.Verdict) bool { return v.Passed })
}
