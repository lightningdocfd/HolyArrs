package sources

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/irc"
)

// IRCService keeps IRC networks, their channels and the rules that read
// announcements, with each rule's Source. It never opens a connection.
type IRCService struct {
	Store *database.Store
	Vault *secrets.Vault
	// OnChange is called after a network, channel or rule is saved or
	// removed, so the runtime can reconcile. It must not block. Nil: no one.
	OnChange func()
}

// ListNetworks returns every network with its channels.
func (s *IRCService) ListNetworks(ctx context.Context) ([]IRCNetworkView, error) {
	db := s.Store.Read()
	nets, err := listIRCNetworks(ctx, db)
	if err != nil {
		return nil, err
	}
	out := make([]IRCNetworkView, 0, len(nets))
	for _, n := range nets {
		chans, err := listIRCChannels(ctx, db, n.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, networkView(n, chans))
	}
	return out, nil
}

// GetNetwork returns one network with its channels.
func (s *IRCService) GetNetwork(ctx context.Context, id int64) (IRCNetworkView, error) {
	db := s.Store.Read()
	n, err := getIRCNetwork(ctx, db, id)
	if err != nil {
		return IRCNetworkView{}, err
	}
	chans, err := listIRCChannels(ctx, db, id)
	return networkView(n, chans), err
}

// fillNetwork validates in and copies it onto n.
func fillNetwork(in IRCNetworkInput, n *IRCNetwork, isNew bool) error {
	if isNew || strings.TrimSpace(in.Name) != "" {
		name, err := cleanIRCName(in.Name, 70)
		if err != nil {
			return err
		}
		n.Name = name
	}
	if in.TLS != nil {
		n.TLS = *in.TLS
	}
	if isNew || strings.TrimSpace(in.Server) != "" {
		server, err := normalizeIRCServer(in.Server, n.TLS)
		if err != nil {
			return err
		}
		n.Server = server
	}
	if isNew || strings.TrimSpace(in.Nick) != "" {
		n.Nick = strings.TrimSpace(in.Nick)
	}
	if in.Username != nil {
		n.Username = strings.TrimSpace(*in.Username)
	}
	if in.RealName != nil {
		n.RealName = strings.TrimSpace(*in.RealName)
	}
	if in.Enabled != nil {
		n.Enabled = *in.Enabled
	}
	if in.AllowLocal != nil {
		n.AllowLocal = *in.AllowLocal
	}
	if in.SASLAccount != nil {
		n.SASLAccount = strings.TrimSpace(*in.SASLAccount)
	}
	return nil
}

// addNetwork stores a network and sends its passwords to the vault.
func (s *IRCService) addNetwork(ctx context.Context, in IRCNetworkInput, by domain.Actor) (IRCNetworkView, error) {
	n := IRCNetwork{TLS: true, Enabled: true, State: "idle"}
	if err := fillNetwork(in, &n, true); err != nil {
		return IRCNetworkView{}, err
	}
	if in.ClearSASL {
		n.SASLAccount = ""
	}
	if (n.SASLAccount == "") != (in.SASLPassword == "") {
		return IRCNetworkView{}, ErrIRCSASL
	}
	if err := checkIRCClient(n, nil, ircClientSecrets{in.ServerPassword, in.SASLPassword, in.NickServPassword}); err != nil {
		return IRCNetworkView{}, err
	}
	err := s.Store.Write(ctx, func(tx *sql.Tx) error {
		if used, err := ircNetworksNamed(ctx, tx, n.Name, 0); err != nil {
			return err
		} else if used > 0 {
			return ErrIRCNameUsed
		}
		if err := putSecret(tx, s.Vault, &n.ServerPasswordRef, kindIRCServerPassword, in.ServerPassword, by); err != nil {
			return err
		}
		if err := putSecret(tx, s.Vault, &n.SASLPasswordRef, kindIRCSASLPassword, in.SASLPassword, by); err != nil {
			return err
		}
		if err := putSecret(tx, s.Vault, &n.NickServPasswordRef, kindIRCNickServPassword, in.NickServPassword, by); err != nil {
			return err
		}
		_, err := insertIRCNetworkTx(tx, &n, by)
		return err
	})
	if err != nil {
		return IRCNetworkView{}, err
	}
	return networkView(n, nil), nil
}

// changeNetwork saves a network. A stored password or key is never sent to a
// new server, or without TLS, because of an edit alone: a changed host or port,
// or TLS turned off, needs each password typed again and the channel secrets removed.
func (s *IRCService) changeNetwork(ctx context.Context, id int64, in IRCNetworkInput, by domain.Actor) (IRCNetworkView, error) {
	var n IRCNetwork
	var chans []IRCChannel
	// Read and written in one transaction, so an edit made meanwhile, or a
	// state the connection records, is not written over with an older copy.
	err := s.Store.Write(ctx, func(tx *sql.Tx) (err error) {
		if n, err = getIRCNetwork(ctx, tx, id); err != nil {
			return err
		}
		old := n
		if err := fillNetwork(in, &n, false); err != nil {
			return err
		}
		if in.ClearSASL {
			n.SASLAccount = ""
		}
		if chans, err = listIRCChannels(ctx, tx, id); err != nil {
			return err
		}
		// Another port can be another service, so it counts as a new server.
		exposed := !strings.EqualFold(n.Server, old.Server) || old.TLS && !n.TLS
		again := func(ref *int64, typed string, clear bool) bool { return exposed && ref != nil && typed == "" && !clear }
		if again(n.ServerPasswordRef, in.ServerPassword, in.ClearServerPassword) || again(n.SASLPasswordRef, in.SASLPassword, in.ClearSASL) ||
			again(n.NickServPasswordRef, in.NickServPassword, in.ClearNickServPassword) ||
			exposed && !in.ClearChannelSecrets && channelSecretsStored(chans) {
			return ErrIRCSecretAgain
		}
		hasSASLPassword := n.SASLPasswordRef != nil && !in.ClearSASL || in.SASLPassword != ""
		if (n.SASLAccount != "") != hasSASLPassword {
			return ErrIRCSASL
		}
		var names []irc.Channel
		for _, c := range chans {
			ch := irc.Channel{Name: c.Name}
			if !in.ClearChannelSecrets {
				if ch.InviteCommand, err = channelInvite(ctx, s.Vault, c); err != nil {
					return err
				}
			}
			names = append(names, ch)
		}
		if err := checkIRCClient(n, names, ircClientSecrets{in.ServerPassword, in.SASLPassword, in.NickServPassword}); err != nil {
			return err
		}
		if used, err := ircNetworksNamed(ctx, tx, n.Name, n.ID); err != nil {
			return err
		} else if used > 0 {
			return ErrIRCNameUsed
		}
		if in.ClearServerPassword && in.ServerPassword == "" {
			if err := dropSecret(tx, &n.ServerPasswordRef); err != nil {
				return err
			}
		}
		if in.ClearSASL {
			if err := dropSecret(tx, &n.SASLPasswordRef); err != nil {
				return err
			}
		}
		if in.ClearNickServPassword && in.NickServPassword == "" {
			if err := dropSecret(tx, &n.NickServPasswordRef); err != nil {
				return err
			}
		}
		if err := putSecret(tx, s.Vault, &n.ServerPasswordRef, kindIRCServerPassword, in.ServerPassword, by); err != nil {
			return err
		}
		if err := putSecret(tx, s.Vault, &n.SASLPasswordRef, kindIRCSASLPassword, in.SASLPassword, by); err != nil {
			return err
		}
		if err := putSecret(tx, s.Vault, &n.NickServPasswordRef, kindIRCNickServPassword, in.NickServPassword, by); err != nil {
			return err
		}
		if in.ClearChannelSecrets {
			for i := range chans {
				if err := clearChannelSecrets(tx, &chans[i], by); err != nil {
					return err
				}
			}
		}
		return updateIRCNetworkTx(tx, &n, by)
	})
	if err != nil {
		return IRCNetworkView{}, err
	}
	return networkView(n, chans), nil
}

// removeNetwork deletes a network with its channels, rules, the rules' Sources and all their secrets.
func (s *IRCService) removeNetwork(ctx context.Context, id int64) error {
	db := s.Store.Read()
	if _, err := getIRCNetwork(ctx, db, id); err != nil {
		return err
	}
	rules, err := listIRCRules(ctx, db, id)
	if err != nil {
		return err
	}
	for _, r := range rules {
		if err := Remove(ctx, s.Store, r.SourceID); err != nil {
			return err
		}
	}
	return s.Store.Write(ctx, func(tx *sql.Tx) error {
		n, err := getIRCNetwork(ctx, tx, id)
		if err != nil {
			return err
		}
		chans, err := listIRCChannels(ctx, tx, id)
		if err != nil {
			return err
		}
		for _, c := range chans {
			if err := dropSecret(tx, &c.KeyRef); err != nil {
				return err
			}
			if err := dropSecret(tx, &c.InviteRef); err != nil {
				return err
			}
		}
		for _, ref := range []**int64{&n.ServerPasswordRef, &n.SASLPasswordRef, &n.NickServPasswordRef} {
			if err := dropSecret(tx, ref); err != nil {
				return err
			}
		}
		return deleteIRCNetworkTx(ctx, tx, id)
	})
}

// addChannel adds a channel to a network.
func (s *IRCService) addChannel(ctx context.Context, networkID int64, in IRCChannelInput, by domain.Actor) (IRCChannelView, error) {
	db := s.Store.Read()
	n, err := getIRCNetwork(ctx, db, networkID)
	if err != nil {
		return IRCChannelView{}, err
	}
	c := IRCChannel{NetworkID: networkID, Name: strings.TrimSpace(in.Name), Enabled: true}
	if in.Enabled != nil {
		c.Enabled = *in.Enabled
	}
	invite := typedInvite(in)
	if err := checkChannels(ctx, s.Store.Read(), n, c, in.Key, invite); err != nil {
		return IRCChannelView{}, err
	}
	err = s.Store.Write(ctx, func(tx *sql.Tx) error {
		if used, err := ircChannelsNamed(ctx, tx, networkID, c.Name, 0); err != nil {
			return err
		} else if used > 0 {
			return ErrIRCChannelUsed
		}
		if err := putSecret(tx, s.Vault, &c.KeyRef, kindIRCChannelKey, in.Key, by); err != nil {
			return err
		}
		if err := putSecret(tx, s.Vault, &c.InviteRef, kindIRCInviteCommand, invite, by); err != nil {
			return err
		}
		_, err := insertIRCChannelTx(tx, &c, by)
		return err
	})
	if err != nil {
		return IRCChannelView{}, err
	}
	return channelView(c), nil
}

// checkChannels has the engine accept the network's channels with c added or
// changed. Only the typed key and invite command are checked: the stored ones
// were checked when they were saved, and opening them here would not change
// the answer.
func checkChannels(ctx context.Context, q database.Lister, n IRCNetwork, c IRCChannel, key, invite string) error {
	others, err := listIRCChannels(ctx, q, n.ID)
	if err != nil {
		return err
	}
	var all []irc.Channel
	for _, o := range others {
		if o.ID != c.ID && foldIRC(o.Name) == foldIRC(c.Name) {
			return ErrIRCChannelUsed
		}
		if o.ID != c.ID {
			all = append(all, irc.Channel{Name: o.Name})
		}
	}
	all = append(all, irc.Channel{Name: c.Name, Key: key, InviteCommand: invite})
	if c.Name == "" || !strings.ContainsAny(c.Name[:1], "#&+!") {
		return ErrIRCChannelName
	}
	return checkIRCClient(n, all, ircClientSecrets{})
}

// changeChannel saves a channel. Its name is fixed.
func (s *IRCService) changeChannel(ctx context.Context, id int64, in IRCChannelInput, by domain.Actor) (IRCChannelView, error) {
	var c IRCChannel
	invite := typedInvite(in)
	err := s.Store.Write(ctx, func(tx *sql.Tx) (err error) {
		if c, err = getIRCChannel(ctx, tx, id); err != nil {
			return err
		}
		if name := strings.TrimSpace(in.Name); name != "" && name != c.Name {
			return ErrIRCChannelName
		}
		n, err := getIRCNetwork(ctx, tx, c.NetworkID)
		if err != nil {
			return err
		}
		if in.Enabled != nil {
			c.Enabled = *in.Enabled
		}
		if err := checkChannels(ctx, tx, n, c, in.Key, invite); err != nil {
			return err
		}
		if in.ClearKey && in.Key == "" {
			if err := dropSecret(tx, &c.KeyRef); err != nil {
				return err
			}
		}
		if err := putSecret(tx, s.Vault, &c.KeyRef, kindIRCChannelKey, in.Key, by); err != nil {
			return err
		}
		if in.ClearInviteCommand || in.InviteCommand != nil {
			// A typed one replaces the stored one; an empty one or the flag removes it.
			c.InviteCommand = ""
			if err := dropSecret(tx, &c.InviteRef); err != nil {
				return err
			}
		}
		if err := putSecret(tx, s.Vault, &c.InviteRef, kindIRCInviteCommand, invite, by); err != nil {
			return err
		}
		return updateIRCChannelTx(tx, &c, by)
	})
	if err != nil {
		return IRCChannelView{}, err
	}
	return channelView(c), nil
}

// removeChannel deletes a channel and its key. A channel a rule reads stays.
func (s *IRCService) removeChannel(ctx context.Context, id int64) error {
	db := s.Store.Read()
	c, err := getIRCChannel(ctx, db, id)
	if err != nil {
		return err
	}
	rules, err := listIRCRules(ctx, db, c.NetworkID)
	if err != nil {
		return err
	}
	if len(ircRulesUsingChannel(rules, c.Name)) > 0 {
		return ErrIRCChannelInUse
	}
	return s.Store.Write(ctx, func(tx *sql.Tx) error {
		if err := dropSecret(tx, &c.KeyRef); err != nil {
			return err
		}
		if err := dropSecret(tx, &c.InviteRef); err != nil {
			return err
		}
		return deleteIRCChannelTx(ctx, tx, id)
	})
}

// SetNetworkState records what a connection is doing, for the runtime.
func (s *IRCService) SetNetworkState(ctx context.Context, id int64, state, reason string) error {
	return s.Store.Write(ctx, func(tx *sql.Tx) error {
		return setIRCNetworkState(ctx, tx, id, state, reason, time.Now().UTC())
	})
}

// ResetConnectionState clears what an earlier run recorded about connections
// that no longer exist.
func (s *IRCService) ResetConnectionState(ctx context.Context) error {
	return s.Store.Write(ctx, func(tx *sql.Tx) error { return resetIRCConnectionStates(ctx, tx) })
}

// SetChannelState records whether a channel is joined, for the runtime.
func (s *IRCService) SetChannelState(ctx context.Context, id int64, joined bool, reason string) error {
	return s.Store.Write(ctx, func(tx *sql.Tx) error { return setIRCChannelState(ctx, tx, id, joined, reason) })
}

// NoteAnnounce records that a rule read an announce, or why it could not, for the runtime.
func (s *IRCService) NoteAnnounce(ctx context.Context, ruleID int64, reason string) error {
	return s.Store.Write(ctx, func(tx *sql.Tx) error { return noteIRCAnnounce(ctx, tx, ruleID, time.Now().UTC(), reason) })
}

// NoteAnnounces records the kept notes of several rules in one write, for the runtime.
func (s *IRCService) NoteAnnounces(ctx context.Context, notes map[int64]announceNote) error {
	return s.Store.Write(ctx, func(tx *sql.Tx) error {
		for id, n := range notes {
			if err := noteIRCAnnounce(ctx, tx, id, n.at, n.reason); err != nil {
				return err
			}
		}
		return nil
	})
}
