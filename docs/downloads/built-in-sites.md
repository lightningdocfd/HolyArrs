---
title: Built-in sites
description: "Add Knaben, TorrentsCSV, SubsPlease, Nyaa, YTS, The Pirate Bay, LimeTorrents, Tokyo Toshokan, Bangumi Moe, TorrentDownload, 1337x, Torrent9, BigFANGroup, ACG.RIP, EZTV, Internet Archive, Mikan, IPTorrents, TorrentDay, TorrentLeech, ImmortalSeed, HD-Space or any UNIT3D tracker as an Indexer, with no Jackett or Prowlarr in between."
level: Setup
sidebar: { order: 4 }
---

HolyArrs can read many torrent and Usenet sites itself, and any tracker that runs UNIT3D. You do not need Jackett or Prowlarr for them.

The sites come from a signed list at the [HolyArrs indexers website](https://github.com/HolyArrs/HolyArrs-Indexers), not from the app. HolyArrs fetches it when it starts, so it needs the internet once. After that it keeps the list and works from it. A new install with no list yet offers only UNIT3D: press **Refresh list**.

Each one becomes an ordinary Indexer. Priority, use and limits work as on any other Indexer. See [Indexers](sources.md).

## The sites

The table shows the sites at the time of writing. **Add an Indexer** and **Add-ons** > **Indexers** always have the current list.

| Site | For | Needs | Newest list |
|---|---|---|---|
| Knaben | Movies, shows, music | Nothing | Yes |
| TorrentsCSV | Movies, shows, music | Nothing | No, search only |
| SubsPlease | Shows (anime) | Nothing | Yes |
| Nyaa | Shows and movies (anime) | Nothing | Yes |
| YTS | Movies | Nothing | Yes |
| The Pirate Bay | Movies, shows, music | Nothing | Yes |
| LimeTorrents | Movies, shows, music | Nothing | Yes |
| Tokyo Toshokan | Shows and movies (anime) | Nothing | Yes |
| Bangumi Moe | Shows and movies (anime) | Nothing | Yes |
| TorrentDownload | Movies, shows, music | Nothing | Yes |
| 1337x | Movies, shows, music | Nothing | Yes |
| Torrent9 | Movies and shows | Nothing | Yes |
| BigFANGroup | Movies, shows, music | Nothing | Yes |
| ACG.RIP | Shows and movies (anime) | Nothing | Yes |
| EZTV | Shows | Nothing | Yes |
| Internet Archive | Movies, shows, music | Nothing | No, search only |
| Mikan | Shows and movies (anime) | Nothing | Yes |
| IPTorrents | Movies, shows, music | Your own user ID and passkey | Yes |
| IPTorrents (cookie) | Movies, shows, music | Your browser cookie | Yes |
| TorrentDay | Movies, shows, music | Your browser cookie | Yes |
| TorrentLeech | Movies, shows, music | Your browser cookie | Yes |
| ImmortalSeed (experimental) | Movies, shows, music | Your browser cookie | Yes |
| HD-Space (experimental) | Movies, shows, music | Your browser cookie, and your **Browser user agent** if the site showed a bot check | Yes |
| SportsCult (experimental) | Sports events and documentaries | Your browser cookie | Yes |
| GreatPosterWall (experimental) | Movies | Your browser cookie | Yes |
| Redacted (experimental) | Music | Your API key | Yes |
| Orpheus (experimental) | Music | Your API key | Yes |
| DrunkenSlug (experimental) | Usenet | Your API key | Yes |
| NZBgeek (experimental) | Usenet | Your API key | Yes |
| NZBFinder (experimental) | Usenet | Your API key | Yes |
| NinjaCentral (experimental) | Usenet | Your API key | Yes |
| NzbPlanet (experimental) | Usenet | Your API key | Yes |
| Nzb.life (experimental) | Usenet | Your API key | Yes |
| SpeedApp (experimental) | Torrents | Your API key | Yes |
| SceneTime (experimental) | Torrents | Your Torznab key | Yes |
| Lat-Team (experimental) | Torrents | Your API token | Yes |
| Torrenteros (experimental) | Torrents | Your API token | Yes |
| UNIT3D | Movies and shows | The tracker's address and your API token | Yes |

Torrent sites need a torrent Downloader and Usenet sites a Usenet one. See [Downloaders](downloaders.md).

## Experimental sites

A site marked **Experimental** is new, and nobody has tried it with an account yet. Check the site's rules first, then try a search and a download. Tell us how it went, also when it works: [ImmortalSeed](https://github.com/HolyArrs/HolyArrs-Indexers/issues/8) or [HD-Space](https://github.com/HolyArrs/HolyArrs-Indexers/issues/7). The mark goes away once somebody confirmed that the site works.

## The list

HolyArrs reads the signed list of sites once a day, and looks for a newer one when you open **Add-ons** > **Indexers** or **Add an Indexer**. New sites and fixes show up without an update. Press **Refresh** on **Add-ons** > **Indexers** to look right now.

With **Add-on updates** off, HolyArrs does not look for newer lists. It still fetches the list when it has none, when a saved Indexer is on a site the list does not have, and when you press **Refresh**. In offline mode it fetches nothing.

A site you already added keeps the **Address** and limits you set, also when its entry on the list changes. One exception: when a site moved for good, HolyArrs uses its new address in place of the old one.

## Sites that ask only for a key

Some sites on the list are sites HolyArrs knows by name and reads as Torznab, Newznab, UNIT3D or RSS. Choose one in **Add an Indexer**, paste the key it asks for, and save. The address is filled in for you, and the form says where to find the key when the site's entry does. A Usenet site needs a Usenet Downloader. An RSS site shows only its newest releases, so it can't be searched.

## Gazelle sites

Music and movie trackers that run Gazelle can be added by name once the list has them. Paste the key or the cookie the site gives you. If the site turns a search down, HolyArrs shows the reason the site gave. For a key site, HolyArrs fetches each file with your key and sends the file to your Downloader.

## Sites with a user name and password

A few private sites give no key and no cookie that lasts. For those, **Add an Indexer** asks for your **User name** and **Password**. Some sites ask one more secret, such as a PIN; the form then has a field for it.

1. Fill in the fields and press **Save**. HolyArrs signs in and tests the Indexer.
2. If the site shows a picture check, HolyArrs shows you the picture. Type what you see and press **Sign in**.
3. If your account on the site uses two-step codes, type the code in the same window. HolyArrs doesn't keep it.

HolyArrs keeps the session the site gives, also after a restart, and signs in again by itself when the site ends it. It never answers a picture check or a two-step code for you, and it doesn't keep trying a password the site refused, so the site has no reason to lock your account. The Indexer then says the site needs you to sign in again: press **Test**.

You can always choose **Browser cookie** under **Sign in with** instead. Do that when the site shows a check that only works in a browser.

HolyArrs keeps the password encrypted, never shows it again, and sends it only to the site's own address. That address must start with `https://`, unless you turn on **Reach the local network** for the Indexer.

## AvistaZ sites

AvistaZ and the sites built like it (CinemaZ and PrivateHD) can be added by name once the list has them. Give your **User name**, your **Password** and your **PID**, which is on your profile page on the site. A browser cookie doesn't work for these sites.

Nobody with an account has tried these sites yet, so they say **Experimental**. HolyArrs trades the three for a token and searches with that. It signs in again by itself when the token ends. If the site refuses, HolyArrs shows the reason the site gave and doesn't try again until you press **Test**. A new account is often refused: these sites let only members of a certain rank search this way.

HolyArrs asks by the title's ID, then by name. Many Asian shows leave the season out of the name, so an episode of season 1 is also looked for as `E05`. A whole season named only by its episodes, such as `E01-E16`, is left out. Releases show **Freeleech** and **Double upload** as the site marks them, and **Freeleech only** works. These sites want you to seed for some days, so check their rules and set the Indexer's seed goal to match.

## Suggested sites

With no Indexers yet, **Settings > Indexers** and the first run setup show **Suggested sites**: Knaben, The Pirate Bay, YTS, EZTV, Nyaa and SubsPlease. They need no account. Press one to add it; HolyArrs tests it right away.

In Settings, **More built-in sites** lists all the others. Filter them by **Movies**, **TV shows**, **Music** or **Anime**. Each says what it serves, its language when it is not English, and whether it needs your account. A site that needs your account (such as IPTorrents, TorrentDay or UNIT3D) opens **Add an Indexer** with the site filled in. **Add an Indexer** shows the same list.

A site you already have, also through Jackett or Prowlarr, is left out. Setup does not show the list after an import.

The owner also finds every built-in site under **Add-ons** > **Indexers**, with the ones already added marked **Added**. Filter by **Category**, **Language**, **Protocol**, **Access** and **Status**, or sort by a column. **Add** adds an open site right away; a site that needs your account opens **Add an Indexer**. **Status** shows how the site answered the last check by the HolyArrs indexers website, or **Not checked**. The **+** button opens **Add an indexer**, where you can also ask for a site on GitHub.

## Add a built-in site

1. Open **Settings > Indexers**.
2. Press **Add an Indexer**.
3. Set **Kind of feed** to **Built-in site**.
4. Pick the **Site**.

   You should see the name, **Address** and limits filled in for you.

5. For IPTorrents, fill in **User ID** and **Passkey**. For IPTorrents (cookie), TorrentDay, TorrentLeech, ImmortalSeed and HD-Space, paste your **Cookie**. For UNIT3D, type the tracker's **Address** and your **API token**. See below.
6. Press **Save**. HolyArrs tests it right away.

   You should see **Working** under it.

Leave the **Address** as it is. Change it only if the site moved.

After saving, you cannot change the site of an Indexer. To switch, add a new one.

## How each site behaves

**Knaben** searches by title and sorts by seeders. Its newest list shows the latest uploads.

**TorrentsCSV** only searches. It has no newest list, so turning on **RSS monitoring** for it finds nothing.

**SubsPlease** searches by the show's title alone, because it numbers episodes its own way. Its newest list shows the latest episodes.

**Nyaa** searches its anime categories, best seeded first, with each torrent's seeders, size and info hash. Anime episodes are named "Show - 05", so it searches the title and the episode number, and a season or a movie by the title alone. Anime music videos are left out. Its newest list shows the latest anime uploads.

**YTS** searches the movies on `yts.pw`, by IMDb ID when available or by title. Each encode is a separate Release with its quality, codec, size and seeders. Its newest list shows recent uploads. YTS moved its JSON API to `https://movies-api.accel.li`, which is the default Address; no API key or account is needed.

**The Pirate Bay** searches `apibay.org` by IMDb ID for movies when available or by title across movies, shows and music, and reads recent audio and video uploads for its newest list.

**LimeTorrents** searches its RSS feed by title across movies, shows and music, and reads recent uploads for its newest list.

**Tokyo Toshokan** searches its anime RSS feed by title and episode number, and reads recent anime uploads for its newest list.

**Bangumi Moe** searches its anime JSON API by title and episode number, and reads the first page of latest uploads for its newest list.

**TorrentDownload** searches `torrentdownload.info` by title across movies, shows and music, and reads the home page list for its newest uploads.

**1337x** searches `1337x.to` by title across movies, shows and music, reads category listings for its newest list, and resolves the magnet link when grabbing a release.

**Torrent9** searches `www7.torrent9.to` by title across movies and shows, reads `/home/` for its newest list, and resolves the magnet link when grabbing a release.

**BigFANGroup** searches `bigfangroup.org`, a Russian-language site, by title across movies, shows and music, and reads recent uploads for its newest list.

**ACG.RIP** searches its RSS feed by title and reads recent uploads for its newest list. It gives no seeder counts.

**EZTV** finds episodes only by the show's IMDb ID, so a show without one finds nothing there. Its newest list shows recent episodes.

**Internet Archive** searches `archive.org` for items with a torrent: public domain and freely shared films, shows and music. It has no newest list and gives no seeder counts.

**Mikan** searches its RSS feed by title and reads recent uploads for its newest list. It gives no seeder counts.

**UNIT3D** is the software many private trackers run. HolyArrs asks the tracker's API by the movie's or show's ID, then by name when that finds nothing. Where a release has MediaInfo, the audio languages come from it instead of the name. Disc releases use their BDInfo the same way. Releases show **Freeleech** and **Double upload** as the tracker marks them, and **Freeleech only** works as on a Torznab feed. Traits can test those marks, part freeleech and the tracker's internal mark with the **Indexer flag** condition. Older UNIT3D versions are read too.

**IPTorrents** is a private site. It searches with your own account, through the site's own RSS. A search gives the 100 newest matches, with their seeders. **IPTorrents (cookie)** reads the site's own list with your browser cookie instead.

**TorrentDay** and **TorrentLeech** are private sites. Each searches with your own account, through the site's own list, and hands out files only to your signed-in browser, so HolyArrs fetches each file with your cookie and sends the file to your Downloader. TorrentLeech shows upload times in your account's time zone, so set the account to UTC for right ages.

**ImmortalSeed** and **HD-Space** are private sites that work the same way, and are experimental. ImmortalSeed gives no upload times, so its releases show no age. HD-Space shows them in the time zone of your profile there, so set that to GMT for right ages.

## IPTorrents (cookie), TorrentDay, TorrentLeech, ImmortalSeed and HD-Space: browser cookie

HolyArrs never signs in for you. Sign in to the site in your browser, copy the whole Cookie line from a request to the site, and paste it into **Cookie**. HolyArrs keeps it encrypted and never puts it in a link.

If your browser passed a bot check to get there, also paste its **Browser user agent**.

A cookie runs out when you sign out or the site ends your session. HolyArrs then says the site no longer takes the cookie: copy a fresh one.

Treat the cookie like a password. Anyone who has it can use your account.

## UNIT3D: address and API token

Type the tracker's address (for example `https://tracker.example`) and the API token from your settings on the tracker. You can add as many UNIT3D trackers as you like, each as its own Indexer.

The download links the tracker sends hold your own download key. HolyArrs never stores it: when it sends a release to your Downloader, it asks the tracker for a fresh link, so a key you reset on the tracker keeps working.

## IPTorrents: user ID and passkey

HolyArrs never signs in for you. Give it these 2 things from your own account:

| Field | What it is | Where to find it |
|---|---|---|
| **User ID** | Your account number, digits only | Open your profile on the site. It is the number in the page's address |
| **Passkey** | The key the site puts in your download links | On your profile page on the site |

HolyArrs keeps the passkey encrypted. The passkey does not run out, so you set this up once. If you reset it on the site, type the new one here.

Treat the passkey like a password. Anyone who has it can download as you.

An Indexer you added earlier with **Browser cookie** chosen under **Sign in with** is now **IPTorrents (cookie)** and keeps working. If you pasted a cookie, an RSS link or a line such as `u=...;tp=...` as the key instead, add it again: choose **IPTorrents** and fill in **User ID** and only the passkey, or choose **IPTorrents (cookie)** and paste the cookie.

## If it does not work

| You see | Try |
|---|---|
| IPTorrents says it needs your user ID and your passkey | Fill in both **User ID** and **Passkey** |
| An Indexer says the site list has not arrived | Press **Refresh**, and check that HolyArrs can reach the internet |
| A private site needs your browser cookie, or no longer takes it | Sign in on the site and paste a fresh **Cookie** |
| A site needs your PID | Copy the PID from your profile page on the site, edit the Indexer and paste it |
| The site needs you to sign in again | Press **Test**. HolyArrs shows the picture or asks for the code if the site wants one |
| A site shows a check that only works in a browser | Edit the Indexer, set **Sign in with** to **Browser cookie** and paste your cookie |
| A site needs your key, or refused it | Copy the key from your account on the site, edit the Indexer and paste it |
| IPTorrents refused the user ID or the passkey | Check both against your profile page. The user ID is digits only |
| TorrentsCSV or Internet Archive never grabs new episodes on its own | Expected. It has no newest list. Searches still work |
| HolyArrs can't read this site right now | The site was taken off the list, or it needs a newer HolyArrs. Update HolyArrs. Your Indexer and its settings stay, and it works again by itself if the site comes back |
| The site answers with something odd | The site may be down or have moved. Try **Test** later, or fix the **Address** |
| Nothing is found for music on SubsPlease | Expected. SubsPlease only has shows |
| Nothing is found for music on Nyaa | Expected. HolyArrs only reads Nyaa's anime |

<details class="ha-more">
<summary>For experts</summary>

Each site starts with polite limits: one call at a time with a gap, and a cap per hour. Knaben, TorrentsCSV and SubsPlease wait 2 seconds between calls and allow 100 searches an hour. YTS waits 2.5 seconds and allows 100 an hour. Nyaa waits 5 seconds and allows 200 an hour, as a show in absolute order asks one search per episode. The same Nyaa search made again within 2 minutes uses the answer it already has, and does not count. IPTorrents waits 3 seconds and allows 60 an hour. Change them under the Indexer's limits like any other Indexer.

Searches use the title plus `S01E02` or `S01` for shows, the year for movies (except YTS, which uses IMDb ID or title), and artist and album for music, with punctuation as spaces and apostrophes dropped (`AC/DC` as `AC DC`); a Various Artists album is searched by its name alone, unless that is three letters or fewer; Internet Archive and BigFANGroup search by the title, without accents and with dotted letters joined (`M.I.A.` as `MIA`). Nyaa uses the title plus the episode number (`12`) for an episode, both ways for 1 to 9 (`05` or `5`, in one search), and the title alone for a season or a movie.

</details>

## Related

- [Indexers](sources.md)
- [Downloaders](downloaders.md)
