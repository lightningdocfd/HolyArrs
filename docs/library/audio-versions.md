---
title: Original and dubbed audio
description: Keep one copy of a title in its original language and another dubbed, using Versions with audio languages.
level: Setup
sidebar: { order: 5 }
---

Keep an original-language copy and a dubbed copy of the same movie or show, each in its own Version.

A Version is one copy of a title with its own folder, Quality Rules and upgrades. HolyArrs checks the real audio tracks in a file before it counts for a Version.

## Keep an original and a dubbed copy

1. Open the title page.
2. Add a Version for each copy, such as "Original" and "German".
3. For each Version, enter the audio languages it needs as 2 or 3 letter codes, such as `en` or `deu`. Separate codes with commas or spaces.
4. Give each Version its own Library folder and Quality Rules.
   You should see one group per Version in the **Copies** section.

HolyArrs never copies a file into a second Version on its own.

## A whole library in one language

To keep only one copy, in your language, set the languages on the main Version instead of adding a second one. A second Version means a second copy.

- **One title:** on the title page, open the main Version, choose **Change** and enter its audio languages, such as `it`. A movie shows its Versions once it has a file or a second Version; before that, use one of the next two ways.
- **Many titles:** in the Library, select the titles, open **Quality**, choose **Audio languages** and enter the codes. Each movie's or show's main Version gets them. Artists are left out. An empty box takes any audio again.
- **New titles:** in **Settings > Libraries > Folders**, select a movie or show folder's card and fill **Audio for new titles**. Each new title added there, including approved requests, starts with those languages on its main Version. Titles already in the Library and titles brought in from files already in the folder keep what they have.

A copy you already have in another language stays until a release in yours turns up at the same or a better quality. That release then replaces it. To keep the old copy, [protect it](protected-copies.md).

## Pick the default audio track after import

This is a held-back feature: add `process_files` to `HOLYARRS_FLAGS` to turn it on. See [Held-back features](../run/updates.md#held-back-features). It also needs a plugin that changes files, with write access to the Library folder.

In **Settings > Libraries > Folders**, select a movie or show folder's card:

- **Default audio after import:** a language code, such as `fr`. Each new movie or episode gets a copy with that audio track marked default, so players start with it.
- **Also drop audio tracks outside "Audio for new titles":** the copy keeps only the tracks in those languages. A track with no language is kept, and so is every track when none would be left.

What happens after each import:

- The plugin writes a new copy next to the Library folder, in a hidden `.holyarrs-processing` folder. The file in the Library is never changed in place, so a torrent that still seeds from it is not touched.
- HolyArrs checks the copy: same video, same length (within 1%), same subtitle tracks, and the audio tracks asked for. Then it puts the copy in place and moves the original to **Recently deleted**.
- The release name, quality and good-enough state stay those of the original. A copy never starts a search for a better one.
- Your media server and the subtitle search wait up to 15 minutes for the copy. If it takes longer, they get the original, and the media server is told again once the copy is in place.
- If the check fails or the plugin fails, the original stays and History shows why. A stopped plugin is asked again every minute for a day.

Only new imports are changed. Files already in the Library stay as they are.

## How languages are matched

- Codes for one language are the same: `eng` matches `en`, `fra` matches `fr`.
- Every language you list must be among the file's audio tracks.
- A Version with no languages follows the languages its Quality Rules want. For those, a copy with an unlabelled track is left as it is.
- A file with no audio track at all has none of the languages, so it is not good enough where one is wanted. When only the Quality Rules want a language, a video in your Library with its sound in a file beside it (`Movie.mka` or `Movie.ger.ac3` next to `Movie.mkv`) is left alone.
- A sound file beside such a video counts for a Version's audio languages when its name says the language: `Movie.ger.ac3` or `Movie - German.DTS.mka` for German. One that names no language, or only holds commentary or forced parts, counts for none.
- Sound in a folder beside the video also counts as its sound when the folder is named for it, such as `Audio` or `Rus Sound`. Loose in the Library folder itself it does not. HolyArrs never renames or deletes files in there. `Rus Sound` counts for Russian, for every video beside it without sound of its own; `Audio` names no language.
- **Rename files** gives the sound files beside a video its new name and keeps their ending. In a folder that no other title uses, that is every sound file whose name starts with the video's. In a shared folder it is only those with nothing more than a language, a codec, its channels (`5.1`) or a kind of track after the name (`Movie.ger.ac3`, `Movie - Commentary.mp3`, `Movie.eng.forced.mka`), as `Movie 2.mka` may belong to another film. `Movie.5.1.ac3` and `Movie.VI.mka` stay there too, as they read as a number. A sound file that is a link stays, and so does one whose video shares its name with another that keeps it, such as `Movie.mp4` next to `Movie.mkv`.
- A movie that moves out of a shared folder, and a movie or episode you delete, take the sound files a rename in a shared folder would.
- On import, only tracks found in the file count. Release names, subtitles and language tags in a name do not. See [Codecs and media inspection](codecs-inspection.md).
- The title's original language describes the movie or show. It says nothing about a file's tracks.
- One file with several languages can meet several Versions. An import still fills only the Version the download was for.

This applies to movies and shows. Music is not checked this way.

## How search follows a Version's languages

Searches for a Version also read the language tags in each Release name, such as `FRENCH` or `GERMAN`.

- A name with no language tag counts as the title's original language, unless its Indexer says otherwise (below). A name that only says `Dubbed` never counts as the original language a Version needs, for a title whose original language is not English.
- A name that clearly lacks a language the Version needs is refused.
- `MULTI`, or `DUAL` with no language named, may hold any language, so these names only get a warning.
- A language in the name wins over the language tag an Indexer sends with it. The Indexer's tag counts when the name shows no language, or is `MULTI` or `DUAL`.
- UNIT3D Indexers read the languages from the file's own media report, so those win over the name.
- Subtitle tags such as `VOSTFR` or `SUBFRENCH` never count as audio.

Names that show the language come before `MULTI`, `DUAL` and names that show none, whatever their quality or points. To never pick those, turn on **Settings > Searching > Skip Releases that don't name the audio language**.

A Version with no languages follows its Quality Rules the same way, except that one of the wanted languages is enough. A file in a wanted language is never replaced by a `MULTI` or `DUAL` name that does not show one, unless the file is below the smallest size its Quality Rules allow. With **The original language is fine** on, `MULTI` and `DUAL` names count as holding the original, so they are never skipped, and come last only while the rules wait for a picked language. With it off, a name with only `MULTI` is refused unless the title's original language is one you want.

The file's real tracks are still checked on import.

### Indexers whose names leave out the language

Some trackers require one audio language on every release but never put it in the name. In **Settings > Indexers**, open the Indexer and fill **When a name shows no language** with that language's code, such as `uk`. A name from that Indexer with no language tag then counts as having those languages. So does a name with only `DUAL`, or only `MULTI` when **What MULTi means** is empty. A name that does say its languages, such as `Eng`, keeps them.

**What MULTi means** on the same Indexer does the same for names tagged `MULTI`.

## The Copies section

Each Version's group shows the file, the audio found, the edition, and whether the file is missing.

| Action | What it does |
|---|---|
| **Protect this copy** | Better copies never replace it, see [Protected copies](protected-copies.md). |
| **Keep this copy and add another Version** | Adds a Version, such as 4K, beside the copy you have. |
| **Use an existing video** | Uses a video already in that Version's folder. |

## If it does not work

**Symptom:** an import waits for a decision.
**Cause:** the file's audio cannot meet the Version's languages. The copy you have stays.
**Fix:** compare the tracks found with the languages asked for, then pick another Release or change the Version.

**Symptom:** audio shows as unknown.
**Cause:** HolyArrs could not read the tracks, or a track has no language label. An unlabelled track never stands in for a missing language.

**Symptom:** a rescan changed nothing.
**Cause:** rescans skip files whose size and change time are the same. Editions and protection stay as they were.

## Related

- [Protected copies](protected-copies.md)
- [Codecs and media inspection](codecs-inspection.md)
- [Subtitles](../library/subtitles.md)
