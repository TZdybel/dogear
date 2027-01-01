# Dogear

Your household's cookbook. Share a link from TikTok, Instagram or Chrome and get
a recipe draft in English or Polish, or write recipes by hand. Rate them and find
them again.

This page is about Dogear as a Home Assistant app. How to use it is in the
[manual](https://github.com/TZdybel/dogear/blob/master/docs/manual.md).

**Home network only.** Dogear has no login. Don't make it reachable from the
internet. To use it away from home, see
[Tailscale](https://github.com/TZdybel/dogear/blob/master/docs/https.md#tailscale).
Who can reach it and how it is backed up is
[your responsibility](https://github.com/TZdybel/dogear#your-responsibility).

Dogear runs on its own port and does not depend on Home Assistant. Ingress only
serves the small page that leads from Home Assistant to Dogear's address.

## Start

Install the app and start it. **No option is required.** Without a domain, Dogear
runs in browser-only mode: **Open Web UI** opens it at Home Assistant's address and
the port under *Network*, such as `http://homeassistant.local:443`. For that, Home
Assistant itself has to be open at its home address.

If port 443 is taken, or if you want a port that looks more usual for `http`,
choose another one under *Network*, such as 8080.

Then tap the gear in Dogear, open *Settings* and choose the language, also for new
recipes, and the units. Two things are still missing, and both are optional:

- **Imports** need a Gemini API key.
- **Android phones** can install Dogear and share links to it only with HTTPS.

An **iPhone** shares links through a Shortcut, which should work without HTTPS too. See
[Dogear on an iPhone](https://github.com/TZdybel/dogear/blob/master/docs/iphone.md).

## Imports: a Gemini API key

Make a key in [Google AI Studio](https://aistudio.google.com/apikey), in its own
Google project **without billing**. The free tier is enough, and nothing can be
charged: when the free limit is reached, imports wait. Put the key into
`gemini_api_key`. Without a key, Dogear only saves links.

Dogear sends the text of posts, pages and pasted recipes to Google, whole videos
if they have to be watched or if you upload them, and photos of recipes that you import. It also sends names of
ingredients, to estimate calories and to scale recipes. On the free tier Google may
use all of it to improve its products. Don't upload anything private.

The steps, the limits and what the paid tier would cost are in
[the guide to Gemini](https://github.com/TZdybel/dogear/blob/master/docs/gemini.md).

## Android phones: HTTPS

Choose one way. The steps for each are in
[the guide to HTTPS](https://github.com/TZdybel/dogear/blob/master/docs/https.md).

| HTTPS from | Options |
|---|---|
| [DuckDNS](https://github.com/TZdybel/dogear/blob/master/docs/https.md#duckdns), free | `domain`, `duckdns_token` |
| [Cloudflare](https://github.com/TZdybel/dogear/blob/master/docs/https.md#cloudflare), with your own domain | `domain`, `cloudflare_api_token` |
| [Certificate files](https://github.com/TZdybel/dogear/blob/master/docs/https.md#your-own-certificate-files) in Home Assistant's `ssl` folder | `domain`, `certfile`, `keyfile` |
| [A reverse proxy](https://github.com/TZdybel/dogear/blob/master/docs/https.md#reverse-proxy) that you run already | `domain`, and `builtin_https` off |

Then restart the app and look at the *Log* tab. With DuckDNS or Cloudflare it should
say `certificate obtained` after a few minutes, and with your own files
`certificate loaded`.

**Open Web UI** now leads to `https://<your domain>`. You have to be in your home
network, also if Home Assistant works from elsewhere. On each Android phone, open
that address in Chrome, then ⋮ → *Add to home screen* → **Install**.

## Configuration

Home Assistant hides some empty options behind *Show unused optional configuration
options*.

| Option | Meaning |
|---|---|
| `domain` | Dogear's name, such as `dogear.example.com`. Leave it empty for browser-only mode. |
| `builtin_https` | Dogear does HTTPS itself. It counts only with a domain. Turn it off if your own reverse proxy does it. |
| `duckdns_token` | Gets a certificate through DuckDNS. Never logged. |
| `cloudflare_api_token` | Gets a certificate through Cloudflare. Never logged. |
| `certfile` | Your own certificate with its full chain: the name of a file in the `ssl` folder, such as `fullchain.pem`. |
| `keyfile` | Its private key, also in the `ssl` folder, such as `privkey.pem`. |
| `acme_email` | Optional contact address for Let's Encrypt. |
| `gemini_api_key` | The key for imports. Never logged or shown. |
| `ha_token` | Optional. A Home Assistant token for the shopping list. Never logged. |

Use only one of DuckDNS, Cloudflare and your own files. Two of them together are an
error, and Dogear doesn't start.

**In the app, not here:** language, units, shopping list and the Gemini model are on
Dogear's own *Settings* page. The time zone is Home Assistant's.

**Network:** the port Dogear is reached on. With **443** the address has no
port (`https://dogear.example.com`). Phones install the app for the exact
address including the port, so choose it before installing on phones.

## Shopping lists

Dogear can send a recipe's shopping list to a to-do list or a script in Home
Assistant. It has no access to Home Assistant until you give it a token:

1. In Home Assistant, open your profile, then *Security*, and create a
   *Long-lived access token*. Put it into `ha_token` and restart the app.
2. In Dogear, open *Settings* → *Shopping list* and enter the to-do list or script,
   such as `todo.shopping_list`. Leave the address empty, unless Home Assistant uses
   HTTPS or a port other than 8123.

A token can do everything its user can, and anyone in your home network can change
the script and the address in Dogear. More about that, and an example script, is in
[the manual](https://github.com/TZdybel/dogear/blob/master/docs/manual.md#shopping-lists).

## Data and backups

Everything Dogear stores is in the app's data folder, which Home Assistant
backups include: the database, the `pictures` folder and the `snapshots` folder.
Videos that are waiting to be watched are left out. The app is stopped briefly
during a backup so the database is copied whole. An import that is cut off by
that starts again.

**A backup contains secrets:** all keys from the configuration, and the private
key of a certificate that Dogear got by itself. Encrypt it if it leaves your home.

Dogear also copies its database once a day into `snapshots` and keeps seven. The
guide to [your data](https://github.com/TZdybel/dogear/blob/master/docs/data.md) tells how to go back to one
of them, and how to open a backup on another computer.

**Uninstalling the app deletes its data.** Make a backup first. The file of
*Settings* → *Download ZIP* can be loaded again as well, but it holds only recipes,
links and pictures, not the configuration or the settings.

Make a backup before every update. An older version cannot open data that a
newer one has changed.
