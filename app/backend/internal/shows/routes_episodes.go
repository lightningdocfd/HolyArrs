package shows

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
	"github.com/HolyArrs/holyarrs/app/backend/internal/subtitles"
)

// EpisodeSlot is one episode in one Version.
type EpisodeSlot struct {
	ID         int64  `json:"id"`
	Version    string `json:"version"`
	VersionID  int64  `json:"version_id"`
	State      string `json:"state"`
	StateLabel string `json:"state_label"`
	Reason     string `json:"reason,omitempty"`
	FileID     *int64 `json:"file_id,omitempty"`
	// FileMissing says the disk check recorded that file as missing.
	FileMissing bool `json:"file_missing,omitempty"`
	// GoodEnough is the saved flag that stops the search for a better copy.
	GoodEnough bool `json:"good_enough"`
	// KeepUpToDate is this Version's own choice for the episode, absent
	// when the Slot follows the episode and the Version.
	KeepUpToDate *bool `json:"keep_up_to_date,omitempty"`
	// Points and GoodEnoughPoints score the file, asked for with points=1.
	Points           *int `json:"points,omitempty"`
	GoodEnoughPoints *int `json:"good_enough_points,omitempty"`
	// File is the episode's file (path, size, quality, media info), asked for with files=1.
	File *mediafiles.File `json:"file,omitempty"`
	// PluginFile is where a plugin finds the file: the folder the owner gave
	// it and the path inside. Only for a plugin, only when it holds the file.
	PluginFile *PluginFile `json:"plugin_file,omitempty"`
	// PluginFileUnknown says the file could not be found on its disk (in
	// time), which may be away, so it is not known whether the plugin holds it.
	PluginFileUnknown bool `json:"plugin_file_unknown,omitempty"`
}

// PluginFile is a file as a plugin finds it: under
// HOLYARRS_PLUGIN_FOLDER_<FOLDER>, at Path (forward slashes).
type PluginFile struct {
	Folder string `json:"folder"`
	Path   string `json:"path"`
}

// EpisodeView is one episode with its Slots.
type EpisodeView struct {
	ID       int64      `json:"id"`
	Season   int        `json:"season"`
	Episode  int        `json:"episode"`
	Absolute *int       `json:"absolute,omitempty"`
	Name     string     `json:"name,omitempty"`
	AirDate  *time.Time `json:"air_date,omitempty"`
	AirDay   string     `json:"air_day,omitempty"`
	Runtime  *int       `json:"runtime,omitempty"`
	// RuntimeMinutes repeats Runtime under the name title views use.
	RuntimeMinutes *int              `json:"runtime_minutes,omitempty"`
	Still          string            `json:"still,omitempty"` // still picture URL (w780)
	KeepUpToDate   bool              `json:"keep_up_to_date"`
	Dropped        bool              `json:"dropped,omitempty"`
	IDs            map[string]string `json:"ids"`
	Slots          []EpisodeSlot     `json:"slots"`
	// OutsideOrder marks an episode the show's chosen episode order leaves
	// out; it keeps TMDB's numbers.
	OutsideOrder bool `json:"outside_order,omitempty"`
	// TMDBSeason and TMDBEpisode are TMDB's own numbers, set when a chosen
	// episode order numbers the episode differently.
	TMDBSeason  *int `json:"tmdb_season,omitempty"`
	TMDBEpisode *int `json:"tmdb_episode,omitempty"`
}

// EpisodeViewOf is an episode Item as the API shows it, without Slots.
func EpisodeViewOf(it mediafiles.Item) EpisodeView {
	v := EpisodeView{ID: it.ID, Absolute: it.Numbers.Absolute, AirDate: it.AirDate, Runtime: it.Runtime, RuntimeMinutes: it.Runtime, Still: it.Still, KeepUpToDate: it.KeepUpToDate,
		Dropped: it.DroppedAt != nil, IDs: it.SourceIDs, Slots: []EpisodeSlot{}}
	if it.Numbers.Season != nil {
		v.Season = *it.Numbers.Season
	}
	if it.Numbers.Episode != nil {
		v.Episode = *it.Numbers.Episode
	}
	if it.Name != nil {
		v.Name = *it.Name
	}
	if it.AirDay != nil {
		v.AirDay = *it.AirDay
	}
	if v.IDs == nil {
		v.IDs = map[string]string{}
	}
	return v
}

// byOrder puts an episode view on the show's chosen episode order: its
// numbers there, or the outside-order mark when the order leaves it out.
// Specials keep their own numbers.
func (v *EpisodeView) byOrder(it mediafiles.Item) {
	n := it.Numbers
	switch {
	case v.Season == 0:
	case n.AltSeason == nil || n.AltEpisode == nil || *n.AltSeason <= 0:
		v.OutsideOrder = true
	case *n.AltSeason != v.Season || *n.AltEpisode != v.Episode:
		s, e := v.Season, v.Episode
		v.TMDBSeason, v.TMDBEpisode = &s, &e
		v.Season, v.Episode = *n.AltSeason, *n.AltEpisode
	}
}

// EpisodeHandlers serves a show's episodes.
type EpisodeHandlers struct {
	Store *database.Store
	Lib   *library.Service
	// Metadata gives episode names in the page language (TMDB shows).
	Metadata metadata.Provider
	// TitleID reads the {id} Title, answering 404 itself.
	TitleID func(w http.ResponseWriter, r *http.Request) (mediafiles.Title, bool)
	// Fail answers a show or library error.
	Fail func(w http.ResponseWriter, err error)
	// StateLabels names each Slot state.
	StateLabels map[mediafiles.SlotState]string
	// Trim leaves out what only people who manage the Library may see.
	Trim func(ctx context.Context, slots map[int64][]EpisodeSlot)
}

// Routes registers the episode routes.
func (h *EpisodeHandlers) Routes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/titles/{id}/episodes", h.listEpisodes)
	m.HandleFunc("PUT /api/v1/episodes/{id}", h.setEpisode)
}

// listEpisodes lists a show's episodes in aired order, one season with
// ?season=<number>.
func (h *EpisodeHandlers) listEpisodes(w http.ResponseWriter, r *http.Request) {
	t, ok := ShowID(h.TitleID, w, r)
	if !ok {
		return
	}
	db := h.Store.Read()
	var season *int
	if sv := r.URL.Query().Get("season"); sv != "" {
		n, err := strconv.Atoi(sv)
		if err != nil || n < 0 {
			webserver.Fail(w, http.StatusBadRequest, "season must be a number")
			return
		}
		season = &n
	}
	grouped := t.EpisodeGroupID != nil && *t.EpisodeGroupID != ""
	list := mediafiles.ShowEpisodes
	if grouped {
		list = mediafiles.ShowEpisodesByOrder
	}
	its, err := list(r.Context(), db, t.ID, season)
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	vs, err := mediafiles.VersionsOfTitle(r.Context(), db, t.ID)
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	label := map[int64]string{}
	for _, v := range vs {
		label[v.ID] = v.Label
	}
	slots, err := mediafiles.EpisodeSlotsOfTitle(r.Context(), db, t.ID)
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	// files=1 adds each episode's file, for the episode details on the title page.
	files := map[int64]*mediafiles.File{}
	// points=1 adds each file's points, for the episode list's Points column.
	wantFiles, wantPoints := r.URL.Query().Get("files") == "1", r.URL.Query().Get("points") == "1"
	if wantFiles || wantPoints {
		fs, err := mediafiles.EpisodeFilesOfTitle(r.Context(), db, t.ID)
		if err != nil {
			webserver.Internal(w, "api", err)
			return
		}
		shown := make([]*mediafiles.File, len(fs))
		for i := range fs {
			files[fs[i].ID], shown[i] = &fs[i], &fs[i]
			if wantFiles {
				mediafiles.NameAudio(&fs[i])
			}
		}
		if wantFiles {
			if err := subtitles.AddPresent(r.Context(), db, shown...); err != nil {
				webserver.Internal(w, "api", err)
				return
			}
		}
	}
	gone, err := mediafiles.MissingFileIDs(r.Context(), db, t.ID)
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	score := slotScorer(r.Context(), db, t, vs)
	listed := map[int64]bool{}
	for _, it := range its {
		listed[it.ID] = true
	}
	byItem := map[int64][]EpisodeSlot{}
	now := time.Now()
	for _, s := range slots {
		es := EpisodeSlot{ID: s.ID, Version: label[s.VersionID], VersionID: s.VersionID, State: string(s.State), StateLabel: h.StateLabels[s.State], FileID: s.FileID, GoodEnough: s.GoodEnough, KeepUpToDate: s.KeepUpToDate}
		if s.FileID != nil {
			es.FileMissing = gone[*s.FileID]
			f := files[*s.FileID]
			if wantPoints && f != nil && listed[s.ItemID] {
				es.Points, es.GoodEnoughPoints = score(*f, s.VersionID)
			}
			if wantFiles {
				if f != nil && f.Group != nil {
					g := f.ReleaseGroup()
					f.Group = &g
				}
				es.File = f
			}
		}
		if s.LastReason != nil {
			es.Reason = *s.LastReason
		}
		if sources.StuckChoice(s, now) {
			es.Reason = sources.StuckReason(r.Context(), db, s)
		}
		byItem[s.ItemID] = append(byItem[s.ItemID], es)
	}
	h.Trim(r.Context(), byItem)
	out := make([]EpisodeView, 0, len(its))
	for _, it := range its {
		v := EpisodeViewOf(it)
		if grouped {
			v.byOrder(it)
		}
		if sl := byItem[it.ID]; sl != nil {
			v.Slots = sl
		}
		out = append(out, v)
	}
	// Names in the page language. Seasons are asked a few at a time and the
	// page waits at most seasonWait; a late season is cached for next time.
	if t.MetadataSource == "tmdb" {
		localizeEpisodes(r.Context(), h.Metadata, r, t.SourceIDs["tmdb"], out)
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"episodes": out, "episode_order": t.EpisodeOrder})
}

func (h *EpisodeHandlers) setEpisode(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		webserver.Fail(w, http.StatusNotFound, "not found")
		return
	}
	var body struct {
		KeepUpToDate *bool  `json:"keep_up_to_date"`
		VersionID    *int64 `json:"version_id"`
	}
	sent, ok := webserver.DecodeKeys(w, r, &body, EpisodeKeepHelp)
	if !ok {
		return
	}
	if _, has := sent["keep_up_to_date"]; !has || body.KeepUpToDate == nil && body.VersionID == nil {
		webserver.Fail(w, http.StatusBadRequest, EpisodeKeepHelp)
		return
	}
	var it mediafiles.Item
	var sl *mediafiles.Slot
	var ver mediafiles.Version
	if body.VersionID != nil {
		// With a Version, the choice is that Version's alone; null follows
		// the episode and the Version again.
		var one mediafiles.Slot
		it, one, ver, err = New(h.Lib).SetEpisodeInVersion(r.Context(), id, *body.VersionID, body.KeepUpToDate, actor(r))
		sl = &one
	} else {
		// The season and show follow the tick (keep_ticks.go).
		it, err = New(h.Lib).TickEpisode(r.Context(), id, *body.KeepUpToDate, actor(r))
	}
	if errors.Is(err, database.ErrNotFound) {
		webserver.Fail(w, http.StatusNotFound, "no such episode")
		return
	}
	if err != nil {
		h.Fail(w, err)
		return
	}
	v := EpisodeViewOf(it)
	if sl != nil {
		gone, err := mediafiles.MissingFileIDs(r.Context(), h.Store.Read(), it.TitleID)
		if err != nil {
			webserver.Internal(w, "api", err)
			return
		}
		v.Slots = append(v.Slots, EpisodeSlot{ID: sl.ID, Version: ver.Label, VersionID: sl.VersionID, State: string(sl.State), StateLabel: h.StateLabels[sl.State], FileID: sl.FileID,
			GoodEnough: sl.GoodEnough, KeepUpToDate: sl.KeepUpToDate, FileMissing: sl.FileID != nil && gone[*sl.FileID]})
	}
	webserver.WriteJSON(w, http.StatusOK, v)
}

// slotScorer scores a file in one of title t's Versions, reading each
// Version's Pick rules once. A Version whose rules cannot be read scores nil.
func slotScorer(ctx context.Context, db database.Querier, t mediafiles.Title, vs []mediafiles.Version) func(f mediafiles.File, versionID int64) (*int, *int) {
	ver := map[int64]mediafiles.Version{}
	for _, v := range vs {
		ver[v.ID] = v
	}
	rules := map[int64]*mediafiles.PickRulesBody{}
	return func(f mediafiles.File, versionID int64) (*int, *int) {
		v, ok := ver[versionID]
		if !ok {
			return nil, nil
		}
		body, seen := rules[v.PickRulesID]
		if !seen {
			var pr mediafiles.PickRules
			if database.Get(ctx, db, "pick_rules", v.PickRulesID, &pr) == nil {
				body = &pr.Body
			}
			rules[v.PickRulesID] = body
		}
		if body == nil {
			return nil, nil
		}
		fp := library.ScoreSlotFile(f, v, t, *body)
		return &fp.Points, fp.GoodEnoughPoints
	}
}
