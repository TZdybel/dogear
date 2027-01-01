-- name: CreateImport :one
INSERT INTO imports (source_url, page_url, pasted, source_text, status, queued_at, created_at, stage, video, uploaded, photos)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (source_url) DO NOTHING
RETURNING id;

-- name: GetImport :one
SELECT * FROM imports WHERE id = ?;

-- name: FindImportByURL :one
-- The same post may have been shared under another address before. One that
-- is still of use comes before one whose recipe was deleted for good.
SELECT * FROM imports
WHERE source_url = sqlc.arg(source_url) OR source_url = sqlc.arg(page_url) OR page_url = sqlc.arg(page_url)
ORDER BY status IN ('saved', 'duplicate') AND recipe_id IS NULL, id
LIMIT 1;

-- name: FindRecipeByURL :one
-- Also in the trash: from there it can be restored.
SELECT id FROM recipes
WHERE source_url IN (sqlc.arg(source_url), sqlc.arg(page_url)) AND source_url <> ''
ORDER BY deleted_at IS NOT NULL, id DESC LIMIT 1;

-- name: ListImports :many
-- With the recipe made from each, or 0 if there is none outside the trash.
SELECT sqlc.embed(i), CAST(COALESCE(r.id, 0) AS INTEGER) AS live_recipe
FROM imports i
LEFT JOIN recipes r ON r.id = i.recipe_id AND r.deleted_at IS NULL
WHERE i.removed_at IS NULL
ORDER BY i.id DESC
LIMIT ?;

-- name: ListReview :many
-- Only what still waits for something. The one that was just shared is there
-- too if its recipe exists already, to say so. A duplicate without a recipe
-- repeats another import.
SELECT sqlc.embed(i), CAST(COALESCE(r.id, 0) AS INTEGER) AS live_recipe
FROM imports i
LEFT JOIN recipes r ON r.id = i.recipe_id AND r.deleted_at IS NULL
WHERE i.removed_at IS NULL
  AND (i.status NOT IN ('saved', 'duplicate')
       OR (i.status = 'duplicate' AND i.recipe_id IS NULL)
       OR (i.id = sqlc.arg(shared) AND i.recipe_id IS NOT NULL))
ORDER BY i.id DESC
LIMIT sqlc.arg(max);

-- name: CountOpenImports :one
SELECT COUNT(*) FROM imports WHERE removed_at IS NULL AND status NOT IN ('saved', 'duplicate');

-- name: StartImport :execrows
-- Puts an import in the queue and forgets what an earlier try left behind.
UPDATE imports
SET status = 'queued', reason = '', attempts = 0, queued_at = sqlc.arg(now), next_at = NULL, removed_at = NULL, draft = '',
    source_text = CASE WHEN pasted = 1 THEN source_text ELSE '' END, source_extra = '',
    stage = '', video = '', uploaded = 0, busy_since = NULL
WHERE id = sqlc.arg(id) AND status <> 'working' AND recipe_id IS NULL;

-- name: ReopenImport :execrows
-- For an import whose recipe was deleted for good, while nothing can be
-- started.
UPDATE imports
SET status = 'received', reason = '', stage = '', removed_at = NULL
WHERE id = ? AND recipe_id IS NULL;

-- name: StartImportFromText :execrows
UPDATE imports
SET status = 'queued', reason = '', attempts = 0, queued_at = sqlc.arg(now), next_at = NULL, removed_at = NULL, draft = '',
    pasted = 1, source_text = sqlc.arg(source_text), source_extra = '',
    stage = '', video = '', uploaded = 0, busy_since = NULL
WHERE id = sqlc.arg(id) AND status <> 'working' AND recipe_id IS NULL;

-- name: StartVideo :execrows
-- The text was read before and gave no whole recipe. Only the video is left.
UPDATE imports
SET status = 'queued', reason = '', attempts = 0, queued_at = sqlc.arg(now), next_at = NULL, removed_at = NULL, video = '', uploaded = 0, busy_since = NULL
WHERE id = sqlc.arg(id) AND stage = 'watch' AND status IN ('needs_video', 'no_recipe', 'failed', 'ready');

-- name: StartWaitingVideos :execrows
UPDATE imports
SET status = 'queued', reason = '', attempts = 0, queued_at = sqlc.arg(now), next_at = NULL, video = '', uploaded = 0, busy_since = NULL
WHERE stage = 'watch' AND status IN ('needs_video', 'no_recipe') AND removed_at IS NULL;

-- name: StartUpload :execrows
-- What is known from the text stays, and what the AI found in it as well.
UPDATE imports
SET status = 'queued', reason = '', attempts = 0, queued_at = sqlc.arg(now), next_at = NULL, removed_at = NULL,
    video = sqlc.arg(video), uploaded = 1, busy_since = NULL,
    draft = CASE WHEN stage = 'watch' THEN draft ELSE '' END,
    stage = CASE WHEN stage = 'watch' OR source_text = '' THEN 'watch' ELSE 'read' END
WHERE id = sqlc.arg(id) AND status NOT IN ('working', 'duplicate') AND recipe_id IS NULL;

-- name: ClaimImport :one
UPDATE imports
SET status = 'working'
WHERE id = (SELECT q.id FROM imports q
            WHERE q.status = 'queued' AND q.removed_at IS NULL AND (q.next_at IS NULL OR q.next_at <= sqlc.arg(now))
            ORDER BY q.next_at IS NOT NULL, q.next_at, q.id LIMIT 1)
RETURNING *;

-- name: NextImportAt :one
SELECT CAST(COALESCE(MIN(next_at), 0) AS INTEGER) FROM imports
WHERE status = 'queued' AND removed_at IS NULL AND next_at IS NOT NULL;

-- name: RequeueImport :execrows
UPDATE imports
SET status = 'queued', reason = ?, attempts = ?, next_at = ?, busy_since = ?
WHERE id = ? AND status = 'working';

-- name: RecoverImports :execrows
-- For imports that were running when the app stopped without a goodbye.
UPDATE imports
SET status = CASE WHEN attempts >= 2 THEN 'failed' ELSE 'queued' END,
    reason = CASE WHEN attempts >= 2 THEN 'interrupted' ELSE '' END,
    attempts = attempts + 1
WHERE status = 'working';

-- name: SaveImportSource :execrows
UPDATE imports
SET page_url = ?, source_text = ?, source_extra = ?, title = ?, author = ?, cover = ?, attempts = 0, stage = 'read'
WHERE id = ? AND status = 'working';

-- name: SaveTextDraft :execrows
-- The text was not enough. What it gave is kept, and the video is next.
UPDATE imports
SET draft = ?, stage = 'watch', attempts = 0, busy_since = NULL, ai_model = ?, tokens_in = tokens_in + ?, tokens_out = tokens_out + ?
WHERE id = ? AND status = 'working';

-- name: SaveImportText :execrows
-- What the AI read from the photos.
UPDATE imports
SET source_text = sqlc.arg(source_text), attempts = 0, stage = 'read', ai_model = sqlc.arg(ai_model),
    tokens_in = tokens_in + sqlc.arg(tokens_in), tokens_out = tokens_out + sqlc.arg(tokens_out)
WHERE id = sqlc.arg(id) AND status = 'working';

-- name: SaveImportVideo :execrows
UPDATE imports SET video = ?, attempts = 0 WHERE id = ? AND status = 'working';

-- name: ListVideos :many
-- Videos that an import still needs.
SELECT video FROM imports WHERE video <> '' AND status IN ('queued', 'working') AND removed_at IS NULL;

-- name: FinishImport :execrows
UPDATE imports
SET status = sqlc.arg(status), reason = sqlc.arg(reason), stage = sqlc.arg(stage), video = '', draft = sqlc.arg(draft),
    ai_model = CASE WHEN CAST(sqlc.arg(ai_model) AS TEXT) = '' THEN ai_model ELSE CAST(sqlc.arg(ai_model) AS TEXT) END,
    tokens_in = tokens_in + sqlc.arg(tokens_in), tokens_out = tokens_out + sqlc.arg(tokens_out), next_at = NULL, busy_since = NULL
WHERE id = sqlc.arg(id) AND status = 'working';

-- name: MarkDuplicate :execrows
-- page_url stays empty, so that the first import keeps being the one found.
UPDATE imports SET status = 'duplicate', recipe_id = ?, next_at = NULL WHERE id = ? AND status = 'working';

-- name: CloseImport :execrows
-- Photos are not kept. What is left of them is a text, as if someone had pasted it.
UPDATE imports SET status = 'saved', reason = '', recipe_id = ?, draft = '', cover = '', source_extra = '', next_at = NULL,
    pasted = CASE WHEN photos <> '' AND source_text <> '' THEN 1 ELSE pasted END, photos = ''
WHERE id = ? AND removed_at IS NULL AND status <> 'saved';

-- name: CloseImportsByURL :exec
-- A recipe written by hand from a link closes that link's import.
UPDATE imports SET status = 'saved', reason = '', recipe_id = sqlc.arg(recipe_id), draft = '', cover = '', source_extra = '', next_at = NULL
WHERE (imports.source_url = sqlc.arg(url) OR imports.page_url = sqlc.arg(url))
  AND NOT EXISTS (SELECT 1 FROM recipes r WHERE r.id = imports.recipe_id AND r.deleted_at IS NULL);

-- name: RemoveImport :execrows
UPDATE imports SET removed_at = ? WHERE id = ? AND removed_at IS NULL;

-- name: RestoreImport :execrows
UPDATE imports SET removed_at = NULL WHERE id = ? AND removed_at IS NOT NULL;

-- name: PurgeImports :execrows
DELETE FROM imports WHERE removed_at < ?;

-- name: ListCards :many
SELECT r.id, r.title, r.title_search, r.language, r.prep_minutes, r.cook_minutes, r.rating, r.cover,
       CAST(COALESCE((SELECT GROUP_CONCAT(c.category) FROM recipe_categories c
                      WHERE c.recipe_id = r.id), '') AS TEXT) AS categories
FROM recipes r
WHERE r.deleted_at IS NULL
ORDER BY r.created_at DESC, r.id DESC;

-- name: ListIngredientNames :many
-- Both forms of each name, for the search.
SELECT s.recipe_id, CAST(i.name || ' ' || i.name_after_amount AS TEXT) AS names
FROM ingredients i
JOIN ingredient_sections s ON s.id = i.section_id
JOIN recipes r ON r.id = s.recipe_id
WHERE r.deleted_at IS NULL;

-- name: GetRecipe :one
SELECT id, title, title_search, language, servings, prep_minutes, cook_minutes, rating,
       notes, cover, author, source_url, created_at, updated_at, deleted_at, original_text, author_calories
FROM recipes
WHERE id = ?;

-- name: AllRecipes :many
-- Also those in the trash.
SELECT id FROM recipes ORDER BY id;

-- name: ListCategories :many
SELECT category FROM recipe_categories WHERE recipe_id = ?;

-- name: ListSections :many
SELECT id, recipe_id, position, name
FROM ingredient_sections
WHERE recipe_id = ?
ORDER BY position;

-- name: ListIngredients :many
SELECT i.id, i.section_id, i.position, i.amount, i.amount_max, i.unit, i.name,
       i.name_after_amount, i.remark, i.original_text, i.amount_source, i.amount_quote
FROM ingredients i
JOIN ingredient_sections s ON s.id = i.section_id
WHERE s.recipe_id = ?
ORDER BY s.position, i.position;

-- name: ListSteps :many
SELECT id, text, guessed, from_video FROM steps WHERE recipe_id = ? ORDER BY position;

-- name: CreateRecipe :one
INSERT INTO recipes (title, title_search, language, servings, prep_minutes, cook_minutes,
                     cover, author, source_url, original_text, author_calories, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: UpdateRecipe :execrows
-- Changes nothing if someone else saved the recipe in the meantime.
UPDATE recipes
SET title = sqlc.arg(title), title_search = sqlc.arg(title_search), language = sqlc.arg(language), servings = sqlc.arg(servings),
    prep_minutes = sqlc.arg(prep_minutes), cook_minutes = sqlc.arg(cook_minutes),
    cover = sqlc.arg(cover), author = sqlc.arg(author), source_url = sqlc.arg(source_url),
    updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id) AND deleted_at IS NULL AND updated_at = sqlc.arg(revision);

-- name: AddCategory :exec
INSERT INTO recipe_categories (recipe_id, category) VALUES (?, ?);

-- name: AddSection :one
INSERT INTO ingredient_sections (recipe_id, position, name) VALUES (?, ?, ?) RETURNING id;

-- name: AddIngredient :exec
INSERT INTO ingredients (section_id, position, amount, amount_max, unit, name,
                         name_after_amount, remark, original_text, amount_source, amount_quote)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: AddStep :exec
INSERT INTO steps (recipe_id, position, text, guessed, from_video) VALUES (?, ?, ?, ?, ?);

-- name: DeleteCategories :exec
DELETE FROM recipe_categories WHERE recipe_id = ?;

-- name: DeleteSections :exec
-- Their ingredients go with them.
DELETE FROM ingredient_sections WHERE recipe_id = ?;

-- name: DeleteSteps :exec
DELETE FROM steps WHERE recipe_id = ?;

-- name: SetRating :execrows
UPDATE recipes SET rating = ? WHERE id = ? AND deleted_at IS NULL;

-- name: SetNotes :execrows
UPDATE recipes SET notes = ? WHERE id = ? AND deleted_at IS NULL;

-- name: TrashRecipe :execrows
UPDATE recipes SET deleted_at = ? WHERE id = ? AND deleted_at IS NULL;

-- name: RestoreRecipe :execrows
UPDATE recipes SET deleted_at = NULL WHERE id = ? AND deleted_at IS NOT NULL;

-- name: ListTrash :many
SELECT id, title, deleted_at
FROM recipes
WHERE deleted_at IS NOT NULL
ORDER BY deleted_at DESC, id DESC;

-- name: CloseDuplicates :exec
-- Without its recipe, a duplicate would look like one of an open import.
UPDATE imports SET status = 'saved'
WHERE status = 'duplicate' AND recipe_id IN (SELECT r.id FROM recipes r WHERE r.deleted_at < ?);

-- name: PurgeTrash :execrows
DELETE FROM recipes WHERE deleted_at < ?;

-- name: ListCovers :many
-- Includes recipes in the trash and removed imports: they can still be
-- restored. Covers of drafts are kept as long as the draft is.
SELECT cover FROM recipes WHERE cover <> ''
UNION
SELECT cover FROM imports WHERE cover <> '';

-- name: RecipeOrigins :many
-- What tells whether a recipe from a copy or from another app is here already.
SELECT created_at, source_url, title_search, CAST(deleted_at IS NULL AS INTEGER) AS live FROM recipes;

-- name: RecipeLinks :many
-- Under which links recipes were imported, also those in the trash. A post can
-- have a short address and a long one.
SELECT CAST(COALESCE(source_url, '') AS TEXT) AS source_url, page_url FROM imports WHERE recipe_id IS NOT NULL;

-- name: ListPhotos :many
-- Also of removed imports: they can still be restored.
SELECT photos FROM imports WHERE photos <> '';

-- name: ImportDates :many
SELECT created_at FROM imports;

-- name: AddCopiedImport :execrows
INSERT INTO imports (source_url, page_url, pasted, status, reason, stage, uploaded, source_text, title, author, cover, draft, recipe_id, created_at, photos)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (source_url) DO NOTHING;

-- name: ListFoods :many
SELECT * FROM foods;

-- name: SaveFood :exec
INSERT INTO foods (language, name, unit, known, kcal, protein, fat, carbs, grams, ai_model, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (language, name, unit) DO UPDATE
SET known = excluded.known, kcal = excluded.kcal, protein = excluded.protein, fat = excluded.fat, carbs = excluded.carbs,
    grams = excluded.grams, ai_model = excluded.ai_model, created_at = excluded.created_at;

-- name: PurgeFoods :execrows
-- Those without an answer are asked again some day.
DELETE FROM foods WHERE known = 0 AND created_at < ?;

-- name: ListUsedIngredients :many
-- Every ingredient outside the trash, once for each way it is measured.
SELECT DISTINCT r.language, i.name, i.name_after_amount, i.unit, CAST(i.amount IS NOT NULL AS INTEGER) AS has_amount
FROM ingredients i
JOIN ingredient_sections s ON s.id = i.section_id
JOIN recipes r ON r.id = s.recipe_id
WHERE r.deleted_at IS NULL;

-- name: ListNameForms :many
SELECT * FROM name_forms;

-- name: SaveNameForm :exec
INSERT INTO name_forms (language, phrase, after, known, one, few, many, other, ai_model, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (language, phrase, after) DO UPDATE
SET known = excluded.known, one = excluded.one, few = excluded.few, many = excluded.many, other = excluded.other,
    ai_model = excluded.ai_model, created_at = excluded.created_at;

-- name: PurgeNameForms :execrows
-- Those without an answer are asked again some day.
DELETE FROM name_forms WHERE known = 0 AND created_at < ?;

-- name: ListCountedIngredients :many
-- Ingredients outside the trash whose name follows a number without a unit,
-- as in "3 jajka". Only their names change when amounts are scaled.
SELECT DISTINCT r.language, i.name, i.name_after_amount, CAST(i.amount AS REAL) AS amount, i.amount_max
FROM ingredients i
JOIN ingredient_sections s ON s.id = i.section_id
JOIN recipes r ON r.id = s.recipe_id
WHERE r.deleted_at IS NULL AND i.unit = '' AND i.amount IS NOT NULL AND i.name_after_amount <> '';

-- name: ListSettings :many
SELECT * FROM settings;

-- name: SaveSetting :exec
INSERT INTO settings (key, value) VALUES (?, ?)
ON CONFLICT (key) DO UPDATE SET value = excluded.value;
