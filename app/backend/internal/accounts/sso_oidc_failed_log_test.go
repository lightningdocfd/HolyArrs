package accounts

// A sign-in that came back from the provider and still failed: the log says
// why, and holds no code, secret or token.

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestOIDCFailedCallbackLogsWhy(t *testing.T) {
	const code = "code-must-not-be-logged"
	tests := []struct {
		name  string
		query string // after state=
		setup func(p *fakeOIDC, o *oidcRuntime)
		want  []string
	}{
		{"provider error", "&error=invalid_scope&error_description=Invalid+scopes%3A+openid+profile+groups", nil,
			[]string{`"invalid_scope"`, `"Invalid scopes: openid profile groups"`, "groups", `email when "Ask for the email too" is on`}},
		{"forged lines", "&error=a%0Aauth:+forged&error_description=" + strings.Repeat("x", 5000), nil, []string{`"a\nauth: forged"`}},
		{"provider echoes state", "&error=invalid_request&error_description=bad+state+STATE", nil, []string{`"invalid_request"`}},
		{"no code", "", nil, []string{"no code"}},
		{"client secret", "&code=" + code, func(p *fakeOIDC, _ *oidcRuntime) { p.tokenErr = "invalid_client" },
			[]string{"token endpoint", `"invalid_client"`, "client id or secret"}},
		{"code refused", "&code=" + code, func(p *fakeOIDC, _ *oidcRuntime) { p.tokenErr = "invalid_grant" },
			[]string{"token endpoint", `"invalid_grant"`}},
		{"issuer", "&code=" + code, func(p *fakeOIDC, _ *oidcRuntime) { p.iss = "https://other.example" },
			[]string{"ID token", "https://other.example"}},
		{"audience", "&code=" + code, func(p *fakeOIDC, _ *oidcRuntime) { p.aud = []string{"someone-else"} },
			[]string{"ID token", "audience", "someone-else"}},
		{"clock", "&code=" + code, func(p *fakeOIDC, _ *oidcRuntime) { p.expiry = time.Now().Add(-time.Hour) },
			[]string{"ID token", "expired", "clock"}},
		{"nonce", "&code=" + code, func(p *fakeOIDC, _ *oidcRuntime) { p.nonce = "another" }, []string{"nonce"}},
		{"too many waiting", "&code=" + code, func(_ *fakeOIDC, o *oidcRuntime) {
			o.mu.Lock()
			defer o.mu.Unlock()
			var ip string
			for _, tx := range o.flows {
				ip = tx.ip
			}
			for i := range oidcMaxPerIP {
				o.results[strconv.Itoa(i)] = oidcResult{ip: ip, expires: time.Now().Add(time.Minute)}
			}
		}, []string{"too many sign-ins"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			provider := newFakeOIDC(t)
			f := gated(t, Options{SSO: SSOOptions{OIDC: pointer(provider.options())}})
			c := client(t)
			authURL, cookie := startOIDC(t, f, c, "/api/v1/auth/oidc/start", "")
			u, _ := url.Parse(authURL)
			state := u.Query().Get("state")
			o := f.a.ssoNow().oidc
			o.mu.Lock()
			tx := o.flows[state]
			o.mu.Unlock()
			provider.mu.Lock()
			provider.nonce = tx.nonce
			if tc.setup != nil {
				tc.setup(provider, o)
			}
			provider.mu.Unlock()
			buf := captureOIDCLog(t)
			resp, _ := oidcCall(t, c, http.MethodGet, f.srv.URL+"/api/v1/auth/oidc/callback?state="+url.QueryEscape(state)+strings.ReplaceAll(tc.query, "STATE", url.QueryEscape(state)), "127.0.0.1:18745", "", nil)
			if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login?sso=failed" {
				t.Fatalf("%d %q", resp.StatusCode, resp.Header.Get("Location"))
			}
			out := buf.String()
			if strings.Count(out, "\n") != 1 || !strings.HasPrefix(out[strings.Index(out, "auth:"):], "auth: single sign-on: sign-in failed: ") || len(out) > 800 {
				t.Fatalf("want one short line, got %q", out)
			}
			for _, want := range tc.want {
				if !strings.Contains(out, want) {
					t.Errorf("log lacks %q: %q", want, out)
				}
			}
			for _, secret := range []string{code, "<test-secret>", "<discarded>", "eyJ", state, cookie, tx.nonce, tx.pkce} {
				if strings.Contains(out, secret) {
					t.Errorf("log holds %q: %q", secret, out)
				}
			}
		})
	}
}

// A provider that echoes what it was sent must not put it in the log.
func TestOIDCFailureTextHidesSecrets(t *testing.T) {
	got := oidcProviderText("bad code abc123abc for secret s3cr3t-s3cr3t, test", "abc123abc", "", "s3cr3t-s3cr3t", "test")
	if got != `"bad code *** for secret ***, test"` {
		t.Fatalf("got %s", got)
	}
}
