---
title: IRC announce code
description: Where the held-back IRC announce feature lives, how its parts fit together and how to run it against the fake IRC server.
level: Expert
sidebar: { order: 6 }
---

IRC announce reads a tracker's announce channel and feeds each matching line into the same Release pick as an Indexer. For users, see [IRC announce](../downloads/irc-announce.md).

## Where it lives

It belongs to the `sources` module. It is held back by the `irc_announce` switch; see [Setup](setup.md#turn-on-a-held-back-feature). With the switch off, its routes are not served and the reader does not start.

| Part | Files in `app/backend/internal/sources/` |
|---|---|
| Engine, no database | `irc/`: `client.go` (connect, register, retry), `session.go`, `register.go` (CAP, SASL, NickServ), `channels.go` (join, invite, key), `rule.go` (the rule format), `match.go` (a matcher per rule, multi-line announces), `template.go` (the torrent address) |
| Records and rules | `irc_service*.go`, `irc_validate.go`, `irc_secrets.go`, `irc_input.go`, `store_irc*.go` |
| Reader | `irc_runtime*.go`: one supervised loop per network, a bounded queue, one worker that calls the Release pick |
| Routes | `routes_irc*.go` |

The engine does not import the database or the rest of the app. A rule is plain data (`irc.Rule`): channels, announcer nicks, line patterns, a torrent address template and a field map. Each rule also gets a real Indexer (a `sources` row) of format `irc`, so limits, priority, tags and the Downloader work unchanged. Passwords, channel keys and passkeys live in the vault; tables hold only references.

A rule also carries what it keeps: `freeleech` (`any` or `only`), `categories` and `exclude_categories` on `irc_rules`. `irc_filter.go` holds the matching and the checks. The reader applies the filter before the queue, so a left-out announce is neither stored nor counted as read; `IRCRuntime.Filtered` counts it. A kept announce marked free gets the freeleech indexer flag, as any Indexer's Release does, and its `category` is stored in the Release's `parsed` JSON, and the Release view shows them. Pick rules can test the flag, but not the category.

Secrets follow two rules. A stored password or key is never sent to a new server or without TLS because of an edit alone: `changeNetwork` refuses a new host or port, or TLS turned off, with `ErrIRCSecretAgain` until each password is typed again and, when a channel keeps a key or an invite command, `clear_channel_secrets` is sent. The invite command is a secret too (kind `irc_invite_command`, `irc_channels.invite_secret_ref`); views give only `has_invite_command`. The old `invite_command` column stays and is read when no vault ref is set. A rule's torrent address may not carry a literal value under a known key parameter (`ircURLSecret`); the key goes through `{passkey}`.

The reader keeps the per-announce cost low. An announce reads the wanted Titles at most once every few seconds (`announceTitleRefs`) and skips the unmatched-name report the feed check makes. Each rule's last announce time and reason are kept in memory and written every few seconds and when the reader stops (`flushNotes`); the status route shows a note not written yet. A restart keeps the network out of every pass until its old loop has ended. The health entries of a removed or renamed network are dropped or renamed on the next pass.

With the switch off, the Indexer routes let a rule's Indexer be paused, resumed and removed (`Handlers.IRCOn`), so turning the feature off strands nothing.

A rule that cannot be read for a moment (the store or the vault fails) stays as it was being read. When the reader starts, it marks every network and channel as not connected, so nothing left by a crash shows as joined.

A refused server password, account or nick stops a network until **Restart**. A ban, a SASL service that is away or missing, and a certificate that fails its check are tried again after 30 minutes, as are channels that refuse a join for a reason only a person can clear. A ban or an outage is rarely over in minutes, and twice an hour does not press the server. The other delays have their reasons beside them in `irc/client.go`.

Outside connections go through `core/outbound`, so the local-network rules apply.

## The announce log

`irc_log.go` keeps the last 200 lines of each channel in memory, at most 400 characters each. The reader adds one entry per listening rule, or one saying why no rule listens, and the worker adds the result. `Matcher.Marks` says what a pattern picked out; `ircLogParts` cuts the already redacted line at those values, so marking never sees unredacted text. `ircRedact` runs before anything is stored: it strips control codes, then hides the connection's secrets, the rules' passkeys, what a pattern captures under a secret name, and any part of an address that reads like a key. A long run outside an address stays, so info hashes can be checked. `GET /api/v1/irc/networks/{id}/channels/{channel_id}/log` needs the settings permission and a strong sign-in, and is left out of the read-only routes.

## Routes

All routes sit under `/api/v1/irc/networks` and exist only with the switch on. See [API routes](api-routes.md#irc). After a route change, update `openapi.json` and the route snapshot, then run `go run ./app/backend/tools/apidoc`.

## Test it

- Go: `go test ./app/backend/internal/sources/...` covers the engine, the service, the reader and the routes. The engine tests use a fake IRC server in the package.
- Browser: `app/tests/fakes/irc.mjs` starts a fake IRC network and a control server. `POST /announce {channel, nick, text}` says a line, `POST /lock` makes a join fail, `POST /drop` closes every connection, `POST /reset` clears state and `GET /state` shows what clients sent. The ports are in `app/tests/fakes/ports.mjs`, and the switch is on in `app/tests/setups/server.mjs`. Run it with:

  ```sh
  npm --prefix app/frontend run e2e -- --project=irc
  ```

Never test against a real IRC network or tracker.

## Related

- [Architecture](architecture.md)
- [Modules](modules.md)
- [Testing](testing.md)
