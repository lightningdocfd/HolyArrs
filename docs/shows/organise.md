---
title: Organise shows
description: Adopt shows you already have, rename episode files, delete safely and follow an episode's history.
level: Setup
---

Bring in shows already on disk, tidy names, delete what you no longer watch and see what happened to an episode. Only the owner and admins see these screens.

## Bring in shows you already have

HolyArrs takes over a show folder as it is. The scan only reads. Nothing is moved or renamed.

1. Open **Library**, then **Import a library**, and pick a Library folder for shows. They are listed as "Shows: ...".
2. Press **Scan**. HolyArrs reads the show name, and the year if there is one, from each folder name and looks it up at your show details source.
3. Open each show's summary line, like "8 episodes in 7 files; 1 file with no episode, left alone". Each video is listed with the episodes its name gives.
4. Check the groups: Matched, Another Version, Unsure, Not matched, Already in the Library, On the Never-add list, No video file. Another Version is a show already in the Library from another Library folder: adopting adds this folder as another Version where it is, called 4K when the folder's Quality Rules are 4K, otherwise after the Library folder. Press **Look up** on an unsure or unmatched show to search by name or by an id like `tvdb:81189`.
5. Tick the shows you want, or use **Select all** in the count bar, and press **Adopt**.

You should see every episode with a file in the Library, or looking for a better copy when the file is below Good enough. The other episodes follow your show settings.

:::tip
A folder name with an id, like `Copper Valley (2025) {tvdb-81189}`, always matches that show.
:::

If one lookup fails, that folder shows as not matched with the reason and the rest go on.

An adopted show keeps the layout it has on disk: episodes in season folders keep **Season folders** on, episodes straight in the show folder turn it off. A mixed folder follows the naming setting.

## Season folders for one show

Each show can keep its own choice, the way **A folder for each season** in **Settings > Naming** sets it for every show.

1. Open the show and choose **Edit**.
2. Under **Season folders**, choose **Follow the naming setting**, **A folder for each season** or **Episodes straight in the show folder**. The small folder tree shows the result.
3. Press **Save**.

Nothing moves when you save. Use **Rename files** on the show to move its episodes. A season folder left empty is removed; a folder that still holds anything stays. To change many shows at once, select them in the Library and use **Season folders** in the bar.

These files are **left alone**, with the reason: a file that names another show, a file with no episode in its name, and a smaller copy of an episode another file holds.

## Get new seasons into another folder

Use this when older seasons sit in one Library folder, such as a Look-only one, and new seasons should go to another.

1. Open the show page and go to **Versions**.
2. Select **Get new seasons into another folder**.
3. Choose the Library folder and Quality Rules, then select **Get missing episodes**.

HolyArrs adds a Version in that folder, keeps the show up to date and looks for the missing episodes. Episodes you already have in another Version are left out, so nothing is downloaded twice. Episodes that come out later go to the new folder.

## Rename episode files

Episode files follow the patterns in **Settings > Naming > Show names**, see [Show downloads](downloads.md#for-experts).

1. For one show, open it and press **Rename files**. For some shows, open **Library**, press **Select**, tick them and press **Rename files** in the bar. For everything, open **Library** and press **Rename files**.
2. Read the preview: each file's name now, the name it gets, and why any file is skipped.
3. Press **Rename**.

You should see the new names on the show page. Rename does exactly what the preview showed. If something changed in between, nothing is renamed and you get a fresh preview.

Sound files named like an episode, such as `Show S01E01.ger.ac3` next to `Show S01E01.mkv`, get its new name too and keep their language. If the new name is taken, that file stays and the preview says why. In a folder shared with other titles, only names with a known ending move; see [Audio versions](../library/audio-versions.md).

Only files HolyArrs imported or adopted are renamed. A file holding two episodes gets one name for both. A show in several Versions is renamed per Version, and each file stays in its own Version's folder.

## Change the match

Use this when a show in the Library is the wrong one, such as a remake with the same name.

1. Open the show, press **...** and choose **Change match**.
2. HolyArrs looks the name up at once. If the right show is not listed, type its name or its id, such as `tvdb:78804`, and press **Look up**.
3. Press **Use this** next to the right show.

You should see the right name, seasons and episodes. No file moves on disk. Each file goes to the episode of the right show with the same season and episode number. Files named by air date or running number are placed by the right show's own dates and numbers. A file with no matching episode shows under [Leftover files](#leftover-files), where you can match it by hand.

The Versions, **Keep up to date**, the Pick rules, the tags and the history stay. What belonged to the wrong show goes: your own title, extra search words, a chosen TMDB episode order, scores, requests and watched marks. People with an age limit stop following it, because the limit was checked for the wrong one. HolyArrs refuses the change while a search, download or import for the show is under way, and when the right show is already in the Library. To take a change back, change the match again.

## Delete a show, a season or an episode

:::caution
**Also delete the files** moves files to the holding folder, with the subtitles and sound files beside them. They are removed for good after the holding days (7 by default).

With **Settings > Naming > Delete files at once** on, deleted and replaced files skip the holding folder and are removed for good, with no way to take them back. It is off by default.
:::

1. Open the show. Press **Delete show** for the whole show, **Delete Season 1** (or whichever season) on a season, or **Delete episode** on an episode.
2. Read **What will happen** in the dialog.
3. Choose your options and confirm.

You should see a deleted show leave the Library. A deleted season or episode stays on the show page with **Keep up to date** off. Turn it back on whenever you want it.

| Option or case | What happens |
| --- | --- |
| Default | Every file stays on disk. |
| Also delete the files | Files HolyArrs imported or adopted move to the holding folder inside their Library folder. Take them back from there before the holding days run out. Files HolyArrs only found are never touched. |
| A file with several episodes | Goes only when every episode in it is deleted. The dialog says when a file stays. |
| Several Versions | Every Version's copy goes. |
| Add it to the Never-add list | Shown for a whole show. Lists can then never add it again. |
| Empty folders | Empty season and show folders go with the files. A folder with anything else in it stays. |

When files are deleted, your media servers are told to rescan that show's folder.

## Choices

### History

The show page has a **History** card with the latest rows. **All 12 rows** (the number varies) opens the full History for the show. Rows name their episodes, like "S01E02 The Mill", and their Version when the show has more than one. Each episode has a **History** button with its searches, the release sent, the import, renames, deletes and decisions.

### Calendar

**Calendar** shows air dates next to movie dates. An episode with a known air time shows at that time in your time zone, so a late evening episode abroad may land on the next day. Filter with **All**, **Movies**, **TV shows** or **Music**. An episode in several Versions is listed once and names the Versions you have. The calendar feed has episodes at their air time, or as all-day events when the time is unknown.

### Alerts

Show Alerts name the show and episodes, like "In the Library: Copper Valley S01E02". A season pack sends one Alert listing every episode. For one Alert per episode, change **Season packs** on **Settings > Where to Send**.

## Leftover files

**Rescan folder** on a title's **Library** tab looks for new or moved files. Files that fill no episode, or are not the movie's file, show under **Leftover files**. **Match** one by hand, or choose **Leave alone**. Matching keeps the file where it is.

## If it does not work

**The scan finds nothing in a folder that has shows.**
Cause: a drive or share is not mounted. HolyArrs says so when it knows files in the folder but sees it empty.
Fix: mount it and scan again.

**A show in the Library is the wrong show.**
Fix: [change the match](#change-the-match).

**An episode shows as missing.**
Cause: the daily disk check found its file gone. History names it. If a whole Library folder is gone, HolyArrs warns you and marks nothing missing. By default HolyArrs does not download it again by itself, but can still replace it with a better copy. **Deleted episodes** under **Settings > Naming** changes that. With **Stop looking for them**, the episode gets **Keep up to date** turned off, like Sonarr's "Unmonitor deleted episodes"; the import from Sonarr carries your choice over. With **Look for them again**, the episode is wanted again, as in Sonarr with that switch off; the missing file stays listed, so it can come back. It counts from then on: files already marked missing stay as they are until you press **Look for them again** in [Check files against disk](../library/folders.md). A protected copy is never looked for again. Whichever you pick, **Look for it now** on the episode looks for a new copy, unless the copy is protected: remove its protection first.
Fix: put the file back. It is marked present again.

**A new file in a show folder is not used.**
Cause: a video HolyArrs finds on its own is recorded with its episodes but never fills an episode by itself, and is never renamed, moved or deleted.
Fix: import the folder again to adopt it.

**A file is skipped in the rename preview.**
Cause: only imported or adopted files are renamed.
Fix: read the reason on the preview, or adopt the file first.

## For experts

<details class="ha-more"><summary>Naming examples</summary>

```
Copper Valley (2025)/Season 1/Copper Valley - S01E02 - The Mill 1080p WEB.mkv
Copper Valley (2025)/Season 1/Copper Valley - S01E02-E03 - The Mill + Flood 1080p WEB.mkv
Copper Valley (2025)/Specials/Copper Valley - S00E01 - Behind the scenes 1080p WEB.mkv
Night Talk (2019)/Season 2025/Night Talk - 2025-03-14 - Guests 1080p WEB.mkv
Blade Song (2015)/Season 5/Blade Song - S05E12 - 112 - Rain 1080p WEB.mkv
```

The last two show the air day and running number layouts. Patterns and defaults are in [Show downloads](downloads.md#for-experts). For `{release}` and `{release_torrent}` with season packs and site names, see [the words for names](../movies/organise.md#for-experts).

</details>

<details class="ha-more"><summary>Per-episode Alerts limit</summary>

With **Season packs** set to one Alert per episode, a big pack sends at most 25 single Alerts and one more listing the rest. Change the number, 1 to 500, with the `each_limit` API setting.

</details>

## Related

- [Show downloads](downloads.md)
- [Search for shows](search.md)
- [Organise movies](../movies/organise.md)
