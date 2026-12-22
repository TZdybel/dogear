# Security

Dogear is built for a home network and **has no login**. Never expose it to the
internet.

## Reporting a problem

Please don't describe a security problem in a public issue. Use
[**Report a vulnerability**](https://github.com/TZdybel/dogear/security/advisories/new)
on this repository's *Security* tab: only the maintainer can read it. Dogear is a
hobby project, so an answer can take a while.

Only the latest version gets fixes.

## What Dogear protects against

- **Other websites** can't send it anything or read from it: requests from other
  origins and for any host name but its own are rejected, and pages allow no
  foreign scripts. In browser-only mode, without a domain, Dogear accepts IP
  addresses, `localhost` and names ending in `.local`, and nothing else. Another
  website could point its own name at your server, but it can't own any of these.
- **Links** can't reach devices in your home network: private addresses are
  blocked, also after redirects. Downloads have size and time limits.
- **yt-dlp** is a large program that talks to other people's servers. It gets
  only addresses of TikTok and Instagram posts, runs without a shell and in the
  image as a separate user who can't read Dogear's data or keys. Its connections
  go through a small proxy with the same address checks. A new version is taken
  over only if yt-dlp's authors signed it and it is three days old. Files that you
  mount into the container may be readable for it, so mount those with keys inside
  `/private`, a folder that is closed to it. If yt-dlp could read the private key
  of your own certificate, Dogear refuses to start.
- **Descriptions, web pages, videos and AI answers** are untrusted. Answers must
  fit a fixed format, are checked, and are shown as plain text. Uploaded videos
  are never opened by Dogear itself, only stored and passed on. Uploaded pictures
  are always decoded and saved again.
- **Your own recipes** stay at home, except for names of ingredients: those that
  Dogear doesn't know go to the AI, to estimate calories, and those that are
  counted, such as eggs, to learn how they change with the number when a recipe
  is scaled. Without a key for the AI, nothing is sent.
- **Home Assistant**, if you set up a shopping list, is reached through a
  connection of its own. It reaches only the address in the settings and follows
  no redirects. Dogear runs only the one script or adds to the one to-do list from
  the settings, and sends only lines it builds from the recipe itself: nothing in
  a request can choose another action. Dogear has no access to Home Assistant
  until you make a token for it; the Home Assistant app doesn't ask for any.
- **Keys** come from the settings only. They are never in logs, pages or the
  export. They are in backups of the data folder.

## What it does not protect against

- Anyone on your home network can read, change and delete everything, and send
  shopping lists to Home Assistant. The trash
  and the daily copies help after that.
- Without HTTPS, as in browser-only mode, others on your home network could also
  read along.
- Backups of the data folder hold the private key of a certificate that Dogear got
  by itself, and in Home Assistant all keys from the settings. Treat them as
  secrets.

Dogear comes [without any warranty](README.md#disclaimer).
