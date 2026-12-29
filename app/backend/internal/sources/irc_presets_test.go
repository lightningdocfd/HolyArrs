package sources

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
)

// examplePreset is a made-up tracker; no real site announces like this.
func examplePreset(t *testing.T) *cards.Announce {
	t.Helper()
	p, err := cards.ParseAnnounce([]byte(`{"format":1,"id":"example","name":"Example Tracker","about":"A made-up tracker.","kinds":["movie"],
"network":{"name":"ExampleNet","server":"irc.example.org:6697","sign_in":"sasl"},
"channel":{"name":"#announce","invite_command":"ExampleBot letmein {invite_key} {nick}"},
"announcers":["ExampleBot"],"lines":[{"pattern":"^New: (?P<title>.+) id=(?P<id>[0-9]+)$"}],
"url":"https://tracker.example.org/get/{id}?passkey={passkey}","source":"Made up for tests.","maintainers":["someone"]}`))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func listPreset(t *testing.T, p *cards.Announce) {
	t.Helper()
	t.Cleanup(cards.UseAnnouncesForTest(map[string]*cards.Announce{p.ID: p}))
}

var examplePresetInput = IRCPresetInput{Nick: "holy", Password: "a-password", Passkey: "a-passkey-1234", InviteKey: "an-invite-key"}

func TestIRCPresetSetsUpNetworkChannelAndRule(t *testing.T) {
	svc, _ := ircRig(t)
	ctx := context.Background()
	listPreset(t, examplePreset(t))

	list, err := svc.Presets(ctx)
	if err != nil || len(list) != 1 || !list[0].Passkey || !list[0].InviteKey || list[0].ChannelKey || list[0].NetworkAdded {
		t.Fatalf("presets %+v %v", list, err)
	}
	rule, err := svc.SetupPreset(ctx, "example", examplePresetInput, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if rule.Preset != "example" || rule.ListChanged || !rule.HasPasskey || rule.Name != "Example Tracker" || !slices.Equal(rule.Kinds, []string{"movie"}) {
		t.Fatalf("rule %+v", rule)
	}
	cfg, err := svc.NetworkConfig(ctx, rule.NetworkID)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server != "irc.example.org:6697" || !cfg.TLS || cfg.SASL.Account != "holy" || cfg.SASL.Password != "a-password" ||
		len(cfg.Channels) != 1 || cfg.Channels[0].InviteCommand != "ExampleBot letmein an-invite-key {nick}" {
		t.Fatalf("config %v", cfg.Channels)
	}
	n, err := svc.GetNetwork(ctx, rule.NetworkID)
	if err != nil || !n.Enabled || n.AllowLocal {
		t.Fatalf("network %+v %v", n, err)
	}
	if list, _ = svc.Presets(ctx); !list[0].NetworkAdded || !list[0].ChannelAdded {
		t.Fatalf("presets after %+v", list)
	}
	if s := examplePresetInput.String(); strings.Contains(s, "a-pass") || strings.Contains(s, "invite-key") {
		t.Fatalf("the input prints a secret: %s", s)
	}
}

func TestIRCPresetRefusesAndLeavesNothing(t *testing.T) {
	svc, _ := ircRig(t)
	ctx := context.Background()
	listPreset(t, examplePreset(t))
	for what, c := range map[string]struct {
		id     string
		change func(*IRCPresetInput)
		want   error
	}{
		"unknown site":      {"nobody", func(*IRCPresetInput) {}, ErrIRCPreset},
		"no passkey":        {"example", func(in *IRCPresetInput) { in.Passkey = "" }, ErrIRCPasskeyNeeded},
		"no nick":           {"example", func(in *IRCPresetInput) { in.Nick = "" }, ErrIRCPresetNick},
		"no invite key":     {"example", func(in *IRCPresetInput) { in.InviteKey = "" }, ErrIRCInviteKey},
		"invite with space": {"example", func(in *IRCPresetInput) { in.InviteKey = "two words" }, ErrIRCInviteKey},
		"bad nick":          {"example", func(in *IRCPresetInput) { in.Nick = "bad nick" }, ErrIRCConfig},
	} {
		in := examplePresetInput
		c.change(&in)
		if _, err := svc.SetupPreset(ctx, c.id, in, domain.System); !errors.Is(err, c.want) {
			t.Errorf("%s: %v", what, err)
		}
	}
	if nets, _ := svc.ListNetworks(ctx); len(nets) != 0 {
		t.Fatalf("networks left behind: %+v", nets)
	}
}

func TestIRCPresetUsesANetworkAlreadyThere(t *testing.T) {
	svc, _ := ircRig(t)
	ctx := context.Background()
	listPreset(t, examplePreset(t))
	n := addNet(t, svc, "Mine")
	if _, err := svc.SetupPreset(ctx, "example", examplePresetInput, domain.System); !errors.Is(err, ErrIRCPresetNetwork) {
		t.Fatalf("a password for a stored network: %v", err)
	}
	in := IRCPresetInput{Passkey: "a-passkey-1234", InviteKey: "an-invite-key"}
	// A rule that cannot be added takes back only the channel this call made.
	addChan(t, svc, n.ID, "#other")
	def := presetDefinition(cards.Announces()["example"])
	def.Channels = []string{"#other"}
	if _, err := svc.AddRule(ctx, IRCRuleInput{NetworkID: n.ID, Name: "Example Tracker", Definition: &def, Passkey: "a-passkey-1234"}, domain.System); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetupPreset(ctx, "example", in, domain.System); !errors.Is(err, ErrIRCNameUsed) {
		t.Fatalf("a taken name: %v", err)
	}
	got, err := svc.GetNetwork(ctx, n.ID)
	if err != nil || len(got.Channels) != 1 || got.Channels[0].Name != "#other" {
		t.Fatalf("network after %+v %v", got, err)
	}
}

func TestIRCApplyListKeepsSecretsWhereTheyWereTyped(t *testing.T) {
	svc, _ := ircRig(t)
	ctx := context.Background()
	listPreset(t, examplePreset(t))
	rule, err := svc.SetupPreset(ctx, "example", examplePresetInput, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	told := 0
	svc.OnChange = func() { told++ }
	apply := func(change func(*cards.Announce)) IRCRuleView {
		t.Helper()
		p := examplePreset(t)
		change(p)
		listPreset(t, p)
		if err := svc.ApplyList(ctx); err != nil {
			t.Fatal(err)
		}
		got, err := svc.GetRule(ctx, rule.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	const better = "^Added: (?P<title>.+) id=(?P<id>[0-9]+)$"
	fix := func(p *cards.Announce) { p.Lines[0].Pattern, p.FreeWords = better, []string{"gratis"} }
	if got := apply(fix); got.Definition.Lines[0].Pattern != better || !slices.Equal(got.Definition.FreeWords, []string{"gratis"}) || got.Preset != "example" || got.ListChanged || told != 1 {
		t.Fatalf("a corrected line: %+v told %d", got, told)
	}
	if apply(fix); told != 1 {
		t.Fatalf("an unchanged list told the runtime %d times", told)
	}

	for what, move := range map[string]func(*cards.Announce){
		"download host": func(p *cards.Announce) { p.URL = "https://elsewhere.example.net/get/{id}?passkey={passkey}" },
		"download path": func(p *cards.Announce) { p.URL = "https://tracker.example.org/log/{id}?passkey={passkey}" },
		"server":        func(p *cards.Announce) { p.Network.Server = "irc.example.net:6697" },
		"channel":       func(p *cards.Announce) { p.Channel.Name = "#new" },
		"announcer":     func(p *cards.Announce) { p.Announcers = []string{"Someone"} },
		"invite":        func(p *cards.Announce) { p.Channel.InviteCommand = "OtherBot letmein {invite_key} {nick}" },
		"sign-in":       func(p *cards.Announce) { p.Network.SignIn = "nickserv" },
	} {
		got := apply(func(p *cards.Announce) { fix(p); move(p); p.Lines[0].Pattern = "^(?P<title>.+) (?P<id>[0-9]+)$" })
		if !got.ListChanged || got.Definition.Lines[0].Pattern != better || got.Definition.URL != rule.Definition.URL {
			t.Errorf("a moved %s was taken: %+v", what, got)
		}
	}
	// A line the reader cannot run leaves the working one.
	if got := apply(func(p *cards.Announce) { p.Lines[0].Pattern = "(" }); got.Definition.Lines[0].Pattern != better || !got.ListChanged {
		t.Fatalf("a broken line was taken: %+v", got)
	}

	// Saving the rule as it is keeps it on the list; changing its lines takes it off.
	listPreset(t, examplePreset(t))
	same := apply(fix).Definition
	got, err := svc.ChangeRule(ctx, rule.ID, IRCRuleInput{Definition: &same}, domain.System)
	if err != nil || got.Preset != "example" {
		t.Fatalf("saved as it was: %+v %v", got, err)
	}
	same.Lines[0].Pattern = "^Mine: (?P<title>.+) id=(?P<id>[0-9]+)$"
	got, err = svc.ChangeRule(ctx, rule.ID, IRCRuleInput{Definition: &same}, domain.System)
	if err != nil || got.Preset != "" {
		t.Fatalf("changed by hand: %+v %v", got, err)
	}
	if got := apply(fix); !strings.HasPrefix(got.Definition.Lines[0].Pattern, "^Mine") {
		t.Fatalf("a person's line was replaced: %+v", got)
	}
}

func TestIRCApplyListSwitchesOffARuleWhoseSiteLeftTheList(t *testing.T) {
	svc, _ := ircRig(t)
	ctx := context.Background()
	listPreset(t, examplePreset(t))
	rule, err := svc.SetupPreset(ctx, "example", examplePresetInput, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	told := 0
	svc.OnChange = func() { told++ }
	t.Cleanup(cards.UseAnnouncesForTest(map[string]*cards.Announce{}))
	if err := svc.ApplyList(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := svc.GetRule(ctx, rule.ID)
	if err != nil || got.Enabled || !got.ListRemoved || told != 1 {
		t.Fatalf("after the site left: %+v told %d %v", got, told, err)
	}
	if run, errs := svc.RuntimeRules(ctx, rule.NetworkID); len(run) != 0 || len(errs) != 0 {
		t.Fatalf("still read: %v %v", run, errs)
	}
	// Switched on again by hand, it is the person's and stays on.
	on := true
	got, err = svc.ChangeRule(ctx, rule.ID, IRCRuleInput{Enabled: &on}, domain.System)
	if err != nil || !got.Enabled || got.Preset != "" || got.ListRemoved {
		t.Fatalf("switched on again: %+v %v", got, err)
	}
	if err := svc.ApplyList(ctx); err != nil {
		t.Fatal(err)
	}
	if got, _ = svc.GetRule(ctx, rule.ID); !got.Enabled {
		t.Fatal("switched off again")
	}
}

func TestIRCApplyListGoesOnPastAFailingRule(t *testing.T) {
	svc, store := ircRig(t)
	ctx := context.Background()
	first, second := examplePreset(t), examplePreset(t)
	second.ID, second.Name, second.Channel.Name = "second", "Second Tracker", "#second"
	both := func(a, b *cards.Announce) {
		t.Cleanup(cards.UseAnnouncesForTest(map[string]*cards.Announce{a.ID: a, b.ID: b}))
	}
	both(first, second)
	broken, err := svc.SetupPreset(ctx, "example", examplePresetInput, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	in := examplePresetInput
	in.Nick, in.Password = "", ""
	fine, err := svc.SetupPreset(ctx, "second", in, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	// The first rule's Source row can no longer be read.
	if err := store.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE sources SET extra = 'not json' WHERE id = ?", broken.SourceID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	const better = "^Added: (?P<title>.+) id=(?P<id>[0-9]+)$"
	first.Lines[0].Pattern, second.Lines[0].Pattern = better, better
	both(first, second)
	told := 0
	svc.OnChange = func() { told++ }
	if err := svc.ApplyList(ctx); err == nil {
		t.Fatal("the failure was not reported")
	}
	got, err := svc.GetRule(ctx, fine.ID)
	if err != nil || got.Definition.Lines[0].Pattern != better || told != 1 {
		t.Fatalf("the other rule: %+v told %d %v", got, told, err)
	}
}

func TestIRCPresetSaysAndRefusesWhatItCannotUse(t *testing.T) {
	svc, _ := ircRig(t)
	ctx := context.Background()
	p := examplePreset(t)
	p.Channel.Key = true
	listPreset(t, p)
	list, err := svc.Presets(ctx)
	if err != nil || list[0].DownloadHost != "tracker.example.org" || list[0].InviteBot != "ExampleBot" ||
		list[0].InviteText != "letmein {invite_key} {nick}" || list[0].NetworkOff {
		t.Fatalf("presets %+v %v", list, err)
	}
	if _, err := svc.SetupPreset(ctx, "example", examplePresetInput, domain.System); !errors.Is(err, ErrIRCChannelKey) {
		t.Fatalf("no channel key: %v", err)
	}
	p = examplePreset(t)
	p.Network.SignIn = cards.AnnounceSignInNone
	listPreset(t, p)
	if _, err := svc.SetupPreset(ctx, "example", examplePresetInput, domain.System); !errors.Is(err, ErrIRCNoPassword) {
		t.Fatalf("a password for a site with no sign-in: %v", err)
	}
	listPreset(t, examplePreset(t))
	noPassword := examplePresetInput
	noPassword.Password, noPassword.Account = "", "me"
	if _, err := svc.SetupPreset(ctx, "example", noPassword, domain.System); !errors.Is(err, ErrIRCSASL) {
		t.Fatalf("an account with no password: %v", err)
	}

	off := false
	if _, err := svc.AddNetwork(ctx, IRCNetworkInput{Name: "Off", Server: "irc.example.org:6697", Nick: "holy", Enabled: &off}, domain.System); err != nil {
		t.Fatal(err)
	}
	if list, _ = svc.Presets(ctx); !list[0].NetworkAdded || !list[0].NetworkOff {
		t.Fatalf("a switched off network is not said: %+v", list)
	}
}
