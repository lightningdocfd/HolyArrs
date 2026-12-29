package sources

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/irc"
)

func secretCount(t *testing.T, s *database.Store, kind string) int {
	t.Helper()
	var n int
	if err := s.Read().QueryRow(`SELECT count(*) FROM secrets WHERE kind = ?`, kind).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// tlsNet is a TLS network with a server password and one channel with a key
// and an invite command.
func tlsNet(t *testing.T, svc *IRCService) (IRCNetworkView, IRCChannelView) {
	t.Helper()
	ctx := context.Background()
	n, err := svc.AddNetwork(ctx, IRCNetworkInput{Name: "Net", Server: "irc.one.org", Nick: "holy", ServerPassword: "srv-secret"}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	c, err := svc.AddChannel(ctx, n.ID, IRCChannelInput{Name: "#announce", Key: "chan-secret", InviteCommand: ptr("msg Bot !invite invite-secret-key")}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	return n, c
}

// Turning TLS off would send the stored passwords and channel secrets in
// clear text, so it needs them typed again, the same as a new host.
func TestIRCTLSOffNeedsSecretsAgain(t *testing.T) {
	svc, s := ircRig(t)
	ctx := context.Background()
	n, _ := tlsNet(t, svc)
	off, on := false, true
	if _, err := svc.ChangeNetwork(ctx, n.ID, IRCNetworkInput{TLS: &off}, domain.System); !errors.Is(err, ErrIRCSecretAgain) {
		t.Fatalf("TLS off alone: %v", err)
	}
	if _, err := svc.ChangeNetwork(ctx, n.ID, IRCNetworkInput{TLS: &off, ServerPassword: "srv-new"}, domain.System); !errors.Is(err, ErrIRCSecretAgain) {
		t.Fatalf("TLS off with the channel secrets still stored: %v", err)
	}
	got, err := svc.GetNetwork(ctx, n.ID)
	if err != nil || !got.TLS || !got.Channels[0].HasKey || !got.Channels[0].HasInviteCommand {
		t.Fatalf("a refused change changed the network: %+v %v", got, err)
	}
	v, err := svc.ChangeNetwork(ctx, n.ID, IRCNetworkInput{TLS: &off, ServerPassword: "srv-new", ClearChannelSecrets: true}, domain.System)
	if err != nil || v.TLS || !v.HasServerPassword || v.Channels[0].HasKey || v.Channels[0].HasInviteCommand {
		t.Fatalf("TLS off with everything typed again: %+v %v", v, err)
	}
	if secretCount(t, s, kindIRCChannelKey) != 0 || secretCount(t, s, kindIRCInviteCommand) != 0 {
		t.Fatal("the channel secrets stayed in the vault")
	}
	// Turning TLS back on sends nothing in clear, so it needs nothing typed.
	if _, err := svc.ChangeNetwork(ctx, n.ID, IRCNetworkInput{TLS: &on}, domain.System); err != nil {
		t.Fatalf("TLS on: %v", err)
	}
	// A network already without TLS keeps its passwords through other edits.
	if _, err := svc.ChangeNetwork(ctx, n.ID, IRCNetworkInput{TLS: &off, ServerPassword: "srv-again"}, domain.System); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ChangeNetwork(ctx, n.ID, IRCNetworkInput{Nick: "other"}, domain.System); err != nil {
		t.Fatalf("an edit that keeps the host and the transport: %v", err)
	}
}

// A new host is refused while a channel keeps a key or an invite command,
// even with every network password typed again.
func TestIRCHostChangeChecksChannelSecrets(t *testing.T) {
	svc, _ := ircRig(t)
	ctx := context.Background()
	n, _ := tlsNet(t, svc)
	if _, err := svc.ChangeNetwork(ctx, n.ID, IRCNetworkInput{Server: "irc.two.org", ServerPassword: "srv-new"}, domain.System); !errors.Is(err, ErrIRCSecretAgain) {
		t.Fatalf("moved with a channel key stored: %v", err)
	}
	v, err := svc.ChangeNetwork(ctx, n.ID, IRCNetworkInput{Server: "irc.two.org", ServerPassword: "srv-new", ClearChannelSecrets: true}, domain.System)
	if err != nil || v.Channels[0].HasKey || v.Channels[0].HasInviteCommand {
		t.Fatalf("moved with the channel secrets cleared: %+v %v", v, err)
	}
	cfg, err := svc.NetworkConfig(ctx, n.ID)
	if err != nil || cfg.Channels[0].Key != "" || cfg.Channels[0].InviteCommand != "" {
		t.Fatalf("the new host would get the old channel secrets: %+v %v", cfg.Channels, err)
	}
}

// An invite command can carry a tracker key, so it is kept in the vault and
// only said to be set.
func TestIRCInviteCommandIsSecret(t *testing.T) {
	svc, s := ircRig(t)
	ctx := context.Background()
	n, c := tlsNet(t, svc)
	if !c.HasInviteCommand {
		t.Fatalf("added %+v", c)
	}
	var plain string
	if err := s.Read().QueryRow(`SELECT invite_command FROM irc_channels WHERE id = ?`, c.ID).Scan(&plain); err != nil || plain != "" {
		t.Fatalf("plain column %q %v", plain, err)
	}
	if secretCount(t, s, kindIRCInviteCommand) != 1 {
		t.Fatal("the invite command is not in the vault")
	}
	cfg, err := svc.NetworkConfig(ctx, n.ID)
	if err != nil || cfg.Channels[0].InviteCommand != "msg Bot !invite invite-secret-key" {
		t.Fatalf("config %+v %v", cfg.Channels, err)
	}
	in := IRCChannelInput{InviteCommand: ptr("msg Bot !invite invite-secret-key")}
	if out := fmt.Sprintf("%v %+v %#v", in, in, in); strings.Contains(out, "invite-secret-key") {
		t.Fatalf("the input prints the invite command: %s", out)
	}
	// Omitted keeps it; empty removes it.
	if v, err := svc.ChangeChannel(ctx, c.ID, IRCChannelInput{}, domain.System); err != nil || !v.HasInviteCommand {
		t.Fatalf("kept %+v %v", v, err)
	}
	if v, err := svc.ChangeChannel(ctx, c.ID, IRCChannelInput{InviteCommand: ptr("")}, domain.System); err != nil || v.HasInviteCommand {
		t.Fatalf("emptied %+v %v", v, err)
	}
	if secretCount(t, s, kindIRCInviteCommand) != 0 {
		t.Fatal("a removed invite command stayed in the vault")
	}

	// A row saved before the vault held invite commands still reads, and a save moves it there.
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE irc_channels SET invite_command = 'msg Bot !invite old-plain-key' WHERE id = ?`, c.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	got, _ := svc.GetNetwork(ctx, n.ID)
	if !got.Channels[0].HasInviteCommand {
		t.Fatal("an older plain invite command is not shown as set")
	}
	if cfg, _ := svc.NetworkConfig(ctx, n.ID); cfg.Channels[0].InviteCommand != "msg Bot !invite old-plain-key" {
		t.Fatalf("older plain invite command not sent: %+v", cfg.Channels)
	}
	if _, err := svc.ChangeChannel(ctx, c.ID, IRCChannelInput{InviteCommand: ptr("msg Bot !invite new-vault-key")}, domain.System); err != nil {
		t.Fatal(err)
	}
	if err := s.Read().QueryRow(`SELECT invite_command FROM irc_channels WHERE id = ?`, c.ID).Scan(&plain); err != nil || plain != "" {
		t.Fatalf("plain column after a save %q %v", plain, err)
	}
	if _, err := svc.ChangeChannel(ctx, c.ID, IRCChannelInput{ClearInviteCommand: true}, domain.System); err != nil {
		t.Fatal(err)
	}
	if secretCount(t, s, kindIRCInviteCommand) != 0 {
		t.Fatal("the clear flag left the invite command")
	}
}

// What the runtime hides from errors covers the invite command, as typed, as
// sent and its key alone, but not the names that say why a join failed.
func TestIRCRedactsInviteCommand(t *testing.T) {
	cfg := irc.Config{Nick: "holynick", ServerPassword: "srv-secret", Channels: []irc.Channel{
		{Name: "#announce", Key: "chan-secret", InviteCommand: "msg Bot !invite invite-secret-key {nick}"},
	}}
	w := &ircWriter{secrets: ircSecretTexts(cfg)}
	got := w.redact("Bot said: !invite invite-secret-key holynick was wrong; key invite-secret-key; srv-secret; #announce")
	for _, leak := range []string{"invite-secret-key", "srv-secret"} {
		if strings.Contains(got, leak) {
			t.Fatalf("%q left in %q", leak, got)
		}
	}
	if !strings.Contains(got, "#announce") {
		t.Fatalf("the channel name was hidden: %q", got)
	}
}

// An address that puts a literal key in a known key parameter is refused:
// the key belongs in the passkey field, behind {passkey}.
func TestIRCRuleURLRefusesLiteralKeys(t *testing.T) {
	for url, bad := range map[string]bool{
		"https://t.example/dl/{id}?passkey={passkey}":           false,
		"https://t.example/dl/{id}?authkey={passkey}&id={id}":   false,
		"https://t.example/dl/{id}?torrent_pass={passkey|raw}":  false,
		"https://t.example/dl/{id}?id={id}&name=abcdef":         false,
		"https://t.example/dl/{id}?key=":                        false,
		"https://t.example/dl/{id}?passkey=abcdef0123":          true,
		"https://t.example/dl/{id}?id={id}&AuthKey=abc":         true,
		"https://t.example/dl/{id}?torrent_pass=x{id}":          true,
		"https://t.example/dl/{id}?a=1;rss_key=abc":             true,
		"https://t.example/dl/{id}?api%5Fkey=abc":               true,
		"https://t.example/dl/{id}?sid=abc#frag":                true,
		"https://t.example/dl/{id}?token=abc&pass={passkey}":    true,
		"https://t.example/dl/{id}/passkey=abcdef?id={id}":      false,
		"https://t.example/dl/{id}?secret=s&auth=a&apikey=k&x=": true,
	} {
		if got := ircURLSecret(url); got != bad {
			t.Errorf("%s: refused %v, want %v", url, got, bad)
		}
	}
	svc, _, n := ruleRig(t)
	def := testRule()
	def.URL = "https://tracker.example/download/{id}?authkey=abc123def&pass={passkey}"
	_, err := svc.AddRule(context.Background(), IRCRuleInput{NetworkID: n.ID, Name: "A", Definition: &def, Passkey: testPasskey}, domain.System)
	if !errors.Is(err, ErrIRCURLSecret) || !strings.Contains(err.Error(), "{passkey}") {
		t.Fatalf("literal key: %v", err)
	}
}
