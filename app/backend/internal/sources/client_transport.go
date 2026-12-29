package sources

import (
	"context"
	"crypto/tls"
	"encoding/xml"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"regexp"
	"strings"
	"sync/atomic"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
)

// Transport is the checked way out for fetching a Source's release files: it
// uses the Source's proxy and asks its network rule about every address.
func Transport(cfg Config) http.RoundTripper {
	if id, ok := pluginSource(cfg.URL); ok {
		return pluginTransport(id)
	}
	if cfg.AllowAddr == nil {
		cfg.AllowAddr = outbound.PublicOnly
		if cfg.AllowLocal {
			cfg.AllowAddr = outbound.NotMetadata
		}
	}
	return agentTransport{transport(cfg)}
}

// UserAgent is sent on every Source request that has none; main sets the version.
var UserAgent = "HolyArrs/dev"

// agentTransport adds the HolyArrs User-Agent, since sites behind Cloudflare
// often block Go's default one.
type agentTransport struct{ next http.RoundTripper }

func (t agentTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Header.Get("User-Agent") == "" {
		req = req.Clone(req.Context())
		req.Header.Set("User-Agent", UserAgent)
	}
	return t.next.RoundTrip(req)
}

// transport dials through the network policy. With a proxy, the policy checks
// the proxy's address and the Source's name is looked up and checked here. The
// proxy only gets the checked address, so it cannot resolve the name to
// something else.
func transport(cfg Config) *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = nil
	if cfg.Proxy == nil {
		t.DialContext = outbound.PolicyDialer(cfg.AllowAddr).DialContext
		return t
	}
	allow := outbound.PublicOnly
	if cfg.ProxyAllowLocal {
		allow = outbound.NotMetadata
	}
	d := outbound.DirectDialer(allow)
	p := *cfg.Proxy
	// Only the Source's own host and port may be on the local network; a
	// Release link or redirect to another one is checked as public only.
	own := ""
	if u, err := url.Parse(cfg.URL); err == nil && u.Hostname() != "" {
		port := u.Port()
		if port == "" {
			port = map[string]string{"http": "80", "https": "443"}[strings.ToLower(u.Scheme)]
		}
		own = net.JoinHostPort(strings.TrimSuffix(outbound.LowerASCII(u.Hostname()), "."), port)
	}
	target := func(ctx context.Context, addr string) (string, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return "", err
		}
		check := cfg
		if !strings.EqualFold(net.JoinHostPort(strings.TrimSuffix(host, "."), port), own) {
			check.AllowAddr = outbound.PublicOnly
		}
		ip, err := checkName(ctx, check, host)
		if err != nil || ip == nil {
			return addr, err
		}
		return net.JoinHostPort(ip.String(), port), nil
	}
	switch {
	case p.Scheme == "socks5":
		t.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			to, err := target(ctx, addr)
			if err != nil {
				return nil, err
			}
			conn, err := d.DialContext(ctx, "tcp", p.Host)
			if err != nil {
				return nil, err
			}
			pass, _ := p.User.Password()
			if err := outbound.SOCKS5Connect(ctx, conn, to, p.User.Username(), pass); err != nil {
				conn.Close()
				return nil, err
			}
			return conn, nil
		}
	default:
		t.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			to, err := target(ctx, addr)
			if err != nil {
				return nil, err
			}
			return httpConnect(ctx, d, &p, to)
		}
	}
	return t
}

// checkName looks host up here and asks the policy about every answer. A name
// we cannot look up is refused, because the proxy might know it but we could
// not check where it leads.
func checkName(ctx context.Context, cfg Config, host string) (net.IP, error) {
	var ips []net.IP
	if ip := net.ParseIP(host); ip != nil {
		ips = []net.IP{ip}
	} else {
		look := cfg.resolve
		if look == nil {
			look = func(ctx context.Context, host string) ([]net.IP, error) {
				as, err := net.DefaultResolver.LookupIPAddr(ctx, host)
				out := make([]net.IP, 0, len(as))
				for _, a := range as {
					out = append(out, a.IP)
				}
				return out, err
			}
		}
		got, err := look(ctx, host)
		if err != nil || len(got) == 0 {
			return nil, fmt.Errorf("%w: the Source name could not be looked up here, so its address cannot be checked", outbound.ErrAddressRefused)
		}
		ips = got
	}
	for _, ip := range ips {
		if outbound.MetadataIP(ip) {
			return nil, outbound.ErrMetadataRefused
		}
		if !cfg.AllowAddr(ip) {
			return nil, fmt.Errorf("%w: the Source address is on the local network, which this Source may not reach", outbound.ErrAddressRefused)
		}
	}
	return ips[0], nil
}

// httpConnect opens a tunnel to addr through an http or https proxy.
func httpConnect(ctx context.Context, d *net.Dialer, p *url.URL, addr string) (net.Conn, error) {
	conn, err := d.DialContext(ctx, "tcp", p.Host)
	if err != nil {
		return nil, err
	}
	if p.Scheme == "https" {
		tc := tls.Client(conn, &tls.Config{ServerName: p.Hostname(), MinVersion: tls.VersionTLS12})
		if err := tc.HandshakeContext(ctx); err != nil {
			conn.Close()
			return nil, err
		}
		conn = tc
	}
	pass, _ := p.User.Password()
	tc, err := outbound.HTTPConnect(ctx, conn, addr, p.User.Username(), pass)
	if err != nil {
		conn.Close()
		return nil, err
	}
	return tc, nil
}

// errOverTLS marks a failed call that did connect over TLS.
var errOverTLS = errors.New("connected over https")

// send is sendOnce, and marks a failure after a TLS connection: whatever went
// wrong then, the address does speak https.
func (c *Client) send(ctx context.Context, method, raw string, payload []byte, head http.Header) ([]byte, error) {
	var secure atomic.Bool
	body, err := c.sendOnce(httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{GotConn: func(i httptrace.GotConnInfo) {
		if _, ok := i.Conn.(*tls.Conn); ok {
			secure.Store(true)
		}
	}}), method, raw, payload, head)
	if se := (*Error)(nil); secure.Load() && errors.As(err, &se) {
		se.cause = errors.Join(se.cause, errOverTLS)
	}
	return body, err
}

var (
	errRedirectAway = errors.New("the Source redirected to another host or scheme; refused")
	errRedirectLoop = errors.New("too many redirects")
)

// sameHostRedirect follows a redirect only to the same host, so the key in
// the query never goes to another server.
func sameHostRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 5 {
		return errRedirectLoop
	}
	if req.URL.Host != via[0].URL.Host || req.URL.Scheme != via[0].URL.Scheme {
		return errRedirectAway
	}
	return nil
}

var (
	keyWords    = regexp.MustCompile(`(?i)\b(api[ _-]?key|passkey|credentials)\b`)
	refuseWords = regexp.MustCompile(`(?i)\b(invalid|wrong|incorrect|missing|unknown|bad|expired|not (valid|found|recogni[sz]ed))\b`)
)

// saysKeyRefused reads the words of an error that came without a code.
func saysKeyRefused(s string) bool { return keyWords.MatchString(s) && refuseWords.MatchString(s) }

// feedError reads a Newznab error answer, an error root with a code and a
// description.
func feedError(body []byte) error {
	var e struct {
		XMLName     xml.Name
		Code        int    `xml:"code,attr"`
		Description string `xml:"description,attr"`
	}
	if outbound.UnmarshalNamesXML(body, &e) != nil || e.XMLName.Local != "error" {
		return nil
	}
	kind := KindBroken
	switch {
	case e.Code >= 100 && e.Code < 200, e.Code == 0 && saysKeyRefused(e.Description):
		kind = KindLoginRefused
	case e.Code == 429 || e.Code == 500 || e.Code == 501:
		kind = KindRateLimited
	case e.Code >= 900:
		kind = KindDown
	}
	return &Error{Kind: kind, Msg: fmt.Sprintf("code %d: %s", e.Code, e.Description), RetryAfter: Backoff(1)}
}
