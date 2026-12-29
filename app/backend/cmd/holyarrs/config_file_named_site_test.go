package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
	setupmod "github.com/HolyArrs/holyarrs/app/backend/internal/setup"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
)

// A site from the list in the config file: its key can be changed there, and
// the Source keeps the type and address it was saved with.
func TestConfigFileChangesTheKeyOfANamedSite(t *testing.T) {
	list := map[string]*cards.Card{}
	for _, uses := range []string{"torznab", "rss"} {
		feed := ""
		if uses == "rss" {
			feed = `"feed":"/feed.xml?pass={key}",`
		}
		c, err := cards.Parse([]byte(`{"format":2,"uses":"` + uses + `",` + feed + `"id":"named-` + uses + `","name":"Named","about":"x","languages":["en"],"kinds":["tv"],"private":true,"addresses":["https://named.test"],"sign_in":{"type":"key"},"pacing":{"gap_ms":500,"per_hour":1,"timeout_ms":2000},"maintainers":["t"]}`))
		if err != nil {
			t.Fatal(err)
		}
		list[c.ID] = c
	}
	defer cards.UseForTest(list)()
	clearEnvSetupVars(t)
	k := envSetupKey()
	t.Setenv("TEST_API_KEY", k)
	t.Setenv(accounts.EnvOwnerName, "river")
	t.Setenv(accounts.EnvOwnerPassword, envSetupFile(t, "a long enough phrase\n"))
	t.Setenv(accounts.EnvAPIKey, envSetupFile(t, k+"\n"))
	dir, file := t.TempDir(), filepath.Join(t.TempDir(), "config.yaml")
	t.Setenv(setupmod.EnvConfigFile, file)
	body := "version: 1\nsources:\n"
	for id := range list {
		body += "  - name: " + id + "\n    format: site\n    site: " + id + "\n    api_key: {from_env: TEST_SITE_KEY}\n"
	}
	if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ key, want string }{
		{"first-key-81", "2 added, 0 changed, 0 already right, 0 failed"},
		{"second-key-82", "0 added, 2 changed, 0 already right, 0 failed"},
		{"second-key-82", "0 added, 0 changed, 2 already right, 0 failed"},
	} {
		t.Setenv("TEST_SITE_KEY", c.key)
		out := startWithConfig(t, dir, func(get func(string) string) {
			got := get("/api/v1/sources")
			for _, want := range []string{`"format":"torznab"`, `"format":"rss"`, `named.test/feed.xml`} {
				if !strings.Contains(got, want) || strings.Contains(got, "feed.xml/") || strings.Contains(got, c.key) {
					t.Errorf("want %s in %s", want, got)
				}
			}
		})
		if !strings.Contains(out, c.want) || strings.Contains(out, c.key) {
			t.Errorf("want %q in %s", c.want, out)
		}
	}
}
