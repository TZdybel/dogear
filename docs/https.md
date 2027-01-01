# HTTPS: installing Dogear on phones

Dogear starts without any settings in **browser-only mode**: plain HTTP, opened
at the computer's address, such as `http://192.168.1.10:8080`. That is enough to
try it and to use the cookbook. To install it on an Android phone and to share
links from there, you need HTTPS. An iPhone should need it for neither: see
[Dogear on an iPhone](iphone.md).

- [What works without HTTPS](#what-works-without-https)
- [Choose a way](#choose-a-way)
- [Before you start](#before-you-start)
- [DuckDNS](#duckdns)
- [Cloudflare](#cloudflare)
- [Your own certificate files](#your-own-certificate-files)
- [Reverse proxy](#reverse-proxy)
- [Tailscale](#tailscale)
- [From browser-only mode to a domain](#from-browser-only-mode-to-a-domain)
- [When it doesn't work](#when-it-doesnt-work)

## What works without HTTPS

| | Browser-only mode | With HTTPS |
|---|---|---|
| Write, find and rate recipes | Yes | Yes |
| Import: paste a link or a text, upload a video or photos | Yes | Yes |
| Shopping list: tick lines, copy them, send them to Home Assistant | Yes | Yes |
| Shopping list: share it with another app | No | Yes |
| Install Dogear on an Android phone | No | Yes |
| Share links and photos to Dogear from apps on an Android phone | No | Yes |
| Share links to Dogear from an iPhone, through a [Shortcut](iphone.md) | Should work | Yes |
| Keep the screen on while cooking, so that timers ring | No | Yes |
| Others in your network can't read along | No | Yes |

Browsers allow these things only over HTTPS. Android installs a web app, and
lists it in the share menu, only if its certificate is **trusted**. A certificate
that you signed yourself brings a warning on every phone and doesn't count.

A trusted certificate needs a name, not an address such as `192.168.1.10`. The
name can lead to an address in your home network, so nothing has to be reachable
from the internet.

In browser-only mode Dogear answers only at IP addresses, at `localhost` and at
names that end in `.local`. This keeps other websites out.

## Choose a way

| HTTPS from | What you need | Good if |
|---|---|---|
| [DuckDNS](#duckdns) | A free DuckDNS account | you have no domain |
| [Cloudflare](#cloudflare) | A domain with its DNS at Cloudflare | you have such a domain |
| [Your own certificate files](#your-own-certificate-files) | A name, and a trusted certificate from any tool | you have certificates already, or your DNS is somewhere else |
| [A reverse proxy](#reverse-proxy) | nginx, Caddy, Traefik or similar, with a trusted certificate | you run one already |
| [Tailscale](#tailscale) | A Tailscale account, and its app on each phone | you also want Dogear away from home |

With DuckDNS and Cloudflare, Dogear gets the certificate from
[Let's Encrypt](https://letsencrypt.org/) and renews it by itself. It briefly
writes a TXT record at the DNS service, which proves that the name is yours. If your
network's DNS server can't tell who manages the name, Dogear asks public ones: 1.1.1.1
and 8.8.8.8.

## Before you start

- **A fixed address.** Give the computer that runs Dogear a fixed address in your
  router. The name has to lead to that home address, such as `192.168.1.10`, not
  to your address on the internet. (Tailscale does this by itself.)
- **One name for good.** Phones install Dogear for one exact address: the name
  and the port. If you change it later, install Dogear again on every phone.
- **The port.** With port 443 the address has no number:
  `https://dogear.example.com`. If 443 is taken, use another one, such as
  `"8443:8443"` in the examples, and open `https://dogear.example.com:8443`.
- **The name becomes public.** Every trusted certificate is listed in public
  logs. Nobody can reach Dogear through that, but don't put anything private into
  the name.
- **No port forwarding.** None of these ways needs an open port in your router.

The examples are whole `compose.yaml` files with example names. Put in your own,
then run `docker compose up -d`. Such a file holds your tokens, so keep it
private. A token can also come from a file: see
[Configuration](configuration.md).

## DuckDNS

[DuckDNS](https://www.duckdns.org/) gives you a free name that ends in
`.duckdns.org`.

1. Sign in at [duckdns.org](https://www.duckdns.org/) and add a name.
2. Set its IP address to the home address of the computer that runs Dogear.
   DuckDNS fills in your address on the internet, so change it.
3. Copy your token from the same page. It can change all names in your account,
   so keep it secret.

### In a container

```yaml
services:
  dogear:
    image: ghcr.io/tzdybel/dogear:latest
    restart: unless-stopped
    ports:
      - "443:8443"
    volumes:
      - dogear-data:/data
    environment:
      DOGEAR_DOMAIN: my-cookbook.duckdns.org
      DOGEAR_DUCKDNS_TOKEN: your-duckdns-token

volumes:
  dogear-data:
```

`docker compose logs -f` should say `certificate obtained` after a few minutes.
Then open `https://my-cookbook.duckdns.org`.

### In Home Assistant

Fill in `domain` with the whole name, such as `my-cookbook.duckdns.org`, and
`duckdns_token`. Leave `builtin_https` on.

## Cloudflare

For a domain whose DNS is at Cloudflare. The domain doesn't have to be bought
there.

1. Add an **A record** for Dogear's name, such as `dogear.example.com`, that
   leads to the home address of the computer that runs Dogear. Set *Proxy status*
   to **DNS only** (grey cloud).
2. Create an API token: *My Profile* → *API Tokens* → *Create Token* → *Create
   Custom Token*.
   - Permissions: **Zone · DNS · Edit** and **Zone · Zone · Read**
   - Zone Resources: **Include · Specific zone · your domain**

### In a container

```yaml
services:
  dogear:
    image: ghcr.io/tzdybel/dogear:latest
    restart: unless-stopped
    ports:
      - "443:8443"
    volumes:
      - dogear-data:/data
    environment:
      DOGEAR_DOMAIN: dogear.example.com
      DOGEAR_CLOUDFLARE_API_TOKEN: your-cloudflare-token

volumes:
  dogear-data:
```

`docker compose logs -f` should say `certificate obtained` after a few minutes.
Then open `https://dogear.example.com`.

### In Home Assistant

Fill in `domain` and `cloudflare_api_token`. Leave `builtin_https` on.

## Your own certificate files

For a certificate from any other tool, such as certbot, acme.sh or lego. Get it
with a **DNS check**: the others need a server that the internet can reach. The
name needs a DNS record that leads to the home address of the computer that runs
Dogear.

Dogear needs two files: the certificate **with its full chain**, often called
`fullchain.pem`, and its private key, often `privkey.pem`. Your tool renews them.
Dogear notices new files within about a minute, without a restart. Until both
files fit together, it goes on with the old certificate.

### In a container

Put both files into a folder, here `tls` next to `compose.yaml`:

```yaml
services:
  dogear:
    image: ghcr.io/tzdybel/dogear:latest
    restart: unless-stopped
    ports:
      - "443:8443"
    volumes:
      - dogear-data:/data
      - ./tls:/private/tls:ro
    environment:
      DOGEAR_DOMAIN: dogear.example.com
      DOGEAR_TLS_CERT_FILE: /private/tls/fullchain.pem
      DOGEAR_TLS_KEY_FILE: /private/tls/privkey.pem

volumes:
  dogear-data:
```

- **Mount them inside `/private`.** yt-dlp, which talks to other people's
  servers, can't look into that folder. Dogear refuses to start if yt-dlp could
  read the key.
- **Mount the folder, not the two files.** Otherwise Docker may hold on to the
  old files after a renewal.
- **certbot** keeps only links in its `live` folder. Mount all of it and name the
  files there:

  ```yaml
      volumes:
        - dogear-data:/data
        - /etc/letsencrypt:/private/letsencrypt:ro
      environment:
        DOGEAR_DOMAIN: dogear.example.com
        DOGEAR_TLS_CERT_FILE: /private/letsencrypt/live/dogear.example.com/fullchain.pem
        DOGEAR_TLS_KEY_FILE: /private/letsencrypt/live/dogear.example.com/privkey.pem
  ```

- **If you run the container as another user** (`user:` or `--user`), that user
  can't open `/private`. Mount the folder somewhere else, such as `/tls`. yt-dlp
  then runs as the same user as Dogear and can read the key.

### In Home Assistant

Fill in `domain`, `certfile` and `keyfile`. The last two are names of files in
Home Assistant's `ssl` folder, usually `fullchain.pem` and `privkey.pem`. Other
Home Assistant apps, such as the one for Let's Encrypt, put their files there.
Dogear can read that folder but not change it. Leave `builtin_https` on.

## Reverse proxy

The proxy has the certificate, and Dogear speaks plain HTTP behind it. A proxy
**inside your home network** is fine. Don't make it reachable from the internet,
because Dogear has no login.

Dogear needs its name, and `DOGEAR_TLS: "false"`:

```yaml
services:
  dogear:
    image: ghcr.io/tzdybel/dogear:latest
    restart: unless-stopped
    volumes:
      - dogear-data:/data
    environment:
      DOGEAR_DOMAIN: dogear.example.com
      DOGEAR_TLS: "false"

volumes:
  dogear-data:
```

This Dogear has no port of its own. The proxy reaches it as `dogear:8443` if both
are in the same Docker network, as they are in one `compose.yaml`. If the proxy
runs somewhere else, add `ports` with `"8080:8443"` and use the computer's address
and port 8080.

The proxy must do three things:

- **Pass on the original host name** in the `Host` header. Otherwise pages never
  open: Dogear sends the browser to its name, which leads back to the proxy.
- **Let large files through.** A video can have 200 MB, five shared photos 125 MB, and a file that is loaded
  under *Settings* 1 GB.
- **Wait for the answer.** Loading a large file takes minutes, because Dogear saves
  every picture anew.

### nginx

nginx does none of this by itself:

```nginx
server {
    listen 443 ssl;
    server_name dogear.example.com;
    ssl_certificate     /etc/nginx/tls/fullchain.pem;
    ssl_certificate_key /etc/nginx/tls/privkey.pem;

    client_max_body_size 1100m;
    proxy_read_timeout 1h;

    location / {
        proxy_pass http://dogear:8443;
        proxy_set_header Host $http_host;
    }
}
```

If you never load a file there, `210m` is enough, and you can leave out
`proxy_read_timeout`.

### Caddy

Caddy does all of it by itself:

```caddyfile
dogear.example.com {
	tls /etc/caddy/tls/fullchain.pem /etc/caddy/tls/privkey.pem
	reverse_proxy dogear:8443
}
```

Leave out the line with `tls` if Caddy gets the certificate itself. For a name
that leads to a home address, it needs a module for your DNS service.

### In Home Assistant

Fill in `domain` and turn `builtin_https` off. The proxy has to pass requests on
to Home Assistant's address and the port under *Network*.

## Tailscale

[Tailscale](https://tailscale.com/) connects your devices in a private network, a
*tailnet*, also when they are away from home. `tailscale serve` gives Dogear a
name in it, with a trusted certificate. Each phone needs the Tailscale app, signed
in and connected, whenever it uses Dogear or shares a link to it.

1. Install Tailscale on the computer that runs Dogear, and on each phone. Turn on
   [HTTPS certificates](https://tailscale.com/docs/how-to/set-up-https-certificates)
   for your tailnet. Tailscale warns that the computer's name becomes public: that is
   true for [every trusted certificate](#before-you-start). Rename the computer first
   if its name tells too much.
2. Find the computer's full name in Tailscale, such as
   `my-server.tail1234.ts.net`, and start Dogear with it. The port is open only
   to the computer itself:

   ```yaml
   services:
     dogear:
       image: ghcr.io/tzdybel/dogear:latest
       restart: unless-stopped
       ports:
         - "127.0.0.1:8080:8443"
       volumes:
         - dogear-data:/data
       environment:
         DOGEAR_DOMAIN: my-server.tail1234.ts.net
         DOGEAR_TLS: "false"

   volumes:
     dogear-data:
   ```

3. Let Tailscale pass requests on to it:

   ```sh
   sudo tailscale serve --bg 8080
   ```

4. On each phone, open `https://my-server.tail1234.ts.net`.

**Who can open it:** every device that your tailnet's access rules allow to reach
the computer, also those of people you shared it with. Dogear itself asks nobody
for a password. Never use `tailscale funnel` for Dogear: it opens the address to
the whole internet.

More about it:
[Tailscale Serve](https://tailscale.com/docs/features/tailscale-serve).

## From browser-only mode to a domain

Everything you saved stays, as long as the data folder is the same.

1. Choose one of the ways above and prepare the name.
2. Change your `compose.yaml`: add the new settings and change the port. Keep the
   line with `dogear-data:/data`, and don't rename the folder the file is in: the
   name of the volume depends on it.
3. Run `docker compose up -d`. In Home Assistant, save the configuration and
   restart the app.
4. Open the new address. From now on, Dogear answers only there.
5. [Install it on the phones](manual.md#install-it-on-a-phone). On iPhones, change the
   address in the [Shortcut](iphone.md).

Light or dark and the choice of corgi belong to the address, so choose them again.

## When it doesn't work

Look at the log first: `docker compose logs`, or the *Log* tab in Home Assistant.
After you change `compose.yaml`, run `docker compose up -d`: a restart alone doesn't
read it again.

| What you see | What to do |
|---|---|
| `getting the certificate failed; retrying later` | Check the token and the name. Dogear tries again by itself. |
| `could not find the start of authority` | Neither your network's DNS server nor the public ones, 1.1.1.1 and 8.8.8.8, told Dogear who manages the name. Check the internet connection, and whether a firewall blocks DNS (port 53). |
| `yt-dlp could read the key in …` | Mount the folder with that file inside `/private`. |
| `sent a browser on to the domain`, again and again, and pages never open | The reverse proxy must pass on the host name. See [Reverse proxy](#reverse-proxy). |
| "Wrong address. Open Dogear at its own address." | Open Dogear at the name in `DOGEAR_DOMAIN`. Behind a reverse proxy, see the line above. |
| "Dogear has no domain yet, …" | Dogear is in browser-only mode, but you opened it at a name. Use the computer's address, or set the domain. |
| Large uploads fail behind nginx with 413 | Set `client_max_body_size`. |
| Loading a copy fails behind nginx with 504 | Set `proxy_read_timeout`. Dogear goes on by itself, so look at the cookbook after a few minutes. |
| The phone can't find the name, but the log shows no error | Some routers drop DNS answers that lead to home addresses ("DNS rebinding protection"). Allow your name in the router's DNS settings. |
| The log shows no error, but nothing opens at port 443 | Another program on the computer may use that port, such as `tailscale serve` or another web server. Stop it, or [use another port](#before-you-start). |
| There is no *Install* in Chrome | Look at the address: it must start with `https://` and show no warning. |
