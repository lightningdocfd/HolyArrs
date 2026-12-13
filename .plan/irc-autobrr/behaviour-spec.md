# Behaviour spec: IRC announce engine

Written from the IRC protocol (RFC 1459, RFC 2812, IRCv3 CAP and SASL) and from what an announce grabber must do. Implementers work from this file and the HolyArrs rules only.

Package: `app/backend/internal/sources/irc` (pure Go, standard library only, no new dependency, no database, no HolyArrs module imports except `core/outbound` via an injected dial function).

## 1. Client

`Config`: Server (host:port), TLS (bool; verify certificates always, no skip option), Nick, User, RealName, ServerPassword, SASL (PLAIN: account, password), NickServPassword, Channels ([]Channel{Name, Key, InviteCommand}), Dial (`func(ctx, network, addr string) (net.Conn, error)`), Now/timers injectable for tests.

`Client.Run(ctx)` connects, registers, joins, reads until the context ends or a fatal condition occurs. It returns an error classifying the stop: `ErrFatal` (do not reconnect: banned, bad server password, SASL required but failed) or retryable.

Registration order: optional PASS, then `CAP LS 302`, request `sasl` if offered and SASL configured, `AUTHENTICATE PLAIN` with base64 `\0account\0password` split into 400-byte chunks, wait for 903 (success) or 904/905/906/907 (failure), `CAP END`, `NICK`, `USER`. If SASL is configured and fails, stop with `ErrFatal` (never silently fall back). If no SASL but NickServPassword set, send `PRIVMSG NickServ :IDENTIFY <pw>` after 001, then join after the identify notice or a short timeout.

Welcome (001) triggers joins. Parse 005 ISUPPORT `CASEMAPPING=`; default `rfc1459`, support `ascii` and `rfc1459`/`strict-rfc1459`.

Nick in use (433): append `_` and retry, at most 5 times, then fatal.

Join: `JOIN #chan key`. If InviteCommand is set (for example `msg NickServ invite` style text), send it before joining; the command text is a plain template with `{nick}` and `{channel}` and is sent as a raw `PRIVMSG target :text`. Handle INVITE messages for configured channels by joining. Join failures 471/473/474/475/476 are reported as events with the channel and reason; 474 (banned) is not retried; 471/473/475 are retried with backoff.

KICK of our nick: report event, rejoin after a delay (at least 5 s, exponential, capped 5 min). PART/QUIT of others are ignored.

Keepalive: reply to PING with PONG carrying the same argument. If nothing is read for 4 minutes, send our own PING; if still nothing for 2 more minutes, drop the connection (retryable).

Reconnect: exponential backoff with jitter, 5 s start, 5 min cap, reset after 2 minutes of stable connection. Context cancel closes the connection promptly (within 1 s even when blocked on read) and returns `ctx.Err()`.

Safety:
- Read line cap 8191 bytes (tags included); an over-long line is discarded, not an error, and counted.
- Outbound parameters containing CR, LF or NUL are rejected with an error before sending (no command injection through channel names, keys, nick, templates).
- Outbound send rate: at most 1 line per 500 ms after a burst of 4, so a hostile template cannot flood.
- Server-supplied text is never used as a command; only configured values are sent.
- Invalid UTF-8 is replaced, not dropped.
- On 465/ERROR ":Closing Link ... banned" style messages treat as fatal.

Events delivered to `OnEvent(Event)`: Connected, Registered, Joined(channel), JoinFailed(channel, reason), Kicked, Disconnected(err), Fatal(err). Messages delivered to `OnMessage(Message{Channel, Nick, Text, Time})` for channel PRIVMSG (and NOTICE) only. Tags and prefixes parsed; `Nick` is the prefix nick.

## 2. Announce rules

`Rule`: Name, Channels (allowed channels), Announcers (allowed nicks), Lines ([]LinePattern), Multiline timeout (default 3 s), Output template for torrent URL, Fields mapping.

`LinePattern`: Go RE2 regular expression with named groups, matched against the message text after stripping mIRC formatting (codes 0x02 bold, 0x03 colour with optional `fg[,bg]` digits, 0x0F reset, 0x16 reverse, 0x1D italic, 0x1F underline, 0x1E strike, 0x11 mono). Trim surrounding whitespace. Optional lines may be skipped.

Matching: a message is accepted only if the channel is in `Channels` (case-mapped) AND the sender nick is in `Announcers` (case-mapped, exact, not substring). For a multi-line rule the patterns must match consecutive messages from the same announcer in the same channel within the timeout; a non-matching line resets progress unless the line is Optional. Parallel announcers have independent progress.

Extraction: named groups from all lines merge into a `map[string]string` (later lines do not overwrite earlier non-empty values unless the group name ends with `!`; keep it simple: first non-empty wins).

Release fields derived from variables:
- `title` (required). Whitespace collapsed, trimmed.
- `size`: accept `1.5 GiB`, `700MB`, `1,234.5 MB`, `1048576` (bytes), `1.5 gb` (case-insensitive); SI vs binary: KB/MB/GB/TB are 1024-based (matches tracker convention), `KiB` style also 1024. Result in bytes; unparsable gives 0 and a flag, not a failure.
- `url`: built from the Output template, `{name}` replaced by variable values, URL-escaped by default (`{name|raw}` for unescaped). Result must be http or https with a host, else the announce is rejected. Variables may not contain CR/LF/NUL.
- `freeleech`: true when group `freeleech` (or `freeleech_percent` of 100) is non-empty and not one of `no`, `false`, `0`, `-`.
- `category`, `indexer`, `uploader`, `tags` pass through as strings.
- `infohash` optional, 40 hex or 32 base32, validated, lowercased.

A rule with zero patterns, an invalid regex, a regex over 2000 bytes, more than 12 lines, a missing `title` group, or no URL template is invalid and `NewMatcher` returns an error. Rules are plain data (JSON tags) so they can be stored and edited later.

Limits: message text over 2000 bytes is dropped before matching. Rule matching must never take more than linear time (RE2 only).

## 3. Test requirements

- In-process fake IRC server in a `_test.go` helper (scriptable: capabilities, SASL outcomes, welcome, ISUPPORT, kicks, bans, invite, pings, raw lines, abrupt close, slow writes).
- Table tests for every numbered behaviour above, fuzz tests (`FuzzParseLine`, `FuzzStripFormatting`, `FuzzMatch`) with seed corpora authored by us, `-race` clean, no goroutine leaks (check with a leak helper at test end), no sleeps over 200 ms (inject timers).
- Test files are exempt from the 800-line cap; non-test files are not.

## 4. HolyArrs rules to obey

Go files lowercase_with_underscores, no `util|common|shared|helpers` names, each non-test file under 800 lines, comments explain why with no `#NN`, dates, personal names, em dashes or AI-tool names, banned UI words not used in strings (Grabbed, Connections, Discover, Series, Activity, Wanted, Monitored, Cutoff, Download Client, Interactive Search, Manual Import, Collections). Never open `/home/user/autobrr`.

## 5. Round 2 decisions

These extend or differ from sections 1 to 4.

- Rejoin and kick-rejoin delay doubles from 5 s to the 5 min cap and stays there. The count resets only when the channel had stayed joined for `StableAfter` (2 min).
- The capability wait timer stops once CAP LS is fully answered, so a slow SASL login is not fatal. CAP LS after registration is ignored and at most 512 capability names are kept (`sasl` always kept).
- Joins after NickServ IDENTIFY wait for a confirming notice (wording such as "now identified" or "password accepted") or numeric 900. The "please identify" prompt does not count. The short timeout still applies.
- A repeated 001 is ignored. INVITE before 001 is ignored.
- Reconnect backoff resets when the connection stayed up `StableAfter` after 001, not after dial. Jitter is added below the cap and subtracted at the cap so clients still spread out.
- A panic in `OnMessage` or `OnEvent` during a session closes the connection, stops the reader and is returned as a retryable error.
- `Dial` runs in a goroutine so cancel returns at once even if it ignores the context; a late connection is closed. A dial returning no connection and no error is an error.
- A PING argument that cannot be echoed (control bytes, over the line limit) is skipped instead of ending the session.
- ERROR text containing "banned", "k-line", "g-line", "z-line" or "akill" is fatal.
- Config: nicks with spaces and channels that fold equal under rfc1459 (duplicates) are refused.
- Rules: empty channel or announcer entries are invalid; every `{name}` in the URL template must be a group of some pattern; total compiled size of all patterns (after repeat expansion) may not exceed 4000 steps, which bounds cost per message and memory.
- An empty template variable rejects the announce. A value of "." or ".." is escaped. `{x|raw}` values may not contain any Unicode space, control or format character.
- A message over 2000 bytes from a matching announcer and channel resets that announcer's multi-line progress.
- Sizes use exact arithmetic, units are matched in ASCII only, and a size beyond int64 saturates at MaxInt64.
- Colour code: a background digit pair is stripped only after a foreground; `\x03,5` removes the control byte and keeps ",5".
- Freeleech is also false for none, off, 0%, no%, n, null.
- The announced CASEMAPPING is reported as `EventCaseMapping` (field `CaseMapping`) and via `Client.CaseMapping()`, because `Matcher` is not linked to the client; integrators call `Matcher.SetCaseMapping`.

## 6. Round 3 decisions

Compared against recorded results of another announce program; these adopt or settle the differences.

Adopted:
- Sizes: KB, MB, GB, TB, PB and the bare letters K, M, G, T are powers of 1000; KiB, MiB, GiB, TiB, PiB are powers of 1024. This replaces the 1024 reading in section 2. Commas are thousands separators, except one comma followed by one or two digits and no dot ("1,5 GB"), which is a decimal comma. Saturation at MaxInt64 stays.
- Freeleech is an allowlist, case-insensitive: fl, free, freeleech, freeleech!, yes, y, on, 1, true, vip, 100, 100%, and the star and check-mark symbols. Everything else is false, including partial discounts and "neutral". `freeleech_percent` of 100 still counts. This replaces the deny list in section 2.
- Invite flow: with an invite command the client sends it, then waits for the INVITE (or 3 s) before JOIN. An INVITE only sends JOIN and never repeats the command. A retried join starts the flow again.
- Our JOIN must be echoed within 45 s, otherwise a join-failed event with reason "join not confirmed" is raised. 474, 477, 405, 403, 437 and 520 are reported and retried every 15 min. 471, 473 and 475 keep the growing delay. 476 is not retried.
- The welcome must arrive within 120 s of connecting, otherwise the connection is dropped and retried.
- Five 433 replies, and an ERROR containing "banned", "k-line", "g-line", "z-line" or "akill", are retried after 15 min instead of being fatal. 465, a refused server password and any SASL failure stay fatal.
- On cancel the client writes `QUIT :bye` (200 ms write deadline) before closing.
- `Rule.accept_notice` (default false): the matcher ignores NOTICE unless it is set. NOTICE is still delivered to `OnMessage`; `Message.Kind` is `PRIVMSG` or `NOTICE` and replaces the old `Notice` flag. This reverses section 1 for matching only.

Kept as deliberate differences: SASL never falls back to a plain login; message text over 2000 bytes is dropped; TLS is always verified; multi-line timeout of 3 s with independent state per announcer; titles have whitespace collapsed and text is trimmed before matching; the announce address comes from the template, so `{url|raw}` lets the announcer choose scheme and host. A rule that must pin the host uses a literal base and an escaped variable, and doing so is the integrator's job.

Multi-line restart: a line that does not continue the announce in progress, but does match an earlier pattern, starts a new announce from that line, so a repeated first line replaces the half-read one.

The golden fixtures in `testdata/announce_golden.json` record our expected result per case and a reason in `deviation` when it differs from the recorded program; the test pins the number of deviations.
