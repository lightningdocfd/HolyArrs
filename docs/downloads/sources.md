---
title: Indexers
description: Add a built-in site, a Torznab, Newznab or RSS Indexer, or link Jackett or Prowlarr, so HolyArrs can find Releases.
level: Setup
sidebar: { order: 3 }
---

Give HolyArrs Indexers so it can find Releases for your movies, shows and music.

An Indexer is a feed HolyArrs asks for Releases. It reads 4 kinds itself:

| Kind | For | Search |
|---|---|---|
| Torznab | Torrents (Jackett and Prowlarr give these) | Yes |
| Newznab | Usenet | Yes |
| RSS | RSS monitoring only | No |
| Built-in site | A site read directly, such as Knaben or 1337x, or any UNIT3D tracker. [All the sites](built-in-sites.md) | Yes |

Many sites can be read directly, so you need no Jackett or Prowlarr for them. The list of them is fetched from the internet once (**Refresh list** when **Add-on updates** is off). See [Built-in sites](built-in-sites.md). Pick **Built-in site** under **Kind of feed** when you add an Indexer.

Most other torrent sites have no feed of their own. For those, run Jackett or Prowlarr next to HolyArrs. They sign in to the sites and give HolyArrs one feed per site.

## Link Jackett or Prowlarr

Already run one of them? Linking brings in every site at once.

1. Open **Settings > Indexers** and find the **Prowlarr or Jackett** card.
2. Press **Link**, then pick **Jackett** or **Prowlarr**.
3. Type the **Address**. Usual ports: `9117` for Jackett, `9696` for Prowlarr. For Jackett, include the base path if you set one.
4. Paste the **API key**. Jackett shows it on its main page. Prowlarr has it under **Settings > General**.
5. Press **Test**, then **Link**.

   You should see how many Indexers were added.

   With Prowlarr, each indexer becomes one Indexer serving shows, movies and music, going by the categories it has.

:::caution
Prowlarr needs a HolyArrs password on your account first. The card links to your account page if you have none.
:::

## Add an Indexer by hand

1. Open **Settings > Indexers**.
2. Press **Add an Indexer**.
3. Type a name and pick the **Kind of feed**.
4. Paste the **Address**. For Torznab and Newznab, paste the **Key** too.
5. Press **Save**. HolyArrs tests it right away.

   You should see **Working** under it.

Press **Test** on any Indexer to check it again.

## Choices

### Jackett or Prowlarr

| | Jackett | Prowlarr |
|---|---|---|
| Who keeps Indexers in step | HolyArrs checks Jackett every 6 hours and on **Sync** | Prowlarr pushes changes to HolyArrs |
| How it shows up | One Torznab Indexer per site, with that site's categories | HolyArrs is added to Prowlarr as an app, once for shows and once for movies (only parts you turned on) |
| Time to first Indexers | Right after **Link** | Within 1 minute |

With Jackett, a new site becomes a new Indexer, a removed site loses its Indexer, and address, key and category changes follow along. Name, priority, use and limits stay as you set them. Change the 6-hour check in your schedule settings, from every 6 hours to once a week.

With Prowlarr, the card shows the address Prowlarr uses to reach HolyArrs, such as `http://your-server:6262`. Press **Change** if Prowlarr runs on another machine and cannot reach that address.

HolyArrs needs a key for each side (shows and movies). If a side already has one, either tick **Replace keys** or type the key you have. Replacing breaks any other app that used the old key, such as Seerr, until you give it the new one.

### Unlink

Press **Unlink** on the card, then pick:

- **Remove its Indexers.** For Prowlarr, this also takes HolyArrs out of Prowlarr's app list.
- **Keep Indexers, stop syncing.** They become ordinary Indexers you manage.

## Real seeder counts

Some sites list far more seeders than a torrent has. Before HolyArrs ranks the Releases of a search, it asks the torrent's trackers (a UDP scrape) how many seeders each one really has, and uses the highest count any tracker reports in place of the site's number. The Release's reasons then say "the site said 203 seeders; trackers see 9" when the two differ a lot. **Fewest seeders** and the ranking both use the tracker count.

- A torrent no tracker knows, or a search where no tracker answers, keeps the site's number. A count the trackers do report is used for ranking even when it is 0. A real 0 never refuses a Release the site listed with seeders, because trackers undercount old torrents that live on through DHT and peer exchange: the site's number counts for **Fewest seeders**, the Release ranks below any with real seeders, and the reasons say "the site said 5 seeders; trackers see 0". A Release the site listed with 0 seeders, and the trackers confirm 0, is still turned down by **Fewest seeders**.
- HolyArrs asks about the Releases that list seeders first. Only when none of them has a seeder according to the trackers does it ask about the Releases that list none, because an old torrent can live on without any tracker knowing. A Release that turns out to have seeders then competes with its real count and can pass **Fewest seeders**. A tracker that answers with nothing at all about a torrent leaves the site's number in place.
- Only Releases your Quality Rules could take are checked, and only those that come with an info hash, from the Indexer or in a magnet link. HolyArrs never downloads a `.torrent` file to count seeders, because private sites count each download against a daily limit. A Release with no hash keeps the site's number.
- Among torrents of equal quality, the one with more seeders ranks higher, by exact count (190 beats 60). A Release with no known count ranks below any with a known count. The reason reads "on seeders (60 vs 190)". A Usenet Release has no seeders, so it ranks above an equal torrent unless **Prefer** or the Indexer's **Priority** says otherwise.

To keep the checks away from your home address, set `HOLYARRS_SCRAPE_RELAY` to the address of a relay, as in [Environment variables](../reference/env-vars.md#tracker-checks). Without it, HolyArrs asks the trackers itself.

## Health states

| State | Meaning |
|---|---|
| **Working** | Answered last time |
| **Unreachable** | No answer, or an answer HolyArrs could not read |
| **Key turned down** or **Key refused** | The key was not accepted |
| **Slowed down** | The Indexer asked HolyArrs to wait |
| **Blocked** | The site has a bot check, such as Cloudflare. Use Jackett or Prowlarr for it, or the [FlareSolverr plugin](flaresolverr.md) |
| **Paused** | You paused it. Press **Resume** to use it again |

A failing Indexer is retried by itself: after 1 minute at first, then at double the wait each time, up to 6 hours. The Indexer shows the next try. **Try now** tries at once.

## Follow a release group

Follow a release group, like FLUX, to see every new release it puts out on your Indexers, even for titles you have not added. Only the owner and admins see this page.

1. Open **Downloads**.
2. Open **Followed groups**.
3. Type the group's name and press **Follow**.

   Case and dots do not matter: **qxr** finds **QxR**, and **F.L.U.X** finds **FLUX**.

New releases from the group show up from the next feed check on. Feed checks run every 15 minutes. HolyArrs only looks at what the feed check already reads, so following a group never asks your Indexers for more.

Each release shows its size, seeders, Indexer and age, and the Library title it names, if you have it.

- **Add** opens Search with the name and year from the release, so you can add the title.
- **Download** sends the release to your first Downloader for it. It goes in with no category, as a download of your own: HolyArrs does not import it.
- **Download on its own**, set per group, sends each new release from that group at once. It is off at first, and it stays quiet while automatic downloads are off.

Releases are kept 30 days, 500 at most. Stop following a group with the **×** on its name; its releases go with it.

## If it does not work

| Symptom | Fix |
|---|---|
| The key was turned down | Copy the key again from Jackett, Prowlarr or the site and save it |
| The address is on the local network | Turn on **Reach the local network**. For the proxy, turn on **Proxy may be on the local network** |
| HolyArrs could not reach the Source | Check that Jackett, Prowlarr or the site is running and the address and port are right |
| The answer is not a feed HolyArrs can read | The address is not a Torznab or Newznab feed. Copy it again |
| The Source asked HolyArrs to slow down | Wait, or raise **Least time between calls** under **Limits** |
| The site has a bot check | Add the site to Jackett or Prowlarr and link it, or install a bot-check plugin such as [FlareSolverr](flaresolverr.md). An Indexer with a key needs its key typed again after the plugin is installed or changed |
| Prowlarr will not link | Set a HolyArrs password first. Check Prowlarr can reach the address on the card |
| Another app stopped working after linking Prowlarr | You replaced a key. Give that app the new key |

More in [Troubleshooting](../../help/troubleshooting/).

## For experts

<details class="ha-more"><summary>Settings reference</summary>

| Setting | What it does | Default | Change it when |
|---|---|---|---|
| Use it for | **RSS monitoring** checks this Indexer regularly for new Releases. Turn it on for at least one enabled Indexer or only searches will find new Releases. **Automatic searches** lets HolyArrs ask it on its own. **Choose a release** lets you ask it from a title page. RSS feeds support only **RSS monitoring**; a Release from one that lost to a better one is still used when that download fails | | An Indexer is slow or noisy |
| Media | Which kinds of title it is asked about: movies, TV shows, music | | A site carries one kind only |
| Only when the others find nothing | Movie, episode, season and album searches ask this Indexer only when your other Indexers give no Release that passes the Quality Rules, or none of them answers. Check releases, **RSS monitoring** and a list you open in Choose a release still ask it. Sonarr, Radarr and Prowlarr have no such choice: priority there only breaks ties | off | The Indexer allows few searches a day |
| Priority | 1 to 50. Lower is asked first and wins ties between equal Releases | 25 | You trust one Indexer more |
| Fewest seeders | Torrents with fewer seeders are skipped. Uses the count the trackers report, not the site's, when they answer | 1 | You want healthier torrents |
| Tags | Only titles with a matching tag use it. Empty means all titles. A title without tags uses only Indexers without tags. A title gets its tags from its Library folder, from Tags when it is added, or from the Tags row on its Library tab | Empty | An Indexer is for some titles only |
| Send downloads to | Every Release chosen from this Indexer goes only to this Downloader, whatever the title's tags. If that Downloader is paused or down, the download waits and never goes to another one. If it is removed, the Indexer goes back to any Downloader and its settings say so | Any Downloader | Private trackers that must use their own torrent app |
| Seeding goal | Torrents only. When a torrent from this Indexer has seeded enough: **Ratio goal**, **Seed time goal (hours)**, and **Season pack or discography ratio** and **Season pack or discography (hours)** for whole seasons and discographies (empty uses the normal ratio or time). **Remove after seeding** uses it before the Downloader's goal; qBittorrent gets the ratio and seed time when HolyArrs sends the torrent, Transmission gets the ratio and the seed time as its idle limit, and Deluge gets the ratio, so they stop seeding there. Prowlarr fills it from the indexer's seed ratio and seed times | Empty: the Downloader's goal | Private trackers with their own ratio or seed time rules |
| Limits | **Most searches per window**, **Window (hours)**, **Least time between calls (ms)**, **Give up after (seconds)**. 0 is no limit, except give up after: 1 to 300 | 0 | The site has a daily cap or slows you down |
| Proxy | Sends every call through an HTTP or SOCKS5 proxy, such as `socks5://name@host:1080` or `http://host:3128` | Empty | The site needs another route |
| Reach the local network | Lets it call this machine or your home network | Off | Jackett or Prowlarr runs at home |
| Proxy may be on the local network | The same, for the proxy | Off | Your proxy runs at home |
| Freeleech only | Takes only releases the site marks as freeleech. You can still pick others by hand | Off | Your tracker counts downloads against your ratio |

Keys and proxy passwords are stored encrypted and shown hidden. Moving an Indexer to another host asks for the key again. Local network access never opens cloud metadata addresses.

</details>

<details class="ha-more"><summary>Health page and what is kept</summary>

When an Indexer has given all its picks for the window, a Release from it waits until there is room, and the title says so. Other Indexers are still searched every night, and one that has the title is used instead. Picking by hand goes over the limit only after you confirm it.

An Indexer can be **Working** and still be close to a limit. Calls made before HolyArrs restarted still count. **Settings > Indexers** and its **Health** page say why and name the Indexer. If none is monitored or searched automatically, turn on **RSS monitoring** or **Automatic searches** for at least one.

**Health** on an Indexer shows its state and last answer, average response time, calls, failures and picked Releases per day over 7, 14, 30 or 90 days, and recent calls.

Calls that found something, failed or recovered are kept 90 days. Quiet checks that found nothing new are kept in memory only, so an idle server does not write to disk all the time. They are gone after a restart.

</details>

## Related

- [Downloaders](../downloaders/)
- [Library search](../library-search/)
- [History](../history/)
