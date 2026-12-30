package sources

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
)

const (
	// Event kinds the search code writes to the event log.
	EventReleaseChosen     = "release_chosen"
	EventReleaseHeld       = "release_held"
	EventSearchDone        = "search_done"
	EventSearchFailed      = "search_failed"
	EventChosenByHand      = "release_chosen_by_hand"
	EventReleaseTurnedDown = "release_turned_down"
	EventHeldRemoved       = "held_removed"
	EventTurnedDownCleared = "turned_down_removed"
	EventFeedChecked       = "feed_checked"
)

// beforeSettle is a test hook called just before a Slot is settled, so a test can make a second pick race this one.
var beforeSettle func(slotID int64)

// pickStates are the Slot states a search may pick from. Anything else means another pick got there first.
var pickStates = []mediafiles.SlotState{mediafiles.SlotSearching, mediafiles.SlotWanted, mediafiles.SlotBetterWanted, mediafiles.SlotHeld}

// slotCtx is a Slot with the Version, Item, Title and pick rules it is judged against, and the copy it holds now.
type slotCtx struct {
	sl      mediafiles.Slot
	ver     mediafiles.Version
	it      mediafiles.Item
	ti      mediafiles.Title
	pr      mediafiles.PickRules
	cur     *mediafiles.Current
	hasFile bool
	// copyEdition is the cut of the copy in place ("": none), read even when its name gives no step.
	copyEdition string
	// listing is a search that only lists Releases for a person to pick from.
	listing bool
	// searched: the Releases came from a search for this Title, not a feed.
	searched bool
	// from is how the Slot's copy picks its Sources; a feed sets it.
	from copySources
	// films are the films looked up while judging, kept for a whole search or feed check.
	films map[string]filmLookup
	// note is what a feed pick for the Slot says about the Sources it was matched from.
	note string
}

// loadSlot reads one Slot with everything judging needs.
func (s *Searcher) loadSlot(ctx context.Context, slotID int64) (slotCtx, error) {
	db := s.Store.Read()
	var c slotCtx
	if err := mediafiles.LoadSlot(ctx, db, slotID, &c.sl); err != nil {
		return c, fmt.Errorf("slot %d: %w", slotID, err)
	}
	if err := mediafiles.LoadVersion(ctx, db, c.sl.VersionID, &c.ver); err != nil {
		return c, err
	}
	if err := mediafiles.LoadItem(ctx, db, c.sl.ItemID, &c.it); err != nil {
		return c, err
	}
	if err := mediafiles.LoadTitle(ctx, db, c.it.TitleID, &c.ti); err != nil {
		return c, err
	}
	if err := mediafiles.LoadPickRules(ctx, db, c.ver.PickRulesID, &c.pr); err != nil {
		return c, err
	}

	c.cur, c.hasFile = currentOfFile(ctx, db, c.ti, c.sl, c.pr)
	c.copyEdition = copyEditionOf(ctx, db, c.cur, c.hasFile, c.sl)
	return c, nil
}

// ref describes the Slot's Title for matching release names.
func (c slotCtx) ref() mediafiles.TitleRef {
	ref := mediafiles.TitleRef{ID: c.ti.ID, Name: c.ti.SearchName(), Aliases: c.ti.SearchAliases()}
	if c.ti.Year != nil {
		ref.Year = *c.ti.Year
	}
	if c.ti.OriginalLanguage != nil {
		ref.OriginalLanguage = *c.ti.OriginalLanguage
	}
	if c.it.Runtime != nil {
		ref.Runtime = *c.it.Runtime
	}
	return ref
}

// dedupe drops repeats of one Release: the same info hash, the same item of one Source, or the same
// name and protocol from two Sources when the later copy has no hash.
func dedupe(all []found) []found { return dedupeEach(all, nil) }

// dedupeEach is dedupe that tells dropped about each repeat it leaves out.
// Different torrents can share a name, so a name alone never merges two results that each carry a hash
// or two items of one Source. Results with a hash are judged first, so the order of results never hides one.
// The protocol is part of the name: a Usenet post is never a copy of a torrent of the same name, and
// Usenet results carry no hash, so without it every post a tracker also lists would be dropped.
func dedupeEach(all []found, dropped func(found)) []found {
	seen := map[string]bool{}
	names := map[string]int64{} // protocol and name -> Source of the first copy kept; -1 once two Sources kept it
	drop := make([]bool, len(all))
	kept := map[string]int{} // hash key -> index in all of the listing kept
	nameOf := func(f found) string {
		return f.item.Protocol + "\x00" + strings.ToLower(strings.TrimSpace(f.item.Title))
	}
	itemOf := func(f found) string {
		id := strings.TrimSpace(f.item.GUID)
		if id == "" {
			id = strings.TrimSpace(f.item.Link)
		}
		if id == "" {
			id = "n:" + nameOf(f)
		}
		return "i:" + strconv.FormatInt(f.src.ID, 10) + ":" + id
	}
	keep := func(f found) {
		n := nameOf(f)
		if s, ok := names[n]; !ok {
			names[n] = f.src.ID
		} else if s != f.src.ID {
			names[n] = -1
		}
	}
	for pass := 0; pass < 2; pass++ {
		for i, f := range all {
			hashed := f.item.InfoHash != ""
			if hashed != (pass == 0) {
				continue
			}
			item := itemOf(f)
			var dup bool
			if hashed {
				// The hash alone decides: different hashes are different torrents, even behind one link.
				h := "h:" + strings.ToLower(f.item.InfoHash)
				dup = seen[h]
				seen[h] = true
				if !dup {
					kept[h] = i
				} else {
					k := kept[h]
					all[k].item.alsoFake(f.item)
					if len(all[k].sameHash) < 50 && f.item.Title != all[k].item.Title {
						all[k].sameHash = append(append(all[k].sameHash, f.item.Title), f.sameHash...)
					}
				}
			} else if s, ok := names[nameOf(f)]; seen[item] || ok && s != f.src.ID {
				dup = true // the same item of this Source, or the same release from another Source
			}
			seen[item] = true
			if dup {
				drop[i] = true
				continue
			}
			keep(f)
		}
	}
	var out []found
	for i, f := range all {
		if drop[i] {
			if dropped != nil {
				dropped(f)
			}
			continue
		}
		out = append(out, f)
	}
	return out
}

// judgeAll judges and ranks every candidate for one Slot. out says the Slot's item is out, hand marks a person's search, and skipGate ignores the release gate.
func (s *Searcher) judgeAll(ctx context.Context, c slotCtx, all []found, out, hand, skipGate bool) ([]mediafiles.ReleaseFacts, []mediafiles.Verdict, error) {
	bad := s.dangerousSeen(ctx)
	turned, err := s.turnedDown(ctx, c.sl.ID)
	if err != nil {
		return nil, nil, err
	}
	if c.films == nil {
		c.films = map[string]filmLookup{}
	}
	ref := c.ref()
	checks := Checks(ctx, s.Store.Read())
	var outSince *time.Time
	if c.ti.Kind == "" || c.ti.Kind == "movie" {
		outSince = movieOut(c.ti)
	}
	body := withVersionAudio(c.pr.Body, c.ver.AudioLanguages)
	others, err := mediafiles.OtherCopies(ctx, s.Store.Read(), c.ver)
	if err != nil {
		return nil, nil, err
	}
	rels := make([]mediafiles.ReleaseFacts, len(all))
	vs := make([]mediafiles.Verdict, len(all))
	ms := make([]mediafiles.Match, len(all))
	byIDs := make([]bool, len(all))
	var asks []policyAsk
	var library []mediafiles.TitleRef
	var otherTitles []mediafiles.TitleRef
	loadOthers := func() []mediafiles.TitleRef {
		if otherTitles == nil { // not read yet, or the read failed
			otherTitles = s.otherTitleRefs(ctx, c.ti.ID)
		}
		return otherTitles
	}
	for i, f := range all {
		p := parseItem(f.item, releasename.Hints{Size: f.item.Size, MultiLanguages: f.src.MultiLanguages, NoLanguage: f.src.NoLanguageLanguages})
		rels[i] = mediafiles.ReleaseFacts{Name: f.item.Title, Parse: p, Size: f.item.Size, Protocol: f.item.Protocol, Seeders: f.item.Seeders, ClaimedSeeders: f.item.ClaimedSeeders,
			PublishedAt: f.item.Published, InfoHash: f.item.InfoHash, SourcePriority: f.src.Priority, Freeleech: f.item.Freeleech, Dangerous: bad.has(listingHash(f.item.InfoHash, f.item.Link), f.item.Title)}
		m := mediafiles.MatchRelease(p, []mediafiles.TitleRef{ref})
		if m.Conf == releasename.Guess && m.Title != nil && p.Year.Value == 0 && c.searched && !p.IsShow() && (c.ti.Kind == "" || c.ti.Kind == "movie") {
			m = nameShared(p, m, loadOthers)
		}
		if m.Title != nil && outSince != nil && !f.byID {
			m = s.sameNameFilm(ctx, c.films, c.ti, f.item, p, m)
		}
		if !f.byID && s.yearOff(c.ti, p, m) {
			if library == nil {
				if library, err = importer.OtherMovies(ctx, s.Store.Read(), c.ti.ID); err != nil {
					return nil, nil, err
				}
			}
			// A Release already held passed this check before: only another
			// film undoes that, not a lookup that fails now.
			held := c.sl.HeldReleaseID != nil && f.relID == *c.sl.HeldReleaseID
			// A feed may bring again what such a search left for a person.
			if !f.item.OtherYear && foundByOtherYear(ctx, s.Store.Read(), f.src.ID, f.item.Title) {
				f.item.OtherYear, all[i].item.OtherYear = true, true
			}
			m = s.otherYearFilm(ctx, c.films, c.ti, f.item, p, m, library, f.item.OtherYear && !held)
		}
		// A local name the matcher cannot read ("La Mummia Il Ritorno") is
		// still this movie when the Source's id for it is this movie's.
		byID := m.Title == nil && outSince != nil && (f.byID || sameMovieID(c.ti, f.item))
		if byID {
			if library == nil { // read once, and only when a release needs it
				if library, err = importer.OtherMovies(ctx, s.Store.Read(), c.ti.ID); err != nil {
					return nil, nil, err
				}
			}
			m = idMatch(c.ti, &ref, f.item, library)
		}
		ms[i], byIDs[i] = m, byID
		if m.Title != nil && body.ReleasePolicy != "" {
			asks = append(asks, policyAsk{idx: i, slots: []int64{c.sl.ID}})
		}
	}
	var pv *policyView
	if len(asks) > 0 {
		pv = s.policyEvaluate(ctx, body.ReleasePolicy, all, asks, map[int64]string{c.sl.ID: s.currentName(ctx, c)})
	}
	for i, f := range all {
		m, byID := ms[i], byIDs[i]
		pv.prepare(i, &rels[i])
		if up := pv.upgradesOf(i)[c.sl.ID]; up != "" {
			rels[i].PolicyUpgrade = up
		}
		set := mediafiles.SlotSet{Match: m, RuntimeMinutes: ref.Runtime, Out: out, MinSeeders: f.src.MinSeeders, FreeleechOnly: f.src.Limits.FreeleechOnly, TurnedDown: turned,
			HandSearch: hand, Listing: c.listing, SkipGate: skipGate, Current: c.cur, OutSince: outSince, OtherCopy: others[c.it.ID], Checks: checks}
		if byID {
			set.MatchReasons = append(set.MatchReasons, mediafiles.Reason{Step: "match", Rule: mediafiles.SourceIDRule, Effect: "pass", Detail: "the Source's id for it is this movie's"})
		}
		if m.Title != nil {
			set.SlotIDs = []int64{c.sl.ID}
			rels[i].WholeMinutes = ref.Runtime
		}
		rels[i].Parse.Languages = mediafiles.AudioNamed(rels[i], set)
		vs[i] = copyChoiceVerdict(c.ti, c.ver, body.Language, c.copyEdition, rels[i], mediafiles.Judge(rels[i], set, body), checks.NameShowsAudio)
	}
	s.refuseOverLimits(ctx, rels, vs, time.Now())
	s.refuseLive(ctx, all, vs)
	s.refuseFake(ctx, c.ti, all, vs)
	s.holdStalled(ctx, rels, vs, hand, time.Now())
	for i := range vs {
		pv.finish(i, &vs[i])
	}
	mediafiles.Rank(rels, vs, body)
	return rels, vs, nil
}

// currentName is the stored release name of the Slot's copy, read only when its profile asks a release policy.
func (s *Searcher) currentName(ctx context.Context, c slotCtx) string {
	if c.cur == nil {
		return ""
	}
	return s.currentReleaseName(ctx, c.sl)
}

// sameMovieID says the TMDb or IMDb id a Source gives for a release is this movie's.
func sameMovieID(ti mediafiles.Title, it Item) bool {
	tmdb, _ := strconv.Atoi(ti.SourceIDs["tmdb"])
	imdb := strings.TrimLeft(strings.TrimPrefix(ti.SourceIDs["imdb"], "tt"), "0")
	return it.TMDb > 0 && it.TMDb == tmdb || it.IMDb != "" && it.IMDb == imdb
}

// otherMovieID says a Source's TMDb or IMDb id for a release names a different movie.
func otherMovieID(ti mediafiles.Title, it Item) bool {
	tmdb, _ := strconv.Atoi(ti.SourceIDs["tmdb"])
	imdb := strings.TrimLeft(strings.TrimPrefix(ti.SourceIDs["imdb"], "tt"), "0")
	return !sameMovieID(ti, it) && (it.TMDb > 0 && tmdb > 0 || it.IMDb != "" && imdb != "")
}

// stallHeld reports whether the Release waits out a hold for stalled downloads.
func stallHeld(v mediafiles.Verdict, now time.Time) bool { return heldFor(v, now, "stalled") }

// givesWay reports whether the Release waits out a hold that another Release
// may not have: its own stalls, or a Downloader route that stalled. Such a
// Release goes after the others while the hold lasts.
func givesWay(v mediafiles.Verdict, now time.Time) bool {
	return heldFor(v, now, "stalled", "dead_route")
}

func heldFor(v mediafiles.Verdict, now time.Time, rules ...string) bool {
	if v.HoldUntil == nil || !now.Before(*v.HoldUntil) {
		return false
	}
	for _, r := range v.Reasons {
		if slices.Contains(rules, r.Rule) {
			return true
		}
	}
	return false
}

func cmpBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

// pickWinner returns the index of the best Release whose Source is within its limit, or -1. Releases ranked above it that were skipped for a limit are marked passed over, and the winner is marked chosen or held when it was not the top rank. When every passing Release is over its limit, the best one is held until there is room.
func (s *Searcher) pickWinner(ctx context.Context, all []found, vs []mediafiles.Verdict, now time.Time) int {
	byRank := make([]int, len(vs)+1)
	for r := range byRank {
		byRank[r] = -1
	}
	for k := range vs {
		if r := vs[k].Rank; vs[k].Passed && r >= 1 && r <= len(vs) {
			byRank[r] = k
		}
	}
	order := make([]int, 0, len(vs))
	for r := 1; r <= len(vs) && byRank[r] >= 0; r++ {
		order = append(order, byRank[r])
	}
	// A Release held because its downloads or its route keep stalling goes
	// last while its hold lasts: the next best Release is sent meanwhile, and
	// the stalled one is still held when nothing else is left.
	top := -1
	if len(order) > 0 {
		top = order[0]
	}
	slices.SortStableFunc(order, func(a, b int) int {
		return cmpBool(givesWay(vs[a], now), givesWay(vs[b], now))
	})
	waits, room := -1, (*sourceFullError)(nil)
	for _, i := range order {
		if waits >= 0 && sentLater(vs[i], room.until, now) {
			continue
		}
		if s.noDownloader(ctx, all[i].item.Protocol, &vs[i]) {
			continue
		}
		if full := limitReached(ctx, s.Store.Read(), all[i].src, now, 0); full != nil && !counted(ctx, s.Store.Read(), all[i].src, all[i].relID, now) {
			if waits < 0 {
				waits, room = i, full
				continue
			}
			passOverForLimit(&vs[i], full.why)
			continue
		}
		if waits >= 0 {
			passOverForLimit(&vs[waits], room.why)
		}
		if i != top {
			vs[i].Outcome = "chosen"
			if vs[i].PolicyHold {
				vs[i].Outcome, vs[i].HoldUntil = "held", nil
			} else if vs[i].HoldUntil != nil && now.Before(*vs[i].HoldUntil) {
				vs[i].Outcome = "held"
			} else {
				vs[i].HoldUntil = nil
			}
			vs[i].Reasons = append(vs[i].Reasons, mediafiles.Reason{Step: "rank", Rule: "first_within_limits", Effect: "rank",
				Detail: "the best Release whose Source is within its picks limit"})
		}
		return i
	}
	if waits >= 0 {
		holdForLimit(&vs[waits], room, now)
	}
	return waits
}

// storeAll saves every judged candidate in one write and returns the Release IDs in the same order. A candidate already stored is updated, never copied. A show Release held for a person to choose stays judged here, so each Slot keeps its own say.
func (s *Searcher) storeAll(ctx context.Context, by domain.Actor, jobID *int64, foundBy string, slotID int64, all []found, rels []mediafiles.ReleaseFacts,
	vs []mediafiles.Verdict, show bool) ([]int64, error) {
	ids := make([]int64, len(all))
	err := s.Store.Write(ctx, func(tx *sql.Tx) error {
		kind, _ := mediafiles.SlotKind(ctx, tx, slotID)
		for i, f := range all {
			v := vs[i]
			state := v.Outcome

			// A chosen verdict is still only judged here. The Slot settles later and marks the Release chosen.
			if state == "" || state == "chosen" || show && state == "held" {
				state = "judged"
			}
			hold := v.HoldUntil
			if state != "held" {
				hold = nil
			}
			mine := map[string]any{"outcome": v.Outcome, "passed": v.Passed, "points": v.Points, "rank": v.Rank}

			bySlot := map[string]any{}
			for _, id := range v.SlotIDs {
				bySlot[strconv.FormatInt(id, 10)] = mine
			}
			if len(bySlot) == 0 {
				bySlot[strconv.FormatInt(slotID, 10)] = mine
			}
			if f.relID > 0 {
				ids[i] = f.relID
				if f.lost && state == "refused" {
					continue // what refuses it now may pass, so it stays a loser (feedLosers)
				}
				if couldNotTell(v) {
					continue // it stays as it was, so one that waits keeps waiting
				}
				// A judgement made again drops an earlier release-policy refusal for these Slots; a refusal still advised comes back as a failed reason.
				fresh := map[string]any{}
				for k, m := range bySlot {
					upd := map[string]any{"policy_refused": nil}
					for kk, vv := range m.(map[string]any) {
						upd[kk] = vv
					}
					fresh[k] = upd
				}
				if err := updateJudgedTx(tx, f.relID, slotID, state, hold, v, fresh, by); err != nil {
					return err
				}
				// A Release judged again keeps the counts it was judged with.
				if err := updateCountsTx(tx, f.relID, f.item.Seeders, f.item.Peers); err != nil {
					return err
				}
				if err := updateFlagsTx(tx, f.relID, f.item); err != nil {
					return err
				}
				continue
			}
			verdict := toMap(v)
			verdict["by_slot"] = bySlot
			rel := &domain.Release{SourceID: f.src.ID, Name: f.item.Title, LinkRef: cleanLink(f.item.Link, f.keys), Protocol: f.item.Protocol,
				Size: f.item.Size, Seeders: f.item.Seeders, Peers: f.item.Peers, Flags: rels[i].Parse.Flags,
				Parsed: toMap(rels[i].Parse), MatchedSlotIDs: nonNil(v.SlotIDs), Verdict: verdict, FoundBy: foundBy, JobID: jobID, State: state,
				HoldUntil: hold}
			if rel.Flags == nil {
				rel.Flags = []string{}
			}
			if u := keepInfoURL(f.item.InfoURL, f.keys); u != "" {
				rel.Parsed[infoURLKey] = u
			}
			if f.item.Files > 0 && f.item.Protocol == "torrent" {
				rel.Parsed[fileCountKey] = f.item.Files
			}
			if f.item.Freeleech && f.item.Protocol == "torrent" {
				rel.Parsed[freeleechKey] = true
			}
			if f.item.OtherYear {
				rel.Parsed[otherYearKey] = true
			}
			if kind == "movie" && (f.item.TMDb > 0 || f.item.IMDb != "") {
				rel.Parsed[movieIDsKey] = map[string]any{"tmdb": f.item.TMDb, "imdb": f.item.IMDb}
			}
			if f.item.DoubleUpload {
				rel.Parsed[doubleUploadKey] = true
			}
			if rels[i].WholeMinutes > 0 {
				rel.Parsed[runtimeKey] = rels[i].WholeMinutes
			}
			if f.item.Category != "" {
				rel.Parsed[categoryKey] = f.item.Category
			}
			if !f.item.Published.IsZero() {
				p := f.item.Published
				rel.PublishedAt = &p
			}
			if f.item.InfoHash != "" {
				h := f.item.InfoHash
				rel.InfoHash = &h
			}
			id, err := insertReleaseTx(tx, rel, by)
			if err != nil {
				return err
			}
			ids[i] = id
		}
		return nil
	})
	return ids, err
}

// slotStateTx reads a Slot's state inside the caller's write.
func slotStateTx(tx *sql.Tx, slotID int64) (mediafiles.SlotState, error) {
	from, err := mediafiles.SlotStateOf(context.Background(), tx, slotID)
	return mediafiles.SlotState(from), err
}

// busyErr is the error for a Slot that is no longer in a state a pick can use.
func busyErr(st mediafiles.SlotState) error {
	return fmt.Errorf("%w: it is %s", ErrBusy, strings.ReplaceAll(string(st), "_", " "))
}

// moveSlotTx moves a Slot to a new state and records why. Choosing a Release whose send was abandoned is refused, and a move that skips the searching state goes through it first.
func moveSlotTx(tx *sql.Tx, slotID int64, to mediafiles.SlotState, reason string, by domain.Actor, releaseID int64) error {
	if to == mediafiles.SlotChosen {

		abandoned, err := sendAbandonedTx(tx, slotID, releaseID)
		if err != nil {
			return err
		}
		if abandoned {
			return fmt.Errorf("%w: this Release's send was abandoned; choose a different Release", ErrBusy)
		}
	}
	from, err := slotStateTx(tx, slotID)
	if err != nil {
		return err
	}
	if from == to {
		if to == mediafiles.SlotChosen {
			if st, err := releaseStateTx(tx, releaseID); err != nil || st != "chosen" {
				return busyErr(from)
			}
		}
		return mediafiles.SetSlotReasonTx(tx, slotID, reason, by)
	}
	if mediafiles.Transition(from, to) != nil && from != mediafiles.SlotSearching {
		if err := mediafiles.MoveSlotTx(tx, slotID, mediafiles.SlotSearching, "searching", by); err != nil {
			return err
		}
	}
	if err := mediafiles.MoveSlotTx(tx, slotID, to, reason, by); err != nil {
		return err
	}
	if to == mediafiles.SlotChosen {
		return mediafiles.SetSlotChosenTx(tx, slotID, releaseID)
	}
	return nil
}

// settleChosen makes the Release the Slot's pick. It fails with ErrBusy when the Slot, its Title or its copy no longer allows it, and then the Release is marked passed over.
func (s *Searcher) settleChosen(ctx context.Context, slotID, releaseID int64, name string, by domain.Actor) error {
	err := s.Store.Write(ctx, func(tx *sql.Tx) error {
		if err := s.policyTx(ctx, tx, []int64{slotID}); err != nil {
			return err
		}
		from, err := choiceStateTx(tx, slotID)
		if err != nil {
			return err
		}
		if from != mediafiles.SlotChosen && !slices.Contains(pickStates, from) {
			return busyErr(from)
		}
		if err := grabRoomTx(ctx, tx, releaseID); err != nil {
			return err
		}
		if err := moveSlotTx(tx, slotID, mediafiles.SlotChosen, "chose "+name, by, releaseID); err != nil {
			return err
		}
		if err := passOverHeldTx(tx, slotID, releaseID, by); err != nil {
			return err
		}
		return pickReleaseTx(tx, releaseID, "chosen", nil, []int64{slotID}, by)
	})
	s.settleLost(ctx, err, releaseID, []int64{slotID}, by)
	return err
}

// settleHeld holds the Release for the Slot until the given time. It fails with ErrBusy when the Slot no longer allows it.
func (s *Searcher) settleHeld(ctx context.Context, slotID, releaseID int64, name string, until time.Time, by domain.Actor) error {
	err := s.Store.Write(ctx, func(tx *sql.Tx) error {
		if err := s.policyTx(ctx, tx, []int64{slotID}); err != nil {
			return err
		}
		from, err := choiceStateTx(tx, slotID)
		if err != nil {
			return err
		}
		if !slices.Contains(pickStates, from) {
			return busyErr(from)
		}
		if err := passOverHeldTx(tx, slotID, releaseID, by); err != nil {
			return err
		}
		if err := moveSlotTx(tx, slotID, mediafiles.SlotHeld, "holding "+name, by, releaseID); err != nil {
			return err
		}
		if err := mediafiles.SetSlotHeldTx(tx, slotID, releaseID, until); err != nil {
			return err
		}
		return pickReleaseTx(tx, releaseID, "held", &until, []int64{slotID}, by)
	})
	s.settleLost(ctx, err, releaseID, []int64{slotID}, by)
	return err
}

// passOverHeldTx ends the Slot's wait. The Release it waited on is passed over
// too, unless it is the one to keep or another album or copy still waits on it.
func passOverHeldTx(tx *sql.Tx, slotID, keep int64, by domain.Actor) error {
	held, err := mediafiles.HeldReleaseOf(context.Background(), tx, slotID)
	if err != nil {
		return err
	}
	if held.Valid {
		if err := clearPolicyHoldsTx(tx, held.Int64, slotID); err != nil {
			return err
		}
	}
	if err := mediafiles.ClearSlotHeldTx(tx, slotID); err != nil || !held.Valid || held.Int64 == keep {
		return err
	}
	if _, elsewhere, err := mediafiles.WaitersTx(tx, held.Int64, slotID); err != nil || elsewhere {
		return err
	}
	return passOverHeldReleaseTx(tx, held.Int64, by)
}

// restSlotState returns the state a Slot goes back to when it stays unsettled.
func restSlotState(from mediafiles.SlotState, hasFile bool) mediafiles.SlotState {
	switch {
	case from == mediafiles.SlotNotOutYet:
		return mediafiles.SlotNotOutYet
	// A hand search for a copy gone from disk that chose nothing leaves it
	// in the library, so automatic searches still do not take it up.
	case from == mediafiles.SlotInLibrary:
		return mediafiles.SlotInLibrary
	case hasFile || from == mediafiles.SlotBetterWanted:
		return mediafiles.SlotBetterWanted
	default:
		return mediafiles.SlotWanted
	}
}

// addEvent writes an event and publishes it. A failed write is not published.
func (s *Searcher) addEvent(ctx context.Context, by domain.Actor, jobID *int64, titleID, slotID int64, kind, summary string, data map[string]any) {
	e := &domain.Event{Actor: by, Kind: kind, JobID: jobID, Summary: summary, Data: data, GroupKey: fmt.Sprintf("slot:%d", slotID)}
	if titleID > 0 {
		e.TitleID = &titleID
	}
	if slotID > 0 {
		e.SlotID = &slotID
	}
	if s.Store.AddEvent(ctx, e) == nil {
		s.publish("event", e)
	}
}

// nonNil turns a nil list into an empty one so it is stored as [] not null.
func nonNil(ids []int64) []int64 {
	if ids == nil {
		return []int64{}
	}
	return ids
}

// jsonText encodes a value as JSON text for a SQL argument.
func jsonText(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// actorText encodes an actor as stored in updated_by.
func actorText(a domain.Actor) string { return jsonText(a) }

// timeOrNil formats a time for SQL, or returns nil for a missing one.
func timeOrNil(t *time.Time) any {
	if t == nil {
		return nil
	}
	return database.FormatTime(*t)
}
