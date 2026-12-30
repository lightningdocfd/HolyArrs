package requests

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/alerts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

// DefaultPerWeek is each kind's weekly limit when none is set: 10 movies,
// 10 shows and 10 music asks a person.
const DefaultPerWeek = 10

// Settings are the Request settings.
type Settings struct {
	// MoviesPerWeek, ShowsPerWeek and MusicPerWeek are how many asks of
	// each kind a person may make in 7 days, unless their own limit for
	// that kind says otherwise; 0 is no limit. A show ask counts as one
	// whatever its seasons; an artist or album ask as one whatever its
	// albums.
	MoviesPerWeek int `json:"movies_per_week"`
	ShowsPerWeek  int `json:"shows_per_week"`
	MusicPerWeek  int `json:"music_per_week"`
	// LibraryFolderID and PickRulesID are used for approved asks when the
	// approver picks none (0: the add-a-movie defaults).
	LibraryFolderID int64 `json:"library_folder_id"`
	PickRulesID     int64 `json:"pick_rules_id"`
	// SearchOnApprove starts the search as soon as an ask is approved.
	SearchOnApprove bool `json:"search_on_approve"`
	// ShowLibraryFolderID and ShowPickRulesID are used for approved show
	// asks when the approver picks none (0: the add-a-show defaults).
	ShowLibraryFolderID int64 `json:"show_library_folder_id"`
	ShowPickRulesID     int64 `json:"show_pick_rules_id"`
	// MusicLibraryFolderID and MusicPickRulesID are used for approved
	// artist asks when the approver picks none (0: the add-an-artist
	// defaults).
	MusicLibraryFolderID int64 `json:"music_library_folder_id"`
	MusicPickRulesID     int64 `json:"music_pick_rules_id"`
	// FourKLibraryFolderID and FourKPickRulesID are where an approved 4K
	// movie ask's copy goes and how it is picked; ShowFourK... the same for
	// shows. 0: the Pick rules named 4K, and the plain ask folder (then the
	// title's own folder).
	FourKLibraryFolderID     int64 `json:"four_k_library_folder_id"`
	FourKPickRulesID         int64 `json:"four_k_pick_rules_id"`
	ShowFourKLibraryFolderID int64 `json:"show_four_k_library_folder_id"`
	ShowFourKPickRulesID     int64 `json:"show_four_k_pick_rules_id"`
	// AnimeLibraryFolderID is where an approved ask for an anime movie
	// goes, in place of LibraryFolderID; ShowAnime... the same for shows.
	// 0: anime goes where every other ask of its kind goes.
	AnimeLibraryFolderID     int64 `json:"anime_library_folder_id"`
	ShowAnimeLibraryFolderID int64 `json:"show_anime_library_folder_id"`
	// The anime Pick rules, 4K choice (empty, FourKOn or FourKOff),
	// 4K folder and 4K Pick rules of movies and of shows. 0: as other asks.
	AnimePickRulesID              int64  `json:"anime_pick_rules_id"`
	ShowAnimePickRulesID          int64  `json:"show_anime_pick_rules_id"`
	AnimeFourK                    string `json:"anime_four_k"`
	ShowAnimeFourK                string `json:"show_anime_four_k"`
	AnimeFourKLibraryFolderID     int64  `json:"anime_four_k_library_folder_id"`
	ShowAnimeFourKLibraryFolderID int64  `json:"show_anime_four_k_library_folder_id"`
	AnimeFourKPickRulesID         int64  `json:"anime_four_k_pick_rules_id"`
	ShowAnimeFourKPickRulesID     int64  `json:"show_anime_four_k_pick_rules_id"`
	// PlexWatchlists lets people have their Plex watchlist asked for as
	// them (each turns it on for themselves; off by default).
	PlexWatchlists bool `json:"plex_watchlists"`
	// PlexWatchlistsEveryone reads the watchlist of everyone with a Plex
	// sign-in, unless they turned it off themselves.
	PlexWatchlistsEveryone bool `json:"plex_watchlists_everyone"`
	// PlexWatchlistAdd lets people have what they ask for added to their
	// Plex watchlist (each turns it on for themselves; off by default).
	PlexWatchlistAdd bool `json:"plex_watchlist_add"`
	// MediaFavourites lets people have what they asked for marked as their
	// Jellyfin or Emby favourite once it arrives.
	MediaFavourites bool `json:"media_favourites"`
	// PlexFriends also reads the watchlists of people imported from the
	// owner's Plex account, with the owner's Plex link (off by default).
	PlexFriends bool `json:"plex_friends"`
	// OwnerAutoApprove approves the owner's own movie and music asks straight
	// away, their Plex watchlist ones too (on by default).
	OwnerAutoApprove bool `json:"owner_auto_approve"`
	// OwnerAutoApproveShows does the same for the owner's show asks.
	OwnerAutoApproveShows bool `json:"owner_auto_approve_shows"`
	// Qualities are what people can ask for, per kind (qualities.go). The
	// API answers them filled from the settings above; only names and
	// hidden are kept from what is sent.
	Qualities QualityLists `json:"qualities"`
	// PickMany lets people ask for more than one line at once: the main
	// copy and lines kept as their own copy (Standard and 4K). Off by
	// default; each picked line is its own ask.
	PickMany bool `json:"pick_many"`
	// StreamingRegion and StreamingServices are the owner's streaming
	// services (TMDB watch provider ids, their order) and the country
	// they are in. SkipOnServices turns down asks for movies and shows on
	// one of them instead of downloading.
	StreamingRegion   string  `json:"streaming_region"`
	StreamingServices []int64 `json:"streaming_services"`
	SkipOnServices    bool    `json:"skip_on_services"`
}

// PerWeekOf is the default weekly limit for one kind.
func (s Settings) PerWeekOf(kind string) int {
	switch kind {
	case KindShows:
		return s.ShowsPerWeek
	case KindMusic:
		return s.MusicPerWeek
	}
	return s.MoviesPerWeek
}

var settingKeys = []string{"ask_movies_per_week", "ask_library_folder_id", "ask_pick_rules_id", "ask_search_on_approve",
	"ask_show_library_folder_id", "ask_show_pick_rules_id", "ask_shows_per_week", "ask_music_library_folder_id", "ask_music_pick_rules_id", "ask_music_per_week", "ask_plex_watchlists", "ask_plex_watchlists_everyone", "ask_plex_friends",
	"ask_four_k_library_folder_id", "ask_four_k_pick_rules_id", "ask_show_four_k_library_folder_id", "ask_show_four_k_pick_rules_id", "ask_qualities", "ask_owner_auto_approve", "ask_pick_many",
	"ask_streaming_region", "ask_streaming_services", "ask_skip_on_services",
	"ask_anime_library_folder_id", "ask_show_anime_library_folder_id", "ask_plex_watchlist_add", "ask_media_favourites", "ask_owner_auto_approve_shows",
	"ask_anime_pick_rules_id", "ask_show_anime_pick_rules_id", "ask_anime_four_k", "ask_show_anime_four_k",
	"ask_anime_four_k_library_folder_id", "ask_show_anime_four_k_library_folder_id", "ask_anime_four_k_pick_rules_id", "ask_show_anime_four_k_pick_rules_id"}

// ReadSettings reads the Request settings (10 a week of each kind, search
// on approve).
func ReadSettings(ctx context.Context, db database.Lister) (Settings, error) {
	s := Settings{MoviesPerWeek: DefaultPerWeek, ShowsPerWeek: DefaultPerWeek, MusicPerWeek: DefaultPerWeek, SearchOnApprove: true, OwnerAutoApprove: true, OwnerAutoApproveShows: true, Qualities: defaultQualities(), StreamingServices: []int64{}}
	args := make([]any, len(settingKeys))
	for i, k := range settingKeys {
		args[i] = k
	}
	rows, err := db.QueryContext(ctx, readSettingsSQL+strings.Repeat(", ?", len(settingKeys)-1)+")", args...)
	if err != nil {
		return s, err
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return s, err
		}
		n, _ := strconv.ParseInt(v, 10, 64)
		switch k {
		case "ask_movies_per_week", "ask_shows_per_week", "ask_music_per_week":
			if n >= 0 && n <= 1000 && v != "" {
				*map[string]*int{"ask_movies_per_week": &s.MoviesPerWeek, "ask_shows_per_week": &s.ShowsPerWeek, "ask_music_per_week": &s.MusicPerWeek}[k] = int(n)
			}
		case "ask_library_folder_id":
			s.LibraryFolderID = n
		case "ask_pick_rules_id":
			s.PickRulesID = n
		case "ask_search_on_approve":
			s.SearchOnApprove = v != "false"
		case "ask_show_library_folder_id":
			s.ShowLibraryFolderID = n
		case "ask_show_pick_rules_id":
			s.ShowPickRulesID = n
		case "ask_music_library_folder_id":
			s.MusicLibraryFolderID = n
		case "ask_music_pick_rules_id":
			s.MusicPickRulesID = n
		case "ask_plex_watchlists":
			s.PlexWatchlists = v == "true"
		case "ask_plex_watchlist_add":
			s.PlexWatchlistAdd = v == "true"
		case "ask_media_favourites":
			s.MediaFavourites = v == "true"
		case "ask_plex_watchlists_everyone":
			s.PlexWatchlistsEveryone = v == "true"
		case "ask_plex_friends":
			s.PlexFriends = v == "true"
		case "ask_four_k_library_folder_id":
			s.FourKLibraryFolderID = n
		case "ask_four_k_pick_rules_id":
			s.FourKPickRulesID = n
		case "ask_show_four_k_library_folder_id":
			s.ShowFourKLibraryFolderID = n
		case "ask_show_four_k_pick_rules_id":
			s.ShowFourKPickRulesID = n
		case "ask_anime_library_folder_id":
			s.AnimeLibraryFolderID = n
		case "ask_show_anime_library_folder_id":
			s.ShowAnimeLibraryFolderID = n
		case "ask_anime_pick_rules_id":
			s.AnimePickRulesID = n
		case "ask_show_anime_pick_rules_id":
			s.ShowAnimePickRulesID = n
		case "ask_anime_four_k":
			s.AnimeFourK = v
		case "ask_show_anime_four_k":
			s.ShowAnimeFourK = v
		case "ask_anime_four_k_library_folder_id":
			s.AnimeFourKLibraryFolderID = n
		case "ask_show_anime_four_k_library_folder_id":
			s.ShowAnimeFourKLibraryFolderID = n
		case "ask_anime_four_k_pick_rules_id":
			s.AnimeFourKPickRulesID = n
		case "ask_show_anime_four_k_pick_rules_id":
			s.ShowAnimeFourKPickRulesID = n
		case "ask_qualities":
			s.Qualities = parseQualities(v)
		case "ask_owner_auto_approve":
			s.OwnerAutoApprove = v != "false"
		case "ask_owner_auto_approve_shows":
			s.OwnerAutoApproveShows = v != "false"
		case "ask_pick_many":
			s.PickMany = v == "true"
		case "ask_streaming_region":
			s.StreamingRegion = v
		case "ask_streaming_services":
			s.StreamingServices = parseServices(v)
		case "ask_skip_on_services":
			s.SkipOnServices = v == "true"
		}
	}
	return s, rows.Err()
}

// SaveSettings checks and stores the Request settings.
func SaveSettings(ctx context.Context, st *database.Store, s Settings, by domain.Actor) error {
	for _, n := range []int{s.MoviesPerWeek, s.ShowsPerWeek, s.MusicPerWeek} {
		if n < 0 || n > 1000 {
			return ErrPerWeek
		}
	}
	if err := checkStreaming(&s); err != nil {
		return err
	}
	db := st.Read()
	if s.LibraryFolderID != 0 {
		var lf mediafiles.LibraryFolder
		if err := database.Get(ctx, db, "library_folders", s.LibraryFolderID, &lf); errors.Is(err, database.ErrNotFound) {
			return library.ErrNoFolder
		} else if err != nil {
			return err
		}
		if lf.Kind != "movie" {
			return library.ErrNotMovieFolder
		}
	}
	if s.ShowLibraryFolderID != 0 {
		var lf mediafiles.LibraryFolder
		if err := database.Get(ctx, db, "library_folders", s.ShowLibraryFolderID, &lf); errors.Is(err, database.ErrNotFound) {
			return library.ErrNoFolder
		} else if err != nil {
			return err
		}
		if lf.Kind != "show" {
			return library.ErrNotShowFolder
		}
	}
	if s.MusicLibraryFolderID != 0 {
		var lf mediafiles.LibraryFolder
		if err := database.Get(ctx, db, "library_folders", s.MusicLibraryFolderID, &lf); errors.Is(err, database.ErrNotFound) {
			return library.ErrNoFolder
		} else if err != nil {
			return err
		}
		if lf.Kind != "music" {
			return library.ErrNotMusicFolder
		}
	}
	for _, f := range []struct {
		id   int64
		kind string
		bad  error
	}{{s.FourKLibraryFolderID, "movie", library.ErrNotMovieFolder}, {s.ShowFourKLibraryFolderID, "show", library.ErrNotShowFolder},
		{s.AnimeLibraryFolderID, "movie", library.ErrNotMovieFolder}, {s.ShowAnimeLibraryFolderID, "show", library.ErrNotShowFolder},
		{s.AnimeFourKLibraryFolderID, "movie", library.ErrNotMovieFolder}, {s.ShowAnimeFourKLibraryFolderID, "show", library.ErrNotShowFolder}} {
		if f.id == 0 {
			continue
		}
		var lf mediafiles.LibraryFolder
		if err := database.Get(ctx, db, "library_folders", f.id, &lf); errors.Is(err, database.ErrNotFound) {
			return library.ErrNoFolder
		} else if err != nil {
			return err
		}
		if lf.Kind != f.kind {
			return f.bad
		}
	}
	for _, v := range []string{s.AnimeFourK, s.ShowAnimeFourK} {
		if v != "" && v != FourKOn && v != FourKOff {
			return ErrAnimeFourK
		}
	}
	for _, id := range []int64{s.PickRulesID, s.ShowPickRulesID, s.MusicPickRulesID, s.FourKPickRulesID, s.ShowFourKPickRulesID,
		s.AnimePickRulesID, s.ShowAnimePickRulesID, s.AnimeFourKPickRulesID, s.ShowAnimeFourKPickRulesID} {
		if id == 0 {
			continue
		}
		var n int
		if err := db.QueryRowContext(ctx, saveSettingsSQL, id).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return library.ErrNoPickRules
		}
	}
	q, err := checkQualities(s.Qualities)
	if err != nil {
		return err
	}
	for _, kl := range []struct {
		lines []QualityLine
		kind  string
		bad   error
	}{{q.Movie, "movie", library.ErrNotMovieFolder}, {q.Show, "show", library.ErrNotShowFolder}} {
		for _, l := range kl.lines {
			if !ownLine(l.ID) || l.FolderID == 0 {
				continue
			}
			var lf mediafiles.LibraryFolder
			if err := database.Get(ctx, db, "library_folders", l.FolderID, &lf); errors.Is(err, database.ErrNotFound) {
				return library.ErrNoFolder
			} else if err != nil {
				return err
			}
			if lf.Kind != kl.kind {
				return kl.bad
			}
		}
	}
	// A line kept as its own copy is told apart from the main copy and from
	// the other lines kept apart by its folder and Pick rules (copyLine), so
	// no two may share both.
	for _, kl := range []struct {
		lines         []QualityLine
		folder, rules int64
	}{{q.Movie, s.LibraryFolderID, s.PickRulesID}, {q.Show, s.ShowLibraryFolderID, s.ShowPickRulesID}} {
		type place struct{ folder, rules int64 }
		taken := map[place]bool{}
		if kl.rules != 0 {
			taken[place{kl.folder, kl.rules}] = true
		}
		for _, l := range kl.lines {
			if !ownLine(l.ID) || !l.OwnCopy {
				continue
			}
			p := place{kl.folder, l.PickRulesID}
			if l.FolderID != 0 {
				p.folder = l.FolderID
			}
			if taken[p] {
				return ErrQualityOwnPlace
			}
			taken[p] = true
		}
	}
	for _, l := range append(append([]QualityLine{}, q.Movie...), q.Show...) {
		if !ownLine(l.ID) {
			continue
		}
		var n int
		if err := db.QueryRowContext(ctx, saveSettingsSQL, l.PickRulesID).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return library.ErrNoPickRules
		}
	}
	who, _ := json.Marshal(by)
	return st.Write(ctx, func(tx *sql.Tx) error {
		now := database.FormatTime(time.Now())
		vals := []string{strconv.Itoa(s.MoviesPerWeek), strconv.FormatInt(s.LibraryFolderID, 10), strconv.FormatInt(s.PickRulesID, 10), strconv.FormatBool(s.SearchOnApprove),
			strconv.FormatInt(s.ShowLibraryFolderID, 10), strconv.FormatInt(s.ShowPickRulesID, 10), strconv.Itoa(s.ShowsPerWeek),
			strconv.FormatInt(s.MusicLibraryFolderID, 10), strconv.FormatInt(s.MusicPickRulesID, 10), strconv.Itoa(s.MusicPerWeek), strconv.FormatBool(s.PlexWatchlists), strconv.FormatBool(s.PlexWatchlistsEveryone),
			strconv.FormatBool(s.PlexFriends), strconv.FormatInt(s.FourKLibraryFolderID, 10), strconv.FormatInt(s.FourKPickRulesID, 10),
			strconv.FormatInt(s.ShowFourKLibraryFolderID, 10), strconv.FormatInt(s.ShowFourKPickRulesID, 10), storeQualities(q), strconv.FormatBool(s.OwnerAutoApprove), strconv.FormatBool(s.PickMany),
			s.StreamingRegion, storeServices(s.StreamingServices), strconv.FormatBool(s.SkipOnServices),
			strconv.FormatInt(s.AnimeLibraryFolderID, 10), strconv.FormatInt(s.ShowAnimeLibraryFolderID, 10), strconv.FormatBool(s.PlexWatchlistAdd), strconv.FormatBool(s.MediaFavourites), strconv.FormatBool(s.OwnerAutoApproveShows),
			strconv.FormatInt(s.AnimePickRulesID, 10), strconv.FormatInt(s.ShowAnimePickRulesID, 10), s.AnimeFourK, s.ShowAnimeFourK,
			strconv.FormatInt(s.AnimeFourKLibraryFolderID, 10), strconv.FormatInt(s.ShowAnimeFourKLibraryFolderID, 10),
			strconv.FormatInt(s.AnimeFourKPickRulesID, 10), strconv.FormatInt(s.ShowAnimeFourKPickRulesID, 10)}
		for i, k := range settingKeys {
			_, err := tx.Exec(saveSettingsSQL2,
				k, vals[i], now, string(who), now, string(who))
			if err != nil {
				return err
			}
		}
		return nil
	})
}

// PersonLimit is one person's own weekly limit per kind; nil uses that
// kind's default.
type PersonLimit struct {
	Movies *int `json:"movies_per_week"`
	Shows  *int `json:"shows_per_week"`
	Music  *int `json:"music_per_week"`
}

// SetPersonLimit sets one person's own weekly limits, one per kind; nil
// goes back to that kind's default. It replaces the older all-kinds value.
func SetPersonLimit(ctx context.Context, st *database.Store, userID int64, l PersonLimit) error {
	for _, n := range []*int{l.Movies, l.Shows, l.Music} {
		if n != nil && (*n < 0 || *n > 1000) {
			return ErrPerWeek
		}
	}
	return st.Write(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRow(setPersonLimitSQL, userID).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return database.ErrNotFound
		}
		_, err := tx.Exec(setPersonLimitSQL2, userID, l.Movies, l.Shows, l.Music)
		return err
	})
}

// Targets is where Alerts reach a person.
type Targets struct {
	// Email is where emails reach them; left out of a save, the stored one
	// stays, because the owner can type it too.
	Email     *string `json:"email"`
	DiscordID string  `json:"discord_id"`
	// PushoverKey is the person's own Pushover user key; left out of a
	// save, the stored one stays.
	PushoverKey *string `json:"pushover_key"`
	// NewEpisodes: tell this person when new episodes of a show they asked
	// for arrive (on unless turned off).
	NewEpisodes *bool `json:"new_episodes"`
}

// Errors from saving Targets.
var (
	ErrEmail       = accounts.ErrEmail
	ErrDiscordID   = errors.New("a Discord user id is a long number (turn on Developer Mode in Discord, then Copy User ID)")
	ErrPushoverKey = errors.New("a Pushover user key is 30 letters and numbers (on pushover.net, at the top of your dashboard)")
)

// FillEmail saves the email a sign-in provider sent, for a person who has none
// and never took theirs out.
func FillEmail(ctx context.Context, st *database.Store, userID int64, email string) error {
	if !alerts.CheckAddress(email) {
		return nil
	}
	may := true
	if err := st.Read().QueryRowContext(ctx, mayFillEmailSQL, userID).Scan(&may); err != nil && !errors.Is(err, sql.ErrNoRows) || !may {
		return err
	}
	// Somebody is signing in, so it doesn't wait behind an import.
	return st.WriteCore(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(fillEmailSQL, userID, email)
		return err
	})
}

// ReadTargets reads where Alerts reach a person.
func ReadTargets(ctx context.Context, db database.Querier, userID int64) (Targets, error) {
	var t Targets
	on := true
	t.NewEpisodes = &on
	key, email := "", ""
	t.PushoverKey, t.Email = &key, &email
	err := db.QueryRowContext(ctx, readTargetsSQL, userID).Scan(&email, &t.DiscordID, &on, &key)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return t, err
}

// Emails reads the email of everybody who has one, by user.
func Emails(ctx context.Context, db *sql.DB) (map[int64]string, error) {
	rows, err := db.QueryContext(ctx, emailsSQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var id int64
		var email string
		if err := rows.Scan(&id, &email); err != nil {
			return nil, err
		}
		out[id] = email
	}
	return out, rows.Err()
}

// SaveEmail checks and stores a person's email, "" for none, whoever typed
// it. It says whether that changed anything.
func SaveEmail(tx *sql.Tx, userID int64, email string) (bool, error) {
	if email != "" && !alerts.CheckAddress(email) {
		return false, ErrEmail
	}
	var old string
	if err := tx.QueryRow(readEmailSQL, userID).Scan(&old); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	if email == old {
		return false, nil
	}
	_, err := tx.Exec(saveEmailSQL, userID, email)
	return err == nil, err
}

// SaveTargets stores where Alerts reach a person.
func SaveTargets(ctx context.Context, st *database.Store, userID int64, t Targets) error {
	if !alerts.CheckDiscordID(t.DiscordID) {
		return ErrDiscordID
	}
	if t.PushoverKey != nil && !alerts.CheckPushoverKey(*t.PushoverKey) {
		return ErrPushoverKey
	}
	return st.Write(ctx, func(tx *sql.Tx) error {
		if t.Email != nil {
			if _, err := SaveEmail(tx, userID, strings.TrimSpace(*t.Email)); err != nil {
				return err
			}
		}
		_, err := tx.Exec(saveTargetsSQL, userID, t.DiscordID)
		if err == nil && t.NewEpisodes != nil {
			_, err = tx.Exec(saveTargetsSQL2, *t.NewEpisodes, userID)
		}
		if err == nil && t.PushoverKey != nil {
			_, err = tx.Exec(saveTargetsPushoverSQL, strings.TrimSpace(*t.PushoverKey), userID)
		}
		return err
	})
}
