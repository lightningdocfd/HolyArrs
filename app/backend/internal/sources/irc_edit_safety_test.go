package sources

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http/httptest"
	"sync"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func TestIRCPortChangeNeedsPasswordsAgain(t *testing.T) {
	svc, _ := ircRig(t)
	ctx := context.Background()
	n := addNet(t, svc, "Net")
	if _, err := svc.ChangeNetwork(ctx, n.ID, IRCNetworkInput{ServerPassword: "srv-pw"}, domain.System); err != nil {
		t.Fatal(err)
	}
	_, err := svc.ChangeNetwork(ctx, n.ID, IRCNetworkInput{Server: "irc.example.org:7000"}, domain.System)
	if !errors.Is(err, ErrIRCSecretAgain) {
		t.Fatalf("another port: %v", err)
	}
	// The same server written another way is not a move.
	if _, err := svc.ChangeNetwork(ctx, n.ID, IRCNetworkInput{Server: "IRC.Example.org"}, domain.System); err != nil {
		t.Fatalf("same server: %v", err)
	}
	if _, err := svc.ChangeNetwork(ctx, n.ID, IRCNetworkInput{Server: "irc.example.org:7000", ServerPassword: "srv-pw"}, domain.System); err != nil {
		t.Fatal(err)
	}
}

// Two edits of different fields at the same time must both be there after.
func TestIRCEditsMadeTogetherBothStay(t *testing.T) {
	svc, _, n := ruleRig(t)
	ctx := context.Background()
	rule := addRule(t, svc, n.ID, "Tracker")
	for i := 0; i < 20; i++ {
		nick, real := fmt.Sprintf("nick%d", i), fmt.Sprintf("name %d", i)
		name, priority := fmt.Sprintf("Tracker %d", i), 2+i
		var wg sync.WaitGroup
		for _, edit := range []func() error{
			func() error {
				_, err := svc.ChangeNetwork(ctx, n.ID, IRCNetworkInput{Nick: nick}, domain.System)
				return err
			},
			func() error {
				_, err := svc.ChangeNetwork(ctx, n.ID, IRCNetworkInput{RealName: &real}, domain.System)
				return err
			},
			func() error { return svc.SetNetworkState(ctx, n.ID, "failed", "reason "+nick) },
			func() error {
				_, err := svc.ChangeRule(ctx, rule.ID, IRCRuleInput{Name: name}, domain.System)
				return err
			},
			func() error {
				_, err := svc.ChangeRule(ctx, rule.ID, IRCRuleInput{Priority: &priority}, domain.System)
				return err
			},
		} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if err := edit(); err != nil {
					t.Error(err)
				}
			}()
		}
		wg.Wait()
		got, err := svc.GetNetwork(ctx, n.ID)
		if err != nil || got.Nick != nick || got.RealName != real || got.LastError != "reason "+nick {
			t.Fatalf("round %d: network %+v %v", i, got, err)
		}
		r, err := svc.GetRule(ctx, rule.ID)
		if err != nil || r.Name != name || r.Priority != priority {
			t.Fatalf("round %d: rule %q %d %v", i, r.Name, r.Priority, err)
		}
	}
}

func TestIRCStartClearsConnectionStates(t *testing.T) {
	svc, s, n := ruleRig(t)
	ctx := context.Background()
	if err := svc.SetNetworkState(ctx, n.ID, "connected", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE irc_channels SET joined = 1")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := svc.ResetConnectionState(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := svc.GetNetwork(ctx, n.ID)
	if err != nil || got.State != "idle" || len(got.Channels) != 1 || got.Channels[0].Joined {
		t.Fatalf("got %+v %v", got, err)
	}
}

// A vault or store failure while the rules are read again keeps the ones
// already being read; a rule that is gone is dropped.
func TestIRCRulesKeptWhenTheyCannotBeRead(t *testing.T) {
	svc, _, n := ruleRig(t)
	ctx := context.Background()
	v := addRule(t, svc, n.ID, "Tracker")
	rt := &IRCRuntime{Service: svc}
	c := &ircConn{id: n.ID, name: "Net", rt: rt}
	rt.loadRules(ctx, c)
	if len(c.snapshot()) != 1 {
		t.Fatalf("loaded %d rules", len(c.snapshot()))
	}
	vault := svc.Vault
	svc.Vault = nil
	rt.loadRules(ctx, c)
	svc.Vault = vault
	if len(c.snapshot()) != 1 {
		t.Fatal("a rule was dropped because its passkey could not be opened")
	}
	if err := svc.RemoveRule(ctx, v.ID); err != nil {
		t.Fatal(err)
	}
	rt.loadRules(ctx, c)
	if len(c.snapshot()) != 0 {
		t.Fatal("a removed rule is still read")
	}
}

func TestIRCRuleURLRefusesKeysInPathAndQuery(t *testing.T) {
	for url, secret := range map[string]bool{
		"https://t.example/download/{id}":                                       false,
		"https://t.example/download/{id}/{name}.torrent":                        false,
		"https://t.example/rss/download/{id}/{passkey}":                         false,
		"https://t.example/torrents/download2/{id}":                             false,
		"https://t.example/dl/{id}/0123456789abcdef0123456789abcdef":            true,
		"https://t.example/dl/{id}.0123456789abcdef0123456789abcdef/x":          true,
		"https://t.example/dl/Zq7mK2pX9vB4nL8sD1fG5hJ3wR6t/{id}":                true,
		"https://t.example/passkey/abcd1234/{id}":                               true,
		"https://t.example/dl/{id}?torrentpass=abc123":                          true,
		"https://t.example/dl/{id}?pk=abc123":                                   true,
		"https://t.example/dl/{id}?rsskey=abc123":                               true,
		"https://0123456789abcdef0123456789abcdef.example/dl/{id}?pk={passkey}": false,
	} {
		if got := ircURLSecret(url); got != secret {
			t.Errorf("%s: %v", url, got)
		}
	}
}

func TestHandSearchableSkipsIRC(t *testing.T) {
	svc, s, n := ruleRig(t)
	addRule(t, svc, n.ID, "Tracker")
	ok, err := handSearchable(httptest.NewRequest("GET", "/", nil), s)
	if err != nil || ok {
		t.Fatalf("an IRC rule alone can be searched: %v %v", ok, err)
	}
}
