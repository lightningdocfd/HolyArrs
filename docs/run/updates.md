---
title: Updates
description: See when a new HolyArrs is out, update by pulling the image, and go back to the older version.
level: Start
sidebar: { order: 1 }
---

HolyArrs tells you when a new version is out. By default it only tells you: you press **Update** in the app or pull the new image, when it suits you. To have new versions got ready for you, set **Install updates** on the **Status** page to **Ask me** (downloads and checks, you pick when) or **Automatic** (installs releases marked safe when nothing is importing).

## See if a new version is out

1. Open the **Status** page (`http://your-server:6262/health`).
2. Read **Updates**. You should see one of these:

| Message | Meaning |
| --- | --- |
| "HolyArrs 1.2.0 is out, newer than this one." | Update when ready |
| "This is the newest version." | Nothing to do |
| "No HolyArrs release is published yet." | The feed is empty. Nothing is wrong |
| "The last check did not work: ..." | Feed not reached, often no internet |
| "Update check is off." | **Tell me about new versions** is off |

3. To ask now, select **Check now** (or **Check again**). It needs the **Change settings** permission.

A newer version also shows as a health warning. A failed check shows only under **Updates**.

## Update

### From the app

1. Select **Update** on the **Status** page, in the alerts behind the bell, or under **Updates**. HolyArrs asks once.
2. The update screen shows each step: downloading, checking, waiting for an import that still runs, copying the database when the new version changes it, and restarting. You can close it until the restart; the update goes on.
3. The page reloads by itself on the new version. Other open pages do too, once nobody has something open, filled in or playing there.

If something goes wrong, the screen says what, and HolyArrs stays on the version you have. A new version that does not start is left again by itself, which can take a few minutes. If it had already changed your data but stopped before it did anything with it, the older version puts the data from before the update back too. The newer data stays in the backups folder. Otherwise the older version asks first, on [the page for an older image](#if-you-updated-the-image). With **Settings > Backups > How often** on **Off**, there may be no backup left to offer, and a copy made for the update can go back without asking.

A new version that cannot find or read the [master key file](backups.md#save-the-master-key) does not go back. It shows a page that says what is wrong, and waits. Once the file can be read, HolyArrs stops, and the container's restart policy starts it again on the new version. Without a restart policy, start it yourself.

A version you went back from never installs by itself again, not on **Automatic** either. **Update** stays there for when you want it after all.

There is no **Update** button with `HOLYARRS_UPDATES=off` on the container, or with **Tell me about new versions** off. Then update the image.

### By pulling the image

1. Pull the new image and restart: `docker compose pull`, then `docker compose up -d`.
2. HolyArrs starts. If the new version changes how data is stored, it makes a backup first, then updates the data. You should see the app open on the new version.

:::tip
A failed update step is undone and HolyArrs stops on a page that says what happened. Your data from before the update stays as a backup.
:::

## Go back to the older version

An older version cannot read data that an update has changed, so HolyArrs puts the backup from just before that update back too.

:::caution
Anything changed after the update, such as new titles, settings and history, is not in the pre-update backup.
:::

With **Settings > Backups > How often** on **Off**, that backup is not kept, so you can't go back past an update that changed the data.

### If you updated in the app

On the **Status** page, under **Updates in the app**, select the **Go back to** button with the older version on it. HolyArrs restarts on that version. When the backup has to go back too, HolyArrs asks first and shows when it was made. Only the owner can say yes to that, with a password sign-in from the last few minutes.

### If you updated the image

HolyArrs cannot change its own image, so you run the older one.

1. Change the image tag in your compose file (or `docker run`) to the older one, for example `holyarrs/holyarrs:<older version>`.
2. Run `docker compose up -d`.
3. If the update did not change the data, the older version starts. You are done.
4. If the newer version never got to work on your data, the older version puts the data from before the update back by itself. You are done.
5. Otherwise the older version shows a page instead of the app. Select **Put back the data from before the update**.
6. Type the one-time code. Find it with `docker logs <container>`; look for "one-time code".
7. HolyArrs checks the backup, puts it in place and stops. You should see the container start again on that data through its restart policy. Without one, start it yourself.

Without the page: `docker exec <container> /holyarrs restore --pre-update`, then `docker restart <container>`. Without Docker: stop HolyArrs, run `holyarrs restore --pre-update`, start it.

### Your newer data

Nothing is deleted. The newer data moves to `backups/before-restore-<time>/`, so you can undo. Going back more than one version picks the newest pre-update backup that version can read.

## Turn the check off

**Tell me about new versions** sits on the **Status** page under **Updates in the app**, next to **Install updates**. It is on by default. Turn it off and HolyArrs sends no update request at all and shows no notice. **Ask me** and **Automatic** need it on, so they are greyed out while it is off.

For Docker, set `HOLYARRS_UPDATE_CHECK=off` to start with the check off, for installs updated by Watchtower or similar. Changing the switch later wins over the variable.

## Choices

The rest are in **Settings > Maintenance**. The last three sit under the card's advanced part.

| Setting | Default | Change it when |
|---|---|---|
| **Check for updates every** | day | You want fewer checks: 3, 7, 14 or 30 days |
| **Release feed** | Empty (HolyArrs releases) | You host your own feed |
| **Feed may be on the local network** | Off | Your feed is on your own network |
| **Include test versions (like 1.2.0-rc1)** | Off | You want notices for test versions |

## If it does not work

**Symptom:** "The last check did not work."
**Cause:** the server has no internet, or your own feed is on the local network.
**Fix:** check internet access, or turn on **Feed may be on the local network**.

**Symptom:** the release feed will not save.
**Cause:** the address holds a name, password, `?query` or `#fragment`, or does not start with `http://` or `https://`.
**Fix:** remove those parts.

**Symptom:** the update stopped for lack of disk space.
**Cause:** no room for the copy and the update.
**Fix:** free space where the config folder lives, then start again.

**Symptom:** the go-back page refuses your code.
**Cause:** an old code, or 10 wrong codes since the last start.
**Fix:** copy the code from the newest log line. After 10 wrong tries, restart the container and use the new code.

## Held-back features

Some features are off by default in this release. Turn them on at your own risk. While held back, their pages and menu items are hidden, their API routes answer "not found" and their jobs do not run. Data you saved for them stays.

To turn one on, add its switch to `HOLYARRS_FLAGS`, comma-separated, and restart the container:

```yaml
environment:
  HOLYARRS_FLAGS: "ai_apps,go_back"
```

Remove the name and restart to turn it off. Hidden settings come back when you turn it on again.

| Switch | Feature |
|---|---|
| `ai_apps` | Connect AI apps: **Settings > AI Apps**, the `/ai` page and its routes |
| `row_title_stats` | Explore row title statistics in Appearance |
| `go_back` | The **Go back** panel on the Status page. The steps in [Go back](#go-back-to-the-older-version) work without it |
| `unpack_space` | [Reserve space for unpacking](../downloads/downloaders.md#reserve-space-for-unpacking) in **Settings > Download Handling** |
| `process_files` | A plugin changes new files after import: **Default audio after import** in **Settings > Libraries > Folders**. See [Pick the default audio track after import](../library/audio-versions.md#pick-the-default-audio-track-after-import) |
| `plugin_lists` | Outside lists of kind **From a plugin**, read by a plugin you installed |
| `downloader_plugins` | A plugin serves a Transmission Downloader in place of HolyArrs's own code. Set through the API only for now; see [Plugins](../dev/plugins.md#serve-a-built-in-downloader-kind) |
| `irc_announce` | **Settings > IRC announce**: read a tracker's announce channel for new Releases. See [IRC announce](../downloads/irc-announce.md) |

Nothing changed after adding a switch? Check the spelling (lowercase, underscores) and restart the container, not only the page.

## For experts

<details class="ha-more"><summary>What the check sends</summary>

One request to `updates.holyarrs.com` for the signed list of releases (`v1/manifest.json` and its `.minisig`); when that list cannot be read, one request to `api.github.com` for the newest release instead. With your own **Release feed** that address is asked instead, and the signed list only while **Install updates** is on **Ask me** or **Automatic**. Each goes with only `User-Agent: HolyArrs/<version>`. No account, key or media list. With the check off, no request at all.

The last answer is saved, so a restart does not check before it is due. One check waits at most 15 s, reads at most 512 KB and follows at most 3 redirects, never switching between http and https. A release-notes link shows only when it points to the HolyArrs release pages on GitHub; otherwise the version shows as plain text.

**Release feed** accepts a GitHub-style release answer, a list of releases, any JSON with `version`, or plain text holding the version. It decides which version you are told about, and a version installs from the app only when your feed and the signed list name the same one. Cloud metadata addresses are always refused. A test version counts as older than the plain version.

</details>

<details class="ha-more"><summary id="the-backup-before-an-update">The backup before an update</summary>

Before changing stored data, HolyArrs:

1. Checks there is room for a copy and the update. If not, nothing changes. Skip with `HOLYARRS_SKIP_SPACE_CHECK=yes`.
2. Copies each database to `backups`, checks the copy for up to 30 seconds and writes a sha256 file beside it. After 3 failed copies, nothing changes.
3. Runs each update step on its own, then checks what the steps changed. A failed step is undone; finished steps stay. Start the same version again to carry on from the failed step with the same copy.

Once the app is open again, the copy becomes `holyarrs-backup-pre-update-<time>.zip`, described like "before updating from 1.1.0 to 1.2.0". It shows in **Settings > Backups** and `holyarrs restore --list`. The newest 3 are kept; the backup schedule never removes them. A fresh install or an update that leaves the data alone makes none. On a large library this takes several minutes in the background. Put the older image back within that time and the older version makes the file first, so its page takes longer to appear. The **Go back to** button asks you to try again a few minutes later instead. Going back checks the whole backup, which also takes a while on a large library.

With **Settings > Backups > How often** on **Off**, the copy still guards the update but is removed once the app is open.

</details>

<details class="ha-more"><summary id="verify-the-image">Verify the image</summary>

From 1.0.3 on, every image on Docker Hub is signed by the release run on GitHub. There is no key to download. Check an image with [cosign](https://docs.sigstore.dev/cosign/system_config/installation/). Put the version you run, such as `1.0.3`, where it says `<version>`:

```bash
cosign verify holyarrs/holyarrs:<version> \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --certificate-identity-regexp '^https://github.com/HolyArrs/HolyArrs/\.github/workflows/sign\.yml@refs/(tags/[0-9.]+|heads/main)$'
```

You should see `The cosign claims were validated`. Anything else means the image did not come from the HolyArrs release run: don't run it.

The image also carries a record of how it was built and a list of what is inside it (an SBOM). Check them with the GitHub CLI:

```bash
gh attestation verify oci://docker.io/holyarrs/holyarrs:<version> --repo HolyArrs/HolyArrs
```

The same files are on each [GitHub release](https://github.com/HolyArrs/HolyArrs/releases): `.sigstore.json` (signature), `.intoto.jsonl` (build record) and `.sbom.spdx.json` (contents).

From 1.3.2 on, the Linux downloads have the same build record and contents list. Check a downloaded file:

```bash
gh attestation verify holyarrs_<version>_linux_amd64 --repo HolyArrs/HolyArrs
```

Its contents list is on the release as `holyarrs-<version>-linux.sbom.spdx.json`.

</details>

## Related

- [Backups](backups.md)
- [Health checks](health.md)
- [Parts and safe mode](parts-safe-mode.md)
