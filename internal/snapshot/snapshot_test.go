package snapshot

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/TZdybel/dogear/internal/store"
)

var day = time.Date(2026, 12, 25, 3, 0, 0, 0, time.UTC)

// TestRestore makes copies of a real database for ten days and starts from
// the newest one.
func TestRestore(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	st, err := store.Open(ctx, filepath.Join(dir, "dogear.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	f, err := Open(filepath.Join(dir, "snapshots"), st)
	if err != nil {
		t.Fatal(err)
	}
	if !f.Last().IsZero() {
		t.Error("a copy before the first one")
	}
	for n := range 10 {
		if _, err := st.CreateRecipe(ctx, &store.Recipe{Title: "Zupa", Language: "pl"}, day); err != nil {
			t.Fatal(err)
		}
		now := day.AddDate(0, 0, n)
		if made, err := f.Daily(ctx, now); !made || err != nil {
			t.Fatalf("day %d: %v %v", n, made, err)
		}
		if made, err := f.Daily(ctx, now.Add(time.Hour)); made || err != nil {
			t.Fatalf("day %d, an hour later: %v %v", n, made, err)
		}
	}
	all, _ := f.all()
	if len(all) != Keep || all[0] != "dogear-2026-12-28.db" || all[6] != "dogear-2027-01-03.db" || f.Last().IsZero() {
		t.Errorf("kept %v", all)
	}

	// Restoring is copying the file into the place of the database.
	data, err := os.ReadFile(filepath.Join(dir, "snapshots", all[6]))
	if err != nil {
		t.Fatal(err)
	}
	restored := filepath.Join(t.TempDir(), "dogear.db")
	if err := os.WriteFile(restored, data, 0o600); err != nil {
		t.Fatal(err)
	}
	again, err := store.Open(ctx, restored)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = again.Close() }()
	if cards, err := again.ListCards(ctx); len(cards) != 10 || err != nil {
		t.Errorf("%d recipes after restoring, want 10 (%v)", len(cards), err)
	}
}

// TestBeforeUpdate: only the last such copy stays, and it is none of the daily
// ones.
func TestBeforeUpdate(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	st, err := store.Open(ctx, filepath.Join(dir, "dogear.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	f, err := Open(filepath.Join(dir, "snapshots"), st)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := st.CreateRecipe(ctx, &store.Recipe{Title: "Zupa"}, day); err != nil {
			t.Fatal(err)
		}
		if err := f.BeforeUpdate(ctx); err != nil {
			t.Fatal(err)
		}
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "snapshots"))
	if len(entries) != 1 || !f.Last().IsZero() {
		t.Errorf("left %v, last daily copy %v", entries, f.Last())
	}
	copied, err := store.Open(ctx, filepath.Join(dir, "snapshots", beforeUpdate))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = copied.Close() }()
	if cards, err := copied.ListCards(ctx); len(cards) != 2 || err != nil {
		t.Errorf("%d recipes in the copy, want 2 (%v)", len(cards), err)
	}
}

type broken struct{}

func (broken) Snapshot(_ context.Context, path string) error {
	_ = os.WriteFile(path, []byte("half"), 0o600)
	return errors.New("disk full")
}

// TestUnfinished: a copy that fails leaves the good ones alone.
func TestUnfinished(t *testing.T) {
	dir := t.TempDir()
	f, err := Open(dir, broken{})
	if err != nil {
		t.Fatal(err)
	}
	for n := range Keep {
		if err := os.WriteFile(filepath.Join(dir, "dogear-"+day.AddDate(0, 0, n).Format(time.DateOnly)+".db"), []byte("good"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	before, _ := f.all()
	if made, err := f.Daily(context.Background(), day.AddDate(0, 0, 20)); made || err == nil {
		t.Errorf("a failed copy counts: %v %v", made, err)
	}
	entries, _ := os.ReadDir(dir)
	if after, _ := f.all(); !slices.Equal(before, after) || len(entries) != Keep {
		t.Errorf("left %v", entries)
	}
}
