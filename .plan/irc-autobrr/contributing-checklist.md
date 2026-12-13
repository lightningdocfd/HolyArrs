# HolyArrs contribution checklist (IRC announce feature)

Sources: `.github/CONTRIBUTING.md`, `docs/dev/contributing.md`, `AGENTS.md`, `.github/PULL_REQUEST_TEMPLATE.md`, `.github/CLA.md`, `docs/dev/{modules,architecture,setup,testing}.md`.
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
- [ ] Options to put to the maintainer: (1) clean-room reimplementation of IRC handling, using autobrr only as a behavioural reference; (2) ported code kept in a clearly labelled AGPL-only directory with headers preserved and excluded from commercial licensing; (3) ship as a plugin under its own licence
- [ ] Keep upstream copyright and SPDX headers on any ported file; record provenance (autobrr commit hash) in the PR text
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
- [ ] Respect file size caps (`TestFileSizeCap`, `TestCorePackageSize`): ported autobrr files will likely need splitting

## D. Code rules

- [ ] Comments say why. No issue numbers, dates, names or em dashes (`TestCommentHygiene`). Strip autobrr's comments that violate this
- [ ] Keep existing wording as is unless wording is the task; new app text goes in `app/frontend/src/lib/core/i18n/messages/en/`, not in pages
- [ ] Never rename stored or sent names (tables, columns, settings keys, JSON fields, job names, API paths); add new ones only
- [ ] DB change = new numbered SQL file in `app/backend/internal/core/database/migrations/main/` (or `events/`), next free number, never edit a released one
- [ ] Credentials (NickServ/SASL passwords, channel keys, passkeys in announce URLs) stored via core secrets, never logged, never in settings in plain text
- [ ] A feature that ships switched off registers a held-back switch (`docs/dev/setup.md#turn-on-a-held-back-feature`); list it in setup.md's switch table and `docs/run/updates.md#held-back-features`
- [ ] Routes in each module's `routes.go` with a permission; update `openapi.json` and the route snapshot in the same change; regenerate `docs/dev/api-routes.md` with `go run ./app/backend/tools/apidoc`; `TestOpenAPIGenerated` must pass; released paths and fields never renamed
- [ ] Background workers use the core jobs/startup machinery and stop cleanly on shutdown

## E. Docs

- [ ] Update user docs in `docs/<section>/` for any change users see; use the words the app shows on screen
- [ ] Docs front matter follows neighbours (title, description, level, sidebar order); Starlight build passes
- [ ] `TestNoBannedWords` (app, docs, README) passes
- [ ] Check whether `CHANGELOG.md` expects an entry

## F. Tests and checks (run from repo root; list the ones actually run in the PR)

- [ ] `npm --prefix app/frontend ci`
- [ ] `npm --prefix app/frontend run build` (Go tests serve the embedded web app)
- [ ] `go build ./...` and `go vet ./...`
- [ ] `go test ./...` (long; `make test` sets a 25 min timeout) and `go test -race ./...` (CI runs it)
- [ ] `go test -tags structure ./app/backend/tools/structurecheck`
- [ ] `npm --prefix app/frontend run check`, `run lint`, `run test`
- [ ] `npm --prefix app/frontend run e2e -- --project=<area>` for each changed page (downloads area: `sources`, `downloaders`, `downloads`); install browser once with `npx --prefix app/frontend playwright install chromium`
- [ ] CI also runs amd64 and arm64: avoid platform-specific code
- [ ] Add or update tests for everything changed; Go tests beside the file, web unit as `name.test.ts`
- [ ] Never call a real IRC network or tracker in tests: add a stand-in IRC server under `app/tests/fakes`; use a separate test config and library
- [ ] Confirm CI workflows (`.github/workflows/`) and security scans (CodeQL, osv-scanner, gitleaks) stay green; no secrets committed

## G. Submitting

- [ ] Title commits and PR as `Area: what changes` (for example `Sources: ...`)
- [ ] Commit and PR bodies: plain sentences, no footers or trailers added by tools (AGENTS.md; overrides default Claude attribution lines)
- [ ] Fill in `.github/PULL_REQUEST_TEMPLATE.md` fully: `Closes #`, What changed, Why, How you tested it (commands actually run), checklist boxes
- [ ] Call out anything not verified
- [ ] One feature per PR; link the issue (`Refs #123`)
- [ ] The human contributor reviews the whole patch and owns the submission (AGENTS.md)
- [ ] Do not open a PR from this agent without the user asking
- [ ] Security issues go privately per `.github/SECURITY.md`, never in a public issue
- [ ] Follow `.github/CODE_OF_CONDUCT.md`; every PR is hand-reviewed, nothing auto-merges
