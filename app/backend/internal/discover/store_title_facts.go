package discover

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// titleFacts holds every Title's size, last activity and Versions, read in
// three queries, so listing all Titles does not query them once per Title.
type titleFacts struct {
	sizes    map[int64]int64
	activity map[int64]time.Time
	versions map[int64][]mediafiles.Version
	copies   map[int64]mediafiles.TitleCopy
	// resolutions are the resolutions a show's episode files are at, lowest first.
	resolutions map[int64][]int
	// showVersionsWithFiles counts the Versions of each show that have a
	// present file linked to an episode Slot.
	showVersionsWithFiles map[int64]int
	// extraCopies counts each title's extra copies: found videos of it that
	// are another copy of a movie or an episode it has a file for.
	extraCopies map[int64]int
}

type titleFactsKey struct{}

// WithTitleFacts reads the facts for the selected Titles and keeps them on ctx for View.
func WithTitleFacts(ctx context.Context, db database.Lister, selection mediafiles.TitleSelection) (context.Context, error) {
	f := &titleFacts{sizes: map[int64]int64{}, activity: map[int64]time.Time{}, versions: map[int64][]mediafiles.Version{}}
	rows, err := db.QueryContext(ctx, `SELECT v.title_id, COALESCE(SUM(f.size), 0) FROM files f JOIN versions v ON v.id = f.version_id JOIN titles t ON t.id = v.title_id WHERE f.state = 'present' AND (f.role != 'main' OR `+mediafiles.MainMediaSQL+`)`+selection.And("v.title_id")+` GROUP BY v.title_id`, selection.Args()...)
	if err != nil {
		return ctx, err
	}
	for rows.Next() {
		var id, n int64
		if err := rows.Scan(&id, &n); err != nil {
			rows.Close()
			return ctx, err
		}
		f.sizes[id] = n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return ctx, err
	}
	rows, err = db.QueryContext(ctx, `SELECT title_id, max(at) FROM (
		SELECT v.title_id, max(f.added_at) AS at FROM files f JOIN versions v ON v.id = f.version_id WHERE 1=1`+selection.And("v.title_id")+` GROUP BY v.title_id
		UNION ALL
		SELECT v.title_id, max(d.created_at) FROM downloads d, json_each(d.slot_ids) j JOIN slots s ON s.id = j.value
			JOIN versions v ON v.id = s.version_id WHERE 1=1`+selection.And("v.title_id")+` GROUP BY v.title_id)
		GROUP BY title_id`, selection.Args()...)
	if err != nil {
		return ctx, err
	}
	for rows.Next() {
		var id int64
		var at sql.NullString
		if err := rows.Scan(&id, &at); err != nil {
			rows.Close()
			return ctx, err
		}
		if t, err := time.Parse(database.TimeLayout, at.String); at.Valid && err == nil {
			f.activity[id] = t
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return ctx, err
	}
	vRows, err := db.QueryContext(ctx, `SELECT id, title_id, label, is_main, pick_rules_id, library_folder_id, folder_name, keep_up_to_date, edition, COALESCE(audio_languages, ''), new_episodes, four_k, ask_line, shared_folder
		FROM versions WHERE 1 = 1`+selection.And("title_id")+` ORDER BY title_id, is_main DESC, id`, selection.Args()...)
	if err != nil {
		return ctx, err
	}
	for vRows.Next() {
		var v mediafiles.Version
		var langs string
		var newEp sql.NullString
		if err := vRows.Scan(&v.ID, &v.TitleID, &v.Label, &v.IsMain, &v.PickRulesID, &v.LibraryFolderID, &v.FolderName, &v.KeepUpToDate, &v.Edition, &langs, &newEp, &v.FourK, &v.AskLine, &v.SharedFolder); err != nil {
			vRows.Close()
			return ctx, err
		}
		if langs != "" && langs != "[]" {
			_ = json.Unmarshal([]byte(langs), &v.AudioLanguages)
		}
		if newEp.Valid {
			s := newEp.String
			v.NewEpisodes = &s
		}
		f.versions[v.TitleID] = append(f.versions[v.TitleID], v)
	}
	if err := vRows.Err(); err != nil {
		vRows.Close()
		return ctx, err
	}
	vRows.Close()
	if f.copies, err = mediafiles.TitleCopies(ctx, db, selection); err != nil {
		return ctx, err
	}
	return context.WithValue(ctx, titleFactsKey{}, f), nil
}

// showResolutions reads, in one query, the resolutions each show has episode
// files at: the Library's Resolution filter for shows. Files missing from
// disk and files without a known resolution do not count.
func showResolutions(ctx context.Context, db database.Lister, selection mediafiles.TitleSelection) (map[int64][]int, error) {
	rows, err := db.QueryContext(ctx, `SELECT DISTINCT v.title_id, CAST(json_extract(f.quality, '$.resolution') AS INTEGER) AS r
		FROM files f JOIN versions v ON v.id = f.version_id JOIN titles t ON t.id = v.title_id
		WHERE t.kind = 'show' AND f.state = 'present' AND f.role = 'main' AND r > 0`+selection.And("v.title_id")+` ORDER BY 1, 2`, selection.Args()...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]int{}
	for rows.Next() {
		var id int64
		var r int
		if err := rows.Scan(&id, &r); err != nil {
			return nil, err
		}
		out[id] = append(out[id], r)
	}
	return out, rows.Err()
}

// showVersionsWithFiles reads, in one query, in how many Versions each show
// has a present file linked to an episode Slot: the Library's "More than one
// copy" filter matches a show with files in more than one.
func showVersionsWithFiles(ctx context.Context, db database.Lister, selection mediafiles.TitleSelection) (map[int64]int, error) {
	// EXISTS stops at a Version's first present file, so a big library reads
	// one Slot per Version instead of every episode.
	rows, err := db.QueryContext(ctx, `SELECT v.title_id, count(*) FROM versions v JOIN titles t ON t.id = v.title_id
		WHERE t.kind = 'show' AND EXISTS (SELECT 1 FROM slots s JOIN files f ON f.id = s.file_id
			WHERE s.version_id = v.id AND f.state = 'present')`+selection.And("v.title_id")+` GROUP BY v.title_id`, selection.Args()...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int{}
	for rows.Next() {
		var id int64
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

// ShowVersionsWithFiles is what WithShowResolutions read for one show; 0 for
// any other title, or when nothing was read.
func ShowVersionsWithFiles(ctx context.Context, titleID int64) int {
	if f := factsOf(ctx); f != nil {
		return f.showVersionsWithFiles[titleID]
	}
	return 0
}

// WithShowResolutions adds showResolutions to the title facts on ctx (from
// WithTitleFacts). Only the Library grid list reads them, so only it asks.
func WithShowResolutions(ctx context.Context, db database.Lister, selection mediafiles.TitleSelection) error {
	f := factsOf(ctx)
	if f == nil {
		return nil
	}
	var err error
	if selection.Holds("show") {
		if f.resolutions, err = showResolutions(ctx, db, selection); err != nil {
			return err
		}
		if f.showVersionsWithFiles, err = showVersionsWithFiles(ctx, db, selection); err != nil {
			return err
		}
	}
	f.extraCopies, err = extraCopies(ctx, db, selection)
	return err
}

// extraCopies reads, in one query, how many extra copies each title has:
// found videos still on disk, not left alone, kept for being another copy.
func extraCopies(ctx context.Context, db database.Lister, selection mediafiles.TitleSelection) (map[int64]int, error) {
	rows, err := db.QueryContext(ctx, `SELECT v.title_id, count(*) FROM files f JOIN versions v ON v.id = f.version_id
		WHERE f.origin = 'found' AND f.state = 'present' AND f.leftover_dismissed = 0
		AND f.leftover_reason IN ('movie_has_file', 'episode_has_file', 'bigger_file_same_episode', 'movie_more_than_one')
		AND NOT `+mediafiles.FillsListed("f")+selection.And("v.title_id")+` GROUP BY v.title_id`, selection.Args()...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int{}
	for rows.Next() {
		var id int64
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

// ExtraCopies is what WithShowResolutions read for one title's extra
// copies; 0 when it has none or nothing was read.
func ExtraCopies(ctx context.Context, titleID int64) int {
	if f := factsOf(ctx); f != nil {
		return f.extraCopies[titleID]
	}
	return 0
}

// ShowResolutions is what WithShowResolutions read for one show; nil for
// any other title, or when nothing was read.
func ShowResolutions(ctx context.Context, titleID int64) []int {
	if f := factsOf(ctx); f != nil {
		return f.resolutions[titleID]
	}
	return nil
}

func factsOf(ctx context.Context) *titleFacts {
	f, _ := ctx.Value(titleFactsKey{}).(*titleFacts)
	return f
}

// noDownloaderSQL reads a title's wanted Slot that no Downloader takes. The
// + keeps SQLite off the state index, which would walk every wanted Slot in
// the Library each time a title page opens.
const noDownloaderSQL = `SELECT s.last_reason FROM slots s JOIN items i ON i.id = s.item_id
		WHERE i.title_id = ? AND +s.state = 'wanted' AND s.last_reason LIKE '%Downloader is set up'
		AND NOT EXISTS (SELECT 1 FROM downloaders d WHERE d.removed = 0
			AND d.protocol = CASE WHEN s.last_reason LIKE '%Usenet Downloader%' THEN 'usenet' ELSE 'torrent' END) LIMIT 1`

// titleNoDownloader returns the protocol ("usenet", "torrent") a wanted Slot
// of the title could not be sent for because no Downloader takes it, while
// that is still so; "" when none.
func titleNoDownloader(ctx context.Context, q database.Querier, titleID int64) string {
	var reason string
	err := q.QueryRowContext(ctx, noDownloaderSQL, titleID).Scan(&reason)
	if err != nil {
		return ""
	}
	if strings.Contains(reason, "Usenet Downloader") {
		return "usenet"
	}
	return "torrent"
}

// MovieExtraCopies reads the same on-disk extra-copy counts for the Movies filter.
func MovieExtraCopies(ctx context.Context, db database.Lister, selection mediafiles.TitleSelection) (map[int64]int, error) {
	return extraCopies(ctx, db, selection)
}
