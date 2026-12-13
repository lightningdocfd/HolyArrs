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
	// maxLineBytes is the longest accepted line, message tags included.
	maxLineBytes = 8191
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
			if len(lr.buf)+len(frag) > maxLineBytes+2 {
				over = true
				lr.buf = lr.buf[:0]
			} else {
				lr.buf = append(lr.buf, frag...)
			}
		}
		switch {
		case err == nil:
			line := strings.TrimRight(string(lr.buf), "\r\n")
			if over || len(line) > maxLineBytes {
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
// template or server cannot make us flood a network.
type limiter struct {
	mu       sync.Mutex
	burst    int
	interval time.Duration
	tat      time.Time
	now      func() time.Time
	sleep    func(ctx context.Context, d time.Duration) error
}

func newLimiter(burst int, interval time.Duration) *limiter {
	return &limiter{burst: burst, interval: interval, now: time.Now, sleep: sleepCtx}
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

// wait blocks until one more line may be sent.
func (l *limiter) wait(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if l.tat.Before(now) {
		l.tat = now
	}
	if w := l.tat.Sub(now) - time.Duration(l.burst-1)*l.interval; w > 0 {
		if err := l.sleep(ctx, w); err != nil {
			return err
		}
	}
	l.tat = l.tat.Add(l.interval)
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

// lineWriter writes validated lines through the rate limiter.
type lineWriter struct {
	conn net.Conn
	lim  *limiter
	ctx  context.Context
}

// send writes one line. PONG skips the limiter because a late reply to a
// server check gets us disconnected.
func (w *lineWriter) send(cmd string, params ...string) error {
	line, err := buildLine(cmd, params...)
	if err != nil {
		return err
	}
	return w.write(cmd, line)
}

// sendTrailing sends a line whose last parameter is free text.
func (w *lineWriter) sendTrailing(cmd string, params ...string) error {
	line, err := buildTrailing(cmd, params...)
	if err != nil {
		return err
	}
	return w.write(cmd, line)
}

func (w *lineWriter) write(cmd, line string) error {
	var err error
	if cmd != "PONG" {
		if err := w.lim.wait(w.ctx); err != nil {
			return err
		}
	}
	_ = w.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	_, err = w.conn.Write([]byte(line + "\r\n"))
	return err
}
