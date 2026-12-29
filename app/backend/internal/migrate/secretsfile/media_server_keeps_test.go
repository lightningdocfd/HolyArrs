package secretsfile

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// A new key or address in the file changes only that; what the owner set in
// Settings > Media servers stays.
func TestChangedMediaServerKeepsItsSettings(t *testing.T) {
	const file = `version: 1
jellyfin:
  address: "http://127.0.0.1:18096"
  api_key: "your-jellyfin-key"
  allow_local_network: true
`
	for name, change := range map[string][2]string{
		"new key":     {"your-jellyfin-key", "your-jellyfin-key-2"},
		"new address": {"127.0.0.1:18096", "127.0.0.1:18097"},
	} {
		t.Run(name, func(t *testing.T) {
			d := deps(t)
			ctx := context.Background()
			if ls := Apply(ctx, d, parse(t, file), false); !AllOK(ls) {
				t.Fatal(ls)
			}
			mustExec(t, d, `UPDATE media_servers SET web_url = 'https://jellyfin.example.com', enabled = 1, on_rename = 0, monitor_playback = 1,
				path_from = '/data', path_to = '/media', extra_path_mappings = '[{"path_from":"/music","path_to":"/songs"}]'`)
			read := func() (m domain.MediaServer, key string) {
				t.Helper()
				if err := database.Get(ctx, d.Store.Read(), "media_servers", 1, &m); err != nil {
					t.Fatal(err)
				}
				key, err := d.Vault.Get(ctx, *m.TokenSecretID)
				if err != nil {
					t.Fatal(err)
				}
				return m, key
			}
			before, oldKey := read()

			next := strings.Replace(file, change[0], change[1], 1)
			if r := results(Apply(ctx, d, parse(t, next), false)); r["jellyfin"] != Set {
				t.Fatalf("jellyfin %q", r["jellyfin"])
			}
			after, key := read()
			if after.URL == before.URL && key == oldKey {
				t.Fatal("nothing changed")
			}
			if after.WebURL != before.WebURL {
				t.Errorf("Address for browsers is %q, want %q", after.WebURL, before.WebURL)
			}
			// All but the key, the address and the row's own bookkeeping.
			after.Meta, after.URL, after.TokenSecretID = before.Meta, before.URL, before.TokenSecretID
			if !reflect.DeepEqual(after, before) {
				t.Errorf("settings changed:\n got %+v\nwant %+v", after, before)
			}
		})
	}
}
