package sources

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

var ircSecretWords = []string{"srv-secret-1", "sasl-secret-2", "ns-secret-3", "key-secret-4", testPasskey}

func noSecret(t *testing.T, what, text string) {
	t.Helper()
	for _, w := range ircSecretWords {
		if strings.Contains(text, w) {
			t.Errorf("%s shows %q", what, w)
		}
	}
}

// The passwords, channel keys and passkey go to the vault and come back only
// as booleans: not in a view, a record, an input printed any way, the log or a
// stored column.
func TestIRCSecretsNeverLeak(t *testing.T) {
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	svc, s := ircRig(t)
	ctx := context.Background()
	nin := IRCNetworkInput{Name: "Net", Server: "irc.example.org", Nick: "holy", ServerPassword: ircSecretWords[0], SASLAccount: ptr("acct"),
		SASLPassword: ircSecretWords[1], NickServPassword: ircSecretWords[2]}
	cin := IRCChannelInput{Name: "#announce", Key: ircSecretWords[3]}
	def := testRule()
	rin := IRCRuleInput{Name: "Tracker", Definition: &def, Passkey: testPasskey}
	for what, in := range map[string]any{"network input": nin, "channel input": cin, "rule input": rin, "network input pointer": &nin} {
		for _, f := range []string{"%v", "%+v", "%#v", "%s"} {
			noSecret(t, what+" with "+f, fmt.Sprintf(f, in))
		}
	}
	n, err := svc.AddNetwork(ctx, nin, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	c, err := svc.AddChannel(ctx, n.ID, cin, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	rin.NetworkID = n.ID
	r, err := svc.AddRule(ctx, rin, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	full, _ := svc.GetNetwork(ctx, n.ID)
	rv, _ := svc.GetRule(ctx, r.ID)
	for what, v := range map[string]any{"network view": full, "channel view": c, "rule view": rv, "rule list": []IRCRuleView{rv}} {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		noSecret(t, what+" JSON", string(b))
		noSecret(t, what+" printed", fmt.Sprintf("%+v %#v", v, v))
	}
	if !full.HasServerPassword || !full.HasSASLPassword || !full.HasNickServPassword || !full.Channels[0].HasKey || !rv.HasPasskey {
		t.Fatalf("the views do not say what is set: %+v %+v", full, rv)
	}
	// The records keep refs only, and their JSON never carries one.
	db := s.Read()
	rec, _ := getIRCNetwork(ctx, db, n.ID)
	ch, _ := getIRCChannel(ctx, db, c.ID)
	for what, v := range map[string]any{"network record": rec, "channel record": ch} {
		b, _ := json.Marshal(v)
		noSecret(t, what+" JSON", string(b))
		if strings.Contains(string(b), "secret_ref") || strings.Contains(string(b), "password_ref") {
			t.Errorf("%s JSON names a ref: %s", what, b)
		}
		noSecret(t, what+" printed", fmt.Sprintf("%+v", v))
	}
	// No stored column of the tables holds a plain value.
	for _, table := range []string{"irc_networks", "irc_channels", "irc_rules", "sources"} {
		rows, err := db.Query("SELECT * FROM " + table)
		if err != nil {
			t.Fatal(err)
		}
		cols, _ := rows.Columns()
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				t.Fatal(err)
			}
			noSecret(t, "a row of "+table, fmt.Sprint(vals...))
			for i, v := range vals {
				if b, ok := v.([]byte); ok {
					noSecret(t, table+"."+cols[i], string(b))
				}
			}
		}
		rows.Close()
	}
	// The vault holds them encrypted and gives them back to the runtime only.
	cfg, err := svc.NetworkConfig(ctx, n.ID)
	if err != nil || cfg.ServerPassword != ircSecretWords[0] || cfg.SASL.Password != ircSecretWords[1] ||
		cfg.NickServPassword != ircSecretWords[2] || cfg.Channels[0].Key != ircSecretWords[3] {
		t.Fatalf("runtime config: %v", err)
	}
	var raw string
	if err := db.QueryRow(`SELECT group_concat(value) FROM secrets`).Scan(&raw); err != nil && err != sql.ErrNoRows {
		t.Fatal(err)
	}
	noSecret(t, "the secrets table", raw)
	// Refused input names no value in its error.
	for _, bad := range []IRCNetworkInput{
		{Name: "X", Server: "irc.x", Nick: "a b", ServerPassword: ircSecretWords[0]},
		{Name: "X", Server: "irc.x", Nick: "a", ServerPassword: ircSecretWords[0] + "\r\nPRIVMSG x :y"},
		{Name: "X", Server: "irc.x", Nick: "a", SASLPassword: ircSecretWords[1]},
	} {
		_, err := svc.AddNetwork(ctx, bad, domain.System)
		if err == nil {
			t.Fatal("bad input accepted")
		}
		noSecret(t, "an error", err.Error())
	}
	_, err = svc.AddChannel(ctx, n.ID, IRCChannelInput{Name: "#k", Key: ircSecretWords[3] + " x"}, domain.System)
	if err == nil {
		t.Fatal("a key with a space was accepted")
	}
	noSecret(t, "a channel error", err.Error())
	_, err = svc.AddRule(ctx, IRCRuleInput{NetworkID: n.ID, Name: "Bad", Definition: &def, Passkey: testPasskey + " x"}, domain.System)
	if err == nil {
		t.Fatal("a passkey with a space was accepted")
	}
	noSecret(t, "a passkey error", err.Error())
	noSecret(t, "the log", logged.String())
}
