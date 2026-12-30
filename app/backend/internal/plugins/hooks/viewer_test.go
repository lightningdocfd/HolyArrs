package hooks

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

func TestPageFileSaysWhoIsLooking(t *testing.T) {
	// The owner on the requests-only address counts as a member there.
	here := &webserver.Caller{Via: "session", UserID: owner.UserID, Role: webserver.RoleMember, OwnerHere: true}
	member := &webserver.Caller{Via: "session", UserID: owner.UserID + 1, Role: webserver.RoleMember}
	for _, c := range []struct {
		who    *webserver.Caller
		scopes []string
		want   bool
	}{
		{owner, []string{"pages.add", "requests.users.read"}, true},
		{here, []string{"pages.add", "requests.users.read"}, true},
		{member, []string{"pages.add", "requests.users.read"}, true},
		{owner, []string{"pages.add"}, false},
	} {
		g := newRig(t, map[string][]string{"player": c.scopes})
		g.h.Access = func(string, string) (string, bool) { return "everyone", false }
		got := ""
		stub(t, g.h.Reg.Broker, "player", Pages, func(j Job) Answer {
			got = string(j.Payload)
			raw, _ := json.Marshal(FeedAnswer{Status: 200, Body: []byte("x")})
			return Answer{Data: raw}
		})
		g.do(plug("player"), "PUT", "/api/v1/plugin-hooks/pages", `[{"id":"p","title":"P","file":"index.html"}]`)
		var out struct{ URL string }
		_ = json.Unmarshal(g.do(c.who, "POST", "/api/v1/plugin-pages/player/p/open", "").Body.Bytes(), &out)
		g.mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", strings.TrimSuffix(out.URL, "index.html")+"a.js?viewer=99", nil))
		var sent struct{ Viewer *Viewer }
		_ = json.Unmarshal([]byte(got), &sent)
		if !strings.Contains(got, `"path":"a.js"`) || (sent.Viewer != nil) != c.want ||
			c.want && (*sent.Viewer != Viewer{ID: c.who.UserID, Owner: c.who != member}) {
			t.Errorf("%v: %s", c.scopes, got)
		}
	}
}
