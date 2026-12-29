package accounts

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// App sign-ins (#1676): a phone or TV app signs in once with the person's
// password (and two-factor), then asks for a sign-in of its own. It is an API
// key with the app scope: stored only as a hash, never rotated, ended by a
// password change, a disabled or removed account, "sign out everywhere", or
// a remove in My account or by the owner or an admin. It reaches only the
// everyday routes its person may use (appRoute), never settings, people,
// sign-in security, the library or the system, even for the owner.

const (
	// appIdle ends an app sign-in nobody used for this long.
	appIdle = 90 * 24 * time.Hour
	// appMax is how many app sign-ins one person may hold.
	appMax = 20
)

// appPerms are the permissions whose routes an app sign-in may reach.
var appPerms = map[webserver.Perm]bool{
	webserver.NeedSignedIn: true,
	webserver.PermAsk:      true, webserver.PermAskFourK: true, webserver.PermApprove: true,
	webserver.PermAutoApprove: true, webserver.PermAutoApproveShows: true, webserver.PermAutoApproveFourK: true,
}

// appSelfRoutes are the My account routes an app sign-in may use.
var appSelfRoutes = map[string]bool{
	"GET /api/v1/auth/me": true,
}

// appRoute says whether an app sign-in may use a route. It is a rule, not a
// list, so a new route is decided by its permission and scope: only routes
// a read or write key could reach whose permission is an everyday one.
func appRoute(pattern string) bool {
	if appSelfRoutes[pattern] {
		return true
	}
	need, ok := RoutePerms[pattern]
	if !ok || !appPerms[need] {
		return false
	}
	switch RouteScope(pattern) {
	case webserver.ScopeRead, webserver.ScopeWrite, webserver.ScopeHealthRead:
		return true
	}
	return false
}

// isApp says the caller is an app sign-in.
func isApp(who webserver.Caller) bool {
	return who.Via == "api_key" && len(who.Scopes) == 1 && who.Scopes[0] == webserver.ScopeApp
}

// AppTokenView is one app sign-in as My account shows it, without its value.
type AppTokenView struct {
	ID         int64   `json:"id"`
	Device     string  `json:"device"`
	Hint       string  `json:"hint"`
	CreatedAt  string  `json:"created_at"`
	LastUsedAt *string `json:"last_used_at,omitempty"`
	ExpiresAt  string  `json:"expires_at"`
}

func (a *Auth) appTokenRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/auth/app-tokens", a.myAppTokens)
	m.HandleFunc("POST /api/v1/auth/app-tokens", a.makeAppToken)
	m.HandleFunc("DELETE /api/v1/auth/app-tokens/{tid}", a.removeMyAppToken)
	m.HandleFunc("GET /api/v1/users/{id}/app-tokens", a.userAppTokens)
	m.HandleFunc("DELETE /api/v1/users/{id}/app-tokens/{tid}", a.removeUserAppToken)
}

// makeAppToken gives the signed-in browser or app session a sign-in of its
// own. Only a session with a fresh password (or two-factor) proof may: the
// gate asks for one (riskyRoutes), and a key can never make one.
func (a *Auth) makeAppToken(w http.ResponseWriter, r *http.Request) {
	who, ok := webserver.From(r.Context())
	if !ok || who.Via != "session" {
		fail(w, http.StatusForbidden, "sign in with your password on this device first, then ask for an app sign-in")
		return
	}
	if !RecentLocal(r) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "confirm your local password again before using this route", "code": "reauth"})
		return
	}
	var body struct {
		Device string `json:"device"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body); err != nil {
		fail(w, http.StatusBadRequest, `send {"device": "Living room TV"}`)
		return
	}
	device := aiClientName(body.Device) // same clean-up as an AI app's name
	if strings.TrimSpace(body.Device) == "" {
		device = Device(r.UserAgent())
	}
	k := keyPrefix + token(32)
	now := database.FormatTime(a.now())
	actor, _ := json.Marshal(webserver.Actor(r.Context()))
	scopes, _ := json.Marshal([]string{webserver.ScopeApp})
	var id int64
	full := false
	err := a.s.WriteCore(r.Context(), func(tx *sql.Tx) error {
		n, err := countAppTokens(r.Context(), tx, who.UserID)
		if err != nil {
			return err
		}
		if n >= appMax {
			full = true
			return nil
		}
		id, err = insertKey(r.Context(), tx, now, string(actor), who.UserID, device, string(scopes), "", sum(k), k[len(k)-4:])
		return err
	})
	if err != nil {
		serverError(w, "app sign-in", err)
		return
	}
	if full {
		fail(w, http.StatusConflict, "you have "+strconv.Itoa(appMax)+" app sign-ins; remove one in My account first")
		return
	}
	a.accountEvent(r, who.UserID, "app_token_created", who.Name+" signed in the app on "+device, map[string]any{"key_id": id, "device": device})
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "device": device, "token": k,
		"expires_after_idle_days": int(appIdle / (24 * time.Hour)),
		"note":                    "Shown only now. Send it as Authorization: Bearer <token> or in the " + APIKeyHeader + " header."})
}

func (a *Auth) listAppTokens(w http.ResponseWriter, r *http.Request, userID int64) {
	rows, err := appTokenRows(r.Context(), a.s.Read(), userID)
	if err != nil {
		serverError(w, "app sign-ins", err)
		return
	}
	defer rows.Close()
	out := []AppTokenView{}
	for rows.Next() {
		var t AppTokenView
		var used sql.NullString
		if err := rows.Scan(&t.ID, &t.Device, &t.Hint, &t.CreatedAt, &used); err != nil {
			serverError(w, "app sign-ins", err)
			return
		}
		t.Hint = "…" + t.Hint
		from := t.CreatedAt
		if used.Valid {
			t.LastUsedAt = &used.String
			from = used.String
		}
		t.ExpiresAt = database.FormatTime(parseTime(from).Add(appIdle))
		out = append(out, t)
	}
	writeJSON(w, http.StatusOK, map[string]any{"app_tokens": out})
}

func (a *Auth) myAppTokens(w http.ResponseWriter, r *http.Request) {
	who, _ := webserver.From(r.Context())
	a.listAppTokens(w, r, who.UserID)
}

func (a *Auth) userAppTokens(w http.ResponseWriter, r *http.Request) {
	if id, ok := a.otherUser(w, r); ok {
		a.listAppTokens(w, r, id)
	}
}

// removeAppToken removes one app sign-in of userID.
func (a *Auth) removeAppToken(w http.ResponseWriter, r *http.Request, userID int64) (string, bool) {
	tid, err := strconv.ParseInt(r.PathValue("tid"), 10, 64)
	if err != nil {
		fail(w, http.StatusNotFound, "no such app sign-in")
		return "", false
	}
	var device string
	var n int64
	err = a.s.WriteCore(r.Context(), func(tx *sql.Tx) error {
		var err error
		device, n, err = deleteAppToken(r.Context(), tx, userID, tid)
		return err
	})
	if err != nil {
		serverError(w, "app sign-ins", err)
		return "", false
	}
	if n == 0 {
		fail(w, http.StatusNotFound, "no such app sign-in")
		return "", false
	}
	return device, true
}

func (a *Auth) removeMyAppToken(w http.ResponseWriter, r *http.Request) {
	if !webserver.RequireStrong(w, r) {
		return
	}
	who, _ := webserver.From(r.Context())
	// As with API keys: a leaked key must not sign the person's apps out.
	if !canManageKeys(who) {
		fail(w, http.StatusForbidden, "sign in to remove an app sign-in; a key cannot remove one")
		return
	}
	if device, ok := a.removeAppToken(w, r, who.UserID); ok {
		a.accountEvent(r, who.UserID, "app_token_removed", who.Name+" removed the app sign-in on "+device, map[string]any{"device": device})
		w.WriteHeader(http.StatusNoContent)
	}
}

func (a *Auth) removeUserAppToken(w http.ResponseWriter, r *http.Request) {
	if !webserver.RequireStrong(w, r) {
		return
	}
	id, ok := a.otherUser(w, r)
	if !ok {
		return
	}
	if device, ok := a.removeAppToken(w, r, id); ok {
		a.accountEvent(r, id, "app_token_removed", byName(r)+" removed "+a.userName(r.Context(), id)+"'s app sign-in on "+device, map[string]any{"device": device})
		w.WriteHeader(http.StatusNoContent)
	}
}

// appExpired says an app sign-in went unused for appIdle.
func appExpired(now time.Time, created string, used sql.NullString) bool {
	last := created
	if used.Valid && used.String > created {
		last = used.String
	}
	return now.Sub(parseTime(last)) > appIdle
}
