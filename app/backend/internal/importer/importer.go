package importer

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/files"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// KindImport is the job kind of an import.
const KindImport = "import_download"

// Candidate is a media file found in a download.
type Candidate struct {
	Path string
	Size int64
}

// Target describes the movie a download is placed into.
type Target struct {
	LibraryPath string
	FolderName  string
	TitleID     int64
	TitleName   string
	Aliases     []string // other names (alternative and original titles); they match too
	Year        int
	SlotIDs     []int64
	Edition     string
	IDs         map[string]string
	Naming      *mediafiles.NamingSettings
	ReleaseName string // the grabbed release's name, when the download is a grab
	Protocol    string // the Downloader's protocol, stored on the File
	// OriginalLanguage is the title's original language; the file's audio
	// is named from a track in it.
	OriginalLanguage string
	oneVideo         bool // the download holds a single video (movieName)
	// Others are the library's other movies: a grabbed file that names one
	// of them is never placed on this movie.
	Others []mediafiles.TitleRef
	// byID says the Source's own id put the grabbed release on this movie, and
	// byHand that a person chose it.
	byID, byHand bool
}

// names are the movie's own names.
func (t Target) names() []string { return append([]string{t.TitleName}, t.Aliases...) }

// candidateExt is a file's extension, read from its container when the name
// says nothing: no extension, or a scrambled one longer than any media
// extension ("x.adsflkjads", #2551), unless that only marks a part file of a
// named video ("x.mkv.crdownload"). Only a container with a moving video
// track counts: audio-only MP4 files and audiobooks with a cover can have
// the same signature.
func candidateExt(source string) string {
	ext := strings.ToLower(filepath.Ext(source))
	if ext != "" && (len(ext) <= maxExt || IsMedia(filepath.Ext(strings.TrimSuffix(source, filepath.Ext(source))))) {
		return ext
	}
	if !filepath.IsAbs(source) {
		return ext
	}
	fi, err := os.Stat(source)
	if err != nil || !fi.Mode().IsRegular() {
		return ext
	}
	info, err := mediafiles.Inspect(source)
	if err != nil {
		return ext
	}
	for _, track := range info.Tracks {
		if track.Kind == "video" && !track.Picture() {
			switch info.Container {
			case "matroska":
				return ".mkv"
			case "mp4":
				return ".mp4"
			case "webm":
				return ".webm"
			}
		}
	}
	return ext
}

// maxExt is the longest extension, dot included, read as one. A longer dotted
// tail is part of the name ("x.WEB-DL.H264-GRP") or scrambled.
const maxExt = 5

// nameStem is a file name without its extension; a tail longer than any
// extension stays.
func nameStem(name string) string {
	if ext := filepath.Ext(name); len(ext) <= maxExt {
		return strings.TrimSuffix(name, ext)
	}
	return name
}

// IsVideoFile reports whether the file at p is a video, by its extension or,
// when its name has none, by its container (#2551).
func IsVideoFile(p string) bool { return videoExt[candidateExt(p)] }

// libraryExt splits a video's file name into its name and the extension it
// gets in the Library. A ".ts" or ".m2ts" ending on a file that is Matroska
// or MP4 inside ("x.mkv.ts", #1615) takes the real extension, and an inner
// extension that says the same is dropped from the name.
func libraryExt(source string) (base, ext string) {
	name := filepath.Base(source)
	ext = filepath.Ext(name)
	base = strings.TrimSuffix(name, ext)
	if real := candidateExt(source); !strings.EqualFold(real, ext) {
		// The name had no real extension: all of it stays.
		return name, real
	}
	if l := strings.ToLower(ext); l != ".ts" && l != ".m2ts" {
		return base, ext
	}
	real := mediafiles.SniffedExt(source)
	if real == "" {
		return base, ext
	}
	if inner := filepath.Ext(base); strings.EqualFold(inner, real) {
		return strings.TrimSuffix(base, inner), strings.ToLower(inner)
	}
	return base, real
}

// releaseStem is a video's file name as a release name: without its
// extension, and without the video extension under a ".ts" or ".m2ts"
// ("x.mkv.ts"). It reads the name only, so it holds after a file has moved.
func releaseStem(source string) string {
	name := filepath.Base(source)
	ext := strings.ToLower(filepath.Ext(name))
	name = nameStem(name)
	if inner := filepath.Ext(name); (ext == ".ts" || ext == ".m2ts") && videoExt[strings.ToLower(inner)] {
		name = strings.TrimSuffix(name, inner)
	}
	return name
}

var videoExt = map[string]bool{".mkv": true, ".mp4": true, ".avi": true, ".m4v": true, ".ts": true, ".m2ts": true, ".wmv": true,
	".mov": true, ".webm": true, ".mpg": true, ".mpeg": true}

var discExt = map[string]bool{".iso": true, ".img": true, ".vob": true, ".ifo": true, ".bdmv": true, ".mts": true}

// IsVideo reports whether ext is a known video extension.
func IsVideo(ext string) bool { return videoExt[strings.ToLower(ext)] }

// IsMedia reports whether ext is a video or audio extension.
func IsMedia(ext string) bool {
	ext = strings.ToLower(ext)
	return videoExt[ext] || audioExt[ext] || discExt[ext]
}

var programExt = map[string]bool{".exe": true, ".scr": true, ".bat": true, ".cmd": true, ".msi": true, ".lnk": true,
	".js": true, ".vbs": true, ".ps1": true, ".com": true, ".sh": true,
	".dll": true, ".jar": true, ".apk": true}

func safeName(s string) string { return mediafiles.CleanName(s) }

// safeFolder is safeName for a movie folder that may sit inside grouping
// folders: each part is cleaned, and empty or dot parts are dropped.
func safeFolder(s string) string {
	var parts []string
	for _, p := range strings.Split(s, "/") {
		if p = safeName(p); p != "" && p != "." && p != ".." {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, "/")
}

// showFolder is where a show's episodes go: its stored folder, which may
// sit in a letter or genre folder (O/The Office), or a new one from the
// naming settings when none is stored yet.
func showFolder(ns mediafiles.NamingSettings, stored, name string, year int, ids map[string]string) string {
	if f := safeFolder(stored); f != "" {
		return f
	}
	return mediafiles.ShowFolderIn(ns, mediafiles.NameFacts{Title: name, Year: year, TMDB: ids["tmdb"], TVDB: ids["tvdb"], TVmaze: ids["tvmaze"], IMDB: ids["imdb"]})
}

// movieFolder is the folder a movie's file goes in, relative to its
// Library folder: none for a movie kept flat (the file sits at the top of
// a flat Library folder), else the Version's folder or a new one.
func movieFolder(ns mediafiles.NamingSettings, ver mediafiles.Version, lf mediafiles.LibraryFolder, title string, year int) string {
	folder := safeFolder(ver.FolderName)
	if folder == "" && lf.Flat {
		return ""
	}
	if folder == "" || folder == "." || folder == ".." {
		folder = mediafiles.Folder(ns, mediafiles.NameFacts{Title: title, Year: year})
	}
	return folder
}

// FolderName builds the library folder name for a title and year.
func FolderName(title string, year int) string {
	return mediafiles.Folder(mediafiles.NamingDefaults(), mediafiles.NameFacts{Title: title, Year: year})
}

// FileName builds the library file name for a title, year, step and extension.
func FileName(title string, year int, step, ext string) string {
	return mediafiles.FileName(mediafiles.NamingDefaults(), mediafiles.NameFacts{Title: title, Year: year, Step: step, Ext: ext})
}

// Scan lists the media files under root.
func Scan(root string) ([]Candidate, error) {
	var out []Candidate
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		linked, isLink := LinkedFile(p)
		if (d.Type()&fs.ModeSymlink != 0 && !isLink) || d.IsDir() {
			return nil
		}
		fi, err := d.Info()
		if isLink {
			fi, err = linked, nil
		}
		if err != nil {
			return err
		}
		out = append(out, Candidate{Path: p, Size: fi.Size()})
		return nil
	})
	return out, err
}

func confidence(c releasename.Conf) float64 {
	switch c {
	case releasename.Sure:
		return 1
	case releasename.Likely:
		return 0.7
	case releasename.Guess:
		return 0.4
	}
	return 0
}

// MinConfidence is the lowest match score accepted without a human check.
const MinConfidence = 0.7

// Plan turns candidate files into copy steps for a movie.
func Plan(cands []Candidate, t Target) []mediafiles.PlanStep {
	t.Aliases = withSwappedName(t)
	ref := mediafiles.TitleRef{ID: t.TitleID, Name: t.TitleName, Aliases: t.Aliases, Year: t.Year}
	var steps []mediafiles.PlanStep
	var mains []int
	names := t.names()
	videos := videoFiles(cands, names...)
	t.oneVideo = videos == 1
	for _, c := range cands {
		ext := candidateExt(c.Path)
		s := mediafiles.PlanStep{SourceFile: c.Path, TargetSlotIDs: []int64{}, Why: []string{}}
		p := releasename.Parse(filepath.Base(c.Path), releasename.Hints{Size: c.Size})
		if p.Title.Value == "" {
			p = releasename.Parse(filepath.Base(filepath.Dir(c.Path)), releasename.Hints{Size: c.Size})
		}
		switch {
		case programExt[ext] || p.Has("executable") || p.Has("double_extension"):
			s.Method, s.Why = "refuse", []string{"a program file, not a video"}
		case !videoExt[ext]:
			s.Method, s.Why = "skip", []string{"not a video file (" + ext + ")"}
		case isSample(c.Path, p, names...):
			s.Method, s.Why = "refuse", []string{"a sample, not the full video"}
		default:
			m := mediafiles.MatchTitle(p, []mediafiles.TitleRef{ref})
			// A file name that names nothing (an odd short name) falls back to its folder's name.
			if m.Title == nil {
				if fp := releasename.Parse(filepath.Base(filepath.Dir(c.Path)), releasename.Hints{Size: c.Size}); fp.Title.Value != "" {
					if fm := mediafiles.MatchTitle(fp, []mediafiles.TitleRef{ref}); fm.Title != nil {
						m = fm
					}
				}
			}
			if m.Title == nil {
				if gp, gm, ok := withoutLeadGroup(filepath.Base(c.Path), releasename.Hints{Size: c.Size}, []mediafiles.TitleRef{ref}); ok {
					p, m = gp, gm
				}
			}
			m = grabbedMovie(c, p, m, t, ref, videos)
			s.Confidence = confidence(m.Conf)
			if m.Title == nil {
				s.Method, s.Why = "refuse", []string{"does not match the Title: " + m.Detail}
				break
			}
			s.Method = "hardlink"
			s.TargetSlotIDs = t.SlotIDs
			s.TargetPath = filepath.Join(t.LibraryPath, t.FolderName, t.fileName(p, c.Path))
			s.Why = []string{m.Detail}
			if s.Confidence < MinConfidence {
				s.Method = "refuse"
				s.Why = append(s.Why, "too unsure to import without you")
			}
			mains = append(mains, len(steps))
		}
		steps = append(steps, s)
	}
	if len(mains) > 1 {
		best := mains[0]
		for _, i := range mains[1:] {
			if sizeOf(cands, steps[i].SourceFile) > sizeOf(cands, steps[best].SourceFile) {
				best = i
			}
		}
		for _, i := range mains {
			if i != best {
				steps[i].Method, steps[i].TargetPath = "skip", ""
				steps[i].Why = append(steps[i].Why, "a bigger video in the same download is the main file")
			}
		}
	}
	return steps
}

func sizeOf(cands []Candidate, path string) int64 {
	for _, c := range cands {
		if c.Path == path {
			return c.Size
		}
	}
	return 0
}

// Ops holds the file operations an import runs, so tests can swap them.
type Ops struct {
	Link func(oldname, newname string) error
	Copy func(src, dst string) error
	// Move renames a file without replacing the target.
	Move func(src, dst string) error
}

var activeParts sync.Map

// CopyNoReplace copies src to dst and never overwrites an existing dst.
func CopyNoReplace(src, dst string) error { return copyFile(src, dst) }

var beforeFinish func()

// openHook sees every source a copy opens (tests count the reads).
var openHook func(path string)

func openSource(src string) (*os.File, error) {
	if openHook != nil {
		openHook(src)
	}
	return os.Open(src)
}

// CreateTemp makes a new temporary file in dir.
func CreateTemp(dir, prefix, suffix string) (*os.File, error) {
	for range 10000 {
		name := filepath.Join(dir, prefix+strconv.FormatUint(uint64(rand.Uint32()), 10)+suffix)
		f, err := os.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o666)
		if !errors.Is(err, fs.ErrExist) {
			return f, err
		}
	}
	return nil, &fs.PathError{Op: "createtemp", Path: filepath.Join(dir, prefix+"*"+suffix), Err: fs.ErrExist}
}

var linkHook func(oldname, newname string) error

func copyDirect(src, dst string) (err error) {
	in, err := openSource(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = out.Close()
			_ = os.Remove(dst)
		}
	}()
	if _, err = files.CopyData(out, in); err != nil {
		return err
	}
	if err = out.Sync(); err != nil {
		return err
	}
	return out.Close()
}

// Execute runs the steps with ops and returns one result per step.
func Execute(steps []mediafiles.PlanStep, ops Ops) []mediafiles.PlaceResult {
	out, _ := execute(steps, ops, nil, func(string) error { return nil })
	return out
}

// execute ends at the first file that landed does not find where it was put.
func execute(steps []mediafiles.PlanStep, ops Ops, resumable map[string]time.Time, landed func(target string) error) ([]mediafiles.PlaceResult, error) {
	if ops.Link == nil {
		ops.Link = os.Link
	}
	if ops.Copy == nil {
		ops.Copy = copyFile
	}
	if ops.Move == nil {
		ops.Move = renameNoReplace
	}
	out := make([]mediafiles.PlaceResult, 0, len(steps))
	for _, s := range steps {
		r := mediafiles.PlaceResult{SourceFile: s.SourceFile, PlacedBy: "none"}
		switch s.Method {
		case "skip":
			r.Outcome = "skipped"
		case "hardlink":
			r = place(s, ops, resumable[s.SourceFile])
		default:
			r.Outcome = "refused"
			r.Error = strings.Join(s.Why, "; ")
		}
		out = append(out, r)
		if r.Outcome == "placed" {
			if err := landed(s.TargetPath); err != nil {
				return out, err
			}
		}
	}
	return out, nil
}

func place(s mediafiles.PlanStep, ops Ops, resumeFrom time.Time) mediafiles.PlaceResult {
	if s.Symlink {
		return placeSymlink(s)
	}
	r := mediafiles.PlaceResult{SourceFile: s.SourceFile, PlacedBy: "none"}
	sfi, err := os.Lstat(s.SourceFile)
	if err != nil {
		r.Outcome, r.Error = "failed", placeWhy(err, err.Error(), s.SourceFile)
		return r
	}
	_, isLink := LinkedFile(s.SourceFile)
	if res, done := linkStep(s, isLink, r); done {
		return res
	}
	if !sfi.Mode().IsRegular() && !isLink {
		r.Outcome, r.Error = "refused", notPlainWhy
		return r
	}
	if tfi, err := os.Lstat(s.TargetPath); err == nil {
		if os.SameFile(sfi, tfi) {
			r.Outcome, r.PlacedBy = "placed", "hardlink"
			return r
		}
		// A resumed import's own copy, or the same file another app placed
		// first, counts only when it matches in full: after this the
		// download may be cleared, so a different file that shares its
		// first and last MiB must not pass. One full compare covers both.
		_ = resumeFrom
		if tfi.Mode().IsRegular() && tfi.Size() == sfi.Size() && sameFullContent(s.SourceFile, s.TargetPath) {
			r.Outcome, r.PlacedBy, r.FellBack = "placed", "copy", true
			return r
		}
		r.Outcome, r.Error = "refused", targetTakenWhy
		return r
	}
	if isLink {
		// A followed link is placed as a link: its target is never copied.
		if err := placeLink(s.SourceFile, s.TargetPath); err != nil {
			r.Outcome, r.Error = "failed", err.Error()
			return r
		}
		r.Outcome, r.PlacedBy = "placed", "copy" // placed_by has no link kind; a link is a copy of the entry
		return r
	}
	if err := os.MkdirAll(filepath.Dir(s.TargetPath), 0o777); err != nil {
		r.Outcome, r.Error = "failed", placeWhy(err, err.Error(), s.SourceFile)
		return r
	}
	moveNote := ""
	if s.Move && ops.Move != nil {
		err := ops.Move(s.SourceFile, s.TargetPath)
		if err == nil {
			r.Outcome, r.PlacedBy = "placed", "move"
			return r
		}
		if errors.Is(err, fs.ErrExist) {
			r.Outcome, r.Error = "refused", "a file appeared at the target"
			return r
		}
		// Another drive or a refused rename: link or copy as for any download.
		moveNote = "move not possible: " + err.Error() + "; "
	}
	linkErr := ops.Link(s.SourceFile, s.TargetPath)
	if linkErr == nil {
		r.Outcome, r.PlacedBy = "placed", "hardlink"
		return r
	}
	if errors.Is(linkErr, fs.ErrExist) {
		if s.Move && sameFile(s.SourceFile, s.TargetPath) {
			// The move linked the target but could not drop the source
			// (#1847): the file is in place, the download keeps its name.
			r.Outcome, r.PlacedBy = "placed", "hardlink"
			r.Error = moveNote
			return r
		}
		r.Outcome, r.Error = "refused", "a file appeared at the target"
		return r
	}
	sweepStaleParts(filepath.Dir(s.TargetPath)) // a by-hand import cut off here left no note of it
	if err := CheckSpace(filepath.Dir(s.TargetPath), sfi.Size()); err != nil {
		r.Outcome, r.Error = "refused", err.Error()
		return r
	}
	if err := ops.Copy(s.SourceFile, s.TargetPath); err != nil {
		r.Outcome, r.Error = "failed", placeWhy(err, fmt.Sprintf("hardlink failed (%v), copy failed (%v)", linkErr, err), s.SourceFile)
		return r
	}
	r.Outcome, r.PlacedBy, r.FellBack = "placed", "copy", true
	r.Error = moveNote + "hardlink not possible: " + linkErr.Error()
	return r
}

func under(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func insideReal(root, p string) bool {
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return true
	}
	for q := p; ; {
		if real, err := filepath.EvalSymlinks(q); err == nil {
			return real == realRoot || under(realRoot, real)
		}
		up := filepath.Dir(q)
		if up == q {
			return false
		}
		q = up
	}
}

// inSameNamedFolder returns the file inside p when p is a folder holding a
// regular file of the same name, else p. rdt-client names a file without the
// torrent folder that shares its name.
func inSameNamedFolder(p string) string {
	if fi, err := os.Stat(p); err == nil && fi.IsDir() {
		in := filepath.Join(p, filepath.Base(p))
		if fi, err := os.Stat(in); err == nil && fi.Mode().IsRegular() {
			return in
		}
	}
	return p
}

func candidates(root string, files []domain.SeenFile) ([]Candidate, []mediafiles.PlanStep) {
	var cands []Candidate
	var bad []mediafiles.PlanStep
	realRoot, rootErr := filepath.EvalSymlinks(root)
	for _, f := range files {
		name := strings.ReplaceAll(f.Name, `\`, "/")
		ok := name != "" && !strings.HasPrefix(name, "/") && !filepath.IsAbs(name) && filepath.VolumeName(filepath.FromSlash(name)) == ""
		for _, part := range strings.Split(name, "/") {
			if part == ".." {
				ok = false
			}
		}
		cand := filepath.Join(root, filepath.FromSlash(name))
		if ok {
			cand = inSameNamedFolder(cand)
		}
		if ok {
			ok = under(root, cand)
		}
		if ok && rootErr == nil {
			if _, isLink := LinkedFile(cand); isLink {
				if real, err := filepath.EvalSymlinks(filepath.Dir(cand)); err == nil && real != realRoot && !under(realRoot, real) {
					ok = false
				}
			} else if real, err := filepath.EvalSymlinks(cand); err == nil && !under(realRoot, real) {
				ok = false
			}
		}
		if !ok {
			bad = append(bad, mediafiles.PlanStep{SourceFile: f.Name, TargetSlotIDs: []int64{}, Method: "refuse",
				Why: []string{whyOutsideFolder}})
			continue
		}
		cands = append(cands, Candidate{Path: cand, Size: f.Size})
	}
	return cands, bad
}

// Importer places finished downloads into the library.
type Importer struct {
	Store      *database.Store
	Live       Publisher
	Ops        Ops
	SavePath   string
	OnRejected func(ctx context.Context, slotID int64)
	// OnDownloadRejected runs when an automatic movie import refused the
	// whole download (nothing of it was placed), so it can leave its
	// Downloader. OnRejected cannot find the download: the refusal has
	// already cleared the Slot's active download.
	OnDownloadRejected func(ctx context.Context, downloadID int64)
	OnImported         func(ctx context.Context, downloadID int64)
	// OnUnpacked is shown what the archives of a download held when neither
	// they nor the download hold a video or music. beside is the size of the
	// other files that lie beside the archives. It answers true when it
	// ended the download, for programs; it calls drop before it removes the
	// files, so the unpacked ones do not keep their folder in place.
	OnUnpacked func(ctx context.Context, downloadID int64, held []domain.SeenFile, beside int64, drop func()) bool
	// Check asks the plugins that check finished downloads before an
	// import places anything; nil asks none.
	Check func(ctx context.Context, ask CheckAsk) CheckAnswer
	// CheckOn says whether a plugin would look at a download now: one that
	// checks imports is running, or one that holds downloads when it cannot
	// answer is set up. Nil, with Check set, counts as yes.
	CheckOn func() bool
	// OnReplaced runs once an upgrade replaced a Library file: root is its
	// Library folder and rel its path there before, so the torrent that gave
	// it can move to its category for replaced torrents.
	OnReplaced func(ctx context.Context, root, rel string)
	// OnReplacedFiles runs once per import with every Library file that import
	// replaced, carrying its pre-removal FileInfo so cross-seeds and adopted
	// torrents can be matched in one torrent-list pass.
	OnReplacedFiles func(ctx context.Context, files []ReplacedFile)
	// OnFilesGone runs when a finished download's files were all taken by
	// another app before the import, so a rescan can link the copy that app
	// placed in the Title's folder.
	OnFilesGone  func(ctx context.Context, titleID int64)
	OnLowSpace   func(ctx context.Context, dir string, free, need int64)
	NoSizeFloors bool
	// MayMove says whether a Downloader's finished files may be moved out of
	// its folder. Nil never moves.
	MayMove func(d domain.Downloader) bool

	runs sync.Map

	cutOff *[]string // see SweepCutOff

	spaceMu sync.Mutex
	booked  map[string]int64
}

func (im *Importer) publish(topic string, data any) {
	if im.Live != nil {
		im.Live.Publish(topic, data)
	}
}

// ErrEpisodeImport is returned when placing episodes is turned off.
var ErrEpisodeImport = errors.New("placing episodes is turned off; the download stays in the Downloader")

// ErrPackWaiting is returned when every episode a season pack fetched a few
// at a time waits for is still downloading; the download goes back to downloading.
var ErrPackWaiting = errors.New("the season pack's episodes are still downloading; the download goes back to downloading")

// ErrAlbumImport is returned when placing albums is turned off.
var ErrAlbumImport = errors.New("placing albums is turned off; the download stays in the Downloader")

var canImportAlbums, canImportEpisodes = true, true

// RequeueStranded queues again the downloads whose import never finished.
func (im *Importer) RequeueStranded(ctx context.Context, enqueue func(ctx context.Context, downloadID int64)) (int, error) {
	if !canImportEpisodes {
		return 0, nil
	}
	rows, err := im.Store.Read().QueryContext(ctx, `SELECT DISTINCT d.id FROM downloads d, json_each(d.slot_ids) j
		JOIN slots s ON s.id = j.value JOIN items i ON i.id = s.item_id JOIN titles t ON t.id = i.title_id
		WHERE d.state = 'finished' AND (s.state = 'downloading' AND NOT EXISTS (SELECT 1 FROM imports x WHERE x.download_id = d.id AND x.state IN ('approved', 'placing', 'done', 'partly_done', 'waiting_for_you'))
		OR s.state = 'importing' AND (SELECT x.state FROM imports x WHERE x.download_id = d.id ORDER BY x.id DESC LIMIT 1) = 'placing') AND (s.active_download_id IS NULL OR s.active_download_id = d.id) AND (t.kind = 'show' OR t.kind = 'artist' AND ?)
		ORDER BY d.id`, canImportAlbums)
	if err != nil {
		return 0, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	ids, gaveUp, err := im.leftImporting(ctx, ids)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, id := range ids {
		if wait, err := im.importBackoff(ctx, id); err != nil {
			return n, err
		} else if wait {
			continue
		}
		// A gave-up card whose Slots now wait for another download has nothing to import.
		if im.wakeGaveUp(ctx, id) == 0 && gaveUp[id] {
			continue
		}
		enqueue(ctx, id)
		n++
	}
	return n, nil
}

func mapPath(p string, maps []domain.PathMap) string {
	out, _ := domain.MapPath(p, maps)
	return out
}

// byHandInfo starts the MediaInfo of a File imported by hand. From a
// download (id > 0) it keeps the Downloader's protocol, as an automatic
// import does, so Preferred protocol first can read it.
func byHandInfo(ctx context.Context, db *sql.DB, p releasename.Result, download int64) map[string]any {
	info := map[string]any{"step": mediafiles.StepFor(p)}
	var proto string
	if download > 0 && db.QueryRowContext(ctx, "SELECT dr.protocol FROM downloads d JOIN downloaders dr ON dr.id = d.downloader_id WHERE d.id = ?", download).Scan(&proto) == nil {
		info["protocol"] = proto
	}
	keepGrabFlags(ctx, db, download, info)
	return info
}

// keepGrabFlags puts the indexer flags of the Release a download came from
// in the File's media info, so indexer flag traits score the File as they
// scored the Release and the same quality is not grabbed again for them.
func keepGrabFlags(ctx context.Context, q database.Querier, download int64, info map[string]any) {
	var raw string
	var parsed map[string]any
	if q.QueryRowContext(ctx, "SELECT r.parsed FROM downloads d JOIN releases r ON r.id = d.release_id WHERE d.id = ?", download).Scan(&raw) != nil ||
		json.Unmarshal([]byte(raw), &parsed) != nil {
		return
	}
	if flags := mediafiles.SourceFlags(parsed); len(flags) > 0 {
		info[mediafiles.SourceFlagsKey] = flags
	}
}
