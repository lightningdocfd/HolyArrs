package downloads

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

var pluginIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// PluginAdapter says whether adapter is a download client a plugin serves:
// plugin-torrent, plugin-usenet, or plugin for a download type the plugin
// brings itself.
func PluginAdapter(adapter string) bool {
	return adapter == "plugin-torrent" || adapter == "plugin-usenet" || adapter == "plugin"
}

// PluginID reads the plugin id from a plugin download client's address,
// plugin://<id>.
func PluginID(raw string) (string, bool) {
	id, ok := strings.CutPrefix(raw, "plugin://")
	return id, ok && pluginIDRe.MatchString(id)
}

// PluginConn is the Downloader a plugin serves in place of the built-in code:
// the outside app's address and sign-in as the owner saved them, so one
// plugin can serve several Downloaders of its kind.
type PluginConn struct {
	ID       int64  `json:"id"`
	URL      string `json:"url"`
	Username string `json:"username,omitempty"`
	Secret   string `json:"secret,omitempty"`
	Category string `json:"category,omitempty"`
	// Categories are every category HolyArrs follows on the Downloader, the
	// main one first, as the built-in code takes them.
	Categories []string `json:"categories,omitempty"`
	// SentWith names the category HolyArrs sent one torrent with (see sentWith).
	// The plugin gets it among Categories, only in jobs for that torrent.
	SentWith func(ctx context.Context, id string) string `json:"-"`
}

// ErrOtherCategory is the answer for a download that now sits in a category
// HolyArrs does not follow: the owner moved it, so it is not gone.
var ErrOtherCategory = errTransmissionForeign

// pluginServable are the built-in kinds a plugin may serve. Each kind is
// added once its official plugin answers what HolyArrs asks of that kind;
// Transmission needs only the calls every plugin download client has.
var pluginServable = map[string]bool{"transmission": true}

// pluginServed says a plugin serves d in place of the built-in code.
func (m *Manager) pluginServed(d domain.Downloader) bool {
	return d.Plugin != "" && pluginServable[d.Adapter] && m.PluginServe != nil
}

// pluginReaches says a plugin may be let to the host of raw: a name, as the
// Plugins page takes no IP address and not this computer itself.
func pluginReaches(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || net.ParseIP(u.Hostname()) != nil {
		return false
	}
	labels := strings.Split(strings.ToLower(strings.TrimSuffix(u.Hostname(), ".")), ".")
	last := labels[len(labels)-1]
	return last != "localhost" && (last == "" || strings.Trim(last, "0123456789") != "") // 127.1 is an address too
}

// newPlugin says plugin would be handed a sign-in it does not have yet. Going
// back to the built-in code hands it to nobody new.
func newPlugin(plugin, saved string) bool { return plugin != "" && plugin != saved }

// PluginRemoved gives every Downloader the removed plugin served back to the
// built-in code. A name left behind would hand the saved password to whatever
// is installed under that id next.
func (m *Manager) PluginRemoved(ctx context.Context, plugin string) error {
	var ids []int64
	err := m.Store.Write(ctx, func(tx *sql.Tx) error {
		ids = nil
		ds, err := database.Select[domain.Downloader](ctx, tx, "downloaders", "plugin = ?", plugin)
		if err != nil {
			return err
		}
		for _, d := range ds {
			d.Plugin = ""
			// Any rest or error was about reaching the plugin.
			d.BackoffUntil, d.FailCount, d.LastError = nil, 0, ""
			if d.State != "disabled" {
				d.State = "ok"
			}
			if err := database.Update(tx, "downloaders", &d, domain.System); err != nil {
				return err
			}
			ids = append(ids, d.ID)
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, id := range ids {
		m.Forget(id)
	}
	return nil
}

// pluginKey says s can be a plugin client's key for one item: any short text
// without control characters (slskd uses UUIDs).
func pluginKey(s string) bool {
	return s != "" && len(s) <= 500 && strings.IndexFunc(s, unicode.IsControl) < 0
}

// clientItemKey checks a request's id for one item of dr, and gives it back the way
// the client takes it.
func clientItemKey(dr domain.Downloader, id string) (string, error) {
	switch {
	case PluginAdapter(dr.Adapter):
		// A plugin's key goes back to it exactly as it wrote it.
		if pluginKey(id) {
			return id, nil
		}
	case dr.Protocol == "torrent":
		if h, err := qbitHash(id); err == nil {
			return h, nil
		}
	case dr.Protocol == "usenet":
		// A Usenet job id goes out exactly as the client wrote it.
		if h, err := UsenetID(id); err == nil {
			return h, nil
		}
	default:
		return "", ErrNotSupported
	}
	return "", ErrNotFound
}

// servedError keeps a plugin's words and adds the kind of error they stand for.
type servedError struct {
	error
	kind error
}

func (e servedError) Unwrap() []error { return []error{e.kind, e.error} }

// ServedError reads the error of a plugin that serves a Downloader the way the
// built-in code's errors are read. A plugin can only send words, and HolyArrs
// acts on the kind: a Downloader that is down rests and the Release waits, a
// refused sign-in is not tried again and again, a torrent that is gone is gone.
// Any other words stay a plain error, which leaves the download as it is.
func ServedError(err error) error {
	switch err.Error() {
	case ErrNotFound.Error():
		return ErrNotFound
	case ErrOtherCategory.Error():
		return ErrOtherCategory
	}
	// An unknown add outcome carries its cause on a line of its own.
	for line := range strings.Lines(err.Error()) {
		line = strings.TrimSpace(line)
		var status adapterHTTPError
		switch {
		case line == ErrAuth.Error():
			return servedError{err, ErrAuth}
		case line == errDownloaderUnavailable.Error(), line == context.DeadlineExceeded.Error():
			return ServedDown(err)
		default:
			if n, _ := fmt.Sscanf(line, "the Downloader answered HTTP %d", &status.status); n == 1 {
				return servedError{err, status}
			}
		}
	}
	return err
}

// ServedDown marks err as the Downloader not answering: the plugin that serves
// it is stopped or too slow.
func ServedDown(err error) error { return servedError{err, errDownloaderUnavailable} }
