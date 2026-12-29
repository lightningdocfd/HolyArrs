package downloads

import (
	"bytes"
	"context"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// A Transmission Downloader with a plugin set is served by that plugin, which
// gets the address and sign-in the owner saved on the Downloader.
func TestPluginServesTransmission(t *testing.T) {
	d := domain.Downloader{Adapter: "transmission", Protocol: "torrent", URL: "http://transmission:9091", Username: "me", Category: "holyarrs", CategoryShows: "tv", Plugin: "transmission"}
	d.ID = 7
	m := &Manager{}
	e, err := m.engineWith(d, "pw")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := e.(*Transmission); !ok {
		t.Fatalf("without plugin support the built-in serves it, got %T", e)
	}
	var plugin string
	var conn PluginConn
	client := &pluginClient{}
	m.PluginServe = func(id string, c PluginConn) Engine { plugin, conn = id, c; return client }
	if e, err = m.engineWith(d, "pw"); err != nil || e != client {
		t.Fatalf("engine %T %v", e, err)
	}
	if conn.SentWith == nil {
		t.Fatal("the plugin's engine cannot look up the category a torrent was sent with")
	}
	conn.SentWith = nil
	want := PluginConn{ID: 7, URL: "http://transmission:9091", Username: "me", Secret: "pw", Category: "holyarrs", Categories: []string{"holyarrs", "tv"}}
	if plugin != "transmission" || !reflect.DeepEqual(conn, want) {
		t.Fatalf("plugin %q conn %+v", plugin, conn)
	}
	d.Plugin = ""
	if e, _ = m.engineWith(d, "pw"); e == client {
		t.Fatal("a Downloader with no plugin went to the plugin")
	}
}

func TestPluginServeSetting(t *testing.T) {
	s := func(v string) *string { return &v }
	for _, c := range []struct {
		name, adapter string
		plugin        *string
		want          string
		ok            bool
	}{
		{"transmission", "transmission", s(" transmission "), "transmission", true},
		{"left out", "transmission", nil, "", true},
		{"cleared", "transmission", s(""), "", true},
		{"other kind", "qbittorrent", s("qbittorrent"), "", false},
		{"bad id", "transmission", s("../x"), "", false},
		{"plugin address", "transmission", s("plugin://transmission"), "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			var d domain.Downloader
			err := fill(Input{Name: "T", Adapter: c.adapter, URL: "http://transmission:9091", Plugin: c.plugin}, &d, true)
			if (err == nil) != c.ok || c.ok && d.Plugin != c.want {
				t.Fatalf("err %v plugin %q", err, d.Plugin)
			}
		})
	}
	// Left out on an edit, the plugin stays.
	d := domain.Downloader{Adapter: "transmission", Plugin: "transmission"}
	if err := fill(Input{Name: "T"}, &d, false); err != nil || d.Plugin != "transmission" {
		t.Fatalf("edit: %v %q", err, d.Plugin)
	}
}

// A grab to a plugin-served Downloader hands the plugin the file, as for any
// plugin download client, even from a Source the built-in could not fetch.
func TestGrabToPluginServedTransmission(t *testing.T) {
	w, m := setup(t)
	w.exec(t, "UPDATE downloaders SET adapter = 'transmission', plugin = 'transmission'")
	w.exec(t, "UPDATE sources SET url = 'plugin://idx', allow_local_network = 0")
	w.exec(t, "UPDATE releases SET link_ref = 'plugin://idx/get?id=1', info_hash = NULL WHERE id = ?", w.relID)
	client := &pluginClient{}
	m.Engine = nil
	m.PluginServe = func(id string, _ PluginConn) Engine { return client }
	m.SourceTransport = func(_ context.Context, src domain.Source) (http.RoundTripper, error) {
		return rtFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/x-bittorrent"}},
				Body: io.NopCloser(bytes.NewReader(grabPayload)), Request: r}, nil
		}), nil
	}
	if _, err := m.Grab(context.Background(), w.slotID, w.relID, domain.System); err != nil {
		t.Fatal(err)
	}
	if len(client.adds) != 1 || !bytes.Equal(client.adds[0].File, grabPayload) {
		t.Fatalf("plugin got %+v", client.adds)
	}
}

// route: POST /api/v1/downloaders
// route: PUT /api/v1/downloaders/{id}
// The plugin field only counts while the downloader_plugins switch is on;
// off, it is dropped and the built-in serves the Downloader.
func TestPluginServeRoutes(t *testing.T) {
	t.Parallel()
	add := body(map[string]any{"name": "T", "kind": "transmission", "url": "http://transmission:9091", "username": "me", "secret": "pw", "plugin": "transmission"})

	srv, _ := dlServer(t)
	var off DownloaderView
	_ = json.Unmarshal(do(t, "POST", srv.URL+"/api/v1/downloaders", add, 201), &off)
	if off.Plugin != "" {
		t.Fatalf("switch off: plugin %q was saved", off.Plugin)
	}

	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	v, err := secrets.Open(context.Background(), s, make([]byte, secrets.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	var conn PluginConn
	m := &Manager{Store: s, FromVault: v.Get, PluginServe: func(_ string, c PluginConn) Engine { conn = c; return &pluginClient{} }}
	on := webRig(t, &Web{Store: s, Metadata: metadata.Lab(), Secrets: v, Downloads: m})
	var d DownloaderView
	_ = json.Unmarshal(do(t, "POST", on.URL+"/api/v1/downloaders", add, 201), &d)
	if d.Plugin != "transmission" {
		t.Fatalf("switch on: plugin %q", d.Plugin)
	}
	var res struct {
		OK      bool   `json:"ok"`
		Version string `json:"version"`
	}
	_ = json.Unmarshal(do(t, "POST", on.URL+"/api/v1/downloaders/"+itoa(d.ID)+"/test", "", 200), &res)
	if conn.Secret != "pw" || conn.URL != "http://transmission:9091" || conn.ID != d.ID {
		t.Fatalf("the plugin was not asked for this Downloader: %+v (test %+v)", conn, res)
	}
	do(t, "PUT", on.URL+"/api/v1/downloaders/"+itoa(d.ID), body(map[string]any{"name": "T", "plugin": "qbit/x"}), 400)
	var cleared DownloaderView
	_ = json.Unmarshal(do(t, "PUT", on.URL+"/api/v1/downloaders/"+itoa(d.ID), body(map[string]any{"name": "T", "plugin": ""}), 200), &cleared)
	if cleared.Plugin != "" {
		t.Fatalf("cleared plugin stayed %q", cleared.Plugin)
	}
}

// A served Downloader gets the file with trackers and web seeds that point at
// the home network left out, as the built-in Transmission code sends it,
// unless the Source may reach the home network.
func TestGrabToPluginServedTransmissionCleansTheFile(t *testing.T) {
	home := []byte("d8:announce24:http://10.0.0.5/announce4:infod6:lengthi1e4:name1:a12:piece lengthi16384e6:pieces20:aaaaaaaaaaaaaaaaaaaae8:url-listl20:http://192.168.1.9/xee")
	want, err := torrentFileHash(home)
	if err != nil {
		t.Fatal(err)
	}
	for _, allow := range []bool{false, true} {
		w, m := setup(t)
		w.exec(t, "UPDATE downloaders SET adapter = 'transmission', plugin = 'transmission'")
		w.exec(t, "UPDATE sources SET url = 'plugin://idx', allow_local_network = ?", allow)
		w.exec(t, "UPDATE releases SET link_ref = 'plugin://idx/get?id=1', info_hash = NULL WHERE id = ?", w.relID)
		client := &pluginClient{}
		m.Engine = nil
		m.PluginServe = func(string, PluginConn) Engine { return client }
		m.SourceTransport = func(context.Context, domain.Source) (http.RoundTripper, error) {
			return rtFunc(func(r *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/x-bittorrent"}},
					Body: io.NopCloser(bytes.NewReader(home)), Request: r}, nil
			}), nil
		}
		if _, err := m.Grab(context.Background(), w.slotID, w.relID, domain.System); err != nil {
			t.Fatal(err)
		}
		if len(client.adds) != 1 {
			t.Fatalf("allow %v: plugin got %d adds", allow, len(client.adds))
		}
		got := string(client.adds[0].File)
		if has := strings.Contains(got, "10.0.0.5") || strings.Contains(got, "192.168.1.9"); has != allow {
			t.Fatalf("allow %v: home addresses kept = %v: %q", allow, has, got)
		}
		if h, err := torrentFileHash(client.adds[0].File); err != nil || h != want {
			t.Fatalf("allow %v: the info hash changed: %v %v", allow, h, err)
		}
	}
}

// route: PUT /api/v1/downloaders/{id}
// route: POST /api/v1/downloaders/{id}/test
// The saved password was given to HolyArrs, not to a plugin, so naming one on
// a saved Downloader needs it typed again, in a save and in a Test alike.
func TestPluginServeAsksForThePasswordAgain(t *testing.T) {
	t.Parallel()
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	v, err := secrets.Open(context.Background(), s, make([]byte, secrets.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	var sent []PluginConn
	m := &Manager{Store: s, FromVault: v.Get, PluginServe: func(_ string, c PluginConn) Engine { sent = append(sent, c); return &pluginClient{} }}
	on := webRig(t, &Web{Store: s, Metadata: metadata.Lab(), Secrets: v, Downloads: m})
	form := func(plugin, secret string) string {
		return body(map[string]any{"name": "T", "url": "http://transmission:9091", "username": "me", "secret": secret, "plugin": plugin})
	}
	var d DownloaderView
	_ = json.Unmarshal(do(t, "POST", on.URL+"/api/v1/downloaders", body(map[string]any{"name": "T", "kind": "transmission", "url": "http://transmission:9091", "username": "me", "secret": "pw"}), 201), &d)
	one := on.URL + "/api/v1/downloaders/" + itoa(d.ID)

	for _, secret := range []string{"", secrets.Masked} {
		for _, call := range [][2]string{{"PUT", one}, {"POST", one + "/test"}} {
			if got := string(do(t, call[0], call[1], form("transmission", secret), 409)); !strings.Contains(got, ErrPluginKey.Error()) {
				t.Fatalf("%s with secret %q: %s", call[0], secret, got)
			}
		}
	}
	if len(sent) != 0 {
		t.Fatalf("the plugin was handed %+v", sent)
	}

	do(t, "POST", one+"/test", form("transmission", "typed"), 200)
	if len(sent) != 1 || sent[0].Secret != "typed" {
		t.Fatalf("test with a typed password: %+v", sent)
	}
	do(t, "PUT", one, form("transmission", "typed"), 200)
	// The plugin already has it, so later edits and tests don't ask.
	do(t, "PUT", one, form("transmission", ""), 200)
	do(t, "POST", one+"/test", form("transmission", secrets.Masked), 200)
	// Another plugin is someone new; the built-in code is not.
	do(t, "PUT", one, form("other", ""), 409)
	do(t, "PUT", one, form("", ""), 200)
	do(t, "PUT", one, form("transmission", ""), 409)
}

// With no saved password there is nothing to protect.
func TestPluginServeWithoutAPasswordAsksNothing(t *testing.T) {
	saved := domain.Downloader{Adapter: "transmission", Protocol: "torrent", Name: "T", URL: "http://transmission:9091", Category: "holyarrs"}
	plugin := "transmission"
	m := &Manager{PluginServe: func(string, PluginConn) Engine { return &pluginClient{} }}
	if _, _, err := m.CheckTyped(context.Background(), saved, Input{Name: "T", Plugin: &plugin}); err != nil {
		t.Fatal(err)
	}
}

// A link that redirects to a magnet gives the hash the Release did not name.
func TestGrabToPluginServedTransmissionReadsTheMagnetsHash(t *testing.T) {
	for name, xt := range map[string]string{"hex": strings.ToUpper(hash), "base32": hashB32(t, hash)} {
		t.Run(name, func(t *testing.T) {
			w, m := setup(t)
			w.exec(t, "UPDATE downloaders SET adapter = 'transmission', plugin = 'transmission'")
			w.exec(t, "UPDATE sources SET url = 'plugin://idx', allow_local_network = 0")
			w.exec(t, "UPDATE releases SET link_ref = 'plugin://idx/get?id=1', info_hash = NULL WHERE id = ?", w.relID)
			client := &pluginClient{}
			m.Engine = nil
			m.PluginServe = func(string, PluginConn) Engine { return client }
			m.SourceTransport = func(context.Context, domain.Source) (http.RoundTripper, error) {
				return rtFunc(func(r *http.Request) (*http.Response, error) {
					return &http.Response{StatusCode: 302, Header: http.Header{"Location": {"magnet:?xt=urn:btih:" + xt + "&dn=x"}},
						Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
				}), nil
			}
			if _, err := m.Grab(context.Background(), w.slotID, w.relID, domain.System); err != nil {
				t.Fatal(err)
			}
			if len(client.adds) != 1 || !strings.HasPrefix(client.adds[0].URL, "magnet:") || client.adds[0].InfoHash != hash {
				t.Fatalf("plugin got %+v", client.adds)
			}
		})
	}
}

func hashB32(t *testing.T, h string) string {
	t.Helper()
	b, err := hex.DecodeString(h)
	if err != nil {
		t.Fatal(err)
	}
	return base32.StdEncoding.EncodeToString(b)
}

// Removing a plugin takes its name off its Downloaders and leaves the others.
func TestPluginRemovedFreesItsDownloaders(t *testing.T) {
	w, m := setup(t)
	w.exec(t, "UPDATE downloaders SET adapter = 'transmission', plugin = 'transmission', state = 'unreachable', fail_count = 3, last_error = 'the plugin is not running'")
	read := func() (d domain.Downloader) {
		t.Helper()
		ds, err := database.Select[domain.Downloader](context.Background(), w.s.Read(), "downloaders", "1 = 1")
		if err != nil || len(ds) == 0 {
			t.Fatal(err)
		}
		return ds[0]
	}
	if err := m.PluginRemoved(context.Background(), "other"); err != nil {
		t.Fatal(err)
	}
	if d := read(); d.Plugin != "transmission" || d.FailCount != 3 {
		t.Fatalf("another plugin's removal changed it: %+v", d)
	}
	if err := m.PluginRemoved(context.Background(), "transmission"); err != nil {
		t.Fatal(err)
	}
	if d := read(); d.Plugin != "" || d.State != "ok" || d.FailCount != 0 || d.LastError != "" {
		t.Fatalf("still tied to the plugin: %+v", d)
	}
}

// route: PUT /api/v1/downloaders/{id}
// With the switch off again a plugin's name can be cleared, never set.
func TestPluginServeClearsWhileHeld(t *testing.T) {
	t.Parallel()
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	plugin := "transmission"
	saved, err := Add(context.Background(), s, nil, Input{Name: "T", Adapter: "transmission", URL: "http://transmission:9091", Plugin: &plugin}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	off := webRig(t, &Web{Store: s, Metadata: metadata.Lab(), Downloads: &Manager{Store: s}})
	for _, c := range []struct{ send, want string }{{"other", "transmission"}, {"", ""}, {"transmission", ""}} {
		var got DownloaderView
		_ = json.Unmarshal(do(t, "PUT", off.URL+"/api/v1/downloaders/"+itoa(saved.ID), body(map[string]any{"name": "T", "plugin": c.send}), 200), &got)
		if got.Plugin != c.want {
			t.Fatalf("sent %q: plugin %q, want %q", c.send, got.Plugin, c.want)
		}
	}
}
