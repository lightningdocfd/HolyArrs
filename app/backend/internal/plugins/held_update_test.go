package plugins_test

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/plugins"
)

// An update that asks for more waits; the running version keeps running
// with what it had until the owner approves.
func TestHeldUpdateKeepsOldRunning(t *testing.T) {
	ls, pub := newListServer(t)
	e, _ := newEngine(t, ls, pub)
	m := mux(e)
	ls.publishWith("1.0.0", []byte("held100"), 2, func(man map[string]any) {
		man["min_app_version"] = "1.3.0"
		man["access"] = map[string]any{"hosts": []string{"controlplane.tailscale.com"}, "folders": []string{}, "actions": []string{"library.read"}}
	})
	call(t, m, "POST", "/api/v1/plugins/tailscale/install", http.StatusOK)
	ls.publishWith("1.0.1", []byte("held101"), 3, func(man map[string]any) {
		man["min_app_version"] = "1.3.0"
		man["access"] = map[string]any{"hosts": []string{"controlplane.tailscale.com"}, "folders": []string{}, "actions": []string{"library.read", "files.delete"}}
	})
	call(t, m, "POST", "/api/v1/plugins/tailscale/install", http.StatusUnprocessableEntity)
	if p := row(t, call(t, m, "GET", "/api/v1/plugins", http.StatusOK), "tailscale"); p["install_error"] == nil {
		t.Fatalf("the held update shows no message: %v", p)
	}
	p := row(t, call(t, m, "GET", "/api/v1/plugins", http.StatusOK), "tailscale")
	if p["running"] != true || p["enabled"] != true || p["installed_version"] != "1.0.0" {
		t.Fatalf("the approved version stopped while the update waits: %v", p)
	}
	if got := e.GrantedScopes("tailscale"); !slices.Equal(got, []string{"library.read"}) {
		t.Fatalf("granted %v", got)
	}
	// Installing the same waiting update again changes nothing.
	call(t, m, "POST", "/api/v1/plugins/tailscale/install", http.StatusUnprocessableEntity)
	callBody(t, m, "POST", "/api/v1/plugins/tailscale/approve", `{"folders":{}}`, http.StatusOK)
	p = row(t, call(t, m, "GET", "/api/v1/plugins", http.StatusOK), "tailscale")
	if p["install_error"] != nil {
		t.Fatalf("the message stays after approval: %v", p["install_error"])
	}
	if p["installed_version"] != "1.0.1" || !slices.Contains(e.GrantedScopes("tailscale"), "files.delete") {
		t.Fatalf("after approval: %v %v", p["installed_version"], e.GrantedScopes("tailscale"))
	}
}

// An update signed by another trusted key than the installed version is
// refused.
func TestUpdateFromAnotherKeyRefused(t *testing.T) {
	ls, pub := newListServer(t)
	e, _ := newEngine(t, ls, pub)
	pub2, priv2, _ := ed25519.GenerateKey(nil)
	e.Keys = append(e.Keys, pub2)
	m := mux(e)
	call(t, m, "POST", "/api/v1/plugins/tailscale/install", http.StatusOK)
	ls.mu.Lock()
	ls.priv = priv2
	ls.mu.Unlock()
	ls.publishWith("1.0.1", []byte("otherkey"), 3, nil)
	ls.mu.Lock()
	ls.block = ls.sign(plugins.List{Kind: plugins.KindBlocklist, Counter: 2, Entries: []plugins.Entry{}})
	ls.mu.Unlock()
	call(t, m, "POST", "/api/v1/plugins/tailscale/install", http.StatusConflict)
}

// An install from before keys were kept learns its key from the signed list
// it was installed from, so a later update by the same key goes through.
func TestOldInstallLearnsItsKey(t *testing.T) {
	ls, pub := newListServer(t)
	e, _ := newEngine(t, ls, pub)
	m := mux(e)
	call(t, m, "POST", "/api/v1/plugins/tailscale/install", http.StatusOK)
	if err := plugins.ClearKeyForTest(e, "tailscale"); err != nil {
		t.Fatal(err)
	}
	ls.publish("1.0.1", []byte("samekey"), 2)
	call(t, m, "POST", "/api/v1/plugins/tailscale/install", http.StatusOK)
	if k := plugins.KeyForTest(e, "tailscale"); k == "" {
		t.Fatal("key not learned")
	}
}

// Approving with every limit box empty sends limits {}; that means no
// limits of the owner's own, and clears saved ones. Leaving limits out keeps them.
func TestApproveWithEmptyLimits(t *testing.T) {
	ls, pub := newListServer(t)
	e, _ := newEngine(t, ls, pub)
	m := mux(e)
	call(t, m, "POST", "/api/v1/plugins/tailscale/install", http.StatusOK)
	for body, kept := range map[string]bool{`{"folders":{},"limits":{}}`: false, `{"folders":{},"limits":null}`: false, `{"folders":{}}`: true} {
		callBody(t, m, "POST", "/api/v1/plugins/tailscale/approve", `{"folders":{},"limits":{"processes":64}}`, http.StatusOK)
		callBody(t, m, "POST", "/api/v1/plugins/tailscale/approve", body, http.StatusOK)
		if p := row(t, call(t, m, "GET", "/api/v1/plugins", http.StatusOK), "tailscale"); (p["owner_limits"] != nil) != kept {
			t.Fatalf("%s: owner limits %v, want kept %v", body, p["owner_limits"], kept)
		}
	}
	callBody(t, m, "POST", "/api/v1/plugins/tailscale/approve", `{"folders":{},"limits":{"cpus":0}}`, http.StatusBadRequest)
}

// A Tailscale installed before 1.3.0 (manifest with no actions) keeps
// forwarding after the upgrade; another plugin gets nothing it didn't ask for.
func TestUpgradeKeepsTailscaleForwarding(t *testing.T) {
	ls, pub := newListServer(t)
	e, run := newEngine(t, ls, pub)
	m := mux(e)
	ls.publishWith("1.0.0", []byte("old-ts"), 2, func(man map[string]any) {
		man["access"] = map[string]any{"hosts": []string{"controlplane.tailscale.com"}, "folders": []string{}, "actions": []string{}}
	})
	call(t, m, "POST", "/api/v1/plugins/tailscale/install", http.StatusOK)
	if got := e.GrantedScopes("tailscale"); len(got) != 0 {
		t.Fatalf("before the upgrade step: %v", got)
	}
	plugins.KeepForwardingForTest(e)
	plugins.KeepForwardingForTest(e) // once is enough
	if got := e.GrantedScopes("tailscale"); !slices.Equal(got, []string{"network.forward"}) {
		t.Fatalf("after the upgrade step: %v", got)
	}
	// It still starts.
	call(t, m, "POST", "/api/v1/plugins/tailscale/stop", http.StatusOK)
	n := len(run.Starts)
	call(t, m, "POST", "/api/v1/plugins/tailscale/start", http.StatusOK)
	if len(run.Starts) != n+1 {
		t.Fatal("the upgraded plugin did not start")
	}
	call(t, m, "GET", "/api/v1/plugins/tailscale/remote/status", http.StatusOK)
}

// "Pass visits on to HolyArrs" shows only for a forwarding plugin, not for
// every plugin with scopes.
func TestReachesAppOnlyForForwarders(t *testing.T) {
	for _, c := range []struct {
		actions []string
		want    bool
	}{{[]string{"library.read"}, false}, {[]string{"network.forward"}, true}} {
		ls, pub := newListServer(t)
		e, _ := newEngine(t, ls, pub)
		e.Forwards = func(id string) bool { return slices.Contains(e.GrantedScopes(id), "network.forward") }
		m := mux(e)
		ls.publishWith("1.0.0", []byte("reach"+c.actions[0]), 2, func(man map[string]any) {
			man["min_app_version"] = "1.3.0"
			man["access"] = map[string]any{"hosts": []string{"controlplane.tailscale.com"}, "folders": []string{}, "actions": c.actions}
		})
		call(t, m, "POST", "/api/v1/plugins/tailscale/install", http.StatusOK)
		if got := row(t, call(t, m, "GET", "/api/v1/plugins", http.StatusOK), "tailscale")["reaches_app"]; got != c.want {
			t.Errorf("%v: reaches_app %v", c.actions, got)
		}
	}
}

// A first install approves what the plugin asks for, so the list shows its
// own limits before the plugin is installed.
func TestListedLimitsShownBeforeInstall(t *testing.T) {
	ls, pub := newListServer(t)
	e, _ := newEngine(t, ls, pub)
	m := mux(e)
	ls.publishWith("1.0.0", []byte("limits100"), 2, func(man map[string]any) {
		man["resources"] = map[string]any{"memory_mib": 1024, "processes": 4096}
	})
	p := row(t, call(t, m, "GET", "/api/v1/plugins", http.StatusOK), "tailscale")
	r, _ := p["resources"].(map[string]any)
	if p["installed"] != false || r["memory_mib"] != 1024.0 || r["processes"] != 4096.0 {
		t.Fatalf("not installed, the listed limits: %v", p["resources"])
	}
}

// An update that raises a plugin's own limits waits for the owner, and the
// list shows the new ones while it waits.
func TestUpdateRaisingLimitsAsks(t *testing.T) {
	ls, pub := newListServer(t)
	e, _ := newEngine(t, ls, pub)
	m := mux(e)
	limits := func(mib int) func(map[string]any) {
		return func(man map[string]any) { man["resources"] = map[string]any{"memory_mib": mib} }
	}
	ls.publishWith("1.0.0", []byte("raise100"), 2, limits(1024))
	call(t, m, "POST", "/api/v1/plugins/tailscale/install", http.StatusOK)
	ls.publishWith("1.0.1", []byte("raise101"), 3, limits(2048))
	call(t, m, "POST", "/api/v1/plugins/tailscale/install", http.StatusUnprocessableEntity)
	p := row(t, call(t, m, "GET", "/api/v1/plugins", http.StatusOK), "tailscale")
	r, _ := p["resources"].(map[string]any)
	asks, _ := p["needs_approval"].([]any)
	if p["installed_version"] != "1.0.0" || !slices.Contains(asks, "resources") || r["memory_mib"] != 2048.0 {
		t.Fatalf("the raised limits did not wait: %v %v %v", p["installed_version"], asks, p["resources"])
	}
}

// A refused folder or host leaves the waiting update waiting and the approved
// version running; a right answer then approves the update.
func TestRefusedFolderKeepsTheHeldUpdate(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for name, answer := range map[string]func(e *plugins.Engine) string{
		"missing":       func(*plugins.Engine) string { return `{"folders":{"music":` + jsonStr(file+"-gone") + `}}` },
		"not a folder":  func(*plugins.Engine) string { return `{"folders":{"music":` + jsonStr(file) + `}}` },
		"protected":     func(e *plugins.Engine) string { return `{"folders":{"music":` + jsonStr(filepath.Dir(e.Dir)) + `}}` },
		"not asked for": func(*plugins.Engine) string { return `{"folders":{"other":` + jsonStr(filepath.Dir(file)) + `}}` },
		"none chosen":   func(*plugins.Engine) string { return `{"folders":{}}` },
		"left empty":    func(*plugins.Engine) string { return `{"folders":{"music":" "}}` },
		"bad owner host": func(*plugins.Engine) string {
			return `{"folders":{"music":` + jsonStr(filepath.Dir(file)) + `},"owner_hosts":["192.168.1.5"]}`
		},
	} {
		t.Run(name, func(t *testing.T) {
			ls, pub := newListServer(t)
			e, run := newEngine(t, ls, pub)
			m := mux(e)
			call(t, m, "POST", "/api/v1/plugins/tailscale/install", http.StatusOK)
			ls.publishWith("1.0.1", []byte("v101f"), 3, func(man map[string]any) {
				man["access"] = map[string]any{"hosts": []string{"controlplane.tailscale.com"}, "actions": []string{},
					"folders": []any{map[string]any{"name": "music", "mode": "read", "required": true}}}
			})
			call(t, m, "POST", "/api/v1/plugins/tailscale/install", http.StatusUnprocessableEntity)
			starts, asked := len(run.Starts), needs(t, m)
			rec := httptest.NewRecorder()
			m.ServeHTTP(rec, httptest.NewRequest("POST", "/api/v1/plugins/tailscale/approve", strings.NewReader(answer(e))))
			if rec.Code != http.StatusUnprocessableEntity && rec.Code != http.StatusBadRequest {
				t.Fatalf("answer not refused: %d %s", rec.Code, rec.Body)
			}
			p := row(t, call(t, m, "GET", "/api/v1/plugins", http.StatusOK), "tailscale")
			if p["running"] != true || p["installed_version"] != "1.0.0" || len(run.Starts) != starts {
				t.Fatalf("the approved version did not keep running: %v", p)
			}
			if got := needs(t, m); len(asked) == 0 || !slices.Equal(got, asked) {
				t.Fatalf("the update stopped waiting: asks %v, before %v", got, asked)
			}
			if runtime.GOOS != "linux" {
				return // the folder is opened only on Linux, where plugins run
			}
			callBody(t, m, "POST", "/api/v1/plugins/tailscale/approve", `{"folders":{"music":`+jsonStr(filepath.Dir(file))+`}}`, http.StatusOK)
			if p = row(t, call(t, m, "GET", "/api/v1/plugins", http.StatusOK), "tailscale"); p["running"] != true || p["installed_version"] != "1.0.1" {
				t.Fatalf("the update could not be approved afterwards: %v", p)
			}
			if last := run.Starts[len(run.Starts)-1]; len(last.Folders) != 1 {
				t.Fatalf("started without the folder: %+v", last.Folders)
			}
		})
	}
}

// A waiting update that can't be read is refused and dropped; the approved
// version keeps running.
func TestUnreadableHeldUpdateKeepsOldRunning(t *testing.T) {
	ls, pub := newListServer(t)
	e, _ := newEngine(t, ls, pub)
	m := mux(e)
	call(t, m, "POST", "/api/v1/plugins/tailscale/install", http.StatusOK)
	ls.publishWith("1.0.1", []byte("v101u"), 3, func(man map[string]any) {
		man["access"] = map[string]any{"hosts": []string{"controlplane.tailscale.com", "extra.example.com"}, "folders": []string{}, "actions": []string{}}
	})
	call(t, m, "POST", "/api/v1/plugins/tailscale/install", http.StatusUnprocessableEntity)
	found, _ := filepath.Glob(filepath.Join(e.Dir, "*", "pending", "manifest.json"))
	if len(found) != 1 {
		t.Fatalf("waiting manifests: %v", found)
	}
	if err := os.WriteFile(found[0], []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	callBody(t, m, "POST", "/api/v1/plugins/tailscale/approve", `{"folders":{}}`, http.StatusNotFound)
	p := row(t, call(t, m, "GET", "/api/v1/plugins", http.StatusOK), "tailscale")
	if p["running"] != true || p["installed_version"] != "1.0.0" {
		t.Fatalf("the approved version did not keep running: %v", p)
	}
}

// An update whose files can't be put in place, asked for or approved, never
// stops the running version (starting it again could fail on the same full
// disk), and works once the files can be written.
func TestFailedInstallKeepsOldRunning(t *testing.T) {
	for name, held := range map[string]bool{"plain update": false, "approved update": true} {
		for _, stopped := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, stopped by the owner %v", name, stopped), func(t *testing.T) {
				ls, pub := newListServer(t)
				e, run := newEngine(t, ls, pub)
				m := mux(e)
				call(t, m, "POST", "/api/v1/plugins/tailscale/install", http.StatusOK)
				if stopped {
					call(t, m, "POST", "/api/v1/plugins/tailscale/stop", http.StatusOK)
				}
				program := []byte("v101i")
				ls.publishWith("1.0.1", program, 3, func(man map[string]any) {
					if held {
						man["access"] = map[string]any{"hosts": []string{"controlplane.tailscale.com", "extra.example.com"}, "folders": []string{}, "actions": []string{}}
					}
				})
				path := "/api/v1/plugins/tailscale/install"
				if held {
					call(t, m, "POST", path, http.StatusUnprocessableEntity)
					path = "/api/v1/plugins/tailscale/approve"
				}
				// A file where the new version's folder goes makes the install fail.
				sum := sha256.Sum256(program)
				block := filepath.Join(e.Dir, "tailscale", "1.0.1-"+hex.EncodeToString(sum[:])[:16])
				if err := os.WriteFile(block, nil, 0o600); err != nil {
					t.Fatal(err)
				}
				starts := len(run.Starts)
				rec := httptest.NewRecorder()
				m.ServeHTTP(rec, httptest.NewRequest("POST", path, strings.NewReader(`{"folders":{}}`)))
				if rec.Code < 400 {
					t.Fatalf("the blocked install went through: %d %s", rec.Code, rec.Body)
				}
				p := row(t, call(t, m, "GET", "/api/v1/plugins", http.StatusOK), "tailscale")
				if p["running"] == stopped || p["enabled"] == stopped || p["installed_version"] != "1.0.0" {
					t.Fatalf("after the failed install: running %v enabled %v version %v", p["running"], p["enabled"], p["installed_version"])
				}
				if len(run.Starts) != starts {
					t.Fatal("the running version was stopped and started again")
				}
				os.Remove(block)
				callBody(t, m, "POST", path, `{"folders":{}}`, http.StatusOK)
				p = row(t, call(t, m, "GET", "/api/v1/plugins", http.StatusOK), "tailscale")
				if p["running"] == stopped || p["installed_version"] != "1.0.1" {
					t.Fatalf("trying again: running %v version %v", p["running"], p["installed_version"])
				}
			})
		}
	}
}
