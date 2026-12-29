package sources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

func TestIRCRedactHidesKeys(t *testing.T) {
	const hex = "0123456789abcdef0123456789abcdef"
	for name, line := range map[string]string{
		"stored secret":   "your key is s3cret-value ok",
		"styled secret":   "your key is s3c\x02ret-va\x0304lue",
		"query key":       "https://t.example/dl?id=7&passkey=abc123&x=1",
		"short query key": "https://t.example/dl?pk=abc123",
		"path key":        "https://t.example/passkey/abc123/file.torrent",
		"long path key":   "https://t.example/dl/" + hex + "/file.torrent",
		"address no host": "get /dl/" + hex,
	} {
		got := ircRedact(line, []string{"s3cret-value"})
		for _, bad := range []string{"s3cret", "abc123", hex, "\x02", "\x03"} {
			if strings.Contains(got, bad) {
				t.Errorf("%s: %q still shows %q", name, got, bad)
			}
		}
		if !strings.Contains(got, ircHidden) {
			t.Errorf("%s: nothing hidden in %q", name, got)
		}
	}
	plain := "New: Some.Movie.2024.1080p.WEB-DL.DDP5.1-GRP [4.2 GiB] id=12345 | " + hex + " | https://t.example/details/12345"
	if got := ircRedact(plain, nil); got != plain {
		t.Errorf("an ordinary announce was changed: %q", got)
	}
	// Cut only after hiding, so no part of a secret is left at the edge.
	long := strings.Repeat("a ", ircLogRunes/2-3) + "s3cret-value " + strings.Repeat("b ", 50)
	if got := ircRedact(long, []string{"s3cret-value"}); strings.Contains(got, "s3c") || len([]rune(got)) > ircLogRunes+1 {
		t.Errorf("cut: %q", got)
	}
}

func TestIRCLogKeepsTheLastLines(t *testing.T) {
	r := &IRCRuntime{}
	var first uint64
	for i := 0; i < ircLogLines+5; i++ {
		n := r.addLog(1, "#A", IRCLogEntry{Size: int64(i)})
		if i == 0 {
			first = n
		}
	}
	got := r.Log(1, "#a")
	if len(got) != ircLogLines || got[0].Size != ircLogLines+4 || got[len(got)-1].Size != 5 {
		t.Fatalf("%d lines, %d to %d", len(got), got[0].Size, got[len(got)-1].Size)
	}
	r.setLog(1, first, func(*IRCLogEntry) { t.Error("a line pushed out was changed") })
	r.keepLogs(map[int64]string{2: "other"})
	if len(r.Log(1, "#a")) != 0 {
		t.Fatal("a removed network kept its lines")
	}
}

func TestIRCLogSaysWhatHappened(t *testing.T) {
	x := newIRCFix(t, 0)
	x.setFilter(IRCRuleInput{ExcludeCategories: []string{"XXX*"}})
	x.start()
	x.ready()
	x.srv.announce("#announce", "Somebody", "hello")
	x.srv.announce("#announce", "Bot", "not an announce, key "+testPasskey)
	x.srv.announce("#announce", "Bot", ircCatLine(ircOther, 1, "XXX/HD", ""))
	x.srv.announce("#announce", "Bot", ircCatLine(ircWanted, 2, "Movies/HD", ""))
	x.srv.say(":NickServ!s@services NOTICE #announce :identify first")
	x.srv.say(":Bot!b@h PRIVMSG holy :a private message")
	x.settle(1)
	x.quiet()

	lines := x.rt.Log(x.netID, "#announce")
	var got []string
	for _, l := range lines {
		got = append(got, l.Nick+":"+l.Outcome+":"+l.Filter+":"+l.Result)
		if l.Channel != "#announce" || l.At.IsZero() || strings.Contains(l.Text, testPasskey) {
			t.Errorf("line %+v", l)
		}
	}
	want := "Bot:read::chosen Bot:filtered:category: Bot:no_match:: Somebody:nick::"
	if strings.Join(got, " ") != want {
		t.Fatalf("got %q, want %q", strings.Join(got, " "), want)
	}
	var marked []string
	var whole strings.Builder
	for _, p := range lines[0].Parts {
		whole.WriteString(p.Text)
		if p.Part != "" {
			marked = append(marked, p.Part+"="+p.Text)
		}
	}
	if whole.String() != lines[0].Text || strings.Join(marked, " ") != "title="+ircWanted+" size=4.2 GiB address=2 category=Movies/HD" {
		t.Errorf("parts %q of %q", marked, lines[0].Text)
	}
	if read := lines[0]; read.Title != ircWanted || read.Category != "Movies/HD" || read.Size == 0 || read.Rule != "Tracker" {
		t.Fatalf("read line %+v", read)
	}
}

func TestIRCLogRouteNeedsAStrongSignInAndIsNotStored(t *testing.T) {
	srv, _, _ := ircRoutesServer(t, &fakeIRCRun{})
	id := idOf(t, do(t, "POST", srv.URL+"/api/v1/irc/networks", ircNetBody, http.StatusCreated))
	ch := idOf(t, do(t, "POST", srv.URL+"/api/v1/irc/networks/"+ircID(id)+"/channels", `{"name":"#announce"}`, http.StatusCreated))
	url := srv.URL + "/api/v1/irc/networks/" + ircID(id) + "/channels/" + ircID(ch) + "/log"
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || res.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %q", res.StatusCode, res.Header.Get("Cache-Control"))
	}
	do(t, "GET", srv.URL+"/api/v1/irc/networks/999/channels/1/log", "", http.StatusNotFound)
	do(t, "GET", srv.URL+"/api/v1/irc/networks/"+ircID(id)+"/channels/999/log", "", http.StatusNotFound)
}

// Skipping the sign-in on the local network is not enough to read channel text.
func TestIRCLogRefusesAWeakSignIn(t *testing.T) {
	h := &Handlers{}
	r := httptest.NewRequest(http.MethodGet, "/api/v1/irc/networks/1/log", nil)
	r = r.WithContext(webserver.ContextWith(r.Context(), webserver.Caller{Via: "local_network"}))
	w := httptest.NewRecorder()
	h.ircChannelLog(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

// Turning a channel off leaves it and keeps what is stored for it.
func TestIRCChannelTurnedOffIsLeftAndKept(t *testing.T) {
	x := newIRCFix(t, 0)
	ctx := context.Background()
	c, err := x.svc.AddChannel(ctx, x.netID, IRCChannelInput{Name: "#extra", Key: "chan-key", InviteCommand: ptr("msg Bot letmein {nick}")}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	joined := func() bool {
		for _, ch := range x.network().Channels {
			if ch.ID == c.ID {
				return ch.Joined
			}
		}
		return false
	}
	x.start()
	x.ready()
	waitFor(t, "joined", joined)
	off := false
	v, err := x.svc.ChangeChannel(ctx, c.ID, IRCChannelInput{Enabled: &off}, domain.System)
	if err != nil || v.Enabled || !v.HasKey || !v.HasInviteCommand {
		t.Fatalf("off %+v %v", v, err)
	}
	cfg, err := x.svc.NetworkConfig(ctx, x.netID)
	if err != nil || len(cfg.Channels) != 1 || cfg.Channels[0].Name != "#announce" {
		t.Fatalf("joins %d %v", len(cfg.Channels), err)
	}
	waitFor(t, "a new connection", func() bool { return x.srv.connections() >= 2 })
	x.ready()
	waitFor(t, "left", func() bool { return !joined() })
	on := true
	if _, err := x.svc.ChangeChannel(ctx, c.ID, IRCChannelInput{Enabled: &on}, domain.System); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "joined again", joined)
	cfg, err = x.svc.NetworkConfig(ctx, x.netID)
	if err != nil || len(cfg.Channels) != 2 || cfg.Channels[1].Key != "chan-key" || cfg.Channels[1].InviteCommand == "" {
		t.Fatalf("kept %v", err)
	}
}
