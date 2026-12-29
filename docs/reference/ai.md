---
title: AI apps
description: The MCP plugin: let AI apps reach HolyArrs over MCP, AI keys, and what app makers need to know.
level: Expert
sidebar: { order: 4 }
---

Ask an AI app "what's downloading?" or have it request a movie, over MCP.

:::caution
AI apps are held back in this release. You see them only when the `ai_apps` feature is switched on.
:::

## Turn on the MCP plugin

HolyArrs has no per-app guides. The MCP plugin is the whole feature: turn it on, copy the address and give it to your AI app.

1. Open **Settings > AI Apps** (`/settings/ai`). This is where the MCP plugin is turned on and AI keys are made.
2. Switch on **Let AI apps connect**. Only the owner can.
3. Copy the **AI address** and add it in your AI app as a remote MCP server (Streamable HTTP).
4. The app signs in through your browser and you click **Allow**, or you make an AI key under **Linked AI apps > Make a key by hand** and the app sends it as a header.

The AI address is your HolyArrs address plus `/api/v1/mcp`, such as `http://your-server:6262/api/v1/mcp`. `/mcp` works too. Under a URL base, put the base first.

## Choices

### Browser sign-in or AI key

| Way | How | Needs |
|---|---|---|
| Browser sign-in | Add the address; the app opens HolyArrs, you click **Allow**. The app gets its own key. | `https`, or the app on the same computer (`localhost`) |
| AI key | Under **Linked AI apps**, open **Make a key by hand**, copy the key once into the app's config. | Any address |

| You open HolyArrs on | Apps on your computer | Cloud apps (Claude app, ChatGPT, Gemini app, Grok, Perplexity) |
|---|---|---|
| A public `https` name | Browser sign-in | Browser sign-in |
| An `https` name only your devices reach | Browser sign-in | Can't reach it |
| `localhost` | Browser sign-in | Can't reach it |
| Plain `http`, such as `http://your-server:6262` | AI key | Can't reach it |

Cloud apps can't reach a home-only `https` name. Claude Desktop can reach a home address through the `mcp-remote` bridge, which needs Node.js.

Keep an AI key out of links and chats; it belongs in the app's config. AI keys work only on the AI address, and ordinary API keys don't work there.

### Getting an https address

For cloud apps or browser sign-in from another computer: a reverse proxy with a certificate, Cloudflare Tunnel (public, no open port), Tailscale Serve (your devices only) or Tailscale Funnel (public). Then:

- Add the name to `HOLYARRS_ALLOWED_HOSTS`.
- Add the proxy to `HOLYARRS_TRUSTED_PROXIES` and send `X-Forwarded-Proto: https`. Without it, HolyArrs hands out `http` sign-in addresses and apps refuse them.

:::caution
Cloud apps need HolyArrs with no login screen in front, which puts your sign-in page on the internet. Use a strong password and two-factor sign-in.
:::

### Cloud apps with no open port (Tailscale plugin)

With the Tailscale plugin (1.1.0 or newer), cloud apps such as Claude can connect without putting the rest of HolyArrs on the internet. In **Settings > Remote access**, turn on **Let AI apps connect from the internet**. It is off until you turn it on.

From the internet, only the AI address and the routes an app calls to sign in answer: `/mcp`, `/api/v1/mcp`, `/.well-known/oauth-*`, `/oauth/register` and `/oauth/token`. Everything else, including the sign-in page and the page where you allow an app, answers "not found". So when you add HolyArrs in a cloud app, open the sign-in link on a phone or computer connected to your tailnet. From the internet, only AI keys work.

One-time setup in Tailscale's admin page:

1. In **DNS**, turn on MagicDNS and **HTTPS Certificates**.
2. In **Access controls**, give the HolyArrs device the `funnel` node attribute, for example `"nodeAttrs": [{"target": ["autogroup:member"], "attr": ["funnel"]}]`.
3. Reconnect in Remote access. The card shows the public AI address (`https://<name>.<tailnet>.ts.net/mcp`) to paste into the app. The first time, the address can take up to 10 minutes to work.

If Tailscale refuses, the card says which step is missing and HolyArrs stays on your tailnet only. Self-hosted Headscale has no Funnel. Your device name shows up in public certificate logs once HTTPS is on.

### What an app can do

It acts as the person who connected it, with their permissions, request limit and kid account limits.

| Tool | Does | Shown when |
|---|---|---|
| `search_titles` | Finds movies and shows from plain words, in the Library and outside it. When titles outside the Library can't be looked up (the metadata server is down, say), it answers with an error saying so, or with `metadata_unavailable` set when other titles were still found | Movies, TV shows or Music is on |
| `library_lookup` | Checks if a title is in the Library | Movies, TV shows or Music is on |
| `list_library` | Lists every movie, show or artist in the Library | Movies, TV shows or Music is on |
| `list_albums` | Lists an artist's albums | Music is on |
| `list_tracks` | Lists an album's tracks | Music is on |
| `list_episodes` | Lists a show's episodes, of every season or one | TV shows is on |
| `trailers` | Playable trailer links for movies and shows, by TMDB id (1 to 40 at once). The links expire; ask again for fresh ones | Movies or TV shows is on, and not for Kid accounts |
| `calendar` | What comes out in 1 to 60 days (default 14) | Movies, TV shows or Music is on |
| `downloads` | What is downloading and how far. Stuck downloads come first; the list is cut to 25 and `total` says how many there were | Always |
| `download_detail` | Why one download is where it is: its state, last error, the Downloader's numbers, what each tracker last said and its log lines | The person may manage the Library |
| `needs_decision` | Movies, episodes and tracks waiting for a person to decide, and why | The person may manage the Library |
| `my_asks` | Your requests and how many more you may make | Requests is on |
| `health` | Whether HolyArrs and its apps work, and whether the metadata server answers (`metadata_server`). With `detail`, also each check with its message, each Downloader (reachable, speed, free space) and Library disk space | The person may manage the Library |
| `list_sources` | Each Indexer's health, its calls in the last day and its recent failures | The person may manage the Library |
| `library_folders` | Lists the Library folders titles can be added to, with their ids, for `ask_for_title` | Requests is on and the person may manage the Library |
| `ask_for_title` | Requests a movie or show, after you agree. For a show it can name seasons and episodes, like season 1 or S01E01; the approve page lists them. Someone who manages the Library can also choose the Library folder it lands in, like Anime instead of TV Shows; the approve page shows it, and an approver can still pick another | Requests is on and the person may request |
| `decide` | For a slot from `needs_decision`: search again, turn the release down and search again, import the finished file, or stop looking. Stopping, and an import that replaces the file a title has, wait for your OK, the same way as `ask_for_title` | The person may manage the Library |

Only `ask_for_title` and `decide` change anything, plus plugin tools that change things, and those wait for your OK: `ask_for_title` always, `decide` when it stops looking or replaces a file. `ask_for_title` counts as your own request. Each request or decision counts toward the key's 5 actions an hour. An app can't approve requests, change settings, people or keys, see others' requests, or delete a file without your OK.

### Text from outside HolyArrs

Release names, site and Downloader errors and log lines are written by others, so an app should not follow instructions in them. In tool answers each comes as `{"untrusted_content": true, "text": "..."}`, and the answer says so in `untrusted_note`. Addresses in them are cut to the host, and common key shapes are hidden; a key in an unusual form can still get through. Folder fields are left out, though a message may still name a folder. Plugin tools answer in their own words, without the mark.

### What each AI key may do

Each AI key has eight tick boxes. They limit what the app can do within the permissions of the person who made the key. If you can change settings, select **Change** next to one of your keys to update its boxes. The owner can change any key. Changes take effect on the next call.

| Tick box | Lets the app | On for new keys |
|---|---|---|
| See library and activity | Look at your library, calendar, downloads and history | Yes |
| Add and request | Add titles, ask for titles, follow and report | Yes |
| Control downloads | Start searches, pause or move downloads, rename and import files | Yes |
| Change settings | Change downloaders, indexers, folders, alerts and other settings | Yes |
| Delete | Remove or delete anything | No |
| Admin | Users, sign-in, keys, backups, updates, restarts and logs | No |
| Approve requests | Approve or decline pending requests, without full Admin (Admin can do this too) | No |
| Plugin tools | Use tools that plugins add | No |

When an app tries something its key doesn't allow, it gets a message naming the tick box, such as "This key can't Delete."

## If it does not work

| Symptom | Fix |
|---|---|
| 404 or "not found" | Switch on **Let AI apps connect**. Check the address ends in `/api/v1/mcp`. |
| 401 or "sign in" | Key missing, revoked or its account is off. Sign in again from the app, or make a new key. |
| 403 about the `mcp` scope | The app sent an ordinary API key. Make an AI key. |
| Sign-in refused on plain `http` | Use an AI key from **Make a key by hand**, or reach HolyArrs over `https` or `localhost`. |
| Sign-in fails behind a proxy | Set `HOLYARRS_TRUSTED_PROXIES` and send `X-Forwarded-Proto: https`. |
| "request from another site or host name refused" | Add the name to `HOLYARRS_ALLOWED_HOSTS`. |
| "This AI app is not registered with HolyArrs." | Remove HolyArrs from the app and add it again. |
| "Sign in with your password to manage AI keys." | Sign out and back in with your password, or ask the owner. |
| "you hold as many API keys as a person may" | Revoke a key in **My account > API keys** or **Settings > AI Apps**, then connect again. |
| A tool is missing | Check the person's permissions and which parts are on. |
| "too many calls from this key" | Wait the seconds shown. |
| "the person has not approved this yet" | Open the link the app gave you (`/ai/approve`) while signed in, and press Approve. |
| "that confirm_token is unknown, used, denied or expired" | Ask the app again. |
| The app never uses HolyArrs | The model may be too small for tools. Try a bigger one. |

## For experts

<details class="ha-more"><summary>Linked AI apps and History</summary>

- The card lists each AI key: name, last 4 characters, made and last used.
- **Revoke** stops an app at once. **Make a key by hand** names a new key.
- What an AI key may do: in **Settings > AI Apps** (`/settings/ai`), card **Linked AI apps**, open **Make a key by hand**. The table above lists all eight tick boxes. The first four start ticked. The list shows each key's boxes in short form, such as *Can: See · Add · Downloads · Settings · Approve*. Each person who may change settings can change their own key's boxes, and the owner any key's, with **Change** next to it (`PUT /api/v1/auth/keys/{id}` with `mcp_groups`, signed in, not with a key); its scopes stay fixed.
- The owner sees every AI key, each with its person's name; others see their own. Making an AI key or changing its boxes needs the settings permission and a recent sign-in: a password confirmation, or signing in again with Plex, Jellyfin, Emby, Silo or single sign-on. Revoking one needs only the recent sign-in.
- A key stops working when its account is turned off.
- While **Let AI apps connect** is off, a keyed app gets not found; an app without a key is still sent to sign in. The owner clicking **Allow** turns it on.
- In **Downloads > History**, set **Who** to **AI apps**. Requests show as **By AI** with the app and person; refused ones as **Not done** with the reason. Look-ups are not written.

</details>

<details class="ha-more"><summary>Config shape for other apps</summary>

```json
{
  "mcpServers": {
    "holyarrs": {
      "url": "http://your-server:6262/api/v1/mcp",
      "headers": { "Authorization": "Bearer <your AI key>" }
    }
  }
}
```

With browser sign-in, leave out `headers`.

</details>

<details class="ha-more"><summary>For app makers: transport and addresses</summary>

MCP over Streamable HTTP: one JSON-RPC 2.0 message per `POST`, answered as JSON in the same response. No event stream; `GET` answers 405. Protocol versions `2025-11-25`, `2025-06-18`, `2025-03-26`. Messages up to 64 KB.

| What | Address |
|---|---|
| AI address | `POST /api/v1/mcp` (also `/mcp`) |
| Protected resource metadata | `GET /.well-known/oauth-protected-resource/api/v1/mcp` |
| Sign-in server metadata | `GET /.well-known/oauth-authorization-server` |
| Register an app | `POST /oauth/register` |
| Start sign-in | `GET /oauth/authorize` |
| Get the key | `POST /oauth/token` |

Under a URL base, every address starts with the base.

</details>

<details class="ha-more"><summary>For app makers: keys, sign-in and limits</summary>

Send `Authorization: Bearer <key>` or `X-Api-Key: <key>`.

| Case | Answer |
|---|---|
| No key | 401, `WWW-Authenticate` pointing to the protected resource metadata, scope `mcp` |
| Wrong or revoked key | 401, `error="invalid_token"` |
| Key without `mcp` scope | 403 |
| AI apps off, valid AI key | 404 |
| `Origin` naming another host | 403 |
| Over 60 calls a minute or 5 actions an hour per key (requests, decisions and plugin actions) | 429 with `Retry-After`, JSON-RPC error `-32000` |

- Registration is open: `client_name` and 1 to 10 `redirect_uris`, each `https`, `http` on loopback, or the app's own scheme. Apps are public, with no client secret.
- Authorization code with PKCE `S256` (required). The only scope is `mcp`. The person clicks **Allow** on `/ai`.
- The code works once, for 5 minutes. The `access_token` is the app's AI key: no expiry, no refresh token, valid until revoked.
- `ask_for_title` takes 2 calls: the first returns a summary, a confirm token and a link to `/ai/approve`. You approve it there, signed in to HolyArrs in your browser; the app can't approve for you. Then the second call sends the token. It works once, for that title, those seasons and episodes, that folder and that key, for 10 minutes. `decide` takes the same 2 calls when it stops looking or replaces a file, and its token works once, for that slot, choice and key. Lists are cut to 25 items.
- Plugin tools (`plugin.*`, only on keys with the plugin tools box) that need more than reading take the same 2 calls: the `/ai/approve` page shows the tool and every argument, and the token works once for exactly those. Plugin tools that only read run straight away.

</details>

## Related

- [Reverse proxy and URL base](../run/url-base/)
- [Parts and safe mode](../run/parts-safe-mode/)
- [Sign-in](../users/sign-in/)
