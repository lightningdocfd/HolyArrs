package requests

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediaservers"
)

// StateLabels are the words people see for ask states.
var StateLabels = map[string]string{
	domain.AskAsked: "Waiting for approval", domain.AskApproved: "Approved", domain.AskTurnedDown: "Turned down", domain.AskAvailable: "Ready to watch",
}

// Who names a person.
type Who struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// DisplayName is the person's chosen name, when set (sent for the decider only).
	DisplayName string `json:"display_name,omitempty"`
}

// Asker is someone who asked, and when.
type Asker struct {
	Who
	AskedAt time.Time `json:"asked_at"`
	// FromWatchlist: they asked (or joined) from their Plex watchlist.
	FromWatchlist bool `json:"from_watchlist,omitempty"`
}

// View is an ask as pages show it.
type View struct {
	ID          int64  `json:"id"`
	Kind        string `json:"kind"`
	TMDBID      string `json:"tmdb_id"`
	Ref         string `json:"ref"`     // the id it is added by (tmdb:1399, tvmaze:82)
	Seasons     []int  `json:"seasons"` // asked-for seasons of a show; empty: the whole show
	SeasonWords string `json:"season_words,omitempty"`
	// Episodes are single episodes asked for, by season (seasons not asked whole).
	Episodes []domain.AskEpisodes `json:"episodes"`
	// FutureOnly: the show's future seasons only.
	FutureOnly bool `json:"future_only"`
	// FourK: a movie or show ask for a 4K copy.
	FourK bool `json:"four_k"`
	// Quality is the line of what people can ask for that was picked
	// (standard, 4k; empty for music), and QualityName the owner's name for
	// it now (empty: the built-in name).
	Quality     string `json:"quality"`
	QualityName string `json:"quality_name"`
	// Albums are the albums of an artist asked for; empty: the whole artist.
	Albums []domain.AskAlbum `json:"albums"`
	// ArtistID is an artist ask's MusicBrainz id, for its page and picture.
	ArtistID   string     `json:"artist_id,omitempty"`
	AlbumWords string     `json:"album_words,omitempty"`
	Name       string     `json:"name"`
	Year       *int       `json:"year,omitempty"`
	Poster     string     `json:"poster,omitempty"`
	State      string     `json:"state"`
	StateLabel string     `json:"state_label"`
	TitleID    *int64     `json:"title_id,omitempty"`
	AskedBy    Who        `json:"asked_by"`
	AskedAt    time.Time  `json:"asked_at"`
	People     []Asker    `json:"people"` // everyone who asked, first one first
	DecidedBy  *Who       `json:"decided_by,omitempty"`
	DecidedAt  *time.Time `json:"decided_at,omitempty"`
	// AlsoDeclined are the other people who declined the same thing on
	// earlier asks for it, newest first (the decider of this ask left out).
	// Filled by AddAlsoDeclined, for people who approve only (a list, maybe
	// empty); left out for everyone else.
	AlsoDeclined *[]Who     `json:"also_declined,omitempty"`
	Note         string     `json:"note,omitempty"`
	AutoApproved bool       `json:"auto_approved"`
	AvailableAt  *time.Time `json:"available_at,omitempty"`
	// Step says where an approved ask is now (filled by AddSteps).
	Step *Step `json:"step,omitempty"`
	// Download is how far the ask's own downloads are (people who approve only).
	Download *domain.DownloadProgress `json:"download,omitempty"`
	// Problem says why an approved ask will not reach the Library, when the
	// server knows (the people who asked see it on Requests).
	Problem string `json:"problem,omitempty"`
	// Adding is true for an approved ask with no title yet, decided less than
	// approveAddLimit ago: its title is still being added, so it is not Failed.
	Adding bool `json:"adding,omitempty"`
	// Mine says the person reading asked for it too (set by the API).
	Mine bool `json:"mine"`
	// ViaPlugin is the plugin that made the request for the person.
	ViaPlugin string `json:"via_plugin,omitempty"`
	// LibraryFolderID is the Library folder chosen when asking,
	// used when approved unless the approver picks another.
	LibraryFolderID *int64 `json:"library_folder_id,omitempty"`
	// OwnedOn names the media servers that already hold an open plain ask's
	// title in a library counted as owned, so it need not be approved.
	OwnedOn []string `json:"owned_on,omitempty"`
	// sourceIDs are the ask's ids, for AddAlsoDeclined.
	sourceIDs map[string]string
}

// Views reads asks matching where (SQL on asks a), newest first.
func (s *Service) Views(ctx context.Context, where string, args ...any) ([]View, error) {
	db := s.Store.Reader(ctx)
	as, err := database.Select[domain.Ask](ctx, db, "asks a", where+" ORDER BY CASE a.state WHEN 'asked' THEN 0 ELSE 1 END, a.asked_at DESC, a.id DESC", args...)
	if err != nil {
		return nil, err
	}
	out := []View{}
	names := map[int64]string{}
	userName := func(id int64) string {
		if n, ok := names[id]; ok {
			return n
		}
		var n string
		_ = db.QueryRowContext(ctx, viewsSQL, id).Scan(&n)
		n = webserver.NameFor(ctx, n)
		names[id] = n
		return n
	}
	shown := map[int64]string{}
	displayName := func(id int64) string {
		if n, ok := shown[id]; ok {
			return n
		}
		var n string
		_ = db.QueryRowContext(ctx, viewsSQL2, id).Scan(&n)
		n = strings.TrimSpace(n)
		shown[id] = n
		return n
	}
	set, err := ReadSettings(ctx, db)
	if err != nil {
		return nil, err
	}
	peopleByAsk, err := s.batchPeople(ctx, as)
	if err != nil {
		return nil, err
	}
	titleStates, err := batchApprovedTitleStates(ctx, db, as)
	if err != nil {
		return nil, err
	}
	// Only an open plain ask says which media servers already hold it.
	owned := make([]mediaservers.OwnedTitle, len(as))
	for i, a := range as {
		if (a.State == domain.AskAsked || a.State == domain.AskApproved) && !a.FourK {
			owned[i] = mediaservers.OwnedTitle{Kind: a.Kind, IDs: a.SourceIDs}
		}
	}
	ownedOn, err := mediaservers.OwnedOnEach(ctx, db, owned)
	if err != nil {
		return nil, err
	}
	for i, a := range as {
		v := View{ID: a.ID, Kind: a.Kind, TMDBID: a.TMDBID, Ref: a.Ref, Seasons: a.Seasons, FutureOnly: a.FutureOnly, FourK: a.FourK, Quality: a.Quality, Name: a.Name, Year: a.Year, Poster: a.Poster, State: a.State, StateLabel: StateLabels[a.State],
			TitleID: a.TitleID, AskedBy: Who{ID: a.AskedBy, Name: userName(a.AskedBy)}, AskedAt: a.AskedAt, DecidedAt: a.DecidedAt, Note: a.Note,
			AutoApproved: a.AutoApproved, AvailableAt: a.AvailableAt, People: []Asker{}, sourceIDs: a.SourceIDs}
		if a.ViaPlugin != nil {
			v.ViaPlugin = *a.ViaPlugin
		}
		v.LibraryFolderID = a.LibraryFolderID
		if v.Seasons == nil {
			v.Seasons = []int{}
		}
		v.Episodes = a.Episodes
		if v.Episodes == nil {
			v.Episodes = []domain.AskEpisodes{}
		}
		if a.Kind == "show" {
			v.SeasonWords = askSeasonWords(a)
		}
		if a.Quality != "" {
			if l, ok := lineByID(set.Qualities.of(a.Kind), a.Quality); ok {
				v.QualityName = l.Name
			} else {
				v.QualityName = a.QualityName
			}
		}
		v.Albums = a.Albums
		if v.Albums == nil {
			v.Albums = []domain.AskAlbum{}
		}
		if a.Kind == "artist" {
			v.AlbumWords = albumWords(a.Albums)
			v.ArtistID = a.SourceIDs["musicbrainz"]
			if v.ArtistID == "" {
				v.ArtistID = strings.TrimPrefix(a.Ref, "mbid:")
			}
			if v.Poster == "" && v.ArtistID != "" {
				v.Poster = "/api/v1/music-trending/art/artist/" + v.ArtistID
			}
			if a.State == domain.AskAvailable {
				v.StateLabel = "Ready to listen"
			}
		}
		v.OwnedOn = ownedOn[i]
		// An approved ask whose title was deleted from the Library since will not arrive.
		if a.State == domain.AskApproved && a.TitleID != nil {
			if titleStates[*a.TitleID] == "removed" {
				v.Problem = "It was deleted from the Library after it was approved."
			}
		}
		if a.State == domain.AskApproved && a.TitleID == nil && a.DecidedAt != nil && s.now().Sub(*a.DecidedAt) < approveAddLimit {
			v.Adding = true
		}
		if a.DecidedBy != nil {
			v.DecidedBy = &Who{ID: *a.DecidedBy, Name: userName(*a.DecidedBy), DisplayName: displayName(*a.DecidedBy)}
		}
		if ps := peopleByAsk[a.ID]; len(ps) > 0 {
			v.People = append(v.People, ps...)
		}
		out = append(out, v)
	}
	return out, nil
}

func (s *Service) batchPeople(ctx context.Context, as []domain.Ask) (map[int64][]Asker, error) {
	out := make(map[int64][]Asker, len(as))
	if len(as) == 0 {
		return out, nil
	}
	ids := make([]int64, len(as))
	for i, a := range as {
		ids[i] = a.ID
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows, err := s.Store.Reader(ctx).QueryContext(ctx, viewsPeopleBatchSQL, string(raw))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var askID, uid int64
		var name, at string
		var fromWatchlist bool
		if err := rows.Scan(&askID, &uid, &name, &at, &fromWatchlist); err != nil {
			return nil, err
		}
		askedAt, _ := time.Parse(database.TimeLayout, at)
		out[askID] = append(out[askID], Asker{Who{ID: uid, Name: name}, askedAt, fromWatchlist})
	}
	return out, rows.Err()
}

func batchApprovedTitleStates(ctx context.Context, db database.Lister, as []domain.Ask) (map[int64]string, error) {
	seen := make(map[int64]struct{})
	var ids []int64
	for _, a := range as {
		if a.State != domain.AskApproved || a.TitleID == nil {
			continue
		}
		if _, ok := seen[*a.TitleID]; ok {
			continue
		}
		seen[*a.TitleID] = struct{}{}
		ids = append(ids, *a.TitleID)
	}
	out := make(map[int64]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, viewsTitleStatesBatchSQL, string(raw))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var st string
		if err := rows.Scan(&id, &st); err != nil {
			return nil, err
		}
		out[id] = st
	}
	return out, rows.Err()
}

type declinedAsk struct {
	id        int64
	decidedBy int64
}

type movieDeclineKey struct {
	kind   string
	tmdbID string
	fourK  bool
}

var showDeclineKeys = []string{"tmdb", "tvdb", "tvmaze", "imdb"}

// AddAlsoDeclined fills each view's AlsoDeclined (always a list, maybe
// empty). It names who turned down other people's asks, so it is for
// people who approve only; members see who decided their own ask.
func (s *Service) AddAlsoDeclined(ctx context.Context, vs []View) {
	if len(vs) == 0 {
		return
	}
	setEmpty := func() {
		for i := range vs {
			list := []Who{}
			vs[i].AlsoDeclined = &list
		}
	}
	db := s.Store.Read()
	rows, err := db.QueryContext(ctx, turnedDownAsksSQL)
	if err != nil {
		setEmpty()
		return
	}
	var declined []declinedAsk
	byArtist := map[string][]int{}
	byShow := map[string][]int{}
	byMovie := map[movieDeclineKey][]int{}
	for rows.Next() {
		var id, decidedBy int64
		var kind, tmdbID, srcRaw string
		var fourK bool
		if err := rows.Scan(&id, &kind, &tmdbID, &fourK, &srcRaw, &decidedBy); err != nil {
			_ = rows.Close()
			setEmpty()
			return
		}
		ord := len(declined)
		declined = append(declined, declinedAsk{id: id, decidedBy: decidedBy})
		switch kind {
		case "artist":
			var src map[string]string
			if json.Unmarshal([]byte(srcRaw), &src) == nil {
				if mb := src["musicbrainz"]; mb != "" {
					byArtist[mb] = append(byArtist[mb], ord)
				}
			}
		case "show":
			var src map[string]string
			if json.Unmarshal([]byte(srcRaw), &src) == nil {
				for _, k := range showDeclineKeys {
					if v := src[k]; v != "" {
						byShow[k+"\x00"+v] = append(byShow[k+"\x00"+v], ord)
					}
				}
			}
		default:
			if tmdbID != "" {
				key := movieDeclineKey{kind: kind, tmdbID: tmdbID, fourK: fourK}
				byMovie[key] = append(byMovie[key], ord)
			}
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		setEmpty()
		return
	}
	_ = rows.Close()
	if len(declined) == 0 {
		setEmpty()
		return
	}

	shown := map[int64]Who{}
	who := func(id int64) Who {
		if w, ok := shown[id]; ok {
			return w
		}
		w := Who{ID: id}
		_ = db.QueryRowContext(ctx, addAlsoDeclinedSQL, id).Scan(&w.Name)
		_ = db.QueryRowContext(ctx, addAlsoDeclinedSQL2, id).Scan(&w.DisplayName)
		w.Name, w.DisplayName = webserver.NameFor(ctx, w.Name), strings.TrimSpace(w.DisplayName)
		shown[id] = w
		return w
	}

	for i := range vs {
		v := &vs[i]
		var ords []int
		switch v.Kind {
		case "artist":
			if mb := v.sourceIDs["musicbrainz"]; mb != "" {
				ords = byArtist[mb]
			}
		case "show":
			for _, k := range showDeclineKeys {
				if val := v.sourceIDs[k]; val != "" {
					ords = append(ords, byShow[k+"\x00"+val]...)
				}
			}
			slices.Sort(ords)
			ords = slices.Compact(ords)
		default:
			if v.TMDBID != "" {
				ords = byMovie[movieDeclineKey{kind: v.Kind, tmdbID: v.TMDBID, fourK: v.FourK}]
			}
		}
		list := []Who{}
		if len(ords) > 0 {
			seen := map[int64]bool{}
			if v.DecidedBy != nil && v.State == domain.AskTurnedDown {
				seen[v.DecidedBy.ID] = true
			}
			for _, ord := range ords {
				d := declined[ord]
				if d.id == v.ID || seen[d.decidedBy] {
					continue
				}
				seen[d.decidedBy] = true
				list = append(list, who(d.decidedBy))
			}
		}
		v.AlsoDeclined = &list
	}
}

// Message is an in-app message for one person.
type Message struct {
	ID        int64      `json:"id"`
	CreatedAt time.Time  `json:"created_at"`
	Kind      string     `json:"kind"` // approved, turned_down, ready, fixed (a report)
	Text      string     `json:"text"`
	AskID     *int64     `json:"ask_id,omitempty"`
	TitleID   *int64     `json:"title_id,omitempty"`
	ReadAt    *time.Time `json:"read_at,omitempty"`
	ReportID  *int64     `json:"report_id,omitempty"`
}

// Messages reads a person's newest messages and how many are unread.
func Messages(ctx context.Context, db *sql.DB, userID int64, limit int) ([]Message, int, error) {
	out := []Message{}
	var unread int
	if err := db.QueryRowContext(ctx, messagesSQL, userID).Scan(&unread); err != nil {
		return out, 0, err
	}
	rows, err := db.QueryContext(ctx, messagesSQL2, userID, limit)
	if err != nil {
		return out, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var m Message
		var at string
		var read sql.NullString
		if err := rows.Scan(&m.ID, &at, &m.Kind, &m.Text, &m.AskID, &m.TitleID, &read, &m.ReportID); err != nil {
			return out, 0, err
		}
		m.CreatedAt, _ = time.Parse(database.TimeLayout, at)
		if read.Valid {
			t, _ := time.Parse(database.TimeLayout, read.String)
			m.ReadAt = &t
		}
		out = append(out, m)
	}
	return out, unread, rows.Err()
}

// MarkRead marks all of a person's messages as read.
func MarkRead(ctx context.Context, st *database.Store, userID int64) error {
	return st.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(markReadSQL, database.FormatTime(time.Now()), userID)
		return err
	})
}

// MarkTheseRead marks the named messages read. Ids of someone else's messages
// change nothing.
func MarkTheseRead(ctx context.Context, st *database.Store, userID int64, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	list, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	return st.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(markTheseReadSQL, database.FormatTime(time.Now()), userID, string(list))
		return err
	})
}
