# Dogear

A small, self-hosted cookbook for one household. Tap **Share** in TikTok,
Instagram or Chrome on an Android phone, pick Dogear, and get a recipe draft in
Polish to check and save. Write recipes by hand, rate them after the meal, and
find them again.

> **Status: early (Milestone 3).** Dogear reads the descriptions of posts,
> recipe websites and pasted text. It can't watch videos yet: a post whose
> description is not a whole recipe waits for a later version, or for you to
> add what is missing.

## ⚠️ Home network only

Dogear has **no login**. Anyone who can reach it can use it. Run it only on
your home network and **never expose it to the internet** (no port
forwarding, no tunnels, no public reverse proxy).

## How it works

- One Go binary with an embedded web interface (HTML templates, htmx, plain
  CSS) and a SQLite database. Everything it stores is in one data folder:
  `dogear.db` and `pictures/`.
- Shared links are imported in the background, one at a time.
  [yt-dlp](https://github.com/yt-dlp/yt-dlp) reads TikTok and Instagram
  descriptions, without the video. Google's Gemini finds the recipe in the text.
- Every amount the AI claims to have read is looked up in the original text.
  What is not there is **marked as a guess** until a person confirms or
  changes it. American measures are converted by Dogear's own tables.
- A draft is not in the cookbook until someone saves it.
- Links can't reach devices in your home network: private addresses are blocked,
  also after redirects.
- Ingredients are typed as one line and stored as amount, unit and name, next
  to the original wording.
- Uploaded pictures are always decoded, shrunk and saved as new JPEG files,
  without location data.
- It is an installable web app with a
  [share target](https://developer.mozilla.org/en-US/docs/Web/Manifest/share_target),
  so Chrome on Android lists it in the share menu once installed.
- Android only installs web apps served over HTTPS with a **trusted**
  certificate. Dogear gets one itself from Let's Encrypt using the DNS check
  in Cloudflare: it briefly writes a TXT record, so your server never has to
  be reachable from the internet. You can switch this off if your own
  reverse proxy handles HTTPS.
- It rejects requests from other websites and requests for any host name but
  its own.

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
pasted to Google. On the free tier Google may use it to improve its products.
Don't paste anything private.

Phones install Dogear for one exact address (host name and port). Choose it
before installing; changing it later means reinstalling on every phone.

Some routers refuse DNS answers that point to home addresses ("DNS rebinding
protection"). If phones cannot find Dogear's name, allow your domain in the
router's DNS settings.

## Install as a Home Assistant app

1. *Settings* → *Apps* → *App store* → ⋮ → *Repositories* → add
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

The image runs on `linux/amd64` and `linux/arm64`. To move Dogear to another
machine, copy the data folder and start the same image there.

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
- `go run ./tools/ytdlp` puts the newest yt-dlp and its checksums into the
  Dockerfile. TikTok and Instagram change often, so this is needed regularly.
- The instructions for the AI are in `internal/ai/rules.txt`.
- Icons are drawn by `go run ./tools/icons`.
- A release is a tag `vX.Y.Z` matching `version` in `dogear/config.yaml`;
  GitHub Actions builds and pushes the image.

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
