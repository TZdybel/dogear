# How to add a language

Dogear comes with English and Polish. You can add another language with text files
alone. You don't need to know Go, only how to edit files and run a few commands.

There are two parts, and the first is useful without the second:

| Part | What people get | Files |
|---|---|---|
| [The interface](#the-interface) | Buttons, settings and messages in the language. New recipes are in English. | One |
| [The language of recipes](#the-language-of-recipes) | New recipes in the language too. Dogear reads and writes lines such as "2 tbsp butter" in it. | A folder with six files |

- [What you need](#what-you-need)
- [The interface](#the-interface)
- [The language of recipes](#the-language-of-recipes)
- [Run the tests](#run-the-tests)
- [Try it](#try-it)
- [When a language needs Go](#when-a-language-needs-go)
- [A language needs somebody](#a-language-needs-somebody)

## What you need

- [Git](https://git-scm.com/) and [Go](https://go.dev/dl/), and a copy of this
  repository. On Windows, use a Linux shell (WSL) for the commands below.
- The code of your language, such as `nl` for Dutch. It is the name of the file and
  of the folder, and both must be the same. Recipes are stored with this code, so it
  can't change later. The examples use `nl`.
- An editor that saves files as UTF-8, as nearly all do.

The files ending in `.toml` hold keys and values: `save = "Save"`. A line that begins
with `#` is a note. Translate only what is between the quotes. A quote inside a text
is written `\"`.

## The interface

1. Copy `internal/i18n/locales/en.toml` to `internal/i18n/locales/nl.toml`.
2. Translate the texts. Leave the keys as they are, and also everything in double
   curly brackets: Dogear puts a number or a name there.

   ```toml
   save = "Opslaan"
   import_next_try = "Volgende poging: {{.Time}}."
   ```

3. Set `language_name` to the name of the language, in the language itself:
   `language_name = "Nederlands"`. The settings page shows it. This is the only text that
   must be there.
4. Delete what you don't translate. A text that is missing appears in English.
5. Some texts depend on a number. They have a form for each plural category of the
   language. [Unicode lists them](https://www.unicode.org/cldr/charts/latest/supplemental/language_plural_rules.html)
   under *cardinal*. English and Dutch have `one` and `other`, Polish has `one`,
   `few`, `many` and `other`:

   ```toml
   [servings_count]
   one = "{{.Count}} portie"
   other = "{{.Count}} porties"
   ```

6. `categories_not_offered` is for a language that has one word for two categories. It
   lists those that the form leaves out. In Polish it is `"lunch"`, because "obiad" is
   both lunch and dinner. Otherwise it is `"-"`.
7. The names of the categories (`category_breakfast` and the others) must also be in the list
   `categoryNames` in `internal/server/otherapps.go`. Otherwise recipes that were
   downloaded for other apps lose their categories when Dogear loads them. A test tells
   which ones are missing.

That is all. Dogear finds the file by itself, and *Settings* offers the language.
[Run the tests](#run-the-tests), then [look at it](#try-it).

## The language of recipes

New recipes are in the language of the interface, if Dogear has a folder for it. So a
language for recipes needs the file from the first part as well.

Copy the folder `internal/lang/en` to `internal/lang/nl`. Then change its six files:

| File | What is in it | Size |
|---|---|---|
| [`words.toml`](#wordstoml) | Words for units, numbers, temperatures and times | 44 keys and 24 units |
| [`rules.toml`](#rulestoml) | What the AI is told about the language | 12 keys |
| [`cups.txt`](#cupstxt) | Names of foods, for the weight of a US cup | About 65 foods |
| [`foods.txt`](#foodstxt) | Names of foods, for calories, the weight of a cup and the search | About 290 foods |
| [`lines.txt`](#linestxt) | For the tests: typed lines and what becomes of them | At least 10 lines |
| [`texts.txt`](#textstxt) | For the tests: steps that are in the language, and others | At least 3 texts |

`foods.txt` is most of the work. Take `internal/lang/pl` as a second example, above
all if words in your language change their endings.

All files and all keys must be there. If one is missing or misspelled, Dogear doesn't
start, and the tests say which one it is.

### words.toml

Most values are lists: `"about, approx., ca."`. Commas separate the words, and `"-"`
stands for an empty list. Write the words in small letters. Capitals in recipes make no
difference. `to_taste`, `some` and `optional` are no lists, but one text each. Where the
table says *star*, a word can end in `*` for any ending: `reduc*`
is "reduce" and "reducing".

**Amounts and names**

| Key | What it is for | Example |
|---|---|---|
| `decimal_separator` | The sign in "1.5 kg": `"."` or `","`, nothing else | `"."` |
| `to_taste` | Stands after a name without an amount: "salt to taste" | `"to taste"` |
| `some` | Stands before a name without an amount: "some oil" | `"some"` |
| `optional` | The remark on an ingredient that can be left out | `"optional"` |
| `range_words` | Between two amounts: "1 to 2" | `"to, or"` |
| `about_words` | Before an amount that isn't exact. Single words | `"about, approx., ca., ~"` |
| `number_words` | Numbers as single words, with their values. The values have a point, never a comma | `"half=0.5, one=1, two=2"` |
| `fraction_joiners` | Between a whole number and a fraction: "1 and 1/2 cups" | `"and, &"` |
| `fraction_words` | Fractions as words, after such a joiner: "one and a half cups" | `"half=0.5, a half=0.5"` |
| `after_unit_words` | Between a unit and a name. They are left out: "a pinch of salt" | `"of"` |
| `articles` | They count as 1 before a unit: "a pinch". Before anything else they are part of the name | `"a, an"` |
| `amount_goes_on_words` | After a unit, they say that the amount goes on: "1 cup plus a tablespoon". Such a line stays as it is typed | `"and, plus, minus, less"` |
| `each_words` | The amount counts for each of several foods: "½ cup each sugar and flour". Such a line stays as it is typed | `"each"` |
| `size_words` | In brackets, they say that a weight is that of one: "2 cans (14 oz each)". Then it stays the same for more servings, and any other weight grows. Also what things are sold in: "bottle" | `"each, per, bottle"` |
| `size_words_before` | The same, but only right before the amount: "packs of 200 g" | `"of, at"` |
| `total_words` | They can stand before a weight in brackets that is that of all: "in total 300 g". It grows with the servings | `"total, in total"` |
| `kind_words` | In brackets, they say which kind of a food to buy. A shopping list has no other brackets: "100 g chocolate (dark)" is "100 g chocolate, dark" there. No words for how it is prepared, such as "soft" or "chopped": lines that differ only in them are added together. `#` is a number. If a word changes after an amount, that form stands behind `=`. A word with two such forms is there twice | `"dark, smoked, whole wheat, type #"`, in Polish `"gorzka=gorzkiej"` |
| `kind_after_name` | `true` if a kind stands right behind the name, as in "czekolada gorzka". `false` puts a comma between: "chocolate, dark" | `false` |
| `state_words` | Words for the temperature or softness of a food. On a shopping list they leave the name: "50 g cold butter" is "50 g butter". Give every form that a name can have. `=` says what stays of a phrase. Use it for a word that makes another product of many foods, and for products that need such a word | `"cold, melted, soft butter=butter, cold cuts=cold cuts"` |
| `degree_of_state_words` | Words of degree. Right before such a state they leave the name with it: "very cold butter". Before other words they stay | `"very, well, slightly"` |
| `not_words` | They deny a state: "butter, not melted". Then the name stays as it is | `"not, never"` |

**Shopping lists**

| Key | What it is for | Example |
|---|---|---|
| `staple_words` | A line whose name has only these words starts unticked. Give every form that a name can have in a recipe | `"water, salt, pepper"` |
| `staple_joiners` | They join such words: "salt and pepper". They also part the two foods of "1 cup walnuts or raisins" | `"and, or"` |

**Times and temperatures in steps**

| Key | What it is for | Example |
|---|---|---|
| `time_words` | Times without a digit, in minutes. Star | `"half an hour=30, an hour=60"` |
| `time_unit_words` | Units of time after a number, in seconds. The page of a recipe shows such times in colour, and cooking mode has timers for them. Without the dot of a short form. Star | `"minute*=60, min=60, hour*=3600, h=3600"` |
| `fahrenheit_words` | "°F" in words | `"degrees Fahrenheit, degrees F"` |
| `celsius_words` | "°C" in words | `"degrees Celsius, degrees C"` |
| `degree_words` | The same without the scale: "180 degrees (350°F)" | `"degrees, degree, deg."` |
| `temperature_range_words` | Between two temperatures with one sign: "350 to 375°F" | `"to, and, or"` |
| `or_words` | Between the same temperature in °C and °F: "180°C or 350°F" | `"or"` |
| `oven_words` | The same heat in another oven: "180°C (350°F, fan)". Star | `"fan, convection, gas"` |
| `temperature_change_words` | Verbs for making it hotter or cooler: "reduce the heat by 20°C". Star | `"reduc*, lower*, increas*"` |
| `temperature_by_words` | Between such a verb and the number | `"by"` |
| `temperature_less_words` | After a difference: "25°F less". Star | `"less, more, lower, higher"` |
| `temperature_add_words` | Right before a number, they leave open whether it is a difference: "add 20°C". Star | `"add, subtract*"` |
| `minus_words` | A sign as a word: "minus 18°C" | `"minus"` |

Differences matter, because 20°C less is 36°F less, but 20°C is 68°F. A number for
which it isn't clear stays as it is written.

End the words for °F and °C in a letter from a to z, as in "stopni Celsjusza". Others are
not recognised yet. The signs °F and °C always are.

**How the language works**

| Key | What it is for | English | Polish |
|---|---|---|---|
| `common_words` | Words that are in nearly every recipe. At least one word in ten must be one of them, or else Dogear takes the steps for another language. Leave out words that other languages have too, such as "in" | `"the, and, until, …"` | `"-"`, because Polish is recognised by its letters |
| `lunch` | Whether the AI may choose the category lunch. `false` if `categories_not_offered` has `lunch` | `true` | `false` |
| `rewords_sources` | Whether recipes use other words than some sources in the same language, as American ones do with a British "aubergine" | `true` | `false` |
| `unit_ends_name` | Whether a name can end in the unit: "4 cheese slices" | `true` | `false` |
| `name_in_order` | Whether the order of words belongs to a name: "chocolate milk" isn't "milk chocolate" | `true` | `false` |
| `basic_after_unit` | Whether a name has its basic form after a unit: "beef" and "300 g beef". In Polish it is "wołowina" and "300 g wołowiny" | `true` | `false` |
| `word_endings` | Endings that the forms of a word have, for the search. Commas separate groups, and `/` the endings of one: a word can change one for another of its group. Nothing before the first `/` is for no ending at all. A few common ones are enough, because `foods.txt` has forms too | `"/s/es, y/ies"` | `"/a/i/y/…, ek/ka/ki/…"` |
| `imperial` | Whether people start with ounces, pounds and °F. Everyone can change it in the settings | `true` | `false` |

**Units**

Each unit has a table of its own. The codes are fixed, because recipes are stored with
them. All of these must be there:

`g`, `dag`, `kg`, `ml`, `l`, `cm`, `tsp`, `tbsp`, `cup_250`, `pinch`, `handful`,
`piece`, `clove`, `slice`, `bunch`, `sprig`, `can`, `jar`, `pack`, `bag`, `cup_us`,
`oz`, `lb`, `fl_oz`

```toml
[unit.tbsp]
one = "łyżka"
few = "łyżki"
many = "łyżek"
other = "łyżki"
also = "łyżkę"
```

- A unit has a form for each plural category of the language, or only `other` if it
  never changes. Polish uses `other` after a fraction. In most languages, less than one
  counts as `one`: "½ cup". `few` or `many` may be missing if the language needs them
  only for rare numbers, such as `many` for millions in Spanish. Then `other` is used.
  The tests say which ones must be there.
- `also` lists more spellings that are understood when somebody types them. You can
  leave it out.
- `adjectives` is for languages that turn a unit into an adjective, as in the Polish
  "puszka 8-uncjowa" (an 8-ounce can). It lists the beginnings of such words: `"uncjow"`.
  They are only read in brackets, when the number of servings changes. Leave it out if
  your language has none.
- `cup_250` is a cup or glass of 250 ml, as most of Europe uses it, and `cup_us` the
  American cup of 240 ml. Both may have the same word, as in English. Then a cup that
  is typed is the American one. No other two units may share a word.
- Don't give `cup_us` the English words "cup" and "cups", but others, such as "American
  cup" in your language. Dogear tells by its units in which language a line is typed, and
  "2 cups flour" has to stay English.
- `dag` is ten grams. If nobody uses it, give it only `other = "dag"`.

**How a spoon is filled**

Words such as "heaped". They count only for a measure in brackets: "30 g butter (2 heaped
tbsp)" becomes "60 g butter (4 heaped tbsp)" for twice as much. At the start of a line, as
in "2 heaped tbsp butter", they are not understood. They have forms like the units. You
choose the names after `fill.`, and there must be at least one:

```toml
[fill.heaped]
other = "heaped"
```

### rules.toml

These pieces go into the instructions for the AI. The rest of the instructions is the
same for all languages: `rules.txt`, `rules_video.txt` and `rules_foods.txt` in
`internal/ai`. There, a place such as `{{.Wording}}` shows where a piece goes. Read them
once with your pieces in mind. `rules_photo.txt`, for copying text from photos, needs no
pieces.

Write the pieces in English, with examples in your language. Long ones stand between
`'''`.

| Key | What it says | Example from the Polish folder |
|---|---|---|
| `language` | The name of the language, in English | `Polish` |
| `cookbook` | What kind of cookbook it is | `Polish cookbook` |
| `wording` | How recipes are worded, with words that the AI gets wrong | `"papryka" and never "paprika"` |
| `name` | The basic form of an ingredient, with some that name a kind | `the ingredient in the nominative …: "cukier", "jajko", … "śmietana 18%"` |
| `name_after_amount` | The form after an amount, with an example for each case | `300 g: "makaronu". 2 piece: "jajka". 5 piece: "jajek"` |
| `remark` | Examples of details about an ingredient, and of translated ones | `"zimne" or "pokrojona w kostkę". … "chopped" is "posiekana"` |
| `remark_of_another` | An example of a detail that belongs only to the second of two foods | `"mozzarella i pokrojona w kostkę papryka" says nothing about the mozzarella.` |
| `where` | Examples that say what a missing time is about | `"redukowanie sosu", "pieczenie bułek"` |
| `steps` | More about the wording of steps. The only one that can be empty: `""` | `""` |
| `video` | Examples of names for what is said in a video in another language | `for "a clove of garlic" they are "czosnek" and "czosnku".` |
| `food_names` | How a name can look when the AI is asked about a food | `A name can be in any case: "kaszy bulgur".` |
| `country` | Where people buy their food, for the usual kinds and the size of a pack | `Poland` |

### cups.txt

What a US cup of a food weighs is in `internal/nutrition/cups.txt`, for all languages.
Your file has the names for it. A row has a key from there, `|` and the names:

```
- | bloemkool
almond_flour | amandelmeel, gemalen amandel
flour | bloem, meel
```

- A name lists the **beginnings** of words, so `amandel` also fits "amandelen". All of
  them must be in the name of the food, in any order. A dot says that the word ends
  there: the Polish `maka.` (flour) isn't "makaron" (pasta).
- The key `-` is for other foods with such a name, whose weight isn't known. "Bloemkool"
  is cauliflower, but it begins like "bloem", which is flour.
- The first row that fits counts. So `bloemkool` has to stand above `bloem`.
- Write small letters without accents: `creme fraiche`. People can type them either way.
- If names change after an amount, a second `|` and the names in that form can follow:
  `water | woda | wody`.

Every key must have a name.

### foods.txt

What is in a food is in `internal/nutrition/foods.txt`, for all languages. Your file has
the names, by the same keys. A name that isn't in your file is another food, and Dogear
asks the AI about it. So a name that is missing does little harm. A name that fits the
wrong food makes the calories wrong. The search finds ingredients by the forms of these
words too: with `ei/eieren`, "ei" also finds "eieren".

```
egg | ei/eieren gekookt*?
canned_tomatoes | can: tomaten, gepelde tomaten
- | verse pasta
* | verse, gesneden, groot, grote, klein*
```

| Sign | Meaning |
|---|---|
| `, ` | Separates names |
| `/` | Separates forms of one word: `ei/eieren` |
| `?` | The word may be missing: `gekookt*?` |
| `*` at the end of a word | Any ending: `klein*` |
| `#` | A number: `juice of #? lemon` is also "juice of 1 lemon" |
| `can: ` before a name | The name counts only for amounts in this unit. `ml` is for spoons and cups too, and `piece` for what is counted. |
| `!` before a word | With this word in the name, it is another food |
| `*` in place of a key | Words that never make another food of a name: "fresh", "chopped", "large" |
| `-` in place of a key | Other foods, which would fit one of the names by mistake |

Every word of a name must be in its row or in one with `*`, or else the name doesn't fit:
"coconut milk" is not "milk". A word from the rows with `*` can also be part of a name, as
in `- | verse pasta`. If several names fit, the one that asks for the most words wins, and then
the first one. Write small letters without accents here too.

**When to use `!`.** Words such as "fresh" are harmless for most foods, so they stand in
the rows with `*`. For a few foods they matter. The table has *dry* pasta, and fresh or
cooked pasta has half of its calories. So the row for pasta says which words it must not
have:

```
pasta | pasta dry? !fresh/cooked/boiled/leftover
```

You need such a list for what the table has dry (pasta, rice, groats, lentils), ground
(paprika), smoked (bacon) or from a can. Look for `!` in `internal/lang/en/foods.txt` to
find these foods. The same list repeats in many rows: write it once and copy it.

Every key must have a name, and each name must find its own food. The tests check both.

### lines.txt

Dogear reads each line as if somebody typed it, and the tests compare what becomes of
it. Seven columns, with `|` between them:

| Column | Example |
|---|---|
| The line as it is typed | `2 cups flour` |
| Amount, `1-2` for a range, or `none` | `240` |
| Code of the unit, or nothing | `g` |
| Name | `flour` |
| Remark, or nothing | `2 cups` |
| The line as Dogear writes it again | `240 g flour (2 cups)` |
| The same for twice as much | `480 g flour (4 cups)` |

`=` stands for the line as it is typed. Cups of 250 ml stay cups here, as in `½ kop
bloem`: they are stored like that, and only the pages show them in grams. Think of what people really type: fractions,
ranges, "about", numbers as words, both kinds of cups, a pinch without a number. There
must be at least 10 lines.

A line that Dogear doesn't understand has no amount and stays as it is. That is fine. An
amount that it reads wrongly is not.

### texts.txt

Steps of recipes, one text in each row. `yes` means that it is in the language:

```
yes | Mengen.
yes | Snijd de ui fijn en fruit hem in de boter. Voeg de bloem toe, schenk …
no | Chop the onion and soften it in butter. Add the flour, pour in …
```

A text of less than 120 characters is too short to judge and always counts as `yes`. Take
longer ones, at least two with `yes` and one with `no`. Take short, dry steps too, and
texts in the languages that are most like yours. They show whether `common_words` is
good enough.

## Run the tests

In the folder of the repository:

```sh
go test ./internal/i18n ./internal/lang ./internal/ingredient ./internal/temperature ./internal/nutrition ./internal/ai ./internal/draft
```

They need no key and no network, apart from the first time, when Go downloads what it
needs. A line that begins with `ok` is good. After `FAIL`, look for the name of your
file, or for `nl`:

| It says | What to do |
|---|---|
| `nl.toml has "…", which en.toml lacks` | A key of the interface is misspelled. |
| `words.toml: … is missing`, `unknown keys […]` | A key is missing or misspelled. As long as this is so, the other tests can't start and fail too. |
| `… has no form for 5` | The unit lacks the form of a plural category. |
| `"…" means tbsp and tsp` | Two units share a word. |
| `got … want …` below `lines.txt` or the folder's name | Dogear read a line in another way than your file says. Decide who is right. |
| `… as one step, … as many, want yes` | The language of a text wasn't recognised. Add words to `common_words`. |
| `… has no name` | A food has no row. |
| `"…" is wheat_flour, want rye_flour` | A name finds another food. Often a row with `-` or a `!` helps. |
| `"…" is … backwards, want …` | The tests also turn the words of each name around. It may then find its own food or none, but no other one. Look for the name that fits by mistake. |
| `can't fit a folded name` | A name has a capital, an accent or a sign in it. |

At the end, run everything once: `go test ./...`

## Try it

```sh
DOGEAR_LANGUAGE=nl DOGEAR_LISTEN=127.0.0.1:8080 DOGEAR_DATA_DIR="$(mktemp -d)" go run ./cmd/dogear
```

This starts Dogear at `http://localhost:8080`, with empty data. Stop it with Ctrl+C.

**By hand:**

- Open every page once, on a narrow window or a phone. Long words must fit.
- Write a recipe with ten lines as you know them from your own recipes. Look at them on
  the recipe page, with twice the servings and with half of them, on the shopping list
  and in the form.
- Give it steps with temperatures, such as "350°F", "180°C (350°F)" and "20°C less". Switch
  *Settings* → *Units* and see whether they are right in both.
- Open *How this was calculated* on the recipe page. Is each food the right one?

**With imports.** No test can show whether the AI writes good recipes in your language.
For that you need a [Gemini key](gemini.md#get-a-key) and links of your own. The free
tier is enough. Dogear also needs [yt-dlp](https://github.com/yt-dlp/yt-dlp) on the
`PATH` for TikTok and Instagram, but not for web pages and pasted texts. These two lines
ask for the key without showing it, and pass it on to Dogear:

```sh
read -rs DOGEAR_GEMINI_API_KEY && export DOGEAR_GEMINI_API_KEY
DOGEAR_LANGUAGE=nl DOGEAR_LISTEN=127.0.0.1:8080 DOGEAR_DATA_DIR="$(mktemp -d)" go run ./cmd/dogear
```

Import about ten links, once each:

- some in your language and some in others
- an American recipe with cups, ounces and °F
- a post whose recipe is only in the video
- a web page with a long recipe

Then compare each draft with its source:

- Is everything in your language, with the words that people really use?
- Does each name have the right form after its amount?
- Are the amounts right, and are the guessed ones marked?
- Do the steps sound like a recipe, and are times and temperatures right?

Most of what is wrong can be fixed in `rules.toml`, with one more example. Import only
the links again that were wrong.

## When a language needs Go

Most languages don't. Dogear looks numbers up in Unicode's rules for plurals, and for the
rest it has a standard that fits most languages. It is in `internal/lang/grammar.go`,
and Polish is there as an example of a language that differs. Yours does if

- a unit after a number below one has another form than after 1. English has "½ cup" like
  "1 cup", but Polish has "½ łyżki" and "1 łyżka";
- two forms of one word can begin with different letters. Dogear compares the first two,
  without accents;
- common words don't tell it from other languages.

Some things don't work yet, and need more than that:

- units with a form of their own for two, as in Slovenian or Arabic;
- a decimal sign other than a point or a comma;
- languages that don't put spaces between words;
- the word between a unit and a name. It is understood, but not written again: the Spanish
  "1 pizca de sal" is shown as "1 pizca sal";
- the size of a package after its unit. "1 lata (400 g) de tomates" is understood, but in "1
  lata de 400 g de tomates" the size becomes a part of the name.

One more list is in Go, but it is only words. **For reading sources**, Dogear knows the
words for units and numbers of Polish, English and German, in `internal/draft/check.go`
and `watch.go`. Amounts with digits are found in any language. An amount that a source
writes as a word, such as "twee eieren", is marked as a guess if the word isn't there. So
add those of your language to `unitWords`, `numberWords`, `fractionWords` and `values`.

If you don't know Go, open an [issue](https://github.com/TZdybel/dogear/issues) and
describe what your language does, with examples.

## A language needs somebody

The author of Dogear speaks Polish and English, and can't tell whether anything else is
right. So a language needs somebody who uses it at home, translates new texts, and looks
at problems that others report.

When your files are ready, open a pull request with them. Say which links you tried, what
was good and what was not, and that you will look after the language. Don't paste texts or
pictures from other people's posts into the repository.
