package mediaservers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// LeavingTitle is one title on the Leaving soon list.
type LeavingTitle struct {
	ID       int64    `json:"id"`
	Kind     string   `json:"kind"`
	Name     string   `json:"name"`
	Year     int      `json:"year,omitempty"`
	Bytes    int64    `json:"bytes"`
	Why      []string `json:"why"`
	LeavesAt string   `json:"leaves_at"`
}

// LeavingEpisode is one episode on the Leaving soon list, under its show.
type LeavingEpisode struct {
	TitleID   int64    `json:"title_id"`
	Name      string   `json:"name"`
	Year      int      `json:"year,omitempty"`
	EpisodeID int64    `json:"episode_id"`
	Season    int      `json:"season"`
	Episode   int      `json:"episode"`
	Bytes     int64    `json:"bytes"`
	Why       []string `json:"why"`
	LeavesAt  string   `json:"leaves_at"`
}

// cleanupRoutes registers the clean-up rule, Leaving soon and Keep routes.
func (h *Handlers) cleanupRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/library/cleanup-rules", h.listCleanupRules)
	m.HandleFunc("POST /api/v1/library/cleanup-rules", h.addCleanupRule)
	m.HandleFunc("PUT /api/v1/library/cleanup-rules/{id}", h.editCleanupRule)
	m.HandleFunc("DELETE /api/v1/library/cleanup-rules/{id}", h.removeCleanupRule)
	m.HandleFunc("POST /api/v1/library/cleanup-rules/preview", h.previewNewCleanupRule)
	m.HandleFunc("GET /api/v1/library/cleanup-rules/{id}/preview", h.previewCleanupRule)
	m.HandleFunc("GET /api/v1/library/leaving-soon", h.leavingSoon)
	m.HandleFunc("GET /api/v1/titles/{id}/keep", h.getKeep)
	m.HandleFunc("PUT /api/v1/titles/{id}/keep", h.putKeep)
}

func (h *Handlers) cleanupOn(w http.ResponseWriter) bool {
	if h.Cleanup == nil {
		webserver.Fail(w, http.StatusNotFound, "clean-up rules are not running")
		return false
	}
	return true
}

func (h *Handlers) listCleanupRules(w http.ResponseWriter, r *http.Request) {
	rules, err := listCleanupRules(r.Context(), h.Store.Read())
	if err != nil {
		internalError(w, err)
		return
	}
	people := []CleanupPerson{}
	on := WatchHistoryOn(r.Context(), h.Store.Read())
	if on {
		all, err := cleanupPeople(r.Context(), h.Store.Read())
		if err != nil {
			internalError(w, err)
			return
		}
		for _, p := range all {
			people = append(people, CleanupPerson{Key: accountKey(p.acc), Name: p.name, Server: p.server})
		}
	}
	if rules == nil {
		rules = []CleanupRule{}
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"rules": rules, "watch_history": on, "people": people})
}

func (h *Handlers) addCleanupRule(w http.ResponseWriter, r *http.Request) {
	in, ok := readRule(w, r, newRuleWait)
	if !ok {
		return
	}
	in.State, in.PreviewedAt = "preview", nil // a new rule always starts in preview
	if err := CheckRule(in, WatchHistoryOn(r.Context(), h.Store.Read())); err != nil {
		ruleFail(w, err)
		return
	}
	if err := insertCleanupRule(r.Context(), h.Store, &in, actorOf(r)); err != nil {
		ruleFail(w, err)
		return
	}
	webserver.WriteJSON(w, http.StatusCreated, in)
}

func (h *Handlers) editCleanupRule(w http.ResponseWriter, r *http.Request) {
	id, ok := ruleID(w, r)
	if !ok {
		return
	}
	old, err := getCleanupRule(r.Context(), h.Store.Read(), id)
	if err != nil {
		ruleFail(w, err)
		return
	}
	in, ok := readRule(w, r, old.GraceDays)
	if !ok {
		return
	}
	in.Meta, in.PreviewedAt = old.Meta, old.PreviewedAt
	if in.AppliesTo == "" {
		in.AppliesTo = old.AppliesTo // a client that does not know episode rules
	}
	if !sameScope(old, in) {
		in.PreviewedAt = nil // what was previewed is not what runs
	}
	// Only turning it on, or changing what it picks, asks for a fresh preview.
	if in.State == "on" && (in.PreviewedAt == nil || (old.State != "on" && time.Since(*in.PreviewedAt) > cleanupPreviewKeep)) {
		webserver.Fail(w, http.StatusConflict, ErrNeedsPreview.Error())
		return
	}
	if err := CheckRule(in, WatchHistoryOn(r.Context(), h.Store.Read())); err != nil {
		ruleFail(w, err)
		return
	}
	if err := updateCleanupRule(r.Context(), h.Store, &in, actorOf(r)); err != nil {
		ruleFail(w, err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, in)
}

func (h *Handlers) removeCleanupRule(w http.ResponseWriter, r *http.Request) {
	id, ok := ruleID(w, r)
	if !ok {
		return
	}
	if err := deleteCleanupRule(r.Context(), h.Store, id); err != nil {
		ruleFail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handlers) previewNewCleanupRule(w http.ResponseWriter, r *http.Request) {
	if !h.cleanupOn(w) {
		return
	}
	in, ok := readRule(w, r, newRuleWait)
	if !ok {
		return
	}
	if in.Name == "" {
		in.Name = "preview"
	}
	in.State = "preview"
	if err := CheckRule(in, WatchHistoryOn(r.Context(), h.Store.Read())); err != nil {
		ruleFail(w, err)
		return
	}
	out, err := h.Cleanup.Preview(r.Context(), in)
	if err != nil {
		internalError(w, err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, out)
}

func (h *Handlers) previewCleanupRule(w http.ResponseWriter, r *http.Request) {
	if !h.cleanupOn(w) {
		return
	}
	id, ok := ruleID(w, r)
	if !ok {
		return
	}
	rule, err := getCleanupRule(r.Context(), h.Store.Read(), id)
	if err != nil {
		ruleFail(w, err)
		return
	}
	out, err := h.Cleanup.Preview(r.Context(), rule)
	if err != nil {
		internalError(w, err)
		return
	}
	// A preview that could not read the collection does not count, nor does one
	// of a watch rule while watch history is off: it finds nothing.
	if !out.Unread && (out.WatchHistory || !usesWatch(rule.Conditions)) {
		if err := stampCleanupPreview(r.Context(), h.Store, rule, time.Now().UTC()); err != nil {
			internalError(w, err)
			return
		}
	}
	webserver.WriteJSON(w, http.StatusOK, out)
}

// leavingSoon lists the titles and the episodes leaving soon that the
// person may see, soonest first.
func (h *Handlers) leavingSoon(w http.ResponseWriter, r *http.Request) {
	marks, err := listCleanupMarks(r.Context(), h.Store.Read())
	if err != nil {
		internalError(w, err)
		return
	}
	epMarks, err := listEpisodeMarks(r.Context(), h.Store.Read())
	if err != nil {
		internalError(w, err)
		return
	}
	ids := make([]int64, 0, len(marks))
	for id := range marks {
		ids = append(ids, id)
	}
	shows := []int64{}
	for _, m := range epMarks {
		if !slices.Contains(shows, m.TitleID) {
			shows = append(shows, m.TitleID)
		}
	}
	briefs, err := mediafiles.TitleBriefs(r.Context(), h.Store.Read(), append(slices.Clone(ids), shows...))
	if err != nil {
		internalError(w, err)
		return
	}
	max := accounts.KidMax(r)
	out := []LeavingTitle{}
	for _, id := range ids {
		b, ok := briefs[id]
		if !ok || !max.Allows(b.Kind, b.Rating) {
			continue
		}
		m := marks[id]
		why := m.Why
		if why == nil {
			why = []string{}
		}
		out = append(out, LeavingTitle{ID: id, Kind: b.Kind, Name: b.Name, Year: b.Year, Bytes: m.Bytes, Why: why, LeavesAt: m.LeavesAt.UTC().Format(time.RFC3339)})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].LeavesAt != out[j].LeavesAt {
			return out[i].LeavesAt < out[j].LeavesAt
		}
		return out[i].ID < out[j].ID
	})
	eps, err := h.leavingEpisodes(r, epMarks, briefs)
	if err != nil {
		internalError(w, err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"titles": out, "episodes": eps})
}

// leavingEpisodes lists the marked episodes of shows the person may see,
// soonest first and, within a show, in order.
func (h *Handlers) leavingEpisodes(r *http.Request, marks map[int64]episodeMark, briefs map[int64]mediafiles.CleanupCandidate) ([]LeavingEpisode, error) {
	numbers, err := mediafiles.EpisodeNumbers(r.Context(), h.Store.Read(), slices.Collect(maps.Keys(marks)))
	if err != nil {
		return nil, err
	}
	max := accounts.KidMax(r)
	out := []LeavingEpisode{}
	for id, m := range marks {
		b, ok := briefs[m.TitleID]
		n, known := numbers[id]
		if !ok || !known || !max.Allows(b.Kind, b.Rating) {
			continue
		}
		why := m.Why
		if why == nil {
			why = []string{}
		}
		out = append(out, LeavingEpisode{TitleID: m.TitleID, Name: b.Name, Year: b.Year, EpisodeID: id, Season: n[0], Episode: n[1], Bytes: m.Bytes, Why: why,
			LeavesAt: m.LeavesAt.UTC().Format(time.RFC3339)})
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		switch {
		case a.LeavesAt != b.LeavesAt:
			return a.LeavesAt < b.LeavesAt
		case a.TitleID != b.TitleID:
			return a.TitleID < b.TitleID
		case a.Season != b.Season:
			return a.Season < b.Season
		}
		return a.Episode < b.Episode
	})
	return out, nil
}

// getKeep answers a title's Keep mark and when it leaves, if it does.
func (h *Handlers) getKeep(w http.ResponseWriter, r *http.Request) {
	id, ok := ruleID(w, r)
	if !ok {
		return
	}
	briefs, err := mediafiles.TitleBriefs(r.Context(), h.Store.Read(), []int64{id})
	if err != nil {
		internalError(w, err)
		return
	}
	b, found := briefs[id]
	if !found || !accounts.KidMax(r).Allows(b.Kind, b.Rating) {
		webserver.Fail(w, http.StatusNotFound, mediafiles.ErrNoTitle.Error())
		return
	}
	keep, err := mediafiles.TitleKeep(r.Context(), h.Store.Read(), id)
	if err != nil {
		ruleFail(w, err)
		return
	}
	marks, err := listCleanupMarks(r.Context(), h.Store.Read())
	if err != nil {
		internalError(w, err)
		return
	}
	out := map[string]any{"keep": keep, "leaves_at": nil}
	if m, ok := marks[id]; ok {
		out["leaves_at"] = m.LeavesAt.UTC().Format(time.RFC3339)
	}
	webserver.WriteJSON(w, http.StatusOK, out)
}

// putKeep sets or clears a title's Keep mark; a kept title leaves the
// Leaving soon list at once.
func (h *Handlers) putKeep(w http.ResponseWriter, r *http.Request) {
	id, ok := ruleID(w, r)
	if !ok {
		return
	}
	var in struct {
		Keep bool `json:"keep"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in); err != nil {
		webserver.Fail(w, http.StatusBadRequest, "send {\"keep\": true} or {\"keep\": false}")
		return
	}
	err := h.Store.Write(r.Context(), func(tx *sql.Tx) error {
		if err := mediafiles.SetTitleKeep(r.Context(), tx, id, in.Keep, actorOf(r)); err != nil {
			return err
		}
		if in.Keep {
			if err := dropCleanupMark(tx, id); err != nil {
				return err
			}
			return dropShowEpisodeMarks(tx, id)
		}
		return nil
	})
	if err != nil {
		ruleFail(w, err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"keep": in.Keep})
}

// sameScope says two rules pick the same titles.
func sameScope(a, b CleanupRule) bool {
	ja, _ := json.Marshal(a.Conditions)
	jb, _ := json.Marshal(b.Conditions)
	fa, fb := int64(0), int64(0)
	if a.LibraryFolderID != nil {
		fa = *a.LibraryFolderID
	}
	if b.LibraryFolderID != nil {
		fb = *b.LibraryFolderID
	}
	return a.Kind == b.Kind && a.AppliesTo == b.AppliesTo && fa == fb && string(ja) == string(jb)
}

// newRuleWait is the wait of a new rule that does not say one, in days.
const newRuleWait = 14

// readRule reads a rule that is saved or previewed. A wait that is left out or
// empty stays as given: read as 0 days, it would delete with no notice.
func readRule(w http.ResponseWriter, r *http.Request, wait int) (CleanupRule, bool) {
	in := CleanupRule{GraceDays: wait}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
		webserver.Fail(w, http.StatusBadRequest, "the rule could not be read")
		return in, false
	}
	in.Conditions.InCollection = strings.TrimSpace(in.Conditions.InCollection)
	return in, true
}

func ruleID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		webserver.Fail(w, http.StatusNotFound, "not found")
		return 0, false
	}
	return id, true
}

func ruleFail(w http.ResponseWriter, err error) {
	var re ruleError
	switch {
	case errors.As(err, &re):
		webserver.Fail(w, http.StatusBadRequest, re.Error())
	case errors.Is(err, database.ErrNotFound), errors.Is(err, mediafiles.ErrNoTitle):
		webserver.Fail(w, http.StatusNotFound, "not found")
	default:
		internalError(w, err)
	}
}
