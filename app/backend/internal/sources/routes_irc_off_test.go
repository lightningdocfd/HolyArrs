package sources

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// With the IRC switch off the rules' page is gone, so a Source an IRC rule
// made can be paused, resumed and removed from the Sources page; it still
// cannot be edited there. With the switch on, the rule keeps them.
func TestIRCSourceRoutesWithTheSwitchOff(t *testing.T) {
	t.Parallel()
	svc, s := ircRig(t)
	sr := &Searcher{Store: s, Secrets: svc.Vault}
	var on atomic.Bool
	on.Store(true)
	h := &Handlers{Store: s, Vault: svc.Vault, Search: func() *Searcher { return sr }, Catalog: rigCatalog{}, OldApps: rigOldApps{},
		PartOn: func(parts.Part) bool { return true }, IRC: svc, IRCOn: on.Load}
	rt := webserver.NewRouter()
	h.Routes(rt)
	h.IRCRoutes(rt)
	srv := httptest.NewServer(rt)
	t.Cleanup(srv.Close)

	u := srv.URL + "/api/v1/irc/networks"
	nid := idOf(t, do(t, "POST", u, ircNetBody, 201))
	do(t, "POST", u+"/"+itoa(nid)+"/channels", `{"name":"#announce"}`, 201)
	var r IRCRuleView
	_ = json.Unmarshal(do(t, "POST", u+"/"+itoa(nid)+"/rules", ircRuleBody("Tracker"), 201), &r)
	su := srv.URL + "/api/v1/sources/" + itoa(r.SourceID)
	do(t, "POST", su+"/pause", "", 409)

	on.Store(false)
	var x SourceView
	if err := json.Unmarshal(do(t, "POST", su+"/pause", "", 200), &x); err != nil || x.State != "disabled" {
		t.Fatalf("paused %+v %v", x, err)
	}
	if err := json.Unmarshal(do(t, "POST", su+"/resume", "", 200), &x); err != nil || x.State != "enabled" {
		t.Fatalf("resumed %+v %v", x, err)
	}
	for _, c := range []struct{ method, path, body string }{{"PUT", "", `{"name":"Renamed"}`}, {"POST", "/test", ""}, {"POST", "/try", ""}} {
		if got := errorOf(t, do(t, c.method, su+c.path, c.body, 409)); !strings.Contains(got, "comes from an IRC rule") {
			t.Errorf("%s %s: %q", c.method, c.path, got)
		}
	}
	do(t, "DELETE", su, "", 204)
	if _, err := getIRCRule(context.Background(), s.Read(), r.ID); err == nil {
		t.Fatal("the rule of a removed Source stayed")
	}
	var src domain.Source
	if err := database.Get(context.Background(), s.Read(), "sources", r.SourceID, &src); err == nil {
		t.Fatal("the Source stayed")
	}
}
