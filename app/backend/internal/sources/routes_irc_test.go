package sources

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// fakeIRCRun stands in for the running reader.
type fakeIRCRun struct {
	mu        sync.Mutex
	restarted []int64
	running   map[int64]bool
}

func (f *fakeIRCRun) Restart(id int64) {
	f.mu.Lock()
	f.restarted = append(f.restarted, id)
	f.mu.Unlock()
}
func (f *fakeIRCRun) IsRunning(id int64) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.running[id]
}
func (f *fakeIRCRun) Dropped() uint64                             { return 3 }
func (f *fakeIRCRun) Filtered() uint64                            { return 5 }
func (f *fakeIRCRun) PendingNote(int64) (time.Time, string, bool) { return time.Time{}, "", false }
func (f *fakeIRCRun) Handled() uint64                             { return 7 }
func (f *fakeIRCRun) ForgetChannelLog(int64, string)              {}
func (f *fakeIRCRun) ForgetLog(int64)                             {}
func (f *fakeIRCRun) Log(int64, string) []IRCLogEntry {
	return []IRCLogEntry{{Channel: "#announce", Nick: "Bot", Text: "New: line", Outcome: ircLogRead}}
}

// ircRoutesServer serves the Source and IRC routes over a fresh store. run
// may be nil, as when the reader is not running.
func ircRoutesServer(t *testing.T, run IRCControl) (*httptest.Server, *IRCService, *database.Store) {
	t.Helper()
	svc, s := ircRig(t)
	sr := &Searcher{Store: s, Secrets: svc.Vault}
	h := &Handlers{Store: s, Vault: svc.Vault, Search: func() *Searcher { return sr }, Catalog: rigCatalog{}, OldApps: rigOldApps{},
		PartOn: func(parts.Part) bool { return true }, IRC: svc, IRCRun: run}
	rt := webserver.NewRouter()
	h.Routes(rt)
	h.IRCRoutes(rt)
	srv := httptest.NewServer(rt)
	t.Cleanup(srv.Close)
	return srv, svc, s
}

const ircNetBody = `{"name":"Net","server":"irc.example.org","nick":"holy","server_password":"srvpw-secret","sasl_account":"acct","sasl_password":"saslpw-secret","nickserv_password":"nspw-secret"}`

func ircRuleBody(name string) string {
	return `{"name":"` + name + `","passkey":"` + testPasskey + `","definition":{"channels":["#announce"],"announcers":["Bot"],` +
		`"lines":[{"pattern":"^New: (?P<title>.+) \\[(?P<size>[^\\]]+)\\] id=(?P<id>\\d+)$"}],"url":"https://tracker.example/download/{id}?pass={passkey}"}}`
}

func idOf(t *testing.T, b []byte) int64 {
	t.Helper()
	var v struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(b, &v); err != nil || v.ID == 0 {
		t.Fatalf("no id in %s", b)
	}
	return v.ID
}

func errorOf(t *testing.T, b []byte) string {
	t.Helper()
	var v struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(b, &v)
	return v.Error
}

func noSecrets(t *testing.T, what string, b []byte) {
	t.Helper()
	for _, s := range []string{"srvpw-secret", "saslpw-secret", "nspw-secret", testPasskey, "chankey-secret", "invite-secret", "%00passkey%00"} {
		if strings.Contains(string(b), s) {
			t.Fatalf("%s shows a secret %q: %s", what, s, b)
		}
	}
}

// route: GET /api/v1/irc/networks
// route: POST /api/v1/irc/networks
// route: GET /api/v1/irc/networks/{id}
// route: PUT /api/v1/irc/networks/{id}
// route: DELETE /api/v1/irc/networks/{id}
func TestIRCRoutesNetworkLifecycle(t *testing.T) {
	t.Parallel()
	srv, svc, _ := ircRoutesServer(t, nil)
	var changes int
	svc.OnChange = func() { changes++ }
	u := srv.URL + "/api/v1/irc/networks"
	if b := do(t, "GET", u, "", 200); !strings.Contains(string(b), `"networks":[]`) {
		t.Fatalf("empty list %s", b)
	}
	b := do(t, "POST", u, ircNetBody, 201)
	noSecrets(t, "create", b)
	var n IRCNetworkView
	_ = json.Unmarshal(b, &n)
	if !n.HasServerPassword || !n.HasSASLPassword || !n.HasNickServPassword || n.Server != "irc.example.org:6697" || !n.TLS || n.State != "idle" || n.Channels == nil {
		t.Fatalf("created %+v", n)
	}
	one := u + "/" + itoa(n.ID)
	noSecrets(t, "get", do(t, "GET", one, "", 200))
	noSecrets(t, "list", do(t, "GET", u, "", 200))
	b = do(t, "PUT", one, `{"nick":"holy2","enabled":false}`, 200)
	noSecrets(t, "change", b)
	_ = json.Unmarshal(b, &n)
	if n.Nick != "holy2" || n.Enabled || !n.HasServerPassword {
		t.Fatalf("changed %+v", n)
	}
	do(t, "PUT", one, `{"clear_server_password":true}`, 200)
	if err := json.Unmarshal(do(t, "GET", one, "", 200), &n); err != nil || n.HasServerPassword || !n.HasSASLPassword {
		t.Fatalf("after clear %+v", n)
	}
	if changes < 2 {
		t.Fatalf("the runtime was told %d times", changes)
	}
	do(t, "DELETE", one, "", 204)
	do(t, "GET", one, "", 404)
	do(t, "DELETE", one, "", 404)
}

func TestIRCRoutesNetworkErrors(t *testing.T) {
	t.Parallel()
	srv, _, _ := ircRoutesServer(t, nil)
	u := srv.URL + "/api/v1/irc/networks"
	for _, c := range []struct{ body, want string }{
		{`{"name":"","server":"irc.example.org","nick":"holy"}`, "give it a name"},
		{`{"name":"A","server":"https://irc.example.org/x","nick":"holy"}`, "must look like irc.example.org"},
		{`{"name":"A","server":"irc.example.org","nick":"holy","sasl_account":"me"}`, "needs both an account and a password"},
		{`{"name":"A","server":"irc.example.org","nick":"bad nick"}`, "cannot be used"},
		{`not json`, "send name, server"},
	} {
		if got := errorOf(t, do(t, "POST", u, c.body, 400)); !strings.Contains(got, c.want) {
			t.Errorf("%s: error %q, want %q", c.body, got, c.want)
		}
	}
	do(t, "POST", u, ircNetBody, 201)
	if got := errorOf(t, do(t, "POST", u, ircNetBody, 409)); !strings.Contains(got, "another one has that name") {
		t.Fatalf("duplicate: %q", got)
	}
	do(t, "GET", u+"/abc", "", 404)
	do(t, "GET", u+"/999", "", 404)
	do(t, "PUT", u+"/999", `{"nick":"x"}`, 404)
	// A new host needs the stored passwords again, and says so.
	if got := errorOf(t, do(t, "PUT", u+"/1", `{"server":"other.example.org"}`, 409)); !strings.Contains(got, "type the stored passwords") {
		t.Fatalf("new host: %q", got)
	}
}

// route: POST /api/v1/irc/networks/{id}/channels
// route: PUT /api/v1/irc/networks/{id}/channels/{channel_id}
// route: DELETE /api/v1/irc/networks/{id}/channels/{channel_id}
func TestIRCRoutesChannels(t *testing.T) {
	t.Parallel()
	srv, _, _ := ircRoutesServer(t, nil)
	u := srv.URL + "/api/v1/irc/networks"
	n1 := idOf(t, do(t, "POST", u, ircNetBody, 201))
	n2 := idOf(t, do(t, "POST", u, strings.Replace(ircNetBody, `"Net"`, `"Two"`, 1), 201))
	cu := u + "/" + itoa(n1) + "/channels"
	b := do(t, "POST", cu, `{"name":"#announce","key":"chankey-secret"}`, 201)
	noSecrets(t, "channel", b)
	var c IRCChannelView
	_ = json.Unmarshal(b, &c)
	if !c.HasKey || !c.Enabled || c.NetworkID != n1 || c.Name != "#announce" {
		t.Fatalf("channel %+v", c)
	}
	if got := errorOf(t, do(t, "POST", cu, `{"name":"#ANNOUNCE"}`, 409)); !strings.Contains(got, "already on this network") {
		t.Fatalf("duplicate %q", got)
	}
	if got := errorOf(t, do(t, "POST", cu, `{"name":"announce"}`, 400)); !strings.Contains(got, "starts with #") {
		t.Fatalf("name %q", got)
	}
	do(t, "POST", u+"/999/channels", `{"name":"#x"}`, 404)
	one := cu + "/" + itoa(c.ID)
	b = do(t, "PUT", one, `{"enabled":false,"invite_command":"/msg Bot !invite invite-secret"}`, 200)
	noSecrets(t, "channel change", b)
	_ = json.Unmarshal(b, &c)
	if c.Enabled || !c.HasKey || !c.HasInviteCommand {
		t.Fatalf("changed %+v", c)
	}
	noSecrets(t, "network read", do(t, "GET", u+"/"+itoa(n1), "", 200))
	// Omitted keeps the invite command; the clear flag removes it.
	b = do(t, "PUT", one, `{"enabled":false}`, 200)
	if _ = json.Unmarshal(b, &c); !c.HasInviteCommand {
		t.Fatalf("kept %+v", c)
	}
	b = do(t, "PUT", one, `{"clear_invite_command":true}`, 200)
	if _ = json.Unmarshal(b, &c); c.HasInviteCommand || !c.HasKey {
		t.Fatalf("cleared %+v", c)
	}
	if got := errorOf(t, do(t, "PUT", one, `{"name":"#other"}`, 400)); !strings.Contains(got, "cannot be renamed") {
		t.Fatalf("rename %q", got)
	}
	// A channel is reached only through its own network.
	do(t, "PUT", u+"/"+itoa(n2)+"/channels/"+itoa(c.ID), `{"enabled":true}`, 404)
	do(t, "DELETE", u+"/"+itoa(n2)+"/channels/"+itoa(c.ID), "", 404)
	do(t, "DELETE", cu+"/999", "", 404)
	do(t, "DELETE", one, "", 204)
	do(t, "DELETE", one, "", 404)
}

// route: GET /api/v1/irc/networks/{id}/rules
// route: POST /api/v1/irc/networks/{id}/rules
// route: GET /api/v1/irc/networks/{id}/rules/{rule_id}
// route: PUT /api/v1/irc/networks/{id}/rules/{rule_id}
// route: DELETE /api/v1/irc/networks/{id}/rules/{rule_id}
func TestIRCRoutesRules(t *testing.T) {
	t.Parallel()
	srv, svc, s := ircRoutesServer(t, nil)
	var changes int
	svc.OnChange = func() { changes++ }
	u := srv.URL + "/api/v1/irc/networks"
	nid := idOf(t, do(t, "POST", u, ircNetBody, 201))
	n2 := idOf(t, do(t, "POST", u, strings.Replace(ircNetBody, `"Net"`, `"Two"`, 1), 201))
	ru := u + "/" + itoa(nid) + "/rules"
	// The rule can only read channels of its network.
	if got := errorOf(t, do(t, "POST", ru, ircRuleBody("Tracker"), 400)); !strings.Contains(got, "can only read channels that were added") {
		t.Fatalf("no channel %q", got)
	}
	do(t, "POST", u+"/"+itoa(nid)+"/channels", `{"name":"#announce"}`, 201)
	b := do(t, "POST", ru, ircRuleBody("Tracker"), 201)
	noSecrets(t, "rule", b)
	var r IRCRuleView
	_ = json.Unmarshal(b, &r)
	if !r.HasPasskey || r.NetworkID != nid || r.SourceID == 0 || !r.Enabled || r.Priority != 25 || !strings.Contains(r.Definition.URL, "{passkey}") {
		t.Fatalf("rule %+v", r)
	}
	var src domain.Source
	if err := database.Get(context.Background(), s.Read(), "sources", r.SourceID, &src); err != nil || src.Format != "irc" || src.Name != "Tracker (IRC)" {
		t.Fatalf("source %+v %v", src, err)
	}
	if got := errorOf(t, do(t, "POST", ru, ircRuleBody("tracker"), 409)); !strings.Contains(got, "another one has that name") {
		t.Fatalf("duplicate %q", got)
	}
	bad := strings.Replace(ircRuleBody("Bad"), `"url":"https://tracker.example/download/{id}?pass={passkey}"`, `"url":"ftp://tracker.example/{id}"`, 1)
	if got := errorOf(t, do(t, "POST", ru, bad, 400)); !strings.Contains(got, "must start with http://") {
		t.Fatalf("url %q", got)
	}
	nokey := strings.Replace(ircRuleBody("NoKey"), `"passkey":"`+testPasskey+`",`, "", 1)
	if got := errorOf(t, do(t, "POST", ru, nokey, 400)); !strings.Contains(got, "give the passkey") {
		t.Fatalf("passkey %q", got)
	}
	do(t, "POST", ru, `{"name":"X"}`, 400)
	one := ru + "/" + itoa(r.ID)
	noSecrets(t, "rule list", do(t, "GET", ru, "", 200))
	noSecrets(t, "rule get", do(t, "GET", one, "", 200))
	b = do(t, "PUT", one, `{"priority":5,"tags":["fast"],"enabled":false}`, 200)
	noSecrets(t, "rule change", b)
	_ = json.Unmarshal(b, &r)
	if r.Priority != 5 || r.Enabled || !r.HasPasskey || len(r.Tags) != 1 {
		t.Fatalf("changed %+v", r)
	}
	if err := database.Get(context.Background(), s.Read(), "sources", r.SourceID, &src); err != nil || src.State != "disabled" || src.Priority != 5 {
		t.Fatalf("source follows: %+v %v", src, err)
	}
	do(t, "PUT", one, `{"priority":99}`, 400)
	if r.Freeleech != "any" || r.Categories == nil || r.ExcludeCategories == nil {
		t.Fatalf("filter defaults %+v", r)
	}
	b = do(t, "PUT", one, `{"freeleech":"only","categories":[" Movies* "],"exclude_categories":["*XXX*"]}`, 200)
	_ = json.Unmarshal(b, &r)
	if r.Freeleech != "only" || len(r.Categories) != 1 || r.Categories[0] != "Movies*" || len(r.ExcludeCategories) != 1 || r.Priority != 5 {
		t.Fatalf("filter saved %+v", r)
	}
	if got := errorOf(t, do(t, "PUT", one, `{"freeleech":"free"}`, 400)); !strings.Contains(got, "freeleech is any or only") {
		t.Fatalf("freeleech %q", got)
	}
	do(t, "PUT", one, `{"categories":["bad\u0000"]}`, 400)
	// Reached only through its own network.
	do(t, "GET", u+"/"+itoa(n2)+"/rules/"+itoa(r.ID), "", 404)
	do(t, "PUT", u+"/"+itoa(n2)+"/rules/"+itoa(r.ID), `{"priority":6}`, 404)
	do(t, "DELETE", u+"/"+itoa(n2)+"/rules/"+itoa(r.ID), "", 404)
	// The channel a rule reads stays.
	var nv IRCNetworkView
	_ = json.Unmarshal(do(t, "GET", u+"/"+itoa(nid), "", 200), &nv)
	if got := errorOf(t, do(t, "DELETE", u+"/"+itoa(nid)+"/channels/"+itoa(nv.Channels[0].ID), "", 409)); !strings.Contains(got, "a rule reads that channel") {
		t.Fatalf("channel in use %q", got)
	}
	before := changes
	do(t, "DELETE", one, "", 204)
	if changes != before+1 {
		t.Fatalf("removing a rule told the runtime %d times", changes-before)
	}
	do(t, "GET", one, "", 404)
	if err := database.Get(context.Background(), s.Read(), "sources", r.SourceID, &src); err == nil {
		t.Fatal("the rule's Source stayed")
	}
}

// route: GET /api/v1/irc/networks/{id}/status
// route: POST /api/v1/irc/networks/{id}/restart
func TestIRCRoutesStatusAndRestart(t *testing.T) {
	t.Parallel()
	run := &fakeIRCRun{running: map[int64]bool{}}
	srv, svc, _ := ircRoutesServer(t, run)
	u := srv.URL + "/api/v1/irc/networks"
	ctx := context.Background()
	nid := idOf(t, do(t, "POST", u, ircNetBody, 201))
	run.running[nid] = true
	var c IRCChannelView
	_ = json.Unmarshal(do(t, "POST", u+"/"+itoa(nid)+"/channels", `{"name":"#announce"}`, 201), &c)
	do(t, "POST", u+"/"+itoa(nid)+"/channels", `{"name":"#other"}`, 201)
	var r IRCRuleView
	_ = json.Unmarshal(do(t, "POST", u+"/"+itoa(nid)+"/rules", ircRuleBody("Tracker"), 201), &r)
	if err := svc.SetNetworkState(ctx, nid, "connected", ""); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetChannelState(ctx, c.ID, true, ""); err != nil {
		t.Fatal(err)
	}
	if err := svc.NoteAnnounce(ctx, r.ID, ""); err != nil {
		t.Fatal(err)
	}
	b := do(t, "GET", u+"/"+itoa(nid)+"/status", "", 200)
	noSecrets(t, "status", b)
	var st IRCStatusView
	if err := json.Unmarshal(b, &st); err != nil {
		t.Fatal(err)
	}
	if st.NetworkID != nid || st.State != "connected" || !st.Running || st.LastAnnounceAt == nil || st.ConnectedAt == nil ||
		len(st.Channels) != 2 || !st.Channels[0].Joined || st.Channels[1].Joined || len(st.Rules) != 1 || st.Rules[0].LastAnnounceAt == nil ||
		st.Counts.Channels != 2 || st.Counts.ChannelsJoined != 1 || st.Counts.Rules != 1 || st.Counts.RulesEnabled != 1 ||
		st.Counts.AnnouncesHandled != 7 || st.Counts.AnnouncesDropped != 3 || st.Counts.AnnouncesFiltered != 5 {
		t.Fatalf("status %s", b)
	}
	// A failed join says why.
	if err := svc.SetChannelState(ctx, c.ID, false, "could not join: banned"); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(do(t, "GET", u+"/"+itoa(nid)+"/status", "", 200), &st); err != nil || st.Channels[0].Reason != "could not join: banned" {
		t.Fatalf("reason %+v %v", st.Channels, err)
	}
	do(t, "GET", u+"/999/status", "", 404)

	do(t, "POST", u+"/"+itoa(nid)+"/restart", "", 202)
	if len(run.restarted) != 1 || run.restarted[0] != nid {
		t.Fatalf("restarted %v", run.restarted)
	}
	do(t, "POST", u+"/999/restart", "", 404)
	do(t, "PUT", u+"/"+itoa(nid), `{"enabled":false}`, 200)
	if got := errorOf(t, do(t, "POST", u+"/"+itoa(nid)+"/restart", "", 409)); !strings.Contains(got, "turn the network on") {
		t.Fatalf("off %q", got)
	}
}

func TestIRCRoutesRestartWithoutReader(t *testing.T) {
	t.Parallel()
	srv, _, _ := ircRoutesServer(t, nil)
	u := srv.URL + "/api/v1/irc/networks"
	nid := idOf(t, do(t, "POST", u, ircNetBody, 201))
	if got := errorOf(t, do(t, "POST", u+"/"+itoa(nid)+"/restart", "", 503)); !strings.Contains(got, "not running") {
		t.Fatalf("no reader %q", got)
	}
	var st IRCStatusView
	if err := json.Unmarshal(do(t, "GET", u+"/"+itoa(nid)+"/status", "", 200), &st); err != nil || st.Running || st.Channels == nil || st.Rules == nil {
		t.Fatalf("status %+v %v", st, err)
	}
}

// The routes exist only where the caller registers them, which cmd does
// while the irc_announce switch is on.
func TestIRCRoutesAbsentUnlessRegistered(t *testing.T) {
	t.Parallel()
	srv := sourceServerOnly(t)
	for _, p := range []string{"/api/v1/irc/networks", "/api/v1/irc/networks/1", "/api/v1/irc/networks/1/status"} {
		resp, err := http.Get(srv.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s: %d, want 404", p, resp.StatusCode)
		}
	}
}

func sourceServerOnly(t *testing.T) *httptest.Server {
	t.Helper()
	srv, _ := sourceServer(t)
	return srv
}

// route: PUT /api/v1/sources/{id}
// route: DELETE /api/v1/sources/{id}
// route: POST /api/v1/sources/{id}/pause
// route: POST /api/v1/sources/{id}/resume
// route: POST /api/v1/sources/{id}/test
// route: POST /api/v1/sources/{id}/try
func TestIRCSourceRoutesLeaveRuleSourceToItsRule(t *testing.T) {
	t.Parallel()
	srv, svc, s := ircRoutesServer(t, nil)
	u := srv.URL + "/api/v1/irc/networks"
	nid := idOf(t, do(t, "POST", u, ircNetBody, 201))
	do(t, "POST", u+"/"+itoa(nid)+"/channels", `{"name":"#announce"}`, 201)
	var r IRCRuleView
	_ = json.Unmarshal(do(t, "POST", u+"/"+itoa(nid)+"/rules", ircRuleBody("Tracker"), 201), &r)
	var changes int
	svc.OnChange = func() { changes++ }
	su := srv.URL + "/api/v1/sources/" + itoa(r.SourceID)
	for _, c := range []struct{ method, path, body string }{
		{"PUT", "", `{"name":"Renamed","priority":3}`}, {"DELETE", "", ""}, {"POST", "/pause", ""}, {"POST", "/resume", ""},
		{"POST", "/test", ""}, {"POST", "/try", ""},
	} {
		got := errorOf(t, do(t, c.method, su+c.path, c.body, 409))
		if !strings.Contains(got, "comes from an IRC rule") {
			t.Errorf("%s %s: %q", c.method, c.path, got)
		}
	}
	var src domain.Source
	if err := database.Get(context.Background(), s.Read(), "sources", r.SourceID, &src); err != nil || src.Name != "Tracker (IRC)" || src.State != "enabled" || src.Priority != 25 {
		t.Fatalf("source changed: %+v %v", src, err)
	}
	if changes != 0 {
		t.Fatalf("a refused change told the runtime")
	}
	// Reads still show it, tagged with its format, and a missing Source is a plain 404.
	b := do(t, "GET", srv.URL+"/api/v1/sources", "", 200)
	var list struct {
		Sources []SourceView `json:"sources"`
	}
	if err := json.Unmarshal(b, &list); err != nil || len(list.Sources) != 1 || list.Sources[0].Format != "irc" || list.Sources[0].APIKey == testPasskey {
		t.Fatalf("list %s %v", b, err)
	}
	noSecrets(t, "sources list", b)
	do(t, "GET", su+"/stats", "", 200)
	do(t, "PUT", srv.URL+"/api/v1/sources/999", `{"priority":3}`, 404)
	do(t, "DELETE", srv.URL+"/api/v1/sources/999", "", 404)
}
