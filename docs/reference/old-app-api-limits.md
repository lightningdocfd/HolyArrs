---
title: Old-app API limits
description: What Seerr, Bazarr, Prowlarr and other old-app clients can't do through HolyArrs, and how to fix their errors.
level: Expert
sidebar: { order: 3 }
---

What old-app clients can't do through HolyArrs, and the fix for each common error.

## Supported apps

Seerr, Overseerr, Bazarr, Unpackerr, Prowlarr, Helmarr and the Homepage Sonarr widget. Agregarr's setup calls are checked, but the app has not been tried end to end. Profilarr and Recyclarr can send formats and profiles; see [Profilarr](../migrate/profilarr.md). The Homepage Radarr widget is untried. Maintainerr, Cleanuparr and other apps that talk to Sonarr or Radarr are not supported.

## If it does not work

| Symptom | Cause | Fix |
|---|---|---|
| Every call answers 404 | The feature is off, or the address is wrong | Switch on **Answer Seerr and Overseerr** in **Settings > API Keys**. Copy the address from the card, URL base included. |
| 401 | Key wrong or replaced | Make a new key and paste it into the app. |
| 403 | The key's owner is turned off or can't manage the Library. Apps that change settings, such as Prowlarr, Profilarr and Recyclarr, also need permission to change settings. | Make a new key as someone with both permissions. |
| A `hak_` key is refused | HolyArrs API keys don't work here | Use the keys from the **Requests from Seerr and Overseerr** card. |
| Files stay after removing in Seerr | **Let these apps delete files** is off | Turn it on if you want removal to delete. |
| Deleting an episode or movie file answers 409 | **Let these apps delete files** is off, or the file is in a look-only Library folder | Turn the switch on. Files in look-only folders are never deleted. |
| An Indexer you deleted by hand comes back wrong in Prowlarr | Prowlarr still knows the old one | Run **Sync App Indexers** in Prowlarr. |
| Bazarr logs connection errors | HolyArrs has no live feed | Turn Bazarr's live feed off. Its scheduled sync still works. |

## For experts

<details class="ha-more"><summary>What these apps can't do</summary>

| Area | Behaviour |
|---|---|
| Versions | Apps see one copy per title, the main Version. A 4K Version beside it is invisible. |
| Library folder | Choosing another folder for a title is ignored. Move titles in HolyArrs. |
| Quality | Choosing other Quality Rules switches the main Version's Quality Rules, which can start a search for a better copy. |
| Show type | Changing the series type of a show already in the Library is ignored. |
| Reading settings | On `/sonarr` and `/radarr`, apps can read Quality Rules, naming, download handling, and the formats and webhooks apps saved. Quality sizes, wait rules and media management show what apps last sent, or defaults, not your HolyArrs settings. `/lidarr` answers none of these. Backups are not answered. |
| Changing settings | Needs a key whose owner may change settings. Download handling can't be changed. Of the notifications, only webhooks can be saved. |
| Changing Quality Rules | Apps can change or remove the formats and Quality Rules they sent, and Quality Rules brought in by Import from that side's app. They can't edit or remove Quality Rules made in HolyArrs, but if yours use a format an app sent, they follow when the app changes or removes that format. Quality Rules still in use can't be removed. See [Profilarr](../migrate/profilarr.md#what-is-kept-and-what-changes). |
| Sizes, waits and repacks | Quality sizes, the default wait rule and the repack choice change the Quality Rules apps sent to that side. Imported ones take only changes made after an app first updates their profile. Extra wait rules and other media management choices are kept but change nothing. |
| Naming | The rename, colon and character choices are used, for shows from `/sonarr` and for movies from `/radarr`. The multi-episode choice from `/sonarr` is used too. Name patterns are kept but not used: set them in HolyArrs. |
| Indexers | Answered only the way Prowlarr writes them, one at a time. |
| Unanswered calls | Return an error. Some saved settings change nothing, such as extra wait rules and name patterns. |
| Episode and movie files | Deleting one file sends it to the holding folder and the title stays. Another Version's copy is never touched. Keep up to date goes off only when **Stop looking for deleted episodes** (or **movies**) is on, as in Sonarr and Radarr. Hooks get `EpisodeFileDelete` and `MovieFileDelete`. Bulk deletes are not answered. |
| Removing from the queue | With `removeFromClient=false` the download stays in the Downloader and HolyArrs lets go of it. `changeCategory` is ignored, so its category stays the same. |
| Tags | Attached to titles on add, import and edit, returned on title responses, and used to filter old-app webhooks. They do not route Downloaders or Indexers in HolyArrs, and list calls do not filter by tag query parameters. |
| Languages | Carry only their name. No known original language reads "Unknown". |
| Dashboard lists | `/wanted/missing`, `/wanted/cutoff`, `/calendar`, `/health`, `/queue/details` and `/queue/status` answer on both sides. |
| Version number | Status reports `4.0.99.0` on the Sonarr side and `5.0.99.0` on the Radarr side, because clients choose their calls from it. |

</details>

## Related

- [Old-app API](../reference/old-app-api/)
- [Old-app API clients](../reference/old-app-api-clients/)
