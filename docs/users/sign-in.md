---
title: Sign-in and passwords
description: Set the shortest password, skip sign-in at home, and add single sign-on or trusted proxy sign-in.
level: Setup
sidebar: { order: 1 }
---

Decide how people sign in: password length, a home-network shortcut, and outside sign-in. Only the owner changes these, in **Settings > Sign-in**.

## Set the shortest password

1. Open **Settings > Sign-in > Passwords**.
2. Type a number from 4 to 64. The default is 8.
3. Select **Save**. You should see the new number stay after a reload.

The minimum applies to every new password: the first owner, accepted invites, changes on **My account** and `holyarrs reset-owner`. Existing passwords keep working until their next change. The longest password is 1024 characters.

:::caution
HolyArrs slows repeated wrong sign-ins, but a short password is still easy to guess. If HolyArrs is reachable from outside your home, use 12 or more.
:::

## Skip sign-in on my local network

Devices on your home network open HolyArrs as the person you pick, with no password. Off by default.

1. Open **Settings > Sign-in > Local network**.
2. Under **Who opens HolyArrs at home**, pick a person. The owner is picked by default; pick a Kid profile if children use this network.
3. List your **Home networks**, one per line, up to 32. Use a range (`192.168.1.0/24`, `fd00::/8`) or one address (`192.168.1.20`). Each line is checked as you type, with a fix for each typo. **Add usual home ranges** adds `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16` and `fc00::/7`. Tick **Add my Tailscale range** to add `100.64.0.0/10`; only do this if the tailnet is yours alone, since a shared tailnet lets other people in too.
4. Turn the switch on and save. The card shows your own address and whether it is covered.

The visitor gets the picked person's role and limits. If that person is removed or turned off, everyone signs in again until you pick someone else. While any [Kid account](kids.md) or open age-limited invite exists, only a Kid can be picked. Making API keys, changing sign-in settings or the outgoing proxy, reading or replacing secrets and restoring backups still ask for a password. Scripts that change things need an API key; a local visit alone is refused.

The card hides while people sign in with Plex, Jellyfin, Emby or Silo, since they have their own accounts. If the skip was already on, the card stays so you can turn it off.

### Check the address first

Some setups make every device look like one gateway address: Docker's bridge, Docker Desktop, rootless Docker or Podman, and Kubernetes NodePort. Typical ones are `172.17.0.1`, `172.18.0.1` and up, `10.88.0.1`, `10.89.x.1`, `10.0.2.2`, `192.168.65.1`, and `192.168.0.1`, `192.168.16.1` and so on in steps of 16.

When your own address is Docker's bridge, the card says so: HolyArrs cannot tell home from outside, so everyone keeps signing in with a password. Run the container with `network_mode: host`, or open HolyArrs through a reverse proxy listed under trusted proxies. A bridge address in **Home networks** is refused, because anyone who reaches HolyArrs would get in.

Your router can be such a shared address too. On the host network, some visits show up as the router, often `192.168.1.1`, for example when a home device opens HolyArrs by your public address. Those need a password. Devices that open HolyArrs by its home address show their own address, so your home networks cover them.

In Kubernetes and Docker Swarm, many devices can show up as one address of the cluster. Leave the switch off there, unless the card shows your device's own address, like `192.168.1.20`.

### Trusted proxies

Behind a reverse proxy, HolyArrs reads the forwarded address only from trusted proxies. List them under **Trusted proxies** on the same card, up to 32, or in `HOLYARRS_TRUSTED_PROXIES`. Ones from `HOLYARRS_TRUSTED_PROXIES` show as **From Docker settings** and cannot be removed here. Changing the list needs your password sign-in in the browser, and HolyArrs refuses to drop the proxy you are using right now.

## Sign in with Silo (preview)

People who use Silo can sign in to HolyArrs with their Silo name and password. HolyArrs asks Silo to check them, ends the Silo session right away and keeps neither.

1. Open **Settings > Sign-in** and find **Sign in with Silo**.
2. Turn on the button, and enter the address you open Silo at, such as `http://192.168.1.10:8090`. Not its Jellyfin-compatible port.
3. Select **Test**. You should see Silo and its version.
4. Pick **Who can join**, then **Save**.

- A person's first sign-in makes a Member and links their Silo account. Later sign-ins find the same person.
- An account turned off in Silo cannot sign in.
- To link people who are already here, connect Silo under **Settings > Media servers** with a full-access key, then link each person's Silo account on their user card.
- With that server connected at the same address, someone whose Silo account was deleted is turned off here within 30 minutes. The owner never is.
- Silo profiles are not separate people here: one Silo account is one HolyArrs person.
- In the first-run wizard, the **Media servers** step offers Silo too: sign in with a Silo admin account, and HolyArrs links it and makes its own full-access key on Silo. The owner cannot be made with a Silo account, though: the first-run screen offers a password, Plex, Jellyfin and Emby.
- Silo is not offered for importing people or for invite links. People join Silo on Silo itself.

## Single sign-on

One OpenID Connect provider can sign people in. It shows as a button on the sign-in page.

1. Open **Settings > Sign-in > Single sign-on**.
2. Type the provider's issuer and select **Test**. No secret is sent for the test.
3. Type the client id and client secret. Tick **Public client** if the provider uses no secret.
4. Copy the **Callback address** and register that exact address at the provider.
5. Type your password, plus a two-factor code if you use one, and select **Save**. Every change asks for this.

Then link your own account: sign in with your password, open **My account**, under **Linked sign-ins** select **Link**, confirm your password, then select **Single sign-on**.

Single sign-on finishes at the callback address. If you open HolyArrs at another of its addresses, the button takes you to that address to sign in. Linking has to be started there. Moved HolyArrs to a new domain? Open Settings at the new one, pick **Use this address** under the callback address, add it at your provider, then save.

:::tip
Keep a working owner password. If the provider is down, password sign-in still works.
:::

## Choices

### Let new people join through single sign-on

Off by default. On, anyone the provider signs in gets an account, so HolyArrs asks you to confirm. Newcomers join as members with [what new people start with](roles.md#choose-what-new-people-start-with) (only asking, unless you change it), unless roles from groups say admin. Single sign-on never makes an owner.

### Roles from groups

Set roles in your sign-in service instead of in HolyArrs. In **Groups claim**, type the claim your provider puts groups in, often `groups`. In **Roles from groups**, write each group and its role, like `admins=admin, family=member`.

- Each single sign-on sign-in sets the role. The highest role wins, and people in none of the listed groups become members. Take someone out of the admin group and they are a member at their next sign-in.
- The owner never changes, and no group makes anyone owner.
- If the provider sends no groups claim at all, the role stays as it is.
- HolyArrs asks for the `groups` scope too. Allow that scope for the HolyArrs client at your provider (in Authelia, add `groups` to the client's scopes).

### Emails from single sign-on

When someone signs in and the provider sends their email, HolyArrs fills it in under **My account**, so messages about their requests reach them.

- Only when they have none there. One they or you typed is never changed, and one that was taken out stays out. (An email taken out before this was added is filled in once more. Take it out again and it stays out.)
- Not when the provider says that the address isn't verified.
- It is used to send them messages. Accounts are matched by the provider's own account id, never by email. Only a new person whose provider sends no name and no username gets their email as username.

Many providers send the email only when HolyArrs asks for it. Allow the `email` scope for the HolyArrs client at your provider, then turn on **Ask for the email too**. Some providers, such as Authelia, turn down every single sign-on while that scope isn't allowed. People without a password can't sign in then: sign in with yours and turn the switch off again.

### Change the issuer or client id

You type the secret again. Old links are removed and everyone who used single sign-on is signed out. They link again from **My account**. Turning single sign-on off also signs them out.

### Unlink a sign-in

- Your own: **My account > Linked sign-ins > Unlink**. It needs a recent password confirmation, and is refused if it is your only way in.
- Anyone's: the owner uses **Settings > People**. If it is the person's only way in, HolyArrs asks once more.

Unlinking signs out the devices that used it. If joining is open, the same person can come back as a new member. Turn joining off to keep them out.

## If it does not work

**Symptom:** HolyArrs asks for your password again.
**Cause:** changes to accounts, keys and settings need a password confirmation from the last 10 minutes, plus two-factor if set. Outside sign-in and the local network shortcut do not count.
**Fix:** confirm with your password. Signing out and ending devices never ask.

**Symptom:** a callback failed with a short error, and you stay signed out.
**Cause:** the callback address at the provider differs from HolyArrs.
**Fix:** copy **Callback address** again and paste it exactly at the provider.

**Symptom:** an account made through single sign-on cannot set a password.
**Cause:** not possible in this version.
**Fix:** make the local owner first, then link single sign-on to it.

**Symptom:** signing out of HolyArrs left you signed in at the provider.
**Cause:** HolyArrs ends only its own sign-in.
**Fix:** on a shared device, sign out at the provider too.

Lost the owner password? See [Sessions and passwords](sessions.md#forgot-your-password).

## For experts

<details class="ha-more"><summary>Trusted proxy sign-in</summary>

If a reverse proxy already signs people in, HolyArrs accepts the name it passes. Set it only in the environment. It shows as a button on the sign-in page; a visit never signs anyone in from headers alone.

- The proxy strips incoming `Remote-User` and `Remote-Name` and sets its own after sign-in.
- `Remote-User`: one stable name, at most 255 bytes. `Remote-Name`: optional display name, at most 200 bytes.
- Repeated, comma-joined or control-character values are refused. Role headers are ignored.
- Optional: if the proxy also knows each person's Jellyfin user id, name the header that carries it in `HOLYARRS_FORWARD_AUTH_MEDIA_ID_HEADER` (for example `Remote-Jellyfin-Id`).
  - The proxy must fill this header only from the person's own signed-in session, never from anything the person can edit or send. It must strip the header from incoming requests and set its own, the same as `Remote-User`. Someone who can choose the id can sign in as another person.
  - The id is the 32-character Jellyfin user id (letters a to f and digits; capitals and the usual UUID dashes are accepted and cleaned up). A header sent twice or holding anything else refuses the sign-in. With no header, the person signs in by name.
  - With joining off, an unknown proxy name is refused whatever id it sends. A known proxy name is still checked against its id, and gets one saved if it had none.
  - With joining on, a new proxy name whose id belongs to a person who has no proxy link yet (for example someone who so far signed in on the Jellyfin page) joins that person's account instead of making a second one. The change is recorded on the Events page and in the log.
  - A person who already has a proxy link keeps it. A different proxy name that presents their id is refused, so a renamed proxy name does not move the account. The person can link the new name themselves from **My account > Linked sign-ins > Link > Trusted proxy**.
  - A new proxy person is linked to their Jellyfin id. A person who joined through the proxy before the header was set gets the id added the next time they sign in.
  - A member an import brought over who has not signed in yet is not turned on by the proxy; a new proxy name gets its own account, as without the header. That member is turned on by their first Jellyfin sign-in.
  - When a proxy name that already has a link arrives with an id, the id must be theirs. If it belongs to a different person, or the person is linked to a different Jellyfin id, the sign-in is refused and nothing changes for either. This stops a Jellyfin user who later carries someone's old name from getting their account.
  - The first id seen for a person is the one kept. Turn the header on before any Jellyfin names are reused. If a name was handed to someone else before its owner signed in with the header, the new holder's id is saved to that account. An admin can then remove the link and rename the account.
  - Left empty, the header is ignored.

Keep HolyArrs reachable only through that proxy. Trusting a proxy address means trusting every name it sends. Link it to an account from **My account > Linked sign-ins > Link > Trusted proxy**.

</details>

<details class="ha-more"><summary>Environment variables</summary>

Set these before start. Both methods are off unless turned on. A bad setup stops HolyArrs from starting; a provider outage leaves password sign-in working. If `HOLYARRS_OIDC_ENABLED` is set at all, even to `false`, the environment owns single sign-on and Settings only shows it.

| Variable | What it does | Default |
| --- | --- | --- |
| `HOLYARRS_OIDC_ENABLED` | Turn on single sign-on | `false` |
| `HOLYARRS_OIDC_ISSUER` | Provider's exact HTTPS issuer | none |
| `HOLYARRS_OIDC_CLIENT_ID` | Registered client id | none |
| `HOLYARRS_OIDC_CLIENT_SECRET_FILE` | File holding the client secret, at most 4096 bytes. Leave out for a public client | none |
| `HOLYARRS_OIDC_REDIRECT_URL` | Exact HTTPS callback: your address, URL base if any, then `/api/v1/auth/oidc/callback`. Also the callback for single sign-on set up in Settings: it wins over the saved one, so after a domain change behind a proxy set this and restart | none |
| `HOLYARRS_OIDC_ALLOW_JOIN` | New people join as members with [what new people start with](roles.md#choose-what-new-people-start-with), only asking unless changed | `false` |
| `HOLYARRS_OIDC_ASK_EMAIL` | [Ask for the email too](#emails-from-single-sign-on) | `false` |
| `HOLYARRS_OIDC_GROUPS_CLAIM` | Claim that carries the groups, often `groups`. Empty sets roles only in HolyArrs | none |
| `HOLYARRS_OIDC_GROUP_ROLES` | Group to role, like `admins=admin,family=member`. Each sign-in gives the highest role; people in none are members. Never makes or changes the owner; a missing claim leaves the role alone | none |
| `HOLYARRS_OIDC_ALLOW_LOCAL_NETWORK` | Allow a provider on your private network | `false` |
| `HOLYARRS_OIDC_ALLOW_LOOPBACK_HTTP` | Allow plain HTTP on loopback, for testing | `false` |
| `HOLYARRS_FORWARD_AUTH_ENABLED` | Turn on trusted proxy sign-in | `false` |
| `HOLYARRS_FORWARD_AUTH_ISSUER` | Stable HTTPS name for this proxy. A new value counts as a new source | none |
| `HOLYARRS_FORWARD_AUTH_TRUSTED_PEERS` | Comma-separated proxy addresses or ranges. Required. An all-address range is refused | none |
| `HOLYARRS_FORWARD_AUTH_MEDIA_ID_HEADER` | Name of a proxy header carrying the person's Jellyfin user id, to keep one account per person. 32 hex characters, used only when joining is on. Empty ignores it | none |
| `HOLYARRS_FORWARD_AUTH_ALLOW_JOIN` | New proxy names join as members with [what new people start with](roles.md#choose-what-new-people-start-with), only asking unless changed | `false` |

The two `ALLOW_LOCAL_NETWORK` and `ALLOW_LOOPBACK_HTTP` settings also apply to single sign-on set up in Settings.

</details>

<details class="ha-more"><summary>How single sign-on works</summary>

- The provider must support authorization code sign-in with PKCE S256 and RS256 tokens, with every endpoint on the issuer's origin.
- Accounts match by the provider's own account id, never by email.
- A newcomer's username is the provider's name, then their username, then their email, and `oidc-user` only when none is sent.
- Groups are used only when a **Groups claim** is set; see Roles from groups.
- The client secret is stored encrypted and never shown again. Leave the field empty to keep it.

</details>

## Related

- [Users and roles](roles.md)
- [Sessions and passwords](sessions.md)
- [Kid accounts](kids.md)
- [URL base and reverse proxy](../run/url-base.md)
