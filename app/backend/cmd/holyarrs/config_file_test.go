package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
	setupmod "github.com/HolyArrs/holyarrs/app/backend/internal/setup"
)

type lockedLog struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// startWithConfig runs one start of the app over dir, calls use while it is up
// and stops it.
func startWithConfig(t *testing.T, dir string, use func(get func(string) string)) string {
	t.Helper()
	out := &lockedLog{}
	prev := log.Writer()
	log.SetOutput(out)
	defer log.SetOutput(prev)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()
	ready := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- serve(ctx, config{ConfigDir: dir, Addr: addr}, runOpts{ready: func(*jobs.Registry, string) { close(ready) }})
	}()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("serve: %v", err)
		}
	}()
	select {
	case <-ready:
	case err := <-done:
		t.Fatalf("serve ended: %v", err)
	case <-time.After(60 * time.Second):
		t.Fatalf("the app did not start: %s", out.String())
	}
	key := os.Getenv("TEST_API_KEY")
	// "PUT /path {json}" sends a change; a bare path reads.
	use(func(path string) string {
		method, body := "GET", ""
		if m, rest, ok := strings.Cut(path, " "); ok {
			method, path, body = m, rest, ""
			path, body, _ = strings.Cut(path, " ")
		}
		req, _ := http.NewRequest(method, "http://"+addr+path, strings.NewReader(body))
		req.Header.Set(accounts.APIKeyHeader, key)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode/100 != 2 {
			t.Fatalf("%s %s: %d %s", method, path, resp.StatusCode, b)
		}
		return string(b)
	})
	return out.String()
}

func TestConfigFileSetsUpAndAppliesAgain(t *testing.T) {
	clearEnvSetupVars(t)
	k := envSetupKey()
	t.Setenv("TEST_API_KEY", k)
	t.Setenv(accounts.EnvOwnerName, "river")
	t.Setenv(accounts.EnvOwnerPassword, envSetupFile(t, "a long enough phrase\n"))
	t.Setenv(accounts.EnvAPIKey, envSetupFile(t, k+"\n"))
	const password, sourceKey, hook = "qbit-pass-7c1e", "source-key-55ad", "https://127.0.0.1:1/hook/zzq91"
	t.Setenv("TEST_QBIT_PASSWORD", password)
	dir := t.TempDir()
	movies := filepath.ToSlash(t.TempDir())
	file := filepath.Join(t.TempDir(), "config.yaml")
	t.Setenv(setupmod.EnvConfigFile, file)
	write := func(priority int) {
		body := `version: 1
library_folders:
  - path: ` + movies + `
    kind: movie
    label: Films
downloaders:
  - name: qbit
    kind: qbittorrent
    url: http://127.0.0.1:1
    username: admin
    password_is_not_a_key: x
`
		body = strings.Replace(body, "    password_is_not_a_key: x\n", "    secret: {from_env: TEST_QBIT_PASSWORD}\n    allow_local_network: true\n    priority: "+string(rune('0'+priority))+"\n", 1) +
			`sources:
  - name: feed
    format: torznab
    url: http://127.0.0.1:1/api
    api_key: {from_file: ` + filepath.ToSlash(envSetupFile(t, sourceKey+"\n")) + `}
    allow_local_network: true
alerts:
  - name: hook
    kind: webhook
    url: ` + hook + `
    allow_local_network: true
settings:
  naming:
    rename_on_import: false
  downloaders:
    remove_failed: false
  health:
    low_space_mb: 2048
  title-defaults:
    movie:
      library_folder_id: {id_of_folder: ` + movies + `}
`
		if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(priority string) func(func(string) string) {
		return func(get func(string) string) {
			for path, want := range map[string]string{
				"/api/v1/library-folders":         `"label":"Films"`,
				"/api/v1/downloaders":             `"priority":` + priority,
				"/api/v1/sources":                 `"name":"feed"`,
				"/api/v1/alerts":                  `"name":"hook"`,
				"/api/v1/settings/naming":         `"rename_on_import":false`,
				"/api/v1/settings/downloaders":    `"remove_failed":false`,
				"/api/v1/settings/health":         `"low_space_mb":2048`,
				"/api/v1/settings/title-defaults": `"library_folder_id":1`,
			} {
				if got := get(path); !strings.Contains(got, want) {
					t.Errorf("%s: want %s in %s", path, want, got)
				}
			}
			var list map[string][]json.RawMessage
			_ = json.Unmarshal([]byte(get("/api/v1/downloaders")), &list)
			if len(list["downloaders"]) != 1 {
				t.Errorf("downloaders: %d", len(list["downloaders"]))
			}
			if got := get("/api/v1/auth/state"); strings.Contains(got, `"setup_open":true`) {
				t.Errorf("the wizard is still open: %s", got)
			}
		}
	}
	var logs strings.Builder
	write(2)
	first := startWithConfig(t, dir, check("2"))
	logs.WriteString(first)
	if !strings.Contains(first, "4 added, 0 changed, 0 already right, 0 failed") {
		t.Errorf("first start: %s", first)
	}
	write(3)
	second := startWithConfig(t, dir, check("3"))
	logs.WriteString(second)
	// Only the download app's priority changed; the entries with a secret
	// that did not change are left alone.
	if !strings.Contains(second, "0 added, 1 changed, 3 already right, 0 failed") {
		t.Errorf("second start: %s", second)
	}
	// A new password in the variable is saved on the next start.
	t.Setenv("TEST_QBIT_PASSWORD", password+"-new")
	third := startWithConfig(t, dir, check("3"))
	logs.WriteString(third)
	if !strings.Contains(third, "0 added, 1 changed, 3 already right, 0 failed") || !strings.Contains(third, `saved downloaders "qbit"`) {
		t.Errorf("third start: %s", third)
	}
	for _, secret := range []string{password, sourceKey, "zzq91", k} {
		if strings.Contains(logs.String(), secret) {
			t.Errorf("the log holds a secret: %q", secret)
		}
	}
}

func TestConfigFileRefusalHoldsTheStart(t *testing.T) {
	for _, c := range []struct{ name, body, want string }{
		{"a typo", "version: 1\ndownloaders:\n  - name: q\n    ulr: x\n", `unknown key "ulr"`},
		{"an unset variable", "version: 1\nsources:\n  - name: s\n    api_key: {from_env: TEST_NOT_SET}\n", "is not set"},
		{"no version", "settings: {}\n", "version: 1"},
		{"broken", "version: 1\nsources: [\n", "not valid YAML"},
		{"a block that is one id", "version: 1\nsettings:\n  asks: {id_of_folder: /x}\n", "holds keys and values"},
		{"a repeat", "version: 1\nsources:\n  - name: s\n  - name: s\n", "repeats"},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := envSetupFile(t, c.body)
			_, err := setupmod.ReadConfigFile(p)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want %q", err, c.want)
			}
		})
	}
}

// Every section and settings page takes its values, twice over.
func TestConfigFileEverySection(t *testing.T) {
	clearEnvSetupVars(t)
	k := envSetupKey()
	t.Setenv("TEST_API_KEY", k)
	t.Setenv(accounts.EnvOwnerName, "river")
	t.Setenv(accounts.EnvOwnerPassword, envSetupFile(t, "a long enough phrase\n"))
	t.Setenv(accounts.EnvAPIKey, envSetupFile(t, k+"\n"))
	music := filepath.ToSlash(t.TempDir())
	films := filepath.ToSlash(t.TempDir())
	body := `version: 1
pick_rules:
  - name: House rules
    kinds: [movie]
    body:
      steps: [{quality: 1080p_web, allowed: true}]
      good_enough_at: 1080p_web
      protocol: {prefer: either}
      order: quality_then_points
      proper_policy: {mode: take_any}
      language: {}
library_folders:
  - path: ` + music + `/
    kind: music
  - path: ` + films + `
    kind: movie
    default_pick_rules_id: {id_of_pick_rules: House rules}
downloaders:
  - name: tm
    kind: transmission
    url: http://127.0.0.1:1
    allow_local_network: true
media_servers:
  - name: den
    kind: jellyfin
    url: http://127.0.0.1:1
    token: jelly-token-991
    allow_local_network: true
subtitle_sites:
  - name: subs
    kind: subdl
    api_key: subdl-key-1234
outside_lists:
  - name: picks
    kind: tmdb_list
    ref: "8136"
    library_folder_id: null
settings:
  release-gate:
    gate_delay_days: 2
  side-files:
    "on": true
  theme:
    accent: ""
    mode: dark
  search:
    season_pack_upgrade: any
  shows:
    keep_specials: true
  music:
    cache_hours: 48
  subtitles:
    hi_suffix: sdh
  asks:
    movies_per_week: 3
  alerts:
    pack_alerts: each
  ui:
    autoplay_trailers: false
  files:
    holding_days: 9
  watch-history:
    enabled: false
  default-tracks:
    enabled: false
  backups:
    preset: light
  proxy:
    type: ""
  sign-in:
    min_password_length: 8
  ai:
    enabled: false
  old-app-api:
    enabled: false
  hands-off:
    "on": false
  import-folders:
    watch_folders: []
  plex-labels:
    enabled: false
  metadata:
    mode: "off"
  downloaders:
    remove_failed: false
  mdblist-key:
    key: mdblist-key-7731
`
	file := envSetupFile(t, body)
	t.Setenv(setupmod.EnvConfigFile, file)
	dir := t.TempDir()
	for _, n := range []string{"first", "second", "third"} {
		got := startWithConfig(t, dir, func(do func(string) string) {
			if n == "second" {
				// A change made in the app to what the file names.
				do(`PUT /api/v1/settings/shows {"keep_specials": false}`)
				var list map[string][]map[string]any
				_ = json.Unmarshal([]byte(do("/api/v1/media-servers")), &list)
				do(fmt.Sprintf(`PUT /api/v1/media-servers/%v {"name": "den", "kind": "jellyfin", "url": "http://127.0.0.1:1", "allow_local_network": true, "on_import": false}`, list["media_servers"][0]["id"]))
			}
		})
		for _, line := range strings.Split(got, "\n") {
			if strings.Contains(line, "config file:") {
				t.Log(n, ": ", line)
			}
		}
		if n == "second" && strings.Contains(got, `saved downloaders "tm"`) {
			t.Error("a download app with nothing new was saved again")
		}
		if n == "second" && (!strings.Contains(got, " 0 changed") || strings.Contains(got, "settings.backups saved")) {
			t.Error("a second start with the same file changed something")
		}
		// The third start puts back what was changed in the app, and only that.
		if n == "third" && (!strings.Contains(got, "0 added, 1 changed, 6 already right") || !strings.Contains(got, `saved media_servers "den"`) || !strings.Contains(got, "settings.shows saved")) {
			t.Error("the third start did not put back the app's changes")
		}
		if !strings.Contains(got, " 0 failed") {
			t.Errorf("%s start had failures", n)
		}
	}
}

// A file that names another proxy without its password is refused, and the app
// starts with the proxy it had.
func TestConfigFileProxyKeepsItsPassword(t *testing.T) {
	clearEnvSetupVars(t)
	k := envSetupKey()
	t.Setenv("TEST_API_KEY", k)
	t.Setenv(accounts.EnvOwnerName, "river")
	t.Setenv(accounts.EnvOwnerPassword, envSetupFile(t, "a long enough phrase\n"))
	t.Setenv(accounts.EnvAPIKey, envSetupFile(t, k+"\n"))
	const password = "proxy-pass-3f8d"
	t.Setenv("TEST_PROXY_PASSWORD", password)
	t.Cleanup(func() { outbound.SetProxy(nil) })
	dir := t.TempDir()
	const typed = "    password: {from_env: TEST_PROXY_PASSWORD}\n"
	block := func(host string) string {
		return "    type: http\n    host: " + host + "\n    port: 1\n    username: river\n"
	}
	for _, c := range []struct{ name, proxy, log, inUse, answer string }{
		{"first", block("127.0.0.1") + typed, "settings.proxy saved", "http://127.0.0.1:1", `"host":"127.0.0.1"`},
		{"another host, no password", block("127.0.0.2"), "settings.proxy: refused (400): the proxy's type, host or port changed", "http://127.0.0.1:1", `"host":"127.0.0.1"`},
		{"another host with it", block("127.0.0.2") + typed, "settings.proxy saved", "http://127.0.0.2:1", `"host":"127.0.0.2"`},
		{"off", "    type: \"\"\n", "settings.proxy saved", "off", `"password":""`},
	} {
		t.Setenv(setupmod.EnvConfigFile, envSetupFile(t, "version: 1\nsettings:\n  proxy:\n"+c.proxy))
		got := startWithConfig(t, dir, func(get func(string) string) {
			if answer := get("/api/v1/settings/proxy"); !strings.Contains(answer, c.answer) {
				t.Errorf("%s: want %s in %s", c.name, c.answer, answer)
			}
			if p := outbound.CurrentProxy().String(); p != c.inUse {
				t.Errorf("%s: in use %s, want %s", c.name, p, c.inUse)
			}
		})
		if !strings.Contains(got, "config file: "+c.log) {
			t.Errorf("%s: want %q in the log: %s", c.name, c.log, got)
		}
		if strings.Contains(got, password) {
			t.Errorf("%s: the log holds the password", c.name)
		}
	}
}

func TestCheckConfigCommand(t *testing.T) {
	var out, errOut bytes.Buffer
	good := envSetupFile(t, "version: 1\nsources:\n  - name: s\n    format: torznab\n    url: http://x/api\n")
	if code := checkConfigCmd([]string{"-file", good}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "1 sources") {
		t.Fatalf("good file: %d %s %s", code, out.String(), errOut.String())
	}
	bad := envSetupFile(t, "version: 1\nsources:\n  - name: s\n    api_key: {from_env: TEST_NOT_SET_EITHER}\n")
	if code := checkConfigCmd([]string{"-file", bad}, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "is not set") {
		t.Fatalf("bad file: %d %s", code, errOut.String())
	}
}
