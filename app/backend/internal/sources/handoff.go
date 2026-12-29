package sources

import (
	"crypto/rand"
	"encoding/base32"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// A browser add-on hands a signed-in site's cookie to one Source. It holds no
// HolyArrs sign-in: the person makes a short code for that Source on its edit
// screen, the add-on sends the code with the cookie, and the code works once,
// for ten minutes, for that Source only.

const handoffWrong = "that code is wrong or has run out; make a new one for the Source"

const (
	handoffLife   = 10 * time.Minute
	handoffMaxLen = 4096
)

type handoffCode struct {
	source int64
	by     domain.Actor // who made the code; the save is recorded under them
	until  time.Time
}

// handoffCodes keeps the live codes in memory; a restart drops them.
type handoffCodes struct {
	mu    sync.Mutex
	codes map[string]handoffCode
}

func (c *handoffCodes) make(source int64, by domain.Actor, now time.Time) (string, error) {
	b := make([]byte, 10)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	code := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.codes == nil {
		c.codes = map[string]handoffCode{}
	}
	for k, v := range c.codes {
		if v.source == source || now.After(v.until) {
			delete(c.codes, k)
		}
	}
	c.codes[code] = handoffCode{source: source, by: by, until: now.Add(handoffLife)}
	return code, nil
}

// take returns what a code was made for and uses the code up. An 80-bit code
// cannot be guessed over a network, so wrong codes are not counted: a count
// would only let a stranger lock the hand-off for everyone.
func (c *handoffCodes) take(code string, now time.Time) (handoffCode, bool) {
	code = cleanCode(code)
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.codes[code]
	delete(c.codes, code)
	return v, ok && !now.After(v.until)
}

// putBack gives a taken code back when the save failed, unless a newer code
// for that Source was made meanwhile.
func (c *handoffCodes) putBack(code string, v handoffCode) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, o := range c.codes {
		if o.source == v.source {
			return
		}
	}
	c.codes[cleanCode(code)] = v
}

// forget drops the codes of a removed Source, so its number, if used again,
// is not reached through them.
func (c *handoffCodes) forget(source int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, v := range c.codes {
		if v.source == source {
			delete(c.codes, k)
		}
	}
}

// peek says which Source a live code is for, without using it up.
func (c *handoffCodes) peek(code string, now time.Time) (int64, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.codes[cleanCode(code)]
	return v.source, ok && !now.After(v.until)
}

func cleanCode(code string) string {
	return strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(code), " ", ""))
}

func (h *Handlers) handoffRoutes(m *webserver.Router) {
	m.Handle("POST /api/v1/sources/{id}/handoff", webserver.PermSettings, http.HandlerFunc(h.makeHandoff)) // makes the one-time code a browser add-on sends with a site cookie
	m.Handle("POST /api/v1/sources/handoff", webserver.NeedPublic, http.HandlerFunc(h.receiveHandoff))     // a browser add-on sends a site cookie with a one-time code, so the code is the key
}

// takesCookie says a Source signs in to its site with a browser cookie.
func takesCookie(site string) bool {
	if site == "iptorrents" {
		return true
	}
	card := siteCard(site)
	return card != nil && card.Uses == "" && (card.SignIn.Type == "cookie" || card.SignIn.Type == "password")
}

func (h *Handlers) makeHandoff(w http.ResponseWriter, r *http.Request) {
	if !webserver.RequireStrong(w, r) {
		return
	}
	id, ok := sourceID(w, r)
	if !ok {
		return
	}
	var src domain.Source
	if err := database.Get(r.Context(), h.Store.Read(), "sources", id, &src); err != nil {
		sourceError(w, err)
		return
	}
	if src.Format != "site" || !takesCookie(src.Extra[extraSiteKind]) {
		webserver.Fail(w, http.StatusBadRequest, "this Source does not sign in with a browser cookie")
		return
	}
	code, err := h.handoff.make(id, actorOf(r), time.Now())
	if err != nil {
		webserver.Internal(w, "sources", err)
		return
	}
	webserver.WriteJSONNoStore(w, http.StatusOK, map[string]any{"code": code, "expires_in": int(handoffLife.Seconds())})
}

type handoffBody struct {
	Code   string `json:"code"`
	Cookie string `json:"cookie"`
	Agent  string `json:"agent"`
	// Site is the address of the page the cookie was taken from; when sent, it
	// must be the Source's own site, so one site's cookie never reaches another.
	Site string `json:"site"`
}

func (h *Handlers) receiveHandoff(w http.ResponseWriter, r *http.Request) {
	var in handoffBody
	if !webserver.Decode(w, r, &in, "send code (made for the Source), cookie (the browser cookie), and optionally agent (the browser user agent) and site (the address the cookie came from)") {
		return
	}
	cookie := iptCookie(in.Cookie)
	if cookie == "" || len(cookie) > handoffMaxLen {
		webserver.Fail(w, http.StatusBadRequest, "send the site's cookie as one line")
		return
	}
	if len(strings.TrimSpace(in.Agent)) > 500 || strings.ContainsAny(in.Agent, "\r\n") {
		webserver.Fail(w, http.StatusBadRequest, ErrSiteLogin.Error())
		return
	}
	now := time.Now()
	id, ok := h.handoff.peek(in.Code, now)
	if !ok {
		webserver.Fail(w, http.StatusForbidden, handoffWrong)
		return
	}
	var src domain.Source
	if err := database.Get(r.Context(), h.Store.Read(), "sources", id, &src); err != nil {
		sourceError(w, err)
		return
	}
	if src.Format != "site" || !takesCookie(src.Extra[extraSiteKind]) {
		h.handoff.forget(id)
		webserver.Fail(w, http.StatusBadRequest, "this Source no longer signs in with a browser cookie")
		return
	}
	// A cookie from another site keeps the code, so the right one can still be sent.
	site := strings.TrimSpace(in.Site)
	if site != "" && !strings.Contains(site, "://") {
		site = "https://" + site
	}
	if site != "" && !sameSite(siteHost(site), siteHost(src.URL)) {
		webserver.Fail(w, http.StatusBadRequest, "this code is for "+src.Name+" at "+siteHost(src.URL)+"; send the cookie from that site")
		return
	}
	held, ok := h.handoff.take(in.Code, now)
	if !ok || held.source != id {
		webserver.Fail(w, http.StatusForbidden, handoffWrong)
		return
	}
	login := "cookie"
	agent := in.Agent
	change := Input{Name: src.Name, APIKey: cookie, SiteAgent: &agent}
	// IPTorrents also takes user id + passkey, and a password site its
	// password, so they are switched to the cookie; a cookie card signs in only one way.
	if src.Extra[extraSiteKind] == "iptorrents" || passwordLogin(src) {
		change.SiteLogin = &login
	}
	x, err := Change(r.Context(), h.Store, h.Vault, id, change, held.by)
	if err != nil {
		h.handoff.putBack(in.Code, held)
		sourceError(w, err)
		return
	}
	h.PublishSource(x)
	// The Source is checked straight away, so the add-on can say whether searches work.
	h.runTestWith(w, r, x, false, held.by, map[string]any{"name": x.Name}, nil)
}
