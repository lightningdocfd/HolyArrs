package sources

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
)

func ircRig(t *testing.T) (*IRCService, *database.Store) {
	t.Helper()
	dir := t.TempDir()
	s := openMigrationStore(t, dir)
	key, err := secrets.LoadKey(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	v, err := secrets.Open(context.Background(), s, key)
	if err != nil {
		t.Fatal(err)
	}
	return &IRCService{Store: s, Vault: v}, s
}

func addNet(t *testing.T, svc *IRCService, name string) IRCNetworkView {
	t.Helper()
	v, err := svc.AddNetwork(context.Background(), IRCNetworkInput{Name: name, Server: "irc.example.org", Nick: "holy"}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func addChan(t *testing.T, svc *IRCService, net int64, name string) IRCChannelView {
	t.Helper()
	v, err := svc.AddChannel(context.Background(), net, IRCChannelInput{Name: name}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestIRCNetworkRoundTrip(t *testing.T) {
	svc, s := ircRig(t)
	ctx := context.Background()
	tls := false
	v, err := svc.AddNetwork(ctx, IRCNetworkInput{Name: " Net ", Server: "IRC.Example.org", TLS: &tls, Nick: "holy", SASLAccount: ptr("acct"),
		SASLPassword: "sasl-pw", ServerPassword: "srv-pw", NickServPassword: "ns-pw"}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if v.Name != "Net" || v.Server != "irc.example.org:6667" || v.TLS || !v.Enabled || v.State != "idle" ||
		!v.HasServerPassword || !v.HasSASLPassword || !v.HasNickServPassword || v.SASLAccount != "acct" {
		t.Fatalf("added view: %+v", v)
	}
	got, err := svc.GetNetwork(ctx, v.ID)
	if err != nil || got.Name != "Net" || len(got.Channels) != 0 {
		t.Fatalf("got %+v %v", got, err)
	}
	cfg, err := svc.NetworkConfig(ctx, v.ID)
	if err != nil || cfg.ServerPassword != "srv-pw" || cfg.SASL.Password != "sasl-pw" || cfg.NickServPassword != "ns-pw" || cfg.SASL.Account != "acct" {
		t.Fatalf("config %v", err)
	}
	// Edit: a typed password replaces, an empty one keeps, a flag clears.
	if _, err := svc.ChangeNetwork(ctx, v.ID, IRCNetworkInput{Nick: "holy2", ServerPassword: "srv-2", ClearNickServPassword: true}, domain.System); err != nil {
		t.Fatal(err)
	}
	cfg, _ = svc.NetworkConfig(ctx, v.ID)
	if cfg.Nick != "holy2" || cfg.ServerPassword != "srv-2" || cfg.SASL.Password != "sasl-pw" || cfg.NickServPassword != "" || cfg.Server != "irc.example.org:6667" {
		t.Fatalf("after change: nick %q", cfg.Nick)
	}
	var left int
	if err := s.Read().QueryRow(`SELECT count(*) FROM secrets WHERE kind LIKE 'irc_%'`).Scan(&left); err != nil || left != 2 {
		t.Fatalf("secrets kept %d %v (the replaced and the cleared password must be gone)", left, err)
	}
	// ClearSASL removes the account with its password.
	nv, err := svc.ChangeNetwork(ctx, v.ID, IRCNetworkInput{ClearSASL: true}, domain.System)
	if err != nil || nv.SASLAccount != "" || nv.HasSASLPassword {
		t.Fatalf("clear sasl: %+v %v", nv, err)
	}
	list, err := svc.ListNetworks(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("list %v %v", list, err)
	}
	if err := svc.RemoveNetwork(ctx, v.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Read().QueryRow(`SELECT count(*) FROM secrets WHERE kind LIKE 'irc_%'`).Scan(&left); err != nil || left != 0 {
		t.Fatalf("secrets after remove %d %v", left, err)
	}
	if _, err := svc.GetNetwork(ctx, v.ID); !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("removed network: %v", err)
	}
}


func TestIRCNetworkValidation(t *testing.T) {
	svc, _ := ircRig(t)
	ctx := context.Background()
	addNet(t, svc, "Net")
	bad := map[string]struct {
		in   IRCNetworkInput
		want error
	}{
		"no name":         {IRCNetworkInput{Server: "irc.x", Nick: "a"}, ErrIRCName},
		"long name":       {IRCNetworkInput{Name: strings.Repeat("n", 71), Server: "irc.x", Nick: "a"}, ErrIRCName},
		"name used":       {IRCNetworkInput{Name: "NET", Server: "irc.x", Nick: "a"}, ErrIRCNameUsed},
		"scheme":          {IRCNetworkInput{Name: "A", Server: "irc://irc.x", Nick: "a"}, ErrIRCServer},
		"path":            {IRCNetworkInput{Name: "A", Server: "irc.x/chat", Nick: "a"}, ErrIRCServer},
		"port":            {IRCNetworkInput{Name: "A", Server: "irc.x:99999", Nick: "a"}, ErrIRCServer},
		"empty server":    {IRCNetworkInput{Name: "A", Nick: "a"}, ErrIRCServer},
		"nick space":      {IRCNetworkInput{Name: "A", Server: "irc.x", Nick: "a b"}, ErrIRCConfig},
		"no nick":         {IRCNetworkInput{Name: "A", Server: "irc.x"}, ErrIRCConfig},
		"password lines":  {IRCNetworkInput{Name: "A", Server: "irc.x", Nick: "a", ServerPassword: "x\r\nQUIT"}, ErrIRCConfig},
		"sasl no pw":      {IRCNetworkInput{Name: "A", Server: "irc.x", Nick: "a", SASLAccount: ptr("acct")}, ErrIRCSASL},
		"sasl no account": {IRCNetworkInput{Name: "A", Server: "irc.x", Nick: "a", SASLPassword: "pw"}, ErrIRCSASL},
	}
	for name, c := range bad {
		if _, err := svc.AddNetwork(ctx, c.in, domain.System); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", name, err, c.want)
		}
	}
	// A refused network leaves no secret behind.
	var n int
	if err := svc.Store.Read().QueryRow(`SELECT count(*) FROM secrets WHERE kind LIKE 'irc_%'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("secrets after refused adds: %d %v", n, err)
	}
	if _, err := (&IRCService{Store: svc.Store}).AddNetwork(ctx, IRCNetworkInput{Name: "V", Server: "irc.x", Nick: "a", ServerPassword: "p"}, domain.System); !errors.Is(err, ErrNoVault) {
		t.Fatalf("no vault: %v", err)
	}
}

func TestIRCNetworkHostChangeNeedsPasswordsAgain(t *testing.T) {
	svc, _ := ircRig(t)
	ctx := context.Background()
	v, err := svc.AddNetwork(ctx, IRCNetworkInput{Name: "Net", Server: "irc.one.org", Nick: "a", NickServPassword: "secret-ns"}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ChangeNetwork(ctx, v.ID, IRCNetworkInput{Server: "irc.two.org"}, domain.System); !errors.Is(err, ErrIRCSecretAgain) {
		t.Fatalf("moved host: %v", err)
	}
	if _, err := svc.ChangeNetwork(ctx, v.ID, IRCNetworkInput{Server: "irc.one.org:6667"}, domain.System); err != nil {
		t.Fatalf("same host, another port: %v", err)
	}
	if _, err := svc.ChangeNetwork(ctx, v.ID, IRCNetworkInput{Server: "irc.two.org", NickServPassword: "new-ns"}, domain.System); err != nil {
		t.Fatalf("moved host with the password typed: %v", err)
	}
	if _, err := svc.ChangeNetwork(ctx, v.ID, IRCNetworkInput{Server: "irc.three.org", ClearNickServPassword: true}, domain.System); err != nil {
		t.Fatalf("moved host with the password cleared: %v", err)
	}
}

func TestIRCChannels(t *testing.T) {
	svc, s := ircRig(t)
	ctx := context.Background()
	n := addNet(t, svc, "Net")
	c, err := svc.AddChannel(ctx, n.ID, IRCChannelInput{Name: "#Announce", Key: "chan-key", InviteCommand: ptr("msg Bot invite {nick}")}, domain.System)
	if err != nil || !c.HasKey || !c.Enabled || c.InviteCommand != "msg Bot invite {nick}" {
		t.Fatalf("added %+v %v", c, err)
	}
	for name, in := range map[string]IRCChannelInput{
		"twice":       {Name: "#announce"},
		"folds equal": {Name: "#A[x"},
		"no prefix":   {Name: "announce"},
		"comma":       {Name: "#a,b"},
		"key space":   {Name: "#k", Key: "a b"},
		"invite long": {Name: "#i", InviteCommand: ptr("msg Bot " + strings.Repeat("x", 600))},
	} {
		want := ErrIRCConfig
		if name == "twice" {
			want = ErrIRCChannelUsed
		}
		if name == "no prefix" {
			want = ErrIRCChannelName
		}
		if name == "folds equal" {
			if _, err := svc.AddChannel(ctx, n.ID, IRCChannelInput{Name: "#a{x"}, domain.System); err != nil {
				t.Fatal(err)
			}
			in = IRCChannelInput{Name: "#A[x"}
			want = ErrIRCChannelUsed
		}
		if _, err := svc.AddChannel(ctx, n.ID, in, domain.System); !errors.Is(err, want) {
			t.Errorf("%s: got %v, want %v", name, err, want)
		}
	}
	if _, err := svc.ChangeChannel(ctx, c.ID, IRCChannelInput{Name: "#other"}, domain.System); !errors.Is(err, ErrIRCChannelName) {
		t.Fatalf("rename: %v", err)
	}
	off := false
	if v, err := svc.ChangeChannel(ctx, c.ID, IRCChannelInput{Enabled: &off}, domain.System); err != nil || v.Enabled || !v.HasKey {
		t.Fatalf("disable keeps the key: %+v %v", v, err)
	}
	cfg, err := svc.NetworkConfig(ctx, n.ID)
	if err != nil || len(cfg.Channels) != 1 || cfg.Channels[0].Name != "#a{x" {
		t.Fatalf("a disabled channel is not joined: %+v %v", cfg.Channels, err)
	}
	if v, err := svc.ChangeChannel(ctx, c.ID, IRCChannelInput{ClearKey: true}, domain.System); err != nil || v.HasKey {
		t.Fatalf("clear key: %+v %v", v, err)
	}
	var left int
	if err := s.Read().QueryRow(`SELECT count(*) FROM secrets WHERE kind = 'irc_channel_key'`).Scan(&left); err != nil || left != 0 {
		t.Fatalf("key secrets %d %v", left, err)
	}
	if err := svc.RemoveChannel(ctx, c.ID); err != nil {
		t.Fatal(err)
	}
	got, _ := svc.GetNetwork(ctx, n.ID)
	if len(got.Channels) != 1 {
		t.Fatalf("channels left: %+v", got.Channels)
	}
}

func TestIRCStateWrites(t *testing.T) {
	svc, _ := ircRig(t)
	ctx := context.Background()
	n := addNet(t, svc, "Net")
	c := addChan(t, svc, n.ID, "#a")
	if err := svc.SetNetworkState(ctx, n.ID, "connected", ""); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetChannelState(ctx, c.ID, false, "banned"); err != nil {
		t.Fatal(err)
	}
	got, _ := svc.GetNetwork(ctx, n.ID)
	if got.State != "connected" || got.ConnectedAt == nil || got.LastEventAt == nil || got.Channels[0].LastError != "banned" {
		t.Fatalf("state %+v", got)
	}
	if err := svc.SetNetworkState(ctx, n.ID, "bogus", ""); err == nil {
		t.Fatal("a state outside the check was stored")
	}
	if err := svc.SetNetworkState(ctx, n.ID, "failed", "the server said no"); err != nil {
		t.Fatal(err)
	}
	got, _ = svc.GetNetwork(ctx, n.ID)
	if got.State != "failed" || got.LastError != "the server said no" || got.ConnectedAt == nil {
		t.Fatalf("failed %+v", got)
	}
}

