package downloads

import (
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"

	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// KindGrab is the Job kind that sends a chosen Release to a Downloader.
const KindGrab = jobs.KindGrab

// vanishAfterMisses is how many syncs in a row a download must be missing from
// its Downloader before it counts as vanished. An empty list while a share
// mounts or the client restarts is not a removal.
const vanishAfterMisses = 3

// vanishMissingFor is how long a download must also have been missing. Syncs
// come every few seconds during a download, and a client that restarts or waits
// for a NAS share after boot can list nothing for minutes.
const vanishMissingFor = 10 * time.Minute

// activeStates are the Download states the sync follows.
const activeStates = "'sent', 'queued', 'downloading', 'stalled', 'paused'"

// clientSaysPrefix starts the reason of a failure the Downloader reports itself.
// Such a failure never deletes the files.
const clientSaysPrefix = "the Downloader says "

// WaitingReason starts the reason of a download whose Downloader cannot use its
// files, most often a share mounted late.
const WaitingReason = "the Downloader can't use the files"

// WaitingHint ends that reason. Mounting the share is not enough: qBittorrent,
// Deluge and Transmission keep the error until the files are checked again.
const WaitingHint = "is the share mounted? Once it is, recheck the download in the Downloader (or use Check again on the Downloads page)"

// Publisher sends live events (live.Hub fits).
type Publisher interface {
	Publish(topic string, data any) uint64
}

// Manager sends Releases to Downloaders and keeps Download records in step.
type Manager struct {
	diskSpace spaceManager
	// settleAfter is the last send record settleAttempts looked at (poll loop only).
	settleAfter int64
	Store       *database.Store
	Live        Publisher                                 // may be nil
	Engine      func(d domain.Downloader) (Engine, error) // nil means the built-in adapters
	SavePath    string                                    // where the Downloader saves, as it sees it
	// ConfigDir is HolyArrs's own config folder. A Downloader's save root is
	// never kept inside it or around it.
	ConfigDir string
	// StallAfter and ActAfter override the settings stalled_after_hours and
	// stalled_act_hours (tests); zero reads the settings.
	StallAfter  time.Duration
	ActAfter    time.Duration
	VanishGrace time.Duration                                    // how long a sent Download may be unlisted; default 2m
	Active      time.Duration                                    // poll interval with active Downloads; default 2s
	Idle        time.Duration                                    // poll interval when idle; default 30s
	HealthEvery time.Duration                                    // status check of every Downloader; default 1m
	Now         func() time.Time                                 // test clock
	Sleep       func(ctx context.Context, d time.Duration) error // test sleep; nil waits for real
	OnFinished  func(ctx context.Context, downloadID int64)      // starts the Import
	// QueueImport queues the Import a person asked for again and says when it could not; unset, OnFinished is used.
	QueueImport func(ctx context.Context, downloadID int64) error
	// OnFailed is told about each Slot whose Download failed and should be
	// searched again. The search then picks the next Release, or the Slot needs a
	// decision.
	OnFailed func(ctx context.Context, slotID int64)
	// Resend chooses a Slot's earlier Release again after its send failed on a
	// Downloader's side, and starts the grab. Unset, such a Slot is searched again.
	Resend func(ctx context.Context, slotID, releaseID int64) error
	// OnAnswering is told when a failing Downloader answers again. Nil: no one.
	OnAnswering func(ctx context.Context)
	// Link gives the link to send for a Release: its stored link with the Source's
	// key put back from the vault. Nil sends the stored link.
	Link func(ctx context.Context, rel domain.Release) (string, error)
	// SourceTransport fetches a Release file for a Source with a proxy, going
	// through the proxy with every address checked. Nil refuses such a send to
	// qBittorrent or SABnzbd.
	SourceTransport func(ctx context.Context, src domain.Source) (http.RoundTripper, error)
	// PluginEngine is the download client a plugin serves (adapters
	// plugin-torrent, plugin-usenet and plugin, URL plugin://<id>); nil means none.
	PluginEngine func(id string) Engine
	// PluginServe is the plugin that serves a built-in Downloader kind in
	// place of HolyArrs's own code, told which Downloader it is for. Nil
	// while the downloader_plugins switch is off: every Downloader then uses
	// the built-in code, whatever plugin it names.
	PluginServe func(plugin string, c PluginConn) Engine
	// SourceHeader gives headers a Source's own site needs to hand out a
	// Release file, such as a sign-in cookie; nil or empty needs none. With
	// one, HolyArrs fetches the file itself and sends it, so the Downloader
	// never needs the cookie and it is never stored in a link.
	SourceHeader func(ctx context.Context, src domain.Source) (http.Header, error)
	// FromVault reads a Downloader's key or password from the vault.
	FromVault func(ctx context.Context, id int64) (string, error)
	// Sync, when set and on (downloads.sync = on), is the background reader.
	// SyncOnce reads its snapshots instead of listing clients, and falls back to its
	// own guarded List only for a client the reader has not read freshly for too
	// long.
	Sync SyncSource
	// ClockGuard pauses a download's stall clock while its Downloader is down, for
	// a grace after it comes back or HolyArrs starts, and across a gap between
	// reads (sleep, a clock jump). The speed window of the crawling torrent rule
	// skips such a gap too. Tests that jump the clock leave it off.
	ClockGuard bool

	mu               sync.Mutex
	engines          map[int64]Engine
	builtWith        map[int64][]string // the categories each cached engine was made with
	engineGeneration map[int64]uint64
	settled          map[int64]bool // imported Downloaders settleImported has fitted this run
	wake             chan struct{}
	rr               map[string]int           // round robin turn per protocol and priority
	hosts            map[string]chan struct{} // one send at a time per host (a slot of one)
	lastSend         map[string]time.Time
	sending          map[int64]sending       // episodes' torrents being added now, by Slot id
	missed           map[int64]missCount     // downloads missing from their Downloader, by id
	moveTo           map[int64]string        // where a download's client moves its files once done (Job.MoveTo), by download id
	noList           map[int64]time.Time     // finished torrents whose file list could not be read, since when, by download id
	emptySince       map[int64]time.Time     // Downloaders that answer with none of the followed jobs, since when
	takenFromDisk    map[int64]bool          // finished downloads imported from disk after the Downloader dropped them
	polls            map[int64]pollMark      // the last good read of a Downloader and whether one failed since, by Downloader id
	checked          map[int64]time.Time     // when each Downloader last answered a check, by id
	sessions         map[int64]string        // a Downloader's client run id, by Downloader id
	restarts         map[int64]time.Time     // when that client last started again, by Downloader id
	caps             map[int64]speedCap      // speed caps set by a person, by Downloader id
	crawl            map[int64]crawlMark     // speed windows of the crawling torrent rule, by download id
	relinkTried      map[int64]time.Time     // last look for a removed Downloader's download in the others, by download id
	adoptedAt        time.Time               // last look for outside torrents to import
	rereading        map[int64]bool          // downloads whose Import again reads their folder now
	walking          map[int64]bool          // downloads whose folder walk has not returned yet, even after Import again gave up on it
	retried          map[int64]retryMark     // downloads whose waiting import is tried again on its own: how often, and the last try
	packMu           sync.Mutex              // one Widen at a time
	early            map[int64]earlyMark     // the last look at each multi-episode torrent, by download id
	recovery         map[int64]*recoveryMark // re-send passes after a Downloader answers again, by Downloader id
	recoverySeen     map[int64]bool          // Downloaders the first look after a start has counted
	unconfirmed      map[warnKey]time.Time   // when each unconfirmed send was last logged
}

// missCount is how many syncs in a row a download was missing, the snapshot
// time of the last one counted (a reused snapshot counts once), and when the
// first was counted.
type missCount struct {
	n      int
	at     time.Time
	first  time.Time
	absent time.Time // first not listed, held or not
}

// speedCap is what a person capped a Downloader's speeds to, in bytes per second.
type speedCap struct {
	down, up int64
}

// releaseRefused is a send this Release can never make on any Downloader, so
// trying again changes nothing.
type releaseRefused struct{ msg string }

// grabFailed holds each Downloader's refusal of one grab, in the order tried.
// It is final only when every refusal was the Release's own.
type grabFailed []error

// NoDownloaderError says no Downloader takes the Release's protocol at all.
type NoDownloaderError struct{ Protocol string }

func (e *NoDownloaderError) Error() string { return sources.NoDownloader(e.Protocol) }

// RestingError says every Downloader that could take the Release is resting
// after failing. The grab Job is tried again once the first one is back, not on
// its usual short backoff, which a bulk request (hundreds of grabs) used up in a
// minute while the Downloader rested for longer, leaving the Slots unsent.
type RestingError struct {
	Msg   string
	Until time.Time
	err   error // the failed sends, when the rest started with this grab
}

// Unwrap keeps the failed sends readable to the checks that look for them.
func (e *RestingError) Unwrap() error { return e.err }

func (e *RestingError) Error() string { return e.Msg }

// RetryAt is when the first resting Downloader takes sends again.
func (e *RestingError) RetryAt() time.Time { return e.Until }

// TagsError says no Downloader of the protocol takes the title's tags.
type TagsError struct {
	Protocol string
	Title    []string
}

// Forget drops the cached engine of a Downloader after an edit.
func (m *Manager) Forget(id int64) {
	m.mu.Lock()
	delete(m.engines, id)
	delete(m.builtWith, id)
	delete(m.sessions, id) // a new address may be another client, so its run id says nothing
	delete(m.restarts, id)
	if m.engineGeneration == nil {
		m.engineGeneration = map[int64]uint64{}
	}
	m.engineGeneration[id]++
	m.mu.Unlock()
	m.Kick(id) // read with the new settings now, not after a widened wait
}

// SetSpeedLimit caps a Downloader's speeds in bytes per second now and for the
// downloads it is given next; 0 removes a cap. It returns what the Downloader
// refused.
func (m *Manager) SetSpeedLimit(ctx context.Context, d domain.Downloader, down, up int64) error {
	m.mu.Lock()
	if m.caps == nil {
		m.caps = map[int64]speedCap{}
	}
	before, had := m.caps[d.ID]
	m.caps[d.ID] = speedCap{max(0, down), max(0, up)}
	m.mu.Unlock()
	err := m.ControlEngine(ctx, d, func(e Engine) error {
		return asController(e, func(c Controller) error { return c.SetSpeedLimit(ctx, down, up) })
	})
	if err != nil {
		// A cap the Downloader did not take is not promised to the next add.
		m.mu.Lock()
		if m.caps[d.ID] == (speedCap{max(0, down), max(0, up)}) {
			if had {
				m.caps[d.ID] = before
			} else {
				delete(m.caps, d.ID)
			}
		}
		m.mu.Unlock()
	}
	return err
}

// speedCapOf returns the caps a person set on a Downloader.
func (m *Manager) speedCapOf(id int64) speedCap {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.caps[id]
}

// Generation is the Downloader's engine generation. It moves on every Forget
// (an edit), so state kept per engine can tell it is stale.
func (m *Manager) Generation(id int64) uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.engineGeneration[id]
}

// Syncer gives the Downloader's guarded engine for background reads, with the
// generation it belongs to. Every call on it goes through the guard.
func (m *Manager) Syncer(ctx context.Context, d domain.Downloader) (Syncer, uint64, error) {
	gen := m.Generation(d.ID)
	e, err := m.engine(ctx, d)
	if err != nil {
		return nil, gen, err
	}
	s, ok := e.(Syncer)
	if !ok {
		return nil, gen, ErrNotSupported
	}
	return s, gen, nil
}

// EngineFor builds the built-in adapter for a Downloader, with its secret from
// the vault and a network policy that keeps it off the local network unless the
// Downloader may reach it.
func (m *Manager) EngineFor(ctx context.Context, d domain.Downloader) (Engine, error) {
	secret := ""
	if d.SecretRef != nil {
		if m.FromVault == nil {
			return nil, errors.New("the Downloader's key cannot be read: the vault is not open")
		}
		var err error
		if secret, err = m.FromVault(ctx, *d.SecretRef); err != nil {
			return nil, errors.New("the Downloader's key cannot be read from the vault")
		}
	}
	return m.engineWith(d, secret)
}

// engineWith builds the built-in adapter for d with the given key or password.
func (m *Manager) engineWith(d domain.Downloader, secret string) (Engine, error) {
	if m.pluginServed(d) {
		return m.PluginServe(d.Plugin, PluginConn{ID: d.ID, URL: d.URL, Username: d.Username, Secret: secret, Category: d.Category, Categories: d.Categories(), SentWith: m.sentWith(d.ID)}), nil
	}
	h := Client(d.URL, d.AllowLocal)
	caps := m.speedCapOf(d.ID)
	if protocol, ok := builtInProtocol(d.Adapter); ok {
		switch protocol {
		case "torrent":
			q := NewBuiltInTorrent(d.URL, secret, h)
			q.cats = d.Categories()
			return q, nil
		case "usenet":
			return NewBuiltInUsenet(d.URL, secret, h), nil
		case "soulseek":
			e := NewBuiltInSoulseek(d.URL, secret, h)
			e.Category, e.Others = d.Category, otherCategories(d)
			return e, nil
		case "direct":
			e := NewBuiltInDirect(d.URL, secret, h)
			e.Category, e.Others, e.SentWith = d.Category, otherCategories(d), m.sentWith(d.ID)
			e.PathMap, e.SaveRoot = d.PathMap, m.SavePath
			e.Keep = m.libraryFolders
			return e, nil
		}
	}
	switch d.Adapter {
	case "qbittorrent":
		q := NewQbittorrentKey(d.URL, secret, h)
		if d.Username != "" {
			q = NewQbittorrentLogin(d.URL, d.Username, secret, h)
		}
		q.cats = d.Categories()
		return q, nil
	case "sabnzbd":
		return NewSabnzbd(d.URL, secret, h), nil
	case "transmission":
		e := NewTransmission(d.URL, d.Username, secret, h)
		e.category, e.others, e.sentWith = d.Category, otherCategories(d), m.sentWith(d.ID)
		return e, nil
	case "nzbget":
		e := NewNZBGet(d.URL, d.Username, secret, h)
		e.Category, e.Others = d.Category, otherCategories(d)
		return e, nil
	case "deluge":
		e := NewDeluge(d.URL, secret, h)
		e.Category, e.Others, e.SentWith = d.Category, otherCategories(d), m.sentWith(d.ID)
		return e, nil
	case "rtorrent":
		e := NewRTorrent(d.URL, d.Username, secret, h)
		e.Category, e.Others, e.SentWith = d.Category, otherCategories(d), m.sentWith(d.ID)
		e.PathMap, e.SaveRoot = d.PathMap, m.SavePath
		e.Keep = m.libraryFolders
		return e, nil
	case "plugin-torrent", "plugin-usenet", "plugin":
		id, ok := PluginID(d.URL)
		if !ok || m.PluginEngine == nil {
			return nil, errors.New("plugin download clients are not available")
		}
		return m.PluginEngine(id), nil
	case "aria2":
		e := NewAria2(d.URL, secret, h)
		e.Category, e.Others, e.SentWith = d.Category, otherCategories(d), m.sentWith(d.ID)
		e.PathMap, e.SaveRoot = d.PathMap, m.SavePath
		e.Keep = m.libraryFolders
		e.LimitDown, e.LimitUp = caps.down, caps.up // a cap set on this Downloader goes on what it takes
		return e, nil
	}
	return nil, fmt.Errorf("no engine for adapter %q", d.Adapter)
}

// libraryFolders are the Library folders' paths. An rTorrent or aria2 remove
// never deletes in or around them, whatever path the Downloader reports.
func (m *Manager) libraryFolders(ctx context.Context) ([]string, error) {
	if m.Store == nil {
		return nil, errors.New("no database")
	}
	fs, err := database.Select[mediafiles.LibraryFolder](ctx, m.Store.Read(), "library_folders", "stand_in = 0")
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	out := make([]string, 0, len(fs))
	for _, f := range fs {
		out = append(out, f.Path)
	}
	return out, nil
}

func (e *TagsError) Error() string {
	if len(e.Title) == 0 {
		return fmt.Sprintf("not sent: every %s Downloader has tags and this title has none of them; tag the title, or leave one Downloader without tags", e.Protocol)
	}
	return fmt.Sprintf("not sent: no %s Downloader has this title's tags (%s); add one of them to a Downloader, or take them off the title", e.Protocol, strings.Join(e.Title, ", "))
}

// missedLongEnough counts one more missed sync for a download and reports
// whether it has been missing for vanishAfterMisses syncs in a row and for
// vanishMissingFor. The count then starts over.
func (m *Manager) missedLongEnough(id int64, readAt time.Time) bool {
	now := m.now()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.missed == nil {
		m.missed = map[int64]missCount{}
	}
	c := m.missed[id]
	if c.absent.IsZero() {
		c.absent = now
	}
	if readAt.IsZero() || !readAt.Equal(c.at) {
		c.n++
		c.at = readAt
		if c.n == 1 {
			c.first = now
		}
	}
	m.missed[id] = c
	return c.n >= vanishAfterMisses && now.Sub(c.first) >= vanishMissingFor
}

// noteAbsent keeps when a download was first not listed, also while its
// Downloader's empty list is held and no miss counts yet.
func (m *Manager) noteAbsent(id int64) {
	now := m.now()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.missed == nil {
		m.missed = map[int64]missCount{}
	}
	c := m.missed[id]
	if c.absent.IsZero() {
		c.absent = now
		m.missed[id] = c
	}
}

// missedSince is when a download was first not on its Downloader's list in the
// current absence, zero if it is listed.
func (m *Manager) missedSince(id int64) time.Time {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.missed[id].absent
}

// noteMoveTo keeps where a listed download's files will be moved once done,
// for the look on disk after the client drops it (see completeOnDisk).
func (m *Manager) noteMoveTo(id int64, to string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if to == "" {
		delete(m.moveTo, id)
		return
	}
	if m.moveTo == nil {
		m.moveTo = map[int64]string{}
	}
	m.moveTo[id] = to
}

func (m *Manager) moveTarget(id int64) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.moveTo[id]
}

// fromDisk marks or reads a download imported from disk after its Downloader
// dropped it: the job is known gone, so the row ends once the import settles,
// with no second wait. Kept in memory; after a restart the usual checks apply.
func (m *Manager) fromDisk(id int64, set *bool) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if set != nil {
		if !*set {
			delete(m.takenFromDisk, id)
			return false
		}
		if m.takenFromDisk == nil {
			m.takenFromDisk = map[int64]bool{}
		}
		m.takenFromDisk[id] = true
	}
	return m.takenFromDisk[id]
}

// goneRows keeps the rows imported from disk: the only finished rows checked
// while a Downloader's list is empty.
func (m *Manager) goneRows(rows []domain.Download) []domain.Download {
	var out []domain.Download
	for _, d := range rows {
		if m.fromDisk(d.ID, nil) {
			out = append(out, d)
		}
	}
	return out
}

func (m *Manager) seen(id int64) {
	m.mu.Lock()
	delete(m.missed, id)
	m.mu.Unlock()
}

func (m *Manager) now() time.Time {
	if m.Now != nil {
		return m.Now().UTC()
	}
	return time.Now().UTC()
}

func (m *Manager) publish(topic string, data any) {
	if m.Live != nil {
		m.Live.Publish(topic, data)
	}
}

func (m *Manager) engine(ctx context.Context, d domain.Downloader) (Engine, error) {
	m.mu.Lock()
	generation := m.engineGeneration[d.ID] // before the read, so an edit after it is seen
	m.mu.Unlock()
	d, err := m.savedCategories(ctx, d)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	if e := m.engines[d.ID]; e != nil && m.madeFor(d) {
		m.mu.Unlock()
		return e, nil
	}
	m.mu.Unlock()
	var e Engine
	if m.Engine != nil {
		e, err = m.Engine(d)
	} else {
		e, err = m.EngineFor(ctx, d)
		if err == nil {
			// Inside the guard, so refused writes never reach outbound or the client.
			if ReadOnlyByEnv(d) {
				e = readOnly(e)
			} else if !d.Writable {
				e = readOnlyAdds(e) // takes grabs, changes nothing already there
			}
			instance := fmt.Sprintf("%p", m)
			if m.Store != nil {
				instance = m.Store.Dir()
			}
			g := protectEngine(e, d, instance).(*guardedEngine)
			g.keep = func(ctx context.Context, id string) string { return m.sharedKeep(ctx, g, d, []string{id})[id] }
			e = g
		}
	}
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	if generation != m.engineGeneration[d.ID] {
		m.mu.Unlock()
		return nil, errors.New("the Downloader changed while connecting; try again")
	}
	if m.engines == nil {
		m.engines = map[int64]Engine{}
	}
	if existing := m.engines[d.ID]; existing != nil && m.madeFor(d) {
		m.mu.Unlock()
		return existing, nil
	}
	if m.builtWith == nil {
		m.builtWith = map[int64][]string{}
	}
	m.engines[d.ID], m.builtWith[d.ID] = e, d.Categories()
	m.mu.Unlock()
	return e, nil
}

// otherCategories lists d's categories other than d.Category, the one in use.
func otherCategories(d domain.Downloader) []string {
	var out []string
	for _, c := range d.Categories() {
		if !sameCategory(c, d.Category) {
			out = append(out, c)
		}
	}
	return out
}

// listCategories lists the jobs in each of cats, once each.
func listCategories(ctx context.Context, e Engine, cats []string) ([]Job, error) {
	if len(cats) == 1 {
		return e.List(ctx, cats[0])
	}
	seen := map[string]bool{}
	var out []Job
	for _, c := range cats {
		jobs, err := e.List(ctx, c)
		if err != nil {
			return nil, err
		}
		for _, j := range jobs {
			if !seen[j.ID] {
				seen[j.ID] = true
				out = append(out, j)
			}
		}
	}
	return out, nil
}
