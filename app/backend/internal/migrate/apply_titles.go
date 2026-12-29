package migrate

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/shows"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

func (r *run) titleHere(t *TitlePlan) int64 {
	db := r.m.Store.Read()
	var id int64
	switch t.Kind {
	case "movie":
		old := strings.TrimPrefix(t.ID, "tmdb:")
		if id, _ = library.TitleByTMDB(r.ctx, db, old); id == 0 {
			id = r.movieHere(old)
		}
	case "show":
		ids := map[string]string{}
		for _, k := range []string{"tvdb", "tmdb", "imdb"} {
			if t.IDs[k] != "" && (k != "tmdb" || t.IDs["tvdb"] == "") {
				ids[k] = t.IDs[k]
			}
		}
		id, _ = library.ShowByIDs(r.ctx, db, ids)
		// The old app's TMDB id finds a show here only when it is the one an
		// earlier import brought into this same folder by that id.
		if v := t.IDs["tmdb"]; id == 0 && v != "" && t.IDs["tvdb"] != "" {
			if other, _ := library.ShowByIDs(r.ctx, db, map[string]string{"tmdb": v}); other != 0 {
				if mediafiles.TitleInFolder(r.ctx, db, other, filepath.Clean(filepath.FromSlash(t.Library)), t.Folder) {
					id = other
				}
			}
		}
	case "artist":
		id, _ = library.ArtistByMBID(r.ctx, db, strings.TrimPrefix(t.ID, "mbid:"))
		// An artist already in the old app's own folder is that artist, even
		// when MusicBrainz merged its id since.
		if id == 0 && t.Folder != "" {
			var lf mediafiles.LibraryFolder
			if lfID := r.folderAt(filepath.Clean(filepath.FromSlash(t.Library))); lfID != 0 && database.Get(r.ctx, db, "library_folders", lfID, &lf) == nil {
				if o, _ := library.FolderTaken(r.ctx, db, lf, t.Folder); o != 0 {
					id = r.id("SELECT id FROM titles WHERE id = ? AND kind = 'artist'", o)
				}
			}
		}
	}
	return id
}

func (r *run) title(it Item) (string, string) {
	t := it.Title
	if id := r.titleHere(t); id != 0 {
		// Added while this import ran (a list sync, downloads auto-add) and
		// still empty: it takes the old app's files where they are, so they
		// are not searched for again (#1884).
		if t.Music == nil {
			if res, d, ok := r.takeFolder(id, t, false); ok {
				return res, d
			}
		}
		if t.Music == nil {
			// Moving again after reading the old app brings the quality it
			// recorded for each file to titles moved before.
			d := "already in the Library"
			if !r.dry && !r.idChanged(t) {
				placed := r.placeWaiting(id, t) // before the qualities, see finishMovedTitle
				if n := r.recordQualities(id, t); n > 0 {
					d = "already in the Library; the quality or release of " + strconv.Itoa(n) + " files was updated"
				}
				d += placed
			}
			if t.FourK != nil {
				// Undo stays simple: a title that was already here keeps
				// only what it had; its 4K copy, when it has none, is added
				// by hand.
				if _, fourK := r.copyVersions(id, t); fourK == 0 {
					d += "; add its 4K copy on the title page"
				}
			}
			return ResAlready, d
		}
		return r.artistHere(it, id)
	}
	lib := filepath.FromSlash(t.Library)
	dir := filepath.Join(lib, t.Folder)
	if !filepath.IsLocal(t.Folder) || strings.ContainsAny(t.Folder, `/\`) {
		return ResFailed, "its folder name is not one folder"
	}
	// A folder that is on this server but left out of this import (the
	// Library folders group unchecked) keeps its titles behind: they are
	// not added somewhere else, so nothing is downloaded twice. The dry run
	// says the same.
	lfID, folderKind := r.id("SELECT id FROM library_folders WHERE path = ?", filepath.Clean(lib)), library.FolderKind(t.Kind)
	if lfID == 0 && r.away[filepath.Clean(lib)] {
		return r.leaveOut(t.Library)
	}
	if lfID == 0 && isDir(lib) {
		if r.dry && !r.foldersOff && slices.Contains(r.coming[folderKind], filepath.Clean(lib)) {
			lfID = -1 // the folder itself comes over in this same run
		} else {
			r.attn, r.attnFolder = AttnUnchecked, filepath.ToSlash(filepath.Clean(lib))
			return ResSkipped, "left out: " + r.attnFolder + " is set to \"Don't bring them\"; pick a folder for it and import again"
		}
	}
	// A title whose own folder is missing (wanted, never downloaded) still
	// comes over, with no files, as Radarr and Sonarr keep it; only a
	// missing Library folder means the paths are wrong.
	noFiles := false
	// fallback is the Library folder here a title goes to when its old one
	// is not on this server at all: it comes over as wanted, of the same
	// kind, and the report says to fix its folder.
	fallback := ""
	// usedHere is set when a same-named folder in the Library folder here is
	// used instead; wantedLib and wantedDir keep the old place for the
	// wanted path if adopting it fails.
	var usedHere, wantedLib, wantedDir string
	if fi, err := os.Lstat(dir); err != nil || !fi.IsDir() {
		if err != nil && !errors.Is(err, fs.ErrNotExist) && isDir(lib) {
			return ResNotFound, "no folder at " + filepath.ToSlash(dir) + " on this server; add a path rule"
		}
		if err == nil && isDir(lib) {
			return ResNotFound, "no folder at " + filepath.ToSlash(dir) + " on this server; add a path rule"
		}
		noFiles = true
	}
	if lfID == 0 && r.left[filepath.Clean(lib)] {
		// Set to "Don't bring them" although this server cannot see it.
		r.attn, r.attnFolder = AttnUnchecked, filepath.ToSlash(filepath.Clean(lib))
		return ResSkipped, "left out: " + r.attnFolder + " is set to \"Don't bring them\"; pick a folder for it and import again"
	}
	if lfID == 0 {
		var here string
		var lookOnly bool
		_ = r.m.Store.Read().QueryRowContext(r.ctx, "SELECT id, path, look_only FROM library_folders WHERE kind = ? ORDER BY look_only, id LIMIT 1", folderKind).Scan(&lfID, &here, &lookOnly)
		// The dry run counts a folder this same run adds before its titles,
		// as the real run then finds it: writable, so ahead of a look-only one.
		if r.dry && (lfID == 0 || lookOnly) {
			if c := r.firstComing(folderKind); c != "" {
				lfID, here = -1, c
			}
		}
		if lfID == 0 {
			r.missing = t.Library
			return ResNotFound, "its Library folder " + t.Library + " is not on this server, and there is no " + folderKind + " Library folder here to add it to; add one and import again"
		}
		wantedLib, wantedDir = lib, dir
		// The same folder name in the Library folder here holds the movie
		// already: it is used where it is, so its files are linked.
		if t.Kind == "movie" && r.movieFolderHere(lfID, here, t.Folder) {
			lib, dir, noFiles, usedHere = filepath.FromSlash(here), filepath.Join(filepath.FromSlash(here), t.Folder), false, here
		} else {
			noFiles = true
			r.attn, r.attnFolder = AttnUnreachable, filepath.ToSlash(filepath.Clean(lib))
			fallback = filepath.ToSlash(here)
		}
	}
	if at := r.otherDrive(lfID); at != "" && noFiles {
		return r.leaveOut(at)
	}
	// Brought into a folder here that holds none of the titles of an old
	// folder this server cannot see: wanted, and it needs attention too.
	if old := r.unseen[filepath.Clean(lib)]; fallback == "" && noFiles && old != "" {
		r.attn, r.attnFolder = AttnUnreachable, old
		fallback, dir = filepath.ToSlash(lib), filepath.FromSlash(path.Join(old, t.Folder))
	}
	// The dry run looks the show up as the import will (the plan's own
	// preview does not, to stay quick). A lookup that cannot be made now
	// (no show source, the metadata server away) leaves the line as it is.
	other := ""
	if r.dry && t.Kind == "show" && !r.preview {
		if err := r.withShowIDs(t, func(sid, o string) error {
			_, e := r.lookupShow(sid)
			if e == nil {
				other = o
			}
			return e
		}); errors.Is(err, errShowNotFound) {
			return ResFailed, err.Error()
		} else if errors.Is(err, errNotChecked) {
			r.unchecked = append(r.unchecked, *t)
		}
		if other != "" && r.attn == "" {
			r.attn = AttnSeasons
		}
	}
	// A merged movie's 4K copy as this run brings it: not at all when the
	// main copy lands in the 4K copy's own folder.
	fk := fourKAt(t, lib, fallback)
	if r.dry {
		// The folder this title takes here, so a merged movie's 4K copy
		// later in this import is not promised it.
		r.claim(mainHere(lib, fallback), t.Folder, claimMain)
		res, d := ResAdopt, "uses the folder "+filepath.ToSlash(dir)+" where it is; no file is moved or renamed"
		if fallback != "" {
			res, d = ResCreate, "will be added to "+fallback+" as wanted with no files; needs attention: its old folder "+filepath.ToSlash(dir)+" is not on this server; fix its folder or add a path rule"
		} else if noFiles {
			res, d = ResCreate, "will be added with no files yet; there is no folder at "+filepath.ToSlash(dir)
		}
		if other != "" {
			r.here, d = other, seasonsNote(d, other, res == ResAdopt)
		}
		if fk != nil {
			d += r.fourKDryWords(t.Kind, fk)
		}
		return res, d
	}
	var res []library.AdoptResult
	var err error
	// The id a movie is added under: the one TMDB has for it now.
	tmdbHere := strings.TrimPrefix(t.ID, "tmdb:")
	if t.Kind == "movie" {
		if res, d, done := r.checkMovie(it, noFiles); done {
			return res, d
		}
		tmdbHere = r.tmdbNow(tmdbHere)
	}
	if noFiles {
		var id int64
		err = r.withShowIDs(t, func(sid, o string) error {
			tt := *t
			tt.ID = sid
			other = o
			var e error
			id, e = r.addNoFiles(lfID, &tt, o != "")
			return e
		})
		res = []library.AdoptResult{{TitleID: id}}
	} else {
		c := library.AdoptChoice{Folder: t.Folder, ID: t.ID, FromMove: true}
		if t.Kind == "movie" {
			c = library.AdoptChoice{Folder: t.Folder, FromMove: true, TMDB: tmdbHere, ReleaseGate: t.ReleaseGate, GateDelayDays: t.GateDelayDays}
			// A merged movie's main copy keeps the file its own app
			// recorded: the folder may hold the 4K app's bigger file too.
			if t.FourK != nil {
				c.File = mainCopyFile(lib, t)
			}
		}
		c.NoSecondCopy = t.FourK != nil
		err = r.withShowIDs(t, func(sid, o string) error {
			if t.Kind != "movie" {
				// Found only by the old app's TMDB id under another name: its
				// files wait for the person, never filling episodes by the
				// old app's season numbers.
				c.ID, c.SeasonsDiffer, other = sid, o != "", o
				c.Seasons, c.EpisodeOrder, c.NewSeasons, c.SeasonFolders = library.SeasonsAll, t.EpisodeOrder, t.NewSeasons, t.SeasonFolders
			}
			var e error
			if c.Source, e = r.sourceWithFiles(sid, t); e != nil {
				r.deferred = true
				return e
			}
			actx := r.ctx
			if r.noWait {
				actx = library.WithoutAdoptWait(actx)
			}
			res, e = r.m.Library.Adopt(actx, lfID, []library.AdoptChoice{c}, r.by)
			// The last try decides: a show tried under another id after a
			// refusal waits only when that try was kept out too.
			r.deferred = len(res) == 1 && res[0].Waitable
			if e == nil && len(res) == 1 && res[0].Error != "" {
				e = errors.New(res[0].Error)
			}
			return e
		})
		// A title the metadata server kept out is tried again later with its
		// files, so it does not fall back to wanted with none.
		if err != nil && usedHere != "" && !r.deferred {
			// It comes over as wanted, as it would have without that folder.
			noFiles, dir, fallback = true, wantedDir, filepath.ToSlash(usedHere)
			r.attn, r.attnFolder = AttnUnreachable, filepath.ToSlash(filepath.Clean(wantedLib))
			var id int64
			err = r.withShowIDs(t, func(sid, o string) error {
				tt := *t
				tt.ID = sid
				other = o
				var e error
				id, e = r.addNoFiles(lfID, &tt, o != "")
				return e
			})
			res = []library.AdoptResult{{TitleID: id}}
		}
	}
	if err != nil {
		return ResFailed, err.Error()
	}
	id := res[0].TitleID
	// Adopting a folder another movie already owns answers that movie. It
	// is not this one, so it gets no undo mark and no 4K copy.
	if t.Kind == "movie" && !noFiles {
		if mine, _ := library.TitleByTMDB(r.ctx, r.m.Store.Read(), tmdbHere); mine != id {
			return ResFailed, "its folder " + filepath.ToSlash(dir) + " belongs to another movie in the Library"
		}
	}
	// Adopting runs its own steps; when the mark cannot be kept the title
	// leaves the Library again, so nothing stays that undo cannot find.
	if mk := r.m.Store.Write(r.ctx, func(tx *sql.Tx) error { return r.markTx(tx, it.Key, "title", id, "", "") }); mk != nil {
		if _, removeErr := r.m.Library.Remove(context.WithoutCancel(r.ctx), id, library.RemoveChoice{}, true, r.by); removeErr != nil && !errors.Is(removeErr, database.ErrNotFound) && !errors.Is(removeErr, library.ErrAlreadyRemoved) {
			recoveryErr := r.m.Store.Write(context.WithoutCancel(r.ctx), func(tx *sql.Tx) error { return r.markTx(tx, it.Key, "title", id, "", "") })
			if recoveryErr == nil {
				return ResFailed, "adopted, its first undo mark failed and cleanup failed; a recovery mark was kept: " + mk.Error() + "; " + removeErr.Error()
			}
			return ResFailed, "adopted, its undo mark could not be kept, cleanup failed, and the recovery mark also failed: " + mk.Error() + "; " + removeErr.Error() + "; " + recoveryErr.Error()
		}
		return ResFailed, "adopted, but its mark was not kept, so it was taken out again: " + mk.Error()
	}
	// The quality and release the old app recorded; a file it cannot match
	// keeps what was read from its name and the file.
	_ = r.recordQualities(id, t)
	pr := r.presetID(t.Preset, t.Kind)
	var musicSkipped []string
	err = r.m.Store.Write(r.ctx, func(tx *sql.Tx) error {
		// A show whose seasons differ stays not kept up to date until the
		// owner places its files and turns it on.
		if err := setAdoptedChoicesTx(tx, id, t, other == "", pr); err != nil {
			return err
		}
		if t.Music != nil {
			var err error
			if musicSkipped, err = r.applyMusicPolicyTx(tx, id, t.Music); err != nil {
				return err
			}
		}
		// Adoption used the folder defaults. A fully monitored show has
		// no later season or episode switch to refresh its saved flags.
		if t.Kind == "show" || t.Kind == "movie" {
			return library.RecheckGoodEnoughTx(r.ctx, tx, id, r.by)
		}
		return nil
	})
	if err != nil {
		if _, removeErr := r.m.Library.Remove(context.WithoutCancel(r.ctx), id, library.RemoveChoice{}, true, r.by); removeErr != nil && !errors.Is(removeErr, database.ErrNotFound) && !errors.Is(removeErr, library.ErrAlreadyRemoved) {
			return ResFailed, "adopted, but its choices were not kept and cleanup failed; the undo mark was kept: " + err.Error() + "; " + removeErr.Error()
		}
		markErr := r.m.Store.Write(context.WithoutCancel(r.ctx), func(tx *sql.Tx) error {
			_, e := tx.Exec("DELETE FROM move_made WHERE move_id = ? AND key = ?", r.move, it.Key)
			return e
		})
		if markErr != nil {
			return ResFailed, "adopted, but its choices were not kept; cleanup removed it, but its stale mark could not be deleted and will be ignored on retry: " + err.Error() + "; " + markErr.Error()
		}
		return ResFailed, "adopted, but its choices were not kept: " + err.Error()
	}
	// The 4K copy of a merged movie joins the title this run just made, so
	// undoing the title takes its 4K Version too. A failure here never
	// fails or removes the main title; it only notes the line.
	fourKNote, fourKKept := "", false
	if fk != nil {
		fourKNote = r.addFourK(id, fk)
		var note string
		note, fourKKept = r.keepForFourK(id, t, fk, other)
		fourKNote += note
	}
	placed, freed := 0, 0
	if !noFiles && fallback == "" {
		placed, freed = r.placeByOldEpisodes(id, lfID, t, true)
	}
	// The old app's season numbers are not this show's when its seasons
	// differ, so its season choices are left out.
	for _, n := range t.SeasonsOff {
		if other == "" {
			_ = shows.New(r.m.Library).SetSeason(r.ctx, id, n, false, r.by) // a season the show does not have is fine
		}
	}
	offNote := ""
	if other == "" {
		offNote = r.keepEpisodesOff(id, t, fk)
	}
	d := "uses the folder " + filepath.ToSlash(dir) + " where it is"
	if noFiles {
		d = "added with no files yet; there is no folder at " + filepath.ToSlash(dir)
	}
	if fallback != "" {
		d = "added to " + fallback + " as wanted with no files; needs attention: its old folder " + filepath.ToSlash(dir) + " is not on this server; fix its folder or add a path rule"
	}
	if res[0].File != "" {
		d += ", with " + res[0].File
	}
	if fourKKept {
		d += fourKOnlyKept
	} else if !t.KeepUpToDate && other == "" {
		d += "; Keep up to date off"
	}
	if other != "" {
		if r.attn == "" {
			r.attn = AttnSeasons
		}
		r.attnTitle, r.here = id, other
		d = seasonsNote(d, other, !noFiles && fallback == "")
	}
	d += placedWords(placed, freed) + r.aliasNote(id, t) + offNote + fourKNote
	d = skippedNote(d, musicSkipped)
	if noFiles {
		return ResCreated, d
	}
	return ResAdopted, d
}

// addNoFiles adds a title whose folder is not on disk the way a request
// adds one: its ids, its folder name from the old app, and no files.
func (r *run) addNoFiles(lfID int64, t *TitlePlan, seasonsDiffer bool) (int64, error) {
	if err := r.folderThere(lfID); err != nil {
		return 0, err
	}
	// The move brings its own 4K copy; no default one beside it.
	var more []library.VersionInput
	if t.FourK != nil {
		more = []library.VersionInput{}
	}
	switch t.Kind {
	case "movie":
		if r.m.Library.Metadata == nil {
			return 0, errors.New("no metadata source")
		}
		tmdb := r.tmdbNow(strings.TrimPrefix(t.ID, "tmdb:"))
		m, err := r.m.Library.Metadata.Movie(r.ctx, "tmdb:"+tmdb)
		if err != nil {
			return 0, fmt.Errorf("TMDB %s: %w", tmdb, err)
		}
		id, _, err := r.m.Library.Add(r.ctx, m, library.AddOptions{MoreVersions: more, LibraryFolderID: lfID, WhyAdded: "import",
			ReleaseGate: t.ReleaseGate, GateDelayDays: t.GateDelayDays, Adopt: &library.Adoption{FolderName: t.Folder}}, r.by)
		return id, err
	case "show":
		id, _, err := shows.New(r.m.Library).AddShow(r.ctx, t.ID, shows.ShowAddOptions{MoreVersions: more, LibraryFolderID: lfID, WhyAdded: "import", Source: r.importSource(t.ID, ""),
			Adopt: &shows.ShowAdoption{FolderName: t.Folder}, Seasons: library.SeasonsAll, SeasonsDiffer: seasonsDiffer,
			EpisodeOrder: t.EpisodeOrder, NewSeasons: t.NewSeasons, SeasonFolders: t.SeasonFolders}, r.by)
		return id, err
	case "artist":
		opt := library.ArtistAddOptions{LibraryFolderID: lfID, WhyAdded: "import", Adopt: &library.MusicAdoption{FolderName: t.Folder}}
		if p := t.Music; p != nil { // the old app's kinds from the start, so no other album is wanted
			opt.AlbumTypes, opt.SecondaryTypes, opt.ReleaseStatuses = p.AlbumTypes, p.SecondaryTypes, p.ReleaseStatuses
		}
		id, _, err := r.m.Library.AddArtist(r.ctx, t.ID, opt, r.by)
		if err != nil {
			return 0, err
		}
		// The albums are read now, so the old app's album choices apply.
		if _, err := r.m.Library.RefreshArtist(r.ctx, id, r.by, nil); err != nil {
			_, _ = r.m.Library.Remove(context.WithoutCancel(r.ctx), id, library.RemoveChoice{}, true, r.by)
			return 0, fmt.Errorf("its albums could not be read: %w", err)
		}
		return id, nil
	}
	return 0, errors.New("unknown title kind " + t.Kind)
}

// movieFolderHere says whether folder in the Library folder here is a real
// folder (not a link), not owned by another title, holding a main video at
// its top (not a sample, trailer or other extra).
func (r *run) movieFolderHere(lfID int64, here, folder string) bool {
	lib := filepath.FromSlash(here)
	if r.movieFolders[strings.ToLower(folder)] > 1 {
		return false // another movie of this import has a folder of that name
	}
	if fi, err := os.Lstat(filepath.Join(lib, folder)); err != nil || !fi.IsDir() {
		return false
	}
	if lfID > 0 {
		if taken, err := library.FolderTaken(r.ctx, r.m.Store.Read(), mediafiles.LibraryFolder{ID: lfID, Path: lib}, folder); err != nil || taken != 0 {
			return false
		}
	}
	// A movie video directly in the folder, never an extra, as the fallback
	// adopts it.
	return len(library.MovieFeatures(lib, folder, 1)) > 0 || r.m.Library.HoldsLookOnlyImage(r.ctx, lfID, folder)
}

// versionOf is the id of a title's main Version, or with fourK of its 4K
// Version beside the main one (0: none).
func (r *run) versionOf(titleID int64, fourK bool) int64 {
	if fourK {
		return r.id("SELECT id FROM versions WHERE title_id = ? AND four_k = 1 AND is_main = 0", titleID)
	}
	return r.id("SELECT id FROM versions WHERE title_id = ? AND is_main = 1", titleID)
}

// anyFourKVersion is the id of a title's 4K Version, one beside the main
// Version first, else a main Version that is a 4K one (0: none).
func (r *run) anyFourKVersion(titleID int64) int64 {
	return r.id("SELECT id FROM versions WHERE title_id = ? AND four_k = 1 ORDER BY is_main, id LIMIT 1", titleID)
}

// plainMainVersion is the id of a title's main Version when it is not a
// 4K one (0: none).
func (r *run) plainMainVersion(titleID int64) int64 {
	return r.id("SELECT id FROM versions WHERE title_id = ? AND is_main = 1 AND four_k = 0", titleID)
}

// versionPlace is the path of Version vID's Library folder here and its
// folder in it ("" when there is none).
func (r *run) versionPlace(vID int64) (lib, folder string) {
	_ = r.m.Store.Read().QueryRowContext(r.ctx, "SELECT lf.path, v.folder_name FROM versions v JOIN library_folders lf ON lf.id = v.library_folder_id WHERE v.id = ?", vID).Scan(&lib, &folder)
	return lib, folder
}

// versionHasFile says Version vID has a file on disk.
func (r *run) versionHasFile(vID int64) bool {
	return r.id("SELECT count(*) FROM files WHERE version_id = ? AND state = 'present'", vID) > 0
}

// versionIn is the id of a title's Version in folder of the Library folder
// at lib here, letters A to Z in either case, as adding a Version compares
// folders (0: none).
func (r *run) versionIn(titleID int64, lib, folder string) int64 {
	if folder == "" {
		return 0
	}
	return r.id(`SELECT v.id FROM versions v JOIN library_folders lf ON lf.id = v.library_folder_id
		WHERE v.title_id = ? AND lf.path = ? AND lower(v.folder_name) = lower(?) ORDER BY v.is_main DESC, v.id LIMIT 1`,
		titleID, filepath.Clean(filepath.FromSlash(lib)), folder)
}

func undoAskSettingsTx(ctx context.Context, tx *sql.Tx, old, moved askSettingsMark, by domain.Actor, now string) error {
	for key, want := range moved {
		cur, err := readSettingValue(ctx, tx, key)
		if err != nil {
			return err
		}
		if cur != want {
			return errUndoChanged
		}
	}
	who, _ := json.Marshal(by)
	for key, state := range old {
		if !state.Exists {
			if _, err := tx.Exec("DELETE FROM settings WHERE grp = 'this_app' AND key = ?", key); err != nil {
				return err
			}
			continue
		}
		if _, err := tx.Exec(`INSERT INTO settings (grp, key, value, created_at, created_by, updated_at, updated_by) VALUES ('this_app', ?, ?, ?, ?, ?, ?)
			ON CONFLICT (grp, key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at, updated_by = excluded.updated_by`,
			key, state.Value, now, string(who), now, string(who)); err != nil {
			return err
		}
	}
	return nil
}

// keepMusic applies an artist's imported choices to an artist already here.
func (r *run) keepMusic(it Item, id int64) (string, string) {
	t := it.Title
	var skipped []string
	same := false
	err := r.m.Store.Write(r.ctx, func(tx *sql.Tx) error {
		before, err := captureMusicState(tx, id, t.Music)
		if err != nil {
			return err
		}
		if _, err = tx.Exec("UPDATE titles SET keep_up_to_date = ? WHERE id = ?", t.KeepUpToDate, id); err != nil {
			return err
		}
		if skipped, err = r.applyMusicPolicyTx(tx, id, t.Music); err != nil {
			return err
		}
		after, err := captureMusicState(tx, id, t.Music)
		if err != nil {
			return err
		}
		bj, _ := json.Marshal(before)
		aj, _ := json.Marshal(after)
		// Nothing changed (an import run again): no undo mark is needed.
		if same = string(bj) == string(aj); same {
			return nil
		}
		return r.markTx(tx, it.Key, "music_policy", id, string(bj), string(aj))
	})
	if err == nil && same {
		return ResAlready, skippedNote("already in the Library", skipped)
	}
	return result(err, ResChanged, skippedNote("kept imported artist and album choices", skipped))
}

func (r *run) applyMusicPolicyTx(tx *sql.Tx, titleID int64, p *MusicPolicyPlan) ([]string, error) {
	types, _ := json.Marshal(p.AlbumTypes)
	secondary, _ := json.Marshal(p.SecondaryTypes)
	statuses, _ := json.Marshal(p.ReleaseStatuses)
	who, _ := json.Marshal(r.by)
	now := database.FormatTime(r.m.now())
	var newAlbums any
	if p.NewAlbums != nil {
		newAlbums = *p.NewAlbums
	}
	if _, err := tx.Exec(`UPDATE titles SET new_parts_policy = COALESCE(?, new_parts_policy),
		music_types = CASE WHEN json_array_length(?) > 0 THEN ? ELSE music_types END,
		music_secondary = CASE WHEN json_array_length(?) > 0 THEN ? ELSE music_secondary END,
		music_statuses = CASE WHEN json_array_length(?) > 0 THEN ? ELSE music_statuses END,
		updated_at = ?, updated_by = ? WHERE id = ? AND kind = 'artist'`,
		newAlbums, string(types), string(types), string(secondary), string(secondary), string(statuses), string(statuses), now, string(who), titleID); err != nil {
		return nil, err
	}
	// One album or pressing we cannot match must not undo the rest: it is
	// skipped, named, and every other choice is kept.
	var skipped []string
	for _, album := range p.Albums {
		var partID int64
		if err := tx.QueryRow(`SELECT id FROM parts WHERE title_id = ? AND kind = 'album' AND json_extract(source_ids, '$.musicbrainz') = ? AND dropped_at IS NULL`,
			titleID, album.MBID).Scan(&partID); errors.Is(err, sql.ErrNoRows) {
			skipped = append(skipped, album.label())
			continue
		} else if err != nil {
			return nil, err
		}
		if _, err := tx.Exec("UPDATE parts SET keep_up_to_date = ?, updated_at = ?, updated_by = ? WHERE id = ?", album.KeepUpToDate, now, string(who), partID); err != nil {
			return nil, err
		}
		if _, err := tx.Exec("UPDATE items SET keep_up_to_date = ?, updated_at = ?, updated_by = ? WHERE part_id = ?", album.KeepUpToDate, now, string(who), partID); err != nil {
			return nil, err
		}
		if album.PressingMBID == "" {
			continue
		}
		var pressingID int64
		if err := tx.QueryRow("SELECT id FROM pressings WHERE part_id = ? AND mbid = ? AND dropped_at IS NULL", partID, album.PressingMBID).Scan(&pressingID); errors.Is(err, sql.ErrNoRows) {
			skipped = append(skipped, album.label())
			continue
		} else if err != nil {
			return nil, err
		}
		if _, err := tx.Exec("UPDATE pressings SET chosen = 0, updated_at = ?, updated_by = ? WHERE part_id = ? AND chosen = 1", now, string(who), partID); err != nil {
			return nil, err
		}
		if _, err := tx.Exec("UPDATE pressings SET chosen = 1, chosen_by = 'person', updated_at = ?, updated_by = ? WHERE id = ?", now, string(who), pressingID); err != nil {
			return nil, err
		}
	}
	return skipped, nil
}

// skippedNote adds to a report line the album choices an import could not
// use because the album, or the pressing chosen for it, is not here yet: a
// metadata lookup that timed out, or a release the old app knows and our
// data does not. They are named by album (the first five) so the owner can
// set them by hand; an album that arrives later follows the artist's
// imported rule for new albums, as in Lidarr. Other choices are kept.
func skippedNote(d string, skipped []string) string {
	if len(skipped) == 0 {
		return d
	}
	n := len(skipped)
	names := skipped
	if len(names) > 5 {
		names = names[:5]
	}
	d = fmt.Sprintf("%s; skipped %d album choices that are not here yet: %s. Once they appear, set them on the artist page", d, n, strings.Join(names, "; "))
	return d
}

// fourKOnlyKept marks a title kept up to date for its 4K copy alone.
const fourKOnlyKept = "; Keep up to date on for its 4K copy only"

// keepForFourK keeps a merged movie's 4K copy searchable when the 4K app
// kept it up to date: a search looks only at items kept up to date, and
// the movie's one item, shared by both copies, is off beside a look-only
// main copy, so it is turned on. When the 1080p app did not keep the movie
// up to date, the title is kept up to date too, with its main copy
// switched off, so the 4K copy can still be upgraded. Only a 4K Version
// that came over and was saved kept up to date counts; otherwise the
// title stays as the 1080p app had it. It is safe to run again, and undoing
// the run that made the title takes it back. It returns what to add to the
// line, and whether it kept the title up to date for its 4K copy alone.
func (r *run) keepForFourK(id int64, t *TitlePlan, fk *FourKPlan, other string) (string, bool) {
	if fk == nil || !fk.KeepUpToDate || other != "" || (t.Kind != "movie" && t.Kind != "show") {
		return "", false
	}
	// The 4K Version as saved: a look-only Library folder keeps it switched off.
	if r.id("SELECT count(*) FROM versions WHERE title_id = ? AND four_k = 1 AND is_main = 0 AND keep_up_to_date = 1", id) == 0 {
		return "", false
	}
	alone := !t.KeepUpToDate
	if t.Kind == "show" && !alone {
		return "", false
	}
	err := r.m.Store.Write(r.ctx, func(tx *sql.Tx) error {
		if t.Kind == "movie" {
			if _, err := tx.Exec("UPDATE items SET keep_up_to_date = 1 WHERE title_id = ?", id); err != nil || !alone {
				return err
			}
		}
		if err := SetKeepUpToDateTx(tx, id, true); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE versions SET keep_up_to_date = 0 WHERE title_id = ? AND is_main = 1", id)
		return err
	})
	if err != nil {
		return "; its 4K copy is not kept up to date: " + err.Error(), false
	}
	return "", alone
}

// applyFourKShowKeep sets per-Slot Keep up to date overrides on a merged show's
// 4K Version whenever the 4K app's season/episode choices differ from the main
// copy's. A season the 4K app does not list (newer than its data) is left to
// follow the main copy. When the 4K Version itself is off (or in a look-only
// folder), its Version flag already keeps all inherited Slots off. It is safe
// to run again. off are its switched-off episodes by their numbers here.
func (r *run) applyFourKShowKeep(titleID int64, fk *FourKPlan, off []sources.EpisodeNumber) error {
	if fk == nil || !fk.KeepUpToDate {
		return nil
	}
	vID := r.id("SELECT id FROM versions WHERE title_id = ? AND four_k = 1 AND is_main = 0 AND keep_up_to_date = 1 LIMIT 1", titleID)
	if vID == 0 {
		return nil
	}
	listed := make(map[int]bool, len(fk.SeasonsOff)+len(fk.seasonsOn))
	offSeason := make(map[int]bool, len(fk.SeasonsOff))
	for _, s := range fk.SeasonsOff {
		offSeason[s], listed[s] = true, true
	}
	for _, s := range fk.seasonsOn {
		listed[s] = true
	}
	offEp := make(map[sources.EpisodeNumber]bool, len(off))
	for _, ep := range off {
		offEp[ep] = true
	}
	return r.m.Store.Write(r.ctx, func(tx *sql.Tx) error {
		rows, err := tx.Query(`SELECT s.id, COALESCE(json_extract(i.numbers, '$.season'), 0), COALESCE(json_extract(i.numbers, '$.episode'), 0),
			(i.keep_up_to_date = 1 AND (p.id IS NULL OR p.keep_up_to_date = 1))
			FROM slots s
			JOIN items i ON i.id = s.item_id
			LEFT JOIN parts p ON p.id = i.part_id
			WHERE s.version_id = ?`, vID)
		if err != nil {
			return err
		}
		type slotUpdate struct {
			id   int64
			keep any
		}
		var updates []slotUpdate
		for rows.Next() {
			var sid int64
			var season, ep int
			var mainKept bool
			if err := rows.Scan(&sid, &season, &ep, &mainKept); err != nil {
				_ = rows.Close()
				return err
			}
			if !listed[season] {
				continue
			}
			want4K := !offSeason[season] && !offEp[sources.EpisodeNumber{Season: season, Episode: ep}]
			if want4K != mainKept {
				if want4K {
					updates = append(updates, slotUpdate{id: sid, keep: 1})
				} else {
					updates = append(updates, slotUpdate{id: sid, keep: 0})
				}
			}
		}
		if err := rows.Close(); err != nil {
			return err
		}
		if err := rows.Err(); err != nil {
			return err
		}
		for _, u := range updates {
			if _, err := tx.Exec("UPDATE slots SET keep_up_to_date = ? WHERE id = ?", u.keep, u.id); err != nil {
				return err
			}
		}
		return nil
	})
}
