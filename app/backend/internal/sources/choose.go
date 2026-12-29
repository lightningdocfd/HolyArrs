package sources

import (
	"context"
	"database/sql"
	"encoding/base32"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// dangerousWhy is the reason shown when a Release is refused because it once turned out to be a program.
const dangerousWhy = "its files were a program when it was downloaded before"

var (
	// Errors the choosing and list calls return, so callers can tell them apart.
	ErrNoRelease = errors.New("no such Release")
	ErrNoSlot    = errors.New("say which Slot: the Release matched none")
	ErrBusy      = errors.New("the Slot is busy")
	ErrState     = errors.New("the Release is not in that list")
)

// magnetBtih finds the info hash in a magnet link, as 40 hex characters or 32 base32 characters.
var magnetBtih = regexp.MustCompile(`(?i)[?&]xt=urn:btih:([0-9a-f]{40}|[a-z2-7]{32})(?:&|$)`)

// NeedsForceError says a Release failed the Pick rules, so choosing it needs force. Reasons are shown to the person.
type NeedsForceError struct{ Reasons []string }

func (e *NeedsForceError) Error() string {
	return "this Release failed the Pick rules (" + strings.Join(e.Reasons, "; ") + "); choose it with force to send it anyway"
}

// Choice is what choosing a Release by hand did: the Slots it went to, whether it was forced, and warnings to show.
type Choice struct {
	ReleaseID int64    `json:"release_id"`
	SlotID    int64    `json:"slot_id"`
	SlotIDs   []int64  `json:"slot_ids,omitempty"`
	Forced    bool     `json:"forced"`
	Warnings  []string `json:"warnings"`
	// NotSent is why the Downloader did not get the Release; Sending says the
	// send had not ended when the answer went out.
	NotSent string `json:"not_sent,omitempty"`
	Sending bool   `json:"sending,omitempty"`
}

// ListedRelease is a Release with the names a list shows beside it.
type ListedRelease struct {
	domain.Release
	SourceName string
	TitleID    int64
	TitleName  string
	SlotID     int64
	Version    string
}

// dangerousRels holds the info hashes and names of Releases that were once downloaded as a program.
type dangerousRels struct{ hashes, names map[string]bool }

// has reports whether a listing is a known program. The hash decides when there is one, since a name can be reused.
func (d dangerousRels) has(hash, name string) bool {
	if hash != "" {
		return d.hashes[strings.ToLower(hash)]
	}
	return name != "" && d.names[name]
}

// Choose picks a Release for a Slot by hand. With no slotID, a pack that matched several Slots goes to all that would gain, and otherwise to the first Slot it was not turned down for. A Release that failed the Pick rules, was turned down, or would not gain needs force, and the reasons come back in a NeedsForceError. Protected copies are never forced.
func (s *Searcher) Choose(ctx context.Context, releaseID, slotID int64, force bool, by domain.Actor) (Choice, error) {
	db := s.Store.Read()
	var rel domain.Release
	if err := database.Get(ctx, db, "releases", releaseID, &rel); err != nil {
		return Choice{}, ErrNoRelease
	}
	if isDiscography(rel.Name, rel.Size) {
		defer s.lockDiscography(ctx)()
	}
	if slotID == 0 && len(rel.MatchedSlotIDs) > 1 {
		many, skipped, kind := s.packSlots(ctx, rel)
		if len(many) > 1 || len(many) == 1 && len(skipped) > 0 {
			return s.chooseMany(ctx, rel, many, skipped, kind == "artist", force, nil, by)
		}
		if len(many) == 0 && len(skipped) > 0 {
			why := []string{"nothing would gain: " + strings.Join(skipped, "; ")}
			if !force {
				if limit := s.handLimit(ctx, rel); limit != "" {
					why = append(why, limit)
				}
				return Choice{}, &NeedsForceError{Reasons: why}
			}
			if open := s.unprotectedSlots(ctx, rel); len(open) > 0 {
				return s.chooseMany(ctx, rel, open, nil, kind == "artist", true, why, by)
			}
		}
	}
	if slotID == 0 {
		if len(rel.MatchedSlotIDs) == 0 {
			// Picked from an album's Choose a release although its name matched no album: it goes to that album, with force.
			// Tracks with a copy as good make it fail album_gain, which leaves it matching none: force replaces them too.
			if ids, asGood, kept, album := s.albumSearchSlots(ctx, rel); len(ids)+len(asGood) > 0 {
				// With copies as good, its album_gain fail already says why it needs force.
				var why []string
				if len(asGood) == 0 {
					why = []string{"its name did not match " + album + "; it was found searching for it"}
				}
				return s.chooseMany(ctx, rel, append(ids, asGood...), kept, true, force, why, by)
			}
			// Picked from a season's Choose a release although its year did not match the show, or its name is the show's plus a site's lead word, a release tag or its group: it goes to the episodes it names, with force.
			// Nothing is sent when it holds another season or no episode would gain, even with force.
			ids, skipped, why, wider := s.showSearchSlots(ctx, rel)
			switch {
			case wider:
				return Choice{}, &NeedsForceError{Reasons: []string{"it holds more than this season; pick it from a search of the whole show or leave it"}}
			case len(ids) > 0:
				return s.chooseMany(ctx, rel, ids, skipped, false, force, why, by)
			case len(skipped) > 0:
				return Choice{}, &NeedsForceError{Reasons: []string{"nothing would gain: " + strings.Join(skipped, "; ")}}
			}
			// Picked from one Slot's Choose a release (a movie) although its name matched nothing: it goes to that Slot, with force.
			sid := searchedSlot(ctx, s.Store.Read(), rel)
			if sid == 0 {
				return Choice{}, ErrNoSlot
			}
			slotID = sid
		} else {
			slotID = rel.MatchedSlotIDs[0]
			for _, id := range rel.MatchedSlotIDs {
				if !TurnedDownFor(rel, id) {
					slotID = id
					break
				}
			}
			slotID = s.fittingVersion(ctx, rel, slotID)
		}
	}
	c, err := s.loadSlot(ctx, slotID)
	if err != nil {
		return Choice{}, ErrNoSlot
	}
	if mediafiles.SlotLookOnly(ctx, db, slotID) {
		return Choice{}, lookOnlyChoiceErr()
	}
	if !canTakePick(c.sl.State) && !StuckChoice(c.sl, time.Now()) && s.settleGone(ctx, c.sl) {
		if c, err = s.loadSlot(ctx, slotID); err != nil {
			return Choice{}, ErrNoSlot
		}
	}
	if !canTakePick(c.sl.State) && !StuckChoice(c.sl, time.Now()) {
		return Choice{}, busyErr(c.sl.State)
	}
	ch := Choice{ReleaseID: rel.ID, SlotID: slotID, Warnings: []string{}}
	refused := RefusedByRules(rel) || TurnedDownFor(rel, slotID) || len(rel.MatchedSlotIDs) > 0 && !slices.Contains(rel.MatchedSlotIDs, slotID)
	var overridden []string
	if s.dangerousRel(ctx, rel) {
		refused = true
		overridden = append(overridden, dangerousWhy)
	}

	if why := policyRefusedFor(rel.Verdict, slotID); why != "" {
		refused = true
		overridden = append(overridden, why)
	}

	// A music Slot that already has a copy as good is treated as refused, not silently replaced.
	if c.cur != nil && mediafiles.IsMusicRules(c.pr.Body) {
		jr := mediafiles.ReleaseFacts{Name: rel.Name, Parse: asJudged(releasename.Parse(rel.Name, releasename.Hints{Size: rel.Size, Music: true}), rel.Parsed), Size: rel.Size, Protocol: rel.Protocol}
		if why := mediafiles.GainsWhy(jr, c.pr.Body, c.cur); why != "" {
			refused = true
			overridden = append(overridden, trackName(c.it)+" "+why)
		}
	}
	if refused {
		overridden = append(failReasons(rel), overridden...)
		if TurnedDownFor(rel, slotID) && len(TurnedDownSlots(rel)) > 0 {
			why := "it was turned down for this episode"
			if d, _ := rel.Verdict["turned_down_reason"].(string); d != "" {
				why += ": " + d
			}
			overridden = append(overridden, why)
		}
		if !slices.Contains(rel.MatchedSlotIDs, slotID) && len(rel.MatchedSlotIDs) > 0 {
			overridden = append(overridden, "it was judged for another Slot")
		}
	}
	if why := s.handLimit(ctx, rel); why != "" {
		refused, overridden = true, append(overridden, why)
	}
	if refused {
		if !force {
			return Choice{}, &NeedsForceError{Reasons: overridden}
		}
		ch.Forced = true
		ch.Warnings = append(ch.Warnings, "sent although it failed: "+strings.Join(overridden, "; "))
	}
	if c.sl.State == mediafiles.SlotNotOutYet {
		ch.Warnings = append(ch.Warnings, "the Release gate is skipped: this Title is not out yet")
	}
	if c.sl.State == mediafiles.SlotInLibrary {
		ch.Warnings = append(ch.Warnings, "this Version already has a good enough copy; the new one will replace it")
	}
	// The state is read again inside the write, so a copy protected or a Slot taken since the check above stops the pick.
	err = s.Store.Write(ctx, func(tx *sql.Tx) error {
		if err := handRoomTx(ctx, tx, rel.ID, force); err != nil {
			return err
		}
		if _, err := freeStuckChoiceTx(ctx, tx, slotID, by); err != nil {
			return err
		}
		st, err := choiceStateTx(tx, slotID)
		if err != nil {
			return err
		}
		if !canTakePick(st) {
			return busyErr(st)
		}
		if err := passOverHeldTx(tx, slotID, rel.ID, by); err != nil {
			return err
		}
		if ch.SlotIDs, err = pickWithPartnersTx(ctx, tx, c.ti.Kind, rel, slotID, by); err != nil {
			return err
		}
		if only := TurnedDownSlots(rel); slices.Contains(only, slotID) {
			if err := setTurnedDownSlotsTx(tx, rel.ID, slices.DeleteFunc(slices.Clone(only), func(x int64) bool { return x == slotID })); err != nil {
				return err
			}
		}
		return moveSlotTx(tx, slotID, mediafiles.SlotChosen, "chosen by hand: "+rel.Name, by, rel.ID)
	})
	if err != nil {
		return Choice{}, err
	}
	data := map[string]any{"release_id": rel.ID, "forced": ch.Forced, "warnings": ch.Warnings}
	if len(overridden) > 0 {
		data["reasons_overridden"] = overridden
	}
	s.tellChosen(ctx, by, c.ti.ID, ch, rel.Name, data)
	s.sendAlbum(ctx, by, nil, slotID, rel.ID)
	return ch, nil
}

// fittingVersion returns the movie Slot a Release picked by hand should go to when no Slot was named: the given one when its Version's rules let the Release pass,
// otherwise another Version's Slot of the same movie that does, so a 1080p Release never lands on the 4K Version. Anything unclear keeps the given Slot.
func (s *Searcher) fittingVersion(ctx context.Context, rel domain.Release, slotID int64) int64 {
	db := s.Store.Read()
	if kind, _ := mediafiles.SlotKind(ctx, db, slotID); kind != "movie" {
		return slotID
	}
	own, err := s.loadSlot(ctx, slotID)
	if err != nil {
		return slotID
	}
	slots, err := database.Select[mediafiles.Slot](ctx, db, "slots", "item_id = ? ORDER BY id", own.sl.ItemID)
	if err != nil || len(slots) < 2 {
		return slotID
	}
	bySlot, _ := rel.Verdict["by_slot"].(map[string]any)
	fits := func(id int64) bool {
		if TurnedDownFor(rel, id) {
			return false
		}
		c, err := s.loadSlot(ctx, id)
		if err != nil || !canTakePick(c.sl.State) && !StuckChoice(c.sl, time.Now()) {
			return false
		}
		if v, ok := bySlot[fmt.Sprint(id)].(map[string]any); ok {
			if passed, ok := v["passed"].(bool); ok {
				return passed
			}
		}
		_, idx := mediafiles.StepOf(rel.Name, c.pr.Body)
		return idx >= 0 && c.pr.Body.Steps[idx].Allowed
	}
	// A Version that already has a good enough copy is the last choice: the same Release fitting another Version that still wants one goes there (a 2160p Remux for a movie with 1080p, 4K and Remux Versions).
	ownFits := fits(slotID)
	if ownFits && own.sl.State != mediafiles.SlotInLibrary {
		return slotID
	}
	for _, sl := range slots {
		if sl.ID != slotID && sl.State != mediafiles.SlotInLibrary && slices.Contains(rel.MatchedSlotIDs, sl.ID) && fits(sl.ID) {
			return sl.ID
		}
	}
	if ownFits {
		return slotID
	}
	for _, sl := range slots {
		if sl.ID != slotID && fits(sl.ID) {
			return sl.ID
		}
	}
	return slotID
}

// TurnDown rejects a Release for every Slot it matched.
func (s *Searcher) TurnDown(ctx context.Context, releaseID int64, reason string, by domain.Actor) error {
	return s.TurnDownFor(ctx, releaseID, 0, reason, by)
}

// TurnDownFor rejects a Release for one Slot, or for all when slotID is 0. Slots that were holding it go back to looking.
func (s *Searcher) TurnDownFor(ctx context.Context, releaseID, slotID int64, reason string, by domain.Actor) error {
	return s.TurnDownIf(ctx, releaseID, slotID, reason, by, nil)
}

// TurnDownIf is TurnDownFor with a check in the same transaction. A failed
// check leaves the Release alone and publishes no events.
func (s *Searcher) TurnDownIf(ctx context.Context, releaseID, slotID int64, reason string, by domain.Actor, check func(*sql.Tx) error) error {
	if reason == "" {
		reason = "turned down by hand"
	}
	var rel domain.Release
	err := s.Store.Write(ctx, func(tx *sql.Tx) error {
		if check != nil {
			if err := check(tx); err != nil {
				return err
			}
		}
		return turnDownTx(ctx, tx, releaseID, slotID, reason, by, &rel)
	})
	if err != nil {
		return err
	}
	slots := rel.MatchedSlotIDs
	if slotID > 0 {
		slots = []int64{slotID}
	}
	for _, sid := range slots {
		s.addEvent(ctx, by, nil, 0, sid, EventReleaseTurnedDown, "Turned down "+rel.Name+": "+reason, map[string]any{"release_id": rel.ID})
	}
	s.publish("releases", map[string]any{"release_id": rel.ID, "state": "turned_down"})
	if s.OnTurnedDown != nil {
		s.OnTurnedDown(ctx, rel.ID, by)
	}
	return nil
}

// RemoveHeld clears one Held Release (id above 0) or all of them, and returns how many. A Release that is not held returns ErrState.
func (s *Searcher) RemoveHeld(ctx context.Context, id int64, by domain.Actor) (int, error) {
	n := 0
	err := s.Store.Write(ctx, func(tx *sql.Tx) error {
		ids, err := heldReleaseIDsTx(tx, id)
		if err != nil {
			return err
		}
		if id > 0 && len(ids) == 0 {
			return ErrState
		}
		for _, h := range ids {
			if err := markRemovedByHandTx(tx, h.id, by); err != nil {
				return err
			}
			if err := unholdTx(tx, h.id, "Held Release removed by hand", by); err != nil {
				return err
			}
			if err := mediafiles.ClearStallTx(tx, h.name); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	if err == nil && n > 0 {
		s.addEvent(ctx, by, nil, 0, 0, EventHeldRemoved, fmt.Sprintf("Removed %d Held Releases", n), map[string]any{"count": n, "release_id": id})
		s.publish("releases", map[string]any{"held_removed": n})
	}
	return n, err
}

// RemoveTurnedDown takes one Release (id above 0) or all off the Turned down list and returns how many. A Release with a download or send attempt is kept as passed over or refused, so its history stays. The others are deleted.
func (s *Searcher) RemoveTurnedDown(ctx context.Context, id int64, by domain.Actor) (int, error) {
	n := 0
	err := s.Store.Write(ctx, func(tx *sql.Tx) error {
		removed, err := removeTurnedDownTx(tx, id, by)
		if err != nil {
			return err
		}
		n += removed
		if id > 0 && n == 0 {
			return ErrState
		}
		return nil
	})
	if err == nil && n > 0 {
		s.addEvent(ctx, by, nil, 0, 0, EventTurnedDownCleared, fmt.Sprintf("Took %d Releases off the Turned down list", n), map[string]any{"count": n, "release_id": id})
		s.publish("releases", map[string]any{"turned_down_removed": n})
	}
	return n, err
}

// List returns Releases in a state, newest first (held ones by wait end), with the total before paging.
func (s *Searcher) List(ctx context.Context, state string, limit, offset int) ([]ListedRelease, int, error) {
	db := s.Store.Read()
	rels, total, err := listReleases(ctx, db, state, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	srcIDs := make([]int64, 0, len(rels))
	seenSrc := make(map[int64]bool, len(rels))
	slotIDs := make([]int64, 0, len(rels))
	seenSlot := make(map[int64]bool, len(rels))
	// named marks rows whose Slot is a matched one; a Slot turned down
	// alone gets no Title, as before.
	named := make([]bool, len(rels))
	out := make([]ListedRelease, len(rels))
	for i, r := range rels {
		out[i] = ListedRelease{Release: r}
		if r.SourceID != 0 && !seenSrc[r.SourceID] {
			seenSrc[r.SourceID] = true
			srcIDs = append(srcIDs, r.SourceID)
		}
		if only := TurnedDownSlots(r); state == "turned_down" && len(only) > 0 {
			out[i].SlotID = only[0]
		} else if len(r.MatchedSlotIDs) > 0 {
			sid := r.MatchedSlotIDs[0]
			out[i].SlotID = sid
			named[i] = true
			if !seenSlot[sid] {
				seenSlot[sid] = true
				slotIDs = append(slotIDs, sid)
			}
		}
	}
	srcMap, err := sourceNames(ctx, db, srcIDs)
	if err != nil {
		return nil, 0, err
	}
	slotMap, err := mediafiles.SlotNamesBatch(ctx, db, slotIDs)
	if err != nil {
		return nil, 0, err
	}
	for i := range out {
		out[i].SourceName = srcMap[out[i].SourceID]
		if sn, ok := slotMap[out[i].SlotID]; ok && named[i] {
			out[i].TitleID, out[i].TitleName, out[i].Version = sn.TitleID, sn.Title, sn.Version
		}
	}
	return out, total, nil
}

// TurnedDownSlots returns the Slots a Release was turned down for. An empty list means it was turned down whole.
func TurnedDownSlots(rel domain.Release) []int64 {
	xs, _ := rel.Verdict["turned_down_slot_ids"].([]any)
	var out []int64
	for _, x := range xs {
		if f, ok := x.(float64); ok && !slices.Contains(out, int64(f)) {
			out = append(out, int64(f))
		}
	}
	return out
}

// RefusedByRules reports whether a Release was refused for a reason a person can override, not only for being turned down.
func RefusedByRules(rel domain.Release) bool {
	if rel.State == "refused" || rel.Verdict["dangerous_files"] == true {
		return true
	}
	if o, _ := rel.Verdict["outcome"].(string); o != "refused" {
		return false
	}
	reasons, _ := rel.Verdict["reasons"].([]any)
	if len(reasons) == 0 {
		return true
	}
	for _, x := range reasons {
		r, _ := x.(map[string]any)
		if r["effect"] == "fail" && !(r["step"] == "hard" && r["rule"] == "turned_down") {
			return true
		}
	}
	return false
}

// failReasons lists in plain words why a Release did not pass, never empty.
func failReasons(rel domain.Release) []string {
	var out []string
	rs, _ := rel.Verdict["reasons"].([]any)
	for _, x := range rs {
		m, _ := x.(map[string]any)
		if m["effect"] == "fail" {
			if d, _ := m["detail"].(string); d != "" {
				out = append(out, d)
			}
		}
	}
	if rel.State == "turned_down" && len(TurnedDownSlots(rel)) == 0 {
		why := "it was turned down"
		if d, _ := rel.Verdict["turned_down_reason"].(string); d != "" {
			why += ": " + d
		}
		out = append(out, why)
	}
	if len(out) == 0 {
		out = []string{"it did not pass"}
	}
	return out
}

// settleGone asks the Downloads side to settle a Slot's download its
// Downloader no longer has, so a pick by hand can go ahead at once.
func (s *Searcher) settleGone(ctx context.Context, sl mediafiles.Slot) bool {
	if s.SettleGone == nil || sl.State != mediafiles.SlotDownloading && sl.State != mediafiles.SlotStalled {
		return false
	}
	return s.SettleGone(ctx, sl.ID)
}

// canTakePick reports whether a Slot in this state can be given a Release now.
func canTakePick(st mediafiles.SlotState) bool {
	return !busySlot(st) && st != mediafiles.SlotRemoved &&
		(mediafiles.Transition(st, mediafiles.SlotChosen) == nil || mediafiles.Transition(st, mediafiles.SlotSearching) == nil)
}

// takesPick reports whether a Slot can be given a Release by hand now: its
// state allows it, or its earlier choice is stuck (no Downloader took it).
func (s *Searcher) takesPick(ctx context.Context, id int64) bool {
	var sl mediafiles.Slot
	if err := database.Get(ctx, s.Store.Read(), "slots", id, &sl); err != nil {
		return false
	}
	return canTakePick(sl.State) || StuckChoice(sl, time.Now())
}

// busySlot reports whether a Slot already has work in flight.
func busySlot(st mediafiles.SlotState) bool {
	return st == mediafiles.SlotChosen || st == mediafiles.SlotDownloading || st == mediafiles.SlotImporting || st == mediafiles.SlotSearching
}

// unholdTx sends every Slot that was holding the Release back to looking, or just the Slots in only when some are given. A Slot with a file goes to better wanted so the file is kept.
func unholdTx(tx *sql.Tx, releaseID int64, reason string, by domain.Actor, only ...int64) error {
	list, err := mediafiles.SlotsHeldBy(tx, releaseID)
	if err != nil {
		return err
	}
	for _, h := range list {
		if len(only) > 0 && !slices.Contains(only, h.ID) {
			continue
		}
		to := mediafiles.SlotWanted
		if h.HasFile {
			to = mediafiles.SlotBetterWanted
		}
		if err := mediafiles.ClearSlotHeldTx(tx, h.ID); err != nil {
			return err
		}
		if err := mediafiles.MoveSlotTx(tx, h.ID, to, reason, by); err != nil {
			return err
		}
	}
	return nil
}

// TurnedDownFor reports whether the Release was turned down for this Slot.
func TurnedDownFor(rel domain.Release, slotID int64) bool {
	if only := TurnedDownSlots(rel); len(only) > 0 {
		return slices.Contains(only, slotID)
	}
	return rel.State == "turned_down"
}

// packSlots returns the matched Slots of a show or album Release that could take it, and why each other Slot was left out. Other kinds return none.
func (s *Searcher) packSlots(ctx context.Context, rel domain.Release) (out []int64, skipped []string, kind string) {
	kind, _ = mediafiles.SlotKind(ctx, s.Store.Read(), rel.MatchedSlotIDs[0])
	if kind != "show" && kind != "artist" {
		return nil, nil, kind
	}
	p := asJudged(releasename.Parse(rel.Name, releasename.Hints{Size: rel.Size, Show: kind == "show", Music: kind == "artist"}), rel.Parsed)
	jr := mediafiles.ReleaseFacts{Name: rel.Name, Parse: p, Size: rel.Size, Protocol: rel.Protocol}
	ups := s.policyUpgrades(ctx, rel.Name, rel.MatchedSlotIDs)
	for _, id := range rel.MatchedSlotIDs {
		if !s.takesPick(ctx, id) || TurnedDownFor(rel, id) {
			continue
		}
		if slotHasProtectedCopy(ctx, s.Store.Read(), id) {
			if c, err := s.loadSlot(ctx, id); err == nil {
				what := episodeLabel(c.it)
				if kind == "artist" {
					what = trackName(c.it)
				}
				skipped = append(skipped, what+" has a protected copy")
			}
			continue
		}
		if c, err := s.loadSlot(ctx, id); err == nil && c.cur != nil && !gainsAdvised(jr, c, ups[id]) {
			why := mediafiles.GainsWhy(jr, c.pr.Body, c.cur)
			if why == "" {
				why = "already has a copy as good"
			}
			what := episodeLabel(c.it)
			if kind == "artist" {
				what = trackName(c.it)
			}
			skipped = append(skipped, what+" "+why)
			continue
		}
		out = append(out, id)
	}
	return out, skipped, kind
}

// listingHash returns the lower-case hex info hash of a listing, from the field or the magnet link, or "".
func listingHash(hash, link string) string {
	if hash != "" {
		return hash
	}
	m := magnetBtih.FindStringSubmatch(link)
	if m == nil {
		return ""
	}
	if len(m[1]) == 40 {
		return strings.ToLower(m[1])
	}
	b, err := base32.StdEncoding.DecodeString(strings.ToUpper(m[1]))
	if err != nil {
		return ""
	}
	return hex.EncodeToString(b)
}

// dangerousRel reports whether the Release is known to be a program, by its hash or name or by a failed download of it.
func (s *Searcher) dangerousRel(ctx context.Context, rel domain.Release) bool {
	h := ""
	if rel.InfoHash != nil {
		h = *rel.InfoHash
	}
	if d := s.dangerousSeen(ctx); d.has(listingHash(h, rel.LinkRef), rel.Name) {
		return true
	}
	return dangerousDownloadOf(ctx, s.Store.Read(), rel.ID)
}

// dangerousSeen collects every hash and name whose download failed for dangerous files.
func (s *Searcher) dangerousSeen(ctx context.Context) dangerousRels {
	d := dangerousRels{hashes: map[string]bool{}, names: map[string]bool{}}
	pairs, err := dangerousDownloads(ctx, s.Store.Read())
	if err != nil {
		return d
	}
	for _, p := range pairs {
		if releasename.ValidInfoHash(p.hash) {
			d.hashes[p.hash] = true
		}
		if p.name != "" {
			d.names[p.name] = true
		}
	}
	return d
}

// unprotectedSlots returns the matched Slots that can take a pick and have no protected copy.
func (s *Searcher) unprotectedSlots(ctx context.Context, rel domain.Release) []int64 {
	var out []int64
	for _, id := range rel.MatchedSlotIDs {
		if !s.takesPick(ctx, id) || TurnedDownFor(rel, id) || slotHasProtectedCopy(ctx, s.Store.Read(), id) {
			continue
		}
		out = append(out, id)
	}
	return out
}

// albumSearchSlots returns the tracks of the album whose search found the Release that can take a pick, in the Version searched: those that would gain, those that already have a copy as good, the tracks left out for a protected copy, and the album's name. Anything unclear returns none.
func (s *Searcher) albumSearchSlots(ctx context.Context, rel domain.Release) (gain, asGood []int64, kept []string, album string) {
	if rel.JobID == nil {
		return nil, nil, nil, ""
	}
	db := s.Store.Read()
	var job domain.Job
	if err := database.Get(ctx, db, "jobs", *rel.JobID, &job); err != nil || job.Kind != jobs.KindSearchAlbum || job.Subject == nil || job.Subject.Type != "part" {
		return nil, nil, nil, ""
	}
	vid, _ := job.Params["version_id"].(float64)
	var part mediafiles.Part
	if err := mediafiles.LoadPart(ctx, db, job.Subject.ID, &part); err != nil {
		return nil, nil, nil, ""
	}
	slots, err := mediafiles.VersionSlotsOfPart(ctx, db, int64(vid), part.ID)
	if err != nil {
		return nil, nil, nil, ""
	}
	jr := mediafiles.ReleaseFacts{Name: rel.Name, Parse: asJudged(releasename.Parse(rel.Name, releasename.Hints{Size: rel.Size, Music: true}), rel.Parsed), Size: rel.Size, Protocol: rel.Protocol}
	for _, sl := range slots {
		if !canTakePick(sl.State) && !StuckChoice(sl, time.Now()) || TurnedDownFor(rel, sl.ID) {
			continue
		}
		c, err := s.loadSlot(ctx, sl.ID)
		if slotHasProtectedCopy(ctx, db, sl.ID) {
			if err == nil {
				kept = append(kept, trackName(c.it)+" has a protected copy")
			}
			continue
		}
		switch {
		case err != nil:
		case c.cur != nil && !mediafiles.Gains(jr, c.pr.Body, c.cur):
			asGood = append(asGood, sl.ID)
		default:
			gain = append(gain, sl.ID)
		}
	}
	return gain, asGood, kept, part.Name
}

// chooseMany picks one Release for several Slots at once. Slots that cannot take it are passed over, and it fails only when none can. An album with left-out tracks needs force because the copies would mix.
func (s *Searcher) chooseMany(ctx context.Context, rel domain.Release, slots []int64, skipped []string, album, force bool, also []string, by domain.Actor) (Choice, error) {
	ch := Choice{ReleaseID: rel.ID, SlotID: slots[0], Warnings: []string{}}
	if len(skipped) > 0 {
		ch.Warnings = append(ch.Warnings, "left out: "+strings.Join(skipped, "; "))
	}
	var overridden []string
	if RefusedByRules(rel) {
		overridden = failReasons(rel)
	}
	if s.dangerousRel(ctx, rel) {
		overridden = append(overridden, dangerousWhy)
	}
	if why := s.handLimit(ctx, rel); why != "" {
		overridden = append(overridden, why)
	}
	if album && len(skipped) > 0 {
		overridden = append(overridden, "the album would mix copies: "+strings.Join(skipped, "; "))
	}
	overridden = append(overridden, also...)
	if len(overridden) > 0 {
		if !force {
			return Choice{}, &NeedsForceError{Reasons: overridden}
		}
		ch.Forced = true
		ch.Warnings = append(ch.Warnings, "sent although it failed: "+strings.Join(overridden, "; "))
	}
	const notAired = "the Release gate is skipped: some episodes have not aired yet"
	var took []int64
	db := s.Store.Read()
	slots = slices.DeleteFunc(slices.Clone(slots), func(id int64) bool { return mediafiles.SlotLookOnly(ctx, db, id) })
	if len(slots) == 0 {
		return Choice{}, lookOnlyChoiceErr()
	}
	ch.SlotID = slots[0]
	err := s.Store.Write(ctx, func(tx *sql.Tx) error {
		if err := handRoomTx(ctx, tx, rel.ID, force); err != nil {
			return err
		}
		for _, id := range slots {
			if _, err := freeStuckChoiceTx(ctx, tx, id, by); err != nil {
				return err
			}
			st, err := choiceStateTx(tx, id)
			if err != nil {
				return err
			}
			if !canTakePick(st) {
				continue
			}
			if st == mediafiles.SlotNotOutYet && !slices.Contains(ch.Warnings, notAired) {
				ch.Warnings = append(ch.Warnings, notAired)
			}
			if err := passOverHeldTx(tx, id, rel.ID, by); err != nil {
				return err
			}
			if err := moveSlotTx(tx, id, mediafiles.SlotChosen, "chosen by hand: "+rel.Name, by, rel.ID); err != nil {
				return err
			}
			took = append(took, id)
		}
		if len(took) == 0 {
			return busyErr(mediafiles.SlotChosen)
		}
		return pickReleaseTx(tx, rel.ID, "chosen", nil, took, by)
	})
	if err != nil {
		return Choice{}, err
	}
	ch.SlotID, ch.SlotIDs = took[0], took
	data := map[string]any{"release_id": rel.ID, "forced": ch.Forced, "warnings": ch.Warnings, "slot_ids": took}
	if len(overridden) > 0 {
		data["reasons_overridden"] = overridden
	}
	titleID, _ := mediafiles.SlotTitleID(ctx, s.Store.Read(), took[0])
	s.tellChosen(ctx, by, titleID, ch, rel.Name, data)
	s.sendAlbum(ctx, by, nil, took[0], rel.ID)
	return ch, nil
}

// MagnetHash is the lower-case hex info hash a magnet link names, or "".
func MagnetHash(link string) string { return listingHash("", link) }
