-- +goose Up
-- What the AI said about foods that Dogear's own table lacks. Nothing here
-- belongs to a recipe, and all of it can be asked again.
CREATE TABLE foods (
    language   TEXT    NOT NULL, -- of the name
    name       TEXT    NOT NULL, -- as nutrition.Key returns it
    unit       TEXT    NOT NULL, -- 'g', 'ml' or the code of a unit that is counted, such as 'piece'
    known      INTEGER NOT NULL, -- 0: there was no answer that can be used
    kcal       REAL    NOT NULL DEFAULT 0, -- this and the next three: in 100 g
    protein    REAL    NOT NULL DEFAULT 0,
    fat        REAL    NOT NULL DEFAULT 0,
    carbs      REAL    NOT NULL DEFAULT 0,
    grams      REAL    NOT NULL DEFAULT 0, -- weight of one unit
    ai_model   TEXT    NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL, -- Unix time in milliseconds, UTC
    PRIMARY KEY (language, name, unit)
) WITHOUT ROWID;

-- +goose Down
DROP TABLE foods;
