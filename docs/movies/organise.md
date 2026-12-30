---
title: Organise movies
description: Bring in movies already on disk, rename files and delete movies safely.
level: Setup
---

Adopt movies you already have, tidy file names or remove a movie. Only the owner and admins see these screens.

## Bring in movies you already have

HolyArrs takes over a folder of movies as it is. It moves and renames nothing.

1. Open **Library**, then **Import a library**.
2. Pick a Library folder. If it is not listed, add it on **Settings > Libraries > Folders**.
3. Press **Scan**. HolyArrs reads the name and year from each folder and looks the movie up on TMDB.
4. Check the groups:

   | Group | Do |
   | --- | --- |
   | Matched | Nothing. These are ticked for you. |
   | Unsure | Check it, or press **Look up** and search by name, name and year, or `tmdb:123`. Then press **Use this**. |
   | Not matched | Press **Look up** and find the movie. |
   | Another Version | The movie is already in the Library from another Library folder, such as `/movies` when you scan `/movies4k`. Adopting adds this folder as another Version where it is, called 4K when the folder's Quality Rules are 4K, otherwise after the Library folder. Ticked for you when it is the 4K one. |

   Movies already in the Library, on the Never-add list or without a video file are listed with the reason they are left out.
5. Tick the movies you want, or use **Select all** in the count bar, and press **Adopt**. The button shows the count, such as **Adopt 3 movies**.

You should see the movies in **Library** with their files present.

A folder name with a TMDB number, such as `Heat (1995) {tmdb-949}`, always matches that movie. The biggest video in each folder becomes the movie's file. Samples are left out.

A movie in two or more files, such as `cd1` and `cd2`, comes in without a file: HolyArrs keeps one file for a movie, and half of it is not the movie. The files stay where they are, and the movie waits under **Review** on [Movie downloads](downloads.md#settle-a-movie-in-review). Choose another release there, or join the files yourself and bring the joined file in with **Import files by hand**. A [look-only Library folder](../library/folders.md#look-only-folders) takes neither: put the joined file in the movie's folder yourself, in place of the parts, and the next Library scan links it. To drop the search, press **Stop looking**.

This tree adopts cleanly:

```
Movies/
  Heat (1995) {tmdb-949}/
    Heat (1995) Bluray-1080p.mkv
  Dune - Part Two (2024)/
    Dune - Part Two (2024) WEBDL-2160p.mkv
```

## Rename files

1. For one movie, open it and press **Rename files**. For some movies, open **Library**, press **Select**, tick them and press **Rename files** in the bar. For every movie, open **Library**, then **Rename files**.
2. Read the preview: each file's name now and the name it gets.
3. Press **Rename**.

You should see the new names on the movie page. If anything changed since the preview opened, HolyArrs renames nothing and shows a fresh preview.

Sound files named like a video, such as `Movie.ger.ac3` next to `Movie.mkv`, get its new name too and keep their language. If the new name is taken, that file stays and the preview says why. In a folder shared with other titles, only names with a known ending move; see [Audio versions](../library/audio-versions.md).

A rename also renames a movie's folder when it no longer matches the folder pattern, and the rest of the folder goes with it. The preview shows the new folder before anything moves. A folder shared with other movies keeps its name. So does one whose new name is already taken, or one that holds another video or a link.

The preview says why it skips a file:

- HolyArrs only found the file on disk and did not import or adopt it.
- Another file already has the new name. HolyArrs never overwrites.
- A link would take the file outside the Library folder.
- The new path is too long.

## Change the match

Use this when a movie in the Library is the wrong one, such as the 1972 movie instead of the 2025 movie with the same name.

1. Open the movie, press **...** and choose **Change match**.
2. HolyArrs looks the name up at once. If the right movie is not listed, type its name and year, or its id, such as `tmdb:603`, and press **Look up**.
3. Press **Use this** next to the right movie.

You should see the right name, year and poster. The files stay where they are, and so do the Versions, **Keep up to date**, the Pick rules, the tags and the history. From now on HolyArrs looks for copies of the right movie. The files keep their old names until you press **Rename files**.

What belonged to the wrong movie goes: your own title, extra search words, scores, requests and watched marks. People with an age limit stop following it, because the limit was checked for the wrong one. HolyArrs refuses the change while a search, download or import for the movie is under way, and when the right movie is already in the Library. To take a change back, change the match again.

## Delete a movie

:::caution
**Also delete its files** moves files to the holding folder, with the subtitles and sound files beside them. HolyArrs removes them for good after 7 days by default.

With **Settings > Naming > Delete files at once** on, deleted and replaced files skip the holding folder and are removed for good, with no way to take them back. It is off by default.
:::

1. Open the movie and press **Delete**.
2. Read **What will happen**. It updates as you change the options:
   - **Also delete its files** (off). Off, every file stays on disk. A copy that an interrupted import had moved aside goes back to its place too; if it can't, **Recently deleted** lists it. On, files HolyArrs imported or adopted move to `.holyarrs-replaced` inside their Library folder. HolyArrs never touches files it only found.
   - **Add it to the Never-add list** (off). Outside lists can then never add the movie again. You can still add it yourself.
3. Confirm.

You should see the movie gone from **Library**. Its history stays. Downloads still running for it stay in the Downloader. Remove them on [Movie downloads](downloads.md#remove-a-download).

## Delete one file

To delete a single copy and keep the movie:

1. Open the movie and go to its **Library** tab.
2. On the file's card, open the **...** menu and press **Delete file**.
3. Confirm.

The file and the subtitles beside it move to `.holyarrs-replaced`, so **Recently deleted** can restore them until the holding days run out. The movie and its other files stay, and the movie wants a copy again. With **Deleted movies** set to **Stop looking for them**, its **Keep up to date** turns off instead.

**Delete file** is not offered for a file in a look-only Library folder, a protected copy, a file HolyArrs only found, or a file that is missing.

## Choices

### Missing files

Once a day HolyArrs checks the Library on disk. A file that disappeared is marked missing, and one that comes back is marked present. By default HolyArrs does not download a missing file again by itself. It can still replace it with a better copy while the movie wants one.

**Deleted movies** under **Settings > Naming** changes that. With **Stop looking for them**, a movie whose file a rescan finds deleted gets **Keep up to date** turned off. A movie with more than one Version keeps it while another Version's file is still on disk; only the Version whose file went stops. This is Radarr's "Unmonitor deleted movies". The import from Radarr carries your choice over. With **Look for them again**, the movie is wanted again, as in Radarr with that switch off; the missing file stays listed, so it can come back. It counts from then on: files already marked missing stay as they are until you press **Look for them again** in [Check files against disk](../library/folders.md). A protected copy is never looked for again, and when most of a Library folder's files are gone at once nothing is marked missing, so a drive that dropped never starts downloads. Whichever you pick, a search you start looks for a new copy, unless the copy is protected: remove its protection first.

If a whole Library folder is gone, or most of its files vanish at once, HolyArrs warns you and marks nothing missing. This covers a disk that did not mount.

### File names

A colon becomes " - " by default, because Windows and many shares cannot store colons. "Dune: Part Two" is filed as "Dune - Part Two". Change this, and the patterns, under **Settings > Naming**.

Files that don't belong to the movie show under [Leftover files](../shows/organise.md#leftover-files).

## If it does not work

**A folder shows as Not matched.**
Fix: add the year or a TMDB number to the folder name, or press **Look up**.

**A movie in the Library is the wrong movie.**
Fix: [change the match](#change-the-match).

**Many movies suddenly show as missing.**
Cause: the disk or share is not mounted.
Fix: mount it. HolyArrs marks the files present at the next daily check.

**A rename skipped a file.**
Fix: read the reason on the preview. Most often another file already has that name.

**I deleted a movie by mistake.**
Fix: add it again. If you deleted its files, take them back from `.holyarrs-replaced` before the holding days run out.

## For experts

<details class="ha-more"><summary>Settings reference: Settings > Naming</summary>

**Where files go**

| Setting | What it does | Default | Change it when |
| --- | --- | --- | --- |
| Keep deleted files for (days) | How long deleted or replaced files stay in `.holyarrs-replaced`. 0 never removes them. Maximum 3650. | 7 | You want a longer undo window or need the space. |
| Always leave this much free space (MB) | HolyArrs refuses an import that would leave less, before it writes anything. 100 to 1048576. | 100 | Your disk needs more headroom. |
| Deleted movies | What a rescan does with a movie whose file is deleted from disk: leave it as it is, stop looking for it (Keep up to date turns off), or look for it again. | Leave them as they are | You delete movies by hand and never want them back, or want them back by themselves. |
| Deleted episodes | The same for an episode. The show and its other episodes keep theirs. | Leave them as they are | You delete episodes by hand and never want them back, or want them back by themselves. |

**Movie names**

| Setting | What it does | Default | Change it when |
| --- | --- | --- | --- |
| File name pattern | Text with words in braces, such as `{title} ({year}) {quality}`. An empty word drops out, with the dot, dash or underscore beside it. The example shows the result as you type. HolyArrs cannot save an unknown word. | `{title} ({year}) {quality}` | Your media server wants another layout. |
| Folder name pattern | Same, for folders. Applies to movies added from now on. | `{title} ({year})` | Same. |
| Name language | The language of the movie and show name used in new folders and files. A title with no name in that language keeps its English one. Existing names change only when you rename. | English | You want names like *Very Bad Trip* instead of *The Hangover*. |
| A colon in a name becomes | Replaces the colon. | Smart | You prefer another style. |
| Other characters a disk cannot hold | Swap them for safe ones, or drop them. | Swap | Same. |
| Rename files when they are imported | Off keeps the name the download came with. | On | You rename files yourself. |

**Words for names**

| Word | Gives | Example |
| --- | --- | --- |
| `{title}`, `{sort_title}`, `{year}` | The title, the title with "The" moved to the end, the year | `Heat`, `Matrix, The`, `1995` |
| `{sort_title_year}` | The title with "The" moved to the end, and the year once. Sonarr's own word for this comes over on import | `Matrix, The (1999)` |
| `{title_first}` | The first letter of the sorted title. `0-9` for a digit, `#` for anything else. Use it for A to Z folders, like `{title_first}/{title} ({year})` | `M` for The Matrix |
| `{quality}`, `{resolution}`, `{source}` | Resolution and source, or one of them | `2160p WEB`, `2160p`, `WEB` |
| `{audio}` | The audio codec. Read from the file when the release name has none or names a different codec. The file's main audio track counts, not always the first: commentaries and audio descriptions are left out, a track in the title's original language comes first, then the best codec and the most channels. An Atmos or DDPA release label adds Atmos when it agrees with the audio codec. | `EAC3 Atmos`, `DTS-HD`, `TrueHD` |
| `{hdr}` | The HDR kind. Empty for SDR. | `DolbyVision`, `HDR10+`, `DolbyVisionHDR10` |
| `{edition}`, `{group}` | The edition, the release group | `Director's Cut`, `GRP` |
| `{release}`, `{release_torrent}` | The whole release name, or the name of the download. See below. | `Heat.1995.1080p.BluRay.x264-GRP` |
| `{tmdb}`, `{imdb}` | The ids | `693134`, `tt15239678` |

**`{release}` and `{release_torrent}`**

For a download that holds one video, both give the download's name. The file inside can be called anything.

| Pattern | Download | File inside | New name |
| --- | --- | --- | --- |
| `{release}` | `Heat.1995.1080p.BluRay.x264-GRP` | `heat.mkv` | `Heat.1995.1080p.BluRay.x264-GRP.mkv` |
| `{title} ({year}) - {release_torrent}` | `Heat.1995.1080p.BluRay.x264-GRP` | `heat.mkv` | `Heat (1995) - Heat.1995.1080p.BluRay.x264-GRP.mkv` |

They differ when a download holds several videos, such as a season pack. `{release}` gives each file's own name. `{release_torrent}` gives the download's name, with the episode number added:

| Pattern | Download | File inside | New name |
| --- | --- | --- | --- |
| `{release}` | `Copper.Valley.S01.1080p.WEB-GRP` | `copper.valley.s01e02.mkv` | `copper.valley.s01e02.mkv` |
| `{release_torrent}` | `Copper.Valley.S01.1080p.WEB-GRP` | `copper.valley.s01e02.mkv` | `Copper.Valley.S01E02.1080p.WEB-GRP.mkv` |

When HolyArrs did not download the file, so there is no download name, both give the file's name.

**Site names in front.** Some sites put their name in front of a release, such as `[www.UIndex.org] - `. Both words leave it out, so it never ends up in your file names:

| Pattern | Download | New name |
| --- | --- | --- |
| `{release}` | `[www.UIndex.org] - Heat.1995.1080p.BluRay.x264-GRP` | `Heat.1995.1080p.BluRay.x264-GRP.mkv` |
| `{release_torrent}` | `[www.UIndex.org] - Copper.Valley.S01.1080p.WEB-GRP` | `Copper.Valley.S01E02.1080p.WEB-GRP.mkv` |

A group tag such as `[SubsPlease]` is not a site, so it stays. New in 1.4.0: files named before keep their name until you run **Rename files**.

A bracket whose words are all empty drops out: `[imdbid-{imdb}]` without an IMDb id leaves nothing.
A bracket shared by two words, as in Radarr's `{[Mediainfo AudioCodec}{ Mediainfo AudioChannels]}`, stays closed when one is empty: `[FLAC]`. When the release name has no audio codec, channels or HDR kind, the import and **Rename files** read them from the file, so a mono file is named `[FLAC 1.0]`. The channels are read from the same audio track as `{audio}`, also when the release name gives others. The library stats and the quality check use that track too.
With `{title} ({year}) - [{audio}.{resolution}.{hdr}.{source}-{group}]`:

- `Dune - Part Two (2024) - [EAC3.2160p.DolbyVision.WEB-GRP].mkv`
- an SDR file: `Dune - Part Two (2024) - [EAC3.2160p.WEB-GRP].mkv`

</details>

## Related

- [Editions and collections](editions-collections.md)
- [Movie downloads](downloads.md)
- [Organise shows](../shows/organise.md)
