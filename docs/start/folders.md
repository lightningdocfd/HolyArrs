---
title: Folders
description: Lay out one shared data folder so HolyArrs moves finished downloads into your Library instantly with hardlinks.
level: Start
sidebar: { order: 2, label: "Step 2 of 5: Folders" }
---

Set up your folders once so finished downloads land in your Library instantly, without a second copy.

The [Install](install.mdx) example already mounts one data folder at `/data`. This page shows the layout inside it and how to give your downloader the same view. Mounting `/movies`, `/tv`, `/music` and `/downloads` one by one also works, but then every import is a full copy.

Already running with separate mounts? See [Move to one data folder](../library/move-to-one-folder.md).

## The rule

Put downloads and media under **one parent folder, on one disk**, and mount that parent into HolyArrs and your downloader **at the same path**.

A hardlink is a second name for the same file. It takes no extra space and is made instantly. It only works inside one filesystem, and Docker treats every mount as its own, so separate mounts force a full copy.

```
/srv/data                  mounted as /data in HolyArrs and the downloader
├── downloads
│   ├── torrents
│   └── usenet
└── media
    ├── movies
    ├── tv
    └── music
```

## Set it up

1. Make the folders on the host:

   ```sh
   sudo mkdir -p /srv/data/downloads/{torrents,usenet} /srv/data/media/{movies,tv,music}
   ```

2. Give your `PUID` user write access:

   ```sh
   sudo chown -R 1000:1000 /srv/data
   ```

3. Mount the parent in HolyArrs: `- /srv/data:/data`.
4. Mount it the same way in your downloader: `- /srv/data:/data`, and set its save folder to `/data/downloads/torrents` or `/data/downloads/usenet`.
5. In HolyArrs, use `/data/media/movies`, `/data/media/tv` and `/data/media/music` as Library folders during [First run](../first-run/).

   You should see **Instant, no extra space** on each folder in **Settings > Libraries > Folders**.

:::caution
Separate NAS shares or datasets under `/srv/data` are separate filesystems. Files still copy between them. Use folders inside one share.
:::

## Hardlink, move or copy

When a download finishes, HolyArrs puts each file in your Library in one of three ways:

| Download | Same mount and disk | Different mounts or disks |
|---|---|---|
| Torrent | Hardlink. The downloader keeps seeding the same file. | Copy. The torrent keeps its own file. |
| Usenet, or a file HolyArrs unpacked | Move. | Copy. HolyArrs then clears the finished job, with its files, from SABnzbd or NZBGet. |

- A hardlink or a move is instant and takes no extra space. A copy takes as long as writing the file again, and the file sits on disk twice until the downloader's copy is gone.
- Before a copy, HolyArrs checks there is room for the file. It writes the copy under a hidden `.holyarrs-` name in the target folder and gives it its real name only when it is complete, so a half-written file never shows in your Library.
- A copy shows in History as `by copy (hardlink not possible)`.
- HolyArrs never moves files out of a downloader it may not change (**HolyArrs can change this Downloader** off, or `HOLYARRS_READONLY_DOWNLOADERS`), or out of a Library folder. Those files are hardlinked, or copied.

## Choices

### Separate mounts

`/movies`, `/tv`, `/music` and `/downloads` as four mounts still work. Every import then copies the file, which takes longer and uses double the space until the downloader deletes its copy. That holds for Usenet downloads too, even on one disk: a file can only move instantly within one mount, so use the shared parent folder above.

### Downloader in another container with other paths

If the downloader sees the folder under another name, add a path pair under **Path mapping** on the downloader in **Settings > Downloaders** (under **More options** for qBittorrent), such as `/data/torrents` under **What qBittorrent sees** (the form puts your downloader app's name there) and `/downloads` under **What HolyArrs sees**. Matching paths need no mapping.

## If it does not work

| You see | Cause | Fix |
|---|---|---|
| **Each import makes a full copy** on a Library folder | Downloads and media are on different mounts or filesystems | Mount one parent folder, as above. Already set up? See [Move to one data folder](../library/move-to-one-folder.md) |
| **Could not check hardlinks** on a Library folder | The download folder is not there, or HolyArrs cannot write in it | Check the folder named below the state, then select **Check again**. See [Library folders](../library/folders.md#if-it-does-not-work) |
| **Folder not found** | The path is wrong, or its drive or share is not mounted | Use the path inside the container; mount the drive, then restart the container |
| **Cannot write here** | `PUID` cannot write, or the volume is read-only (`:ro`) | Fix ownership; remove `:ro` and recreate the container |
| A folder is not found | You typed the host path | Type the container path, such as `/data/media/movies` |
| Import says the path is not allowed | The download folder is not a known place | Set `HOLYARRS_SAVE_PATH`, or add it under **Settings > Libraries > Folders > Extra import folders** |

## For experts

<details class="ha-more"><summary>What the folder check tests</summary>

| Check | Fails as |
|---|---|
| Folder exists | **Folder not found** (folder is not used) |
| HolyArrs can write a test file | **Cannot write here** (folder is not used) |
| Hardlink from each active downloader folder | **Each import makes a full copy** (warning), or **Could not check hardlinks** (warning) when no test file could be made there |
| At least 100 MB free | Low space note |

Test files are removed after the check. **Check again** reruns it.

</details>

<details class="ha-more"><summary>Library folder rules</summary>

- Must exist, be a folder and be a full path.
- Cannot sit inside or around another Library folder. Each path is used once.
- **Rename** changes only the shown name. **Remove** leaves every file and is refused while titles still use the folder.
- **Extra import folders**: one full path per line, up to 32. A whole disk such as `/` or `C:\` is refused. Only the owner, or an admin signed in with a password, can change the list.
- Manual import also allows Library folders, `HOLYARRS_SAVE_PATH` and the HolyArrs side of each downloader path map. Paths with `..`, network share paths and links that lead outside are refused.

</details>

## Related

- [Install](../install/)
- [Library folders](../../library/folders/)
- [Move to one data folder](../../library/move-to-one-folder/)
- [Platforms](../../run/platforms/)
