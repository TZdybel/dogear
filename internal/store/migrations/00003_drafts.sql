-- +goose Up
-- Imports now turn into drafts (PRD 5.1, 10). The table is rebuilt because
-- pasted text has no link, so source_url must be allowed to be NULL. Every
-- row keeps its number. 'received' means: saved, waits for someone to start
-- it. That is the state of all links from before this version.
CREATE TABLE imports_new (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    source_url   TEXT    UNIQUE,              -- as it was shared; NULL for pasted text without a link
    page_url     TEXT    NOT NULL DEFAULT '', -- after short links and without tracking; '' until known
    pasted       INTEGER NOT NULL DEFAULT 0,  -- 1: source_text was typed by a person, nothing is downloaded
    status       TEXT    NOT NULL DEFAULT 'received',
    reason       TEXT    NOT NULL DEFAULT '', -- code of what went wrong or is being waited for
    attempts     INTEGER NOT NULL DEFAULT 0,  -- failed tries since someone last started it
    queued_at    INTEGER,
    next_at      INTEGER,                     -- not before this time; NULL: now
    source_text  TEXT    NOT NULL DEFAULT '', -- what the recipe is read from
    source_extra TEXT    NOT NULL DEFAULT '', -- more for the AI that nobody needs to see
    title        TEXT    NOT NULL DEFAULT '',
    author       TEXT    NOT NULL DEFAULT '',
    cover        TEXT    NOT NULL DEFAULT '', -- file name in the pictures folder
    draft        TEXT    NOT NULL DEFAULT '', -- JSON, see store.Draft
    ai_model     TEXT    NOT NULL DEFAULT '',
    tokens_in    INTEGER NOT NULL DEFAULT 0,
    tokens_out   INTEGER NOT NULL DEFAULT 0,
    recipe_id    INTEGER REFERENCES recipes (id) ON DELETE SET NULL,
    created_at   INTEGER NOT NULL, -- Unix time in milliseconds, UTC
    removed_at   INTEGER           -- taken off the list; deleted for good later
);

INSERT INTO imports_new (id, source_url, status, recipe_id, created_at)
SELECT i.id, i.source_url,
       CASE WHEN r.recipe_id IS NULL THEN i.status ELSE 'saved' END,
       r.recipe_id, i.created_at
FROM imports i
LEFT JOIN (SELECT source_url,
                  COALESCE(MAX(CASE WHEN deleted_at IS NULL THEN id END), MAX(id)) AS recipe_id
           FROM recipes WHERE source_url <> '' GROUP BY source_url) r
       ON r.source_url = i.source_url;

DROP TABLE imports;
ALTER TABLE imports_new RENAME TO imports;
CREATE INDEX imports_page_url ON imports (page_url);
CREATE INDEX imports_recipe ON imports (recipe_id);

ALTER TABLE recipes ADD COLUMN original_text TEXT NOT NULL DEFAULT '';   -- description or page the recipe was read from
ALTER TABLE recipes ADD COLUMN author_calories TEXT NOT NULL DEFAULT ''; -- as the author wrote it

-- Where the amount comes from: '' typed by a person, 'stated' found in the
-- original text, 'guessed' by the AI, 'confirmed' guessed and then checked.
ALTER TABLE ingredients ADD COLUMN amount_source TEXT NOT NULL DEFAULT '';
ALTER TABLE steps ADD COLUMN guessed INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE steps DROP COLUMN guessed;
ALTER TABLE ingredients DROP COLUMN amount_source;
ALTER TABLE recipes DROP COLUMN author_calories;
ALTER TABLE recipes DROP COLUMN original_text;
CREATE TABLE imports_old (
    id         INTEGER PRIMARY KEY,
    source_url TEXT    NOT NULL UNIQUE,
    status     TEXT    NOT NULL DEFAULT 'received',
    created_at INTEGER NOT NULL
);
INSERT INTO imports_old (id, source_url, created_at)
SELECT id, source_url, created_at FROM imports WHERE source_url IS NOT NULL;
DROP TABLE imports;
ALTER TABLE imports_old RENAME TO imports;
