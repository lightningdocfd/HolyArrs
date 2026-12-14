# Overnight hardening log (IRC engine, `app/backend/internal/sources/irc`)

Rules for any session that resumes this work:
- Read this file first. Do the next unchecked round. Update this file and commit and push to `claude/irc-torrents-autobrr` after each round (commit titles `Sources: ...`, no tool trailers, per AGENTS.md).
- Clean-room: implementers and testers never open `/home/user/autobrr`. Only the oracle files in the scratchpad may be read: `/tmp/claude-0/s/039780767769/scratchpad/oracle/` (may be gone after a restart; the golden test in the repo is the durable copy).
- Verify every agent claim yourself: `go vet`, `go test -race -count=10 -failfast ./app/backend/internal/sources/irc/`, structure check (only `TestFileSizeCap` for `mediaservers/service.go` may fail, not ours).
- A previous agent's "all pass" report was wrong once (flaky QUIT test), so always repeat runs.
- Stay inside the engine package. No DB, routes or UI until the maintainer approves upstream. Never open an upstream issue or PR without the user asking.
- If a rate limit stops an agent, resume it with SendMessage rather than starting a new one.

## Rounds

- [x] R0 plan, checklist, spec
- [x] R1 implementation
- [x] R2 adversarial round 1 (22 defects fixed)
- [x] R3 align with recorded oracle behaviour, golden test (185/226 agree, 41 documented deviations)
- [x] R4 adversarial round 2: 5 confirmed bugs (7 skipped tests in `adversarial2_*_test.go`, run with ADV2_RUN_BUGS=1), committed
- [x] R4b independent code review of the whole package: report at `/tmp/claude-0/s/039780767769/scratchpad/review-report.md` (may vanish); findings summarised below
- [x] R4c DONE all 8 targets clean (no crashers) -- long fuzz: script /tmp/claude-0/s/039780767769/scratchpad/fuzzall.sh, logs in scratchpad/fuzzlogs/ (started 03:55 UTC; first target clean). Re-run any target whose log shows a build failure from mid-edit. Commit any testdata/fuzz crashers.
- [x] R5 DONE (verified 6x -race under CPU contention; 22 new tests in round5_test.go; spec sections folded) -- was IN PROGRESS (implementer agent a2a25e35c30ed7f68 was sent the full brief at about 04:15 UTC; resume it with SendMessage if cut off, ask for its report) fix everything confirmed in R4, R4b, R4c; unskip tests
- [x] R6 DONE (40x -race 26 min, cpu 1,2,8, 6 parallel procs, soak x5 all clean) was: script scratchpad/stress.sh, logs scratchpad/stresslogs, summary in stresslogs/summary.log (started about 05:15 UTC); read exit codes then tick. stress: `-race -count=50` in chunks, CPU-contended parallel runs, `-cpu 1,2,8`, goroutine-leak check; fix flakes
- [x] R7 DONE, both bugs fixed and verified (4x -race, SOAK=1). end-to-end style test of Client + Matcher together against the fake server with a realistic multi-announcer session (soak: 100k announces, memory bounded)
- [x] R8 DONE (second oracle pass adopted: NickServ rules, CASEMAPPING unknown=ascii, 8703 line cap, invite cap; deviations table in spec). second oracle pass on connection behaviours that were untested (NickServ notice wording, TLS hostname mismatch, backoff cap) if the oracle binary still exists; otherwise skip
- [x] R9 DONE final verification, update spec and plan docs, final summary for the user

## Findings log

(append one line per round: date, what was found, what was fixed, commit id)

- R4b review findings to fix in R5 (high/medium): TLS handshake needs its own timeout; rate limiter sleeps on the session goroutine so PINGs go unanswered (move writes to a writer goroutine, use injected clock); panics in Run's own emit escape (recover in emit, keep stack, treat repeated panics as fatal); NewMatcher must deep-copy Rule, reject empty Channels/Announcers, validate Fields keys; case-mapping linkage (emit EventCaseMapping at every session start, report unknown value, refoldChannels collision); SASL configured but 001 without 903 must not join (saslDone flag, ignore replayed 903/904, remove dead case "900"); prune s.timers; document nick-only announcer trust.
- R4b low: use two %w so ErrTemplate stays in chain; clamp Jitter to [0,1); document/guard concurrent Run; DialFunc doc must say policy-denied/TLS failure must wrap ErrFatal; Release.Vars may expose passkeys (document or filter); base32 infohash to hex; unknown Kind handling; WithClock(nil); shadowed err in conn.go; param `max` shadows builtin in format.go; own PART should trigger rejoin.
- R4b spec drift to fix: ban fatal and 1024-sizes lines are overridden by section 6; Message lacks Tags and Kind in section 1; restart rule wording; injectable clock claim; fold sections 5 and 6 into 1 and 2.
- R4b test gaps: TLS handshake stall, limiter starving PING, panic in Run's emit, Rule mutated after NewMatcher, empty Channels/Announcers, case-mapping event on reconnect, SASL wanted but 001 without 903, replayed 903.

- Final state: all rounds R0 to R9 done. Verified: 40x -race, cpu matrix, 6 parallel procs, soak x5, 8 fuzz targets x10 min, all clean. Structure check fails only on mediaservers/service.go (802 lines, not ours).

## Wiring phases (started after the engine hardening)

- [x] A records, service, secrets, held-back flag `irc_announce`, migration 0188, design doc `wiring-design.md` (verified: build, vet, new tests, -race sources, structure check; unrelated pre-existing failures: core/startup TestOwnCerts, sources IPv6 tests, webserver static tests)
- [x] B DONE (verified: build, vet, full sources non-race, -race TestIRC|TestAnnounce, feed refactor diff reviewed as mechanical). B runtime and grab path: extract per-item found entry from HandleFeed into feed_found.go, supervised client per network (jobs.Loop), OnMessage to Matcher to Release, passkey link, state events
- [x] C DONE (verified with web app built: cmd/holyarrs, accounts, core/* all pass; only core/startup TestOwnCerts fails, pre-existing). C routes, permissions (accounts.RoutePerms, key scopes, parts), openapi.json, route snapshot, api-routes.md, guard PUT/DELETE/pause on irc Sources
- [x] D DONE (verified: go vet, structure, npm check/lint/test 3367, e2e irc+a11y+phone+desktop 28/28; committed 27c8c7fc). Open: 41 languages hold English placeholders, upstream ships real translations; settings/+layout.svelte change affects ai_apps not-found view; rule limits and field-mapping editor not in UI. D frontend page, i18n, e2e fake IRC server (Node .mjs), add irc_announce to heldOn in app/tests/setups/server.mjs, e2e project sources
- [x] E DONE (user guide docs/downloads/irc-announce.md, dev page docs/dev/irc-announce.md, held-back/outside-hosts/setup updates; verified: worked example run through matcher, 9 quoted strings found in code, word and apidoc tests pass; fixed dev page e2e project name irc). E user docs, outside-hosts note, held-back list (docs/run/updates.md, docs/dev/setup.md), dev docs

## Filters and translations

- [x] Freeleech and category filters on rules (migration 0189), committed 03768312.
- [x] Replayed recorded results of the reference program through our filters: 127 cases, 36 deliberate differences pinned in `sources/irc_filter_golden_test.go`. Known gaps left out: percent filter lists, download volume factor, joining a sub-category.
- [x] Translations for all 43 other languages, committed 180a3cd3 (machine translated, native review wanted).
- [x] Full `-race` run of the sources IRC and filter tests after the filter change: ok in 635s.

## Production-readiness run
- Non-race `cmd`, `accounts`, `core`, `sources`: new failure `TestEveryScreenHasAPart` (the `/settings/irc` page had no row in `core/parts/table_screens.go`). Fixed, now passes. Remaining failures are pre-existing: `TestPolicy_AllowLocalStillRefusesMetadata`, `TestExplainMetadataSource` (IPv6), `TestOwnCerts`, structure cap on `mediaservers/service.go` (802 lines).
- `-race` on all of `sources/...`: hit the 90 minute timeout while only slow tests were running (no hang, no data race reported). `sources/irc` and `core/jobs` passed under `-race`. The IRC/announce/filter subset passed under `-race` earlier (635s). A full-package race run needs a timeout above 3h.
- Still open (human gates): upstream issue, forum post, maintainer approval, licence/CLA statement, CLA bot reply, native review of machine translations.
