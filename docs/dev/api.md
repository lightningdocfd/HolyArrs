---
title: The HolyArrs API
description: Make a scoped key and call the JSON API from a script, or run your own metadata server.
level: Setup
sidebar: { order: 7 }
---

Call the same JSON API the web app uses, under `/api/v1`, from your own scripts.

## Make your first call

1. Open **My account**, find **API keys**, make a key and pick what it may do: **Look only** when it only reads. Copy it now, because it is shown once. Everyone can make their own keys; a key never does more than its person may. The owner also sees everyone's keys, with each person's name, in **Settings > API Keys**. For a narrower scope, the owner or an admin can use an **Everything you may do** key to call `POST /api/v1/auth/keys` with `{"label": "monitor", "scopes": ["health_read"]}`, then revoke the first key.
2. Send it in the `X-Api-Key` header on every call. Never put it in the address.
3. Call the base address `http://your-server:6262/api/v1`. Under a URL base of `/holyarrs`, call `http://your-server:6262/holyarrs/api/v1`.

```sh
export HOLYARRS_KEY=...your key...
curl -H "X-Api-Key: $HOLYARRS_KEY" "http://your-server:6262/api/v1/health"
```

You should get JSON back. Errors are `{"error": "plain words"}` with an HTTP status. Secrets come back masked.

### Recheck Home

Keep the body and `ETag` from `GET /api/v1/home` for the same signed-in person and language. Send the tag in `If-None-Match` on the next read. A `304` has no body and lets you reuse the saved answer. A `200` supplies the current answer and its tag.

## Choices

### Pick a scope

| Scope | Allows |
|---|---|
| `health_read` | Only the health feed, for monitoring tools |
| `metrics_read` | Only `/metrics`, for Prometheus |
| `calendar_read` | Only the calendar feed, `/api/v1/calendar.ics`. A key with only this scope may be sent as `?key=` |
| `read` | The read routes, health feed included |
| `write` | Changes, except admin routes and controls |
| `admin` | People, invites, ask limits, API keys, passwords and two-factor, sign-in settings, the outgoing proxy, restore |
| `control` | Part switches, stages, linked apps, restart and shut down |
| `all` | `read`, `write` and `admin`. Not `control` |

Give a monitoring tool `health_read` and nothing else.

### Show download progress on a request

`GET /api/v1/asks` and `GET /api/v1/asks/{id}` add a `download` object to an approved ask while something is on the way for it. Callers with the Approve permission get it on every ask; anyone else gets it on their own asks.

| Field | Meaning |
|---|---|
| `phase` | The same words as the Downloads screen, such as `downloading`, `stalled`, `importing` or `needs_a_decision` |
| `downloads` | How many downloads are counted |
| `progress` | From 0 to 1, all of them together |
| `size`, `size_done`, `size_left` | Bytes. Left out while one size is not known |
| `eta` | Seconds. Left out when one download has no estimate |

It counts only the ask's own copy, seasons, episodes or albums. A season pack counts whole. `step` still says where the ask is when there is no `download`.

### Find a route

**Settings > API Keys** shows the base address, the scopes, example calls, and every route with its scope and permission. The OpenAPI file is at `/api/v1/openapi.json` when you are signed in. [API routes](api-routes.md) lists every route.

### Talk to HolyArrs as an older app

Seerr, Overseerr, Bazarr and similar apps do not use this API. They talk to HolyArrs as if it were Sonarr and Radarr, with keys of their own. See [Old-app API](../reference/old-app-api.md).

## If it does not work

**Symptom.** 401 on every call.
**Cause.** The key is wrong or deleted.
**Fix.** Make a new key.

**Symptom.** 403 on one route.
**Cause.** The key's scope does not cover that route.
**Fix.** Check the route's scope on **Settings > API Keys**.

**Symptom.** 404 on every call.
**Cause.** The URL base is missing.
**Fix.** Put it before `/api/v1`. See [URL base](../run/url-base.md).

## For experts

<details class="ha-more"><summary>Add a route</summary>

Routes live in each module's `routes.go`. Each one is registered with its method, path and permission, so every route has a permission check.

`openapi.json` comes from the routes. `TestOpenAPIGenerated` fails when they drift, so update it in the same change. A route-table snapshot also fails when a route is added, removed or moved without a snapshot update.

Once released, paths and field names stay. Add fields, never rename them. After a change, run `go run ./app/backend/tools/apidoc` to rewrite [API routes](api-routes.md).

</details>

<details class="ha-more"><summary>Metadata server calls</summary>

HolyArrs gets names, pictures and ids from the HolyArrs metadata server. Point an install at another server with `HOLYARRS_METADATA_URL`. The server code is not in this repo.

**Registration.** On its first lookup, an install calls `POST /v1/installations` with no body. The answer is `201` with `{"schema_version":1,"token":"hai_..."}`. The app stores the token encrypted and sends `Authorization: Bearer <token>` on every lookup. It registers once. After a `401` it does not register again, so a revoked install stays revoked. Over the hourly limit per address group, the answer is `429 registration_limit` with `Retry-After`.

| Lookup (all GET) | Route |
|---|---|
| Search | `/v1/search?provider=tmdb&kind=movie&q=Example&page=1` |
| Movie | `/v1/movies/tmdb/{id}` |
| Show | `/v1/shows/{tmdb or tvmaze}/{id}` |
| Season | `/v1/shows/tmdb/{id}/seasons/{n}` (season 0 is specials) |
| Music | `/v1/music/musicbrainz/{artist, release-group, release or recording}/{id}` |

Unknown or repeated parameters are refused. Ids from one provider are never used for another.

A good answer has `schema_version`, `source`, `source_id`, `fetched_at`, `expires_at`, `completeness`, `stale` and `data`. Treat HTML in summaries as plain text.

| Status | Means |
|---|---|
| 400 | Bad query, do not retry |
| 401 | Bad or revoked token, do not retry |
| 404 | No such record |
| 429 | Too many calls, wait for `Retry-After` |
| 503 | Busy, wait and retry once |

</details>

<details class="ha-more"><summary>Hand a site cookie to an Indexer (browser add-on)</summary>

A browser add-on can give a private site's sign-in cookie to one Indexer, without holding a HolyArrs password or key. It works for IPTorrents and for any built-in site that signs in with a cookie, such as TorrentDay.

1. Someone with the Settings permission calls `POST /api/v1/sources/{id}/handoff`. The answer is `{"code":"…","expires_in":600}`. The code is 16 letters and digits, works once, and stops working after 10 minutes. A new code for the same Indexer replaces the old one. Codes do not survive a restart.
2. The add-on reads the site's cookie in the browser and calls `POST /api/v1/sources/handoff` with no sign-in: `{"code":"…","cookie":"uid=…; pass=…","agent":"<the browser's user agent>","site":"<the page address the cookie came from>"}`. Only `code` and `cookie` are required. Spaces and case in the code do not matter.
3. HolyArrs saves the cookie encrypted as the Indexer's key, saves the user agent, and tests the Indexer at once. The answer is the test result plus the Indexer's name: `{"name":"TorrentDay","ok":true,"text":"The Source answered.",…}`. The change is recorded under the person who made the code.

| Status | Means |
|---|---|
| 400 | No cookie, a cookie over 4096 characters, a user agent of several lines or over 500 characters, or `site` is not the Indexer's site. The code still works. |
| 403 | The code is wrong, used or out of time. Make a new one. |

</details>

## Related

- [API routes](api-routes.md)
- [Old-app API](../reference/old-app-api.md)
- [Environment variables](../reference/env-vars.md)
