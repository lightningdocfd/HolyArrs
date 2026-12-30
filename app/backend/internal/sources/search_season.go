package sources

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"
	"unicode"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// showQuery is the search for one episode (daily: its air day; otherwise
// the season and episode release names use) or, with ep nil, one season.
func showQuery(ti mediafiles.Title, season int, ep *epSlot) Query {
	q := Query{Title: ti.SearchName(), TV: true, Season: season, Aliases: ti.SearchAliases()}
	q.TVDB, _ = strconv.Atoi(ti.SourceIDs["tvdb"])
	q.TVMaze, _ = strconv.Atoi(ti.SourceIDs["tvmaze"])
	q.IMDb = ti.SourceIDs["imdb"]
	q.TMDb, _ = strconv.Atoi(ti.TrustedTMDB())
	order := "aired"
	if ti.EpisodeOrder != nil {
		order = *ti.EpisodeOrder
	}
	switch {
	case ep == nil:
		q.Words = fmt.Sprintf("S%02d", season)
	case order == "daily" && ep.ref.AirDay != "":
		d, _ := time.Parse("2006-01-02", ep.ref.AirDay)
		q.Season, q.Episode = d.Year(), d.Format("01/02")
		q.Words = d.Format("2006 01 02")
	default:
		season, number := ep.ref.Named()
		q.Season, q.Episode = season, strconv.Itoa(number)
		q.Words = fmt.Sprintf("S%02dE%02d", season, number)
	}
	return q
}

// absoluteQuery is the second search for an episode in absolute order: the
// title and running number, as anime Releases are named ("Mashle 17"). It
// takes the shortest plain-letter name of the show.
func absoluteQuery(ti mediafiles.Title, ep *epSlot) (Query, bool) {
	if ti.EpisodeOrder == nil || *ti.EpisodeOrder != "absolute" {
		return Query{}, false
	}
	return runningQuery(ti, ep)
}

// runningQuery is the search for an episode by the title and running number.
func runningQuery(ti mediafiles.Title, ep *epSlot) (Query, bool) {
	if ep == nil || ep.ref.Absolute <= 0 {
		return Query{}, false
	}
	name := ""
	for _, a := range append([]string{ti.SearchName()}, ti.SearchAliases()...) {
		letters := 0
		for _, r := range a {
			if r > unicode.MaxASCII {
				letters = -1
				break
			}
			if unicode.IsLetter(r) {
				letters++
			}
		}
		if letters >= 4 && (name == "" || len(a) < len(name)) {
			name = a
		}
	}
	if name == "" {
		name = ti.Name
	}
	return Query{TV: true, Title: fmt.Sprintf("%s %02d", name, ep.ref.Absolute), running: ep.ref.Absolute}, true
}

// otherNumbers are the further searches for an episode by a number that is not
// the one q asks for: its running number, and the one an older app gave it.
func otherNumbers(q Query, ti mediafiles.Title, ep *epSlot) []Query {
	var out []Query
	if aq, ok := absoluteQuery(ti, ep); ok {
		aq.drops = q.drops
		out = append(out, aq)
	}
	if aq, ok := aliasQuery(q, ti, ep); ok {
		out = append(out, aq)
	}
	return out
}

// aliasQuery is the second search for an episode the app a show was moved from
// numbers otherwise ("S08E21", a special here): releases are mostly named by
// TheTVDB's numbers, which Sonarr searches by. An episode whose own number is
// the first of the parts there is found by its own search.
func aliasQuery(q Query, ti mediafiles.Title, ep *epSlot) (Query, bool) {
	if ep == nil || ep.ref.Alias.Episode <= 0 || ti.EpisodeOrder != nil && *ti.EpisodeOrder != "aired" {
		return Query{}, false
	}
	a := ep.ref.Alias
	if s, n := ep.ref.Named(); s == a.Season && n == a.Episode {
		return Query{}, false
	}
	q.Season, q.Episode = a.Season, strconv.Itoa(a.Episode)
	q.Words = fmt.Sprintf("S%02dE%02d", a.Season, a.Episode)
	return q, true
}

// handlesTV says whether a Source is set up for shows; no kinds means every kind.
func handlesTV(src domain.Source) bool {
	return len(src.Kinds) == 0 || slices.Contains(src.Kinds, "tv")
}

// handlesMovies says whether a Source is set up for movies; no kinds means every kind.
func handlesMovies(src domain.Source) bool {
	return len(src.Kinds) == 0 || slices.Contains(src.Kinds, "movie")
}

// movieCategories are the categories a Source uses for movies.
func movieCategories(src domain.Source) []int {
	if c := src.Categories["movie"]; len(c) > 0 {
		return c
	}
	return DefaultCategories["movie"]
}

// movieFeedCategories are the movie categories a feed read asks for: none
// for a Source not set up for movies.
func movieFeedCategories(src domain.Source) []int {
	if !handlesMovies(src) {
		return nil
	}
	return movieCategories(src)
}

// tvCategories are the categories a Source uses for shows.
func tvCategories(src domain.Source) []int {
	if c := src.Categories["tv"]; len(c) > 0 {
		return c
	}
	return DefaultCategories["tv"]
}

// HandleSeason searches one season of a show for one Version.
//
// When every kept episode of the season has aired and more than one is
// looking, the season is searched as a whole so a season pack can fill the
// looking Slots with one Download, and episodes nothing covered are then
// searched one by one.
// Otherwise each looking episode gets its own search.
//
// Params: version_id (required), by_hand, choose (false only judges and
// stores, for a person to choose from), skip_gate, bulk, alone (the most
// episodes searched one by one now; left out, all of them) and better (those
// may be episodes that look for a better copy as well).
func (s *Searcher) HandleSeason(ctx context.Context, r *jobs.Run) error {
	if r.Job.Subject == nil || r.Job.Subject.Type != "part" {
		return errors.New("search_season needs a part subject")
	}
	if s.sourcesOff(r) {
		return nil
	}
	db := s.Store.Read()
	by := jobActor(r)
	jobID := r.Job.ID
	var part mediafiles.Part
	if err := mediafiles.LoadPart(ctx, db, r.Job.Subject.ID, &part); err != nil {
		return fmt.Errorf("season %d: %w", r.Job.Subject.ID, err)
	}
	var ti mediafiles.Title
	if err := mediafiles.LoadTitle(ctx, db, part.TitleID, &ti); err != nil {
		return err
	}
	vid, _ := r.Job.Params["version_id"].(float64)
	var ver mediafiles.Version
	if err := mediafiles.LoadVersion(ctx, db, int64(vid), &ver); err != nil || ver.TitleID != ti.ID {
		return fmt.Errorf("search_season needs a version_id of the show")
	}
	hand, _ := r.Job.Params["by_hand"].(bool)
	skipGate, _ := r.Job.Params["skip_gate"].(bool)
	// kept_only means a person searched the whole show, so only kept episodes
	// count. A season or episode searched by hand counts them all.
	keptOnly, _ := r.Job.Params["kept_only"].(bool)
	anyEp := hand && !keptOnly
	show := false
	if v, ok := r.Job.Params["choose"].(bool); ok && !v {
		show = true
	}
	if !show && mediafiles.VersionLookOnly(ctx, db, ver.ID) {
		r.SetResult(map[string]any{"skipped": mediafiles.ErrLookOnly.Error(), "version_id": ver.ID})
		return nil
	}
	season := 0
	if part.Number != nil {
		season = *part.Number
	}
	words := searchWords(r)
	withWords(&ti, words)
	if !show {
		if err := s.lookPastPart(ctx, part.ID, ver.ID, by); err != nil {
			return err
		}
	}
	set, err := s.loadShow(ctx, ti, ver)
	if err != nil {
		return err
	}
	set.listing = show
	var looking, kept []*epSlot
	whole := true
	for i := range set.eps {
		e := &set.eps[i]
		if e.ref.Season != season || e.it.PartID != nil && *e.it.PartID != part.ID {
			continue
		}
		if e.kept || anyEp {
			kept = append(kept, e)
		}
		if e.sl == nil {
			continue
		}
		ok := show || slices.Contains([]mediafiles.SlotState{mediafiles.SlotWanted, mediafiles.SlotBetterWanted, mediafiles.SlotFailed, mediafiles.SlotRejected}, e.sl.State) || (hand && e.sl.State == mediafiles.SlotStalled)
		if hand && !show && e.kept && s.goneToFill(ctx, *e.sl) {
			ok = true
		}
		if ok && (e.kept || anyEp || show) {
			looking = append(looking, e)
		}
		// Episodes already in the Library do not stop the season query: a
		// pack can still fill the ones looking, the way a season search
		// elsewhere asks for the season whenever more than one is looking.
		if e.kept && !e.placeholder && !e.soon {
			whole = false
		}
	}
	result := map[string]any{"season": season, "version_id": ver.ID, "pick_rules_id": ver.PickRulesID}
	if len(looking) == 0 {
		result["skipped"] = fmt.Sprintf("nothing in season %d is looking for a copy", season)
		r.SetResult(result)
		return nil
	}
	// A show that takes season packs a few episodes at a time searches only
	// its next few wanted episodes, one by one; an episode search may take the
	// pack for them. While a pack of the season is fetched that way, its next
	// episodes come from it.
	if window := s.packWindow(ctx, ti); window > 0 && !show {
		packed, err := packFetchingItems(ctx, db, ti.ID)
		if err != nil {
			return err
		}
		var first []*epSlot
		wanted := 0
		for _, e := range looking {
			if packed[e.it.ID] {
				result["skipped"] = fmt.Sprintf("a season pack of season %d is fetched a few episodes at a time; its next episodes come from it", season)
				r.SetResult(result)
				return nil
			}
			// Failed episodes and upgrades are searched as before; the window
			// counts only the wanted ones.
			switch {
			case e.sl.State != mediafiles.SlotWanted:
				first = append(first, e)
			case wanted < window && e.kept && e.soon:
				first = append(first, e)
				wanted++
			}
		}
		if len(first) == 0 {
			first = looking
		}
		n, err := s.queueEpisodes(ctx, first, hand, skipGate, false, by)
		if err != nil {
			return err
		}
		result["episodes_queued"] = n
		r.SetResult(result)
		return nil
	}
	if !show && (!whole || len(looking) < 2) {
		now, _, err := s.aloneNow(ctx, r, looking)
		if err != nil {
			return err
		}
		n, err := s.queueEpisodes(ctx, now, hand, skipGate, false, by)
		if err != nil {
			return err
		}
		result["episodes_queued"] = n
		r.SetResult(result)
		return nil
	}
	// rest puts the Slots still searching back to looking. It also runs when the
	// search is cut off by a stop or an error, so none is left searching; a stop
	// has ended ctx, so it writes without it.
	restOf := func(eps []*epSlot, reason string) {
		if show {
			return
		}
		ctx := context.WithoutCancel(ctx)
		for _, e := range eps {
			if !set.target[e.sl.ID] {
				continue
			}
			to := s.restSlot(ctx, e.sl, e.sl.State, e.hasFile)
			_ = s.endSearch(ctx, e.sl.ID, to, reason, false, by)
		}
	}
	rest := func(reason string) { restOf(looking, reason) }
	defer rest("the season search stopped before it finished")
	targets := []int64{}
	for _, e := range looking {
		set.target[e.sl.ID] = true
		targets = append(targets, e.sl.ID)
		if !show {
			if err := mediafiles.MoveSlot(ctx, s.Store, e.sl.ID, mediafiles.SlotSearching, searchingWhy(*e.sl, "searching season "+strconv.Itoa(season)), by); err != nil {
				delete(set.target, e.sl.ID)
				continue
			}
			s.publish("slot", map[string]any{"id": e.sl.ID, "state": mediafiles.SlotSearching})
		}
	}

	sq := showQuery(ti, season, nil)
	sq.other = s.nameAsk(ctx, ti, hand)
	s.addNames(ctx, &sq, ti, ver.AudioLanguages)
	pinWords(&sq, words)
	if !show && !hand {
		sq.slots = targets
	}
	// Release names may number some episodes in other seasons (an anime part
	// TMDB keeps inside this one): those seasons are asked for too.
	var others []int
	for _, e := range looking {
		if n, _ := e.ref.Named(); n != season && !slices.Contains(others, n) {
			others = append(others, n)
		}
	}
	// ask runs every search of this season against one pass of Sources.
	ask := func(pass askPass) (asked, error) {
		var a asked
		var err error
		pq := sq
		pq.pass = pass
		a.found, a.failures, a.answered, a.skipped, a.note, err = s.askAll(ctx, r, pq, hand, true, ti, ver.ID, set.pr.Body.Tags)
		if err != nil {
			return a, err
		}
		also := func(x Query) error {
			x.pass = pass
			more, _, n, _, _, err := s.askAll(ctx, r, x, hand, true, ti, ver.ID, set.pr.Body.Tags)
			a.found, a.answered = append(a.found, more...), max(a.answered, n)
			return err
		}
		if !keptApart(a.note) {
			if err := askSaved(ti, sq, words, also); err != nil {
				return a, err
			}
		}
		if yq, ok := yearQuery(ti, sq); ok && words == "" && !keptApart(a.note) {
			if err := also(yq); err != nil {
				return a, err
			}
		}
		if !keptApart(a.note) {
			for _, nq := range seasonNameQueries(set, season) {
				if err := also(nq); err != nil {
					return a, err
				}
			}
		}
		if keptApart(a.note) && len(targets) > 0 {
			return a, nil
		}
		// By the title only, so the other names are asked once a search.
		for _, named := range others {
			oq := showQuery(ti, named, nil)
			pinWords(&oq, words)
			if err := also(oq); err != nil {
				return a, err
			}
			for _, nq := range seasonNameQueries(set, named) {
				if err := also(nq); err != nil {
					return a, err
				}
			}
		}
		return a, nil
	}
	// A search that only lists Releases for a person asks every Source.
	pass := askFirst
	if show {
		pass = askEvery
	}
	got, err := ask(pass)
	if err != nil {
		return err
	}
	if note := got.note; keptApart(note) && len(targets) > 0 {
		rest(note)
		s.touchSearched(ctx, itemIDs(looking)...)
		s.keptApartDone(ctx, r, by, ti.ID, targets[0], hand, note)
		return nil
	}
	now := time.Now().UTC()
	var all []found
	var rels []mediafiles.ReleaseFacts
	var vs []mediafiles.Verdict
	var picks []showPick
	judged := func(l []found) []mediafiles.Verdict {
		_, v, err := s.judgeShow(ctx, set, l, hand, skipGate, s.showRules(ctx))
		if err != nil {
			return nil
		}
		return v
	}
	weigh := func() error {
		var err error
		if rels, vs, err = s.judgeShow(ctx, set, all, hand, skipGate, s.showRules(ctx)); err != nil {
			return err
		}
		if !show {
			picks = s.pickShow(ctx, all, vs, now)
		}
		return nil
	}
	all = dedupe(got.found)
	s.realSeeders(ctx, all, judged)
	if err := weigh(); err != nil {
		return err
	}
	// Nothing to take: now the kept-back Sources are asked too.
	if !show && onlyWaiting(picks, vs) {
		kept, err := ask(askKept)
		if err != nil {
			return err
		}
		s.realSeeders(ctx, kept.found, judged)
		got = got.and(kept)
		if len(kept.found) > 0 {
			all = dedupe(append(all, kept.found...))
			if err := weigh(); err != nil {
				return err
			}
		}
	}
	// An episode without a file still has nothing to take, or a person's list
	// no pack: the last try, by words. Some Sources find no season pack by its
	// season number.
	if words == "" && got.answered > 0 {
		sq.try = &lastTryRun{lastTries: &s.lastTries, slotID: targets[0], now: now, list: show,
			all: hand || show || slices.ContainsFunc(looking, func(e *epSlot) bool { return needsAnother(e.sl.State) })}
		done := func() bool {
			if show {
				return slices.ContainsFunc(vs, func(v mediafiles.Verdict) bool { return v.Passed && len(v.SlotIDs) > 1 })
			}
			return s.autoOff(ctx) && anyPassed(vs) || !slices.ContainsFunc(looking, func(e *epSlot) bool {
				return !e.hasFile && !slices.ContainsFunc(picks, func(p showPick) bool { return limitWhy(vs[p.idx]) == "" && slices.Contains(p.slots, e.sl.ID) })
			})
		}
		ask := func(x Query) ([]found, error) {
			if x.pass == askKept && !onlyWaiting(picks, vs) {
				return nil, nil // something can be taken: the kept-back Sources are spared
			}
			more, _, _, _, _, err := s.askAll(ctx, r, x, hand, true, ti, ver.ID, set.pr.Body.Tags)
			return more, err
		}
		take := func(more []found) error {
			s.realSeeders(ctx, more, judged)
			all = dedupe(append(all, more...))
			return weigh()
		}
		queries := lastTryQueries(ctx, ti, sq, nil)
		for _, named := range others {
			oq := showQuery(ti, named, nil)
			oq.byName, oq.try = true, sq.try
			queries = append(queries, oq)
		}
		if err := lastTry(queries, show, done, ask, take); err != nil {
			return err
		}
	}
	answered, note := got.answered, got.note
	if reason, data, ok, failed := noAnswer(got.failures, answered, got.skipped); ok && len(picks) == 0 {
		rest(reason)
		return s.endNoAnswer(ctx, r, by, ti.ID, targets[0], reason, noted(data, note), got.skipped, failed, hand || show, itemIDs(looking)...)
	}
	foundBy := "auto_search"
	if hand {
		foundBy = "hand_search"
	}
	ids, err := s.storeAll(ctx, by, &jobID, foundBy, targets[0], all, rels, vs, show)
	if err != nil {
		return err
	}
	_ = s.Store.Write(ctx, func(tx *sql.Tx) error {
		for _, e := range looking {
			if err := mediafiles.TouchItemSearchedTx(tx, e.it.ID, now); err != nil {
				return err
			}
		}
		return nil
	})
	refused := 0
	for _, v := range vs {
		if v.Outcome == "refused" {
			refused++
		}
	}
	result["releases"], result["refused"], result["sources_answered"] = len(all), refused, answered
	s.publish("releases", map[string]any{"slot_id": targets[0], "count": len(all)})
	if show {
		result["shown"] = true
		r.SetResult(result)
		return nil
	}
	chosen, held, took, picks := s.settlePicks(ctx, by, &jobID, set.ti.ID, set.labels(), all, vs, ids, picks, "Season search", note, s.OnChosen)
	if chosen > 0 {
		for _, pk := range picks {
			if took[pk.slots[0]] && !pk.held {
				result["chosen_release_id"] = ids[pk.idx]
				break
			}
		}
	} else if held > 0 {
		for _, pk := range picks {
			if took[pk.slots[0]] && pk.held {
				result["held_release_id"] = ids[pk.idx]
				break
			}
		}
	}
	result["chosen"], result["held"] = chosen, held
	var left []*epSlot
	for _, e := range looking {
		// An episode another search took meanwhile is not searched on its own.
		if set.target[e.sl.ID] && !took[e.sl.ID] && slices.Contains(pickStates, s.slotState(ctx, e.sl.ID)) {
			left = append(left, e)
		}
	}
	if len(left) > 0 {
		reason := fmt.Sprintf("the season search found nothing for it (%d found, %d refused); searching the episode on its own", len(all), refused)
		// An episode a Release was found for, held back only by automatic
		// downloads being off, is not searched again on its own.
		if s.autoOff(ctx) {
			listed := map[int64]bool{}
			for _, v := range vs {
				if v.Passed {
					for _, id := range v.SlotIDs {
						listed[id] = true
					}
				}
			}
			if slices.ContainsFunc(left, func(e *epSlot) bool { return listed[e.sl.ID] }) {
				reason = autoOffWhy
				left = slices.DeleteFunc(left, func(e *epSlot) bool { return listed[e.sl.ID] })
			}
		}
		now, later, err := s.aloneNow(ctx, r, left)
		if err != nil {
			return err
		}
		restOf(later, fmt.Sprintf("no Release passed the Pick rules (%d found, %d refused)", len(all), refused))
		rest(reason)
		n, err := s.queueEpisodes(ctx, now, hand, skipGate, !hand, by)
		if err != nil {
			return err
		}
		result["episodes_queued"] = n
	}
	if chosen+held == 0 {
		line := fmt.Sprintf("Season %d: no Release passed the Pick rules (%d found, %d refused)", season, len(all), refused)
		if b := blockedWhy(vs); b == autoOffWhy {
			line = fmt.Sprintf("Season %d: %s", season, b)
		}
		s.addEvent(ctx, by, &jobID, ti.ID, targets[0], EventSearchDone, line, noted(map[string]any{"found": len(all)}, note))
	}
	r.SetResult(result)
	return nil
}

func (s *Searcher) slotState(ctx context.Context, id int64) mediafiles.SlotState {
	st, _ := mediafiles.SlotStateOf(ctx, s.Store.Read(), id)
	return mediafiles.SlotState(st)
}

// queueEpisodes queues an episode search for each Slot. With behind, they
// wait for new requests and grabs: the fallback after an empty season search.
func (s *Searcher) queueEpisodes(ctx context.Context, eps []*epSlot, hand, skipGate, behind bool, by domain.Actor) (int, error) {
	if s.Queue == nil {
		return 0, errors.New("searching episodes needs the job queue")
	}
	n := 0
	start := time.Now().UTC()
	for _, e := range eps {
		// The season search has put a failed or turned down Slot back to wanted.
		if needsAnother(e.sl.State) {
			s.lastTries.forget(e.sl.ID)
		}
		params := map[string]any{}
		key := "search_slot:" + strconv.FormatInt(e.sl.ID, 10)
		if hand {
			params["by_hand"] = true
			key = "hand_search_slot:" + strconv.FormatInt(e.sl.ID, 10)
		}
		if skipGate {
			params["skip_gate"] = true
		}
		enqueue := s.Queue.EnqueueAt
		if behind {
			enqueue = s.Queue.EnqueueIdleAt
		}
		_, created, err := enqueue(ctx, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: e.sl.ID}, params, key, by, start.Add(time.Duration(n)*bulkStagger))
		if err != nil {
			return n, err
		}
		if created {
			n++
		}
	}
	return n, nil
}

// yearQuery is the extra search for a show whose name is one short word
// ("You"): name-only Sources answer "You S01" with every show that has "you"
// in its name, so the show is also asked for with its year ("You 2018 S01"):
// releases of such shows often carry the year to stand apart. Ids
// are left out: a Source that takes them has already found the show.
func yearQuery(ti mediafiles.Title, q Query) (Query, bool) {
	words := splitWords(ti.Name)
	if ti.Year == nil || *ti.Year <= 0 || len(words) != 1 || len([]rune(words[0])) > 4 {
		return Query{}, false
	}
	q.Title = ti.Name + " " + strconv.Itoa(*ti.Year)
	q.Aliases, q.other = nil, nameAsk{}
	q.IMDb, q.TMDb, q.TVDB, q.TVMaze = "", 0, 0, 0
	return q, true
}

// itemIDs lists the episode Items of eps.
func itemIDs(eps []*epSlot) []int64 {
	out := make([]int64, len(eps))
	for i, e := range eps {
		out[i] = e.it.ID
	}
	return out
}
