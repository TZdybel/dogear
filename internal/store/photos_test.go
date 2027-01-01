package store

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// TestPhotos: they are kept as long as the draft is, and are gone with it.
func TestPhotos(t *testing.T) {
	ctx, now := context.Background(), time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	st, err := Open(ctx, filepath.Join(t.TempDir(), "dogear.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	covers := func(want ...string) {
		t.Helper()
		got, err := st.Covers(ctx)
		slices.Sort(got)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("pictures in use: %v %v, want %v", got, err, want)
		}
	}
	id, _, err := st.AddImport(ctx, NewImport{Photos: []string{"b.jpg", "a.jpg"}}, now)
	must(t, err)
	removed, _, err := st.AddImport(ctx, NewImport{Photos: []string{"c.jpg"}}, now)
	must(t, err, st.RemoveImport(ctx, removed, now))
	covers("a.jpg", "b.jpg", "c.jpg")

	i := claim(t, st, now, id)
	if !slices.Equal(i.Photos, []string{"b.jpg", "a.jpg"}) {
		t.Errorf("photos %v", i.Photos)
	}
	must(t, st.SaveImportText(ctx, id, "2 eggs", Result{Model: "m", TokensIn: 5, TokensOut: 2}),
		st.FinishImport(ctx, id, Result{Status: Ready, Draft: draft(), Model: "m", TokensIn: 10, TokensOut: 1}))
	if row, err := st.queries.GetImport(ctx, id); err != nil || row.TokensIn != 15 || row.TokensOut != 3 {
		t.Errorf("used up %d and %d, %v", row.TokensIn, row.TokensOut, err)
	}
	if _, err := st.SaveDraft(ctx, id, &Recipe{Title: "Eggs"}, now); err != nil {
		t.Fatal(err)
	}
	covers("c.jpg")
	got, err := st.GetImport(ctx, id)
	if err != nil || len(got.Photos) != 0 || !got.Pasted || got.SourceText != "2 eggs" {
		t.Errorf("%+v %v", got, err)
	}
	if _, err := st.PurgeImports(ctx, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	covers()

	// A list that can't be read must stop the clean-up: it would delete photos in use.
	if _, err := st.sqlDB.ExecContext(ctx, `UPDATE imports SET photos = '[' WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Covers(ctx); err == nil {
		t.Error("a broken list of photos was ignored")
	}
}
