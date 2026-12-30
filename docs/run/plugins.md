---
title: Plugins
description: Install, start, stop and remove HolyArrs plugins, and what the notices on the Plugins page mean.
level: Setup
sidebar: { order: 12 }
---

Plugins add extra features to HolyArrs, such as [remote access with Tailscale](remote-access.md) or [getting Indexers past bot checks with FlareSolverr](../downloads/flaresolverr.md).

## Before you start

- Plugins are on the **Add-ons** page, **Plugins** tab (`/add-ons`; old `/plugins` links still work). Only the owner sees and manages them.
- Plugins run only when HolyArrs runs on Linux. The Docker image counts.
- Languages are on the **Languages** tab next to it. English is built in. **Download** fetches another language as a signed text pack and **Use** switches to it; the **x** removes a pack. The **+** button links the translation guide, an AI prompt and **Request a language or a fix** on GitHub.
- HolyArrs installs only plugins signed by HolyArrs. You can't add a plugin from anywhere else.
- Each plugin runs locked into its own data folder and can reach only the websites it lists. Each card shows the websites, folders and HolyArrs actions the plugin lists.

## Limits

Every running plugin is held to these limits. A plugin can ask for more memory, processor, processes or open files; what it asks for is listed under Can access in its details before you install it, and installing approves it. An update that raises a limit above both the ones below and what you approved waits for your OK. If it asks for more than your server has, it gets what your server has.

- Memory: up to 512 MB.
- Processor: up to 1 CPU core.
- Processes: up to 256.
- Open files: up to 1,024 at once.
- Files and folders: its own data folder, plus the folders you choose for it.
- Websites: only the ones it lists. Everything else on the internet and on your network is blocked, and so are UDP and listening for connections.
- How many connections it tried that were blocked shows under **Your choices** on the plugin.
- When it stops, everything it started stops too.

The memory, processor and process caps need cgroups v2 on the host; without them those three aren't applied.

## Available plugins

| Plugin | What it does |
|---|---|
| Tailscale | Reach HolyArrs from your own devices anywhere. See [Remote access](remote-access.md). |
| FlareSolverr | Gets Indexers past a site's bot check with the FlareSolverr you run. See [Get past bot checks with FlareSolverr](../downloads/flaresolverr.md). |

## Install a plugin

To install Tailscale, follow these steps and pick **Tailscale**, then finish its sign-in in [Remote access](remote-access.md).

1. Open **Add-ons** under **System** in the menu.
2. Select **Install** next to the plugin.
3. Read what it lists: **Websites**, **Folders** and **HolyArrs actions**.
4. Confirm. You should see **Running** next to it.

### Folders and updates

- A plugin that asks for folders gets none until you choose them. Open the plugin, type the folder on this server under **Your choices**, and select **Save**. Each folder shows whether the plugin may only read it or also write to it.
- System folders and HolyArrs's own config folder can't be chosen.
- An update that asks for more (a new website or folder, or writing where it could only read) is installed but stays stopped. Open the plugin, check the list, and select **Approve new access**.
- If a chosen folder is removed or replaced, the plugin stops with "a folder this plugin uses moved or changed". Choose the folder again.
- If the folder was only missing, for example because an NFS or SMB share was not mounted yet when HolyArrs started, the plugin starts by itself once the same folder is back. HolyArrs looks when it starts and then every minute. In Docker, a share that is mounted after the container started usually shows up only after you restart the container. To keep the plugin off, select **Remove**, or **Stop** once it runs.
- On Unraid user shares and mergerfs, the mover or a server restart can make the same folder look like a new one. To keep it chosen, mount that folder itself in your container settings (for example `/mnt/user/downloads/complete` to `/downloads`) and choose that path. It must be a folder inside the pool, not the whole pool. HolyArrs then goes by the mount, so whatever sits at that host path is what the plugin gets.
- That does not work for a folder further down inside a mount, or while any plugin may write to another folder. If the plugin stops, check the folder is still the right one, open the plugin and select **Save**.
- A folder on an NFS or SMB share stays chosen after a server restart or a move to another host, as long as the share is mounted from the same server address and path, with the same NFS version (3 or 4). An SMB share mounted with `noserverino` is the exception: select **Save** again after a restart. If the plugin stops after you update from an older version, check the folder and select **Save** once; until then it does not start by itself on a share.

### Your own server (Tailscale with Headscale, FlareSolverr, subtitle sites)

Tailscale reaches only Tailscale's own servers. For a self-hosted Headscale, add its name under **Also allow your own server**, for example `headscale.example.com:8080`. The FlareSolverr plugin reaches only what you add there, such as `flaresolverr:8191`, and so does a plugin that serves a subtitle site, such as your Whisper server at `whisper:9000`. Up to 100; names only, not addresses. These may reach devices on your network.

### Test versions

Some plugins publish test versions before a release. Open the plugin and select **Get test versions** to get them at the next update. They are signed and checked like normal versions, but not finished. Select **Stop test versions** to go back to normal versions at the next update.

### Developer mode

Developer mode is for people building their own plugin. It runs unsigned plugins from a folder on your server, in the same sandbox. Turn it on under **Add** > **Build with code**. A banner shows while it is on. Leave it off unless you are building a plugin. See [Developer mode](../dev/plugins.md#developer-mode).

## Start, stop and remove

- **Stop** shuts the plugin down. It stays installed and shows **Stopped**.
- **Start** runs it again.
- **Open** shows on a running plugin that adds its own page. It opens that page; the sidebar lists only the pages you put there. HolyArrs tells the page which theme you picked, so a plugin page with light and dark colours follows your HolyArrs theme, not your device's.
- **In the sidebar** is a switch beside each page in the plugin's details (**Its pages**). Everyone who may open the page gets the link. It hides while the plugin is stopped and comes back when it runs again. It doesn't change who can open the page. While it is on, the list beside it sets where the link goes: the plugin's choice, or after any row you pick.
- **Remove** asks you to confirm, then deletes the plugin, its settings and everything it saved. A new install starts with fresh settings.

## Notices on the page

| Notice | What it means | What to do |
|---|---|---|
| Plugins can't be installed yet. This HolyArrs build doesn't have the plugin signing key. | This build can't check signatures, so it installs nothing. | Wait for a release that has the key. |
| Plugins run only on Linux. | HolyArrs runs on Windows or macOS here. | Run HolyArrs on Linux or in Docker to use plugins. |
| Couldn't check for blocked plugins for over a week. | HolyArrs couldn't fetch the list of blocked plugins for 7 days. Plugins keep running. | Check that HolyArrs can reach the internet. See [Outside addresses](outside-hosts.md). |
| Turned off: ... | HolyArrs stopped the plugin, for example because it was blocked. | Read the reason. Remove the plugin if it was blocked. |
| Network lock isn't available | This system can't keep plugins to the websites they list. Plugins that use the internet stay stopped. | See **Network lock requirements** below. Or select **Start them anyway**: they can then reach any address, but UDP stays blocked. |

## Network lock requirements

The network lock needs Linux 5.9 or newer. It works in Docker's and Podman's default security settings, rootless too, with no extra capabilities. The card says why it's missing:

- **Too old**: the host's Linux is older than 5.9. Update the host (Unraid 6.12, TrueNAS 24.10 and Debian 12 are new enough).
- **Blocked by the container's security settings**: a custom seccomp profile blocks `seccomp` or `process_vm_readv`, the container runs under gVisor, or the host sets `kernel.yama.ptrace_scope` to 2 or 3. Use the default profile, or set ptrace_scope to 1.
- **Seccomp is turned off**: the host's kernel was built without seccomp.

## Tailscale without direct connections

UDP is blocked for every plugin, so Tailscale always connects through Tailscale's encrypted relays (DERP over HTTPS). It works from anywhere but can be slower than a direct connection. The Remote access page shows **Relayed**.

## Troubleshooting

| Problem | Fix |
|---|---|
| No **Add-ons** in the menu | Sign in as the owner. |
| "Plugins aren't available on this server." | Plugins are off on this server. Run HolyArrs on Linux or in Docker. |
| "Couldn't install ..." or "Couldn't start ..." | Try again. If it keeps failing, check the [log](logs.md) for the plugin's name. |
| A plugin stopped by itself | It hit one of its **Limits**, or it was blocked. Select **Start**, then check the log. |
