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
	sl  mediafiles.Slot
	ver mediafiles.Version
	it  mediafiles.Item
	ti  mediafiles.Title
	pr  mediafiles.PickRules
	cur *mediafiles.Current
	// listing is a search that only lists Releases for a person to pick from.
	listing bool
	// from is how the Slot's copy picks its Sources; a feed sets it.
	from copySources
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

	c.cur = currentOf(ctx, db, c.ti, c.sl, c.pr)
	return c, nil
}

// ref describes the Slot's Title for matching release names.
func (c slotCtx) ref() mediafiles.TitleRef {
	ref := mediafiles.TitleRef{ID: c.ti.ID, Name: c.ti.Name, Aliases: c.ti.Aliases}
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
// name from two Sources when neither copy has a hash.
func dedupe(all []found) []found { return dedupeEach(all, nil) }

// dedupeEach is dedupe that tells dropped about each repeat it leaves out.
// Different torrents can share a name, so a name alone never merges two results that each carry a hash
// or two items of one Source. Results with a hash are judged first, so the order of results never hides one.
func dedupeEach(all []found, dropped func(found)) []found {
	seen := map[string]bool{}
	names := map[string]int64{} // name -> Source of the first copy kept; -1 once two Sources kept it
	drop := make([]bool, len(all))
	nameOf := func(f found) string { return strings.ToLower(strings.TrimSpace(f.item.Title)) }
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
	ref := c.ref()
	checks := Checks(ctx, s.Store.Read())
	var outSince *time.Time
	if c.ti.Kind == "" || c.ti.Kind == "movie" {
		outSince = movieOut(c.ti)
	}
	body := withVersionAudio(c.pr.Body, c.ver.AudioLanguages)
	rels := make([]mediafiles.ReleaseFacts, len(all))
	vs := make([]mediafiles.Verdict, len(all))
	ms := make([]mediafiles.Match, len(all))
	byIDs := make([]bool, len(all))
	var asks []policyAsk
	for i, f := range all {
		p := parseItem(f.item, releasename.Hints{Size: f.item.Size, MultiLanguages: f.src.MultiLanguages, NoLanguage: f.src.NoLanguageLanguages})
		rels[i] = mediafiles.ReleaseFacts{Name: f.item.Title, Parse: p, Size: f.item.Size, Protocol: f.item.Protocol, Seeders: f.item.Seeders, ClaimedSeeders: f.item.ClaimedSeeders,
			PublishedAt: f.item.Published, InfoHash: f.item.InfoHash, SourcePriority: f.src.Priority, Dangerous: bad.has(listingHash(f.item.InfoHash, f.item.Link), f.item.Title)}
		m := mediafiles.MatchRelease(p, []mediafiles.TitleRef{ref})
		// A local name the matcher cannot read ("La Mummia Il Ritorno") is
		// still this movie when the Source's id for it is this movie's.
		byID := m.Title == nil && outSince != nil && (f.byID || sameMovieID(c.ti, f.item))
		if byID {
			m = mediafiles.Match{Title: &ref, Conf: releasename.Sure, Detail: ref.Name + " by the id the Source gives"}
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
		set := mediafiles.SlotSet{Match: m, RuntimeMinutes: ref.Runtime, Out: out, MinSeeders: f.src.MinSeeders, TurnedDown: turned,
			HandSearch: hand, Listing: c.listing, SkipGate: skipGate, Current: c.cur, OutSince: outSince, Checks: checks}
		if byID {
			set.MatchReasons = append(set.MatchReasons, mediafiles.Reason{Step: "match", Rule: sourceIDRule, Effect: "pass", Detail: "the Source's id for it is this movie's"})
		}
		if m.Title != nil {
			set.SlotIDs = []int64{c.sl.ID}
		}
		vs[i] = copyChoiceVerdict(c.ti, c.ver, rels[i], mediafiles.Judge(rels[i], set, body))
	}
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

// overGrabLimit reports whether the Source has already given its picks for the current window, and says why in plain words. Picks not yet sent to a downloader count too, so a burst cannot pass the limit.
func (s *Searcher) overGrabLimit(ctx context.Context, src domain.Source, now time.Time) (bool, string) {
	l := src.Limits
	if l.GrabsPerWindow <= 0 {
		return false, ""
	}
	// A limit without a window counts a day.
	window := time.Duration(l.WindowSeconds) * time.Second
	if window <= 0 {
		window = 24 * time.Hour
	}

	since := database.FormatTime(now.Add(-window))
	n, err := picksSince(ctx, s.Store.Read(), src.ID, since)
	if err != nil || n < l.GrabsPerWindow {
		return false, ""
	}
	return true, fmt.Sprintf("Source %s already gave %d picks in the last %s (its limit)", src.Name, n, window)
}

// pickWinner returns the index of the best Release whose Source is within its limit, or -1. Releases ranked above it that were skipped for a limit are marked passed over, and the winner is marked chosen or held when it was not the top rank.
func (s *Searcher) pickWinner(ctx context.Context, all []found, vs []mediafiles.Verdict, now time.Time) int {
	order := make([]int, 0, len(vs))
	for r := 1; ; r++ {
		i := -1
		for k := range vs {
			if vs[k].Passed && vs[k].Rank == r {
				i = k
			}
		}
		if i < 0 {
			break
		}
		order = append(order, i)
	}
	for pos, i := range order {
		if s.noDownloader(ctx, all[i].item.Protocol, &vs[i]) {
			continue
		}
		over, why := s.overGrabLimit(ctx, all[i].src, now)
		if over {
			vs[i].Outcome = "passed_over"
			vs[i].HoldUntil = nil
			vs[i].Reasons = append(vs[i].Reasons, mediafiles.Reason{Step: "rank", Rule: "source_limit", Effect: "rank", Detail: why})
			continue
		}
		if pos > 0 {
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
	return -1
}

// storeAll saves every judged candidate in one write and returns the Release IDs in the same order. A candidate already stored is updated, never copied. A show Release held for a person to choose stays judged here, so each Slot keeps its own say.
func (s *Searcher) storeAll(ctx context.Context, by domain.Actor, jobID *int64, foundBy string, slotID int64, all []found, rels []mediafiles.ReleaseFacts,
	vs []mediafiles.Verdict, show bool) ([]int64, error) {
	ids := make([]int64, len(all))
	err := s.Store.Write(ctx, func(tx *sql.Tx) error {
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
				// A judgement made again drops an earlier release-policy refusal for these Slots; a refusal still advised comes back as a failed reason.
				fresh := map[string]any{}
				for k, m := range bySlot {
					upd := map[string]any{"policy_refused": nil}
					for kk, vv := range m.(map[string]any) {
						upd[kk] = vv
					}
					fresh[k] = upd
				}
				if err := updateJudgedTx(tx, f.relID, state, hold, v, fresh, by); err != nil {
					return err
				}
				// A Release judged again keeps the counts it was judged with.
				if err := updateCountsTx(tx, f.relID, f.item.Seeders, f.item.Peers); err != nil {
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
			if f.item.Freeleech {
				rel.Parsed[freeleechKey] = true
			}
			if f.item.Category != "" {
				rel.Parsed[categoryKey] = f.item.Category
			}
			if len(f.item.Languages) > 0 {
				rel.Parsed[sourceLanguagesKey] = f.item.Languages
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
		if err := moveSlotTx(tx, slotID, mediafiles.SlotChosen, "chose "+name, by, releaseID); err != nil {
			return err
		}
		if err := passOverHeldTx(tx, slotID, releaseID, by); err != nil {
			return err
		}
		return pickReleaseTx(tx, releaseID, "chosen", nil, []int64{slotID}, by)
	})
	s.settleLost(ctx, err, releaseID, by)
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
	s.settleLost(ctx, err, releaseID, by)
	return err
}

// lostRace marks a Release that lost its Slot to another pick as passed over, unless it is already settled.
func (s *Searcher) lostRace(ctx context.Context, releaseID int64, by domain.Actor) {
	_ = s.Store.Write(ctx, func(tx *sql.Tx) error {
		return passOverOpenTx(tx, releaseID, by)
	})
}

// passOverHeldTx passes over the Slot's held Release unless it is the one to keep, and clears the hold.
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
	if held.Valid && held.Int64 != keep {
		if err := passOverHeldReleaseTx(tx, held.Int64, by); err != nil {
			return err
		}
	}
	return mediafiles.ClearSlotHeldTx(tx, slotID)
}

// restState returns the state a Slot goes back to when it stays unsettled.
func restState(c slotCtx, from mediafiles.SlotState) mediafiles.SlotState {
	switch {
	case from == mediafiles.SlotNotOutYet:
		return mediafiles.SlotNotOutYet
	// A hand search for a copy gone from disk that chose nothing leaves it
	// in the library, so automatic searches still do not take it up.
	case from == mediafiles.SlotInLibrary:
		return mediafiles.SlotInLibrary
	case c.cur != nil || from == mediafiles.SlotBetterWanted:
		return mediafiles.SlotBetterWanted
	}
	return mediafiles.SlotWanted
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
