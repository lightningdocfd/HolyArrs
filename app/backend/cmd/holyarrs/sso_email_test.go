package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// Through the app as it starts: the email a provider sends is the one a new
// person finds in My account.
func TestSingleSignOnFillsInMyEmail(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var nonce, issuer string
	person := map[string]any{"sub": "s1", "name": "Ana", "email": "ana@example.test"}
	say := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		say(w, map[string]any{"issuer": issuer, "authorization_endpoint": issuer + "/auth", "token_endpoint": issuer + "/token", "jwks_uri": issuer + "/keys",
			"id_token_signing_alg_values_supported": []string{"RS256"}})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, _ *http.Request) {
		say(w, jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "k", Algorithm: "RS256", Use: "sig"}}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, _ *http.Request) {
		signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: key, KeyID: "k"}}, nil)
		if err != nil {
			t.Error(err)
			return
		}
		raw, err := jwt.Signed(signer).Claims(person).Claims(map[string]any{"iss": issuer, "aud": "holyarrs", "nonce": nonce,
			"iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix()}).Serialize()
		if err != nil {
			t.Error(err)
		}
		say(w, map[string]any{"access_token": "a", "token_type": "Bearer", "id_token": raw})
	})
	provider := httptest.NewServer(mux)
	t.Cleanup(provider.Close)
	issuer = provider.URL
	const at = "127.0.0.1:18745"
	for k, v := range map[string]string{"ENABLED": "true", "ISSUER": issuer, "CLIENT_ID": "holyarrs", "REDIRECT_URL": "http://" + at + "/api/v1/auth/oidc/callback",
		"ALLOW_JOIN": "true", "ALLOW_LOOPBACK_HTTP": "true"} {
		t.Setenv("HOLYARRS_OIDC_"+k, v)
	}

	st, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	vault, err := secrets.Open(context.Background(), st, make([]byte, secrets.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	au, _, err := startAuth(context.Background(), st, vault, config{}, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(au.Close)
	a := buildHandlers(services{Store: st, Queue: jobs.New(st, jobs.Options{Workers: 1}), Metadata: metadata.Lab(), Version: "test", Auth: au, Secrets: vault, Live: webserver.NewLiveHub(webserver.LiveOptions{})})
	srv := httptest.NewServer(routes(a, config{}))
	t.Cleanup(srv.Close)

	browser := func() func(method, path, body string) []byte {
		jar, _ := cookiejar.New(nil)
		c := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		return func(method, path, body string) []byte {
			t.Helper()
			req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
			req.Host = at // as a browser at the redirect URL
			resp, err := c.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			var b json.RawMessage
			_ = json.NewDecoder(resp.Body).Decode(&b)
			if resp.StatusCode >= 400 {
				t.Fatalf("%s %s: %d %s", method, path, resp.StatusCode, b)
			}
			return b
		}
	}
	browser()("POST", "/api/v1/auth/setup", `{"name":"luis","password":"a long test passphrase"}`)
	signIn := func() string {
		t.Helper()
		who := browser()
		var start struct {
			AuthURL string `json:"auth_url"`
		}
		decodeJSON(t, who("POST", "/api/v1/auth/oidc/start", ""), &start)
		u, err := url.Parse(start.AuthURL)
		if err != nil {
			t.Fatal(err)
		}
		nonce = u.Query().Get("nonce")
		who("GET", "/api/v1/auth/oidc/callback?code=ok&state="+url.QueryEscape(u.Query().Get("state")), "")
		who("POST", "/api/v1/auth/oidc/finish", "")
		var mine struct{ Email string }
		decodeJSON(t, who("GET", "/api/v1/my/alerts", ""), &mine)
		return mine.Email
	}
	if got := signIn(); got != "ana@example.test" {
		t.Errorf("My account has %q", got)
	}
	// One the provider doesn't stand by is not kept.
	person = map[string]any{"sub": "s2", "name": "Bo", "email": "bo@example.test", "email_verified": false}
	if got := signIn(); got != "" {
		t.Errorf("an unverified email was kept: %q", got)
	}
}
