package library

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Two titles can both list one file, such as two movies in one folder that was
// never marked as shared, or a show whose folder lies inside another's.

const whyOwned = "kept: another title or copy in the Library has the same file"

// ownedElsewhere says a File is also a File, and not only a scan's note, of
// another Version in the Library. The Versions of title whole don't count: all
// of that title goes. When it can't be read the File counts as owned, so it
// stays.
func ownedElsewhere(ctx context.Context, db database.Querier, lf mediafiles.LibraryFolder, f mediafiles.File, whole int64) bool {
	owned, err := mediafiles.FileOfOthers(ctx, db, lf.ID, f, whole, FoldsCase(lf.Path))
	return err != nil || owned
}

// knownBesides adds to known, the files a scan of one title knows, those that
// other titles have in the title's folders. Otherwise the scan would take them
// for new ones of this title. A scan of the whole Library knows them already.
func knownBesides(ctx context.Context, db Reader, lf mediafiles.LibraryFolder, titleID int64, known map[string]bool) (map[string]bool, error) {
	if titleID == 0 {
		return known, nil
	}
	vs, err := database.Select[mediafiles.Version](ctx, db, "versions", "title_id = ? AND library_folder_id = ?", titleID, lf.ID)
	if err != nil {
		return nil, err
	}
	for _, v := range vs {
		n, err := readNeighbours(ctx, db, v.ID, lf.ID, lf.Path, v.FolderName)
		if err != nil {
			return nil, err
		}
		for rel := range n.files {
			known[strings.ToLower(rel)] = true
		}
	}
	return known, nil
}

// goingWith are the files a delete takes, by full path: the held ones and the
// sound files beside them, which are no copies that stay.
func goingWith(held []RemoveFile) map[string]bool {
	going := map[string]bool{}
	for _, h := range held {
		going[filepath.Join(h.root, filepath.FromSlash(h.Path))] = true
		for _, m := range h.Subtitles {
			if m.Sound && m.Skip == "" {
				going[filepath.Join(h.root, filepath.FromSlash(m.From))] = true
			}
		}
	}
	return going
}

// keepUsedSubtitles leaves the subtitles and sound files of a file that goes when another video
// with its name and another extension stays beside it: they are that one's too.
func keepUsedSubtitles(p *RemovePlan) {
	going := goingWith(p.Held)
	full := func(h RemoveFile) string { return filepath.Join(h.root, filepath.FromSlash(h.Path)) }
	stem := func(n string) string { return strings.TrimSuffix(n, filepath.Ext(n)) }
	for i, h := range p.Held {
		base := stem(filepath.Base(full(h)))
		if len(h.Subtitles) > 0 && mediaStays(filepath.Dir(full(h)), going, func(n string) bool { return strings.EqualFold(stem(n), base) }) {
			p.Held[i].Subtitles = nil
		}
	}
}
