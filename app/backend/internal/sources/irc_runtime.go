package sources

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/irc"
)

const (
	// defaultAnnounceQueue is how many announced Releases wait for the
	// worker before more are dropped and counted.
	defaultAnnounceQueue = 256
	// defaultIRCResync is how often the runtime checks the stored networks
	// even when nobody said anything changed, so a change made by another
	// path (a Source removed on its own page) is seen.
	defaultIRCResync = time.Minute
	// announceJobTimeout bounds one announce through matching and choosing.
	announceJobTimeout = 2 * time.Minute
	// defaultNoteEvery is how often the rules' last announce times are
	// written, so a busy channel costs one write now and then rather than
	// one per announce.
	defaultNoteEvery = 10 * time.Second
)

// IRCRuntime keeps one connection per enabled IRC network, reads announces
// with each network's rules and hands the Releases to the Searcher. It is
// one supervised loop: Run lasts until its context ends, and every network
// runs as a loop of its own under the Registry so the health page shows it.
type IRCRuntime struct {
	Service *IRCService
	Search  *Searcher
	// Registry runs and shows the per-network loops. Nil: a private one.
	Registry *jobs.Registry
	// Enabled says the runtime may connect. Nil means yes.
	Enabled func() bool
	// QueueSize is the announce queue length; zero takes the default.
	QueueSize int
	// ResyncEvery is the check interval; zero takes the default.
	ResyncEvery time.Duration
	// NoteEvery is how often announce notes are written; zero takes the default.
	NoteEvery time.Duration
	// Timing replaces the engine's delays (tests).
	Timing irc.Timing
	// Dial opens connections for a network; nil uses the outbound policy.
	Dial func(allowLocal bool) irc.DialFunc

	once    sync.Once
	kick    chan struct{}
	queue   chan announceJob
	dropped atomic.Uint64
	handled atomic.Uint64
	// filtered counts announces a rule's freeleech or category settings left out.
	filtered atomic.Uint64

	mu   sync.Mutex
	nets map[int64]*ircConn
	// restarting holds a network whose old loop a restart is still waiting
	// for, so no pass starts a second connection beside it.
	restarting map[int64]<-chan struct{}
	// names are the names the health page shows for each network, so a
	// network removed or renamed meanwhile has its entries dropped or renamed.
	names map[int64]string

	// notes are the last announce time and reason of each rule, written to
	// the store now and then instead of once per announce.
	notesMu sync.Mutex
	notes   map[int64]announceNote

	// logs are the last lines of each network's channels, oldest first.
	logMu  sync.Mutex
	logs   map[int64]map[string][]IRCLogEntry
	logSeq uint64
}

// announceJob is one announced Release waiting for the worker.
type announceJob struct {
	ruleID int64
	srcID  int64
	item   Item
	keys   []string
	// net and line find the announce's entry in the log.
	net  int64
	line uint64
}

func (r *IRCRuntime) init() {
	r.once.Do(func() {
		r.kick = make(chan struct{}, 1)
		r.nets = map[int64]*ircConn{}
		r.restarting = map[int64]<-chan struct{}{}
		r.names = map[int64]string{}
		r.notes = map[int64]announceNote{}
		if r.Registry == nil {
			r.Registry = jobs.NewRegistry()
		}
		n := r.QueueSize
		if n <= 0 {
			n = defaultAnnounceQueue
		}
		r.queue = make(chan announceJob, n)
	})
}

func (r *IRCRuntime) enabled() bool { return r.Enabled == nil || r.Enabled() }

// Notify asks the runtime to look at the stored networks again. It never
// blocks, so a service can call it from a save.
func (r *IRCRuntime) Notify() {
	r.init()
	select {
	case r.kick <- struct{}{}:
	default:
	}
}

// Restart ends one network's connection and lets the next pass start it
// again, so a person can retry a failed network without editing it. The
// old connection is cancelled at once; the wait for its loop happens off
// the caller's goroutine, and until it ends no pass starts the network.
func (r *IRCRuntime) Restart(id int64) {
	r.init()
	r.mu.Lock()
	c := r.nets[id]
	if c != nil {
		delete(r.nets, id)
		r.restarting[id] = c.done
	}
	r.mu.Unlock()
	if c == nil {
		r.Notify()
		return
	}
	c.cancel()
	go func() {
		<-c.done
		r.mu.Lock()
		if r.restarting[id] == c.done {
			delete(r.restarting, id)
		}
		r.mu.Unlock()
		r.Notify()
	}()
}

// IsRunning says whether a network has a connection loop right now.
func (r *IRCRuntime) IsRunning(id int64) bool {
	r.init()
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.nets[id]
	return ok
}

// Dropped is how many announces were thrown away because the queue was full.
func (r *IRCRuntime) Dropped() uint64 { return r.dropped.Load() }

// Handled is how many queued announces the worker has finished.
func (r *IRCRuntime) Handled() uint64 { return r.handled.Load() }

// Filtered is how many announces a rule's freeleech or category settings left out.
func (r *IRCRuntime) Filtered() uint64 { return r.filtered.Load() }

// Running is how many networks have a connection loop right now.
func (r *IRCRuntime) Running() int {
	r.init()
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.nets)
}

// Loop is the supervised loop to register for the runtime.
func (r *IRCRuntime) Loop() jobs.Loop {
	return jobs.Loop{Name: "irc", Label: "IRC announces", Run: r.Run}
}

// Run reads the stored networks, starts and stops connections to match, and
// does so again whenever Notify is called or the resync interval passes. It
// returns once ctx ends and every connection and the worker have stopped.
func (r *IRCRuntime) Run(ctx context.Context) error {
	r.init()
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); r.work(ctx) }()
	defer func() {
		r.stopAll()
		wg.Wait()
		// Every connection and the worker have stopped, so no note comes after this one.
		fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		r.flushNotes(fctx)
	}()
	// What the last run left stored is not true of this one.
	if err := r.Service.ResetConnectionState(ctx); err != nil && ctx.Err() == nil {
		slog.Warn("irc: the stored connection states could not be cleared", "error", err)
	}
	every := r.ResyncEvery
	if every <= 0 {
		every = defaultIRCResync
	}
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		r.reconcile(ctx)
		select {
		case <-ctx.Done():
			return nil
		case <-r.kick:
		case <-tick.C:
		}
	}
}

// reconcile starts the networks that should run, stops the ones that should
// not, and restarts one whose connection settings changed.
func (r *IRCRuntime) reconcile(ctx context.Context) {
	want := map[int64]IRCNetwork{}
	var stored map[int64]string
	if r.enabled() {
		nets, err := r.Service.RuntimeNetworks(ctx)
		if err == nil {
			stored, err = r.Service.NetworkNames(ctx)
		}
		if err != nil {
			if ctx.Err() == nil {
				slog.Warn("irc: reading the networks failed", "error", err)
			}
			return
		}
		for _, n := range nets {
			want[n.ID] = n
		}
	}
	r.mu.Lock()
	var gone []*ircConn
	for id, c := range r.nets {
		if _, ok := want[id]; !ok {
			gone = append(gone, c)
			delete(r.nets, id)
		}
	}
	r.mu.Unlock()
	for _, c := range gone {
		c.stop()
	}
	if stored != nil {
		r.tidyHealth(stored)
		r.keepLogs(stored)
	}
	for id, n := range want {
		if ctx.Err() != nil {
			return
		}
		r.sync(ctx, id, n)
	}
}

// sync brings one network in line with what is stored.
func (r *IRCRuntime) sync(ctx context.Context, id int64, n IRCNetwork) {
	cfg, err := r.Service.NetworkConfig(ctx, id)
	if err != nil {
		if ctx.Err() == nil {
			r.fail(ctx, n, "the stored settings could not be read")
			slog.Warn("irc: network settings could not be read", "network", n.Name)
		}
		return
	}
	fp := connectionPrint(cfg, n.AllowLocal)
	r.mu.Lock()
	c := r.nets[id]
	_, waiting := r.restarting[id]
	r.mu.Unlock()
	if waiting {
		// The restart asks for a pass once the old loop has ended.
		return
	}
	if c != nil && c.print == fp {
		r.loadRules(ctx, c)
		return
	}
	if c != nil {
		r.mu.Lock()
		delete(r.nets, id)
		r.mu.Unlock()
		c.stop()
	}
	r.start(ctx, id, n, fp)
}

// connectionPrint says whether two settings need a different connection. It
// reads secrets, so it keeps only a digest.
func connectionPrint(cfg irc.Config, allowLocal bool) string {
	h := sha256.New()
	b, _ := json.Marshal(struct {
		Server, Nick, User, Real, SP, SA, SAP, NS string
		TLS, Local                                bool
		Channels                                  []irc.Channel
	}{cfg.Server, cfg.Nick, cfg.User, cfg.RealName, cfg.ServerPassword, cfg.SASL.Account, cfg.SASL.Password, cfg.NickServPassword, cfg.TLS, allowLocal, cfg.Channels})
	h.Write(b)
	return hex.EncodeToString(h.Sum(nil))
}

// start launches the loop of one network.
func (r *IRCRuntime) start(ctx context.Context, id int64, n IRCNetwork, print string) {
	cctx, cancel := context.WithCancel(ctx)
	c := &ircConn{id: id, name: n.Name, print: print, cancel: cancel, rt: r, allowLocal: n.AllowLocal}
	r.mu.Lock()
	r.names[id] = n.Name
	r.mu.Unlock()
	r.loadRules(ctx, c)
	// Locked across the launch, so a loop that is already connecting is never
	// missing from the running networks.
	r.mu.Lock()
	defer r.mu.Unlock()
	c.done = r.Registry.Go(cctx, jobs.Loop{Name: fmt.Sprintf("irc_%d", id), Label: "IRC " + n.Name, Run: c.run})
	r.nets[id] = c
}

// stopAll stops every connection and waits for them.
func (r *IRCRuntime) stopAll() {
	r.mu.Lock()
	all := make([]*ircConn, 0, len(r.nets))
	for id, c := range r.nets {
		all = append(all, c)
		delete(r.nets, id)
	}
	r.mu.Unlock()
	for _, c := range all {
		c.cancel()
	}
	for _, c := range all {
		c.stop()
	}
}

// tidyHealth drops the health entries of networks no longer stored and
// renames those of renamed ones. stored maps every stored network's id to
// its name. A network still stopping keeps its entries until a later pass,
// since its loop marks its stage off as it ends.
func (r *IRCRuntime) tidyHealth(stored map[int64]string) {
	r.mu.Lock()
	type change struct {
		id   int64
		name string
		gone bool
	}
	var changes []change
	for id := range r.names {
		_, running := r.nets[id]
		_, waiting := r.restarting[id]
		name, ok := stored[id]
		switch {
		case !ok && !running && !waiting:
			delete(r.names, id)
			changes = append(changes, change{id: id, gone: true})
		case ok:
			// Renamed every pass: a stopping loop puts back the name it started with.
			r.names[id] = name
			changes = append(changes, change{id: id, name: name})
		}
	}
	r.mu.Unlock()
	for _, ch := range changes {
		link, stage := "link:irc:"+ircID(ch.id), jobs.StageKey("irc_"+ircID(ch.id))
		if ch.gone {
			r.Registry.Remove(link)
			r.Registry.Remove(stage)
			continue
		}
		r.Registry.Rename(link, ch.name)
		r.Registry.Rename(stage, "IRC "+ch.name)
	}
}

// networkName is the name the health page shows for a network.
func (r *IRCRuntime) networkName(id int64, fallback string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if n, ok := r.names[id]; ok {
		return n
	}
	return fallback
}

// fail records a network that cannot start, with plain words.
func (r *IRCRuntime) fail(ctx context.Context, n IRCNetwork, why string) {
	_ = r.Service.SetNetworkState(ctx, n.ID, "failed", why)
}
