---
title: Reverse proxy on the internet
description: Open HolyArrs to family and friends through Caddy, Traefik, Nginx or Cloudflare Tunnel, and close the addresses they don't need.
level: Setup
sidebar: { order: 14 }
---

Let family and friends ask for titles over the internet, without Tailscale. You need a domain name and a reverse proxy, the web server in front of your apps.

Only want your own devices? Use [Remote access](remote-access.md) instead. It opens nothing to the internet.

:::caution
This puts your sign-in page on the internet, and with it every page of HolyArrs. The rules below close the addresses that other apps use. They do not hide **Settings**: an admin who signs in at the public address can still open it. To close that too, use [an address for requests only](#an-address-for-requests-only).
:::

## Before you open it

1. **Finish the first run at home.** Whoever opens a new HolyArrs first makes the owner account.
2. **Turn on two-factor sign-in for yourself**, under **My account**. Then turn on two-factor for admins under **Settings > Sign-in**. That switch covers admins, not the owner. An admin without two-factor can open only **My account** until they set it up.
3. **Use long passwords.** See [Set the shortest password](../users/sign-in.md#set-the-shortest-password).
4. **Tell HolyArrs the public name and the proxy's address**, as below, and restart it.
5. **Forward only port 443 on your router**, and port 80 if your proxy uses it for certificates. Never forward 6262, or the port of [an address for requests only](#an-address-for-requests-only). Cloudflare Tunnel needs no open port.

| Variable | What to put in | If it is missing or wrong |
| --- | --- | --- |
| `HOLYARRS_ALLOWED_HOSTS` | The public name, such as `requests.example.com` | Nobody can sign in at that name. |
| `HOLYARRS_TRUSTED_PROXIES` | The proxy's own address, as HolyArrs sees it | HolyArrs can't tell visitors apart, so a stranger who keeps guessing your name can make you wait too. Single sign-on fails. |

### Which address is the proxy's

- **Proxy and HolyArrs on the same machine, both without Docker:** `127.0.0.1`.
- **Both in Docker:** give the proxy a fixed address and use that one:

```yaml
services:
  holyarrs:
    environment:
      - HOLYARRS_ALLOWED_HOSTS=requests.example.com
      - HOLYARRS_TRUSTED_PROXIES=172.30.0.2
    networks: [proxy]
  caddy:
    networks:
      proxy:
        ipv4_address: 172.30.0.2

networks:
  proxy:
    ipam:
      config:
        - subnet: 172.30.0.0/24
          ip_range: 172.30.0.128/25 # keeps 172.30.0.2 free for the proxy
```

- **Not sure:** open HolyArrs once through the proxy. The log then names the address to add: `Set HOLYARRS_TRUSTED_PROXIES=...`.

:::caution
List the proxy's address only, not a whole network. HolyArrs believes what a trusted address says about who is visiting. In some Docker setups visitors arrive from an address in the proxy's own network, and with the whole network trusted they can pretend to be someone else.
:::

## What the samples close

| Closed address | Used by | Leave it open when |
| --- | --- | --- |
| `/api/v1/auth/owner-reset/` | **Forgot password?** for the owner | You want to reset the owner's password away from home. |
| `/sonarr/`, `/radarr/`, `/lidarr/` | Phone apps, Seerr and other apps that talk to HolyArrs as if it were an older app | You use such an app away from home. |
| `/mcp`, `/api/v1/mcp`, `/oauth/` | AI apps | A cloud AI app connects to your HolyArrs. |
| `/metrics` | Prometheus | Leave it closed. |

At home nothing changes: use `http://<server address>:6262` for those apps. To leave an address open, take it out of the sample.

`/ping`, `/healthz` and `/readyz` stay open. They show nothing private, and uptime monitors need them. See [Health probes](probes.md).

## An address for requests only

HolyArrs can listen on a second port for the people who only ask for titles. Send your public name to that port, and keep 6262 at home.

```yaml
services:
  holyarrs:
    environment:
      - HOLYARRS_REQUESTS_ADDR=:6263
    ports:
      - 6262:6262
      - 6263:6263
```

Then use `6263` instead of `6262` in the samples below. With the proxy in Docker on the same network, `6263` needs no line under `ports`.

On this address:

- Everyone counts as a member, you and your admins too, also for the weekly request limits. People sign in, join by invite, look around, ask for titles, follow them, see their own downloads and change their own account.
- **Settings**, people, managing downloads, and approving or turning down requests are only at `http://<server address>:6262`.
- First-run setup, **Forgot password?** for the owner, `/sonarr/`, `/radarr/`, `/lidarr/`, AI apps and `/metrics` answer `404`. The rules in the samples do no harm there, but you don't need them.
- [API keys](../users/sessions.md#your-own-api-keys): members make and revoke theirs here too. You, your admins and anyone with extra permissions manage theirs at 6262.
- Everyone signs in, also at home with [Skip sign-in on my local network](../users/sign-in.md#skip-sign-in-on-my-local-network) on.

**Invites** are made at 6262, so the link you copy starts with your home address. Change that part before you send it: `https://requests.example.com/invite/...`.

**Single sign-on** ends at the address in its callback. If that is your public name, admins need a HolyArrs password to sign in at 6262.

It is still a sign-in page on the internet, so the steps under [Before you open it](#before-you-open-it) stay the same. The address opens once HolyArrs has started. If the port is taken, the log says so and only 6262 works.

## Change in every sample

- `requests.example.com` is your own name.
- `127.0.0.1:6262` is right when the proxy runs on the same machine without Docker. With both in Docker on one network, use `holyarrs:6262`.
- The samples are for a name of its own. They don't close anything under a [URL base](url-base.md) such as `/holyarrs`, so leave the URL base empty here.
- Using [trusted proxy sign-in](../users/sign-in.md#for-experts)? Don't use these samples as they are: they don't remove a visitor's own `Remote-User` header.

:::caution
`Strict-Transport-Security` makes browsers refuse plain `http` for this name, on **every port**, for a year. `http://requests.example.com:6262` stops opening too. Add that line last, when `https` works, and use the server's IP address at home.
:::

## Caddy

Caddy gets the certificate and sends `http` visitors to `https` by itself.

```caddyfile
requests.example.com {
	header Strict-Transport-Security "max-age=31536000"

	@closed path /api/v1/auth/owner-reset/* /sonarr/* /radarr/* /lidarr/* /mcp /api/v1/mcp /oauth/* /metrics
	respond @closed 404

	reverse_proxy 127.0.0.1:6262
}
```

## Traefik

For Traefik 3, in a file provider. `websecure` and `letsencrypt` are the names of your own entry point and certificate resolver.

```yaml
http:
  routers:
    holyarrs-closed:
      rule: >-
        Host(`requests.example.com`) &&
        (PathPrefix(`/api/v1/auth/owner-reset/`) ||
         PathPrefix(`/sonarr/`) ||
         PathPrefix(`/radarr/`) ||
         PathPrefix(`/lidarr/`) ||
         Path(`/mcp`) ||
         Path(`/api/v1/mcp`) ||
         PathPrefix(`/oauth/`) ||
         Path(`/metrics`))
      entryPoints: [websecure]
      tls:
        certResolver: letsencrypt
      priority: 1000
      middlewares: [holyarrs-deny]
      service: noop@internal

    holyarrs:
      rule: Host(`requests.example.com`)
      entryPoints: [websecure]
      tls:
        certResolver: letsencrypt
      middlewares: [holyarrs-hsts]
      service: holyarrs

  middlewares:
    holyarrs-hsts:
      headers:
        stsSeconds: 31536000
    holyarrs-deny:
      ipAllowList:
        sourceRange: ["0.0.0.0/32"]

  services:
    holyarrs:
      loadBalancer:
        servers:
          - url: http://127.0.0.1:6262
```

`holyarrs-deny` lets no address in, so closed addresses answer `403`. The sample doesn't answer plain `http`: turn on the redirect to `https` on your own port 80 entry point.

## Nginx

```nginx
server {
    listen 80;
    server_name requests.example.com;
    return 301 https://requests.example.com$request_uri;
}

server {
    listen 443 ssl http2; # nginx 1.25.1 and newer print a harmless warning here
    server_name requests.example.com;

    ssl_certificate     /etc/letsencrypt/live/requests.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/requests.example.com/privkey.pem;

    add_header Strict-Transport-Security "max-age=31536000" always;

    location ^~ /api/v1/auth/owner-reset/ { return 404; }
    location ^~ /sonarr/                  { return 404; }
    location ^~ /radarr/                  { return 404; }
    location ^~ /lidarr/                  { return 404; }
    location =  /mcp                      { return 404; }
    location =  /api/v1/mcp               { return 404; }
    location ^~ /oauth/                   { return 404; }
    location =  /metrics                  { return 404; }

    location / {
        proxy_pass http://127.0.0.1:6262;
        proxy_http_version 1.1;
        proxy_set_header Connection        "";
        # Your public name, never the name a visitor typed.
        proxy_set_header Host              $server_name;
        proxy_set_header X-Real-IP         $remote_addr;
        proxy_set_header X-Forwarded-For   $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_buffering off;
        proxy_read_timeout 1h;
        client_max_body_size 100m;
    }
}
```

## Cloudflare Tunnel

For a tunnel you run with a config file. Put your own tunnel id in both places.

```yaml
tunnel: <tunnel id>
credentials-file: /etc/cloudflared/<tunnel id>.json

ingress:
  - hostname: requests.example.com
    path: ^/(api/v1/auth/owner-reset/|sonarr/|radarr/|lidarr/|mcp$|api/v1/mcp$|oauth/|metrics$)
    service: http_status:404
  - hostname: requests.example.com
    service: http://127.0.0.1:6262
  - service: http_status:404
```

- `HOLYARRS_TRUSTED_PROXIES` is the address of `cloudflared`, not Cloudflare's own ranges.
- In Cloudflare, **Always Use HTTPS** and **HTTP Strict Transport Security (HSTS)** are under **SSL/TLS > Edge Certificates**. Both count for every name in your domain, not only this one, so check that your other names work with `https` first, and leave **Apply HSTS policy to subdomains** off.
- For a tunnel you manage in the Cloudflare dashboard, close the same addresses with a WAF custom rule set to **Block**.

## Check it

From outside your home, for example on mobile data:

```sh
curl -i https://requests.example.com/ping
curl -i https://requests.example.com/api/v1/auth/owner-reset/check
curl -i https://requests.example.com/sonarr/api/v3/system/status
curl -i https://requests.example.com/mcp
```

The first answers `200`. The other three answer `404`, or `403` with Traefik or a Cloudflare rule. A `401` means the address is still open.

Then sign in at `https://requests.example.com`. With [an address for requests only](#an-address-for-requests-only), open **Account** there as yourself: your role says **Member** and there is no **Settings** in the menu. If you still see it, the proxy points at 6262.

## If it does not work

| Symptom | Cause | Fix |
| --- | --- | --- |
| Sign-in says the host name is not allowed | The public name is not listed | Set `HOLYARRS_ALLOWED_HOSTS` and restart. |
| You have to wait although you typed nothing wrong | The proxy is not trusted | Look in the log for the address to put in `HOLYARRS_TRUSTED_PROXIES`. |
| A phone app or AI app stopped working | Its address is closed | Take it out of the sample, or use the home address. |
| Restoring a big backup fails | The proxy limits the size or time of an upload: 100 MB in the Nginx sample and on Cloudflare's free plan, 60 seconds on Traefik | Restore at the home address. |
| `http://<name>:6262` no longer opens at home | `Strict-Transport-Security` covers every port of that name | Use the server's IP address. |

[Skip sign-in on my local network](../users/sign-in.md#skip-sign-in-on-my-local-network) never applies at a public name. People there always sign in.

## Related

- [Reverse proxy and URL base](url-base.md)
- [Sign-in and passwords](../users/sign-in.md)
- [Remote access](remote-access.md)
- [Environment variables](../reference/env-vars.md)
