package ai

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/HolyArrs/holyarrs/app/backend/internal/ai/mcpkeys"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// toolSpec is one tool: off says why it is hidden from this person ("" when
// shown), run does the work.
type toolSpec struct {
	name, title, about string
	action             bool
	long               bool // a list tool: its answer may hold listPage items
	schema             map[string]any
	off                func(h *Handlers, who webserver.Caller) string
	run                func(h *Handlers, r *http.Request, who webserver.Caller, args map[string]any) (any, error)
	// keep names answer fields this tool keeps through Tidy (a trailer
	// link is the answer, not bulk).
	keep []string
	// outside marks the answer text written outside HolyArrs.
	outside outside
}

// overLimit is a tool's answer when the key is at its actions an hour.
type overLimit struct{ wait time.Duration }

func (overLimit) Error() string { return "over the actions limit" }

// failure is a tool error said to the AI in plain words.
type failure struct{ msg string }

// Error returns the message shown to the client.
func (e failure) Error() string { return e.msg }

func object(props map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

var (
	strProp = func(about string) map[string]any { return map[string]any{"type": "string", "description": about} }
	intProp = func(about string) map[string]any { return map[string]any{"type": "integer", "description": about} }
	tokProp = strProp("Leave out on the first call. Send the confirm_token from the first answer after the person approved it at the approve_at link.")
)

// Who may see a tool.
func mediaOff(h *Handlers, _ webserver.Caller) string {
	for _, p := range []parts.Part{parts.Movies, parts.Shows, parts.Music} {
		if h.partOn(p) {
			return ""
		}
	}
	return "Movies, TV shows and Music are off"
}

// trailersOff hides trailers where the route would refuse every call:
// Movies and TV shows both off (Music has none), or a Kid account.
func trailersOff(h *Handlers, who webserver.Caller) string {
	if !h.partOn(parts.Movies) && !h.partOn(parts.Shows) {
		return "Movies and TV shows are off"
	}
	if who.MaxRating != "" {
		return "trailers do not play for Kid accounts"
	}
	return ""
}

func asksOff(h *Handlers, who webserver.Caller) string {
	if !h.partOn(parts.Wishlist) {
		return "Requests is off"
	}
	return ""
}

func needPerm(p webserver.Perm, base func(*Handlers, webserver.Caller) string) func(*Handlers, webserver.Caller) string {
	return func(h *Handlers, who webserver.Caller) string {
		if why := base(h, who); why != "" {
			return why
		}
		if !who.Has(p) {
			return "this person may not do that"
		}
		return ""
	}
}

func always(*Handlers, webserver.Caller) string { return "" }

// tools lists the tools in a fixed order.
func (h *Handlers) tools() []toolSpec {
	return append([]toolSpec{
		{name: "search_titles", title: "Search titles", about: "Find movies and shows in plain words, like \"funny 90s movies\" or \"space movie from 2014\". Returns Library titles and titles that could be asked for.",
			schema: object(map[string]any{"query": strProp("What to look for, in plain words.")}, "query"), off: mediaOff, run: toolSearch},
		{name: "library_lookup", title: "Look in the Library", about: "Check whether a movie, show or artist is in the Library, by name.",
			schema: object(map[string]any{"name": strProp("The name to look for."), "kind": map[string]any{"type": "string", "enum": []string{"all", "movie", "show", "music"}}}, "name"),
			off:    mediaOff, run: toolLibrary},
		{name: "trailers", title: "Trailers", about: "Playable trailer links for movies and shows, by TMDB id. Links expire; ask again for fresh ones.",
			schema: object(map[string]any{"titles": map[string]any{
				"type": "array", "description": "The titles to look up, 1 to 40, answered in this order.", "minItems": 1, "maxItems": 40,
				"items": object(map[string]any{
					"kind":    map[string]any{"type": "string", "enum": []string{"movie", "show"}},
					"tmdb_id": strProp("The TMDB id, like 693134."),
				}, "kind", "tmdb_id"),
			}}, "titles"), off: trailersOff, run: toolTrailers, keep: []string{"trailers", "url", "mp4_url", "proxy_url"}},
		{name: "calendar", title: "Calendar", about: "What comes out from today through the last day asked for: movies, episodes and albums of the Library, and shows people follow. day is the day it comes out where HolyArrs runs; date is in UTC.",
			schema: object(map[string]any{"days": intProp("How many days ahead, 1 to 60 (default 14). 1 is today and tomorrow."), "page": pageProp}), off: mediaOff, run: toolCalendar, long: true},
		{name: "downloads", title: "Downloads", about: "What is downloading now and how far along it is. Read only.",
			schema: object(map[string]any{}), off: always, run: toolDownloads, outside: downloadsOutside},
		{name: "download_detail", title: "Download detail", about: "Why one download is where it is: its state, last error, the Downloader's numbers and its log lines. The id comes from downloads. Read only.",
			schema: object(map[string]any{"id": intProp("The download's id.")}, "id"), off: needPerm(webserver.PermManageLibrary, always), run: toolDownloadDetail, outside: detailOutside},
		{name: "needs_decision", title: "Needs a decision", about: "Movies, episodes and tracks waiting for a person to decide, and why. Read only.",
			schema: object(map[string]any{}), off: needPerm(webserver.PermManageLibrary, always), run: toolNeedsDecision, outside: decisionOutside},
		{name: "my_asks", title: "My requests", about: "The person's own requests and their state, and how many more they may ask for.",
			schema: object(map[string]any{}), off: asksOff, run: toolMyAsks},
		{name: "health", title: "Health", about: "Whether HolyArrs and the apps it uses are working.",
			schema: object(map[string]any{"detail": map[string]any{"type": "boolean", "description": "Also list each check with its message, each Downloader (reachable, speed, free space) and Library disk space."}}),
			off:    needPerm(webserver.PermManageLibrary, always), run: toolHealth, outside: healthOutside, long: true},
		{name: "list_sources", title: "Sources", about: "Each Source's health, its calls in the last day and its recent failures. Read only.",
			schema: object(map[string]any{}), off: needPerm(webserver.PermManageLibrary, always), run: toolListSources, long: true},
		{name: "library_folders", title: "Library folders", about: "The Library folders movies, shows and music can be added to, with their ids, for ask_for_title's library_folder_id. Read only.",
			schema: object(map[string]any{"kind": map[string]any{"type": "string", "enum": []string{"movie", "show", "music"}, "description": "Only folders of this kind."}}),
			off:    needPerm(webserver.PermManageLibrary, asksOff), run: toolLibraryFolders},
		{name: "ask_for_title", title: "Ask for a title", action: true,
			about: "Ask for a movie or show by its TMDB id. For a show you may choose seasons and episodes; with neither it is the whole show. People who manage the Library may choose the Library folder it lands in (library_folder_id from library_folders); without one it goes to the usual folder. The first call returns a summary and a confirm_token; call again with the token after the person approves it at the approve_at link.",
			schema: object(map[string]any{"tmdb_id": strProp("The TMDB id, like 693134."), "kind": map[string]any{"type": "string", "enum": []string{"movie", "show"}},
				"seasons":           map[string]any{"type": "array", "items": map[string]any{"type": "integer", "minimum": 0}, "maxItems": askPartsMax, "description": "Shows only: whole seasons to ask for, like [1, 2]. 0 is the specials."},
				"episodes":          map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "maxItems": askPartsMax, "description": "Shows only: single episodes to ask for, like [\"S01E01\"]."},
				"library_folder_id": map[string]any{"type": "integer", "minimum": 1, "description": "Optional: the Library folder it lands in, an id from library_folders of the same kind. Leave out for the usual folder."},
				"confirm_token":     tokProp}, "tmdb_id"),
			off: needPerm(webserver.PermAsk, asksOff), run: toolAsk},
		{name: "decide", title: "Decide", action: true,
			about: "Decide what happens to a slot from needs_decision: search again, turn the release down and search again, import the finished file, or stop looking. Stopping, and an import that replaces the file the title has, ask the person to approve first (two calls, like ask_for_title).",
			schema: object(map[string]any{"slot_id": intProp("The slot_id from needs_decision."), "action": map[string]any{"type": "string", "enum": []string{"search", "turn_down", "stop", "import"}},
				"pack":          map[string]any{"type": "boolean", "description": "For an episode in a pack: do it for every episode of the same download."},
				"replace":       map[string]any{"type": "boolean", "description": "Import only: put the file in place of the one the title already has, deleting the old one. Asks the person first."},
				"confirm_token": tokProp}, "slot_id", "action"),
			off: needPerm(webserver.PermManageLibrary, always), run: toolDecide},
	}, listTools()...)
}

// callTool runs one tool; wait is set when the key is over its action limit.
func (h *Handlers) callTool(r *http.Request, who webserver.Caller, name string, args map[string]any) (map[string]any, time.Duration) {
	if strings.HasPrefix(name, "plugin.") {
		return h.callPluginTool(r, who, name, args)
	}
	i := slices.IndexFunc(h.tools(), func(t toolSpec) bool { return t.name == name })
	if i < 0 {
		return toolError("there is no tool called " + clean(name, 60)), 0
	}
	t := h.tools()[i]
	if why := t.off(h, who); why != "" {
		return toolError("this tool is not available: " + why + "."), 0
	}
	if tok := str(args, "confirm_token"); t.action && tok != "" {
		// Only an approved action counts; asking whether it is approved yet
		// costs nothing, but a key at its limit still waits.
		if h.approvedFor(who, tok) {
			if ok, wait := h.Allow(&h.Acts, who.KeyID, ActsPerHour, time.Hour); !ok {
				return nil, wait
			}
		} else if wait := h.Full(&h.Acts, who.KeyID, ActsPerHour, time.Hour); wait > 0 {
			return nil, wait
		}
	}
	out, err := t.run(h, r, who, args)
	var over overLimit
	if errors.As(err, &over) {
		return nil, over.wait
	}
	if err != nil {
		var f failure
		if errors.As(err, &f) {
			return toolError(f.msg), 0
		}
		return toolError("something went wrong; see the HolyArrs log"), 0
	}
	most := listMax
	if t.long {
		most = listPage
	}
	t.outside.redact(out)
	data := tidyKeep(out, 0, most, keepSet(t.keep), false)
	m, ok := data.(map[string]any)
	if !ok {
		m = map[string]any{"items": data}
	}
	t.outside.mark(m)
	return structured(m), 0
}

func structured(m map[string]any) map[string]any {
	text, _ := json.Marshal(m)
	return map[string]any{"content": []any{map[string]any{"type": "text", "text": string(text)}}, "structuredContent": m, "isError": false}
}

// keepSet is a tool's keep list as a lookup (lowercase key names).
func keepSet(keep []string) map[string]bool {
	if len(keep) == 0 {
		return nil
	}
	set := make(map[string]bool, len(keep))
	for _, k := range keep {
		set[strings.ToLower(k)] = true
	}
	return set
}

// callPluginTool runs one plugin tool. A tool that may change things (it
// uses a plugin scope beyond reading) waits for the person's OK on the
// approve page, the same two calls as ask_for_title; reading tools run
// straight away.
func (h *Handlers) callPluginTool(r *http.Request, who webserver.Caller, name string, args map[string]any) (map[string]any, time.Duration) {
	if !h.pluginToolsOn(who) {
		return toolError("this tool is not available: plugin tools are off for this key."), 0
	}
	if h.PluginTools.Changes(name) {
		tok := str(args, "confirm_token")
		if tok != "" && h.approvedFor(who, tok) {
			if ok, wait := h.Allow(&h.Acts, who.KeyID, ActsPerHour, time.Hour); !ok {
				return nil, wait
			}
		} else if tok != "" {
			if wait := h.Full(&h.Acts, who.KeyID, ActsPerHour, time.Hour); wait > 0 {
				return nil, wait
			}
		}
		plain := pluginArgs(args)
		shown, _ := json.Marshal(plain)
		if len(shown) > pluginArgsMax {
			return toolError(fmt.Sprintf("the arguments are too long to show the person for approval; keep them under %d characters", pluginArgsMax)), 0
		}
		summary := map[string]any{"plugin_tool": name, "args": visible(string(shown))}
		out, goAhead, err := h.confirmStep(r, who, name, args, summary)
		if err != nil {
			var f failure
			if errors.As(err, &f) {
				return toolError(f.msg), 0
			}
			return toolError("something went wrong; see the HolyArrs log"), 0
		}
		if !goAhead {
			return structured(out), 0
		}
		args = plain
	} else if ok, wait := h.Allow(&h.Acts, who.KeyID, ActsPerHour, time.Hour); !ok {
		return nil, wait
	}
	out, err := h.PluginTools.Call(r, who, name, args)
	if err != nil {
		return toolError(clean(err.Error(), TextMax)), 0
	}
	text, _ := json.Marshal(out)
	return map[string]any{"content": []any{map[string]any{"type": "text", "text": string(text)}}, "isError": false}, 0
}

// visible writes invisible format characters (bidi marks, zero-width
// spaces) as \uXXXX, so the approve page shows the arguments as they are.
func visible(s string) string {
	var b strings.Builder
	for _, c := range s {
		if unicode.Is(unicode.Cf, c) {
			fmt.Fprintf(&b, `\u%04x`, c)
		} else {
			b.WriteRune(c)
		}
	}
	return b.String()
}

// pluginArgsMax caps a plugin tool's arguments that wait for approval, so
// the person sees all of them.
const pluginArgsMax = 2000

// pluginArgs is a plugin tool's arguments without the confirm_token.
func pluginArgs(args map[string]any) map[string]any {
	out := make(map[string]any, len(args))
	for k, v := range args {
		if k != "confirm_token" {
			out[k] = v
		}
	}
	return out
}

// pluginToolsOn says whether who's key has the Plugin tools box ticked.
func (h *Handlers) pluginToolsOn(who webserver.Caller) bool {
	if h.PluginTools == nil {
		return false
	}
	set, _ := mcpkeys.Parse(who.MCPGroups)
	return slices.Contains(set, mcpkeys.Plugins)
}

func toolError(msg string) map[string]any {
	return map[string]any{"content": []any{map[string]any{"type": "text", "text": msg}}, "isError": true}
}

// refused says why the key's tick boxes do not cover method on path, ""
// when they do.
func refused(who webserver.Caller, method, path string) string {
	route, _, _ := strings.Cut(path, "?")
	set, _ := mcpkeys.Parse(who.MCPGroups)
	if mcpkeys.Allows(set, method, route) {
		return ""
	}
	g, ok := mcpkeys.GroupFor(method, route)
	if !ok {
		return "This key can't do that."
	}
	return "This key can't " + g.Label() + ". The owner can turn it on in Settings → AI Apps."
}

// call runs one app route as who with only scope, the way the app would,
// once the key's tick boxes allow it.
func (h *Handlers) call(r *http.Request, who webserver.Caller, scope, method, path string, body any) (int, any) {
	if why := refused(who, method, path); why != "" {
		return http.StatusForbidden, map[string]any{"error": why}
	}
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	who.Scopes = []string{scope}
	req := httptest.NewRequestWithContext(webserver.ContextWith(r.Context(), who), method, path, rd)
	req.RemoteAddr, req.Host = r.RemoteAddr, r.Host
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	if h.Inner == nil {
		return http.StatusServiceUnavailable, nil
	}
	h.Inner.ServeHTTP(rec, req)
	var v any
	_ = json.Unmarshal(rec.Body.Bytes(), &v)
	return rec.Code, v
}

// read is call for a GET that must answer 200.
func (h *Handlers) read(r *http.Request, who webserver.Caller, path string) (any, error) {
	code, v := h.call(r, who, webserver.ScopeRead, http.MethodGet, path, nil)
	if code != http.StatusOK {
		return nil, failure{routeError(code, v)}
	}
	return v, nil
}

// routeError says why a route refused, in its own words when it gave any.
func routeError(code int, v any) string {
	if m, ok := v.(map[string]any); ok {
		if s, ok := m["error"].(string); ok && s != "" {
			return clean(s, TextMax)
		}
	}
	return fmt.Sprintf("HolyArrs answered %d", code)
}

func str(args map[string]any, k string) string {
	switch v := args[k].(type) {
	case string:
		return strings.TrimSpace(v)
	case float64:
		return strconv.FormatInt(int64(v), 10)
	}
	return ""
}

func num(args map[string]any, k string) int64 {
	n, _ := strconv.ParseInt(str(args, k), 10, 64)
	return n
}

// flagArg is a boolean argument as 1 or "", for a token's binding key.
func flagArg(args map[string]any, k string) string {
	if b, ok := args[k].(bool); ok && b {
		return "1"
	}
	return ""
}

// toolSearch is the plain-words search. A plain name is looked up outside
// the Library the way the Search page does, as movies and shows. When an
// outside lookup fails (the metadata server down, say) and nothing else
// was found, that is an error, so an empty list never reads as "no such
// title"; whatever was found still comes back, with metadata_unavailable
// set.
func toolSearch(h *Handlers, r *http.Request, who webserver.Caller, args map[string]any) (any, error) {
	q := clean(str(args, "query"), 200)
	if q == "" {
		return nil, failure{"send a query"}
	}
	v, err := h.read(r, who, "/api/v1/search?q="+url.QueryEscape(q))
	out, ok := v.(map[string]any)
	if err != nil || !ok {
		return v, err
	}
	why, _ := out["note"].(string)
	titles, _ := out["titles"].([]any)
	found := len(titles) > 0
	if query, _ := out["query"].(map[string]any); query["plain"] == true {
		for _, l := range []struct {
			part      parts.Part
			path, key string
		}{{parts.Movies, "/api/v1/titles/lookup?term=", "movies"}, {parts.Shows, "/api/v1/shows/lookup?term=", "shows"}} {
			if !h.partOn(l.part) {
				continue
			}
			v, err := h.read(r, who, l.path+url.QueryEscape(q))
			m, _ := v.(map[string]any)
			switch {
			case err != nil:
				why = err.Error()
			case m["source_off"] == true: // lookups are off on this install
				why, _ = m["note"].(string)
			default:
				out["more_"+l.key] = m[l.key]
				found = true
			}
		}
	}
	if why == "" {
		return out, nil
	}
	log.Printf("ai: search_titles could not look outside the Library: %s", why)
	if !found {
		return nil, failure{why}
	}
	out["metadata_unavailable"], out["note"] = true, why
	return out, nil
}

func toolLibrary(h *Handlers, r *http.Request, who webserver.Caller, args map[string]any) (any, error) {
	n := str(args, "name")
	if n == "" {
		return nil, failure{"send a name"}
	}
	kind := str(args, "kind")
	if kind == "" {
		kind = "all"
	}
	return h.read(r, who, "/api/v1/library/search?q="+url.QueryEscape(clean(n, 200))+"&kind="+url.QueryEscape(kind))
}

func toolNeedsDecision(h *Handlers, r *http.Request, who webserver.Caller, _ map[string]any) (any, error) {
	return h.read(r, who, "/api/v1/needs-decision")
}

// toolMyAsks is the person's own requests only: other people's requests
// stay off AI connections.
func toolMyAsks(h *Handlers, r *http.Request, who webserver.Caller, _ map[string]any) (any, error) {
	v, err := h.read(r, who, "/api/v1/asks?mine=1")
	if err != nil {
		return nil, err
	}
	out := map[string]any{"asks": v}
	if m, ok := v.(map[string]any); ok {
		out["asks"] = m["asks"]
	}
	if who.Has(webserver.PermAsk) {
		if l, err := h.read(r, who, "/api/v1/asks/limit"); err == nil {
			out["limit"] = l
		}
	}
	return out, nil
}

// confirmStep is the first or second call of an action. The first returns
// a token and a link; the person opens the link while signed in to
// HolyArrs and approves. Only then does a second call with the token go
// ahead: the AI app holding the token cannot approve its own action.
func (h *Handlers) confirmStep(r *http.Request, who webserver.Caller, tool string, args map[string]any, summary map[string]any) (map[string]any, bool, error) {
	// The key binds the token to the exact call: a decide token fits that
	// slot, choice and flags only. Older tools leave the last four empty.
	key := strings.Join([]string{
		tool, str(args, "tmdb_id"), str(args, "kind"), str(args, "ask_id"), str(args, "note"),
		str(args, "slot_id"), str(args, "action"), flagArg(args, "pack"), flagArg(args, "replace"),
		str(args, "choice"), str(args, "library_folder_id"),
	}, "|")
	if strings.HasPrefix(tool, "plugin.") {
		// A plugin tool's arguments are its own: the token binds all of
		// them (encoding/json sorts the keys).
		b, _ := json.Marshal(pluginArgs(args))
		sum := sha256.Sum256(b)
		key = tool + "|" + hex.EncodeToString(sum[:])
	}
	now := h.clock()
	h.mu.Lock()
	defer h.mu.Unlock()
	h.dropExpired(now)
	link := approveURL(r)
	tok := str(args, "confirm_token")
	if tok == "" {
		if len(h.tokens) >= tokensMax {
			return nil, false, failure{"too many actions are waiting; try again in a few minutes"}
		}
		// One key can't crowd out everyone else, or bury the person's
		// approve page.
		waiting := 0
		for _, t := range h.tokens {
			if t.key == who.KeyID && !t.approved {
				waiting++
			}
		}
		if waiting >= waitingPerKey {
			return nil, false, failure{"too many actions from this key are waiting; the person approves or denies them in HolyArrs first"}
		}
		b := make([]byte, 16)
		_, _ = rand.Read(b)
		tok = hex.EncodeToString(b)
		shown := map[string]any{}
		for k, v := range summary {
			shown[k] = v
		}
		h.tokens[tok] = token{user: who.UserID, key: who.KeyID, tool: tool, args: key, until: now.Add(confirmFor),
			shown: shown, client: keyName(who, h.clients[who.KeyID]), made: now}
		summary["confirm_token"] = tok
		summary["expires_in_s"] = int(confirmFor.Seconds())
		summary["approve_at"] = link
		summary["next"] = "Show this to the person and give them the approve_at link to approve it in HolyArrs; after they have, call " + tool + " again with the same arguments and this confirm_token."
		return summary, false, nil
	}
	t, ok := h.tokens[tok]
	if !ok || t.user != who.UserID || t.key != who.KeyID {
		return nil, false, failure{"that confirm_token is unknown, used, denied or expired; call again without it to get a new one"}
	}
	if t.tool != tool || t.args != key {
		return nil, false, failure{"that confirm_token was given for something else; call again without it"}
	}
	if !t.approved {
		return nil, false, failure{"the person has not approved this yet; ask them to open " + link + " while signed in to HolyArrs and approve it, then call again with the same confirm_token"}
	}
	delete(h.tokens, tok)
	return nil, true, nil
}

func toolAsk(h *Handlers, r *http.Request, who webserver.Caller, args map[string]any) (any, error) {
	id := str(args, "tmdb_id")
	if id == "" || len(id) > 12 || strings.Trim(id, "0123456789") != "" {
		return nil, failure{"send tmdb_id as digits, like 693134"}
	}
	kind := str(args, "kind")
	if kind == "" {
		kind = "movie"
	}
	if kind != "movie" && kind != "show" {
		return nil, failure{"kind is movie or show"}
	}
	if p, _ := parts.ForTitleKind(kind); !h.partOn(p) {
		return nil, failure{p.Label() + " is off"}
	}
	seasons, episodes, err := askParts(args)
	if err != nil {
		return nil, err
	}
	choice := partCodes(seasons, episodes)
	if kind == "movie" && choice != "" {
		return nil, failure{"a movie has no seasons or episodes; send kind show"}
	}
	// Always set here, never taken from the app: the token binds it.
	delete(args, "choice")
	summary := map[string]any{"tmdb_id": id, "kind": kind}
	if choice != "" {
		args["choice"], summary["choice"] = choice, choice
	}
	folder, folderName, err := h.askFolderPick(r, who, args, kind)
	if err != nil {
		return nil, err
	}
	if folder != 0 {
		summary["library_folder_id"], summary["library_folder"] = folder, folderName
	}
	if str(args, "confirm_token") == "" {
		// The details page first, then the lookup the add screens use.
		lookup := map[string]string{"movie": "/api/v1/titles/lookup?term=tmdb:", "show": "/api/v1/shows/lookup?term=tmdb:"}[kind]
		for _, path := range []string{"/api/v1/metadata/" + kind + "/" + id, lookup + id} {
			v, err := h.read(r, who, path)
			if m, ok := v.(map[string]any); ok && m["name"] == nil {
				for _, k := range []string{"movies", "shows", "results"} {
					if l, ok := m[k].([]any); ok && len(l) > 0 {
						v = l[0]
					}
				}
			}
			if m, ok := v.(map[string]any); ok && err == nil && m["name"] != nil {
				if known, ok := m["seasons"].([]any); ok && len(known) > 0 {
					if err := partsExist(seasons, episodes, known); err != nil {
						return nil, err
					}
				}
				for _, k := range []string{"name", "year", "overview"} {
					if m[k] != nil {
						summary[k] = m[k]
					}
				}
				break
			}
		}
		if summary["name"] == nil {
			summary["note"] = "The name could not be looked up; check the TMDB id with the person."
		}
		what := "this " + kind
		if choice != "" {
			what = choice + " of this show"
		}
		summary["will_do"] = "Ask for " + what + " as " + who.Name + "."
		if folder != 0 {
			summary["will_do"] = "Ask for " + what + " as " + who.Name + ", into the Library folder " + folderName + "."
		}
	}
	out, goAhead, err := h.confirmStep(r, who, "ask_for_title", args, summary)
	if err != nil || !goAhead {
		return out, err
	}
	body := map[string]any{"id": "tmdb:" + id, "kind": kind}
	if len(seasons) > 0 {
		body["seasons"] = seasons
	}
	if len(episodes) > 0 {
		body["episodes"] = episodes
	}
	if folder != 0 {
		body["library_folder_id"] = folder
	}
	code, v := h.call(r, who, webserver.ScopeWrite, http.MethodPost, "/api/v1/asks", body)
	return h.acted(r, who, "ask_for_title", args, "ai_ask_made", "asked for", code, v)
}

var decideActions = []string{"search", "turn_down", "stop", "import"}

// decideNeedsOK says a choice waits for the person: stopping, and an
// import that replaces the file the title already has (the old file is
// deleted).
func decideNeedsOK(args map[string]any) bool {
	a := str(args, "action")
	return a == "stop" || (a == "import" && args["replace"] == true)
}

// toolDecide runs a choice for a slot from needs_decision. Stopping asks
// the person first, the same two calls as ask_for_title; the other choices
// run straight away, behind the key's Control box.
func toolDecide(h *Handlers, r *http.Request, who webserver.Caller, args map[string]any) (any, error) {
	id := num(args, "slot_id")
	if id <= 0 {
		return nil, failure{"send slot_id, the number of a slot from needs_decision"}
	}
	action := str(args, "action")
	if !slices.Contains(decideActions, action) {
		return nil, failure{"action is search, turn_down, stop or import"}
	}
	needOK := decideNeedsOK(args)
	if tok := str(args, "confirm_token"); tok != "" && !needOK {
		return nil, failure{"only stopping, or an import that replaces a file, waits for the person's OK; call again without the token"}
	}
	// The slot first, so the approve page and History name the title.
	v, err := h.read(r, who, "/api/v1/needs-decision")
	if err != nil {
		return nil, err
	}
	slot := decisionSlot(v, id)
	if slot == nil {
		return nil, failure{"that slot does not need a decision"}
	}
	title, _ := slot["title"].(string)
	if title == "" {
		title = "a title"
	}
	args["title"] = title
	if needOK {
		will := "Stop looking for " + title + "."
		if action == "import" {
			will = "Import the finished file for " + title + " and delete the file it has now."
		}
		summary := map[string]any{"slot_id": id, "action": action, "title": title, "why": slot["why"], "will_do": will}
		out, goAhead, err := h.confirmStep(r, who, "decide", args, summary)
		if err != nil || !goAhead {
			return out, err
		}
	}
	if !needOK {
		// A choice that runs straight away counts toward the key's actions
		// an hour, the same as an approved one (that one counted on its
		// approved call). Taken here, once the input is good, in one step.
		if ok, wait := h.Allow(&h.Acts, who.KeyID, ActsPerHour, time.Hour); !ok {
			return nil, overLimit{wait}
		}
	}
	code, v := h.call(r, who, webserver.ScopeWrite, http.MethodPost,
		fmt.Sprintf("/api/v1/needs-decision/%d/decide", id),
		map[string]any{"action": action, "pack": args["pack"] == true, "replace": action == "import" && args["replace"] == true})
	return h.acted(r, who, "decide", args, "ai_decide_made", "decided on", code, v)
}

// decisionSlot finds one slot of the needs-decision list by its id.
func decisionSlot(v any, id int64) map[string]any {
	m, _ := v.(map[string]any)
	items, _ := m["items"].([]any)
	for _, it := range items {
		s, _ := it.(map[string]any)
		if sid, _ := s["slot_id"].(float64); int64(sid) == id {
			return s
		}
	}
	return nil
}

// acted writes the action to History and answers it.
func (h *Handlers) acted(r *http.Request, who webserver.Caller, tool string, args map[string]any, kind, did string, code int, v any) (any, error) {
	ok := code >= 200 && code < 300
	name := ""
	var titleID *int64
	askID := int64(0)
	if m, isMap := v.(map[string]any); isMap {
		if ask, isAsk := m["ask"].(map[string]any); isAsk {
			name, _ = ask["name"].(string)
			if f, isNum := ask["id"].(float64); isNum {
				askID = int64(f)
			}
			if f, isNum := ask["title_id"].(float64); isNum && f > 0 {
				t := int64(f)
				titleID = &t
			}
		}
	}
	if name == "" {
		// A decision names its title in the arguments, so History reads it out.
		if s, ok := args["title"].(string); ok && s != "" {
			name = s
		}
	}
	if name == "" {
		name = "a title"
	}
	logged := map[string]any{}
	for k, val := range args {
		if k != "confirm_token" {
			logged[k] = Tidy(val, 4)
		}
	}
	if b, _ := json.Marshal(logged); len(b) > argsLogLimit {
		logged = map[string]any{"cut": true}
	}
	client := h.clientOf(who.KeyID)
	summary := fmt.Sprintf("AI (%s, key %s) %s %s for %s", client, clean(who.KeyLabel, 64), did, clean(name, 120), who.Name)
	data := map[string]any{"key_id": who.KeyID, "key": clean(who.KeyLabel, 64), "client": client, "tool": tool, "args": logged, "ok": ok}
	if askID > 0 {
		data["ask_id"] = askID
	}
	if !ok {
		kind = "ai_action_failed"
		summary = fmt.Sprintf("AI (%s, key %s) could not use %s for %s", client, clean(who.KeyLabel, 64), tool, who.Name)
		data["error"] = routeError(code, v)
	}
	_ = h.Store.AddEvent(r.Context(), &domain.Event{Actor: domain.Actor{Kind: "ai", ID: who.UserID}, Kind: kind, TitleID: titleID, Summary: summary, Data: data})
	if !ok {
		return nil, failure{routeError(code, v)}
	}
	return map[string]any{"done": true, "result": v}, nil
}
