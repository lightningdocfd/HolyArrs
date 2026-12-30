package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/plugins"
)

// publishTools finds Python and the folder with the publishing script, or skips the test.
func publishTools(t *testing.T) (py, tools string) {
	t.Helper()
	_, here, _, _ := runtime.Caller(0)
	tools = filepath.Join(filepath.Dir(here), "..", "..", "..", "..", "deploy", "release", "plugins")
	if _, err := os.Stat(filepath.Join(tools, "publish.py")); err != nil {
		t.Skip("deploy/release/plugins not in this checkout")
	}
	for _, name := range []string{"python3", "python"} {
		// Windows has a python3 shortcut that only opens the Store.
		if p, err := exec.LookPath(name); err == nil && exec.Command(p, "--version").Run() == nil {
			return p, tools
		}
	}
	t.Skip("python not installed")
	return "", ""
}

// TestPublishLimits asks the publishing script and the app about the same
// plugins. A plugin the app takes must publish, or it fails after it was
// approved, and one the app refuses must not get that far.
func TestPublishLimits(t *testing.T) {
	py, tools := publishTools(t)
	const most = 100
	plugin := func(hosts, folders, settings int) []byte {
		t.Helper()
		access := map[string][]string{"hosts": {}, "folders": {}, "actions": accounts.PluginScopeList()}
		for i := range hosts {
			access["hosts"] = append(access["hosts"], fmt.Sprintf("h%d.example.com", i))
		}
		for i := range folders {
			access["folders"] = append(access["folders"], fmt.Sprintf("folder%d", i))
		}
		fields := []map[string]string{}
		for i := range settings {
			fields = append(fields, map[string]string{"key": fmt.Sprintf("s%d", i), "label": "Setting", "type": "text"})
		}
		b, err := json.Marshal(map[string]any{"id": "example", "name": "Example", "version": "1.0.0", "author": "HolyArrs",
			"access": access, "settings": fields, "min_app_version": "1.3.0", "sha256": strings.Repeat("0", 64)})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	for _, c := range []struct {
		name                     string
		hosts, folders, settings int
		takes                    bool
	}{
		{"as much as the app takes, and every permission", most, most, most, true},
		{"one website more", most + 1, 0, 0, false},
		{"one folder more", 0, most + 1, 0, false},
		{"one setting more", 0, 0, most + 1, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := plugin(c.hosts, c.folders, c.settings)
			if _, err := plugins.ParseManifest(b); (err == nil) != c.takes {
				t.Errorf("the app: %v", err)
			}
			script := exec.Command(py, "-B", "-c", "import json, sys; sys.path.insert(0, sys.argv[1]); import publish; publish.check_lengths(json.load(sys.stdin))", tools)
			script.Stdin = bytes.NewReader(b)
			if out, err := script.CombinedOutput(); (err == nil) != c.takes || (err != nil && !strings.Contains(string(out), fmt.Sprintf("the most is %d", most))) {
				t.Errorf("publish.py: %v\n%s", err, out)
			}
		})
	}
}

// TestPublishJob runs the release-tools publishing script in dry-run mode
// with a throwaway key and checks its output with the engine's own code:
// empty first lists, two publishes, then a block.
func TestPublishJob(t *testing.T) {
	py, tools := publishTools(t)
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "pluginkey")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	// A throwaway plain key, the way CI holds the real one: no passphrase.
	keyDir := filepath.Join(tmp, "key")
	if err := os.MkdirAll(keyDir, 0o700); err != nil {
		t.Fatal(err)
	}
	var secret bytes.Buffer
	pub, err := keygenPlain(&secret, filepath.Join(keyDir, pubFile))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(keyDir, keyFile), secret.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	seed := strings.TrimSpace(secret.String())

	// tree is the plugins repo checkout; live is what the site serves. After
	// each run the tree is "deployed" (copied to live) and snapshotted.
	tree := filepath.Join(tmp, "tree")
	live := filepath.Join(tmp, "live")
	step := 0
	job := func(args ...string) *exec.Cmd {
		return exec.Command(py, append([]string{filepath.Join(tools, "publish.py")}, append(args,
			"--pluginkey", bin, "--key", filepath.Join(keyDir, keyFile),
			"--main-pub", filepath.Join(keyDir, pubFile),
			"--live-url", live, "--out", tree)...)...)
	}
	runJob := func(args ...string) string {
		t.Helper()
		step++
		got, err := job(args...).CombinedOutput()
		if strings.Contains(string(got), seed) {
			t.Fatal("the private key was printed")
		}
		if err != nil {
			t.Fatalf("%v: %v\n%s", args, err, got)
		}
		t.Logf("%v:\n%s", args, got)
		snap := filepath.Join(tmp, "snap", string(rune('0'+step)))
		copyTree(t, tree, snap)
		_ = os.RemoveAll(live)
		copyTree(t, tree, live)
		return snap
	}
	lists := func(dir string) (*plugins.List, *plugins.List) {
		t.Helper()
		l, err := plugins.VerifyList(pub, read(t, dir, "plugins.json"), plugins.KindPlugins, 0)
		if err != nil {
			t.Fatal(err)
		}
		b, err := plugins.VerifyList(pub, read(t, dir, "blocklist.json"), plugins.KindBlocklist, 0)
		if err != nil {
			t.Fatal(err)
		}
		return l, b
	}
	install := func(dir, verDir string) error {
		f, err := os.Open(filepath.Join(verDir, "plugin"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		acc, err := plugins.CheckInstall(plugins.InstallInput{PublicKey: pub, List: read(t, dir, "plugins.json"),
			Blocklist: read(t, dir, "blocklist.json"), Manifest: read(t, verDir, "manifest.json"), File: f, TempDir: tmp})
		if err == nil {
			acc.Close()
		}
		return err
	}

	// 1. First run: empty signed lists.
	init := runJob("init")
	l, b := lists(init)
	if l.Counter != 1 || b.Counter != 1 || len(l.Entries) != 0 || len(b.Entries) != 0 {
		t.Fatalf("init: list %+v, blocklist %+v", l, b)
	}

	// 2. Two publishes: the counter goes up each time.
	src := filepath.Join(tools, "test", "example-plugin")
	v1 := runJob("publish", "--id", "example", "--version", "1.0.0", "--src", src)
	v1Dir := filepath.Join(v1, "plugins", "example", "1.0.0")
	// The picture robot's logo copy in the tree: the manifest names it, not an inline icon.
	if err := os.MkdirAll(filepath.Join(tree, "images", "example"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"128", "256"} {
		if err := os.WriteFile(filepath.Join(tree, "images", "example", "icon-"+s+".webp"), []byte("RIFF....WEBP"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	v2 := runJob("publish", "--id", "example", "--version", "1.0.1", "--src", src)
	v2Dir := filepath.Join(v2, "plugins", "example", "1.0.1")
	if m, err := plugins.ParseManifest(read(t, v2Dir, "manifest.json")); err != nil || m.IconURL != "images/example/icon-256.webp" || m.Icon != "" {
		t.Fatalf("manifest with the robot's logo: %v %+v", err, m)
	}
	if m, err := plugins.ParseManifest(read(t, v1Dir, "manifest.json")); err != nil || m.IconURL != "" {
		t.Fatalf("manifest without a logo copy: %v %+v", err, m)
	}
	l1, _ := lists(v1)
	l2, _ := lists(v2)
	if l1.Counter != 2 || l2.Counter != 3 || len(l2.Entries) != 2 {
		t.Fatalf("counters %d then %d, entries %d", l1.Counter, l2.Counter, len(l2.Entries))
	}
	// A newer list is accepted after an older one, never the other way.
	if _, err := plugins.VerifyList(pub, read(t, v1, "plugins.json"), plugins.KindPlugins, l2.Counter); !errors.Is(err, plugins.ErrListOlder) {
		t.Fatalf("old list after new: %v", err)
	}
	if err := install(v2, v1Dir); err != nil {
		t.Fatalf("1.0.0 before the block: %v", err)
	}
	// Every platform has its own list at the same counter, and each build
	// installs only through its own platform's list.
	for _, plat := range plugins.Platforms {
		pl, err := plugins.VerifyList(pub, read(t, v2, plugins.ListName(plat)), plugins.KindPlugins, l1.Counter)
		if err != nil || pl.Counter != l2.Counter || len(pl.Entries) != 2 {
			t.Fatalf("%s list: %+v, %v", plat, pl, err)
		}
		dir := filepath.Join(v2, filepath.FromSlash(plugins.FileBase("example", "1.0.1", plat)))
		for _, other := range plugins.Platforms {
			f, err := os.Open(filepath.Join(dir, "plugin"))
			if err != nil {
				t.Fatal(err)
			}
			acc, err := plugins.CheckInstall(plugins.InstallInput{PublicKey: pub, List: read(t, v2, plugins.ListName(other)),
				Blocklist: read(t, v2, "blocklist.json"), Manifest: read(t, dir, "manifest.json"), File: f, TempDir: tmp})
			f.Close()
			if err == nil {
				acc.Close()
			}
			if (other == plat) != (err == nil) {
				t.Fatalf("%s build with the %s list: %v", plat, other, err)
			}
		}
	}

	// Publishing the same version again is refused.
	if out, err := job("publish", "--id", "example", "--version", "1.0.1", "--src", src).CombinedOutput(); err == nil || !strings.Contains(string(out), "already published") {
		t.Fatalf("republish was not refused: %v\n%s", err, out)
	}

	// A stale tree (live counters ahead of it) is refused and left untouched.
	_ = os.RemoveAll(tree)
	copyTree(t, v1, tree)
	if out, err := job("publish", "--id", "example", "--version", "1.0.2", "--src", src).CombinedOutput(); err == nil || !strings.Contains(string(out), "ahead of the tree") {
		t.Fatalf("stale tree was not refused: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(tree, "plugins", "example", "1.0.2")); !os.IsNotExist(err) {
		t.Fatal("a refused run wrote into the tree")
	}
	_ = os.RemoveAll(tree)
	copyTree(t, v2, tree)

	// A test version goes on the test lists only, with its events, and
	// installs as a test version; the plugin list doesn't name it.
	tv := runJob("publish", "--id", "example", "--version", "1.1.0-test.1", "--src", src, "--test")
	tvDir := filepath.Join(tv, "plugins", "example", "1.1.0-test.1")
	tl, err := plugins.VerifyList(pub, read(t, tv, "plugins-test.json"), plugins.KindTest, 0)
	if err != nil || len(tl.Entries) != 1 || tl.Entries[0].Version != "1.1.0-test.1" {
		t.Fatalf("test list: %+v, %v", tl, err)
	}
	if ml, _ := lists(tv); len(ml.Entries) != 2 {
		t.Fatalf("the plugin list changed for a test version: %+v", ml)
	}
	if !strings.Contains(string(read(t, tvDir, "manifest.json")), `"events"`) {
		t.Fatal("events dropped from the manifest")
	}
	tf, _ := os.Open(filepath.Join(tvDir, "plugin"))
	acc, err := plugins.CheckInstall(plugins.InstallInput{PublicKey: pub, Kind: plugins.KindTest, List: read(t, tv, "plugins-test.json"),
		Blocklist: read(t, tv, "blocklist.json"), Manifest: read(t, tvDir, "manifest.json"), File: tf, TempDir: tmp})
	tf.Close()
	if err != nil {
		t.Fatalf("test version install: %v", err)
	}
	acc.Close()
	if err := install(tv, tvDir); !errors.Is(err, plugins.ErrNotOnList) {
		t.Fatalf("test version installed from the plugin list: %v", err)
	}

	// 3. Block 1.0.0: it is refused, 1.0.1 still installs.
	blk := runJob("block", "--id", "example", "--version", "1.0.0", "--reason", "test block")
	l3, b3 := lists(blk)
	if b3.Counter != 2 || l3.Counter != 4 || *l3.MinBlocklistCounter != 2 {
		t.Fatalf("after block: list %d (min block %d), blocklist %d", l3.Counter, *l3.MinBlocklistCounter, b3.Counter)
	}
	if err := install(blk, v1Dir); !errors.Is(err, plugins.ErrBlocked) {
		t.Fatalf("blocked 1.0.0: got %v", err)
	}
	if err := install(blk, v2Dir); err != nil {
		t.Fatalf("1.0.1 after the block: %v", err)
	}
	if tl, err := plugins.VerifyList(pub, read(t, blk, "plugins-test.json"), plugins.KindTest, 0); err != nil || *tl.MinBlocklistCounter != b3.Counter {
		t.Fatalf("test list after block: %+v, %v", tl, err)
	}
	for _, plat := range plugins.Platforms {
		pl, err := plugins.VerifyList(pub, read(t, blk, plugins.ListName(plat)), plugins.KindPlugins, 0)
		if err != nil || pl.Counter != l3.Counter || *pl.MinBlocklistCounter != b3.Counter {
			t.Fatalf("%s list after block: %+v, %v", plat, pl, err)
		}
	}
	// The new plugin list refuses the old blocklist that did not block 1.0.0.
	f, _ := os.Open(filepath.Join(v1Dir, "plugin"))
	defer f.Close()
	_, err = plugins.CheckInstall(plugins.InstallInput{PublicKey: pub, List: read(t, blk, "plugins.json"),
		Blocklist: read(t, v2, "blocklist.json"), Manifest: read(t, v1Dir, "manifest.json"), File: f, TempDir: tmp})
	if !errors.Is(err, plugins.ErrStaleBlock) {
		t.Fatalf("old blocklist with new list: %v", err)
	}
	// Lists signed by another key are refused.
	other, _, _ := ed25519.GenerateKey(nil)
	if _, err := plugins.VerifyList(other, read(t, blk, "plugins.json"), plugins.KindPlugins, 0); err == nil {
		t.Fatal("list verified with an unrelated key")
	}
}

// TestPublishResources checks a plugin's own limits reach the published
// manifest, and that a plugin whose oldest app can't read them is refused.
func TestPublishResources(t *testing.T) {
	py, tools := publishTools(t)
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "pluginkey")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	keyDir := t.TempDir()
	var secret bytes.Buffer
	if _, err := keygenPlain(&secret, filepath.Join(keyDir, pubFile)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(keyDir, keyFile), secret.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	example := filepath.Join(tools, "test", "example-plugin")
	all := map[string]any{"memory_mib": 2048, "cpus": 4, "processes": 512, "open_files": 4096}
	for _, c := range []struct {
		name      string
		min       string
		resources any
		want      *plugins.Resources
		refused   string
	}{
		{"every limit", "1.4.25", all, &plugins.Resources{MemoryMiB: 2048, CPUs: 4, Processes: 512, OpenFiles: 4096}, ""},
		{"one limit", "1.5.0", map[string]any{"memory_mib": 1024}, &plugins.Resources{MemoryMiB: 1024}, ""},
		{"no limits of its own", "1.2.1", nil, nil, ""},
		{"a minimum that turns the plugin off", "1.4.24", all, nil, "resources needs min_app_version 1.4.25 or newer"},
		{"a minimum too old to read them", "1.2.9", all, nil, "resources needs min_app_version 1.4.25 or newer"},
		{"more than the app allows", "1.4.25", map[string]any{"cpus": 65}, nil, `resources "cpus" must be 1 to 64`},
		{"a limit the app doesn't know", "1.4.25", map[string]any{"disk_mib": 100}, nil, `unknown resources key "disk_mib"`},
		{"no limit named", "1.3.0", map[string]any{}, nil, "resources must name at least one limit"},
		{"zero", "1.3.0", 0, nil, "resources must name at least one limit"},
		{"false", "1.3.0", false, nil, "resources must name at least one limit"},
		{"an empty string", "1.3.0", "", nil, "resources must name at least one limit"},
		{"a minimum with a v", "v1.3.0", all, nil, "min_app_version must be a plain version"},
		{"a minimum with a build part", "1.3.0+x", all, nil, "min_app_version must be a plain version"},
		{"no minimum", "", all, nil, "min_app_version must be a plain version"},
	} {
		t.Run(c.name, func(t *testing.T) {
			src := t.TempDir()
			copyTree(t, example, src)
			meta := map[string]any{}
			if err := json.Unmarshal(read(t, example, "holyarrs-plugin.json"), &meta); err != nil {
				t.Fatal(err)
			}
			// Events need a newer app by themselves, so they are left out here.
			delete(meta["access"].(map[string]any), "events")
			meta["min_app_version"] = c.min
			if c.resources != nil {
				meta["resources"] = c.resources
			}
			b, err := json.Marshal(meta)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(src, "holyarrs-plugin.json"), b, 0o644); err != nil {
				t.Fatal(err)
			}
			tree := t.TempDir()
			out, err := exec.Command(py, filepath.Join(tools, "publish.py"), "publish", "--id", "example", "--version", "1.0.0",
				"--src", src, "--pluginkey", bin, "--key", filepath.Join(keyDir, keyFile),
				"--main-pub", filepath.Join(keyDir, pubFile), "--live-url", "", "--out", tree).CombinedOutput()
			if c.refused != "" {
				if err == nil || !strings.Contains(string(out), c.refused) {
					t.Fatalf("not refused with %q: %v\n%s", c.refused, err, out)
				}
				if left, _ := os.ReadDir(tree); len(left) != 0 {
					t.Fatalf("a refused run wrote into the tree: %v", left)
				}
				return
			}
			if err != nil {
				t.Fatalf("publish: %v\n%s", err, out)
			}
			for _, plat := range plugins.Platforms {
				dir := filepath.Join(tree, filepath.FromSlash(plugins.FileBase("example", "1.0.0", plat)))
				m, err := plugins.ParseManifest(read(t, dir, "manifest.json"))
				if err != nil {
					t.Fatalf("%s: %v", plat, err)
				}
				if !reflect.DeepEqual(m.Resources, c.want) {
					t.Fatalf("%s: resources %+v, want %+v", plat, m.Resources, c.want)
				}
			}
		})
	}
}

func copyTree(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.Walk(from, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		dst := filepath.Join(to, rel)
		if info.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(dst, b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, dir, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}
