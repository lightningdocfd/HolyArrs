package accounts

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// The requests address gives the owner, admins and helpers fewer rights, so
// no key with their full rights comes from there; a plain member may do the
// same on both and keeps their keys on both.
func TestRequestsAddressKeys(t *testing.T) {
	f := gated(t, Options{})
	own := ownerOf(t, f)
	door := onRequests(t, f)
	helper := join(t, f, invite(t, f, own, `{"role":"member","perms":["ask","manage_library"]}`), "helper")
	admin := join(t, f, invite(t, f, own, `{"role":"admin"}`), "admin")
	mia := join(t, f, invite(t, f, own, `{}`), "mia")
	for name, p := range map[string]person{"owner": own, "admin": admin, "helper": helper} {
		k := newTestAPIKey(t, f, p, "main", "all")
		id := fmt.Sprintf("/api/v1/auth/keys/%d", k.ID)
		for _, c := range [][3]string{{"POST", "/api/v1/auth/keys", `{"label":"x","scopes":["all"]}`}, {"POST", "/api/v1/auth/keys", `{"label":"x","scopes":["read"]}`},
			{"GET", "/api/v1/auth/keys", ""}, {"DELETE", id, ""}, {"PUT", id, `{"mcp_groups":["see"]}`}} {
			if resp, out := p.do(t, door, c[0], c[1], c[2]); resp.StatusCode != 403 || !strings.Contains(out, "main HolyArrs address") {
				t.Errorf("%s %s %s: %d %s, want 403", name, c[0], c[1], resp.StatusCode, out)
			}
		}
		if n := len(listTestKeys(t, f, p, "/api/v1/auth/keys?mine=1")); n != 1 {
			t.Errorf("%s holds %d keys, want 1", name, n)
		}
	}
	k := newTestAPIKey(t, door, mia, "phone", "all")
	if n := len(listTestKeys(t, door, mia, "/api/v1/auth/keys")); n != 1 {
		t.Errorf("mia sees %d keys, want 1", n)
	}
	for _, at := range []*fixture{f, door} {
		if resp, _ := call(t, client(t), "GET", at.srv.URL+"/api/v1/users", "", map[string]string{APIKeyHeader: k.Key}); resp.StatusCode != 403 {
			t.Errorf("mia's key reads people: %d, want 403", resp.StatusCode)
		}
	}
	if resp, out := mia.do(t, door, "DELETE", fmt.Sprintf("/api/v1/auth/keys/%d", k.ID), ""); resp.StatusCode != 204 {
		t.Errorf("mia revokes: %d %s", resp.StatusCode, out)
	}
}

// A plugin link outlives the key that made it, so a leaked key makes
// none, whoever's it is.
func TestKeyMakesNoPluginLink(t *testing.T) {
	f := gated(t, Options{})
	own := ownerOf(t, f)
	mia := join(t, f, invite(t, f, own, `{}`), "mia")
	k := newTestAPIKey(t, f, mia, "phone", "all")
	add := func(key string) (int, string) {
		resp, out := call(t, client(t), "POST", f.srv.URL+"/api/v1/my/plugin-links", `{"code":"0000-0000"}`, map[string]string{APIKeyHeader: key})
		return resp.StatusCode, out
	}
	for _, key := range []string{k.Key, newTestAPIKey(t, f, own, "script", "write").Key, newTestAPIKey(t, f, own, "full", "all").Key} {
		if code, out := add(key); code != 403 || !strings.Contains(out, "sign in to link") {
			t.Errorf("a key links a plugin: %d %s, want 403", code, out)
		}
	}
}

// A password change ends every key, so a request whose body arrives after it
// stores none, from a browser or from an admin's own key.
func TestKeyHeldOpenOverPasswordChange(t *testing.T) {
	f := gated(t, Options{})
	own := ownerOf(t, f)
	mia := join(t, f, invite(t, f, own, `{}`), "mia")
	boss := join(t, f, invite(t, f, own, `{"role":"admin"}`), "boss")
	script := newTestAPIKey(t, f, boss, "script", "all")
	for _, c := range []struct {
		name string
		cl   *http.Client
		head [2]string
	}{{"mia", mia.c, [2]string{CSRFHeader, mia.csrf}}, {"boss", client(t), [2]string{APIKeyHeader, script.Key}}} {
		id := userID(t, f, c.name)
		body, send := io.Pipe()
		req, err := http.NewRequest("POST", f.srv.URL+"/api/v1/auth/keys", body)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set(c.head[0], c.head[1])
		got := make(chan int, 1)
		go func() {
			resp, err := c.cl.Do(req)
			if err != nil {
				got <- 0
				return
			}
			_ = resp.Body.Close()
			got <- resp.StatusCode
		}()
		if _, err := send.Write([]byte(`{"label":`)); err != nil {
			t.Fatal(err)
		}
		time.Sleep(300 * time.Millisecond) // past the sign-in check, waiting for the rest
		if resp, out := own.do(t, f, "POST", fmt.Sprintf("/api/v1/users/%d/password", id), `{"password":"another long test passphrase"}`); resp.StatusCode != 204 {
			t.Fatalf("set password: %d %s", resp.StatusCode, out)
		}
		_, _ = send.Write([]byte(`"late"}`))
		_ = send.Close()
		if code := <-got; code != 401 {
			t.Errorf("%s: late key %d, want 401", c.name, code)
		}
		if n, err := countKeys(t.Context(), f.s.Read(), id); err != nil || n != 0 {
			t.Errorf("%s holds %d keys (%v), want none", c.name, n, err)
		}
	}
}
