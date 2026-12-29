package discover

import (
	"context"
	"database/sql"
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// homeArrivalsMoreReads caps the extra reads of homeFirstArrivals: together
// with the first one, 12,000 files from the last two weeks.
const homeArrivalsMoreReads = 5

// homeFirstArrivals is homeArrivalsRows with each row at its item's first
// arrival (homeRedateBetterCopies). When a large batch of upgrades fills the
// whole read and leaves too few new titles for the row, it reads on through
// the files since cut, so a first copy from before the batch still shows.
func homeFirstArrivals(ctx context.Context, db *sql.DB, where string, args []any, cut string) ([]homeArrivalRow, error) {
	batch, err := homeArrivalsRows(ctx, db, where, args)
	if err != nil {
		return nil, err
	}
	var rows []homeArrivalRow
	sure := map[int64]bool{}
	for read := 1; ; read++ {
		// Nothing unread arrived after the last file read, so titles from after
		// it are sure of their place.
		last, more := cut, false
		if len(batch) == homeArrivalsLimit && batch[len(batch)-1].At > cut {
			last, more = batch[len(batch)-1].At, true
		}
		moved, err := homeRedateBetterCopies(ctx, db, batch)
		if err != nil {
			return nil, err
		}
		rows = append(rows, batch...)
		clear(sure)
		for _, r := range rows {
			if r.At >= last {
				sure[r.TitleID] = true
			}
		}
		if !more || !moved || len(sure) >= homeCardsMax || read > homeArrivalsMoreReads {
			break
		}
		next := append(append([]any{cut}, args...), read*homeArrivalsLimit)
		if batch, err = scanHomeArrivalRows(ctx, db, homeArrivalsFilesSQL(where, true)+" OFFSET ?", next...); err != nil {
			return nil, err
		}
	}
	// Newest first again; ties keep the query's order.
	slices.SortStableFunc(rows, func(a, b homeArrivalRow) int { return strings.Compare(b.At, a.At) })
	return rows, nil
}

// homeRedateBetterCopies gives each row the time its item first arrived: a
// better copy of an episode or movie you already had replaces the file, not
// the arrival, so it is not new on Just arrived and keeps its place in the
// row however old the copy gets. It says whether any row moved.
func homeRedateBetterCopies(ctx context.Context, db *sql.DB, rows []homeArrivalRow) (moved bool, err error) {
	var titles, items []int64
	seenTitle, seenItem := map[int64]bool{}, map[int64]bool{}
	for _, r := range rows {
		if !seenTitle[r.TitleID] {
			seenTitle[r.TitleID] = true
			titles = append(titles, r.TitleID)
		}
		if !seenItem[r.ItemID] {
			seenItem[r.ItemID] = true
			items = append(items, r.ItemID)
		}
	}
	if len(items) == 0 {
		return false, nil
	}
	first, err := mediafiles.FirstArrivals(ctx, db, titles, items)
	if err != nil {
		return false, err
	}
	for i, r := range rows {
		if at, ok := first[r.ItemID]; ok && at < r.At {
			rows[i].At, moved = at, true
		}
	}
	return moved, nil
}
