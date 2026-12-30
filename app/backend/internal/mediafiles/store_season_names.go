package mediafiles

import (
	"context"
	"database/sql"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// AddSeasonNames gives the shows among refs the real names of their seasons,
// so a name that gives a season by its name finds its show. A failed read
// leaves the refs as they are and returns false.
func AddSeasonNames(ctx context.Context, q database.Lister, refs []TitleRef) bool {
	parts, err := database.Select[Part](ctx, q, "parts", "kind = 'season' AND name <> ''")
	if err != nil {
		return false
	}
	byTitle := map[int64][]Part{}
	for _, p := range parts {
		byTitle[p.TitleID] = append(byTitle[p.TitleID], p)
	}
	for i := range refs {
		if refs[i].Kind == "show" {
			refs[i].NameSeasons(byTitle[refs[i].ID])
		}
	}
	return true
}

// WithSeasonNames is the show with the names of its seasons; a failed read
// gives none.
func WithSeasonNames(ctx context.Context, q database.Lister, show TitleRef) TitleRef {
	if parts, err := PartsOfTitle(ctx, q, show.ID); err == nil {
		show.NameSeasons(parts)
	}
	return show
}

// ShowOfVersion is the show a Version is of, with its other names and the
// real names of its seasons, for reading the names of its files; ShowOfSlot is
// the show a Slot is of. A failed read gives a show with no names.
func ShowOfVersion(ctx context.Context, q database.Lister, versionID int64) TitleRef {
	return showWhere(ctx, q, "id = (SELECT title_id FROM versions WHERE id = ?)", versionID)
}

// ShowOfSlot is ShowOfVersion for a Slot.
func ShowOfSlot(ctx context.Context, q database.Lister, slotID int64) TitleRef {
	return showWhere(ctx, q, "id = (SELECT i.title_id FROM slots s JOIN items i ON i.id = s.item_id WHERE s.id = ?)", slotID)
}

func showWhere(ctx context.Context, q database.Lister, where string, id int64) TitleRef {
	ts, err := database.Select[Title](ctx, q, "titles", where, id)
	if err != nil || len(ts) == 0 {
		return TitleRef{Kind: "show"}
	}
	return WithSeasonNames(ctx, q, TitleRef{ID: ts[0].ID, Name: ts[0].SearchName(), Aliases: ts[0].SearchAliases(), Kind: "show"})
}

// ForgetSeasonWordsTx drops the names a person gave a show's seasons. It runs
// when the details come from another source or in another episode order, which
// may count the seasons another way: a name left on the wrong season would bring wrong episodes.
func ForgetSeasonWordsTx(tx *sql.Tx, titleID int64) error {
	_, err := tx.Exec("UPDATE parts SET other_names = '[]' WHERE title_id = ? AND kind = 'season' AND other_names != '[]'", titleID)
	return err
}
