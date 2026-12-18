# Dogear

Save recipes by sharing a link from TikTok, Instagram or Chrome on Android.

**Home network only.** Dogear has no login. Never expose it to the internet.

Dogear runs on its own port. It does not use Home Assistant's sidebar or
Ingress, and it does not depend on Home Assistant.

## Before you start

1. **DNS record.** In Cloudflare, add an **A** record for Dogear's name (for
   example `dogear.example.com`) pointing to this Home Assistant machine's
   home network address. Set *Proxy status* to **DNS only** (grey cloud).
   Give the machine a fixed address in your router.
2. **Cloudflare API token.** Cloudflare → *My Profile* → *API Tokens* →
   *Create Token* → *Create Custom Token*:
   - Permissions: **Zone · DNS · Edit** and **Zone · Zone · Read**
   - Zone Resources: **Include · Specific zone · your domain**

   Dogear uses it only to write a short-lived TXT record that proves to Let's
   Encrypt that you own the domain. Nothing needs to reach this machine from
   the internet.

## Configuration

| Option | Meaning |
|---|---|
| `domain` | Dogear's address, such as `dogear.example.com`. Required. |
| `builtin_https` | Get a trusted certificate automatically. Turn off only if your own reverse proxy handles HTTPS. |
| `cloudflare_api_token` | The token from above. Required with built-in HTTPS. Never logged. |
| `acme_email` | Optional contact address for Let's Encrypt. |
| `language` | Interface language: `en` or `pl`. |
| `timezone` | Optional. Defaults to Home Assistant's time zone. |

**Network:** the port Dogear is reached on. With **443** the address has no
port (`https://dogear.example.com`). Phones install the app for the exact
address including the port, so choose it before installing on phones.

## First start

Start the app and open the *Log* tab. Within about two minutes you should see
`certificate obtained`. If you see an error about Cloudflare, check the token
and the zone it is limited to.

## Install on Android

On each phone, open `https://<your domain>` in Chrome, then ⋮ → *Add to home
screen* → **Install**. If Android asks about access to devices on the local
network, allow it. Dogear then appears in the share menu of other apps.

## Data and backups

Everything Dogear stores is in the app's data folder, which Home Assistant
backups include. The app is stopped briefly during a backup so the database
is copied whole.
