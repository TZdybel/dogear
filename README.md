# Dogear

[![CI](https://github.com/TZdybel/dogear/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/TZdybel/dogear/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/TZdybel/dogear)](https://github.com/TZdybel/dogear/releases/latest)
[![Licence](https://img.shields.io/github/license/TZdybel/dogear)](LICENSE)

A small, self-hosted cookbook for one household. Tap **Share** in TikTok,
Instagram or Chrome on an Android phone, pick Dogear, and get a recipe draft in
Polish to check and save. Write recipes by hand, rate them after the meal, and
find them again.

<p>
  <img src="docs/images/cookbook.jpg" width="32%" alt="The cookbook: round plates with photos, categories and ratings">
  <img src="docs/images/recipe.jpg" width="32%" alt="A recipe page with its photo, rating, ingredients and steps">
  <img src="docs/images/draft.jpg" width="32%" alt="An imported draft with marks on amounts that need a check">
</p>

## ⚠️ Home network only

Dogear has **no login**. Anyone who can reach it can use it. Run it only on
your home network and **never expose it to the internet** (no port
forwarding, no tunnels, no public reverse proxy). What it does and doesn't
protect against is in [SECURITY.md](SECURITY.md).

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
  always win. American measures are converted by Dogear's own tables.
- A draft is not in the cookbook until someone saves it.
- Ingredients are typed as one line and stored as amount, unit and name, next
  to the original wording.
- The recipe page estimates calories, protein, fat and carbohydrates. Dogear does
  the sums itself, with a table of about 290 foods from
  [USDA FoodData Central](https://fdc.nal.usda.gov/). Gemini is asked once about
  each food that the table lacks, and its answer is checked and remembered. The
  page says what is not counted and whether amounts are guessed.
- The recipe page scales the amounts to another number of servings, or ×½ to ×3
  when the recipe doesn't give one. Amounts are rounded to what can be measured.
  Amounts inside the steps stay as written. Polish names change with the number
  ("3 jajka", "6 jajek"): Gemini is asked once for the forms of each counted
  name, and its answer is checked and remembered. Until then such a line reads
  "jajko: 6".
- *Add to shopping list* on a recipe page lists its ingredients at the same
  scale, with water, salt, pepper and what is "to taste" unticked. Share the
  ticked lines to any app, or send them to a Home Assistant script or to-do
  list.
- Uploaded pictures are shrunk and saved without location data.
- It is an installable web app with a
  [share target](https://developer.mozilla.org/en-US/docs/Web/Manifest/share_target),
  so Chrome on Android lists it in the share menu once installed.
- Android only installs web apps served over HTTPS with a **trusted**
  certificate. Dogear gets one itself from Let's Encrypt using the DNS check
  in Cloudflare: it briefly writes a TXT record, so your server never has to
  be reachable from the internet. You can switch this off if your own
  reverse proxy handles HTTPS.

## What you need

- A domain whose DNS is hosted at **Cloudflare**.
- A DNS **A record** for Dogear's name (for example `dogear.example.com`)
  pointing to the server's **home network address** (for example
  `192.168.1.47`), with Cloudflare's proxy **off** (grey cloud, "DNS only").
  Give the server a fixed address in your router.
- A **Cloudflare API token** limited to that domain:
  1. Cloudflare dashboard → *My Profile* → *API Tokens* → *Create Token* →
     *Create Custom Token*.
  2. Permissions: **Zone · DNS · Edit** and **Zone · Zone · Read**.
  3. Zone Resources: **Include · Specific zone · your domain**.
  4. Create it and keep it secret. It goes into Dogear's settings only.
- Android phones with Chrome and Google Play services.
- For imports, a **Gemini API key** from [Google AI Studio](https://aistudio.google.com/).
  Create it in its own Google project **without billing**: then nothing can be
  charged, and imports wait when the free limit is reached. Without a key,
  Dogear only saves links.

**Privacy:** to import, Dogear sends the text of the post, the page or what you
pasted to Google, and the **whole video** if it has to be watched or if you
upload one. On the free tier Google may use all of it to improve its products.
Dogear deletes Google's copy of a video after the import; if that fails, Google
does after two days. For the calories, it also sends the **names of ingredients**
that its own table lacks, from all recipes, also those written by hand. For
scaling, it sends the names of ingredients that are counted without a unit, such
as eggs. Nothing else of those recipes is sent. Don't paste or upload anything private.

Phones install Dogear for one exact address (host name and port). Choose it
before installing; changing it later means reinstalling on every phone.

Some routers refuse DNS answers that point to home addresses ("DNS rebinding
protection"). If phones cannot find Dogear's name, allow your domain in the
router's DNS settings.

## Install as a Home Assistant app

1. [![Show Dogear in Home Assistant](https://my.home-assistant.io/badges/supervisor_app.svg)](https://my.home-assistant.io/redirect/supervisor_app/?app=56fa3cb5_dogear&repository_url=https%3A%2F%2Fgithub.com%2FTZdybel%2Fdogear)
   opens Dogear in your Home Assistant, after asking to add this repository. Or
   add it yourself: *Settings* → *Apps* → *App store* → ⋮ → *Repositories* →
   `https://github.com/TZdybel/dogear`.
2. Install **Dogear**, fill in *domain*, *cloudflare_api_token* and
   *gemini_api_key* on the *Configuration* tab, choose the port under *Network* (443 gives an address
   without a port), and start it.
3. On each phone open `https://<your domain>` in Chrome → ⋮ → *Add to home
   screen* → *Install*.

See [dogear/DOCS.md](dogear/DOCS.md) for the details.

## Run with Docker

```sh
docker run -d --name dogear --restart unless-stopped \
  -p 443:8443 \
  -v dogear-data:/data \
  -e DOGEAR_DOMAIN=dogear.example.com \
  -e DOGEAR_CLOUDFLARE_API_TOKEN_FILE=/run/secrets/cloudflare \
  -v /path/to/cloudflare-token:/run/secrets/cloudflare:ro \
  -e DOGEAR_GEMINI_API_KEY_FILE=/run/secrets/gemini \
  -v /path/to/gemini-key:/run/secrets/gemini:ro \
  ghcr.io/tzdybel/dogear:latest
```

The image runs on `linux/amd64` and `linux/arm64`.

## Your data

Everything is in the data folder (`/data` in the container):

| | |
|---|---|
| `dogear.db` | The database: recipes, links, drafts |
| `pictures/` | Cover pictures |
| `snapshots/` | A copy of the database from each of the last 7 days |
| `videos/` | Videos while an import needs them, otherwise empty |
| `certmagic/` | The certificate **with its private key**, if built-in HTTPS is on |
| `options.json` | In Home Assistant: the settings **with both keys** |

- **Backup:** stop Dogear and copy the folder, or let Home Assistant do it. Treat
  the copy as a secret, because of the last two rows. The daily copies are on the
  same disk: they help after a mistake, not after a broken disk.
- **Move to another machine, or restore a backup:** put the data folder there
  and start the same image, or a newer one. A newer version can open older data,
  but not the other way round.
- **Go back to a daily copy:** stop Dogear, delete `dogear.db`, `dogear.db-wal`
  and `dogear.db-shm`, copy the file you want from `snapshots/` to `dogear.db`,
  and start Dogear. Pictures are not in these copies. One that was deleted in the
  meantime stays gone.
- **Export:** *Settings* → *Download ZIP* gives everything in a form that other
  programs can read: `dogear.json` and the pictures. It holds no keys or
  settings.
- **Load a copy:** *Settings* → *Load a ZIP* reads such a file back in, also into
  a new or another Dogear. It only adds what is missing: nothing is changed,
  deleted or added twice, not even what is in the trash. Links that were in the
  queue wait for a tap. A backup of the data folder is still the better way back,
  because it has the settings and the certificate too.

### Restore a Home Assistant backup on a computer with Docker

1. Download the backup in Home Assistant and unpack it **outside of any synced or
   shared folder**: `tar -xf backup.tar`. An encrypted backup needs its key first;
   Home Assistant can download it decrypted.
2. Inside is one archive per app. Unpack the one whose name ends in `_dogear`:
   `mkdir restored && tar -xzf ./*_dogear.tar.gz -C restored`. The data folder is
   `restored/data`.
3. Start the same version without a certificate and without the saved settings:

   ```sh
   docker run --rm -p 127.0.0.1:8080:8443 -v "$PWD/restored/data:/data" \
     -e DOGEAR_DOMAIN=127.0.0.1 -e DOGEAR_TLS=false \
     ghcr.io/tzdybel/dogear:1.2.2
   ```

4. Open `http://127.0.0.1:8080`. Delete the unpacked files when you are done: they
   hold your keys.

## Settings

All settings are environment variables. `DOGEAR_OPTIONS_FILE` may name a
JSON file with the same settings (Home Assistant uses `/data/options.json`);
environment variables win over the file.

| Variable | Options file key | Default | Meaning |
|---|---|---|---|
| `DOGEAR_DOMAIN` | `domain` | (required) | Host name Dogear is opened at. Used for the certificate and as the only accepted `Host`. |
| `DOGEAR_TLS` | `builtin_https` | `true` | Built-in HTTPS. Set `false` behind your own reverse proxy. |
| `DOGEAR_CLOUDFLARE_API_TOKEN` | `cloudflare_api_token` | | Token for the DNS check. Required with built-in HTTPS. Never logged. |
| `DOGEAR_CLOUDFLARE_API_TOKEN_FILE` | | | Read the token from this file instead. |
| `DOGEAR_GEMINI_API_KEY` | `gemini_api_key` | | Key for the AI that reads recipes. Without it, links are only saved. Never logged. |
| `DOGEAR_GEMINI_API_KEY_FILE` | | | Read the key from this file instead. |
| `DOGEAR_GEMINI_MODEL` | `gemini_model` | `gemini-3.5-flash-lite` | Gemini model. Only the default is tested. |
| `DOGEAR_ACME_EMAIL` | `acme_email` | | Optional Let's Encrypt contact address. |
| `DOGEAR_LANGUAGE` | `language` | `en` | Interface language: `en` or `pl`. |
| `DOGEAR_TIMEZONE` | `timezone` | `$TZ`, else UTC | Time zone for displayed times, such as `Europe/Warsaw`. |
| `DOGEAR_LISTEN` | | `:8443` | Listen address inside the container. |
| `DOGEAR_DATA_DIR` | | `/data` | The one folder where Dogear stores everything. |
| `DOGEAR_SHOPPING_LIST_BUTTON` | `shopping_list_button` | `true` | *Add to shopping list* on recipe pages. Set `false` to hide it. |
| `DOGEAR_SHOPPING_LIST` | `shopping_list` | | A Home Assistant script or to-do list for shopping lists, such as `todo.shopping_list`. See below. |
| `DOGEAR_HA_URL` | `ha_url` | `http://homeassistant:8123` in the Home Assistant app | Home Assistant's address, such as `http://192.168.1.10:8123`. |
| `DOGEAR_HA_TOKEN` | `ha_token` | | A long-lived access token that you made in Home Assistant. Without it, Dogear has no access to Home Assistant. Never logged. |
| `DOGEAR_HA_TOKEN_FILE` | | | Read the token from this file instead. |

### Shopping lists in Home Assistant

*Add to shopping list* on every recipe page opens its shopping list. *Share*
sends it to any app through the phone's share menu, which can also copy it; a
browser without a share menu copies it. No setup is needed. To send it to Home
Assistant as well, name one entity in `DOGEAR_SHOPPING_LIST`:

- **A to-do list** (`todo.…`), such as Home Assistant's own list, Bring!,
  Todoist or Google Tasks. Each ticked line becomes an item: the name, with the
  quantity as its description.
- **A script** (`script.…`), for any other list. It gets the variables `items`,
  `recipe` and `url`. Each item has a `name` ("mąka pszenna"), a `quantity`
  ("500 g") and the whole line as `text`. A line typed by hand, such as
  "2 łyżki masła", comes whole as the `name`, with an empty `quantity`. Dogear
  waits until the script has finished and shows if it failed.

An example script that does what a to-do list gets directly. Change the action
for your own list:

```yaml
alias: Dogear shopping list
mode: queued
fields:
  items:
    description: Each item has a name, a quantity and the whole line as text.
  recipe:
    description: The recipe's title.
  url:
    description: The recipe's address in Dogear.
sequence:
  - repeat:
      for_each: "{{ items }}"
      sequence:
        - action: todo.add_item
          target:
            entity_id: todo.shopping_list
          data:
            item: "{{ repeat.item.name }}"
            description: "{{ repeat.item.quantity }}"
```

Dogear also needs a token, which you make in Home Assistant under your
profile, *Security*, *Long-lived access tokens*. Set it as `DOGEAR_HA_TOKEN`,
and Home Assistant's address as `DOGEAR_HA_URL`. Dogear has no access to Home
Assistant until you do. A token can do everything its user can, so keep it as
safe as the other keys. Dogear uses it only to run that one script or to add
to that one list.

## Development

Requires Go (see `go.mod`).

```sh
go test -race ./...
DOGEAR_DOMAIN=dogear.test DOGEAR_TLS=false DOGEAR_LISTEN=127.0.0.1:8080 \
  DOGEAR_DATA_DIR="$(mktemp -d)" go run ./cmd/dogear
```

- Interface text lives in `internal/i18n/locales/*.toml`, never in code. The
  words for units, which the ingredient splitter reads, are there too.
- To try it on a phone in the same network, use the computer's address as the
  domain: `DOGEAR_DOMAIN=192.168.1.20 DOGEAR_LISTEN=:8080`. Sharing and "keep
  screen on" need HTTPS.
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
  `rules_video.txt`. Those for foods are in `rules_foods.txt`.
- Foods that Dogear knows by itself are in `internal/nutrition/foods.txt`. The
  file explains its format. Each row has its number in FoodData Central.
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
