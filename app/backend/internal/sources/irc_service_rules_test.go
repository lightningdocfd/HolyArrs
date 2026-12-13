package sources

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/irc"
)

const testPasskey = "0123456789abcdef0123"

func testRule() irc.Rule {
	return irc.Rule{
		Channels:   []string{"#announce"},
		Announcers: []string{"Bot"},
		Lines:      []irc.LinePattern{{Pattern: `^New: (?P<title>.+) \[(?P<size>[^\]]+)\] id=(?P<id>\d+)$`}},
		URL:        "https://tracker.example/download/{id}?pass={passkey}",
	}
}

func ruleRig(t *testing.T) (*IRCService, *database.Store, IRCNetworkView) {
	svc, s := ircRig(t)
	n := addNet(t, svc, "Net")
	addChan(t, svc, n.ID, "#announce")
	return svc, s, n
}

func addRule(t *testing.T, svc *IRCService, netID int64, name string) IRCRuleView {
	t.Helper()
	def := testRule()
	v, err := svc.AddRule(context.Background(), IRCRuleInput{NetworkID: netID, Name: name, Definition: &def, Passkey: testPasskey}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestIRCRuleCreatesItsSource(t *testing.T) {
	svc, s, n := ruleRig(t)
	ctx := context.Background()
	v := addRule(t, svc, n.ID, "Tracker")
	if !v.Enabled || !v.HasPasskey || v.Priority != 25 || v.SourceID == 0 || v.Definition.Name != "Tracker" ||
		!strings.Contains(v.Definition.URL, "{passkey}") {
		t.Fatalf("view %+v", v)
	}
	var src domain.Source
	if err := database.Get(ctx, s.Read(), "sources", v.SourceID, &src); err != nil {
		t.Fatal(err)
	}
	if src.Name != "Tracker (IRC)" || src.Format != "irc" || src.Protocol != "torrent" || src.URL != "https://tracker.example" ||
		src.State != "enabled" || src.UseFor.Feed || src.UseFor.AutoSearch || src.UseFor.HandSearch || src.SecretRef == nil || src.MinSeeders != nil {
		t.Fatalf("source %+v", src)
	}
	if plain, err := svc.Vault.Get(ctx, *src.SecretRef); err != nil || plain != testPasskey {
		t.Fatalf("passkey in the vault: %v", err)
	}
	// The stored rule keeps the hole, never the passkey.
	var raw string
	if err := s.Read().QueryRow(`SELECT definition FROM irc_rules WHERE id = ?`, v.ID).Scan(&raw); err != nil || strings.Contains(raw, testPasskey) || strings.Contains(raw, "%00") {
		t.Fatalf("stored definition %q %v", raw, err)
	}
	list, err := svc.ListRules(ctx, n.ID)
	if err != nil || len(list) != 1 || list[0].ID != v.ID {
		t.Fatalf("list %v %v", list, err)
	}
}

func TestIRCRuntimeRuleFillsPasskeyAndHidesIt(t *testing.T) {
	svc, _, n := ruleRig(t)
	ctx := context.Background()
	v := addRule(t, svc, n.ID, "Tracker")
	off := false
	other := testRule()
	if _, err := svc.AddRule(ctx, IRCRuleInput{NetworkID: n.ID, Name: "Off", Definition: &other, Passkey: testPasskey, Enabled: &off}, domain.System); err != nil {
		t.Fatal(err)
	}
	rules, errs := svc.RuntimeRules(ctx, n.ID)
	if len(errs) != 0 || len(rules) != 1 || rules[0].Rule.ID != v.ID {
		t.Fatalf("runtime rules %d %v", len(rules), errs)
	}
	r := rules[0]
	rel, err := r.Matcher.Match(irc.Message{Channel: "#announce", Nick: "bot", Text: "New: Some.Show.S01E01.1080p [1.5 GB] id=42", Kind: irc.KindPrivmsg, Time: time.Now()})
	if err != nil || rel == nil {
		t.Fatalf("match %v %v", rel, err)
	}
	if strings.Contains(rel.URL, testPasskey) {
		t.Fatalf("the engine saw the passkey: %s", rel.URL)
	}
	link := r.Link(rel)
	if link != "https://tracker.example/download/42?pass="+testPasskey {
		t.Fatalf("link %q", link)
	}
	// A stored link hides the passkey, as a Source's key is hidden.
	if kept := cleanLink(link, r.Keys()); strings.Contains(kept, testPasskey) || !strings.Contains(kept, "download/42") {
		t.Fatalf("stored link %q", kept)
	}
	for _, shown := range []string{r.String(), r.GoString()} {
		if strings.Contains(shown, testPasskey) {
			t.Fatalf("printed rule shows the passkey: %s", shown)
		}
	}
	// An announced value cannot write the mark that becomes the passkey.
	rel, err = r.Matcher.Match(irc.Message{Channel: "#announce", Nick: "bot", Text: "New: x [1 MB] id=%00passkey%00", Kind: irc.KindPrivmsg})
	if err == nil && rel != nil && strings.Contains(r.Link(rel), testPasskey) {
		t.Fatalf("announce wrote the passkey into a link: %s", r.Link(rel))
	}
}

func TestIRCRuleValidation(t *testing.T) {
	svc, _, n := ruleRig(t)
	ctx := context.Background()
	addRule(t, svc, n.ID, "Tracker")
	with := func(f func(*irc.Rule)) *irc.Rule { d := testRule(); f(&d); return &d }
	def := testRule()
	cases := map[string]struct {
		in   IRCRuleInput
		want error
	}{
		"no network":      {IRCRuleInput{Name: "A", Definition: &def}, ErrIRCNetwork},
		"no definition":   {IRCRuleInput{NetworkID: n.ID, Name: "A"}, ErrIRCRule},
		"no name":         {IRCRuleInput{NetworkID: n.ID, Definition: &def, Passkey: testPasskey}, ErrIRCName},
		"name used":       {IRCRuleInput{NetworkID: n.ID, Name: "tracker", Definition: &def, Passkey: testPasskey}, ErrIRCNameUsed},
		"needs passkey":   {IRCRuleInput{NetworkID: n.ID, Name: "A", Definition: &def}, ErrIRCPasskeyNeeded},
		"bad passkey":     {IRCRuleInput{NetworkID: n.ID, Name: "A", Definition: &def, Passkey: "a b"}, ErrIRCPasskey},
		"other channel":   {IRCRuleInput{NetworkID: n.ID, Name: "A", Passkey: testPasskey, Definition: with(func(r *irc.Rule) { r.Channels = []string{"#else"} })}, ErrIRCRuleChannel},
		"bad regex":       {IRCRuleInput{NetworkID: n.ID, Name: "A", Passkey: testPasskey, Definition: with(func(r *irc.Rule) { r.Lines[0].Pattern = `(` })}, ErrIRCRule},
		"no title":        {IRCRuleInput{NetworkID: n.ID, Name: "A", Passkey: testPasskey, Definition: with(func(r *irc.Rule) { r.Lines[0].Pattern = `^(?P<id>\d+)$` })}, ErrIRCRule},
		"host in hole":    {IRCRuleInput{NetworkID: n.ID, Name: "A", Passkey: testPasskey, Definition: with(func(r *irc.Rule) { r.URL = "https://{id}/x" })}, ErrIRCURL},
		"scheme in hole":  {IRCRuleInput{NetworkID: n.ID, Name: "A", Passkey: testPasskey, Definition: with(func(r *irc.Rule) { r.URL = "{id|raw}" })}, ErrIRCURL},
		"not http":        {IRCRuleInput{NetworkID: n.ID, Name: "A", Passkey: testPasskey, Definition: with(func(r *irc.Rule) { r.URL = "ftp://t.example/{id}" })}, ErrIRCURL},
		"passkey group":   {IRCRuleInput{NetworkID: n.ID, Name: "A", Passkey: testPasskey, Definition: with(func(r *irc.Rule) { r.Lines[0].Pattern = `^(?P<title>.+) (?P<passkey>\w+) (?P<id>\d+)$` })}, ErrIRCPasskeyGroup},
		"kind":            {IRCRuleInput{NetworkID: n.ID, Name: "A", Passkey: testPasskey, Definition: &def, Kinds: []string{"games"}}, ErrKinds},
		"priority":        {IRCRuleInput{NetworkID: n.ID, Name: "A", Passkey: testPasskey, Definition: &def, Priority: ptr(0)}, ErrPriority},
		"limits":          {IRCRuleInput{NetworkID: n.ID, Name: "A", Passkey: testPasskey, Definition: &def, Limits: &domain.SourceLimits{GrabsPerWindow: -1}}, ErrLimits},
		"no announcers":   {IRCRuleInput{NetworkID: n.ID, Name: "A", Passkey: testPasskey, Definition: with(func(r *irc.Rule) { r.Announcers = nil })}, ErrIRCRule},
		"network missing": {IRCRuleInput{NetworkID: 99, Name: "A", Passkey: testPasskey, Definition: &def}, database.ErrNotFound},
		"too many lines":  {IRCRuleInput{NetworkID: n.ID, Name: "A", Passkey: testPasskey, Definition: with(func(r *irc.Rule) { r.Lines = append(r.Lines, make([]irc.LinePattern, 20)...) })}, ErrIRCRule},
	}
	for name, c := range cases {
		if _, err := svc.AddRule(ctx, c.in, domain.System); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", name, err, c.want)
		}
	}
	var count int
	if err := svc.Store.Read().QueryRow(`SELECT count(*) FROM sources WHERE format = 'irc'`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("refused rules left Sources behind: %d %v", count, err)
	}
	// A rule with no {passkey} needs none; the engine error text stays reachable.
	noKey := with(func(r *irc.Rule) { r.URL = "https://tracker.example/d/{id}" })
	if _, err := svc.AddRule(ctx, IRCRuleInput{NetworkID: n.ID, Name: "Plain", Definition: noKey}, domain.System); err != nil {
		t.Fatal(err)
	}
	_, err := svc.AddRule(ctx, IRCRuleInput{NetworkID: n.ID, Name: "Broken", Definition: with(func(r *irc.Rule) { r.Lines[0].Pattern = `(` }), Passkey: testPasskey}, domain.System)
	if !errors.Is(err, irc.ErrInvalidRule) {
		t.Fatalf("engine error lost: %v", err)
	}
}

func TestIRCRuleChange(t *testing.T) {
	svc, s, n := ruleRig(t)
	ctx := context.Background()
	v := addRule(t, svc, n.ID, "Tracker")
	off := false
	got, err := svc.ChangeRule(ctx, v.ID, IRCRuleInput{Enabled: &off, Name: "Renamed", Priority: ptr(5), Tags: []string{"Kids"}}, domain.System)
	if err != nil || got.Enabled || got.Name != "Renamed" || got.Priority != 5 || len(got.Tags) != 1 || got.Tags[0] != "kids" || !got.HasPasskey {
		t.Fatalf("changed %+v %v", got, err)
	}
	var src domain.Source
	if err := database.Get(ctx, s.Read(), "sources", v.SourceID, &src); err != nil || src.State != "disabled" || src.Name != "Renamed (IRC)" {
		t.Fatalf("source %+v %v", src, err)
	}
	on := true
	if got, err = svc.ChangeRule(ctx, v.ID, IRCRuleInput{Enabled: &on}, domain.System); err != nil || !got.Enabled {
		t.Fatalf("enable %+v %v", got, err)
	}
	// Another host needs the passkey typed again.
	moved := testRule()
	moved.URL = "https://other.example/download/{id}?pass={passkey}"
	if _, err := svc.ChangeRule(ctx, v.ID, IRCRuleInput{Definition: &moved}, domain.System); !errors.Is(err, ErrIRCSecretAgain) {
		t.Fatalf("moved host: %v", err)
	}
	if got, err = svc.ChangeRule(ctx, v.ID, IRCRuleInput{Definition: &moved, Passkey: "fedcba9876543210"}, domain.System); err != nil {
		t.Fatalf("moved host with the passkey typed: %v", err)
	}
	if err := database.Get(ctx, s.Read(), "sources", v.SourceID, &src); err != nil || src.URL != "https://other.example" {
		t.Fatalf("origin %q %v", src.URL, err)
	}
	if plain, _ := svc.Vault.Get(ctx, *src.SecretRef); plain != "fedcba9876543210" {
		t.Fatal("passkey not replaced")
	}
	// Clearing the passkey while the address uses it is refused.
	if _, err := svc.ChangeRule(ctx, v.ID, IRCRuleInput{ClearPasskey: true}, domain.System); !errors.Is(err, ErrIRCPasskeyNeeded) {
		t.Fatalf("clear a used passkey: %v", err)
	}
	// A rule cannot keep a channel the network lost, and a channel a rule reads stays.
	cfg, _ := svc.GetNetwork(ctx, n.ID)
	if err := svc.RemoveChannel(ctx, cfg.Channels[0].ID); !errors.Is(err, ErrIRCChannelInUse) {
		t.Fatalf("remove a read channel: %v", err)
	}
}

func TestIRCRemoveRuleAndNetworkClearEverything(t *testing.T) {
	svc, s, n := ruleRig(t)
	ctx := context.Background()
	a := addRule(t, svc, n.ID, "A")
	addRule(t, svc, n.ID, "B")
	if err := svc.RemoveRule(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	count := func(q string) (c int) {
		t.Helper()
		if err := s.Read().QueryRow(q).Scan(&c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	if c := count(`SELECT count(*) FROM sources WHERE format = 'irc'`); c != 1 {
		t.Fatalf("sources after one rule went: %d", c)
	}
	if c := count(`SELECT count(*) FROM secrets WHERE kind = 'source_api_key'`); c != 1 {
		t.Fatalf("passkeys after one rule went: %d", c)
	}
	if err := svc.RemoveNetwork(ctx, n.ID); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`SELECT count(*) FROM sources WHERE format = 'irc'`, `SELECT count(*) FROM irc_rules`, `SELECT count(*) FROM irc_channels`,
		`SELECT count(*) FROM irc_networks`, `SELECT count(*) FROM secrets WHERE kind = 'source_api_key' OR kind LIKE 'irc_%'`} {
		if c := count(q); c != 0 {
			t.Fatalf("%s = %d", q, c)
		}
	}
}
