package mediafiles

import (
	"context"
	"path/filepath"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// LinkedPaths lists the full paths of every file known in the Versions that
// got a link to a download's file inside says yes to. It goes by the path the
// import linked to, not by the download: a cross-seed, another Downloader or a
// later grab can hold the same files. All files of those Versions count, also
// ones marked missing or that fill no Slot any more, since a rename or a match
// by hand changes the path the import wrote down. That path counts too: the
// link may still be there after its Title or Slot is gone.
func LinkedPaths(ctx context.Context, db database.Lister, links []PlacedLink, inside func(source string) bool) ([]string, error) {
	var versions []int64
	var out []string
	for _, l := range links {
		if !inside(l.Source) {
			continue
		}
		if l.VersionID != 0 {
			versions = append(versions, l.VersionID)
		}
		if l.Target != "" {
			out = append(out, l.Target)
		}
	}
	if len(versions) == 0 {
		return out, nil
	}
	rows, err := db.QueryContext(ctx, `SELECT lf.path, f.relative_path FROM files f JOIN versions v ON v.id = f.version_id
		JOIN library_folders lf ON lf.id = v.library_folder_id
		WHERE f.state IN ('present', 'missing') AND f.version_id IN (SELECT value FROM json_each(?))`, idsJSON(versions))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var root, rel string
		if err := rows.Scan(&root, &rel); err != nil {
			return nil, err
		}
		out = append(out, filepath.Join(root, filepath.FromSlash(rel)))
	}
	return out, rows.Err()
}

// PlacedLink is a link an import put in the Library: the download's file, where
// the link went, and the Version it fills (0 when its Slot is gone).
type PlacedLink struct {
	Source, Target string
	VersionID      int64
}

// LinksPlaced says whether any import placed a link.
func LinksPlaced(ctx context.Context, db database.Querier) (placed bool, err error) {
	err = db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM imports WHERE instr(result, '"linked":true') > 0)`).Scan(&placed)
	return placed, err
}

// PlacedLinks lists the files of every import that placed links. Only those are
// read, so without any this costs next to nothing.
func PlacedLinks(ctx context.Context, db database.Lister) ([]PlacedLink, error) {
	rows, err := db.QueryContext(ctx, `SELECT DISTINCT json_extract(p.value, '$.source_file'), COALESCE(json_extract(p.value, '$.target_path'), ''), COALESCE(s.version_id, 0)
		FROM imports i, json_each(i.plan) p LEFT JOIN json_each(p.value, '$.target_slot_ids') t LEFT JOIN slots s ON s.id = t.value
		WHERE instr(i.result, '"linked":true') > 0`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PlacedLink
	for rows.Next() {
		var l PlacedLink
		if err := rows.Scan(&l.Source, &l.Target, &l.VersionID); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}
