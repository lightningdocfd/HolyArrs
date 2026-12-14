package sources

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/irc"
)

const (
	ircWanted = "Dune.Part.Two.2024.1080p.WEB-DL.DDP5.1.H.265-QUILL"
	ircOther  = "Dune.Part.Two.2024.1080p.BluRay.x264-GROUP"
)

type chosenCall struct{ slot, release int64 }

// ircFix is a runtime against a fake IRC server, with the Searcher rig of the
// feed tests behind it.
type ircFix struct {
	t      *testing.T
	f      fixture
	svc    *IRCService
	sr     *Searcher
	rt     *IRCRuntime
	srv    *fakeIRC
	netID  int64
	ruleID int64
	srcID  int64
	logs   *syncBuffer

	mu     sync.Mutex
	chosen []chosenCall
	gate   chan struct{} // when set, OnChosen waits for it

	enabled atomicBool
	cancel  context.CancelFunc
	done    chan struct{}
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}
func (s *syncBuffer) String() string { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

type atomicBool struct {
	mu sync.Mutex
	v  bool
}

func (a *atomicBool) set(v bool) { a.mu.Lock(); a.v = v; a.mu.Unlock() }
func (a *atomicBool) get() bool  { a.mu.Lock(); defer a.mu.Unlock(); return a.v }

func ircTiming() irc.Timing {
	return irc.Timing{
		BackoffMin: 5 * time.Millisecond, BackoffMax: 20 * time.Millisecond,
		RejoinMin: 5 * time.Millisecond, RejoinMax: 20 * time.Millisecond,
		StableAfter: time.Hour, NickServWait: 30 * time.Millisecond, CapWait: 100 * time.Millisecond,
		SendInterval: time.Microsecond, SendBurst: 1000, InviteWait: 10 * time.Millisecond,
		JoinConfirm: time.Hour, SlowRetry: 30 * time.Millisecond, LongRetry: 30 * time.Millisecond,
	}
}

func ircAnnounceRule() irc.Rule {
	return irc.Rule{
		Channels:   []string{"#announce"},
		Announcers: []string{"Bot"},
		Lines:      []irc.LinePattern{{Pattern: `^New: (?P<title>\S+) \[(?P<size>[^\]]+)\] id=(?P<id>\d+)(?: (?P<fl>\S+))?$`}},
		URL:        "https://tracker.example/download/{id}?pass={passkey}",
		Fields:     map[string]string{"freeleech": "fl"},
	}
}

func ircLine(title string, id int, extra string) string {
	return fmt.Sprintf("New: %s [4.2 GiB] id=%d%s", title, id, extra)
}

// newIRCFix builds the stores, one network with one channel and one rule, and
// a runtime that is not started yet.
func newIRCFix(t *testing.T, queue int) *ircFix {
	t.Helper()
	x := &ircFix{t: t, logs: &syncBuffer{}}
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(x.logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })

	x.f = seed(t, "http://127.0.0.1:1/api")
	waitMinutes(t, x.f, 0)
	key, err := secrets.LoadKey(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	v, err := secrets.Open(context.Background(), x.f.s, key)
	if err != nil {
		t.Fatal(err)
	}
	x.svc = &IRCService{Store: x.f.s, Vault: v}
	x.sr = &Searcher{Store: x.f.s, Secrets: v, OnChosen: func(_ context.Context, slot, rel int64) {
		x.mu.Lock()
		x.chosen = append(x.chosen, chosenCall{slot, rel})
		gate := x.gate
		x.mu.Unlock()
		if gate != nil {
			<-gate
		}
	}}
	x.srv = newFakeIRC(t)
	x.enabled.set(true)
	x.rt = &IRCRuntime{Service: x.svc, Search: x.sr, Registry: jobs.NewRegistry(), Enabled: x.enabled.get,
		QueueSize: queue, ResyncEvery: time.Hour, NoteEvery: 20 * time.Millisecond, Timing: ircTiming()}
	x.svc.OnChange = x.rt.Notify

	ctx := context.Background()
	no := false
	yes := true
	n, err := x.svc.AddNetwork(ctx, IRCNetworkInput{Name: "Net", Server: x.srv.addr(), TLS: &no, Nick: "holy", AllowLocal: &yes}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	x.netID = n.ID
	if _, err := x.svc.AddChannel(ctx, n.ID, IRCChannelInput{Name: "#announce"}, domain.System); err != nil {
		t.Fatal(err)
	}
	def := ircAnnounceRule()
	r, err := x.svc.AddRule(ctx, IRCRuleInput{NetworkID: n.ID, Name: "Tracker", Definition: &def, Passkey: testPasskey, Kinds: []string{"movie"}}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	x.ruleID, x.srcID = r.ID, r.SourceID
	return x
}

// start runs the runtime until stop or the end of the test.
func (x *ircFix) start() {
	ctx, cancel := context.WithCancel(context.Background())
	x.cancel = cancel
	x.done = make(chan struct{})
	go func() { defer close(x.done); _ = x.rt.Run(ctx) }()
	x.t.Cleanup(x.stop)
}

func (x *ircFix) stop() {
	if x.cancel != nil {
		x.cancel()
		<-x.done
		x.cancel = nil
	}
}

func (x *ircFix) network() IRCNetworkView {
	x.t.Helper()
	v, err := x.svc.GetNetwork(context.Background(), x.netID)
	if err != nil {
		x.t.Fatal(err)
	}
	return v
}

func (x *ircFix) channelJoined() bool {
	for _, c := range x.network().Channels {
		if c.Name == "#announce" {
			return c.Joined
		}
	}
	return false
}

// ready waits until the network is registered and the channel joined.
func (x *ircFix) ready() {
	x.t.Helper()
	waitFor(x.t, "network connected and channel joined", func() bool { return x.network().State == "connected" && x.channelJoined() })
}

func (x *ircFix) chosenCalls() []chosenCall {
	x.mu.Lock()
	defer x.mu.Unlock()
	return append([]chosenCall(nil), x.chosen...)
}

// settle waits for the worker to finish n announces in all.
func (x *ircFix) settle(n uint64) {
	x.t.Helper()
	waitFor(x.t, fmt.Sprintf("%d announces handled", n), func() bool { return x.rt.Handled() >= n })
}

func (x *ircFix) releaseCount(name string) int {
	var n int
	if err := x.f.s.Read().QueryRow("SELECT count(*) FROM releases WHERE name = ?", name).Scan(&n); err != nil {
		x.t.Fatal(err)
	}
	return n
}

// dbHolds reports a table and column that hold the text anywhere in the store.
func (x *ircFix) dbHolds(needle string) string {
	x.t.Helper()
	db := x.f.s.Read()
	rows, err := db.Query("SELECT name FROM sqlite_master WHERE type = 'table'")
	if err != nil {
		x.t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var n string
		_ = rows.Scan(&n)
		tables = append(tables, n)
	}
	_ = rows.Close()
	for _, tb := range tables {
		if tb == "secrets" {
			continue
		}
		r, err := db.Query(`SELECT * FROM "` + tb + `"`)
		if err != nil {
			continue
		}
		cols, _ := r.Columns()
		for r.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if r.Scan(ptrs...) != nil {
				continue
			}
			for i, v := range vals {
				var s string
				switch t := v.(type) {
				case []byte:
					s = string(t)
				case string:
					s = t
				}
				if strings.Contains(s, needle) {
					_ = r.Close()
					return tb + "." + cols[i]
				}
			}
		}
		_ = r.Close()
	}
	return ""
}

var _ = sql.ErrNoRows

func jobsStage(id int64) string { return jobs.StageKey("irc_" + ircID(id)) }
