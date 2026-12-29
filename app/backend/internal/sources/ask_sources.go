package sources

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// askAll asks every Source used for this kind of search; tv picks the Sources
// and categories for shows. A Source with tags is asked only for a title that
// shares one of them or whose Pick rules do; Pick rules with tags (ruleTags)
// ask only the Sources sharing one of those. A copy (versionID) in a Library
// folder that asks only tagged Sources also has that folder's tags and leaves
// untagged Sources out while any Source of the kind has one of them, usable
// for this search or not. When none has, the untagged Sources are asked too
// and note says so. When they have but this search has no Source left to ask
// (a Source taken through the Pick rules' tags counts), nobody is asked and
// note is the line that says why (keptApart tells the two apart). RSS Sources
// cannot be asked: what they still have for q.slots comes from feedLosers.
func (s *Searcher) askAll(ctx context.Context, r *jobs.Run, q Query, hand, tv bool, ti mediafiles.Title, versionID int64, ruleTags []string) (all []found, failures []string, answered int, skipped []skippedSource, note string, err error) {
	ruleTags = mediafiles.CleanTags(ruleTags) // Source tags are stored this way
	now := time.Now().UTC()
	srcs, err := database.Select[domain.Source](ctx, s.Store.Read(), "sources", anyState+" ORDER BY priority, id")
	if err != nil {
		return nil, nil, 0, nil, "", err
	}
	cp, err := s.copySourcesOf(ctx, ti, versionID, srcs)
	if err != nil {
		return nil, nil, 0, nil, "", err
	}
	lost, err := s.feedLosers(ctx, ti, versionID, q.slots, q.pass, ruleTags)
	if err != nil {
		return nil, nil, 0, nil, "", err
	}
	every := slices.Clone(srcs)
	srcs = slices.DeleteFunc(srcs, func(src domain.Source) bool {
		// Untagged Sources are no part of a search kept to tagged ones; nothing is said about them.
		return src.State == "disabled" || cp.only && len(src.Tags) == 0 || src.Format == "rss" || hand && !src.UseFor.HandSearch || !hand && !src.UseFor.AutoSearch || tv && !handlesTV(src) || q.Music && !handlesMusic(src) || !tv && !q.Music && !handlesMovies(src)
	})
	if cp.only && len(lost) == 0 && !slices.ContainsFunc(srcs, func(src domain.Source) bool {
		return cp.takes(src.Tags, ruleTags) && mediafiles.RulesTakeSource(src.Tags, ruleTags) && !pausedNow(src, now)
	}) {
		if line := cp.keptApartLine(every, ti.Kind, hand, now); line != "" {
			return nil, nil, 0, nil, line, nil
		}
	}
	if cp.passed && len(srcs) > 0 {
		note = folderTagsNote
	}
	for i, src := range srcs {
		if !q.pass.takes(src) {
			continue
		}
		has := strings.Join(src.Tags, ", ")
		if !cp.takes(src.Tags, ruleTags) {
			skipped = append(skipped, skippedSource{ID: src.ID, Name: src.Name, Why: tagsWhy + has + ") are not on this title"})
			continue
		}
		if !mediafiles.RulesTakeSource(src.Tags, ruleTags) && len(src.Tags) == 0 {
			skipped = append(skipped, skippedSource{ID: src.ID, Name: src.Name, Why: noTagsWhy + strings.Join(ruleTags, ", ")})
			continue
		}
		if !mediafiles.RulesTakeSource(src.Tags, ruleTags) {
			skipped = append(skipped, skippedSource{ID: src.ID, Name: src.Name, Why: tagsWhy + has + ") are not in the Pick rules' tags (" + strings.Join(ruleTags, ", ") + ")"})
			continue
		}
		if src.State == "paused" && (src.PausedUntil == nil || src.PausedUntil.After(now)) {
			why := "paused"
			if src.PauseReason != nil && *src.PauseReason != "" {
				why = *src.PauseReason
			}
			if b := BlockOf(src); b != "" {
				why = b
			}
			skipped = append(skipped, skippedSource{ID: src.ID, Name: src.Name, Why: why})
			continue
		}
		if !q.due(src.ID) {
			continue
		}
		_ = r.Progress(ctx, float64(i)/float64(len(srcs)+1), "searching "+src.Name)
		if s.onAsk != nil {
			s.onAsk(src.Name)
		}
		qq := q
		if q.Music {
			qq.Categories = musicCategories(src)
		} else if tv {
			qq.Categories = tvCategories(src)
		} else {
			qq.Categories = movieCategories(src)
		}
		cl, err := s.client(ctx, src)
		var items []Item
		var slowed error
		if err == nil {
			own := &dropTally{}
			qq.drops = own
			qq.hand = hand
			items, slowed, err = cl.searchNamed(ctx, qq, qq.other.n)
			q.drops.add(src.Name, own.take())
		}
		if err != nil {
			if ctx.Err() != nil {
				return nil, nil, 0, nil, "", ctx.Err()
			}
			if errors.Is(err, ErrNothingToSearch) {
				failures = append(failures, src.Name+": "+err.Error())
				skipped = append(skipped, skippedSource{ID: src.ID, Name: src.Name, Why: "nothing to search for"})
				continue
			}
			if errors.Is(err, errNotAsked) {
				continue
			}
			if q.byName && !slowsDown(err) {
				// An extra search it can't do is no fault. One that was only out
				// of reach is asked again next time.
				if failWhy(err) != KindDown {
					q.made(src.ID)
				}
				continue
			}
			failures = append(failures, src.Name+": "+err.Error())
			skipped = append(skipped, skippedSource{ID: src.ID, Name: src.Name, Why: failWhy(err)})
			s.pause(ctx, src, err)
			continue
		}
		answered++
		q.made(src.ID)
		// The title search worked, so earlier failures are over; a slow-down
		// on an other name then pauses the Source from a fresh count.
		s.recovered(ctx, src)
		if slowed != nil {
			s.pause(ctx, src, slowed)
		}
		for _, item := range items {
			all = append(all, found{src: src, item: item, keys: secretValues(cl.cfg)})
		}
	}
	// Last, so a Release a Source just listed wins over its stored copy.
	return append(all, lost...), failures, answered, skipped, note, nil
}

// skippedSource is a Source a search could not use: paused, or failed this
// time. Why is the pause reason or the kind of failure.
type skippedSource struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Why  string `json:"why"`
}

// failWhy names the kind of a Source failure in the pause reason words.
func failWhy(err error) string {
	var se *Error
	// A site's bot check or ban.
	//
	if errors.As(err, &se) && se.Detail != "" {
		return se.Detail
	}
	if errors.As(err, &se) && se.Kind != "" {
		return se.Kind
	}
	return KindDown
}

// noAnswer is the search_failed summary and data when no Source answered. ok
// is false when a Source answered or none was tried. failed is false when
// every Source was only paused: the search is written down but is not a
// failed job.
func noAnswer(failures []string, answered int, skipped []skippedSource) (reason string, data map[string]any, ok, failed bool) {
	if answered > 0 || len(skipped) == 0 {
		return "", nil, false, false
	}
	failed = len(failures) > 0
	tagsOnly := !failed
	if !failed {
		for _, k := range skipped {
			failures = append(failures, k.Name+": "+pauseWords(k.Why))
			tagsOnly = tagsOnly && isTagsWhy(k.Why)
		}
	}
	if tagsOnly {
		return "no Source takes this title's tags: " + strings.Join(failures, "; "), map[string]any{"sources": skipped}, true, false
	}
	return "no Source answered: " + strings.Join(failures, "; "), map[string]any{"sources": skipped}, true, failed
}

// endNoAnswer ends a search no Source answered. One HolyArrs runs on its own
// asks again in a few minutes while a Source is only out of reach: a missed
// nightly search runs as soon as the computer is on, before its VPN or
// Prowlarr is up, and would otherwise wait for the next night. Its later
// tries add nothing to History.
// Once it stops trying, its items count as searched when some Source works, so
// the nightly search moves on to titles that Source may have: tags or a refused
// login can last for months. After a short outage of their only Source this
// costs them one round. With no Source working they stay first in line.
func (s *Searcher) endNoAnswer(ctx context.Context, r *jobs.Run, by domain.Actor, titleID, slotID int64, reason string, data map[string]any, skipped []skippedSource, failed, person bool, items ...int64) error {
	down := !person && slices.ContainsFunc(skipped, func(k skippedSource) bool { return k.Why == KindDown })
	if !down || r.Job.Attempt <= 1 {
		s.addEvent(ctx, by, &r.Job.ID, titleID, slotID, EventSearchFailed, reason, data)
	}
	if down && r.Job.Attempt < r.Job.MaxAttempts {
		return r.Later(errors.New(reason))
	}
	if !person && sourceWorks(ctx, s.Store.Read()) {
		s.touchSearched(ctx, items...)
	}
	if failed {
		return errors.New(reason)
	}
	return nil
}

// givesTurn wraps a search so that one HolyArrs runs on its own gives up its
// turn when it ends in an error, such as a title or leftover file that cannot
// be read: what it looked for counts as searched, or it would be first in line
// every night. A search that is tried again later, or that found no working
// Source, keeps its turn (see endNoAnswer).
func (s *Searcher) givesTurn(search jobs.Handler) jobs.Handler {
	return func(ctx context.Context, r *jobs.Run) error {
		err := search(ctx, r)
		var later interface{ RetryAt() time.Time }
		hand, _ := r.Job.Params["by_hand"].(bool)
		if err == nil || ctx.Err() != nil || errors.As(err, &later) || hand || r.Job.Params["choose"] == false || r.Job.Subject == nil || !sourceWorks(ctx, s.Store.Read()) {
			return err
		}
		version, _ := r.Job.Params["version_id"].(float64)
		if items, readErr := searchedItems(ctx, s.Store.Read(), *r.Job.Subject, int64(version)); readErr == nil {
			s.touchSearched(ctx, items...)
		}
		return err
	}
}

// folderTagsNote is what a search says when its Library folder asks only tagged
// Sources and none of the Sources it can use has one of the tags.
const folderTagsNote = "No Source this search can use has this folder's tags, so Sources without the folder's tags were asked."

// keptApart says whether a search's note is the line of a search that asked
// nobody because its folder's tagged Sources cannot be asked.
func keptApart(note string) bool {
	return note != "" && note != folderTagsNote
}

// noted puts a search's note into the data of its Event.
func noted(data map[string]any, note string) map[string]any {
	if note == "" {
		return data
	}
	if data == nil {
		data = map[string]any{}
	}
	data["sources_note"] = note
	return data
}

// tagsWhy starts the reason a tagged Source was not asked, noTagsWhy the
// reason an untagged one was not asked by Pick rules that have tags.
const (
	tagsWhy   = "its tags ("
	noTagsWhy = "it has no tags, and the Pick rules only take Sources tagged "
)

// isTagsWhy says whether a Source was left out for its tags, not for a fault.
func isTagsWhy(why string) bool {
	return strings.HasPrefix(why, tagsWhy) || strings.HasPrefix(why, noTagsWhy)
}

// pauseWords says why a Source is paused in plain words.
func pauseWords(why string) string {
	if isTagsWhy(why) {
		return why
	}
	switch why {
	case KindRateLimited:
		return "slowed down"
	case KindDown:
		return "not reachable"
	case KindLoginRefused:
		return "login refused"
	case KindBroken, BlockSiteGone:
		return "setup broken"
	case BlockNoList:
		return "waiting for the site list"
	case KindBlocked:
		return "blocked"
	case BlockBotCheck:
		return "blocked by the site's bot check"
	case BlockSiteBan:
		return "the site refuses HolyArrs's address"
	}
	return "paused"
}

// droppedLine says how many id answers were left out as not the title, and
// from which Sources.
func droppedLine(n int, sources []string) string {
	what := "releases"
	if n == 1 {
		what = "release"
	}
	return fmt.Sprintf("Left out %d %s from %s: the Source ignored the id and sent other titles", n, what, strings.Join(sources, ", "))
}

// refusedData records how many Releases the Pick rules turned down, so the
// requester can be told why nothing came. A missing download client is
// staff business and is left out.
func refusedData(found int, blocked string) map[string]any {
	if blocked != "" {
		return nil
	}
	return map[string]any{"found": found}
}
