package sources

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
)

const (
	// Settings in the what_to_pick group that steer the searches.
	SettingMissingCount = "missing_search_count"
	// SettingMissingBetter makes the scheduled search look for better copies too.
	SettingMissingBetter = "missing_search_better"
	// SettingRespectsGate makes bulk searches skip Slots that are not out yet.
	SettingRespectsGate = "bulk_search_respects_gate"
	// SettingBulkCap is the most Slots one bulk search asked by a person queues.
	SettingBulkCap = "bulk_search_cap"
	// defaultBulkCap is used when SettingBulkCap is unset or not a positive number.
	defaultBulkCap = 500
	// bulkStagger is the private name for BulkStagger.
	bulkStagger = BulkStagger

	// BulkStagger is the gap between the searches one bulk search queues, so Sources are not asked all at once.
	BulkStagger = 2 * time.Second

	// SettingArtistSearchCap is the most album searches one artist search queues. The rest wait for the next request or the nightly search.
	SettingArtistSearchCap = "artist_search_cap"

	// Releases posted well before their movie, episode or album came out, or far too small for what they hold, are refused. Both checks are on unless set to "false".
	SettingRefuseEarly = "refuse_early_releases"
	SettingEarlyGrace  = "early_release_grace_hours"
	SettingRefuseTiny  = "refuse_tiny_releases"

	// SettingHoldUnknown holds a Release of unknown size or date for a person to choose in automatic searches. Off by default, so such a Release only gets a warning.
	SettingHoldUnknown = "hold_unknown_releases"

	// SettingEpisodeMinutes is the length used for an episode of unknown length by the fake-size floor.
	SettingEpisodeMinutes = "episode_default_minutes"

	// SettingImportFloors turns the fixed least sizes at import off when set to "false".
	SettingImportFloors = "import_size_floors"

	// SettingFailedNothingPasses is what happens when a download fails, the
	// search after it finds no other Release that passes and no copy is in
	// place: "ask" (the default, also when unset) puts the Slot in Needs a
	// decision; "wait" puts it back to wanted, so the feed check and the
	// nightly search keep looking. It is shown on Settings > Downloaders.
	SettingFailedNothingPasses = "failed_nothing_passes"
	// Defaults and limits for the settings above.
	DefaultEpisodeMinutes  = 20
	DefaultEarlyGrace      = 24
	DefaultArtistSearchCap = 200
	defaultMissingCount    = 20
	maxMissingCount        = 500
	searchSettingsGroup    = "what_to_pick"
	// searchMissingByPerson marks a missing search started by a person.
	searchMissingByPerson = "by_person"
)

// lookingStates are the Slot states a feed check picks for: missing, a better copy wanted, or holding a Release that something better may beat.
var lookingStates = []mediafiles.SlotState{mediafiles.SlotWanted, mediafiles.SlotBetterWanted, mediafiles.SlotHeld}

// askCatchUpPerRun is the most approved-ask titles one missing search catches up, since each is searched in full. A variable so tests can change it.
var askCatchUpPerRun = 3

// Register adds the search Job handlers to a queue.
func (s *Searcher) Register(q *jobs.Queue) {
	q.Handle(jobs.KindSearchSlot, s.Handle)
	q.Handle(jobs.KindFeedCheck, s.HandleFeed)
	q.Handle(jobs.KindGrabHeld, s.HandleGrabHeld)
	q.Handle(jobs.KindSearchMissing, s.HandleSearchMissing)
	q.Handle(jobs.KindSearchSeason, s.HandleSeason)
	q.Handle(jobs.KindSearchAlbum, s.HandleAlbum)
	q.Handle(jobs.KindReleaseCheck, s.HandleCheck)
}

// HandleFeed reads the newest Releases of every feed Source, matches them to Titles whose Slots want one, judges them per Slot, and chooses or holds the best.
// A feed Release is looked at once: a name already stored by the feed check, or still waiting as judged, is skipped. Names stored and settled by other searches, and feed Releases refused before, are looked at again.
// Held Releases whose wait is over are chosen at the end.
func (s *Searcher) HandleFeed(ctx context.Context, r *jobs.Run) error {
	if s.sourcesOff(r) {
		return nil
	}
	by := jobActor(r)
	jobID := r.Job.ID
	now := time.Now().UTC()
	db := s.Store.Read()
	srcs, err := database.Select[domain.Source](ctx, db, "sources",
		"(state = 'enabled' OR (state = 'paused' AND paused_until <= ?)) ORDER BY priority, id", database.FormatTime(now))
	if err != nil {
		return err
	}
	var all []found
	var failures []string
	read := 0
	drops := newFeedDrops()
	var showsWanted, musicWanted bool
	musicWanted = mediafiles.KindWanted(ctx, db, "artist")
	showsWanted = mediafiles.KindWanted(ctx, db, "show")
	prepared, _ := r.TakePrepared().(*feedPrepared)
	if prepared != nil && (prepared.fingerprint != feedSourceFingerprint(srcs) || prepared.showsWanted != showsWanted || prepared.musicWanted != musicWanted) {
		prepared = nil
	}
	if prepared != nil {
		for _, answer := range prepared.answers {
			src := answer.src
			if !src.UseFor.Feed {
				continue
			}
			if answer.observed {
				Record(context.Background(), s.Store, src.ID, "feed", answer.callTook, answer.callErr)
			}
			if answer.err != nil {
				failures = append(failures, src.Name+": "+answer.err.Error())
				s.pause(ctx, src, answer.err)
				continue
			}
			read++
			s.recovered(ctx, src)
			for _, it := range answer.items {
				seen, refused, err := releaseSeen(ctx, db, src.ID, it.Title)
				if err != nil {
					return err
				}
				if !seen {
					all = append(all, found{src: src, item: it, keys: answer.keys, relID: refused})
				} else {
					drops.add(src, it.Title, dropSeen)
				}
			}
		}
	} else {
		for i, src := range srcs {
			if !src.UseFor.Feed {
				continue
			}
			_ = r.Progress(ctx, float64(i)/float64(len(srcs)+1), "reading "+src.Name)
			if s.onAsk != nil {
				s.onAsk(src.Name)
			}
			cl, err := s.client(ctx, src)
			var items []Item
			if err == nil {
				cats := movieFeedCategories(src)
				if handlesTV(src) && showsWanted {

					// One feed read serves movies and shows.
					cats = append(slices.Clone(cats), tvCategories(src)...)
				}
				if handlesMusic(src) && musicWanted {

					// The same read serves albums too.
					cats = append(slices.Clone(cats), musicCategories(src)...)
				}
				items, err = cl.Feed(ctx, cats)
			}
			if err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				failures = append(failures, src.Name+": "+err.Error())
				s.pause(ctx, src, err)
				continue
			}
			read++
			s.recovered(ctx, src)
			for _, it := range items {
				seen, refused, err := releaseSeen(ctx, db, src.ID, it.Title)
				if err != nil {
					return err
				}
				if !seen {
					all = append(all, found{src: src, item: it, keys: secretValues(cl.cfg), relID: refused})
				} else {
					drops.add(src, it.Title, dropSeen)
				}
			}
		}
	}
	s.retryResting(ctx, srcs)
	all = dedupeEach(all, func(f found) { drops.add(f.src, f.item.Title, dropSame) })
	// Nothing to match: skip loading Slots, which at library scale costs one record per episode or track.
	if len(all) == 0 {

		grabbed, err := s.grabHeld(ctx, by, &jobID, now)
		if err != nil {
			return err
		}
		result := map[string]any{"sources_read": read, "releases_new": 0, "releases_stored": 0, "chosen": 0, "held": 0, "held_chosen": grabbed}
		drops.into(result)
		if len(failures) > 0 {
			result["failures"] = failures
		}
		r.SetResult(result)
		if read > 0 || len(failures) > 0 {
			summary := fmt.Sprintf("Feed check: %d Sources read, 0 new Releases, %d chosen, 0 held", read, grabbed)
			s.addEvent(ctx, by, &jobID, 0, 0, EventFeedChecked, summary, result)
		}
		if read == 0 && len(failures) > 0 {
			return fmt.Errorf("no feed Source answered: %s", strings.Join(failures, "; "))
		}
		return nil
	}

	chosen, held, stored, err := s.feedFound(ctx, by, &jobID, all, drops, now)
	if err != nil {
		return err
	}
	grabbed, err := s.grabHeld(ctx, by, &jobID, now)
	if err != nil {
		return err
	}
	result := map[string]any{"sources_read": read, "releases_new": len(all), "releases_stored": stored, "chosen": chosen, "held": held, "held_chosen": grabbed}
	drops.into(result)
	if len(failures) > 0 {
		result["failures"] = failures
	}
	r.SetResult(result)
	if read > 0 || len(failures) > 0 {
		summary := fmt.Sprintf("Feed check: %d Sources read, %d new Releases, %d chosen, %d held", read, len(all), chosen+grabbed, held)
		s.addEvent(ctx, by, &jobID, 0, 0, EventFeedChecked, summary, result)
	}
	if read == 0 && len(failures) > 0 {
		return fmt.Errorf("no feed Source answered: %s", strings.Join(failures, "; "))
	}
	return nil
}

// ProbeGrabHeld reports whether the scheduled held-Release Job can change a Slot. It only runs the due check that grabHeld uses, and finds nothing while the Sources part is off.
func (s *Searcher) ProbeGrabHeld(ctx context.Context, now time.Time) (bool, any, error) {
	if !s.on() {
		return false, nil, nil
	}
	due, err := mediafiles.HeldSlotDue(ctx, s.Store.Read(), now.UTC())
	return due, nil, err
}

// HandleGrabHeld chooses every Held Release whose wait is over.
func (s *Searcher) HandleGrabHeld(ctx context.Context, r *jobs.Run) error {
	if s.sourcesOff(r) {
		return nil
	}
	jobID := r.Job.ID
	n, err := s.grabHeld(ctx, jobActor(r), &jobID, time.Now().UTC())
	if err != nil {
		return err
	}
	r.SetResult(map[string]any{"chosen": n})
	return nil
}

// HandleSearchMissing queues a search for Slots still looking, least recently searched first.
// The scheduled run takes up to missing_search_count wanted Slots, plus better_wanted ones when missing_search_better is on. A person can pass which ("missing" or "better") to search the whole list up to bulk_search_cap. Slots not out yet are skipped while bulk_search_respects_gate is on.
func (s *Searcher) HandleSearchMissing(ctx context.Context, r *jobs.Run) error {
	if s.sourcesOff(r) {
		return nil
	}
	db := s.Store.Read()
	if s.Queue == nil {
		return fmt.Errorf("search_missing needs the job queue")
	}
	states := []string{string(mediafiles.SlotWanted)}
	limit := defaultMissingCount
	if n, err := strconv.Atoi(Setting(ctx, db, SettingMissingCount)); err == nil && n >= 0 {
		limit = min(n, maxMissingCount)
	}
	if Setting(ctx, db, SettingMissingBetter) == "true" {
		states = append(states, string(mediafiles.SlotBetterWanted))
	}
	if w, _ := r.Job.Params["which"].(string); w != "" {

		limit = defaultBulkCap
		if n, err := strconv.Atoi(Setting(ctx, db, SettingBulkCap)); err == nil && n > 0 {
			limit = n
		}
		switch w {
		case "missing":
			states = []string{string(mediafiles.SlotWanted)}
		case "better":
			states = []string{string(mediafiles.SlotBetterWanted)}
		default:
			return fmt.Errorf("which must be missing or better")
		}
	}

	// title_id keeps the search to one Title and all it still wants, as an approved request for a show or artist asks.
	titleID, _ := r.Job.Params["title_id"].(float64)
	if titleID > 0 {
		limit = maxMissingCount
	}
	skipGate := Setting(ctx, db, SettingRespectsGate) == "false"
	if skipGate && states[0] == string(mediafiles.SlotWanted) {
		states = append(states, string(mediafiles.SlotNotOutYet))
	}

	// A person may keep a bulk search to one kind (movie, show or artist).
	only, _ := r.Job.Params["kind"].(string)

	// The shows and music switches apply to nightly and bulk searches. A search kept to one Title always covers its shows and music.
	filter := missingFilter{States: states, Only: only, TitleID: int64(titleID)}
	shows := titleID > 0 || Setting(ctx, db, SettingMissingShows) != "false"
	music := titleID > 0 || Setting(ctx, db, SettingMissingMusic) != "false"

	// Approved requests go first. A Title with an approved ask and something never searched gets the one-title search that approval starts, oldest approval first, whatever the cap. The same Job is used so the two never run twice.
	// It is skipped while approval's own scan and search are still to run, and after a one-title search was queued since the approval. Then the Title rejoins the oldest-searched-first turn below. Without this, an ask approved behind a large never-searched Library would wait for months.
	// Like approval, it covers shows and music whatever the nightly switches, unless "Search when approved" is off.
	asked := 0
	var askTitles []string
	var startAfter time.Time
	if titleID == 0 && states[0] == string(mediafiles.SlotWanted) && limit > 0 {
		approveOn := database.SettingOr(ctx, db, "this_app", "ask_search_on_approve", "") != "false"

		// The approved asks are few. The jobs table only grows, so it is read once for the last one-title search of each Title, and through its state index for what is still to run.
		tids, err := approvedAskTitles(ctx, db, filter, approveOn || Setting(ctx, db, SettingMissingShows) != "false",
			approveOn || Setting(ctx, db, SettingMissingMusic) != "false", min(limit, askCatchUpPerRun))
		if err != nil {
			return err
		}

		// Each Title's searches are spread bulkStagger apart from when its Job starts. The next Title starts after the last of them (its Slots are the most it can queue), so Titles do not ask the Sources together. The per-run cap keeps this wait short.
		at := time.Now().UTC()
		for _, a := range tids {
			if _, _, err := s.Queue.EnqueueAt(ctx, jobs.KindSearchMissing, &domain.Subject{Type: "title", ID: a.id},
				map[string]any{"title_id": a.id}, "search_wanted:"+strconv.FormatInt(a.id, 10), jobActor(r), at); err != nil {
				return err
			}
			at = at.Add(time.Duration(min(a.slots, maxMissingCount)) * bulkStagger)
			asked++
			askTitles = append(askTitles, strconv.FormatInt(a.id, 10))
		}
		startAfter = at
	}
	list, err := missingSlots(ctx, db, filter, shows, music, askTitles, limit)
	if err != nil {
		return err
	}
	ids := make([]int64, 0, len(list))
	for _, f := range list {
		ids = append(ids, f.id)
	}

	// Episodes of one season in one Version are searched together as a season when there are several. A single one gets an episode search.
	type seasonKey struct{ part, ver int64 }
	perSeason := map[seasonKey]int{}
	for _, f := range list {
		if f.kind == "show" && f.part > 0 {
			perSeason[seasonKey{f.part, f.ver}]++
		}
	}
	queued, seasons, albums := 0, 0, 0
	start := time.Now().UTC()
	if startAfter.After(start) {
		start = startAfter
	}
	seen := map[seasonKey]bool{}
	for _, f := range list {
		params := map[string]any{"bulk": true}
		if skipGate {
			params["skip_gate"] = true
		}
		kind, subject, key := jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.id}, "search_slot:"+strconv.FormatInt(f.id, 10)
		if k := (seasonKey{f.part, f.ver}); f.kind == "show" && perSeason[k] > 1 {
			if seen[k] {
				continue
			}
			seen[k] = true
			params["version_id"] = f.ver
			kind, subject = jobs.KindSearchSeason, &domain.Subject{Type: "part", ID: f.part}
			key = fmt.Sprintf("search_season:%d:%d", f.part, f.ver)
		}
		// Tracks are always searched as their album.
		if k := (seasonKey{f.part, f.ver}); f.kind == "artist" && f.part > 0 {

			if seen[k] {
				continue
			}
			seen[k] = true
			params["version_id"] = f.ver
			kind, subject = jobs.KindSearchAlbum, &domain.Subject{Type: "part", ID: f.part}
			key = fmt.Sprintf("search_album:%d:%d", f.part, f.ver)
		}

		// Spread the searches so Sources are not asked all at once. The time goes in with the Job, so no worker starts it early.
		if _, created, err := s.Queue.EnqueueAt(ctx, kind, subject, params, key, jobActor(r), start.Add(time.Duration(queued)*bulkStagger)); err != nil {
			return err
		} else if created {
			queued++
			if kind == jobs.KindSearchSeason {
				seasons++
			}
			if kind == jobs.KindSearchAlbum {
				albums++
			}
		}
	}
	r.SetResult(map[string]any{"slots": len(ids), "queued": queued, "seasons": seasons, "albums": albums, "asks": asked})
	return nil
}

// Setting reads one what_to_pick setting and returns "" when unset.
func Setting(ctx context.Context, db *sql.DB, key string) string {
	return database.SettingOr(ctx, db, searchSettingsGroup, key, "")
}

// Checks reads the early-release and fake-size settings that judging needs.
func Checks(ctx context.Context, db *sql.DB) mediafiles.Checks {
	grace := DefaultEarlyGrace
	if n, err := strconv.Atoi(Setting(ctx, db, SettingEarlyGrace)); err == nil && n >= 0 && n <= 720 {
		grace = n
	}
	minutes := DefaultEpisodeMinutes
	if n, err := strconv.Atoi(Setting(ctx, db, SettingEpisodeMinutes)); err == nil && n >= 1 && n <= 240 {
		minutes = n
	}
	return mediafiles.Checks{Early: Setting(ctx, db, SettingRefuseEarly) != "false", Grace: time.Duration(grace) * time.Hour,
		Tiny: Setting(ctx, db, SettingRefuseTiny) != "false", HoldUnknown: Setting(ctx, db, SettingHoldUnknown) == "true",
		EpisodeMinutes: minutes}
}

// wantedTitleRefs lists one small record per active Title that still has a Slot looking, so a feed can be matched without loading every Slot. A Title's record takes a Release when any of its copies would; copies says, by Version, how each copy picks its Sources.
func (s *Searcher) wantedTitleRefs(ctx context.Context) ([]mediafiles.TitleRef, map[int64]copySources, error) {
	if onTitlesRead != nil {
		onTitlesRead("wanted")
	}
	titles, err := mediafiles.TitlesLooking(ctx, s.Store.Read(), lookingStateNames())
	if err != nil {
		return nil, nil, err
	}
	ruleTags, err := mediafiles.LookingRuleTags(ctx, s.Store.Read(), lookingStateNames())
	if err != nil {
		return nil, nil, err
	}
	srcs, err := database.Select[domain.Source](ctx, s.Store.Read(), "sources", anyState)
	if err != nil {
		return nil, nil, err
	}
	folder, err := mediafiles.FolderSourceTags(ctx, s.Store.Read(), 0)
	if err != nil {
		return nil, nil, err
	}
	kinds := map[string][][]string{}
	for _, kind := range []string{"movie", "show", "artist"} {
		kinds[kind] = kindTags(srcs, kind)
	}
	copies := map[int64]copySources{}
	refs := titleRefs(titles)
	s.withSeasonNames(ctx, refs)
	for i := range refs {
		refs[i].RuleTags = ruleTags[refs[i].ID]
		kind := titles[i].Kind
		if kind != "show" && kind != "artist" {
			kind = "movie"
		}
		all := len(folder[refs[i].ID]) > 0
		for version, tags := range folder[refs[i].ID] {
			cp := copyOf(titles[i].Tags, tags, kinds[kind])
			copies[version] = cp
			all = all && cp.only
			// The folder's own tags are added one by one, so none falls off a title that carries as many as it may.
			for _, tag := range mediafiles.CleanTags(tags) {
				if !slices.Contains(refs[i].Tags, tag) {
					refs[i].Tags = append(slices.Clone(refs[i].Tags), tag)
				}
			}
		}
		refs[i].TagsOnly = all
	}
	return refs, copies, nil
}

// onTitlesRead is a test hook told each time the Titles are read for
// matching: "wanted" for the looking ones, "active" for every active one.
var onTitlesRead func(what string)

// dropUnmatched records the Releases that matched no looking Title. Those
// naming a Title in the Library with nothing wanted are told apart from
// names the Library does not have, so a missed episode can be traced.
func (s *Searcher) dropUnmatched(ctx context.Context, fs []found, drops *feedDrops) error {
	if len(fs) == 0 {
		return nil
	}
	if onTitlesRead != nil {
		onTitlesRead("active")
	}
	titles, err := database.Select[mediafiles.Title](ctx, s.Store.Read(), "titles", "state = 'active'")
	if err != nil {
		return err
	}
	refs := titleRefs(titles)
	s.withSeasonNames(ctx, refs)
	hasShow := slices.ContainsFunc(refs, func(r mediafiles.TitleRef) bool { return r.Kind == "show" })
	hasArtist := slices.ContainsFunc(refs, func(r mediafiles.TitleRef) bool { return r.Kind == "artist" })
	for _, f := range fs {
		why := dropNoTitle
		if matchFeedItem(f.item, refs, hasShow, hasArtist).Title != nil {
			why = dropTitleNotLooking
		}
		drops.add(f.src, f.item.Title, why)
	}
	return nil
}

// storedFound turns a held Release back into a candidate. Its link is already stored without keys.
func (s *Searcher) storedFound(ctx context.Context, id int64) (found, bool) {
	var rel domain.Release
	if err := database.Get(ctx, s.Store.Read(), "releases", id, &rel); err != nil || rel.State != "held" {
		return found{}, false
	}
	var src domain.Source
	if err := database.Get(ctx, s.Store.Read(), "sources", rel.SourceID, &src); err != nil {
		return found{}, false
	}
	it := Item{Title: rel.Name, Link: rel.LinkRef, Size: rel.Size, Protocol: rel.Protocol, Seeders: rel.Seeders, Peers: rel.Peers}
	if rel.PublishedAt != nil {
		it.Published = *rel.PublishedAt
	}
	if rel.InfoHash != nil {
		it.InfoHash = *rel.InfoHash
	}
	it.Languages = storedSourceLanguages(rel.Parsed)
	return found{src: src, item: it, relID: rel.ID, byID: matchedByID(rel)}, true
}

// movieOut returns a movie's first known release day: cinema, digital or disc.
func movieOut(t mediafiles.Title) *time.Time {
	var first *time.Time
	for _, d := range []*time.Time{t.CinemaDate, t.DigitalDate, t.PhysicalDate} {
		if d != nil && (first == nil || d.Before(*first)) {
			first = d
		}
	}
	return first
}

// lookingStateNames is lookingStates as the strings the store compares with.
func lookingStateNames() [3]string {
	return [3]string{string(lookingStates[0]), string(lookingStates[1]), string(lookingStates[2])}
}

// retryResting tries each paused Source the feed does not read once its
// wait is over, so one that failed while the network was still starting
// goes back to working on its own instead of waiting for a search.
func (s *Searcher) retryResting(ctx context.Context, srcs []domain.Source) {
	for _, src := range srcs {
		if !restingOffFeed(src) {
			continue
		}
		err := s.tryAgain(ctx, src)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			s.pause(ctx, src, err)
			continue
		}
		s.recovered(ctx, src)
	}
}

// RetryStartup tries every failing Source, feed or not, whose wait is over,
// while HolyArrs has only just started: the next feed check is too far off
// for a VPN that came up a few minutes late. A Source still down waits again
// without another line in History. It runs a little past startupGrace, so a
// last failure inside it gets its one retry.
func (s *Searcher) RetryStartup(ctx context.Context) error {
	if !s.on() || time.Since(startedAt) > startupGrace+2*time.Minute {
		return nil
	}
	srcs, err := database.Select[domain.Source](ctx, s.Store.Read(), "sources",
		"(state = 'enabled' OR (state = 'paused' AND paused_until <= ?)) ORDER BY priority, id", database.FormatTime(time.Now().UTC()))
	if err != nil {
		return err
	}
	var wg sync.WaitGroup
	for _, src := range srcs {
		// Only one that could not be reached: asking again each minute after a
		// refused sign-in or a block could get the account locked.
		if !resting(src) || src.State == "paused" && (src.PauseReason == nil || *src.PauseReason != KindDown) {
			continue
		}
		wg.Add(1)
		// Side by side, so one that times out does not hold up the rest.
		go func() {
			defer wg.Done()
			jobs.Guard("startup retry", func() {
				err := s.tryAgain(ctx, src)
				switch {
				case ctx.Err() != nil:
				case err != nil:
					s.pauseQuietly(ctx, src, err)
				default:
					s.recovered(ctx, src)
				}
			})
		}()
	}
	wg.Wait()
	return nil
}

// tryAgain asks a Source whether it answers.
func (s *Searcher) tryAgain(ctx context.Context, src domain.Source) error {
	cl, err := s.client(ctx, src)
	if err == nil {
		_, err = cl.Test(ctx) // the client records the call for the Source's stats
	}
	return err
}

// resting is a Source that shows a failure: a paused one (callers only load
// those whose wait is over) or an enabled one whose last test failed, as when
// the network was still starting.
func resting(src domain.Source) bool {
	return src.State == "paused" || src.State == "enabled" && src.Extra[extraTestFailed] != ""
}

// restingOffFeed is a resting Source the feed check does not read.
func restingOffFeed(src domain.Source) bool {
	return !src.UseFor.Feed && resting(src)
}

// carriesFailure says a Source still shows an old failure that one good call
// clears: a failure count, a block note or a failed test.
func carriesFailure(src domain.Source) bool {
	for _, k := range []string{"failures", "block", extraTestFailed} {
		if _, ok := src.Extra[k]; ok {
			return true
		}
	}
	return false
}
