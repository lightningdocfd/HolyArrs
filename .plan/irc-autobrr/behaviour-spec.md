# Behaviour spec: IRC announce engine

Written from the IRC protocol (RFC 1459, RFC 2812, IRCv3 CAP and SASL) and from what an announce grabber must do. Implementers work from this file and the HolyArrs rules only.

Package: `app/backend/internal/sources/irc` (pure Go, standard library only, no new dependency, no database, no HolyArrs module imports except `core/outbound` via an injected dial function).

## 1. Client

`Config`: Server (host:port), TLS (bool; certificates always verified, no skip option), Nick, User, RealName, ServerPassword, SASL (PLAIN: account, password), NickServPassword, Channels ([]Channel{Name, Key, InviteCommand}), Dial (`func(ctx, network, addr string) (net.Conn, error)`), and Now, timers and timings injectable for tests. A nil clock is ignored. Jitter is clamped to [0,1).

`Dial` must carry its own timeout. The client also abandons a dial and a TLS handshake after `RegisterWait` and closes any late connection. A dial that cannot succeed on retry (policy denial, certificate failure) should wrap `ErrFatal`. `Dial` runs in a goroutine so cancel returns at once; a nil connection with no error is an error.

`Client.Run(ctx)` connects, registers, joins and reads until the context ends or a fatal condition occurs. A second concurrent `Run` or `RunOnce` returns `ErrRunning`. `ErrFatal` means do not reconnect: bad server password (465), 464, 432, SASL failure, or five callback panics in a row. Retryable errors reconnect; a long retry (`LongRetry`, 15 min) applies to a ban ERROR and to the fifth 433.

Panics in `OnMessage` or `OnEvent` close the session and return a retryable error that keeps the stack. Panics in events emitted by `Run` itself are recovered the same way. Five consecutive panicking iterations are fatal.

Registration: optional PASS, `CAP LS 302`, request `sasl` if offered and configured, `AUTHENTICATE PLAIN` with base64 `\0account\0password` in 400-byte chunks, wait for 903 or 904 to 907, `CAP END`, `NICK`, `USER`. SASL failure is fatal with no fallback. A 001 without a completed SASL login when SASL is configured is fatal. 903 is accepted only while a SASL attempt is in flight; replayed 903 to 907 after registration are ignored. The capability wait timer stops once CAP LS is answered. CAP LS after registration is ignored, at most 512 capability names are kept. The welcome must arrive within `RegisterWait` (120 s) of connecting.

Without SASL, a NickServ password sends `PRIVMSG NickServ :IDENTIFY <pw>` after 001 and joins after a NOTICE whose sender nick is NickServ (any case, host and target ignored) containing "you are now identified" or "password accepted" (any case), numeric 900, or the `NickServWait` timeout for any other wording. PRIVMSG, other senders and unprefixed notices never count. A NickServ NOTICE containing "invalid password" or "password incorrect", or a not-registered text ("not registered", "isn't registered", "is not a registered"), before joins start is fatal, names NickServ in the error and sends `QUIT :bye`; all fatal session errors send it. A repeated 001 is ignored.

005 ISUPPORT: `CASEMAPPING` (no token means `rfc1459`; `ascii`, `rfc1459`, `strict-rfc1459`, matched ignoring case; an empty or unknown value means `ascii`; a later 005 applies at once; channel names fold the same way as nicks; `{}|` fold from `[]\` under rfc1459 and strict-rfc1459, `^` from `~` under rfc1459 only), `CHANTYPES`, `NICKLEN` (1 to 200, default 30). The case mapping is reported as `EventCaseMapping` at every session start (rfc1459) and again on 005; an unknown or empty value is reported with `Err` set and applied as `ascii`. `Client.CaseMapping()` returns the current value. The `Matcher` is not linked to the client: the integrator calls `Matcher.SetCaseMapping` with the reported value, and a reconnect resets it, so the event at each session start is how the integrator stays in step. Channels that fold equal under the new mapping are reported as `JoinFailed` and the first in config order wins.

Nick in use (433): append `_`, keeping the nick within NICKLEN, at most five times, then a long retry.

Join: `JOIN #chan key`. With an InviteCommand (a leading `/msg ` or `msg ` is optional; at most 501 characters, longer is refused at config time; template with `{nick}` and `{channel}`, sent as raw `PRIVMSG target :text`) the client sends it, then waits for the INVITE or `InviteWait` (3 s), then sends JOIN. An INVITE only sends JOIN, never repeats the command, and is ignored before joins start, for unconfigured channels, for joined or blocked channels, and while a JOIN is outstanding. A failed invite send is reported and retried. Our JOIN must be echoed within `JoinConfirm` (45 s) or `JoinFailed` "join not confirmed" is reported. 474, 477, 405, 403, 437, 520 retry every `SlowRetry` (15 min); 471, 473, 475 retry with doubling delay (5 s to 5 min cap, reset only after the channel stayed joined `StableAfter`, 2 min); 476 is not retried. Our own PART and a KICK of our nick trigger a rejoin with the same delay rules. PART, QUIT and KICK of others are ignored.

Keepalive: reply to PING with PONG of the same argument (skipped if it cannot be echoed). With nothing read for 4 minutes send our own PING; 2 more minutes of silence drops the connection (retryable).

Reconnect: exponential backoff with jitter, 5 s start, 5 min cap; jitter is added below the cap and subtracted at the cap. The backoff resets when the connection stayed up `StableAfter` after 001. Cancel writes `QUIT :bye` (200 ms write deadline), closes the connection and returns `ctx.Err()` promptly.

Safety:
- Read line cap: 8703 bytes before the line feed (tags up to 8191 plus a 512 byte body, a CR included). A longer line is discarded and counted. LF-only endings are accepted. A line with a CR inside it (not at the end) is dropped whole and counted, so it cannot corrupt the fields; neighbouring lines are unaffected.
- A PING before 001 is answered at once.
- Outbound parameters with CR, LF or NUL are rejected before sending.
- Writes go through one writer goroutine with a bounded queue (1024 lines) so a slow or rate-limited send never blocks the session. Rate: 1 line per 500 ms after a burst of 4. PONG has its own small unpaced queue so keepalive is never starved. The limiter, write deadlines and QUIT deadline use the injected clock.
- Server text is never used as a command; only configured values are sent.
- Invalid UTF-8 is replaced.
- Config: nicks with spaces and channels that fold equal are refused.

Events to `OnEvent`: Connected, CaseMapping, Registered, Joined, JoinFailed, Kicked, Disconnected, Fatal. `OnMessage(Message{Channel, Nick, Text, Time, Tags, Kind})` for channel PRIVMSG and NOTICE; `Kind` is `PRIVMSG` or `NOTICE`. `OnMessage` blocking delays cancel handling, so callbacks must return promptly.

## 2. Announce rules

`Rule`: Name, Channels, Announcers, Lines, multiline timeout (default 3 s, at most 600000 ms), `accept_notice` (default false), URL template, Fields mapping, `secret_fields`. `NewMatcher` deep-copies the rule, so later edits by the caller have no effect. Empty Channels or Announcers, unknown Fields keys, and Fields targets that no pattern defines are invalid.

`LinePattern`: RE2 regular expression with named groups, matched against the message text after stripping mIRC formatting (0x02, 0x03 with optional `fg[,bg]` where a background pair is stripped only after a foreground, 0x0F, 0x16, 0x1D, 0x1F, 0x1E, 0x11). Surrounding whitespace is trimmed. Optional lines may be skipped.

Matching: the channel must be in `Channels` and the nick in `Announcers` (case-mapped, exact). Trust is by nick only, with no host or account check; integrators who need more must filter in `OnMessage`. NOTICE is ignored unless `accept_notice` is set. An unknown `Kind` is rejected. For a multi-line rule the patterns must match consecutive messages from the same announcer in the same channel, each within the timeout of the previous one. A line that does not continue the announce but matches pattern 0 (or an optional skip target) restarts from that line; any other non-matching line resets progress. A message over 2000 bytes from a matching announcer resets that announcer's progress and is not matched. Announcers have independent progress; stale progress is reaped.

Extraction: named groups from all lines merge, first non-empty wins. Passkeys stay out of `Release.Vars`: names `key`, `pass*`, `passkey`, `token`, `secret`, `apikey`, `authkey` and every name in `secret_fields` are excluded (they remain usable in the URL template).

Release fields:
- `title` (required), whitespace collapsed.
- `size`: exact arithmetic, ASCII units. KB, MB, GB, TB, PB and bare K, M, G, T are powers of 1000; KiB and up are powers of 1024. Commas are thousands separators, except one comma followed by one or two digits and no dot, which is a decimal comma. Beyond int64 saturates at MaxInt64. Unparsable gives 0 and a flag.
- `url`: built from the template; `{name}` is URL-escaped (`.` and `..` escaped), `{name|raw}` is not and may not contain Unicode space, control or format characters. An empty variable rejects the announce. The result must be http or https with a host. `{url|raw}` lets the announcer choose the host; pinning a host with a literal base is the integrator's job.
- `freeleech`: allowlist, case-insensitive: fl, free, freeleech, freeleech!, yes, y, on, 1, true, vip, 100, 100%, and the star and check-mark symbols. Everything else is false. `freeleech_percent` of 100 counts.
- `category`, `indexer`, `uploader`, `tags` pass through.
- `infohash`: 40 hex, or 32 base32 converted to lower-case hex.

Invalid rule: zero patterns, bad regex, regex over 2000 bytes, more than 12 lines, missing `title` group, no URL template, empty channel or announcer entries, a template name that is no group, over 4000 compiled steps in total, bad `secret_fields` names. Matcher state is bounded by the announcer and channel counts.

Limits: message text over 2000 bytes is dropped before matching. Matching is linear time (RE2).

## 3. Test requirements

- In-process fake IRC server in a `_test.go` helper (scriptable: capabilities, SASL outcomes, welcome, ISUPPORT, kicks, bans, invite, pings, raw lines, abrupt close, slow writes).
- Table tests for every numbered behaviour above, fuzz tests (`FuzzParseLine`, `FuzzStripFormatting`, `FuzzMatch`) with seed corpora authored by us, `-race` clean, no goroutine leaks (check with a leak helper at test end), no sleeps over 200 ms (inject timers).
- Test files are exempt from the 800-line cap; non-test files are not.

## 4. HolyArrs rules to obey

Go files lowercase_with_underscores, no `util|common|shared|helpers` names, each non-test file under 800 lines, comments explain why with no `#NN`, dates, personal names, em dashes or AI-tool names, banned UI words not used in strings (Grabbed, Connections, Discover, Series, Activity, Wanted, Monitored, Cutoff, Download Client, Interactive Search, Manual Import, Collections). Never open `/home/user/autobrr`.

## 5. Decision history

Earlier rounds changed the text of sections 1 and 2 as follows; the sections above hold the current behaviour.

- Round 2: doubling rejoin delay with stable reset; CAP and SASL timer fixes; NickServ confirm wait; repeated 001 and early INVITE ignored; panic recovery; dial in a goroutine; PING echo guard; rule cost bound; template variable strictness; exact size arithmetic; colour code edge cases; case mapping reported as an event.
- Round 3: sizes moved from 1024 to a 1000 and 1024 split; freeleech deny list replaced by an allowlist; invite flow made send, wait, join; 45 s join confirm and 15 min slow retries; 120 s registration deadline; ban ERROR and fifth 433 changed from fatal to a 15 min long retry; `QUIT :bye` on cancel; NOTICE matching made opt-in with `Message.Kind`. Deliberate differences from the recorded program: no SASL fallback, 2000 byte text cap, always-verified TLS, per-announcer state. Golden cases are in `testdata/announce_golden.json`, each deviation carries a reason, and the test pins their count.
- Round 5: writer goroutine with PONG priority; dial and TLS timeouts; Run-level panic recovery and the five-in-a-row fatal; `ErrRunning`; rule deep copy and validation; `secret_fields`; base32 infohash to hex; unknown Kind rejected; SASL completion tracking; case mapping event at every session start; NICKLEN-aware nick growth; own PART rejoin; INVITE guards; stale state reap.

### Known deliberate deviations from the recorded reference program

| Topic | Recorded program | Ours |
|---|---|---|
| Reconnect backoff | 15 s doubling to a 300 s cap, jitter added, jitter included in the cap | 5 s doubling to 5 min, jitter added below the cap and subtracted at the cap |
| Nick in use (433) | `_0`, `_1`, ... without limit, base nick never shortened, 437 treated alike | `_`, `__`, ... within NICKLEN, five tries then a 15 min retry |
| TLS | verified, with an option to skip verification; verification failure stops the network | always verified, no skip option (a pinned fingerprint opt-in is a possible later addition, not built); failure is fatal |
| Invite command text | placeholders sent literally, `/msg` removed anywhere in the text, repeated about every 46 s | `{nick}` and `{channel}` expanded, only a leading `/msg ` or `msg ` removed, sent once per join attempt |
| QUIT text | `QUIT :bye from <program>` | `QUIT :bye` |
| Repeated short sessions | five sessions under 30 s in 15 min stop the network for good | no permanent stop; reconnects keep following the backoff |
| 433 handling | unbounded | bounded, see above |
| NickServ failure wording | "Invalid password" case sensitive and anchored; account-form second IDENTIFY for "not registered" | case-insensitive contains; "not registered" is fatal at once with no second IDENTIFY |
| Bare CR in a line | joins the next line, which is then discarded | the line holding it is dropped, counted |
