---
title: Library folders
description: Add the folders where finished movies, shows and music live, and read what the folder check tells you.
level: Setup
---

Tell HolyArrs where your finished movies, shows and music live.

You need the **Change settings** permission. First-run setup adds one folder; add the rest here.

## Before you start

- The folder exists and HolyArrs can write to it.
- In Docker, you know the path inside the container, such as `/movies`. The host path does not work.

## Add a folder

1. Open **Settings > Libraries > Folders**.
2. Select **Add a folder**, above the folder groups. The **Add a Library folder** window opens.
3. Under **Holds**, pick **Movies**, **Shows** or **Music**.
4. Enter the full path as HolyArrs sees it under **Folder path**.
5. Enter a **Name**, or leave it empty to use the last part of the path, such as `movies`.
6. Select **Add**. You should see the folder's card in its group, with its free space, full path and health state. Select **Cancel**, or press Escape, to close the window without adding.

Each folder is a card under **Movies**, **Shows** or **Music**. Select a card to open the folder's settings: its quality, tags and audio for new titles, the check, rename, change path and remove buttons, and **Look only**.

To manage which titles appear on **Leaving soon**, search Settings for **Leaving soon** and open **Clean-up rules**.

A rule with **Show them as Leaving soon in Plex, Jellyfin and Emby** turned on puts a `Leaving soon` label on its titles in Plex and adds them to a `Leaving soon` collection in Jellyfin and Emby. HolyArrs takes off only what it put on. Both happen on the daily clean-up run, so a title you keep, or a rule you turn off, clears on the next run.

When you raise a rule's **Days on Leaving soon before it is deleted**, the titles it already put on **Leaving soon** get the longer wait too, counted from the day they were picked; their dates change on the next run. A shorter wait is only for titles picked after the change: the ones already listed keep the date they show, or get a later one when a better copy comes in.

A rule can also pick titles that are **In a media server collection named** what you type, such as `Ask for deletion`. Make that collection in Plex, Jellyfin, Emby or Silo and add movies or shows to it; anyone your server lets add to it can put a title up for deletion. The titles still wait on Leaving soon, go to Recently deleted, and follow every other limit. Taking a title out of the collection takes it off Leaving soon on the next run. While a media server cannot be read, its titles are held and nothing is deleted for them.

Rules that look at what was watched wait too. When a media server's watch history has not been read for 48 hours, or no media server is left to read, they pick nothing new, and nothing they put on **Leaving soon** is deleted until the history is read again. **History** then names the server.

If that server is gone for good, switch it off or remove it in **Settings > Media servers**, and the rules go on without it, as long as another media server is still read. Look at **Leaving soon** first: titles that were waiting for the server can go on the next run, and HolyArrs can't know what people watched there in the meantime. A server that is switched off still counts with what was read before; removing it forgets its people and what they watched.

**Never watched and added at least** counts from when the file arrived, not from when you added the title, so a movie that waited months for a download still gets its full time. A better copy of a movie starts the count again, so the movie comes off **Leaving soon** until a rule picks it again. A show counts from the oldest episode file it has, so new episodes do not start it again: a show nobody has watched can go while it is still airing. Select **Keep** on **Leaving soon** to stop that.

A rule for one Library folder leaves a title alone when it also has files in another Library folder, such as HD in Movies and 4K in Movies 4K. The preview lists it with the reason, and it comes off **Leaving soon** on the next run. A rule that picks episodes leaves alone only the episodes that have a copy in another folder. To clean up titles that are in more than one folder, use a rule for **Every Library folder**.

When you restore a movie or show that a rule deleted, HolyArrs marks it **Never clean up this title**, so no rule picks it again. An owner or admin can turn that off on the title page. When a rule deleted only some episodes, the rule leaves the episodes you restore alone, until a better copy is looked for, and goes on for the rest of the show. A rule for whole shows can still pick the show. The date the title was added does not change.

:::tip
For instant moves, keep downloads and media under one shared parent folder on one disk, such as `/data/downloads` and `/data/media/movies`. Separate `/movies`, `/tv`, `/music` and `/downloads` mounts make every import a full copy. The layout is in [Folders and hardlinks](../start/folders.md). To switch an existing setup, see [Move to one data folder](move-to-one-folder.md).
:::

## What the check tells you

The check confirms the folder exists, writes and removes a small test file, tries a hardlink from each active Downloader folder, and looks for at least 100 MB free. When HolyArrs cannot write in the Downloader folder itself, it tries the folders in it that are not Library folders. **Check again** in a folder's settings runs it again.

A hardlink is a second name for the same file on the same disk. It is instant and uses no extra space.

| State shown | Meaning | Imports |
|---|---|---|
| **Instant, no extra space** | Downloads and this folder are on the same drive | Each import is instant and uses no extra space |
| **Folder not found** or **Cannot write here** | The folder is gone or not writable | Stopped until you fix it |
| **Not the usual drive** | The folder is empty or looks like another drive, or the drive is not mounted. See [When a drive is not mounted](#when-a-drive-is-not-mounted) | Wait until you fix it |
| **Each import makes a full copy (uses extra space)** | Downloads sit on another drive or mount | Imports work, but each one copies the file: slower, and double the space until the Downloader deletes its copy |
| **Could not check hardlinks** | HolyArrs could not make its test file in a download folder, and the folders in it gave no clear answer. The card names the folder | Not tested. An import is instant when the drive allows it, and copies the file when it does not. **Needs attention** says so; if copies are on purpose, select **Copying is expected** |

Under 100 MB free adds a low space note. Imports work until the disk fills.

## When a drive is not mounted

The folder of a drive or share that is not mounted is often still there, but empty. Files put in it would land on the disk under it and disappear once the drive is back.

So HolyArrs puts a small hidden file, named `.holyarrs-folder-` and some letters, in each Library folder you add. Leave it there. When it is gone and the files HolyArrs knows are not there either, HolyArrs puts nothing in the folder: imports wait and go on by themselves once the drive is back, and a move stops with every file still in its old place. In Docker, restart the container after you mount the drive on the host: until then it still sees the empty folder. A folder that is empty although HolyArrs knows files in it waits in the same way.

A folder you added before this was there gets the file once HolyArrs sees its own files in it, or sees that it is on a network share. HolyArrs looks every 6 hours and when it starts. An empty one on another drive is not protected until then. If no title uses it yet, you can remove it and add it again while the drive is mounted. Look-only folders never get one.

**It is the right drive, or a new and empty one?** Open **Settings > Libraries > Folders**, select the folder's card, then **Use this drive**. Then use **Check files against disk** there to mark the files of the old drive as missing.

## Give a folder its own quality

New in 1.1.3. Each folder can start new titles with its own quality, such as 4K for a `/movies-4k` folder.

1. In **Settings > Libraries > Folders**, select the folder's card, then select the **Quality** row.
2. Pick a quality, or **Default (name)** to follow the default for that kind of title. The defaults are the **Quality** choices in **Settings > Libraries > Defaults for new titles**.

The row, and the folder's card, show the quality in use, with "default" next to it when the folder follows the default. Titles already in the folder keep theirs; change one on its title page.

## Give a quality its own folder

A quality can name the folder its new movies and shows go to, such as `/movies-4k` for 4K.

1. Open **Settings > Quality Rules** and open a set.
2. Under **Library folder**, pick a folder for new movies and for new shows, or leave **Usual folder**.
3. Save.

New titles and second copies on that quality go there, whether you add them by hand, approve a request, or they come from an Outside list or a Plex watchlist. A folder you pick yourself wins, and so does a folder set under Request rules or for a person. An Outside list keeps the folder saved on it; picking a quality in its form picks that quality's folder. Titles already in the Library stay where they are.

## Look-only folders

Tick **Look only: never change files here** on a folder for files another app manages, like `.strm` links. HolyArrs lists what is there but never downloads into the folder, and never renames, moves or deletes anything in it. A movie kept as one `.iso` disc image in its own folder there counts as that movie's copy. If a video is there too when HolyArrs first looks, the video is the copy. With more than one image, the title page lists them so you can pick. HolyArrs never mounts or unpacks the image, so a version that asks for an audio language can't take one.

To keep just one file from being replaced, use **Protect this copy** instead. HolyArrs can still rename and move that file.

| | Look only | Protect this copy |
|---|---|---|
| Covers | The whole folder | One movie or episode file |
| Downloads and upgrades | None | Never replaces that file |
| Rename and move | Never | Allowed |
| Delete | Never | Remove protection first, or confirm it when you delete the title |

The full comparison is in [Protected copies](protected-copies.md#protect-this-copy-or-look-only).

## Change a folder's path

New in 1.1.0. Use it when the files already sit somewhere else: a new mount point, a renamed share, or a move to one data folder. HolyArrs does not import anything again.

1. Move the folder on disk yourself, with everything inside it as it is.
2. Make sure HolyArrs sees the new place. In Docker, mount it and recreate the container.
3. In **Settings > Libraries > Folders**, select the folder's card, then select **Change path**.
4. Type the new path as HolyArrs sees it, such as `/data/media/movies`, and save.

HolyArrs checks that every file it knows in this folder is at the new path, with the same size. If one is not, nothing changes and the message names the first file that is missing or different. When all are there, HolyArrs saves the new path and runs the folder check again. It moves and renames nothing on disk.

The step-by-step guide for a whole setup is [Move to one data folder](move-to-one-folder.md).

## Spread new titles over several drives

Storage groups put Library folders on different drives together, so new titles fill them for you. They start off. Without them, a new title goes to the first folder of its kind.

1. Open **Settings > Libraries > Folders** and find **Storage groups**.
2. Tick **Use storage groups**. The groups show only while this is on.
3. Select **Add a group**.
4. Enter a **Name**, such as `Main storage`.
5. Under **How a folder is picked**, choose one:
   - **Most free space (GB)**: the folder whose drive has the most gigabytes free, whatever the drive's size. 1 TB free on a 4 TB drive beats 500 GB free on a 1 TB drive. Best when the drives are about the same size.
   - **Largest share free (%)**: the folder whose drive has the largest share of its size still free. 500 GB free on a 1 TB drive (50%) beats 1 TB free on a 4 TB drive (25%). Drives of different sizes fill up evenly.
   - **Round robin**: the folders in turn, in the group's **Order**, then from the top again. It spreads titles by count, not by size.
   - **Manual: you pick**: HolyArrs asks you to choose one of the group's folders. The add box then starts on the group's first folder and names the group under **Library folder**.
6. Set **Free space to keep (GB)**. A folder whose drive would have less left is skipped.
7. Under **Folders**, tick the ones that belong to the group, then select **Save**. With folders of more than one kind, a tab for each kind (**Movies**, **Shows**, **Music**) shows its folders and their **Order**; the number on a tab counts the folders ticked there.

A new group is tried after the others. The chip on each group shows its priority: groups are tried from 1 up. Use **Up** and **Down** on a group to change its place. No two groups share a priority.

While a group holds a folder of a kind, the default folder in **Settings > Libraries > Defaults for new titles** and **Settings > Requests** reads **Automatic (storage groups)** instead of the first folder: new titles and approved requests with no folder of their own are placed by the groups.

With **Automatic (storage groups)** picked, the add box shows under the folder where the title will go.

Under the groups, **Where a new title goes now** names the folder the next movie, show or artist would get.

For example, **Main storage** with priority 1 holds `H:` and `I:` with **Most free space (GB)**, and **Secondary storage** with priority 2 holds `K:` and `E:` with **Manual: you pick**. New movies go to `H:` or `I:`, whichever has more room. Once neither keeps enough free space, HolyArrs asks you to pick `K:` or `E:`.

A folder is skipped when it is missing, read-only or look-only, when its drive is short of space after the downloads still running into it, or when it has its own quality and the title asks for another. If no group has a folder left, the add stops and the message names each folder and why.

A folder you pick when you add a title always wins. Titles already in the Library stay where they are: new episodes, upgrades and replacements go to the folder the title already uses. A turned-off group, or one without a folder of the kind, is left out. Untick **Use storage groups** to stop using every group at once: they are kept for later, and new titles go to the first folder of their kind again.

## Move a title to another folder

1. Open the title and go to its **Settings** tab.
2. Under **Files and folders**, select **Folder** and pick the other Library folder. The row shows when there is another folder of the same kind.
3. Select **Move files**.

Its files move with their subtitles and artwork, and so do its copies in **Recently deleted**. When one of the two folders keeps movies as single files, only the movie file moves. Another Version, such as 4K, stays in its own folder.

When movies share one folder, such as a collection, only the movie you move goes, with the files named after it. The other movies and everything else in the folder stay. You can move the others later: they come together again in a folder of the same name, and the last one takes the rest along. In a folder you added single movies from, a video that is not in the Library stays, and the rest stays with it.

HolyArrs first puts every video or track in the new folder. Only when all of them are there does the Library follow, and only then do the old files go. Subtitles and artwork come last. So another drive needs room for the whole title. On some drives that is not possible, for example between two folders on one drive without hard links. There the files go one by one.

When something goes wrong, the title is still complete in its old folder and the message says why. When HolyArrs or the PC stops in the middle, the move goes on by itself once HolyArrs runs again. If a drive is not there yet, HolyArrs looks for it for about 15 minutes. After that, select **Move files** again. If the title already shows the new folder, look in the old one for subtitles and artwork that did not follow.

An old file that can't be removed, for example on a read-only drive, stays where it is. The title's **History** says how many there are.

## Rename or remove a folder

**Rename** changes the name you see. Nothing moves on disk.

The trash button removes the folder from HolyArrs and leaves every file in place. HolyArrs refuses while titles in the Library use the folder. Move those titles first. Titles you deleted from the Library don't count. They stay in History.

When removing a title with **Delete files**, a file already deleted outside HolyArrs does not block removal if the Library folder is readable. That missing file is not added to **Recently deleted**; copies still on disk follow the usual holding rules. The same goes for a season, episodes, an album or tracks, unless the Library folder or the title's own folder is empty, or a link that leads nowhere: that can be a share that is not mounted, so the delete stops and changes nothing until a rescan has marked the files missing.

If a delete stops part way, for example because a file cannot be moved, what was already deleted leaves the Library with **Keep up to date** off, so it is not downloaded again. The other files stay. Fix the cause and delete again to finish.

Deleting a show, season, episodes, movie or album with its files also takes the artwork and metadata a media server wrote for them, such as thumbnails, posters, covers and `.nfo` files. A folder's own artwork goes only once no video or track of it is left, and then the emptied folder is removed. Files loose in a Library folder keep their artwork. They go to **Recently deleted** with the video and come back with it. Files with other names stay.

HolyArrs also keeps the folder while deleted files in it can still be restored from **Recently deleted**. Remove it once their holding days are over, or delete its `.holyarrs-replaced` folder on disk. A folder that is gone from disk has nothing left to restore, so it can always be removed once no title in the Library uses it.

## You renamed a title's folder

On the title's **Library** tab, open the Version's menu and pick **Folder renamed? Point to it**. For several titles, select them in the Library and press **Relink folders**. Only the saved folder name changes; nothing on disk moves.

## If it does not work

**Symptom:** the state says "Each import makes a full copy (uses extra space)".
**Cause:** downloads and media are on separate mounts.
**Fix:** mount one shared parent folder holding both, at the same path in every container.

**Symptom:** the state says "Could not check hardlinks".
**Cause:** the download folder named below the state is not there, or the user running HolyArrs cannot write in it and the folders in it did not all give the same answer. With a path pair, this is the folder under **HolyArrs' path**.
**Fix:** let that user write in the folder, or point the path pair at the folder the downloads really land in, then select **Check again**.

**Symptom:** import says the path is not allowed.
**Cause:** the path is outside every allowed place (see Extra import folders below). The message names the allowed places. Paths with `..`, network shares such as `\\server\share`, and links or junctions that lead outside are refused too.

**Symptom:** import cannot see the download folder.
**Cause:** `HOLYARRS_SAVE_PATH` is not set and no Downloader has a path pair.
**Fix:** set `HOLYARRS_SAVE_PATH`, or add the download folder, such as `/downloads`, under **Extra import folders**.

**Symptom:** **Change path** says a file is not at the new path.
**Cause:** that file was not moved, was renamed, or was still being copied.
**Fix:** put the named file at the same place under the new path, then try again. A file with another size is still being copied, or is a different file.

**Symptom:** adding a title says no storage group has a Library folder with room.
**Cause:** every folder in every turned-on group is skipped. The message names each one and why.
**Fix:** free space on a drive, lower **Free space to keep**, add a folder to a group, or pick a folder by hand.

**Symptom:** adding a title says the storage group leaves the pick to you.
**Cause:** the first group with room uses **Manual: you pick**.
**Fix:** pick one of the folders the message names when you add the title.

**Symptom:** "Couldn't move files", and the message says a file already exists and is a different file.
**Cause:** the new folder already holds a file with that name. HolyArrs never replaces it.
**Fix:** look at that file in the new folder, move or delete it there, then move the title again.

**Symptom:** cannot remove a folder.
**Fix:** move its titles to another folder first. If it says deleted files can still be restored, wait until their holding days are over, or delete the folder's `.holyarrs-replaced` folder on disk. If an outside list adds to it, point that list at another folder.

**Symptom:** a delete or upgrade reports "permission denied" for `.holyarrs-replaced`.
**Fix:** check that the user running HolyArrs can read and write the Library folder and its `.holyarrs-replaced` holding folder, then try again.

## For experts

<details class="ha-more"><summary>Folder rules</summary>

A Library folder must exist, be a folder, be a full path, be writable, and not sit inside or around another Library folder. Each kind (Movies, Shows, Music) uses its own folders.

</details>

<details class="ha-more"><summary>Extra import folders</summary>

**Library > Import files by hand** reads and places files only inside:

- your Library folders,
- the folders your Downloaders save into, as HolyArrs sees them: `HOLYARRS_SAVE_PATH` and the HolyArrs side of each Downloader path pair,
- the **Extra import folders** on **Settings > Libraries > Folders**.

An episode file with no show in its name, like `s01e04_Pilot.avi`, takes the show from the nearest folder that names one, past folders like `Season_01`, `Specials` and `Disc 1`. When that folder is named only by the show and a year, like `Show (2005)`, only a show from that year matches. The folders in the list above never name a show.

A video without a file extension can be imported when its Matroska, WebM or MP4 header identifies a video track. For an episode with a scrambled file name, automatic import can use the release or folder name when there is a single video and the name identifies one episode.

Files are placed like automatic imports: a link when the file and the Library folder are on the same drive (no extra space used), otherwise a real copy. The original stays where it was.

Type one full path per line, such as `/imports` or `D:\Imports`. Up to 32. A whole disk such as `/` or `C:\` is refused.

Only the owner, or an admin signed in with a password, can change the list. An API key also needs the admin scope (**Everything you may do** when you make it). Others see **Owner and admins only**.

</details>

<details class="ha-more"><summary>Check files against disk</summary>

If files were moved or deleted outside HolyArrs, it may still think they are there, and a folder cannot be removed. On **Settings > Libraries > Folders**, select the folder's card, then **Check files against disk**.

The check only looks. It lists files that are gone, files that are back, files marked missing earlier that are still gone, and titles with no file left on the disk. You choose what to fix, and confirm each step:

- **Mark as missing** and **Mark as found** update the records, as a rescan does.
- **Look for them again** makes the movies, episodes or tracks of files marked missing earlier wanted again. Protected copies, and anything with **Keep up to date** off, are not listed; the check only counts them.
- **Remove from Library** removes the titles you tick. No file on disk is deleted.

If a drive or share is not mounted, mount it first and check again. A title that also has a file in another Library folder is listed for removal only when HolyArrs also finds a file it knows in that folder, so a copy on a share that is not mounted keeps its title. When it was the only title in both folders, remove it from its own page.

</details>

## Related

- [Folders and hardlinks](../start/folders.md)
- [Move to one data folder](move-to-one-folder.md)
- [Downloaders](../downloads/downloaders.md)
- [Media servers](media-servers.md)
- [Protected copies](protected-copies.md)
