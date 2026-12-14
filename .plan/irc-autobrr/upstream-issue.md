# Ready to post: https://github.com/HolyArrs/HolyArrs/issues/new?template=feature_request.yml
# Type: Idea. Title below. Paste each section into the matching field.

## Title
Sources: read tracker announces from IRC

## What you would like
Let a Source read a tracker's IRC announce channel and turn each matching announce into a Release HolyArrs can pick, next to the Torznab, Newznab and RSS Sources.

How I picture it:
- A new Source format, `irc`. You add a network (server, port, TLS, nick, optional SASL or NickServ login), join channels, and write announce rules that say how to read a line into a title, size, category and download link.
- Passwords, channel keys, invite commands and tracker keys live in the vault. They are write-only in the API and never shown again.
- Rules can limit to freeleech and to chosen categories, and can exclude categories.
- It ships behind a held-back switch, `irc_announce`, off by default, inside the existing `sources` module. The page is Settings, Downloads, IRC announce.

A working branch exists, not a pull request: https://github.com/lightningdocfd/HolyArrs/tree/claude/irc-torrents-autobrr

What is on it:
- An IRC client built on the standard library only (no new dependency; `go.mod` and `go.sum` are unchanged).
- Migrations 0188 to 0190, store files, a supervised runtime, routes with permissions, `openapi.json` and the route snapshot.
- The settings page, a fake IRC server for tests, a Playwright project, user docs and developer docs.
- Text in all 44 languages. The 43 non-English sets are machine translated and need a native review.

Checks run on the branch: `go vet`, the Go tests for the touched modules (also under `-race` for `sources/irc`), the structure check, and the frontend `check`, `lint`, `test`, `build` and the `irc` browser project. Known failures that also happen on a clean `main` in my environment: two IPv6 tests in `sources`, `TestOwnCerts`, and the 800 line cap on `mediaservers/service.go`.

## Why it would help you
Some private trackers only announce a new Release in IRC, and the announce is the quickest way to get it before the slots fill. RSS and Torznab polling are minutes behind. Today that needs a separate announce program that pushes to HolyArrs, so there is one more thing to run and keep in step. This keeps it in the app people already run.

## How you do it today
A separate announce program that pushes to the Downloader, or not at all.

## Questions before I open any pull request
1. Is IRC announce in scope as a held-back feature in `sources`?
2. Licence. The code is an independent implementation. An existing GPL-2.0 announce program was used only as a black box, to compare what each one does with the same input. None of its code, tests, definitions or regexes were copied or converted, and the fixtures are my own. Is that acceptable, and is a statement under the CLA enough?
3. Standard library only for the IRC client. Is that what you want, or would you prefer a library?
4. Announce rules are written by the user in the app. Should any ready-made rules ship in the repo or go through the plugin catalog instead?
5. The branch is large, so I would send it as small pull requests in this order, each with a link to this issue:
   1. Sources: add IRC announce tables and secrets
   2. Sources: add the IRC announce engine
   3. Sources: run IRC announce networks and pick announced Releases
   4. Sources: add the IRC announce settings page (translations ride here)
   5. Sources: document IRC announce
   Is that split fine?
6. IRC uses ports 6667 and 6697 to a server the person chooses, not HTTPS on 443. I updated `docs/run/outside-hosts.md` to say so. Is that acceptable?
7. Side note: `.github/CONTRIBUTING.md` says Node 22, while `docs/dev/setup.md` and the Dockerfile say Node 24.

Disclosure: I built this with a coding agent and will review every patch and own the submission, as AGENTS.md asks.
