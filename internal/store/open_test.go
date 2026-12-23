package store

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pressly/goose/v3"
)

// TestNewerDatabase: an older version must not touch what a newer one wrote.
func TestNewerDatabase(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "dogear.db")
	st, err := Open(ctx, path)
	must(t, err, st.Close())
	raw, err := sql.Open("sqlite", path)
	must(t, err)
	_, err = raw.ExecContext(ctx, `INSERT INTO goose_db_version (version_id, is_applied) VALUES (9999, 1)`)
	must(t, err, raw.Close())
	if st, err := Open(ctx, path); !errors.Is(err, ErrNewer) {
		_ = st.Close()
		t.Errorf("opened a newer database: %v", err)
	}
}

// TestOddPaths: signs with a meaning in addresses are ordinary ones in the names
// of folders.
func TestOddPaths(t *testing.T) {
	ctx := context.Background()
	for _, name := range []string{"a b", "a#b", "a?b=c", "50%25", "żółć"} {
		dir := filepath.Join(t.TempDir(), name)
		must(t, os.Mkdir(dir, 0o700))
		path := filepath.Join(dir, "dogear.db")
		st, err := Open(ctx, path)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		_, err = st.CreateRecipe(ctx, &Recipe{Title: "Zupa"}, time.Now())
		must(t, err, st.Snapshot(ctx, filepath.Join(dir, "copy.db")), st.Close())
		for _, file := range []string{"dogear.db", "copy.db"} {
			if _, err := os.Stat(filepath.Join(dir, file)); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}
	}
}

// TestBeforeUpdate: what runs before a migration sees the old data, and if it
// fails, nothing is changed.
func TestBeforeUpdate(t *testing.T) {
	ctx := context.Background()
	calls := 0
	count := func(context.Context, *Store) error { calls++; return nil }

	// A new database has nothing to lose, and an up-to-date one is left alone.
	fresh := filepath.Join(t.TempDir(), "dogear.db")
	for range 2 {
		st, err := OpenWith(ctx, fresh, count)
		must(t, err, st.Close())
	}
	if calls != 0 {
		t.Errorf("called %d times without an update", calls)
	}

	path := filepath.Join(t.TempDir(), "dogear.db")
	old, err := sql.Open("sqlite", path)
	must(t, err)
	sub, err := fs.Sub(migrations, "migrations")
	must(t, err)
	p, err := goose.NewProvider(goose.DialectSQLite3, old, sub)
	must(t, err)
	_, err = p.UpTo(ctx, 6)
	must(t, err)
	_, err = old.ExecContext(ctx, `INSERT INTO recipes (title, title_search, language, created_at, updated_at) VALUES ('Placki', 'placki', 'pl', 1, 1)`)
	must(t, err)
	version := func() (n int64) {
		n, err := p.GetDBVersion(ctx)
		must(t, err)
		return n
	}

	full := errors.New("disk full")
	if _, err := OpenWith(ctx, path, func(context.Context, *Store) error { return full }); !errors.Is(err, full) || version() != 6 {
		t.Errorf("version %d after a failed copy: %v", version(), err)
	}
	copied := filepath.Join(t.TempDir(), "copy.db")
	st, err := OpenWith(ctx, path, func(ctx context.Context, before *Store) error { return before.Snapshot(ctx, copied) })
	must(t, err, st.Close())
	if version() <= 6 {
		t.Error("not updated")
	}
	before, err := sql.Open("sqlite", copied)
	must(t, err)
	defer func() { _ = before.Close() }()
	var title string
	var tables int
	must(t, before.QueryRowContext(ctx, `SELECT title FROM recipes`).Scan(&title),
		before.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE name = 'settings'`).Scan(&tables), old.Close())
	if title != "Placki" || tables != 0 {
		t.Errorf("the copy has %q and %d tables from after the update", title, tables)
	}
}
