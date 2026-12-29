package sources

import (
	"context"
	"database/sql"
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
)

// ircSourceSuffix tells a rule's Source from one a person added by hand.
const ircSourceSuffix = " (IRC)"

// ListRules returns the rules of a network, or of every network when networkID is 0.
func (s *IRCService) ListRules(ctx context.Context, networkID int64) ([]IRCRuleView, error) {
	db := s.Store.Read()
	rules, err := listIRCRules(ctx, db, networkID)
	if err != nil {
		return nil, err
	}
	out := make([]IRCRuleView, 0, len(rules))
	for _, r := range rules {
		v, err := s.ruleView(ctx, db, r)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// GetRule returns one rule.
func (s *IRCService) GetRule(ctx context.Context, id int64) (IRCRuleView, error) {
	db := s.Store.Read()
	r, err := getIRCRule(ctx, db, id)
	if err != nil {
		return IRCRuleView{}, err
	}
	return s.ruleView(ctx, db, r)
}

func (s *IRCService) ruleView(ctx context.Context, q database.Querier, r IRCRule) (IRCRuleView, error) {
	var src domain.Source
	if err := database.Get(ctx, q, "sources", r.SourceID, &src); err != nil {
		return IRCRuleView{}, err
	}
	v := ruleView(r, src)
	if v.Preset != "" {
		v.ListRemoved = cards.AnnounceRemoved(v.Preset)
		v.ListChanged = presetChanged(r)
	}
	return v, nil
}

func ruleView(r IRCRule, src domain.Source) IRCRuleView {
	return IRCRuleView{ID: r.ID, NetworkID: r.NetworkID, SourceID: r.SourceID, Name: r.Name, Enabled: r.Enabled, Definition: r.Definition,
		HasPasskey: src.SecretRef != nil, Kinds: src.Kinds, Priority: src.Priority, Tags: src.Tags, Limits: src.Limits,
		DownloaderID: src.DownloaderID, AllowLocal: src.AllowLocal, LastAnnounceAt: r.LastAnnounceAt, LastError: r.LastError,
		Freeleech: r.Freeleech, Categories: nonNilStrings(r.Categories), ExcludeCategories: nonNilStrings(r.ExcludeCategories), Preset: r.Preset}
}

// fillRuleSource validates the Source side of a rule input and copies it onto src.
func fillRuleSource(in IRCRuleInput, src *domain.Source, isNew bool) error {
	if in.Kinds != nil {
		for _, k := range in.Kinds {
			if !slices.Contains(AllKinds, k) {
				return ErrKinds
			}
		}
		src.Kinds = slices.Clone(in.Kinds)
	} else if isNew {
		src.Kinds = slices.Clone(AllKinds)
	}
	if in.Priority != nil {
		if *in.Priority < 1 || *in.Priority > 50 {
			return ErrPriority
		}
		src.Priority = *in.Priority
	} else if isNew {
		src.Priority = 25
	}
	if in.Limits != nil {
		l := *in.Limits
		if !limitsInRange(l) {
			return ErrLimits
		}
		l.SeedGoal = src.Limits.SeedGoal
		src.Limits = l
	}
	if in.Tags != nil || isNew {
		src.Tags = mediafiles.CleanTags(in.Tags)
	}
	if in.DownloaderID != nil {
		src.DownloaderID = nil
		if *in.DownloaderID > 0 {
			id := *in.DownloaderID
			src.DownloaderID = &id
		}
	}
	if in.AllowLocal != nil {
		src.AllowLocal = *in.AllowLocal
	}
	return nil
}

// fillRuleFilter validates the filter side of a rule input and copies it onto the rule.
func fillRuleFilter(in IRCRuleInput, rule *IRCRule) error {
	fl, err := cleanIRCFreeleech(in.Freeleech)
	if err != nil {
		return err
	}
	if in.Freeleech != "" || rule.Freeleech == "" {
		rule.Freeleech = fl
	}
	if in.Categories != nil {
		if rule.Categories, err = cleanIRCPatterns(in.Categories); err != nil {
			return err
		}
	}
	if in.ExcludeCategories != nil {
		if rule.ExcludeCategories, err = cleanIRCPatterns(in.ExcludeCategories); err != nil {
			return err
		}
	}
	rule.Categories, rule.ExcludeCategories = nonNilStrings(rule.Categories), nonNilStrings(rule.ExcludeCategories)
	return nil
}

func channelNames(chans []IRCChannel) []string {
	var out []string
	for _, c := range chans {
		out = append(out, c.Name)
	}
	return out
}

// addRule stores a rule and the Source its Releases belong to, and sends the passkey to the vault.
func (s *IRCService) addRule(ctx context.Context, in IRCRuleInput, by domain.Actor) (IRCRuleView, error) {
	db := s.Store.Read()
	if in.NetworkID <= 0 {
		return IRCRuleView{}, ErrIRCNetwork
	}
	if _, err := getIRCNetwork(ctx, db, in.NetworkID); err != nil {
		return IRCRuleView{}, err
	}
	name, err := cleanIRCName(in.Name, 70)
	if err != nil {
		return IRCRuleView{}, err
	}
	if in.Definition == nil {
		return IRCRuleView{}, ErrIRCRule
	}
	if in.Passkey != "" {
		if err := checkPasskey(in.Passkey); err != nil {
			return IRCRuleView{}, err
		}
	}
	chans, err := listIRCChannels(ctx, db, in.NetworkID)
	if err != nil {
		return IRCRuleView{}, err
	}
	def, origin, err := checkIRCRule(name, *in.Definition, channelNames(chans), in.Passkey != "")
	if err != nil {
		return IRCRuleView{}, err
	}
	src := domain.Source{Name: name + ircSourceSuffix, Protocol: "torrent", Format: "irc", URL: origin, Categories: map[string][]int{},
		State: "enabled", Extra: map[string]string{}, MultiLanguages: []string{}, NoLanguageLanguages: []string{}}
	if err := fillRuleSource(in, &src, true); err != nil {
		return IRCRuleView{}, err
	}
	rule := IRCRule{NetworkID: in.NetworkID, Name: name, Enabled: in.Enabled == nil || *in.Enabled, Definition: def, Preset: in.preset, PresetTerms: in.presetTerms}
	if err := fillRuleFilter(in, &rule); err != nil {
		return IRCRuleView{}, err
	}
	if !rule.Enabled {
		src.State = "disabled"
	}
	err = s.Store.Write(ctx, func(tx *sql.Tx) error {
		if used, err := ircRulesNamed(ctx, tx, rule.NetworkID, name, 0); err != nil {
			return err
		} else if used > 0 {
			return ErrIRCNameUsed
		}
		if err := nameUsed(tx, src.Name, 0); err != nil {
			return ErrIRCNameUsed
		}
		if err := putSecret(tx, s.Vault, &src.SecretRef, "source_api_key", in.Passkey, by); err != nil {
			return err
		}
		id, err := database.Insert(tx, "sources", &src, by)
		if err != nil {
			return err
		}
		src.ID, rule.SourceID = id, id
		_, err = insertIRCRuleTx(tx, &rule, by)
		return err
	})
	if err != nil {
		return IRCRuleView{}, err
	}
	return ruleView(rule, src), nil
}

// changeRule saves a rule and its Source. The stored passkey is never sent to
// a new host on its own, so an address on another host needs it typed again.
func (s *IRCService) changeRule(ctx context.Context, id int64, in IRCRuleInput, by domain.Actor) (IRCRuleView, error) {
	var rule IRCRule
	var src domain.Source
	// Read and written in one transaction, so an edit or a health or announce
	// note recorded meanwhile is not written over with an older copy.
	err := s.Store.Write(ctx, func(tx *sql.Tx) (err error) {
		if rule, err = getIRCRule(ctx, tx, id); err != nil {
			return err
		}
		if err := database.Get(ctx, tx, "sources", rule.SourceID, &src); err != nil {
			return err
		}
		oldOrigin := src.URL
		if strings.TrimSpace(in.Name) != "" {
			if rule.Name, err = cleanIRCName(in.Name, 70); err != nil {
				return err
			}
		}
		if in.Passkey != "" {
			if err := checkPasskey(in.Passkey); err != nil {
				return err
			}
		}
		stored := rule.Definition
		if in.Definition != nil {
			rule.Definition = *in.Definition
		}
		chans, err := listIRCChannels(ctx, tx, rule.NetworkID)
		if err != nil {
			return err
		}
		hasPasskey := src.SecretRef != nil && !in.ClearPasskey || in.Passkey != ""
		def, origin, err := checkIRCRule(rule.Name, rule.Definition, channelNames(chans), hasPasskey)
		if err != nil {
			return err
		}
		if src.SecretRef != nil && in.Passkey == "" && !in.ClearPasskey && origin != oldOrigin {
			return ErrIRCSecretAgain
		}
		// Lines a person changed are theirs from then on.
		if rule.Preset != "" && in.Definition != nil && !sameDefinition(stored, def) {
			rule.Preset, rule.PresetTerms = "", ""
		}
		rule.Definition, src.URL, src.Name = def, origin, rule.Name+ircSourceSuffix
		if err := fillRuleSource(in, &src, false); err != nil {
			return err
		}
		if err := fillRuleFilter(in, &rule); err != nil {
			return err
		}
		if in.Enabled != nil && *in.Enabled != rule.Enabled {
			rule.Enabled = *in.Enabled
			src.State = "enabled"
			if !rule.Enabled {
				src.State = "disabled"
			}
		}
		// Switching on a rule whose entry left the list makes it the person's own.
		if rule.Enabled && rule.Preset != "" && cards.AnnounceRemoved(rule.Preset) {
			rule.Preset, rule.PresetTerms = "", ""
		}
		// A Source left disabled under an enabled rule is brought back by saving the rule.
		if rule.Enabled && src.State == "disabled" {
			src.State = "enabled"
		}
		if used, err := ircRulesNamed(ctx, tx, rule.NetworkID, rule.Name, rule.ID); err != nil {
			return err
		} else if used > 0 {
			return ErrIRCNameUsed
		}
		if err := nameUsed(tx, src.Name, src.ID); err != nil {
			return ErrIRCNameUsed
		}
		if in.ClearPasskey && in.Passkey == "" {
			if err := dropSecret(tx, &src.SecretRef); err != nil {
				return err
			}
		}
		if err := putSecret(tx, s.Vault, &src.SecretRef, "source_api_key", in.Passkey, by); err != nil {
			return err
		}
		if err := database.Update(tx, "sources", &src, by); err != nil {
			return err
		}
		return updateIRCRuleTx(tx, &rule, by)
	})
	if err != nil {
		return IRCRuleView{}, err
	}
	return ruleView(rule, src), nil
}

// removeRule deletes a rule with its Source, the Source's Releases and the passkey.
func (s *IRCService) removeRule(ctx context.Context, id int64) error {
	rule, err := getIRCRule(ctx, s.Store.Read(), id)
	if err != nil {
		return err
	}
	if err := Remove(ctx, s.Store, rule.SourceID); err != nil {
		return err
	}
	return s.Store.Write(ctx, func(tx *sql.Tx) error { return deleteIRCRuleTx(ctx, tx, id) })
}

// limitsInRange reports whether every number of a Source's limits is in range.
func limitsInRange(l domain.SourceLimits) bool {
	return l.SearchesPerWindow >= 0 && l.SearchesPerWindow <= 10000 && l.GrabsPerWindow >= 0 && l.GrabsPerWindow <= 10000 &&
		l.WindowSeconds >= 0 && l.WindowSeconds <= 7*86400 && l.GapMS >= 0 && l.GapMS <= 600000 && l.TimeoutMS >= 0 && l.TimeoutMS <= 300000
}
