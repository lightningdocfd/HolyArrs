package sources

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// Releases a Slot waits on: grabbing them, and freeing Slots whose wait failed.

// freeFailedHeld sends Slots back to looking when the Release they wait
// on was judged again and no longer passes, or lost to its Source's picks limit. held maps each waiting Slot to
// its Release; cands and vs are what was just judged. Another Version or
// album waiting on the same Release keeps its wait.
func (s *Searcher) freeFailedHeld(ctx context.Context, by domain.Actor, held map[int64]int64, cands []found, vs []mediafiles.Verdict) error {
	for slotID, relID := range held {
		for k := range cands {
			lost := lostToLimit(vs[k])
			if cands[k].relID != relID || vs[k].Passed && !lost || couldNotTell(vs[k]) {
				continue
			}
			why := "Held Release no longer passes"
			if lost {
				why = "Held Release is no longer waiting"
			}
			if err := s.Store.Write(ctx, func(tx *sql.Tx) error { return unholdJudgedTx(tx, relID, slotID, why, by) }); err != nil {
				return err
			}
			break
		}
	}
	return nil
}

// unholdJudgedTx is unholdTx for the waiting Slots judged together with this one.
func unholdJudgedTx(tx *sql.Tx, releaseID, slotID int64, reason string, by domain.Actor) error {
	with, _, err := mediafiles.WaitersTx(tx, releaseID, slotID)
	if err != nil || len(with) == 0 {
		return err // none left: freed with another Slot
	}
	return unholdTx(tx, releaseID, reason, by, with...)
}

// grabHeld chooses the Held Releases whose wait is over and returns how many Slots were settled.
func (s *Searcher) grabHeld(ctx context.Context, by domain.Actor, jobID *int64, now time.Time) (int, error) {
	if err := s.freeStallHeld(ctx, by, now); err != nil {
		return 0, err
	}
	if err := s.endLimitWaits(ctx, now); err != nil {
		return 0, err
	}
	slots, err := mediafiles.HeldSlotsDue(ctx, s.Store.Read(), now)
	if err != nil {
		return 0, err
	}
	// While automatic downloads are off a wait that is over sends nothing: the
	// Slot goes back to looking and says why, and a person can still choose.
	if s.autoOff(ctx) {
		for _, sl := range slots {
			_ = s.Store.Write(ctx, func(tx *sql.Tx) error {
				return unholdTx(tx, *sl.HeldReleaseID, autoOffWhy, by, sl.ID)
			})
			s.publish("slot", map[string]any{"id": sl.ID, "state": mediafiles.SlotWanted, "reason": autoOffWhy})
		}
		return 0, nil
	}
	n := 0
	done := map[int64]bool{}
	for _, sl := range slots {
		if done[sl.ID] {
			continue
		}
		var rel domain.Release
		if err := database.Get(ctx, s.Store.Read(), "releases", *sl.HeldReleaseID, &rel); err != nil {
			continue
		}
		// The Release stopped waiting without this Slot (chosen for another, or passed over): its Slots go back to looking.
		if rel.State != "held" {
			_ = s.Store.Write(ctx, func(tx *sql.Tx) error {
				if st, err := releaseStateTx(tx, rel.ID); err != nil || st == "held" {
					return err
				}
				return unholdTx(tx, rel.ID, "Held Release is no longer waiting", by)
			})
			continue
		}
		// The files turned out to be a program during the wait: refuse the Release and send its Slots back to looking.
		if s.dangerousRel(ctx, rel) {

			_ = s.Store.Write(ctx, func(tx *sql.Tx) error {

				// Only while it is still held, since a person may have chosen it meanwhile.
				n, err := refuseHeldDangerousTx(tx, rel.ID, now, by)
				if err != nil || n == 0 {
					return err
				}
				return unholdTx(tx, rel.ID, "not sent: "+dangerousWhy, by)
			})
			done[sl.ID] = true
			continue
		}

		// The show's year or names changed during the wait, or the Release waited from before the year was checked.
		// Or its torrent turned up under unrelated names.
		miss, unread := s.heldShowMiss(ctx, sl, rel)
		if unread {
			continue // it keeps waiting, and the next check asks again
		}
		if miss || s.heldFake(ctx, sl.ID, rel.ID) {
			_ = s.Store.Write(ctx, func(tx *sql.Tx) error {
				if err := passOverHeldReleaseTx(tx, rel.ID, by); err != nil {
					return err
				}
				return unholdTx(tx, rel.ID, "Held Release no longer passes", by)
			})
			done[sl.ID] = true
			continue
		}
		if !s.heldStillTaken(ctx, sl.ID, rel) {
			s.dropHeldNotTaken(ctx, sl.ID, rel, by)
			done[sl.ID] = true
			continue
		}
		if s.dropHeldNotFor(ctx, sl.ID, rel, by) {
			done[sl.ID] = true
			continue
		}

		// A policy that now holds or refuses the Release keeps an older timed wait from grabbing it.
		if s.dueHeldBlocked(ctx, mediafiles.Slot{ID: sl.ID, ItemID: sl.ItemID, VersionID: sl.VersionID}, rel, by, now) {
			done[sl.ID] = true
			continue
		}

		// A season pack or album held for several Slots is chosen for all on its pick list that still hold it.
		// A Release with no pick list (one left waiting by an older build) is chosen for every due Slot of this Version that holds it.
		// A Slot missing from a list that names others is chosen alone.
		pick := []int64{sl.ID}
		many := PickSlots(rel)
		listed, _ := rel.Verdict["pick_slot_ids"].([]any)
		if len(many) > 1 && slices.Contains(many, sl.ID) || len(listed) == 0 {
			pick = pick[:0]
			for _, o := range slots {
				if o.HeldReleaseID != nil && *o.HeldReleaseID == rel.ID && (slices.Contains(many, o.ID) || len(listed) == 0 && o.VersionID == sl.VersionID) {
					pick = append(pick, o.ID)
				}
			}
		}
		// Every Slot still waits on this Release now, and each is checked by its own policy; a blocked or moved one stays out.
		if len(pick) > 1 {
			ok := pick[:0:0]
			for _, id := range pick {
				if h, err := mediafiles.HeldReleaseOf(ctx, s.Store.Read(), id); err != nil || !h.Valid || h.Int64 != rel.ID {
					continue
				}
				if id != sl.ID && s.dueHeldBlocked(ctx, mediafiles.Slot{ID: id}, rel, by, now) {
					done[id] = true
					continue
				}
				if id != sl.ID && s.dropHeldNotFor(ctx, id, rel, by) {
					done[id] = true
					continue
				}
				ok = append(ok, id)
			}
			pick = ok
		}
		for _, id := range pick {
			done[id] = true
		}
		if len(pick) == 0 {
			continue
		}
		unlock := func() {}
		if isDiscography(rel.Name, rel.Size) {
			unlock = s.lockDiscography(ctx)
		}
		if err := s.settleChosenMany(withDue(ctx, rel.ID, now), pick, rel.ID, rel.Name, by); err != nil {
			unlock()
			if errors.Is(err, ErrBusy) {
				continue
			}
			// The Source's picks are used up: the wait moves to when there is room.
			if sourceFull(err) != nil {
				if err := s.holdFull(ctx, err, pick, rel.ID, rel.Name, by); err != nil {
					return n, err
				}
				continue
			}
			return n, err
		}
		n++
		titleID, _ := mediafiles.ItemTitleID(ctx, s.Store.Read(), sl.ItemID)
		for _, id := range pick {
			s.addEvent(ctx, by, jobID, titleID, id, EventReleaseChosen, "Wait over, chose "+rel.Name, map[string]any{"release_id": rel.ID, "was_held": true})
			s.publish("slot", map[string]any{"id": id, "state": mediafiles.SlotChosen, "reason": "chose " + rel.Name})
		}
		s.sendAlbum(ctx, by, jobID, sl.ID, rel.ID)
		unlock()
	}
	return n, nil
}

// dropHeldNotFor takes a Slot out of its wait on rel when its copy no longer
// wants it: the copy is not kept up to date, or it is the 4K copy and the
// title's other copy covers the Release now.
func (s *Searcher) dropHeldNotFor(ctx context.Context, slotID int64, rel domain.Release, by domain.Actor) bool {
	c, err := s.loadSlot(ctx, slotID)
	if err != nil {
		return false
	}
	if !slotKept(c) {
		s.dropHeldNotKept(ctx, slotID, rel, by)
		return true
	}
	others, err := mediafiles.OtherCopies(ctx, s.Store.Read(), c.ver)
	if err != nil {
		return false
	}
	p := releasename.Parse(rel.Name, releasename.Hints{Size: rel.Size, Show: c.ti.Kind == "show"})
	why := mediafiles.LeftToOtherCopy(mediafiles.ReleaseFacts{Parse: p}, c.pr.Body, others[c.it.ID])
	if why == "" {
		return false
	}
	_ = s.Store.Write(ctx, func(tx *sql.Tx) error {
		if err := unholdTx(tx, rel.ID, why, by, slotID); err != nil {
			return err
		}
		if left, err := mediafiles.SlotsHeldBy(tx, rel.ID); err != nil || len(left) > 0 {
			return err
		}
		return passOverHeldReleaseTx(tx, rel.ID, by)
	})
	return true
}

// heldNotKeptWhy is the reason on a Slot taken out of its wait because its
// copy is no longer kept up to date.
const heldNotKeptWhy = "Version not kept up to date"

// dropHeldNotKept takes one Slot out of its wait on rel: back to wanted, or
// to in_library when it has a file, as a stopped copy's Slots are.
func (s *Searcher) dropHeldNotKept(ctx context.Context, slotID int64, rel domain.Release, by domain.Actor) {
	_ = s.Store.Write(ctx, func(tx *sql.Tx) error {
		list, err := mediafiles.SlotsHeldBy(tx, rel.ID)
		if err != nil {
			return err
		}
		for _, h := range list {
			if h.ID != slotID {
				continue
			}
			if err := mediafiles.ClearSlotHeldTx(tx, h.ID); err != nil {
				return err
			}
			if !h.HasFile {
				return mediafiles.MoveSlotTx(tx, h.ID, mediafiles.SlotWanted, heldNotKeptWhy, by)
			}
			// held cannot go straight to in_library.
			if err := mediafiles.MoveSlotTx(tx, h.ID, mediafiles.SlotBetterWanted, heldNotKeptWhy, by); err != nil {
				return err
			}
			return mediafiles.MoveSlotTx(tx, h.ID, mediafiles.SlotInLibrary, heldNotKeptWhy, by)
		}
		return nil
	})
}

// freeUnfilledHeld sends a waiting Slot back to looking when the Release it
// waits on was judged again, still passes, but no longer fills that Slot.
// held maps each waiting Slot to its Release; cands and vs are what was just judged.
func (s *Searcher) freeUnfilledHeld(ctx context.Context, by domain.Actor, held map[int64]int64, cands []found, vs []mediafiles.Verdict) error {
	for slotID, relID := range held {
		for k := range cands {
			if cands[k].relID != relID || !vs[k].Passed || slices.Contains(vs[k].SlotIDs, slotID) {
				continue
			}
			if err := s.Store.Write(ctx, func(tx *sql.Tx) error { return unholdTx(tx, relID, "Held Release no longer fills this", by, slotID) }); err != nil {
				return err
			}
			break
		}
	}
	return nil
}
