package sources

import (
	"context"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func TestIRCAnnounceChoosesAndGrabs(t *testing.T) {
	x := newIRCFix(t, 0)
	x.start()
	x.ready()
	x.srv.announce("#announce", "Bot", ircLine(ircWanted, 77, " FL"))
	x.settle(1)

	calls := x.chosenCalls()
	rel := relByName(t, x.f, ircWanted)
	if len(calls) != 1 || calls[0].slot != x.f.slotID || calls[0].release != rel.ID {
		t.Fatalf("OnChosen %v for release %d", calls, rel.ID)
	}
	if rel.FoundBy != "feed" || rel.State != "chosen" || rel.SourceID != x.srcID || rel.Protocol != "torrent" || rel.Size == 0 {
		t.Fatalf("release %+v", rel)
	}
	if sl := slotState(t, x.f); sl.State != mediafiles.SlotChosen {
		t.Fatalf("slot %s", sl.State)
	}
	// The stored link hides the passkey; the grab path puts it back.
	if strings.Contains(rel.LinkRef, testPasskey) || !strings.Contains(rel.LinkRef, "tracker.example/download/77") {
		t.Fatalf("stored link %q", rel.LinkRef)
	}
	link, err := GrabLink(context.Background(), x.f.s, x.svc.Vault, rel)
	if err != nil || !strings.Contains(link, "pass="+testPasskey) {
		t.Fatalf("revealed link %q %v", link, err)
	}
	waitFor(t, "rule note", func() bool {
		rs, _ := x.svc.ListRules(context.Background(), x.netID)
		return len(rs) == 1 && rs[0].LastAnnounceAt != nil
	})
}

func TestIRCRepeatedAnnounceIsOneGrab(t *testing.T) {
	x := newIRCFix(t, 0)
	x.start()
	x.ready()
	x.srv.announce("#announce", "Bot", ircLine(ircWanted, 77, ""))
	x.settle(1)
	x.srv.announce("#announce", "Bot", ircLine(ircWanted, 77, ""))
	x.srv.announce("#announce", "Bot", ircLine(ircWanted, 78, " FL"))
	x.settle(3)
	if got := len(x.chosenCalls()); got != 1 {
		t.Fatalf("OnChosen called %d times", got)
	}
	if n := x.releaseCount(ircWanted); n != 1 {
		t.Fatalf("%d stored releases", n)
	}
}

func TestIRCUnwantedAnnounceIsNotStored(t *testing.T) {
	x := newIRCFix(t, 0)
	x.start()
	x.ready()
	x.srv.announce("#announce", "Bot", ircLine("Some.Other.Show.S01E01.1080p.WEB-GROUP", 1, ""))
	x.srv.announce("#announce", "Stranger", ircLine(ircWanted, 2, ""))
	x.srv.announce("#other", "Bot", ircLine(ircWanted, 3, ""))
	x.settle(1)
	x.srv.say(":srv PING :sync")
	waitFor(t, "pong", func() bool { return x.srv.saw("PONG") })
	var n int
	_ = x.f.s.Read().QueryRow("SELECT count(*) FROM releases").Scan(&n)
	if n != 0 || len(x.chosenCalls()) != 0 {
		t.Fatalf("%d releases stored, %d chosen", n, len(x.chosenCalls()))
	}
}

func TestIRCPasskeyStaysOutOfLogsAndStore(t *testing.T) {
	x := newIRCFix(t, 0)
	x.start()
	x.ready()
	x.srv.announce("#announce", "Bot", ircLine(ircWanted, 77, " FL"))
	x.settle(1)
	// A broken announce goes to the rule's note, still without the passkey.
	x.srv.announce("#announce", "Bot", ircLine("", 5, ""))
	x.srv.say(":srv PING :sync")
	waitFor(t, "pong", func() bool { return x.srv.saw("PONG") })
	if where := x.dbHolds(testPasskey); where != "" {
		t.Fatalf("the passkey is stored in %s", where)
	}
	if strings.Contains(x.logs.String(), testPasskey) {
		t.Fatal("the passkey is in the log")
	}
	if strings.Contains(x.logs.String(), "%00passkey%00") {
		t.Fatal("the passkey marker is in the log")
	}
}

func TestIRCSourceLimitHoldsBackGrabs(t *testing.T) {
	x := newIRCFix(t, 0)
	exec(t, x.f, `UPDATE sources SET limits = json_set(limits, '$.grabs_per_window', 1, '$.window_seconds', 3600) WHERE id = ?`, x.srcID)
	x.start()
	x.ready()
	x.srv.announce("#announce", "Bot", ircLine(ircWanted, 1, ""))
	x.settle(1)
	if len(x.chosenCalls()) != 1 {
		t.Fatalf("first announce: chosen %v", x.chosenCalls())
	}
	// The Slot looks again, as after a failed download; the Source has used its one pick for the hour.
	exec(t, x.f, `UPDATE slots SET state = 'wanted'`)
	x.srv.announce("#announce", "Bot", ircLine(ircOther, 2, ""))
	x.settle(2)
	if got := len(x.chosenCalls()); got != 1 {
		t.Fatalf("a second pick went past the limit: %d", got)
	}
}

func TestIRCReconnectsAfterDrop(t *testing.T) {
	x := newIRCFix(t, 0)
	x.start()
	x.ready()
	x.srv.dropAll()
	waitFor(t, "second connection", func() bool { return x.srv.connections() >= 2 })
	x.ready()
	x.srv.announce("#announce", "Bot", ircLine(ircWanted, 77, ""))
	x.settle(1)
	if len(x.chosenCalls()) != 1 {
		t.Fatalf("chosen %v", x.chosenCalls())
	}
}

func TestIRCJoinFailureIsShown(t *testing.T) {
	x := newIRCFix(t, 0)
	x.srv.joinFail["#announce"] = "474 holy #announce :Cannot join channel (+b)"
	x.start()
	waitFor(t, "join failure", func() bool {
		for _, c := range x.network().Channels {
			if strings.Contains(c.LastError, "could not join") && strings.Contains(c.LastError, "Cannot join") && !c.Joined {
				return true
			}
		}
		return false
	})
	if x.network().State != "connected" {
		t.Fatalf("state %s", x.network().State)
	}
}

func TestIRCRemoveNetworkStopsEverything(t *testing.T) {
	x := newIRCFix(t, 0)
	// Start with the network off so the baseline holds only the runtime itself.
	no := false
	if _, err := x.svc.ChangeNetwork(context.Background(), x.netID, IRCNetworkInput{Enabled: &no}, domain.System); err != nil {
		t.Fatal(err)
	}
	x.start()
	time.Sleep(50 * time.Millisecond)
	base := runtime.NumGoroutine()
	yes := true
	if _, err := x.svc.ChangeNetwork(context.Background(), x.netID, IRCNetworkInput{Enabled: &yes}, domain.System); err != nil {
		t.Fatal(err)
	}
	x.ready()
	if x.rt.Running() != 1 || x.srv.connected() != 1 {
		t.Fatalf("running %d connected %d", x.rt.Running(), x.srv.connected())
	}
	if err := x.svc.RemoveNetwork(context.Background(), x.netID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "network stopped", func() bool { return x.rt.Running() == 0 && x.srv.connected() == 0 })
	waitFor(t, "goroutines to end", func() bool { return runtime.NumGoroutine() <= base })
}

func TestIRCEditedNetworkReconnectsAndKeepsOthers(t *testing.T) {
	x := newIRCFix(t, 0)
	x.start()
	x.ready()
	n := x.srv.connections()
	// A rule edit swaps its matcher without a new connection.
	def := ircAnnounceRule()
	def.URL = "https://tracker.example/get/{id}?pass={passkey}"
	if _, err := x.svc.ChangeRule(context.Background(), x.ruleID, IRCRuleInput{Definition: &def}, domain.System); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the edited rule to load", func() bool {
		x.rt.mu.Lock()
		c := x.rt.nets[x.netID]
		x.rt.mu.Unlock()
		rules := c.snapshot()
		return len(rules) == 1 && strings.Contains(rules[0].Rule.Definition.URL, "/get/")
	})
	x.srv.announce("#announce", "Bot", ircLine(ircWanted, 9, ""))
	x.settle(1)
	if rel := relByName(t, x.f, ircWanted); !strings.Contains(rel.LinkRef, "tracker.example/get/9") {
		t.Fatalf("edited rule not used: %q", rel.LinkRef)
	}
	if x.srv.connections() != n {
		t.Fatalf("a rule edit reconnected (%d to %d connections)", n, x.srv.connections())
	}
	// A nick change needs a new connection.
	if _, err := x.svc.ChangeNetwork(context.Background(), x.netID, IRCNetworkInput{Nick: "holy2"}, domain.System); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "reconnect", func() bool { return x.srv.connections() == n+1 && x.network().State == "connected" })
}

func TestIRCFeatureOffStartsNothing(t *testing.T) {
	x := newIRCFix(t, 0)
	x.enabled.set(false)
	x.start()
	time.Sleep(150 * time.Millisecond)
	if x.srv.connections() != 0 || x.rt.Running() != 0 {
		t.Fatalf("connections %d running %d", x.srv.connections(), x.rt.Running())
	}
	x.enabled.set(true)
	x.rt.Notify()
	x.ready()
	x.enabled.set(false)
	x.rt.Notify()
	waitFor(t, "stopped again", func() bool { return x.rt.Running() == 0 && x.srv.connected() == 0 })
	waitFor(t, "state stopped", func() bool { return x.network().State == "stopped" })
}

func TestIRCSlowGrabDoesNotBlockReader(t *testing.T) {
	x := newIRCFix(t, 2)
	gate := make(chan struct{})
	x.mu.Lock()
	x.gate = gate
	x.mu.Unlock()
	x.start()
	x.ready()
	x.srv.announce("#announce", "Bot", ircLine(ircWanted, 1, ""))
	waitFor(t, "first grab to start", func() bool { return len(x.chosenCalls()) == 1 })
	// The worker is stuck inside OnChosen; the reader must still take lines.
	for i := 2; i < 30; i++ {
		x.srv.announce("#announce", "Bot", ircLine(ircOther+string(rune('A'+i)), i, ""))
	}
	waitFor(t, "drops counted", func() bool { return x.rt.Dropped() > 0 })
	x.srv.say(":srv PING :alive")
	waitFor(t, "ping answered", func() bool { return x.srv.saw("PONG") })
	if !strings.Contains(x.logs.String(), "queue is full") {
		t.Fatal("no log line for the dropped announces")
	}
	close(gate)
	x.stop()
}

func TestIRCHostileLinesDoNotCrash(t *testing.T) {
	x := newIRCFix(t, 0)
	x.start()
	x.ready()
	long := strings.Repeat("A", 20000)
	for _, l := range []string{
		"New: " + long + " [4 GiB] id=1",
		"New: a\x00b [4 GiB] id=2",
		"New: \xff\xfe\xfd [4 GiB] id=3",
		"New: %00passkey%00 [4 GiB] id=4",
		"New: Title [99999999999999999999 PiB] id=5",
		"New: Title [-1 GiB] id=6",
		"New: Title [4 GiB] id=" + strings.Repeat("9", 5000),
		"New: ( [4 GiB] id=7 \x01ACTION\x01",
		"",
		"\x02\x0304New:\x0f Title [4 GiB] id=8",
	} {
		x.srv.announce("#announce", "Bot", l)
	}
	x.srv.say(":Bot!b@h NOTICE #announce :" + ircLine(ircWanted, 11, ""))
	x.srv.say(":Bot PRIVMSG")
	x.srv.say(":!@ PRIVMSG #announce :New: x [1 GiB] id=3")
	x.srv.say("PRIVMSG #announce :" + ircLine(ircWanted, 12, ""))
	x.srv.say(":srv PING :alive")
	waitFor(t, "ping answered", func() bool { return x.srv.saw("PONG") })
	// A good announce afterwards still works.
	x.srv.announce("#announce", "Bot", ircLine(ircWanted, 99, ""))
	waitFor(t, "chosen", func() bool { return len(x.chosenCalls()) == 1 })
	if x.network().State != "connected" {
		t.Fatalf("state %s", x.network().State)
	}
}

func TestIRCPolicyDenialIsFatal(t *testing.T) {
	x := newIRCFix(t, 0)
	// The default policy refuses a loopback server unless the network is allowed to use the local network.
	no := false
	if _, err := x.svc.ChangeNetwork(context.Background(), x.netID, IRCNetworkInput{AllowLocal: &no}, domain.System); err != nil {
		t.Fatal(err)
	}
	x.rt.Dial = nil
	x.start()
	waitFor(t, "failed state", func() bool {
		v := x.network()
		return v.State == "failed" && strings.Contains(v.LastError, "network policy")
	})
	time.Sleep(100 * time.Millisecond)
	if x.srv.connections() != 0 {
		t.Fatal("connected to a refused address")
	}
	// The stage stays up and quiet instead of restarting against the same refusal.
	if st, ok := x.rt.Registry.Get(jobsStage(x.netID)); !ok || st.Restarts != 0 {
		t.Fatalf("stage %+v %v", st, ok)
	}
	yes := true
	if _, err := x.svc.ChangeNetwork(context.Background(), x.netID, IRCNetworkInput{AllowLocal: &yes}, domain.System); err != nil {
		t.Fatal(err)
	}
	x.ready()
}

func TestIRCBadCertificateIsShownAndRetried(t *testing.T) {
	x := newIRCFix(t, 0)
	ts := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	ts.TLS = &tls.Config{MinVersion: tls.VersionTLS12}
	ts.StartTLS()
	t.Cleanup(ts.Close)
	yes := true
	if _, err := x.svc.ChangeNetwork(context.Background(), x.netID, IRCNetworkInput{Server: strings.TrimPrefix(ts.URL, "https://"), TLS: &yes}, domain.System); err != nil {
		t.Fatal(err)
	}
	x.start()
	waitFor(t, "failed state", func() bool {
		v := x.network()
		return v.State == "failed" && strings.Contains(v.LastError, "certificate")
	})
	// It stays failed while it waits, and the loop is still the one that started.
	if st, ok := x.rt.Registry.Get(jobsStage(x.netID)); !ok || st.Restarts != 0 {
		t.Fatalf("stage %+v %v", st, ok)
	}
}

func TestIRCSecretsNeverReachState(t *testing.T) {
	x := newIRCFix(t, 0)
	pw := "server-pw-5150"
	if _, err := x.svc.ChangeNetwork(context.Background(), x.netID, IRCNetworkInput{ServerPassword: pw}, domain.System); err != nil {
		t.Fatal(err)
	}
	x.start()
	x.ready()
	x.srv.dropAll()
	waitFor(t, "second connection", func() bool { return x.srv.connections() >= 2 })
	x.ready()
	if !x.srv.saw("PASS " + pw) {
		t.Fatal("the server password was not sent")
	}
	if where := x.dbHolds(pw); where != "" {
		t.Fatalf("the server password is stored in %s", where)
	}
	if strings.Contains(x.logs.String(), pw) {
		t.Fatal("the server password is in the log")
	}
}
