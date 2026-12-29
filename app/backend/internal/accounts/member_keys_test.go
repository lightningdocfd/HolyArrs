package accounts

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

type testAPIKey struct {
	ID  int64  `json:"id"`
	Key string `json:"key"`
}

func newTestAPIKey(t *testing.T, f *fixture, p person, label string, scopes ...string) testAPIKey {
	t.Helper()
	body, err := json.Marshal(map[string]any{"label": label, "scopes": scopes})
	if err != nil {
		t.Fatal(err)
	}
	resp, out := p.do(t, f, "POST", "/api/v1/auth/keys", string(body))
	if resp.StatusCode != 201 {
		t.Fatalf("%s: %d %s", label, resp.StatusCode, out)
	}
	var m testAPIKey
	jsonOf(t, out, &m)
	return m
}

func listTestKeys(t *testing.T, f *fixture, p person, path string) []KeyView {
	t.Helper()
	resp, out := p.do(t, f, "GET", path, "")
	if resp.StatusCode != 200 {
		t.Fatalf("%s: %d %s", path, resp.StatusCode, out)
	}
	var v struct {
		Keys []KeyView `json:"keys"`
	}
	jsonOf(t, out, &v)
	return v.Keys
}

// route: GET /api/v1/auth/keys
// route: POST /api/v1/auth/keys
// route: DELETE /api/v1/auth/keys/{id}
func TestEachPersonOwnKeys(t *testing.T) {
	f := gated(t, Options{})
	own := ownerOf(t, f)
	ana := join(t, f, invite(t, f, own, `{}`), "ana")
	bo := join(t, f, invite(t, f, own, `{}`), "bo")
	// The owner's list shows each person's shown name, as the rest of the app does.
	if resp, out := bo.do(t, f, "PUT", "/api/v1/my/profile", `{"display_name":"Bo B."}`); resp.StatusCode != 200 {
		t.Fatalf("bo's name: %d %s", resp.StatusCode, out)
	}
	anaKey := newTestAPIKey(t, f, ana, "ana phone", "read", "write")
	newTestAPIKey(t, f, bo, "bo phone", "read", "write")
	newTestAPIKey(t, f, own, "owner script", "read", "write")

	if ks := listTestKeys(t, f, ana, "/api/v1/auth/keys"); len(ks) != 1 || ks[0].Label != "ana phone" || ks[0].Owner != "" {
		t.Errorf("ana sees %+v, want only her own key", ks)
	}
	all := listTestKeys(t, f, own, "/api/v1/auth/keys")
	names := map[string]string{}
	for _, k := range all {
		names[k.Label] = k.Owner
	}
	if len(all) != 3 || names["ana phone"] != "ana" || names["bo phone"] != "Bo B." || names["owner script"] != "" {
		t.Errorf("owner's list %+v, want every key with the other people named", names)
	}
	if ks := listTestKeys(t, f, own, "/api/v1/auth/keys?mine=1"); len(ks) != 1 || ks[0].Label != "owner script" {
		t.Errorf("owner's own keys %+v", ks)
	}
	if resp, _ := bo.do(t, f, "DELETE", fmt.Sprintf("/api/v1/auth/keys/%d", anaKey.ID), ""); resp.StatusCode != 404 {
		t.Errorf("bo revokes ana's key: %d, want 404", resp.StatusCode)
	}
}

func TestMemberKeyManagement(t *testing.T) {
	f := gated(t, Options{})
	own := ownerOf(t, f)
	ana := join(t, f, invite(t, f, own, `{}`), "ana")
	// Reach the handlers with admin scope so the route gate cannot mask a missing role check.
	anaKey := newTestAPIKey(t, f, ana, "ana all", "all")
	// A key makes and revokes no key for an everyday person.
	if resp, out := call(t, &http.Client{}, "POST", f.srv.URL+"/api/v1/auth/keys", `{"label":"more"}`, map[string]string{APIKeyHeader: anaKey.Key}); resp.StatusCode != 403 || !strings.Contains(out, "a key cannot make one") {
		t.Errorf("ana's key makes a key: %d %s", resp.StatusCode, out)
	}
	anaOther := newTestAPIKey(t, f, ana, "ana laptop", "read", "write")
	if resp, out := call(t, &http.Client{}, "DELETE", fmt.Sprintf("%s/api/v1/auth/keys/%d", f.srv.URL, anaOther.ID), "", map[string]string{APIKeyHeader: anaKey.Key}); resp.StatusCode != 403 || !strings.Contains(out, "a key cannot revoke one") {
		t.Errorf("ana's key revokes her other key: %d %s", resp.StatusCode, out)
	}

	appID, _ := newAppToken(t, f, ana, "Ana TV")
	if resp, out := call(t, &http.Client{}, "DELETE", fmt.Sprintf("%s/api/v1/auth/app-tokens/%d", f.srv.URL, appID), "", map[string]string{APIKeyHeader: anaKey.Key}); resp.StatusCode != 403 || !strings.Contains(out, "a key cannot remove one") {
		t.Errorf("ana's key removes an app sign-in: %d %s", resp.StatusCode, out)
	}
	// Only the owner and admins hand out the control scope.
	if resp, out := ana.do(t, f, "POST", "/api/v1/auth/keys", `{"label":"x","scopes":["control"]}`); resp.StatusCode != 403 {
		t.Fatalf("a member's control key: %d %s", resp.StatusCode, out)
	}
}

func TestOwnerAndAdminKeyManagement(t *testing.T) {
	f := gated(t, Options{})
	own := ownerOf(t, f)
	ownAll := newTestAPIKey(t, f, own, "owner all", "all")
	if resp, out := call(t, &http.Client{}, "POST", f.srv.URL+"/api/v1/auth/keys", `{"label":"from a key","scopes":["read"]}`, map[string]string{APIKeyHeader: ownAll.Key}); resp.StatusCode != 201 {
		t.Errorf("owner's key makes a key: %d %s", resp.StatusCode, out)
	}

	// So does an admin's key, and it revokes the admin's own keys.
	cy := join(t, f, invite(t, f, own, `{"role":"admin"}`), "cy")
	cyAll := newTestAPIKey(t, f, cy, "cy all", "all")
	cyKey := map[string]string{APIKeyHeader: cyAll.Key}
	resp, out := call(t, &http.Client{}, "POST", f.srv.URL+"/api/v1/auth/keys", `{"label":"cy script","scopes":["read"]}`, cyKey)
	if resp.StatusCode != 201 {
		t.Fatalf("admin's key makes a key: %d %s", resp.StatusCode, out)
	}
	var cyScript testAPIKey
	jsonOf(t, out, &cyScript)
	if resp, out := call(t, &http.Client{}, "DELETE", fmt.Sprintf("%s/api/v1/auth/keys/%d", f.srv.URL, cyScript.ID), "", cyKey); resp.StatusCode != 204 {
		t.Errorf("admin's key revokes the admin's key: %d %s", resp.StatusCode, out)
	}
}

func TestCalendarAndAppKeysAtCap(t *testing.T) {
	t.Setenv(EnvAPIKeyLimit, "")
	f := gated(t, Options{})
	own := ownerOf(t, f)
	bo := join(t, f, invite(t, f, own, `{}`), "bo")
	// Bo's app sign-in and calendar link stay out of his list and the count,
	// while a calendar key he makes by hand is listed and counted.
	newAppToken(t, f, bo, "Bo TV")
	if resp, out := bo.do(t, f, "POST", "/api/v1/my/calendar-feed", ""); resp.StatusCode != 200 && resp.StatusCode != 201 {
		t.Fatalf("bo's calendar link: %d %s", resp.StatusCode, out)
	}
	if resp, out := bo.do(t, f, "POST", "/api/v1/auth/keys", `{"label":"bo calendar","scopes":["calendar_read"]}`); resp.StatusCode != 201 {
		t.Fatalf("bo's own calendar key: %d %s", resp.StatusCode, out)
	}
	// The calendar link's label is kept, or a hand-made key would pass for it.
	if resp, out := bo.do(t, f, "POST", "/api/v1/auth/keys", `{"label":" calendar LINK ","scopes":["calendar_read"]}`); resp.StatusCode != 400 {
		t.Fatalf("a key labelled as the calendar link: %d %s", resp.StatusCode, out)
	}
	// The owner still sees bo's calendar link, to revoke it if it leaks.
	if !slices.ContainsFunc(listTestKeys(t, f, own, "/api/v1/auth/keys"), func(k KeyView) bool { return k.Label == calendarLinkLabel && k.Owner == "bo" }) {
		t.Errorf("the owner's list lacks bo's calendar link")
	}
	held := listTestKeys(t, f, bo, "/api/v1/auth/keys")
	for _, k := range held {
		if slices.Contains(k.Scopes, "app") || k.Label == calendarLinkLabel {
			t.Errorf("bo's list holds his app sign-in or calendar link: %+v", k)
		}
	}
	if !slices.ContainsFunc(held, func(k KeyView) bool { return slices.Contains(k.Scopes, webserver.ScopeCalendar) }) {
		t.Errorf("bo's own calendar key is not listed: %+v", held)
	}
	if n, err := countKeys(t.Context(), f.s.Read(), userID(t, f, "bo")); err != nil || n != len(held) {
		t.Errorf("bo's count %d (%v), want the %d listed keys", n, err, len(held))
	}
	// At the cap a person must revoke one first.
	for i := len(held); i < defaultAPIKeyLimit; i++ {
		newTestAPIKey(t, f, bo, fmt.Sprintf("bo %d", i), "read", "write")
	}
	resp, out2 := bo.do(t, f, "POST", "/api/v1/auth/keys", `{"label":"one too many"}`)
	var e struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal([]byte(out2), &e)
	if resp.StatusCode != 409 || !strings.Contains(e.Error, "revoke one first") {
		t.Errorf("over the cap: %d %s", resp.StatusCode, out2)
	}
}

// TestMemberAIAndKidKeys covers the edges of who makes which key: a member
// who may change settings makes an AI key, nobody but the owner reaches
// another person's key to change it, and a kid makes an ordinary key but no
// AI key, since a kid may only ask. TestAPIKeyCarriesKidLimit shows the
// kid's key keeps the age limit.
func TestMemberAIAndKidKeys(t *testing.T) {
	f := gated(t, Options{})
	own := ownerOf(t, f)
	dee := join(t, f, invite(t, f, own, `{"role":"member","perms":["ask","settings"]}`), "dee")
	ana := join(t, f, invite(t, f, own, `{"role":"member","perms":["ask","settings"]}`), "ana")
	kai := join(t, f, invite(t, f, own, `{"role":"member","perms":["ask"]}`), "kai")
	if resp, out := own.do(t, f, "PUT", fmt.Sprintf("/api/v1/users/%d", userID(t, f, "kai")), `{"perms":["ask"],"max_rating":"PG"}`); resp.StatusCode != 200 {
		t.Fatalf("kai's limit: %d %s", resp.StatusCode, out)
	}

	resp, out := dee.do(t, f, "POST", "/api/v1/auth/keys", `{"label":"dee ai","scopes":["mcp"]}`)
	if resp.StatusCode != 201 {
		t.Fatalf("a member with the settings permission makes an AI key: %d %s", resp.StatusCode, out)
	}
	var ai struct {
		ID int64 `json:"id"`
	}
	jsonOf(t, out, &ai)
	path := fmt.Sprintf("/api/v1/auth/keys/%d", ai.ID)
	if resp, out := ana.do(t, f, "PUT", path, `{"mcp_groups":["see"]}`); resp.StatusCode != 404 {
		t.Errorf("ana changes dee's AI key: %d %s, want 404", resp.StatusCode, out)
	}
	if resp, out := own.do(t, f, "PUT", path, `{"mcp_groups":["see"]}`); resp.StatusCode != 200 {
		t.Errorf("the owner changes dee's AI key: %d %s", resp.StatusCode, out)
	}

	if resp, out := kai.do(t, f, "POST", "/api/v1/auth/keys", `{"label":"kai tablet","scopes":["read","write"]}`); resp.StatusCode != 201 {
		t.Errorf("a kid makes a key: %d %s", resp.StatusCode, out)
	}
	if resp, out := kai.do(t, f, "POST", "/api/v1/auth/keys", `{"label":"kai ai","scopes":["mcp"]}`); resp.StatusCode != 403 {
		t.Errorf("a kid makes an AI key: %d %s, want 403", resp.StatusCode, out)
	}
}

func TestAPIKeyLimit(t *testing.T) {
	for _, raw := range []string{"", " ", "0", "-1", "3.5", "invalid", "999999999999999999999999"} {
		if got := apiKeyLimit(raw); got != 50 {
			t.Errorf("limit %q: got %d, want 50", raw, got)
		}
	}
	if got := apiKeyLimit(" 100 "); got != 100 {
		t.Errorf("higher limit: got %d, want 100", got)
	}

	t.Setenv(EnvAPIKeyLimit, "2")
	f := gated(t, Options{})
	own := ownerOf(t, f)
	ana := join(t, f, invite(t, f, own, `{}`), "ana")
	first := newTestAPIKey(t, f, own, "phone", "read")
	newTestAPIKey(t, f, own, "assistant", "mcp")
	if resp, out := own.do(t, f, "POST", "/api/v1/auth/keys", `{"label":"extra"}`); resp.StatusCode != http.StatusConflict {
		t.Fatalf("mixed keys at limit: %d %s", resp.StatusCode, out)
	}
	newTestAPIKey(t, f, ana, "phone", "read")
	if resp, out := own.do(t, f, "DELETE", fmt.Sprintf("/api/v1/auth/keys/%d", first.ID), ""); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("revoke at limit: %d %s", resp.StatusCode, out)
	}
	newTestAPIKey(t, f, own, "replacement", "read")
}
