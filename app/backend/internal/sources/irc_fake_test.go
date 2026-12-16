package sources

import (
	"bufio"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeIRC is a small scripted IRC server for the runtime tests: it answers
// the capability exchange, welcomes the client, echoes JOIN, answers PING,
// and lets a test say lines to everyone connected. The engine's own fake
// server is a test file of another package and cannot be imported.
type fakeIRC struct {
	t  *testing.T
	ln net.Listener

	mu       sync.Mutex
	conns    []*fakeIRCConn
	total    int
	seen     []string
	joinFail map[string]string // channel -> numeric line to answer instead of the echo
	silent   bool              // never welcome
}

type fakeIRCConn struct {
	c    net.Conn
	mu   sync.Mutex
	nick string
}

func newFakeIRC(t *testing.T) *fakeIRC {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &fakeIRC{t: t, ln: ln, joinFail: map[string]string{}}
	go s.accept()
	t.Cleanup(s.close)
	return s
}

func (s *fakeIRC) addr() string { return s.ln.Addr().String() }

func (s *fakeIRC) close() {
	_ = s.ln.Close()
	s.dropAll()
}

func (s *fakeIRC) accept() {
	for {
		c, err := s.ln.Accept()
		if err != nil {
			return
		}
		fc := &fakeIRCConn{c: c}
		s.mu.Lock()
		s.conns = append(s.conns, fc)
		s.total++
		s.mu.Unlock()
		go s.serve(fc)
	}
}

func (fc *fakeIRCConn) send(line string) {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	_ = fc.c.SetWriteDeadline(time.Now().Add(2 * time.Second))
	_, _ = fc.c.Write([]byte(line + "\r\n"))
}

func (s *fakeIRC) serve(fc *fakeIRCConn) {
	defer func() {
		_ = fc.c.Close()
		s.mu.Lock()
		for i, o := range s.conns {
			if o == fc {
				s.conns = append(s.conns[:i], s.conns[i+1:]...)
				break
			}
		}
		s.mu.Unlock()
	}()
	r := bufio.NewReader(fc.c)
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		s.mu.Lock()
		s.seen = append(s.seen, line)
		fail, silent := s.joinFail, s.silent
		s.mu.Unlock()
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		switch strings.ToUpper(f[0]) {
		case "CAP":
			if len(f) > 1 && strings.EqualFold(f[1], "LS") {
				fc.send(":srv CAP * LS :multi-prefix")
			}
		case "NICK":
			if len(f) > 1 {
				fc.nick = f[1]
			}
		case "USER":
			if !silent {
				fc.send(":srv 001 " + fc.nick + " :Welcome")
				fc.send(":srv 005 " + fc.nick + " CASEMAPPING=rfc1459 :are supported by this server")
			}
		case "JOIN":
			if len(f) > 1 {
				for _, ch := range strings.Split(f[1], ",") {
					s.mu.Lock()
					why, bad := fail[strings.ToLower(ch)]
					s.mu.Unlock()
					if bad {
						fc.send(":srv " + why)
						continue
					}
					fc.send(":" + fc.nick + "!u@h JOIN " + ch)
				}
			}
		case "PING":
			fc.send(":srv PONG srv :" + strings.TrimPrefix(strings.Join(f[1:], " "), ":"))
		case "QUIT":
			return
		}
	}
}

// say sends one raw line to every connected client.
func (s *fakeIRC) say(line string) {
	s.mu.Lock()
	cs := append([]*fakeIRCConn(nil), s.conns...)
	s.mu.Unlock()
	for _, c := range cs {
		c.send(line)
	}
}

// announce says a channel message from a nick.
func (s *fakeIRC) announce(channel, nick, text string) {
	s.say(":" + nick + "!bot@tracker PRIVMSG " + channel + " :" + text)
}

// dropAll closes every connection, as a server restart would.
func (s *fakeIRC) dropAll() {
	s.mu.Lock()
	cs := append([]*fakeIRCConn(nil), s.conns...)
	s.mu.Unlock()
	for _, c := range cs {
		_ = c.c.Close()
	}
}

func (s *fakeIRC) connected() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.conns)
}

func (s *fakeIRC) connections() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.total
}

func (s *fakeIRC) saw(prefix string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, l := range s.seen {
		if strings.HasPrefix(l, prefix) {
			return true
		}
	}
	return false
}

// waitFor polls until cond holds or the limit passes.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}
