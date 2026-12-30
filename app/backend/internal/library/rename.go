package library

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// KindRename is the Job that renames Files to the naming pattern.
const KindRename = "rename_files"

// reader reads rows and single rows (the store's read pool fits).
type Reader interface {
	database.Lister
	database.Querier
}

// RenameStep is one File in a rename. From and To are relative to the
// Library folder. A step with Skip set is shown but never carried out.
type RenameStep struct {
	FileID          int64  `json:"file_id"`
	TitleID         int64  `json:"title_id"`
	TitleName       string `json:"title_name"`
	VersionID       int64  `json:"version_id"`
	LibraryFolderID int64  `json:"library_folder_id"`
	Origin          string `json:"origin"`
	From            string `json:"from"`
	To              string `json:"to,omitempty"`
	Skip            string `json:"skip,omitempty"`
	// AlbumID is the album of a track file, so an album page can show its
	// own part of the artist's rename.
	AlbumID int64 `json:"album_id,omitempty"`
	// Result is what the rename did with this step: renamed, or failed
	// and why.
	Result string `json:"result,omitempty"`
	// Subtitles are the subtitle files beside the video
	// (name.lang[.hi|.forced].ext) and the sound files named like it; they
	// follow it to its new name.
	Subtitles []SubtitleMove `json:"subtitles,omitempty"`
	// FolderKept says why a movie folder the naming pattern would rename
	// keeps its old name (#1502); the file itself may still be renamed.
	FolderKept string `json:"folder_kept,omitempty"`
	// FolderFrom and FolderTo are the show folder this File's show moves
	// from and to, when the rename also renames show folders.
	FolderFrom string `json:"folder_from,omitempty"`
	FolderTo   string `json:"folder_to,omitempty"`
	root       string
	// restyle marks a folder change that no word from the file asks for
	// (#1633): only a rename the user confirms makes it.
	restyle bool
}

// SubtitleMove is one subtitle or sound file that follows its video in a
// rename. From and To are relative to the Library folder; a move with Skip
// set is shown but never carried out (the video still moves).
type SubtitleMove struct {
	From   string `json:"from"`
	To     string `json:"to,omitempty"`
	Skip   string `json:"skip,omitempty"`
	Result string `json:"result,omitempty"`
	// Sound marks a sound file, so the preview can call it one.
	Sound bool `json:"sound,omitempty"`
	// pair marks the .sub of a VobSub pair: it goes with the .idx just
	// before it, or not at all.
	pair bool
}

// besideSubtitles lists the subtitle files next to a video (relative to
// the Library folder), in name order, as groups that move together. Only
// plain files count. A picture (VobSub) .sub is a pair with the .idx of
// the same name, listed .idx first; a .sub with no .idx goes alone only
// when it is clearly text, else it is left where it is.
func besideSubtitles(root, rel string) [][]string {
	return besideSubtitlesWith(root, rel, nil)
}

// readDir, when set, lists the entries of dir that may belong to the video
// named base (a rename plan reads each folder once).
func besideSubtitlesWith(root, rel string, readDir func(dir, base string) ([]os.DirEntry, bool)) [][]string {
	dir := filepath.Join(root, filepath.FromSlash(path.Dir(rel)))
	base := strings.TrimSuffix(path.Base(rel), path.Ext(rel))
	var ents []os.DirEntry
	if readDir != nil {
		var ok bool
		if ents, ok = readDir(dir, base); !ok {
			return nil
		}
	} else {
		var err error
		if ents, err = os.ReadDir(dir); err != nil {
			return nil
		}
	}
	idx := map[string]string{} // lower-case stem of each .idx: its name
	var longer []string        // lower-case stems of other videos named base.something (a flat folder)
	for _, e := range ents {
		n := e.Name()
		if e.Type().IsRegular() && strings.EqualFold(path.Ext(n), ".idx") {
			idx[strings.ToLower(strings.TrimSuffix(n, path.Ext(n)))] = n
		}
		if s := strings.ToLower(strings.TrimSuffix(n, path.Ext(n))); e.Type().IsRegular() && importer.IsVideo(path.Ext(n)) && strings.HasPrefix(s, strings.ToLower(base)+".") {
			longer = append(longer, s)
		}
	}
	var out [][]string
	for _, e := range ents {
		n := e.Name()
		if !e.Type().IsRegular() || !subtitleNames().IsBeside(base, n) || ownedByLonger(longer, n) {
			continue
		}
		one := path.Join(path.Dir(rel), n)
		if strings.EqualFold(path.Ext(n), ".sub") {
			if partner, ok := idx[strings.ToLower(strings.TrimSuffix(n, path.Ext(n)))]; ok {
				out = append(out, []string{path.Join(path.Dir(rel), partner), one})
				continue
			}
			if !textSub(filepath.Join(dir, n)) {
				continue
			}
		}
		out = append(out, []string{one})
	}
	return out
}

// ownedByLonger says a subtitle is named after another video whose name
// starts with this one's (Up.De.srt beside Up.De.mkv): it is that video's.
func ownedByLonger(stems []string, name string) bool {
	s := strings.ToLower(strings.TrimSuffix(name, path.Ext(name)))
	for _, o := range stems {
		if s == o || strings.HasPrefix(s, o+".") {
			return true
		}
	}
	return false
}

// textSub reads the head of a .sub file and says whether it is clearly text.
func textSub(p string) bool {
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	head := make([]byte, 4096)
	n, _ := io.ReadFull(f, head)
	return subtitleNames().TextSub(head[:n])
}

// planSubtitles works out where each subtitle and sound file beside a
// renamed video goes: the video's new name, then the same language and tags.
// The files of a pair are skipped together when either cannot move. own says no
// other title uses the folder.
func planSubtitles(root, from, to string, taken map[string]bool, rows *planRows, own bool) []SubtitleMove {
	oldBase := strings.TrimSuffix(path.Base(from), path.Ext(from))
	newBase := strings.TrimSuffix(path.Base(to), path.Ext(to))
	var out []SubtitleMove
	groups := besideSubtitlesWith(root, from, rows.readDir)
	if d := rows.index(filepath.Join(root, filepath.FromSlash(path.Dir(from)))); d != nil {
		for _, n := range besideSound(oldBase, d.startingWith(oldBase), own) {
			groups = append(groups, []string{path.Join(path.Dir(from), n)})
		}
	}
	for _, group := range groups {
		// Two copies of one name see the same sound file; it moves once. The
		// NUL keeps the note apart from the target names in taken.
		source := "\x00" + strings.ToLower(filepath.Join(root, group[0]))
		if isSoundFile(group[0]) && taken[source] {
			continue
		}
		ms := make([]SubtitleMove, len(group))
		skip := ""
		for i, sub := range group {
			ms[i] = SubtitleMove{From: sub, Sound: isSoundFile(sub), pair: i > 0}
			nt := path.Join(path.Dir(to), newBase+path.Base(sub)[len(oldBase):])
			fromAbs := filepath.Join(root, filepath.FromSlash(sub))
			toAbs := filepath.Join(root, filepath.FromSlash(nt))
			switch {
			case !filepath.IsLocal(filepath.FromSlash(nt)):
				ms[i].Skip = "the name would leave the Library folder"
			case taken[strings.ToLower(nt)]:
				ms[i].Skip = "another file in this rename gets the same name"
			case importer.PathTooLong(toAbs) != "":
				ms[i].Skip = importer.PathTooLong(toAbs)
			default:
				if other, err := os.Stat(toAbs); err == nil {
					if self, _ := os.Stat(fromAbs); !os.SameFile(self, other) {
						ms[i].Skip = "a file named " + path.Base(nt) + " is already there"
					}
				}
			}
			ms[i].To = nt
			if skip == "" {
				skip = ms[i].Skip
			}
		}
		for i := range ms {
			if skip != "" {
				if ms[i].Skip == "" {
					ms[i].Skip = "its other half cannot move: " + skip
				}
				ms[i].To = ""
				continue
			}
			taken[strings.ToLower(ms[i].To)] = true
			taken[source] = true
		}
		out = append(out, ms...)
	}
	return out
}

// renameCrash lets tests stop a rename at a stage ("before_move",
// "after_move") as if the process died there.
var renameCrash func(stage string) error

// addMediaLabels fills an audio codec, channel count or HDR kind the release
// name left out from what the media inspection read: a hash-named file says
// nothing in its name, and a mono release rarely writes 1.0, while the
// inspection still knows. The inspected codec wins over a release name that
// names another one (see NameFacts.AddMedia).
func addMediaLabels(f mediafiles.File, fa *mediafiles.NameFacts) {
	if tn, ok := f.MediaInfo["torrent_name"].(string); ok {
		fa.Torrent = tn // the name of the download the file came in ({release_torrent})
	}
	fa.AddMedia(f.MediaInfo)
	// A file Radarr or Sonarr named "[EAC3 Atmos 5.1]" with no release kept
	// keeps its Atmos on rename.
	fa.AddAtmos(path.Base(strings.ReplaceAll(f.RelativePath, `\`, "/")))
	if g := strings.TrimSpace(f.ReleaseGroup()); g != "" && !releasename.IsRepostMark(g) {
		fa.Group = g
	}
	if v, ok := f.MediaInfo["french_version"].(string); ok {
		fa.AddFrenchVersion(v)
	}
}

// fileFacts are the naming facts for a File already in the Library: the
// same ones its import used (the release name and its quality step), except
// an audio codec, channel count or HDR kind the release name left out, which
// the inspection fills (see addMediaLabels).
func fileFacts(t mediafiles.Title, f mediafiles.File) mediafiles.NameFacts {
	release := ""
	if f.ReleaseName != nil {
		release = *f.ReleaseName
	}
	year := 0
	if t.Year != nil {
		year = *t.Year
	}
	ext := path.Ext(f.RelativePath)
	fa := mediafiles.FactsFrom(t.Name, year, t.SourceIDs, releasename.Parse(release, releasename.Hints{}), release, ext)
	addMediaLabels(f, &fa)
	edition := mediafiles.EditionOf(f.RelativePath, f.MediaInfo)
	if _, ok := f.MediaInfo["edition"].(string); ok || edition != "" {
		fa.Edition = edition
	}
	if step, ok := f.MediaInfo["step"].(string); ok && step != "" {
		fa.Step = step
	}
	return fa
}

// fileEpisodes lists the episodes a File holds, in episode order.
func fileEpisodes(ctx context.Context, db Reader, f mediafiles.File, slotItems map[int64]mediafiles.Item) ([]importer.Episode, error) {
	var out []importer.Episode
	for _, sid := range f.SlotIDs {
		var it mediafiles.Item
		if slotItems != nil {
			var ok bool
			if it, ok = slotItems[sid]; !ok {
				continue
			}
		} else {
			var itemID int64
			if err := db.QueryRowContext(ctx, "SELECT item_id FROM slots WHERE id = ?", sid).Scan(&itemID); err != nil {
				continue
			}
			if err := database.Get(ctx, db, "items", itemID, &it); err != nil {
				return nil, err
			}
		}
		e := importer.Episode{Ref: mediafiles.EpisodeRef{ItemID: it.ID}, SlotID: sid}
		if it.Numbers.Season != nil {
			e.Ref.Season = *it.Numbers.Season
		}
		if it.Numbers.Episode != nil {
			e.Ref.Episode = *it.Numbers.Episode
		}
		if it.Numbers.Absolute != nil {
			e.Ref.Absolute = *it.Numbers.Absolute
		}
		if it.Numbers.AltSeason != nil && it.Numbers.AltEpisode != nil {
			e.Ref.AltSeason, e.Ref.AltEpisode = *it.Numbers.AltSeason, *it.Numbers.AltEpisode
		}
		if it.AirDay != nil {
			e.Ref.AirDay = *it.AirDay
		}
		if it.Name != nil {
			e.Name = *it.Name
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Ref.Season != out[j].Ref.Season {
			return out[i].Ref.Season < out[j].Ref.Season
		}
		return out[i].Ref.Episode < out[j].Ref.Episode
	})
	return out, nil
}

// episodeFacts are the naming facts of an episode File in the Library.
func episodeFacts(t mediafiles.Title, f mediafiles.File, eps []importer.Episode) mediafiles.EpisodeFacts {
	release := ""
	if f.ReleaseName != nil {
		release = *f.ReleaseName
	}
	year := 0
	if t.Year != nil {
		year = *t.Year
	}
	order := mediafiles.OrderAired
	if t.EpisodeOrder != nil && *t.EpisodeOrder != "" {
		order = *t.EpisodeOrder
	}
	if t.EpisodeGroupID != nil && *t.EpisodeGroupID != "" {
		eps = importer.NamedEpisodes(eps)
		sort.SliceStable(eps, func(i, j int) bool {
			if eps[i].Ref.Season != eps[j].Ref.Season {
				return eps[i].Ref.Season < eps[j].Ref.Season
			}
			return eps[i].Ref.Episode < eps[j].Ref.Episode
		})
	}
	fa := importer.EpisodeFactsFor(t.Name, year, t.SourceIDs, order, releasename.Parse(release, releasename.Hints{Show: true}), release, path.Ext(f.RelativePath), eps)
	addMediaLabels(f, &fa.NameFacts)
	if step, ok := f.MediaInfo["step"].(string); ok && step != "" {
		fa.Step = step
	}
	return fa
}

// albumFacts are an album's naming facts and its disc count.
type albumFacts struct {
	f     mediafiles.TrackFacts
	discs int
}

// trackFacts are the naming facts of a track File in the Library: its
// track (the first Slot's), album (and its id) and artist. ok is false for
// a File that holds no track.
func trackFacts(ctx context.Context, db Reader, t mediafiles.Title, f mediafiles.File, cache map[int64]albumFacts, slotItems map[int64]mediafiles.Item) (mediafiles.TrackFacts, int64, bool, error) {
	if len(f.SlotIDs) == 0 {
		return mediafiles.TrackFacts{}, 0, false, nil
	}
	var it mediafiles.Item
	if slotItems != nil {
		var ok bool
		if it, ok = slotItems[f.SlotIDs[0]]; !ok {
			return mediafiles.TrackFacts{}, 0, false, nil
		}
	} else {
		var itemID int64
		if err := db.QueryRowContext(ctx, "SELECT item_id FROM slots WHERE id = ?", f.SlotIDs[0]).Scan(&itemID); err != nil {
			return mediafiles.TrackFacts{}, 0, false, nil
		}
		if err := database.Get(ctx, db, "items", itemID, &it); err != nil {
			return mediafiles.TrackFacts{}, 0, false, err
		}
	}
	if it.Kind != "track" || it.PartID == nil {
		return mediafiles.TrackFacts{}, 0, false, nil
	}
	af, ok := cache[*it.PartID]
	if !ok {
		var err error
		af.f, af.discs, err = importer.AlbumFacts(ctx, db, t.Name, *it.PartID)
		if err != nil {
			return mediafiles.TrackFacts{}, 0, false, err
		}
		cache[*it.PartID] = af
	}
	tf := af.f
	tf.Discs, tf.Disc = af.discs, 1
	if it.Numbers.Disc != nil && *it.Numbers.Disc > 0 {
		tf.Disc = *it.Numbers.Disc
	}
	if it.Numbers.Track != nil {
		tf.Track = *it.Numbers.Track
	}
	if it.Name != nil {
		tf.Title = *it.Name
	}
	tf.Ext = path.Ext(f.RelativePath)
	return tf, *it.PartID, true, nil
}

// PlanRename works out the new name of every main File of the given Titles
// (every Title when titleIDs is empty) under the naming settings. Files that
// would keep their name are left out. Nothing on disk changes.
func PlanRename(ctx context.Context, db Reader, titleIDs []int64) ([]RenameStep, error) {
	return PlanRenameWith(ctx, db, titleIDs, false)
}

// PlanRenameWith is PlanRename that, with showFolders, also moves each
// show to the folder the show folder pattern gives.
func PlanRenameWith(ctx context.Context, db Reader, titleIDs []int64, showFolders bool) ([]RenameStep, error) {
	ns, err := mediafiles.ReadNaming(ctx, db)
	if err != nil {
		return nil, err
	}
	return planRename(ctx, db, ns, titleIDs, showFolders)
}

// PlanRenameHashed is PlanRename with the plan hash a rename must be
// asked with, so it does only what this preview showed.
func PlanRenameHashed(ctx context.Context, db Reader, titleIDs []int64) ([]RenameStep, string, error) {
	return PlanRenameHashedWith(ctx, db, titleIDs, false)
}

// PlanRenameHashedWith is PlanRenameHashed with the show folder choice.
func PlanRenameHashedWith(ctx context.Context, db Reader, titleIDs []int64, showFolders bool) ([]RenameStep, string, error) {
	ns, err := mediafiles.ReadNaming(ctx, db)
	if err != nil {
		return nil, "", err
	}
	plan, err := planRename(ctx, db, ns, titleIDs, showFolders)
	if err != nil {
		return nil, "", err
	}
	return plan, planHash(plan, ns), nil
}

// planHash is the SHA-256 of every step's file, old and new name and skip,
// and of the naming settings.
func planHash(plan []RenameStep, ns mediafiles.NamingSettings) string {
	h := sha256.New()
	ns.AdoptScanLimit, ns.MusicAdoptScanLimit = 0, 0 // not naming choices
	set, _ := json.Marshal(ns)
	h.Write(set)
	for _, st := range plan {
		fmt.Fprintf(h, "\n%d\x00%s\x00%s\x00%s", st.FileID, st.From, st.To, st.Skip)
		for _, m := range st.Subtitles {
			fmt.Fprintf(h, "\n\x01%s\x00%s\x00%s", m.From, m.To, m.Skip)
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

func planRename(ctx context.Context, db Reader, ns mediafiles.NamingSettings, titleIDs []int64, showFolders bool) ([]RenameStep, error) {
	where, args := "state != 'removed' ORDER BY sort_name, id", []any{}
	if len(titleIDs) > 0 {
		where = "state != 'removed' AND id IN (" + strings.TrimSuffix(strings.Repeat("?,", len(titleIDs)), ",") + ") ORDER BY sort_name, id"
		for _, id := range titleIDs {
			args = append(args, id)
		}
	}
	titles, err := database.Select[mediafiles.Title](ctx, db, "titles", where, args...)
	if err != nil {
		return nil, err
	}
	out := []RenameStep{}
	claimed := map[string]int64{} // new movie folder -> the Version moving into it
	var sf *showFolderPlan
	if showFolders {
		if sf, err = newShowFolderPlan(ctx, db); err != nil {
			return nil, err
		}
	}
	filesByTitle, rows, err := mainFiles(ctx, db, titles)
	if err != nil {
		return nil, err
	}
	if sf != nil {
		rows.liveFolders = sf.folders
		if err := sf.preloadBusy(ctx, db, ns, titles, rows); err != nil {
			return nil, err
		}
	}
	for _, t := range titles {
		files := filesByTitle[t.ID]
		if sf == nil || t.Kind != "show" {
			steps, err := planTitle(ctx, db, ns, t, files, claimed, nil, rows)
			if err != nil {
				return nil, err
			}
			out = append(out, steps...)
			continue
		}
		steps, err := sf.plan(ctx, db, ns, t, files, claimed, rows)
		if err != nil {
			return nil, err
		}
		out = append(out, steps...)
	}
	return out, nil
}

// planTitle plans the main Files of one Title. folders, when set, holds
// the new show folder of each Version (by id) or why it keeps its own.
func planTitle(ctx context.Context, db Reader, ns mediafiles.NamingSettings, t mediafiles.Title, files []mediafiles.File, claimed map[string]int64, folders map[int64]folderChoice, rows *planRows) ([]RenameStep, error) {
	out := []RenameStep{}
	{
		taken := map[string]bool{}
		albums := map[int64]albumFacts{}
		versions, folderRows := rows.versions, rows.folders
		if versions == nil {
			versions, folderRows = map[int64]mediafiles.Version{}, map[int64]mediafiles.LibraryFolder{}
		}
		for _, f := range files {
			v, ok := versions[f.VersionID]
			if !ok {
				if err := database.Get(ctx, db, "versions", f.VersionID, &v); err != nil {
					return nil, err
				}
				versions[f.VersionID] = v
			}
			lf, ok := folderRows[v.LibraryFolderID]
			if !ok {
				if err := database.Get(ctx, db, "library_folders", v.LibraryFolderID, &lf); err != nil {
					return nil, err
				}
				folderRows[v.LibraryFolderID] = lf
			}
			if lf.LookOnly {
				continue // HolyArrs never renames in a look-only folder
			}
			st := RenameStep{FileID: f.ID, TitleID: t.ID, TitleName: t.Name, VersionID: v.ID, LibraryFolderID: lf.ID, Origin: f.Origin,
				From: f.RelativePath, root: lf.Path}
			var to string
			if t.Kind != "show" && t.Kind != "artist" {
				facts := fileFacts(t, f)
				name := importer.NameWithEdition(ns, mediafiles.FileName(ns, facts), facts.Edition)
				dir := path.Dir(f.RelativePath)
				if dir == "." {
					dir = v.FolderName
				}
				to = path.Join(dir, name)
				if t.Kind == "movie" {
					moved, why, restyle := movieFolderMove(ns, t, v, lf.Path, f.RelativePath, to, facts, rows)
					st.FolderKept, st.restyle = why, restyle
					if moved != to {
						// Two Versions never move into one new folder.
						k := strings.ToLower(lf.Path + "|" + path.Dir(moved))
						used, err := rows.folderUsedByOther(ctx, db, lf.ID, v.ID, path.Dir(moved))
						if err != nil {
							return nil, err
						}
						if used {
							st.FolderKept = "the folder keeps its name " + path.Base(v.FolderName) + ": another movie or copy already uses the folder " + path.Base(path.Dir(moved))
						} else if other, ok := claimed[k]; !ok || other == v.ID {
							claimed[k] = v.ID
							to = moved
						} else {
							st.FolderKept = "the folder keeps its name " + path.Base(v.FolderName) + ": another movie or copy in this rename gets the folder " + path.Base(path.Dir(moved))
						}
					}
				}
			}
			if t.Kind == "show" {
				// An episode file: show folder, season folder, episode name,
				// the same function the import uses.
				eps, err := fileEpisodes(ctx, db, f, rows.slotItems)
				if err != nil {
					return nil, err
				}
				if len(eps) == 0 {
					continue
				}
				folder := v.FolderName
				if c, ok := folders[v.ID]; ok {
					if c.to != "" {
						folder = c.to
						st.FolderFrom, st.FolderTo = v.FolderName, c.to
					}
					st.FolderKept = c.kept
				}
				// The show's own season folder choice. A file straight in the
				// show folder joins a season folder already on disk under
				// another spelling, as an import does, so no season is split.
				sns := ns.ForShow(t)
				ef := episodeFacts(t, f, eps)
				season := mediafiles.SeasonFolder(sns, ef.NameFacts, ef.Season)
				if path.Dir(f.RelativePath) == v.FolderName {
					season = importer.ExistingSeasonFolder(filepath.Join(lf.Path, filepath.FromSlash(v.FolderName)), ef.Season, season)
				}
				to = path.Join(folder, season, mediafiles.EpisodeFile(sns, ef))
			}
			if t.Kind == "artist" {
				// A track file: artist folder, album folder, disc folder,
				// track name, the same function the album import uses.
				tf, partID, ok, err := trackFacts(ctx, db, t, f, albums, rows.slotItems)
				if err != nil {
					return nil, err
				}
				if !ok {
					continue
				}
				to = mediafiles.TrackPath(ns, v.FolderName, tf)
				st.AlbumID = partID
			}
			fromAbs := filepath.Join(lf.Path, filepath.FromSlash(f.RelativePath))
			toAbs := filepath.Join(lf.Path, filepath.FromSlash(to))
			switch {
			case to == f.RelativePath && st.FolderKept == "":
				continue
			case to == f.RelativePath:
				st.Skip = st.FolderKept // only the folder would change, and it cannot
			case f.Origin != "imported" && f.Origin != "adopted":
				st.Skip = "found on disk, not imported or adopted; HolyArrs never renames it"
			case !filepath.IsLocal(filepath.FromSlash(to)) || !filepath.IsLocal(filepath.FromSlash(f.RelativePath)):
				st.Skip = "the name would leave the Library folder"
			case taken[strings.ToLower(to)]:
				st.Skip = "another file in this rename gets the same name"
			case importer.PathTooLong(toAbs) != "":
				st.Skip = importer.PathTooLong(toAbs)
			case !rows.insideReal(lf.Path, filepath.Dir(fromAbs)) || !rows.insideReal(lf.Path, filepath.Dir(toAbs)):
				st.Skip = "a link leads the file or its new name outside the Library folder"
			default:
				if !rows.statRootOK(lf.Path) {
					st.Skip = "the Library folder cannot be reached"
				} else if skip := rows.checkRenamePaths(lf.Path, f.RelativePath, to); skip != "" {
					st.Skip = skip
				} else if owned, err := rows.ownedElsewhere(ctx, db, lf, f); err != nil {
					return nil, err
				} else if owned {
					st.Skip = whyOwned
				}
			}
			if st.Skip == "" {
				st.To = to
				taken[strings.ToLower(to)] = true
				if t.Kind != "artist" { // music has no subtitles or sound files
					own := !v.SharedFolder && v.FolderName != "" && strings.HasPrefix(f.RelativePath, v.FolderName+"/")
					if own {
						used, err := rows.folderUsedByOther(ctx, db, lf.ID, v.ID, v.FolderName)
						if err != nil {
							return nil, err
						}
						own = !used
					}
					st.Subtitles = planSubtitles(lf.Path, f.RelativePath, to, taken, rows, own)
				}
			}
			out = append(out, st)
		}
	}
	keepSharedSound(out, rows)
	return out, nil
}

// keepSharedSound leaves a sound file where a video of the same old name is
// not renamed: it may be that video's sound.
func keepSharedSound(steps []RenameStep, rows *planRows) {
	full := func(st RenameStep, rel string) string { return filepath.Join(st.root, filepath.FromSlash(rel)) }
	going := map[string]bool{}
	for _, st := range steps {
		if st.To != "" {
			going[full(st, st.From)] = true
		}
	}
	for _, st := range steps {
		video := full(st, st.From)
		stem := strings.TrimSuffix(filepath.Base(video), filepath.Ext(video))
		for i, m := range st.Subtitles {
			if !m.Sound || m.To == "" {
				continue
			}
			d := rows.index(filepath.Dir(video))
			if d == nil {
				continue
			}
			for _, e := range d.startingWith(stem) {
				n := e.Name()
				if !e.IsDir() && importer.IsVideo(filepath.Ext(n)) && strings.EqualFold(strings.TrimSuffix(n, filepath.Ext(n)), stem) && !going[filepath.Join(filepath.Dir(video), n)] {
					st.Subtitles[i].To, st.Subtitles[i].Skip = "", n+" keeps the same name"
					break
				}
			}
		}
	}
}

// ApplyRename carries out the steps of a plan that are not skipped. Each
// step is written to rename_steps before the disk changes, so a run cut off
// halfway is finished by RecoverRenames. It returns how many Files moved.
func (s *Service) ApplyRename(ctx context.Context, plan []RenameStep, jobID int64, by domain.Actor) (int, error) {
	unlock := s.Store.LockFiles()
	defer unlock()
	return s.applyRenameLocked(ctx, plan, jobID, by, nil)
}

// movieFolderMove is where a movie's file goes when its folder moves: into
// the Group by genre / first letter folder, or to the folder name the
// folder pattern gives (#1633). The folder moves with this video, its
// subtitles, HolyArrs' own ID files and everything else in it (.nfo,
// artwork, an Extras folder, notes; see movesWithMovie). When it cannot
// move (a folder with that name is already there, or the folder holds
// another video or a link), it returns to and why, so the preview and the log
// can say it. restyle is true when the new name needs no word from the file
// moveSubtitleRows points a show's subtitle rows and open subtitle saves
// under its old folder at the new one, in the folder step's transaction.
func moveSubtitleRows(ctx context.Context, tx *sql.Tx, versionID int64, oldRel, toRel, now string, moved func(string) (string, bool)) error {
	if err := mediafiles.RewritePaths(ctx, tx, `SELECT id, relative_path FROM subtitles WHERE relative_path IS NOT NULL
		AND file_id IN (SELECT id FROM files WHERE version_id = ?)`,
		"UPDATE subtitles SET relative_path = ?, updated_at = '"+now+"' WHERE id = ?", versionID, moved); err != nil {
		return err
	}
	return mediafiles.RewritePaths(ctx, tx, `SELECT id, relative_path FROM subtitle_saves WHERE file_id IN (SELECT id FROM files WHERE version_id = ?)`,
		"UPDATE subtitle_saves SET relative_path = ? WHERE id = ?", versionID, func(p string) (string, bool) {
			if !strings.HasPrefix(p, oldRel+"/") {
				return "", false
			}
			return toRel + p[len(oldRel):], true
		})
}

const openSubtitleSavesBatchSQL = `SELECT f.version_id, COUNT(*)
	FROM subtitle_saves ss
	CROSS JOIN files f ON f.id = ss.file_id
	WHERE f.version_id IN (SELECT value FROM json_each(?))
	GROUP BY f.version_id`

// openSubtitleSavesByVersion counts open subtitle saves per Version ID in one query.
func openSubtitleSavesByVersion(ctx context.Context, db Reader, versionIDs []int64) (map[int64]int, error) {
	out := map[int64]int{}
	if len(versionIDs) == 0 {
		return out, nil
	}
	raw, err := json.Marshal(versionIDs)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, openSubtitleSavesBatchSQL, string(raw))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var vid int64
		var n int
		if err := rows.Scan(&vid, &n); err != nil {
			return nil, err
		}
		out[vid] = n
	}
	return out, rows.Err()
}
