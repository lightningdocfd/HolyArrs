# IRC announce grabbing: implementation plan

Status: the standalone engine (`app/backend/internal/sources/irc`) is built, adversarially tested and compared with recorded autobrr behaviour. Not built yet: database records, secrets, the connected runtime, grab path, routes, UI, docs. Still gated on maintainer approval upstream. Gate: maintainer approval in an upstream issue (see `contributing-checklist.md` section A).

## 1. Findings that change the plan

### 1.1 "Reuse a lot with minimal changes" does not hold
autobrr's IRC stack is about 6k lines in `internal/irc` (handler 2,843, service 965, channel state machine 811, and others) plus about 4k in domain, indexer and release code. The parts worth taking are small. The rest is wired into autobrr's own database layer, SSE, event bus, proxy service, filters and push actions.

| Piece | Size | Portable? |
|---|---|---|
| Announce line parser (`domain/irc_parser.go`, `ParseLine`, named-group regex) | ~270 LOC | Yes, nearly as is |
| IRC casemapping, HTTP proxy dial | ~230 LOC | Yes, but HolyArrs already has `core/outbound` |
| Indexer definition YAML structs | part of 918 LOC | Yes, schema only |
| `handler.go`, `service.go`, state machines | ~5k LOC | No: tangled with autobrr DB, SSE, health, notifications. Rewrite against HolyArrs jobs, store, secrets |
| `release.Process`, filters, dedupe, push actions | ~2.7k LOC | No: replace with HolyArrs `sources` judge/choose/grab |
| 126 definition YAMLs (+19 deprecated) | data | Licence and provenance unclear (no header, some cite other projects) |

Result: a fully new implementation (see 1.4); nothing is ported.

### 1.2 Licence and CLA conflict (blocker)
- autobrr: GPL-2.0-or-later per SPDX headers; `channel_state_machine.go` and `irc_parser.go` have no header; YAML definitions have none.
- GPL-2.0-or-later may be used under GPLv3 and combined into an AGPL-3.0 work. Have a lawyer or the maintainer confirm.
- The HolyArrs CLA (section 3) lets the maintainer relicense contributions commercially. Ported autobrr code cannot be relicensed that way by us. CLA sections 6 and 8 also require third-party work to be disclosed and marked "Submitted on behalf of a third-party".
- Decision needed from the maintainer before porting a line. DECIDED by the user: write the IRC code fresh (behavioural reference only), port nothing, author our own definitions. See 1.4.

### 1.3 Scope and precedent
- No upstream issue or PR mentions IRC or autobrr (searched open and closed). Issues are enabled, 253 so far.
- Upstream issue 2048 (one request fetched 9 .torrent files, "daily slot burn") shows maintainers care about tracker load. An IRC grabber must dedupe and respect the same limits.
- Plugin route is not viable: plugins only get HTTPS/HTTP through a proxy, no raw TCP (`docs/dev/plugins.md:38-45`, `:247-262`). A built-in feature behind a held-back switch is the realistic route.

## 1.4 Decision: original implementation, autobrr as a behavioural oracle

Chosen route. We write our own code and use autobrr only as a black box to check behaviour. This removes the CLA section 3, 6 and 8 problems because no autobrr expression enters the repo.

Rules (keep a provenance log in the PR text):
1. Spec first. A behaviour spec is written from the IRC protocol (RFC 1459/2812, IRCv3 SASL and CAP specs), autobrr's user documentation and observed behaviour. Implementers work from the spec, not from autobrr source.
2. No autobrr source, tests, definitions, comments, identifiers or regexes are copied or paraphrased line by line. No cherry-picks, no vendored files.
3. Agents that already read autobrr source (the inventory agent) do not write implementation code. Implementation agents get the spec and HolyArrs rules only and are told not to open `/home/user/autobrr`.
4. The oracle runs as a separate process, built from autobrr's own repo outside this repo. It is never linked, vendored or shipped. Its code and test data stay out of the HolyArrs tree.
5. Our fixtures are authored by us: our own announce lines, our own rule definitions. We record what the oracle returned for them as plain expected values (facts), not its test files.
6. Our own definitions are written from scratch for a few trackers' public announce formats, or users supply them. Do not convert autobrr's YAML.
7. State it openly in the upstream issue and PR: independent implementation, autobrr used for behavioural comparison only. The human contributor attests originality under CLA section 6. This lowers legal risk a lot but is not legal advice or a guarantee, and the maintainer decides.

Oracle harness (dev tool, lives outside the PR, in `.plan/` or a scratch dir):
- Build autobrr from `/home/user/autobrr/autobrr`, run it with a throwaway config and database.
- Start the same fake IRC server our e2e tests use. Configure an autobrr network, channel and a filter that matches everything, and a "test" action or webhook to a local capture server.
- Replay a corpus of announce lines (ours). Compare for each line: matched or not, extracted fields (title, size, torrent URL, freeleech flag), and handling of edge cases (colour codes, bold, case-mapping, long lines, duplicate announces).
- Report differences as a table. Each difference is triaged: our bug, intended deviation (documented), or oracle quirk.
- Separately compare connection behaviour: registration order, SASL versus NickServ, invite on join, reconnect after drop, nick collision, ban handling.

## 2. Design (fits existing architecture)

Module: inside `sources` (layer 6). No new module, so no `allow.go` layer change. Reuse `Searcher.OnChosen` (wired in `cmd/holyarrs/main.go`) to reach `downloads` without importing it.

| Concern | Approach | Evidence |
|---|---|---|
| Source kind | New Source `format` value `irc`. Needs a migration that widens the CHECK (as `0121_source_sites.sql` did) | `0002_domain.sql:123` |
| Tables | New tables owned by `sources` (networks, channels, announce rules). Next migration is `0188_<name>.sql` | `0187_plugin_media_server.sql` is latest |
| Connection | `jobs.Loop` with `Every: 0` per enabled network, ctx-aware reconnect with backoff | `core/jobs/supervisor.go:67`; register in `cmd/holyarrs/main.go` |
| Network dial | `outbound.PolicyDialer(...).DialContext`, then `tls.Client` | `outbound/dial.go:31`; precedent `sources/bridge.go:68` |
| IRC client | A maintained MIT/BSD library (autobrr uses `ergochat/irc-go`; verify licence and AGPL fit) or a minimal in-house client | new go.mod dependency needs maintainer OK |
| Credentials | NickServ/SASL/channel keys and tracker passkeys via `core/secrets` `secret_ref`, never logged | `sources/source_secrets.go` |
| Announce to Release | Parse line, build a `found` item, then reuse the judge/choose path used by `HandleFeed`; dedupe with `releaseSeen` | `sources/feed.go:92`, `decide.go:162`, `choose.go:79`, `store_health.go:142` |
| Torrent fetch | Authenticated HTTP via `core/outbound` using the announce URL plus passkey | existing Source HTTP clients |
| Held-back switch | Flag `irc_announce`, listed in `core/startup/held_features.go`; routes gated with `startup.FeatureOn`; rows in `docs/dev/setup.md` and `docs/run/updates.md` | `cmd/holyarrs/modules.go:26` |
| Routes | `sources/routes_irc.go` with permissions; update `openapi.json`, `tools/structurecheck/testdata/route-table.txt`, `docs/dev/api-routes.md` | AGENTS.md |
| UI | Settings page beside `routes/settings/sources`; parts in `lib/sources/` via `index.ts`; text in `lib/core/i18n/messages/en/` | existing pattern |
| E2E | `app/tests/fakes/irc.mjs` (`net.createServer`), register in `startFakes()` and `ports.mjs` | `app/tests/fakes/index.mjs` |

Additional repo rules found in review (details in the checklist): five structurecheck snapshots to regenerate, `accounts.RoutePerms` and key-scope entries for every route, `tableOwner` entries for new tables, pure-Go dependencies only (arm builds use `CGO_ENABLED=0`), no AI attribution strings in code, CHANGELOG untouched, and `docs/run/outside-hosts.md` needs a deliberate update because it promises HTTPS 443 only.

Constraints to design around: 800-line file cap (`TestFileSizeCap`), SQL only in `store*.go`, comment hygiene, banned words (do not write "Connections", "Grabbed", "Download Client", "Discover" in UI text or docs; use the app's own words).

Security defaults: TLS on, verify certificates by default (autobrr allows skip-verify; make it an explicit per-network opt-in or omit), SASL required when credentials are set (autobrr falls back silently), stop on ban and nick-loss loops, rate-limit announce handling, reject announce URLs that fail the outbound address policy.

## 3. Delivery: a stack of small PRs

One feature per PR. Branch each from `main`, not from this planning branch.

0. Issue and forum thread (no code). Includes the licence question and the placement question.
1. `Sources: add IRC network and channel records`: migration, types, store, secrets, held-back flag. Tests.
2. `Sources: parse IRC announce lines`: rule format, parser, table tests. Own definitions only. Oracle comparison run before opening the PR.
3. `Sources: keep IRC announce channels connected`: client, `jobs.Loop`, reconnect, auth, fake IRC server tests.
4. `Sources: grab releases announced on IRC`: found, judge, choose, grab, dedupe, torrent fetch. Integration test with fakes.
5. `Sources: IRC announce settings page`: routes, openapi, snapshot, api-routes, UI, i18n, e2e project `sources`.
6. `Docs: IRC announce`: user docs, held-back list, dev docs.

PRs 1 to 4 may merge with the feature still off, so each ships safely.

## 4. Running the work with parallel agents, cheaply

- Agents get a fixed brief with file paths and the rules from the checklist, so none re-reads the docs.
- Read-only exploration on Haiku; implementation and review on Sonnet.
- Parallel only on disjoint files: (a) parser + tests, (b) migration + store + secrets, (c) fake IRC server, (d) docs. Client runtime (3) and grab path (4) go after (a) and (b), in series.
- Agents write long output to files and return under 400 words.
- Final gate run once by the main session: build, vet, test, structure, race, frontend check/lint/test, e2e `sources`. Run everything locally: PR CI only covers the Docker build, Trivy, arm compile, CLA and CodeQL.

## 5. Questions for the maintainer (put in the upstream issue)

1. Is IRC announce in scope at all, as a held-back feature in `sources`?
2. Licence route: we are writing an independent implementation and using autobrr only as a test oracle. Any objection?
3. May we add an IRC client dependency, and which?
4. Should definitions ship in-repo (data files) or be user-supplied?
5. Is a stack of 6 PRs acceptable?
6. IRC uses ports 6667/6697 to user-chosen servers, not HTTPS 443: acceptable exception to `outside-hosts.md`?
7. Node version: CONTRIBUTING says 22, setup says 24.

## 6. Engine status (end of overnight hardening)

- Code: about 5k lines non-test, standard library only, every non-test file under 800 lines, package `irc` under `sources`.
- Tests: table, fuzz (8 targets, 10 min each, clean), adversarial (two rounds, 27 defects fixed), golden announce test (226 cases, 41 documented deviations), end-to-end and 100k-announce soak, stress (40 repeated -race runs, cpu 1/2/8, 6 parallel processes).
- Spec: `behaviour-spec.md` has the final behaviour plus a decision history with the deliberate deviations from the recorded oracle.
- Open before an upstream PR: maintainer approval and licence question (section 1.2, 1.4); wiring (store, secrets, jobs.Loop, grab path, routes, snapshots, UI, docs); possible opt-in for self-signed TLS; decide how definitions ship; resolve the Node 22 vs 24 doc mismatch; `.plan/` must not be in the PR branch.
