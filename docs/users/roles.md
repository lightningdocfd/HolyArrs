---
title: Users and roles
description: Invite people, set their role and permissions, and turn on two-factor sign-in.
level: Setup
sidebar: { order: 2 }
---

Give each person in your home their own account with only the rights they need. The owner and admins work in **Settings > People**.

## Invite someone

1. Open **Settings > People**.
2. Choose **Member**. The owner can also choose **Admin**.
3. Check the permissions. The role's defaults are already ticked.
4. Add a private note if you want to remember who the link is for.
5. Pick how long the link lasts: 1 to 30 days, default 7.
6. Select **Make an invite link** and copy it now. You should see the full link once; it works once.

The person opens the link, picks a unique name and a password that meets the [current minimum](sign-in.md#set-the-shortest-password). They are then signed in.

### Share one link with several people

A member link can take more than one person, and it can stay open with no end date. Use this for a link you pin in a group chat.

1. Start a **Member** invite as above.
2. Set **Days the link lasts** to 0 if the link should have no end date.
3. Open **More options** and set **People who can join**: a number up to 1000, or 0 for no limit.
4. Make the link and copy it now. You should see the full link once.

The **Invite links** list shows how many people joined through the link and who they are. Everyone who joins gets the role and permissions the link was made with.

Take the link back with **Revoke** when you no longer want it used. It stops working at once and stays in the list with the people who joined. An admin link always works once and has an end date.

:::caution
Anyone who has a shared link can make an account until you revoke it. Share it only where you trust everyone who can see it.
:::

### Make their Jellyfin or Emby account too

The owner can have a member link make each person's account on a connected Jellyfin or Emby server, so they can watch straight away. Silo is not offered: people join Silo on Silo itself.

1. Connect the server under **Settings > Media servers** with an API key, and switch it on.
2. Start a **Member** invite and open **More options**.
3. Under **Make a media server account**, pick the server.
4. Untick any libraries the account should not see. With all of them ticked, the account also sees libraries you add later.
5. Make the link.

Whoever joins with a name and password gets an account on that server with the same name and password, linked to their HolyArrs account so their watched marks show. If that server is also the one people sign in with, **Sign in with Jellyfin** (or Emby) works for them too. When the server has a web address set, their welcome card on the home page offers a button to open it.

If the server already has an account with that name, the person is asked to pick another, and nothing is made. If the server cannot be reached, nothing is made either and the link stays open. People who join with an existing Plex, Jellyfin or Emby account instead get no new account. Deleting someone in HolyArrs leaves their account on the server unless you choose to [turn it off](#turn-their-access-off-again).

For a child with an age limit, see [Kid accounts](kids.md).

To copy an existing account instead, pick it under **Start with the settings of**. The new account gets its libraries, age limit and playback settings, never admin or delete rights. An administrator account cannot be picked.

### Share Plex libraries

Plex has no accounts to make, so the link shares your libraries with the person's own Plex account.

1. Turn on [sign-in with Plex](sign-in.md) and connect the Plex account that owns the server.
2. Start a **Member** invite, open **More options** and pick the Plex server under **Make a media server account**.
3. Untick any libraries you don't want to share. With all of them ticked, the person gets every library the server has when they join.

The person joins with **Plex**. HolyArrs shares the libraries and accepts the share for them. If it can't accept it, the invitation waits in their Plex account. Someone who already has your server keeps their share as it was.

### Turn their access off again

When the owner deletes a person, or revokes or removes a link that made accounts, HolyArrs offers to turn those accounts off too. A Jellyfin or Emby account is disabled and keeps its watch history. A Plex share is ended. Only accounts and shares an invite made are touched. If a server cannot be reached, the person or the ended link stays so you can try again.

## Roles and permissions

| Role | What it means |
| --- | --- |
| Owner | The first account. Can do everything. Nobody can change or turn it off on this screen |
| Admin | Manages members and the Library, within its permissions |
| Member | Usually asks for titles and sees their own requests |

| Permission | What it allows | New admin | New member |
| --- | --- | --- | --- |
| Request titles | Make requests | Yes | Yes |
| Request 4K | Pick the 4K quality when asking | Yes | No, unless [new people start with it](#choose-what-new-people-start-with) |
| Movie requests approved without waiting | Movie and music requests skip approval | Yes | No, unless [new people start with it](#choose-what-new-people-start-with) |
| Show requests approved without waiting | Show requests skip approval | Yes | No, unless [new people start with it](#choose-what-new-people-start-with) |
| 4K requests approved without waiting | 4K requests skip approval, for the kinds already approved without waiting. Needs Request 4K | No | No, unless [new people start with it](#choose-what-new-people-start-with) |
| Approve or turn down requests | Decide other people's requests | Yes | No |
| Run the Library | Search, organise and manage Library work | Yes | No |
| Change settings | Open and change ordinary settings | No | No |
| Save files to their device | Save a movie or episode file to the device they use. Never for a Kid. See [Save to device](../library/save-to-device.md) | No | No |

Who can grant what:

- Only the owner invites an admin or makes someone one.
- An admin invites and changes members, and grants only permissions the admin holds.
- Nobody changes their own role or permissions.

## Choose what new people start with

By default a new member can only ask. The owner can change that under **Settings > People > New people**. Tick any of **Request titles**, **Request 4K**, **Movie requests approved without waiting**, **Show requests approved without waiting** and **4K requests approved without waiting** (that last one needs **Request 4K** and at least one of the other two), then select **Save**.

The list applies to everyone made from then on:

- People who join by signing in with Plex, Jellyfin or Emby, single sign-on or trusted proxy sign-in, and people you import from a media server.
- Invite links that do not pick permissions of their own. The invite form starts with the same ticks, and anything you tick there wins. A link keeps the list from the day it was made, and an admin's link gives only what that admin holds.

### Always get both copies

In the person's editor, under **Qualities**, **Always get both copies** (movies and shows apart) makes each of their requests add the standard copy and the 4K copy. They send one request and pick nothing. It also works for requests made from their Plex watchlist, and it applies even without **Request 4K**, since you decided it for them. It shows once 4K requests are set up under **Settings > Requests**. The second copy is added when the request is approved. Anime gets only the standard copy when its **4K copy** under **Anime** in **Settings > Requests** is **Never**.

Without **Request 4K** a person does not see the 4K quality when asking, and HolyArrs refuses a 4K request from them. People who could already ask before **Request 4K** existed were given it on upgrade, so nobody loses 4K; everyone made afterwards starts without it unless you tick it here or on their invite. With **Request 4K** but not **4K requests approved without waiting**, their 4K requests wait for approval.

It never applies to Kids, who stay ask-only, or to admins. Approving, running the Library and changing settings are never on the list; give those one person at a time.

Select **Apply** to set the same request permissions on the members already here. The button shows how many members it would change, and asks you to confirm. It stays off until you save the ticks, and while no member would change. It leaves the owner, admins and Kids alone, and leaves any other power a member holds. Only the owner can change the list or apply it, and both need a password sign-in.

## Change a person

1. Open **Settings > People** and pick the person.
2. Change the role or permissions. A new role ticks its defaults before you save.
3. Optional: set weekly request limits for movies, shows and music, 0 to 1000 each. Empty uses the default from **Settings > Requests**; 0 means no limit. People who can approve have no limit.
4. Optional: type the person's **Email**, change it or empty it. It is the one they see in **My account**, and what was saved last counts. It is only used to send them messages, never to sign in or to match accounts. An admin only sees the emails of members.
5. Select **Save**.

**Turn off** signs the person out everywhere, removes their API keys and blocks sign-in until you turn them on. The account stays.

These changes need a password sign-in. If you came in through the local network shortcut, sign in with your password first.

### Hide a whole library

Select **Change** next to the member and turn off a library under **Library access** (movies, TV shows or music). They never see it, not even in Explore, and can't request it, even with **Request titles** on.

### Show a member only their own titles

On a shared server, everyone's shows fill everyone's Calendar. **Personal view** gives a member their own.

1. Select **Change** next to the member.
2. Under **Personal view**, turn the switch on and save. It is off for everyone until you do.

Their **Calendar**, their calendar link and **Coming this week** on Home then show what they follow, and shows they watched in the past year on a linked media server, Trakt or Simkl. A request follows the title once it is approved. The Library still shows everything, and no file is touched. Owners and admins always see everything.

On **Home**, the requests tile lists the member's own open requests, each with a green, yellow or red dot and a short reason, such as waiting for approval, looking for a release, not out yet or turned down. In **Explore**, what they watched joins their requests as a signal for picks, titles already in the Library that they have not watched rank a little higher, and a **Ready to watch** row lists Library titles that fit their taste. Without a linked media server or Trakt account, only requests and follows count.

## Set up two-factor sign-in

Each person does this for their own account.

1. Open **My account**, find **Two-factor** and select **Set up**.
2. Add the account to an authenticator app, with the link or the key shown.
3. Enter the 6-digit code from the app.
4. Save the 10 backup codes somewhere safe. You see them only now; each works once.

To make new backup codes or turn two-factor off, enter a current app code or an unused backup code. New codes replace the old ones.

## Choices

### Require two-factor for admins

The owner turns this on under **Settings > Sign-in**. An admin without two-factor can then open only **My account** until they set it up. Members are not affected.

### Profile picture

Anyone can set one in **My account > Profile picture**: JPEG, PNG or WebP, up to 5 MB. HolyArrs crops the middle square to 256 by 256 pixels. **Remove** goes back to coloured initials.

## If it does not work

**Symptom:** an invite link does not work.
**Cause:** it was used, expired or taken back, a shared link is full, or its maker is no longer an active owner or admin.
**Fix:** make a new one. The **Invite links** list shows each link's state; the owner can take back any open link, an admin only their own. A used or expired link has **Remove** to clear it from the list; the people who joined through it stay under People.

**Symptom:** an admin cannot tick a permission.
**Cause:** admins grant only permissions they hold.
**Fix:** ask the owner.

**Symptom:** someone lost their authenticator and backup codes.
**Cause:** no code left to sign in.
**Fix:** the owner resets two-factor for an admin or member; an admin resets it for a member. The person is signed out everywhere, signs in with their password and sets it up again. For the owner, see [Forgot your password](sessions.md#forgot-your-password); `reset-owner` also turns off the owner's two-factor.

## For experts

<details class="ha-more"><summary>Picture API</summary>

| Route | What it does |
| --- | --- |
| `PUT /api/v1/account/avatar` | Image as the body. Answers `{"avatar": "<address>"}`. 413 over 5 MB, 415 when not JPEG, PNG or WebP |
| `DELETE /api/v1/account/avatar` | Removes your picture |
| `GET /api/v1/users/{id}/avatar` | A person's picture, or 404 |

`GET /api/v1/auth/me` and `GET /api/v1/users` include `avatar`, or `null`. Changes need the usual CSRF header; an API key needs the write scope.

</details>

## Related

- [Sign-in and passwords](sign-in.md)
- [Kid accounts](kids.md)
- [Save to device](../library/save-to-device.md)
- [Sessions and passwords](sessions.md)
