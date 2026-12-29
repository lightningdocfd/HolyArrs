package sources

import (
	"context"
	"database/sql"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// listIRCNetworks returns every network, oldest first.
func listIRCNetworks(ctx context.Context, q database.Lister) ([]IRCNetwork, error) {
	return database.Select[IRCNetwork](ctx, q, "irc_networks", "1=1 ORDER BY id")
}

// getIRCNetwork returns one network.
func getIRCNetwork(ctx context.Context, q database.Querier, id int64) (IRCNetwork, error) {
	var n IRCNetwork
	err := database.Get(ctx, q, "irc_networks", id, &n)
	return n, err
}

// ircNetworksNamed counts the networks with a name, ignoring case and one id.
func ircNetworksNamed(ctx context.Context, tx *sql.Tx, name string, id int64) (int, error) {
	var n int
	err := tx.QueryRowContext(ctx, "SELECT count(*) FROM irc_networks WHERE name = ? COLLATE NOCASE AND id != ?", name, id).Scan(&n)
	return n, err
}

func insertIRCNetworkTx(tx *sql.Tx, n *IRCNetwork, by domain.Actor) (int64, error) {
	id, err := database.Insert(tx, "irc_networks", n, by)
	if err == nil {
		n.ID = id
	}
	return id, err
}

func updateIRCNetworkTx(tx *sql.Tx, n *IRCNetwork, by domain.Actor) error {
	return database.Update(tx, "irc_networks", n, by)
}

func deleteIRCNetworkTx(ctx context.Context, tx *sql.Tx, id int64) error {
	_, err := tx.ExecContext(ctx, "DELETE FROM irc_networks WHERE id = ?", id)
	return err
}

// setIRCNetworkState records what the connection is doing. The state and the
// reason are the only fields a running connection writes, so it never
// overwrites an edit made meanwhile.
func setIRCNetworkState(ctx context.Context, tx *sql.Tx, id int64, state, reason string, at time.Time) error {
	t := database.FormatTime(at)
	if state == "connected" {
		_, err := tx.ExecContext(ctx, "UPDATE irc_networks SET state = ?, last_error = ?, last_event_at = ?, connected_at = ? WHERE id = ?", state, reason, t, t, id)
		return err
	}
	_, err := tx.ExecContext(ctx, "UPDATE irc_networks SET state = ?, last_error = ?, last_event_at = ? WHERE id = ?", state, reason, t, id)
	return err
}

// listIRCChannels returns the channels of a network in the order they were added.
func listIRCChannels(ctx context.Context, q database.Lister, networkID int64) ([]IRCChannel, error) {
	return database.Select[IRCChannel](ctx, q, "irc_channels", "network_id = ? ORDER BY id", networkID)
}

// getIRCChannel returns one channel.
func getIRCChannel(ctx context.Context, q database.Querier, id int64) (IRCChannel, error) {
	var c IRCChannel
	err := database.Get(ctx, q, "irc_channels", id, &c)
	return c, err
}

// ircChannelsNamed counts the channels of a network with a name, ignoring case and one id.
func ircChannelsNamed(ctx context.Context, tx *sql.Tx, networkID int64, name string, id int64) (int, error) {
	var n int
	err := tx.QueryRowContext(ctx, "SELECT count(*) FROM irc_channels WHERE network_id = ? AND name = ? COLLATE NOCASE AND id != ?", networkID, name, id).Scan(&n)
	return n, err
}

func insertIRCChannelTx(tx *sql.Tx, c *IRCChannel, by domain.Actor) (int64, error) {
	id, err := database.Insert(tx, "irc_channels", c, by)
	if err == nil {
		c.ID = id
	}
	return id, err
}

func updateIRCChannelTx(tx *sql.Tx, c *IRCChannel, by domain.Actor) error {
	return database.Update(tx, "irc_channels", c, by)
}

func deleteIRCChannelTx(ctx context.Context, tx *sql.Tx, id int64) error {
	_, err := tx.ExecContext(ctx, "DELETE FROM irc_channels WHERE id = ?", id)
	return err
}

// setIRCChannelState records whether the channel is joined and why not.
func setIRCChannelState(ctx context.Context, tx *sql.Tx, id int64, joined bool, reason string) error {
	_, err := tx.ExecContext(ctx, "UPDATE irc_channels SET joined = ?, last_error = ? WHERE id = ?", joined, reason, id)
	return err
}

// resetIRCConnectionStates marks every network and channel as not connected.
func resetIRCConnectionStates(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, "UPDATE irc_networks SET state = 'idle' WHERE state IN ('connecting', 'connected')"); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "UPDATE irc_channels SET joined = 0")
	return err
}
