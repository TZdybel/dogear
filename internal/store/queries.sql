-- name: CreateImport :one
INSERT INTO imports (source_url, created_at)
VALUES (?, ?)
ON CONFLICT (source_url) DO NOTHING
RETURNING id;

-- name: GetImport :one
SELECT id, source_url, status, created_at
FROM imports
WHERE id = ?;

-- name: GetImportByURL :one
SELECT id, source_url, status, created_at
FROM imports
WHERE source_url = ?;

-- name: ListImports :many
-- With the newest recipe written from each link, or 0.
SELECT i.id, i.source_url, i.status, i.created_at,
       CAST(COALESCE((SELECT MAX(r.id) FROM recipes r
                      WHERE r.source_url = i.source_url AND r.deleted_at IS NULL), 0) AS INTEGER) AS recipe_id
FROM imports i
ORDER BY i.id DESC
LIMIT ?;

-- name: CountOpenImports :one
SELECT COUNT(*)
FROM imports i
WHERE NOT EXISTS (SELECT 1 FROM recipes r
                  WHERE r.source_url = i.source_url AND r.deleted_at IS NULL);

-- name: ListCards :many
SELECT r.id, r.title, r.title_search, r.rating, r.cover,
       CAST(COALESCE((SELECT GROUP_CONCAT(c.category) FROM recipe_categories c
                      WHERE c.recipe_id = r.id), '') AS TEXT) AS categories
FROM recipes r
WHERE r.deleted_at IS NULL
ORDER BY r.created_at DESC, r.id DESC;

-- name: GetRecipe :one
SELECT id, title, title_search, language, servings, prep_minutes, cook_minutes, rating,
       notes, cover, author, source_url, created_at, updated_at, deleted_at
FROM recipes
WHERE id = ?;

-- name: ListCategories :many
SELECT category FROM recipe_categories WHERE recipe_id = ?;

-- name: ListSections :many
SELECT id, recipe_id, position, name
FROM ingredient_sections
WHERE recipe_id = ?
ORDER BY position;

-- name: ListIngredients :many
SELECT i.id, i.section_id, i.position, i.amount, i.amount_max, i.unit, i.name,
       i.name_after_amount, i.remark, i.original_text
FROM ingredients i
JOIN ingredient_sections s ON s.id = i.section_id
WHERE s.recipe_id = ?
ORDER BY s.position, i.position;

-- name: ListSteps :many
SELECT text FROM steps WHERE recipe_id = ? ORDER BY position;

-- name: CreateRecipe :one
INSERT INTO recipes (title, title_search, language, servings, prep_minutes, cook_minutes,
                     cover, author, source_url, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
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
                         name_after_amount, remark, original_text)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: AddStep :exec
INSERT INTO steps (recipe_id, position, text) VALUES (?, ?, ?);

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

-- name: PurgeTrash :execrows
DELETE FROM recipes WHERE deleted_at < ?;

-- name: ListCovers :many
-- Includes recipes in the trash: they can still be restored.
SELECT cover FROM recipes WHERE cover <> '';
