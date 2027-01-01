# How Dogear works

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
- Photos of a recipe take two steps. First Gemini only copies the text from them, word for
  word. Then the recipe is found in this text, as in any other. Dogear can't check the
  copy, so the draft shows the photos next to it. If Gemini refuses to copy a page of a
  printed book, Dogear asks for the recipe straight away. They are deleted once the recipe is saved.
- Every amount the AI claims to have read is looked up in the original text.
  What is not there is **marked as a guess** until a person confirms or
  changes it. Amounts from a video can't be looked up, and the AI can mishear.
  They are marked as well, with the words that were said. Amounts from the text
  always win.
- New recipes are in the language of the interface. A recipe that is saved keeps its
  own.
- One setting shows all recipes in metric or in imperial units. Dogear converts them
  itself, with its own tables, and not the AI. Cups and the Polish szklanka become a
  weight, or a volume for liquids and for foods whose weight isn't known. The recipe's
  own measure stays in brackets: "240 g flour (2 cups)" or "8½ oz flour (2 cups)". Only
  if an imported recipe has a US cup of a food that the tables lack, Dogear takes the
  AI's weight and marks it as a guess.
- A draft is not in the cookbook until someone saves it.
- [Recipes from another app](manual.md#bring-recipes-from-another-app) don't go through the
  AI. Dogear reads the file that the other app exported, and the recipes are in the cookbook
  at once. How they were in the other app stays in the original text.
- Ingredients are typed as one line and stored as amount, unit and name, next
  to the original wording.
- The recipe page estimates calories, protein, fat and carbohydrates. Dogear does
  the sums itself, with a table of about 290 foods from
  [USDA FoodData Central](https://fdc.nal.usda.gov/). Gemini is asked once about
  each food that the table lacks, and its answer is checked and remembered. The
  page says what is not counted and whether amounts are guessed. The units make no
  difference to it.
- The recipe page scales the amounts to another number of servings, or ×½ to ×3
  when the recipe doesn't give one. Amounts are rounded to what can be measured.
  Amounts inside the steps stay as written. Names of what is counted change with
  the number ("1 egg", "2 eggs", in Polish "3 jajka", "6 jajek"): Gemini is asked
  once for the forms of each name, and its answer is checked and remembered. Until
  then such a line reads "egg: 2".
- *Add to shopping list* on a recipe page lists its ingredients at the same
  scale and in the same units, with water, salt, pepper and what is "to taste"
  unticked. Lines of the same thing are added together. Lines can be changed,
  removed or added there, which changes nothing in the recipe. Share the ticked lines to
  any app, or send them to a Home Assistant script or to-do list.
- Uploaded pictures are shrunk and saved without location data. HEIC pictures are read by a
  second, short-lived Dogear with limits for memory and time.
- It is an installable web app with a
  [share target](https://developer.mozilla.org/en-US/docs/Web/Manifest/share_target),
  so Chrome on Android lists it in the share menu once installed, for links and for photos.
  Its service worker is empty: without one, Chrome would wait five seconds before it sends
  them. An iPhone sends links to the same address through a [Shortcut](iphone.md) and gets
  one sentence as the answer.
- For HTTPS, Dogear can get a certificate itself from Let's Encrypt, through
  DuckDNS or Cloudflare: it briefly writes a TXT record there, so your server never
  has to be reachable from the internet.
