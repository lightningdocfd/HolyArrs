package irc

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestLineReaderCap(t *testing.T) {
	// The cap counts everything before the line feed, so with CRLF the text
	// itself may be one byte shorter than the cap.
	big := strings.Repeat("a", maxLineBytes)
	exact := strings.Repeat("b", maxLineBytes-1)
	input := "first\r\n" + big + "\r\n\r\n" + exact + "\r\n" + strings.Repeat("c", 50000) + "\nlast\n"
	var dropped atomic.Uint64
	lr := newLineReader(strings.NewReader(input), &dropped)
	var got []string
	for {
		l, err := lr.next()
		if err != nil {
			break
		}
		got = append(got, l)
	}
	want := []string{"first", exact, "last"}
	if len(got) != len(want) {
		t.Fatalf("got %d lines", len(got))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("line %d differs", i)
		}
	}
	if dropped.Load() != 2 {
		t.Fatalf("dropped %d, want 2", dropped.Load())
	}
}

func TestLineReaderPartialEOF(t *testing.T) {
	var dropped atomic.Uint64
	lr := newLineReader(strings.NewReader("ok\nno newline"), &dropped)
	if l, err := lr.next(); err != nil || l != "ok" {
		t.Fatalf("%q %v", l, err)
	}
	if _, err := lr.next(); err == nil {
		t.Fatal("want an error at end of stream")
	}
}

func TestBuildLine(t *testing.T) {
	tests := []struct {
		name   string
		cmd    string
		params []string
		want   string
		bad    bool
	}{
		{"simple", "JOIN", []string{"#c"}, "JOIN #c", false},
		{"key", "JOIN", []string{"#c", "k"}, "JOIN #c k", false},
		{"trailing with space", "PRIVMSG", []string{"NickServ", "IDENTIFY pw"}, "PRIVMSG NickServ :IDENTIFY pw", false},
		{"trailing starting colon", "PONG", []string{":x"}, "PONG ::x", false},
		{"empty trailing", "PONG", []string{""}, "PONG :", false},
		{"cr", "JOIN", []string{"#c\r\nQUIT"}, "", true},
		{"lf in trailing", "PRIVMSG", []string{"a", "x\nQUIT"}, "", true},
		{"nul", "NICK", []string{"a\x00b"}, "", true},
		{"space in middle", "JOIN", []string{"#a b", "k"}, "", true},
		{"colon in middle", "JOIN", []string{":x", "k"}, "", true},
		{"empty middle", "JOIN", []string{"", "k"}, "", true},
		{"too long", "PRIVMSG", []string{"a", strings.Repeat("x ", 300)}, "", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := buildLine(tc.cmd, tc.params...)
			if tc.bad {
				if !errors.Is(err, ErrBadParam) {
					t.Fatalf("got %q, %v", got, err)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("got %q, %v", got, err)
			}
		})
	}
}

func TestLimiterBurstThenSpaced(t *testing.T) {
	clk := &fakeClock{t: time.Unix(1000, 0)}
	var slept []time.Duration
	l := newLimiter(4, 500*time.Millisecond, nil)
	l.now = clk.now
	l.sleep = func(_ context.Context, d time.Duration) error {
		slept = append(slept, d)
		clk.advance(d)
		return nil
	}
	for i := 0; i < 8; i++ {
		if err := l.wait(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if len(slept) != 4 {
		t.Fatalf("slept %v, want 4 waits after the burst", slept)
	}
	for _, d := range slept {
		if d != 500*time.Millisecond {
			t.Fatalf("waits %v, want 500ms each", slept)
		}
	}
	// After a quiet spell the burst is available again.
	clk.advance(10 * time.Second)
	slept = nil
	for i := 0; i < 4; i++ {
		l.wait(context.Background())
	}
	if len(slept) != 0 {
		t.Fatalf("burst should be free again, slept %v", slept)
	}
}

func TestLimiterCancel(t *testing.T) {
	l := newLimiter(1, time.Hour, nil)
	if err := l.wait(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := l.wait(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
}
