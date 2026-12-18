# Dogear

A small, self-hosted cookbook for one household. Write recipes on a phone,
rate them after the meal, and find them again. Tap **Share** in TikTok,
Instagram or Chrome on an Android phone, pick Dogear, and the link is saved.

> **Status: early (Milestone 2).** Today Dogear is a cookbook you fill by
> hand, with a list of shared links next to it. Turning links into recipes
> automatically comes in later versions.

## ⚠️ Home network only

Dogear has **no login**. Anyone who can reach it can use it. Run it only on
your home network and **never expose it to the internet** (no port
forwarding, no tunnels, no public reverse proxy).

## How it works

- One Go binary with an embedded web interface (HTML templates, htmx, plain
  CSS) and a SQLite database. Everything it stores is in one data folder:
  `dogear.db` and `pictures/`.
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

Phones install Dogear for one exact address (host name and port). Choose it
before installing; changing it later means reinstalling on every phone.

Some routers refuse DNS answers that point to home addresses ("DNS rebinding
protection"). If phones cannot find Dogear's name, allow your domain in the
router's DNS settings.

## Install as a Home Assistant app

1. *Settings* → *Apps* → *App store* → ⋮ → *Repositories* → add
   `https://github.com/TZdybel/dogear`.
2. Install **Dogear**, fill in *domain* and *cloudflare_api_token* on the
   *Configuration* tab, choose the port under *Network* (443 gives an address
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
- Icons are drawn by `go run ./tools/icons`.
- A release is a tag `vX.Y.Z` matching `version` in `dogear/config.yaml`;
  GitHub Actions builds and pushes the image.

## Disclaimer

Dogear is provided **as is, without warranty of any kind**. The author
accepts **no liability** for any damage or loss arising from its use, and it
is **not guaranteed to be secure**. You are responsible for following the
terms of service of the platforms you save links from and for respecting
copyright. Future versions use an AI service; bring your own API key.

## Licence

[MIT](LICENSE). The fonts Figtree and Bricolage Grotesque in
`web/static/fonts` are under the SIL Open Font License; their licences are next
to them.
