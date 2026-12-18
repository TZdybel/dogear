-- +goose Up
-- One row per link shared with or pasted into Dogear. This is the start of
-- the Import entity (PRD 5.1); later milestones add columns by migration.
CREATE TABLE imports (
    id         INTEGER PRIMARY KEY,
    source_url TEXT    NOT NULL UNIQUE,
    status     TEXT    NOT NULL DEFAULT 'received',
    created_at INTEGER NOT NULL -- Unix time in milliseconds, UTC
);

-- +goose Down
DROP TABLE imports;
