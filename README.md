# Dogear

[![CI](https://github.com/TZdybel/dogear/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/TZdybel/dogear/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/TZdybel/dogear)](https://github.com/TZdybel/dogear/releases/latest)
[![Licence](https://img.shields.io/github/license/TZdybel/dogear)](LICENSE)

A small, self-hosted cookbook for one household. Tap **Share** in TikTok,
Instagram or Chrome on an Android phone, pick Dogear, and get a recipe draft to
check and save. It is in English or Polish, as you choose, whatever the language of
the post. Write recipes by hand, rate them after the meal, and find them again.

It is one container with one data folder, for `amd64` and `arm64`: an ordinary PC,
a small server or a Raspberry Pi. It also runs as a Home Assistant app.

<p>
  <img src="docs/images/cookbook.jpg" width="32%" alt="The cookbook: round plates with photos, categories and ratings">
  <img src="docs/images/recipe.jpg" width="32%" alt="A recipe page with its photo, rating, ingredients and steps">
  <img src="docs/images/draft.jpg" width="32%" alt="An imported draft with marks on amounts that need a check">
</p>

## ⚠️ Home network only

Dogear has **no login**. Anyone who can reach it can read, change and delete
everything, so run it only in your home network. Don't forward a port to it, and
don't make it reachable from the internet. A reverse proxy inside your home network
is fine.

To use it away from home, take [Tailscale](docs/https.md#tailscale), or another tool
that asks for a login before anything reaches Dogear. Setting that up safely is your
own responsibility. What Dogear does and doesn't protect against is in
[SECURITY.md](SECURITY.md).

## Try it

You need a computer that is always on, with [Docker](https://docs.docker.com/get-started/get-docker/).

1. Make a folder named `dogear` and put [compose.yaml](compose.yaml) into it. Download
   it, or copy this short form:

   ```yaml
   services:
     dogear:
       image: ghcr.io/tzdybel/dogear:latest
       restart: unless-stopped
       ports:
         - "8080:8443"
       volumes:
         - dogear-data:/data
       environment:
         TZ: Europe/Warsaw # your time zone
         DOGEAR_GEMINI_API_KEY: ""

   volumes:
     dogear-data:
   ```

2. In that folder, run:

   ```sh
   docker compose up -d
   ```

3. On the same computer, open `http://localhost:8080`. On other devices, use the
   computer's address in your network, such as `http://192.168.1.10:8080`. You find
   it in the computer's network settings or in your router's list of devices.
4. Open *Settings* (the gear) and choose the language. New recipes are in it too.
   English starts with ounces and °F, Polish with grams and °C. *Units* on the same
   page changes that.

To turn links into recipes, Dogear needs a **Gemini API key**. The free tier is
enough: [make a key](docs/gemini.md#get-a-key) in a Google project without billing,
put it between the quotes and run `docker compose up -d` again. Without a key, links
are only saved. Texts and videos of what you import
[go to Google](docs/gemini.md#what-is-sent-to-google).

This is **browser-only mode**. You can use the whole cookbook in a browser, but
phones can't install Dogear or share links to it yet. For that it needs HTTPS.

## Install it on phones

Android installs web apps only over HTTPS with a **trusted** certificate. Choose the
way that fits you. None of them opens your network to the internet, and your recipes
stay when you change from browser-only mode.

| HTTPS from | What you need |
|---|---|
| [DuckDNS](docs/https.md#duckdns) | A free DuckDNS account |
| [Cloudflare](docs/https.md#cloudflare) | A domain with its DNS at Cloudflare |
| [Your own certificate files](docs/https.md#your-own-certificate-files) | A name, and a trusted certificate from any tool |
| [A reverse proxy](docs/https.md#reverse-proxy) | nginx, Caddy, Traefik or similar, with a trusted certificate |
| [Tailscale](docs/https.md#tailscale) | A Tailscale account, and its app on each phone |

Then open the address in Chrome on each phone → ⋮ → *Add to home screen* →
*Install*. The phones need Android with Chrome and Google Play services. The whole
guide is in [docs/https.md](docs/https.md).

Phones install Dogear for one exact address (host name and port). Choose it before
installing; changing it later means reinstalling on every phone.

## Run it as a Home Assistant app

1. [![Show Dogear in Home Assistant](https://my.home-assistant.io/badges/supervisor_app.svg)](https://my.home-assistant.io/redirect/supervisor_app/?app=56fa3cb5_dogear&repository_url=https%3A%2F%2Fgithub.com%2FTZdybel%2Fdogear)
   opens Dogear in your Home Assistant, after asking to add this repository. Or
   add it yourself: *Settings* → *Apps* → *App store* → ⋮ → *Repositories* →
   `https://github.com/TZdybel/dogear`.
2. Install **Dogear** and start it. It works without any settings, in browser-only
   mode.
3. For imports and HTTPS, fill in the *Configuration* tab. See
   [dogear/DOCS.md](dogear/DOCS.md).

## Guides

- [Using Dogear](docs/manual.md): everyday use, shopping lists, failed imports
- [HTTPS](docs/https.md): installing Dogear on phones
- [Gemini](docs/gemini.md): the key, limits, costs and what is sent to Google
- [Home Assistant app](dogear/DOCS.md)
- [How to add a language](docs/languages.md)
- [Security](SECURITY.md)

## How it works

- One Go binary with an embedded web interface (HTML templates, htmx, plain
  CSS) and a SQLite database. Everything it stores is in one data folder:
  `dogear.db` and `pictures/`.
- Shared links are imported in the background, one at a time.
  [yt-dlp](https://github.com/yt-dlp/yt-dlp) reads TikTok and Instagram
  descriptions, and Google's Gemini finds the recipe in the text.
- If the description is not the whole recipe, Dogear downloads the video and
  Gemini watches it: speech, captions and the cooking itself. The video is
  deleted right afterwards, here and at Google.
- If a platform doesn't let Dogear in, you can upload the saved video (up to
  200 MB) or paste the text. The link is kept.
- Every amount the AI claims to have read is looked up in the original text.
  What is not there is **marked as a guess** until a person confirms or
  changes it. Amounts from a video can't be looked up, and the AI can mishear.
  They are marked as well, with the words that were said. Amounts from the text
  always win.
- New recipes are in the language of the interface. A recipe that is saved keeps its
  own.
- One setting shows all recipes in metric or in imperial units. Dogear converts them
  itself, with its own tables, and not the AI. Cups and the Polish szklanka become a
  weight, or a volume for liquids and for foods whose weight isn't known. The recipe's
  own measure stays in brackets: "240 g flour (2 cups)" or "8½ oz flour (2 cups)". Only
  if an imported recipe has a US cup of a food that the tables lack, Dogear takes the
  AI's weight and marks it as a guess.
- A draft is not in the cookbook until someone saves it.
- Ingredients are typed as one line and stored as amount, unit and name, next
  to the original wording.
- The recipe page estimates calories, protein, fat and carbohydrates. Dogear does
  the sums itself, with a table of about 290 foods from
  [USDA FoodData Central](https://fdc.nal.usda.gov/). Gemini is asked once about
  each food that the table lacks, and its answer is checked and remembered. The
  page says what is not counted and whether amounts are guessed. The units make no
  difference to it.
- The recipe page scales the amounts to another number of servings, or ×½ to ×3
  when the recipe doesn't give one. Amounts are rounded to what can be measured.
  Amounts inside the steps stay as written. Names of what is counted change with
  the number ("1 egg", "2 eggs", in Polish "3 jajka", "6 jajek"): Gemini is asked
  once for the forms of each name, and its answer is checked and remembered. Until
  then such a line reads "egg: 2".
- *Add to shopping list* on a recipe page lists its ingredients at the same
  scale and in the same units, with water, salt, pepper and what is "to taste"
  unticked. Lines of the same thing are added together. Share the ticked lines to
  any app, or send them to a Home Assistant script or to-do list.
- Uploaded pictures are shrunk and saved without location data.
- It is an installable web app with a
  [share target](https://developer.mozilla.org/en-US/docs/Web/Manifest/share_target),
  so Chrome on Android lists it in the share menu once installed.
- For HTTPS, Dogear can get a certificate itself from Let's Encrypt, through
  DuckDNS or Cloudflare: it briefly writes a TXT record there, so your server never
  has to be reachable from the internet.

## Your data

Everything is in the data folder (`/data` in the container):

| | |
|---|---|
| `dogear.db` | The database: recipes, links, drafts, and what is set in the app |
| `pictures/` | Cover pictures |
| `snapshots/` | A copy of the database from each of the last 7 days, and `before-update.db` from before the last update that changed the database |
| `videos/` | Videos while an import needs them, otherwise empty |
| `certmagic/` | The certificate **with its private key**, if Dogear gets it by itself |
| `options.json` | In Home Assistant: the app's configuration **with all keys** |

On Windows, use the current PowerShell 7 or a Linux shell (WSL) for the commands
below. The older Windows PowerShell doesn't know `&&`.

- **Backup:** stop Dogear and copy the folder, or let Home Assistant do it. Treat
  the copy as a secret, because of the last two rows. The daily copies are on the
  same disk: they help after a mistake, not after a broken disk. With the
  `compose.yaml` from above, this makes a copy in a new folder `backup`. If that
  folder exists already, nothing is copied, so that old and new files never mix.
  Rename the old one first:

  ```sh
  docker compose stop
  mkdir backup && docker compose cp dogear:/data/. ./backup
  docker compose start
  ```

- **Update:** make a backup, then run `docker compose pull` and
  `docker compose up -d`.
- **Move to another machine, or restore a backup:** put the data folder there
  and start the same image, or a newer one. A newer version can open older data,
  but not the other way round. With the folder `backup` next to `compose.yaml`,
  these commands work on a new machine and on the same one. **They replace the
  database that is there.** If there is no `backup`, or no `dogear.db` in it, your
  data stays as it is:

  ```sh
  docker compose create
  docker compose stop
  docker compose run --rm --entrypoint sh dogear -c 'rm -rf /data/restore'
  docker compose cp ./backup/. dogear:/data/restore && docker compose run --rm --entrypoint sh dogear -c 'cd /data && test -f restore/dogear.db || { rm -rf restore; echo "There is no dogear.db in this folder. Nothing was changed."; exit 1; }; rm -f dogear.db dogear.db-wal dogear.db-shm && mv restore/dogear.db* . && cp -r restore/. . && rm -rf restore'
  docker compose start
  ```

  Newer daily copies stay in `snapshots/`. Dogear deletes pictures that no recipe
  uses after a day.

- **Go back to a daily copy:** stop Dogear, delete `dogear.db`, `dogear.db-wal`
  and `dogear.db-shm`, copy the file you want from `snapshots/` to `dogear.db`,
  and start Dogear. Pictures are not in these copies. One that was deleted in the
  meantime stays gone. With `compose.yaml`, the second command lists the copies, and
  the third one takes the one that you name:

  ```sh
  docker compose stop
  docker compose run --rm --entrypoint sh dogear -c 'ls /data/snapshots'
  docker compose run --rm --entrypoint sh dogear -c 'cd /data && cp snapshots/dogear-2026-12-22.db new.db && rm -f dogear.db dogear.db-wal dogear.db-shm && mv new.db dogear.db'
  docker compose start
  ```

- **Export:** *Settings* → *Download ZIP* gives everything in a form that other
  programs can read: `dogear.json` and the pictures. It holds no keys or
  settings.
- **Load a copy:** *Settings* → *Load a ZIP* reads such a file back in, also into
  a new or another Dogear. It only adds what is missing: nothing is changed,
  deleted or added twice, not even what is in the trash. Links that were in the
  queue wait for a tap. A backup of the data folder is still the better way back,
  because it has the certificate and what is set in the app too.

### Restore a Home Assistant backup on a computer with Docker

1. Download the backup in Home Assistant and unpack it **outside of any synced or
   shared folder**: `tar -xf backup.tar`. An encrypted backup needs its key first;
   Home Assistant can download it decrypted.
2. Inside is one archive per app. Unpack the one whose name ends in `_dogear`:
   `mkdir restored && tar -xzf ./*_dogear.tar.gz -C restored`. The data folder is
   `restored/data`.
3. Start Dogear with it. Without other settings it opens in browser-only mode:

   ```sh
   docker run --rm -p 127.0.0.1:8080:8443 -v "$PWD/restored/data:/data" \
     ghcr.io/tzdybel/dogear:latest
   ```

4. Open `http://localhost:8080`. Delete the unpacked files when you are done: they
   hold your keys.

## Settings

Most things are set in the app, under *Settings* (the gear): language, units, shopping
list and Gemini model. A change there counts at once for everyone at home.
Outside the app is only what Dogear needs to start, and the keys.

### Set outside the app

These are environment variables. `DOGEAR_OPTIONS_FILE` may name a JSON file with the
keys in the second column (Home Assistant uses `/data/options.json`); environment
variables win over the file.

| Variable | Options file key | Default | Meaning |
|---|---|---|---|
| `DOGEAR_DOMAIN` | `domain` | | Host name Dogear is opened at, for the certificate and as the only accepted `Host`. Without it, Dogear runs in browser-only mode. |
| `DOGEAR_TLS` | `builtin_https` | `true` with a domain | Built-in HTTPS. Set `false` behind a reverse proxy. |
| `DOGEAR_DUCKDNS_TOKEN` | `duckdns_token` | | Gets a certificate through DuckDNS. |
| `DOGEAR_CLOUDFLARE_API_TOKEN` | `cloudflare_api_token` | | Gets a certificate through Cloudflare. |
| `DOGEAR_TLS_CERT_FILE` | `certfile` | | Your own certificate with its full chain. |
| `DOGEAR_TLS_KEY_FILE` | `keyfile` | | Its private key. |
| `DOGEAR_ACME_EMAIL` | `acme_email` | | Optional Let's Encrypt contact address. |
| `DOGEAR_GEMINI_API_KEY` | `gemini_api_key` | | Key for the AI that reads recipes. Without it, links are only saved. |
| `DOGEAR_HA_TOKEN` | `ha_token` | | A long-lived access token that you made in Home Assistant, for [shopping lists](docs/manual.md#shopping-lists). Without it, Dogear has no access to Home Assistant. |
| `TZ` | | UTC | Time zone, such as `Europe/Warsaw`. A container doesn't know the one of the computer. Home Assistant sets it by itself. |
| `DOGEAR_LISTEN` | | `:8443` | Listen address inside the container. |
| `DOGEAR_DATA_DIR` | | `/data` | The one folder where Dogear stores everything. |

- Built-in HTTPS needs a domain and **one** source for the certificate: DuckDNS,
  Cloudflare or your own files.
- In the options file, `certfile` and `keyfile` are names inside Home Assistant's
  `ssl` folder. The variables take whole paths.
- **Keys from files:** for the two DNS tokens, `DOGEAR_GEMINI_API_KEY` and
  `DOGEAR_HA_TOKEN`, add `_FILE` to the name of the variable and name a file that
  holds the key. Mount the folder with such files inside `/private`, which yt-dlp
  can't read. Dogear refuses to start if yt-dlp could read one of them:

  ```yaml
      volumes:
        - dogear-data:/data
        - ./keys:/private/keys:ro
      environment:
        DOGEAR_GEMINI_API_KEY_FILE: /private/keys/gemini
  ```

- Keys are never logged.
- After a change in `compose.yaml`, run `docker compose up -d`. A restart doesn't
  read that file again. If you changed only what is in a key file, run
  `docker compose restart`.

### Starting values for the app

These variables only give a setting its first value. Dogear stores it at the next
start, and from then on the *Settings* page counts. The log says when a variable is
ignored. You don't need them.

| Variable | Default | Meaning |
|---|---|---|
| `DOGEAR_LANGUAGE` | `en` | Language of the interface and of new recipes: `en` or `pl`. |
| `DOGEAR_GEMINI_MODEL` | `gemini-3.5-flash-lite` | Gemini model. Only the default is tested. |
| `DOGEAR_SHOPPING_LIST_BUTTON` | `true` | *Add to shopping list* on recipe pages. |
| `DOGEAR_SHOPPING_LIST` | | A Home Assistant script or to-do list, such as `todo.shopping_list`. |
| `DOGEAR_HA_URL` | `http://homeassistant:8123` in the Home Assistant app | Home Assistant's address, such as `http://192.168.1.10:8123`. |

## Development

Requires Go (see `go.mod`).

```sh
go test -race ./...
DOGEAR_LISTEN=127.0.0.1:8080 DOGEAR_DATA_DIR="$(mktemp -d)" go run ./cmd/dogear
```

The second command starts Dogear at `http://localhost:8080`, with empty data.

- To run your own changes in Docker, put `build: .` for the service `dogear` into
  `compose.override.yaml` and start with `docker compose up -d --build`. Without
  `--build`, Docker goes on using the image that it built before.
- Interface text lives in `internal/i18n/locales/*.toml`, never in code.
- What belongs to a language of recipes is in a folder of `internal/lang`, such as
  `internal/lang/en`: words for units and numbers, names of foods, and what the AI is
  told about the language. [How to add a language](docs/languages.md) explains each
  file.
- To try it on a phone in the same network, use `DOGEAR_LISTEN=:8080` and open the
  computer's address. Sharing and "keep screen on" need HTTPS.
- Database changes are goose migrations in `internal/store/migrations`;
  queries are in `internal/store/queries.sql`. After changing them, run
  `go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1 generate`.
- Imports need `yt-dlp` on the `PATH` and a Gemini key. Automated tests need
  neither: they use saved answers.
- TikTok and Instagram change often, so yt-dlp needs regular updates. A workflow
  looks for a new version every day and opens a pull request. Merging it releases
  a new patch version of Dogear. `go run ./tools/ytdlp` does the same step by
  hand; with `-now` it doesn't wait three days.
- The instructions for the AI are in `internal/ai/rules.txt` and, for videos,
  `rules_video.txt`. Those for foods are in `rules_foods.txt`. The pieces that depend
  on the language come from the `rules.toml` of its folder.
- What is in the foods that Dogear knows by itself is in
  `internal/nutrition/foods.txt`, with each food's number in FoodData Central. What a
  US cup of a food weighs is in `cups.txt` next to it. Their names are in the
  `foods.txt` and `cups.txt` of each language folder. The files explain their format.
- Icons are drawn by `go run ./tools/icons`.
- A release is a tag `vX.Y.Z` matching `version` in `dogear/config.yaml`;
  GitHub Actions builds and pushes the image and makes a GitHub release from
  `dogear/CHANGELOG.md`. Where an image was built can be checked with
  `gh attestation verify oci://ghcr.io/tzdybel/dogear:<version> --repo TZdybel/dogear`.
- The photos in `docs/images` are free of copyright; their sources are in
  [docs/images/README.md](docs/images/README.md).

## Disclaimer

Dogear is provided **as is, without warranty of any kind**. The author
accepts **no liability** for any damage or loss arising from its use, and it
is **not guaranteed to be secure**. You are responsible for following the
terms of service of the platforms you save links from and for respecting
copyright. The AI can make mistakes: check every draft. Bring your own API key
and follow Google's terms for it.

## Licence

[MIT](LICENSE). The fonts Figtree and Bricolage Grotesque in
`web/static/fonts` are under the SIL Open Font License; their licences are next
to them.
