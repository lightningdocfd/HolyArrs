package mediaservers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/doctor"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/downloads"
)

// Changes a folder can have.
const (
	Created  = "Created"
	Modified = "Modified"
	Deleted  = "Deleted"
)

// Errors from checking a media server.
var (
	ErrName     = errors.New("a media server needs a name of at most 80 characters")
	ErrNameUsed = errors.New("another media server has that name")
	ErrKind     = errors.New("kind must be plex, jellyfin, emby, subsonic, kodi, silo or plugin")
	ErrURL      = errors.New("the address must be an http or https link with a host, like http://192.168.1.10:32400")
	ErrNoKey    = errors.New("paste the server's token (Plex) or API key (Jellyfin, Emby, Silo)")
	ErrPathMap  = errors.New("give both sides of the path map, or neither")
	ErrWebURL   = errors.New("the browser address must be an http or https link with a host, like http://192.168.1.10:8096")
	// ErrKeyAgain keeps a stored token from going to another server.
	ErrKeyAgain = errors.New("type the token again when the server address changes")
)

// IsInputError says err is a refusal of what was sent.
func IsInputError(err error) bool {
	for _, e := range []error{ErrName, ErrNoUser, ErrNoKodiUser, ErrPlainHTTP, ErrPluginAddress, ErrKind, ErrURL, ErrNoKey, ErrPathMap, ErrFirstPath, ErrDuplicatePath, ErrWebURL, ErrKeyAgain} {
		if errors.Is(err, e) {
			return true
		}
	}
	return false
}

func orKeep(p *bool, keep bool) bool {
	if p == nil {
		return keep
	}
	return *p
}

func checkURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ErrURL
	}
	return outbound.HostErr(u.Host, ErrURL)
}

func fill(in Input, m *domain.MediaServer, isNew bool) error {
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > 80 {
		return ErrName
	}
	if isNew {
		if in.Kind != "plex" && in.Kind != "jellyfin" && in.Kind != "emby" && in.Kind != "subsonic" && in.Kind != "kodi" && in.Kind != "silo" && in.Kind != "plugin" {
			return ErrKind
		}
		m.Kind = in.Kind
		m.Enabled, m.OnImport, m.OnRename, m.OnDelete, m.AllowLocal = true, true, true, true, true
	}
	if isNew || in.URL != "" {
		if isPlugin(*m) {
			if _, ok := downloads.PluginID(strings.TrimSpace(in.URL)); !ok {
				return ErrPluginAddress
			}
		} else if err := checkURL(in.URL); err != nil {
			return err
		}
		m.URL = strings.TrimRight(strings.TrimSpace(in.URL), "/")
	}
	if isNew && in.Token == "" && !isPlugin(*m) {
		return ErrNoKey
	}
	if err := setPathMappings(m, in); err != nil {
		return err
	}
	web := strings.TrimRight(strings.TrimSpace(in.WebURL), "/")
	if web != "" && checkURL(web) != nil {
		return ErrWebURL
	}
	m.Name, m.WebURL = name, web
	m.Enabled = orKeep(in.Enabled, m.Enabled)
	m.MonitorPlayback = monitorsPlayback(m.Kind) && orKeep(in.MonitorPlayback, m.MonitorPlayback)
	m.OnImport, m.OnRename, m.OnDelete = orKeep(in.OnImport, m.OnImport), orKeep(in.OnRename, m.OnRename), orKeep(in.OnDelete, m.OnDelete)
	m.AllowLocal = orKeep(in.AllowLocal, m.AllowLocal)
	m.PlainPassword = orKeep(in.PlainPassword, m.PlainPassword) && m.Kind == "subsonic"
	if m.PlainPassword && !plainSafe(m.URL) {
		return ErrPlainHTTP
	}
	return nil
}

// Add stores a media server; its token goes to the vault.
func Add(ctx context.Context, s *database.Store, v *secrets.Vault, in Input, by domain.Actor) (domain.MediaServer, error) {
	var m domain.MediaServer
	if err := fill(in, &m, true); err != nil {
		return m, err
	}
	secret, err := secretOf(m.Kind, in)
	if err != nil {
		return m, err
	}
	err = s.Write(ctx, func(tx *sql.Tx) error {
		if err := nameUsed(tx, m.Name, 0); err != nil {
			return err
		}
		if isPlugin(m) {
			return insertServer(tx, &m, by) // the plugin holds what its server needs
		}
		id, err := v.PutTx(tx, "media_server_token", secret, by)
		if err != nil {
			return err
		}
		m.TokenSecretID = &id
		if err := insertServer(tx, &m, by); err != nil {
			return err
		}
		if m.MonitorPlayback {
			return resetPlayback(ctx, tx, m.ID, false)
		}
		return nil
	})
	return m, err
}

// Change saves a media server; an empty token keeps the stored one, unless
// the address moved to another host or scheme.
func Change(ctx context.Context, s *database.Store, v *secrets.Vault, id int64, in Input, by domain.Actor) (domain.MediaServer, error) {
	var m, old domain.MediaServer
	err := s.Write(ctx, func(tx *sql.Tx) error {
		var err error
		old, err = getServer(ctx, tx, id)
		if err != nil {
			return err
		}
		m = old
		if err := fill(in, &m, false); err != nil {
			return err
		}
		if isPlugin(m) {
			in.Token, in.Username = "", ""
		}
		if in.Token == "" && !isPlugin(m) && originOf(m.URL) != originOf(old.URL) {
			return ErrKeyAgain
		}
		if in.Token == "" && strings.TrimSpace(in.Username) != "" {
			return ErrNoUser // a new name needs its password
		}
		secret, err := secretOf(m.Kind, in)
		if in.Token != "" && err != nil {
			return err
		}
		if err := nameUsed(tx, m.Name, m.ID); err != nil {
			return err
		}
		if in.Token != "" {
			if m.TokenSecretID != nil {
				if err := v.DeleteTx(ctx, tx, *m.TokenSecretID); err != nil {
					return err
				}
			}
			nid, err := v.PutTx(tx, "media_server_token", secret, by)
			if err != nil {
				return err
			}
			m.TokenSecretID = &nid
		}
		if err := errors.Join(updateServer(tx, &m, by), forgetWatchIfMoved(ctx, tx, old, m)); err != nil {
			return err
		}
		if old.MonitorPlayback != m.MonitorPlayback || (old.MonitorPlayback && (m.URL != old.URL || m.AllowLocal != old.AllowLocal || in.Token != "")) {
			return resetPlayback(ctx, tx, id, false)
		}
		return nil
	})
	if err != nil {
		return old, err
	}
	if m.URL != old.URL {
		forgetPeopleCheck(ctx, s, m.Kind)
	}
	return m, nil
}

// Remove deletes a media server and its token.
func Remove(ctx context.Context, s *database.Store, v *secrets.Vault, id int64) error {
	var kind string
	err := s.Write(ctx, func(tx *sql.Tx) error {
		m, err := getServer(ctx, tx, id)
		kind = m.Kind
		if err != nil {
			return err
		}
		if m.TokenSecretID != nil {
			if err := v.DeleteTx(ctx, tx, *m.TokenSecretID); err != nil {
				return err
			}
		}
		// A new server may get this id: it starts with a whole history read.
		if err := forgetWatchRead(ctx, tx, id); err != nil {
			return err
		}
		return deleteServer(tx, id)
	})
	if err == nil {
		forgetPeopleCheck(ctx, s, kind)
	}
	return err
}

// RemoveKind deletes every media server of one kind with its token (first-run
// setup: unlinking a server takes the server saved for it away too).
func RemoveKind(ctx context.Context, s *database.Store, v *secrets.Vault, kind string) error {
	ids, err := serverIDsOfKind(ctx, s.Read(), kind)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := Remove(ctx, s, v, id); err != nil {
			return err
		}
	}
	return nil
}

// forgetPeopleCheck starts the removed-people check's failed-read count
// again for a Jellyfin or Emby server that went or moved. The change itself
// already went through, so a failure here is only logged.
func forgetPeopleCheck(ctx context.Context, s *database.Store, kind string) {
	if kind != "jellyfin" && kind != "emby" && kind != "silo" {
		return
	}
	if err := accounts.ForgetUserListRead(ctx, s, kind); err != nil {
		log.Printf("media servers: %s people check: %v", kind, err)
	}
}

func originOf(raw string) string { return outbound.Origin(raw) }

// Linker tells media servers about changed movie, show and music folders.
type Linker struct {
	Store *database.Store
	Vault *secrets.Vault
	// Delay gathers changes before they are sent, so a rename of many files
	// is one call per folder (default 10 s).
	Delay time.Duration
	// Paused (safe mode) keeps ReadWatchHistorySoon from reading.
	Paused bool
	// Hold may keep an Event back until the files it placed are changed
	// after import, and give it later with deliver; it reports whether it
	// kept it. nil keeps nothing.
	Hold func(e domain.Event, deliver func(domain.Event)) bool
	// PluginServer is the media server the plugin with this id serves; nil
	// (or a nil answer) means plugin servers are not running.
	PluginServer func(id string) Provider
	// refusedWatch keeps, per plugin server id, the row count of the last
	// watch history pass that was refused as too small.
	refusedWatch sync.Map

	// reading lets one watch history pass run at a time; stopRead ends a
	// background one.
	reading  sync.Mutex
	stopRead context.CancelFunc
	// A first snapshot after startup cannot count time while HolyArrs was stopped.
	playbackSeen sync.Map
	// playbackShows keeps each playing show's outside ids, by server and Plex key.
	playbackShows playbackCache

	// formPost keeps whether each Subsonic-style server takes form POSTs.
	formPost sync.Map

	// paces holds each server's shared pace; index holds its Plex library
	// lists (library_index.go).
	paces sync.Map
	index sync.Map
	// jellyTracked keeps, per Jellyfin or Emby server and person, the
	// default tracks choice they were last checked for and when.
	jellyTracked sync.Map

	// pictures keeps where each server has its accounts' pictures.
	pictures sync.Map

	// watch keeps each server's movie and series lists for WatchLinks.
	watch watchCache
	// Favs says which arrived titles become Jellyfin or Emby favourites.
	Favs      Favourites
	favouring sync.Mutex
	// Asked lists asked-for titles for Plex labels (nil: no labels).
	Asked AskedFunc
	// Trakt, when someone signed in with Trakt, adds their Trakt watch
	// history to the watch history read (nil: no Trakt).
	Trakt *metadata.TraktAuth
	// Simkl keeps each person's Simkl sign-in; their watched marks there
	// count in their own Watched marks only.
	Simkl *metadata.SimklAuth
	// labelling lets one label pass run at a time; stopLabel ends a
	// background one.
	labelling sync.Mutex
	stopLabel context.CancelFunc
	// stopScanLabel ends the tries LabelAfterScan is waiting on.
	stopScanLabel context.CancelFunc
	// Art is the Library's pictures, for keeping them the same in Plex;
	// arting lets one pass run at a time, stopArtwork ends a background one.
	Art         ArtworkStore
	arting      sync.Mutex
	stopArtwork context.CancelFunc
	// stopped is set by Stop: a send still running after it starts no new
	// label tries, so shutdown never waits on them.
	stopped bool
	// Langs reads language codes for default tracks.
	Langs TrackLanguages
	// tracking lets one default track pass run at a time; stopTracks ends
	// a background one.
	tracking   sync.Mutex
	stopTracks context.CancelFunc
	// owned runs the owned titles read (owned.go).
	owned ownedRun

	mu sync.Mutex
	// kodiMu keeps Kodi batches one at a time (see kodiTell).
	kodiMu  sync.Mutex
	pending map[string]string // folder -> change
	left    map[string]bool   // folder a title left -> still on disk, known once sent
	kinds   map[string]string // folder -> title kind (movie, show, artist)
	timer   *time.Timer
	wg      sync.WaitGroup
}

// Folders returns the movie folders of a Title (one per Version).
func (l *Linker) Folders(ctx context.Context, titleID int64) []string {
	out, _ := mediafiles.TitleFolders(ctx, l.Store.Read(), titleID)
	return out
}

// ChangeOf says which change an Event is for media servers ("" for none).
// A delete counts only when files were deleted.
func ChangeOf(e domain.Event) string {
	switch e.Kind {
	case "import_done", "import_partly_done":
		return Created
	case domain.EventRenamed, "file_processed":
		return Modified
	case "subtitle_saved", "subtitle_upgraded", "subtitle_synced", "subtitle_sync_undone", "subtitle_translated", "subtitle_cleaned":
		return subtitleWritten
	case domain.EventTitleRemoved, domain.EventEpisodesRemoved, domain.EventMovieFileRemoved:
		if del, _ := e.Data["delete_files"].(bool); del {
			return Deleted
		}
	}
	return ""
}

// FoldersOf returns the folders an Event changed: for an artist, the album
// folders of the tracks it names (an import's placed tracks, a rename's
// new name, a delete's folders), so a media server looks at one album, not
// the whole artist; otherwise, and when no album folder is known, the
// title's folders.
func (l *Linker) FoldersOf(ctx context.Context, e domain.Event) []string {
	db := l.Store.Read()
	kind, root, artist, err := mediafiles.MainFolder(ctx, db, *e.TitleID)
	if err != nil || kind != "artist" || artist == "" {
		return l.changedFolders(ctx, e)
	}
	var rels []string
	if raw, ok := e.Data["folders"].([]any); ok {
		for _, x := range raw {
			if s, ok := x.(string); ok {
				rels = append(rels, s)
			}
		}
	}
	if fs, ok := e.Data["folders"].([]string); ok {
		rels = append(rels, fs...)
	}
	if to, ok := e.Data["to"].(string); ok {
		rels = append(rels, to)
	}
	if len(rels) == 0 {
		for _, k := range []string{"placed_slot_ids", "slot_ids"} {
			for _, id := range idList(e.Data[k]) {
				if rel, err := mediafiles.SlotPath(ctx, db, id); err == nil {
					rels = append(rels, rel)
				}
			}
			if len(rels) > 0 {
				break
			}
		}
	}
	seen := map[string]bool{}
	var out []string
	for _, rel := range rels {
		parts := strings.Split(rel, "/")
		// A backslash is a separator on Windows and on a Windows media
		// server: such a path is never sent.
		if strings.Contains(rel, "\\") || len(parts) < 2 || parts[0] != artist || parts[1] == "" || parts[1] == "." || parts[1] == ".." {
			continue
		}
		dir := filepath.Join(root, parts[0], parts[1])
		if len(parts) == 2 {
			dir = filepath.Join(root, parts[0]) // a loose file in the artist folder
		}
		if !seen[dir] {
			seen[dir] = true
			out = append(out, dir)
		}
	}
	if len(out) == 0 {
		return l.Folders(ctx, *e.TitleID)
	}
	sort.Strings(out)
	return out
}

// changedFolders are the folders of the copies (Versions) an Event names by
// Slot or file, so a changed 1080p copy does not refresh the 4K folder. A
// delete, or an Event naming neither, is about all of them.
func (l *Linker) changedFolders(ctx context.Context, e domain.Event) []string {
	if ChangeOf(e) != Deleted {
		var slots []int64
		for _, k := range []string{"placed_slot_ids", "slot_ids"} {
			if slots = idList(e.Data[k]); len(slots) > 0 {
				break
			}
		}
		if out, err := mediafiles.SlotFolders(ctx, l.Store.Read(), *e.TitleID, slots); err == nil && len(out) > 0 {
			return out
		}
	}
	return l.Folders(ctx, *e.TitleID)
}

// idList reads a list of ids from Event data (numbers from JSON, or ids).
func idList(v any) []int64 {
	switch x := v.(type) {
	case []int64:
		return x
	case []any:
		var out []int64
		for _, y := range x {
			if f, ok := y.(float64); ok {
				out = append(out, int64(f))
			}
		}
		return out
	}
	return nil
}

// Queue gathers one folder change; they are sent together after Delay.
func (l *Linker) Queue(ctx context.Context, folder, change string) {
	l.queue(ctx, folder, change, "")
}

// queue gathers a folder change with the kind of title it belongs to, so a
// Plex scan with no library holding the folder stays with that kind.
func (l *Linker) queue(ctx context.Context, folder, change, kind string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.pending == nil {
		l.pending = map[string]string{}
	}
	if l.kinds == nil {
		l.kinds = map[string]string{}
	}
	if kind != "" {
		l.kinds[folder] = kind
	}
	if was, ok := l.pending[folder]; ok && was != change {
		change = piledUp(was, change)
	}
	l.pending[folder] = change
	l.flushLater(ctx)
}

// Wait waits for a gathered batch to be sent.
func (l *Linker) Wait() { l.wg.Wait() }

// Stop sends a gathered batch now (within 10 s) instead of after the
// delay, so a shutdown does not wait the whole delay and the batch is
// never sent after the store is closed. Wait waits for it.
func (l *Linker) Stop() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.stopped = true
	if l.stopRead != nil {
		l.stopRead()
	}
	if l.stopLabel != nil {
		l.stopLabel()
	}
	if l.stopScanLabel != nil {
		l.stopScanLabel()
	}
	if l.stopArtwork != nil {
		l.stopArtwork()
	}
	if l.stopTracks != nil {
		l.stopTracks()
	}
	l.owned.cancel()
	if l.timer == nil || !l.timer.Stop() {
		return // nothing gathered, or the send already started
	}
	go func() {
		defer l.wg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		jobs.Guard("media_servers", func() { l.Flush(ctx) })
	}()
}

// Flush sends the gathered changes to every enabled media server that
// wants them.
func (l *Linker) Flush(ctx context.Context) {
	l.mu.Lock()
	batch, kinds, left := l.pending, l.kinds, l.left
	l.pending, l.kinds, l.left, l.timer = nil, nil, nil, nil
	l.mu.Unlock()
	if len(batch) == 0 && len(left) == 0 {
		return
	}
	ms, err := enabledServers(ctx, l.Store.Read())
	if err != nil {
		log.Printf("media servers: %v", err)
		return
	}
	folders, flatRoots := make([]string, 0, len(batch)), mediafiles.FlatRoots(ctx, l.Store.Read())
	for f := range batch {
		folders = append(folders, f)
	}
	folders = l.lookAtLeft(ctx, folders, batch, left, flatRoots)
	sort.Strings(folders)
	for _, m := range ms {
		var send []Update
		imported := false
		for _, f := range folders {
			ch := batch[f]
			there, wasLeft := left[f]
			if wasLeft {
				if ch = leftChange(m, ch, there); ch == "" {
					continue
				}
			} else if !wants(m, ch) {
				continue
			}
			if isMusicOnly(m) && kinds[f] != "artist" {
				continue // a music server never hears of films or shows
			}
			if isVideoOnly(m) && kinds[f] == "artist" {
				continue // Silo holds no music libraries
			}
			send = append(send, Update{Path: MapPath(m, f), Change: sentChange(ch), Kind: kinds[f], Flat: flatRoots[f], Left: wasLeft})
			imported = imported || batch[f] == Created || batch[f] == importedToo
		}
		if len(send) == 0 {
			continue
		}
		err := l.Tell(ctx, m, send)
		l.record(ctx, m, send, err)
		if err == nil && m.Kind == "plex" && imported {
			l.LabelAfterScan() // new in the Library: label it once Plex has it
		}
	}
}

// Update is one folder to look at again, as the media server sees it.
type Update struct {
	Path   string `json:"path"`
	Change string `json:"change"`
	// Kind is the title kind (empty = movie); Flat: Path is a Library folder root that
	// titles lie in; Left: a title went away from it, and it may be cleared any moment.
	Kind string `json:"-"`
	Flat bool   `json:"-"`
	Left bool   `json:"-"`
}

func (l *Linker) record(ctx context.Context, m domain.MediaServer, sent []Update, sendErr error) {
	now := database.FormatTime(time.Now())
	msg := ""
	if sendErr != nil {
		msg = sendErr.Error()
		markError(ctx, l.Store, m.ID, failLine(sendErr))
	} else {
		markOK(ctx, l.Store, m.ID, now)
	}
	paths := []string{}
	for _, u := range sent {
		if !strings.Contains(u.Path, "://") {
			paths = append(paths, u.Path)
		}
	}
	e := &domain.Event{Kind: domain.EventMediaRefreshed, Summary: fmt.Sprintf("Told %s about %d folders", m.Name, len(sent)),
		Data: map[string]any{"media_server_id": m.ID, "paths": paths, "change": sent[0].Change}, GroupKey: "media_server:" + strconv.FormatInt(m.ID, 10)}
	if sendErr != nil {
		e.Kind, e.Summary = domain.EventMediaFailed, "Could not tell "+m.Name+": "+msg
		e.Data["error"] = msg
		var reply *serverReply
		if errors.As(sendErr, &reply) {
			e.Data["http_status"] = reply.status
			if reply.code != "" {
				e.Data["error_code"] = reply.code
			}
		}
		var scan *siloScanFailure
		if errors.As(sendErr, &scan) {
			e.Data["media_server_kind"] = m.Kind
			e.Data["change"] = scan.change
			if reply != nil && scan.folder != "" {
				e.Data["folder"] = scan.folder
			}
		}
		log.Printf("media servers: %s: %s", m.Name, failLine(sendErr))
	}
	_ = l.Store.AddEvent(context.WithoutCancel(ctx), e)
}

// Tell asks the server to look at each folder again. Plex scans the movie,
// TV or music library that holds the folder, only that folder; with no
// library holding it, every library of the title's type is scanned. Emby gets one media updated
// call with every folder and its change. Silo scans each folder. Jellyfin refreshes the show or album
// at each folder, or the library holding it (see jellyfinRefresh), and gets no path report: it acts on
// one only after a minute, misses new albums, and repeats the work of the refresh.
func (l *Linker) Tell(ctx context.Context, m domain.MediaServer, us []Update) error {
	if len(us) == 0 {
		return nil
	}
	if m.Kind == "kodi" {
		return l.kodiTell(ctx, m, us)
	}
	if isPlugin(m) {
		return l.pluginTell(ctx, m, us)
	}
	if m.Kind == "silo" {
		return l.siloTell(ctx, m, us)
	}
	if m.Kind == "subsonic" {
		// No per-folder scan: one library scan for the whole batch.
		_, err := l.subsonicCall(ctx, m, "startScan")
		return err
	}
	if m.Kind == "plex" {
		secs, err := l.plexSections(ctx, m)
		if err != nil {
			return err
		}
		for _, u := range us {
			matched := false
			for _, s := range secs {
				for _, loc := range s.Locations {
					root := strings.TrimRight(loc.Path, `/\`)
					if u.Path == root || strings.HasPrefix(u.Path, root+"/") || strings.HasPrefix(u.Path, root+`\`) {
						matched = true
						if _, err := l.do(ctx, m, http.MethodGet, "/library/sections/"+url.PathEscape(s.Key)+"/refresh?path="+url.QueryEscape(u.Path), nil); err != nil {
							return err
						}
					}
				}
			}
			if !matched {
				for _, s := range secs {
					if s.Type != plexType(u.Kind) {
						continue
					}
					if _, err := l.do(ctx, m, http.MethodGet, "/library/sections/"+url.PathEscape(s.Key)+"/refresh", nil); err != nil {
						return err
					}
				}
			}
		}
		return nil
	}
	if m.Kind == "jellyfin" {
		return l.jellyfinRefresh(ctx, m, us)
	}
	type upd struct {
		Path       string `json:"Path"`
		UpdateType string `json:"UpdateType"`
	}
	var body struct {
		Updates []upd `json:"Updates"`
	}
	for _, u := range us {
		body.Updates = append(body.Updates, upd{Path: u.Path, UpdateType: u.Change})
	}
	b, _ := json.Marshal(body)
	_, err := l.do(ctx, m, http.MethodPost, "/Library/Media/Updated", b)
	return err
}

// held is a Test line said while calls are held back; it unwraps to
// outbound.ErrSuppressed as well.
type held struct{ error }

func (h *held) Unwrap() []error { return []error{h.error, outbound.ErrSuppressed} }

// Test checks the address and token: Plex must list at least one movie,
// TV or music library; Jellyfin and Emby must answer their system info.
func (l *Linker) Test(ctx context.Context, m domain.MediaServer) (string, error) {
	var res string
	var err error
	if m.Kind == "subsonic" {
		res, err = l.subsonicCall(ctx, m, "ping")
	} else if m.Kind == "kodi" {
		res, err = l.kodiTest(ctx, m)
	} else if m.Kind == "silo" {
		res, err = l.siloTest(ctx, m)
	} else if isPlugin(m) {
		res, err = l.pluginTest(ctx, m)
	} else if m.Kind == "plex" {
		var secs []plexSection
		secs, err = l.plexSections(ctx, m)
		if err == nil && len(secs) == 0 {
			err = errors.New("the server has no movie, TV or music library")
		}
		if err == nil {
			names := []string{}
			for _, s := range secs {
				names = append(names, s.Title)
			}
			res = "Libraries: " + strings.Join(names, ", ")
			// Name it like Jellyfin and Emby do: the server's own name and version.
			if b, e := l.do(ctx, m, http.MethodGet, "/", nil); e == nil {
				var root struct {
					Name    string `xml:"friendlyName,attr"`
					Version string `xml:"version,attr"`
				}
				if outbound.UnmarshalXML(b, &root) == nil && root.Name != "" {
					res = strings.TrimSpace(root.Name + " " + strings.SplitN(root.Version, "-", 2)[0])
				}
			}
		}
	} else {
		var b []byte
		b, err = l.do(ctx, m, http.MethodGet, "/System/Info", nil)
		if err == nil {
			var info struct {
				ServerName string `json:"ServerName"`
				Version    string `json:"Version"`
			}
			if json.Unmarshal(b, &info) != nil || info.Version == "" {
				// Something answers there, but not as Jellyfin or Emby does.
				err = doctor.Mark(doctor.WrongApp, nil)
			}
			res = strings.TrimSpace(info.ServerName + " " + info.Version)
		}
	}
	now := database.FormatTime(time.Now())
	if errors.Is(err, outbound.ErrSuppressed) {
		// Calls are held back after recent failures: say the last known
		// cause in plain words and keep it stored.
		if c := doctor.OfText(m.LastError); c != doctor.Unknown && c != doctor.Folder {
			return res, &held{doctor.Mark(c, nil)}
		}
		return res, &held{doctor.Mark(doctor.Timeout, nil)}
	}
	if c := doctor.Of(err); err != nil && !isPlugin(m) {
		// Only a Test looks at what the name turned into; background calls
		// stay quick.
		if line := doctor.NameLine(c, m.URL, dialer(m)); line != "" {
			err = doctor.Mark(c, errors.New(line))
		}
	}
	if err != nil {
		log.Printf("media servers: %s: test: %v", m.Name, err)
		markError(ctx, l.Store, m.ID, err.Error())
	} else {
		markOK(ctx, l.Store, m.ID, now)
	}
	return res, err
}
