---
title: Organise music
description: Bring in the music you already have, set folder and track names, and rename or delete albums.
level: Setup
sidebar: { order: 3 }
---

Bring your music on disk into HolyArrs, name tracks your way, and rename or delete artists, albums and tracks.

Only the owner and admins see this. Movies and shows work much the same way, see [Organise movies](../movies/organise.md) and [Organise shows](../shows/organise.md).

## Import the music you already have

Importing only reads the folder. Nothing is moved or renamed. HolyArrs expects one folder per artist, with one folder per album inside:

```
Lab Lanterns/Small Hours (2025)/01 - Tide.flac
Lab Lanterns/2019 - Harbour Songs/CD1/01 - Pier.mp3
Lab Lanterns/Lab Lanterns - Night Ferry (2022)/01 - Fog.mp3
```

1. Open **Library > Import a library** and pick a music Library folder (listed as "Music: ...").
2. Press **Scan**.
   You should see each artist with a confidence score and a summary, such as "12 tracks in 2 albums; 1 file left alone".
3. Open an artist's summary to check each album folder, the pressing it fits, and each file's track. Anything left alone shows the reason and is never touched.
4. For an artist under Unsure or Not matched, press **Look up** and search by name or by `mbid:<MusicBrainz id>`.
5. Tick the artists you want and press **Adopt**.
   You should see each artist in your Library with its files filled in.

With **Use music file tags to match artists and tracks** turned on in **Settings > Naming > Music names**, the scan reads one audio file from each album folder of an artist folder (eight at most). Each file names its album artist's MusicBrainz ID (`MUSICBRAINZ_ALBUMARTISTID`), or its track artist's ID when it has none. When more than half of the files name the same artist, that artist is picked directly, even if another artist has the same name or the folder is named something else.

Various Artists compilations and files without IDs don't count. When the files disagree, or the ID they agree on is one MusicBrainz no longer knows, the folder name decides as before; for a duet album the artist whose name fits the folder is picked. If the server that HolyArrs gets details from is down, scan again later. Tags are only read, never changed.

Album folders named "Album (Year)", "Year - Album" and "Artist - Album (Year)" all match. HolyArrs picks the pressing whose track count matches your files. If that is not the usual pressing, the album's History says so. Adopting never moves or deletes a file: one that the picked pressing has no track for stays where it is and is listed as left alone. Choose a pressing that has the track, and the next scan links it.

When an album changes to another edition, each file follows its track: by the MusicBrainz IDs, then by title, then by track number. A title that is there more than once stays at its number, or else goes to the track closest in length. The number alone does not count when the lengths differ by more than 10 seconds: that is another song. A file whose title the new edition writes differently can end up without a track, and the song counts as missing, so it may be downloaded again, until you match the file by hand.

Choosing another edition on the album page removes tracks absent from that edition. Their imported or adopted audio files move to the holding folder, where the normal retention period applies. When a track's title or length has no place on the new edition but its number has, the file stays where it is and is listed with the artist's unmatched files. Protected files, look-only folders, files HolyArrs only found, and files shared with tracks that stay retain the usual deletion safeguards. Automatic metadata refreshes keep file-backed tracks instead of deleting their files. So does approving a request for another edition.

## Change how tracks are named

Open **Settings > Naming > Music names**. By default an album looks like this:

```
Lab Lanterns/Small Hours (2025)/03 - Harbour Light.flac
Lab Lanterns/Long Night (2025)/2-04 - Second Wind.flac
```

The second line is a two-disc album: the disc number goes in front. Examples under the patterns change as you type. Every pattern and token is in [Music naming reference](naming-reference.md).

If **Rename files when they are imported** is off, the album folder still follows the pattern, but each track keeps the name it came with.

## Rename files

1. Pick what to rename: press **Rename files** on an album or artist page, tick some artists in **Library** after **Select** and press **Rename files** in the bar, or open **Library > Rename files** for everything.
2. Read the preview. It lists each file's name now and its new name. Skipped files say why.
3. Press **Rename**.
   You should see the new names on the album page.

The rename does exactly what the preview showed. If a pattern or file changed in between, nothing is renamed and you see a new preview. Only files HolyArrs imported or adopted are renamed.

## Change the match

Use this when an artist in the Library is another artist with the same name.

1. Open the artist, press **...** and choose **Change match**.
2. HolyArrs looks the name up at once. If the right artist is not listed, type the name or the MusicBrainz id, such as `mbid:<id>`, and press **Look up**.
3. Press **Use this** next to the right artist.

You should see the right artist's albums. HolyArrs then reads their tracks and places your files on them by their tags and names, which takes a few minutes for an artist with many albums. No file moves on disk. Files that fit no track, and protected files, show under **Unmatched files**.

**Keep up to date**, the Pick rules, the album kinds and the tags stay. Choices made on the wrong artist's albums go with those albums. HolyArrs refuses the change while a search, download or import for the artist is under way, and when the right artist is already in the Library. It also waits for a download that needs your decision.

## Delete an artist, an album or a track

1. Press **Delete** on the artist page, **Delete album** on the album page, or the bin button on a track's line.
2. Read the dialog. The delete does exactly what it shows.
3. Confirm.

| Choice | What happens |
|---|---|
| Default | Files stay on disk. A deleted artist leaves the Library. Added again, it gets its old folder back if the name still fits and no other artist uses it. A deleted album or track stays on its page with **Keep up to date** off. Turn it back on to get it back. |
| **Also delete its files** (whole artist) or **Also delete their files** (an album or track) | Files HolyArrs imported or adopted move to the holding folder inside their Library folder. Files HolyArrs only found are never touched. |
| **Add it to the Never-add list** | Shown when you delete a whole artist. Outside lists can never add it again. You still can. |

:::caution
Files in the holding folder are removed for good after the holding days, 7 by default. Take them back before then.

With **Settings > Naming > Delete files at once** on, deleted and replaced files skip the holding folder and are removed for good, with no way to take them back. It is off by default.
:::

Empty album and disc folders go with the files. A folder with anything else in it, such as a cover or a booklet, stays.

## Where albums show up

| Place | What you see |
|---|---|
| **History** | The artist page shows the latest rows; **All … rows** (with the count) opens the rest. The album page has its own History: searches, downloads, imports, renames, deletes and pressing changes. |
| **Calendar** | Album release days, with how many tracks you have. Press **Music** for albums only. The phone calendar feed has them as all-day events. |
| **Alerts** | One Alert per album download, tracks listed one per line. For one per track, set **Settings > Where to Send > Season packs** to one Alert each: at most 25 single Alerts, plus one listing the rest. |

When files are imported, renamed or deleted, your media servers rescan that album's folder only.

## If it does not work

**Symptom:** the scan finds nothing in a folder you know has music.
**Cause:** a drive or network share is not mounted. The scan says so when HolyArrs already knows files there.
**Fix:** mount it and scan again.

**Symptom:** an artist in the Library is another artist with the same name.
**Fix:** [change the match](#change-the-match).

**Symptom:** an album folder is left alone.
**Cause:** its name matched no album of the artist, or it is an album kind you leave out, such as a single or a live album.
**Fix:** rename the folder to "Album (Year)" and scan again, or use **Look up**. You can also open the artist, press the folder button on the album and pick the folder: HolyArrs shows the track each file would take, and links them only when you confirm.

**Symptom:** files are left alone.
**Cause:** their names and tags did not point to one track.
**Fix:** fix the names or tags and scan again.

**Symptom:** a rename shows the preview again.
**Cause:** something changed after the preview.
**Fix:** check the new preview and press **Rename** again.

## For experts

<details class="ha-more"><summary>Daily check of the Library</summary>

Once a day HolyArrs checks the Library on disk:

- A track file that disappeared is marked missing. History names the artist, album and track. By default its track is then wanted again; **Deleted tracks** under **Settings > Naming** changes that. Tracks already marked missing before you pick **Look for them again** stay as they are until you press the button of the same name in [Check files against disk](../library/folders.md).
- A file that comes back is marked present again.
- A new audio file in an artist's folder is noted as found. It never fills a track by itself, and is never renamed, moved or deleted.
- If a whole Library folder is gone, or all its files vanish at once, HolyArrs warns you and marks nothing missing.

</details>

<details class="ha-more"><summary>Import groups and lookup</summary>

Artists land in one of 6 groups: Matched, Unsure, Not matched, Already in the Library, On the Never-add list, No audio file. Each artist folder is looked up at MusicBrainz by name. On adopt, albums and pressings come from MusicBrainz and every matched file becomes the file of its track.

</details>

To include one album or EP without changing the artist's album kinds, open the artist's **Library** tab, choose **Not included**, and press **Include** on that release. This also restores an album you previously removed. HolyArrs keeps it up to date and refreshes its tracks; other excluded releases stay excluded. The album's own Library page has the same **Include** button.

## Related

- [Music naming reference](naming-reference.md)
- [Downloads for music](downloads.md)
- [Protected copies](../library/protected-copies.md)
