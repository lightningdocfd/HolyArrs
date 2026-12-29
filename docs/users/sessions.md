---
title: Sessions and passwords
description: See where an account is signed in, sign out a lost device, make your own API keys, and reset a forgotten owner password.
level: Setup
sidebar: { order: 4 }
---

## Sign out a device

1. Open **My account > Devices**. Each row shows a device name such as "Firefox on Windows", when it signed in and when it was last used. Yours says **This device**.
2. Select **Sign out** on a row. You should see the row disappear; that device's next click goes to sign-in.
3. Or select **Sign out all other devices** to keep only this one.

Sign in through the browser to use **Sign out all other devices**. An API key with the admin scope (**Everything you may do**) can sign out one device at a time. The local network shortcut cannot sign out devices.

## Your own API keys

An API key lets another app, such as a request app or a home dashboard, act as you. Everyone can make their own.

1. Open **My account**, find **API keys** and open **Advanced**.
2. Give the key a name, such as `Phone app`, and pick what it may do: **Look and change**, **Look only** or **Everything you may do**. Only **Everything you may do** reaches admin routes such as people, keys and backups.
3. Select **Make a key**. Copy it now. It is shown only once.

A key never does more than you may: it follows your permissions and limits, and a Kid account's age limit. To reset a key, select **Revoke** and make a new one. Making or revoking a key asks you to confirm your password, or to sign in again with Plex, Jellyfin, Emby, Silo or single sign-on.

Each person can make up to 50 keys by default. AI keys count toward the limit. App sign-ins on your devices and your calendar link do not. To change the limit for everyone, set [`HOLYARRS_API_KEY_LIMIT`](../reference/env-vars.md) to a positive whole number and restart HolyArrs. Existing keys keep working. If you hold as many keys as the limit or more, revoke enough to make room before making another.

A key cannot make or revoke another key, except a key of the owner or an admin, for their scripts. AI keys are not in this list: see and change them in **Settings > AI Apps**. If you can no longer open that page, they show here so you can revoke them. The owner also sees everyone's keys in **Settings > API**, with each person's name, and everyone else's calendar link, to revoke one that leaked.

## Forgot your password

**Members and admins:** ask the owner or an admin. They set a new password in **Settings > People**.

**The owner, from the sign-in page:** press **Forgot password?**, then **Make a code**. HolyArrs writes a one-time code to its log and to `reset-owner-code.txt` in your config folder. Open the log (`docker logs holyarrs`, or the Logs button in Docker Desktop, Unraid, TrueNAS, Synology or Portainer), paste the code, then pick the owner name and a new password. The code works once, for 15 minutes, and five wrong tries end it. No shell is needed. You can turn the link off in **Settings > Sign-in**.

If the page can't be reached, set `HOLYARRS_RESET_OWNER=1` and restart: a code shows in the log for 30 minutes and the sign-in page opens at the code step. Remove the variable once you are back in. `holyarrs reset-owner --code` prints a fresh code too.

**The owner, from a terminal:** while HolyArrs runs, open a terminal on the machine that runs Docker and run:

```sh
docker exec -it holyarrs /holyarrs reset-owner
```

It asks for the name, then the new password twice; the password does not show while you type. You should see `Done. Sign in as "<name>" with the new password.` Without Docker, run `holyarrs reset-owner` as the user HolyArrs runs as.

:::caution
Both ways turn off the owner's two-factor sign-in, sign out every device and remove every owner API key.
:::

If it does not work:

| You see | What to do |
| --- | --- |
| `OCI runtime exec failed` or `executable file not found` | The image has no shell. Keep `/holyarrs` in the command, and don't use the app's **Shell** or **Console** button in TrueNAS, Unraid, Synology or Portainer: those start a shell. Use the host's terminal: **System > Shell** on TrueNAS, the terminal icon at the top of Unraid, or SSH on Synology. |
| `No such container` | Your container has another name. `docker ps` lists them; use that name in place of `holyarrs`, such as `ix-holyarrs-holyarrs-1` on TrueNAS. |
| `nothing was typed in` | `-it` is missing. Run the command exactly as shown above. |
| Nothing happens after `Name:` | Docker got `-t` without `-i`. Press Ctrl+C and run it with `-it`. |

The sign-in page shows the same command under **Can't sign in?**. `holyarrs help` lists every command.

## Choices

### How long you stay signed in

| Event | Result |
| --- | --- |
| 7 days without use | Device signed out |
| 30 days after sign-in | Device signed out, used or not |
| You change your password | Every other device signed out |
| A phone or TV app is unused for 90 days | It is signed out |

Last-used times for devices and API keys can lag by up to 1 hour.

### Other people's devices

Open **Settings > People**, then **Devices** beside the person. Select **Sign out** on one device, or **Sign (name) out everywhere**. The owner can do this for anyone; an admin for members. Turning a person off also signs them out everywhere.

## If it does not work

**Symptom:** **API keys** in **My account** lists your keys without **Make a key** or **Revoke**, and says "Set a password in My account to make or revoke API keys."
**Cause:** you have no password and came in a way that cannot confirm it's you, so there is nothing to confirm.
**Fix:** set a password in **My account** and try again.

**Symptom:** **API keys** in **My account** says to ask the owner for a password.
**Cause:** you came in through a trusted proxy and have no password. A trusted proxy sign-in can't set one.
**Fix:** ask the owner to give you a password in **Settings > People**, sign in with it once, and try again.

**Symptom:** **API keys** in **My account** shows **Sign in with my password**.
**Cause:** you came in through the local network shortcut, which skips sign-in.
**Fix:** select **Sign in with my password**, sign in with your password, Plex, Jellyfin, Emby, Silo or single sign-on, and try again.

**Symptom:** **Sign out all other devices** is refused.
**Cause:** you are in by API key or the local network shortcut.
**Fix:** sign in with a password in a browser and try again.

## For experts

<details class="ha-more"><summary>Sessions API</summary>

| Route | Who | What |
|---|---|---|
| `GET /api/v1/auth/sessions` | Anyone signed in | Your devices: `id`, `device`, `created_at`, `last_used_at`, `expires_at`, `current` |
| `DELETE /api/v1/auth/sessions` | Anyone signed in | End every other device. Answers `{"ended": n}`; 400 for an API key or the local network shortcut |
| `DELETE /api/v1/auth/sessions/{sid}` | Anyone signed in | End one device |
| `GET /api/v1/users/{id}/sessions` | Owner, admin | One person's devices |
| `POST /api/v1/users/{id}/sessions/end-all` | Owner, admin | Sign one person out everywhere |
| `DELETE /api/v1/users/{id}/sessions/{sid}` | Owner, admin | End one of their devices |

The `id` is a random public value and cannot sign anyone in. The route to sign out all your other devices requires a browser session. For the other routes, API keys need the admin scope (**Everything you may do**).

</details>

## Related

- [Sign-in and passwords](sign-in.md)
- [Users and roles](roles.md)
