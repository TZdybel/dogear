# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

Dogear is a self-hosted cookbook for one household: share a TikTok, Instagram or web link from an Android phone and get a recipe draft in Polish or English to check and save. It is one Go binary with an embedded web interface and SQLite, shipped as a Docker image and a Home Assistant app. It has no login and is for home networks only.

## Commands

```sh
go test -race ./...                                     # all tests; they need no network, yt-dlp or API key
go test ./internal/draft -run 'TestName/subtest' -v     # one test
gofmt -l . && go vet ./...                              # CI fails on both
go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0 run   # the version CI uses
sh .github/coverage.sh 85                               # all tests, and fails if they reach less of the program, as in CI
go test ./internal/draft -run '^$' -fuzz FuzzAnswer -fuzztime 1m   # random input; weekly.yml runs all fuzz tests

# After changing a workflow, a shell script or app.js. CI fails on all of them.
go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.12
uvx zizmor@1.33.1 .github
shellcheck .github/*.sh .claude/scripts/*.sh
npx @biomejs/biome@2.6.12 lint --error-on-warnings web/static/app.js

# After changing internal/store/queries.sql or a migration. CI runs the same with "diff".
go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1 generate

# Run locally in browser-only mode, then open http://localhost:8080
DOGEAR_LISTEN=127.0.0.1:8080 DOGEAR_DATA_DIR="$(mktemp -d)" go run ./cmd/dogear
```

- Without `DOGEAR_DOMAIN`, Dogear runs in browser-only mode: plain HTTP, and only for IP addresses, `localhost` and names ending in `.local`. Any other host name gets a 421.
- With `DOGEAR_DOMAIN`, any other host name gets a 421 (or, for `/` without built-in HTTPS, a redirect to `https://<domain>/`), so `localhost` works only if it is the domain.
- Without `DOGEAR_GEMINI_API_KEY` there is no import worker and links are only saved. Real imports from TikTok and Instagram also need `yt-dlp` on the `PATH`.
- `go run ./tools/icons` draws the app icons. `go run ./tools/ytdlp` updates the yt-dlp version and checksums in the `Dockerfile`.

## Architecture

`cmd/dogear/main.go` wires everything: config, store, settings, folders for pictures, videos and snapshots, the import worker, the HTTP server, and an hourly loop for daily database copies and clean-up.

### Settings

- `internal/config` reads what Dogear needs to start, and all keys, from the environment or Home Assistant's options file. Keys are never set in the app.
- `internal/settings` holds everything else. The values are in the database and change on the Settings page while Dogear runs. Read them through `Current` for each piece of work, never once at the start. Environment variables only give them a first value.
- A new setting belongs in `internal/settings`: a `Key`, an entry in `All`, a rule in `Check`, a field in `Values`, and the form in `web/templates/trash.html`. It goes into `internal/config` only if Dogear can't start without it or if it is a key. Then it also needs `dogear/config.yaml` and `dogear/translations/en.yaml`.

### From link to recipe

1. `internal/server` takes a share, paste or upload, adds a row to `imports` and calls `Wake`. `/share` takes both kinds of form. It answers with a redirect to "To review", or with one plain sentence if the form has the field `answer` with the value `text`, as the Shortcut for iPhones sends it. People's copies of that Shortcut can't be updated, so don't change its fields `text` and `answer`, whose names also count with capitals and with spaces around them, or the addresses: `/share`, and a POST to `/`, which does the same because people type the address of Dogear into the Shortcut. Safari sends the text of the whole page too, so a share may be larger than other forms (`maxShare`).
2. `internal/importer` is the only worker and does one import at a time. **The queue is the `imports` table**, so imports survive a restart. `Status` says where an import stands; `Stage` says how far the reading came, so that it can go on from there.
3. The text comes from `internal/social` (yt-dlp) or `internal/webpage` (recipe data in the page, else its text), downloaded through `internal/fetch`.
4. `internal/ai` sends it to Gemini. If the text is not the whole recipe, the import becomes `needs_video` and the worker goes on to have the video watched.
5. `internal/draft` turns the `ai.Answer` into a `store.Draft`: `Build` for text, `Watched` to merge in what the video told.
6. The draft is JSON in `imports.draft`. Only when a person saves it in `/review/{id}` does it become a recipe.

Failures are an `importer.Problem` with a reason code. Every code needs a translation `reason_<code>`; a test checks this.

### Recipes from other apps

*Load a file* on the Settings page (`internal/server/copy.go`) takes Dogear's own copies and the exports of other apps. They don't go through the AI or a review.

- `internal/otherapps` finds out from the content which app a file is from: first a copy of Dogear, then a full backup of Mealie, which is refused by its names alone, then each app that has a reader: Mealie, because its export can have files of the others as attachments, then Paprika, Recipe Keeper, Tandoor and the format of schema.org, which is last because Tandoor has a `recipe.json` too. A file that is no ZIP can be a JSON of schema.org or a single recipe of Paprika. Each reader finds out itself whether the file is its own, in the one pass that reads it and under the same limits. A reader turns the file into `otherapps.Recipe`, the form that all apps share. It knows nothing of the server, the database or languages. The rules for a reader, such as its limits, are in the comment of the package. A line can say that the app has no amount for it: then none is read out of a name such as "00 flour". A wrong amount or a lost step makes a recipe unreadable; any other field that can't be read is left out and counted for the log.
- Paprika and Recipe Keeper have all ingredients in one text, and all steps in another. `lists.go` splits them for both: every line is an item, bullets and list numbers go, and a line that ends in a colon, begins with `#` or is bold as a whole is a heading, but not a bold sentence. Amounts that could come out wrong, such as "1.000 g" and "2 bis 3 EL", stay as written. Apart from headings, `[recipe:…]` in Paprika and the templates in Tandoor's steps are the only markup that is interpreted. The rest stays as written.
- Paprika has its pictures inside the JSON of a recipe, up to hundreds of megabytes. They are skipped while recipes are read, and a cover is decoded piece by piece from a second pass. Recipe Keeper's page is read tag by tag, never as a tree.
- In Tandoor, ingredients belong to steps. The name of a step becomes the name of a section. One without a name below another section gets only the number of its step (`Section.Step`), and the server makes "Step 3" of it, because only the server knows the language and the number on the page.
- `schema.go` reads the format of schema.org, as Nextcloud Cookbook, RecipeSage and Dogear's own export for other apps write it. It has nothing to do with `internal/webpage`, which makes text for the AI. A single JSON can have hundreds of megabytes, because RecipeSage puts pictures into it, so `jsonitems.go` goes through it recipe by recipe and only notes where a picture stands. A rating with a number of votes is that of a website, not of the household. **A recipe with the field `dogear` was written by Dogear**: nothing in it is interpreted, and its language is certain, because amounts depend on it.
- `internal/server/otherapps.go` does the rest for all apps: it cleans the texts, reads the lines like typed ones, finds the categories, writes the original text and stores the pictures. A recipe that is too long for the form is refused, because nobody could change it.
- `internal/store/loaded.go` adds them, all or none. A recipe is known by its link, also under the addresses of its import, or without a link by its title. It is never compared with others in the same file. **Each one gets a `created_at` of its own**, because copies of Dogear tell recipes apart by it. What the date of the other app leaves open comes from a hash of title and link, so that two Dogears give the same recipe the same moment.

### AI answers are not trusted

The prompts and the checks in `internal/draft` belong together. `internal/ai/rules.txt`, `rules_video.txt` and `rules_foods.txt` are the same for all languages and have places that the `rules.toml` of the recipe's language fills. A test compares the Polish result with version 1.3.0, letter by letter, apart from a list of changes made on purpose since (`rules_test.go`): whoever changes more tests real imports first and adds it there. Our code, not the model, looks amounts up in the source text and converts units, also °F to °C in steps (`internal/temperature`). If the source gives an amount twice, as in "2 cups (250 g)", `ingredient.Same` decides whether both can be the same amount; if not, the second one stays in the remark. What can't be confirmed is marked (`amount_source`: `stated`, `video`, `guessed`, `confirmed`, or empty if typed by a person). Amounts from the text always win over those from the video. Servings and times can't be marked in the form, so they are kept only if the text names them.

### Recipes for other apps

`internal/server/schema.go` writes a ZIP in the layout of Nextcloud Cookbook, with all recipes or one. It is not the copy (`export.go`), which has everything. Each form in it is there because an app needs it: Tandoor wants a number of servings, both times or none, steps as objects with a `name`, at least one step if there are ingredients, and a folder named like the recipe; Mealie drops the second of two equal names; Nextcloud Cookbook reads only one category. **Whoever changes something there loads the result into a real Mealie and a real Tandoor.**

Lines go out as they are stored. `schemaLine` reads each one again as the import would: the same amount must come back, or none. If another one would, its text is noted in `dogear.no_amount`. Tests hold this for made-up ingredients in every language. The names of categories go out in the language of the interface, and `categoryNames` in `otherapps.go` must know them.

### Calories and nutrients

`internal/nutrition` estimates them each time a recipe page is opened; nothing is stored with the recipe. Values come from `foods.txt` (USDA data), then from the `foods` table, which remembers the AI's answers. The names of the foods are in `internal/lang/<code>/foods.txt`, by the same keys. The import worker asks about foods that neither has, one language in each request, when no import is due (`internal/importer/foods.go`). A match is strict: an unknown word in a name means another food ("mleko kokosowe" is not "mleko"). The sizes of cans and packs in `foods.txt` are Polish, so for languages of another `country` (`rules.toml`) the AI is asked. AI answers must pass the same checks as our own table.

`nutrition.Cup` says what a cup of a food weighs: US cups by `cups.txt`, with the names in `internal/lang/<code>/cups.txt`, and a szklanka by `foods.txt`. Calories count a szklanka with the weight that the page shows (`ingredient.Language.Holds`). For typed lines, `nutrition.TypedCup` also weighs US cups of foods that only `foods.txt` has; imports leave those as a guess. For meat, fish and the like, which `foods.txt` marks with "?", only the AI knows what 1 ml weighs, and a cup has no weight.

### Languages

- Interface text is in `internal/i18n/locales/*.toml`, never in Go code or templates. `en.toml` and `pl.toml` must have the same keys; a test checks this. Another language may lack some: people then see the English text.
- The words of recipes are apart from it, in `internal/lang`: a folder for each recipe language, found by its `words.toml`. It needs a `rules.toml` for the prompts, a `cups.txt` and a `foods.txt` too, and for the tests `lines.txt` and `texts.txt`. Grammar that a list of words can't express is in `grammar.go`. `docs/languages.md` explains every file and key to contributors: whoever adds or changes a key changes it there too. If the interface language has no folder there, new recipes are in English. A recipe written by hand gets another language if its units tell one. A saved recipe or draft keeps its language as long as one of its ingredient lines is still there untouched, whatever is added. If none is, the units tell it again, and cups in the brackets of a changed line count more than its grams, which only the form showed.
- One setting is the language of the interface and of new recipes, and each recipe stores its own. An import keeps the language in which its text was read, also when its video is watched after the setting was changed (`language` in `internal/importer`). The source can be in any language, so the words for reading it are in `internal/draft`, all in one list.
- `internal/ingredient` splits a line such as "2 łyżki masła" into amount, unit and name and builds it again. Its words come from `internal/lang` (`[unit.<code>]` in `words.toml`), and each folder's `lines.txt` has lines that a test runs. Units such as `cup_us` and `oz` are never stored: a typed "2 cups flour" becomes 240 g with "2 cups" in the remark (`convert.go`), as in an import. "cup" is a US cup in new English lines, but `cup_250` where an older version stored it. A measure in a remark ("240 g mąki (2 szklanki amerykańskie)") follows the servings (`measure.go`), but only on screen: stored remarks are never rewritten. Next to something counted it always does ("6 żółtek (110 g)", "2 puszki (400 g)"), unless words in the brackets themselves say that it is the size of one, as in "po 400 g" (`total.go`): what people can't see on the line must not decide it. Scaling reads remarks with the words of all language folders, because imports keep words such as "8 ounces". Nothing else does.
- One setting, `units`, says whether people see metric or imperial units. Until someone chooses, it follows the language (`imperial` in `words.toml`). `ingredient.Language.Show` (`show.go`) turns a stored line into the one on screen: scaled, a szklanka as "300 g mąki (2 szklanki)", and in imperial with oz, lb and fl oz. Shopping lists use `ToBuy`, which leaves out all brackets but the kind of a food (`kind.go`: "śmietany (18%)" is "śmietany 18%" there), takes states such as "zimne" out of a name (`state.go`) and returns a `Purchase`: lines are added together first and rounded last. Temperatures in steps go through `internal/temperature`, and other amounts in steps stay as written. A change is converted as one ("lower by 20°C" is "lower by 35°F"). A number that could be either ("when it reaches 40°C lower the heat") stays as written too. Nothing of this is stored or exported.
- The form and the review of a draft show the same lines and temperatures as the page, never scaled. So what comes back from the form is not what is stored. `internal/server/rows.go` keeps the stored line or step, with its marks, if the text equals any that the form can have for it (`ingredient.Language.Wordings`: metric, imperial, or as version 1.3.0 wrote it). Only a changed line is read again, by `ingredient.Language.Edit`: an amount that was not changed stays as stored, and of an amount and the cups in brackets, the one that was changed counts. Whoever changes how a line or a temperature is shown must think of forms that are open during the update.
- Polish needs two forms of a name: `Name` (masło) and `NameAfterAmount` (masła).

### Stored formats that must stay readable

- Migrations in `internal/store/migrations` run at start-up on people's real data. Add a new one; never edit a released one.
- Unit codes and the JSON names in `ingredient.Parts` and `store.Draft` are in databases: don't rename them or change their meaning. The same goes for the names of settings (`settings.Key`).
- The export (`internal/server/export.go`) has its own types, apart from the database, and `copy.go` reads it back in, including files from older versions. A new field for recipes or imports usually belongs in both. Raise `exportVersion` only if the meaning of a field changes.

### Web interface

Server-rendered `html/template` files with a vendored htmx and plain CSS and JavaScript in `web/`; there is no build step. The Content-Security-Policy allows no inline scripts or styles, so everything goes into `web/static/app.js` and `app.css`.

### Security rules that shape the code

`SECURITY.md` has the full list. When changing code, keep these:

- Anything from a link is downloaded through `internal/fetch`, which blocks private addresses, also after redirects, and limits size and time. yt-dlp reaches the internet only through its proxy.
- yt-dlp gets only addresses that `internal/social` has rebuilt as a TikTok or Instagram post, runs without a shell, and sees none of Dogear's environment or data.
- Uploaded pictures are always decoded and written again. Videos are only stored and passed on, never opened.
- Keys never appear in logs, pages or the export.

## Releases

- `version` in `dogear/config.yaml` must match the tag `vX.Y.Z`, and `dogear/CHANGELOG.md` needs a `## X.Y.Z` section: it becomes the text of the GitHub release. Pushing the tag runs all of `ci.yml`, and then builds and publishes the image.
- Merging the automatic `update/yt-dlp` pull request releases a patch version with everything on master since the last release.
- `README.md` is for people who see Dogear for the first time, so keep it short. `docs/install.md` has the ways to install it, `docs/configuration.md` all variables, `docs/data.md` backups and restoring, and `docs/how-it-works.md` the way from a link to a recipe. `docs/manual.md` is the user manual, `docs/https.md` the guide to certificates, `docs/iphone.md` the one to sharing from an iPhone, `docs/gemini.md` the one to the AI key and `docs/languages.md` the one for contributors who add a language. `dogear/` is the Home Assistant app definition, and `dogear/DOCS.md` has only what is special to Home Assistant, with full links, because Home Assistant shows it by itself. Changes that users notice usually belong in one of these or in `README.md`, and in the changelog.
- The app links to `docs/https.md`, `docs/iphone.md` and `THIRD_PARTY_LICENSES.txt` on GitHub (`web/templates/trash.html`), so don't rename them. The page for Home Assistant in released versions links to `#your-data` in `README.md`: keep that heading.
- `go run ./tools/licenses` writes `THIRD_PARTY_LICENSES.txt`, and CI fails if it is out of date. The image has a copy.
- Never name another file `config.yaml`, `config.yml` or `config.json`: Home Assistant treats each one in this repository as an app, except in folders that begin with a dot. That is why `sqlc.yaml` and `.golangci.yml` have those names.

## Conventions

- Comments, documentation and interface text are in plain, short English sentences. Comments explain why, not what.
