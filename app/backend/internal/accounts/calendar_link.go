package accounts

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"slices"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// Calendar links: each person's own key for the calendar feed. It is an API
// key holding only calendar_read, so it is logged and removed like any key
// and ends with the person's account. Its own card shows it to its person;
// the owner's key list shows everyone else's, to revoke one that leaked.

const (
	calendarFeedPath  = "/api/v1/calendar.ics"
	calendarLinkLabel = "Calendar link"
)

var calendarScopeJSON = func() string { b, _ := json.Marshal([]string{webserver.ScopeCalendar}); return string(b) }()

// feedByAddress says the request asks for the feed with a key in the address.
func feedByAddress(r *http.Request) bool {
	return (r.Method == http.MethodGet || r.Method == http.MethodHead) && r.URL.Path == calendarFeedPath && r.URL.Query().Has("key")
}

// onlyCalendar says a key reaches the feed and nothing else; no stronger key
// may travel in an address.
func onlyCalendar(scopes []string) bool {
	return slices.Equal(scopes, []string{webserver.ScopeCalendar})
}

// ownLink lets only a signed-in browser make, see or remove a link.
func ownLink(w http.ResponseWriter, r *http.Request) (webserver.Caller, bool) {
	who, ok := webserver.From(r.Context())
	if !ok || who.Via != "session" {
		webserver.FailNoStore(w, http.StatusForbidden, "sign in first")
		return who, false
	}
	return who, true
}

// calendarLink says whether the person has a link; its value is never kept.
func (a *Auth) calendarLink(w http.ResponseWriter, r *http.Request) {
	who, _ := webserver.From(r.Context())
	created, used, err := calendarKey(r.Context(), a.s.Read(), who.UserID)
	if err != nil {
		webserver.Internal(w, "auth", err)
		return
	}
	out := map[string]any{"on": created != ""}
	if created != "" {
		out["created_at"] = created
	}
	if used.Valid {
		out["last_used_at"] = used.String
	}
	writeJSON(w, http.StatusOK, out)
}

// makeCalendarLink makes the person's link; an older one stops at once. The
// key is shown only in this answer.
func (a *Auth) makeCalendarLink(w http.ResponseWriter, r *http.Request) {
	who, ok := ownLink(w, r)
	if !ok {
		return
	}
	k := keyPrefix + token(32)
	now := database.FormatTime(a.now())
	actor, _ := json.Marshal(webserver.Actor(r.Context()))
	err := a.s.WriteCore(r.Context(), func(tx *sql.Tx) error {
		if _, err := deleteCalendarKeys(r.Context(), tx, who.UserID); err != nil {
			return err
		}
		_, err := insertKey(r.Context(), tx, now, string(actor), who.UserID, calendarLinkLabel, calendarScopeJSON, "", sum(k), k[len(k)-4:])
		return err
	})
	if err != nil {
		log.Printf("auth: calendar link: %v", err)
		webserver.Internal(w, "auth", err)
		return
	}
	label := calendarLinkLabel
	a.event(r, webserver.Actor(r.Context()), "api_key_created", "API key "+label+" created", map[string]any{"label": label})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, map[string]any{"key": k, "path": calendarFeedPath})
}

// removeCalendarLink ends the person's link.
func (a *Auth) removeCalendarLink(w http.ResponseWriter, r *http.Request) {
	who, ok := ownLink(w, r)
	if !ok {
		return
	}
	var n int64
	err := a.s.WriteCore(r.Context(), func(tx *sql.Tx) error {
		var err error
		n, err = deleteCalendarKeys(r.Context(), tx, who.UserID)
		return err
	})
	if err != nil {
		webserver.Internal(w, "auth", err)
		return
	}
	if n > 0 {
		label := calendarLinkLabel
		a.event(r, webserver.Actor(r.Context()), "api_key_deleted", "API key "+label+" deleted", map[string]any{"label": label})
	}
	w.WriteHeader(http.StatusNoContent)
}
