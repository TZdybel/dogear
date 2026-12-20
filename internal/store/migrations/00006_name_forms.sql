-- +goose Up
-- What the AI said about the forms of names after numbers, such as "jajko,
-- jajka, jajek", for when amounts are scaled. Nothing here belongs to a
-- recipe, and all of it can be asked again.
CREATE TABLE name_forms (
    language   TEXT    NOT NULL, -- of the name
    phrase     TEXT    NOT NULL, -- the name as a recipe has it
    after      TEXT    NOT NULL, -- plural category of the number the phrase follows, such as 'one' or 'few'
    known      INTEGER NOT NULL, -- 0: there was no answer that can be used
    one        TEXT    NOT NULL DEFAULT '', -- this and the next three: the form after a number of that category
    few        TEXT    NOT NULL DEFAULT '',
    many       TEXT    NOT NULL DEFAULT '',
    other      TEXT    NOT NULL DEFAULT '',
    ai_model   TEXT    NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL, -- Unix time in milliseconds, UTC
    PRIMARY KEY (language, phrase, after)
) WITHOUT ROWID;

-- +goose Down
DROP TABLE name_forms;
