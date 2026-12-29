package sources

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/irc"
)

// NetworkConfig builds the engine's settings for one network with its
// passwords opened from the vault, so the value it returns holds secrets: the
// caller must not log it or keep it past the connection. Only enabled
// channels are joined. The caller sets the dial function and the callbacks.
func (s *IRCService) NetworkConfig(ctx context.Context, id int64) (irc.Config, error) {
	db := s.Store.Read()
	n, err := getIRCNetwork(ctx, db, id)
	if err != nil {
		return irc.Config{}, err
	}
	cfg := irc.Config{Server: n.Server, TLS: n.TLS, Nick: n.Nick, User: n.Username, RealName: n.RealName, SASL: irc.SASL{Account: n.SASLAccount}}
	if cfg.ServerPassword, err = openRef(ctx, s.Vault, n.ServerPasswordRef, "server password"); err != nil {
		return irc.Config{}, err
	}
	if cfg.SASL.Password, err = openRef(ctx, s.Vault, n.SASLPasswordRef, "SASL password"); err != nil {
		return irc.Config{}, err
	}
	if cfg.NickServPassword, err = openRef(ctx, s.Vault, n.NickServPasswordRef, "NickServ password"); err != nil {
		return irc.Config{}, err
	}
	chans, err := listIRCChannels(ctx, db, id)
	if err != nil {
		return irc.Config{}, err
	}
	for _, c := range chans {
		if !c.Enabled {
			continue
		}
		key, err := openRef(ctx, s.Vault, c.KeyRef, "channel key")
		if err != nil {
			return irc.Config{}, err
		}
		invite, err := channelInvite(ctx, s.Vault, c)
		if err != nil {
			return irc.Config{}, err
		}
		cfg.Channels = append(cfg.Channels, irc.Channel{Name: c.Name, Key: key, InviteCommand: invite})
	}
	return cfg, nil
}

// IRCRuntimeRule is an enabled rule ready to read announces: its matcher, its
// Source, and the passkey, which stays inside and is reached only through Link
// and Keys.
type IRCRuntimeRule struct {
	Rule    IRCRule
	Source  domain.Source
	Matcher *irc.Matcher
	passkey string
}

// String names the rule and nothing else, so printing it cannot show the passkey.
func (r IRCRuntimeRule) String() string { return fmt.Sprintf("irc rule %q", r.Rule.Name) }

// GoString is String for %#v.
func (r IRCRuntimeRule) GoString() string { return r.String() }

// Link puts the stored passkey into an announced torrent address.
func (r IRCRuntimeRule) Link(rel *irc.Release) string {
	return strings.ReplaceAll(rel.URL, ircPasskeyMark, r.passkey)
}

// Keys are the secret values to hide in a stored link, as a Source's keys are.
func (r IRCRuntimeRule) Keys() []string {
	if r.passkey == "" {
		return nil
	}
	return []string{r.passkey}
}

// ircRuleError is one enabled rule that could not be made ready. kept says
// the failure may pass, such as a read of the store or the vault failing, so
// a rule already being read stays as it was.
type ircRuleError struct {
	id   int64
	kept bool
	err  error
}

func (e *ircRuleError) Error() string { return e.err.Error() }
func (e *ircRuleError) Unwrap() error { return e.err }

func ircRuleFailed(r IRCRule, kept bool, err error) error {
	return &ircRuleError{r.ID, kept, fmt.Errorf("rule %s: %w", r.Name, err)}
}

// RuntimeRules returns the enabled rules of a network with their matchers built.
// A rule that cannot be built is left out and named in the errors.
func (s *IRCService) RuntimeRules(ctx context.Context, networkID int64) ([]IRCRuntimeRule, []error) {
	db := s.Store.Read()
	rules, err := listIRCRules(ctx, db, networkID)
	if err != nil {
		return nil, []error{err}
	}
	var out []IRCRuntimeRule
	var errs []error
	for _, r := range rules {
		if !r.Enabled {
			continue
		}
		var src domain.Source
		if err := database.Get(ctx, db, "sources", r.SourceID, &src); err != nil {
			errs = append(errs, ircRuleFailed(r, !errors.Is(err, database.ErrNotFound), err))
			continue
		}
		key, err := openRef(ctx, s.Vault, src.SecretRef, "passkey")
		if err != nil {
			errs = append(errs, ircRuleFailed(r, true, err))
			continue
		}
		m, err := irc.NewMatcher(ircEngineRule(r.Definition))
		if err != nil {
			errs = append(errs, ircRuleFailed(r, false, err))
			continue
		}
		out = append(out, IRCRuntimeRule{Rule: r, Source: src, Matcher: m, passkey: key})
	}
	return out, errs
}

// RuntimeNetworks returns the enabled networks, without any secret, for the
// runtime to start. A network with no enabled rule is still returned: its
// channels may be wanted before a rule is added.
func (s *IRCService) RuntimeNetworks(ctx context.Context) ([]IRCNetwork, error) {
	all, err := listIRCNetworks(ctx, s.Store.Read())
	if err != nil {
		return nil, err
	}
	out := all[:0]
	for _, n := range all {
		if n.Enabled {
			out = append(out, n)
		}
	}
	return out, nil
}

// ChannelIDs maps the folded name of each channel of a network to its id, so
// the runtime can record which ones were joined.
func (s *IRCService) ChannelIDs(ctx context.Context, networkID int64) (map[string]int64, error) {
	chans, err := listIRCChannels(ctx, s.Store.Read(), networkID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]int64, len(chans))
	for _, c := range chans {
		out[foldIRC(c.Name)] = c.ID
	}
	return out, nil
}

// NetworkNames maps every stored network's id to its name, enabled or not,
// so the runtime can tidy the health entries of removed and renamed ones.
func (s *IRCService) NetworkNames(ctx context.Context) (map[int64]string, error) {
	all, err := listIRCNetworks(ctx, s.Store.Read())
	if err != nil {
		return nil, err
	}
	out := make(map[int64]string, len(all))
	for _, n := range all {
		out[n.ID] = n.Name
	}
	return out, nil
}
