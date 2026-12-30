package library

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Tidy my folders: loose movie files, the ones a scan leaves out,
// each get a folder of their own at the top of the Library folder. The
// preview moves nothing; a tidy moves only what the preview showed, and
// the last tidy of a Library folder can be undone.

// TidyFile is one file a tidy moves, as paths inside the Library folder.
type TidyFile struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// TidyMove is one loose movie: its video and the files named after it
// (subtitles, .nfo, pictures), and its trailers, samples and other extras,
// which keep their own names. Problem says why it cannot move.
type TidyMove struct {
	TidyFile
	Name    string     `json:"name"`
	Year    int        `json:"year"`
	Files   []TidyFile `json:"files"`
	Problem string     `json:"problem,omitempty"`
	// Why is the kind of problem: exists, two, has_movie or no_movie (an
	// extra whose movie is not a loose file there); Path is the file or folder it is about.
	Why  string `json:"why,omitempty"`
	Path string `json:"path,omitempty"`
}

// TidyUndo is the last tidy of a Library folder that can still be undone.
type TidyUndo struct {
	At      time.Time  `json:"at"`
	Moved   []TidyFile `json:"moved"`
	Folders []string   `json:"folders"`
}

// TidyPlan is the preview of a tidy.
type TidyPlan struct {
	LibraryFolderID int64      `json:"library_folder_id"`
	Moves           []TidyMove `json:"moves"`
	Blocked         []TidyMove `json:"blocked"`
	Unmatched       []string   `json:"unmatched"`
	Hash            string     `json:"hash"`
	// UndoFiles is how many files the last tidy moved that Undo can put back
	// now: not the ones in the Library, the ones that are not there, or the ones
	// whose old place is taken.
	UndoFiles int `json:"undo_files"`
}

// TidyResult says what a tidy or an undo did.
type TidyResult struct {
	Moved  int           `json:"moved"`
	Failed []TidyFailure `json:"failed"`
}

// TidyFailure is one file that did not move, and why.
type TidyFailure struct {
	From string `json:"from"`
	Why  string `json:"why"`
}

// ErrTidyChanged says the folder changed since the preview.
var ErrTidyChanged = errors.New("the folder changed since the preview; look at the list again")

// ErrNothingToUndo says no tidy of this Library folder can be undone.
var ErrNothingToUndo = errors.New("there is no tidy to undo")

// The undo of a tidy is kept with the other where-files-go settings.
const tidyGroup, tidyKeyPrefix = "where_files_go", "tidy_undo_"

// tidyMu lets one tidy or undo run at a time. Take it before the file lock,
// never while holding that.
var tidyMu sync.Mutex

// LooseMovieCount counts the loose movies in the folders movieFoldersLoose
// named that a tidy would move.
func LooseMovieCount(root string, folders []string, kept tidyKept) int {
	n := 0
	for _, f := range folders {
		ents, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(f)))
		if err == nil {
			n += looseMovies(slices.DeleteFunc(slices.Clone(ents), func(e os.DirEntry) bool {
				return strings.HasPrefix(e.Name(), ".") || kept.holds(path.Join(f, e.Name())) || looseExtra(e, ents)
			}))
		}
	}
	return n
}

// PlanTidy works out where every loose movie of a movie Library folder
// would go: Title (Year)/Title (Year).ext inside the subfolder it already
// sits in (at the top for files loose there), read from the file name.
// Nothing on disk changes.
func PlanTidy(ctx context.Context, db Reader, folderID int64) (TidyPlan, error) {
	var lf mediafiles.LibraryFolder
	if err := database.Get(ctx, db, "library_folders", folderID, &lf); err != nil {
		return TidyPlan{}, ErrNoFolder
	}
	if lf.Kind != "movie" {
		return TidyPlan{}, ErrNotMovieFolder
	}
	if lf.LookOnly {
		return TidyPlan{}, mediafiles.ErrLookOnly
	}
	// A movie already in the Library keeps its place, alone or in a collection
	// folder: Tidy moves only files no movie owns yet. A scan's note of a video
	// in another movie's folder is no owner. A flat folder keeps the files at its top
	// as they are.
	fold := FoldsCase(lf.Path)
	owned, err := mediafiles.AdoptedFileOwners(ctx, db, lf.ID, fold, "")
	if err != nil {
		return TidyPlan{}, err
	}
	loose, err := looseKnown(ctx, db, lf.ID, fold)
	if err != nil {
		return TidyPlan{}, err
	}
	ns, err := mediafiles.ReadNaming(ctx, db)
	if err != nil {
		return TidyPlan{}, err
	}
	p := planTidy(ns, lf.Path, keepMovies(owned, loose, fold), lf.Flat)
	p.LibraryFolderID = lf.ID
	if u, ok := readTidyUndo(ctx, db, lf.ID); ok {
		stays, err := tidyStays(ctx, db, lf, u.Moved)
		if err != nil {
			return TidyPlan{}, err
		}
		for _, f := range u.Moved {
			_, there := os.Lstat(filepath.Join(lf.Path, filepath.FromSlash(f.To)))
			_, old := os.Lstat(filepath.Join(lf.Path, filepath.FromSlash(f.From)))
			if stays[f.To] == "" && there == nil && errors.Is(old, os.ErrNotExist) {
				p.UndoFiles++
			}
		}
	}
	return p, nil
}

// A movie always gets its folder inside the subfolder it was in, so the
// person's own genre folders stay, whether Group by genre is on or off.
func planTidy(ns mediafiles.NamingSettings, root string, kept tidyKept, flat bool) TidyPlan {
	p := TidyPlan{Moves: []TidyMove{}, Blocked: []TidyMove{}, Unmatched: []string{}}
	ents, err := os.ReadDir(root)
	if err != nil {
		return p
	}
	_, loose := movieFoldersLoose(root, ents)
	taken := map[string]bool{}
	for _, rel := range loose {
		if flat && rel == "" {
			continue
		}
		ents, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			continue
		}
		var videos, extras, others []string
		for _, e := range ents {
			if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			if !videoExt[strings.ToLower(filepath.Ext(e.Name()))] {
				others = append(others, e.Name())
			} else if looseExtra(e, ents) {
				extras = append(extras, e.Name())
			} else {
				videos = append(videos, e.Name())
			}
		}
		owner := companionsOf(slices.Concat(videos, extras), others)
		// A movie's extras, by its title and year, until a move takes them.
		movies, extrasOf := map[string]bool{}, map[string][]string{}
		for _, v := range videos {
			movies[movieKey(kept.key(v))] = true
		}
		for _, x := range extras {
			from, key := path.Join(rel, x), movieKey(kept.key(x))
			switch {
			case kept.holds(from):
			case key == "":
				p.Unmatched = append(p.Unmatched, from)
			case movies[key]:
				extrasOf[key] = append(extrasOf[key], x)
			default:
				p.Blocked = append(p.Blocked, TidyMove{TidyFile: TidyFile{From: from}, Files: []TidyFile{},
					Why: "no_movie", Problem: "this looks like a trailer, sample or extra, and its movie is not a loose file here"})
			}
		}
		// The plainest name first, so a movie's cuts keep their own names.
		sort.SliceStable(videos, func(i, j int) bool { return len(videos[i]) < len(videos[j]) })
		for _, v := range videos {
			base := strings.TrimSuffix(v, filepath.Ext(v))
			from := path.Join(rel, v)
			if kept.holds(from) {
				continue
			}
			name, year := FolderName(base)
			if year == 0 {
				p.Unmatched = append(p.Unmatched, from)
				continue
			}
			if !strings.Contains(name, " ") {
				name = strings.Join(strings.FieldsFunc(name, func(r rune) bool { return r == '.' || r == '_' }), " ")
			}
			newBase := mediafiles.Folder(ns, mediafiles.NameFacts{Title: name, Year: year})
			folder := path.Join(rel, newBase)
			to := path.Join(folder, newBase+filepath.Ext(v))
			// A second cut of the same movie keeps its own name in the folder, and
			// so do its parts (cd1, cd2): without it a half reads as the whole.
			if taken[strings.ToLower(to)] || importer.PartOfAny(v, videos) {
				newBase, to = base, path.Join(folder, v)
			}
			m := TidyMove{TidyFile: TidyFile{From: from, To: to}, Name: name, Year: year, Files: []TidyFile{}}
			for _, o := range owner[v] {
				m.Files = append(m.Files, TidyFile{From: path.Join(rel, o), To: path.Join(folder, newBase+o[len(base):])})
			}
			key := movieKey(kept.key(v))
			for _, x := range extrasOf[key] {
				for _, o := range append([]string{x}, owner[x]...) {
					m.Files = append(m.Files, TidyFile{From: path.Join(rel, o), To: path.Join(folder, o)})
				}
			}
			m.Why, m.Path, m.Problem = tidyProblem(root, folder, m, taken)
			if m.Problem != "" {
				p.Blocked = append(p.Blocked, m)
				continue
			}
			delete(extrasOf, key)
			for _, f := range append([]TidyFile{m.TidyFile}, m.Files...) {
				taken[strings.ToLower(f.To)] = true
			}
			taken[strings.ToLower(folder)+"/"] = true
			p.Moves = append(p.Moves, m)
		}
	}
	p.Hash = tidyHash(p.Moves)
	return p
}

// looseExtra says a loose video is a trailer, a sample or another extra by its
// name, as looseGroups reads them, not a movie of its own.
func looseExtra(e os.DirEntry, ents []os.DirEntry) bool {
	return MovieExtra(e.Name()) || sampleName(e.Name()) && entrySampleMark(e, ents)
}

// companionsOf gives each video the other files named after it; a file
// matching two videos goes to the one with the longer name, or the first of
// two that differ only in their extension.
func companionsOf(videos, others []string) map[string][]string {
	byLen := append([]string(nil), videos...)
	stem := func(i int) int { return len(byLen[i]) - len(filepath.Ext(byLen[i])) }
	sort.SliceStable(byLen, func(i, j int) bool { return stem(i) > stem(j) })
	out := map[string][]string{}
	for _, o := range others {
		for _, v := range byLen {
			base := strings.TrimSuffix(v, filepath.Ext(v))
			if strings.HasPrefix(o, base+".") || strings.HasPrefix(o, base+"-") {
				out[v] = append(out[v], o)
				break
			}
		}
	}
	return out
}

// tidyProblem says why a move cannot happen: a file is already at a new
// name, or a folder of that name already holds a movie not from this tidy.
func tidyProblem(root, folder string, m TidyMove, taken map[string]bool) (why, at, text string) {
	for _, f := range append([]TidyFile{m.TidyFile}, m.Files...) {
		if taken[strings.ToLower(f.To)] {
			return "two", f.To, f.To + " would be used by two files"
		}
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(f.To))); err == nil {
			return "exists", f.To, f.To + " already exists"
		}
	}
	if !taken[strings.ToLower(folder)+"/"] && videoIn(filepath.Join(root, filepath.FromSlash(folder))) {
		return "has_movie", folder, "the folder " + folder + " already holds a movie"
	}
	return "", "", ""
}

func tidyHash(moves []TidyMove) string {
	h := sha256.New()
	for _, m := range moves {
		fmt.Fprintf(h, "\n%s\x00%s", m.From, m.To)
		for _, f := range m.Files {
			fmt.Fprintf(h, "\n\x01%s\x00%s", f.From, f.To)
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// ApplyTidy moves the files of the preview with this hash, each with the
// Library's safe move (a hardlink, or a copy across disks; never replacing
// a file), and keeps what it moved so Undo can put it back.
func ApplyTidy(ctx context.Context, st *database.Store, folderID int64, hash string, by database.Actor) (TidyResult, error) {
	tidyMu.Lock()
	defer tidyMu.Unlock()
	// No import, removal or adoption works on a file while it moves.
	unlock, err := st.LockFilesCtx(ctx)
	if err != nil {
		return TidyResult{}, err
	}
	defer unlock()
	p, err := PlanTidy(ctx, st.Read(), folderID)
	if err != nil {
		return TidyResult{}, err
	}
	if hash == "" || hash != p.Hash {
		return TidyResult{}, ErrTidyChanged
	}
	var lf mediafiles.LibraryFolder
	if err := database.Get(ctx, st.Read(), "library_folders", folderID, &lf); err != nil {
		return TidyResult{}, ErrNoFolder
	}
	res := TidyResult{Failed: []TidyFailure{}}
	undo := TidyUndo{At: time.Now().UTC(), Moved: []TidyFile{}, Folders: []string{}}
	abs := func(rel string) string { return filepath.Join(lf.Path, filepath.FromSlash(rel)) }
	for _, m := range p.Moves {
		folder := path.Dir(m.To)
		if _, err := os.Stat(abs(folder)); errors.Is(err, os.ErrNotExist) {
			undo.Folders = append(undo.Folders, folder)
		}
		// The video first: its extras follow only when it moved.
		if err := moveFile(abs(m.From), abs(m.To)); err != nil {
			res.Failed = append(res.Failed, TidyFailure{From: m.From, Why: err.Error()})
			continue
		}
		undo.Moved = append(undo.Moved, m.TidyFile)
		res.Moved++
		for _, f := range m.Files {
			if err := moveFile(abs(f.From), abs(f.To)); err != nil {
				res.Failed = append(res.Failed, TidyFailure{From: f.From, Why: err.Error()})
				continue
			}
			undo.Moved = append(undo.Moved, f)
			res.Moved++
		}
	}
	if len(undo.Moved) > 0 {
		if err := writeTidyUndo(ctx, st, folderID, &undo, by); err != nil {
			return res, err
		}
	}
	return res, nil
}

// UndoTidy puts the files of the last tidy back where they were and
// removes the folders it made once they are empty. A file whose old place
// is taken stays and is listed, and so does one that is in the Library now,
// with the files named after it; Undo can be tried again for them. A file that
// is gone from its folder is listed once and then forgotten.
func UndoTidy(ctx context.Context, st *database.Store, folderID int64, by database.Actor) (TidyResult, error) {
	tidyMu.Lock()
	defer tidyMu.Unlock()
	unlock, err := st.LockFilesCtx(ctx)
	if err != nil {
		return TidyResult{}, err
	}
	defer unlock()
	var lf mediafiles.LibraryFolder
	if err := database.Get(ctx, st.Read(), "library_folders", folderID, &lf); err != nil {
		return TidyResult{}, ErrNoFolder
	}
	if lf.LookOnly {
		return TidyResult{}, mediafiles.ErrLookOnly
	}
	u, ok := readTidyUndo(ctx, st.Read(), folderID)
	if !ok {
		return TidyResult{}, ErrNothingToUndo
	}
	stays, err := tidyStays(ctx, st.Read(), lf, u.Moved)
	if err != nil {
		return TidyResult{}, err
	}
	abs := func(rel string) string { return filepath.Join(lf.Path, filepath.FromSlash(rel)) }
	res := TidyResult{Failed: []TidyFailure{}}
	left := TidyUndo{At: u.At, Moved: []TidyFile{}, Folders: u.Folders}
	for i := len(u.Moved) - 1; i >= 0; i-- {
		f := u.Moved[i]
		if !tidyRelOK(f.From) || !tidyRelOK(f.To) {
			continue
		}
		_, toErr := os.Lstat(abs(f.To))
		missing := errors.Is(toErr, os.ErrNotExist)
		// A side file that is gone has nothing left to stay with its movie.
		if why := stays[f.To]; why != "" && !(missing && why == tidyWithLibrary) {
			res.Failed = append(res.Failed, TidyFailure{From: f.To, Why: why})
			left.Moved = append([]TidyFile{f}, left.Moved...)
			continue
		}
		_, fromErr := os.Lstat(abs(f.From))
		if missing {
			// Its folder or its old place being there shows the drive is too, so
			// the file itself is gone and no later Undo could find it.
			if _, err := os.Stat(filepath.Dir(abs(f.To))); err == nil || fromErr == nil {
				res.Failed = append(res.Failed, TidyFailure{From: f.To, Why: tidyGone})
				continue
			}
			res.Failed = append(res.Failed, TidyFailure{From: f.To, Why: tidyNoFolder})
			left.Moved = append([]TidyFile{f}, left.Moved...)
			continue
		}
		if fromErr == nil {
			res.Failed = append(res.Failed, TidyFailure{From: f.To, Why: f.From + " already exists; HolyArrs never replaces it"})
			left.Moved = append([]TidyFile{f}, left.Moved...)
			continue
		}
		if err := moveFile(abs(f.To), abs(f.From)); err != nil {
			res.Failed = append(res.Failed, TidyFailure{From: f.To, Why: err.Error()})
			left.Moved = append([]TidyFile{f}, left.Moved...)
			continue
		}
		res.Moved++
	}
	for _, d := range u.Folders {
		if tidyRelOK(d) {
			_ = os.Remove(abs(d)) // only when empty
		}
	}
	var keep *TidyUndo
	if len(left.Moved) > 0 {
		keep = &left
	}
	return res, writeTidyUndo(ctx, st, folderID, keep, by)
}

// Why Undo does not put a file back.
const (
	tidyInLibrary   = "this file is in the Library now, so it stays; remove the movie from the Library and keep its files to undo this"
	tidyWithLibrary = "this file belongs to a movie that is in the Library now, so it stays with it"
	tidyGone        = "this file is no longer where the tidy put it, so there is nothing to put back"
	tidyNoFolder    = "the folder the tidy made for this file is not there; if you renamed or deleted it, there is nothing to put back; if its drive is off, connect it and undo again"
)

// tidyStays names the moved files, by their new place, that Undo must leave:
// the ones the Library has since taken in, which would go missing, and the
// others in the folder of such a movie, whatever they are called (subtitles,
// .nfo, pictures, trailers, samples, another cut).
func tidyStays(ctx context.Context, db Reader, lf mediafiles.LibraryFolder, moved []TidyFile) (map[string]string, error) {
	fold := FoldsCase(lf.Path)
	known, err := tidyKnown(ctx, db, lf.ID, fold)
	if err != nil {
		return nil, err
	}
	inLibrary := map[string]bool{}
	for key := range known {
		inLibrary[path.Dir(key)] = true
	}
	out := map[string]string{}
	for _, f := range moved {
		if key := FolderKey(f.To, fold); known[key] {
			out[f.To] = tidyInLibrary
		} else if inLibrary[path.Dir(key)] {
			out[f.To] = tidyWithLibrary
		}
	}
	return out, nil
}

// tidyKnown is every path in a Library folder the Library keeps a record of, by
// its folded path: Files, present or missing, and the subtitles beside them.
func tidyKnown(ctx context.Context, db Reader, libraryFolderID int64, fold bool) (map[string]bool, error) {
	rows, err := db.QueryContext(ctx, `SELECT f.relative_path FROM files f
		JOIN versions v ON v.id = f.version_id JOIN titles t ON t.id = v.title_id
		WHERE v.library_folder_id = ?1 AND t.state != 'removed' AND f.state IN ('present', 'missing')
		UNION SELECT s.relative_path FROM subtitles s JOIN files f ON f.id = s.file_id
		JOIN versions v ON v.id = f.version_id JOIN titles t ON t.id = v.title_id
		WHERE v.library_folder_id = ?1 AND t.state != 'removed' AND f.state IN ('present', 'missing')
		AND s.place = 'beside' AND s.state = 'present' AND s.relative_path IS NOT NULL`, libraryFolderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var rel string
		if err := rows.Scan(&rel); err != nil {
			return nil, err
		}
		out[FolderKey(rel, fold)] = true
	}
	return out, rows.Err()
}

// tidyRelOK says a kept path stays inside the Library folder.
func tidyRelOK(rel string) bool {
	return rel != "" && !strings.Contains(rel, `\`) && filepath.IsLocal(filepath.FromSlash(rel))
}

func readTidyUndo(ctx context.Context, db Reader, folderID int64) (TidyUndo, bool) {
	v, err := database.Setting(ctx, db, tidyGroup, tidyKeyPrefix+strconv.FormatInt(folderID, 10))
	if err != nil || v == "" {
		return TidyUndo{}, false
	}
	var u TidyUndo
	if json.Unmarshal([]byte(v), &u) != nil || len(u.Moved) == 0 {
		return TidyUndo{}, false
	}
	return u, true
}

// writeTidyUndo keeps u as the folder's undo; nil forgets it. The files have
// moved by then, so it is written even when the request was given up.
func writeTidyUndo(ctx context.Context, st *database.Store, folderID int64, u *TidyUndo, by database.Actor) error {
	key := tidyKeyPrefix + strconv.FormatInt(folderID, 10)
	return st.Write(context.WithoutCancel(ctx), func(tx *sql.Tx) error {
		if u == nil {
			_, err := tx.Exec("DELETE FROM settings WHERE grp = ? AND key = ?", tidyGroup, key)
			return err
		}
		b, err := json.Marshal(u)
		if err != nil {
			return err
		}
		return database.PutSetting(tx, tidyGroup, key, string(b), by, time.Now())
	})
}
