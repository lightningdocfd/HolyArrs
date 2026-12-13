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
- [ ] R4 adversarial round 2 on the R3 changes (join timers, invite flow, QUIT, accept_notice, freeleech allowlist, size parser, retry delays), tests in `adversarial2_*_test.go`, report only
- [ ] R4b independent code review of the whole package (concurrency, leaks, error handling, API design), report only
- [ ] R4c long fuzz: each target 10 min, crashers kept as regression seeds
- [ ] R5 fix everything confirmed in R4, R4b, R4c; unskip tests
- [ ] R6 stress: `-race -count=50` in chunks, CPU-contended parallel runs, `-cpu 1,2,8`, goroutine-leak check; fix flakes
- [ ] R7 end-to-end style test of Client + Matcher together against the fake server with a realistic multi-announcer session (soak: 100k announces, memory bounded)
- [ ] R8 second oracle pass on connection behaviours that were untested (NickServ notice wording, TLS hostname mismatch, backoff cap) if the oracle binary still exists; otherwise skip
- [ ] R9 final verification, update spec and plan docs, final summary for the user

## Findings log

(append one line per round: date, what was found, what was fixed, commit id)
