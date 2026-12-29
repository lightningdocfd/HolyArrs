package sources

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"regexp"
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/irc"
)

// Errors for setting up a site from the announce list, shown as they are.
var (
	ErrIRCPreset        = errors.New("that site is not on the list")
	ErrIRCPresetNick    = errors.New("give the nick to join with")
	ErrIRCPresetNetwork = errors.New("this site's IRC server is already added; leave the nick and password empty to use it")
	ErrIRCPresetChannel = errors.New("this site's channel is already added; leave the channel key and invite key empty to use it")
	ErrIRCInviteKey     = errors.New("give the invite key, with no spaces or braces in it")
)

var reIRCInviteKey = regexp.MustCompile(`^[^\s{}]{1,200}$`)

// IRCPresetView is one site of the announce list and what it asks for.
type IRCPresetView struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	About   string   `json:"about"`
	Kinds   []string `json:"kinds"`
	Network string   `json:"network"`
	Server  string   `json:"server"`
	Channel string   `json:"channel"`
	// SignIn is none, nickserv or sasl: how the password is used.
	SignIn     string `json:"sign_in"`
	Passkey    bool   `json:"passkey"`
	InviteKey  bool   `json:"invite_key"`
	ChannelKey bool   `json:"channel_key"`
	// NetworkAdded and ChannelAdded say what is here already and is used as it is.
	NetworkAdded bool `json:"network_added"`
	ChannelAdded bool `json:"channel_added"`
}

// IRCPresetInput is all a person types for a site on the list.
type IRCPresetInput struct {
	Nick     string `json:"nick"`
	Password string `json:"password"`
	// Account is the SASL account when it is not the nick.
	Account    string `json:"account"`
	Passkey    string `json:"passkey"`
	InviteKey  string `json:"invite_key"`
	ChannelKey string `json:"channel_key"`
}

// String and GoString keep the secrets out of anything that prints the input.
func (in IRCPresetInput) String() string {
	return fmt.Sprintf("irc preset input{nick: %q, secrets: %s}", in.Nick,
		setWord(in.Password != "" || in.Passkey != "" || in.InviteKey != "" || in.ChannelKey != ""))
}

// GoString is String for %#v.
func (in IRCPresetInput) GoString() string { return in.String() }

func presetDefinition(p *cards.Announce) irc.Rule {
	def := irc.Rule{
		Channels: []string{p.Channel.Name}, Announcers: slices.Clone(p.Announcers), URL: p.URL,
		SecretFields: slices.Clone(p.SecretFields), AcceptNotice: p.AcceptNotice, MultilineTimeoutMS: p.MultilineTimeoutMS,
	}
	for _, l := range p.Lines {
		def.Lines = append(def.Lines, irc.LinePattern{Pattern: l.Pattern, Optional: l.Optional})
	}
	if len(p.Fields) > 0 {
		def.Fields = map[string]string{}
		for k, v := range p.Fields {
			def.Fields[k] = v
		}
	}
	return def
}

// usablePreset is an entry the reader of this version can run.
func usablePreset(p *cards.Announce) error {
	_, _, err := checkIRCRule(p.Name, presetDefinition(p), []string{p.Channel.Name}, true)
	if err != nil {
		return err
	}
	if _, err := cleanIRCName(p.Name, 70); err != nil {
		return err
	}
	if strings.Contains(p.Channel.InviteCommand, "{passkey}") {
		return ErrIRCRule
	}
	return checkIRCClient(IRCNetwork{Server: p.Network.Server, TLS: true, Nick: "check"},
		[]irc.Channel{{Name: p.Channel.Name, InviteCommand: strings.ReplaceAll(p.Channel.InviteCommand, cards.AnnounceInviteKey, "key")}}, ircClientSecrets{})
}

// presetNetwork is the stored network that already reaches an entry's server.
func presetNetwork(nets []IRCNetwork, p *cards.Announce) (IRCNetwork, bool) {
	server, err := normalizeIRCServer(p.Network.Server, true)
	if err != nil {
		return IRCNetwork{}, false
	}
	i := slices.IndexFunc(nets, func(n IRCNetwork) bool { return n.TLS && n.Server == server })
	if i < 0 {
		return IRCNetwork{}, false
	}
	return nets[i], true
}

// presetMoved says the list now names another server, channel or download host
// than a rule uses. Taking any of them on its own could send a stored password
// or passkey somewhere the person never typed it for.
func presetMoved(r IRCRule, src domain.Source, n IRCNetwork) bool {
	p := cards.Announces()[r.Preset]
	if p == nil {
		return false
	}
	origin, err := ircOrigin(p.URL)
	if err != nil {
		return false
	}
	_, same := presetNetwork([]IRCNetwork{n}, p)
	return !same || origin != src.URL || !channelListed(r.Definition.Channels, p.Channel.Name)
}

// sameDefinition compares two rules apart from their name, which the engine
// takes from the stored rule.
func sameDefinition(a, b irc.Rule) bool {
	a.Name, b.Name = "", ""
	x, errA := json.Marshal(a)
	y, errB := json.Marshal(b)
	return errA == nil && errB == nil && string(x) == string(y)
}

// Presets lists the sites of the announce list this version can set up.
func (s *IRCService) Presets(ctx context.Context) ([]IRCPresetView, error) {
	db := s.Store.Read()
	nets, err := listIRCNetworks(ctx, db)
	if err != nil {
		return nil, err
	}
	out := []IRCPresetView{}
	for _, p := range cards.Announces() {
		if usablePreset(p) != nil {
			continue
		}
		v := IRCPresetView{ID: p.ID, Name: p.Name, About: p.About, Kinds: slices.Clone(p.Kinds), Network: p.Network.Name,
			Server: p.Network.Server, Channel: p.Channel.Name, SignIn: p.Network.SignIn, Passkey: ircUsesPasskey(presetDefinition(p)),
			InviteKey: strings.Contains(p.Channel.InviteCommand, cards.AnnounceInviteKey), ChannelKey: p.Channel.Key}
		if n, ok := presetNetwork(nets, p); ok {
			v.NetworkAdded = true
			chans, err := listIRCChannels(ctx, db, n.ID)
			if err != nil {
				return nil, err
			}
			v.ChannelAdded = slices.ContainsFunc(chans, func(c IRCChannel) bool { return foldIRC(c.Name) == foldIRC(p.Channel.Name) })
		}
		out = append(out, v)
	}
	slices.SortFunc(out, func(a, b IRCPresetView) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.ID, b.ID))
	})
	return out, nil
}

// SetupPreset adds the network, channel and rule of a site on the list. A
// network or channel already there is used as it is. A step that fails takes
// the earlier ones away again.
func (s *IRCService) SetupPreset(ctx context.Context, id string, in IRCPresetInput, by domain.Actor) (_ IRCRuleView, err error) {
	p := cards.Announces()[id]
	if p == nil || usablePreset(p) != nil {
		return IRCRuleView{}, ErrIRCPreset
	}
	def := presetDefinition(p)
	if ircUsesPasskey(def) {
		if in.Passkey == "" {
			return IRCRuleView{}, ErrIRCPasskeyNeeded
		}
		if err := checkPasskey(in.Passkey); err != nil {
			return IRCRuleView{}, err
		}
	} else {
		in.Passkey = ""
	}
	nets, err := listIRCNetworks(ctx, s.Store.Read())
	if err != nil {
		return IRCRuleView{}, err
	}
	n, added := presetNetwork(nets, p)
	nick := strings.TrimSpace(in.Nick)
	if added && (in.Password != "" || in.Account != "" || nick != "" && !strings.EqualFold(nick, n.Nick)) {
		return IRCRuleView{}, ErrIRCPresetNetwork
	}
	if !added && nick == "" {
		return IRCRuleView{}, ErrIRCPresetNick
	}
	var chans []IRCChannel
	if added {
		if chans, err = listIRCChannels(ctx, s.Store.Read(), n.ID); err != nil {
			return IRCRuleView{}, err
		}
	}
	joined := slices.ContainsFunc(chans, func(c IRCChannel) bool { return foldIRC(c.Name) == foldIRC(p.Channel.Name) })
	invite := p.Channel.InviteCommand
	if joined && (in.ChannelKey != "" || in.InviteKey != "") {
		return IRCRuleView{}, ErrIRCPresetChannel
	}
	if !joined && strings.Contains(invite, cards.AnnounceInviteKey) {
		if !reIRCInviteKey.MatchString(in.InviteKey) {
			return IRCRuleView{}, ErrIRCInviteKey
		}
		invite = strings.ReplaceAll(invite, cards.AnnounceInviteKey, in.InviteKey)
	}

	var undo []func()
	defer func() {
		if err != nil {
			for _, f := range slices.Backward(undo) {
				f()
			}
		}
	}()
	// The request may be gone by the time a later step fails.
	clean := context.WithoutCancel(ctx)
	networkID := n.ID
	if !added {
		off := false
		ni := IRCNetworkInput{Name: p.Network.Name, Server: p.Network.Server, Nick: nick, Enabled: &off}
		if slices.ContainsFunc(nets, func(o IRCNetwork) bool { return strings.EqualFold(o.Name, ni.Name) }) {
			ni.Name += " (" + p.ID + ")"
		}
		if in.Password != "" {
			switch p.Network.SignIn {
			case cards.AnnounceSignInSASL:
				account := cmp.Or(strings.TrimSpace(in.Account), nick)
				ni.SASLAccount, ni.SASLPassword = &account, in.Password
			case cards.AnnounceSignInNickServ:
				ni.NickServPassword = in.Password
			}
		}
		v, err := s.AddNetwork(ctx, ni, by)
		if err != nil {
			return IRCRuleView{}, err
		}
		networkID = v.ID
		undo = append(undo, func() {
			if err := s.RemoveNetwork(clean, networkID); err != nil {
				log.Printf("irc: taking back network %d: %v", networkID, err)
			}
		})
	}
	if !joined {
		c, err := s.AddChannel(ctx, networkID, IRCChannelInput{Name: p.Channel.Name, Key: in.ChannelKey, InviteCommand: &invite}, by)
		if err != nil {
			return IRCRuleView{}, err
		}
		if added {
			undo = append(undo, func() {
				if err := s.RemoveChannel(clean, c.ID); err != nil {
					log.Printf("irc: taking back channel %d: %v", c.ID, err)
				}
			})
		}
	}
	rule, err := s.AddRule(ctx, IRCRuleInput{NetworkID: networkID, Name: p.Name, Definition: &def, Passkey: in.Passkey,
		Kinds: slices.Clone(p.Kinds), preset: p.ID}, by)
	if err != nil {
		return IRCRuleView{}, err
	}
	if !added {
		// Added switched off, so it connects once, with everything in place.
		on := true
		if _, err := s.ChangeNetwork(ctx, networkID, IRCNetworkInput{Enabled: &on}, by); err != nil {
			return IRCRuleView{}, err
		}
	}
	return rule, nil
}

// ApplyList brings the lines of every rule set up from the list up to date. A
// rule whose site moved, and one the new entry cannot run, stays as it is.
func (s *IRCService) ApplyList(ctx context.Context) error {
	db := s.Store.Read()
	rules, err := listIRCRules(ctx, db, 0)
	if err != nil {
		return err
	}
	changed := false
	for _, r := range rules {
		p := cards.Announces()[r.Preset]
		if r.Preset == "" || p == nil {
			continue
		}
		var src domain.Source
		if err := database.Get(ctx, db, "sources", r.SourceID, &src); err != nil {
			return err
		}
		n, err := getIRCNetwork(ctx, db, r.NetworkID)
		if err != nil {
			return err
		}
		if presetMoved(r, src, n) {
			continue
		}
		next := presetDefinition(p)
		next.Channels = r.Definition.Channels
		next.Name = r.Name
		if sameDefinition(r.Definition, next) {
			continue
		}
		chans, err := listIRCChannels(ctx, db, r.NetworkID)
		if err != nil {
			return err
		}
		next, origin, err := checkIRCRule(r.Name, next, channelNames(chans), src.SecretRef != nil)
		if err != nil || origin != src.URL {
			log.Printf("announce list: %s: the new entry was not taken for rule %q: %v", p.ID, r.Name, err)
			continue
		}
		err = s.Store.Write(ctx, func(tx *sql.Tx) error {
			// A person may have saved the rule since it was read.
			now, err := getIRCRule(ctx, tx, r.ID)
			if err != nil || now.Preset != r.Preset || !sameDefinition(now.Definition, r.Definition) {
				return err
			}
			now.Definition = next
			changed = true
			return updateIRCRuleTx(tx, &now, domain.System)
		})
		if err != nil {
			return err
		}
	}
	if changed {
		s.changed()
	}
	return nil
}
