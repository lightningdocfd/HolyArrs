# IRC announce: wiring design (phases A to E)

Grounded in: `sources/feed.go` (HandleFeed), `decide.go`, `choose.go`, `store_health.go` (releaseSeen), `search.go` (cleanLink, revealLink, GrabLink), `downloads/grab_send.go`, `core/jobs/supervisor.go`, `core/outbound/dial.go`, `core/startup`, `tools/structurecheck/allow.go`. Engine API: `irc.NewClient(Config)`, `Client.Run(ctx)`, `irc.NewMatcher(Rule)`, `Matcher.Match(Message) (*Release, error)`, `Matcher.SetCaseMapping`, `irc.IsFatal`, events via `Config.OnEvent`.

## 1. How the existing pipeline works (facts that drive the design)

- `HandleFeed` reads every enabled Source with `use_for.feed`, wraps each feed item as `found{src, item Item, keys, relID}` (`search.go:248`), drops items `releaseSeen(source_id, name)` already knows, matches the rest to wanted Titles (`matchFeedItem`), loads Slots, calls `judgeAll`, `pickWinner`, `storeAll` (writes `releases` rows with `found_by='feed'`), then `settleChosen` and `Searcher.OnChosen(ctx, slotID, releaseID)`, which `cmd/holyarrs/main.go` wires to `downloads` Grab. The middle section (from `wantedTitleRefs` to the per-Slot loop) is one inline block of `HandleFeed`; there is no per-item entry point yet.
- A release link is stored through `cleanLink(link, keys)`: secret values are swapped for markers, and `GrabLink`/`revealLink` put them back from the Source's `secret_ref` via `ConfigFor` + `secretValues`. So a tracker passkey in a torrent URL is already handled if it lives in the Source's `secret_ref`.
- The grab path (`downloads/grab_send.go`) fetches `.torrent` URLs itself (via `fetchGrabLinkHeader`, `grabLinkAllowed`, `src.AllowLocal`, `src.URL` host rules) or hands the link to the Downloader. No new fetch code is needed for IRC.
- `releases.found_by` is CHECK-limited to feed/auto_search/hand_search; `sources.format` is CHECK-limited (newznab, torznab, rss, bridge, site). Rebuilding `releases` is heavy, rebuilding `sources` alone is the 0187 pattern (marker `holyarrs:foreign-key-rebuild`, dependents reference by name).

## 2. Data model decision

Separate tables for the IRC specifics, plus one real `sources` row per rule so judge, choose, priorities, tags, limits, downloader pinning, seen logic and health all work unchanged. Justified because: `releases.source_id` is NOT NULL and every judge/choose function takes `domain.Source`; a rule with no Source row would need a parallel copy of all of that.

Migration `0188_irc_announce.sql` (marker `holyarrs:foreign-key-rebuild`):
1. Drop the two `import_created_source_*` triggers, rebuild `sources` with `format IN (..., 'irc')` and every current column, recreate the triggers. Releases keep `found_by='feed'` (an announce is a feed item); no change to `releases`.
2. `irc_networks`: id, meta columns, `name` UNIQUE NOCASE, `server` (host:port), `tls`, `nick`, `username`, `real_name`, `enabled`, `allow_local_network`, `server_password_ref`, `sasl_account`, `sasl_password_ref`, `nickserv_password_ref`, `state` (idle, connecting, connected, failed, stopped), `last_error`, `last_event_at`, `connected_at`. CHECKs on state, booleans, name/server length.
3. `irc_channels`: id, meta, `network_id` FK CASCADE, `name`, `key_secret_ref`, `invite_command`, `enabled`, `joined`, `last_error`; UNIQUE (network_id, name NOCASE).
4. `irc_rules`: id, meta, `network_id` FK CASCADE, `source_id` FK `sources(id)` CASCADE UNIQUE, `name` (NOCASE unique per network), `enabled`, `definition` (JSON of `irc.Rule`, CHECK json_valid), `last_announce_at`, `last_error`. Indexes on network_id.
All three owned by `sources` in `tableOwner`. Rules reference channels by name inside `definition.channels`; service checks each is a channel of the same network.

Linked Source row (format `irc`, protocol `torrent`, `use_for` all false so feed/search/hand never read it, kinds from the rule, priority/tags/limits/downloader as normal fields). `url` = origin (scheme://host) taken from the literal start of the rule's URL template, so `src.URL` host rules in the grab path keep working and the template can never leave that host. `name` = rule name + " (IRC)". `secret_ref` = the tracker passkey (vault kind `source_api_key`). State of the rule mirrors Source `state` (enabled/disabled).

URL template and passkey: the engine only fills holes from announced groups, so a user writes `{passkey}` and the service replaces it with the literal `PasskeyMark` (`%00passkey%00`) before `NewMatcher`; announced values are escaped (a `%` becomes `%25`, NUL is rejected) so they cannot collide. Phase B swaps the mark for the vault value in `Release.URL`, then `cleanLink` hides it again before storing.

## 3. Secrets

Vault kinds: `irc_server_password`, `irc_sasl_password`, `irc_nickserv_password`, `irc_channel_key`, plus `source_api_key` (passkey). Columns hold `*_ref` ids only. Views return `has_server_password`, `has_sasl_password`, `has_nickserv_password`, `has_key`, `has_passkey`, never values. Input follows the Source rule: empty keeps the stored value, `clear_*` flags remove; deleting a record drops its secrets in the same transaction (`putSecret`/`dropSecret`). Records have no `String`/JSON path that can include a value: secret-bearing structs (`irc.Config` copies built in Phase B) never go in logs or events. A changed `server` host requires the passwords typed again (as `ErrKeyAgain`).

## 4. Phase A (this change): records, service, flag

Files:
- `core/database/migrations/main/0188_irc_announce.sql`
- `core/startup/held_features.go` (+ test): `IRCAnnounce = "irc_announce"`, registered in `RegisterHeldFeatures`
- `tools/structurecheck/allow.go`: tableOwner for the three tables; snapshots `baseline-migrations.txt` (and `json-keys.txt` if new JSON tags appear in checked packages)
- `sources/types.go`: `IRCNetwork`, `IRCChannel`, `IRCRule` record structs and view/input structs
- `sources/store_irc.go`, `store_irc_rules.go`: all SQL, funcs take `database.Querier` or `*sql.Tx`
- `sources/irc_service.go` (networks, channels), `irc_service_rules.go` (rules + Source), `irc_service_run.go` (NetworkConfig, RuntimeRules for Phase B), `irc_input.go` (inputs with redacting String, views), `irc_validate.go` (config and rule checks), `irc_secrets.go` (vault kinds, views), tests `irc_service_test.go`, `irc_service_rules_test.go`, `irc_secrets_test.go`, `store_irc_test.go`, `core/database/irc_announce_migration_test.go`; `sources/service.go` gains `limitsInRange`
- `cmd/holyarrs/main.go`, `services.go`: build `sources.IRCService{Store, Vault}`; held-back flag registered, no routes, no connection.

Service surface: `IRCService.{ListNetworks, GetNetwork, AddNetwork, ChangeNetwork, RemoveNetwork, AddChannel, ChangeChannel, RemoveChannel, ListRules, AddRule, ChangeRule, RemoveRule}` plus `NetworkConfig(ctx, id, dial) (irc.Config, error)` and `RuleMatcher(ctx, ruleID)` for Phase B (secrets opened only there). Validation uses `irc.NewClient` (dummy dial) and `irc.NewMatcher`; errors are plain-words sentinels like the Source ones.

## 5. Phase B: runtime and grab path

Files: `sources/irc_runtime.go` (supervisor, ~300 lines), `irc_runtime_events.go`, `irc_announce.go` (Release to `Item`), `feed_found.go` (extracted body of HandleFeed, so feed.go shrinks), `search_announce.go` (`Searcher.OnAnnounce`), tests with the engine's fake server style, `cmd/holyarrs/main.go` wiring, `core/startup` gate.

- Supervision: `IRCRuntime.Sync(ctx)` reads enabled networks (flag on, Sources part on) and, per network, registers a `jobs.Loop{Name:"irc-<id>", Label:network name, Every:0, Run: runNetwork}` with `Registry`; changes (service hooks `OnChange(networkID)`) stop the old loop (cancel ctx) and start a new one. `runNetwork` builds `irc.Config` (secrets opened here), `Dial` = `outbound.PolicyDialer(allow).DialContext` where `allow` comes from `AllowLocal` (as `bridge.go:68`); a policy denial is wrapped with `irc.ErrFatal`. `Client.Run` blocks; a fatal error sets state `failed` + `last_error` and returns nil so the supervisor does not restart a stuck loop; edits restart it.
- Events: `OnEvent` writes state transitions to `irc_networks` (store funcs) and `jobs.Registry.Set("link:irc:<id>", "irc_network", name, state, reason)`; join failures to `irc_channels.last_error`; EventCaseMapping calls `Matcher.SetCaseMapping` on every matcher of the network.
- Announce path: `OnMessage` finds the network's matchers (one per enabled rule on that channel), `Match` returns a `*irc.Release`; the runtime substitutes the passkey mark, builds `Item{Title, Link, Size, Protocol:"torrent", Published: now, InfoHash, GUID: URL without passkey}` and hands `found{src, item, keys}` to a bounded queue (256) drained by one worker calling `Searcher.OnAnnounce`. Full queue: drop and count (event "dropped N announces"). `OnMessage` never blocks.
- `Searcher.OnAnnounce` takes a mutex, runs `releaseSeen(src.ID, title)` (dedupe, restart safe), then the extracted `feedFound` block for one item (match Title, Slots, judge, pick, store `found_by='feed'`, `settleChosen`, `OnChosen`). Held releases are picked later by the existing `HandleGrabHeld` job. Tracker limits: the Source's `limits.grabs_per_window` and `window_seconds` are already enforced by `overGrabLimit` in `pickWinner` (and by `downloads/release_files.go`), so IRC grabs respect them with no new code; `gap_ms` is not used (no outbound searches). Unmatched announces are dropped with the same `drops` reasons and are not stored (an announce flood must not fill `releases`).
- Source health: `Record(ctx, store, srcID, "irc", took, err)` on grab failures so the existing health view and auto-pause (`s.pause`) apply.
- Grab: unchanged. `GrabLink` reveals the passkey from `source.secret_ref`; torrent fetch, local-network rules and proxy checks stay in `downloads`.
- Gate: `startup.FeatureOn(startup.IRCAnnounce)` guards runtime start and (Phase C) route registration, like `ai_apps` in `cmd/holyarrs/modules.go`.

## 6. Phase C: routes, permissions, openapi

New `sources/routes_irc.go` (registered in `Handlers.Routes` only when the flag is on, from `cmd/holyarrs/modules.go`):
- GET `/api/v1/irc/networks` (PermManageLibrary), POST (PermSettings), GET/PUT/DELETE `/api/v1/irc/networks/{id}`, POST `/api/v1/irc/networks/{id}/reconnect`
- POST `/api/v1/irc/networks/{id}/channels`, PUT/DELETE `.../channels/{channel_id}`
- GET/POST `/api/v1/irc/rules`, GET/PUT/DELETE `/api/v1/irc/rules/{id}`, POST `/api/v1/irc/rules/test` (run a rule against pasted announce lines, no network)
Permissions mirror Sources: read = PermManageLibrary, write = PermSettings. Also: `accounts/scopes.go` RoutePerms entries, `scope_routes.go` key scopes, `core/parts/table.go` part `Sources`, `openapi.json`, `testdata/route-table.txt`, `json-keys.txt`, `docs/dev/api-routes.md` (via `go run ./app/backend/tools/apidoc`), view structs with no secret fields. Guard `PUT/DELETE/pause/resume /sources/{id}` for format `irc` Sources (delete removes the rule through cascade; edits of address/key rejected, priority/tags/limits/downloader allowed). `sources/routes_settings.go` lists Sources: show them tagged `format:"irc"`.

Settings key (group `irc`, additions only, Phase B): `announce_queue` (default 256, up to 4096). No daily cap key: `grabs_per_window` covers it. Read with `database.SettingOr`.

## 7. Phase D: frontend

Page `app/frontend/src/routes/settings/sources/irc/+page.svelte` (networks, channels, rules; the Sources page links to it when the flag is on via `session.held('irc_announce')`). Parts in `lib/sources/` (`IrcNetworkForm.svelte`, `IrcChannelList.svelte`, `IrcRuleForm.svelte`, `IrcRuleTest.svelte`, `irc-api.ts`, `irc-types.ts`, `irc.test.ts`), exported from `lib/sources/index.ts`. Text in `lib/core/i18n/messages/en/sources.ts` (or the file in use). Status per network from `/api/v1/health` stage list (kind `irc_network`) plus the network view (`state`, `last_error`). Each file under 800 lines. E2E: `app/tests/sources/irc.spec.ts`, fake `app/tests/fakes/irc.mjs` (a `net.createServer` speaking registration, CAP/SASL PLAIN, JOIN echo, 005 CASEMAPPING, PING; HTTP side `POST /announce {channel,nick,text}` to inject lines, `GET /state` for received lines and a count), port `ircPort` in `ports.mjs`, started in `startFakes()`, flag `irc_announce` added to `heldOn` in `app/tests/setups/server.mjs`. The e2e Source rule serves the `.torrent` from the existing fake indexer.

## 8. Phase E: user docs

`docs/sources/irc.md` (new; set up a network, channels, rules, passkey, what happens on an announce, limits), `docs/run/updates.md` held-back table, `docs/dev/setup.md` switch table, `docs/dev/plugins.md` untouched, `docs/run/outside-hosts.md` (deliberate IRC ports 6667/6697 note), `docs/dev/api-routes.md` regenerated in C. Use the app's own words; run `TestNoBannedWords`.

## 9. Tests and checks per phase

A: store round trips on a real temp DB (`database.Open`), validation sentinels, secret non-leak (JSON of views and records, `%v`/`%+v`, log capture), migration tests like `artist_import_copies_test.go` (rows survive the `sources` rebuild, format `irc` accepted, CHECKs reject bad values), `TestMigrationsUnchanged` snapshot via `-update`. B: runtime against the engine's fake server and `Searcher` test rig (`search_feed_test.go` style): announce becomes a chosen Release, duplicate announce ignored, reconnect after drop, policy denial is fatal, secrets never in events. C: route tests with `routes_rig_test.go`, `TestOpenAPIGenerated`, snapshots. D: `npm run check/lint/test`, e2e `--project=sources`. E: `TestNoBannedWords`, docs build.

## 10. Open points for later phases

- `feedFound` extraction must keep `HandleFeed` behaviour byte for byte (existing feed tests are the guard).
- `releaseSeen` keys on name per Source; two trackers announcing one name stay separate by Source.
- IRC through a proxy is out of scope (the Source `proxy_*` columns stay empty).
- Definitions ship as user-entered rules; a few own-authored templates may be added later as data.

## 11. API shapes (Phase C, final)

All routes exist only while `irc_announce` is on (cmd registers them; with it off the paths are not served). Read routes need Library permission (`manage_library`, key scope `read`); changes need Settings (`settings`, key scope `write`) and, except restart, a password sign-in or an API key (`RequireStrong`). Errors are `{"error": "<plain words>"}`: 400 bad input, 404 `no such network|channel|rule`, 409 name in use / channel in use by a rule / host changed so stored secrets must be typed again, 503 no secrets vault. Secrets are write-only: send them, read back only `has_*` booleans. An empty or missing secret keeps the stored one; `clear_*` removes it. Missing fields keep the stored value (default on create). Rules and channels are reached only through their own network id (else 404). All ids are integers; times are RFC 3339 or null.

Routes (base `/api/v1/irc/networks`):

| Method and path | Body | Answer |
| --- | --- | --- |
| GET `` | | 200 `{"networks": [Network]}` |
| POST `` | NetworkInput | 201 Network |
| GET `/{id}` | | 200 Network |
| PUT `/{id}` | NetworkInput | 200 Network |
| DELETE `/{id}` | | 204 (channels, rules, rule Sources, secrets go) |
| GET `/{id}/status` | | 200 Status |
| POST `/{id}/restart` | none | 202 `{"restarting": true}`; 409 network is off; 503 reader not running |
| POST `/{id}/channels` | ChannelInput | 201 Channel |
| PUT `/{id}/channels/{channel_id}` | ChannelInput | 200 Channel (name fixed) |
| DELETE `/{id}/channels/{channel_id}` | | 204; 409 while a rule reads it |
| GET `/{id}/rules` | | 200 `{"rules": [Rule]}` |
| POST `/{id}/rules` | RuleInput | 201 Rule |
| GET/PUT/DELETE `/{id}/rules/{rule_id}` | RuleInput (PUT) | 200 Rule / 204 |

```
Network {id, name, server "host:port", tls, nick, username, real_name, enabled, allow_local_network,
  has_server_password, sasl_account, has_sasl_password, has_nickserv_password,
  state "idle|connecting|connected|failed|stopped", last_error, last_event_at, connected_at, channels: [Channel]}
NetworkInput {name, server, tls?, nick, username?, real_name?, enabled?, allow_local_network?,
  server_password, clear_server_password, sasl_account?, sasl_password, clear_sasl, nickserv_password, clear_nickserv_password}
Channel {id, network_id, name, has_key, invite_command, enabled, joined, last_error}
ChannelInput {name (# & + !), key, clear_key, invite_command?, enabled?}
Rule {id, network_id, source_id, name, enabled, definition: Definition, has_passkey, kinds ["movie","tv","music"],
  priority 1..50 (default 25), tags, limits {searches_per_window, grabs_per_window, window_seconds, gap_ms, timeout_ms, seed_goal?},
  downloader_id (null = any), allow_local_network, last_announce_at, last_error}
RuleInput {name, enabled?, definition, passkey, clear_passkey, kinds?, priority?, tags?, limits?, downloader_id? (0 = any), allow_local_network?}
Definition {name (set by the server), channels [names on the network], announcers [nicks], lines [{pattern}], url (starts with http(s)://fixed-host, may hold {group} and {passkey}),
  fields {release field: group}, secret_fields [], accept_notice, multiline_timeout_ms}
Status {network_id, name, enabled, state, running, last_error, last_event_at, connected_at, last_announce_at (latest of any rule),
  channels [{id, name, enabled, joined, reason}], rules [{id, name, enabled, last_announce_at, last_error}],
  counts {channels, channels_joined, rules, rules_enabled, announces_handled, announces_dropped}}
```

`announces_handled` and `announces_dropped` cover every network since the app started (one shared queue). A rule's Source (`source_id`, format `irc`) appears in `GET /api/v1/sources` with `format: "irc"`; `PUT`, `DELETE`, `pause`, `resume`, `test` and `try` on it answer 409 "this Source comes from an IRC rule; change, pause or remove it with its rule in the IRC settings", so the page should link those rows to the rule. `POST /sources/check` skips them. The frontend reads the switch from `held` on `GET /api/v1/auth/me`: `irc_announce` is listed there while the switch is off.
