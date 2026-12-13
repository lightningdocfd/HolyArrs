package sources

import (
	"context"
	"errors"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// ErrAnnounceSource is returned for an announce whose Source is gone or is
// not taking Releases right now.
var ErrAnnounceSource = errors.New("the announce's Source is not taking Releases")

// OnAnnounce takes one Release an announcer posted, as a feed item of the
// rule's Source, and runs it through the same matching, judging and choosing
// as a feed check, so a chosen one reaches OnChosen and a Grab the same way.
// Only one announce is handled at a time, which keeps the seen check and the
// Slot picks in step. A name the Source already has is let go. A Release that
// names nothing wanted is not stored, so a busy channel cannot fill the
// Releases table. The link is fetched only when a Release is chosen, never
// for an announce that is let go.
func (s *Searcher) OnAnnounce(ctx context.Context, srcID int64, it Item, keys []string) (chosen, held int, err error) {
	if !s.on() {
		return 0, 0, nil
	}
	s.announceMu.Lock()
	defer s.announceMu.Unlock()
	now := time.Now().UTC()
	db := s.Store.Read()
	var src domain.Source
	if err := database.Get(ctx, db, "sources", srcID, &src); err != nil {
		return 0, 0, ErrAnnounceSource
	}
	// A paused Source whose wait is over takes Releases again, as in a feed check.
	if src.State != "enabled" && !(src.State == "paused" && src.PausedUntil != nil && !src.PausedUntil.After(now)) {
		return 0, 0, ErrAnnounceSource
	}
	drops := newFeedDrops()
	seen, refused, err := releaseSeen(ctx, db, src.ID, it.Title)
	if err != nil {
		return 0, 0, err
	}
	if seen {
		drops.add(src, it.Title, dropSeen)
		return 0, 0, nil
	}
	chosen, held, _, err = s.feedFound(ctx, domain.System, nil, []found{{src: src, item: it, keys: keys, relID: refused}}, drops, now)
	return chosen, held, err
}
