package hooks

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/downloads"
)

const servedID = "0123456789abcdef0123456789abcdef01234567"

func servedEngine(t *testing.T, conn downloads.PluginConn, fn func(Job) Answer) *PluginEngine {
	t.Helper()
	b := newTestBroker(map[string][]string{"transmission": {"sources.downloader"}})
	stub(t, b, "transmission", Downloader, fn)
	return &PluginEngine{Broker: b, Plugin: "transmission", Conn: &conn, Wait: 200 * time.Millisecond}
}

// A torrent already gone counts as removed, and one moved to another category
// as moved, as with the built-in code. Anything else is still a failure.
func TestPluginEngineServedRemoveErrors(t *testing.T) {
	var answer string
	e := servedEngine(t, downloads.PluginConn{URL: "http://t:9091"}, func(Job) Answer { return Answer{Error: answer} })
	for _, c := range []struct {
		answer          string
		notFound, other bool
	}{
		{"download not found in the Downloader", true, false},
		{"the torrent belongs to another category", false, true},
		{"the Downloader did not answer", false, false},
		{"file not found: download not found in the Downloader", false, false},
	} {
		answer = c.answer
		err := e.Remove(context.Background(), servedID, true)
		if err == nil || errors.Is(err, downloads.ErrNotFound) != c.notFound || errors.Is(err, downloads.ErrOtherCategory) != c.other {
			t.Errorf("%q: got %v", c.answer, err)
		}
	}
}

// An add whose answer is lost or unusable may have arrived all the same, also
// when HolyArrs itself stops waiting. One the plugin never got did not.
func TestPluginEngineServedAddLostAnswer(t *testing.T) {
	var data string
	var hang time.Duration
	e := servedEngine(t, downloads.PluginConn{URL: "http://t:9091"}, func(Job) Answer {
		time.Sleep(hang)
		return Answer{Data: json.RawMessage(data)}
	})
	add := func(ctx context.Context) error {
		_, err := e.Add(ctx, downloads.AddRequest{Name: "A", Category: "c", File: []byte("x")})
		return err
	}
	for _, data = range []string{`{"id":""}`, `[]`} {
		if err := add(context.Background()); !errors.Is(err, downloads.ErrUncertain) {
			t.Errorf("answer %s: %v", data, err)
		}
	}
	hang = 100 * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if err := add(ctx); !errors.Is(err, downloads.ErrUncertain) {
		t.Errorf("HolyArrs stopped waiting: %v", err)
	}
	e.Broker.Drop("transmission")
	if err := add(context.Background()); err == nil || errors.Is(err, downloads.ErrUncertain) {
		t.Errorf("the plugin is not running: %v", err)
	}
}

// A finished torrent's incomplete file can only be one the owner switched off.
// A plugin that does not say so must not have it read as downloaded.
func TestPluginEngineServedFinishedFilesWithoutPriorities(t *testing.T) {
	var data string
	e := servedEngine(t, downloads.PluginConn{URL: "http://t:9091"}, func(Job) Answer { return Answer{Data: json.RawMessage(data)} })
	for _, c := range []struct {
		name, data string
		want       []int
	}{
		{"none told", `{"State":"finished","Files":[{"name":"a","size":9,"progress":1},{"name":"b","size":9,"progress":0.4},{"name":"empty","size":0}]}`, []int{1, 0, 1}},
		{"told", `{"State":"finished","Files":[{"name":"a","size":9,"progress":1,"priority":1},{"name":"b","size":9,"progress":1}]}`, []int{1, 0}},
		{"all complete", `{"State":"finished","Files":[{"name":"a","size":9,"progress":1}]}`, []int{0}},
		{"still coming", `{"State":"downloading","Files":[{"name":"a","size":9,"progress":1},{"name":"b","size":9,"progress":0.4}]}`, []int{0, 0}},
	} {
		data = c.data
		j, err := e.Get(context.Background(), servedID)
		if err != nil {
			t.Fatal(err)
		}
		var got []int
		for _, f := range j.Files {
			got = append(got, f.Priority)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: priorities %v, want %v", c.name, got, c.want)
		}
	}
}

// One torrent sent in a category since taken off the Downloader stays ours, as
// with the built-in code: only its own jobs name that category.
func TestPluginEngineServedOldCategory(t *testing.T) {
	var seen [][]string
	e := servedEngine(t, downloads.PluginConn{URL: "http://t:9091", Category: "new", Categories: []string{"new"},
		SentWith: func(_ context.Context, id string) string {
			if id == servedID {
				return "old"
			}
			return ""
		}}, func(j Job) Answer {
		var p struct {
			Downloader downloads.PluginConn `json:"downloader"`
		}
		_ = json.Unmarshal(j.Payload, &p)
		seen = append(seen, p.Downloader.Categories)
		return Answer{Data: json.RawMessage(`{}`)}
	})
	ctx := context.Background()
	_, _ = e.Get(ctx, servedID)
	_ = e.Remove(ctx, servedID, false)
	_, _ = e.Get(ctx, "ffff")
	_, _ = e.Health(ctx)
	want := [][]string{{"new", "old"}, {"new", "old"}, {"new"}, {"new"}}
	if !slices.EqualFunc(seen, want, slices.Equal) {
		t.Fatalf("categories %v, want %v", seen, want)
	}
}
