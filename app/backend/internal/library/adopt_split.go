package library

import (
	"cmp"
	"context"
	"database/sql"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// splitOnDisk says whether main (relative to root), the video a take-over
// would make the movie's File, is only one part of the movie: the number of
// files it came in and the parts, main first; 0 when it is not. folder is
// the movie's folder, or main itself for a movie that is a single video in
// the Library folder or a collection; its parts then lie beside it.
func splitOnDisk(ctx context.Context, md metadata.Provider, root, folder, main string, minutes int, names ...string) (int, []AdoptVideo) {
	// Most names have no part number: then nothing is read. A Library folder
	// full of loose movies would else be read once for each of them.
	if !importer.NamedAsPart(filepath.FromSlash(main)) {
		return 0, nil
	}
	var vids []AdoptVideo
	if folder == main {
		vids = videosBeside(root, path.Dir(main))
	} else {
		vids = listVideosWhere(root, folder, maxScanVideos, func(rel string) bool { return !movieExtraIn(folder, rel) }, names...)
	}
	return splitAmong(ctx, md, root, main, vids, minutes, names...)
}

// videosBeside lists the videos directly in the folder dir of the Library
// folder root, no extras. It reads through an os.Root, so dir cannot lead out
// of the Library folder. A linked video counts when links are followed.
func videosBeside(root, dir string) []AdoptVideo {
	r, err := os.OpenRoot(root)
	if err != nil {
		return nil
	}
	defer r.Close()
	d, err := r.Open(filepath.FromSlash(dir))
	if err != nil {
		return nil
	}
	defer d.Close()
	ents, _ := d.ReadDir(-1)
	var vids []AdoptVideo
	for _, e := range ents {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") || !videoExt[strings.ToLower(path.Ext(e.Name()))] || MovieExtra(e.Name()) {
			continue
		}
		rel := path.Join(dir, e.Name())
		fi, err := r.Lstat(filepath.FromSlash(rel))
		if err != nil {
			continue
		}
		if linked, ok := importer.LinkedFile(filepath.Join(root, filepath.FromSlash(rel))); ok {
			fi = linked
		}
		if fi.Mode().IsRegular() {
			vids = append(vids, AdoptVideo{Path: rel, Size: fi.Size()})
		}
	}
	slices.SortFunc(vids, func(a, b AdoptVideo) int { return cmp.Compare(a.Path, b.Path) })
	return vids
}

// splitAmong is splitOnDisk among the videos vids.
func splitAmong(ctx context.Context, md metadata.Provider, root, main string, vids []AdoptVideo, minutes int, names ...string) (int, []AdoptVideo) {
	full := func(rel string) string { return filepath.Join(root, filepath.FromSlash(rel)) }
	paths := make([]string, len(vids))
	for i, v := range vids {
		paths[i] = full(v.Path)
	}
	n, found, films := importer.SplitMovie(full(main), paths, minutes, names...)
	if n > 0 && filmInSeries(ctx, md, films, names) {
		return 0, nil
	}
	var parts []AdoptVideo
	for _, p := range found {
		if i := slices.Index(paths, p); i >= 0 {
			parts = append(parts, vids[i])
		}
	}
	return n, parts
}

// filmInSeries says whether the part numbers nums, in the names of files that
// look like parts of the movie called names[0], are those of films: "Dune
// Part 1" and "Dune Part 2" are two when there is a film "Dune: Part Two".
// Without an answer it says so too, so a doubt takes no movie's File away.
func filmInSeries(ctx context.Context, md metadata.Provider, nums []int, names []string) bool {
	if md == nil || len(nums) == 0 || len(names) == 0 {
		return false
	}
	found, err := md.Search(ctx, names[0]+" part", 0)
	if err != nil {
		return true
	}
	return slices.ContainsFunc(found, func(m metadata.Movie) bool {
		base, n := importer.NamePart(m.Name)
		return slices.Contains(nums, n) && sameMovieName(base, names[0])
	})
}

// adoptedBefore answers a choice of one file that is on record already: the
// movie it was brought in as, also when it is a part of a split one, which
// has no File.
func (s *Service) adoptedBefore(ctx context.Context, lf mediafiles.LibraryFolder, c AdoptChoice, owner mediafiles.AdoptedFileOwner) (int64, string, error) {
	if !owner.Assigned {
		id, err := TitleByTMDB(ctx, s.Store.Read(), c.TMDB)
		if err != nil {
			return 0, "", err
		}
		if id == owner.TitleID {
			if n, _ := splitOnDisk(ctx, nil, lf.Path, c.Folder, c.Folder, 0, s.namesOf(ctx, id)...); n > 0 {
				return id, "", nil
			}
		}
	}
	if err := checkAdoptedOwner(ctx, s.Store.Read(), owner, c.TMDB); err != nil {
		return 0, "", err
	}
	return owner.TitleID, c.Folder, nil
}

// SplitCopy says whether the video at rel (in the Library folder), found
// for the movie Version versionID, is only one part of the movie, so another
// app's record of it does not make it the whole movie.
func (s *Service) SplitCopy(ctx context.Context, titleID, versionID int64, rel string) bool {
	v, err := versionOf(ctx, s.Store.Read(), titleID, versionID)
	if err != nil || v.FolderName == "" {
		return false
	}
	var lf mediafiles.LibraryFolder
	if database.Get(ctx, s.Store.Read(), "library_folders", v.LibraryFolderID, &lf) != nil {
		return false
	}
	n, _ := splitOnDisk(ctx, s.Metadata, lf.Path, v.FolderName, rel, s.runtimeOf(ctx, titleID), s.namesOf(ctx, titleID)...)
	return n > 0
}

// holdIfSplit takes the biggest video out of a new movie's File when it is
// one part of the movie: the movie comes in without a File and waits for a
// person.
func (s *Service) holdIfSplit(ctx context.Context, root, folder string, a *Adoption, minutes int, names ...string) {
	if a.File == "" {
		return
	}
	n, parts := splitOnDisk(ctx, s.Metadata, root, folder, a.File, minutes, names...)
	if n == 0 {
		return
	}
	a.Split, a.Parts = importer.SplitWhy(n), parts
	a.File, a.Size = "", 0
}

// recordParts records the parts of a split movie that has no folder of its
// own as found files. A rescan records those of a movie folder itself, but
// never looks for more files of a loose or a shared one.
func (s *Service) recordParts(ctx context.Context, lf mediafiles.LibraryFolder, titleID int64, parts []AdoptVideo, by domain.Actor) error {
	vs, err := database.Select[mediafiles.Version](ctx, s.Store.Read(), "versions", "title_id = ? AND is_main = 1", titleID)
	if err != nil || len(vs) != 1 {
		return err
	}
	for _, vid := range parts {
		release := strings.TrimSuffix(path.Base(vid.Path), path.Ext(vid.Path))
		info, _ := InspectLibraryVideo(lf.Path, vid.Path, nil, false, mediafiles.OriginalLanguageOf(ctx, s.Store.Read(), vs[0].ID))
		if info == nil {
			info = map[string]any{}
		}
		reason := "movie_more_than_one"
		f := &mediafiles.File{SlotIDs: []int64{}, VersionID: vs[0].ID, RelativePath: vid.Path, Size: vid.Size, AddedAt: s.now(),
			Quality: mediafiles.OwnedQuality(release, info), Languages: InspectedLanguages(info), MediaInfo: info, ReleaseName: &release,
			Origin: "found", PlacedBy: "none", Role: "main", State: "present", LeftoverReason: &reason}
		if err := s.Store.Write(ctx, func(tx *sql.Tx) error { _, err := database.Insert(tx, "files", f, by); return err }); err != nil {
			return err
		}
	}
	return nil
}

// runtimeOf is a movie's runtime in minutes, 0 when not known.
func (s *Service) runtimeOf(ctx context.Context, titleID int64) int {
	items, err := database.Select[mediafiles.Item](ctx, s.Store.Read(), "items", "title_id = ?", titleID)
	if err != nil || len(items) != 1 || items[0].Runtime == nil {
		return 0
	}
	return *items[0].Runtime
}

// holdSplitMovie moves an empty Slot to Review when the videos a rescan
// found in its movie's folder are the parts of a split movie. It does so
// only as they are first noticed, so what a person then chooses (search
// again, stop looking) stands.
func (s *Service) holdSplitMovie(ctx context.Context, lf mediafiles.LibraryFolder, v mediafiles.Version, found []mediafiles.File, by domain.Actor) error {
	if !slices.ContainsFunc(found, func(f mediafiles.File) bool { return f.LeftoverReason == nil }) {
		return nil
	}
	vids := make([]AdoptVideo, len(found))
	for i, f := range found {
		vids[i] = AdoptVideo{Path: f.RelativePath, Size: f.Size}
	}
	biggest := slices.MaxFunc(vids, func(a, b AdoptVideo) int { return cmp.Compare(a.Size, b.Size) })
	n, _ := splitAmong(ctx, s.Metadata, lf.Path, biggest.Path, vids, s.runtimeOf(ctx, v.TitleID), s.namesOf(ctx, v.TitleID)...)
	if n == 0 {
		return nil
	}
	return s.Store.Write(ctx, func(tx *sql.Tx) error {
		slots, err := database.Select[mediafiles.Slot](ctx, tx, "slots", "version_id = ?", v.ID)
		if err != nil || len(slots) != 1 {
			return err
		}
		sl := slots[0]
		if sl.FileID != nil || sl.ActiveDownloadID != nil || sl.State != mediafiles.SlotWanted && sl.State != mediafiles.SlotNotOutYet {
			return nil
		}
		return mediafiles.MoveSlotTx(tx, sl.ID, mediafiles.SlotNeedsADecision, importer.SplitWhy(n), by)
	})
}

// noteSplitPlan says in a scan's plan that the video it shows for a folder
// is one part of the movie, as adopting will find. The movie's runtime is
// asked for only when the names say so.
func noteSplitPlan(ctx context.Context, md metadata.Provider, root string, c *AdoptCandidate) {
	if c.Main == "" || c.Match == nil || c.Status != "matched" && c.Status != "version" {
		return
	}
	folder := c.Folder
	if c.Loose {
		folder = c.Main // the group goes by its first name, not always the biggest
	}
	n, _ := splitOnDisk(ctx, nil, root, folder, c.Main, 0, c.Match.Name)
	if n == 0 {
		return
	}
	if m, err := md.Movie(ctx, "tmdb:"+c.Match.TMDB); err == nil {
		n, _ = splitOnDisk(ctx, md, root, folder, c.Main, m.Runtime, append([]string{m.Name}, m.OtherNames...)...)
	}
	if n > 0 {
		c.Why = importer.SplitNote(n)
	}
}
