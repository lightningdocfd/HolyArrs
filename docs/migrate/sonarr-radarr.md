---
title: Sonarr and Radarr
description: What comes over from Sonarr and Radarr, how folders are matched, and what to check after the import.
level: Setup
sidebar: { order: 2 }
---

Move your shows from Sonarr and movies from Radarr, with their folders, files and quality choices, without searching again.

## Before you start

- Have each app's address and API key (in that app's settings).
- Map your media folders into HolyArrs. The old app's folder names can differ; you match them in **What to import**.

## Import Sonarr and Radarr

1. Open **Settings > Import from Old Apps** and click **Add an app**.
2. Pick **Radarr** or **Sonarr**, type its address and API key, and click **Check connection**. You should see the app's name and version.
3. Start the read. Repeat for the other app.
4. In **What to import**, match each old folder to a Library folder here. You should see **Suggested** next to folders HolyArrs filled in.
5. Go to **Import**, check the counts HolyArrs shows, then click **Import**.

:::tip
Old apps often run in other containers and see folders under other names. A rule like `/data/media/movies` to `/movies` fixes every title in that folder at once.
:::

## What comes over

| From Sonarr or Radarr | In HolyArrs |
| --- | --- |
| Library folders | Library folders for movies and shows. |
| Movies and shows | Titles, matched by TMDB or TVDB id. Folders and files stay where they are. Each file keeps the quality, release name, release group and indexer flags the old app recorded for it, and Quality Rules score the file with them. A watched title gets **Keep up to date**; seasons that were not watched stay off. Nothing is searched for during the move. A movie TMDB merged into another one is found by the IMDb id Radarr kept and comes over under its new id. When that movie is in your Library already, it keeps its folder and settings, and only gets the old entry's history and blocklist, or its files when it has none; when Radarr lists both, the current one comes over with its folder, and the old one's folder is used only when the current one has no files. A movie TMDB removed is also listed as **Not imported** with that reason and stays in Radarr, with its blocklist. TMDB is asked during the import, so the check before it still counts these movies as coming over. |
| Quality profiles | With **Bring formats and scores** on (the default), a profile that scores custom formats, allows other qualities than the closest preset, or uses a changed size table becomes its own **Quality Rules**: its qualities as steps, its cutoff as Good enough and its custom format scores as points. Other profiles, and every profile with the switch off, are matched to the closest **Quality Rules** preset (Standard, 4K). The **Import** step shows why. Titles use the Quality Rules of their profile. |
| Custom formats | Traits of the Quality Rules that score them, with the same points. Name, release group, source, resolution, size, language (Original too), indexer flag, Sonarr release type, and Radarr edition, year and remux or full-disc tests come over, with required and negate kept. A format scored 0, or with a test HolyArrs can't read, is not brought; each one is on the **Not imported** list with its reason. See [Limits](profilarr.md#limits). |
| Exclusions | The **Never-add** list. |
| Blocklist | The **Turned down** list of each title that comes over, so those releases are never taken again. A show's release is turned down for the exact episodes Sonarr kept for it; when those can't be read, for the episodes its name gives (season and episode, anime number or air date). Episodes are counted the way release names count them, so a show set to another episode order or an anime season split matches the numbers Sonarr used; a number no episode has that way is read as TMDB's own number. A release is the same release when only its case, its dots, spaces or underscores, or a file ending such as .mkv differ; a plus sign counts, so HDR10+ is not HDR10. A name that gives no episode is listed as Not imported instead of turning down the whole show. Each one is kept under the Indexer with the old indexer's name, or else the first Indexer of its protocol, so add or link your Indexers first. |
| History | The newest 5,000 sent, imported and failed downloads from each app, on each title's History. |
| Radarr's release stage per movie, and its availability delay | Each movie's **Release gate** and gate delay, up to 365 days. Your default for new movies stays. |
| Sonarr's episode numbers and switched-off episodes | Sonarr counts episodes as TheTVDB does. Where your source for new shows gives some of those numbers to other episodes, the show comes in with **Details from** TheTVDB, so files and releases land on the right episode. It stays on your usual source when TheTVDB can't be reached, or gives the episode names in another language than Sonarr had. Episodes switched off in Sonarr are found by their air day and name, not only by their number; one that can't be told for sure stays on, and the report says so. |
| Sonarr's series type and new seasons choice per show | Each show's **Episode order** (Standard: **Season and episode**, Daily: **By air day**, Anime: **One running number**) and **New seasons**. Your defaults for new shows stay. |
| The untagged default wait rule | The preferred protocol and Usenet and torrent waits on the matched Quality Rules, up to 7 days. See [Waits](#waits). |
| Radarr TMDB lists, Trakt lists and Trakt watchlists | **Outside lists** for movies, added paused, with folder, Quality Rules, Keep up to date, search on add, Release gate and read interval (6 to 168 hours). A Trakt list needs your Trakt key; a private one also needs **Sign in with Trakt**. |
| Sonarr Trakt lists and Trakt watchlists | **Outside lists** for shows, added paused, with folder, Quality Rules, seasons, new seasons, search on add and read interval. A Trakt list needs your Trakt key; a private one also needs **Sign in with Trakt**. **Pilot** keeps the first season. A list that both apps read becomes two lists, one for movies and one for shows; the Sonarr one gets " (sonarr)" after its name. |
| Movie collections Radarr monitors | **Keep complete** turned on for [the collection](../movies/editions-collections.md#see-a-collection), when at least one of its movies is in your Library. Once a day HolyArrs adds its released movies you don't have and searches for them at once. They use the folder and Quality Rules of the collection's movie you added last, so Radarr's own folder, profile, search and tag choices for a collection do not come over. **Keep complete** stays off when it could download something it should not: when not every exclusion of every Radarr comes over, or when a movie of the collection stays behind in Radarr. The **Import** step gives the reason and the movies. |
| Torznab, Newznab and RSS indexers | **Indexers**, added paused and blocked from your home network. A torrent indexer brings its **Seeding goal**: the ratio and seed time, and the season pack ratio and time. A limit Sonarr leaves out for packs but sets for episodes becomes the longest HolyArrs takes, a year or a ratio of 1000, so packs never stop sooner than they did. A longer limit is cut to that and listed under **Not imported**. |
| Download clients (qBittorrent, SABnzbd, Transmission, Deluge, rTorrent, aria2, NZBGet) | **Downloaders**, added paused: HolyArrs sends no downloads to one until you press **Resume**. They keep the categories Sonarr and Radarr use (`holyarrs` when they use none), so check them before you resume while the old apps still run. One at a home address may reach your network. The password or key you typed to read qBittorrent or SABnzbd is saved with it. For rTorrent, the old directory, priority, add-stopped and post-import label are not used. For aria2, the RPC path is read and switched to `/jsonrpc`, the secret token must be typed again, and the old directory is not used. |
| Remote path mappings | **Different folder names** on the Downloader at that host, up to 100 pairs. A Downloader that was already here is left alone, and its pairs are listed for you to add by hand. A pair whose folder HolyArrs cannot see yet is still added and marked "not visible here yet (check your mounts)". |
| Naming | HolyArrs naming, where a pattern word has a match. A movie or show pattern with `{Custom Formats}`, `{MediaInfo 3D}`, `{MediaInfo VideoDynamicRange}` or `{MediaInfo AudioLanguagesAll}` comes over too, as written, when **Settings > Naming** takes it and it has no other word without a match. `{Custom Formats}` stays empty here, the others can stay empty or read differently, and the **Import** step names them. The naming guides' show name without its year, a cut episode name such as `{Episode CleanTitle:90}` and the dotted scene names come over the same way. So does a pattern with a `CleanTitle` word, so names keep the form Radarr or Sonarr gave them (`Law and Order` for "Law & Order"). Nothing on disk is renamed. |
| "Unmonitor deleted episodes" and "Unmonitor deleted movies" | **Stop looking for them** in **Deleted episodes** and **Deleted movies** under **Settings > Naming**, listed with Naming. |
| Discord, webhook and email notifications | **Alerts**, off until you type the link, address or mail password. |

HolyArrs checks adopted files against the **Quality Rules** assigned during import. A file below **Good enough** stays in the Library. HolyArrs looks for a better copy when **Keep up to date** is on.

HolyArrs can count more files below **Good enough** than Sonarr or Radarr list as below the cutoff. Their list looks only at quality. HolyArrs also counts files that have the quality but are short of the profile's custom format score, because a release of the same quality with a higher score can still replace them, as in Sonarr and Radarr.

An **Indexer** is a site that lists releases.

A movie in both a 1080p Radarr and a 4K Radarr comes over as one title: the 1080p copy is its main Version and the 4K copy a 4K Version, each file staying where it is. For a title already in the Library, or one an earlier import brought without its 4K copy, add the 4K copy on the title page. When both Radarrs keep the movie in the same folder, only the 1080p copy comes over, with the file the 1080p Radarr recorded: a 4K Version needs a folder of its own, so move the 4K file to one and add it on the title page. If that folder holds only the 4K file (the 1080p file is gone), the main Version links the 4K file, so leave it where it is.

A show in both a 1080p Sonarr and a 4K Sonarr comes over the same way: the 4K Sonarr's folder becomes the show's 4K Version, and the episode files in it are linked to that Version where they are. Each episode keeps the 1080p Sonarr's monitoring.

### The same indexer in more than one app

Each site comes over once, however many apps had it:

- The same Torznab, Newznab or RSS address in Sonarr and Radarr is one Indexer for shows and movies, with each app's categories. When both apps set a seeding goal, the Indexer gets one that ends no sooner than either (a ratio or time left out for that is listed under **Not imported**), and Radarr has no say in the season pack goal; when one sets it, both use that. Letter case, the default port and a trailing `/` do not matter.
- An indexer that Prowlarr put in Sonarr or Radarr (its address is Prowlarr's, like `http://prowlarr:9696/5/api`, and its name ends in "(Prowlarr)") is the same Indexer as that indexer in Prowlarr, when you import Prowlarr too and the indexer there is a Torznab, Newznab or RSS one. The Indexer is the one from Prowlarr, at the feed's own address. It is still the same when Sonarr or Radarr reach Prowlarr under another host name, as long as the number and name match.
- Prowlarr can be imported in the same import, before or after. An Indexer already here at the same address, or named like the indexer with or without "(Prowlarr)", is listed as already here. Nothing is added twice. An Indexer already here keeps its own seeding goal; when the old app's goal is not the one it has, its line says the old app's seeding goal is not brought over.

The **Import** step shows it on the Indexer: "the same as Nyaa.si (Prowlarr) in Sonarr and Radarr: one Indexer".

## Choices

### Folders

In **What to import**, each old folder that is not a Library folder here gets a row. Pick the matching Library folder, or **Other path…** and type one. When the old folder is missing here but a Library folder with the same last name exists, HolyArrs fills it in as **Suggested**.

Under **Advanced**, add path rules. The longest matching rule wins. Titles whose folder is still not found are listed with the reason; fix the rule and import again. Nothing is added twice.

### Waits

The old default wait rule comes over only when it differs from that app's own default, and only while those Quality Rules keep the waits they came with. "Skip the wait at the top quality" turns on **Skip the wait once good enough**. If two apps set different waits for the same Quality Rules, neither is used. The **Import** step shows the change and how many versions use those Quality Rules.

## What stays behind

Tag-scoped wait rules (listed with their waits, so you can set them under Quality Rules), release word rules, language profiles, tags, list kinds HolyArrs does not read (IMDb, Plex, another Radarr or Sonarr, Trakt popular, watched or collection lists), MDBList lists (add them again under **Settings > Lists & Tracking**), metadata writers, download categories and notification kinds other than Discord, webhook and email. Each is on the **Not imported** list with its reason. Auto-tag rules are not read.

## If it does not work

| Symptom | Cause | Fix |
| --- | --- | --- |
| **Check connection** fails | The address works from your computer but not from the HolyArrs server. | Use the address the server can reach. For a home-network app, turn on the local network switch. |
| Titles show as not found | No path rule matches their folder. | Add a rule under **Advanced** in **What to import**, then import again. |
| A path pair says "not visible here yet (check your mounts)" | HolyArrs cannot see that folder. | Add the mount to the container. The pair is already saved. |

## Related

- [Import from other apps](index.md)
- [Read your old apps](what-is-read.md)
- [Lidarr, Bazarr and Prowlarr](lidarr-bazarr-prowlarr.md)
