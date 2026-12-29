package irc

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// maxLineBytes is the longest accepted line before its line feed: tags
	// up to 8191 bytes plus a 512 byte body, a CR in front of the LF
	// included.
	maxLineBytes = 8703
	// maxSendBytes is the protocol limit for a line we write.
	maxSendBytes = 510
	writeTimeout = 30 * time.Second
)

// lineReader splits a stream into lines. A line over the cap is thrown away
// and counted instead of ending the connection, because one hostile or odd
// line should not cost the whole session.
type lineReader struct {
	r       *bufio.Reader
	buf     []byte
	dropped *atomic.Uint64
}

func newLineReader(r io.Reader, dropped *atomic.Uint64) *lineReader {
	return &lineReader{r: bufio.NewReaderSize(r, 4096), dropped: dropped}
}

// next returns the next non-empty line without its line ending.
func (lr *lineReader) next() (string, error) {
	lr.buf = lr.buf[:0]
	over := false
	for {
		frag, err := lr.r.ReadSlice('\n')
		if !over {
			// Stop collecting once the line cannot fit, so memory stays
			// bounded while the rest of the line is skipped.
			if len(lr.buf)+len(frag) > maxLineBytes+1 {
				over = true
				lr.buf = lr.buf[:0]
			} else {
				lr.buf = append(lr.buf, frag...)
			}
		}
		switch {
		case err == nil:
			line := strings.TrimSuffix(string(lr.buf), "\n")
			line = strings.TrimRight(line, "\r")
			// A CR inside a line is not a line end, and passing it on
			// would corrupt the fields, so such a line is dropped whole
			// and counted; lines around it are unaffected.
			if over || len(line) > maxLineBytes || strings.Contains(line, "\r") {
				lr.dropped.Add(1)
			} else if line != "" {
				return line, nil
			}
			lr.buf = lr.buf[:0]
			over = false
		case errors.Is(err, bufio.ErrBufferFull):
		default:
			return "", err
		}
	}
}

// limiter allows a burst of lines and then one per interval, so a hostile
// template or server cannot make us flood a network. It reads time from an
// injected clock.
type limiter struct {
	mu       sync.Mutex
	burst    int
	interval time.Duration
	tat      time.Time
	now      func() time.Time
	sleep    func(ctx context.Context, d time.Duration) error
}

func newLimiter(burst int, interval time.Duration, now func() time.Time) *limiter {
	if now == nil {
		now = time.Now
	}
	return &limiter{burst: burst, interval: interval, now: now, sleep: sleepCtx}
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// delay says how long to wait before one more line may go out.
func (l *limiter) delay() time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	tat := l.tat
	if tat.Before(now) {
		tat = now
	}
	return tat.Sub(now) - time.Duration(l.burst-1)*l.interval
}

// take records that a line is going out now.
func (l *limiter) take() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now := l.now(); l.tat.Before(now) {
		l.tat = now
	}
	l.tat = l.tat.Add(l.interval)
}

// wait blocks until one more line may be sent, then takes the slot.
func (l *limiter) wait(ctx context.Context) error {
	if d := l.delay(); d > 0 {
		if err := l.sleep(ctx, d); err != nil {
			return err
		}
	}
	l.take()
	return nil
}

// ErrBadParam is returned when an outbound value could change the meaning
// of a line.
var ErrBadParam = errors.New("irc: parameter not allowed in a protocol line")

// buildLine joins a command and parameters. The last parameter may hold
// spaces and is sent as the trailing parameter; earlier ones may not. Any
// CR, LF or NUL is refused so configured text cannot inject a command.
func buildLine(cmd string, params ...string) (string, error) {
	return compose(cmd, false, params)
}

// buildTrailing is buildLine with the last parameter always sent after a
// colon, for free text such as a message or a password.
func buildTrailing(cmd string, params ...string) (string, error) {
	return compose(cmd, true, params)
}

func compose(cmd string, forceTrail bool, params []string) (string, error) {
	var b strings.Builder
	b.WriteString(cmd)
	for i, p := range params {
		if strings.ContainsAny(p, "\r\n\x00") {
			return "", fmt.Errorf("%w: control character in %s", ErrBadParam, cmd)
		}
		last := i == len(params)-1
		if !last && (p == "" || strings.ContainsAny(p, " ") || p[0] == ':') {
			return "", fmt.Errorf("%w: %q in %s", ErrBadParam, p, cmd)
		}
		b.WriteByte(' ')
		if last && (forceTrail || p == "" || p[0] == ':' || strings.Contains(p, " ")) {
			b.WriteByte(':')
		}
		b.WriteString(p)
	}
	if b.Len() > maxSendBytes {
		return "", fmt.Errorf("%w: %s line too long", ErrBadParam, cmd)
	}
	return b.String(), nil
}

// maxQueued bounds the lines waiting to be sent. A burst of joins fits; a
// flood does not, and ends the session instead of growing memory.
const maxQueued = 1024

var errQueueFull = errors.New("irc: send queue full")
var errQuitting = errors.New("irc: connection is closing")

// lineWriter validates lines and hands them to a writer goroutine, which
// spaces them with the rate limiter. Queueing keeps the session goroutine
// reading and answering PING while a burst of joins drains. PONG has its
// own queue that is served first and is not rate limited, because a late
// reply to a server check gets us disconnected.
type lineWriter struct {
	conn net.Conn
	lim  *limiter
	now  func() time.Time
	out  chan string
	prio chan string
	done <-chan struct{}

	wmu      sync.Mutex // one write at a time, and nothing after QUIT
	quitting bool

	emu sync.Mutex
	err error
}

func newLineWriter(conn net.Conn, lim *limiter, now func() time.Time, done <-chan struct{}) *lineWriter {
	if now == nil {
		now = time.Now
	}
	return &lineWriter{conn: conn, lim: lim, now: now, done: done,
		out: make(chan string, maxQueued), prio: make(chan string, 16)}
}

// send queues one line.
func (w *lineWriter) send(cmd string, params ...string) error {
	line, err := buildLine(cmd, params...)
	if err != nil {
		return err
	}
	return w.enqueue(cmd, line)
}

// sendTrailing queues a line whose last parameter is free text.
func (w *lineWriter) sendTrailing(cmd string, params ...string) error {
	line, err := buildTrailing(cmd, params...)
	if err != nil {
		return err
	}
	return w.enqueue(cmd, line)
}

func (w *lineWriter) enqueue(cmd, line string) error {
	if err := w.failure(); err != nil {
		return err
	}
	q := w.out
	if cmd == "PONG" {
		q = w.prio
	}
	if cmd == "PONG" {
		// A server needs a reply only to its latest PING, so when a burst
		// fills the lane the oldest reply is dropped instead of failing the
		// session.
		for i := 0; i < 4; i++ {
			select {
			case q <- line:
				return nil
			default:
			}
			select {
			case <-q:
			default:
			}
		}
		return nil
	}
	select {
	case q <- line:
		return nil
	default:
		return errQueueFull
	}
}

func (w *lineWriter) failure() error {
	w.emu.Lock()
	defer w.emu.Unlock()
	return w.err
}

// fail records the first write error and closes the connection so the
// reader stops too.
func (w *lineWriter) fail(err error) {
	w.emu.Lock()
	first := w.err == nil
	if first {
		w.err = err
	}
	w.emu.Unlock()
	if first {
		_ = w.conn.Close()
	}
}

func (w *lineWriter) writeLine(line string) error {
	w.wmu.Lock()
	defer w.wmu.Unlock()
	if w.quitting {
		return errQuitting
	}
	_ = w.conn.SetWriteDeadline(w.now().Add(writeTimeout))
	_, err := w.conn.Write([]byte(line + "\r\n"))
	return err
}

// loop is the writer goroutine.
func (w *lineWriter) loop() {
	for {
		select {
		case <-w.done:
			return
		case line := <-w.prio:
			if !w.emit(line) {
				return
			}
		case line := <-w.out:
			if !w.paced(line) {
				return
			}
		}
	}
}

func (w *lineWriter) emit(line string) bool {
	if err := w.writeLine(line); err != nil {
		if !errors.Is(err, errQuitting) {
			w.fail(err)
		}
		return false
	}
	return true
}

// paced waits for a send slot, still answering PONGs meanwhile.
func (w *lineWriter) paced(line string) bool {
	for {
		d := w.lim.delay()
		if d <= 0 {
			w.lim.take()
			return w.emit(line)
		}
		t := time.NewTimer(d)
		select {
		case <-t.C:
		case p := <-w.prio:
			t.Stop()
			if !w.emit(p) {
				return false
			}
		case <-w.done:
			t.Stop()
			return false
		}
	}
}

// quitAndClose says goodbye on a best effort basis, so the server frees our
// nick at once instead of holding a ghost until it notices the reset. The
// deadline is set first so a write stuck on a silent peer lets go of the
// write lock, and nothing is written after QUIT. No reason is sent: none is
// needed, and channels would be shown it.
func (w *lineWriter) quitAndClose() {
	_ = w.conn.SetWriteDeadline(w.now().Add(quitWait))
	w.wmu.Lock()
	w.quitting = true
	_ = w.conn.SetWriteDeadline(w.now().Add(quitWait))
	_, _ = w.conn.Write([]byte("QUIT\r\n"))
	w.wmu.Unlock()
	_ = w.conn.Close()
}
