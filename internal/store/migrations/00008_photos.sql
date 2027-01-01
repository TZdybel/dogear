-- +goose Up
-- Recipes can be read from photos, such as pages of a cookbook. This is a JSON
-- list of file names in the pictures folder, or '' if there are none. The list
-- is emptied when the draft becomes a recipe: what the photos said stays in
-- source_text.
ALTER TABLE imports ADD COLUMN photos TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE imports DROP COLUMN photos;
