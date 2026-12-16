package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
)

// ircApp starts the whole app and signs in its owner.
func ircApp(t *testing.T) (base string, owner *signedIn) {
	t.Helper()
	_, addr := startApp(t, config{}, runOpts{})
	jar, _ := cookiejar.New(nil)
	owner = &signedIn{t: t, base: "http://" + addr, c: &http.Client{Jar: jar, Timeout: 60 * time.Second}}
	var setup struct {
		CSRF string `json:"csrf"`
	}
	decodeJSON(t, owner.call("POST", "/api/v1/auth/setup", `{"name":"luis","password":"a long test passphrase"}`, 201), &setup)
	owner.csrf = setup.CSRF
	return owner.base, owner
}

// With irc_announce off the IRC paths do not exist, whoever asks.
func TestIRCRoutesAreGoneWhileHeldBack(t *testing.T) {
	t.Setenv("HOLYARRS_FLAGS", "")
	_, owner := ircApp(t)
	owner.call("GET", "/api/v1/irc/networks", "", 404)
	owner.call("POST", "/api/v1/irc/networks", `{"name":"Net","server":"irc.example.org","nick":"holy"}`, 405) // the app's catch-all page takes GET only
	owner.call("GET", "/api/v1/irc/networks/1/status", "", 404)
}

// With the switch on, the owner manages networks; a member is refused; a
// read key reads but cannot change anything.
func TestIRCRoutesPermissionsAndKeys(t *testing.T) {
	t.Setenv("HOLYARRS_FLAGS", "irc_announce")
	base, owner := ircApp(t)
	// Off, so the test never dials out.
	b := owner.call("POST", "/api/v1/irc/networks", `{"name":"Net","server":"irc.example.org","nick":"holy","enabled":false,"server_password":"srvpw-secret"}`, 201)
	if strings.Contains(string(b), "srvpw-secret") {
		t.Fatalf("the password came back: %s", b)
	}
	var n struct {
		ID int64 `json:"id"`
	}
	decodeJSON(t, b, &n)
	status := "/api/v1/irc/networks/1/status"
	var st struct {
		State   string `json:"state"`
		Running bool   `json:"running"`
	}
	decodeJSON(t, owner.call("GET", status, "", 200), &st)
	if st.State != "idle" || st.Running {
		t.Fatalf("status %+v", st)
	}
	owner.call("POST", "/api/v1/irc/networks/1/restart", "", 409) // a network that is off is not restarted

	plain := &http.Client{}
	keyCall := func(key, method, path, body string) int {
		req, _ := http.NewRequest(method, base+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(accounts.APIKeyHeader, key)
		resp, err := plain.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		_, _ = io.Copy(io.Discard, resp.Body)
		return resp.StatusCode
	}
	var k struct {
		Key string `json:"key"`
	}
	decodeJSON(t, owner.call("POST", "/api/v1/auth/keys", `{"label":"r","scopes":["read"]}`, 201), &k)
	if got := keyCall(k.Key, "GET", "/api/v1/irc/networks", ""); got != 200 {
		t.Fatalf("read key on the list: %d", got)
	}
	if got := keyCall(k.Key, "GET", status, ""); got != 200 {
		t.Fatalf("read key on the status: %d", got)
	}
	for _, c := range []struct{ method, path, body string }{
		{"POST", "/api/v1/irc/networks", `{"name":"X","server":"irc.example.org","nick":"holy"}`},
		{"PUT", "/api/v1/irc/networks/1", `{"nick":"x"}`},
		{"DELETE", "/api/v1/irc/networks/1", ""},
		{"POST", "/api/v1/irc/networks/1/restart", ""},
	} {
		if got := keyCall(k.Key, c.method, c.path, c.body); got != 403 {
			t.Errorf("read key %s %s: %d, want 403", c.method, c.path, got)
		}
	}

	// A member (not an admin) is refused every IRC route.
	var inv struct {
		Path string `json:"path"`
	}
	decodeJSON(t, owner.call("POST", "/api/v1/users/invites", `{}`, 201), &inv)
	mjar, _ := cookiejar.New(nil)
	member := &signedIn{t: t, base: base, c: &http.Client{Jar: mjar, Timeout: 60 * time.Second}}
	var join struct {
		CSRF string `json:"csrf"`
	}
	decodeJSON(t, member.call("POST", "/api/v1/auth/invites/"+strings.TrimPrefix(inv.Path, "/invite/"), `{"name":"ana","password":"a long test passphrase"}`, 201), &join)
	member.csrf = join.CSRF
	member.call("GET", "/api/v1/irc/networks", "", 403)
	member.call("GET", status, "", 403)
	member.call("POST", "/api/v1/irc/networks", `{"name":"Y","server":"irc.example.org","nick":"holy"}`, 403)
	member.call("DELETE", "/api/v1/irc/networks/1", "", 403)

	// The owner still removes it, and the list is empty.
	owner.call("DELETE", "/api/v1/irc/networks/1", "", 204)
	var list struct {
		Networks []json.RawMessage `json:"networks"`
	}
	decodeJSON(t, owner.call("GET", "/api/v1/irc/networks", "", 200), &list)
	if len(list.Networks) != 0 {
		t.Fatalf("list %v", list)
	}
}
