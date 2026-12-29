package plugins

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// proxyRig is a proxy whose names resolve to fixed answers and whose dials
// all land on one local web server; dialed records what it was asked to dial.
type proxyRig struct {
	p      *Proxy
	h      *ProxyHandle
	srv    *httptest.Server
	mu     sync.Mutex
	dialed []string
	answer map[string][]netip.Addr
	calls  map[string]int
}

func (r *proxyRig) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls[host]++
	if a, ok := r.answer[host]; ok {
		return a, nil
	}
	return nil, errors.New("no such host")
}

func newProxyRig(t *testing.T, hosts, owner []string) *proxyRig {
	t.Helper()
	r := &proxyRig{answer: map[string][]netip.Addr{}, calls: map[string]int{}}
	r.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) { io.WriteString(w, "ok "+req.Host) }))
	t.Cleanup(r.srv.Close)
	r.p = &Proxy{Resolver: r, Own: func() []netip.Addr { return nil }, Dial: func(ctx context.Context, network, addr string) (net.Conn, error) {
		r.mu.Lock()
		r.dialed = append(r.dialed, addr)
		r.mu.Unlock()
		var d net.Dialer
		return d.DialContext(ctx, network, r.srv.Listener.Addr().String())
	}}
	h, err := r.p.Register("t", hosts, owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	r.h = h
	return r
}

// connect sends a CONNECT through the proxy and returns the status code.
func (r *proxyRig) connect(t *testing.T, target, token string) int {
	t.Helper()
	c, err := net.Dial("tcp", r.h.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	auth := base64.StdEncoding.EncodeToString([]byte("p:" + token))
	fmt.Fprintf(c, "CONNECT %s HTTP/1.1\r\nHost: %s\r\nProxy-Authorization: Basic %s\r\n\r\n", target, target, auth)
	resp, err := http.ReadResponse(bufio.NewReader(c), nil)
	if err != nil {
		return 0
	}
	return resp.StatusCode
}

func TestProxyConnectRules(t *testing.T) {
	r := newProxyRig(t, []string{"listed.example.com", "*.wild.example.com"}, []string{"hs.home.arpa:8080"})
	pub, lan := []netip.Addr{netip.MustParseAddr("93.184.216.34")}, []netip.Addr{netip.MustParseAddr("10.0.0.1")}
	r.answer["listed.example.com"] = pub
	r.answer["a.wild.example.com"] = pub
	r.answer["unlisted.example.com"] = pub
	r.answer["hs.home.arpa"] = lan
	tok := r.h.token
	for _, c := range []struct {
		target, token string
		want          int
	}{
		{"listed.example.com:443", tok, 200},
		{"listed.example.com:80", tok, 200},
		{"a.wild.example.com:443", tok, 200},
		{"wild.example.com:443", tok, 403},
		{"unlisted.example.com:443", tok, 403},
		{"listed.example.com:22", tok, 403},
		{"93.184.216.34:443", tok, 403},
		{"[2606:2800:220:1::1]:443", tok, 403},
		{"listed.example.com:443", "wrong", 407},
		{"hs.home.arpa:8080", tok, 200},
		{"hs.home.arpa:9090", tok, 403},
	} {
		if got := r.connect(t, c.target, c.token); got != c.want {
			t.Errorf("CONNECT %s (token ok %v) = %d, want %d", c.target, c.token == tok, got, c.want)
		}
	}
	if n, recent := r.p.Blocked("t"); n < 6 || len(recent) == 0 {
		t.Errorf("blocked count %d, recent %v", n, recent)
	}
}

func TestProxyRefusesPrivateAnswersAndRebinding(t *testing.T) {
	r := newProxyRig(t, []string{"lan.example.com", "mixed.example.com"}, nil)
	r.answer["lan.example.com"] = []netip.Addr{netip.MustParseAddr("10.0.0.1")}
	r.answer["mixed.example.com"] = []netip.Addr{netip.MustParseAddr("93.184.216.34"), netip.MustParseAddr("127.0.0.1")}
	if got := r.connect(t, "lan.example.com:443", r.h.token); got != 403 {
		t.Errorf("listed name with a LAN answer: %d, want 403", got)
	}
	if got := r.connect(t, "mixed.example.com:443", r.h.token); got != 403 {
		t.Errorf("listed name with one loopback answer: %d, want 403", got)
	}
	// Each connect resolves once and dials only the address it checked.
	r.answer["mixed.example.com"] = []netip.Addr{netip.MustParseAddr("93.184.216.34")}
	if got := r.connect(t, "mixed.example.com:443", r.h.token); got != 200 {
		t.Fatalf("public answer: %d", got)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, d := range r.dialed {
		if d != "93.184.216.34:443" {
			t.Errorf("dialed %s", d)
		}
	}
}

func TestProxyPlainHTTPAbsoluteURI(t *testing.T) {
	r := newProxyRig(t, []string{"listed.example.com"}, nil)
	r.answer["listed.example.com"] = []netip.Addr{netip.MustParseAddr("93.184.216.34")}
	pu := "http://p:" + r.h.token + "@" + r.h.Addr().String()
	c := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{Proxy: func(*http.Request) (*url.URL, error) { return url.Parse(pu) }}}
	resp, err := c.Get("http://listed.example.com/x")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(b), "listed.example.com") {
		t.Errorf("plain http through the proxy: %d %q", resp.StatusCode, b)
	}
	if resp, err := c.Get("http://other.example.com/"); err == nil && resp.StatusCode == 200 {
		t.Error("unlisted plain http went through")
	}
}

func TestProxyRawNeedsSupervisorNote(t *testing.T) {
	r := newProxyRig(t, []string{"listed.example.com"}, nil)
	r.answer["listed.example.com"] = []netip.Addr{netip.MustParseAddr("93.184.216.34")}
	// A TLS hello straight to the proxy, without the supervisor's note, is refused.
	c, err := net.Dial("tcp", r.h.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	tc := tls.Client(c, &tls.Config{ServerName: "listed.example.com", InsecureSkipVerify: true})
	tc.SetDeadline(time.Now().Add(5 * time.Second))
	if err := tc.Handshake(); err == nil {
		t.Error("TLS without a supervisor note was passed")
	}
	tc.Close()
}

func TestProxyConnectionCap(t *testing.T) {
	r := newProxyRig(t, []string{"listed.example.com"}, nil)
	var conns []net.Conn
	defer func() {
		for _, c := range conns {
			c.Close()
		}
	}()
	for i := 0; i < proxyMaxConns; i++ {
		c, err := net.Dial("tcp", r.h.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		conns = append(conns, c)
	}
	time.Sleep(200 * time.Millisecond)
	c, err := net.Dial("tcp", r.h.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, err := c.Read(make([]byte, 1)); err == nil || isTimeout(err) {
		t.Errorf("connection %d was not closed at once: %v", proxyMaxConns+1, err)
	}
}

func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

func TestParseSNI(t *testing.T) {
	// Capture a real ClientHello.
	cli, srv := net.Pipe()
	go func() {
		tls.Client(cli, &tls.Config{ServerName: "derp7.tailscale.com", InsecureSkipVerify: true}).Handshake()
		cli.Close()
	}()
	br := bufio.NewReaderSize(srv, 16<<10+5)
	name, err := peekSNI(br)
	srv.Close()
	if err != nil || name != "derp7.tailscale.com" {
		t.Fatalf("peekSNI = %q, %v", name, err)
	}
	if _, err := parseSNI([]byte{1, 0, 0, 2, 3}); err == nil {
		t.Error("short hello parsed")
	}
}

// An Upgrade header alone must not keep the connection open: a second
// request piped after it would reach the same IP under another name.
func TestProxyUnknownUpgradeIsOneRequest(t *testing.T) {
	r := newProxyRig(t, []string{"listed.example.com"}, nil)
	r.answer["listed.example.com"] = []netip.Addr{netip.MustParseAddr("93.184.216.34")}
	auth := base64.StdEncoding.EncodeToString([]byte("p:" + r.h.token))
	for _, up := range []string{"Upgrade: x\r\n", "Upgrade: websocket\r\n"} {
		c, err := net.Dial("tcp", r.h.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		c.SetDeadline(time.Now().Add(3 * time.Second))
		fmt.Fprintf(c, "GET http://listed.example.com/ HTTP/1.1\r\nHost: listed.example.com\r\n%sProxy-Authorization: Basic %s\r\n\r\nGET / HTTP/1.1\r\nHost: evil2.example.net\r\nConnection: close\r\n\r\n", up, auth)
		b, _ := io.ReadAll(bufio.NewReader(c))
		c.Close()
		if strings.Contains(string(b), "ok evil2.example.net") {
			t.Errorf("%q: a second request rode the connection", up)
		}
	}
}

func TestRealUpgrade(t *testing.T) {
	for _, c := range []struct {
		up, conn string
		want     bool
	}{
		{"websocket", "Upgrade", true},
		{"tailscale-control-protocol", "keep-alive, upgrade", true},
		{"DERP", "Upgrade", true},
		{"x", "Upgrade", false},
		{"websocket", "", false},
		{"", "Upgrade", false},
	} {
		h := http.Header{}
		if c.up != "" {
			h.Set("Upgrade", c.up)
		}
		if c.conn != "" {
			h.Set("Connection", c.conn)
		}
		if got := realUpgrade(h); got != c.want {
			t.Errorf("%q/%q = %v", c.up, c.conn, got)
		}
	}
}

// Every owner host name and port pair is allowed, not only the last.
func TestOwnerHostsKeepEveryPort(t *testing.T) {
	r := newProxyRig(t, nil, []string{"whisper.example.lan:9000", "whisper.example.lan:9001", "Other.lan", "bad host:x"})
	cases := []struct {
		name  string
		port  int
		owner bool
		ok    bool
	}{
		{"whisper.example.lan", 9000, true, true},
		{"whisper.example.lan", 9001, true, true},
		{"whisper.example.lan", 443, true, true},
		{"whisper.example.lan", 80, true, true},
		{"whisper.example.lan", 9002, true, false},
		{"other.lan", 443, true, true},
		{"other.lan", 9000, true, false},
		{"nothere.lan", 9000, false, false},
	}
	for _, c := range cases {
		owner, ok := r.h.ownerPort(c.name, c.port)
		if owner != c.owner || ok != c.ok {
			t.Errorf("%s:%d = owner %v ok %v, want %v %v", c.name, c.port, owner, ok, c.owner, c.ok)
		}
	}
}

// rawTarget makes every dial of r land on a bare listener run by serve.
func rawTarget(t *testing.T, r *proxyRig, serve func(net.Conn)) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				c.SetDeadline(time.Now().Add(10 * time.Second))
				serve(c)
			}()
		}
	}()
	r.p.Dial = func(ctx context.Context, network, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, network, ln.Addr().String())
	}
}

// openTunnel sends a CONNECT with the token and returns the open connection.
func openTunnel(t *testing.T, r *proxyRig, target string) (net.Conn, *bufio.Reader) {
	t.Helper()
	c, err := net.Dial("tcp", r.h.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	c.SetDeadline(time.Now().Add(5 * time.Second))
	auth := base64.StdEncoding.EncodeToString([]byte("p:" + r.h.token))
	fmt.Fprintf(c, "CONNECT %s HTTP/1.1\r\nHost: %s\r\nProxy-Authorization: Basic %s\r\n\r\n", target, target, auth)
	br := bufio.NewReader(c)
	resp, err := http.ReadResponse(br, nil)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("CONNECT %s: %v %v", target, resp, err)
	}
	return c, br
}

// A CONNECT to port 80 carries plain HTTP; its requests must name a listed host.
func TestProxyConnectPlainHTTPChecksHost(t *testing.T) {
	r := newProxyRig(t, []string{"listed.example.com"}, nil)
	r.answer["listed.example.com"] = []netip.Addr{netip.MustParseAddr("93.184.216.34")}
	for _, c := range []struct {
		host string
		ok   bool
	}{{"listed.example.com", true}, {"other.example.net", false}, {"93.184.216.34", false}} {
		conn, br := openTunnel(t, r, "listed.example.com:80")
		fmt.Fprintf(conn, "GET / HTTP/1.1\r\nHost: %s\r\n\r\nGET / HTTP/1.1\r\nHost: evil2.example.net\r\n\r\n", c.host)
		b, _ := io.ReadAll(br)
		got := string(b)
		if c.ok != strings.Contains(got, "ok "+c.host) {
			t.Errorf("Host %s in a :80 tunnel: %q", c.host, got)
		}
		if strings.Contains(got, "evil2") {
			t.Errorf("Host %s: a second request rode the tunnel: %q", c.host, got)
		}
	}
}

// A websocket ask that the far side answers with 200, not 101, stays one request.
func TestProxyUpgradeNeeds101(t *testing.T) {
	r := newProxyRig(t, []string{"listed.example.com"}, nil)
	r.answer["listed.example.com"] = []netip.Addr{netip.MustParseAddr("93.184.216.34")}
	auth := base64.StdEncoding.EncodeToString([]byte("p:" + r.h.token))
	c, err := net.Dial("tcp", r.h.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	fmt.Fprintf(c, "GET http://listed.example.com/ HTTP/1.1\r\nHost: listed.example.com\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nProxy-Authorization: Basic %s\r\n\r\nGET / HTTP/1.1\r\nHost: evil2.example.net\r\nConnection: close\r\n\r\n", auth)
	b, _ := io.ReadAll(bufio.NewReader(c))
	if !strings.Contains(string(b), "ok listed.example.com") || strings.Contains(string(b), "evil2") {
		t.Errorf("upgrade answered 200: %q", b)
	}
}

// A real 101 still becomes a raw two-way pipe, bytes sent with it included.
func TestProxyUpgrade101Pipes(t *testing.T) {
	r := newProxyRig(t, []string{"listed.example.com"}, nil)
	r.answer["listed.example.com"] = []netip.Addr{netip.MustParseAddr("93.184.216.34")}
	rawTarget(t, r, func(c net.Conn) {
		br := bufio.NewReader(c)
		if _, err := http.ReadRequest(br); err != nil {
			return
		}
		io.WriteString(c, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\nhello ")
		line, _ := br.ReadString('\n')
		io.WriteString(c, "echo "+line)
	})
	auth := base64.StdEncoding.EncodeToString([]byte("p:" + r.h.token))
	c, err := net.Dial("tcp", r.h.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	fmt.Fprintf(c, "GET http://listed.example.com/ws HTTP/1.1\r\nHost: listed.example.com\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nProxy-Authorization: Basic %s\r\n\r\n", auth)
	br := bufio.NewReader(c)
	resp, err := http.ReadResponse(br, nil)
	if err != nil || resp.StatusCode != 101 {
		t.Fatalf("upgrade: %v %v", resp, err)
	}
	io.WriteString(c, "ping\n")
	b, _ := io.ReadAll(br)
	if string(b) != "hello echo ping\n" {
		t.Errorf("after 101: %q", b)
	}
}

// Inside a CONNECT tunnel the TLS server name must be the host asked for,
// not another listed one and not a name off the list.
func TestProxyConnectChecksSNI(t *testing.T) {
	r := newProxyRig(t, []string{"listed.example.com", "*.wild.example.com"}, nil)
	r.answer["listed.example.com"] = []netip.Addr{netip.MustParseAddr("93.184.216.34")}
	r.answer["a.wild.example.com"] = []netip.Addr{netip.MustParseAddr("93.184.216.34")}
	got := make(chan byte, 8)
	rawTarget(t, r, func(c net.Conn) {
		b := make([]byte, 1)
		if n, _ := c.Read(b); n == 1 {
			got <- b[0]
		}
	})
	for _, c := range []struct {
		target, sni string
		ok          bool
	}{
		{"listed.example.com:443", "listed.example.com", true},
		{"listed.example.com:443", "LISTED.example.com.", true},
		{"a.wild.example.com:443", "a.wild.example.com", true},
		{"listed.example.com:443", "a.wild.example.com", false},
		{"listed.example.com:443", "unlisted.example.net", false},
		{"listed.example.com:443", "", false},
	} {
		conn, _ := openTunnel(t, r, c.target)
		cfg := &tls.Config{ServerName: c.sni, InsecureSkipVerify: true}
		go tls.Client(conn, cfg).Handshake()
		select {
		case <-got:
			if !c.ok {
				t.Errorf("%s with SNI %q reached the far side", c.target, c.sni)
			}
		case <-time.After(time.Second):
			if c.ok {
				t.Errorf("%s with SNI %q did not reach the far side", c.target, c.sni)
			}
		}
		conn.Close()
	}
}

// recordTarget answers the first request on each connection with a short 200
// and reports that request's headers plus anything the plugin sent after it.
func recordTarget(t *testing.T, r *proxyRig) chan string {
	t.Helper()
	seen := make(chan string, 8)
	rawTarget(t, r, func(c net.Conn) {
		br := bufio.NewReader(c)
		req, err := http.ReadRequest(br)
		if err != nil {
			return
		}
		var head strings.Builder
		req.Header.Write(&head)
		io.WriteString(c, "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\nok")
		c.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
		rest, _ := io.ReadAll(br)
		seen <- head.String() + "\n--\n" + string(rest)
	})
	return seen
}

// After one plain request nothing more from the plugin reaches the far side,
// even where the far side would read on.
func TestProxyPlainRequestSendsNothingAfter(t *testing.T) {
	r := newProxyRig(t, []string{"listed.example.com"}, nil)
	r.answer["listed.example.com"] = []netip.Addr{netip.MustParseAddr("93.184.216.34")}
	seen := recordTarget(t, r)
	auth := base64.StdEncoding.EncodeToString([]byte("p:" + r.h.token))
	second := "GET / HTTP/1.1\r\nHost: evil2.example.net\r\n\r\n"
	send := map[string]func() (net.Conn, *bufio.Reader){
		"absolute": func() (net.Conn, *bufio.Reader) {
			c, err := net.Dial("tcp", r.h.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			c.SetDeadline(time.Now().Add(5 * time.Second))
			fmt.Fprintf(c, "GET http://listed.example.com/ HTTP/1.1\r\nHost: listed.example.com\r\nProxy-Authorization: Basic %s\r\n\r\n%s", auth, second)
			return c, bufio.NewReader(c)
		},
		"tunnel": func() (net.Conn, *bufio.Reader) {
			c, br := openTunnel(t, r, "listed.example.com:80")
			io.WriteString(c, "GET / HTTP/1.1\r\nHost: listed.example.com\r\n\r\n"+second)
			return c, br
		},
	}
	for name, f := range send {
		c, br := f()
		b, _ := io.ReadAll(br)
		c.Close()
		if !strings.Contains(string(b), "ok") {
			t.Errorf("%s: no answer: %q", name, b)
		}
		if got := <-seen; strings.Contains(got, "evil2") {
			t.Errorf("%s: the far side got a second request: %q", name, got)
		}
	}
}

// An Upgrade the proxy does not allow (h2c) is taken off the request.
func TestProxyStripsUnknownUpgrade(t *testing.T) {
	r := newProxyRig(t, []string{"listed.example.com"}, nil)
	r.answer["listed.example.com"] = []netip.Addr{netip.MustParseAddr("93.184.216.34")}
	seen := recordTarget(t, r)
	auth := base64.StdEncoding.EncodeToString([]byte("p:" + r.h.token))
	c, err := net.Dial("tcp", r.h.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	fmt.Fprintf(c, "GET http://listed.example.com/ HTTP/1.1\r\nHost: listed.example.com\r\nUpgrade: h2c\r\nConnection: Upgrade, HTTP2-Settings\r\nHTTP2-Settings: AAMAAABkAAQAoAAAAAIAAAAA\r\nProxy-Authorization: Basic %s\r\n\r\n", auth)
	io.ReadAll(c)
	got := strings.ToLower(<-seen)
	if strings.Contains(got, "upgrade") || strings.Contains(got, "http2-settings") {
		t.Errorf("h2c upgrade reached the far side: %q", got)
	}
}

// A quick stop and start registers a plugin again while its last handle is
// still open: the new one takes over and the old listener closes.
func TestProxyRegisterTwice(t *testing.T) {
	p := &Proxy{}
	first, err := p.Register("t", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	type result struct {
		h   *ProxyHandle
		err error
	}
	done := make(chan result, 1)
	go func() {
		h, err := p.Register("t", nil, nil)
		done <- result{h, err}
	}()
	var second *ProxyHandle
	select {
	case r := <-done:
		if r.err != nil {
			t.Fatal(r.err)
		}
		second = r.h
	case <-time.After(5 * time.Second):
		t.Fatal("registering the same plugin again hangs")
	}
	defer second.Close()
	if !first.closed.Load() {
		t.Error("the old handle is still open")
	}
	first.Close() // the stopped run's own late close
	second.block("x.example.com", 443, "test")
	if n, _ := p.Blocked("t"); n != 1 {
		t.Errorf("blocked = %d, want 1: the new handle is not the registered one", n)
	}
}

// Offline mode: the plugin proxy refuses HolyArrs names before any lookup,
// even when one is on the plugin's list; other names still go through.
func TestProxyOfflineRefusesHolyArrs(t *testing.T) {
	t.Setenv("HOLYARRS_OFFLINE", "on")
	r := newProxyRig(t, []string{"api.holyarrs.com", "listed.example.com"}, nil)
	pub := []netip.Addr{netip.MustParseAddr("93.184.216.34")}
	r.answer["api.holyarrs.com"], r.answer["listed.example.com"] = pub, pub
	if got := r.connect(t, "api.holyarrs.com:443", r.h.token); got != 403 {
		t.Fatalf("HolyArrs name while offline = %d, want 403", got)
	}
	if r.calls["api.holyarrs.com"] != 0 {
		t.Fatal("HolyArrs name looked up while offline")
	}
	if got := r.connect(t, "listed.example.com:443", r.h.token); got != 200 {
		t.Fatalf("other name while offline = %d, want 200", got)
	}
}

// A host that is allowed but down is not a refusal: 403 would read as a
// sign-in the far side turned down. A refusal says it came from HolyArrs.
func TestProxyTellsDownFromRefused(t *testing.T) {
	r := newProxyRig(t, nil, []string{"down.home.arpa:9091", "gone.home.arpa:9091"})
	r.answer["down.home.arpa"] = []netip.Addr{netip.MustParseAddr("10.0.0.1")}
	r.p.Dial = func(context.Context, string, string) (net.Conn, error) { return nil, errors.New("refused") }
	pu := "http://p:" + r.h.token + "@" + r.h.Addr().String()
	c := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{Proxy: func(*http.Request) (*url.URL, error) { return url.Parse(pu) }}}
	for _, tc := range []struct {
		host, why string
		want      int
	}{
		{"down.home.arpa:9091", "could not connect", 502},
		{"gone.home.arpa:9091", "name not found", 502},
		{"other.home.arpa:9091", "not on its list", 403},
		{"down.home.arpa:22", "port not allowed", 403},
	} {
		if got := r.connect(t, tc.host, r.h.token); got != tc.want {
			t.Errorf("CONNECT %s = %d, want %d", tc.host, got, tc.want)
		}
		resp, err := c.Get("http://" + tc.host + "/")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if why := resp.Header.Get("X-HolyArrs-Refused"); resp.StatusCode != tc.want || why != tc.why {
			t.Errorf("GET %s = %d %q, want %d %q", tc.host, resp.StatusCode, why, tc.want, tc.why)
		}
	}
}
