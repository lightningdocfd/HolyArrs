package downloads

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

func (a *Web) Routes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/downloaders", a.listDownloaders)
	m.HandleFunc("POST /api/v1/downloaders", a.addDownloader)
	m.HandleFunc("PUT /api/v1/downloaders/{id}", a.editDownloader)
	m.HandleFunc("DELETE /api/v1/downloaders/{id}", a.deleteDownloader)
	m.HandleFunc("POST /api/v1/downloaders/{id}/test", a.TestDownloader)
	m.HandleFunc("POST /api/v1/downloaders/{id}/category", a.makeCategory)
	m.HandleFunc("GET /api/v1/downloaders/{id}/categories", a.clientCategories)
	m.HandleFunc("POST /api/v1/downloaders/{id}/pause", a.pauseDownloader)
	m.HandleFunc("POST /api/v1/downloaders/{id}/resume", a.resumeDownloader)
	m.HandleFunc("GET /api/v1/downloaders/{id}/attempts", a.listDownloaderAttempts)
	m.HandleFunc("POST /api/v1/downloaders/{id}/attempts/{attemptID}/abandon", a.abandonDownloaderAttempt)
	m.HandleFunc("POST /api/v1/downloads/{id}/mark-failed", a.markFailed)
	m.HandleFunc("GET /api/v1/release-files/{id}", a.releaseFiles)
	m.HandleFunc("GET /api/v1/settings/downloaders", a.getDownloaderSettings)
	m.HandleFunc("PUT /api/v1/settings/downloaders", a.putDownloaderSettings)
	a.downloadsRoutes(m)
}

// DownloaderView is a Downloader as the API shows it: the key or password
// is masked, never sent.
type DownloaderView struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Protocol string `json:"protocol"`
	URL      string `json:"url"`
	Username string `json:"username"`
	Secret   string `json:"secret"`
	Category string `json:"category"`
	// Category for one kind of title; empty uses Category.
	CategoryMovies string           `json:"category_movies"`
	CategoryShows  string           `json:"category_shows"`
	CategoryMusic  string           `json:"category_music"`
	Priority       int              `json:"priority"`
	PathMap        []domain.PathMap `json:"path_map"`
	AllowLocal     bool             `json:"allow_local_network"`
	// Writable is "HolyArrs can change this Downloader"; WritableLocked
	// says HOLYARRS_READONLY_DOWNLOADERS keeps it read only whatever the switch.
	Writable       bool `json:"writable"`
	WritableLocked bool `json:"writable_locked"`
	// ClearFinished: a Usenet or plugin job and its files leave the client once imported.
	ClearFinished bool `json:"clear_finished"`
	// AfterSeeding: a torrent leaves the client once imported and seeded.
	AfterSeeding SeedingChoice `json:"after_seeding"`
	// CategoryAfterImport: a torrent moves here once imported (qBittorrent).
	CategoryAfterImport       string `json:"category_after_import"`
	AfterImportPerType        bool   `json:"after_import_per_type"`
	CategoryAfterImportMovies string `json:"category_after_import_movies"`
	CategoryAfterImportShows  string `json:"category_after_import_shows"`
	CategoryAfterImportMusic  string `json:"category_after_import_music"`
	// CategoryAfterReplace: a torrent moves here once its files were replaced.
	CategoryAfterReplace string `json:"category_after_replace"`
	// OwnOnly: other apps' items are hidden and cannot be changed.
	OwnOnly   bool       `json:"own_only"`
	Tags      []string   `json:"tags"`
	Health    HealthView `json:"health"`
	CheckedAt *time.Time `json:"checked_at,omitempty"`
	Active    int        `json:"active_downloads"`
	// Plugin: the plugin that serves it in place of the built-in code.
	Plugin string `json:"plugin,omitempty"`
}

func downloaderView(d domain.Downloader, active int) DownloaderView {
	v := DownloaderView{ID: d.ID, Name: d.Name, Kind: d.Adapter, Protocol: d.Protocol, URL: d.URL, Username: d.Username, Category: d.Category,
		CategoryMovies: d.CategoryMovies, CategoryShows: d.CategoryShows, CategoryMusic: d.CategoryMusic,
		Priority: d.Priority, PathMap: d.PathMap, AllowLocal: d.AllowLocal, Health: HealthOf(d, time.Now()), CheckedAt: d.CheckedAt, Active: active,
		Writable: d.Writable, WritableLocked: ReadOnlyByEnv(d), ClearFinished: d.ClearFinished, Tags: d.Tags,
		AfterSeeding: seedingView(d), CategoryAfterImport: d.CategoryAfterImport, OwnOnly: d.OwnOnly, AfterImportPerType: d.AfterImportPerType, CategoryAfterImportMovies: d.CategoryAfterImportMovies, CategoryAfterImportShows: d.CategoryAfterImportShows, CategoryAfterImportMusic: d.CategoryAfterImportMusic, CategoryAfterReplace: d.CategoryAfterReplace, Plugin: d.Plugin}
	if v.Tags == nil {
		v.Tags = []string{}
	}
	if v.PathMap == nil {
		v.PathMap = []domain.PathMap{}
	}
	if d.SecretRef != nil {
		v.Secret = secrets.Masked
	}
	return v
}

func (a *Web) Manager() *Manager {
	if a.Downloads == nil {
		m := &Manager{Store: a.Store}
		if a.Live != nil {
			m.Live = a.Live
		}
		if a.Secrets != nil {
			m.FromVault = a.Secrets.Get
		}
		a.Downloads = m
	}
	return a.Downloads
}

func (a *Web) listDownloaders(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	db := a.Store.Read()
	dls, err := database.Select[domain.Downloader](ctx, db, "downloaders", "removed = 0 ORDER BY priority, name")
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	counts := map[int64]int{}
	rows, err := db.QueryContext(ctx, "SELECT downloader_id, count(*) FROM downloads WHERE state IN ('sent', 'queued', 'downloading', 'stalled', 'paused') GROUP BY downloader_id")
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	for rows.Next() {
		var id int64
		var n int
		if rows.Scan(&id, &n) == nil {
			counts[id] = n
		}
	}
	rows.Close()
	stalled, _, _ := a.Manager().StalledDownloaders(ctx, time.Now()) // no answer leaves the health as it is
	out := []DownloaderView{}
	for _, d := range dls {
		d.CheckedAt = a.Manager().lastChecked(d)
		v := downloaderView(d, counts[d.ID])
		v.Health = StalledHealth(v.Health, stalled[d.ID])
		out = append(out, v)
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"downloaders": out})
}

const downloaderHelp = `send name, kind (qbittorrent, transmission, deluge, rtorrent, aria2, sabnzbd, nzbget, or a HolyArrs Built-in kind holyarrs-torrent, holyarrs-usenet, holyarrs-soulseek, holyarrs-direct), url, and if needed secret (an API key, password or HolyArrs engine token; qBittorrent takes its API key with no username, or a username and password; aria2 takes its RPC secret and no username), category, priority (1 to 50), path_map [{theirs, ours}], allow_local_network, writable, clear_finished`

func downloaderError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrUncertain):
		webserver.Fail(w, http.StatusConflict, ErrUncertain.Error())
	case errors.Is(err, ErrAttemptStopped):
		webserver.Fail(w, http.StatusConflict, ErrAttemptStopped.Error())
	case errors.Is(err, ErrPendingAttempt):
		webserver.Fail(w, http.StatusConflict, ErrPendingAttempt.Error())
	case errors.Is(err, ErrNameUsed), errors.Is(err, ErrKeyAgain), errors.Is(err, ErrTypeKey), errors.Is(err, ErrPluginKey), errors.Is(err, ErrBusy):
		webserver.Fail(w, http.StatusConflict, err.Error())
	case errors.Is(err, ErrNoVault):
		webserver.Fail(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, database.ErrNotFound), errors.Is(err, sql.ErrNoRows):
		webserver.Fail(w, http.StatusNotFound, "no such Downloader")
	case errors.Is(err, ErrName), errors.Is(err, ErrAdapter), errors.Is(err, ErrURL), errors.Is(err, ErrCategory), errors.Is(err, ErrDelugeLabel), errors.Is(err, ErrAria2Folder), errors.Is(err, ErrSeedGoal), errors.Is(err, ErrSeedTorrent),
		errors.Is(err, ErrPriority), errors.Is(err, ErrPathMap), errors.Is(err, ErrUsername), errors.Is(err, ErrKeyNeed),
		errors.Is(err, ErrQbitKey), errors.Is(err, ErrQbitPass), errors.Is(err, ErrBuiltInKey), errors.Is(err, ErrAfterImportCategory), errors.Is(err, ErrAfterImportSame), errors.Is(err, ErrPluginServe), errors.Is(err, ErrPluginHost):
		webserver.Fail(w, http.StatusBadRequest, err.Error())
	default:
		webserver.Internal(w, "api", err)
	}
}

func readDownloader(w http.ResponseWriter, r *http.Request) (Input, bool) {
	var in Input
	if !webserver.Decode(w, r, &in, downloaderHelp) {
		return in, false
	}
	if in.Secret == secrets.Masked {
		in.Secret = ""
	}
	return in, true
}

// keepPluginHeld drops the plugin field while the downloader_plugins switch
// is off, so a hidden feature cannot be set through the API. Clearing it still
// works, so a name saved while the switch was on can go. A password typed now
// clears it: it was typed for HolyArrs, not for that plugin. So does an address
// no plugin may reach.
func (a *Web) keepPluginHeld(in *Input) {
	if a.Manager().PluginServe != nil {
		return
	}
	if in.Secret != "" && in.Secret != secrets.Masked || in.URL != "" && !pluginReaches(in.URL) {
		in.Plugin = new(string)
	} else if in.Plugin != nil && strings.TrimSpace(*in.Plugin) != "" {
		in.Plugin = nil
	}
}

func idIn(w http.ResponseWriter, r *http.Request, what string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		webserver.Fail(w, http.StatusNotFound, "no such "+what)
		return 0, false
	}
	return id, true
}

func (a *Web) publishDownloader(d domain.Downloader) {
	if a.Live != nil {
		a.Live.Publish("downloader", map[string]any{"id": d.ID, "health": HealthOf(d, time.Now())})
	}
}

func (a *Web) addDownloader(w http.ResponseWriter, r *http.Request) {
	if !webserver.RequireStrong(w, r) {
		return
	}
	in, ok := readDownloader(w, r)
	if !ok {
		return
	}
	a.keepPluginHeld(&in)
	d, err := Add(r.Context(), a.Store, a.Secrets, in, actor(r))
	if err != nil {
		downloaderError(w, err)
		return
	}
	d, _ = a.Manager().LearnSaveRoot(r.Context(), d, actor(r))
	d = a.settleCategories(r, d, true)
	a.publishDownloader(d)
	webserver.WriteJSON(w, http.StatusCreated, downloaderView(d, 0))
}

func (a *Web) editDownloader(w http.ResponseWriter, r *http.Request) {
	if !webserver.RequireStrong(w, r) {
		return
	}
	id, ok := idIn(w, r, "Downloader")
	if !ok {
		return
	}
	in, ok := readDownloader(w, r)
	if !ok {
		return
	}
	a.keepPluginHeld(&in)
	// A Downloader that had no path pair gets its save root; pairs the owner
	// removes in this edit stay removed.
	var before domain.Downloader
	_ = database.Get(r.Context(), a.Store.Read(), "downloaders", id, &before)
	d, err := Change(r.Context(), a.Store, a.Secrets, id, in, actor(r))
	if err != nil {
		downloaderError(w, err)
		return
	}
	a.Manager().Forget(id)
	if len(before.PathMap) == 0 {
		d, _ = a.Manager().LearnSaveRoot(r.Context(), d, actor(r))
	}
	if len(d.PathMap) > 0 && !slices.Equal(before.PathMap, d.PathMap) {
		a.Manager().importUnreadAgain(r.Context(), id, actor(r))
	}
	// A kind the edit left out may take the client's fitting category.
	d = a.settleCategories(r, d, in.CategoryMovies == nil && in.CategoryShows == nil && in.CategoryMusic == nil)
	a.publishDownloader(d)
	webserver.WriteJSON(w, http.StatusOK, downloaderView(d, 0))
}

func (a *Web) deleteDownloader(w http.ResponseWriter, r *http.Request) {
	if !webserver.RequireStrong(w, r) {
		return
	}
	id, ok := idIn(w, r, "Downloader")
	if !ok {
		return
	}
	if err := Remove(r.Context(), a.Store, id, actor(r)); err != nil {
		downloaderError(w, err)
		return
	}
	a.Manager().Forget(id)
	a.forgetTorrents(r.Context(), id, nil)
	w.WriteHeader(http.StatusNoContent)
}

func (a *Web) setDownloaderPaused(w http.ResponseWriter, r *http.Request, paused bool) {
	id, ok := idIn(w, r, "Downloader")
	if !ok {
		return
	}
	d, err := SetPaused(r.Context(), a.Store, id, paused, actor(r))
	if err != nil {
		downloaderError(w, err)
		return
	}
	a.publishDownloader(d)
	webserver.WriteJSON(w, http.StatusOK, downloaderView(d, 0))
}

func (a *Web) pauseDownloader(w http.ResponseWriter, r *http.Request) {
	a.setDownloaderPaused(w, r, true)
}
func (a *Web) resumeDownloader(w http.ResponseWriter, r *http.Request) {
	a.setDownloaderPaused(w, r, false)
}

func (a *Web) markFailed(w http.ResponseWriter, r *http.Request) {
	id, ok := idIn(w, r, "download")
	if !ok {
		return
	}
	who := ""
	if p, ok := webserver.From(r.Context()); ok {
		who = p.Name
	}
	err := a.Manager().MarkFailed(r.Context(), id, actor(r), who)
	switch {
	case errors.Is(err, database.ErrNotFound), errors.Is(err, sql.ErrNoRows):
		webserver.Fail(w, http.StatusNotFound, "no such download")
	case errors.Is(err, ErrNotActive):
		webserver.Fail(w, http.StatusConflict, err.Error())
	case err != nil:
		webserver.Internal(w, "api", err)
	default:
		var d domain.Download
		_ = database.Get(r.Context(), a.Store.Read(), "downloads", id, &d)
		webserver.WriteJSON(w, http.StatusOK, DownloadViewOf(d))
	}
}

// DownloaderSettings are the choices on Settings > Downloaders.
type DownloaderSettings struct {
	Space             *SpaceSettings `json:"unpack_space,omitempty"`
	StalledAfterHours float64        `json:"stalled_after_hours"`
	StalledActHours   float64        `json:"stalled_act_hours"`
	RemoveFailed      bool           `json:"remove_failed"`
	// FailDangerous is always on: a download that holds programs or fakes always
	// fails. Kept so older clients still read it; a saved value is ignored.
	FailDangerous   bool `json:"fail_dangerous"`
	ReplaceVanished bool `json:"replace_vanished"`
	// RemoveStalled off keeps stalled and dead torrents seeding in the
	// Downloader; left out of a save, it stays as it is.
	RemoveStalled      *bool   `json:"remove_stalled,omitempty"`
	GrabSpacingSeconds float64 `json:"grab_spacing_seconds"`
	TryNextDownloader  bool    `json:"try_next_downloader"`
	// The Remove dialog starts from these (stage 4.1.1).
	RemoveDeleteFiles bool `json:"remove_delete_files"`
	RemoveTurnDown    bool `json:"remove_turn_down"`
	RemoveSearchAgain bool `json:"remove_search_again"`
	// RemoveInClient is the dialog's start for the Downloader: "remove",
	// or "leave". RemoveRelease is its start for the Release:
	// "search" (turn down and search again), "block" or "keep". Read from the
	// three old keys until first saved.
	RemoveInClient string `json:"remove_in_client"`
	RemoveRelease  string `json:"remove_release"`
	// PreferKind ("usenet", "torrent" or "either") and WaitOtherMinutes are
	// the simple wait rule; left out of a save, each stays as it is.
	PreferKind       *string `json:"prefer_kind,omitempty"`
	WaitOtherMinutes *int    `json:"wait_other_minutes,omitempty"`
	// Sync is downloads.sync: always "on" now (the background
	// reader always runs); a saved value is ignored. SABOutside is
	// downloads.sab_outside; left out of a save, it stays as it is.
	Sync       *string `json:"downloads_sync,omitempty"`
	SABOutside *bool   `json:"downloads_sab_outside,omitempty"`
	// AutoAdd is downloads_auto_add: a sure match of an outside item whose
	// title is not in the Library adds it (no search). Off by default.
	AutoAdd *bool `json:"downloads_auto_add,omitempty"`
	// AutoImport is downloads_auto_import: a finished, matched outside torrent
	// in a HolyArrs category is imported. Off by default.
	AutoImport *bool `json:"downloads_auto_import,omitempty"`
	// PackEpisodes is pack_episodes: a torrent of several episodes fetches them
	// in order and each imports as its file finishes. Off by default; left out
	// of a save, it stays as it is.
	PackEpisodes *bool `json:"pack_episodes,omitempty"`
	// The dead or crawling torrent rule, 0 for off (the default). Left out of
	// a save, each stays as it is.
	DeadMetadataMinutes *float64 `json:"dead_metadata_minutes,omitempty"`
	CrawlKBps           *float64 `json:"crawl_kbps,omitempty"`
	CrawlHours          *float64 `json:"crawl_hours,omitempty"`
	// FailedNothingPasses: "ask" (default) or "wait" when a failed download
	// leaves nothing else that passes. Left out of a save, it stays as it is.
	FailedNothingPasses *string `json:"failed_nothing_passes,omitempty"`
	// AutoDownloads off stops HolyArrs choosing any Release on its own. On by
	// default; left out of a save, it stays as it is.
	AutoDownloads *bool `json:"auto_downloads,omitempty"`
}

func (a *Web) readDownloaderSettings(ctx context.Context) (DownloaderSettings, error) {
	st := DownloaderSettings{StalledAfterHours: 6, StalledActHours: 24, RemoveFailed: true, FailDangerous: true, ReplaceVanished: true, GrabSpacingSeconds: 2, TryNextDownloader: true,
		RemoveDeleteFiles: true, RemoveSearchAgain: true}
	if spaceFeature() {
		cfg, err := spaceSettings(ctx, a.Store.Read())
		if err != nil {
			return st, err
		}
		clients, err := a.Manager().Downloaders(ctx)
		if err != nil {
			return st, err
		}
		for _, d := range clients {
			if _, ok := cfg.Paths[d.ID]; !ok {
				p := SpacePaths{}
				if len(d.PathMap) == 1 {
					p.Download = d.PathMap[0].Ours
				}
				cfg.Paths[d.ID] = p
			}
		}
		st.Space = &cfg
	}
	rows, err := a.Store.Read().QueryContext(ctx, "SELECT grp, key, value FROM settings WHERE grp IN ('links', 'what_to_pick')")
	if err != nil {
		return st, err
	}
	defer rows.Close()
	for rows.Next() {
		var g, k, v string
		if err := rows.Scan(&g, &k, &v); err != nil {
			return st, err
		}
		n, _ := strconv.ParseFloat(v, 64)
		switch g + "/" + k {
		case "links/" + SettingStallAfter:
			st.StalledAfterHours = n
		case "links/" + SettingActAfter:
			st.StalledActHours = n
		case "links/" + SettingSpacing:
			st.GrabSpacingSeconds = n
		case "links/" + SettingRemoveFailed:
			st.RemoveFailed = v != "false"
		case "links/" + SettingReplaceVanished:
			st.ReplaceVanished = v != "false"
		case "links/" + SettingRemoveStalled:
			on := v != "false"
			st.RemoveStalled = &on
		case "links/remove_delete_files":
			st.RemoveDeleteFiles = v != "false"
		case "links/remove_turn_down":
			st.RemoveTurnDown = v == "true"
		case "links/remove_search_again":
			st.RemoveSearchAgain = v != "false"
		case "links/remove_in_client":
			st.RemoveInClient = v
		case "links/remove_release":
			st.RemoveRelease = v
		case "what_to_pick/" + mediafiles.SettingPreferKind:
			st.PreferKind = &v
		case "what_to_pick/" + mediafiles.SettingWaitOtherMinutes:
			m := int(n)
			st.WaitOtherMinutes = &m
		case "what_to_pick/try_next_downloader":
			st.TryNextDownloader = v != "false"
		case "what_to_pick/" + sources.SettingFailedNothingPasses:
			st.FailedNothingPasses = &v
		case "what_to_pick/" + sources.SettingAutoDownloads:
			on := v != "false"
			st.AutoDownloads = &on
		case "links/" + SettingSABOutside:
			on := v != "false"
			st.SABOutside = &on
		case "links/" + settingAutoAdd:
			on := v == "true"
			st.AutoAdd = &on
		case "links/" + settingAutoImport:
			on := v == "true"
			st.AutoImport = &on
		case "links/" + SettingEarlyEpisodes:
			on := v == "true"
			st.PackEpisodes = &on
		case "links/" + SettingDeadMetadata:
			st.DeadMetadataMinutes = &n
		case "links/" + SettingCrawlKBps:
			st.CrawlKBps = &n
		case "links/" + SettingCrawlHours:
			st.CrawlHours = &n
		}
	}
	if !validInClient(st.RemoveInClient) {
		// A saved "keep the files" kept them in the Downloader's folder; leaving it there is the safe match.
		st.RemoveInClient = InClientLeave
		if st.RemoveDeleteFiles {
			st.RemoveInClient = InClientRemove
		}
	}
	switch st.RemoveRelease {
	case "search", "block", "keep":
	default:
		// A Release choice a person saved before remove_release; the seeded one is not.
		var n int
		_ = a.Store.Read().QueryRowContext(ctx, `SELECT COUNT(*) FROM settings WHERE grp = 'links' AND key = 'remove_turn_down' AND updated_by NOT LIKE '%"system"%'`).Scan(&n)
		oldRelease := n > 0
		st.RemoveRelease = "search"
		if oldRelease && !st.RemoveTurnDown {
			st.RemoveRelease = "keep"
		} else if oldRelease && st.RemoveTurnDown {
			st.RemoveRelease = "block"
			if st.RemoveSearchAgain {
				st.RemoveRelease = "search"
			}
		}
	}
	st.RemoveTurnDown, st.RemoveSearchAgain = st.RemoveRelease != "keep", st.RemoveRelease == "search"
	st.RemoveDeleteFiles = st.RemoveInClient == InClientRemove
	mode := ModeOn // any stored value reads as on
	st.Sync = &mode
	if st.AutoAdd == nil {
		off := false
		st.AutoAdd = &off
	}
	if st.AutoImport == nil {
		off := false
		st.AutoImport = &off
	}
	for _, p := range []**float64{&st.DeadMetadataMinutes, &st.CrawlKBps, &st.CrawlHours} {
		if *p == nil {
			*p = new(float64)
		}
	}
	if st.FailedNothingPasses == nil || *st.FailedNothingPasses != "wait" {
		ask := "ask"
		st.FailedNothingPasses = &ask
	}
	if st.PreferKind == nil || (*st.PreferKind != "usenet" && *st.PreferKind != "torrent") {
		either := "either"
		st.PreferKind = &either
	}
	if st.WaitOtherMinutes == nil {
		st.WaitOtherMinutes = new(int)
	}
	if st.AutoDownloads == nil {
		on := true
		st.AutoDownloads = &on
	}
	if st.RemoveStalled == nil {
		on := true
		st.RemoveStalled = &on
	}
	if st.SABOutside == nil {
		on := true // shown by default
		st.SABOutside = &on
	}
	if st.PackEpisodes == nil {
		on := false
		st.PackEpisodes = &on
	}
	return st, rows.Err()
}

func (a *Web) getDownloaderSettings(w http.ResponseWriter, r *http.Request) {
	st, err := a.readDownloaderSettings(r.Context())
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, st)
}

func (a *Web) putDownloaderSettings(w http.ResponseWriter, r *http.Request) {
	var in DownloaderSettings
	if !webserver.Decode(w, r, &in, "body is the Downloader settings") {
		return
	}
	if in.StalledAfterHours < 0.1 || in.StalledAfterHours > 168 {
		webserver.Fail(w, http.StatusBadRequest, "stalled_after_hours is 0.1 to 168")
		return
	}
	if in.StalledActHours < in.StalledAfterHours || in.StalledActHours > 720 {
		webserver.Fail(w, http.StatusBadRequest, "stalled_act_hours is at least stalled_after_hours and at most 720")
		return
	}
	if in.GrabSpacingSeconds < 0 || in.GrabSpacingSeconds > 60 {
		webserver.Fail(w, http.StatusBadRequest, "grab_spacing_seconds is 0 to 60")
		return
	}
	if in.FailedNothingPasses != nil && *in.FailedNothingPasses != "ask" && *in.FailedNothingPasses != "wait" {
		webserver.Fail(w, http.StatusBadRequest, "failed_nothing_passes is ask or wait")
		return
	}
	if in.PreferKind != nil && *in.PreferKind != "usenet" && *in.PreferKind != "torrent" && *in.PreferKind != "either" {
		webserver.Fail(w, http.StatusBadRequest, "prefer_kind is usenet, torrent or either")
		return
	}
	if in.WaitOtherMinutes != nil && (*in.WaitOtherMinutes < 0 || *in.WaitOtherMinutes > 10080) {
		webserver.Fail(w, http.StatusBadRequest, "wait_other_minutes is 0 to 10080")
		return
	}
	if in.RemoveInClient != "" && !validInClient(in.RemoveInClient) {
		webserver.Fail(w, http.StatusBadRequest, `remove_in_client is "remove" or "leave"`)
		return
	}
	switch in.RemoveRelease {
	case "search", "block", "keep":
		in.RemoveTurnDown, in.RemoveSearchAgain = in.RemoveRelease != "keep", in.RemoveRelease == "search"
	case "":
	default:
		webserver.Fail(w, http.StatusBadRequest, `remove_release is "search", "block" or "keep"`)
		return
	}
	if in.RemoveInClient != "" {
		in.RemoveDeleteFiles = in.RemoveInClient == InClientRemove
	}
	if msg := deadRuleProblem(in); msg != "" {
		webserver.Fail(w, http.StatusBadRequest, msg)
		return
	}
	by := actor(r)
	now := database.FormatTime(time.Now())
	byText := actorJSONText(by)
	vals := []struct{ grp, key, value string }{
		{"links", SettingStallAfter, strconv.FormatFloat(in.StalledAfterHours, 'f', -1, 64)},
		{"links", SettingActAfter, strconv.FormatFloat(in.StalledActHours, 'f', -1, 64)},
		{"links", SettingSpacing, strconv.FormatFloat(in.GrabSpacingSeconds, 'f', -1, 64)},
		{"links", SettingRemoveFailed, strconv.FormatBool(in.RemoveFailed)},
		{"links", SettingReplaceVanished, strconv.FormatBool(in.ReplaceVanished)},
		{"what_to_pick", "try_next_downloader", strconv.FormatBool(in.TryNextDownloader)},
		{"links", "remove_delete_files", strconv.FormatBool(in.RemoveDeleteFiles)},
		{"links", "remove_turn_down", strconv.FormatBool(in.RemoveTurnDown)},
		{"links", "remove_search_again", strconv.FormatBool(in.RemoveSearchAgain)},
	}
	if in.Space != nil && spaceFeature() {
		if !in.Space.valid() {
			webserver.Fail(w, http.StatusBadRequest, errSpaceSettings.Error())
			return
		}
		b, _ := json.Marshal(in.Space)
		vals = append(vals, struct{ grp, key, value string }{"links", "unpack_space", string(b)})
	}
	if in.RemoveInClient != "" {
		vals = append(vals, struct{ grp, key, value string }{"links", "remove_in_client", in.RemoveInClient})
	}
	if in.PreferKind != nil {
		vals = append(vals, struct{ grp, key, value string }{"what_to_pick", mediafiles.SettingPreferKind, *in.PreferKind})
	}
	if in.WaitOtherMinutes != nil {
		vals = append(vals, struct{ grp, key, value string }{"what_to_pick", mediafiles.SettingWaitOtherMinutes, strconv.Itoa(*in.WaitOtherMinutes)})
	}
	if in.RemoveRelease != "" {
		vals = append(vals, struct{ grp, key, value string }{"links", "remove_release", in.RemoveRelease})
	}
	if in.RemoveStalled != nil {
		vals = append(vals, struct{ grp, key, value string }{"links", SettingRemoveStalled, strconv.FormatBool(*in.RemoveStalled)})
	}
	if in.SABOutside != nil {
		vals = append(vals, struct{ grp, key, value string }{"links", SettingSABOutside, strconv.FormatBool(*in.SABOutside)})
	}
	if in.FailedNothingPasses != nil {
		vals = append(vals, struct{ grp, key, value string }{"what_to_pick", sources.SettingFailedNothingPasses, *in.FailedNothingPasses})
	}
	if in.AutoDownloads != nil {
		vals = append(vals, struct{ grp, key, value string }{"what_to_pick", sources.SettingAutoDownloads, strconv.FormatBool(*in.AutoDownloads)})
	}
	if in.AutoAdd != nil {
		vals = append(vals, struct{ grp, key, value string }{"links", settingAutoAdd, strconv.FormatBool(*in.AutoAdd)})
	}
	if in.AutoImport != nil {
		vals = append(vals, struct{ grp, key, value string }{"links", settingAutoImport, strconv.FormatBool(*in.AutoImport)})
	}
	if in.PackEpisodes != nil {
		vals = append(vals, struct{ grp, key, value string }{"links", SettingEarlyEpisodes, strconv.FormatBool(*in.PackEpisodes)})
	}
	for _, f := range []struct {
		key string
		v   *float64
	}{{SettingDeadMetadata, in.DeadMetadataMinutes}, {SettingCrawlKBps, in.CrawlKBps}, {SettingCrawlHours, in.CrawlHours}} {
		if f.v != nil {
			vals = append(vals, struct{ grp, key, value string }{"links", f.key, strconv.FormatFloat(*f.v, 'f', -1, 64)})
		}
	}
	err := a.Store.Write(r.Context(), func(tx *sql.Tx) error {
		for _, v := range vals {
			if _, err := tx.Exec(`INSERT INTO settings (grp, key, value, created_at, created_by, updated_at, updated_by) VALUES (?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT (grp, key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at, updated_by = excluded.updated_by`,
				v.grp, v.key, v.value, now, byText, now, byText); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	// The change is logged once by logSettingsChanges as an audit Event (area
	// and who, never the values), so it is not written or sent live here.
	a.getDownloaderSettings(w, r)
}

// deadRuleProblem checks the dead or crawling torrent rule numbers; 0 is off.
func deadRuleProblem(in DownloaderSettings) string {
	in.DeadMetadataMinutes, in.CrawlKBps, in.CrawlHours = orZero(in.DeadMetadataMinutes), orZero(in.CrawlKBps), orZero(in.CrawlHours)
	switch {
	case *in.DeadMetadataMinutes != 0 && (*in.DeadMetadataMinutes < 5 || *in.DeadMetadataMinutes > 1440):
		return "dead_metadata_minutes is 0 (off) or 5 to 1440"
	case *in.CrawlKBps < 0 || *in.CrawlKBps > 100000:
		return "crawl_kbps is 0 (off) to 100000"
	case *in.CrawlHours != 0 && (*in.CrawlHours < 1 || *in.CrawlHours > 168):
		return "crawl_hours is 0 (off) or 1 to 168"
	}
	return ""
}

func orZero(p *float64) *float64 {
	if p == nil {
		return new(float64)
	}
	return p
}

func validInClient(v string) bool {
	return v == InClientRemove || v == InClientLeave
}
