package sources

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
)

// Vault kinds of the secrets an IRC network and its channels keep.
const (
	kindIRCServerPassword   = "irc_server_password"
	kindIRCSASLPassword     = "irc_sasl_password"
	kindIRCNickServPassword = "irc_nickserv_password"
	kindIRCChannelKey       = "irc_channel_key"
	kindIRCInviteCommand    = "irc_invite_command"
)

// openRef reads one secret; a missing ref is an empty value.
func openRef(ctx context.Context, v *secrets.Vault, ref *int64, what string) (string, error) {
	if ref == nil {
		return "", nil
	}
	if v == nil {
		return "", ErrNoVault
	}
	plain, err := v.Get(ctx, *ref)
	if err != nil {
		return "", fmt.Errorf("reading the %s: %w", what, err)
	}
	return plain, nil
}

// networkView is the web app's reading of a network, with its channels.
func networkView(n IRCNetwork, chans []IRCChannel) IRCNetworkView {
	v := IRCNetworkView{ID: n.ID, Name: n.Name, Server: n.Server, TLS: n.TLS, Nick: n.Nick, Username: n.Username, RealName: n.RealName,
		Enabled: n.Enabled, AllowLocal: n.AllowLocal, HasServerPassword: n.ServerPasswordRef != nil, SASLAccount: n.SASLAccount,
		HasSASLPassword: n.SASLPasswordRef != nil, HasNickServPassword: n.NickServPasswordRef != nil, State: n.State,
		LastError: n.LastError, LastEventAt: n.LastEventAt, ConnectedAt: n.ConnectedAt, Channels: []IRCChannelView{}}
	for _, c := range chans {
		v.Channels = append(v.Channels, channelView(c))
	}
	return v
}

func channelView(c IRCChannel) IRCChannelView {
	return IRCChannelView{ID: c.ID, NetworkID: c.NetworkID, Name: c.Name, HasKey: c.KeyRef != nil, HasInviteCommand: c.InviteRef != nil || c.InviteCommand != "",
		Enabled: c.Enabled, Joined: c.Joined, LastError: c.LastError}
}

// channelInvite opens a channel's invite command: from the vault, or the
// plain value of a row saved before it moved there.
func channelInvite(ctx context.Context, v *secrets.Vault, c IRCChannel) (string, error) {
	if c.InviteRef == nil {
		return c.InviteCommand, nil
	}
	return openRef(ctx, v, c.InviteRef, "invite command")
}

// typedInvite is the invite command sent with a channel, trimmed; empty when none was typed.
func typedInvite(in IRCChannelInput) string {
	if in.InviteCommand == nil {
		return ""
	}
	return strings.TrimSpace(*in.InviteCommand)
}

// channelSecretsStored says a channel of the network keeps a key or an invite command.
func channelSecretsStored(chans []IRCChannel) bool {
	for _, c := range chans {
		if c.KeyRef != nil || c.InviteRef != nil || c.InviteCommand != "" {
			return true
		}
	}
	return false
}

// clearChannelSecrets removes a channel's key and invite command, for a
// network whose host changed or whose TLS was turned off.
func clearChannelSecrets(tx *sql.Tx, c *IRCChannel, by domain.Actor) error {
	if !channelSecretsStored([]IRCChannel{*c}) {
		return nil
	}
	if err := dropSecret(tx, &c.KeyRef); err != nil {
		return err
	}
	if err := dropSecret(tx, &c.InviteRef); err != nil {
		return err
	}
	c.InviteCommand = ""
	return updateIRCChannelTx(tx, c, by)
}
