# Configuration

Most things are set in the app. Tap the gear and open *Settings* for the language, units,
shopping list and Gemini model. A change there counts at once for everyone at home.
Outside the app is only what Dogear needs to start, and the keys.

## Set outside the app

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
| `DOGEAR_HA_TOKEN` | `ha_token` | | A long-lived access token that you made in Home Assistant, for [shopping lists](manual.md#shopping-lists). Without it, Dogear has no access to Home Assistant. |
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

## Starting values for the app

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
