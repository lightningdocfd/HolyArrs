---
title: IRC announce
description: Pick up a tracker's new Releases the moment it announces them in an IRC channel, with a network, channels and announce rules.
level: Setup
sidebar: { order: 7 }
---

Some trackers announce each new Release in an IRC channel. IRC announce reads that channel and turns a matching announce into a Release HolyArrs can pick, the same as one from an Indexer. It is for trackers that give you a channel and an announcer.

This feature is held back. It is off until you turn it on.

## Before you start

- A tracker that announces in IRC, and the details it gives you: the server and port, the channel, the announcer's nick, and your passkey.
- A Downloader. See [Downloaders](downloaders.md).
- The switch on (next section).

## Turn it on

1. Add `irc_announce` to `HOLYARRS_FLAGS`, comma-separated:

   ```yaml
   environment:
     HOLYARRS_FLAGS: "irc_announce"
   ```

2. Restart the container.

   You should see **IRC announce** in **Settings**, in the Downloads group.

See [Held-back features](../run/updates.md#held-back-features).

## Add a site from the list

The [HolyArrs Indexers list](https://github.com/HolyArrs/HolyArrs-Indexers) can say how a site announces in IRC: its server, channel, announcer and line patterns. When it has sites to offer, **Settings > IRC announce** shows **Add a site from the list**.

1. Press **Add a site from the list** and choose the **Site**.
2. Check what it shows: the server and channel, the host your passkey is sent to, and, for some sites, the bot that is sent a private message to let you in, with the words.
3. Fill in what it asks for: your **Nick**, your **IRC password**, your **Passkey** and, for some sites, an **Invite key** or a **Channel key**.
4. Press **Save**.

HolyArrs adds the network, the channel and the rule for you. It always uses TLS. If you already added the site's server, it is used as it is, with its nick and passwords. If that network is switched off, it stays off and the form says so.

The list is the same one that brings the sites HolyArrs searches. It is fetched when HolyArrs has none yet, and kept up to date while **Add-on updates** is on. When the list corrects a site's line patterns, rules you added from it take the correction. A rule whose lines you change yourself is yours from then on.

Nothing else is taken by itself. If the list names another server, sign-in, channel, invite command, announcer or download address, or lines this version cannot read, the rule says so and keeps working as it was. Check with the site, then add it again. If the list drops the site, the rule is switched off and says **No longer on the list**. Switch it on to keep using it as your own.

If your site is not on the list, or the button is not there, add it by hand as below.

## Add a network

1. Open **Settings > IRC announce** and press **Add an IRC network**.
2. Type a **Name** and the **Server** as `host:port`, such as `irc.tracker.example.invalid:6697`. No scheme and no path.
3. Leave **Use TLS** on. HolyArrs always checks the server's certificate.
4. Type the **Nick**. **User name** and **Real name** are optional.
5. If the network wants a sign-in, fill in **SASL account** and **SASL password**, or the **NickServ password**. A **Server password** is only for servers that ask for one before you join.
6. Press **Save**.

Passwords are kept encrypted and never shown again. When you change a network, leave a password empty to keep it, or tick the box to remove it.

If you move a network to another host or port, or turn **Use TLS** off, type its passwords again. Saving also removes the channel keys and invite commands of its channels; type them again on each channel. This way a saved password or key is never sent to a new server, or without TLS, by itself. With **Use TLS** off, passwords and keys are sent as plain text, and the form says so.

Leave **Reach the local network** off for servers on the internet.

## Add a channel

Press **Add a channel** on the network.

- **Channel** starts with `#`, `&`, `+` or `!`. You cannot rename it later.
- **Channel key** is for channels that need one. It is kept encrypted.
- **Invite command** is optional. It is sent as a private message to ask a bot to let you in, such as `Bot invite {nick} {channel}`. `{nick}` and `{channel}` are filled in. Up to 501 characters. Many trackers put your key in it, as in `Bot !invite <key>`, so it is kept encrypted and never shown again, like a password. Leave it empty to keep it, or tick the box to remove it.

Each channel shows **Joined**, or **Not joined** with the reason.

The switch beside a channel turns it off without removing it. HolyArrs stops joining it, and keeps its key, invite command and the rules that read it. The network reconnects when you switch a channel.

## Add an announce rule

A rule tells HolyArrs which lines are announces and how to read them. Press **Add an announce rule** on the network. It needs at least one channel.

| Field | What to put |
|---|---|
| **Read these channels** | The channels of this network the announcer posts in |
| **Announcer nicks** | One per line. Lines from anyone else are ignored |
| **Line patterns** | One regular expression per line of the announce, in order |
| **Torrent address** | Starts with `http://` or `https://` and a fixed host. `{name}` fills in a named group, `{passkey}` the passkey. Never type your key into the address: an address with a value after `passkey=`, `authkey=`, `torrent_pass=`, `key=`, `token=` or a similar key name, or with a long key-like run of letters and digits in its path, is refused. Put `{passkey}` there instead |
| **Passkey** | Fills `{passkey}` in the address. Kept encrypted and never put in a Release |
| **Freeleech** | **Any announce** (the default) or **Only freeleech**. See [Filter by freeleech and category](#filter-by-freeleech-and-category) |
| **Other words for free** | Words this tracker uses to mark a Release free, one per line. See [Filter by freeleech and category](#filter-by-freeleech-and-category) |
| **Only these categories** | Category patterns to read, one per line. Empty reads every category |
| **Never these categories** | Category patterns to leave out, one per line |
| **Use it for** | Movies, TV shows, Music |
| **Priority**, **Tags**, **Send to** | As for an Indexer |

Name the parts of a line with named groups, as in `(?P<title>.+)`. The groups HolyArrs reads are `title`, `size`, `url`, `freeleech` and `category`. The title, size and address make the Release. A size in `KB`, `MB`, `GB` or `TB` counts in thousands, so `4.20 GB` is 4.2 GB, and `KiB`, `MiB`, `GiB` or `TiB` counts in 1024s. A single comma with one or two digits after it is a decimal point, as in `1,5 GB`; in `1,234 MB` it separates thousands. Colour and style codes in the line, and spaces at its ends, are ignored before the patterns are tried. Channel names and nicks match in any letter case. The freeleech and category groups are used by the filters below, and a Release keeps them so you can see them in the Releases list.

For an announce of several lines, add a pattern for each line. Press **Optional** on a line the tracker sometimes leaves out. **Wait for the next line (seconds)** is how long HolyArrs waits for each following line, counted from the line before it. Empty uses 3.

Tick **Also read notices** only if the announcer posts in NOTICE lines. By default only normal messages count.

Press **Save**. The rule is saved with its own Indexer, so it also shows under **Settings > Indexers**. Change, pause or remove it from IRC announce, not from there.

## Filter by freeleech and category

A rule can leave out announces before they become Releases. Both filters are on the rule, under **Filters**.

- **Freeleech.** **Any announce** reads every announce. **Only freeleech** reads an announce only when the announcer marks it free. The marker is the rule's `freeleech` group. The words `freeleech`, `free`, `yes` and `true` count as free, in any case, and so does a `freeleech_percent` of 100. A tracker may write something else: list its words under **Other words for free**, one per line. Anything else, or no group, counts as not free.
- **Only these categories.** One pattern per line. An announce is read only when its category matches one of them. Leave it empty to read every category. An announce with no category is left out when this list is filled in.
- **Never these categories.** One pattern per line. An announce whose category matches one of them is left out, even when it also matches the list above.

A pattern ignores case and spaces around it. `*` matches any text, including none, and `?` matches one character. `Movies*` matches `Movies/HD` and `movies`. `*/HD` matches `TV/HD`. Without a wildcard the whole category must match, so `Movies` does not match `Movies/HD`. A pattern is up to 100 characters and a list holds up to 50.

Freeleech and the category lists work together: an announce must pass all three to be read. An announce that is left out is not stored, does not count as read and never reaches your pick rules. The network's status line counts them as **left out by filters**.

Use **Only freeleech** to read free ones only. A Release the announcer marks free also carries the freeleech indexer flag, so a trait with the **Indexer flag** condition can prefer it.

## Worked example

A made-up tracker, `Example Tracker`, announces in `#announce` as `AnnounceBot`:

```text
New: Some.Movie.2020.1080p.WEB-DL-GRP [Movies] 4.20 GB https://tracker.example.invalid/details/12345
```

1. Add the network `Example`, server `irc.tracker.example.invalid:6697`, nick `my-holyarrs`.
2. Add the channel `#announce`.
3. Add the rule `Example Tracker`:
   - **Read these channels:** `#announce`
   - **Announcer nicks:** `AnnounceBot`
   - **Line pattern 1:**

     ```text
     ^New: (?P<title>.+?) \[(?P<category>[^\]]+)\] (?P<size>[\d.]+ [KMGT]i?B) https://tracker\.example\.invalid/details/(?P<id>\d+)$
     ```

   - **Torrent address:** `https://tracker.example.invalid/download/{id}.torrent?key={passkey}`
   - **Passkey:** `0000-not-a-real-passkey`
   - **Use it for:** Movies

An announce like the line above becomes a Release called `Some.Movie.2020.1080p.WEB-DL-GRP`, with a size of 4.2 GB and the category `Movies`.

To read only Movies and TV, and never anything in an `XXX` category, set **Only these categories** to `Movies*` and `TV*`, one per line, and **Never these categories** to `*XXX*`.

## What happens to an announce

1. The announcer's line matches the rule and becomes a Release.
2. HolyArrs checks it against the titles you want, the same way it checks a Release from an Indexer: your pick rules, Slots and tags decide if it is wanted.
3. If it wins, it goes to your Downloader. If a better one is likely, it is held, and the usual held-Release check picks it later.
4. The torrent address is fetched with the passkey filled in at the last moment. The passkey is not stored in the Release.

The rule's **Priority**, **Tags** and **Send to** work as they do for an Indexer. Indexer limits, such as grabs per window, also apply.

An announce that a rule's filters leave out, or for a title you do not want, is dropped and not stored. A Release already seen from the rule is not handled twice.

## See what is being announced

Press **Log** on a channel to see its last lines, newest first. Each shows the time, nick and text, and what happened to it. The parts a rule picked out are marked in the text: title, category, size, freeleech and address, each with its own color and underline, named in the line above the list. What happened is one of:

- **Read**, with the title, category, size and freeleech mark that were read, and whether it was picked, held or not picked.
- **Ignored: not an announcer**, **Ignored: no pattern matched**, **Ignored: notices are not read** or **Ignored: no rule reads this channel**.
- **Part of a longer announce**, for a line of a several line announce that is not complete yet.
- **Left out by filters**, saying whether freeleech or the category did it.
- **Dropped: the queue was full**.

Use it to check that the right lines are read while you write a rule. Only channel lines are shown, never private messages. Passwords, keys and anything in an address that looks like a key are hidden before a line is kept. The list holds 200 lines per channel, is kept in memory only, and is empty after HolyArrs restarts. It needs the same sign-in as changing the network.

## Status and Restart

Each network shows its state: **Waiting**, **Connecting**, **Connected**, **Failed**, **Stopped** or **Off**. It also shows the time of the last announce and a line such as `2 of 2 channels joined · 1 rules on · 40 announces read, 3 dropped · 12 left out by filters`. **Dropped** means the queue was full. **Left out by filters** means a rule's freeleech or category settings did not keep it.

Press **Restart** to disconnect and connect again. It works while the network is on.

## If it does not work

**Symptom.** The network says **Failed** with `the server's certificate could not be checked`.
**Cause.** The server's certificate is not trusted, for example a self-signed one. HolyArrs always checks it.
**Fix.** Use a server with a valid certificate. There is no way to skip the check. HolyArrs tries again every 30 minutes, so a renewed certificate is picked up.

**Symptom.** **Failed** with `SASL login failed`, `server password refused`, `server refused the nick` or a NickServ failure.
**Cause.** The account, password or nick is wrong. HolyArrs stops and does not try again by itself.
**Fix.** Check the SASL account and password, or use the NickServ password instead. Then press **Restart**.

**Symptom.** **Failed** with `our nick is in use`.
**Cause.** Another connection holds your nick, often the one that just dropped, which the server keeps for a few minutes. HolyArrs joined under a different nick, and NickServ did not accept it.
**Fix.** Wait. HolyArrs connects again by itself, at most 5 minutes apart, until it has your nick back. If it never does, someone else is using the nick.

**Symptom.** **Failed** with `banned from the server`, or with a SASL message that the login services are away or not offered.
**Cause.** The server banned you, or its login services are down or do not offer SASL PLAIN.
**Fix.** HolyArrs tries again every 30 minutes by itself, and **Restart** tries now. For a ban that stays, ask the network's staff.

**Symptom.** **Failed** with `the connection settings cannot be used`.
**Cause.** The server address or a name has a form the client refuses.
**Fix.** Check **Server** is `host:port` and the names have no spaces.

**Symptom.** A channel says `Not joined: could not join`.
**Cause.** The channel needs a key or an invite, or you are banned from it.
**Fix.** Add the **Channel key** or an **Invite command**.

**Symptom.** The network is **Connected** and joined, but no Release shows up.
**Cause.** The announcer nick is spelled differently, no pattern matches the line, or the rule's filters leave the announce out.
**Fix.** Copy a real announce line and check each pattern against it. Nicks must be spelled as the announcer's, though letter case does not matter. The rule shows its last error. Check **Filters** too: **Only freeleech** needs a `freeleech` group in the pattern, and a category list needs a `category` group, or every announce is left out. The **left out by filters** count rises when this is the cause.

**Symptom.** The rule shows `an announce could not be read` or `an announce was not handled`.
**Cause.** The line matched but the Release could not be built or stored.
**Fix.** Check the torrent address and that every `{name}` in it is a named group of a pattern.

**Symptom.** A local server never connects.
**Cause.** Servers on your own network are blocked.
**Fix.** Turn on **Reach the local network** for the network, and for the rule if the torrent address is local too.

## Turn it off again

If you take `irc_announce` out of `HOLYARRS_FLAGS`, the reader stops and **Settings > IRC announce** is gone. The Indexers its rules made stay on the **Indexers** page, where you can still pause, resume or remove them. You cannot change them there.

## Limits

- HolyArrs trusts the announcer by nick only. Anyone who holds that nick on the network could post an announce.
- Pick rules cannot prefer or avoid a Release because of its category. The category only filters what a rule reads.
- An announce is one chance. Announces made while HolyArrs was disconnected are not replayed. Pair this with an Indexer if you must not miss a Release.
- IRC does not go through a proxy.
- A rule reads text. It does not log in to the tracker, so the torrent address must work with a passkey alone.

## Security

- Passwords, channel keys, invite commands and passkeys are stored encrypted and are never shown or logged. The API gives only whether one is set.
- A saved password or key is not sent to a new host or port, or without TLS, until you type it again.
- The server's certificate is always checked.
- An announce cannot change the fixed host at the start of the torrent address. If that site redirects the download, HolyArrs follows, as it does for any Indexer, and does not pass the address on as a referrer.
- The IRC server uses the port you type, such as `6697`. See [Outside addresses](../run/outside-hosts.md#irc-servers-you-add).

## Related

- [Indexers](sources.md)
- [Downloaders](downloaders.md)
- [Held-back features](../run/updates.md#held-back-features)
- [IRC announce for developers](../dev/irc-announce.md)
