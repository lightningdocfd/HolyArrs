# HolyArrs contribution checklist (IRC announce feature)

Sources: `.github/CONTRIBUTING.md`, `docs/dev/contributing.md`, `AGENTS.md`, `.github/PULL_REQUEST_TEMPLATE.md`, `.github/CLA.md`, `docs/dev/{modules,architecture,setup,testing}.md`.
Revised after an adversarial review against CI workflows, structurecheck tests and docs. Corrections are marked (review).
Status key: [ ] open, [x] done, [!] blocker needing a maintainer answer.
This folder is planning only. Drop `.plan/` before cutting the real PR branch from `main`.

## A. Gate: before any code

- [ ] Search open and closed upstream issues and PRs for IRC / autobrr / announce work (AGENTS.md)
- [ ] Ask on the community forum (https://community.holyarrs.com) whether IRC announce is wanted; it is the place for early ideas
- [ ] Open one upstream issue: what, why, scope, and the licence question (A3). Use `.github/ISSUE_TEMPLATE/feature_request.yml`
- [ ] [!] This is a new feature, so WAIT for the maintainer's OK in the issue before building (CONTRIBUTING step 2). The "small fix" shortcut does not apply
- [ ] [!] Ask the maintainer whether this should be a core module, part of `sources`/`downloads`, or a plugin (AGENTS.md: plugins live in HolyArrs/HolyArrs-Plugins; core changes only when the plugin system itself must change). A new module needs an issue first (modules.md)
- [ ] [!] Licence/CLA decision (see section B) recorded in the issue before porting any autobrr code
- [ ] Agree on how to split the work: one feature per PR, so propose a stack of small PRs

## B. Licence and CLA (highest risk)

- [ ] HolyArrs is AGPL-3.0; CLA section 3 lets the maintainer also relicense contributions commercially
- [ ] autobrr is GPL-2.0-or-later (SPDX headers, to be confirmed file by file). GPL-2.0-or-later code can be combined into an AGPL-3.0 work, but its copyright holders have NOT granted the commercial relicensing the CLA gives the maintainer
- [ ] CLA section 6: contribution must be "original creation" with full third-party licence details disclosed
- [ ] CLA section 8: third-party work is submitted separately and marked "Submitted on behalf of a third-party: autobrr"
- [ ] Options to put to the maintainer: (1) clean-room reimplementation of IRC handling, using autobrr only as a behavioural reference; (2) ported code kept in a clearly labelled AGPL-only directory with headers preserved and excluded from commercial licensing; (3) plugin: NOT feasible, plugins get only allowlisted hosts on TCP 443/80, no raw sockets (`docs/dev/plugins.md:42,255`) (review)
- [ ] If anything is ported: keep autobrr's copyright notice in the file (this repo uses no SPDX headers, so add a plain notice) and record provenance (autobrr commit hash) in the PR text (review)
- [ ] CLA bot checks every commit author and every noreply Co-authored-by trailer; unlinked commit emails fail it, and so do more than 250 commits. Never cherry-pick autobrr commits: it would demand their authors' CLAs (review)
- [ ] Audit every new Go dependency's licence (IRC client library, parser libs) for AGPL compatibility
- [ ] Indexer definition YAML files: confirm licence and authorship before copying any
- [ ] On the first PR, reply to HolyArrs Bot with exactly: `I have read the CLA and I agree to it.` (normal comment, not a review). If contributing for an employer, ask first (CLA section 5)

## C. Where code goes (architecture rules)

- [ ] Backend in `app/backend/internal/<module>/` with `routes.go`, `service.go`, `store.go`, `types.go` and tests
- [ ] Frontend in `app/frontend/src/lib/<module>/`, front door `index.ts`; e2e in `app/tests/<module>/`; user docs in `docs/<section>/`
- [ ] Cross-module calls only through a module's Go service or frontend `index.ts`, never its store or files
- [ ] Import only a lower layer (`tools/structurecheck/allow.go` is the source of truth); no import of `discover`
- [ ] SQL only in the owning module's `store*.go`, over its own tables; store funcs take `database.Querier`; other modules' rows only via their service by ID
- [ ] Every outside call (including any raw network dial) goes through `core/outbound`
- [ ] No `util`, `common`, `shared` or `helpers` folders; a part goes in `lib/ui` only if two or more modules use it
- [ ] Go files lowercase with underscores; Svelte PascalCase; TS, docs, tests, deploy files kebab-case
- [ ] New module only if unavoidable: backend folder, layer slot in structurecheck, line in `wiring.go`, `lib/<module>/` and `app/tests/<module>/` if it has screens
- [ ] Caps: 800 lines per non-test `.go`/`.svelte`/`.ts` file under `app/` (exemption map is empty); 25 non-test Go files per core package; plugin limit is 10 hosts (review)
- [ ] A new table needs a `tableOwner` entry in `tools/structurecheck/allow.go`; a new module (avoid) also needs the `Modules` slice, `layers`, `wiring.go` and `cmd/holyarrs/router.go`. Note `plugins` and `storage` exist beyond the 23 listed in modules.md (review)
- [ ] New Go dependencies must be pure Go: CI builds linux/arm/v7 and arm64 with `CGO_ENABLED=0`. No dependency allowlist exists, but the Trivy image scan fails on fixable CRITICAL/HIGH findings (review)

## D. Code rules

- [ ] Comments say why. No `#NN`, ISO dates, "Luis" or em dashes (`TestCommentHygiene`). The same test rejects `claude|codex|OMC|co-authored-by|generated with` on any code line outside the AI feature, so no AI attribution strings in code or fixtures (review)
- [ ] Keep existing wording as is unless wording is the task; new app text goes in `app/frontend/src/lib/core/i18n/messages/en/`, not in pages
- [ ] Never rename stored or sent names (tables, columns, settings keys, JSON fields, job names, API paths); add new ones only
- [ ] DB change = new numbered SQL file in `app/backend/internal/core/database/migrations/main/` (or `events/`), next free number, never edit a released one
- [ ] Credentials (NickServ/SASL passwords, channel keys, passkeys in announce URLs) stored via core secrets, never logged, never in settings in plain text
- [ ] A feature that ships switched off registers a held-back switch (`docs/dev/setup.md#turn-on-a-held-back-feature`); list it in setup.md's switch table and `docs/run/updates.md#held-back-features`
- [ ] Snapshots: structurecheck keeps FIVE files in `tools/structurecheck/testdata/`: `baseline-migrations.txt`, `route-table.txt`, `json-keys.txt`, `header-literals.txt`, `sql-outside-store.txt`. A new migration, route, JSON struct tag or Header literal fails until they are regenerated with `-update` (review)
- [ ] A new route also needs an `accounts.RoutePerms` entry (`accounts/scopes.go`), a key scope (`scope_routes.go`) and part ownership (`core/parts/table.go`) (review)
- [ ] Routes in each module's `routes.go` with a permission; update `openapi.json` and the route snapshot in the same change; regenerate `docs/dev/api-routes.md` with `go run ./app/backend/tools/apidoc`; `TestOpenAPIGenerated` must pass; released paths and fields never renamed
- [ ] Background workers use the core jobs/startup machinery and stop cleanly on shutdown

## E. Docs

- [ ] Update user docs in `docs/<section>/` for any change users see; use the words the app shows on screen
- [ ] Docs front matter follows neighbours (title, description, level, sidebar order); Starlight build passes
- [ ] `TestNoBannedWords` (frontend, docs, README, openapi.json) passes. Case-sensitive bans include Grabbed, Connections, Discover, Series, Activity, Wanted, Monitored, Cutoff, Quality Profile, Root Folder, Download Client, Interactive Search, Manual Import, Collections. `check-words.mjs` repeats it inside `npm run build` (review)
- [ ] `docs/run/outside-hosts.md` says every outside address uses HTTPS 443. IRC uses 6667/6697 (user-chosen servers), so that page and the proxy statement need a deliberate change (review)
- [ ] Do NOT edit `CHANGELOG.md`: the maintainer writes it at release (`docs/dev/releasing.md`) (review)

## F. Tests and checks (run from repo root; list the ones actually run in the PR)

- [ ] Toolchain: Go 1.27.4 (`go.mod`), Node 24 (`docs/dev/setup.md` and the Dockerfile). CONTRIBUTING.md still says Node 22; trust setup.md and mention it in the issue (review)
- [ ] `npm --prefix app/frontend ci`
- [ ] `npm --prefix app/frontend run build` (Go tests serve the embedded web app)
- [ ] `go build ./...` and `go vet ./...`
- [ ] `go test ./...` (long; `make test` sets a 25 min timeout) and `go test -race ./...` (CI runs it)
- [ ] `go test -tags structure ./app/backend/tools/structurecheck`
- [ ] `npm --prefix app/frontend run check`, `run lint`, `run test`
- [ ] `npm --prefix app/frontend run e2e -- --project=<area>` for each changed page (downloads area: `sources`, `downloaders`, `downloads`); install browser once with `npx --prefix app/frontend playwright install chromium`
- [ ] PR-triggered CI is only `build.yml` (Docker build, Trivy, arm compile and vet), `cla.yml` and `codeql.yml`. testing.md mentions race and multi-arch jobs, gitleaks, osv-scanner and a docs build that I did not find running on PRs, so run everything locally, including `go test -race ./...` (review)
- [ ] `.gitleaksignore` uses path:rule:line fingerprints; editing a listed test file shifts lines (review)
- [ ] Add or update tests for everything changed; Go tests beside the file, web unit as `name.test.ts`
- [ ] Never call a real IRC network or tracker in tests: add a stand-in IRC server under `app/tests/fakes`; use a separate test config and library
- [ ] Fakes are Node `.mjs` files in `app/tests/fakes/` (not Go)
- [ ] No secrets committed; CodeQL and Trivy must stay green

## F2. Scope check (review)

- [ ] README and docs do not exclude IRC. README lists Sources as Torznab/Newznab, Prowlarr or Jackett only; the one stated non-goal is "Downloading by itself", which announce grabbing does not breach
- [ ] The roadmap lives outside the repo: check it and the forum before the issue

## G. Submitting

- [ ] Title commits and PR as `Area: what changes` (for example `Sources: ...`)
- [ ] Commit and PR bodies: plain sentences, no footers or trailers added by tools (AGENTS.md; overrides default Claude attribution lines)
- [ ] Fill in `.github/PULL_REQUEST_TEMPLATE.md` fully: `Closes #`, What changed, Why, How you tested it (commands actually run), checklist boxes
- [ ] Call out anything not verified
- [ ] One feature per PR; link the issue. The template says `Closes #`, CONTRIBUTING says `Refs #123`: use `Refs` for the early PRs in the stack and `Closes` only on the last, and say so in the issue (review)
- [ ] The human contributor reviews the whole patch and owns the submission (AGENTS.md)
- [ ] Do not open a PR from this agent without the user asking
- [ ] Security issues go privately per `.github/SECURITY.md`, never in a public issue
- [ ] Follow `.github/CODE_OF_CONDUCT.md`; every PR is hand-reviewed, nothing auto-merges
