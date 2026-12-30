package accounts

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// TestEveryRouteMappedOrClosedForPlugins: a new route fails here until
// someone decides whether a plugin may call it.
func TestEveryRouteMappedOrClosedForPlugins(t *testing.T) {
	for _, r := range allRoutes(t) {
		_, mapped := PluginScopes[r]
		closed := PluginClosed[r]
		if mapped == closed {
			t.Errorf("%s: list it in exactly one of the plugin scope map or the closed list (plugin_scopes.json)", r)
		}
	}
	for r := range PluginClosed {
		if _, ok := PluginScopes[r]; ok {
			t.Errorf("%s: closed and mapped at once", r)
		}
	}
}

// TestClosedAreasNeverMapped keeps the parts that keep control out of reach
// at any scope count.
func TestClosedAreasNeverMapped(t *testing.T) {
	closedPrefixes := []string{
		"/api/v1/plugins", "/api/v1/plugin-images", "/api/v1/auth", "/api/v1/users", "/api/v1/my/",
		"/api/v1/settings", "/api/v1/app/", "/api/v1/parts", "/api/v1/stages", "/api/v1/backups",
		"/api/v1/migrate", "/api/v1/bridges", "/api/v1/mcp", "/mcp", "/live", "/api/v1/openapi",
		"/api/v1/logs/", "/api/v1/support", "/sonarr/", "/radarr/", "/oauth", "/.well-known",
	}
	for r := range PluginScopes {
		_, path, _ := strings.Cut(r, " ")
		for _, p := range closedPrefixes {
			if strings.HasPrefix(path, p) {
				t.Errorf("%s is mapped to %s but sits in a closed area", r, PluginScopes[r])
			}
		}
		if strings.HasSuffix(path, "/restart") || strings.HasSuffix(path, "/test") {
			t.Errorf("%s is mapped but restarts or tests a connection", r)
		}
	}
}

// TestPluginScopeCatalog: about 90 names, each in one of the 12 groups.
func TestPluginScopeCatalog(t *testing.T) {
	list := PluginScopeList()
	if len(list) < 80 {
		t.Fatalf("only %d plugin scopes", len(list))
	}
	if len(PluginGroups()) != 12 {
		t.Fatalf("%d groups, want 12", len(PluginGroups()))
	}
	for _, s := range list {
		if PluginScopeGroup(s) == "" {
			t.Errorf("%s has no group", s)
		}
	}
}

func TestPluginScopeTree(t *testing.T) {
	for _, c := range []struct {
		held []string
		need string
		want bool
	}{
		{[]string{"library.read"}, "library.read", true},
		{[]string{"library.read"}, "library.music.read", true},
		{[]string{"library.music.read"}, "library.read", false},
		{[]string{"library.read"}, "library.change", false},
		{[]string{"library.change"}, "library.read", false},
		{[]string{"library.read"}, "libraryx.read", false},
		{[]string{"library.music.read"}, "library.metadata.read", false},
		{[]string{"downloads.control"}, "downloads.clients.control", true},
		{nil, "library.read", false},
		{[]string{"library.read"}, "", false},
	} {
		if got := PluginScopesCover(c.held, c.need); got != c.want {
			t.Errorf("held %v need %q: got %v want %v", c.held, c.need, got, c.want)
		}
	}
}

func TestValidPluginScope(t *testing.T) {
	for _, c := range []struct {
		s    string
		want bool
	}{
		{"library.read", true},
		{"library.music.read", true},
		{"files.read", true}, // a parent of files.folders.read
		{"network.forward", true},
		{"settings.read", false},
		{"plugins.change", false},
		{"auth.read", false},
		{"library", false},
		{"", false},
		{"library.read.extra", false},
		{"LIBRARY.read", false},
	} {
		if got := ValidPluginScope(c.s); got != c.want {
			t.Errorf("%q: got %v want %v", c.s, got, c.want)
		}
	}
}

func TestPluginTokens(t *testing.T) {
	tok := IssuePluginToken("demo", []string{"library.read"})
	if tok == "" {
		t.Fatal("no token")
	}
	who, ok := pluginCaller(tok)
	if !ok || who.Via != "plugin" || who.PluginID != "demo" {
		t.Fatalf("caller %+v %v", who, ok)
	}
	again := IssuePluginToken("demo", []string{"library.read"})
	if _, ok := pluginCaller(tok); ok {
		t.Error("old token still works after a new start")
	}
	RevokePluginToken("demo")
	if _, ok := pluginCaller(again); ok {
		t.Error("token works after stop")
	}
	if _, ok := pluginCaller(""); ok {
		t.Error("empty token accepted")
	}
}

// TestGatePluginCaller: a plugin reaches only routes its scopes cover,
// whatever its role, and never a closed or unknown route.
func TestGatePluginCaller(t *testing.T) {
	mux := http.NewServeMux()
	ok := func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusTeapot) }
	for _, p := range []string{"GET /api/v1/titles", "GET /api/v1/titles/{id}/albums", "GET /api/v1/settings/ui", "POST /api/v1/auth/password", "GET /api/v1/made-up"} {
		mux.HandleFunc(p, ok)
	}
	g := Gate(mux)
	IssuePluginToken("demo", []string{"library.read"})
	t.Cleanup(func() { RevokePluginToken("demo") })
	plugin := webserver.Caller{Via: "plugin", PluginID: "demo", Scopes: []string{"library.read"}}
	for _, c := range []struct {
		method, path string
		want         int
	}{
		{"GET", "/api/v1/titles", http.StatusTeapot},
		{"GET", "/api/v1/settings/ui", http.StatusForbidden},
		{"POST", "/api/v1/auth/password", http.StatusForbidden},
		{"GET", "/api/v1/made-up", http.StatusForbidden},
	} {
		r := httptest.NewRequest(c.method, c.path, nil)
		r = r.WithContext(webserver.ContextWith(r.Context(), plugin))
		w := httptest.NewRecorder()
		g.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("%s %s: %d want %d", c.method, c.path, w.Code, c.want)
		}
	}
	none := plugin
	none.Scopes = nil
	r := httptest.NewRequest("GET", "/api/v1/titles", nil)
	r = r.WithContext(webserver.ContextWith(r.Context(), none))
	w := httptest.NewRecorder()
	g.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Errorf("no scope: %d want 403", w.Code)
	}
}

// TestPluginHoldsNoLegacyScope: handlers that check the key scopes never
// treat a plugin as a session.
func TestPluginHoldsNoLegacyScope(t *testing.T) {
	c := webserver.Caller{Via: "plugin", Scopes: []string{"library.read"}}
	for _, s := range []string{webserver.ScopeRead, webserver.ScopeAdmin, webserver.ScopeWrite, webserver.ScopeControl} {
		if c.HasScope(s) {
			t.Errorf("plugin holds %s", s)
		}
	}
	if webserver.Strong(webserver.ContextWith(t.Context(), c)) {
		t.Error("plugin counts as strong")
	}
}

func TestPluginRateAndCost(t *testing.T) {
	IssuePluginToken("rate", nil)
	t.Cleanup(func() { RevokePluginToken("rate") })
	now := time.Now()
	for _, c := range []struct {
		cost, want int
	}{
		{pluginRate - 120, callOK},
		{120, callOK},
		{1, callTooMany},
		{0, callTooMany},
	} {
		if got, _ := pluginAllowCall("rate", false, c.cost, now); got != c.want {
			t.Fatalf("cost %d: %d want %d", c.cost, got, c.want)
		}
	}
	if got, _ := pluginAllowCall("rate", false, 1, now.Add(time.Minute)); got != callOK {
		t.Errorf("next minute: %d", got)
	}
	if got, _ := pluginAllowCall("gone", false, 1, now); got != callRevoked {
		t.Errorf("no token: %d", got)
	}
}

func TestPluginReadRateAndRetryAfter(t *testing.T) {
	IssuePluginToken("readrate", []string{"library.read"})
	t.Cleanup(func() { RevokePluginToken("readrate") })
	now := time.Now()
	// Local reads have their own budget and leave the normal one alone.
	for i := range pluginReadRate {
		status, wait := pluginAllowCall("readrate", true, 0, now)
		if status != callOK || wait != 0 {
			t.Fatalf("read %d: status=%d wait=%v", i, status, wait)
		}
	}
	status, wait := pluginAllowCall("readrate", true, 0, now.Add(15*time.Second))
	if status != callTooMany {
		t.Fatalf("over read limit: %d want %d", status, callTooMany)
	}
	if got := retryAfterSeconds(wait); got != "45" {
		t.Fatalf("Retry-After = %q, want %q", got, "45")
	}
	// Write/costed bucket is untouched.
	if status, _ := pluginAllowCall("readrate", false, 1, now); status != callOK {
		t.Fatalf("write call after read limit: %d want %d", status, callOK)
	}
	// Reset after a minute.
	if status, _ := pluginAllowCall("readrate", true, 0, now.Add(time.Minute)); status != callOK {
		t.Fatalf("read after reset: %d want %d", status, callOK)
	}
}

func TestPluginGateSendsRetryAfterOn429(t *testing.T) {
	const route = "GET /api/v1/titles/{id}/copies"
	mux := http.NewServeMux()
	mux.HandleFunc(route, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	IssuePluginToken("retryhdr", []string{"library.read"})
	t.Cleanup(func() { RevokePluginToken("retryhdr") })
	who := webserver.Caller{Via: "plugin", PluginID: "retryhdr", Scopes: []string{"library.read"}}
	now := time.Now()
	for range pluginReadRate {
		if st, _ := pluginAllowCall("retryhdr", true, 0, now); st != callOK {
			t.Fatalf("seeding read limit failed: %d", st)
		}
	}
	r := httptest.NewRequest(http.MethodGet, "/api/v1/titles/1/copies", nil)
	r = r.WithContext(webserver.ContextWith(r.Context(), who))
	w := httptest.NewRecorder()
	Gate(mux).ServeHTTP(w, r)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", w.Code)
	}
	if n, err := strconv.Atoi(w.Header().Get("Retry-After")); err != nil || n < 1 || n > 60 {
		t.Fatalf("Retry-After = %q, want 1 to 60 seconds", w.Header().Get("Retry-After"))
	}
}

// pluginGateCalls sends n calls of one method and path through the Gate as a
// plugin that holds every scope, and returns the last answer.
func pluginGateCalls(t *testing.T, id, pattern, method string, n int) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	gate := Gate(mux)
	_, path, _ := strings.Cut(pattern, " ")
	path = regexp.MustCompile(`\{[^}]*\}`).ReplaceAllString(path, "1")
	who := webserver.Caller{Via: "plugin", PluginID: id, Scopes: PluginScopeList()}
	var w *httptest.ResponseRecorder
	for range n {
		r := httptest.NewRequest(method, path, nil)
		w = httptest.NewRecorder()
		gate.ServeHTTP(w, r.WithContext(webserver.ContextWith(r.Context(), who)))
	}
	return w
}

// TestPluginLibraryScanFits: one call per movie and per show of a large
// Library passes without a single 429.
func TestPluginLibraryScanFits(t *testing.T) {
	IssuePluginToken("scan", nil)
	t.Cleanup(func() { RevokePluginToken("scan") })
	if w := pluginGateCalls(t, "scan", "GET /api/v1/titles/{id}/copies", http.MethodGet, 1524); w.Code != http.StatusOK {
		t.Errorf("movies: %d", w.Code)
	}
	if w := pluginGateCalls(t, "scan", "GET /api/v1/titles/{id}/episodes", http.MethodGet, 189); w.Code != http.StatusOK {
		t.Errorf("shows: %d", w.Code)
	}
}

// TestPluginOutsideReadsKeepNormalBudget: a GET that can reach an indexer,
// the metadata server or another host stops at pluginRate, HEAD included.
func TestPluginOutsideReadsKeepNormalBudget(t *testing.T) {
	for _, c := range []struct{ method, pattern string }{
		{http.MethodGet, "GET /api/v1/release-files/{id}"},
		{http.MethodHead, "GET /api/v1/release-files/{id}"},
		{http.MethodGet, "GET /api/v1/releases/check/{id}/files/{rid}"},
		{http.MethodGet, "GET /api/v1/metadata/search"},
		{http.MethodGet, "GET /api/v1/titles/lookup"},
		{http.MethodGet, "GET /api/v1/titles/{id}/episodes"},
		{http.MethodGet, "GET /api/v1/wiki/{kind}/{id}"},
	} {
		IssuePluginToken("outside", nil)
		if w := pluginGateCalls(t, "outside", c.pattern, c.method, pluginRate); w.Code != http.StatusOK {
			t.Errorf("%s %s: call %d answered %d", c.method, c.pattern, pluginRate, w.Code)
		}
		if w := pluginGateCalls(t, "outside", c.pattern, c.method, 1); w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
			t.Errorf("%s %s: call %d answered %d, Retry-After %q", c.method, c.pattern, pluginRate+1, w.Code, w.Header().Get("Retry-After"))
		}
		RevokePluginToken("outside")
	}
}

// TestPluginLocalReadsAreMappedReads: every local read is a GET a plugin may
// call, on a read scope and without a cost.
func TestPluginLocalReadsAreMappedReads(t *testing.T) {
	for p := range pluginLocalReads {
		if !strings.HasPrefix(p, "GET ") || !strings.HasSuffix(PluginScopes[p], ".read") || pluginCost[p] != 0 {
			t.Errorf("%s: scope %q, cost %d", p, PluginScopes[p], pluginCost[p])
		}
	}
}

func TestPluginHandsOffRefusesFileChanges(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/rename", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusTeapot) })
	mux.HandleFunc("GET /api/v1/rename", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusTeapot) })
	IssuePluginToken("ho", []string{"files.change", "files.read"})
	t.Cleanup(func() { RevokePluginToken("ho"); PluginHandsOff = nil })
	who := webserver.Caller{Via: "plugin", PluginID: "ho", Scopes: []string{"files.change", "files.read"}}
	for _, c := range []struct {
		on     bool
		method string
		want   int
	}{
		{false, "POST", http.StatusTeapot},
		{true, "POST", http.StatusForbidden},
		{true, "GET", http.StatusTeapot},
	} {
		on := c.on
		PluginHandsOff = func() bool { return on }
		r := httptest.NewRequest(c.method, "/api/v1/rename", nil)
		r = r.WithContext(webserver.ContextWith(r.Context(), who))
		w := httptest.NewRecorder()
		Gate(mux).ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("hands-off %v %s: %d want %d", c.on, c.method, w.Code, c.want)
		}
	}
}

// TestPluginTokenOnlyFromLoopback: a copied token is refused from any other
// address, and loopback loses the local-network skip while plugins run.
func TestPluginTokenOnlyFromLoopback(t *testing.T) {
	a := setup(t, Options{}).a
	tok := IssuePluginToken("lb", []string{"library.read"})
	t.Cleanup(func() { RevokePluginToken("lb") })
	h := a.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		who, _ := webserver.From(r.Context())
		if who.Via != "plugin" {
			t.Errorf("via %q", who.Via)
		}
		w.WriteHeader(http.StatusTeapot)
	}))
	for _, c := range []struct {
		remote string
		want   int
	}{
		{"127.0.0.1:5000", http.StatusTeapot},
		{"[::1]:5000", http.StatusTeapot},
		{"192.168.1.20:5000", http.StatusUnauthorized},
		{"100.87.1.2:5000", http.StatusUnauthorized},
	} {
		r := httptest.NewRequest("GET", "/api/v1/titles", nil)
		r.RemoteAddr = c.remote
		r.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("%s: %d want %d", c.remote, w.Code, c.want)
		}
	}
	r := httptest.NewRequest("GET", "/api/v1/titles", nil)
	r.RemoteAddr = "127.0.0.1:5000"
	a.skipLocal.Store(true)
	if a.strictLocal(r) {
		t.Error("loopback got the local-network skip while a plugin runs")
	}
}

func TestGraphicsCardHasItsOwnGroup(t *testing.T) {
	if got := PluginScopeGroup("system.gpu"); got != "gpu" {
		t.Errorf("system.gpu is in %q", got)
	}
	if got := PluginScopeGroup("system.languages.read"); got != "system" {
		t.Errorf("system.languages.read is in %q", got)
	}
}
