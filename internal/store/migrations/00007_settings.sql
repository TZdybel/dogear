-- +goose Up
-- What people changed on the Settings page, or gave as an environment variable
-- at the first start. A setting without a row has its default. Never a key: no
-- login protects that page.
CREATE TABLE settings (
    key   TEXT NOT NULL PRIMARY KEY, -- a settings.Key, such as 'language'
    value TEXT NOT NULL
) WITHOUT ROWID;

-- +goose Down
DROP TABLE settings;
