package sources

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func handoffSource(t *testing.T, srvURL, body string) string {
	t.Helper()
	var x SourceView
	_ = json.Unmarshal(do(t, "POST", srvURL+"/api/v1/sources", body, 201), &x)
	return strconv.FormatInt(x.ID, 10)
}

func handoffMake(t *testing.T, srvURL, id string) string {
	t.Helper()
	var out struct {
		Code      string `json:"code"`
		ExpiresIn int    `json:"expires_in"`
	}
	_ = json.Unmarshal(do(t, "POST", srvURL+"/api/v1/sources/"+id+"/handoff", "", 200), &out)
	if out.Code == "" || out.ExpiresIn != 600 {
		t.Fatalf("code %+v", out)
	}
	return out.Code
}

// The add-on sends the code and the cookie; the Source keeps the cookie as its
// key and the agent, and the code works once.
func TestHandoffSavesCookieOnce(t *testing.T) {
	t.Parallel()
	srv, v := sourceServer(t)
	id := handoffSource(t, srv.URL, `{"name":"IPT","format":"site","site":"iptorrents-cookie","api_key":"x"}`)
	code := handoffMake(t, srv.URL, id)
	raw := string(do(t, "POST", srv.URL+"/api/v1/sources/handoff", `{"code":"`+strings.ToLower(code)+`","cookie":"Cookie: uid=1; pass=fresh","agent":"Mozilla/5.0 Test"}`, 200))
	if !strings.Contains(raw, `"IPT"`) || strings.Contains(raw, "fresh") {
		t.Fatalf("answer %s", raw)
	}
	n, _ := strconv.ParseInt(id, 10, 64)
	var all struct{ Sources []SourceView }
	_ = json.Unmarshal(do(t, "GET", srv.URL+"/api/v1/sources", "", 200), &all)
	list := all.Sources
	if len(list) != 1 || list[0].ID != n || list[0].SiteLogin != "" || list[0].SiteAgent != "Mozilla/5.0 Test" {
		t.Fatalf("list %+v", list)
	}
	secretsSeen := false
	for ref := int64(1); ref < 10; ref++ {
		if s, err := v.Get(context.Background(), ref); err == nil && s == "uid=1; pass=fresh" {
			secretsSeen = true
		}
	}
	if !secretsSeen {
		t.Fatal("cookie not stored")
	}
	do(t, "POST", srv.URL+"/api/v1/sources/handoff", `{"code":"`+code+`","cookie":"uid=1; pass=again"}`, 403)
}

// Wrong, empty, expired and other-Source codes are refused; a site without a
// cookie sign-in cannot make one.
func TestHandoffRefusals(t *testing.T) {
	t.Parallel()
	srv, _ := sourceServer(t)
	id := handoffSource(t, srv.URL, `{"name":"IPT","format":"site","site":"iptorrents-cookie","api_key":"pk"}`)
	knaben := handoffSource(t, srv.URL, `{"name":"K","format":"site","site":"knaben"}`)
	do(t, "POST", srv.URL+"/api/v1/sources/"+knaben+"/handoff", "", 400)
	do(t, "POST", srv.URL+"/api/v1/sources/9999/handoff", "", 404)
	code := handoffMake(t, srv.URL, id)
	do(t, "POST", srv.URL+"/api/v1/sources/handoff", `{"code":"","cookie":"a=b"}`, 403)
	do(t, "POST", srv.URL+"/api/v1/sources/handoff", `{"code":"NOTACODE","cookie":"a=b"}`, 403)
	do(t, "POST", srv.URL+"/api/v1/sources/handoff", `{"code":"`+code+`","cookie":"  "}`, 400)
	do(t, "POST", srv.URL+"/api/v1/sources/handoff", `{"code":"`+code+`","cookie":"a=b","agent":"x\ny"}`, 400)
	do(t, "POST", srv.URL+"/api/v1/sources/handoff", `{"code":"`+code+`","cookie":"`+strings.Repeat("a", 5000)+`"}`, 400)
	// A bad cookie did not use the code up.
	do(t, "POST", srv.URL+"/api/v1/sources/handoff", `{"code":"`+code+`","cookie":"a=b"}`, 200)
}

func TestHandoffCodeLife(t *testing.T) {
	t.Parallel()
	var c handoffCodes
	now := time.Now()
	who := domain.Actor{Kind: "user", ID: 7}
	a, _ := c.make(1, who, now)
	b, _ := c.make(1, who, now)
	if _, ok := c.take(a, now); ok {
		t.Fatal("the older code for the same Source still works")
	}
	if v, ok := c.take(b, now.Add(handoffLife-time.Second)); !ok || v.source != 1 || v.by != who {
		t.Fatal("fresh code refused or lost who made it")
	}
	if _, ok := c.take(b, now); ok {
		t.Fatal("a code worked twice")
	}
	d, _ := c.make(2, who, now)
	if _, ok := c.take(d, now.Add(handoffLife+time.Second)); ok {
		t.Fatal("expired code worked")
	}
	// Wrong codes never close the door on the right one.
	e, _ := c.make(3, who, now)
	for i := 0; i < 100; i++ {
		c.take("WRONG", now)
	}
	if v, ok := c.take(e, now); !ok || v.source != 3 {
		t.Fatal("wrong codes locked the right one out")
	}
}

// The whole add-on path on the shipped TorrentDay card: the code, the cookie
// from the site's own page, the save, and a check that searches work.
func TestHandoffTorrentDayEndToEnd(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	site := tdServer(t, &hits, 0)
	srv, _ := sourceServer(t)
	id := handoffSource(t, srv.URL, `{"name":"TD","format":"site","site":"torrentday","url":"`+site.URL+`","allow_local_network":true}`)
	code := handoffMake(t, srv.URL, id)
	// A cookie from another site is turned away and the code still works.
	do(t, "POST", srv.URL+"/api/v1/sources/handoff", `{"code":"`+code+`","cookie":"`+tdCookie+`","site":"https://other.example/browse"}`, 400)
	before := hits.Load()
	var out struct {
		Name string `json:"name"`
		OK   bool   `json:"ok"`
		Text string `json:"text"`
	}
	raw := do(t, "POST", srv.URL+"/api/v1/sources/handoff", `{"code":"`+code+`","cookie":"Cookie: `+tdCookie+`","agent":"Mozilla/5.0 Test","site":"`+site.URL+`/browse.php"}`, 200)
	_ = json.Unmarshal(raw, &out)
	if out.Name != "TD" || !out.OK || hits.Load() == before || strings.Contains(string(raw), "secretpass") {
		t.Fatalf("answer %s, site asked %d times", raw, hits.Load()-before)
	}
	// An old cookie saves, and the answer says the site turned it down.
	code = handoffMake(t, srv.URL, id)
	_ = json.Unmarshal(do(t, "POST", srv.URL+"/api/v1/sources/handoff", `{"code":"`+code+`","cookie":"uid=1; pass=old","agent":"Mozilla/5.0 Test"}`, 200), &out)
	if out.OK || out.Text == "" {
		t.Fatalf("old cookie answer %+v", out)
	}
}

func TestHandoffSiteMatch(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		site string
		ok   bool
	}{{"https://www.torrentday.com/t", true}, {"torrentday.com", true}, {"HTTPS://TorrentDay.com", true}, {"https://evil.com/?torrentday.com", false}, {"https://torrentday.com.evil.com", false}} {
		s := c.site
		if !strings.Contains(s, "://") {
			s = "https://" + s
		}
		if got := sameSite(siteHost(s), siteHost("https://www.torrentday.com")); got != c.ok {
			t.Errorf("%s: %v", c.site, got)
		}
	}
}

// A removed Source's codes go with it; a failed save gives the code back.
func TestHandoffForgetAndPutBack(t *testing.T) {
	t.Parallel()
	srv, _ := sourceServer(t)
	id := handoffSource(t, srv.URL, `{"name":"IPT","format":"site","site":"iptorrents-cookie","api_key":"x"}`)
	code := handoffMake(t, srv.URL, id)
	do(t, "DELETE", srv.URL+"/api/v1/sources/"+id, "", 204)
	do(t, "POST", srv.URL+"/api/v1/sources/handoff", `{"code":"`+code+`","cookie":"a=b"}`, 403)

	var c handoffCodes
	now := time.Now()
	k, _ := c.make(5, domain.Actor{}, now)
	v, _ := c.take(k, now)
	c.putBack(k, v)
	if got, ok := c.take(k, now); !ok || got.source != 5 {
		t.Fatal("code not given back")
	}
	k2, _ := c.make(5, domain.Actor{}, now)
	v2, _ := c.take(k2, now)
	newer, _ := c.make(5, domain.Actor{}, now)
	c.putBack(k2, v2)
	if _, ok := c.take(k2, now); ok {
		t.Fatal("an older code came back over a newer one")
	}
	if _, ok := c.take(newer, now); !ok {
		t.Fatal("newer code lost")
	}
}
