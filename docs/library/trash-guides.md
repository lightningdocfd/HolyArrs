---
title: TRaSH Guides scores
description: Apply a TRaSH Guides profile to Quality Rules so its release scores become points, and sync again when the guides change.
level: Expert
---

Use the scores from a [TRaSH Guides](https://trash-guides.info) profile as points in your Quality Rules. Each Release gets the sum of the scores that fit its name, and the higher total wins.

## Before you start

- You can change settings.
- The Quality Rules set is for movies or shows, not music.
- HolyArrs can reach `github.com`. The profiles are read from the TRaSH Guides repository each time you open the list (kept for an hour).

## Apply a profile

1. Open **Settings > Quality Rules** and open a set. Save any changes first.
2. In **TRaSH Guides**, pick **Shows** or **Movies**, then **Show TRaSH profiles**.
3. Pick a profile and select **Apply profile**.

HolyArrs then:

- makes one trait for each scored TRaSH entry it can test, listed under **Your traits > From TRaSH Guides**,
- puts those traits in **Traits and points** with the TRaSH score as points,
- sets **Fewest points a Release needs**, the good enough points and **Points a better copy must add** to the profile's numbers.

Points you gave built-in traits or your own traits stay as they are. Your quality steps and **Good enough at** stay too; set them to match the profile yourself.

## Sync again

Select **Sync again** on the set. HolyArrs reads the profile again, updates the traits it made earlier in place and replaces the points from the last sync. Nothing is made twice. Entries left out before are added once HolyArrs can test them, so sync again after an update. A trait synced from TRaSH Guides can't be changed by hand; remove it if you don't want it.

## Check the scores

Open **Choose a release** on a title. Each Release shows its points and which traits gave them, including the synced ones.

## What is left out

After applying, **left out** lists every TRaSH entry HolyArrs didn't take, and why. An entry is taken whole or not at all, so a left-out entry never scores half.

| TRaSH test | Taken? |
|---|---|
| Release name pattern | Yes |
| Release group pattern | Yes |
| Source (TV, WEB-DL, WEBRip, DVD, Blu-ray, remux) | Yes, read from the name |
| Resolution | Yes, read from the name |
| Remux or full disc (movies) | Yes, beside the source test: both must fit |
| Language | Yes, Original and "any other language" too. A Release that names no language counts as the title's original language |
| Indexer flags (freeleech, internal, scene and others) | Yes, see [Indexer flags](#indexer-flags) |
| Release type (one episode, several episodes or a season pack) | Yes, for shows |
| Size (min and max in GB) | Yes, on the whole Release's size from the search result; a Release with no size given doesn't fit |
| Edition and year | Yes, for movies |
| Any other kind | Not yet |

### Indexer flags

HolyArrs reads the flags an Indexer sends with a Release:

- Torznab, Prowlarr and Jackett: how much of the download is free, double upload, and the **freeleech**, **internal**, **scene**, **golden** and **approved** tags.
- Newznab: pre-release listing (scene), nuked and subtitles.
- [UNIT3D](../downloads/built-in-sites.md) trackers: freeleech, double upload and internal.

A File keeps the flags of the Release it was imported from, so both get the same points. A File moved over from Sonarr or Radarr keeps the flags recorded there. A Release or File with no known flags counts as having none: a test for a flag doesn't fit, and a test with **Not** does. That covers Files imported by older versions or added from disk, so a Release that has the flag can replace one of those once if your Quality Rules allow the upgrade.

An entry that tests a flag Radarr no longer sets is left out.

TRaSH entries with no score in the profile are skipped quietly, since they change nothing. Optional TRaSH groups (the ones a profile doesn't include by default) aren't added; give those traits points yourself after a sync if you want them.

Quality Rules hold at most 256 traits. If a sync would go over, the strongest scores are kept and the rest are listed.

## Problems

| You see | Do this |
|---|---|
| TRaSH Guides could not be reached | Check that HolyArrs can reach `github.com`, then try again. |
| TRaSH Guides answered 403 | GitHub limits how often one address may list files. Wait an hour and try again. |
| **Apply profile** is greyed out | Save or undo your changes to the set first. |

## For experts

| Route | What it does |
|---|---|
| `GET /api/v1/trash/profiles?app=sonarr` | Lists profiles (`sonarr` for shows, `radarr` for movies). |
| `POST /api/v1/pick-rules/{id}/trash` | Applies `{"app": "sonarr", "profile_id": "<TRaSH id>"}`. Send it again to re-sync. |

The answer lists `scored` (trait key, name, points), `skipped` (name, test kinds, reason), and how many traits were `added` and `updated`. The set's `body.synced` holds the profile last applied.

A synced trait keeps its TRaSH id, so a sync finds it again even after you rename the profile. Its patterns are read the way TRaSH writes them, look-arounds included, with a time limit per test.

TRaSH Guides is MIT licensed. HolyArrs reads it at the moment you ask; nothing from it ships inside HolyArrs.
