package mediafiles

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// savedTrailer is a title's row in saved_trailers.
type savedTrailer struct {
	State  string
	Path   string
	Key    string
	Height int
	Size   int64
}

func readSavedTrailer(ctx context.Context, db database.Querier, titleID int64) (savedTrailer, bool, error) {
	var s savedTrailer
	err := db.QueryRowContext(ctx, "SELECT state, path, video_key, height, size FROM saved_trailers WHERE title_id = ?", titleID).
		Scan(&s.State, &s.Path, &s.Key, &s.Height, &s.Size)
	if errors.Is(err, sql.ErrNoRows) {
		return s, false, nil
	}
	return s, err == nil, err
}

func writeSavedTrailer(ctx context.Context, st *database.Store, titleID int64, s savedTrailer) error {
	return st.Write(ctx, func(tx *sql.Tx) error {
		// The title may have been removed while its trailer was on the way.
		_, err := tx.ExecContext(ctx, `INSERT INTO saved_trailers (title_id, state, path, video_key, height, size, tried_at)
			SELECT id, ?, ?, ?, ?, ?, ? FROM titles WHERE id = ?
			ON CONFLICT (title_id) DO UPDATE SET state = excluded.state, path = excluded.path,
			video_key = excluded.video_key, height = excluded.height, size = excluded.size, tried_at = excluded.tried_at`,
			s.State, s.Path, s.Key, s.Height, s.Size, database.FormatTime(time.Now().UTC()), titleID)
		return err
	})
}

func forgetSavedTrailer(ctx context.Context, st *database.Store, titleID int64) error {
	return st.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "DELETE FROM saved_trailers WHERE title_id = ?", titleID)
		return err
	})
}

// writableFolders are the title's folders HolyArrs may change (never a
// look-only one), with each one's Library folder.
func writableFolders(ctx context.Context, db database.Lister, titleID int64) (roots, folders []string, err error) {
	rows, err := db.QueryContext(ctx, `SELECT lf.path, v.folder_name FROM versions v JOIN library_folders lf ON lf.id = v.library_folder_id
		WHERE v.title_id = ? AND lf.stand_in = 0 AND lf.look_only = 0`, titleID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var root, folder string
		if err := rows.Scan(&root, &folder); err != nil {
			return nil, nil, err
		}
		roots = append(roots, filepath.Clean(root))
		if folder != "" {
			folders = append(folders, filepath.Join(root, folder))
		}
	}
	return roots, folders, rows.Err()
}

// trailerTitle is what saving a title's trailer needs.
type trailerTitle struct {
	ID       int64
	Kind     string
	Name     string
	TMDB     string
	Language string
	// Folder is the main Version's folder ("" for a movie lying loose in
	// its Library folder), Video the movie's main file.
	Folder, Video string
}

// readTrailerTitle answers a movie or show that has files here; false when
// it has none, or no TMDB id to find a trailer by.
func readTrailerTitle(ctx context.Context, db database.Querier, titleID int64) (trailerTitle, bool, error) {
	t := trailerTitle{ID: titleID}
	var root, folder, rel, tvdb, tvmaze string
	err := db.QueryRowContext(ctx, `SELECT t.kind, t.name, COALESCE(json_extract(t.source_ids, '$.tmdb'), ''),
		COALESCE(json_extract(t.source_ids, '$.tvdb'), ''), COALESCE(json_extract(t.source_ids, '$.tvmaze'), ''),
		COALESCE(t.original_language, ''), lf.path, v.folder_name, f.relative_path
		FROM titles t JOIN versions v ON v.title_id = t.id JOIN library_folders lf ON lf.id = v.library_folder_id
		JOIN files f ON f.version_id = v.id AND f.state = 'present' AND f.role = 'main'
		WHERE t.id = ? AND t.kind IN ('movie', 'show') AND t.state <> 'removed' AND lf.stand_in = 0 AND lf.look_only = 0
		ORDER BY v.is_main DESC, v.id, f.size DESC LIMIT 1`, titleID).
		Scan(&t.Kind, &t.Name, &t.TMDB, &tvdb, &tvmaze, &t.Language, &root, &folder, &rel)
	if errors.Is(err, sql.ErrNoRows) {
		return t, false, nil
	}
	if err != nil {
		return t, false, err
	}
	t.TMDB = TrustedTMDB(t.Kind, t.TMDB, tvdb, tvmaze)
	if folder != "" {
		t.Folder = filepath.Join(root, folder)
	}
	t.Video = filepath.Join(root, filepath.FromSlash(rel))
	return t, t.TMDB != "" && (t.Folder != "" || t.Kind == "movie"), nil
}

// trailerRetry is how long a title with no trailer, or a failed one, rests.
const trailerRetry = 14 * 24 * time.Hour

// trailersWanted lists up to limit titles of kind with files and no trailer
// looked at yet (or not for a while), newest in the Library first.
func trailersWanted(ctx context.Context, db database.Lister, kind string, limit int) ([]int64, error) {
	rows, err := db.QueryContext(ctx, `SELECT t.id FROM titles t LEFT JOIN saved_trailers s ON s.title_id = t.id
		WHERE t.kind = ? AND t.state <> 'removed' AND COALESCE(json_extract(t.source_ids, '$.tmdb'), '') <> ''
		AND NOT (t.kind = 'show' AND json_extract(t.source_ids, '$.tmdb') IN (COALESCE(json_extract(t.source_ids, '$.tvdb'), ''), COALESCE(json_extract(t.source_ids, '$.tvmaze'), '')))
		AND (s.title_id IS NULL OR (s.state IN ('none', 'failed') AND s.tried_at < ?))
		AND EXISTS (SELECT 1 FROM versions v JOIN library_folders lf ON lf.id = v.library_folder_id
			JOIN files f ON f.version_id = v.id AND f.state = 'present' AND f.role = 'main'
			WHERE v.title_id = t.id AND lf.stand_in = 0 AND lf.look_only = 0 AND (v.folder_name <> '' OR t.kind = 'movie'))
		ORDER BY t.id DESC LIMIT ?`, kind, database.FormatTime(time.Now().UTC().Add(-trailerRetry)), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
