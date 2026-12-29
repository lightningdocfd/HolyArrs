package importer

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// ByHandMax caps how many files one by-hand scan returns.
const ByHandMax = 2000

// ErrByHandPath is returned when a by-hand path is not usable.
var ErrByHandPath = errors.New("give the full path of a folder or file the server can read")

var byHandStat = os.Stat

// CleanByHandPath validates a by-hand path against the allowed places.
func CleanByHandPath(p string, places ByHandPlaces) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" || strings.ContainsRune(p, 0) || !filepath.IsAbs(p) {
		return "", ErrByHandPath
	}
	if strings.HasPrefix(filepath.VolumeName(p), `\\`) {
		return "", ErrByHandPath
	}
	for _, part := range strings.Split(filepath.ToSlash(p), "/") {
		if part == ".." {
			return "", ErrByHandPath
		}
	}
	p = filepath.Clean(p)
	root := places.within(p)
	if root == "" {
		return "", places.Refusal()
	}
	// Rebuilt from the allowed place and a local remainder, so every later
	// stat, link check or copy works on a path that cannot leave it.
	rel, err := filepath.Rel(root, p)
	if err != nil || !filepath.IsLocal(rel) {
		return "", places.Refusal()
	}
	p = filepath.Join(root, rel)
	if _, err := byHandStat(p); err != nil {
		return "", ErrByHandPath
	}
	if !places.Holds(p) {
		return "", places.Refusal()
	}
	return p, nil
}

func libraryFile(ctx context.Context, db *sql.DB, folders []mediafiles.LibraryFolder, p string) bool {
	for _, lf := range folders {
		if !under(lf.Path, p) {
			continue
		}
		rel, err := filepath.Rel(lf.Path, p)
		if err != nil {
			continue
		}
		var n int
		// A found note whose episodes are all still empty does not count: the import links it.
		if db.QueryRowContext(ctx, `SELECT count(*) FROM files f JOIN versions v ON v.id = f.version_id
			WHERE v.library_folder_id = ? AND lower(f.relative_path) = lower(?) AND f.relative_path = ? AND f.state IN ('present', 'missing') AND f.state = 'present' AND f.slot_ids != '[]'
			AND NOT (f.origin = 'found' AND NOT EXISTS (SELECT 1 FROM json_each(f.slot_ids) j JOIN slots s ON s.id = j.value WHERE s.file_id IS NOT NULL))`,
			lf.ID, filepath.ToSlash(rel), filepath.ToSlash(rel)).Scan(&n) == nil && n > 0 {
			return true
		}
	}
	return false
}

type byHandTitle struct {
	t     mediafiles.Title
	main  int64
	slots map[int64]mediafiles.Slot
	refs  []mediafiles.EpisodeRef
	movie mediafiles.Item
	names []string              // the title's and its episodes'
	near  map[string][]partFile // by folder, see noteSplit
}

func (im *Importer) byHandTitle(ctx context.Context, db *sql.DB, cache map[int64]*byHandTitle, id int64) (*byHandTitle, error) {
	if bt := cache[id]; bt != nil {
		return bt, nil
	}
	bt := &byHandTitle{slots: map[int64]mediafiles.Slot{}, near: nearOf(cache)}
	if err := database.Get(ctx, db, "titles", id, &bt.t); err != nil {
		return nil, err
	}
	bt.names = titleNames(bt.t)
	_ = db.QueryRowContext(ctx, "SELECT id FROM versions WHERE title_id = ? ORDER BY is_main DESC, id LIMIT 1", id).Scan(&bt.main)
	items, err := database.Select[mediafiles.Item](ctx, db, "items", "title_id = ? AND kind IN ('movie', 'episode') AND dropped_at IS NULL", id)
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		if it.Kind == "movie" {
			bt.movie = it
			continue
		}
		if bt.refs = append(bt.refs, mediafiles.RefOf(it)); it.Name != nil {
			bt.names = append(bt.names, *it.Name)
		}
	}
	slots, err := database.Select[mediafiles.Slot](ctx, db, "slots", "version_id = ?", bt.main)
	if err != nil {
		return nil, err
	}
	for _, s := range slots {
		bt.slots[s.ItemID] = s
	}
	cache[id] = bt
	return bt, nil
}

// ScanByHand lists the importable files under root.
func (im *Importer) ScanByHand(ctx context.Context, root string) (ByHandScan, error) {
	return im.scanByHand(ctx, root, nil)
}

func (im *Importer) scanByHand(ctx context.Context, root string, skip func(p string, fi os.FileInfo) bool) (ByHandScan, error) {
	out := ByHandScan{Path: root, Files: []ByHandFile{}}
	db := im.Store.Read()
	out.DeleteAtOnce = DeletesAtOnce(ctx, db)
	folders, err := database.Select[mediafiles.LibraryFolder](ctx, db, "library_folders", "1 = 1")
	if err != nil {
		return out, err
	}
	places, err := im.byHandPlaces(ctx, db, folders)
	if err != nil {
		return out, err
	}
	if root, err = CleanByHandPath(root, places); err != nil {
		return out, err
	}
	out.Path = root
	titles, err := database.Select[mediafiles.Title](ctx, db, "titles", "kind IN ('movie', 'show') AND state != 'removed'")
	if err != nil {
		return out, err
	}
	var refs []mediafiles.TitleRef
	for _, t := range titles {
		year := 0
		if t.Year != nil {
			year = *t.Year
		}
		refs = append(refs, mediafiles.TitleRef{ID: t.ID, Name: t.Name, Aliases: OtherNames(t), Year: year, Kind: t.Kind})
	}
	mediafiles.AddSeasonNames(ctx, db, refs)
	cache, stops := map[int64]*byHandTitle{}, showFolderStops(places)
	music, err := newMusicLibrary(ctx, db)
	if err != nil {
		return out, err
	}
	music.roots = places.all()
	for _, lf := range folders {
		music.roots = append(music.roots, lf.Path)
	}
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
		if err != nil {
			if p == root {
				return err
			}
			return nil
		}
		// Links are never walked into. With links followed, a link to a file
		// is listed as that file (a streaming drive's download folder holds
		// only links into its mount); any other link is left out.
		linked, isLink := LinkedFile(p)
		if d.IsDir() || IsAppleDouble(d.Name()) || d.Type()&fs.ModeSymlink != 0 && !isLink {
			return nil
		}
		ext := candidateExt(p)
		kind := ""
		switch {
		case videoExt[ext]:
			kind = "video"
		case audioExt[ext]:
			kind = "audio"
		default:
			return nil
		}
		if len(out.Files) == ByHandMax {
			out.More = true
			return filepath.SkipAll
		}
		fi, err := d.Info()
		if isLink {
			fi, err = linked, nil
		}
		if err != nil {
			return nil
		}
		if skip != nil && skip(p, fi) {
			return nil
		}
		f := ByHandFile{Path: p, Name: filepath.Base(p), Size: fi.Size(), Kind: kind}
		if rel, err := filepath.Rel(root, p); err == nil && rel != "." {
			f.Name = filepath.ToSlash(rel)
		}
		f.InLibrary = libraryFile(ctx, db, folders, p)
		if kind == "audio" {
			if err := music.guessMusicByHand(ctx, &f); err != nil {
				return err
			}
			out.Files = append(out.Files, f)
			return nil
		}
		if err := im.guessByHand(ctx, db, cache, refs, stops, &f); err != nil {
			return err
		}
		out.Files = append(out.Files, f)
		return nil
	})
	return out, err
}

func (im *Importer) guessByHand(ctx context.Context, db *sql.DB, cache map[int64]*byHandTitle, refs []mediafiles.TitleRef, stops []string, f *ByHandFile) error {
	p := releasename.Parse(filepath.Base(f.Path), releasename.Hints{Size: f.Size})
	if p.Title.Value == "" {
		p = releasename.Parse(filepath.Base(filepath.Dir(f.Path)), releasename.Hints{Size: f.Size})
	}
	f.Quality = mediafiles.StepFor(p)
	m, named := matchByHand(f, p, refs, stops)
	f.Guess.Detail = m.Detail
	bt, err := &byHandTitle{}, error(nil)
	if m.Title != nil {
		if bt, err = im.byHandTitle(ctx, db, cache, m.Title.ID); err != nil {
			return err
		}
	}
	if isSample(f.Path, p, bt.names...) {
		f.Note = "a sample, not the full video"
	}
	if f.InLibrary {
		f.Note = "already a file in the Library"
	}
	if m.Title == nil {
		return nil
	}
	f.Guess.TitleID, f.Guess.TitleName, f.Guess.TitleKind, f.Guess.Year = bt.t.ID, bt.t.Name, bt.t.Kind, m.Title.Year
	f.Guess.VersionID, f.Guess.Confidence = bt.main, confidence(m.Conf)
	noteSplit(f, bt)
	item := bt.movie.ID
	if bt.t.Kind == "show" {
		item = 0
		if mediafiles.SeasonsDiffer(ctx, db, bt.t.ID) != 0 {
			// The old app numbers its seasons differently: the numbers in
			// the name may name another episode here, so none is guessed.
			return nil
		}
		order := mediafiles.OrderAired
		if bt.t.EpisodeOrder != nil && *bt.t.EpisodeOrder != "" {
			order = *bt.t.EpisodeOrder
		}
		sp := mediafiles.ParseForShow(filepath.Base(f.Path), releasename.Hints{Size: f.Size}, *m.Title, nil, order, bt.refs, mediafiles.NumberingUnsure)
		if named > 0 && (sp.Show == nil || !slices.Equal(sp.Show.Seasons, []int{named})) {
			return nil // a running number, or one that says another season
		}
		found, _, why := mediafiles.MatchRun(sp, order, bt.refs)
		if len(found) == 0 {
			f.Guess.Detail = why
			return nil
		}
		season, episode := found[0].Season, found[0].Episode
		f.Guess.Season, f.Guess.Episode, item = &season, &episode, found[0].ItemID
	}
	if s, ok := bt.slots[item]; ok && item != 0 {
		f.Guess.SlotID, f.Guess.HasFile = s.ID, s.FileID != nil
	}
	return nil
}

// ImportByHand imports the chosen items and returns one result each.
func (im *Importer) ImportByHand(ctx context.Context, items []ByHandItem, by domain.Actor) ([]ByHandResult, error) {
	defer byHandStarts()()
	unlock := im.Store.LockFiles()
	defer unlock()
	db := im.Store.Read()
	ns, err := mediafiles.ReadNaming(ctx, db)
	if err != nil {
		return nil, err
	}
	folders, err := database.Select[mediafiles.LibraryFolder](ctx, db, "library_folders", "1 = 1")
	if err != nil {
		return nil, err
	}
	places, err := im.byHandPlaces(ctx, db, folders)
	if err != nil {
		return nil, err
	}
	out := make([]ByHandResult, 0, len(items))
	for _, it := range items {
		src, err := CleanByHandPath(it.Path, places)
		if err != nil {
			out = append(out, ByHandResult{Path: it.Path, Outcome: "refused", Error: err.Error()})
			continue
		}
		r, err := im.importOneByHand(ctx, db, ns, folders, src, it, by)
		if err != nil {
			r.Outcome, r.Error = "failed", err.Error()
		}
		out = append(out, r)
	}
	im.clearByHand(ctx, out)
	return out, nil
}

func byHandSlot(ctx context.Context, db *sql.DB, it ByHandItem) (int64, string) {
	if it.SlotID > 0 {
		return it.SlotID, ""
	}
	if it.TitleID <= 0 {
		return 0, "pick the movie or show the file is"
	}
	ver := it.VersionID
	if ver <= 0 {
		if db.QueryRowContext(ctx, "SELECT id FROM versions WHERE title_id = ? ORDER BY is_main DESC, id LIMIT 1", it.TitleID).Scan(&ver) != nil {
			return 0, "the title has no Version to fill"
		}
	}
	q := "SELECT s.id FROM slots s JOIN items i ON i.id = s.item_id WHERE i.title_id = ? AND s.version_id = ? AND i.kind = 'movie'"
	args := []any{it.TitleID, ver}
	if it.Season != nil || it.Episode != nil {
		if it.Season == nil || it.Episode == nil {
			return 0, "pick both the season and the episode"
		}
		q = `SELECT s.id FROM slots s JOIN items i ON i.id = s.item_id WHERE i.title_id = ? AND s.version_id = ? AND i.kind = 'episode'
			AND json_extract(i.numbers, '$.season') = ? AND json_extract(i.numbers, '$.episode') = ?`
		args = append(args, *it.Season, *it.Episode)
	}
	var id int64
	if db.QueryRowContext(ctx, q+" LIMIT 1", args...).Scan(&id) != nil {
		if it.Season != nil {
			return 0, fmt.Sprintf("the show has no S%02dE%02d in that Version", *it.Season, *it.Episode)
		}
		return 0, "pick the season and episode for a show"
	}
	return id, ""
}

// importOneByHand imports it from src: a path CleanByHandPath accepted, or
// the file Review found in its own download.
func (im *Importer) importOneByHand(ctx context.Context, db *sql.DB, ns mediafiles.NamingSettings, folders []mediafiles.LibraryFolder, src string, it ByHandItem, by domain.Actor) (ByHandResult, error) {
	r := ByHandResult{Path: src, Outcome: "refused"}
	refuse := func(why string) (ByHandResult, error) { r.Error = why; return r, nil }
	mode := it.Mode
	if mode == "" {
		mode = "copy"
	}
	if mode != "copy" && mode != "move" {
		return refuse("mode is copy or move")
	}
	sfi, err := os.Lstat(src)
	linkInfo, isLink := LinkedFile(src)
	if err != nil || !sfi.Mode().IsRegular() && !isLink {
		return refuse("not a plain file")
	}
	size := sfi.Size()
	if isLink {
		size = linkInfo.Size()
	}
	ext := candidateExt(src)
	if !videoExt[ext] && !audioExt[ext] {
		return refuse("only video and music files are imported by hand")
	}
	if libraryFile(ctx, db, folders, src) {
		return refuse("already a file in the Library")
	}
	slotID, why := byHandSlot(ctx, db, it)
	if why != "" {
		return refuse(why)
	}
	r.SlotID = slotID
	var sl mediafiles.Slot
	var item mediafiles.Item
	var ver mediafiles.Version
	var ti mediafiles.Title
	var lf mediafiles.LibraryFolder
	if err := database.Get(ctx, db, "slots", slotID, &sl); err != nil {
		return refuse("no such Slot")
	}
	for _, g := range []struct {
		table string
		id    int64
		dst   any
	}{{"items", sl.ItemID, &item}, {"versions", sl.VersionID, &ver}} {
		if err := database.Get(ctx, db, g.table, g.id, g.dst); err != nil {
			return r, err
		}
	}
	if err := database.Get(ctx, db, "titles", item.TitleID, &ti); err != nil {
		return r, err
	}
	r.TitleID = ti.ID
	if err := database.Get(ctx, db, "library_folders", ver.LibraryFolderID, &lf); err != nil {
		return r, err
	}
	switch {
	case it.TitleID > 0 && it.TitleID != ti.ID:
		return refuse("the Slot belongs to another title")
	case ti.State == "removed" || sl.State == mediafiles.SlotRemoved:
		return refuse("the title was removed")
	case lf.LookOnly:
		return refuse(mediafiles.ErrLookOnly.Error())
	case FolderThere(ctx, db, lf) != nil: // a share not mounted (#1848)
		return refuse(FolderThere(ctx, db, lf).Error())
	case item.Kind != "movie" && item.Kind != "episode" && item.Kind != "track":
		return refuse("this is not a movie, an episode or a track")
	case item.Kind == "track" && !audioExt[ext]:
		return refuse("a track takes a music file, not a video")
	case item.Kind != "track" && !videoExt[ext]:
		return refuse("a music file goes to a track, not to a movie or an episode")
	case sl.State == mediafiles.SlotDownloading || sl.State == mediafiles.SlotImporting || sl.State == mediafiles.SlotChosen:
		return refuse("a download is on its way for this; wait for it or remove it first")
	case sl.FileID != nil && !it.Replace:
		return refuse("this already has a file; replace it or pick another Version")
	}
	var old *mediafiles.File
	if sl.FileID != nil {
		old = &mediafiles.File{}
		if err := database.Get(ctx, db, "files", *sl.FileID, old); err != nil {
			return r, err
		}
		if old.Protected {
			return refuse("the current file is protected; turn its protection off first")
		}
		if len(old.SlotIDs) > 1 {
			return refuse("the current file holds more than one episode, so it is not replaced from here")
		}
	}
	year := 0
	if ti.Year != nil {
		year = *ti.Year
	}
	p := releasename.Parse(filepath.Base(src), releasename.Hints{Size: size, Show: item.Kind == "episode"})
	folder := safeName(ver.FolderName)
	// A file from a grabbed download keeps what the grab's release name
	// says, as the automatic import does (#1841): the placed name and the
	// recorded name are read the same way, so Pick Rules judge the name the
	// file carries.
	relName, oneVideo := "", false
	if item.Kind != "track" {
		names := append(titleNames(ti), mediafiles.RefOf(item).Name)
		relName, oneVideo = im.grabFor(ctx, db, src, it.fromDownload, sl.ID, names...)
	}
	release := releaseStem(src)
	var target string
	switch item.Kind {
	case "track":
		if target, err = trackTarget(ctx, db, ns, lf, ver, ti, item, src); err != nil {
			return refuse(err.Error())
		}
	case "movie":
		folder = movieFolder(ns, ver, lf, ti.Name, year)
		t := Target{TitleName: ti.Name, Year: year, IDs: ti.SourceIDs, Naming: &ns, Edition: ver.Edition, ReleaseName: relName, OriginalLanguage: ti.Original(), oneVideo: oneVideo}
		target = filepath.Join(lf.Path, folder, t.fileName(p, src))
		release, p = t.movieName(src, p)
	default:
		folder = showFolder(ns, ver.FolderName, ti.Name, year, ti.SourceIDs)
		showNaming := ns.ForShow(ti)
		t := ShowTarget{LibraryPath: lf.Path, FolderName: folder, Show: mediafiles.TitleRef{ID: ti.ID, Name: ti.Name, Year: year, Kind: "show"}, IDs: ti.SourceIDs, Order: mediafiles.OrderAired, Naming: &showNaming,
			ByOrder: ti.EpisodeGroupID != nil && *ti.EpisodeGroupID != "", ReleaseName: relName, OriginalLanguage: ti.Original(), oneVideo: oneVideo}
		if ti.EpisodeOrder != nil && *ti.EpisodeOrder != "" {
			t.Order = *ti.EpisodeOrder
		}
		e := Episode{Ref: mediafiles.RefOf(item), SlotID: sl.ID}
		if item.Name != nil {
			e.Name = *item.Name
		}
		target = filepath.Join(lf.Path, filepath.FromSlash(t.episodePath(p, src, []Episode{e})))
		release, p = t.episodeName(src, p)
	}
	if !under(lf.Path, target) || !insideReal(lf.Path, target) {
		return refuse("the new path would leave the Library folder")
	}
	if long := PathTooLong(target); long != "" {
		return refuse(long)
	}
	r.Target = target
	// The current file goes to the holding folder first, so the new one may take its name.
	held, oldRel := "", ""
	if old != nil {
		oldRel = old.RelativePath
		if filepath.Clean(filepath.Join(lf.Path, filepath.FromSlash(oldRel))) == src {
			return refuse("this is the file it already has")
		}
		h, err := holdAside(lf.Path, oldRel, time.Now())
		if err != nil {
			return refuse("the current file could not be moved to the holding folder: " + err.Error())
		}
		held = h
	}
	putBack := func() {
		if held != "" {
			if err := moveFile(held, filepath.Join(lf.Path, filepath.FromSlash(oldRel))); err != nil {
				log.Printf("importer: putting the current file back from %s: %v", held, err)
				im.recordStuckHolds(ctx, lf.Path, ti.ID, sl.ID, []stuckHold{{old.ID, oldRel, held, err}}, by)
			}
		}
	}
	placedBy, fellBack, created, removeSrc := "none", false, false, false
	var started time.Time
	if filepath.Clean(target) != src {
		ops := im.Ops
		if ops.Link == nil {
			ops.Link = os.Link
		}
		if ops.Copy == nil {
			ops.Copy = copyFile
		}
		// Only a target this import made may be undone. One that was
		// there already, the same file or the same bytes, stays.
		_, terr := os.Lstat(target)
		started = time.Now()
		res := im.placeByHand(ctx, lf, held, mediafiles.PlanStep{SourceFile: src, TargetPath: target, Method: "hardlink"}, ops)
		if res.Outcome != "placed" {
			putBack()
			r.Outcome, r.Error = res.Outcome, res.Error
			return r, nil
		}
		created = errors.Is(terr, os.ErrNotExist)
		placedBy, fellBack = res.PlacedBy, res.FellBack
		if item.Kind != "track" {
			im.placeSideFiles(ctx, "", []mediafiles.PlanStep{{SourceFile: src, TargetPath: target}}, []mediafiles.PlaceResult{res}, item.Kind == "episode", nil)
		}
		// The source goes only when this import made the target: a target
		// that was already there may be the very same directory entry
		// under another spelling (a symlinked folder, a name that differs
		// only in case, an NTFS short name), and removing the source would
		// then remove the only copy. A made target is a second entry.
		removeSrc = mode == "move" && created && !oneEntry(src, target)
		// A hardlink then delete is a move; a copy then delete stays a copy that fell back.
		if removeSrc && placedBy == "hardlink" {
			placedBy = "move"
		}
	}
	r.Outcome, r.PlacedBy, r.FellBack = "placed", placedBy, fellBack
	rec := byHandRecord{old: old, held: held, download: it.fromDownload, release: release}
	if err := im.recordByHand(ctx, &r, src, target, lf, ver, item, ti, sl, p, rec, by); err != nil {
		// The source is still there, so the new file this import made can
		// go before the old one returns to its place.
		if created {
			_ = os.Remove(target)
		}
		putBack()
		return r, err
	}
	// With Move the source goes only once the record is kept, so a failed
	// record never leaves the new file as the only, unrecorded copy.
	if removeSrc {
		if !moveChecked(src, target, started) {
			r.Error = "placed, but the original was kept: the Library file does not match it"
		} else if err := os.Remove(src); err != nil {
			r.Error = "placed, but the original could not be removed: " + err.Error()
		}
	}
	return r, nil
}

// byHandRecord is what a by-hand import records beside the new file: the
// file it replaced and where that went, and the download it came from.
type byHandRecord struct {
	old      *mediafiles.File
	held     string
	download int64
	release  string // the name the file is recorded and judged by
}

func (im *Importer) recordByHand(ctx context.Context, r *ByHandResult, src, target string, lf mediafiles.LibraryFolder, ver mediafiles.Version, item mediafiles.Item,
	ti mediafiles.Title, sl mediafiles.Slot, p releasename.Result, rec byHandRecord, by domain.Actor) error {
	rel, err := filepath.Rel(lf.Path, target)
	if err != nil {
		return err
	}
	var size int64
	if fi, err := os.Stat(target); err == nil {
		size = fi.Size()
	}
	facts := InspectFacts(target, ti.Original())
	info := byHandInfo(ctx, im.Store.Read(), p, rec.download)
	for k, v := range facts {
		info[k] = v
	}
	release := rec.release
	if release == "" {
		release = releaseStem(src)
	}
	if item.Kind == "track" {
		// A track's file name carries no format, so add it the way adopted music does.
		ext := strings.ToLower(filepath.Ext(src))
		word := strings.ToUpper(strings.TrimPrefix(ext, "."))
		if info, err := mediafiles.Inspect(target); err == nil && info.AudioWord() != "" && (ext == ".m4a" || ext == ".mka" || ext == ".mp4") {
			word = info.AudioWord()
		}
		release += " [" + word + "]"
	} else if r, _ := facts["resolution"].(string); r == "" || r == strconv.Itoa(p.Resolution.Value)+"p" {
		// A file of another size than its name claims is judged by what it is.
		mediafiles.RecordReleaseQuality(info, release, p)
	}
	f := &mediafiles.File{SlotIDs: []int64{sl.ID}, VersionID: ver.ID, RelativePath: filepath.ToSlash(rel), Size: size, AddedAt: time.Now().UTC(),
		Quality:   mediafiles.Quality{Resolution: p.Resolution.Value, Source: p.Source.Value, Codec: p.Codec.Value, HDR: p.HDR.Value},
		Languages: InspectedLanguages(facts), MediaInfo: info, ReleaseName: &release, Origin: "imported", PlacedBy: r.PlacedBy,
		FellBack: r.FellBack, Role: "main", State: "present"}
	if g := p.Group.Value; g != "" && item.Kind != "track" {
		f.Group = &g
	}
	if item.Kind == "track" {
		f.Quality, f.Languages = mediafiles.Quality{Source: strings.TrimPrefix(strings.ToLower(filepath.Ext(src)), ".")}, []string{}
	}
	var pr mediafiles.PickRules
	ge := false
	if database.Get(ctx, im.Store.Read(), "pick_rules", ver.PickRulesID, &pr) == nil {
		ge, _ = mediafiles.PlacedFile(*f, release, ver, ti, pr.Body)
	}
	state, why := mediafiles.SlotInLibrary, "imported by hand"
	if !ge && mediafiles.SlotKept(sl, item.KeepUpToDate, ver.KeepUpToDate) {
		state, why = mediafiles.SlotBetterWanted, "imported by hand below good enough, so a better copy is sought"
	}
	step := mediafiles.PlanStep{SourceFile: src, TargetSlotIDs: []int64{sl.ID}, TargetPath: target, Method: "hardlink", Confidence: 1, Why: []string{"chosen by hand"}}
	kind := map[string]string{"episode": "episodes", "track": "tracks"}[item.Kind]
	if kind == "" {
		kind = "movie"
	}
	heldRel := ""
	if rec.old != nil {
		step.ReplacesFileID = &rec.old.ID
		heldRel = rec.old.RelativePath + "#replaced-" + strconv.FormatInt(rec.old.ID, 10)
		if rec.held != "" {
			if hr, err := filepath.Rel(lf.Path, rec.held); err == nil {
				heldRel = filepath.ToSlash(hr)
			}
		}
	}
	imp := &mediafiles.Import{FromPath: filepath.Dir(src), Kind: kind, Plan: []mediafiles.PlanStep{step}, Mode: "by_hand", DecidedBy: &by, State: "done",
		Result: []mediafiles.PlaceResult{{SourceFile: src, Outcome: "placed", PlacedBy: r.PlacedBy, FellBack: r.FellBack, HeldAside: rec.held}}}
	if rec.download > 0 {
		imp.DownloadID = &rec.download
	}
	err = im.Store.Write(ctx, func(tx *sql.Tx) error {
		// The replaced file is deleted the usual way: it waits in the holding folder (Recently deleted).
		if rec.old != nil {
			now := database.FormatTime(time.Now())
			if _, err := tx.Exec("UPDATE files SET state = 'gone', relative_path = ?, updated_at = ?, updated_by = ? WHERE id = ?",
				heldRel, now, actorText(by), rec.old.ID); err != nil {
				return err
			}
			if _, err := tx.Exec("UPDATE subtitles SET state = 'gone', updated_at = ? WHERE file_id = ? AND state = 'present' AND place <> 'beside'",
				now, rec.old.ID); err != nil {
				return err
			}
		}
		// A library scan may have noted this file as found, with or without its episodes; that note gives way.
		srcRel := f.RelativePath
		if r, err := filepath.Rel(lf.Path, src); err == nil && under(lf.Path, src) {
			srcRel = filepath.ToSlash(r)
		}
		// A protected note keeps its protection on the imported file.
		protected, err := mediafiles.ProtectedAt(ctx, tx, ver.ID, f.RelativePath, srcRel)
		if err != nil {
			return err
		}
		f.Protected = protected
		var oldID int64
		if rec.old != nil {
			oldID = rec.old.ID
		}
		if _, err := tx.Exec(`DELETE FROM files WHERE version_id = ? AND relative_path IN (?, ?) AND id != ? AND (slot_ids = '[]' OR origin = 'found' OR state != 'present')`,
			ver.ID, f.RelativePath, srcRel, oldID); err != nil {
			return err
		}
		if err := mediafiles.EndSeasonsWaitTx(ctx, tx, ti.ID); err != nil {
			return err
		}
		id, err := database.Insert(tx, "files", f, by)
		if err != nil {
			return err
		}
		r.FileID = id
		if _, err := tx.Exec(`UPDATE slots SET file_id = ?, good_enough = ?, state = ?, last_reason = ?, held_release_id = NULL, active_download_id = NULL,
			updated_at = ?, updated_by = ? WHERE id = ?`, id, ge, string(state), why, database.FormatTime(time.Now()), actorText(by), sl.ID); err != nil {
			return err
		}
		_, err = database.Insert(tx, "imports", imp, by)
		return err
	})
	if err != nil {
		return err
	}
	im.publish("slot", map[string]any{"id": sl.ID, "state": state, "reason": why})
	slotID, titleID := sl.ID, ti.ID
	e := &domain.Event{Actor: by, Kind: "import_done", TitleID: &titleID, SlotID: &slotID, Summary: "Imported by hand: " + filepath.Base(target),
		Data:     map[string]any{"import_id": imp.ID, "by_hand": true, "from": src, "slot_ids": []int64{slotID}, "placed_by": r.PlacedBy, "fell_back": r.FellBack, "paths": planPaths(imp.Plan)},
		GroupKey: "slot:" + strconv.FormatInt(slotID, 10)}
	if rec.old != nil {
		im.markUpgrade(ctx, e.Data, map[int64]int64{rec.old.ID: r.FileID})
	}
	if im.Store.AddEvent(ctx, e) == nil {
		im.publish("event", e)
	}
	if rec.old != nil {
		path := filepath.Base(rec.old.RelativePath)
		replaced := &domain.Event{Actor: by, Kind: "file_replaced", TitleID: &titleID, SlotID: &slotID, Summary: "Replaced " + path + " by hand",
			Data:     map[string]any{"old_file_id": rec.old.ID, "new_file_id": r.FileID, "moved_to": rec.held, "by_hand": true, "from": rec.old.RelativePath},
			GroupKey: "slot:" + strconv.FormatInt(slotID, 10)}
		oldInfo := statHeldOrRel(lf.Path, rec.held, rec.old.RelativePath)
		oldSize := rec.old.Size
		if oldInfo != nil {
			oldSize = oldInfo.Size()
		}
		dropReplaced(ctx, im.Store, rec.old.ID, replaced.Data, by)
		if im.Store.AddEvent(ctx, replaced) == nil {
			im.publish("event", replaced)
		}
		im.notifyReplaced(ctx, []ReplacedFile{{Root: lf.Path, Rel: rec.old.RelativePath, TitleID: titleID, Size: oldSize, Info: oldInfo}})
		if rec.held != "" {
			im.noteAside(ctx, titleID, rec.old.ID, rec.old.RelativePath, heldRel, replaced.Data["deleted"] == true, by)
		}
	}
	im.publish("import", imp)
	return nil
}

// grabFor gives the name of the release that the download src comes from
// was grabbed as, and whether that download holds a single video. The
// download is the one Review or a replace names, or else the finished
// download HolyArrs sent whose own folder holds src (Import files by hand
// on a download). Only a download grabbed for this slot counts: a file
// taken from one movie's download into another keeps its own name.
func (im *Importer) grabFor(ctx context.Context, db *sql.DB, src string, downloadID, slotID int64, names ...string) (string, bool) {
	var ds []domain.Download
	if downloadID > 0 {
		var d domain.Download
		if database.Get(ctx, db, "downloads", downloadID, &d) == nil {
			ds = append(ds, d)
		}
	} else {
		ds, _ = database.Select[domain.Download](ctx, db, "downloads", "state IN ('finished', 'seeding') AND release_id IS NOT NULL")
	}
	for _, d := range ds {
		if d.ReleaseID == nil || !slices.Contains(d.SlotIDs, slotID) {
			continue
		}
		var dr domain.Downloader
		if database.Get(ctx, db, "downloaders", d.DownloaderID, &dr) != nil {
			continue
		}
		if downloadID == 0 {
			p := im.downloadContent(d, dr)
			if p == "" || (filepath.Clean(p) != src && !under(p, src)) {
				continue
			}
		}
		name := ""
		if db.QueryRowContext(ctx, "SELECT name FROM releases WHERE id = ?", *d.ReleaseID).Scan(&name) != nil || name == "" {
			return "", false
		}
		one := false
		if root, ok := domain.MapPath(d.SavePath, dr.PathMap); ok {
			cands, _ := candidates(root, d.FilesSeen)
			one = videoFiles(cands, names...) == 1
		}
		return name, one
	}
	return "", false
}
