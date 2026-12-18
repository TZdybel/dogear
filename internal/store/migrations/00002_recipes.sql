-- +goose Up
-- The cookbook (PRD 5.1). Text that may be missing is '' and numbers that
-- may be missing are NULL. Times are Unix milliseconds in UTC.
CREATE TABLE recipes (
    -- AUTOINCREMENT: the number of a deleted recipe is never used again.
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    title        TEXT    NOT NULL CHECK (title <> ''),
    title_search TEXT    NOT NULL, -- title as textfold.Fold returns it
    language     TEXT    NOT NULL, -- of the recipe, such as 'pl'; its units are shown in it
    servings     INTEGER,
    prep_minutes INTEGER,
    cook_minutes INTEGER,
    rating       INTEGER CHECK (rating BETWEEN 0 AND 10), -- NULL: not rated yet
    notes        TEXT    NOT NULL DEFAULT '',
    cover        TEXT    NOT NULL DEFAULT '', -- file name in the pictures folder
    author       TEXT    NOT NULL DEFAULT '',
    source_url   TEXT    NOT NULL DEFAULT '',
    created_at   INTEGER NOT NULL,
    updated_at   INTEGER NOT NULL, -- last change in the form, not of rating or notes
    deleted_at   INTEGER           -- set while the recipe is in the trash
);
CREATE INDEX recipes_source_url ON recipes (source_url);

-- Categories are fixed codes, such as 'soup'. Their names are translations.
CREATE TABLE recipe_categories (
    recipe_id INTEGER NOT NULL REFERENCES recipes (id) ON DELETE CASCADE,
    category  TEXT    NOT NULL,
    PRIMARY KEY (recipe_id, category)
) WITHOUT ROWID;

CREATE TABLE ingredient_sections (
    id        INTEGER PRIMARY KEY,
    recipe_id INTEGER NOT NULL REFERENCES recipes (id) ON DELETE CASCADE,
    position  INTEGER NOT NULL,
    name      TEXT    NOT NULL DEFAULT '' -- '' for ingredients without a section
);
CREATE INDEX ingredient_sections_recipe ON ingredient_sections (recipe_id);

-- An ingredient is stored in parts, so that amounts can be scaled and
-- converted later, next to the wording it came from (PRD 5.2, 5.3).
CREATE TABLE ingredients (
    id                INTEGER PRIMARY KEY,
    section_id        INTEGER NOT NULL REFERENCES ingredient_sections (id) ON DELETE CASCADE,
    position          INTEGER NOT NULL,
    amount            REAL,
    amount_max        REAL,                    -- upper bound, as in "1-2"
    unit              TEXT NOT NULL DEFAULT '', -- fixed code, such as 'tbsp'; '' for none
    name              TEXT NOT NULL DEFAULT '', -- basic form ("masło"); '' when not known
    name_after_amount TEXT NOT NULL DEFAULT '', -- form after the amount ("masła"); '' when not known
    remark            TEXT NOT NULL DEFAULT '', -- "drobno posiekana"
    original_text     TEXT NOT NULL,
    CHECK (name <> '' OR name_after_amount <> ''),
    CHECK (amount_max IS NULL OR amount IS NOT NULL)
);
CREATE INDEX ingredients_section ON ingredients (section_id);

CREATE TABLE steps (
    id        INTEGER PRIMARY KEY,
    recipe_id INTEGER NOT NULL REFERENCES recipes (id) ON DELETE CASCADE,
    position  INTEGER NOT NULL,
    text      TEXT    NOT NULL
);
CREATE INDEX steps_recipe ON steps (recipe_id);

-- +goose Down
DROP TABLE steps;
DROP TABLE ingredients;
DROP TABLE ingredient_sections;
DROP TABLE recipe_categories;
DROP TABLE recipes;
