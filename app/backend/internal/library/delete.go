package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
)

// KindCleanHolding empties old days out of the holding folders.
const KindCleanHolding = "clean_holding"

// ErrAlreadyRemoved says the movie or show was already deleted.
var ErrAlreadyRemoved = errors.New("this was already deleted from the Library")

// ErrOtherFolder says a delete for one Library folder found a copy in another
// one, which may have come while it waited for its turn.
var ErrOtherFolder = errors.New("it also has a copy in another Library folder; nothing was deleted")

var ErrProtectedCopy = errors.New("a protected copy is retained; the whole title stays in the Library")

// RemoveFile is one File in a delete. Paths are relative to the Library
// folder; To is where a held file goes in the holding folder.
type RemoveFile struct {
	FileID          int64  `json:"file_id"`
	LibraryFolderID int64  `json:"library_folder_id"`
	Origin          string `json:"origin"`
	Protected       bool   `json:"protected"`
	Path            string `json:"path"`
	To              string `json:"to,omitempty"`
	// Deleted: removed for good, so it has nothing to restore.
	Deleted bool   `json:"deleted,omitempty"`
	Why     string `json:"why"`
	// Reason is Why as a word a screen can count and translate: kept,
	// look_only, found, missing, error or protected (empty when held).
	Reason string `json:"reason,omitempty"`
	// Episodes the file holds (a show), such as S01E02, or its track (an
	// artist), such as "Old Days: track 03 Song".
	Episodes []string `json:"episodes,omitempty"`
	// Subtitles are the subtitle files beside a held video; they go to the
	// holding folder with it. For an episode, the artwork and metadata a
	// media server wrote are listed here too (addLeftovers).
	Subtitles []SubtitleMove `json:"subtitles,omitempty"`
	root      string
	absent    bool // kept, but certainly not on disk any more
}

// Root is the Library folder path the file lives under.
func (f RemoveFile) Root() string { return f.root }

// holdSubtitles plans the subtitle files beside a video that is held: each
// moveSubtitle moves one held subtitle; tests make it fail.
var moveSubtitle = moveFile

// deleteHeld removes a video in place when delete at once is on; tests make it fail.
var deleteHeld = removeInPlace

// RemovePlan says what deleting a movie does.
type RemovePlan struct {
	absent  *RemoveFile
	TitleID int64  `json:"title_id"`
	Name    string `json:"name"`
	// Scope is what is deleted: title (the whole movie or show), season or
	// episodes; Season and Episodes name them.
	Scope    string   `json:"scope"`
	Season   *int     `json:"season,omitempty"`
	Episodes []string `json:"episodes,omitempty"`
	// An album or tracks of an artist: the album and the tracks deleted.
	AlbumID     *int64       `json:"album_id,omitempty"`
	Album       string       `json:"album,omitempty"`
	Tracks      []string     `json:"tracks,omitempty"`
	Choice      RemoveChoice `json:"choice"`
	Applied     bool         `json:"applied"`
	Held        []RemoveFile `json:"held"`
	Kept        []RemoveFile `json:"kept"`
	HoldingDays int          `json:"holding_days"`
	// DeleteAtOnce: the held Files are removed for good, with no restore.
	DeleteAtOnce bool         `json:"delete_at_once"`
	Protected    []RemoveFile `json:"protected"`
	Skipped      bool         `json:"skipped"`
	// Downloads still running for the movie are left in their Downloader.
	ActiveDownloads int `json:"active_downloads"`
	itemIDs         []int64
	// Waits says why an InSight delete has to wait for an episode, by its id.
	Waits map[int64]error `json:"-"`
}

// wholeTitle is the title when all of it goes, 0 when only a part does.
func (p RemovePlan) wholeTitle() int64 {
	if p.Scope == "title" {
		return p.TitleID
	}
	return 0
}

// ItemIDs are the episode or track Items a partial removal ends.
func (p RemovePlan) ItemIDs() []int64 { return p.itemIDs }

// otherFolder says the plan takes a file its choice does not allow.
func (p RemovePlan) otherFolder(c RemoveChoice) bool {
	return c.OnlyFolder != nil && slices.ContainsFunc(p.Held, func(f RemoveFile) bool { return f.LibraryFolderID != *c.OnlyFolder })
}

// planRemove works out a delete. Nothing changes.
func planRemove(ctx context.Context, db Reader, titleID int64, c RemoveChoice, now time.Time) (RemovePlan, mediafiles.Title, error) {
	var t mediafiles.Title
	if err := database.Get(ctx, db, "titles", titleID, &t); err != nil {
		return RemovePlan{}, t, err
	}
	if t.State == "removed" {
		return RemovePlan{}, t, ErrAlreadyRemoved
	}
	rules, err := importer.ReadFileRules(ctx, db)
	if err != nil {
		return RemovePlan{}, t, err
	}
	p := RemovePlan{TitleID: t.ID, Name: t.Name, Scope: "title", Choice: c, Held: []RemoveFile{}, Kept: []RemoveFile{}, HoldingDays: rules.HoldingDays, DeleteAtOnce: rules.DeleteAtOnce}
	files, err := database.Select[mediafiles.File](ctx, db, "files",
		"state IN ('present', 'missing') AND version_id IN (SELECT id FROM versions WHERE title_id = ?) ORDER BY id", t.ID)
	if err != nil {
		return p, t, err
	}
	for _, f := range files {
		if err := planFile(ctx, db, &p, t, f, c, rules.HoldingDays, now); err != nil {
			return p, t, err
		}
	}
	if p.Skipped {
		for _, h := range p.Held {
			h.To = ""
			h.Why, h.Reason = ErrProtectedCopy.Error(), "protected"
			p.Kept = append(p.Kept, h)
		}
		p.Held = []RemoveFile{}
	}
	if err := addLeftovers(ctx, db, &p, t, nil, true, now); err != nil {
		return p, t, err
	}
	_ = db.QueryRowContext(ctx, `SELECT count(*) FROM downloads WHERE state IN ('sent', 'queued', 'downloading', 'stalled', 'paused')
		AND EXISTS (SELECT 1 FROM json_each(downloads.slot_ids) j JOIN slots s ON s.id = j.value JOIN items i ON i.id = s.item_id WHERE i.title_id = ?)`, t.ID).Scan(&p.ActiveDownloads)
	return p, t, nil
}

// planFile adds one File of t to a delete plan: held when it may go to the
// holding folder, otherwise kept with the reason. Nothing changes.
func planFile(ctx context.Context, db Reader, p *RemovePlan, t mediafiles.Title, f mediafiles.File, c RemoveChoice, holdingDays int, now time.Time) error {
	var v mediafiles.Version
	var lf mediafiles.LibraryFolder
	if err := database.Get(ctx, db, "versions", f.VersionID, &v); err != nil {
		return err
	}
	if err := database.Get(ctx, db, "library_folders", v.LibraryFolderID, &lf); err != nil {
		return err
	}
	if c.InSight {
		if err := outOfSight(ctx, db, lf, f, now); err != nil {
			return err
		}
	}
	rf := RemoveFile{FileID: f.ID, LibraryFolderID: lf.ID, Origin: f.Origin, Path: f.RelativePath, Protected: f.Protected, root: lf.Path}
	if f.Protected {
		p.Protected = append(p.Protected, rf)
		if !c.AcknowledgeProtection || !c.DeleteFiles || f.Origin != "imported" && f.Origin != "adopted" {
			p.Skipped = true
		}
	}
	for _, sid := range f.SlotIDs {
		switch t.Kind {
		case "show":
			rf.Episodes = append(rf.Episodes, EpisodeLabel(ctx, db, sid))
		case "artist":
			rf.Episodes = append(rf.Episodes, trackLabelOf(ctx, db, sid))
		}
	}
	switch {
	case !c.DeleteFiles:
		rf.Why, rf.Reason = "kept: files stay on disk unless you choose to delete them", "kept"
	case lf.LookOnly:
		rf.Why, rf.Reason = "kept: the Library folder is look-only; HolyArrs never deletes files there", "look_only"
	case f.Origin != "imported" && f.Origin != "adopted" && !leftoverCopy(f, c):
		rf.Why, rf.Reason = "kept: found on disk, not imported or adopted; HolyArrs never deletes it", "found"
	case c.arrFile && f.Role == "main" && missingForRemoval(lf.Path, f.RelativePath):
		if err := importer.FolderThere(ctx, db, lf); err != nil {
			return err
		}
		p.absent = &rf
		return nil
	case f.State == "missing" || (p.Scope == "title" || p.Scope == "version") && missingForRemoval(lf.Path, f.RelativePath):
		rf.Why, rf.Reason = "kept: the file is not on disk", "missing"
	case ownedElsewhere(ctx, db, lf, f, p.wholeTitle()):
		rf.Why, rf.Reason = whyOwned, "error"
	default:
		to, err := importer.HoldPath(lf.Path, f.RelativePath, now)
		if err != nil {
			rf.Why, rf.Reason = "kept: "+err.Error(), "error"
			break
		}
		rel, _ := filepath.Rel(lf.Path, to)
		rf.To = filepath.ToSlash(rel)
		rf.Why = fmt.Sprintf("goes to the holding folder for %d days", holdingDays)
		if holdingDays == 0 {
			rf.Why = "goes to the holding folder until you empty it"
		}
		if p.DeleteAtOnce {
			rf.Why = "is deleted for good"
		}
		if t.Kind != "artist" {
			rf.Subtitles = holdSubtitles(lf.Path, f.RelativePath, now)
		}
		p.Held = append(p.Held, rf)
		return nil
	}
	p.Kept = append(p.Kept, rf)
	return nil
}

// Remove deletes a movie from the Library (apply false: only the plan).
// Its Slots end, Keep up to date goes off, and with the choices its
// imported and adopted files go to the holding folder and it joins the
// Never-add list. Files HolyArrs did not import or adopt are never touched.
func (s *Service) Remove(ctx context.Context, titleID int64, c RemoveChoice, apply bool, by domain.Actor) (RemovePlan, error) {
	unlock := s.Store.LockFiles()
	defer unlock()
	return s.RemoveLocked(ctx, titleID, c, apply, by)
}

// RemoveLocked is also used by a collection confirmation that already holds
// placement coordination while validating its membership review.
func (s *Service) RemoveLocked(ctx context.Context, titleID int64, c RemoveChoice, apply bool, by domain.Actor) (RemovePlan, error) {
	c = handsOffChoice(ctx, s.Store.Read(), c)
	p, t, err := planRemove(ctx, s.Store.Read(), titleID, c, s.now())
	if errors.Is(err, ErrAlreadyRemoved) {
		return s.removedAgain(ctx, t, c, apply)
	}
	if err != nil || !apply {
		return p, err
	}
	if p.Skipped {
		return p, ErrProtectedCopy
	}
	if p.otherFolder(c) {
		return p, ErrOtherFolder
	}
	if p, err = s.planWithAside(ctx, p, c, by); err != nil {
		return p, err
	}
	holdErr := s.holdFiles(ctx, &p, t.ID, by)
	ctx = context.WithoutCancel(ctx) // files may have gone by now
	if holdErr != nil {
		return p, errors.Join(holdErr, s.endHeldFiles(ctx, t, p, by))
	}
	what := "movie"
	switch t.Kind {
	case "show":
		what = "show"
	case "artist":
		what = "artist"
	}
	err = s.Store.Write(ctx, func(tx *sql.Tx) error {
		ts, who := database.FormatTime(s.now()), ActorText(by)
		if _, err := tx.Exec("UPDATE titles SET state = 'removed', keep_up_to_date = 0, updated_at = ?, updated_by = ? WHERE id = ?", ts, who, t.ID); err != nil {
			return err
		}
		// A deleted title's Slots end whatever state they were in.
		if _, err := tx.Exec(`UPDATE slots SET state = 'removed', last_reason = ?, held_release_id = NULL, active_download_id = NULL,
			updated_at = ?, updated_by = ? WHERE item_id IN (SELECT id FROM items WHERE title_id = ?)`, "the "+what+" was deleted", ts, who, t.ID); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE versions SET keep_up_to_date = 0 WHERE title_id = ?", t.ID); err != nil {
			return err
		}
		if err := s.unlinkDownloads(tx, t.ID); err != nil {
			return err
		}
		if c.NeverAdd && t.Kind == "show" {
			if on, err := showOnNeverAdd(ctx, tx, t.SourceIDs); err != nil {
				return err
			} else if !on {
				ids := map[string]string{}
				for k, v := range t.SourceIDs {
					ids[k] = v
				}
				n := mediafiles.NeverAdd{Kind: "show", SourceIDs: ids, Name: t.Name, Reason: "deleted from the Library"}
				if _, err := database.Insert(tx, "never_add", &n, by); err != nil {
					return err
				}
			}
		}
		if c.NeverAdd && t.Kind == "artist" && t.SourceIDs["musicbrainz"] != "" {
			if on, err := ArtistOnNeverAdd(ctx, tx, t.SourceIDs["musicbrainz"]); err != nil {
				return err
			} else if !on {
				n := mediafiles.NeverAdd{Kind: "artist", SourceIDs: map[string]string{"musicbrainz": t.SourceIDs["musicbrainz"]}, Name: t.Name, Reason: "deleted from the Library"}
				if _, err := database.Insert(tx, "never_add", &n, by); err != nil {
					return err
				}
			}
		}
		if c.NeverAdd && t.Kind == "movie" && t.SourceIDs["tmdb"] != "" {
			if on, err := OnNeverAdd(ctx, tx, t.SourceIDs["tmdb"]); err != nil {
				return err
			} else if !on {
				n := mediafiles.NeverAdd{Kind: "movie", SourceIDs: map[string]string{"tmdb": t.SourceIDs["tmdb"]}, Name: t.Name, Reason: "deleted from the Library"}
				if _, err := database.Insert(tx, "never_add", &n, by); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return p, err
	}
	if c.DeleteFiles {
		removeLeftoverDirs(p.Held)
		s.removeEmptyFolders(ctx, t.ID, p.Held, true)
	}
	p.Applied = true
	s.Emit(ctx, &domain.Event{Actor: by, Kind: domain.EventTitleRemoved, TitleID: &t.ID, Summary: "Deleted " + t.Name + " from the Library",
		Data: map[string]any{"delete_files": c.DeleteFiles, "never_add": c.NeverAdd, "protection_acknowledged": c.AcknowledgeProtection, "held": len(p.Held), "kept": len(p.Kept)}, GroupKey: GroupKey(t.ID)})
	s.Publish("title", map[string]any{"id": t.ID, "state": "removed"})
	return p, nil
}

// removedAgain answers a delete of a title that is already deleted: there
// is nothing left to do, so it succeeds with an empty plan. Applied, it
// still lets go of Downloader links the title kept from before.
func (s *Service) removedAgain(ctx context.Context, t mediafiles.Title, c RemoveChoice, apply bool) (RemovePlan, error) {
	p := RemovePlan{TitleID: t.ID, Name: t.Name, Scope: "title", Choice: c, Held: []RemoveFile{}, Kept: []RemoveFile{}}
	if !apply {
		return p, nil
	}
	if err := s.Store.Write(ctx, func(tx *sql.Tx) error { return s.unlinkDownloads(tx, t.ID) }); err != nil {
		return p, err
	}
	p.Applied = true
	return p, nil
}

// unlinkDownloads runs the UnlinkDownloads hook when there is one.
func (s *Service) unlinkDownloads(tx *sql.Tx, titleID int64) error {
	if s.UnlinkDownloads == nil {
		return nil
	}
	return s.UnlinkDownloads(tx, titleID)
}

// removeEmptyFolders removes the folders a delete with files left empty:
// season folders (named by the season folder pattern, the default "Season
// N" or the specials folder) and the folders a held file came from, each
// with any empty folders nested in it; then, for a whole title (showFolder
// true), the Version folder if it is empty. A person's own folders that
// were empty before (extras, .actors) stay, and any folder holding a file
// or a link stays.
func (s *Service) removeEmptyFolders(ctx context.Context, titleID int64, held []RemoveFile, showFolder bool) {
	db := s.Store.Read()
	if showFolder {
		mediafiles.DropSavedTrailer(ctx, s.Store, titleID)
	}
	vs, _ := database.Select[mediafiles.Version](ctx, db, "versions", "title_id = ?", titleID)
	names := map[string]bool{}
	if st, err := mediafiles.ReadNaming(ctx, db); err == nil {
		var t mediafiles.Title
		_ = database.Get(ctx, db, "titles", titleID, &t)
		st = st.ForShow(t)
		show := mediafiles.NameFacts{Title: t.Name, TMDB: t.SourceIDs["tmdb"], TVDB: t.SourceIDs["tvdb"], TVmaze: t.SourceIDs["tvmaze"], IMDB: t.SourceIDs["imdb"]}
		if t.Year != nil {
			show.Year = *t.Year
		}
		rows, err := db.QueryContext(ctx, "SELECT DISTINCT json_extract(numbers, '$.season') FROM items WHERE title_id = ? AND json_extract(numbers, '$.season') IS NOT NULL", titleID)
		if err == nil {
			for rows.Next() {
				var n int
				if rows.Scan(&n) == nil {
					for _, name := range []string{mediafiles.SeasonFolder(st, show, n), fmt.Sprintf("Season %d", n), fmt.Sprintf("Season %02d", n)} {
						if name != "" {
							names[strings.ToLower(name)] = true
						}
					}
				}
			}
			_ = rows.Close()
		}
	}
	from := map[string]bool{} // folders a held file came from
	for _, h := range held {
		from[filepath.Clean(filepath.Dir(filepath.Join(h.root, filepath.FromSlash(h.Path))))] = true
	}
	for _, v := range vs {
		dir, _, err := versionFolder(ctx, db, v)
		if err != nil || v.FolderName == "" {
			continue
		}
		dir = filepath.Clean(dir)
		// Folders a held file came from deeper than a season or album
		// folder (Season 1/Part A, Album/CD1): remove each empty one up to
		// its child of dir, and that child too when it is left empty.
		for f := range from {
			for d := f; d != dir && strings.HasPrefix(d, dir+string(filepath.Separator)); d = filepath.Dir(d) {
				if filepath.Dir(d) == dir {
					from[d] = true // a child of the show or artist folder: handled below
					break
				}
				removeEmptyTree(d)
			}
		}
		if ents, err := os.ReadDir(dir); err == nil {
			for _, e := range ents {
				p := filepath.Join(dir, e.Name())
				if e.IsDir() && e.Type()&os.ModeSymlink == 0 && (names[strings.ToLower(e.Name())] || from[p]) {
					removeEmptyTree(p)
				}
			}
		}
		if showFolder {
			removeIDFiles(dir)
			_ = os.Remove(dir) // only an empty one goes
		}
	}
}

// Built-in tracks leave with the video. Beside subtitles keep their own state
// until their files are moved or removed.
func (s *Service) markRemovedTx(ctx context.Context, tx *sql.Tx, fileID int64, rel string, by domain.Actor) error {
	now := s.now()
	if err := mediafiles.MarkFileGoneTx(tx, fileID, rel, now, by); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "UPDATE subtitles SET state = 'gone', updated_at = ? WHERE file_id = ? AND state = 'present' AND place <> 'beside'", database.FormatTime(now), fileID)
	return err
}

// holdFiles moves each held File of a plan to the holding folder, or deletes
// it in place when DeleteAtOnce is set. Each row updates first: a stop between
// the two leaves the file where it was, never lost. On a failure the rest stay
// and are listed as kept, so Held names only the files that really went.
func (s *Service) holdFiles(ctx context.Context, p *RemovePlan, titleID int64, by domain.Actor) error {
	atOnce := p.DeleteAtOnce
	for i, h := range p.Held {
		targetRel := h.To
		if atOnce {
			if held, ok := strings.CutPrefix(h.To, importer.HoldingDir+"/"); ok {
				targetRel = importer.GoneDir + "/" + held + "~" + strconv.FormatInt(h.FileID, 10)
			}
		}
		err := s.Store.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE files SET state = 'gone', relative_path = ?, updated_at = ?, updated_by = ? WHERE id = ?",
				targetRel, database.FormatTime(s.now()), ActorText(by), h.FileID)
			return err
		})
		if err != nil {
			p.Held, p.Kept = p.Held[:i], append(p.Kept, p.Held[i:]...)
			return err
		}
		// From here this file is finished even when the request is cancelled,
		// so its row always says where it really is.
		ctx := context.WithoutCancel(ctx)
		var diskErr error
		if atOnce {
			diskErr = deleteHeld(h.root, h.Path)
		} else {
			diskErr = moveFile(filepath.Join(h.root, filepath.FromSlash(h.Path)), filepath.Join(h.root, filepath.FromSlash(h.To)))
		}
		if diskErr != nil {
			_ = s.Store.Write(ctx, func(tx *sql.Tx) error {
				_, err := tx.Exec("UPDATE files SET state = 'present', relative_path = ? WHERE id = ?", h.Path, h.FileID)
				return err
			})
			// The rest stay; nothing is deleted half-way.
			p.Held, p.Kept = p.Held[:i], append(p.Kept, p.Held[i:]...)
			if atOnce {
				return fmt.Errorf("deleting %s: %w", filepath.Base(h.Path), diskErr)
			}
			return fmt.Errorf("moving %s to the holding folder: %w", filepath.Base(h.Path), diskErr)
		}
		// Only a successfully held or removed, explicitly acknowledged copy loses
		// its protection, so the holding retention policy can eventually clear it.
		if h.Protected {
			if err := s.Store.Write(ctx, func(tx *sql.Tx) error {
				_, err := tx.Exec("UPDATE files SET protected = 0 WHERE id = ? AND state = 'gone' AND relative_path = ?", h.FileID, targetRel)
				return err
			}); err != nil {
				p.Held, p.Kept = p.Held[:i+1], append(p.Kept, p.Held[i+1:]...)
				return err
			}
		}
		// The subtitles beside it follow; one that cannot move or be removed
		// stays where it is and says why. The two files of a VobSub pair (.idx,
		// then its .sub) move together or not at all when holding.
		ms := p.Held[i].Subtitles
		stay := map[string]bool{} // subtitles left in place: their rows stay
		for j, m := range ms {
			if m.Skip != "" || m.To == "" {
				stay[m.From] = true
				continue
			}
			if m.pair && ms[j-1].Result != "held" {
				ms[j].Result = "failed: its other half did not move"
				stay[m.From] = true
				continue
			}
			var err error
			if atOnce {
				err = removeInPlace(h.root, m.From)
			} else {
				from, to := filepath.Join(h.root, filepath.FromSlash(m.From)), filepath.Join(h.root, filepath.FromSlash(m.To))
				if !importer.InsideReal(h.root, filepath.Dir(from)) || !importer.InsideReal(h.root, filepath.Dir(to)) {
					err = errors.New("a link leads it outside the Library folder")
				} else {
					err = moveSubtitle(from, to)
				}
			}
			if err != nil {
				ms[j].Result = "failed: " + err.Error()
				stay[m.From] = true
				if m.pair && !atOnce { // put its .idx back so the pair stays whole
					prev := ms[j-1]
					if moveFile(filepath.Join(h.root, filepath.FromSlash(prev.To)), filepath.Join(h.root, filepath.FromSlash(prev.From))) == nil {
						ms[j-1].Result = "failed: its other half did not move"
						stay[prev.From] = true
					}
				}
				continue
			}
			ms[j].Result = "held"
		}
		var subs []string
		for _, m := range ms {
			if m.Result == "held" {
				subs = append(subs, m.To)
			}
		}
		// Built-in subtitles left with the video, and each held subtitle's row
		// is gone now; a row whose subtitle stayed keeps saying where it is.
		_ = s.Store.Write(ctx, func(tx *sql.Tx) error {
			if _, err := tx.Exec("UPDATE subtitles SET state = 'gone', updated_at = ? WHERE file_id = ? AND state = 'present' AND place <> 'beside'", database.FormatTime(s.now()), h.FileID); err != nil {
				return err
			}
			rows, err := tx.Query("SELECT id, relative_path FROM subtitles WHERE file_id = ? AND state = 'present' AND place = 'beside'", h.FileID)
			if err != nil {
				return err
			}
			var gone []int64
			for rows.Next() {
				var id int64
				var rel sql.NullString
				if rows.Scan(&id, &rel) == nil && !stay[rel.String] {
					gone = append(gone, id)
				}
			}
			rows.Close()
			for _, id := range gone {
				if _, err := tx.Exec("UPDATE subtitles SET state = 'gone', updated_at = ? WHERE id = ?", database.FormatTime(s.now()), id); err != nil {
					return err
				}
			}
			return nil
		})
		e := &domain.Event{Actor: by, Kind: domain.EventFileHeld, TitleID: &titleID, Summary: "Moved " + filepath.Base(h.Path) + " to the holding folder",
			Data: map[string]any{"file_id": h.FileID, "from": h.Path, "to": h.To, "episodes": h.Episodes, "subtitles": subs}, GroupKey: GroupKey(titleID)}
		if atOnce {
			e.Summary, e.Data["deleted"] = "Deleted "+filepath.Base(h.Path)+" for good", true
			p.Held[i].Deleted = true
		}
		s.Emit(ctx, e)
	}
	return nil
}

// CleanHolding empties the holding folders (0 days keeps everything). A held
// File goes once its own deleted time is HoldingDays old. Anything else in a day folder (2 January
// 2006) goes once the whole day is that old, and an emptied day folder goes
// too. It returns how many Files and day folders it removed.
func (s *Service) CleanHolding(ctx context.Context, by domain.Actor) (int, error) {
	unlock := s.Store.LockFiles()
	defer unlock()
	// Reading the held list moves rows whose file is already gone out of
	// the holding folder, so the badge heals even if the page is never opened.
	if _, err := s.heldFiles(ctx, 0, 0); err != nil {
		return 0, err
	}
	strays, err := s.bringStraysHome(ctx)
	if err != nil {
		return 0, err
	}
	db := s.Store.Read()
	rules, err := importer.ReadFileRules(ctx, db)
	if err != nil || rules.HoldingDays == 0 {
		return 0, err
	}
	now := s.now()
	cutoff := now.AddDate(0, 0, -rules.HoldingDays)
	dayCutoff := now.Truncate(24*time.Hour).AddDate(0, 0, -rules.HoldingDays)
	lfs, err := database.Select[mediafiles.LibraryFolder](ctx, db, "library_folders", "1=1 ORDER BY id")
	if err != nil {
		return 0, err
	}
	n := 0
	for _, lf := range lfs {
		hold := filepath.Join(lf.Path, importer.HoldingDir)
		if fi, err := os.Lstat(hold); err != nil || !fi.IsDir() {
			continue
		}
		// A holding folder seen while the share is not mounted is a local
		// one: removing from it and marking the share's entries gone would
		// lose them (#1850). Leave it all until the folder is there.
		if importer.FolderThere(ctx, db, lf) != nil {
			continue
		}
		// A copy that a move put here is no row's of this folder until the
		// Library follows, not even one to keep.
		if busy, err := s.movesInto(ctx, lf.Path); err != nil {
			return n, err
		} else if busy {
			continue
		}
		ents, err := os.ReadDir(hold)
		if err != nil {
			continue
		}
		for _, e := range ents {
			day, err := time.Parse("2006-01-02", e.Name())
			if err != nil || !e.IsDir() || e.Type()&os.ModeSymlink != 0 || !day.Before(cutoff) {
				continue // nothing in it can be old enough yet
			}
			prefix := importer.HoldingDir + "/" + e.Name() + "/"
			var protected int
			// A protected copy, or an old copy that could not be put back
			// (often the only one, #1849), keeps its whole day.
			if err := db.QueryRowContext(ctx, `SELECT count(*) FROM files WHERE (protected = 1 OR hold_unresolved = 1 AND state IN ('gone', 'replaced')) AND substr(relative_path, 1, ?) = ?
				AND version_id IN (SELECT id FROM versions WHERE library_folder_id = ?)`, len(prefix), prefix, lf.ID).Scan(&protected); err != nil {
				return n, err
			}
			if protected > 0 || slices.ContainsFunc(strays, func(c strayCopy) bool {
				return (c.root == lf.Path || c.home.ID == lf.ID) && strings.HasPrefix(c.rel, prefix)
			}) {
				continue
			}
			if day.Before(dayCutoff) && s.bringBackHeld(ctx, lf, e.Name(), by) {
				// The whole day is old enough: empty it as before.
				if err := os.RemoveAll(filepath.Join(hold, e.Name())); err != nil {
					return n, err
				}
				n++
				if err := s.markHeldGone(ctx, by, lf.ID, prefix, ""); err != nil {
					return n, err
				}
				s.Emit(ctx, &domain.Event{Actor: by, Kind: domain.EventHoldingCleaned,
					Summary: fmt.Sprintf("Emptied %s from the holding folder of %s", e.Name(), lf.Label),
					Data:    map[string]any{"library_folder_id": lf.ID, "day": e.Name(), "kept_days": rules.HoldingDays}})
				continue
			}
			// Part of the day may be old enough: each File by its own time.
			removed, err := s.cleanHeldFiles(ctx, by, lf, prefix, day, cutoff)
			n += removed
			if err != nil {
				return n, err
			}
			if removed > 0 {
				s.Emit(ctx, &domain.Event{Actor: by, Kind: domain.EventHoldingCleaned,
					Summary: fmt.Sprintf("Emptied %d from %s in the holding folder of %s", removed, e.Name(), lf.Label),
					Data:    map[string]any{"library_folder_id": lf.ID, "day": e.Name(), "files": removed, "kept_days": rules.HoldingDays}})
			}
		}
	}
	return n, nil
}

// cleanHeldFiles removes the held Files under prefix deleted before cutoff
// (a row with no readable time counts as deleted at the start of day), with
// the subtitles held beside them, then the folders that leaves empty.
func (s *Service) cleanHeldFiles(ctx context.Context, by domain.Actor, lf mediafiles.LibraryFolder, prefix string, day, cutoff time.Time) (int, error) {
	rows, err := s.Store.Read().QueryContext(ctx, `SELECT id, relative_path, updated_at FROM files WHERE state IN ('replaced', 'gone')
		AND substr(relative_path, 1, ?) = ? AND version_id IN (SELECT id FROM versions WHERE library_folder_id = ?)`, len(prefix), prefix, lf.ID)
	if err != nil {
		return 0, err
	}
	type heldOne struct {
		id  int64
		rel string
	}
	var old []heldOne
	for rows.Next() {
		var h heldOne
		var at string
		if err := rows.Scan(&h.id, &h.rel, &at); err != nil {
			rows.Close()
			return 0, err
		}
		t, err := time.Parse(database.TimeLayout, at)
		if err != nil || t.IsZero() {
			t = day
		}
		if t.Before(cutoff) {
			old = append(old, h)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	n := 0
	stop := filepath.Join(lf.Path, filepath.FromSlash(strings.TrimSuffix(prefix, "/")))
	for _, h := range old {
		rel := h.rel
		full := filepath.Join(lf.Path, filepath.FromSlash(rel))
		// A held link goes as the link; the file it points at stays.
		if fi, err := os.Lstat(full); err != nil || !fi.Mode().IsRegular() && fi.Mode()&os.ModeSymlink == 0 {
			continue // emptied already
		}
		dir := filepath.Dir(full)
		if !importer.InsideReal(stop, dir) {
			continue // a path or link leading out of the day folder
		}
		if err := os.Remove(full); err != nil {
			return n, err
		}
		n++
		// The subtitles held with it (its file_held event names them) go too.
		var raw sql.NullString
		_ = s.Store.ReadEvents().QueryRowContext(ctx, `SELECT json_extract(data, '$.subtitles') FROM events
			WHERE kind = ? AND json_extract(data, '$.file_id') = ? AND json_extract(data, '$.to') = ? ORDER BY id DESC LIMIT 1`,
			domain.EventFileHeld, h.id, rel).Scan(&raw)
		var subs []string
		if raw.Valid {
			_ = json.Unmarshal([]byte(raw.String), &subs)
		}
		for _, sub := range subs {
			sp := filepath.Join(lf.Path, filepath.FromSlash(sub))
			if !strings.HasPrefix(sub, prefix) || !filepath.IsLocal(filepath.FromSlash(sub)) || !importer.InsideReal(stop, filepath.Dir(sp)) {
				continue
			}
			if fi, err := os.Lstat(sp); err == nil && fi.Mode().IsRegular() {
				_ = os.Remove(sp)
			}
		}
		if err := s.markHeldGone(ctx, by, lf.ID, rel, rel); err != nil {
			return n, err
		}
		// Remove the folders this left empty, up to the day folder.
		for d := dir; ; d = filepath.Dir(d) {
			if os.Remove(d) != nil || d == stop || len(d) <= len(stop) {
				break
			}
		}
	}
	return n, nil
}

const goneDir = importer.GoneDir

// markHeldGone marks the held rows under prefix (or the one row at exact)
// gone once their file left the disk, and moves their path out of the
// holding folder (the id keeps it unique when a held name was used twice).
func (s *Service) markHeldGone(ctx context.Context, by domain.Actor, lfID int64, prefix, exact string) error {
	return s.Store.Write(ctx, func(tx *sql.Tx) error {
		q := `UPDATE files SET state = 'gone', relative_path = ? || substr(relative_path, ?) || '~' || id, updated_at = ?, updated_by = ? WHERE state IN ('replaced', 'gone')
			AND substr(relative_path, 1, ?) = ? AND substr(relative_path, 1, ?) = ? AND version_id IN (SELECT id FROM versions WHERE library_folder_id = ?)`
		hp := importer.HoldingDir + "/"
		args := []any{goneDir + "/", len(hp) + 1, database.FormatTime(s.now()), ActorText(by), len(prefix), prefix, len(hp), hp, lfID}
		if exact != "" {
			q += " AND relative_path = ?"
			args = append(args, exact)
		}
		_, err := tx.Exec(q, args...)
		return err
	})
}

func (s *Service) handleCleanHolding(ctx context.Context, r *jobs.Run) error {
	n, err := s.CleanHolding(ctx, JobActor(r))
	r.SetResult(map[string]any{"days_emptied": n})
	return err
}
