package library

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/files"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// ID files name a show or movie by its ids in its own folder, so the media
// server matches it by id instead of guessing from the folder name: a
// .plexmatch for Plex (shows), and a tvshow.nfo or movie.nfo for Jellyfin,
// Emby and Kodi. They hold the ids only. The servers fetch everything else
// themselves: an NFO with no title, plot or lockdata leaves them to their
// usual sources, and the address after the closing tag makes Kodi do the
// same. No file is written per episode: an episode NFO holding only
// numbers shows as a blank episode in Kodi and adds nothing in Jellyfin.
//
// A .plexmatch is only ever a matching hint, so HolyArrs replaces the one a
// folder has (one Sonarr left lists file names that a rename made stale),
// unless it holds the line "# holyarrs: off". An NFO may hold metadata a
// person or another app wrote, so HolyArrs writes one only where there is
// none, or the one there is its own, marked by its first comment.

// KindWriteIDFiles writes the ID files of one title (subject), or of every
// title when it has none.
const KindWriteIDFiles = "write_id_files"

// ID file modes, the file rule's id_files.
const (
	IDFilesOff  = "off"
	IDFilesPlex = "plex"
	IDFilesNFO  = "nfo"
	IDFilesBoth = "both"
)

const (
	plexmatchName = ".plexmatch"
	showNFOName   = "tvshow.nfo"
	movieNFOName  = "movie.nfo"
	idFileMark    = "Written by HolyArrs"
	plexmatchOff  = "holyarrs: off"
)

// idFileEvents are the Event kinds after which a title's ID files may need
// writing: its folder got its first files or moved, or its ids changed.
var idFileEvents = map[string]bool{
	"import_done": true, "import_partly_done": true, domain.EventTitleMoved: true, domain.EventRenamed: true,
	"adopted": true, "details_source_changed": true, "title_refreshed": true, "title_edited": true, domain.EventMatchChanged: true,
}

// WatchIDFiles queues writing a title's ID files after an Event that can
// change them, while the file rule asks for any. A burst of Events on one
// title is one Job (the dedupe key).
func (s *Service) WatchIDFiles() {
	s.Store.OnEvent(func(e domain.Event) {
		if !idFileEvents[e.Kind] || e.TitleID == nil {
			return
		}
		id := *e.TitleID
		go jobs.Guard("id_files", func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if r, err := importer.ReadFileRules(ctx, s.Store.Read()); err != nil || r.IDFiles == IDFilesOff || r.IDFiles == "" {
				return
			}
			if _, err := s.QueueIDFiles(ctx, id, domain.System); err != nil {
				log.Printf("library: queue id files: %v", err)
			}
		})
	})
}

// QueueIDFiles queues writing the ID files of a title, or of every title
// for titleID 0.
func (s *Service) QueueIDFiles(ctx context.Context, titleID int64, by domain.Actor) (int64, error) {
	if s.Queue == nil {
		return 0, errors.New("no job queue")
	}
	var subject *domain.Subject
	key := KindWriteIDFiles
	if titleID > 0 {
		subject = &domain.Subject{Type: "title", ID: titleID}
		key += ":" + strconv.FormatInt(titleID, 10)
	}
	id, _, err := s.Queue.Enqueue(ctx, KindWriteIDFiles, subject, nil, key, by)
	return id, err
}

func (s *Service) handleWriteIDFiles(ctx context.Context, r *jobs.Run) error {
	db := s.Store.Read()
	rules, err := importer.ReadFileRules(ctx, db)
	if err != nil {
		return err
	}
	if rules.IDFiles == IDFilesOff || rules.IDFiles == "" || parts.HandsOff(ctx, db) {
		r.SetResult(map[string]any{"written": 0})
		return nil
	}
	var ids []int64
	if r.Job.Subject != nil && r.Job.Subject.Type == "title" {
		ids = []int64{r.Job.Subject.ID}
	} else {
		ts, err := mediafiles.LiveTitleIDs(ctx, db, 0)
		if err != nil {
			return err
		}
		for _, t := range ts {
			ids = append(ids, t.ID)
		}
	}
	written := 0
	for i, id := range ids {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := s.WriteIDFiles(ctx, id, rules.IDFiles)
		if err != nil {
			log.Printf("library: id files of title %d: %v", id, err)
		}
		written += n
		if i%50 == 49 || i == len(ids)-1 {
			_ = r.Progress(ctx, float64(i+1)/float64(len(ids)), fmt.Sprintf("%d of %d titles", i+1, len(ids)))
		}
	}
	r.SetResult(map[string]any{"written": written})
	return nil
}

// WriteIDFiles writes the ID files mode asks for into each folder of the
// title HolyArrs may write in, and returns how many files it wrote. A file
// that would not change is left alone, so the server sees no new date.
func (s *Service) WriteIDFiles(ctx context.Context, titleID int64, mode string) (int, error) {
	db := s.Store.Read()
	var t mediafiles.Title
	if err := database.Get(ctx, db, "titles", titleID, &t); err != nil {
		return 0, err
	}
	if t.Kind != "movie" && t.Kind != "show" || t.State == "removed" {
		return 0, nil
	}
	want := idFilesFor(t, mode)
	copied := t.TrustedTMDB() != t.SourceIDs["tmdb"]
	if len(want) == 0 && !copied {
		return 0, nil
	}
	vs, err := database.Select[mediafiles.Version](ctx, db, "versions", "title_id = ?", titleID)
	if err != nil {
		return 0, err
	}
	unlock := s.Store.LockFiles()
	defer unlock()
	n := 0
	for _, v := range vs {
		var lf mediafiles.LibraryFolder
		if v.FolderName == "" || v.SharedFolder || database.Get(ctx, db, "library_folders", v.LibraryFolderID, &lf) != nil || lf.LookOnly || lf.StandIn || lf.Flat {
			continue
		}
		dir := filepath.Join(lf.Path, filepath.FromSlash(v.FolderName))
		if fi, err := os.Stat(dir); err != nil || !fi.IsDir() || !importer.InsideReal(lf.Path, dir) {
			continue // no folder yet: nothing is in it to match
		}
		if len(want) == 0 { // its only id was a copy: files written from it go
			removeIDFiles(dir)
			continue
		}
		for name, body := range want {
			ok, err := writeIDFile(filepath.Join(dir, name), body)
			if err != nil {
				return n, err
			}
			if ok {
				n++
			}
		}
	}
	return n, nil
}

// idFilesFor is each ID file's name and contents for the title in mode.
// A title with no id gets none, and a copied TMDB id is left out: a media
// server would match the folder to another show by it.
func idFilesFor(t mediafiles.Title, mode string) map[string][]byte {
	ids := map[string]string{}
	trusted := t.TrustedIDs()
	for _, k := range []string{"tmdb", "tvdb", "imdb"} {
		if v := strings.TrimSpace(trusted[k]); v != "" {
			ids[k] = v
		}
	}
	if len(ids) == 0 {
		return nil
	}
	out := map[string][]byte{}
	if t.Kind == "show" && (mode == IDFilesPlex || mode == IDFilesBoth) {
		out[plexmatchName] = plexmatch(t, ids)
	}
	if mode == IDFilesNFO || mode == IDFilesBoth {
		if t.Kind == "show" {
			out[showNFOName] = idNFO("tvshow", ids, []string{"tvdb", "tmdb", "imdb"}, nfoAddress("tv", ids))
		} else {
			out[movieNFOName] = idNFO("movie", ids, []string{"tmdb", "imdb", "tvdb"}, nfoAddress("movie", ids))
		}
	}
	return out
}

// plexmatch is a show's .plexmatch: the ids, then the name and year Plex
// falls back on. Plex reads the hint names in any case.
func plexmatch(t mediafiles.Title, ids map[string]string) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s from its ids. To keep your own file, add the line: # %s\n", idFileMark, plexmatchOff)
	for _, k := range []struct{ id, hint string }{{"tmdb", "TmdbId"}, {"imdb", "ImdbId"}, {"tvdb", "TvdbId"}} {
		if v := ids[k.id]; v != "" {
			fmt.Fprintf(&b, "%s: %s\n", k.hint, v)
		}
	}
	fmt.Fprintf(&b, "Title: %s\n", oneLine(t.Name))
	if t.Year != nil && *t.Year > 0 {
		fmt.Fprintf(&b, "Year: %d\n", *t.Year)
	}
	return []byte(b.String())
}

// idNFO is an NFO holding the ids only, the first of order present marked
// default, with the title's address on its source after the closing tag.
func idNFO(root string, ids map[string]string, order []string, address string) []byte {
	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
	fmt.Fprintf(&b, "<!-- %s from its ids, and kept up to date. Delete this line to keep your own file. -->\n", idFileMark)
	fmt.Fprintf(&b, "<%s>\n", root)
	first := true
	for _, k := range order {
		v := ids[k]
		if v == "" {
			continue
		}
		def := ""
		if first {
			def, first = ` default="true"`, false
		}
		fmt.Fprintf(&b, "  <uniqueid type=%q%s>", k, def)
		_ = xml.EscapeText(&b, []byte(v))
		b.WriteString("</uniqueid>\n")
	}
	fmt.Fprintf(&b, "</%s>\n", root)
	if address != "" {
		b.WriteString(address + "\n")
	}
	return b.Bytes()
}

// nfoAddress is the title's page on TMDB, or for a show without one on
// TheTVDB, which makes Kodi look the title up (its NFO alone would stop
// it); "" for none.
func nfoAddress(kind string, ids map[string]string) string {
	if v := ids["tmdb"]; isDigits(v) {
		return "https://www.themoviedb.org/" + kind + "/" + v
	}
	if v := ids["tvdb"]; kind == "tv" && isDigits(v) {
		return "https://www.thetvdb.com/?tab=series&id=" + v
	}
	return ""
}

func isDigits(s string) bool {
	_, err := strconv.ParseUint(s, 10, 64)
	return err == nil
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// writeIDFile writes body to p unless the file there is someone else's or
// already says the same. It reports whether it wrote.
func writeIDFile(p string, body []byte) (bool, error) {
	old, err := os.ReadFile(p)
	switch {
	case err == nil && bytes.Equal(old, body):
		return false, nil
	case err == nil && !mayReplace(p, old):
		return false, nil
	case err != nil && !errors.Is(err, os.ErrNotExist):
		return false, err
	}
	if fi, err := os.Lstat(p); err == nil && !fi.Mode().IsRegular() {
		return false, nil // a link or a folder by that name is left alone
	}
	return true, files.WriteFileSynced(p, body, 0o666)
}

// mayReplace says whether HolyArrs may replace the ID file at p that holds
// old: its own, or a .plexmatch nobody marked as their own whose episode
// lines are all stale (a hand-written one still naming real files stays).
func mayReplace(p string, old []byte) bool {
	if filepath.Base(p) == plexmatchName {
		return ownIDFile(old) || !bytes.Contains(bytes.ToLower(old), []byte(plexmatchOff)) && !liveEpisodeLine(filepath.Dir(p), old)
	}
	return ownIDFile(old)
}

// liveEpisodeLine says whether a .plexmatch in dir has an "Episode:" (or
// "ep:") line whose file still exists, like "Episode: S01E01: Season 01/a.mkv".
func liveEpisodeLine(dir string, b []byte) bool {
	for _, line := range strings.Split(string(b), "\n") {
		parts := strings.SplitN(strings.TrimSpace(line), ":", 3)
		if len(parts) < 3 {
			continue
		}
		if k := strings.ToLower(strings.TrimSpace(parts[0])); k != "episode" && k != "ep" {
			continue
		}
		rel := strings.TrimSpace(parts[2])
		if rel == "" || filepath.IsAbs(rel) {
			continue
		}
		f := filepath.Join(dir, filepath.FromSlash(rel))
		if !importer.InsideReal(dir, f) {
			continue
		}
		if fi, err := os.Stat(f); err == nil && fi.Mode().IsRegular() {
			return true
		}
	}
	return false
}

// ownIDFile says whether an ID file holds HolyArrs' mark near its start and
// no line of its own turning HolyArrs off (the mark's line only names it).
func ownIDFile(b []byte) bool {
	for _, line := range strings.Split(string(b), "\n") {
		if strings.EqualFold(strings.Trim(line, "# \t\r"), plexmatchOff) {
			return false
		}
	}
	if len(b) > 512 {
		b = b[:512]
	}
	return bytes.Contains(b, []byte(idFileMark))
}

// removeIDFiles deletes the ID files HolyArrs wrote in dir, before a move,
// rename or delete takes away the last other thing in it, so the emptied
// folder can go. Files without its mark stay.
func removeIDFiles(dir string) {
	for _, name := range []string{plexmatchName, showNFOName, movieNFOName} {
		p := filepath.Join(dir, name)
		if fi, err := os.Lstat(p); err != nil || !fi.Mode().IsRegular() {
			continue
		}
		if b, err := os.ReadFile(p); err == nil && ownIDFile(b) {
			_ = os.Remove(p)
		}
	}
}

// isOwnIDFile says whether the file at p is an ID file HolyArrs wrote.
func isOwnIDFile(p string) bool {
	switch filepath.Base(p) {
	case plexmatchName, showNFOName, movieNFOName:
	default:
		return false
	}
	b, err := os.ReadFile(p)
	return err == nil && ownIDFile(b)
}
