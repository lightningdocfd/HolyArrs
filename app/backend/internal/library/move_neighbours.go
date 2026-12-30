package library

import (
	"context"
	"database/sql"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// neighbours is what other Versions in the Library have in a Version's folder:
// the movies of a collection, a second copy, a show with its folder inside this
// one. A move leaves all of it where it is. Paths are relative to the
// Library folder, as FolderKey spells them.
type neighbours struct {
	fold    bool            // the disk ignores case
	dirs    []string        // their folders inside this one
	files   map[string]bool // their files, without what a scan only noted
	beside  bool            // they have something here outside dirs
	flagged bool            // the Library says the folder is shared
}

// readNeighbours finds the neighbours of Version id in folder of the Library
// folder lf at root.
func readNeighbours(ctx context.Context, db database.Lister, id, lf int64, root, folder string) (neighbours, error) {
	n := neighbours{files: map[string]bool{}}
	if folder == "" {
		return n, nil
	}
	n.fold = FoldsCase(root)
	all, err := mediafiles.Neighbours(ctx, db, id, lf, folder)
	if err != nil {
		return n, err
	}
	for _, o := range all {
		if o.VersionID == id {
			n.flagged = o.Shared
			continue
		}
		if o.Path == "" {
			n.dirs = append(n.dirs, FolderKey(o.Folder, n.fold))
			continue
		}
		same := sameFolderName(o.Folder, folder, true)
		if o.Note && !same {
			continue // a scan of an outer folder notes files that are not its title's
		}
		rel := FolderKey(o.Path, n.fold)
		if !o.Note {
			n.files[rel] = true
		}
		n.beside = n.beside || !n.inside(rel)
	}
	return n, nil
}

// inside says rel is one of the neighbours' own folders, or in one.
func (n neighbours) inside(rel string) bool {
	return slices.ContainsFunc(n.dirs, func(d string) bool { return rel == d || strings.HasPrefix(rel, d+"/") })
}

// movieJoins says whether a movie may go into the folder of the same name that
// Versions used have in the new Library folder. It may when that one is marked
// as shared, as by the movies that moved before it. It may also when all its
// files are there and gone from here: until 1.4.15 the move of another movie
// took them along.
func movieJoins(ctx context.Context, db database.Lister, p MovePlan, used []mediafiles.Version) (bool, error) {
	if !slices.ContainsFunc(used, func(v mediafiles.Version) bool { return !v.SharedFolder }) {
		return true, nil
	}
	files, err := database.Select[mediafiles.File](ctx, db, "files", "version_id = ? AND state IN ('present','missing') AND NOT (origin = 'found' AND slot_ids = '[]')", p.VersionID)
	return err == nil && len(files) > 0 && !slices.ContainsFunc(files, func(f mediafiles.File) bool {
		rel := filepath.FromSlash(f.RelativePath)
		return !MoveStep{From: filepath.Join(p.fromRoot, rel), To: filepath.Join(p.toRoot, rel), size: f.Size}.movedBefore()
	}), err
}

// leave writes down what a move means for the neighbours, before the Version
// gets its new folder. A movie that leaves other movies takes the mark of a
// shared folder along, so the next of them can follow; one that is alone from
// now on loses it, so scans look in its folder again. A scan's notes that
// say something untrue now go: notes on this Version of files that stay, and
// notes on those in the new folder of a File that arrives.
func (p MovePlan) leave(tx *sql.Tx) error {
	if !p.joined {
		if err := mediafiles.ShareIfOthers(tx, p.VersionID); err != nil {
			return err
		}
	} else {
		if err := mediafiles.ShareWithMovies(tx, p.VersionID, p.toID, p.ToFolderName); err != nil {
			return err
		}
		for _, st := range p.Steps {
			rel, err := filepath.Rel(p.toRoot, st.To)
			if err != nil {
				return err
			}
			if err := mediafiles.DropNotesAt(tx, p.toID, filepath.ToSlash(rel)); err != nil {
				return err
			}
		}
	}
	for _, id := range p.notes {
		if err := mediafiles.DropNote(tx, id); err != nil {
			return err
		}
	}
	return nil
}

// splitPart follows the name a movie split over several files has in all of
// them (cd1, disc 2, pt3). "Part 2" can be another movie.
var (
	splitEnd  = regexp.MustCompile(`(?i)[ ._-]+(cd|disc|disk|pt)[ ._-]?\d+$`)
	splitPart = regexp.MustCompile(`(?i)^[ ._-]+(cd|disc|disk|pt)[ ._-]?\d+[.-]`)
)

// ownRest says which files in the old folder go with the Version besides its
// Files. nil is all of them. In a folder with others' files, or one marked as
// shared that holds a video nobody knows, only what is named after its Files
// goes, and folders in which it has a File and nobody else has.
func (n neighbours) ownRest(p MovePlan) func(string) bool {
	if !n.beside && !n.flagged {
		return nil
	}
	own, dirs, going := map[string]bool{}, []string{}, map[string]bool{}
	for _, st := range p.Steps {
		going[st.From] = true
	}
	for _, st := range p.Steps {
		in, err := filepath.Rel(p.FromDir, st.From)
		if err != nil {
			continue
		}
		if top, _, sub := strings.Cut(filepath.ToSlash(in), "/"); sub {
			if d := filepath.Join(p.FromDir, top); !n.has(p, d) {
				dirs = append(dirs, d)
				continue
			}
		}
		dir, base := filepath.Dir(st.From), strings.TrimSuffix(filepath.Base(st.From), filepath.Ext(st.From))
		video := importer.IsVideo(filepath.Ext(st.From))
		if mediaStays(dir, going, func(name string) bool {
			// A video's own sound file is no copy of it.
			return !(video && isSoundFile(name)) && strings.EqualFold(strings.TrimSuffix(name, filepath.Ext(name)), base)
		}) {
			continue // a copy of the same name stays and uses them
		}
		if video {
			ents, _ := os.ReadDir(dir)
			for _, name := range besideSound(base, ents, false) {
				own[filepath.Join(dir, name)] = true
			}
		}
		if rel, err := filepath.Rel(p.fromRoot, st.From); err == nil {
			for _, sub := range slices.Concat(besideSubtitles(p.fromRoot, filepath.ToSlash(rel))...) {
				own[filepath.Join(p.fromRoot, filepath.FromSlash(sub))] = true
			}
		}
		whole := splitEnd.ReplaceAllString(base, "")
		for _, d := range []string{dir, filepath.Join(dir, "metadata")} {
			ents, _ := os.ReadDir(d)
			for _, e := range ents {
				full := filepath.Join(d, e.Name())
				end, ok := endOf(e.Name(), base)
				ext := path.Ext(end)
				switch {
				case ok && e.IsDir() && end == ".trickplay":
					dirs = append(dirs, full)
				case ok && (fileExtra.MatchString(end) || end == ".lrc" || importer.IsVideo(ext) && slices.Contains(extraVideoEnds, strings.TrimSuffix(end, ext))):
					own[full] = true
				case whole != base:
					end, ok = endOf(e.Name(), whole)
					part := splitPart.FindString(end)
					if ok && !e.IsDir() && (part != "" || fileExtra.MatchString(end)) && !n.named(p, filepath.Join(dir, whole+strings.TrimRight(part, ".-"))) {
						own[full] = true
					}
				}
			}
		}
	}
	is := func(f string) bool {
		return going[f] || own[f] && !n.has(p, f) || slices.ContainsFunc(dirs, func(d string) bool { return f == d || strings.HasPrefix(f, d+string(filepath.Separator)) })
	}
	if !n.beside && !foreignVideo(p.FromDir, is) {
		return nil
	}
	return is
}

// noteCheck says which of the files a scan only noted on a Version stay in the
// old folder: a neighbour has them, or ownRest would leave them. It is asked
// after the Version's own Files are in the plan.
type noteCheck struct {
	read bool
	own  func(string) bool
}

func (c *noteCheck) stays(p MovePlan, f mediafiles.File) bool {
	if f.Origin != "found" || len(f.SlotIDs) > 0 {
		return false
	}
	if !c.read {
		c.read, c.own = true, p.near.ownRest(p)
	}
	full := filepath.Join(p.fromRoot, filepath.FromSlash(f.RelativePath))
	return p.near.inside(FolderKey(f.RelativePath, p.near.fold)) || p.near.has(p, full) || c.own != nil && !c.own(full)
}

// endOf is what follows base in name, in lower case.
func endOf(name, base string) (string, bool) {
	if len(name) <= len(base) || !strings.EqualFold(name[:len(base)], base) {
		return "", false
	}
	return strings.ToLower(name[len(base):]), true
}

// has says a neighbour has the file full, or one in the folder full.
func (n neighbours) has(p MovePlan, full string) bool {
	rel, err := filepath.Rel(p.fromRoot, full)
	if err != nil {
		return true
	}
	rel = FolderKey(filepath.ToSlash(rel), n.fold)
	for f := range n.files {
		if f == rel || strings.HasPrefix(f, rel+"/") {
			return true
		}
	}
	return false
}

// named says a neighbour has a file called full, whatever its extension.
func (n neighbours) named(p MovePlan, full string) bool {
	rel, err := filepath.Rel(p.fromRoot, full)
	if err != nil {
		return true
	}
	for f := range n.files {
		if strings.EqualFold(strings.TrimSuffix(f, path.Ext(f)), filepath.ToSlash(rel)) {
			return true
		}
	}
	return false
}

// foreignVideo says a folder holds a video that is no extra, or a link, besides
// what is the Version's own.
func foreignVideo(dir string, own func(string) bool) bool {
	ents, err := os.ReadDir(dir)
	return err != nil || slices.ContainsFunc(ents, func(e os.DirEntry) bool {
		ok, _ := movesWithMovie(dir, e)
		return !ok && !own(filepath.Join(dir, e.Name()))
	})
}

// clearNeighbours reads the neighbours for clearing the old folder. A plan from
// a try that was cut off, perhaps by an older version, does not know them. The
// mark on the Version can be gone by now, so the plan's counts too.
func (s *Service) clearNeighbours(ctx context.Context, p MovePlan) (neighbours, error) {
	rel, err := filepath.Rel(p.fromRoot, p.FromDir)
	if err != nil {
		return neighbours{}, err
	}
	db := s.Store.Read()
	lf, err := mediafiles.LibraryFolderAt(ctx, db, p.fromRoot)
	if err != nil {
		return neighbours{}, err
	}
	n, err := readNeighbours(ctx, db, p.VersionID, lf, p.fromRoot, filepath.ToSlash(rel))
	n.flagged = n.flagged || p.near.flagged
	return n, err
}

// moveRest moves what is still in a Version folder after its Files moved,
// as a whole-folder move would, but nothing of its neighbours. It never
// replaces a file; one it cannot move stays where it is and is listed, after
// those in stay.
func moveRest(p MovePlan, stay []string, n neighbours, there func() error) (int, []string) {
	moved, left := 0, stay
	own := n.ownRest(p)
	_ = filepath.WalkDir(p.FromDir, func(from string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if rel, err := filepath.Rel(p.fromRoot, from); err != nil || n.inside(FolderKey(filepath.ToSlash(rel), n.fold)) {
				return filepath.SkipDir
			}
			return nil
		}
		if slices.Contains(stay, from) {
			return nil
		}
		if own != nil && !own(from) {
			if !n.beside {
				left = append(left, from) // nobody in the Library has it: say that it stays
			}
			return nil
		}
		rel, err := filepath.Rel(p.FromDir, from)
		if err != nil || !filepath.IsLocal(rel) {
			return nil
		}
		to := filepath.Join(p.ToDir, rel)
		if !importer.InsideReal(p.fromRoot, from) || !importer.InsideReal(p.toRoot, to) {
			left = append(left, from)
			return nil
		}
		if err := moveOver(from, to, there); err != nil {
			left = append(left, from)
			return nil
		}
		moved++
		return nil
	})
	return moved, left
}
