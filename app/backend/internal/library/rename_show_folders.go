package library

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A rename with show folders on also moves each show to the folder the
// show folder pattern gives. The episodes move one by one through the
// rename journal, then one folder step carries the rest of the old folder
// (artwork, .nfo, notes), points every stored path at the new folder and
// removes the old one once empty. Anything that could split a show or move
// files that are not its own keeps the folder where it is.

// showFolderScanLimit is how many entries a show folder may hold before it
// is left alone as too large to check.
const showFolderScanLimit = 20000

// folderChoice is a Version's new show folder, or why it keeps its own.
type folderChoice struct{ to, kept string }

// showFolderPlan is the state one plan shares across its shows: every
// stored folder (Library folder -> lowercase folder -> Version ids) and the
// new folders given out so far.
type showFolderPlan struct {
	folders map[int64]map[string][]int64
	claimed map[string]int64
	busy    map[int64]mediafiles.FolderBusy // of the Versions whose folder would move
	saves   map[int64]int                   // open subtitle saves of the same Versions
}

// preloadBusy loads found files, pending rename steps, and open subtitle saves
// in three indexed batch queries for all show Versions whose folder would move.
func (p *showFolderPlan) preloadBusy(ctx context.Context, db Reader, ns mediafiles.NamingSettings, titles []mediafiles.Title, rows *planRows) error {
	var candIDs []int64
	for _, t := range titles {
		if t.Kind != "show" {
			continue
		}
		for _, v := range rows.versionsByTitle[t.ID] {
			lf, ok := rows.folders[v.LibraryFolderID]
			if !ok || lf.LookOnly || lf.StandIn || lf.Flat || v.FolderName == "" {
				continue
			}
			if wantShowFolder(ns, t, v) != v.FolderName {
				candIDs = append(candIDs, v.ID)
			}
		}
	}
	busy, err := mediafiles.ShowFoldersBusyBatch(ctx, db, candIDs)
	if err != nil {
		return err
	}
	saves, err := openSubtitleSavesByVersion(ctx, db, candIDs)
	if err != nil {
		return err
	}
	p.busy, p.saves = busy, saves
	return nil
}

func wantShowFolder(ns mediafiles.NamingSettings, t mediafiles.Title, v mediafiles.Version) string {
	year := 0
	if t.Year != nil {
		year = *t.Year
	}
	nf := mediafiles.ShowFolderIn(ns, mediafiles.NameFacts{Title: t.Name, Year: year, TMDB: t.SourceIDs["tmdb"], TVDB: t.SourceIDs["tvdb"], TVmaze: t.SourceIDs["tvmaze"], IMDB: t.SourceIDs["imdb"]})
	// A second copy keeps the [label] that tells its folder apart.
	if l := " [" + v.Label + "]"; !v.IsMain && v.Label != "" && strings.HasSuffix(path.Base(v.FolderName), l) {
		nf += l
	}
	return nf
}

// newShowFolderPlan reads every live Version's folder once, so a plan over
// thousands of shows makes no query per show for them.
func newShowFolderPlan(ctx context.Context, db Reader) (*showFolderPlan, error) {
	folders, err := liveFolderIndex(ctx, db)
	return &showFolderPlan{folders: folders, claimed: map[string]int64{}}, err
}

// usedByOther says whether another Version's folder is folder or one of
// its parents, in any case.
func (p *showFolderPlan) usedByOther(lf, version int64, folder string) bool {
	for f := strings.ToLower(folder); f != "." && f != "" && f != "/"; f = path.Dir(f) {
		for _, id := range p.folders[lf][f] {
			if id != version {
				return true
			}
		}
	}
	return false
}

// plan plans one show's Files with its folders moved where they can be.
func (p *showFolderPlan) plan(ctx context.Context, db Reader, ns mediafiles.NamingSettings, t mediafiles.Title, files []mediafiles.File, claimed map[string]int64, rows *planRows) ([]RenameStep, error) {
	vs := rows.versionsByTitle[t.ID]
	choices := map[int64]folderChoice{}
	roots := map[int64]string{}
	for _, v := range vs {
		c, root := p.choose(ns, t, v, rows)
		if c.to != "" || c.kept != "" {
			choices[v.ID], roots[v.ID] = c, root
		}
	}
	steps, err := planTitle(ctx, db, ns, t, files, claimed, choices, rows)
	if err != nil {
		return nil, err
	}
	redo := false
	for _, v := range vs {
		c := choices[v.ID]
		if c.to == "" {
			continue
		}
		if why := folderMoves(steps, v, roots[v.ID]); why != "" {
			choices[v.ID] = folderChoice{kept: "the folder keeps its name " + path.Base(v.FolderName) + ": " + why}
			redo = true
		}
	}
	if redo {
		if steps, err = planTitle(ctx, db, ns, t, files, claimed, choices, rows); err != nil {
			return nil, err
		}
	}
	// One row per show is enough to say why its folder stays.
	out := steps[:0]
	shown := map[int64]bool{}
	for _, st := range steps {
		if st.To == "" && st.FolderKept != "" && st.Skip == st.FolderKept {
			if shown[st.VersionID] {
				continue
			}
			shown[st.VersionID] = true
		}
		out = append(out, st)
	}
	for _, v := range vs {
		if c := choices[v.ID]; c.to != "" {
			p.claimed[showFolderKey(v.LibraryFolderID, c.to)] = v.ID
		}
	}
	return out, nil
}

// choose is a Version's new show folder, or why it keeps its name; both
// empty when nothing would change. root is its Library folder.
func (p *showFolderPlan) choose(ns mediafiles.NamingSettings, t mediafiles.Title, v mediafiles.Version, rows *planRows) (folderChoice, string) {
	lf, ok := rows.folders[v.LibraryFolderID]
	if !ok || lf.LookOnly || lf.StandIn || lf.Flat || v.FolderName == "" {
		return folderChoice{}, ""
	}
	nf := wantShowFolder(ns, t, v)
	old := v.FolderName
	if nf == old {
		return folderChoice{}, ""
	}
	if why := p.folderBlocked(lf, v, old, nf, rows); why != "" {
		return folderChoice{kept: "the folder keeps its name " + path.Base(old) + ": " + why}, lf.Path
	}
	return folderChoice{to: nf}, lf.Path
}

// folderBlocked says why a show folder cannot move from old to nf, or "".
func (p *showFolderPlan) folderBlocked(lf mediafiles.LibraryFolder, v mediafiles.Version, old, nf string, rows *planRows) string {
	root := lf.Path
	oldAbs, newAbs := filepath.Join(root, filepath.FromSlash(old)), filepath.Join(root, filepath.FromSlash(nf))
	lo, ln := strings.ToLower(old), strings.ToLower(nf)
	switch {
	case v.SharedFolder:
		return "it is shared with files of other titles"
	case !filepath.IsLocal(filepath.FromSlash(old)) || !filepath.IsLocal(filepath.FromSlash(nf)):
		return "the new name would leave the Library folder"
	case lo != ln && (strings.HasPrefix(ln+"/", lo+"/") || strings.HasPrefix(lo+"/", ln+"/")):
		return "the new folder would sit inside the old one, or the old one inside the new"
	case p.usedByOther(lf.ID, v.ID, old):
		return "another show or copy uses the folder " + path.Base(old)
	case p.usedByOther(lf.ID, v.ID, nf):
		return "another show or copy already uses the folder " + path.Base(nf)
	}
	if other, ok := p.claimed[showFolderKey(lf.ID, nf)]; ok && other != v.ID {
		return "another show in this rename gets the folder " + path.Base(nf)
	}
	if why := importer.PathTooLong(newAbs); why != "" {
		return why
	}
	if !rows.statRootOK(root) {
		return "the Library folder cannot be reached"
	}
	fi, err := os.Lstat(oldAbs)
	switch {
	case err != nil:
		return "the folder is not on disk"
	case fi.Mode()&os.ModeSymlink != 0:
		return "the folder is a link"
	case !fi.IsDir():
		return "it is not a folder"
	case !rows.insideReal(root, oldAbs) || !rows.insideReal(root, filepath.Dir(newAbs)):
		return "a link leads the folder or its new name outside the Library folder"
	}
	if other, err := os.Stat(newAbs); err == nil && !os.SameFile(fi, other) {
		return "a folder named " + path.Base(nf) + " is already there"
	}
	switch b := p.busy[v.ID]; {
	case b.Found != "":
		return "it holds " + path.Base(b.Found) + ", found on disk, not imported or adopted"
	case b.Pending > 0:
		return "an earlier rename of this show has not finished"
	case p.saves[v.ID] > 0:
		return "a subtitle of this show is still being saved"
	}
	return ""
}

// folderMoves checks a planned show folder move: every episode of the
// Version must move, and the folder may hold no link and no video that is
// not one of those episodes. It returns why not, or "".
func folderMoves(steps []RenameStep, v mediafiles.Version, root string) string {
	moving := map[string]bool{}
	for _, st := range steps {
		if st.VersionID != v.ID {
			continue
		}
		if st.Skip != "" || st.To == "" {
			return "the episode " + path.Base(st.From) + " cannot move (" + st.Skip + ")"
		}
		moving[strings.ToLower(st.From)] = true
	}
	dir := filepath.Join(root, filepath.FromSlash(v.FolderName))
	why, seen := "", 0
	_ = filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if seen++; err != nil || seen > showFolderScanLimit {
			why = "the folder is too large or cannot be read"
			return filepath.SkipAll
		}
		if p == dir {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		switch {
		case e.Type()&os.ModeSymlink != 0 || !e.IsDir() && !e.Type().IsRegular():
			why = "it holds " + path.Base(rel) + ", a link"
		case !e.IsDir() && importer.IsVideo(path.Ext(rel)) && !moving[strings.ToLower(rel)]:
			why = "it holds " + path.Base(rel) + ", a video this rename does not move"
		default:
			return nil
		}
		return filepath.SkipAll
	})
	return why
}

func showFolderKey(lf int64, folder string) string {
	return fmt.Sprintf("%d|%s", lf, strings.ToLower(folder))
}

// finishFolderStep carries out a show's folder step once its episodes
// moved: it moves what is left of the old folder into the new one, points
// every stored path at the new folder in one transaction, then removes
// the old folder when empty. Run again after a crash at any point, it
// picks up where the last run stopped.
func (s *Service) finishFolderStep(ctx context.Context, stepID int64, by domain.Actor) error {
	db := s.Store.Read()
	st, err := mediafiles.ReadFolderStep(ctx, db, stepID)
	if err != nil {
		return fmt.Errorf("the show's folder step cannot be read: %w", err)
	}
	from, to, toRel, root, versionID, titleID := st.From, st.To, st.ToRel, st.Root, st.VersionID, st.TitleID
	fail := func(why string) error {
		s.failStep(ctx, stepID, why)
		return fmt.Errorf("renaming the folder %s: %s", filepath.Base(from), why)
	}
	waiting, err := mediafiles.FileStepsOpenBefore(ctx, db, stepID, versionID)
	if err != nil {
		return err
	}
	if waiting > 0 {
		return fmt.Errorf("the folder %s waits for its episodes to move", filepath.Base(from))
	}
	if renameCrash != nil {
		if err := renameCrash("before_folder"); err != nil {
			return err
		}
	}
	old := st.OldRel
	if old == "" || !importer.InsideReal(root, filepath.Dir(from)) || !importer.InsideReal(root, filepath.Dir(to)) {
		return fail("a link leads the folder or its new name outside the Library folder")
	}
	if fi, err := os.Lstat(from); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		return fail("the folder is a link")
	}
	// An episode that did not move keeps the folder (its row still says
	// it is there).
	paths, err := mediafiles.PresentMainPaths(ctx, db, versionID)
	if err != nil {
		return err
	}
	var still string
	for _, p := range paths {
		if strings.HasPrefix(p, old+"/") {
			if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(p))); err == nil {
				still = p
				break
			}
		}
	}
	if still != "" {
		return fail("the episode " + path.Base(still) + " did not move")
	}
	same := false
	if a, err := os.Stat(from); err == nil {
		if b, err := os.Stat(to); err == nil && os.SameFile(a, b) {
			same = true
		}
	}
	switch {
	case same && !ExactName(to):
		// One folder on a disk that ignores case: give it the new case.
		if _, err := folderCase(from, to); err != nil {
			return fmt.Errorf("renaming the folder %s: %w", filepath.Base(from), err)
		}
	case !same && isPlainDir(from):
		if err := os.MkdirAll(to, 0o777); err != nil {
			return fmt.Errorf("renaming the folder %s: %w", filepath.Base(from), err)
		}
		mergeFolder(from, to, true)
	}
	now := database.FormatTime(s.now())
	moved := func(p string) (string, bool) {
		if !strings.HasPrefix(p, old+"/") {
			return "", false
		}
		np := toRel + p[len(old):]
		if !same {
			// Left behind (its name was taken in the new folder): the row stays.
			if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(p))); err == nil {
				if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(np))); err != nil {
					return "", false
				}
			}
		}
		return np, true
	}
	err = s.Store.Write(ctx, func(tx *sql.Tx) error {
		return mediafiles.MoveShowFolderRows(ctx, tx, stepID, versionID, old, toRel, now, ActorText(by), moved, func(tx *sql.Tx) error {
			return moveSubtitleRows(ctx, tx, versionID, old, toRel, now, moved)
		})
	})
	if err != nil {
		return err
	}
	if !same {
		removeIDFiles(from)
		removeEmptyTree(from)
	}
	s.Emit(ctx, &domain.Event{Actor: by, Kind: domain.EventTitleMoved, TitleID: &titleID,
		Summary: "Renamed the folder " + path.Base(old) + " to " + path.Base(toRel),
		Data:    map[string]any{"from": old, "to": toRel, "old_folder": from, "new_folder": to}, GroupKey: GroupKey(titleID)})
	return nil
}

// mergeFolder moves everything in from into to, folder by folder. Links,
// HolyArrs' own ID files at the top (written again in the new folder) and
// anything whose name is taken in to stay where they are.
func mergeFolder(from, to string, top bool) {
	ents, err := os.ReadDir(from)
	if err != nil {
		return
	}
	for _, e := range ents {
		src, dst := filepath.Join(from, e.Name()), filepath.Join(to, e.Name())
		if e.Type()&os.ModeSymlink != 0 || !e.IsDir() && !e.Type().IsRegular() || top && isOwnIDFile(src) {
			continue
		}
		if fi, err := os.Lstat(dst); err == nil {
			if e.IsDir() && fi.IsDir() && fi.Mode()&os.ModeSymlink == 0 {
				mergeFolder(src, dst, false)
			}
			continue
		}
		if err := os.MkdirAll(to, 0o777); err != nil {
			return
		}
		if err := os.Rename(src, dst); err != nil {
			log.Printf("rename: %s stays in %s: %v", e.Name(), from, err)
		}
	}
}

// onlyLeftovers says whether d holds nothing but HolyArrs' own ID files at
// its top and empty folders.
func onlyLeftovers(d string) bool {
	ok, seen := true, 0
	_ = filepath.WalkDir(d, func(p string, e fs.DirEntry, err error) error {
		if seen++; err != nil || seen > showFolderScanLimit {
			ok = false
			return filepath.SkipAll
		}
		if p == d || e.IsDir() && e.Type()&os.ModeSymlink == 0 {
			return nil
		}
		if filepath.Dir(p) == d && e.Type().IsRegular() && isOwnIDFile(p) {
			return nil
		}
		ok = false
		return filepath.SkipAll
	})
	return ok
}

// catchUpShowFolders removes the old show folders a cut-off rename left
// holding only HolyArrs' own ID files and empty folders, after the folder
// step itself was done. A folder some show uses again is left alone.
func (s *Service) catchUpShowFolders(ctx context.Context) {
	ss, err := mediafiles.RecentFolderSteps(ctx, s.Store.Read(), database.FormatTime(s.now().Add(-7*24*time.Hour)))
	if err != nil {
		return
	}
	for _, st := range ss {
		if !isPlainDir(st.From) || !importer.InsideReal(st.Root, st.From) {
			continue
		}
		if a, err := os.Stat(st.From); err == nil {
			if b, err := os.Stat(st.To); err == nil && os.SameFile(a, b) {
				continue
			}
		}
		rel, err := filepath.Rel(st.Root, st.From)
		if err != nil {
			continue
		}
		if used, err := mediafiles.AnyVersionFolder(ctx, s.Store.Read(), st.LibraryFolderID, filepath.ToSlash(rel)); err != nil || used {
			continue
		}
		if onlyLeftovers(st.From) {
			removeIDFiles(st.From)
			removeEmptyTree(st.From)
		}
	}
}
