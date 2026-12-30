---
title: Downloaders
description: Connect qBittorrent, Transmission, Deluge, rTorrent, aria2, SABnzbd or NZBGet so HolyArrs can send Releases and import the finished files.
level: Setup
sidebar: { order: 2 }
---

Connect your download app so HolyArrs can send it Releases and import what finishes.

HolyArrs does not download by itself. It hands each Release to a Downloader, follows it, and imports the files.

| Kind | Apps |
|---|---|
| Torrent | qBittorrent, Transmission 4 or newer, Deluge, rTorrent (with or without ruTorrent), aria2 |
| Usenet | SABnzbd, NZBGet |

## Before you start

- You are the owner or an admin.
- Your download app is running and you can open its web page.

## Add a Downloader

1. Open **Settings > Downloaders**.
2. Press **Add a Downloader**.
3. Under **Which app**, pick your app.
4. Type a **Name**.
5. Type the **Address**, the app's web page, such as `http://192.168.1.10:8090`. For rTorrent, see [rTorrent address](#rtorrent-address). For aria2, see [aria2 address](#aria2-address).
6. Fill in the sign-in. See [Sign-in for each app](#sign-in-for-each-app).
7. Press **Save**, then **Test** on the row.

   You should see **Working** next to the name.

:::caution
If HolyArrs and the Downloader run in separate containers and see the download folder under different paths, imports fail. Fill in the path pair under [Paths](#paths) before the first download.
:::

## Sign-in for each app

| App | What to enter | Where to find it |
|---|---|---|
| qBittorrent | **API key** (qBittorrent 5.2 or newer) or **Username and password**. Leave both empty when qBittorrent lets HolyArrs in without signing in (Bypass authentication for clients on localhost or in whitelisted IP subnets) | Options > Web UI |
| Transmission | Username and password, empty if it asks for none | Transmission settings |
| Deluge | Web UI password, no username | Deluge Web UI |
| rTorrent | Username and password of the web server in front of rTorrent, empty if it asks for none | Your web server or seedbox settings |
| aria2 | **Secret token**, the `rpc-secret` (or `--rpc-secret`), no username. Leave it empty only if aria2 runs without one | `aria2.conf` |
| SABnzbd | API key | Config > General |
| NZBGet | Username and password, empty if NZBGet lets HolyArrs in without them | NZBGet settings |

HolyArrs stores keys and passwords encrypted and never shows them again. Leave the field alone to keep the stored one. When you change the address to another host, type the key again. HolyArrs never sends a stored key to a new host.

## rTorrent address

HolyArrs talks to rTorrent over XML-RPC. The **Address** is that link, not the ruTorrent page.

| Setup | Address |
|---|---|
| crazymax/rtorrent-rutorrent | `http://host:8000/RPC2`. Port 8080 there is the ruTorrent page |
| Through ruTorrent | `http://host:8080/plugins/httprpc/action.php`, or `/rutorrent/plugins/httprpc/action.php` when ruTorrent sits under `/rutorrent`. `/plugins/rpc/rpc.php` works too |
| Seedbox | The link your seedbox gives, such as `https://host/user/RPC2` |

An address with no path gets `/RPC2`. Tested with rTorrent 0.16.25 and ruTorrent 5.3.18.

HolyArrs fetches each `.torrent` file itself and sends it to rTorrent, so rTorrent never contacts the Indexer.

### rTorrent on a seedbox

When rTorrent runs on another machine, HolyArrs cannot see its download folder. Set up a sync that copies the finished files to a folder HolyArrs can see. Then add a path pair under [Paths](#paths): **What rTorrent sees** is the seedbox folder, such as `/home/user/downloads`, and **What HolyArrs sees** is the local folder the sync fills.

## aria2 address

HolyArrs talks to aria2 over JSON-RPC. The default **Address** is `http://host:6800/jsonrpc`.

- An address with no path gets `/jsonrpc`.
- An address ending in `/rpc` is switched to `/jsonrpc`.
- Tested with aria2 1.36.0. aria2 1.34 or newer is needed.
- HolyArrs uses JSON-RPC because some aria2 builds leave XML-RPC out.

HolyArrs fetches each `.torrent` file itself and sends it to aria2, so aria2 never contacts the Indexer. HolyArrs sends torrents and magnet links only; it never uses aria2 for direct downloads.

For a very large `.torrent`, raise `--rpc-max-request-size` (2M by default). Keep `rpc-save-upload-metadata=true` so a torrent HolyArrs sent survives an aria2 restart. aria2 then leaves a `<hash>.torrent` copy in its download folder, and HolyArrs does not delete it. HolyArrs also asks aria2 to write its session file as soon as it has taken a Release, so a killed aria2 finds it again with `--save-session` and `--input-file`. Keep `--max-download-result` at 1 or more (the default is 1000): at 0, aria2 drops a download the moment it finishes, so HolyArrs never sees one finish and nothing is imported.

HolyArrs adds every torrent and magnet started, whatever `--pause` or `--pause-metadata` say: aria2 copies those onto each download it takes, and nothing would start a download that arrived paused.

A private torrent gets only its own trackers: HolyArrs clears aria2's `bt-tracker` list for it.

Some aria2 images stop seeding as soon as a download finishes (`seed-time=0`). Private trackers may count that against you, so raise it there.

aria2 forgets finished downloads when it restarts. If that happens before HolyArrs imports one, its row shows the download as gone, and says aria2 restarted and forgot it. Nothing is deleted, and the files stay where they are.

When aria2 reports an error on a download, HolyArrs shows it as paused with aria2's message. aria2 tries it again after its next restart, so HolyArrs does not fail it or delete its files.

A speed limit set on an aria2 Downloader goes on its own downloads, not on aria2's `max-overall` limits: another app's downloads in the same aria2 keep their speed, and the limits in `aria2.conf` stay as they are. HolyArrs holds the limit in memory, so set it again after HolyArrs restarts; a download already running keeps the limit it was given until then.

### aria2 on a seedbox

When aria2 runs on another machine, add a path pair under [Paths](#paths): **What aria2 sees** is aria2's folder, and **What HolyArrs sees** is the local folder your sync fills.

## Choices

For qBittorrent these sit under **More options**.

### Category

HolyArrs files its downloads under this category and only follows that category.

Movies, shows and music can each have their own category. Leave one empty and HolyArrs takes a category your client already has that fits, such as `tv` or `radarr`.

If Sonarr, Radarr or Lidarr still use that torrent client, turn on **Show only HolyArrs items**. HolyArrs then takes none by itself: an empty one uses the main category, and you can still choose others. Categories already filled in stay when you turn it on, so check that none of them belongs to another app. SABnzbd and NZBGet do not have this switch: there, choose categories those apps do not use.

| App | How the category works |
|---|---|
| qBittorrent | Made for you if missing |
| SABnzbd | Must exist first, under Config > Categories |
| Transmission | Stored as a label |
| Deluge | Stored as a label, in lower case. In HolyArrs, use only lower-case letters a to z, digits, `-`, `_` and `.` |
| rTorrent | Stored as the label in `d.custom1`, shown in ruTorrent's Label column |
| aria2 | A folder, not a label: aria2's download folder plus the category. Two apps that use the same folder name share those downloads |
| NZBGet | Sent as the download category |

### Category after import

For qBittorrent, choose **Leave categories unchanged**, **Single category**, or **Separate categories by type** under **Category after import**. Existing single-category settings keep their behavior.

When enabled, select a destination from the connected client's categories. Movie, show, and music destinations can differ; an empty destination leaves that type in its current category. New connections and clients whose category list cannot be read use text entry. A destination must differ from the main download categories.

HolyArrs moves a torrent once its import is complete. This needs **HolyArrs can change this Downloader** on; an incomplete season pack waits until all its files are imported.

### Priority and tags

**Priority** runs 1 to 50. The lowest number is used first, and equal numbers take turns. With **Tags**, only titles that share a tag use this Downloader. Untagged titles use untagged Downloaders.

### Paths

Open **Path mapping** and add a pair when the two apps see the download folder under different names. A pair with the same path on both sides renames nothing, but tells HolyArrs where this Downloader's files are. The first column is named after the Downloader's app, such as **What qBittorrent sees**, and the second is **What HolyArrs sees**. Example: the Downloader saves to `/data/torrents` and HolyArrs sees it as `/downloads`. **Add a path pair** adds a row.

The better fix is one shared parent folder mounted at the same path in both containers. See [Folders](../../start/folders/).

HolyArrs reads a finished download's folder only inside its save folder (`HOLYARRS_SAVE_PATH`) or a path pair. A download that is one single file can also be imported from elsewhere when both apps see it at the same path. When a download's folder is saved anywhere else that HolyArrs can see, its card in Needs a decision names a folder: add a path pair for it or for a folder above it, with the same path on both sides when both apps see it there. For a SABnzbd or NZBGet without path pairs, **Test** can add it for you. HolyArrs then imports the downloads that waited for it; **Import again** on the card tries one yourself.

### Reach the local network

On by default, since Downloaders usually run at home. Turn it off for a Downloader on the internet.

### HolyArrs can change this Downloader

Off means new downloads still go there, but HolyArrs never pauses, changes or removes anything already in it. Use it for a Downloader you share with other apps.

### Remove after import

For SABnzbd, NZBGet and plugins with their own download type, such as Soulseek, and on by default. Once a download HolyArrs sent is fully imported, HolyArrs removes the job and its files from the Downloader. Your Library copy stays. Files the import left out, such as a bonus track or a cover, go too. If an album still misses a track and HolyArrs could not tell what one of the music files is, the download stays and History says so: match the file by hand, then remove the download yourself.

A plugin's files stay when your Library folder is inside the download (or the download is inside your Library), when the download is a whole save folder, or when another download in the same plugin uses them. Nothing is removed while a path pair has **Place a link instead of copying** ticked. A plugin that cannot delete files keeps the job, and History shows its reason.

This choice needs **HolyArrs can change this Downloader** on.

### Remove after seeding

Torrent Downloaders only, and off by default. When it is on, HolyArrs removes a torrent it sent once the import is done and seeding is over. Seeding is over when the torrent app stops seeding it on its own. With qBittorrent and rTorrent you can also set a ratio goal or a seeding time goal; whichever comes first counts. An unknown ratio or seeding time never counts.

An Indexer can have its own seeding goal (see [Indexers](sources.md)). A torrent from that Indexer uses the Indexer's goal instead of the Downloader's, and qBittorrent gets it when HolyArrs sends the torrent.

With no goal on the Indexer or the Downloader, a stopped qBittorrent torrent counts as seeded only once it reached one of its share limits in qBittorrent (its own, or qBittorrent's for all torrents). A torrent you pause yourself stays.

A torrent whose import was refused goes the same way once seeding is over, with its files, when **Remove failed downloads** is on. It is never removed before then, so a private tracker does not count it against you.

**Also delete its files** deletes the downloaded files too. HolyArrs keeps them when your Library folder is inside the download (or the download is inside your Library), when the download is a whole save folder, when another torrent in the same app uses the same files, when a Library file is a link to them (**Place a link instead of copying**), or when they are HolyArrs's own files in its config folder. Downloads in a folder of their own there, like `/config/downloads`, are deleted as usual. Every removal shows in History.

Any removal works this way, by hand or on its own: while another torrent in the same app (a cross-seed) still uses the files, they stay and History says why. Remove every copy at once to delete them. On the Downloads page, cross-seeds of the same files show as one row with a ×2 (or more) mark; its details list each tracker's torrent. A cross-seed twin in a second torrent app is not detected, so leave **Also delete its files** off if you cross-seed between apps.

This choice needs **HolyArrs can change this Downloader** on.

### Give up on dead torrents sooner

Under **When downloads go wrong**, open **Advanced: stalled, dead and removed downloads**. Off by default. A torrent fails, and HolyArrs searches again, when it is stuck finding its files for longer than the minutes you set, or when it stays slower than the speed you set for the hours you set. Paused and queued time does not count, and neither does time when the computer was asleep or HolyArrs or the Downloader was off. The speed check also starts over when two or more downloads that had already started all stood still for the **Stalled after** time, as with a VPN that dropped. A shorter outage counts as slow.

With **Remove failed downloads from the Downloader** off, a torrent that timed out can start downloading again later and give you a second copy. When sending a replacement for a single movie or episode, HolyArrs checks that qBittorrent shows the new torrent in the same category. Only then does it pause the old torrent if it is still waiting for its file list or still stalled at the same progress with no data moving. You can start it again in qBittorrent. Nothing is deleted.

If a later search picks the paused torrent again, HolyArrs asks you to decide. Resume it in qBittorrent and try again, or choose another Release.

This needs **HolyArrs can change this Downloader** and a Torznab Indexer or a public site built into HolyArrs. If you turned off **Remove stalled and dead torrents too**, HolyArrs respects that choice even when the setting is hidden. HolyArrs skips tagged, force-started or shared torrents, packs, torrents marked private and those with their own seeding rules.

A Torznab Indexer can pass along private torrents before qBittorrent knows they are private. To keep those magnets running, set a seeding goal on the Indexer or tag the torrent `holyarrs-keep` in qBittorrent.

Decypharr works as a qBittorrent or SABnzbd Downloader. By default it makes links into a mounted drive instead of files. For those, add a path pair under [Paths](#paths), even if both sides are the same, and tick **Place a link instead of copying**. The drive must be at the same path in Decypharr, HolyArrs and your media server. Your media server also needs the download folder, at the same path as in HolyArrs.

A finished Usenet download stays in its Downloader for as long as a Library file is a link to its files, also when you remove it in HolyArrs without its files: Decypharr as a SABnzbd Downloader deletes the files with every removal. History says **Left in** the Downloader. About ten minutes after you removed it, it shows on **Downloads** again as one from outside HolyArrs. You can remove it there once the Library file is gone or replaced, or in the Downloader itself, which breaks the link.

## Follow a download

A title's page shows each download: waiting its turn, downloading with speed and time left, stalled, or failed with the reason.

**Add a torrent** on **Downloads** sends your own torrent to a Downloader.

Press **Mark failed** to end a download you do not want. HolyArrs then:

1. Adds that Release to the title's **Turned down** list so it is not picked again.
2. Removes it from the Downloader, with its files.
3. Searches again and sends the next best Release.

rTorrent cannot delete files over XML-RPC, so HolyArrs deletes them itself where its save folder or path pairs reach them. Otherwise the files stay on the rTorrent machine. The same goes for aria2, which never deletes files.

If nothing else passes your rules and no copy is in place, the title shows **Needs a decision**. With **When a download fails and nothing else passes** set to **Keep waiting**, it is looked for again instead: the feed check and the nightly search send the next Release that passes when one appears.

## Row states

| State | Meaning |
|---|---|
| **Working** | Answered the last check |
| **Paused** | You paused it. Nothing new is sent; current downloads are still followed |
| **Resting** | It did not answer, so HolyArrs waits until the time shown |
| **Not answering** | The last check got no answer |
| **Sign-in refused** | The key or sign-in was turned down |

**Pause** and **Resume** on the row stop and start sending. A Downloader that stops answering is skipped for up to 30 minutes.

## If it does not work

**Symptom:** The SABnzbd test fails when **Address** uses a host name.
**Cause:** SABnzbd refuses host names it does not know.
**Fix:** Use its IP address, or add HolyArrs' host name to `host_whitelist` in SABnzbd under Config > Special.

**Symptom:** SABnzbd says the category is missing.
**Fix:** Make the category in SABnzbd under Config > Categories, then press **Test**.

**Symptom:** Deluge does not work.
**Fix:** In the Deluge Web UI, connect to your daemon yourself and turn on the Label plugin. HolyArrs does not pick a daemon.

**Symptom:** The rTorrent test says 404 or not found.
**Cause:** The port or path is wrong. With crazymax/rtorrent-rutorrent, 8000 is XML-RPC and 8080 is the ruTorrent page.
**Fix:** Use `http://host:8000/RPC2`, or a ruTorrent path from [rTorrent address](#rtorrent-address).

**Symptom:** rTorrent says `not allowed for untrusted connections`.
**Cause:** ruTorrent blocks a command HolyArrs needs.
**Fix:** Update ruTorrent, or point the **Address** at rTorrent's `/RPC2`.

**Symptom:** rTorrent refuses a Release with a size limit error.
**Fix:** Raise `network.xmlrpc.size_limit` in rTorrent's config. In crazymax/rtorrent-rutorrent, set `XMLRPC_SIZE_LIMIT`.

**Symptom:** The aria2 test says `Unauthorized`.
**Fix:** Copy `rpc-secret` from `aria2.conf` into **Secret token**, then press **Test**.

**Symptom:** The aria2 test says 404 or not found.
**Fix:** The address ends in `/jsonrpc`, not `/rpc`. See [aria2 address](#aria2-address).

**Symptom:** aria2 shows a download paused with `error: ... file exists` (error 13).
**Cause:** The files were already in that folder before aria2 took the torrent. HolyArrs does not delete them.
**Fix:** Move or delete the old files yourself, or set `check-integrity=true` in `aria2.conf` so aria2 checks them.

**Symptom:** aria2 refuses a Release with `already in aria2 in another folder`.
**Cause:** The same torrent is in aria2 under a folder that is not this Downloader's category.
**Fix:** Remove it in aria2, or let it finish there.

**Symptom:** The aria2 test says `HolyArrs can never see one finish`.
**Cause:** `max-download-result=0` in `aria2.conf`: aria2 drops a download as soon as it finishes, so nothing is left to import.
**Fix:** Raise it, for example `max-download-result=1000`, then press **Test** again.

**Symptom:** A `.torrent` or `.nzb` from an Indexer with a proxy is refused.
**Cause:** Transmission, Deluge, rTorrent, aria2 and NZBGet cannot take those files through a proxied Indexer yet. Magnet links work.

**Symptom:** A row says **Check whether this download arrived**.
**Cause:** The connection dropped while qBittorrent, Transmission, Deluge, rTorrent, aria2 or NZBGet was taking a Release. HolyArrs does not send it again by itself.
**Fix:**
1. Look for the download in the Downloader app. If the Downloader is down, wait until it answers, then look.
2. In HolyArrs, press **Give up on it**. The download stays in the Downloader. Pick another Release under **Needs a decision** if you want one.

If a row is still there after about 15 minutes, Health shows a warning for that Downloader, and Home soon after. It goes away once no send is left unconfirmed.

**Symptom:** **Sign-in refused**.
**Fix:** Copy the key or password from the Downloader, type it again, press **Test**.

More in [Troubleshooting](../../help/troubleshooting/).

## For experts

<details class="ha-more"><summary>How HolyArrs picks a Downloader</summary>

- Torrent Releases go to torrent Downloaders, Usenet Releases to Usenet.
- Lowest priority number first. Equal numbers take turns.
- Paused and resting Downloaders are skipped.
- A send that failed because the Downloader did not answer is not forgotten. When that Downloader answers again, HolyArrs sends the same Release again if it still looks alive (a torrent with no seeders does not), or searches the title again. This runs once per half hour at most, a few titles a minute, and the History says "Sent … again after … recovered" or "Picked again after … recovered". A send that may have been accepted is never repeated; it waits for you.
- If every Downloader that could take a Release is resting, or stops answering while it is sent, the send waits until the first one is back and is tried then. After five tries it goes back to wanted.
- If one refuses a Release, the next of the same kind is tried (**Try the next Downloader**).
- Sends to one Downloader are spaced 2 s apart by default.
- Tags must match. Untagged titles go to untagged Downloaders.

</details>

<details class="ha-more"><summary>Stop all automatic downloads</summary>

On **Settings > Download Handling**, turn off **Download on its own** and press **Save**. Searches, feed checks and Keep up to date still list what they find, but nothing is sent until you choose a release yourself. Downloads already running carry on.

</details>

<details class="ha-more"><summary>When downloads go wrong: what counts, and the settings</summary>

HolyArrs treats these like **Mark failed**:

- The Downloader gives up (missing parts, failed repair). Its reason is shown.
- The download holds programs such as `.exe`, `.bat`, `.scr` or `.lnk`, including `movie.mkv.exe`. Programs in an archive with no video or music count too. HolyArrs sees those once the download is finished and unpacked, and then removes it at once, also while it seeds. It stays when 20 MB or more of other files came with them, when an archive beside them or inside them was not opened, and when HolyArrs took in the torrent on its own or qBittorrent already held it outside the categories of HolyArrs.
- The download looks fake: a password note, only archives with no video or audio, or a web shortcut with no media beside it. Torrent file lists are read as soon as they arrive, so a fake fails before it downloads.
- The files do not match the Release name. The import is refused and the download removed: a Usenet job at once, a torrent under **Remove after seeding** once seeding is over. A download that already placed files in your Library stays.
- No progress for the give-up time. Waiting its turn, paused in the Downloader, and repairing or unpacking at 100% do not count.
- The download was removed outside HolyArrs. It is replaced with the next Release. A torrent the Downloader removed the moment it finished, for example at a seed ratio it already met, is imported instead when its files are complete in its save folder.
- qBittorrent answered yes to the send but HolyArrs never saw the torrent there, for example because qBittorrent could not fetch the link. History says so, and qBittorrent's own log may say why. It is replaced under the same setting as a download removed outside HolyArrs.

These settings sit under **When downloads go wrong** on **Settings > Download Handling**. Press **Save** in the bar that appears after a change.

A setting that only works with one kind of Downloader shows only once one of that kind is added: the torrent settings need a torrent Downloader, **Import a pack's episodes as each one finishes** needs a qBittorrent HolyArrs may change, and **Prefer** with **Wait for the other kind** needs both Usenet and torrent Downloaders. What you saved before stays, so it comes back as it was.

| Setting | Default | Change it when |
|---|---|---|
| Remove failed downloads from the Downloader | on | You want to inspect failures (off). On also deletes their files |
| Remove stalled and dead torrents too (shown while Remove failed downloads is on) | on | You want them to keep seeding (off). A torrent tagged `holyarrs-keep` in the download app is never failed for stalling. A stalled Usenet job is removed either way |
| When a download fails and nothing else passes | Ask me | You want HolyArrs to keep looking on its own (**Keep waiting**). Only when no copy is in place |
| Add matched titles to your Library | off | You want a sure match already in a Downloader added without searching |
| Automatically import matched external downloads | off | You add torrents in your client yourself, in a HolyArrs category, and want them imported once finished. They need a title match, fill only copies you do not have, and stay in the client. Hands-off mode and Look only folders are respected |
| Import a pack's episodes as each one finishes | off | You want to start watching while a pack still downloads (qBittorrent only). See [Show downloads](../shows/downloads.md) |
| When you remove a download: **In the download app** | Remove it | You want it kept there (**Leave it there**). HolyArrs then takes it off Downloads and never removes, clears or moves it again. It shows again once you add it again, or when a search picks the same Release for a title you left wanted (block the Release to prevent that); when you add it in the app itself, a torrent app other than qBittorrent must have been without it for an hour first |
| When you remove a download: **This release** | Block, search again | You pick the next Release yourself (**Block it only**), or the same one may be picked again (**Don't block it**) |
| Stalled after (hours) | 6 | Your downloads are slow by nature. Range 0.1 to 168 (6 minutes to 7 days). The stall clock pauses while the Downloader is unreachable or checking the torrent, for 10 minutes after it comes back or HolyArrs starts, and across a gap in polling (the computer slept, or HolyArrs was down). |
| Try the next Release after (hours) | 24 | You prefer waiting over replacing. Counted from the last progress. Range: the stalled time up to 720. While you leave it as it was, it follows a higher **Stalled after (hours)** as you type, and goes back when you lower that again. If you changed it yourself and it is still lower, the save is refused and points to it |
| Replace downloads removed outside HolyArrs | on | You remove downloads on purpose. Off makes the title wait for you |
| Try the next Downloader | on | You want one Downloader only |

</details>

<details class="ha-more"><summary>Lock a Downloader read only from the server</summary>

Set `HOLYARRS_READONLY_DOWNLOADERS` to a comma list of Downloader ids or addresses:

```
HOLYARRS_READONLY_DOWNLOADERS=http://your-server:8080
```

A listed Downloader stays read only whatever its switch says, even after remove and re-add. The switch shows as locked, and the Downloads page hides controls on its rows.

</details>

<details class="ha-more"><summary>Removing, NZBGet removals, API</summary>

- **Remove** is refused while the Downloader has active downloads. Pause it, let them finish, then remove.
- NZBGet deletes files whenever a download or its history entry is removed, so HolyArrs refuses removals that ask to keep files.
- rTorrent cannot delete data over XML-RPC. When a removal asks to delete files, HolyArrs deletes them itself where its save folder or path pairs reach them. Otherwise the files stay on the rTorrent machine and HolyArrs logs why.
- On **Downloads**, an rTorrent row offers **Pause** and **Resume**, but not the other qBittorrent controls.
- aria2 deletes nothing over JSON-RPC. When a removal or **Mark failed** asks to delete files, HolyArrs deletes only the files aria2 reported, plus their `.aria2` control file, where its save folder or path pairs reach them.
- Some aria2 images run a hook, such as the `delete.sh` in aria2-pro, that deletes unfinished files on any remove, even when HolyArrs asks to keep them. HolyArrs cannot stop that; turn the hook off in the image if you want them kept.
- On **Downloads**, an aria2 row offers **Pause** and **Resume**, but not the other qBittorrent controls.
- A removal the Downloader does not answer, or fails, is tried again on its own, waiting longer after each try: from a minute up to an hour.
- A removal the Downloader refuses outright, such as a plugin that cannot delete files, is not tried again on its own. History shows its reason with **Remove (keep files)** and **Cancel removal**. HolyArrs never switches to keeping the files by itself. Cancel leaves the download in the Downloader, where it shows as an outside row.
- Every Downloader route is in `http://your-server:6262/api/v1/openapi.json`.

</details>

## Reserve space for unpacking

Turn on the [held-back feature](../run/updates.md#held-back-features) `unpack_space`, then open **Settings > Download Handling**. **Reserve space for unpacking** starts off.

1. Turn it on and enter each **Download folder** as HolyArrs sees it. A single mapped folder is filled in for you. Use a folder on the actual download drive.
2. Enter an **Unpack folder** if the Downloader writes the output on another drive. Leave it empty for the same drive.
3. Set the estimated unpacked size. At 160%, a 10 GB archive needs another 16 GB. When the import copies files to a Library folder on another drive, HolyArrs keeps that room on the Library drive by itself. Turn on the extra copy option as a fallback: it keeps the room on the unpack drive when HolyArrs knows of no such copy, or cannot measure the Library drive.
4. Save. Check **Downloads** for **Waiting for space** and how much more room the Release needs.

HolyArrs keeps the minimum free space from your file settings. It counts only the bytes still to download, estimates the output for Usenet and suspected archives, and uses the sizes in RAR headers when it unpacks. The estimate can be wrong. The final space check still applies.

HolyArrs checks folders on each drive together. On a NAS share, a pool such as mergerfs or Unraid user shares, or a Windows drive in WSL2, it uses the free space the folder reports. A pool can report the space of all its disks together, so one disk can still fill up first. Missing folders and unknown Release sizes can prevent a check. New sends wait until space can be checked. For a read-only Downloader or one without individual pause controls, HolyArrs can hold new sends only. It leaves transfers you paused alone. Turning the setting off lets HolyArrs resume transfers it paused on the next check. If you resume a transfer while space is still low, HolyArrs can pause it again.

## Related

- [Indexers](../sources/)
- [History](../history/)
- [Folders](../../start/folders/)
