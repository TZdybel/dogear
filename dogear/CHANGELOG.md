# Changelog

## 1.9.1

Changed:

- **Android's back button** does the same as the arrow in Dogear: it leads one level up, such
  as from a shopping list to its recipe and then to the cookbook. Before, it went back to
  pages that you had already left, and after a change in the settings to the settings again.
- After saving a draft, the arrow leads back to *To review*, where the next one may wait.

## 1.9.0

**No action needed for this update.** The database keeps its format.

New:

- **Cooking mode:** *Cook*, above the steps of a recipe, shows one step at a time in large
  letters, with the ingredients one tap away. It keeps the screen on, which needs HTTPS.
- **Timers:** a step such as "simmer for 20 minutes" has a button that starts a timer.
  Several can run at once, and they stay in sight on every page. A timer rings while Dogear
  is open and the screen is on. If you lock the phone or open another app, it may not ring:
  see [Cooking mode and timers](https://github.com/TZdybel/dogear/blob/master/docs/manual.md#cooking-mode-and-timers).

Changed:

- **A website in which no recipe was found** can be read again, with *Try again* or by adding
  its link once more.

## 1.8.1

**Before this update:** make a Home Assistant backup, because it changes the database and an
older version can't open it afterwards.

New:

- **Recipes from photos:** *Add* → *Recipe from photos* reads a page of a cookbook, a
  handwritten recipe or a screenshot, with up to five photos for one recipe. The draft shows
  the photos, so that you can compare the amounts. They are deleted when you save the recipe.
- **Share photos to Dogear** from the gallery of an Android phone. It can take a few days
  until an installed Dogear shows up there; installing it again is quicker. Links are shared
  as before.
- **HEIC pictures**, the format of iPhone photos, work everywhere: for recipes from photos
  and as the picture of a recipe.
- **Search by ingredient:** the search of the cookbook finds recipes by what is in them
  too, below those with the word in their name. It knows the forms of words: "dynia" finds
  "300 g dyni", and "egg" finds "2 eggs", but not "eggplant". Several words, such as
  "chicken, rice", find the recipes that have all of them.

Changed:

- **Shared links arrive sooner** on Android: Dogear no longer waits about five seconds
  before it takes a link.

Version 1.8.0 was never published: a test stopped it. Everything planned for it is here.

## 1.7.0

**No action needed for this update.** The database keeps its format.

New:

- **Change the shopping list before you send it:** the pencil changes or removes a line,
  and *Add an item* adds what the recipe doesn't have. This counts only for that list. The
  recipe stays as it is.

Changed:

- *How this was calculated*, under the calories, shows the same amounts and units as the
  ingredients, also for more or fewer servings.
- The guide for sharing from an iPhone follows iOS 27.

Fixed:

- One turkey fillet counts as 200 g in the calories, not as a whole breast.
- On iPhones, Backspace in an empty line of the form goes to the line above.

## 1.6.0

**No action needed for this update.** The database keeps its format.

New:

- **A new look:** orange instead of green, square pictures instead of plates, and a new
  typeface for titles. A recipe page glows in the colours of its picture, and the corgi
  looks over it. The app icon has an orange background. On an installed phone it can take
  a few days until the new icon shows.
- **The corgi fetches your recipe:** share a link, and under *To review* she runs after a
  ball while Dogear reads the post or watches its video. She comes back with the recipe in
  her mouth, or stands sadly in front of a fence if it didn't work. She keeps still on
  phones and computers that are set to show less motion.
- **One bar for everything:** search, *Add*, *To review* and *More* are at the bottom of
  every page on a phone, and at the top on a computer. The theme, the trash and the
  settings are under *More*.
- **More recipes on a screen:** three in a row on phones, and on computers as many as
  the window has room for, with the time that each one takes.
- **Room on computers:** picture, ingredients and steps are next to each other, and so are
  the form and the original text.
- **Incomplete calories are easy to see:** a dashed ring, the word *Incomplete* and a box
  that says what is missing. The other rings show how much of the calories comes from
  protein, fat and carbohydrates.
- **Times and temperatures in the steps** are in colour.
- **The corgi explains a draft:** she says what the dotted and dashed lines mean, how many
  are left to check and what is missing.
- The shopping list says how many items are ticked.

Changed:

- The filter for ratings is the small icon next to the categories.
- In the form, the arrows and the cross of a line show only while you are in it. The
  picture and the original text are at the end of the form.
- Where you paste a recipe, Dogear now says that the text goes to Google.

Good to know:

- The cookbook now shows the whole square of a picture. Until now a round plate hid its
  corners, so on older recipes a bit of text can show there. To change it, edit the recipe
  and move or zoom the picture.

## 1.5.0

**No action needed for this update.** The database keeps its format.

New:

- **Recipes from other apps:** *Settings* → *Load a file* takes exports from Mealie,
  Paprika, Recipe Keeper, Tandoor, Nextcloud Cookbook and RecipeSage. All recipes go
  straight to the cookbook, with pictures, sections, ratings and notes, as far as the
  other app exports them. Recipes that you have already are left out. Loading can't be
  undone, so use *Download ZIP* first. The manual says
  [where the export is in each app](https://github.com/TZdybel/dogear/blob/master/docs/manual.md#bring-recipes-from-another-app).
- **Recipes for other apps:** *Settings* → *Download recipes* gives one file for Mealie,
  Tandoor and Nextcloud Cookbook. For a single recipe there is a link at the bottom of
  its page. This file is not a backup: *Download ZIP* still is.
- **iPhone:** a guide shows how to put
  [Dogear on an iPhone](https://github.com/TZdybel/dogear/blob/master/docs/iphone.md): on the Home Screen, and in the share menu through a
  Shortcut that you build once. The Shortcut was tried on a Mac and not yet on an iPhone.
  Please tell in [Discussions](https://github.com/TZdybel/dogear/discussions) how it goes.

Changed:

- *Load a ZIP* is now called *Load a file*, because not every export is a ZIP.
- If the connection breaks while a file is loaded, the page no longer says that nothing
  was added. Long messages stay on the screen for longer.

Fixed:

- The bar with *Save* below a draft stays on the screen on phones.

## 1.4.1

**No action needed for this update.** The database keeps its format.

Fixed:

- A link that you share, or a recipe that you save, is kept even if the app is closed
  right afterwards.
- An import could stay on "working" until a restart if its result could not be saved,
  for example because the disk was full. It now starts again by itself, and an uploaded
  video is kept until then.
- A crash while looking up foods or names no longer stops Dogear.
- Small picture files that would need a lot of memory are refused. Very large PNG
  pictures with 16-bit colour are refused too.
- The data folder can have "#", "?" and "%" in its path.

New:

- Before an update changes the database, Dogear copies it to
  `snapshots/before-update.db`. If that fails, it doesn't start and changes nothing.
- An older version refuses to open the database of a newer one, instead of risking
  damage.
- *Settings* → *Versions* links to the licences of everything that Dogear uses.
- A guide to [all ways of installing Dogear](https://github.com/TZdybel/dogear/blob/master/docs/install.md),
  and one about [backups and moving](https://github.com/TZdybel/dogear/blob/master/docs/data.md).

## 1.4.0

**Before this update:** make a Home Assistant backup. The database keeps its format,
and saved recipes are not rewritten. But some things look different afterwards:

- If Dogear is in English, new recipes come in English. Until now all drafts were in
  Polish. Saved recipes and waiting drafts keep their language.
- If Dogear is in English, it shows ounces, pounds and °F. *Settings* → *Units*
  switches to metric. In Polish it stays metric.
- Some calories change, and for some minutes a few foods can be missing in them,
  while Dogear asks Gemini about them once.

New:

- **English recipes:** Dogear writes recipes in English or Polish, whatever the
  language of the post. English recipes show calories at once for about 290 foods.
- **Units:** one setting shows all recipes, drafts and shopping lists in metric or
  imperial units, with the temperatures in the steps.
- **Cups and szklanki** are shown as weight or volume, with the original in brackets:
  "240 g flour (2 cups)", "300 g mąki (2 szklanki)".
- **Typing ingredients:** cups, ounces, pounds and fluid ounces are understood, also
  "half a cup of milk", "1 lb 4 oz" or "dwie i pół łyżki".
- **More languages** can be added with text files. A new guide explains how.

Changed:

- **Servings:** amounts in brackets change too, also in saved recipes. For twice as
  much, "6 yolks (110 g)" is "12 yolks (220 g)", and "2 cans (400 g)" is "4 cans
  (800 g)". Only what says that it is the size of one stays: "(400 g each)".
- **Shopping list:** no more brackets, so more lines are added together, such as
  soft and cold butter. The kind of a food stays, behind its name: "śmietana 18%",
  "chocolate, dark".
- **Imports:** the kind of a food is in its name and not in brackets. What is in
  brackets is translated too.
- **The form** shows the units that you chose. Lines that you don't touch stay as
  they were saved.
- **A szklanka of wheat flour** counts as 150 g, also for calories. Rye, whole wheat
  and rice flour change too.

Fixed:

- Oven temperatures such as "350 to 375 °F" or "350F/180C" were converted wrongly in
  some imports. Saved steps are not corrected: check recipes from American sources
  for steps like "350 do 190°C".
- Amounts such as "1,000 g" and "1 and 1/2 cups" were marked as guesses.
- Some foods had the calories or the weight of another one: oyster mushrooms, small
  tomatoes, baguettes, cooked rice, and US cups of pasta, grapes and quinoa.
- Times told in words, such as "half an hour", are recognised.

## 1.3.0

**Before this update:** make a Home Assistant backup, because it changes the
database and an older version can't open it afterwards. Then write down the options
`language`, `gemini_model`, `shopping_list_button`, `shopping_list` and `ha_url`.
They are not read any more. Set them again once, in Dogear under *Settings*.

- **Settings in the app:** language, shopping list, Home Assistant's address and the
  Gemini model change on the *Settings* page, for everyone at once and without a
  restart. Until you set them, Dogear is in English and sends no lists. Keys stay in
  the configuration.
- **Time zone:** Dogear takes the one of Home Assistant. The option `timezone` is
  gone.
- **No domain needed:** without one, Dogear opens in the browser at your home
  address. Phones can install it and share links to it only with HTTPS.
- **More ways to HTTPS:** a free name from DuckDNS (`duckdns_token`), or your own
  certificate files from Home Assistant's `ssl` folder (`certfile` and `keyfile`).
  Cloudflare works as before.
- **Certificates** also work where the network's DNS server answers only simple
  questions, as in some routers. Dogear then asks public ones.
- **Shopping list:** without HTTPS, *Copy* copies the ticked lines.
- **Lunch** is a new category in English.
- **Gemini model:** Dogear refuses a name that Google doesn't know. If Google drops a
  model later, the failed import says so.
- **New guides** for everyday use, HTTPS and Gemini are linked in the documentation.

For Docker without Home Assistant:

- There is a `compose.yaml` to start from.
- `DOGEAR_LANGUAGE`, `DOGEAR_GEMINI_MODEL`, `DOGEAR_SHOPPING_LIST_BUTTON`,
  `DOGEAR_SHOPPING_LIST` and `DOGEAR_HA_URL` are stored at the first start. After
  that, only the *Settings* page counts.
- `TZ` sets the time zone, and `DOGEAR_TIMEZONE` is gone.
- Dogear doesn't start if yt-dlp could read a file with a key. Mount such files
  inside `/private`.
- Behind nginx, loading a large copy needs a longer `proxy_read_timeout`.

## 1.2.2

- **Tori**, a new corgi drawn after a real dog, looks over the pages and is the
  app's icon. Like the first corgi, she has one ear folded over.
- *Settings* can switch back to **Dango**, the first corgi. Each phone keeps its
  own choice.

## 1.2.1

- **Shopping list:** *Share* has a postman corgi and is the only way to pass the
  list on: Android's share menu can also copy it. A browser without a share menu
  copies the list.
- *Send to Home Assistant* looks like Home Assistant: its blue and its logo.

## 1.2.0

Make a Home Assistant backup before this update: it changes the database, and an
older version can't open it afterwards.

- **Servings:** − and + next to *Ingredients* scale a recipe to another number of
  servings, or ×½ to ×3 when it doesn't give one. Amounts are rounded to what can
  be measured. Amounts inside the steps stay as written, and the page says so.
  Nothing is saved.
- **What is sent to Google for this:** names that change with the number, such
  as "3 jajka" and "6 jajek", are looked up by Gemini once each. Until then such
  a line reads "jajko: 6". Without a Gemini key, nothing is sent.
- **Shopping list:** *Add to shopping list* on a recipe page lists its
  ingredients at the same scale. Water, salt, pepper and what is "to taste"
  start unticked. Share or copy the rest to any app.
- **Shopping list in Home Assistant:** with the new `shopping_list` and
  `ha_token` options, the list can go to a Home Assistant to-do list or script.
  Dogear has no access to Home Assistant until you make a token for it. See
  *Shopping lists* in the documentation.
- `shopping_list_button` hides the button if you don't use shopping lists.
- **Rating a draft:** a draft can be rated before it is saved.
- Recipes rated 9 and 10 get a corgi of their own.

## 1.1.0

Make a Home Assistant backup before this update: it changes the database, and an
older version can't open it afterwards.

- **Nutrition:** a recipe page now estimates calories, protein, fat and
  carbohydrates, for one serving or for the whole recipe. It says if amounts are
  guessed and what is not counted. *How this was calculated* lists every
  ingredient. Calories that the author stated are shown next to it.
- **What is sent to Google for this:** Dogear knows about 290 foods itself. It
  sends the names of other ingredients to Gemini, once each, also from recipes
  written by hand and from those you already have. Nothing else of those recipes
  is sent. Without a Gemini key, nothing is sent.
- **A link is imported only once.** If its recipe is in the cookbook or in the
  trash, Dogear opens it or offers to restore it. Before, a recipe from the trash
  could end up in the cookbook twice.
- **To review** shows only what still waits for something.

## 1.0.4

- A recipe that you move to the trash no longer comes back under **To review**.
  Restore it from the trash, or share its link again to import it anew.
- No more blue box when you tap a button or a link.
- The bar at the bottom no longer jumps in Chrome on Android when you change
  pages.

## 1.0.3

- **Open Web UI** now leads to Dogear also if you open Home Assistant at another
  address, such as your own domain. In 1.0.2 it could end up in Home Assistant
  again.

## 1.0.2

- **Open Web UI:** the button on the app's page in Home Assistant opens Dogear.
- Opening `http://` at Dogear's port leads to its `https://` address instead of
  an error.

## 1.0.1

- **Load a copy:** *Settings* can now read a downloaded ZIP back in. It adds what
  is missing and leaves everything else alone, so it is safe to use at any time.
  Copies made by 1.0.0 work too. They don't say how far a picture was zoomed in,
  so check the pictures you had placed yourself.

## 1.0.0

Make a Home Assistant backup before updating. Going back to 0.3.0 means
restoring that backup.

- **Dogear watches videos.** If a TikTok or Instagram post's description is not
  the whole recipe, Dogear downloads the video and the AI watches it: speech,
  captions and the cooking itself. That takes about half a minute longer.
- Amounts from a video are marked "from the video, check", with the words that
  were said. So are steps with a time or temperature. The AI can mishear: change
  or confirm them. Amounts from the description always win.
- **Upload a video** of up to 200 MB when a platform doesn't let Dogear in, or
  under **+**.
- If a video can't be downloaded, you still get a draft from the description. It
  says that the video was not checked.
- Posts that waited for their video are kept. Tap *Watch the video*, or *Watch
  all*.
- **Settings**, the gear on the first page: download everything in one ZIP.
- Dogear copies its database once a day and keeps the last seven copies.
- Servings and times appear in a draft only if the text names them.
- **Privacy:** whole videos now go to Google. Dogear deletes them there after the
  import. On the free tier Google may use them to improve its products.
- TikTok and Instagram change often. From now on, updates for them come as small
  new versions.

## 0.3.0

Make a Home Assistant backup before updating. Going back to 0.2.0 means
restoring that backup.

- **Share a link, get a recipe draft in Polish.** Works with TikTok and
  Instagram posts whose description holds the whole recipe, with recipe
  websites, and with pasted text in any language.
- **New setting:** `gemini_api_key`. Without it, links are only saved as before.
  Create the key in a Google project without billing.
- Drafts wait under **To review** and are not in the cookbook until you save
  them. The original text is one tap away.
- Amounts that are not in the source are marked as guessed, in the draft and on
  the recipe page, until you change or confirm them.
- Dogear can't watch videos yet. Posts whose description is not a whole recipe
  wait; *Paste text* lets you add what is missing.
- When a platform or the AI is busy, Dogear tries again by itself and says when.
- **+** now offers to paste a link or text, or to write by hand.
- Entries under **To review** can be removed, with undo.
- Links saved with earlier versions are kept. Tap *Import* to import one.

## 0.2.0

Make a Home Assistant backup before updating. Going back to 0.1.0 means
restoring that backup.

- **A cookbook you fill by hand:** recipes with a picture, categories,
  ingredients in sections, steps, servings and times. Only the name is
  required.
- Type ingredients one per line, such as "2 tbsp butter", or paste a whole
  list. Dogear stores amount, unit and name separately.
- Take a photo or pick one, then move and zoom it until it sits well on the
  plate.
- Search by any part of the name, also without Polish letters, and filter by
  category and rating.
- Rate a recipe from 0 to 10. The rating is on the recipe's folded corner.
- Notes, editable on the recipe page.
- Deleted recipes stay in the trash for 30 days.
- Shared links are now under **To review**. Links saved with 0.1.0 are kept.
- New look and a new icon. Light and dark follow the phone and can be changed.
  Phones that have Dogear installed keep the old icon until it is installed
  again.
- "Keep screen on" moved to the recipe page.
- Forms also work when Dogear is opened over plain HTTP.

## 0.1.0

- First version: installable on Android, appears in the share menu, and keeps
  a shared list of links.
- Trusted HTTPS certificate from Let's Encrypt through the Cloudflare DNS
  check, built in.
- Rejects requests from other websites and for other host names.
- "Keep screen on" switch.
- English and Polish interface.
