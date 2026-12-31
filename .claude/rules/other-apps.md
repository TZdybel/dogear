---
paths:
  - "internal/otherapps/**"
  - "internal/server/otherapps*.go"
  - "internal/server/copy*.go"
  - "internal/server/schema*.go"
  - "internal/store/loaded*.go"
---

# Recipes from and for other apps

## Recipes from other apps

*Load a file* on the Settings page (`internal/server/copy.go`) takes Dogear's own copies and the exports of other apps. They don't go through the AI or a review.

- `internal/otherapps` finds out from the content which app a file is from: first a copy of Dogear, then a full backup of Mealie, which is refused by its names alone, then each app that has a reader: Mealie, because its export can have files of the others as attachments, then Paprika, Recipe Keeper, Tandoor and the format of schema.org, which is last because Tandoor has a `recipe.json` too. A file that is no ZIP can be a JSON of schema.org or a single recipe of Paprika. Each reader finds out itself whether the file is its own, in the one pass that reads it and under the same limits. A reader turns the file into `otherapps.Recipe`, the form that all apps share. It knows nothing of the server, the database or languages. The rules for a reader, such as its limits, are in the comment of the package. A line can say that the app has no amount for it: then none is read out of a name such as "00 flour". A wrong amount or a lost step makes a recipe unreadable; any other field that can't be read is left out and counted for the log.
- Paprika and Recipe Keeper have all ingredients in one text, and all steps in another. `lists.go` splits them for both: every line is an item, bullets and list numbers go, and a line that ends in a colon, begins with `#` or is bold as a whole is a heading, but not a bold sentence. Amounts that could come out wrong, such as "1.000 g" and "2 bis 3 EL", stay as written. Apart from headings, `[recipe:…]` in Paprika and the templates in Tandoor's steps are the only markup that is interpreted. The rest stays as written.
- Paprika has its pictures inside the JSON of a recipe, up to hundreds of megabytes. They are skipped while recipes are read, and a cover is decoded piece by piece from a second pass. Recipe Keeper's page is read tag by tag, never as a tree.
- In Tandoor, ingredients belong to steps. The name of a step becomes the name of a section. One without a name below another section gets only the number of its step (`Section.Step`), and the server makes "Step 3" of it, because only the server knows the language and the number on the page.
- `schema.go` reads the format of schema.org, as Nextcloud Cookbook, RecipeSage and Dogear's own export for other apps write it. It has nothing to do with `internal/webpage`, which makes text for the AI. A single JSON can have hundreds of megabytes, because RecipeSage puts pictures into it, so `jsonitems.go` goes through it recipe by recipe and only notes where a picture stands. A rating with a number of votes is that of a website, not of the household. **A recipe with the field `dogear` was written by Dogear**: nothing in it is interpreted, and its language is certain, because amounts depend on it.
- `internal/server/otherapps.go` does the rest for all apps: it cleans the texts, reads the lines like typed ones, finds the categories, writes the original text and stores the pictures. A recipe that is too long for the form is refused, because nobody could change it.
- `internal/store/loaded.go` adds them, all or none. A recipe is known by its link, also under the addresses of its import, or without a link by its title. It is never compared with others in the same file. **Each one gets a `created_at` of its own**, because copies of Dogear tell recipes apart by it. What the date of the other app leaves open comes from a hash of title and link, so that two Dogears give the same recipe the same moment.

## Recipes for other apps

`internal/server/schema.go` writes a ZIP in the layout of Nextcloud Cookbook, with all recipes or one. It is not the copy (`export.go`), which has everything. Each form in it is there because an app needs it: Tandoor wants a number of servings, both times or none, steps as objects with a `name`, at least one step if there are ingredients, and a folder named like the recipe; Mealie drops the second of two equal names; Nextcloud Cookbook reads only one category. **Whoever changes something there loads the result into a real Mealie and a real Tandoor.**

Lines go out as they are stored. `schemaLine` reads each one again as the import would: the same amount must come back, or none. If another one would, its text is noted in `dogear.no_amount`. Tests hold this for made-up ingredients in every language. The names of categories go out in the language of the interface, and `categoryNames` in `otherapps.go` must know them.
