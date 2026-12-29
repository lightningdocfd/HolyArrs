package secretsfile

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// A new key in the file changes only the key; every other setting the owner
// chose on that item stays.
func TestChangedItemsKeepTheirSettings(t *testing.T) {
	const file = `version: 1
opensubtitles:
  api_key: "your-key-one"
  username: "someone"
  password: "your-password-one"
indexers:
  - name: "Lab"
    address: "http://127.0.0.1:18710"
    api_key: "your-key-one"
    format: torznab
    allow_local_network: true
qbittorrent:
  address: "http://127.0.0.1:18708"
  username: "someone"
  password: "your-password-one"
  allow_local_network: true
sabnzbd:
  address: "http://127.0.0.1:18707"
  api_key: "your-key-one"
  allow_local_network: true
jellyfin:
  address: "http://127.0.0.1:18096"
  api_key: "your-key-one"
  allow_local_network: true
smtp:
  host: mail.example.com
  port: 587
  username: "someone"
  password: "your-password-one"
  from: holyarrs@example.com
webhook:
  url: "https://hooks.example.com/one"
  signing_secret: "your-password-one"
`
	d := deps(t)
	ctx := context.Background()
	if ls := Apply(ctx, d, parse(t, file), false); !AllOK(ls) {
		t.Fatal(ls)
	}
	for _, q := range []string{
		`UPDATE subtitle_sites SET priority = 7, machine_made = 1`,
		`UPDATE sources SET priority = 9, min_seeders = 4, kinds = '["movie"]', tags = '["kids"]', multi_languages = '["fr"]', no_language_languages = '["de"]',
			use_for = '{"feed":true,"auto_search":false,"hand_search":true}', proxy_url = 'http://proxy.example.com:8080', proxy_allow_local_network = 1`,
		`UPDATE downloaders SET priority = 8, category = 'mine', category_movies = 'films', category_shows = 'tv', category_music = 'songs',
			path_map = '[{"theirs":"/a","ours":"/b"}]', writable = 0, clear_finished = 0, tags = '["kids"]', own_only = 1`,
		`UPDATE downloaders SET category_after_import = 'done', category_after_replace = 'old' WHERE adapter = 'qbittorrent'`,
		`UPDATE media_servers SET web_url = 'https://jellyfin.example.com', enabled = 1, on_import = 0, on_rename = 0, on_delete = 0, monitor_playback = 1,
			path_from = '/data', path_to = '/media', extra_path_mappings = '[{"path_from":"/music","path_to":"/songs"}]'`,
		`UPDATE alerts SET enabled = 1, moments = '["ask_waiting"]'`,
		`UPDATE alerts SET staff_to = 'me@example.com, you@example.com' WHERE kind = 'email'`,
	} {
		mustExec(t, d, q)
	}

	// What a new key itself changes: the key, who saved it when, and the pause
	// until the owner checks an Indexer or Downloader again.
	skip := []string{"updated_at", "updated_by", "secret_ref", "token_secret_id", "url_secret_id", "password_secret_id", "state", "extra"}
	tables := []string{"subtitle_sites", "sources", "downloaders", "media_servers", "alerts"}
	read := func() map[string]string {
		t.Helper()
		out := map[string]string{}
		for _, table := range tables {
			rows, err := d.Store.Read().QueryContext(ctx, `SELECT * FROM `+table)
			if err != nil {
				t.Fatal(err)
			}
			cols, _ := rows.Columns()
			for rows.Next() {
				vals, ptrs := make([]any, len(cols)), make([]any, len(cols))
				for i := range vals {
					ptrs[i] = &vals[i]
				}
				if err := rows.Scan(ptrs...); err != nil {
					t.Fatal(err)
				}
				id := vals[slices.Index(cols, "id")]
				for i, c := range cols {
					if !slices.Contains(skip, c) {
						out[fmt.Sprintf("%s %v: %s", table, id, c)] = fmt.Sprintf("%s", vals[i])
					}
				}
			}
			if err := rows.Err(); err != nil {
				t.Fatal(err)
			}
			_ = rows.Close()
		}
		return out
	}
	before := read()
	next := strings.NewReplacer("-one", "-two", "/one", "/two").Replace(file)
	r := results(Apply(ctx, d, parse(t, next), false))
	for _, item := range []string{"opensubtitles", "indexers[1]", "qbittorrent", "sabnzbd", "jellyfin", "smtp", "webhook"} {
		if !strings.HasPrefix(r[item], Set) {
			t.Errorf("%s: %q", item, r[item])
		}
	}
	after := read()
	for k, want := range before {
		if after[k] != want {
			t.Errorf("%s is %q, want %q", k, after[k], want)
		}
	}
}
