package irc

import (
	"bufio"
	"context"
	"net"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

const waitLimit = 3 * time.Second

// fakeServer is an in-process IRC server that tests drive line by line.
type fakeServer struct {
	t     *testing.T
	ln    net.Listener
	conns chan *fakeConn
}

type fakeConn struct {
	t    *testing.T
	c    net.Conn
	in   chan string
	mu   sync.Mutex
	seen []string
}

func newFakeServer(t *testing.T) *fakeServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeServer{t: t, ln: ln, conns: make(chan *fakeConn, 8)}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			fc := &fakeConn{t: t, c: c, in: make(chan string, 512)}
			go fc.readLoop()
			f.conns <- fc
		}
	}()
	t.Cleanup(func() {
		ln.Close()
		<-done
		for {
			select {
			case fc := <-f.conns:
				fc.close()
			default:
				return
			}
		}
	})
	return f
}

func (f *fakeServer) addr() string { return f.ln.Addr().String() }

func (f *fakeServer) dial(ctx context.Context, network, addr string) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, network, f.ln.Addr().String())
}

// accept waits for the client to connect.
func (f *fakeServer) accept() *fakeConn {
	f.t.Helper()
	select {
	case fc := <-f.conns:
		f.t.Cleanup(fc.close)
		return fc
	case <-time.After(waitLimit):
		f.t.Fatal("client did not connect")
		return nil
	}
}

func (fc *fakeConn) readLoop() {
	r := bufio.NewReader(fc.c)
	defer close(fc.in)
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		fc.mu.Lock()
		fc.seen = append(fc.seen, line)
		fc.mu.Unlock()
		fc.in <- line
	}
}

func (fc *fakeConn) close() { fc.c.Close() }

func (fc *fakeConn) send(raw string) {
	fc.t.Helper()
	if _, err := fc.c.Write([]byte(raw + "\r\n")); err != nil {
		fc.t.Logf("fake write: %v", err)
	}
}

// sendSlow writes a line a few bytes at a time to exercise partial reads.
func (fc *fakeConn) sendSlow(raw string) {
	data := []byte(raw + "\r\n")
	for len(data) > 0 {
		n := min(3, len(data))
		fc.c.Write(data[:n])
		data = data[n:]
		time.Sleep(time.Millisecond)
	}
}

// next returns the next line the client sent.
func (fc *fakeConn) next() string {
	fc.t.Helper()
	select {
	case l, ok := <-fc.in:
		if !ok {
			fc.t.Fatal("client closed the connection")
		}
		return l
	case <-time.After(waitLimit):
		fc.t.Fatal("no line from client")
		return ""
	}
}

// expect skips lines until one starts with prefix, and returns it.
func (fc *fakeConn) expect(prefix string) string {
	fc.t.Helper()
	for {
		l := fc.next()
		if strings.HasPrefix(l, prefix) {
			return l
		}
	}
}

// expectExact requires the very next line to start with prefix.
func (fc *fakeConn) expectExact(prefix string) string {
	fc.t.Helper()
	l := fc.next()
	if !strings.HasPrefix(l, prefix) {
		fc.t.Fatalf("got %q, want prefix %q", l, prefix)
	}
	return l
}

// expectClosed waits for the client to hang up.
func (fc *fakeConn) expectClosed() {
	fc.t.Helper()
	timeout := time.After(waitLimit)
	for {
		select {
		case _, ok := <-fc.in:
			if !ok {
				return
			}
		case <-timeout:
			fc.t.Fatal("client did not hang up")
		}
	}
}

// sawLine reports whether the client has sent a line with the prefix.
func (fc *fakeConn) sawLine(prefix string) bool {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	for _, l := range fc.seen {
		if strings.HasPrefix(l, prefix) {
			return true
		}
	}
	return false
}

// register answers the plain handshake: no capabilities, then a welcome.
func (fc *fakeConn) register(nick string) {
	fc.t.Helper()
	fc.expect("CAP LS 302")
	fc.send(":srv CAP * LS :multi-prefix")
	fc.expect("CAP END")
	fc.expect("NICK ")
	fc.expect("USER ")
	fc.welcome(nick)
}

func (fc *fakeConn) welcome(nick string) {
	fc.send(":srv 001 " + nick + " :Welcome")
}

// leakCheck fails the test if goroutines outlive it. Call it first so its
// cleanup runs last.
func leakCheck(t *testing.T) {
	t.Helper()
	base := runtime.NumGoroutine()
	t.Cleanup(func() {
		deadline := time.Now().Add(waitLimit)
		for runtime.NumGoroutine() > base && time.Now().Before(deadline) {
			time.Sleep(5 * time.Millisecond)
		}
		if n := runtime.NumGoroutine(); n > base {
			buf := make([]byte, 1<<16)
			buf = buf[:runtime.Stack(buf, true)]
			t.Errorf("goroutines leaked: %d now, %d before\n%s", n, base, buf)
		}
	})
}

// harness runs a client against a fake server.
type harness struct {
	t      *testing.T
	srv    *fakeServer
	cl     *Client
	events chan Event
	msgs   chan Message
	cancel context.CancelFunc
	done   chan error
}

func fastTiming() Timing {
	return Timing{
		BackoffMin: 5 * time.Millisecond, BackoffMax: 20 * time.Millisecond,
		RejoinMin: 5 * time.Millisecond, RejoinMax: 20 * time.Millisecond,
		StableAfter: time.Hour, NickServWait: 30 * time.Millisecond, CapWait: 100 * time.Millisecond,
		SendInterval: time.Microsecond, SendBurst: 1000, InviteWait: 10 * time.Millisecond,
		JoinConfirm: time.Hour, SlowRetry: 30 * time.Millisecond, LongRetry: 30 * time.Millisecond,
	}
}

// newHarness builds a client that is not yet running.
func newHarness(t *testing.T, mutate func(*Config)) *harness {
	t.Helper()
	leakCheck(t)
	h := &harness{t: t, srv: newFakeServer(t), events: make(chan Event, 256), msgs: make(chan Message, 256), done: make(chan error, 1)}
	cfg := Config{
		Server: h.srv.addr(), Nick: "grab", Dial: h.srv.dial, Timing: fastTiming(),
		Channels:  []Channel{{Name: "#announce"}},
		OnEvent:   func(e Event) { h.events <- e },
		OnMessage: func(m Message) { h.msgs <- m },
		Jitter:    func() float64 { return 0 },
	}
	if mutate != nil {
		mutate(&cfg)
	}
	cl, err := NewClient(cfg)
	if err != nil {
		t.Fatal(err)
	}
	h.cl = cl
	return h
}

func (h *harness) start() *harness {
	ctx, cancel := context.WithCancel(context.Background())
	h.cancel = cancel
	go func() { h.done <- h.cl.Run(ctx) }()
	h.t.Cleanup(func() {
		cancel()
		select {
		case <-h.done:
		case <-time.After(waitLimit):
			h.t.Error("Run did not return after cancel")
		}
	})
	return h
}

// event waits for an event of the kind, skipping others.
func (h *harness) event(kind EventKind) Event {
	h.t.Helper()
	timeout := time.After(waitLimit)
	for {
		select {
		case e := <-h.events:
			if e.Kind == kind {
				return e
			}
		case <-timeout:
			h.t.Fatalf("no %s event", kind)
		}
	}
}

func (h *harness) message() Message {
	h.t.Helper()
	select {
	case m := <-h.msgs:
		return m
	case <-time.After(waitLimit):
		h.t.Fatal("no message")
		return Message{}
	}
}

func (h *harness) noMessage() {
	h.t.Helper()
	select {
	case m := <-h.msgs:
		h.t.Fatalf("unexpected message %+v", m)
	case <-time.After(30 * time.Millisecond):
	}
}
