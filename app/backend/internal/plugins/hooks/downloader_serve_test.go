package hooks

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/downloads"
)

// A plugin that serves a built-in Downloader kind is told, in every job,
// which Downloader it is for, so one plugin can serve several of them.
func TestPluginEngineSendsTheDownloaderOnEveryOp(t *testing.T) {
	b := newTestBroker(map[string][]string{"transmission": {"sources.downloader"}})
	var seen []map[string]json.RawMessage
	stub(t, b, "transmission", Downloader, func(j Job) Answer {
		var p map[string]json.RawMessage
		if err := json.Unmarshal(j.Payload, &p); err != nil {
			return Answer{Error: "payload is not an object: " + string(j.Payload)}
		}
		seen = append(seen, p)
		switch j.Op {
		case "health":
			return Answer{Data: json.RawMessage(`{"version":"4.0.6"}`)}
		case "add":
			return Answer{Data: json.RawMessage(`{"id":"0123456789abcdef0123456789abcdef01234567"}`)}
		case "list":
			return Answer{Data: json.RawMessage(`[]`)}
		case "get":
			return Answer{Data: json.RawMessage(`{"ID":"0123456789abcdef0123456789abcdef01234567"}`)}
		}
		return Answer{Data: json.RawMessage(`{}`)}
	})
	conn := downloads.PluginConn{ID: 7, URL: "http://transmission:9091", Username: "me", Secret: "pw", Category: "holyarrs", Categories: []string{"holyarrs", "tv"}}
	e := &PluginEngine{Broker: b, Plugin: "transmission", Conn: &conn, Wait: time.Second}
	ctx := context.Background()
	if _, err := e.Health(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Add(ctx, downloads.AddRequest{Name: "Arrival", Category: "holyarrs", File: []byte("d8:announce")}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.List(ctx, "holyarrs"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Get(ctx, "0123456789abcdef0123456789abcdef01234567"); err != nil {
		t.Fatal(err)
	}
	if err := e.Remove(ctx, "0123456789abcdef0123456789abcdef01234567", true); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 5 {
		t.Fatalf("got %d jobs, want 5", len(seen))
	}
	for i, p := range seen {
		var got downloads.PluginConn
		if err := json.Unmarshal(p["downloader"], &got); err != nil || !reflect.DeepEqual(got, conn) {
			t.Fatalf("job %d: downloader = %s, want %+v", i, p["downloader"], conn)
		}
	}
	// The op's own fields are still there next to the Downloader.
	if string(seen[1]["name"]) != `"Arrival"` || string(seen[4]["delete_files"]) != "true" {
		t.Fatalf("op fields lost: add %v, remove %v", seen[1], seen[4])
	}
}

// A plugin Downloader of its own kind (plugin://<id>) gets the same jobs as
// before, with no Downloader in them.
func TestPluginEngineWithoutConnSendsNoDownloader(t *testing.T) {
	b := newTestBroker(map[string][]string{"dlplug": {"sources.downloader"}})
	var raw []string
	stub(t, b, "dlplug", Downloader, func(j Job) Answer {
		raw = append(raw, string(j.Payload))
		return Answer{Data: json.RawMessage(`[]`)}
	})
	e := &PluginEngine{Broker: b, Plugin: "dlplug", Wait: time.Second}
	if _, err := e.List(context.Background(), "music"); err != nil {
		t.Fatal(err)
	}
	if len(raw) != 1 || raw[0] != `{"category":"music"}` {
		t.Fatalf("payload = %v", raw)
	}
}

// A served Downloader gets what the built-in kind uses on an add: the save
// folder and, after a restart, a lookup that must never send the torrent again.
func TestPluginEngineServedAddCarriesWhatTheBuiltInUses(t *testing.T) {
	b := newTestBroker(map[string][]string{"transmission": {"sources.downloader"}})
	var adds []AddJob
	stub(t, b, "transmission", Downloader, func(j Job) Answer {
		var a AddJob
		_ = json.Unmarshal(j.Payload, &a)
		adds = append(adds, a)
		if a.ReconcileOnly {
			return Answer{Data: json.RawMessage(`{"id":""}`)} // not there: the lookup found nothing
		}
		return Answer{Data: json.RawMessage(`{"id":"0123456789abcdef0123456789abcdef01234567"}`)}
	})
	e := &PluginEngine{Broker: b, Plugin: "transmission", Conn: &downloads.PluginConn{ID: 1, URL: "http://t:9091"}, Wait: time.Second}
	ctx := context.Background()
	if _, err := e.Add(ctx, downloads.AddRequest{Name: "A", Category: "c", File: []byte("x"), SavePath: "/downloads",
		Skip: map[string]bool{"ffff": true}}); err != nil {
		t.Fatal(err)
	}
	id, err := e.Add(ctx, downloads.AddRequest{Name: "A", Category: "c", InfoHash: "0123", ReconcileOnly: true})
	if err != nil || id != "" {
		t.Fatalf("reconcile: %q %v", id, err)
	}
	if len(adds) != 2 || adds[0].SavePath != "/downloads" || len(adds[0].Skip) != 1 || adds[0].Skip[0] != "ffff" ||
		!adds[1].ReconcileOnly || len(adds[1].File) != 0 || adds[1].InfoHash != "0123" {
		t.Fatalf("adds %+v", adds)
	}
}

// A served Downloader's get errors are read as the built-in code's are: only
// "not found" says the download is gone, and another category says the owner
// moved it. An outage must never read as a download removed by hand.
func TestPluginEngineServedGetErrors(t *testing.T) {
	b := newTestBroker(map[string][]string{"transmission": {"sources.downloader"}})
	var answer string
	stub(t, b, "transmission", Downloader, func(Job) Answer { return Answer{Error: answer} })
	served := &PluginEngine{Broker: b, Plugin: "transmission", Conn: &downloads.PluginConn{ID: 1, URL: "http://t:9091"}, Wait: time.Second}
	own := &PluginEngine{Broker: b, Plugin: "transmission", Wait: time.Second}
	for _, c := range []struct {
		answer          string
		notFound, other bool
	}{
		{"download not found in the Downloader", true, false},
		{"the torrent belongs to another category", false, true},
		{"the Downloader did not answer", false, false},
		{"the Downloader wants a sign-in", false, false},
	} {
		answer = c.answer
		_, err := served.Get(context.Background(), "0123456789abcdef0123456789abcdef01234567")
		if errors.Is(err, downloads.ErrNotFound) != c.notFound || errors.Is(err, downloads.ErrOtherCategory) != c.other || err == nil {
			t.Errorf("%q: got %v", c.answer, err)
		}
		// A plugin Downloader of its own kind keeps reading every error as not found.
		if _, err := own.Get(context.Background(), "x"); !errors.Is(err, downloads.ErrNotFound) {
			t.Errorf("own kind %q: got %v", c.answer, err)
		}
	}
}

// An add to a served Downloader whose outcome is unknown, said by the plugin
// or because its answer never came, stops HolyArrs sending the Release on.
func TestPluginEngineServedAddUncertain(t *testing.T) {
	b := newTestBroker(map[string][]string{"transmission": {"sources.downloader"}})
	var answer string
	var hang time.Duration
	stub(t, b, "transmission", Downloader, func(Job) Answer { time.Sleep(hang); return Answer{Error: answer} })
	e := &PluginEngine{Broker: b, Plugin: "transmission", Conn: &downloads.PluginConn{ID: 1, URL: "http://t:9091"}, Wait: 200 * time.Millisecond}
	add := func() error {
		_, err := e.Add(context.Background(), downloads.AddRequest{Name: "A", Category: "c", File: []byte("x")})
		return err
	}
	answer = downloads.ErrUncertain.Error() + "\ntransmission gave no unambiguous torrent identity"
	if err := add(); !errors.Is(err, downloads.ErrUncertain) {
		t.Fatalf("plugin said unknown: %v", err)
	}
	answer = "the magnet needs its matching info hash"
	if err := add(); err == nil || errors.Is(err, downloads.ErrUncertain) {
		t.Fatalf("a plain refusal: %v", err)
	}
	answer, hang = "", 600*time.Millisecond
	if err := add(); !errors.Is(err, downloads.ErrUncertain) {
		t.Fatalf("no answer in time: %v", err)
	}
}

// A served Downloader lists every torrent, whatever its category, as the
// built-in code does: that is how another app's torrent on the same files is
// seen before Remove deletes them.
func TestPluginEngineServedListsEverything(t *testing.T) {
	b := newTestBroker(map[string][]string{"transmission": {"sources.downloader"}})
	var ops []string
	var refuse string
	stub(t, b, "transmission", Downloader, func(j Job) Answer {
		ops = append(ops, j.Op)
		if refuse != "" {
			return Answer{Error: refuse}
		}
		if j.Op != "list_all" {
			return Answer{Data: json.RawMessage(`[{"ID":"aa","Category":"holyarrs"}]`)}
		}
		return Answer{Data: json.RawMessage(`[{"ID":"aa","Category":"holyarrs"},{"ID":"bb","Category":"other-app"}]`)}
	})
	ctx := context.Background()
	served := &PluginEngine{Broker: b, Plugin: "transmission", Conn: &downloads.PluginConn{ID: 1, URL: "http://t:9091"}, Wait: time.Second}
	jobs, err := served.ListAll(ctx)
	if err != nil || len(jobs) != 2 || jobs[1].Category != "other-app" {
		t.Fatalf("served: %+v %v", jobs, err)
	}

	// ErrNotSupported would send HolyArrs back to the plugin's own category,
	// where the other app's torrent is missing and the files look free.
	refuse = `"list_all" is not supported`
	if _, err := served.ListAll(ctx); err == nil || errors.Is(err, downloads.ErrNotSupported) {
		t.Fatalf("a plugin without list_all must fail the check, got %v", err)
	}

	ops = nil
	own := &PluginEngine{Broker: b, Plugin: "transmission", Wait: time.Second}
	if _, err := own.ListAll(ctx); !errors.Is(err, downloads.ErrNotSupported) || len(ops) != 0 {
		t.Fatalf("a Downloader of the plugin's own kind: %v, jobs sent %v", err, ops)
	}
}

// The Source's seed goal reaches the plugin as the parts the Source set.
func TestPluginEngineServedSeedGoal(t *testing.T) {
	b := newTestBroker(map[string][]string{"transmission": {"sources.downloader"}})
	var got []string
	stub(t, b, "transmission", Downloader, func(j Job) Answer {
		var p map[string]json.RawMessage
		_ = json.Unmarshal(j.Payload, &p)
		if p["downloader"] == nil {
			return Answer{Error: "no Downloader"}
		}
		delete(p, "downloader")
		rest, _ := json.Marshal(p)
		got = append(got, j.Op+" "+string(rest))
		return Answer{Data: json.RawMessage(`{}`)}
	})
	served := &PluginEngine{Broker: b, Plugin: "transmission", Conn: &downloads.PluginConn{ID: 1, URL: "http://t:9091"}, Wait: time.Second}
	ratio, minutes := 1.5, 90
	for _, g := range []domain.SeedGoal{{Ratio: &ratio, Minutes: &minutes}, {Minutes: &minutes}, {}} {
		if err := served.SetSeedGoal(context.Background(), "abcd", g); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{`seed_goal {"id":"abcd","minutes":90,"ratio":1.5}`, `seed_goal {"id":"abcd","minutes":90}`}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q", got)
	}
	own := &PluginEngine{Broker: b, Plugin: "transmission", Wait: time.Second}
	if err := own.SetSeedGoal(context.Background(), "abcd", domain.SeedGoal{Ratio: &ratio}); !errors.Is(err, downloads.ErrNotSupported) || len(got) != 2 {
		t.Fatalf("a plugin's own kind: %v %q", err, got)
	}
}

// The other labels reach HolyArrs as Tags, where holyarrs-keep is read.
func TestPluginEngineServedKeepsTags(t *testing.T) {
	b := newTestBroker(map[string][]string{"transmission": {"sources.downloader"}})
	stub(t, b, "transmission", Downloader, func(Job) Answer {
		return Answer{Data: json.RawMessage(`{"ID":"abcd","Category":"holyarrs","Tags":["holyarrs-keep"]}`)}
	})
	served := &PluginEngine{Broker: b, Plugin: "transmission", Conn: &downloads.PluginConn{ID: 1, URL: "http://t:9091"}, Wait: time.Second}
	j, err := served.Get(context.Background(), "abcd")
	if err != nil || !reflect.DeepEqual(j.Tags, []string{downloads.KeepTag}) {
		t.Fatalf("job %+v %v", j, err)
	}
}
