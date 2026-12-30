package library

import (
	"context"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A media server (Jellyfin, Emby, Plex, Kodi) or an arr app writes artwork
// and metadata beside the videos and tracks. Left behind by a delete they
// keep the emptied folder, and the server keeps showing the season, movie
// or album (#2063). They leave with the held files, through the same list
// as the subtitles, so they are restored, emptied and deleted at once with
// them. Only the names these apps write are taken; anything else is a
// person's own and stays, and so does its folder.

var (
	// fileExtra follows a video's name: its .nfo, thumbnail, artwork,
	// preview index or trickplay folder.
	fileExtra = regexp.MustCompile(`(?i)^(\.nfo|(-(thumb|poster|fanart|banner|landscape|clearlogo|clearart|disc|discart|logo))?\.(jpe?g|png|tbn|webp)|(-\d+-\d+)?\.bif|\.trickplay)$`)
	// folderArt is a folder's own artwork and metadata once no media of it
	// is left: a season, movie, show or album folder.
	folderArt = regexp.MustCompile(`(?i)^((season|tvshow|movie|album|artist)\.nfo|(folder|poster|cover|front|back|banner|fanart|backdrop\d*|background|landscape|thumb|logo|clearlogo|clearart|disc|discart|cdart|season(\d+|-specials|-all)-(poster|banner|fanart|landscape|thumb))\.(jpe?g|png|tbn|webp))$`)
	// serverDirs hold artwork a server keeps in a folder of its own.
	serverDirs = map[string]bool{"metadata": true, "extrafanart": true, "extrathumbs": true, ".actors": true}
	// imageOrNFO is what may be taken from a server's own folder.
	imageOrNFO = regexp.MustCompile(`(?i)\.(jpe?g|png|tbn|webp|nfo|bif)$`)
)

// addLeftovers puts in the plan the artwork and metadata that belong to the
// held files: each file's own, then each folder's once no media of it stays.
// season names a season delete; whole is a whole-title delete.
func addLeftovers(ctx context.Context, db Reader, p *RemovePlan, t mediafiles.Title, season *int, whole bool, now time.Time) error {
	if len(p.Held) == 0 {
		return nil
	}
	keepUsedSubtitles(p)
	going := goingWith(p.Held)
	add := func(i int, full string) {
		h := &p.Held[i]
		_ = filepath.WalkDir(full, func(f string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() || going[f] || !importer.InsideReal(h.root, filepath.Dir(f)) {
				return nil
			}
			rel, err := filepath.Rel(h.root, f)
			if err != nil {
				return nil
			}
			m := SubtitleMove{From: filepath.ToSlash(rel)}
			to, err := importer.HoldPath(h.root, m.From, now)
			if err == nil {
				to, err = filepath.Rel(h.root, to)
			}
			if err != nil {
				m.Skip = err.Error()
			} else {
				m.To = filepath.ToSlash(to)
			}
			going[f] = true
			h.Subtitles = append(h.Subtitles, m)
			return nil
		})
	}

	// Each held file's own: name.nfo, name-thumb.jpg, metadata/name.jpg.
	folders := map[string]int{} // folders a held file came from: a held file of each
	for i, h := range p.Held {
		dir := filepath.Join(h.root, filepath.FromSlash(path.Dir(h.Path)))
		// A flat Library folder (files loose in it) keeps everything else.
		if dir == filepath.Clean(h.root) {
			continue
		}
		folders[dir] = i
		if t.Kind == "artist" {
			continue
		}
		base := strings.TrimSuffix(path.Base(h.Path), path.Ext(h.Path))
		if mediaStays(dir, going, func(n string) bool { return strings.EqualFold(strings.TrimSuffix(n, filepath.Ext(n)), base) }) {
			continue // a copy of the same name stays and uses them
		}
		for _, d := range []string{dir, filepath.Join(dir, "metadata")} {
			ents, _ := os.ReadDir(d)
			for _, e := range ents {
				n := e.Name()
				if len(n) > len(base) && strings.EqualFold(n[:len(base)], base) && fileExtra.MatchString(n[len(base):]) {
					add(i, filepath.Join(d, n))
				}
			}
		}
	}

	// The show or movie folders, for season art in them and a whole delete.
	tops := map[string]int{}
	if t.Kind == "show" || whole {
		vs, err := database.Select[mediafiles.Version](ctx, db, "versions", "title_id = ?", t.ID)
		if err != nil {
			return err
		}
		for _, v := range vs {
			if v.FolderName == "" || v.SharedFolder {
				continue
			}
			dir, _, err := versionFolder(ctx, db, v)
			if err != nil {
				continue
			}
			dir = filepath.Clean(dir)
			for i, h := range p.Held {
				if h.LibraryFolderID == v.LibraryFolderID && strings.HasPrefix(filepath.Join(h.root, filepath.FromSlash(h.Path)), dir+string(filepath.Separator)) {
					tops[dir] = i
				}
			}
		}
	}
	seasons := map[string]bool{} // season folder names of the seasons going
	var ofSeason *regexp.Regexp
	rootArt := ""
	if t.Kind == "show" && (season != nil || whole) {
		var nums []int
		if season != nil {
			nums = []int{*season}
		} else {
			var err error
			if nums, err = mediafiles.SeasonNumbers(ctx, db, t.ID); err != nil {
				return err
			}
		}
		naming, err := mediafiles.ReadNaming(ctx, db)
		if err != nil {
			return err
		}
		naming = naming.ForShow(t)
		facts := mediafiles.NameFacts{Title: t.Name, TMDB: t.SourceIDs["tmdb"], TVDB: t.SourceIDs["tvdb"], TVmaze: t.SourceIDs["tvmaze"], IMDB: t.SourceIDs["imdb"]}
		if t.Year != nil {
			facts.Year = *t.Year
		}
		for _, n := range nums {
			for _, name := range []string{mediafiles.SeasonFolder(naming, facts, n), "Season " + strconv.Itoa(n), "Season 0" + strconv.Itoa(n)} {
				if name != "" {
					seasons[strings.ToLower(name)] = true
				}
			}
		}
		if season != nil {
			ofSeason = regexp.MustCompile(`(?i)s0*` + strconv.Itoa(*season) + `e\d+`)
			rootArt = "season" + twoDigits(*season) + "-"
			if *season == 0 {
				rootArt = "season-specials-"
			}
		}
		for dir, i := range tops {
			ents, _ := os.ReadDir(dir)
			for _, e := range ents {
				if e.IsDir() && seasons[strings.ToLower(e.Name())] {
					if _, ok := folders[filepath.Join(dir, e.Name())]; !ok {
						folders[filepath.Join(dir, e.Name())] = i
					}
				}
			}
		}
	}
	// An episode's thumbnail or .nfo under a name its video no longer has.
	orphan := regexp.MustCompile(`(?i)s\d+e\d+.*(-thumb\.(jpe?g|png|tbn|webp)|\.nfo|\.trickplay)$`)
	if whole || season != nil {
		for dir, i := range tops {
			folders[dir] = i
		}
	}

	// A folder's art goes with the last held file, which moves only once
	// every other one has: a move that fails stops before it.
	last := len(p.Held) - 1
	// Each folder's own, once no media of it stays. A season delete takes
	// from the show folder only the art named for that season.
	dirs := make([]string, 0, len(folders))
	for dir := range folders {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs) // the dry run lists them as the delete does
	for _, dir := range dirs {
		if _, top := tops[dir]; top && !whole {
			if t.Kind != "show" || season == nil || mediaStays(dir, going, ofSeason.MatchString) || seasonStays(dir, seasons, going) {
				continue
			}
			ents, _ := os.ReadDir(dir)
			for _, e := range ents {
				if n := e.Name(); strings.HasPrefix(strings.ToLower(n), rootArt) && folderArt.MatchString(n) {
					add(last, filepath.Join(dir, n))
				}
			}
			continue
		}
		if mediaStays(dir, going, nil) {
			continue
		}
		ents, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range ents {
			n, full := e.Name(), filepath.Join(dir, e.Name())
			switch {
			case e.IsDir() && serverDirs[strings.ToLower(n)]:
				_ = filepath.WalkDir(full, func(f string, d fs.DirEntry, err error) error {
					if err == nil && d.Type().IsRegular() && imageOrNFO.MatchString(f) {
						add(last, f)
					}
					return nil
				})
			case e.IsDir() && strings.HasSuffix(strings.ToLower(n), ".trickplay"):
				add(last, full)
			case e.IsDir():
			case folderArt.MatchString(n), t.Kind == "show" && orphan.MatchString(n):
				add(last, full)
			}
		}
	}
	return nil
}

// seasonStays says a season folder of the season going, in the show
// folder dir, still holds media.
func seasonStays(dir string, seasons map[string]bool, going map[string]bool) bool {
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if e.IsDir() && seasons[strings.ToLower(e.Name())] && mediaStays(filepath.Join(dir, e.Name()), going, nil) {
			return true
		}
	}
	return false
}

func twoDigits(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// mediaStays says a video or track in dir, or below it, is not among the
// files going. With name set only dir itself is read, and only the names
// it accepts count. A folder that cannot be read counts as holding one.
func mediaStays(dir string, going map[string]bool, name func(string) bool) bool {
	found := false
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			found = true
		case d.IsDir():
			if name != nil && p != dir {
				return filepath.SkipDir
			}
			return nil
		case !importer.IsMedia(filepath.Ext(p)) && !strings.EqualFold(filepath.Ext(p), ".strm"):
			return nil
		case !going[p] && (name == nil || name(d.Name())):
			found = true
		default:
			return nil
		}
		return filepath.SkipAll
	})
	return found
}

// removeLeftoverDirs removes the folders the moved artwork left empty
// (a trickplay or metadata folder), never a folder a held file was in or
// above: those are for removeEmptyFolders.
func removeLeftoverDirs(held []RemoveFile) {
	for _, h := range held {
		own := filepath.Join(h.root, filepath.FromSlash(path.Dir(h.Path)))
		for _, m := range h.Subtitles {
			for d := filepath.Join(h.root, filepath.FromSlash(path.Dir(m.From))); importer.InsideReal(h.root, d) && d != h.root; d = filepath.Dir(d) {
				if rel, err := filepath.Rel(d, own); err == nil && !strings.HasPrefix(rel, "..") {
					break // d holds the held file's folder
				}
				if os.Remove(d) != nil {
					break // only an empty one goes
				}
			}
		}
	}
}
