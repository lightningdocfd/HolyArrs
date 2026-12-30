package accounts

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"
)

// The email comes from the ID token, or from userinfo when the token has
// none. The scope and the extra question are the owner's choice.
func TestOIDCEmailFromTokenOrUserInfo(t *testing.T) {
	for _, tc := range []struct {
		name            string
		ask             bool
		token           string
		verified        any
		info            map[string]any
		noName          bool // makes HolyArrs ask userinfo anyway
		want            string
		wantAskedInfoOf int
	}{
		{name: "sent without asking", token: "ana@example.test", want: "ana@example.test"},
		{name: "verified", token: "ana@example.test", verified: true, want: "ana@example.test"},
		{name: "not verified", token: "ana@example.test", verified: false},
		{name: "not verified, as text", token: "ana@example.test", verified: "False"},
		{name: "verified, as text", token: "ana@example.test", verified: "True", want: "ana@example.test"},
		{name: "not verified, as a number", token: "ana@example.test", verified: 0},
		{name: "a flag nobody knows", token: "ana@example.test", verified: "no"},
		{name: "a blank one in the token is none", ask: true, token: " ", info: map[string]any{"email": "ana@example.test"}, want: "ana@example.test", wantAskedInfoOf: 1},
		{name: "userinfo isn't asked for it", info: map[string]any{"email": "ana@example.test"}},
		{name: "userinfo was asked for a name", noName: true, info: map[string]any{"name": "Ana", "email": "ana@example.test"}, want: "ana@example.test", wantAskedInfoOf: 1},
		{name: "the switch asks userinfo", ask: true, info: map[string]any{"email": "ana@example.test"}, want: "ana@example.test", wantAskedInfoOf: 1},
		{name: "the switch, in the token already", ask: true, token: "ana@example.test", want: "ana@example.test"},
		{name: "not verified in userinfo", ask: true, info: map[string]any{"email": "ana@example.test", "email_verified": false}, wantAskedInfoOf: 1},
		{name: "userinfo doesn't overrule the token", noName: true, token: "ana@example.test", verified: false, info: map[string]any{"name": "Ana", "email": "ana@example.test"}, wantAskedInfoOf: 1},
		{name: "none anywhere", ask: true, wantAskedInfoOf: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeOIDC(t)
			f.email, f.verified, f.infoSub, f.infoClaims = tc.token, tc.verified, "subject-1", tc.info
			if tc.noName {
				f.name = pointer("")
			}
			opt := f.options()
			opt.AskEmail = tc.ask
			r, err := newOIDCRuntime(opt)
			if err != nil {
				t.Fatal(err)
			}
			defer r.close()
			if slices.Contains(oidcScopes(opt), "email") != tc.ask {
				t.Errorf("scopes %v", oidcScopes(opt))
			}
			claims, err := b4Exchange(t, f, r, "c1")
			if err != nil || claims.email != tc.want || f.infoAsked != tc.wantAskedInfoOf {
				t.Errorf("email %q, want %q; userinfo asked %d times (%v)", claims.email, tc.want, f.infoAsked, err)
			}
		})
	}
}

// With groups the owner's other scopes stay.
func TestOIDCScopesForGroupsAndEmail(t *testing.T) {
	got := oidcScopes(OIDCOptions{AskEmail: true, GroupsClaim: "groups", GroupRoles: map[string]string{"staff": "admin"}})
	if !slices.Equal(got, []string{"openid", "profile", "groups", "email"}) {
		t.Errorf("%v", got)
	}
}

// The email isn't worth a long wait: a userinfo that hangs costs a moment,
// and the sign-in goes on without it.
func TestOIDCEmailDoesNotWaitForUserInfo(t *testing.T) {
	f := newFakeOIDC(t)
	f.infoHangs = true
	opt := f.options()
	opt.AskEmail = true
	r, err := newOIDCRuntime(opt)
	if err != nil {
		t.Fatal(err)
	}
	defer r.close()
	start := time.Now()
	claims, err := b4Exchange(t, f, r, "c1")
	if took := time.Since(start); err != nil || claims.subject != "subject-1" || claims.email != "" || took > ssoEmailWait+2*time.Second {
		t.Errorf("%+v after %s: %v", claims, took, err)
	}
}

// Signing in and linking hand the email on for the right person. It never
// finds an account, and neither a failure to keep it nor a wait stops anybody.
func TestOIDCEmailIsHandedOn(t *testing.T) {
	provider := newFakeOIDC(t)
	provider.email = "ana@example.test"
	opt := provider.options()
	opt.AllowJoin = true
	var got []int64
	f := gated(t, Options{SSO: SSOOptions{OIDC: &opt}, Emails: Emails{Fill: func(ctx context.Context, id int64, email string) error {
		if end, ok := ctx.Deadline(); !ok || time.Until(end) > ssoEmailWait {
			t.Error("an email is saved however late")
		}
		if email != "ana@example.test" {
			t.Errorf("email %q", email)
		}
		got = append(got, id)
		return errors.New("the database is busy")
	}}})
	owner := client(t)
	csrf := setupOwner(t, f, owner)
	come := func(c *http.Client, start, finish, csrf, subject string) int {
		t.Helper()
		authURL, _ := startOIDC(t, f, c, start, csrf)
		u, _ := url.Parse(authURL)
		provider.mu.Lock()
		provider.nonce, provider.subject = u.Query().Get("nonce"), subject
		provider.mu.Unlock()
		oidcCall(t, c, http.MethodGet, f.srv.URL+"/api/v1/auth/oidc/callback?state="+url.QueryEscape(u.Query().Get("state"))+"&code=accepted", "127.0.0.1:18745", "", nil)
		h := map[string]string{}
		if csrf != "" {
			h[CSRFHeader] = csrf
		}
		resp, _ := call(t, c, http.MethodPost, f.srv.URL+finish, "", h)
		return resp.StatusCode
	}
	if code := come(owner, "/api/v1/auth/oidc/link", "/api/v1/auth/oidc/link-finish", csrf, "subject-owner"); code != 200 {
		t.Fatalf("link: %d", code)
	}
	for range 2 {
		if code := come(client(t), "/api/v1/auth/oidc/start", "/api/v1/auth/oidc/finish", "", "subject-ana"); code != 200 {
			t.Fatalf("sign in: %d", code)
		}
	}
	var ownerID, ana int64
	_ = f.s.Read().QueryRow("SELECT user_id FROM sso_links WHERE subject = 'subject-owner'").Scan(&ownerID)
	_ = f.s.Read().QueryRow("SELECT user_id FROM sso_links WHERE subject = 'subject-ana'").Scan(&ana)
	if ana == ownerID || !slices.Equal(got, []int64{ownerID, ana, ana}) {
		t.Errorf("handed on for %v; the owner is %d, the new person %d", got, ownerID, ana)
	}
}
