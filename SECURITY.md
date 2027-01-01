# Security

Dogear is built for a home network and **has no login**. Don't make it reachable
from the internet. If you want to use it away from home, put something with a login
in front of it: see the [README](README.md).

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
  `/private`, a folder that is closed to it. Unless you run the container as another
  user than root, Dogear refuses to start if yt-dlp could read a file with a key that
  the configuration names. It can't notice a second copy of such a file that you
  mount somewhere else.
- **Descriptions, web pages, videos and AI answers** are untrusted. Answers must
  fit a fixed format, are checked, and are shown as plain text. Uploaded videos
  are never opened by Dogear itself, only stored and passed on. Uploaded pictures
  are always decoded and saved again.
- **HEIC pictures** are films inside, and a small file can unpack to gigabytes. A second,
  short-lived Dogear reads each one. It gets only the file, none of the keys, at most 600 MB
  of memory and one minute, and in the image it runs as a user who can't read Dogear's data.
  The limit for memory works on Linux, so also in the image.
- **Files from other recipe apps** are untrusted too. Dogear limits how much it unpacks,
  never uses the names in them as paths and shows their texts as plain text. HTML in them
  is read only for its text. Their pictures are decoded and saved again, and nothing that
  they link to is downloaded.
- **Your own recipes** stay at home, except for names of ingredients: those whose
  calories or weight Dogear doesn't know go to the AI, with their unit, and those that
  are counted, such as eggs, to learn how they change with the number when a recipe
  is scaled. That includes recipes loaded from another app. Without a key for the AI,
  nothing is sent.
- **Home Assistant**, if you set up a shopping list, is reached through a
  connection of its own. It reaches only the address on the *Settings* page and
  follows no redirects. Dogear runs only the one script or adds to the one to-do
  list named there: a request to send a list can't choose another address or action.
  The lines come from the recipe, but people can change their text and add others
  before they send them. A script should treat it as text that anyone at home may have typed. Other
  websites can't send lists or change these settings, because their requests are
  rejected like all others.
  People at home can, see below. Dogear has no access to Home Assistant until you
  make a token for it; the Home Assistant app doesn't ask for any.
- **Keys** are set only outside the app: in environment variables, files or the
  Home Assistant app's configuration. No page shows or changes them. They are
  never in logs, pages or the export. In Home Assistant, backups of the data
  folder hold them.

## What it does not protect against

- Anyone on your home network can read, change and delete everything, and send
  shopping lists to Home Assistant. The trash and the daily copies help after that.
- Anyone on your home network can also change what is on the *Settings* page, for
  everyone. With a token for Home Assistant, that includes the address it is sent
  to and the script or to-do list it is used for. So they could run any script, or
  have the token sent to a device of their own and then do everything its user can.
  If you don't trust everyone on your network that far, don't give Dogear a token.
- Without HTTPS, as in browser-only mode, others on your home network could also
  read along.
- Backups of the data folder hold the private key of a certificate that Dogear got
  by itself, and in Home Assistant all keys from the settings. Treat them as
  secrets.

How you run Dogear, who can reach it and how you back it up is
[your responsibility](README.md#your-responsibility). It comes
[without any warranty](README.md#disclaimer).
