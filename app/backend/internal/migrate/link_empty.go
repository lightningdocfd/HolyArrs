package migrate

import (
	"database/sql"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// emptyMain finds the main Version of a title that is in the Library with
// no files of its own yet (added while the import ran, by a request, a list
// sync or downloads auto-add), when the old app's folder for it is on disk
// in a Library folder here. It returns the Version and that Library folder,
// or 0 when the title has any file, so a title with a file of its own is
// never pointed elsewhere (#1884).
func (r *run) emptyMain(id int64, t *TitlePlan) (vid, lfID int64) {
	if t.Folder == "" || !filepath.IsLocal(t.Folder) || strings.ContainsAny(t.Folder, `/\`) {
		return 0, 0
	}
	if r.id(`SELECT count(*) FROM files f JOIN versions v ON v.id = f.version_id
		WHERE v.title_id = ? AND f.state = 'present' AND f.role = 'main'`, id) != 0 {
		return 0, 0
	}
	vid = r.id("SELECT id FROM versions WHERE title_id = ? AND is_main = 1 AND four_k = 0 AND shared_folder = 0 ORDER BY id LIMIT 1", id)
	lib, kind := filepath.Clean(filepath.FromSlash(t.Library)), library.FolderKind(t.Kind)
	lfID = r.folderAt(lib)
	// The dry run counts a folder this same run adds before its titles.
	if vid != 0 && lfID == 0 && r.dry && !r.foldersOff && slices.Contains(r.coming[kind], lib) && isDir(filepath.Join(lib, t.Folder)) && !r.folderRefused(lib) &&
		r.id("SELECT count(*) FROM files WHERE version_id = ?", vid) == 0 {
		return vid, -1
	}
	if vid == 0 || lfID == 0 {
		return 0, 0
	}
	var v mediafiles.Version
	var lf mediafiles.LibraryFolder
	db := r.m.Store.Read()
	if database.Get(r.ctx, db, "versions", vid, &v) != nil || database.Get(r.ctx, db, "library_folders", lfID, &lf) != nil || lf.Kind != kind {
		return 0, 0
	}
	// Another Library folder (a request's or auto-add's default, maybe on
	// another drive): only a Version with no file rows at all is moved, so
	// nothing it knew of is left behind.
	if v.LibraryFolderID != lfID && r.id("SELECT count(*) FROM files WHERE version_id = ?", vid) != 0 {
		return 0, 0
	}
	// Another title's folder is never taken over.
	if owner, err := library.FolderTaken(r.ctx, db, lf, t.Folder); err != nil || owner != 0 && owner != id {
		return 0, 0
	}
	if fi, err := os.Stat(filepath.Join(filepath.Clean(lf.Path), t.Folder)); err != nil || !fi.IsDir() {
		return 0, 0
	}
	return vid, lfID
}

// cameElsewhere says a title an earlier import brought in is still in
// another Library folder than the old app's, which this server can see now
// and which holds media for it. An empty folder there never moves a title
// away from where it is. A title in a look-only folder, or a show whose
// seasons differ, stays for the person.
func (r *run) cameElsewhere(id int64, t *TitlePlan) bool {
	lib := filepath.Clean(filepath.FromSlash(t.Library))
	if r.idChanged(t) || r.id(`SELECT count(*) FROM versions v JOIN library_folders lf ON lf.id = v.library_folder_id JOIN titles t ON t.id = v.title_id
		WHERE v.title_id = ? AND v.is_main = 1 AND lf.path != ? AND lf.look_only = 0 AND t.seasons_differ != 1`, id, lib) == 0 {
		return false
	}
	if t.Folder == "" || !filepath.IsLocal(t.Folder) {
		return false
	}
	found := false
	_ = filepath.WalkDir(filepath.Join(lib, t.Folder), func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && (importer.IsVideo(filepath.Ext(p)) || importer.IsAudio(filepath.Ext(p))) {
			found = true
			return fs.SkipAll
		}
		return nil
	})
	return found
}

// takeFolder lets a title here with no files take the old app's folder
// where it is; ok is false when there is nothing to take. moved is for a
// title an earlier import brought in ("add a path rule and import again").
func (r *run) takeFolder(id int64, t *TitlePlan, moved bool) (res, detail string, ok bool) {
	// A merged movie's main copy only when its 4K copy has a folder of its
	// own; that 4K copy is added by hand, as for any title here.
	if t == nil || t.FourK != nil && !fourKOwnFolder(t) || moved && !r.cameElsewhere(id, t) {
		return "", "", false
	}
	vid, lfID := r.emptyMain(id, t)
	if vid == 0 {
		return "", "", false
	}
	d := "uses the folder " + filepath.ToSlash(filepath.Join(filepath.FromSlash(t.Library), t.Folder)) + " where it is"
	if r.dry {
		return ResAdopt, d + "; no file is moved or renamed", true
	}
	if !r.linkEmpty(id, vid, lfID, t) {
		return "", "", false
	}
	if t.Music == nil {
		d += placedWords(r.placeByOldEpisodes(id, lfID, t, true)) + r.aliasNote(id, t)
	}
	_ = r.recordQualities(id, t)
	if t.FourK != nil {
		if _, fourK := r.copyVersions(id, t); fourK == 0 {
			d += "; add its 4K copy on the title page"
		}
	}
	return ResAdopted, d, true
}

// artistHere is an artist already in the Library: the old app's artist and
// album choices are kept, and one with no files yet takes its folder.
func (r *run) artistHere(it Item, id int64) (string, string) {
	if r.dry {
		if res, d, ok := r.takeFolder(id, it.Title, false); ok {
			return res, d
		}
		return ResChange, "keeps its imported artist and album choices"
	}
	res, kept := r.keepMusic(it, id)
	if res == ResFailed {
		return res, kept
	}
	if took, d, ok := r.takeFolder(id, it.Title, false); ok {
		if _, skipped, more := strings.Cut(kept, "; skipped "); more {
			d += "; skipped " + skipped
		}
		return took, d
	}
	return res, kept
}

// linkEmpty points the empty Version at the old app's folder and scans it.
// Nothing on disk is moved, renamed or deleted. A refusal puts the Version
// back where it was and reports false.
func (r *run) linkEmpty(id, vid, lfID int64, t *TitlePlan) bool {
	var was int64
	_ = r.m.Store.Read().QueryRowContext(r.ctx, "SELECT library_folder_id FROM versions WHERE id = ?", vid).Scan(&was)
	set := func(to int64) error {
		return r.m.Store.Write(r.ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE versions SET library_folder_id = ? WHERE id = ?", to, vid)
			return err
		})
	}
	if was != lfID && set(lfID) != nil {
		return false
	}
	if _, err := r.m.Library.RelinkFolder(r.ctx, id, vid, t.Folder, r.by); err != nil {
		if was != lfID {
			_ = set(was)
		}
		return false
	}
	return true
}

// fourKOwnFolder reports whether a merged movie's 4K copy is in a folder of
// its own, so linking the main copy's folder never takes the 4K file too.
func fourKOwnFolder(t *TitlePlan) bool {
	fk := t.FourK
	if fk == nil || fk.Unresolved != "" {
		return false
	}
	lib, fkLib := filepath.FromSlash(t.Library), filepath.FromSlash(fk.Library)
	return claimKey(lib, t.Folder) != claimKey(fkLib, fk.Folder) && !sameFolder(filepath.Join(lib, t.Folder), filepath.Join(fkLib, fk.Folder))
}

// folderThere refuses a Library folder that cannot be used while hands-off
// mode is on, when an add does not look at it: with the share away, a title
// that has its files would come over as wanted and be downloaded again.
func (r *run) folderThere(lfID int64) error {
	db := r.m.Store.Read()
	if !parts.HandsOff(r.ctx, db) {
		return nil // the add checks it
	}
	var lf mediafiles.LibraryFolder
	if err := database.Get(r.ctx, db, "library_folders", lfID, &lf); err != nil {
		return err
	}
	if h := library.CheckUse(lf, nil); !lf.StandIn && !h.Usable() {
		return &library.FolderError{Health: h}
	}
	return nil
}
