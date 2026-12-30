---
title: Search for movies
description: How HolyArrs finds a release for a movie, and how to search or pick one yourself.
level: Setup
---

HolyArrs finds each movie you want by itself. Here you search on demand, pick a release by hand, and read why one won. Only the owner and admins see these screens.

A **release** is one copy of a movie offered by an Indexer, such as `Heat.1995.1080p.BluRay`. Each movie's **Quality Rules** decide which releases are good enough and which one wins.

## Search for one movie

1. Open the movie.
2. If it has more than one Version, for example HD and 4K, pick the Version.
3. Press **Search now**.

You should see the movie on **Downloads** within a minute. If nothing passes the Quality Rules, the movie keeps looking.

## Choose a release yourself

1. Open the movie and press **Choose a release**. HolyArrs searches every Indexer and picks nothing.
2. Read the list, best first. Each release has a label:

   | Label | Means |
   | --- | --- |
   | Recommended or Would be chosen | The one HolyArrs would pick. |
   | Previously chosen | This release was picked earlier. Check **Downloads** for its status. |
   | Passed over | Passed the Quality Rules, lost to a better one. |
   | Turned away by the rules | Failed the Quality Rules, or matched no movie. |
   | Turned down | Someone said never to pick it for this movie. |

3. Press **Pick** on the one you want. If the list shows **Choose**, press it and review the confirmation dialog.

**Good matches** can include previous choices. If every release shown was already chosen, switch to **All** to review any releases that did not pass.

You should see the movie on **Downloads**. Each release lists its Indexer, size, seeders, points and the reasons that decided it.

:::tip
A search you start from the movie page skips the wait set in the Quality Rules. The reasons say so.
:::

## Add search words

Some movies are released under a name HolyArrs does not know. Save it once and the automatic searches use it too.

1. Open the movie and go to its **Library** tab.
2. Next to **Search words**, press **Change**.
3. Type up to 3, for example the name in another language, and press **Save**.

Releases and files under those words now count as this movie. Each one is one more search on every Indexer. Shows have the same setting.

## What HolyArrs does by itself

| When | What happens |
| --- | --- |
| Every 15 min | Reads the newest releases from each Indexer with its feed on. A release that fits a movie you want is judged by its Quality Rules, then chosen or held. Releases for other movies, and for movies with **Keep up to date** off, are dropped. |
| Each night | Searches up to 20 missing titles, longest unsearched first. Skips movies not out yet, movies already downloading, and movies with **Keep up to date** off. |
| Nothing found for a missing movie | HolyArrs asks once more under the year before (`The Conformist 1970` for a 1971 movie), then under the year after unless that is still to come. Many releases carry the year a film was first shown. Each year costs one search on each Indexer, or two when the movie also has a name in another language and its own finds nothing there. Only a release that names a year at most one off counts. When another film of that name could be meant, or HolyArrs cannot check, it waits for you in **Choose a release**. A release one year off that comes from a feed or the normal search also waits when another film could be meant. By itself HolyArrs does this on the first search, then about once a week. **Search now** does it every time. An Indexer close to its search limit is left out. |
| Always | A copy below **Good enough** keeps looking. A better release replaces it. A copy in none of the audio languages its Quality Rules want is never good enough, whatever its points. A release in one of them replaces it at the same or a better quality. A copy you have also reaches the good enough points when its audio tracks and size give it them, not only its name. The release your copy came from, found again on another Indexer or over Usenet instead of torrent, never counts as better. |

To search every missing title now, open **Library**, filter to **Missing** and press **Search all missing**. HolyArrs says how many titles it will search and asks first.

## Choices

### Confirm warnings

If the release failed the Quality Rules or was turned down, **Pick** shows the reasons in the row. Press **Pick anyway** to send it.

In the **Choose** dialog, the override button says **Choose anyway**. The dialog also warns when the movie is not out yet or the Version already has a good enough copy that this one would replace.

### Turn down a release

Press **Turn down** on a release so HolyArrs never picks it for this movie. You can add a reason.

### Held and Turned down lists

On **Downloads**, click **Held files** next to the speeds (on a phone, open the **⋯** menu, then **Held files**). **Turned down** is the tab next to **Held**.

- **Held** lists picked releases waiting out the wait in their Quality Rules. A better release found meanwhile takes the place. **Stop holding** sends the movie back to looking.
- **Turned down** lists releases never picked again for that movie, with the reason. Take one off the list to allow it again.

Both lists have **Clear all**, which asks first.

### Usenet or torrent first

**Prefer** in the Quality Rules' **Waiting** card makes Usenet or torrent win a tie. With **Either**, the Indexer's priority decides, then Usenet wins, because a torrent also needs seeders. Turn on **Preferred protocol first** to make it win over a higher step or more points too. The other protocol is then used only when nothing on the preferred one passes. A wanted language and normal audio still come first, and a file that came on the preferred protocol is not replaced by a release on the other one.

## Fake and early releases

HolyArrs turns these away with a plain reason and takes the next good release.

| Check | Turned away when |
| --- | --- |
| Early | Posted before the movie's first date, beyond 24 h of grace for time zones. When you search yourself, you get a warning and decide. |
| Too small | Under 1 MB per minute of the movie, or under 20 MB when the length is unknown. |
| File kind | A program in the name (`movie.mkv.exe`), a password-locked archive, a sample or a disc image. |
| At import | An empty file, a file far too small for its length, a download much smaller than its release said, a picture smaller than the size the name says, or an MKV or MP4 video that is cut off or has lost its index (a download that stopped early). The release is turned down and the next one taken. |

A movie or episode with no audio track at all (MKV, WebM or MP4) waits in Review, and a copy you already have stays in place. A silent film can be brought in from there by hand. Two settings below change this: with **Turn down fakes by size and file type** off it is imported unless the Version asks for a language, and with **Turn down downloads with the wrong audio** on it is turned down when the Version asks for a language. An episode that is also smaller than its pack says is turned down as a fake.

A file HolyArrs cannot read is not called a fake. It waits for you on [Downloads](downloads.md).

The size check reads the picture from the file and compares it with the size in the release name, or in the file name when the release name gives none. The reason names what was read, for example `file is 1440p (2560x1440), the Release name said 2160p`. A widescreen file cut to 1920x800 or 3840x1600 still counts as 1080p or 2160p, and a DVD with stretched pixels counts by the width it is shown at. A file that really is 540p, 1440p or 4320p passes when its name says so. Your Quality Rules still judge a 1440p file as 1080p, a 540p file as SD and a 4320p file as 2160p.

The cut-off check reads only the start and the structure of MKV, WebM and MP4 files. It does not find damage in the middle of a video, and files of other kinds are let through unchecked.

Some Indexers give no size or post date. Automatic searches then show "size unknown" or "date unknown" and may still take the release. To decide on those yourself, turn on **Hold Releases of unknown size or date for you**.

### Check a release name

In **Settings > Quality Rules**, paste a name under **Check a release name** to see how HolyArrs reads it and how your quality sets judge it. Nothing is searched or downloaded.

## If it does not work

**Nothing is found.**
Cause: an Indexer is down, or the Quality Rules turn everything away.
Fix: test your Indexers on **Settings > Indexers**, then use **Choose a release** to read why each release failed.

**The movie is never searched at night.**
Cause: **Keep up to date** is off, or the movie is not out.
Fix: turn **Keep up to date** on for its Version.

**A good release was turned away as early.**
Fix: raise **Hours a Release may be early**, or choose it yourself.

**HolyArrs keeps picking a bad release.**
Fix: press **Turn down** on it.

For downloads that fail or stall, see [Movie downloads](downloads.md).

## Settings

<details class="ha-more"><summary>Settings reference: Settings > Searching</summary>

The page also has **Check feeds now** and **Find a better copy for all**, which start at once.

| Setting | What it does | Default | Change it when |
| --- | --- | --- | --- |
| Titles to search each night | Longest unsearched first, 0 to 500. 0 turns it off. An album or season counts once, however much of it is missing. | 20 | Your Indexers limit searches, or you have a large backlog. |
| Also find better copies each night | The nightly search also covers titles below Good enough. | Off | You want upgrades without waiting for feeds. |
| Check Indexer feeds every (minutes) | 10 to 120. 0 turns them off. | 15 | An Indexer limits requests. |
| Turn down Releases posted before release | The early check. | On | Rarely. |
| Hours a Release may be early | Grace for time zones, 0 to 720. | 24 | Good releases get turned away as early. |
| Turn down fakes by size and file type | Size and file kind checks, and the empty, cut-off and no-sound file checks at import. | On | Rarely. |
| Turn down downloads with the wrong audio | When every audio track names its language and the Version's languages are not all there, the Release is turned down for that movie or episode, removed like a failed download and the search runs again. A file with no audio track is turned down too. A file with an unnamed or unreadable track still waits in Review, and so does a Release you chose yourself. | Off | Names like MULTi or DUAL often bring files without your language. |
| Skip Releases that don't name the audio language | When a Version, or the Quality Rules it follows, need an audio language, a name with only MULTI or DUAL, or with no language and an unknown original one, is never picked on its own. Rules where **The original language is fine** is on still take them. Off: names that show the language come first. | Off | DUAL or MULTI names keep bringing files without your language. |
| Check file sizes at import | Smallest sizes and the release size check at import. | On | Rarely. |
| Smallest video file to import (MB) | 0 uses 1 MB per minute of the movie. Any other value replaces that. | 0 | Short films get refused. |
| Hold Releases of unknown size or date for you | Automatic searches keep such releases for your choice. | Off | Your Indexers often omit size or date. |

</details>

## Related

- [Movie downloads](downloads.md)
- [Organise movies](organise.md)
- [Search for shows](../shows/search.md)
