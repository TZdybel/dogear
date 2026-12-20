# Dogear

Your household's cookbook. Share a link from TikTok, Instagram or Chrome and get
a recipe draft in Polish, or write recipes by hand. Rate them and find them
again.

**Home network only.** Dogear has no login. Never expose it to the internet.

Dogear runs on its own port and does not depend on Home Assistant. Ingress only
serves the small page that leads from Home Assistant to Dogear's address.

## Before you start

1. **DNS record.** In Cloudflare, add an **A** record for Dogear's name (for
   example `dogear.example.com`) pointing to this Home Assistant machine's
   home network address. Set *Proxy status* to **DNS only** (grey cloud).
   Give the machine a fixed address in your router.
2. **Cloudflare API token.** Cloudflare → *My Profile* → *API Tokens* →
   *Create Token* → *Create Custom Token*:
   - Permissions: **Zone · DNS · Edit** and **Zone · Zone · Read**
   - Zone Resources: **Include · Specific zone · your domain**

   Dogear uses it only to write a short-lived TXT record that proves to Let's
   Encrypt that you own the domain. Nothing needs to reach this machine from
   the internet.
3. **Gemini API key** (for importing recipes). In
   [Google AI Studio](https://aistudio.google.com/) create a key in its own
   Google project **without billing**. Then nothing can be charged: when the
   free limit is reached, imports wait. Without a key, Dogear only saves links.

   Dogear sends the text of posts, pages and pasted recipes to Google, and whole
   videos if they have to be watched or if you upload them. On the free tier
   Google may use all of it to improve its products. Don't upload anything
   private.

   To estimate calories, Dogear also sends the names of ingredients that it
   doesn't know, from all recipes, also those written by hand. To scale
   recipes, it sends the names of ingredients that are counted, such as eggs.
   Nothing else of those recipes is sent.

## Configuration

| Option | Meaning |
|---|---|
| `domain` | Dogear's address, such as `dogear.example.com`. Required. |
| `builtin_https` | Get a trusted certificate automatically. Turn off only if your own reverse proxy handles HTTPS. |
| `cloudflare_api_token` | The token from above. Required with built-in HTTPS. Never logged. |
| `gemini_api_key` | The key from above. Never logged or shown. |
| `gemini_model` | Optional. Another Gemini model than the one Dogear was tested with. |
| `acme_email` | Optional contact address for Let's Encrypt. |
| `language` | Interface language: `en` or `pl`. |
| `timezone` | Optional. Defaults to Home Assistant's time zone. |

**Network:** the port Dogear is reached on. With **443** the address has no
port (`https://dogear.example.com`). Phones install the app for the exact
address including the port, so choose it before installing on phones.

## First start

Start the app and open the *Log* tab. Within about two minutes you should see
`certificate obtained`. If you see an error about Cloudflare, check the token
and the zone it is limited to.

**Open Web UI** on the app's page leads to Dogear at `https://<your domain>`. You
have to be in your home network, also if Home Assistant works from elsewhere.

## Install on Android

On each phone, open `https://<your domain>` in Chrome, then ⋮ → *Add to home
screen* → **Install**. If Android asks about access to devices on the local
network, allow it. Dogear then appears in the share menu of other apps.

## Using Dogear

- **Share** a link to Dogear, or paste a link or the whole text of a recipe
  under **+**. You can close Dogear, the import goes on.
- **To review** shows how it went. Check a finished draft against the original
  text and save it. Only then is it in the cookbook.
- If a post's description is not the whole recipe, Dogear watches the video too.
  That takes about half a minute longer.
- A dashed line and the word "guessed" mark amounts that nobody stated. A dotted
  line and "from the video, check" mark what was said or shown in the video, with
  the words. The AI can mishear, so compare them. Change or confirm a marked line.
  The mark stays until someone does.
- Links and posts that were saved with an older version wait for a tap on
  *Import* or *Watch the video*.
- *Upload a video* takes a saved video or a screen recording of up to 200 MB, for
  a link that could not be imported or under **+**.
- *Write by hand* under **+** opens an empty recipe. Only the name is required.
  Type one ingredient per line, such as "2 tbsp butter", or paste a whole list.
- **Nutrition** on a recipe page is an estimate of calories, protein, fat and
  carbohydrates, for one serving or, without a number of servings, for the whole
  recipe. It says what is not counted and whether amounts are guessed. *How this
  was calculated* shows every ingredient. Foods that Dogear doesn't know are
  looked up by the AI, usually within a minute. It is no dietary advice.
- Next to *Ingredients* on a recipe page, **−** and **+** change the number of
  servings, and the amounts change with it. A recipe without a number of
  servings offers ×½ to ×3 there. Nothing is saved, and amounts inside the steps
  stay as written.
  Names that change with the number, such as "3 jajka" and "6 jajek", are looked
  up by the AI, usually within a minute; until then the line reads "jajko: 6".
- The folded corner shows the rating. Tap it on a recipe page to rate, or rate
  a draft before you save it. From 8 up a corgi looks over the corner, happier
  for a 9 and a 10.
- Deleted recipes stay in the trash for 30 days.
- The same link can't be imported twice. If its recipe is in the trash, Dogear
  offers to restore it. Once it is gone from there, the link can be imported again.
- Drag and zoom a picture on its plate in the form. The cookbook shows exactly
  that part.
- *Settings* (the gear on the first page) has the export: one ZIP with
  everything. *Load a ZIP* next to it adds what is missing from such a file.
- Pictures can be JPEG, PNG or WebP. If a phone saves photos as HEIC, set its
  camera to JPEG. Dogear stores a smaller copy without the photo's location.

## When an import fails

The link is always kept. *Upload a video*, *Paste text* and *Write by hand* are
ways out.

| Message | What to do |
|---|---|
| The platform does not let Dogear in | Dogear tries again after 1 and 10 minutes. If it keeps failing, an update may help: TikTok and Instagram change often. |
| The platform shows this post only after logging in | Save the video in the TikTok or Instagram app, or record the screen, and upload it. Or copy the description and paste it. |
| The video was not checked | The draft comes from the description alone. Tap *Try the video again*, upload the video, or check the draft as it is. |
| There is not enough free disk space for the video | Free some space. Dogear leaves at least 500 MB free for Home Assistant. |
| The AI is busy, or the limit is used up | Nothing. Dogear goes on by itself at the time shown. |
| Google does not accept the Gemini API key | Check `gemini_api_key`. A new key can take a minute to work. |

## Data and backups

Everything Dogear stores is in the app's data folder, which Home Assistant
backups include: the database, the `pictures` folder and the `snapshots` folder.
Videos that are waiting to be watched are left out. The app is stopped briefly
during a backup so the database is copied whole. An import that is cut off by
that starts again.

**A backup contains secrets:** both keys from the configuration, and the private
key of the certificate. Encrypt it if it leaves your home.

Dogear also copies its database once a day into `snapshots` and keeps seven. The
[README](https://github.com/TZdybel/dogear#your-data) tells how to go back to one
of them, and how to open a backup on another computer.

**Uninstalling the app deletes its data.** Make a backup first. An export from
*Settings* can be loaded again as well, but it holds only recipes, links and
pictures, not the configuration.

Make a backup before every update. An older version cannot open data that a
newer one has changed.
