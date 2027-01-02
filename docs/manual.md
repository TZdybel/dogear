# Using Dogear

This manual is for everyone at home, however Dogear was installed. How to install
it is in [Installing Dogear](install.md), and what phones need is in
[HTTPS](https.md).

- [Install it on a phone](#install-it-on-a-phone)
- [Everyday use](#everyday-use)
- [Cooking mode and timers](#cooking-mode-and-timers)
- [Units and cups](#units-and-cups)
- [Settings](#settings)
- [Bring recipes from another app](#bring-recipes-from-another-app)
- [Take recipes to another app](#take-recipes-to-another-app)
- [Shopping lists](#shopping-lists)
- [When an import fails](#when-an-import-fails)

## Install it on a phone

**On an Android phone** this needs [HTTPS](https.md). In browser-only mode, open Dogear
in the browser instead.

On each phone, open Dogear's address in Chrome, then ⋮ → *Add to home screen* →
**Install**. If Android asks about access to devices on the local
network, allow it. Dogear then appears in the share menu of other apps.

**On an iPhone,** add Dogear to the Home Screen in Safari. To have it in the share menu too,
set up a Shortcut once. [Dogear on an iPhone](iphone.md) has all steps for both.

You have to be in your home network, unless you use
[Tailscale](https.md#tailscale).

## Everyday use

- **The bar** has the search, **+** to add a recipe, *To review* with a corgi as postman,
  and *More* with the theme, the trash and the settings. It is at the bottom of a phone
  and at the top of a computer.
- **The cookbook** can be narrowed down to a category, in the line at the top, and to a
  rating, with the small icon next to it. A dot on the icon tells that a rating is picked.
- **The search** looks at titles and ingredients, in any form of a word and without
  accents: "egg" finds "2 eggs", but not "eggplant". Recipes that only have it in their
  ingredients stand below the others. With more words, such as "chicken, rice", a recipe
  must have all of them. Type the words in the language of the recipe.
- **Share** a link to Dogear, or paste a link or the whole text of a recipe
  under **+**. It can be in any language: the draft is in the one that is set under
  [Settings](#settings). You can close Dogear, the import goes on.
- **To review** shows how it went. Check a finished draft against the original
  text and save it. Only then is it in the cookbook. While Dogear reads a link, the
  corgi runs after a ball, a blue one with a play sign when it watches the video. She
  comes back with the recipe in her mouth. If it didn't work, she stands sadly in front
  of a fence. If your phone or computer is set to show less motion, she keeps still.
- If a post's description is not the whole recipe, Dogear watches the video too.
  That takes about half a minute longer.
- A dashed line and the word "guessed" mark amounts that nobody stated. A dotted
  line and "from the video, check" mark what was said or shown in the video, with
  the words. The AI can mishear, so compare them. Change or confirm a marked line.
  The mark stays until someone does. The corgi above a draft counts what is left.
- Links and posts that were saved with an older version wait for a tap on
  *Import* or *Watch the video*.
- *Upload a video* takes a saved video or a screen recording of up to 200 MB, for
  a link that could not be imported or under **+**.
- *Recipe from photos* under **+** reads a page of a cookbook, a handwritten recipe or a
  screenshot. One recipe can have up to five photos, such as two pages: add them in the
  order in which to read them. An installed Dogear on Android also takes photos from the
  share menu of the gallery. The draft shows the photos, above the form on a phone and next
  to it on a computer. **Compare the amounts with them**: Dogear can't check what the AI
  read on a photo, and doesn't mark it. When you save the recipe, the photos are deleted.
  The text that the AI copied stays under *Original text*. With a printed book the AI
  sometimes refuses to copy the page. Then Dogear asks only for the recipe, and there is no
  original text, and no number of servings or times.
- *Write it by hand* under **+** opens an empty recipe. Only the name is required.
  Type one ingredient per line, such as "2 tbsp butter", or paste a whole list. A line
  that Dogear doesn't understand stays as you typed it. The arrows and the cross of a
  line show when you are in it.
- **Nutrition** on a recipe page is an estimate of calories, protein, fat and
  carbohydrates, for one serving or, without a number of servings, for the whole
  recipe. The rings show how much of the calories comes from each of the three. *How this
  was calculated* shows every ingredient in the amounts of the recipe, also for more or
  fewer servings. It is no dietary advice.
- If something is missing from this estimate, its ring is dashed, the word *Incomplete*
  stands in place of *Calories*, and a box says what is missing. Foods that Dogear doesn't
  know are looked up by the AI, usually within a minute. Without a key for the AI they
  are not counted.
- Next to *Ingredients* on a recipe page, **−** and **+** change the number of
  servings, and the amounts change with it. A recipe without a number of
  servings offers ×½ to ×3 there. Nothing is saved, and amounts inside the steps
  stay as written.
  Names that change with the number, such as "1 egg" and "2 eggs", are looked up by
  the AI, usually within a minute; until then the line reads "egg: 2".
- **Add to shopping list**, below the ingredients, lists them at
  the same number of servings. Water, salt, pepper and what is "to taste" start
  unticked. Untick what you have, change or add lines if you like, then share the rest
  to any app (the share menu can also copy it), or send it to Home Assistant. See
  [Shopping lists](#shopping-lists).
- The folded corner of a picture shows the rating. Tap it on a recipe page to rate, or
  rate a draft before you save it. From 8 up the corner is orange. The corgi that looks
  over the picture is sad up to 4 and has stars in its eyes for a 10.
- Times and temperatures in the steps are in colour, to find them quickly while cooking.
- Deleted recipes stay in the trash for 30 days.
- The same link can't be imported twice. If its recipe is in the trash, Dogear
  offers to restore it. Once it is gone from there, the link can be imported again.
- Drag and zoom a picture in its square in the form. The cookbook shows exactly
  that part. A recipe without a picture has a corgi instead.
- Pictures can be JPEG, PNG, WebP or HEIC, the format of iPhone photos. A HEIC photo can
  have up to 25 megapixels. Dogear stores a smaller copy without the photo's location.

## Going back

The arrow on a page and the back button of Android do the same: they lead one level up, from
a shopping list to its recipe and from there to the cookbook. They never open a form again that
you saved, or a page that you left. From the cookbook, the back button leaves Dogear.

If you share something and Dogear was not open, the back button leads to the app that you
shared from, and the arrow to the cookbook.

## Cooking mode and timers

**Cook**, next to the heading of the steps on a recipe page, shows one step at a time in large letters, for a phone that lies
next to the stove.

- **Next** and the arrow back stay in the same place. On a computer the arrow keys work too.
- **Ingredients** opens the list, for the number of servings that you chose on the page.
- A step with a time has a button that starts a timer. For "40 to 45 minutes" it rings
  after 40. The button with the **+** gives it more time, as it fits the timer: 10 seconds
  for half a minute, 5 minutes for 40, and a quarter of an hour for two hours. Times over
  four hours have no timer.
- Several timers can run at once. They stand at the top of every page of Dogear, and a tap
  leads back to the step. To cancel one, go to its step.
- The cross, or the back button of Android, leaves cooking mode. The timers go on, and the
  recipe page offers to go back to the same step.

**When a timer rings, and when it may not:**

- It rings while Dogear is open on a screen that is on. Cooking mode and running timers keep
  the screen on, which needs [HTTPS](https.md). If that is not possible, for example while
  the phone saves battery, cooking mode says so.
- **If you lock the phone or open another app, it may not ring**, neither on Android nor
  on an iPhone: phones stop web pages that nobody sees. Once you are back, Dogear rings at once and says
  how long ago the time was up. For something that must not burn while you use the phone
  for other things, use the phone's own timer too.
- After you open another page of Dogear, tap it once anywhere: browsers allow no sound before.
- On Android the volume for media counts. An iPhone should ring even if it is muted, from
  iOS 17 on.
- Timers belong to one phone. Others at home don't see them.

## Units and cups

*Settings* → *Units* has two choices. Recipes, drafts, the form and shopping lists all
follow it:

| | Metric | Imperial |
|---|---|---|
| Weight | g, kg | oz, lb |
| Volume | ml, l | fl oz |
| Oven | °C | °F |

- **Cups** are always converted, because they differ from country to country. What the
  recipe says stays in brackets: "240 g flour (2 cups)" or "8½ oz flour (2 cups)". The
  same goes for the Polish szklanka: "300 g mąki (2 szklanki)". The brackets follow the
  number of servings.
- **Other brackets** follow the number of servings too. "6 egg yolks (110 g)" becomes
  "12 egg yolks (220 g)". So does the size of a can or a pack: "2 cans tomatoes (400 g)"
  becomes "4 cans tomatoes (800 g)". Only if the brackets themselves say that it is the
  size of one, they stay: "2 cans (400 g each)". An amount that Dogear can't work out is
  left out until you go back to the servings of the recipe.
- An American cup has 240 ml and a szklanka 250 ml. What a cup of a food weighs is a
  typical value. If Dogear doesn't know it, the page shows ml or fl oz.
- Spoons, pinches and pieces stay as they are. So do very small weights, such as 7 g of
  yeast.
- **In steps**, only temperatures change. If it isn't clear whether "20°C" is a
  temperature or a difference, it stays as it was written, and so do amounts such as "200 g
  of flour".
- You can type in any units, whatever is set: "8 oz cream cheese" becomes "225 g cream
  cheese". A "cup" in an English line is the American one.
- Changing the setting doesn't change saved recipes, only how they are shown.

**In the form:**

- Lines and steps that you don't touch stay exactly as they are saved, also if you
  change the units.
- If you change the weight in "240 g flour (2 cups)", the cups go. If you change the
  cups, the weight follows. If you change both, both stay as you typed them.

## Settings

The gear in the bar opens *More*, and there are the *Settings*. Unless it says otherwise, a change
counts at once and **for everyone at home**.

- **Language**: English or Polish, for the interface and for new recipes, whatever the
  language of the post. Saved recipes and drafts that wait keep theirs.
- **Units**: metric or imperial. See [Units and cups](#units-and-cups). Until someone
  chooses, English has imperial units and Polish metric ones.
- **Shopping list**: whether recipe pages have *Add to shopping list*, and where in
  Home Assistant a list can be sent. See [Shopping lists](#shopping-lists).
- **Imports**: another Gemini model. Leave it empty for the one that Dogear was
  tested with. Dogear asks Google whether the model exists before it saves the name.
- **Corgi**: *Tori*, the newer drawing, or *Dango*, the first one, looks over the
  pages and is the "o" in the name. Each phone keeps its own choice.
- **A copy of everything**: *Download ZIP* gives one file with all recipes, links
  and pictures. *Load a file* adds what is missing from such a file. It also takes
  [recipes from another app](#bring-recipes-from-another-app).
- **Recipes for another app**: *Download recipes* gives a file that other apps can load.
  See [Take recipes to another app](#take-recipes-to-another-app).

Keys, the domain, HTTPS and the time zone are not on this page. They are set where Dogear is
started: see [Configuration](configuration.md) or, in Home
Assistant, the app's *Configuration* tab.

## Bring recipes from another app

Dogear reads the exports of [Mealie](https://mealie.io),
[Paprika](https://www.paprikaapp.com), [Recipe Keeper](https://recipekeeperonline.com),
[Tandoor](https://tandoor.dev),
[Nextcloud Cookbook](https://apps.nextcloud.com/apps/cookbook) and
[RecipeSage](https://recipesage.com). The recipes go straight to the cookbook, without the AI
and without a review. They are not translated.

1. **In Dogear**, open *Settings* and tap *Download ZIP*. Loading can't be undone, and
   this file has everything as it was before.
2. **In the other app**, export your recipes:

   | App | Where the export is |
   |---|---|
   | Mealie | Open your profile, then *Manage Data* → *Recipes*, and choose *Export All*. Download the file under *Data Exports*. Mealie keeps it for one day. For a single recipe, *Download* in its menu is enough. |
   | Paprika | On a phone: *Settings* → *Export Recipes*. On a computer: *File* → *Export*. Choose *Paprika Recipe Format*, not HTML, and in Paprika 4 *All Cookbooks*. The file ends in `.paprikarecipes`. On Android it is in *Downloads*. |
   | Recipe Keeper | *Settings* → *Import/Export*. Under *Export recipes to*, choose *Recipe Keeper .zip file*. |
   | Tandoor | *Settings* → *Export*. Choose the type *Tandoor*, tick *All Recipes* and tap *Export*, then *Download* within 10 minutes. |
   | Nextcloud Cookbook | In *Files*, download the folder with the recipes. It is called *Recipes*, in your language, unless you chose another one. It arrives as a ZIP. |
   | RecipeSage | *Settings* → *Export* → *Export to JSON-LD (.json)*. |

   The ways in Paprika, Recipe Keeper and RecipeSage are from descriptions and were not
   tried in the apps. If one is different, please
   [open an issue](https://github.com/TZdybel/dogear/issues).

3. **In Dogear**, tap *Load a file* on the *Settings* page and choose the file as it is,
   without unpacking it. The button also takes the `.json` of RecipeSage. Dogear finds out
   which app it is from. With many pictures this takes a few minutes. It goes on if you
   close the page after the file was sent.

A file can have up to 1 GB and 2,000 recipes. If yours has more, export the recipes in
several parts, such as 500 at a time.

**What comes along:** the name, picture, ingredients with their sections, steps, times,
servings, source link, notes and the author's calories, as far as the other app has them in
its export. 5 stars become a 10. Categories and tags are taken over if Dogear has such a
category, as for "Breakfast", "Main course" or "Zupy". Ingredients are read like typed
ones, and a line that Dogear doesn't understand stays as it was. Of a time such as "10-15
minutes", the higher number counts. A time or servings that Dogear can't read, such as
"overnight" or "4-6", stay empty. If the export has the date of a recipe, the cookbook
sorts it by that date.

**What is in the original text:** at the bottom of the recipe, *Original text* shows the
description, ingredients and steps as they were in the other app, and what has no place of
its own in Dogear, such as the yield, all categories and tags, and nutrition.

**Loading twice is safe.** A recipe that is here already is left out, also if it was changed
or is in the trash. A recipe is known by its source link. If it has none, its name decides:
"Pancakes" isn't added if there is another recipe with this name. Give one of them another
name before you export, and both are there.

**Links under *To review*** are closed if a loaded recipe has the same source, together with
their drafts.

If the message says that some recipes could not be read, Dogear's log has their names. The
other recipes are there.

### From Mealie

Tools, substitutes and comments are in the original text.

**What stays behind:** attachments, the timeline, timers and favourites. Meal plans,
shopping lists and cookbooks are not in Mealie's export. A full backup of Mealie is
something else than the export, and Dogear can't read it.

### From Paprika

Each line is an ingredient or a step. A line that ends in a colon, such as "For the sauce:",
starts a section, and so do `# Sauce` and `**Sauce**`. Among the steps it becomes the title
of the next one. Numbers before the steps are taken off, because Dogear has its own. Some
amounts stay as written and don't change with the servings, because they could be read
wrong: "1.000 g", which is a kilogram or a gram, and "2 bis 3 EL". The difficulty and the nutrition are in the original text.

**What stays behind:** all pictures but one, favourites, and from Paprika 4 the cookbooks and
the *Nutrition Facts* table. Meal plans, groceries and the pantry too. If the export has only
Paprika's small preview of a picture, the picture is small here as well.

Dogear was tested with exports of Paprika 3. If one from Paprika 4 doesn't load, please
[open an issue](https://github.com/TZdybel/dogear/issues).

### From Recipe Keeper

Courses, categories and collections are compared with Dogear's categories. A line that ends
in a colon or is bold starts a section. Steps and amounts are read as described for
[Paprika](#from-paprika).

**What stays behind:** all pictures but the first, and favourites. The file has no dates, so
these recipes are at the top of the cookbook.

### From Tandoor

If several steps have ingredients, each named one becomes a section, and so do headings
between ingredients. The waiting time becomes the cooking time. Amounts inside the text of a
step are written out and don't change with the servings.

**What stays behind,** because it isn't in the export: ratings, comments, dates, books, meal
plans, shopping lists, files and recipes inside a step, and recipes that only point to a
file such as a PDF. These recipes are at the top of the cookbook too. In Dogear's log, an
unreadable recipe has its number in Tandoor: `12.zip` is the one with 12 in its address.

### From Nextcloud Cookbook

`## Sauce` among the ingredients starts a section, and among the steps it becomes the title of
the next one. Lines are read as described for [Paprika](#from-paprika). Most ratings in these
files are not yours: they are the average of the website that a recipe came from. They go into
the original text, together with the tools and the total time.

### From RecipeSage

`[Sauce]` starts a section. RecipeSage has no cooking time, so only the total time is there, in
the original text. The person or website that a recipe is from is there too.

**Pictures** come along if you host RecipeSage yourself. An export of recipesage.com has only
links to them, and Dogear doesn't follow these.

Dogear was not tested with a real export of RecipeSage. If yours doesn't load, please
[open an issue](https://github.com/TZdybel/dogear/issues).

### From other apps

Dogear also reads other `.json` files with recipes in the format of
[schema.org](https://schema.org/Recipe), and ZIP files with a `recipe.json` for each recipe.

As far as we know, ReciMe, Samsung Food and BigOven can't export all recipes into one file
(looked up in December 2026). For these and other apps, [share](#everyday-use) the link of a
recipe with Dogear, or copy its text and paste it.

## Take recipes to another app

*Settings* → *Download recipes* gives a ZIP file with all recipes and their pictures. For a
single recipe, tap *Download for another app* at the bottom of its page. The file has the
layout of Nextcloud Cookbook and the open format of [schema.org](https://schema.org/Recipe).

**It is not a backup and not the way to another Dogear.** The trash, drafts and links
under *To review*, ratings, the original text and the marks of amounts that nobody checked
are missing. For both, use *Download ZIP*: see [Your data](data.md).

| App | How to load the file |
|---|---|
| Mealie | Open your profile, then *Data Migrations*, and choose *Nextcloud Cookbook*. |
| Tandoor | **+** → *Import* → *App* → *Nextcloud Cookbook*. |
| Nextcloud Cookbook | Unpack the file and copy the folders in it into the folder with your recipes. |

What to know:

- Your notes are in the file, as the description. Think of that before you send a recipe to
  someone.
- Amounts are metric, whatever the units in the settings are. A guess looks like any other
  amount.
- A recipe without servings says 1, because Tandoor needs a number.
- If several recipes have the same title, they get a number: "Pancakes" and "Pancakes (2)".
  Otherwise Mealie would drop one of them without a word.
- The names of sections are lines that begin with `##`. All three apps show them as headings.

What Tandoor leaves out:

- the picture, if the title has a character that can't be in the name of a folder, such as
  `/`, `:`, `?` or `"`
- the link and the times, if a recipe has neither a picture nor the author's calories
- notes of more than 500 characters
- everything, if there are more than about 1,000 recipes with pictures in the file

This was tried in December 2026 with Mealie 3.33, Tandoor 2.7 and Nextcloud Cookbook 0.11.

Dogear can load such a file again with *Load a file*, for example if someone sends you a
recipe.

## Shopping lists

*Add to shopping list* on a recipe page opens its shopping list. *Share* sends the
ticked lines to any app through the phone's share menu, which can also copy them.
In a browser without a share menu, and without [HTTPS](https.md), the button says
*Copy* and copies them.

The list is in the units of the setting and has no brackets: "200 g butter (soft)" is
"200 g butter". Only what says which kind to buy stays, behind the name: "250 g ground
beef (5% fat)" is "250 g ground beef, 5% fat". That is a percentage, a type of flour,
and words such as "dark", "smoked" or "unsalted" if nothing else stands with them. Words
such as "cold" and "softened" are left out, also in a name: "50 g cold butter" is "50 g
butter". The same food in two parts of a recipe becomes one line, if both have the same
name and kind, and amounts that can be added. Counted things, such as "2 eggs", stay
apart.

The pencil of a line lets you change it, such as "6 egg yolks" to "6 eggs". The check mark
then keeps what you wrote, and the bin removes the line. Enter keeps it too and goes on to
the next line. *Add an item* below the list is for what the recipe doesn't have, such as
"2 l milk", up to 30 items. All this counts only for the list that you share, copy or send
now. The recipe stays as it is, and when you open its list again, it is as it was.

If someone changes the ingredients of the recipe while the list is open, Dogear doesn't
send it to Home Assistant. It shows the new list instead. Check the ticks and send it
again. If only the units were changed, the list is sent as you see it.

### Send lists to Home Assistant

Dogear has no access to Home Assistant until you give it a token:

1. In Home Assistant, open your profile, then *Security*, and create a *Long-lived
   access token*.
2. Give it to Dogear. In a container, set `DOGEAR_HA_TOKEN` in `compose.yaml` and
   run `docker compose up -d`. In Home Assistant, put it into `ha_token` on the app's
   *Configuration* tab, save and restart the app.
3. In Dogear, open *Settings* → *Shopping list*. Under *Send it to Home Assistant*,
   enter the to-do list or script and Home Assistant's address, such as
   `http://192.168.1.10:8123`. If Dogear runs as a Home Assistant app, leave the
   address empty for `http://homeassistant:8123`.

The shopping list then has a button *Send to Home Assistant*.

**A token can do everything its user can.** Dogear uses it only for that one script
or list. But anyone in your home network can change the script, the list and the
address on the *Settings* page. If you don't trust everyone there that far, don't
give Dogear a token. More about it is in [SECURITY.md](../SECURITY.md).

What you can enter:

- **A to-do list** (`todo.…`), such as Home Assistant's own list, Bring!,
  Todoist or Google Tasks. Each ticked line becomes an item: the name, with the
  quantity as its description.
- **A script** (`script.…`), for any other list. It gets the variables `items`,
  `recipe` and `url`. Each item has a `name` ("flour"), a `quantity` ("500 g") and the
  whole line as `text`. If Dogear doesn't know the basic form of a name, as in "2 łyżki
  masła" typed by hand in Polish, the whole line is the `name`, with an empty
  `quantity`. Dogear waits until the script has finished and shows if it failed.

An example script that does the same as naming a to-do list. Change the action for
your own list:

```yaml
alias: Dogear shopping list
mode: queued
fields:
  items:
    description: Each item has a name, a quantity and the whole line as text.
  recipe:
    description: The recipe's title.
  url:
    description: The recipe's address in Dogear.
sequence:
  - repeat:
      for_each: "{{ items }}"
      sequence:
        - action: todo.add_item
          target:
            entity_id: todo.shopping_list
          data:
            item: "{{ repeat.item.name }}"
            description: "{{ repeat.item.quantity }}"
```

## When an import fails

The link is always kept. *Upload a video*, *Paste text* and *Write by hand* are
ways out.

| Message | What to do |
|---|---|
| The platform does not let Dogear in | Dogear tries again after 1 and 10 minutes. If it keeps failing, an update may help: TikTok and Instagram change often. |
| The platform shows this post only after logging in | Save the video in the TikTok or Instagram app, or record the screen, and upload it. Or copy the description and paste it. |
| The video was not checked | The draft comes from the description alone. Tap *Try the video again*, upload the video, or check the draft as it is. |
| No recipe found | For a website, tap *Try again* or add the link again: Dogear then reads the page once more. Or copy the recipe and use *Paste text*. |
| There is not enough free disk space for the video | Free some space. Dogear leaves at least 500 MB free for everything else. |
| The AI refused to read the photos | Google's AI sometimes does not do that with printed books. Try again, or type the text under *Paste text*. |
| The AI found no text on the photos | Take the photo from close by, in good light and without shadows. |
| Google doesn't have the Gemini model, or no longer offers it | Check the name under *Settings* → *Imports*, or empty the field. If it is empty already, update Dogear. Then try the import again. |
| The AI is busy, or the limit is used up | Nothing. Dogear goes on by itself at the time shown. |
| Google does not accept the Gemini API key | Check the key: `DOGEAR_GEMINI_API_KEY`, or `gemini_api_key` in Home Assistant. A new key can take a minute to work. |
