# Installing Dogear

- [Before you start](#before-you-start)
- [Choose a way](#choose-a-way)
- [Docker Compose](#docker-compose)
- [Docker without Compose](#docker-without-compose)
- [Home Assistant app](#home-assistant-app)
- [From source](#from-source)
- [Next steps](#next-steps)

## Before you start

**You are responsible for your installation:** where it runs, who can reach it and how it
is backed up. Dogear has no login, so everyone who can reach it can read, change and
delete everything. Read [Your responsibility](../README.md#your-responsibility) first.

What you need:

| | |
|---|---|
| A computer that is always on | 64-bit Intel or AMD (`amd64`), or 64-bit ARM (`arm64`), such as a Raspberry Pi 4 or 5 with a 64-bit system. There is no version for 32-bit systems. |
| Memory | About 20 MB when idle and 80 MB during an import of a short video (measured). A very large photo, or one in HEIC, needs up to 300 MB for a moment. |
| Disk | About 250 MB for the image, plus your pictures. Dogear takes videos only while at least 500 MB are free, and deletes each one after its import. |
| Internet | Only for imports, calories of unknown foods and certificates. IPv4 is needed: Dogear doesn't open links over IPv6. |
| A fixed home address | Give the computer one in your router, so that phones find it. |

Optional:

| For | You need |
|---|---|
| Imports | A [Gemini key](gemini.md#get-a-key) from Google, free of charge |
| Installing Dogear on Android phones, and sharing links from them | [HTTPS](https.md), and an Android phone with Chrome and Google Play services |

**iPhones** can have Dogear on the Home Screen, and share links to it through a Shortcut.
Both should work without HTTPS too. [Dogear on an iPhone](iphone.md) has all steps.

## Choose a way

| | Good if | Downsides |
|---|---|---|
| [Docker Compose](#docker-compose) | you have a server, a NAS or a PC with Docker. **The usual way.** | You make updates and backups yourself. |
| [Docker without Compose](#docker-without-compose) | you don't want a file for it | The whole command is needed again for each update. |
| [Home Assistant app](#home-assistant-app) | you run Home Assistant OS | It needs Home Assistant OS. Deleting the app deletes your recipes. Home Assistant's backups then hold your keys. |
| [From source](#from-source) | you want to change the code | You need Go and yt-dlp, and you update both. yt-dlp isn't kept apart from your data, as it is in the image. Doesn't run on Windows without WSL. |

All of them keep everything in one data folder, so you can
[move from one to another](data.md).

## Docker Compose

You need [Docker](https://docs.docker.com/get-started/get-docker/) with Compose, which
comes with it.

1. Make a folder named `dogear` and put [compose.yaml](../compose.yaml) into it.
2. Change `TZ` to your time zone. If you have a Gemini key, put it between the quotes of
   `DOGEAR_GEMINI_API_KEY`. The file then holds a secret, so keep it private.
3. In that folder, run:

   ```sh
   docker compose up -d
   ```

4. Open `http://localhost:8080` on the same computer. On other devices, use the
   computer's address, such as `http://192.168.1.10:8080`.

**Update:** make a [backup](data.md), then run `docker compose pull` and
`docker compose up -d`. A tag such as `ghcr.io/tzdybel/dogear:1.4.0` instead of `latest`
stays at one version.

**Don't change the name of the folder** later: the name of the volume with your recipes
depends on it.

## Docker without Compose

```sh
docker run -d --name dogear --restart unless-stopped \
  -p 8080:8443 -v dogear-data:/data \
  -e TZ=Europe/Warsaw \
  ghcr.io/tzdybel/dogear:latest
```

Then open `http://localhost:8080`. For imports, add
`-e DOGEAR_GEMINI_API_KEY=your-key` before the last line. The key is then in the history
of your shell. [Configuration](configuration.md) shows how to take it from a file.

**Update:** make a backup, then run these two and the command from above once more. The
recipes stay in the volume `dogear-data`:

```sh
docker pull ghcr.io/tzdybel/dogear:latest
docker rm -f dogear
```

## Home Assistant app

Apps exist only in **Home Assistant OS**. With Home Assistant in a container, use Docker
Compose for Dogear.

1. [![Show Dogear in Home Assistant](https://my.home-assistant.io/badges/supervisor_app.svg)](https://my.home-assistant.io/redirect/supervisor_app/?app=56fa3cb5_dogear&repository_url=https%3A%2F%2Fgithub.com%2FTZdybel%2Fdogear)
   opens Dogear in your Home Assistant, after asking to add this repository. Or add it
   yourself: *Settings* → *Apps* → *App store* → ⋮ → *Repositories* →
   `https://github.com/TZdybel/dogear`.
2. Install **Dogear** and start it. It works without any settings, in browser-only mode.
3. For imports and HTTPS, fill in the *Configuration* tab. See
   [the page about the app](../dogear/DOCS.md).

Home Assistant shows updates by itself. Make a backup before each one.

## From source

You need [Go](https://go.dev/dl/) in the version that `go.mod` names or a newer one, and
Linux or macOS. Imports from TikTok and Instagram also need
[yt-dlp](https://github.com/yt-dlp/yt-dlp) on the `PATH`.

```sh
git clone https://github.com/TZdybel/dogear.git
cd dogear
go build -o dogear-server ./cmd/dogear
DOGEAR_LISTEN=:8080 DOGEAR_DATA_DIR="$HOME/dogear-data" ./dogear-server
```

Then open `http://localhost:8080`. It runs until you stop it with Ctrl+C. To keep it
running, set up a service of your system. Update yt-dlp often: old versions stop working.

Don't run it as root. In the image, yt-dlp has a user of its own that can't read your
recipes and keys. Here it runs as you do.

## Next steps

1. Tap the gear, open *Settings* and choose the language and the units.
2. [Make a Gemini key](gemini.md) for imports.
3. For Android phones, [set up HTTPS](https.md) and install Dogear on them. On iPhones,
   [add Dogear to the Home Screen and the share menu](iphone.md).
4. Decide how you [back up your data](data.md), and try it once.

**When something doesn't work,** look at the log first: `docker compose logs`, or
`docker logs dogear`, or the *Log* tab in Home Assistant. Then see
[When it doesn't work](https.md#when-it-doesnt-work) for HTTPS,
[When an import fails](manual.md#when-an-import-fails), or ask in
[Discussions](https://github.com/TZdybel/dogear/discussions).
