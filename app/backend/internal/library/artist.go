package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// ArtistAddOptions are the choices made when adding an artist. Empty values
// take the music settings: the first music Library folder, its default
// Pick rules (else Standard), kept up to date.
type ArtistAddOptions struct {
	LibraryFolderID int64    `json:"library_folder_id"`
	PickRulesID     int64    `json:"pick_rules_id"`
	KeepUpToDate    *bool    `json:"keep_up_to_date"`
	Albums          string   `json:"albums"`           // all, future, missing, latest, first, none
	NewAlbums       string   `json:"new_albums"`       // all, new, none
	AlbumTypes      []string `json:"album_types"`      // main album kinds included
	SecondaryTypes  []string `json:"secondary_types"`  // extra album kinds included
	ReleaseStatuses []string `json:"release_statuses"` // Pressing statuses that count
	// WhyAdded records why the artist was added (by_hand when empty).
	WhyAdded string `json:"-"`
	// Adopt keeps an artist folder found on disk as the artist's folder.
	Adopt *MusicAdoption `json:"-"`
	// SearchAfter searches all the artist still wants once the MusicBrainz
	// refresh (which fills the tracks) and the folder scan are done.
	SearchAfter bool `json:"-"`
	// NoRefresh leaves out the refresh and the folder scan after it: the caller
	// queues them once it has taken the folder's files over (adoptArtistOne).
	NoRefresh bool `json:"-"`
}

// ArtistAlreadyAddedError says the artist is already in the Library.
type ArtistAlreadyAddedError struct{ TitleID int64 }

// InLibrary is the title already in the Library.
func (e *ArtistAlreadyAddedError) InLibrary() int64 { return e.TitleID }

func (e *ArtistAlreadyAddedError) Error() string {
	return fmt.Sprintf("this artist is already in the Library (Title %d)", e.TitleID)
}

// ArtistMBID reads "mbid:<id>", "musicbrainz:<id>" or a bare MusicBrainz id.
func ArtistMBID(id string) (string, bool) {
	id = strings.TrimSpace(id)
	low := strings.ToLower(id)
	for _, p := range []string{"mbid:", "musicbrainz:"} {
		if strings.HasPrefix(low, p) {
			id = strings.TrimSpace(id[len(p):])
			break
		}
	}
	return strings.ToLower(id), metadata.ValidMBID(id)
}

// ArtistByMBID finds the artist Title with a MusicBrainz id, or the one it
// had before MusicBrainz merged it; 0 when none.
func ArtistByMBID(ctx context.Context, db database.Querier, mbid string) (int64, error) {
	var id int64
	err := db.QueryRowContext(ctx, `SELECT id FROM titles WHERE kind = 'artist' AND state != 'removed'
		AND (json_extract(source_ids, '$.musicbrainz') = ?1 OR `+wasHas("?1")+`)
		ORDER BY json_extract(source_ids, '$.musicbrainz') = ?1 DESC, id LIMIT 1`, mbid).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

// ArtistOnNeverAdd says whether the artist is on the Never-add list.
func ArtistOnNeverAdd(ctx context.Context, db database.Querier, mbid string) (bool, error) {
	var n int
	err := db.QueryRowContext(ctx, "SELECT count(*) FROM never_add WHERE kind = 'artist' AND json_extract(source_ids, '$.musicbrainz') = ?", mbid).Scan(&n)
	return n > 0, err
}

// refuseArtist is the error for an artist that is already in the Library, by
// the id MusicBrainz answers or the one asked for, or on the Never-add list. An
// add asks it before listing the folder, and again inside the write.
func refuseArtist(ctx context.Context, db database.Querier, mbid, asked string) error {
	for _, id := range []string{mbid, asked} {
		if existing, err := ArtistByMBID(ctx, db, id); err != nil {
			return err
		} else if existing != 0 {
			return &ArtistAlreadyAddedError{TitleID: existing}
		}
	}
	if on, err := ArtistOnNeverAdd(ctx, db, mbid); err != nil {
		return err
	} else if on {
		return ErrArtistNeverAdd
	}
	return nil
}

func (s *Service) artists() (metadata.ArtistProvider, error) {
	if s.Artists == nil {
		return nil, ErrNoMusicSource
	}
	return s.Artists, nil
}

// LookupArtists finds artists by name, or one by "mbid:<id>".
func (s *Service) LookupArtists(ctx context.Context, term string) ([]metadata.Artist, error) {
	p, err := s.artists()
	if err != nil {
		return nil, err
	}
	low := strings.ToLower(strings.TrimSpace(term))
	if strings.HasPrefix(low, "mbid:") || strings.HasPrefix(low, "musicbrainz:") || metadata.ValidMBID(low) {
		mbid, ok := ArtistMBID(term)
		if !ok {
			return []metadata.Artist{}, nil
		}
		a, err := p.Artist(ctx, mbid)
		if errors.Is(err, metadata.ErrArtistNotFound) {
			return []metadata.Artist{}, nil
		}
		if err != nil {
			return nil, err
		}
		return []metadata.Artist{a}, nil
	}
	return s.searchArtistsKept(ctx, p, term)
}

// Name search keeps every answer (lookup_cache), so a name asked before is
// answered from disk at once and refreshed behind when old; an unseen name
// waits at most ArtistSearchWait for the outside search, which then keeps
// running in the background and fills the store for the next ask.
const (
	artistSearchPrefix = "artist_search:"
	artistSearchFresh  = 24 * time.Hour
	artistSearchKeep   = 30 * 24 * time.Hour
	artistSearchLimit  = 4
	artistSearchTotal  = 45 * time.Second
)

// ArtistSearchWait is how long a visitor waits for an unseen name.
var ArtistSearchWait = 2 * time.Second

// ErrSearchFilling says an unseen name is still being searched; ask again.
var ErrSearchFilling = errors.New("name search still running")

type keptSearch struct {
	At      time.Time         `json:"at"`
	Artists []metadata.Artist `json:"artists"`
}

type searchFlight struct {
	done chan struct{}
	out  []metadata.Artist
	err  error
}

var artistSearches = struct {
	sync.Mutex
	m     map[string]*searchFlight
	slots chan struct{}
}{m: map[string]*searchFlight{}, slots: make(chan struct{}, artistSearchLimit)}

func (s *Service) searchArtistsKept(ctx context.Context, p metadata.ArtistProvider, term string) ([]metadata.Artist, error) {
	key := artistSearchPrefix + strings.Join(strings.Fields(strings.ToLower(term)), " ")
	now := s.now()
	if s.Store != nil {
		if b, ok, err := (metadata.LookupCache{Store: s.Store}).Get(ctx, key, now); err == nil && ok {
			var k keptSearch
			if json.Unmarshal(b, &k) == nil && k.Artists != nil {
				if now.Sub(k.At) >= artistSearchFresh {
					s.artistSearch(ctx, p, key, term)
				}
				return k.Artists, nil
			}
		}
	}
	f := s.artistSearch(ctx, p, key, term)
	if f == nil {
		return nil, ErrSearchFilling
	}
	t := time.NewTimer(ArtistSearchWait)
	defer t.Stop()
	select {
	case <-f.done:
		return f.out, f.err
	case <-t.C:
		return nil, ErrSearchFilling
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// artistSearch joins or starts the background search of term (nil when
// every slot is busy); a found answer is kept.
func (s *Service) artistSearch(ctx context.Context, p metadata.ArtistProvider, key, term string) *searchFlight {
	artistSearches.Lock()
	defer artistSearches.Unlock()
	if f, ok := artistSearches.m[key]; ok {
		return f
	}
	select {
	case artistSearches.slots <- struct{}{}:
	default:
		return nil
	}
	f := &searchFlight{done: make(chan struct{})}
	artistSearches.m[key] = f
	bg, cancel := context.WithTimeout(context.WithoutCancel(ctx), artistSearchTotal)
	go func() {
		defer cancel()
		f.out, f.err = p.SearchArtists(bg, term)
		if f.err == nil && f.out != nil && s.Store != nil {
			now := s.now()
			if b, err := json.Marshal(keptSearch{At: now, Artists: f.out}); err == nil {
				_ = metadata.LookupCache{Store: s.Store}.Put(bg, key, b, now, now.Add(artistSearchKeep))
			}
		}
		artistSearches.Lock()
		delete(artistSearches.m, key)
		artistSearches.Unlock()
		<-artistSearches.slots
		close(f.done)
	}()
	return f
}

// applyArtist copies looked-up details onto an artist Title.
func applyArtist(t *mediafiles.Title, a metadata.Artist) {
	t.Name, t.SortName = a.Name, SortName(a.Name)
	ids := map[string]string{}
	for k, v := range t.SourceIDs {
		ids[k] = v
	}
	// An old app keeps the id from before a merge, so it is remembered.
	if old := ids["musicbrainz"]; old != "" && old != a.MBID && !slices.Contains(strings.Split(ids["musicbrainz_was"], ","), old) {
		ids["musicbrainz_was"] = strings.TrimPrefix(ids["musicbrainz_was"]+","+old, ",")
	}
	ids["musicbrainz"] = a.MBID
	t.SourceIDs = ids
	str := func(v string) *string {
		if v == "" {
			return nil
		}
		return &v
	}
	t.ArtistType, t.Disambiguation = str(a.Type), str(a.Disambiguation)
	t.Status = "running"
	if a.Status == "ended" {
		t.Status = "ended"
	}
}

// AddArtist adds an artist by MusicBrainz id with its album choice, new
// album choice and album kinds. The artist, a main Version and every album
// are written at once (each album kept up to date or not by the choice);
// a details refresh Job follows that fetches the Pressings and tracks of
// the included albums and makes one Slot per track.
func (s *Service) AddArtist(ctx context.Context, id string, opt ArtistAddOptions, by domain.Actor) (int64, int64, error) {
	mbid, ok := ArtistMBID(id)
	if !ok {
		return 0, 0, ErrBadArtistID
	}
	p, err := s.artists()
	if err != nil {
		return 0, 0, err
	}
	db := s.Store.Read()
	defs, err := ReadMusicDefaults(ctx, db)
	if err != nil {
		return 0, 0, err
	}
	if opt.Albums == "" {
		opt.Albums = defs.AlbumChoice
	}
	if opt.NewAlbums == "" {
		opt.NewAlbums = defs.NewAlbums
	}
	if opt.AlbumTypes == nil {
		opt.AlbumTypes = defs.AlbumTypes
	}
	if opt.SecondaryTypes == nil {
		opt.SecondaryTypes = defs.SecondaryTypes
	}
	if opt.ReleaseStatuses == nil {
		opt.ReleaseStatuses = defs.ReleaseStatuses
	}
	if opt.WhyAdded == "" {
		opt.WhyAdded = "by_hand"
	}
	policy, ok := newAlbumsPolicy(opt.NewAlbums)
	switch {
	case !ValidAlbumChoice(opt.Albums):
		return 0, 0, ErrBadAlbumChoice
	case !ok:
		return 0, 0, ErrBadNewAlbums
	}
	if opt.AlbumTypes, ok = cleanList(opt.AlbumTypes, MainAlbumKinds); !ok {
		return 0, 0, ErrBadAlbumKinds
	}
	if opt.SecondaryTypes, ok = cleanList(opt.SecondaryTypes, ExtraAlbumKinds); !ok {
		return 0, 0, ErrBadExtraKinds
	}
	if opt.ReleaseStatuses, ok = cleanList(opt.ReleaseStatuses, PressingStatuses); !ok {
		return 0, 0, ErrBadStatuses
	}
	switch opt.WhyAdded {
	case "by_hand", "list", "series_follow", "ask", "import", "migration":
	default:
		return 0, 0, ErrUnknownWhyAdded
	}
	keep := opt.KeepUpToDate == nil || *opt.KeepUpToDate

	lf, hands, turn, err := TitleFolder(ctx, s.Store, opt.LibraryFolderID, "music", opt.PickRulesID, s.DownloadFolders(ctx), opt.WhyAdded != "by_hand", by)
	if err != nil {
		return 0, 0, err
	}
	defer DropTurn(turn)
	if h := CheckUse(lf, s.DownloadFolders(ctx)); !hands && !h.Usable() {
		return 0, 0, &FolderError{Health: h}
	}
	a, err := p.Artist(ctx, mbid)
	if err != nil {
		return 0, 0, err
	}
	ns, err := mediafiles.ReadNaming(ctx, db)
	if err != nil {
		return 0, 0, err
	}
	// Listing the Library folder can be slow, so it is done before taking
	// the writer; which folders are taken is still checked inside the write.
	adopts := opt.Adopt != nil && opt.Adopt.FolderName != ""
	var onDisk ArtistFolderList
	if !adopts {
		if err := refuseArtist(ctx, db, a.MBID, mbid); err != nil {
			return 0, 0, err
		}
		onDisk = listForArtist(ctx, lf.Path, mediafiles.ArtistFolder(ns, mediafiles.TrackFacts{Artist: a.Name}), a.Name, [2]string{a.MBID, mbid}, ns.MusicReadTags)
	}
	now := s.now()
	var t mediafiles.Title
	var sync ArtistSync
	err = s.Store.Write(ctx, func(tx *sql.Tx) error {
		if err := refuseArtist(ctx, tx, a.MBID, mbid); err != nil {
			return err
		}
		prID := opt.PickRulesID
		if prID != 0 {
			if err := pickRulesExist(tx, &prID); err != nil {
				return err
			}
			if !musicRulesTx(tx, prID) {
				return ErrNotMusicRules
			}
		}
		if prID == 0 && lf.DefaultPickRules != nil && musicRulesTx(tx, *lf.DefaultPickRules) {
			prID = *lf.DefaultPickRules
		}
		if prID == 0 {
			// A folder whose default is for movies and shows gets the music default.
			if err := tx.QueryRow("SELECT id FROM pick_rules WHERE name = ?", mediafiles.MusicDefaultName).Scan(&prID); err != nil {
				return fmt.Errorf("pick rules: %w", err)
			}
		}
		choice := opt.Albums
		if lf.LookOnly {
			keep = false // look-only: never searched
		}
		t = mediafiles.Title{Kind: "artist", Aliases: []string{}, SourceIDs: map[string]string{"musicbrainz": mbid}, MetadataSource: "musicbrainz", KeepUpToDate: keep,
			NewPartsPolicy: policy, ReleaseGate: GateReleased, MusicTypes: opt.AlbumTypes, MusicSecondary: opt.SecondaryTypes,
			MusicStatuses: opt.ReleaseStatuses, WhyAdded: opt.WhyAdded, Artwork: []string{}, State: "active", GateDriver: "none",
			AlbumChoice: &choice, RefreshedAt: &now, Tags: TagsFromFolder(lf)}
		applyArtist(&t, a)
		var old int64
		if opt.WhyAdded == "import" {
			var err error
			if old, err = deletedArtist(ctx, tx, lf.ID, a.MBID, mbid); err != nil {
				return err
			}
		}
		if old == 0 {
			if _, err := database.Insert(tx, "titles", &t, by); err != nil {
				return err
			}
		}
		v := &mediafiles.Version{TitleID: t.ID, Label: "Main", PickRulesID: prID, LibraryFolderID: lf.ID, KeepUpToDate: keep, IsMain: true}
		if adopts {
			v.FolderName = opt.Adopt.FolderName
		} else {
			// A folder for this artist already on disk under a slightly different
			// name is used as is, so the scan after the add finds its files.
			var err error
			if v.FolderName, err = onDisk.FindForArtist(ctx, tx, lf.ID, &t); err != nil {
				return err
			}
		}
		if old != 0 {
			if err := reviveArtistTx(ctx, tx, old, &t, v, now, by); err != nil {
				return err
			}
		} else if _, err := database.Insert(tx, "versions", v, by); err != nil {
			return err
		}
		var err error
		sync, err = syncAlbumsTx(ctx, tx, t, a, choice, now, by)
		return err
	})
	if err != nil {
		return 0, 0, err
	}
	KeepTurn(ctx, s.Store, turn)
	s.Emit(ctx, &domain.Event{Actor: by, Kind: domain.EventTitleAdded, TitleID: &t.ID, Summary: "Added " + t.Name,
		Data: map[string]any{"why_added": t.WhyAdded, "albums": opt.Albums, "new_albums": opt.NewAlbums, "album_types": opt.AlbumTypes,
			"secondary_types": opt.SecondaryTypes, "release_statuses": opt.ReleaseStatuses, "albums_added": sync.AlbumsAdded},
		GroupKey: GroupKey(t.ID)})
	// The picture Job finds the artist's pictures at once, apart from the
	// MusicBrainz refresh, so the add waits on neither.
	if _, _, err := s.Queue.Enqueue(ctx, KindArtistPictures, &domain.Subject{Type: "title", ID: t.ID}, nil,
		KindArtistPictures+":"+strconv.FormatInt(t.ID, 10), by); err != nil {
		log.Printf("library: queue pictures for artist %d: %v", t.ID, err)
	}
	if opt.NoRefresh {
		return t.ID, 0, nil
	}
	then := []any{KindScanTitle}
	if opt.SearchAfter {
		then = append(then, stepSearchWanted)
	}
	jobID, _, err := s.Queue.Enqueue(ctx, KindRefreshTitle, &domain.Subject{Type: "title", ID: t.ID},
		map[string]any{"then": then, "new": true}, "refresh_title:"+strconv.FormatInt(t.ID, 10), by)
	return t.ID, jobID, err
}

// refreshThenScan queues the refresh of an artist taken over and the scan of
// its folder after it, whatever became of ctx. Files the takeover did not come
// to are recorded and linked by that scan, which needs the refresh's tracks.
// One that waits already is not queued twice, and a refresh without a scan that
// waits does not take its place (the key). Title 0 has none.
func (s *Service) refreshThenScan(ctx context.Context, titleID int64, by domain.Actor) {
	if titleID == 0 {
		return
	}
	if _, _, err := s.Queue.Enqueue(context.WithoutCancel(ctx), KindRefreshTitle, &domain.Subject{Type: "title", ID: titleID},
		map[string]any{"then": []any{KindScanTitle}, "new": true}, "refresh_title:"+strconv.FormatInt(titleID, 10)+":adopted", by); err != nil {
		log.Printf("library: queue the refresh and folder scan of artist %d: %v", titleID, err)
	}
}

// wasHas is SQL true when a title's earlier MusicBrainz ids (kept
// comma-separated, oldest first) hold the id in the parameter p.
func wasHas(p string) string {
	return "instr(',' || coalesce(json_extract(source_ids, '$.musicbrainz_was'), '') || ',', ',' || " + p + " || ',') > 0"
}

// deletedArtist finds the newest deleted copy of an artist whose main
// Version is in the Library folder; 0 when none.
func deletedArtist(ctx context.Context, tx *sql.Tx, folderID int64, mbid, asked string) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `SELECT t.id FROM titles t JOIN versions v ON v.title_id = t.id AND v.is_main = 1
		WHERE t.kind = 'artist' AND t.state = 'removed' AND v.library_folder_id = ?1
		AND (json_extract(t.source_ids, '$.musicbrainz') IN (?2, ?3) OR `+wasHas("?2")+` OR `+wasHas("?3")+`)
		ORDER BY t.id IN (SELECT dup FROM artist_copy_merges), t.id DESC LIMIT 1`, folderID, mbid, asked).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

// reviveArtistTx brings a deleted artist's row back with the choices of this
// add: its albums, tracks and History stay, a Slot whose file is still on
// disk holds it again and the others are wanted.
func reviveArtistTx(ctx context.Context, tx *sql.Tx, id int64, t *mediafiles.Title, v *mediafiles.Version, now time.Time, by domain.Actor) error {
	var was mediafiles.Title
	if err := database.Get(ctx, tx, "titles", id, &was); err != nil {
		return err
	}
	t.Meta, t.Artwork, t.Tags = was.Meta, was.Artwork, was.Tags
	// Its other ids stay, and so does every earlier MusicBrainz id.
	ids := map[string]string{}
	for k, v := range was.SourceIDs {
		ids[k] = v
	}
	olds := strings.Split(was.SourceIDs["musicbrainz_was"], ",")
	for _, id := range append(strings.Split(t.SourceIDs["musicbrainz_was"], ","), was.SourceIDs["musicbrainz"]) {
		if id != "" && id != t.SourceIDs["musicbrainz"] && !slices.Contains(olds, id) {
			olds = append(olds, id)
		}
	}
	for k, v := range t.SourceIDs {
		ids[k] = v
	}
	ids["musicbrainz_was"] = strings.Trim(strings.Join(olds, ","), ",")
	if ids["musicbrainz_was"] == "" {
		delete(ids, "musicbrainz_was")
	}
	t.SourceIDs = ids
	if err := database.Update(tx, "titles", t, by); err != nil {
		return err
	}
	vs, err := database.Select[mediafiles.Version](ctx, tx, "versions", "title_id = ? AND is_main = 1", id)
	if err != nil {
		return err
	}
	main := vs[0]
	main.PickRulesID, main.FolderName, main.KeepUpToDate = v.PickRulesID, v.FolderName, v.KeepUpToDate
	if err := database.Update(tx, "versions", &main, by); err != nil {
		return err
	}
	ts, who := database.FormatTime(now), ActorText(by)
	// The albums start over as at a fresh add: the refresh that follows
	// takes in the ones this add's album kinds want.
	if _, err := tx.Exec(`UPDATE parts SET included = 0, keep_up_to_date = 0, user_included = 0, user_removed = 0, updated_at = ?, updated_by = ?
		WHERE title_id = ? AND kind = 'album'`, ts, who, id); err != nil {
		return err
	}
	if _, err := tx.Exec("UPDATE items SET keep_up_to_date = 0 WHERE title_id = ?", id); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE slots SET state = 'in_library', last_reason = 'its file is still on disk', updated_at = ?, updated_by = ?
		WHERE state = 'removed' AND item_id IN (SELECT id FROM items WHERE title_id = ?)
		AND file_id IN (SELECT id FROM files WHERE state = 'present')`, ts, who, id); err != nil {
		return err
	}
	_, err = tx.Exec(`UPDATE slots SET state = CASE WHEN (SELECT air_date FROM items WHERE items.id = slots.item_id) > ?1 THEN 'not_out_yet' ELSE 'wanted' END,
		file_id = NULL, last_reason = 'the artist was imported again', updated_at = ?1, updated_by = ?2
		WHERE state = 'removed' AND item_id IN (SELECT id FROM items WHERE title_id = ?3)`, ts, who, id)
	return err
}

// artistPicture finds an artist's picture and keeps it as the artist's
// artwork. Nothing found, or the picture source down, changes nothing and
// fails nothing.
func (s *Service) artistPicture(ctx context.Context, t mediafiles.Title, by domain.Actor) {
	mbid := t.SourceIDs["musicbrainz"]
	if s.Artwork == nil || !metadata.ValidMBID(mbid) {
		return
	}
	if name := s.artistPoster(ctx, t.ID, mbid); name != "" {
		s.fillArt(ctx, t, mbid, name, by)
	}
}

// ArtistSync says what one sync of an artist's albums, Pressings and
// tracks did.
type ArtistSync struct {
	AlbumsAdded     int     `json:"albums_added"`
	AlbumsChanged   int     `json:"albums_changed"`
	AlbumsRemoved   int     `json:"albums_removed"`
	AlbumsDropped   int     `json:"albums_dropped"` // kept because a file or download holds them
	PressingsChosen int     `json:"pressings_chosen"`
	TracksAdded     int     `json:"tracks_added"`
	TracksChanged   int     `json:"tracks_changed"`
	TracksRemoved   int     `json:"tracks_removed"`
	TracksDropped   int     `json:"tracks_dropped"`
	Opened          []int64 `json:"gate_opened_slots,omitempty"`
	Closed          []int64 `json:"gate_closed_slots,omitempty"`
}

func (a *ArtistSync) add(b ArtistSync) {
	a.AlbumsAdded += b.AlbumsAdded
	a.AlbumsChanged += b.AlbumsChanged
	a.AlbumsRemoved += b.AlbumsRemoved
	a.AlbumsDropped += b.AlbumsDropped
	a.PressingsChosen += b.PressingsChosen
	a.TracksAdded += b.TracksAdded
	a.TracksChanged += b.TracksChanged
	a.TracksRemoved += b.TracksRemoved
	a.TracksDropped += b.TracksDropped
}

// newAlbumKeep says whether an album a refresh found (or newly included)
// starts kept up to date: the artist's new-album choice decides.
func newAlbumKeep(t mediafiles.Title, release *time.Time) bool {
	if !t.KeepUpToDate {
		return false
	}
	switch t.NewPartsPolicy {
	case "all":
		return true
	case "future_only":
		return release == nil || release.After(t.CreatedAt)
	}
	return false
}

// partHeld reports whether a Slot of the album's tracks holds a File or a
// Download.
func partHeld(tx *sql.Tx, partID int64) (bool, error) {
	var n int
	err := tx.QueryRow("SELECT count(*) FROM slots WHERE item_id IN (SELECT id FROM items WHERE part_id = ?) AND ("+HoldingSlots+")", partID).Scan(&n)
	return n > 0, err
}

// statusOK reports whether an album's stored Pressings allow it: it has
// none yet, or one with a counted status.
func statusOK(tx *sql.Tx, t mediafiles.Title, partID int64) (bool, error) {
	rows, err := tx.Query("SELECT status FROM pressings WHERE part_id = ?", partID)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	any := false
	for rows.Next() {
		var st string
		if err := rows.Scan(&st); err != nil {
			return false, err
		}
		any = true
		if slices.Contains(t.MusicStatuses, st) {
			return true, nil
		}
	}
	return !any, rows.Err()
}
