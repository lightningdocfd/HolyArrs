package hooks

import (
	"bytes"
	"encoding/json"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// PageCSP is sent with every plugin page file. The sandbox gives the page an
// opaque origin: it can't read HolyArrs' cookies or storage, can't call the
// API (connect-src 'none') and talks to HolyArrs only by postMessage, which
// the bridge checks against the plugin's scopes.
const PageCSP = "sandbox allow-scripts allow-forms; default-src 'none'; script-src 'self' 'unsafe-inline'; " +
	"style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; media-src 'self' blob:; font-src 'self' data:; " +
	"connect-src 'none'; form-action 'none'; base-uri 'none'; frame-ancestors 'self'"

func (h *Handlers) pages(w http.ResponseWriter, r *http.Request) {
	who, _ := webserver.From(r.Context())
	ps := []PluginPage{}
	var pins map[string]map[string]Place
	if h.Pinned != nil {
		pins = h.Pinned()
	}
	for _, p := range h.Reg.Pages() {
		if !h.mayOpen(who, p.Plugin, p.ID) {
			continue
		}
		if h.Name != nil {
			p.PluginName = h.Name(p.Plugin)
		}
		if at, ok := pins[p.Plugin][p.ID]; ok {
			p.Pinned = true
			if at.Section != "" {
				p.Place = &at
			}
		}
		if who.Role == webserver.RoleOwner && h.Access != nil {
			p.For, p.Kids = h.Access(p.Plugin, p.ID)
		}
		ps = append(ps, p)
	}
	webserver.WriteJSONNoStore(w, http.StatusOK, map[string]any{"pages": ps})
}

// openPage gives a short-lived address for one plugin page; the sandboxed
// frame loads its files from there. While the page stays open the app
// sends that address's token back as keep, so it goes on working.
func (h *Handlers) openPage(w http.ResponseWriter, r *http.Request) {
	pl, pg := r.PathValue("plugin"), r.PathValue("page")
	p, ok := h.Reg.page(pl, pg)
	who, _ := webserver.From(r.Context())
	if !ok || h.Viewer == nil || !h.Reg.granted(pl, "pages.add") || !h.mayOpen(who, pl, pg) {
		webserver.Fail(w, http.StatusNotFound, "no such plugin page")
		return
	}
	var in struct {
		Keep string `json:"keep"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&in) // opening sends no body
	link := stream{plugin: pl, ref: pg, person: who.UserID, viewer: h.Viewer(r)}
	tok, until := in.Keep, time.Time{}
	if tok == "" {
		tok, until = h.pageToks.add(link)
	} else if until, ok = h.pageToks.renew(tok, link); !ok {
		webserver.Fail(w, http.StatusNotFound, "this page has ended; open it again")
		return
	}
	webserver.WriteJSONNoStore(w, http.StatusOK, map[string]any{"url": "/api/v1/plugin-page-files/" + tok + "/" + p.File, "expires": until})
}

// Viewer is the person a page file is asked for.
type Viewer struct {
	ID    int64 `json:"id"`
	Owner bool  `json:"owner"`
}

// pageFile hands one file of a plugin page, fetched from the plugin, while the
// person who opened the page is signed in and may still open it.
func (h *Handlers) pageFile(w http.ResponseWriter, r *http.Request) {
	at, ok := h.pageToks.open(r.PathValue("token"))
	var who webserver.Caller
	if ok {
		who, ok = at.viewer()
	}
	pl := at.plugin
	// A plugin that just started has not told its pages yet.
	if _, there := h.Reg.page(pl, at.ref); !there {
		ok = false
	}
	if !ok || !h.Reg.granted(pl, "pages.add") || !h.mayOpen(who, pl, at.ref) {
		pageFailed(w, r, "this page has ended; open it again")
		return
	}
	f := r.PathValue("path")
	if !safeFile(f) {
		pageFailed(w, r, "no such file")
		return
	}
	if !h.mayLoad(who, pl, at.ref, f) {
		pageFailed(w, r, "your account may not do this; ask the owner")
		return
	}
	ask := map[string]any{"path": f}
	// Who is looking, for a plugin that may know the people anyway. It comes
	// from the sign-in behind the page's address, so a page can't make it up.
	if who.UserID != 0 && h.Reg.granted(pl, "requests.users.read") {
		ask["viewer"] = Viewer{ID: who.UserID, Owner: who.IsOwner()}
	}
	raw, err := h.Reg.Broker.Call(r.Context(), pl, Pages, "file", ask, 10*time.Second)
	var a FeedAnswer
	if err != nil || json.Unmarshal(raw, &a) != nil || a.Status != http.StatusOK || len(a.Body) > feedMax {
		pageFailed(w, r, "no such file")
		return
	}
	w.Header().Set("Content-Security-Policy", PageCSP)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// The sandbox gives the page an opaque origin, so to the browser every
	// file the page loads from here is cross-origin: CORP same-origin would
	// block its scripts, styles and pictures, and fonts and module scripts
	// (CORS requests, Origin: null) need Allow-Origin. Opening these to any
	// origin gives nothing away: the file is reached only through the
	// short-lived token in the path, no cookie is read here, and the answer
	// is the plugin's own page file.
	w.Header().Set("Cross-Origin-Resource-Policy", "cross-origin")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", pageType(f))
	if path.Ext(f) == ".html" {
		a.Body = withThemeKit(a.Body)
	}
	_, _ = w.Write(a.Body)
}

// pageFailed answers a page file that can't be had. The frame's own page gets a
// small dark or light page the frame may show, in the theme from its address:
// the app's no-frame headers would make the browser show its own light error
// page in the middle of a dark app (Safari can't tell the app the frame failed).
// It stays a 404 with no script. Every other file gets the plain JSON error.
func pageFailed(w http.ResponseWriter, r *http.Request, msg string) {
	if r.Header.Get("Sec-Fetch-Dest") != "iframe" {
		webserver.Fail(w, http.StatusNotFound, msg)
		return
	}
	scheme, bg, fg := "light", "#ffffff", "#1d1d1f"
	if r.URL.Query().Get("theme") == "dark" {
		scheme, bg, fg = "dark", "#0b0b0c", "#f5f5f7"
	}
	hd := w.Header()
	hd.Del("X-Frame-Options")
	hd.Set("Content-Security-Policy", "sandbox; default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'self'")
	hd.Set("Content-Type", "text/html; charset=utf-8")
	hd.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNotFound)
	_, _ = io.WriteString(w, `<!doctype html><meta charset="utf-8"><meta name="color-scheme" content="`+scheme+`"><style>html{background:`+bg+`;color:`+fg+`;font:15px/1.5 system-ui,sans-serif}body{margin:24px}</style><p>`+html.EscapeString(msg)+`</p>`)
}

// pageType picks the type by name only, never from the plugin's word.
func pageType(f string) string {
	switch path.Ext(f) {
	case ".html":
		return "text/html; charset=utf-8"
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".woff2":
		return "font/woff2"
	case ".json":
		return "application/json"
	}
	return "application/octet-stream"
}

// bridge runs one API call a plugin page asked for by postMessage, as the
// plugin itself: the Gate holds it to the plugin's scopes, whoever is
// signed in.
func (h *Handlers) bridge(w http.ResponseWriter, r *http.Request) {
	pl := r.PathValue("plugin")
	who, ok := webserver.From(r.Context())
	if !ok || who.Via == "plugin" || who.KeyID != 0 {
		webserver.Fail(w, http.StatusForbidden, "plugin pages are used from a signed-in session")
		return
	}
	if !h.hasPages(who, pl) || h.AsPlugin == nil || h.BridgeAllowed == nil {
		webserver.Fail(w, http.StatusNotFound, "no such plugin page")
		return
	}
	var in struct {
		Method string          `json:"method"`
		Path   string          `json:"path"`
		Body   json.RawMessage `json:"body,omitempty"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&in); err != nil ||
		!strings.HasPrefix(in.Path, "/api/v1/") || strings.Contains(in.Path, "..") || strings.Contains(in.Path, "//") {
		webserver.Fail(w, http.StatusBadRequest, `send {"method": "GET", "path": "/api/v1/..."}`)
		return
	}
	// A page never gets a stream link or a way to make one: the app's own
	// player asks for it (play) and shows the video itself.
	if strings.HasPrefix(in.Path, "/api/v1/plugin-hooks/stream") || strings.HasPrefix(in.Path, "/api/v1/plugin-stream/") || strings.HasPrefix(in.Path, "/api/v1/plugin-pages/") {
		webserver.Fail(w, http.StatusNotFound, "no such plugin page")
		return
	}
	switch in.Method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete:
	default:
		webserver.Fail(w, http.StatusBadRequest, "method must be GET, POST, PUT or DELETE")
		return
	}
	req := httptest.NewRequestWithContext(r.Context(), in.Method, in.Path, bytes.NewReader(in.Body))
	req.RemoteAddr = r.RemoteAddr // the person's own address, never loopback
	if len(in.Body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	// Both must hold: the plugin its scope and the person the route's own
	// permission, so a page can't lift a low-rights person (A5 overlap).
	if err := h.BridgeAllowed(pl, who, req); err != nil {
		webserver.Fail(w, http.StatusForbidden, err.Error())
		return
	}
	resp, err := h.AsPlugin(pl, req)
	if err != nil {
		webserver.Fail(w, http.StatusForbidden, err.Error())
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, feedMax))
	var v any
	if json.Unmarshal(body, &v) != nil {
		v = nil
	}
	webserver.WriteJSONNoStore(w, http.StatusOK, map[string]any{"status": resp.StatusCode, "body": v})
}

// mayOpen says whether who may open one page: the owner always; admins or
// everyone signed in when the owner said so; someone with an age limit only
// when the owner also let kids in.
func (h *Handlers) mayOpen(who webserver.Caller, pl, pg string) bool {
	if who.Role == webserver.RoleOwner {
		return true
	}
	if who.Role == "" || h.Access == nil {
		return false
	}
	allow, kids := h.Access(pl, pg)
	if who.MaxRating != "" {
		return allow == "everyone" && kids
	}
	return allow == "everyone" || allow == "admins" && who.Role == webserver.RoleAdmin
}

// mayLoad says whether who may load file f from the opened page pg: every file
// of the plugin, except the start of another page they may not open.
func (h *Handlers) mayLoad(who webserver.Caller, pl, pg, f string) bool {
	other := false
	for _, p := range h.Reg.Pages() {
		if p.Plugin != pl || !strings.EqualFold(p.File, f) {
			continue
		}
		if p.ID == pg || h.mayOpen(who, pl, p.ID) {
			return true
		}
		other = true
	}
	return !other
}

// hasPages says whether pl holds pages.add and has a page who may open.
func (h *Handlers) hasPages(who webserver.Caller, pl string) bool {
	for _, p := range h.Reg.Pages() {
		if p.Plugin == pl && h.mayOpen(who, pl, p.ID) {
			return true
		}
	}
	return false
}

// play makes the stream link for the app's own player, which the app's page
// (not the plugin page) asks for after a plugin page called play({file_id}).
// The link goes back to the app's page only and plays with the person's own
// session (see streamFile). The plugin must hold media.stream and pages.add, the
// file be inside a folder it was given, and the person be one who may use
// the route and has no age limit.
func (h *Handlers) play(w http.ResponseWriter, r *http.Request) {
	pl := r.PathValue("plugin")
	who, ok := webserver.From(r.Context())
	if !ok || who.Via == "plugin" || who.KeyID != 0 || who.UserID == 0 {
		webserver.Fail(w, http.StatusForbidden, "plugin pages are used from a signed-in session")
		return
	}
	if !h.hasPages(who, pl) || !h.Reg.granted(pl, "pages.add") || h.BridgeAllowed == nil {
		webserver.Fail(w, http.StatusNotFound, "no such plugin page")
		return
	}
	if scope := "media.stream"; !h.Reg.granted(pl, scope) {
		webserver.Fail(w, http.StatusForbidden, "this plugin was not given the "+scope+" permission")
		return
	}
	probe := httptest.NewRequestWithContext(r.Context(), http.MethodPost, "/api/v1/plugin-hooks/stream", nil)
	if err := h.BridgeAllowed(pl, who, probe); err != nil {
		webserver.Fail(w, http.StatusForbidden, err.Error())
		return
	}
	if who.MaxRating != "" {
		webserver.Fail(w, http.StatusForbidden, "your account may not do this; ask the owner")
		return
	}
	var in struct {
		FileID int64 `json:"file_id"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&in); err != nil || in.FileID <= 0 {
		webserver.Fail(w, http.StatusBadRequest, `send {"file_id": 123}`)
		return
	}
	if h.StreamFile == nil {
		webserver.Fail(w, http.StatusServiceUnavailable, "not available")
		return
	}
	if _, err := h.StreamFile(r.Context(), pl, in.FileID); err != nil {
		webserver.Fail(w, http.StatusForbidden, err.Error())
		return
	}
	tok, until := h.Reg.streams.add(stream{plugin: pl, ref: strconv.FormatInt(in.FileID, 10), person: who.UserID})
	webserver.WriteJSONNoStore(w, http.StatusOK, map[string]any{"url": "/api/v1/plugin-stream/" + tok, "expires": until})
}
