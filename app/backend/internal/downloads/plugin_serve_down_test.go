package downloads

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
)

// A plugin can only send words. HolyArrs acts on the kind of error, so the
// words of the built-in code are read back as its errors.
func TestServedErrorKinds(t *testing.T) {
	for text, c := range map[string]struct {
		down bool
		is   error
	}{
		"the Downloader did not answer":                          {true, errDownloaderUnavailable},
		"the Downloader wants a sign-in":                         {true, ErrAuth},
		"the Downloader answered HTTP 503":                       {true, nil},
		"the Downloader answered HTTP 404":                       {false, nil},
		"context deadline exceeded":                              {true, errDownloaderUnavailable},
		ErrUncertain.Error() + "\nthe Downloader did not answer": {true, errDownloaderUnavailable},
		"download not found in the Downloader":                   {false, ErrNotFound},
		"the torrent belongs to another category":                {false, ErrOtherCategory},
		"transmission refused the call":                          {false, nil},
		"tracker: the Downloader did not answer, said nobody":    {false, nil},
	} {
		err := ServedError(errors.New(text))
		if err.Error() != text || unreachable(err) != c.down || c.is != nil && !errors.Is(err, c.is) {
			t.Errorf("%q: got %v, down %v", text, err, unreachable(err))
		}
	}
	if err := ServedDown(errors.New("the plugin is not running")); !unreachable(err) || err.Error() != "the plugin is not running" {
		t.Errorf("a stopped plugin: %v", err)
	}
}

type downPluginClient struct {
	pluginClient
	err error
}

func (p *downPluginClient) Get(context.Context, string) (Job, error)        { return Job{}, p.err }
func (p *downPluginClient) Add(context.Context, AddRequest) (string, error) { return "", p.err }

// A served Transmission that is down rests and the Release waits for it, as
// with the built-in code. It is not a Release Transmission turned down.
func TestGrabToPluginServedTransmissionThatIsDown(t *testing.T) {
	for _, c := range []struct{ text, state string }{
		{"the Downloader did not answer", "unreachable"},
		{"the Downloader wants a sign-in", "auth_failed"},
	} {
		w, m := setup(t)
		w.exec(t, "UPDATE downloaders SET adapter = 'transmission', plugin = 'transmission'")
		w.exec(t, "UPDATE sources SET url = 'plugin://idx', allow_local_network = 0")
		w.exec(t, "UPDATE releases SET link_ref = 'plugin://idx/get?id=1', info_hash = NULL WHERE id = ?", w.relID)
		m.Engine = nil
		m.PluginServe = func(string, PluginConn) Engine { return &downPluginClient{err: ServedError(errors.New(c.text))} }
		m.SourceTransport = func(context.Context, domain.Source) (http.RoundTripper, error) {
			return rtFunc(func(r *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/x-bittorrent"}},
					Body: io.NopCloser(bytes.NewReader(grabPayload)), Request: r}, nil
			}), nil
		}
		_, err := m.Grab(context.Background(), w.slotID, w.relID, domain.System)
		var rest *RestingError
		if !errors.As(err, &rest) {
			t.Errorf("%s: want a rest, got %v", c.text, err)
		}
		ds, err := database.Select[domain.Downloader](context.Background(), w.s.Read(), "downloaders", "1 = 1")
		if err != nil || len(ds) != 1 || ds[0].State != c.state || ds[0].BackoffUntil == nil {
			t.Errorf("%s: %v %+v", c.text, err, ds)
		}
	}
}

// Plugins reach hosts by name only, so a Downloader saved by IP address could
// never be served. The owner is told when naming the plugin, not by an outage.
func TestPluginServeNeedsAName(t *testing.T) {
	plugin, clear := "transmission", ""
	for _, u := range []string{"http://192.168.1.10:9091", "http://[fd00::1]:9091", "http://localhost:9091", "http://tr.localhost:9091", "http://127.1:9091", "http://192.168.1.10.:9091"} {
		d := domain.Downloader{Adapter: "transmission"}
		if err := fill(Input{Name: "T", URL: u, Plugin: &plugin}, &d, false); !errors.Is(err, ErrPluginHost) {
			t.Errorf("%s: %v", u, err)
		}
		d = domain.Downloader{Adapter: "transmission", Plugin: plugin, URL: "http://transmission:9091"}
		if err := fill(Input{Name: "T", URL: u}, &d, false); !errors.Is(err, ErrPluginHost) {
			t.Errorf("moved to %s: %v", u, err)
		}
		if err := fill(Input{Name: "T", URL: u, Plugin: &clear}, &d, false); err != nil {
			t.Errorf("%s with the built-in code: %v", u, err)
		}
	}
}

// A password typed while the switch is off is typed for HolyArrs. A plugin
// named earlier must not get it when the switch is turned on again.
func TestPluginServeHeldPasswordFreesTheName(t *testing.T) {
	a := &Web{Downloads: &Manager{}}
	for secret, freed := range map[string]bool{"new": true, "": false, secrets.Masked: false} {
		in := Input{Name: "T", Secret: secret}
		a.keepPluginHeld(&in)
		if got := in.Plugin != nil && *in.Plugin == ""; got != freed {
			t.Errorf("secret %q: name cleared %v, want %v", secret, got, freed)
		}
	}
	// The built-in code reaches an IP address, so moving there never asks about a hidden name.
	in := Input{Name: "T", URL: "http://192.168.1.10:9091"}
	if a.keepPluginHeld(&in); in.Plugin == nil || *in.Plugin != "" {
		t.Error("a move to an IP address kept the name")
	}
}

// "The plugin has no such job" was said without asking anyone, so it must not
// end the rest of a Downloader that is down.
func TestDownloaderGuardKeepsRestingAfterAnUnofferedJob(t *testing.T) {
	r := outbound.New([]byte("isolated-test-registry-key"), outbound.Options{Threshold: 2, Cooldown: time.Minute})
	s := &guardedStub{err: errDownloaderUnavailable}
	g := &guardedEngine{Engine: s, target: outbound.Target{Kind: "downloader", Identity: []string{"owned"}}, begin: r.Begin}
	_, _ = g.Health(context.Background())
	s.err = ErrNotSupported
	_, _ = g.Health(context.Background())
	s.err = errDownloaderUnavailable
	_, _ = g.Health(context.Background())
	if _, err := g.Health(context.Background()); !errors.Is(err, outbound.ErrSuppressed) {
		t.Fatalf("two failures in a row must rest it, got %v", err)
	}
}
