package sources

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// feedFound matches new Releases to wanted Titles, judges them per Slot,
// stores them and chooses or holds the best. The feed check calls it once
// for a whole pass and an announce handler once per announced Release, so
// both reach a Grab the same way. It returns how many Releases were chosen,
// held and newly stored. A nil drops is an announce: the wanted Titles may
// come from a copy kept for a few seconds, and why an unmatched name was let
// go is not worked out, since no one reads it.
func (s *Searcher) feedFound(ctx context.Context, by domain.Actor, jobID *int64, all []found, drops *feedDrops, now time.Time) (chosen, held, stored int, err error) {
	db := s.Store.Read()
	soon := s.feedSoon(ctx, now)
	// Match against one small record per Title first. A feed normally names only a few Titles, so loading every Slot would waste memory and queries.
	refsOf := s.wantedTitleRefs
	if drops == nil {
		refsOf = s.announceTitleRefs
	}
	refs, copies, err := refsOf(ctx)
	if err != nil {
		return 0, 0, 0, err
	}
	hasShow := slices.ContainsFunc(refs, func(r mediafiles.TitleRef) bool { return r.Kind == "show" })
	hasArtist := slices.ContainsFunc(refs, func(r mediafiles.TitleRef) bool { return r.Kind == "artist" })
	byTitle := map[int64][]found{}
	var unmatched []found
	for _, f := range all {
		m := matchFeedItem(f.item, refs, hasShow, hasArtist)
		switch {
		case m.Title == nil:
			unmatched = append(unmatched, f)

		// An IRC rule serves only the kinds it was set up for; a feed Source gets that from the categories it asks for.
		case !kindAllowed(f.src, m.Title.Kind):
			drops.add(f.src, f.item.Title, dropSourceKind)

		// A tagged Source's Release goes only to a Title sharing a tag, on the Title or its Pick rules. It is matched against every wanted Title first, so it never lands on a look-alike because the right one was left out.
		case mediafiles.SourceTakesTitle(f.src.Tags, m.Title.Tags, m.Title.RuleTags, m.Title.TagsOnly):
			byTitle[m.Title.ID] = append(byTitle[m.Title.ID], f)
		default:
			drops.add(f.src, f.item.Title, dropSourceTags)
		}
	}
	if drops != nil {
		if err := s.dropUnmatched(ctx, unmatched, drops); err != nil {
			return 0, 0, 0, err
		}
	}
	ctxs, films := make(map[int64][]slotCtx, len(byTitle)), map[string]filmLookup{}
	for titleID := range byTitle {
		slots, err := mediafiles.LookingSlotsOfTitle(ctx, db, titleID, lookingStateNames(), soon)
		if err != nil {
			return 0, 0, 0, err
		}
		for _, sl := range slots {
			c, err := s.loadSlot(ctx, sl.ID)
			if err != nil {
				return 0, 0, 0, err
			}
			c.films = films
			// A copy the list does not know picks its Sources by the title's own tags.
			if cp, ok := copies[c.ver.ID]; ok {
				c.from = cp
			} else {
				c.from = copySources{tags: c.ti.Tags}
			}
			if c.from.passed {
				c.note = folderTagsNote
			}
			ctxs[titleID] = append(ctxs[titleID], c)
		}
	}

	chosen, held, stored = 0, 0, 0
	// Each new Release is stored once; later Slots update it.
	storedID := map[string]int64{}
	keyOf := func(f found) string { return strconv.FormatInt(f.src.ID, 10) + "|" + f.item.Title }
	for titleID, fs := range byTitle {
		if len(ctxs[titleID]) == 0 {
			for _, f := range fs {
				drops.add(f.src, f.item.Title, dropNoSlot)
			}
			continue
		}
		if cs := ctxs[titleID]; len(cs) > 0 && cs[0].ti.Kind == "show" {
			c1, h1, n, err := s.feedShow(ctx, by, jobID, cs, fs, storedID, keyOf, drops)
			if err != nil {
				return 0, 0, 0, err
			}
			chosen, held, stored = chosen+c1, held+h1, stored+n
			continue
		}
		if cs := ctxs[titleID]; len(cs) > 0 && cs[0].ti.Kind == "artist" {
			c1, h1, n, err := s.feedArtist(ctx, by, jobID, cs, fs, storedID, keyOf)
			if err != nil {
				return 0, 0, 0, err
			}
			chosen, held, stored = chosen+c1, held+h1, stored+n
			continue
		}
		judgedMovie := false
		for _, c := range ctxs[titleID] {
			if !slotKept(c) {
				continue
			}
			judgedMovie = true
			cands := copyTakes(c, fs)
			for k := range cands {
				if id := storedID[keyOf(cands[k])]; id > 0 {
					cands[k].relID = id
				}
			}
			if c.sl.State == mediafiles.SlotHeld && c.sl.HeldReleaseID != nil {
				if f, ok := s.storedFound(ctx, *c.sl.HeldReleaseID, false); ok && c.from.takes(f.src.Tags, c.pr.Body.Tags) {
					cands = append(cands, f)
				}
			}
			rels, vs, err := s.judgeAll(ctx, c, cands, true, false, false)
			if err != nil {
				return 0, 0, 0, err
			}
			w := s.pickWinner(ctx, cands, vs, now)
			ids, err := s.storeAll(ctx, by, jobID, "feed", c.sl.ID, cands, rels, vs, false)
			if err != nil {
				return 0, 0, 0, err
			}
			if c.sl.State == mediafiles.SlotHeld && c.sl.HeldReleaseID != nil {
				if err := s.freeFailedHeld(ctx, by, map[int64]int64{c.sl.ID: *c.sl.HeldReleaseID}, cands, vs); err != nil {
					return 0, 0, 0, err
				}
			}
			for k := range cands {
				if cands[k].relID == 0 {
					storedID[keyOf(cands[k])] = ids[k]
					stored++
				}
			}
			if beforeSettle != nil {
				beforeSettle(c.sl.ID)
			}
			switch {
			case w >= 0 && vs[w].Outcome == "chosen":
				name := cands[w].item.Title
				if err := s.settleChosen(guarded(ctx, vs[w]), c.sl.ID, ids[w], name, by); errors.Is(err, ErrBusy) {
					continue
				} else if sourceFull(err) != nil {
					if err := s.holdFull(ctx, err, []int64{c.sl.ID}, ids[w], name, by); err != nil {
						return 0, 0, 0, err
					}
					held++
					continue
				} else if err != nil {
					return 0, 0, 0, err
				}
				chosen++
				s.addEvent(ctx, by, jobID, c.ti.ID, c.sl.ID, EventReleaseChosen, "Feed check chose "+name, noted(map[string]any{"release_id": ids[w]}, c.note))
				s.publish("slot", map[string]any{"id": c.sl.ID, "state": mediafiles.SlotChosen, "reason": "chose " + name})
				if s.OnChosen != nil {
					s.OnChosen(ctx, c.sl.ID, ids[w])
				}
			case w >= 0 && vs[w].Outcome == "held" && (c.sl.HeldReleaseID == nil || *c.sl.HeldReleaseID != ids[w] ||
				// The Release already held for the Slot changes kind of hold: a timed wait becomes a policy hold, or the reverse.
				vs[w].PolicyHold != (c.sl.NextTryAt == nil)):
				name := cands[w].item.Title
				// A Slot left looking for a stall-held Release is quiet: the feed check finds it again each time.
				if err := s.settleHeldFor(ctx, []int64{c.sl.ID}, ids[w], name, vs[w], by); errors.Is(err, ErrBusy) || errors.Is(err, errKeptLooking) {
					continue
				} else if err != nil {
					return 0, 0, 0, err
				}
				held++
				s.addEvent(ctx, by, jobID, c.ti.ID, c.sl.ID, EventReleaseHeld, "Feed check holding "+name, noted(heldData(ids[w], vs[w]), c.note))
				s.publish("slot", map[string]any{"id": c.sl.ID, "state": mediafiles.SlotHeld, "reason": holdingWhy(name, vs[w])})
			}
		}
		if !judgedMovie {
			for _, f := range fs {
				drops.add(f.src, f.item.Title, dropNotKept)
			}
		}
	}
	return chosen, held, stored, nil
}
