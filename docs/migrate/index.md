---
title: Import from other apps
description: Copy your setup from Sonarr, Radarr, Lidarr, Prowlarr, Bazarr, Seerr, Overseerr, qBittorrent or SABnzbd, then undo it if you want.
level: Start
sidebar: { order: 1 }
---

Bring your old apps' setup into HolyArrs without typing it again.

HolyArrs only reads the old apps. Nothing in them changes, and your media files never move.

## Before you start

- Sign in as the owner or an admin.
- Have each old app's address and API key ready.
- Make sure HolyArrs can see your media folders. See [Folders and hardlinks](../start/folders.md).

## Import your setup

1. Open **Settings > Import from Old Apps**. You should see four steps in a row at the top.
2. **Read your apps:** click **Add an app** for each old app. You should see each app listed with a switch.
3. **What to import:** turn on the groups you want to bring over.
4. **Import:** HolyArrs checks what will be added first. Nothing changes yet. Answer any row under **Needs a choice**, then click **Import** and confirm. You can leave the page while it runs. An import that has started also finishes after a restart, and when you turn on hands-off mode.
5. **Done:** you should see the results per group and **Undo this import**.

Keys and passwords never come over. See [After the import](#after-the-import).

## Order to do it

| Order | App | Why this order |
| --- | --- | --- |
| 1 | Radarr, Sonarr | Library folders and titles come first. See [Sonarr and Radarr](sonarr-radarr.md). |
| 2 | Lidarr, Prowlarr, Bazarr | Music, Indexers and subtitle languages. See [Lidarr, Bazarr and Prowlarr](lidarr-bazarr-prowlarr.md). |
| 3 | qBittorrent, SABnzbd | Downloaders. Read them in the same import as the apps above. |
| 4 | Seerr, Overseerr | People and requests, matched to titles already here. See [Request apps](requests-apps.md). |

You can read every app and import them all at once. The order matters only if you import in batches.

## After the import

Each item below comes over paused or off. Type its secret, check it, then turn it on.

| Item | Where | What to do |
| --- | --- | --- |
| Indexers | **Settings > Indexers** | Type the key, then resume. |
| Downloaders | **Settings > Downloaders** | Type the password or key, then resume. One you typed to read qBittorrent or SABnzbd is already saved. |
| Alerts | **Settings > Where to Send** | Type the link or mail password, then turn on. |
| Outside lists | **Settings > Lists & Tracking** | Check folder and Quality Rules, then turn on. A Trakt list needs your Trakt key first. |
| People | **Settings > People** | Send invites. |

An Indexer, Downloader or Alert that had tags in the old app now serves every title of its kind. Check it before you turn it on.

Indexers arrive with **May reach the local network** off. Turn it on only for one on your home network. For a Downloader at a home address it is already on. Cloud metadata addresses stay blocked either way.

To type many keys at once, see [Import keys from a file](import-secrets.md).

## What stays behind

- **Media files.** The import never moves, renames, copies or deletes a file.
- **Keys, passwords, tokens and cookies.** The Import step and the report list each under **Keys to type again**.
- **Settings with no match here.** Each one is on the **not imported** list with its reason.
- **Older history.** Sonarr and Radarr bring their newest 5,000 sent, imported and failed downloads each, onto each title's History. Other history, and Lidarr's, is not read. The person who asked for a title does come over.

## If it does not work

| Symptom | Cause | Fix |
| --- | --- | --- |
| Titles show as not found | Their folder does not match a Library folder here. | Add a path rule under **Advanced** in **What to import**, then import again. |
| Import says something changed | Something changed since the check. | HolyArrs checks again by itself. Look over the list, then import. |
| The Import button is greyed out | A person needs a choice, or HolyArrs is in safe mode. | Read the text next to the button. |
| Some items failed | For example, the metadata server was down. | Wait, then import again. Your old-app keys are kept. |

## For experts

<details class="ha-more"><summary>Import again, undo, parts and safe mode</summary>

**Import again.** An import remembers what it added. Importing again adds only what is new and says **already here** for the rest. One import or undo runs at a time. If HolyArrs stops mid-import, the import is marked failed at the next start, or resumes if its job is still queued. It never blocks the next import.

**Earlier imports**, under the reads, lists every import and its state. **Open** shows an import at step 4, or step 3 while it runs.

**Undo.** Click **Undo this import** at step 4 (for an older import, **Open** it first). The undo runs in the background and removes only what that import added, newest first:

- titles leave the Library; their files stay where they are,
- Indexers, Downloaders, Alerts, subtitle sites, people, requests and Never-add entries it added are removed,
- Outside lists it added are removed while still paused,
- **Keep complete** goes off again for the movie collections it turned on; movies it added in the meantime stay,
- naming, default subtitle languages and waits on Quality Rules go back to what they were.

What you set up or changed after the import stays, and the undo report lists it: a secret you typed, a person or Outside list you turned on, naming, languages or waits you changed. Library folders that held titles stay, because the removed titles keep their History.

**Parts.** A part that is off is left out. Movies off: no movie folder, movie or Outside list. Subtitles off: no subtitle setting. Requests off: no requests.

**Safe mode.** You can read your apps and pick what to import, but not import or undo.

</details>

<details class="ha-more"><summary>API</summary>

API keys need the **admin** scope (**Everything you may do** when you make them).

| Route | What it does |
| --- | --- |
| `POST /api/v1/migrate/plan` | The plan for the picked reads, with counts and suggested path rules. |
| `POST /api/v1/migrate/dry-run` | The test report and its `plan_hash`. Nothing changes. A person who needs a choice has `choose` set to `same_name`, `numeric_id` or `merge_gone`. |
| `POST /api/v1/migrate/moves` | Starts an import. Needs the test's `plan_hash`. Answers `409` when the plan changed. |
| `GET /api/v1/migrate/moves` | Lists imports, newest first. |
| `GET /api/v1/migrate/moves/{id}` | One import, its report and progress. |
| `GET /api/v1/migrate/moves/{id}/report` | The report as a Markdown file. |
| `POST /api/v1/migrate/moves/{id}/undo` | Queues the undo (`202`). Follow it with `GET /api/v1/migrate/moves/{id}`. |

Body of plan, dry-run and moves (moves also take `"plan_hash"`):

```json
{
  "snapshots": [1, 2],
  "path_rules": [{"from": "/data/media/movies", "to": "/movies"}],
  "skip": ["alerts"],
  "people": {"person:seerr:1": "owner", "person:seerr:3": "admin", "person:seerr:2": "merge"}
}
```

A person choice is `owner` (old app's owner only), `admin`, `merge` or `skip`. Groups you can skip: `folders`, `pick_rules`, `titles`, `never_add`, `turned_down`, `outside_lists`, `collections`, `sources`, `downloaders`, `naming`, `subtitles`, `people`, `wishlist`, `alerts`.

</details>

## Pages in this section

| Page | Use it to |
| --- | --- |
| [Sonarr and Radarr](sonarr-radarr.md) | Bring over folders, shows, movies and their rules. Do this first. |
| [Lidarr, Bazarr and Prowlarr](lidarr-bazarr-prowlarr.md) | Bring over music, subtitle languages and Indexers. |
| [Seerr and Overseerr](requests-apps.md) | Bring over people and requests. |
| [Profilarr](profilarr.md) | Keep Profilarr or Recyclarr, or bring formats over. |
| [Read your old apps](what-is-read.md) | See exactly what HolyArrs reads and keeps. |
| [Import keys from a file](import-secrets.md) | Type many keys at once. |

## Related

- [First run](../start/first-run.md)
- [Glossary](../help/glossary.md)
