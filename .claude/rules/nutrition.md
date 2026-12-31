---
paths:
  - "internal/nutrition/**"
  - "internal/importer/foods*.go"
  - "internal/lang/*/foods.txt"
  - "internal/lang/*/cups.txt"
---

# Calories and nutrients

`internal/nutrition` estimates them each time a recipe page is opened; nothing is stored with the recipe. Values come from `foods.txt` (USDA data), then from the `foods` table, which remembers the AI's answers. The names of the foods are in `internal/lang/<code>/foods.txt`, by the same keys. The import worker asks about foods that neither has, one language in each request, when no import is due (`internal/importer/foods.go`). A match is strict: an unknown word in a name means another food ("mleko kokosowe" is not "mleko"). The sizes of cans and packs in `foods.txt` are Polish, so for languages of another `country` (`rules.toml`) the AI is asked. AI answers must pass the same checks as our own table.

`nutrition.Cup` says what a cup of a food weighs: US cups by `cups.txt`, with the names in `internal/lang/<code>/cups.txt`, and a szklanka by `foods.txt`. Calories count a szklanka with the weight that the page shows (`ingredient.Language.Holds`). For typed lines, `nutrition.TypedCup` also weighs US cups of foods that only `foods.txt` has; imports leave those as a guess. For meat, fish and the like, which `foods.txt` marks with "?", only the AI knows what 1 ml weighs, and a cup has no weight.
