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
}

// announceJob is one announced Release waiting for the worker.
type announceJob struct {
	ruleID int64
	srcID  int64
	item   Item
	keys   []string
}

func (r *IRCRuntime) init() {
	r.once.Do(func() {
		r.kick = make(chan struct{}, 1)
		r.nets = map[int64]*ircConn{}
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
// the caller's goroutine.
func (r *IRCRuntime) Restart(id int64) {
	r.init()
	r.mu.Lock()
	c := r.nets[id]
	delete(r.nets, id)
	r.mu.Unlock()
	if c == nil {
		r.Notify()
		return
	}
	c.cancel()
	go func() {
		<-c.done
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
	}()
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
	if r.enabled() {
		nets, err := r.Service.RuntimeNetworks(ctx)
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
	r.mu.Unlock()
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
	r.loadRules(ctx, c)
	c.done = r.Registry.Go(cctx, jobs.Loop{Name: fmt.Sprintf("irc_%d", id), Label: "IRC " + n.Name, Run: c.run})
	r.mu.Lock()
	r.nets[id] = c
	r.mu.Unlock()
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

// fail records a network that cannot start, with plain words.
func (r *IRCRuntime) fail(ctx context.Context, n IRCNetwork, why string) {
	_ = r.Service.SetNetworkState(ctx, n.ID, "failed", why)
}
