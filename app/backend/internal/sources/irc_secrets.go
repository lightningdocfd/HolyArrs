package sources

import (
	"context"
	"fmt"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
)

// Vault kinds of the secrets an IRC network and its channels keep.
const (
	kindIRCServerPassword   = "irc_server_password"
	kindIRCSASLPassword     = "irc_sasl_password"
	kindIRCNickServPassword = "irc_nickserv_password"
	kindIRCChannelKey       = "irc_channel_key"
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
	return IRCChannelView{ID: c.ID, NetworkID: c.NetworkID, Name: c.Name, HasKey: c.KeyRef != nil, InviteCommand: c.InviteCommand,
		Enabled: c.Enabled, Joined: c.Joined, LastError: c.LastError}
}
