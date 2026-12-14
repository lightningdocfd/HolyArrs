# Draft upstream issue (Idea template). Not posted: the user decides when and whether to post.

## What you would like
Read a tracker's IRC announce channel and turn each matching announce into a Release HolyArrs can pick, next to Torznab, Newznab and RSS Sources. It would ship behind a held-back switch (`irc_announce`, off by default) inside the existing `sources` module, with a settings page at Settings, Downloads, IRC announce.

A working branch exists: https://github.com/lightningdocfd/HolyArrs/tree/claude/irc-torrents-autobrr (not a PR). It has an IRC client built on the standard library only, announce rules, freeleech and category filters, network and rule screens, a fake IRC server for tests, and user and developer docs.

## Why it would help you
Some private trackers only announce new Releases in IRC, and the announce is the fastest way to get a new one before the slots fill. Today that needs a separate program that pushes to HolyArrs.

## How you do it today
A separate announce program, or not at all.

## Questions before any PR
1. Is IRC announce in scope as a held-back feature in `sources`?
2. Licence route: the code is an independent implementation. An existing GPL-2.0 announce program was used only as a black box to compare behaviour. Nothing was copied, no definitions were converted, and fixtures are our own. Any objection, and is a statement from the contributor under CLA section 6 enough?
3. No new dependency was added (standard library only). Is that preferred?
4. Announce rules are written by the user in the app. Should any definitions ship in the repo?
5. A stack of small PRs, in this order: store and migration, engine, runtime and routes, settings page, docs. Refs on the early ones and Closes on the last. Acceptable?
6. IRC uses ports 6667 and 6697 to servers the person chooses, not HTTPS 443. `docs/run/outside-hosts.md` has been updated to say so. Acceptable?
7. CONTRIBUTING says Node 22, setup.md and the Dockerfile say Node 24.

## Stack plan
1. Sources: add IRC announce tables and secrets (migration 0188 and 0189)
2. Sources: add the IRC announce engine
3. Sources: run IRC announce networks and pick announced Releases
4. Sources: add the IRC announce settings page
5. Sources: document IRC announce
(Translations ride with the page PR; they are machine translated and need native review.)
