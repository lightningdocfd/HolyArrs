package sources

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/doctor"
)

// A Source reached over https speaks https, whatever it said: the person
// reads what went wrong, never "It speaks http, not https". A TLS port
// can answer plain http too, which the second look took for an http port.
func TestAnswerOverHTTPSIsNeverAnHTTPMixUp(t *testing.T) {
	botPage := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cf-Mitigated", "challenge")
		w.WriteHeader(http.StatusForbidden)
	}
	oldCheck := BotCheck
	t.Cleanup(func() { BotCheck = oldCheck })
	BotCheck = nil
	words := func(t *testing.T, answer http.HandlerFunc, http2 bool) string {
		srv := httptest.NewUnstartedServer(answer)
		srv.EnableHTTP2 = http2
		srv.StartTLS()
		defer srv.Close()
		c := New(Config{Site: "limetorrents", Format: "site", URL: srv.URL, AllowLocal: true})
		c.http.Transport = srv.Client().Transport
		_, err := c.Search(context.Background(), Query{TV: true, Title: "Yellowstone"})
		if err == nil {
			t.Fatal("want an error")
		}
		return ExplainVia(srv.URL, err, (&net.Dialer{}).DialContext)
	}
	for _, tc := range []struct {
		name   string
		answer http.HandlerFunc
		want   string
	}{
		{"an empty page", func(http.ResponseWriter, *http.Request) {},
			"The Source answered, but not with a feed HolyArrs can read (LimeTorrents answered with something that is not its result list)."},
		{"a web page", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "<html><p>parked") },
			"The Source answered, but not with a feed HolyArrs can read (LimeTorrents answered with something that is not its result list)."},
		{"a site that moved", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://moved.example.org/", http.StatusMovedPermanently)
		}, "HolyArrs could not reach the Source (the Source redirected to another host or scheme; refused)."},
		{"a site that is down", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) },
			"HolyArrs could not reach the Source (503 Service Unavailable)."},
		{"an answer cut short", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "99")
			_, _ = io.WriteString(w, "<rss>")
		},
			"HolyArrs could not reach the Source (reading the answer failed)."},
		{"a connection dropped with no answer", func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) },
			"HolyArrs could not reach the Source (EOF)."},
		{"a redirect in circles", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, r.URL.Path, http.StatusFound) },
			"HolyArrs could not reach the Source (too many redirects)."},
		{"a feed that is switched off", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, `<error code="910" description="API disabled"/>`)
		}, "HolyArrs could not reach the Source (code 910: API disabled)."},
		{"a bot check", botPage, blockText[BlockBotCheck]},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := words(t, tc.answer, false); got != tc.want {
				t.Errorf("got %q\nwant %q", got, tc.want)
			}
		})
	}
	t.Run("over HTTP/2", func(t *testing.T) {
		seen := 0
		got := words(t, func(w http.ResponseWriter, r *http.Request) {
			seen = r.ProtoMajor
			w.WriteHeader(http.StatusServiceUnavailable)
		}, true)
		if want := "HolyArrs could not reach the Source (503 Service Unavailable)."; got != want || seen != 2 {
			t.Errorf("got %q over HTTP/%d\nwant %q over HTTP/2", got, seen, want)
		}
	})
	t.Run("a bot check passed to a site that is down", func(t *testing.T) {
		BotCheck = func() *BotCheckSolver {
			return &BotCheckSolver{Solve: func(context.Context, BotCheckAsk) (BotCheckAnswer, error) {
				return BotCheckAnswer{Status: http.StatusBadGateway}, nil
			}}
		}
		want := "HolyArrs could not reach the Source (502 Bad Gateway (through the bot-check plugin))."
		if got := words(t, botPage, false); got != want {
			t.Errorf("got %q\nwant %q", got, want)
		}
	})
}

// Where the address may still be wrong, the second look stays: a plain port
// behind https://, and an https port behind http:// that turned the call down.
func TestSchemeMixUpsAreStillFound(t *testing.T) {
	plain := httptest.NewServer(http.NotFoundHandler())
	defer plain.Close()
	secure := httptest.NewTLSServer(http.NotFoundHandler())
	defer secure.Close()
	dial := (&net.Dialer{}).DialContext
	if got := CauseAt(&Error{Kind: KindDown, Msg: "EOF"}, "https"+strings.TrimPrefix(plain.URL, "http"), dial); got != doctor.UseHTTP {
		t.Errorf("https on a plain port: %q", got)
	}
	if got := CauseAt(&Error{Kind: KindBroken, Msg: "400 Bad Request"}, "http"+strings.TrimPrefix(secure.URL, "https"), dial); got != doctor.UseHTTPS {
		t.Errorf("http on an https port: %q", got)
	}
}
