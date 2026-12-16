package irc

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"strings"
	"testing"
	"time"
)

func TestChannelMessagesDelivered(t *testing.T) {
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expect("JOIN #announce")
	fc.send("@time=2021-05-06T07:08:09.000Z;x=y :Bot!b@h PRIVMSG #announce :\x02New:\x02 thing")
	m := h.message()
	if m.Channel != "#announce" || m.Nick != "Bot" || m.Text != "\x02New:\x02 thing" || m.Kind != KindPrivmsg || m.Tags["x"] != "y" || m.Time.Year() != 2021 {
		t.Fatalf("got %+v", m)
	}
	fc.send(":Bot!b@h NOTICE #announce :a notice")
	if m := h.message(); m.Kind != KindNotice || m.Text != "a notice" {
		t.Fatalf("got %+v", m)
	}
	fc.send(":Bot!b@h PRIVMSG grab :private text")
	fc.send(":Bot!b@h PRIVMSG #announce :\x01VERSION\x01")
	fc.send(":srv 372 grab :- motd")
	fc.send(":Bot!b@h PRIVMSG #announce :after")
	if m := h.message(); m.Text != "after" {
		t.Fatalf("non channel text leaked: %+v", m)
	}
}

func TestInvalidUTF8Replaced(t *testing.T) {
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.c.Write([]byte(":Bot!b@h PRIVMSG #announce :caf\xe9 ok\r\n"))
	if m := h.message(); m.Text != "caf� ok" {
		t.Fatalf("got %q", m.Text)
	}
}

func TestSlowWritesAssembled(t *testing.T) {
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.sendSlow(":Bot!b@h PRIVMSG #announce :slowly now")
	if m := h.message(); m.Text != "slowly now" {
		t.Fatalf("got %q", m.Text)
	}
}

func TestOverlongLineDroppedNotFatal(t *testing.T) {
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.send(":Bot!b@h PRIVMSG #announce :" + strings.Repeat("x", maxLineBytes))
	fc.send(":Bot!b@h PRIVMSG #announce :" + strings.Repeat("y", 200000))
	fc.send(":Bot!b@h PRIVMSG #announce :fine")
	if m := h.message(); m.Text != "fine" {
		t.Fatalf("got %d bytes", len(m.Text))
	}
	if h.cl.Dropped() != 2 {
		t.Fatalf("dropped %d", h.cl.Dropped())
	}
}

func TestGarbageLinesIgnored(t *testing.T) {
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.register("grab")
	for _, l := range []string{":", "@", "12 x", "::", " ", "\x00"} {
		fc.send(l)
	}
	fc.send(":Bot!b@h PRIVMSG #announce :still here")
	if m := h.message(); m.Text != "still here" {
		t.Fatalf("got %q", m.Text)
	}
}

func TestServerTextNeverBecomesCommand(t *testing.T) {
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expect("JOIN #announce")
	fc.send(":Bot!b@h PRIVMSG #announce :JOIN #evil")
	fc.send(":Bot!b@h PRIVMSG #announce :\x01PING 123\x01")
	fc.send(":Bot!b@h INVITE grab :#evil")
	fc.send(":Bot!b@h NOTICE grab :/msg x y")
	fc.send(":Bot!b@h 474 grab #evil :banned")
	fc.send("PING :end")
	for {
		l := fc.next()
		if l == "PONG :end" {
			break
		}
		if strings.Contains(l, "evil") {
			t.Fatalf("server text reached the wire: %q", l)
		}
	}
	h.message() // the PRIVMSG lines were delivered as text only
}

func TestNewClientRejectsInjection(t *testing.T) {
	dial := func(context.Context, string, string) (net.Conn, error) { return nil, nil }
	good := Config{Server: "irc.example:6697", Nick: "grab", Dial: dial}
	tests := []struct {
		name   string
		mutate func(*Config)
	}{
		{"nick crlf", func(c *Config) { c.Nick = "a\r\nQUIT" }},
		{"nick space", func(c *Config) { c.Nick = "a b" }},
		{"nick empty", func(c *Config) { c.Nick = "" }},
		{"nick nul", func(c *Config) { c.Nick = "a\x00" }},
		{"user space", func(c *Config) { c.User = "a b" }},
		{"real name lf", func(c *Config) { c.RealName = "x\nQUIT" }},
		{"server password cr", func(c *Config) { c.ServerPassword = "x\rQUIT" }},
		{"sasl account nul", func(c *Config) { c.SASL = SASL{"a\x00b", "p"} }},
		{"sasl password lf", func(c *Config) { c.SASL = SASL{"a", "p\n"} }},
		{"nickserv password crlf", func(c *Config) { c.NickServPassword = "p\r\nQUIT" }},
		{"channel crlf", func(c *Config) { c.Channels = []Channel{{Name: "#a\r\nQUIT"}} }},
		{"channel space", func(c *Config) { c.Channels = []Channel{{Name: "#a b"}} }},
		{"channel comma", func(c *Config) { c.Channels = []Channel{{Name: "#a,#b"}} }},
		{"channel no prefix", func(c *Config) { c.Channels = []Channel{{Name: "announce"}} }},
		{"channel empty", func(c *Config) { c.Channels = []Channel{{Name: ""}} }},
		{"key crlf", func(c *Config) { c.Channels = []Channel{{Name: "#a", Key: "k\r\nQUIT"}} }},
		{"key space", func(c *Config) { c.Channels = []Channel{{Name: "#a", Key: "k k"}} }},
		{"key comma", func(c *Config) { c.Channels = []Channel{{Name: "#a", Key: "k,x"}} }},
		{"invite crlf", func(c *Config) { c.Channels = []Channel{{Name: "#a", InviteCommand: "msg X :hi\r\nQUIT"}} }},
		{"invite no text", func(c *Config) { c.Channels = []Channel{{Name: "#a", InviteCommand: "msg X"}} }},
		{"no dial", func(c *Config) { c.Dial = nil }},
		{"no port", func(c *Config) { c.Server = "irc.example" }},
	}
	if _, err := NewClient(good); err != nil {
		t.Fatalf("good config refused: %v", err)
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := good
			tc.mutate(&cfg)
			if _, err := NewClient(cfg); err == nil {
				t.Fatal("want an error")
			}
		})
	}
}

func TestSendRateLimitSpacesLines(t *testing.T) {
	h := newHarness(t, func(c *Config) {
		c.Timing.SendBurst = 2
		c.Timing.SendInterval = 20 * time.Millisecond
		c.Channels = []Channel{{Name: "#a"}, {Name: "#b"}, {Name: "#c"}, {Name: "#d"}}
	}).start()
	fc := h.srv.accept()
	fc.register("grab")
	var stamps []time.Time
	for _, ch := range []string{"#a", "#b", "#c", "#d"} {
		fc.expect("JOIN " + ch)
		stamps = append(stamps, time.Now())
	}
	if stamps[3].Sub(stamps[1]) < 30*time.Millisecond {
		t.Fatalf("lines after the burst were not spaced: %v", stamps)
	}
}

func TestAbruptCloseReconnects(t *testing.T) {
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.register("grab")
	h.event(EventRegistered)
	fc.close()
	if e := h.event(EventDisconnected); e.Err == nil {
		t.Fatal("want a reason")
	}
	fc2 := h.srv.accept()
	fc2.register("grab")
	h.event(EventRegistered)
	fc2.expect("JOIN #announce")
}

func TestEventOrder(t *testing.T) {
	h := newHarness(t, nil).start()
	fc := h.srv.accept()
	fc.register("grab")
	fc.expect("JOIN #announce")
	fc.send(":grab!u@h JOIN #announce")
	var kinds []EventKind
	timeout := time.After(waitLimit)
	for len(kinds) < 4 {
		select {
		case e := <-h.events:
			kinds = append(kinds, e.Kind)
		case <-timeout:
			t.Fatal("events missing")
		}
	}
	if kinds[0] != EventConnected || kinds[1] != EventCaseMapping || kinds[2] != EventRegistered || kinds[3] != EventJoined {
		t.Fatalf("got %v", kinds)
	}
}

func testCert(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "localhost"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		DNSNames: []string{"localhost"}, IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pool
}

func tlsClient(t *testing.T, trusted bool) (*harness, *fakeConn) {
	t.Helper()
	cert, pool := testCert(t)
	h := newHarness(t, func(c *Config) { c.TLS = true })
	// Swap the plain listener for a TLS one on the same fake server.
	h.srv.ln.Close()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	tl := tls.NewListener(ln, &tls.Config{Certificates: []tls.Certificate{cert}})
	t.Cleanup(func() { tl.Close() })
	h.cl.cfg.Dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, network, ln.Addr().String())
	}
	h.cl.cfg.Server = "localhost:6697"
	if trusted {
		h.cl.cfg.tlsRoots = pool
	}
	accepted := make(chan *fakeConn, 4)
	go func() {
		for {
			c, err := tl.Accept()
			if err != nil {
				return
			}
			fc := &fakeConn{t: t, c: c, in: make(chan string, 512)}
			go func() {
				// A failed handshake surfaces here as a read error.
				fc.readLoop()
			}()
			accepted <- fc
		}
	}()
	h.start()
	select {
	case fc := <-accepted:
		t.Cleanup(fc.close)
		return h, fc
	case <-time.After(waitLimit):
		t.Fatal("no connection")
		return nil, nil
	}
}

func TestTLSVerifiesCertificate(t *testing.T) {
	h, fc := tlsClient(t, true)
	fc.register("grab")
	h.event(EventRegistered)
}

func TestTLSRefusesUntrustedCertificate(t *testing.T) {
	h, _ := tlsClient(t, false)
	e := h.event(EventDisconnected)
	if e.Err == nil || !strings.Contains(e.Err.Error(), "tls") {
		t.Fatalf("got %v", e.Err)
	}
}
