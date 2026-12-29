---
title: Set up from a config file
description: Describe your Library folders, download apps, Indexers, Alerts and settings in one YAML file that HolyArrs applies at every start.
level: Expert
sidebar: { order: 8 }
---

Keep your setup in one file, and get the same install again from it. HolyArrs applies the file at every start, before it serves the app. It is meant for Kubernetes, NixOS, Ansible and compose setups that live in git.

## Turn it on

1. Make the owner without the wizard, as in [Start without the wizard](../start/first-run.md#start-without-the-wizard). The file needs an owner.
2. Write the file (an example is below).
3. Hand it to the container and name it:

   ```yaml
   services:
     holyarrs:
       environment:
         - HOLYARRS_OWNER_NAME=admin
         - HOLYARRS_OWNER_PASSWORD_FILE=/run/secrets/holyarrs_owner
         - HOLYARRS_CONFIG_FILE=/config-file/holyarrs.yaml
         - QBIT_PASSWORD=${QBIT_PASSWORD}
       volumes:
         - ./holyarrs.yaml:/config-file/holyarrs.yaml:ro
       secrets:
         - holyarrs_owner
         - prowlarr_key
   ```

4. Start HolyArrs. The log says what was added, changed or refused, in lines that start with `config file:`.

## Example

```yaml
version: 1

library_folders:
  - path: /data/media/movies
    kind: movie
    label: Movies

downloaders:
  - name: qBittorrent
    kind: qbittorrent
    url: http://qbittorrent:8080
    username: admin
    secret:
      from_env: QBIT_PASSWORD
    allow_local_network: true

sources:
  - name: Prowlarr TV
    format: torznab
    url: http://prowlarr:9696/1/api
    api_key:
      from_file: /run/secrets/prowlarr_key
    allow_local_network: true

settings:
  naming:
    rename_on_import: true
  title-defaults:
    movie:
      library_folder_id: {id_of_folder: /data/media/movies}
```

## Keys and passwords

Keep them out of the file. Any value can come from somewhere else:

| Write | HolyArrs reads |
|---|---|
| `{from_env: NAME}` | the environment variable `NAME` |
| `{from_file: /run/secrets/x}` | the file, without the newline at the end |

A missing variable or file stops the start. HolyArrs never writes these values to the log, and stores them encrypted like any you type in.

## What the file can hold

`version: 1` is needed. Each block takes the same fields as the API: see `/api/v1/openapi.json` on your server, or set one up in the app and read it back with a `GET` on the same address.

| Block | API address | One entry is the same as another when |
|---|---|---|
| `library_folders` | `/api/v1/library-folders` | `path` matches |
| `downloaders` | `/api/v1/downloaders` | `name` matches |
| `sources` | `/api/v1/sources` | `name` matches |
| `media_servers` | `/api/v1/media-servers` | `name` matches |
| `subtitle_sites` | `/api/v1/subtitle-sites` | `name` matches |
| `alerts` | `/api/v1/alerts` | `name` matches |
| `pick_rules` | `/api/v1/pick-rules` | `name` matches |
| `outside_lists` | `/api/v1/outside-lists` | `name` matches |

Under `settings`, the block's name is the end of the address `/api/v1/settings/<name>`: `metadata`, `naming`, `files`, `release-gate`, `side-files`, `import-folders`, `shows`, `music`, `search`, `downloaders`, `subtitles`, `subtitles/translator`, `asks`, `title-defaults`, `default-tracks`, `plex-labels`, `watch-history`, `alerts`, `health`, `ui`, `theme`, `ai`, `old-app-api`, `hands-off`, `proxy`, `trakt-key`, `trakt-token`, `simkl-key` and `mdblist-key`. Two more have their own addresses: `backups` (`/api/v1/backups/settings`) and `sign-in` (`/api/v1/auth/settings`).

To point at a folder or at Quality Rules, whose numbers differ between installs, write `{id_of_folder: /data/media/movies}` or `{id_of_pick_rules: House rules}`.

A new Quality Rules entry needs a complete `body`. Make the rules in the app, then copy `name`, `kinds` and `body` from `GET /api/v1/pick-rules`.

## How each start treats it

- What HolyArrs lacks is added. What differs is changed to match the file.
- Nothing is removed. Delete an entry in the app, and also from the file, or the next start adds it again.
- A Source on a built-in site needs the [site list](../downloads/built-in-sites.md#the-list). If the list is late, HolyArrs starts without that Source and adds it when the list arrives. Nothing else in the file is applied again then, and a Source of that name you made meanwhile stays yours.
- A field you leave out keeps its saved value.
- When a proxy password is saved, a `proxy` block with another type, host or port needs the `password` too. Without it the change is refused and logged. HolyArrs still starts and keeps the old proxy.
- A proxy that stopped working can also stop Plex or single sign-on. An owner who signs in only that way can turn it off here: set `settings.proxy.type` to `""` and restart. This also clears the proxy password. Then remove the block, or every start turns the proxy off again.
- If a media server has several path pairs, put all of them in the file: the first as `path_from` and `path_to`, the others under `extra_path_mappings`. A file with only one pair replaces the first pair in the app. The entry is refused, and the log says why, if the app has the same HolyArrs path in a later pair, or if the pair in the file is blank while the app has several.
- A change made in the app to something the file names is undone at the next start.
- A renamed entry is a new one. Remove the old one in the app.
- What did not change is left alone, so a restart adds nothing to History. A new key or password in the file is saved at the next start.
- A key or password changed only in the app stays until something else about that entry changes, as a saved one cannot be read back to compare. Change it in the file too.
- A file that cannot be read, has a key HolyArrs does not know or names a missing secret stops the start. The page says why.
- An entry HolyArrs refuses, such as a folder that does not exist, is logged and the rest still apply.
- When everything applied, the first-run wizard counts as done. Add `finish_setup: false` to keep it.
- Safe mode does not apply the file.

People, their roles and your Library titles are not set up from the file. Use [a backup](backups.md) to move those.

## Check a file before a restart

```sh
docker exec holyarrs /holyarrs check-config -file /config-file/holyarrs.yaml
```

It reads the file and the keys and passwords it names, then says what it found or what is wrong. It changes nothing. It does not ask HolyArrs whether a folder exists or an app answers; the next start does that.

## Related

- [Environment variables](../reference/env-vars.md)
- [First run](../start/first-run.md)
- [Import keys and passwords from one file](../migrate/import-secrets.md)
