package hooks

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/downloads"
)

// AddJob is what a download-client plugin receives for one grab: the
// .torrent or .nzb file, or a magnet link. Never the indexer's own link,
// which can hold the keys of other sites.
type AddJob struct {
	Name     string `json:"name"`
	Category string `json:"category,omitempty"`
	File     []byte `json:"file,omitempty"`
	Magnet   string `json:"magnet,omitempty"`
	InfoHash string `json:"info_hash,omitempty"`
	Stopped  bool   `json:"stopped,omitempty"`
	// Sent only for a Downloader the plugin serves in place of a built-in
	// kind, whose code reads them: the folder to save in, ids that belong to
	// other downloads, and a lookup after a restart that must never add again.
	SavePath      string   `json:"save_path,omitempty"`
	Skip          []string `json:"skip,omitempty"`
	ReconcileOnly bool     `json:"reconcile_only,omitempty"`
}

// PluginEngine is a download client served by a plugin through the Broker.
// It implements downloads.Engine plus pause and resume of one item.
type PluginEngine struct {
	Broker *Broker
	Plugin string
	// Wait is how long one call waits for the plugin; 0 means 30 seconds.
	Wait time.Duration
	// Conn is the Downloader the plugin serves in place of a built-in kind.
	// Every job then carries it as "downloader"; nil sends none, as for a
	// Downloader of the plugin's own kind (plugin://<id>).
	Conn *downloads.PluginConn
}

var (
	_ downloads.Engine    = (*PluginEngine)(nil)
	_ downloads.AllLister = (*PluginEngine)(nil)
)

// errUnreadable is an answer that came but is not what the job asks for.
var errUnreadable = errors.New("the plugin's answer could not be read")

func (e *PluginEngine) call(ctx context.Context, op string, in, out any) error {
	return e.callFor(ctx, "", op, in, out)
}

// callFor is call for one download. A served Downloader's job then also names
// the category HolyArrs sent it with, as the built-in code looks there too.
func (e *PluginEngine) callFor(ctx context.Context, id, op string, in, out any) error {
	w := e.Wait
	if w <= 0 {
		w = 30 * time.Second
	}
	if e.Conn != nil {
		c := *e.Conn
		if id != "" && c.SentWith != nil {
			if sent := c.SentWith(ctx, id); sent != "" && !slices.Contains(c.Categories, sent) {
				c.Categories = append(slices.Clone(c.Categories), sent)
			}
		}
		var err error
		if in, err = withDownloader(in, c); err != nil {
			return err
		}
	}
	raw, err := e.Broker.Call(ctx, e.Plugin, Downloader, op, in, w)
	if err != nil && e.Conn != nil {
		return servedErr(err)
	}
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return errUnreadable
	}
	return nil
}

// Health asks the plugin for its version.
func (e *PluginEngine) Health(ctx context.Context) (downloads.Health, error) {
	var v struct {
		Version string `json:"version"`
	}
	if err := e.call(ctx, "health", nil, &v); err != nil {
		return downloads.Health{}, err
	}
	return downloads.Health{Version: clip(v.Version, 60), At: time.Now()}, nil
}

// Add hands the plugin the release file or magnet.
func (e *PluginEngine) Add(ctx context.Context, r downloads.AddRequest) (string, error) {
	a := AddJob{Name: r.Name, Category: r.Category, InfoHash: r.InfoHash, Stopped: r.Stopped}
	if e.Conn != nil {
		a.SavePath, a.ReconcileOnly = r.SavePath, r.ReconcileOnly
		for id := range r.Skip {
			a.Skip = append(a.Skip, id)
		}
		slices.Sort(a.Skip)
	}
	switch {
	case a.ReconcileOnly:
		// A lookup sends nothing to add.
	case len(r.File) > 0:
		a.File = r.File
	case strings.HasPrefix(r.URL, "magnet:"):
		a.Magnet = r.URL
	default:
		return "", errors.New("a plugin download client takes the release file, and it could not be read")
	}
	var v struct {
		ID string `json:"id"`
	}
	if err := e.call(ctx, "add", a, &v); err != nil {
		if e.Conn != nil {
			return "", servedAddErr(err)
		}
		return "", err
	}
	if v.ID == "" && a.ReconcileOnly {
		return "", nil // not found: the caller treats it as not known yet
	}
	if v.ID == "" {
		err := errors.New("the plugin took the release but gave no id")
		if e.Conn != nil {
			return "", errors.Join(downloads.ErrUncertain, err)
		}
		return "", err
	}
	return clip(v.ID, 200), nil
}

// List is the plugin's queue for category.
func (e *PluginEngine) List(ctx context.Context, category string) ([]downloads.Job, error) {
	var out []downloads.Job
	err := e.call(ctx, "list", map[string]string{"category": category}, &out)
	return out, err
}

// ListAll is every torrent in a served Downloader, whatever its category, so
// one that shares the files is seen before they are deleted. A plugin that
// cannot list them all is an error, never downloads.ErrNotSupported: that
// would fall back to one category and make shared files look free.
func (e *PluginEngine) ListAll(ctx context.Context) ([]downloads.Job, error) {
	if e.Conn == nil {
		return nil, downloads.ErrNotSupported // the plugin's own kind has no such job
	}
	var out []downloads.Job
	err := e.call(ctx, "list_all", nil, &out)
	return out, err
}

// Get is one download.
func (e *PluginEngine) Get(ctx context.Context, id string) (downloads.Job, error) {
	var out downloads.Job
	if err := e.callFor(ctx, id, "get", map[string]string{"id": id}, &out); err != nil {
		if e.Conn != nil {
			return downloads.Job{}, err
		}
		return downloads.Job{}, downloads.ErrNotFound
	}
	if e.Conn != nil {
		fillPriorities(&out)
	}
	return out, nil
}

// fillPriorities works out which files of a finished torrent were switched on
// when the plugin does not say. The client finished, so an incomplete file is
// one the owner switched off. It can lie on disk at its full size with holes in
// it, and the import leaves it out only when the others are known to be on.
func fillPriorities(j *downloads.Job) {
	if j.State != downloads.StateFinished || slices.ContainsFunc(j.Files, func(f downloads.File) bool { return f.Priority != 0 }) {
		return
	}
	if !slices.ContainsFunc(j.Files, func(f downloads.File) bool { return f.Progress < 1 && f.Size > 0 }) {
		return // every file is there
	}
	for i, f := range j.Files {
		if f.Progress >= 1 || f.Size == 0 {
			j.Files[i].Priority = 1
		}
	}
}

// servedErr reads a served Downloader's error as the built-in code's own. A
// plugin that is stopped, or does not answer in time, is a Downloader that is down.
func servedErr(err error) error {
	for _, down := range []error{ErrNoProvider, ErrTimeout, ErrDropped, ErrBusy} {
		if errors.Is(err, down) {
			return downloads.ServedDown(err)
		}
	}
	return downloads.ServedError(err)
}

// servedAddErr marks an add whose outcome is unknown, so HolyArrs looks the
// torrent up again rather than send the Release somewhere else: the plugin
// said so, its answer never came back or was no answer, or HolyArrs itself
// stopped waiting while the plugin went on.
func servedAddErr(err error) error {
	if strings.HasPrefix(err.Error(), downloads.ErrUncertain.Error()) || errors.Is(err, ErrTimeout) || errors.Is(err, ErrDropped) ||
		errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, errUnreadable) {
		return errors.Join(downloads.ErrUncertain, err)
	}
	return err
}

// Remove removes one download, with its files when asked. A plugin that
// answers it does not support that (deleting the files, say) is marked as
// not offering it, so HolyArrs stops asking the same again.
func (e *PluginEngine) Remove(ctx context.Context, id string, deleteFiles bool) error {
	err := e.callFor(ctx, id, "remove", map[string]any{"id": id, "delete_files": deleteFiles}, nil)
	if err == nil {
		return nil
	}
	if low := strings.ToLower(err.Error()); strings.Contains(low, "not supported") || strings.Contains(low, "unsupported") ||
		deleteFiles && strings.Contains(low, "use keep files") { // Internet Archive Music's words
		return notOffered{err}
	}
	return err
}

// notOffered is downloads.ErrNotSupported that reads as the plugin's own reason.
type notOffered struct{ error }

func (notOffered) Is(target error) bool { return target == downloads.ErrNotSupported }

// PauseItem pauses one download.
func (e *PluginEngine) PauseItem(ctx context.Context, id string) error {
	return e.callFor(ctx, id, "pause", map[string]string{"id": id}, nil)
}

// ResumeItem resumes one download.
func (e *PluginEngine) ResumeItem(ctx context.Context, id string) error {
	return e.callFor(ctx, id, "resume", map[string]string{"id": id}, nil)
}

// SetSeedGoal hands a served Downloader's torrent the seed goal of its Source,
// as the built-in code does. A goal left out is not sent.
func (e *PluginEngine) SetSeedGoal(ctx context.Context, id string, g domain.SeedGoal) error {
	if e.Conn == nil {
		return downloads.ErrNotSupported // the plugin's own kind has no such job
	}
	if g.Ratio == nil && g.Minutes == nil {
		return nil
	}
	in := struct {
		ID      string   `json:"id"`
		Ratio   *float64 `json:"ratio,omitempty"`
		Minutes *int     `json:"minutes,omitempty"`
	}{id, g.Ratio, g.Minutes}
	return e.callFor(ctx, id, "seed_goal", in, nil)
}

// withDownloader adds the Downloader to a job's fields. Jobs stay one flat
// object, so a plugin reads its own fields where it always did.
func withDownloader(in any, c downloads.PluginConn) (map[string]json.RawMessage, error) {
	out := map[string]json.RawMessage{}
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(b, &out); err != nil {
			return nil, err
		}
	}
	conn, err := json.Marshal(c)
	if err != nil {
		return nil, err
	}
	out["downloader"] = conn
	return out, nil
}
