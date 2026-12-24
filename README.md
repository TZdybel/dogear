# Dogear

[![CI](https://github.com/TZdybel/dogear/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/TZdybel/dogear/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/TZdybel/dogear)](https://github.com/TZdybel/dogear/releases/latest)
[![Licence](https://img.shields.io/github/license/TZdybel/dogear)](LICENSE)

A small, self-hosted cookbook for one household. Tap **Share** in TikTok,
Instagram or Chrome on an Android phone, pick Dogear, and get a recipe draft to
check and save. If the recipe is only in the video, Dogear has the video watched. The
draft is in English or Polish, as you choose, whatever the language of the post.

<p align="center">
  <img src="docs/images/import.gif" width="280" alt="A short cooking video is uploaded. Dogear watches it and shows a draft with each amount marked. The amounts are confirmed, a photo is added and the recipe is saved.">
</p>

A real import of a short video made for this page, with the wait cut short. The
pumpkin, onion and stock are only written on the screen, and the oil is only spoken.

<p>
  <img src="docs/images/cookbook.jpg" width="32%" alt="The cookbook: round plates with photos, categories and ratings">
  <img src="docs/images/recipe.jpg" width="32%" alt="A recipe page with its times, servings, shopping list button and ingredients">
  <img src="docs/images/draft.jpg" width="32%" alt="An imported draft with marks on amounts that need a check">
</p>

## What it does

- **Imports** from TikTok, Instagram, web pages, pasted text and uploaded videos. What
  the AI guessed or only heard is marked until someone has checked it.
- **Recipes from Mealie, Paprika, Recipe Keeper, Tandoor, Nextcloud Cookbook and
  RecipeSage** can be [loaded](docs/manual.md#bring-recipes-from-another-app) in one go.
- **A cookbook for everyone at home:** search, categories, ratings from 0 to 10, notes,
  pictures and a trash.
- **Servings** scale the amounts, and one setting switches between metric and imperial.
- **Calories, protein, fat and carbohydrates** are estimated for each recipe.
- **Shopping lists** go to any app through the share menu, or to Home Assistant.
- **Your data stays yours:** one folder, a daily copy, and recipes can
  [leave](docs/manual.md#take-recipes-to-another-app) for Mealie, Tandoor and Nextcloud
  Cookbook.

It is one container for `amd64` and `arm64`: an ordinary PC, a small server or a
Raspberry Pi. It also runs as a Home Assistant app.

**Know before you start:**

- **No login and no user accounts.** It is for a home network only.
- **Sharing from Android** needs Dogear installed on the phone, and that needs HTTPS.
  An **iPhone** shares through a [Shortcut](docs/iphone.md) that you set up once.
- **Imports need a free key for Google's Gemini**, and what you import goes to Google.
  Without a key, everything else works.
- **TikTok and Instagram change often.** Imports from there can stop working until the
  next update.

## ⚠️ Home network only

Dogear has **no login**. Anyone who can reach it can read, change and delete
everything. Don't forward a port to it, and don't make it reachable from the internet.
A reverse proxy inside your home network is fine.

To use it away from home, take [Tailscale](docs/https.md#tailscale), or another tool
that asks for a login before anything reaches Dogear. What Dogear does and doesn't
protect against is in [SECURITY.md](SECURITY.md).

## Your responsibility

You run Dogear yourself, so these are your decisions, and your risk:

- **Where it runs and who can reach it.** If you make it reachable from outside, how you
  protect it is up to you.
- **Your data.** You make the backups, and you keep them safe. They can hold your keys.
  See [Your data](docs/data.md).
- **Your keys and accounts**, also what Google may charge if you turn on billing.
- **What you import.** Follow the terms of the platforms and respect copyright.

The author has no access to your installation and accepts **no liability** for lost or
leaked data, costs or any other damage. See the [disclaimer](#disclaimer).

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

This is **browser-only mode**. To install Dogear on Android phones and to share links
from them, it needs [HTTPS](docs/https.md): with a free name from DuckDNS, a domain at
Cloudflare, your own certificate, a reverse proxy or Tailscale. None of these ways opens
your network to the internet, and your recipes stay when you change to one.

**More ways to install it**, what each needs and its downsides are in
[Installing Dogear](docs/install.md): Docker, a Home Assistant app, or from source.

[![Show Dogear in Home Assistant](https://my.home-assistant.io/badges/supervisor_app.svg)](https://my.home-assistant.io/redirect/supervisor_app/?app=56fa3cb5_dogear&repository_url=https%3A%2F%2Fgithub.com%2FTZdybel%2Fdogear)

## Guides

| | |
|---|---|
| [Installing Dogear](docs/install.md) | What you need, and the ways to run it |
| [HTTPS](docs/https.md) | Installing Dogear on Android phones |
| [iPhone](docs/iphone.md) | Dogear on the Home Screen of an iPhone, and in its share menu |
| [Using Dogear](docs/manual.md) | Everyday use, shopping lists, failed imports |
| [Gemini](docs/gemini.md) | The key, limits, costs and what is sent to Google |
| [Configuration](docs/configuration.md) | All variables and options |
| [Your data](docs/data.md) | Backups, updates, moving and restoring |
| [Home Assistant app](dogear/DOCS.md) | Its options |
| [How it works](docs/how-it-works.md) | From a link to a recipe |
| [Security](SECURITY.md) | What Dogear protects against, and what not |
| [Changelog](dogear/CHANGELOG.md) | What is new |

## Your data

Everything is in one data folder. How to back it up, update, move and restore it is in
[Your data](docs/data.md).

## Settings

Most things are set in the app. The rest is in [Configuration](docs/configuration.md).

## Questions, bugs and contributing

- **Questions and feedback:** [Discussions](https://github.com/TZdybel/dogear/discussions)
- **Bugs and ideas:** [Issues](https://github.com/TZdybel/dogear/issues)
- **Security problems:** [report them privately](SECURITY.md#reporting-a-problem)
- **Code, documentation or another language:** [CONTRIBUTING.md](CONTRIBUTING.md)

Dogear is a hobby project of one person, so an answer can take a while.

**Made with AI:** most of the code and documentation was written with Claude, an AI
assistant. One person decides what is built and tries it at home, and automatic tests
and security scans run on every change.

## Disclaimer

Dogear is provided **as is, without warranty of any kind**. The author accepts **no
liability** for any damage or loss arising from its use, and it is **not guaranteed to
be secure**. You are responsible for following the terms of service of the platforms you
save links from and for respecting copyright. The AI can make mistakes: check every
draft. Calories are estimates and no dietary advice. Bring your own API key and follow
Google's terms for it. Dogear is not affiliated with TikTok, Instagram, Google or Home
Assistant.

## Licence

[MIT](LICENSE). Dogear is built from the work of others, such as Go modules, htmx, two
fonts and food data of the USDA, and its image has yt-dlp in it. Their licences are in
[THIRD_PARTY_LICENSES.txt](THIRD_PARTY_LICENSES.txt).
