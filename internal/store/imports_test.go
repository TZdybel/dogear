package store

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/pressly/goose/v3"

	"github.com/TZdybel/dogear/internal/ingredient"
)

// TestUpgradeFrom020 opens a database as version 0.2.0 left it: links with
// and without recipes, and a recipe in the trash.
func TestUpgradeFrom020(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "dogear.db")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	sub, _ := fs.Sub(migrations, "migrations")
	p, err := goose.NewProvider(goose.DialectSQLite3, old, sub)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := old.ExecContext(ctx, `
		INSERT INTO imports (id, source_url, created_at) VALUES (3, 'https://e.com/open', 1000), (5, 'https://e.com/cooked', 2000), (9, 'https://e.com/trashed', 3000);
		INSERT INTO recipes (id, title, title_search, language, cover, source_url, created_at, updated_at, deleted_at, rating, notes) VALUES
			(1, 'Old', 'old', 'pl', 'a.jpg', 'https://e.com/cooked', 1, 1, NULL, 9, 'salt'), (2, 'New', 'new', 'pl', '', 'https://e.com/cooked', 2, 2, NULL, NULL, ''),
			(3, 'Gone', 'gone', 'pl', 'b.jpg', 'https://e.com/trashed', 3, 3, 4, NULL, '');
		INSERT INTO ingredient_sections (id, recipe_id, position) VALUES (1, 1, 0);
		INSERT INTO ingredients (section_id, position, amount, unit, name_after_amount, original_text) VALUES (1, 0, 2, 'cup_250', 'mleka', '2 szklanki mleka');
		INSERT INTO steps (recipe_id, position, text) VALUES (1, 0, 'Wymieszaj.');`); err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	st, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	links, err := st.ListImports(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	want := []Import{
		{ID: 9, SourceURL: "https://e.com/trashed", Status: Saved, CreatedAt: time.UnixMilli(3000).UTC()},
		{ID: 5, SourceURL: "https://e.com/cooked", Status: Saved, CreatedAt: time.UnixMilli(2000).UTC(), RecipeID: 2},
		{ID: 3, SourceURL: "https://e.com/open", Status: Received, CreatedAt: time.UnixMilli(1000).UTC()},
	}
	if !reflect.DeepEqual(links, want) {
		t.Errorf("links after the upgrade:\n got %+v\nwant %+v", links, want)
	}
	if n, _ := st.CountOpenImports(ctx); n != 2 {
		t.Errorf("%d open links, want 2 as before", n)
	}
	// Nothing starts by itself.
	if i, err := st.ClaimImport(ctx, t0); i != nil || err != nil {
		t.Errorf("an old link was taken from the queue: %+v %v", i, err)
	}
	r, err := st.GetRecipe(ctx, 1)
	if err != nil || *r.Rating != 9 || r.Notes != "salt" || r.Steps[0].Text != "Wymieszaj." || r.Steps[0].Guessed || r.Sections[0].Ingredients[0].Source != "" {
		t.Errorf("recipe after the upgrade: %+v %v", r, err)
	}
	if err := st.RestoreRecipe(ctx, 3); err != nil {
		t.Fatal(err)
	}
	if i, _ := st.GetImport(ctx, 9); i.RecipeID != 3 {
		t.Error("a recipe from the trash lost its link")
	}
	// A new import gets a number that was never used.
	if id, _, err := st.AddImport(ctx, NewImport{SourceURL: "https://e.com/new"}, t0); id != 10 || err != nil {
		t.Errorf("new import %d %v", id, err)
	}
}

func draft() *Draft {
	return &Draft{Missing: []string{"time"}, Recipe: Recipe{
		Title: "Ciasto", Language: "pl", Categories: []string{"baking"}, Servings: ptr(8),
		Sections: []Section{{Ingredients: []Ingredient{
			{Parts: ingredient.Parts{Amount: ptr(200.0), Unit: "g", Name: "mąka", NameAfterAmount: "mąki", Original: "200 g mąki"}, Source: Stated},
			{Parts: ingredient.Parts{Amount: ptr(2.0), Name: "jajko", NameAfterAmount: "jajka", Original: "jajka"}, Source: Guessed},
		}}},
		Steps: []Step{{Text: "Wymieszaj."}},
	}}
}

// step takes the next import and fails the test if it is not the wanted one.
func claim(t *testing.T, st *Store, now time.Time, want int64) *Import {
	t.Helper()
	i, err := st.ClaimImport(context.Background(), now)
	if err != nil {
		t.Fatal(err)
	}
	got := int64(0)
	if i != nil {
		got = i.ID
	}
	if got != want {
		t.Fatalf("took import %d from the queue, want %d", got, want)
	}
	return i
}

func must(t *testing.T, errs ...error) {
	t.Helper()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
}

func TestImportBecomesRecipe(t *testing.T) {
	ctx := context.Background()
	st := open(t)
	id, _, err := st.AddImport(ctx, NewImport{SourceURL: "https://e.com/a?utm_source=x", PageURL: "https://e.com/a"}, t0)
	must(t, err)
	i := claim(t, st, t0, id)
	claim(t, st, t0, 0) // only once
	i.SourceText, i.Cover, i.Author = "200 g mąki, jajka", "c.jpg", "ola"
	must(t, st.SaveImportSource(ctx, i), st.FinishImport(ctx, id, Result{Status: Ready, Draft: draft(), TokensIn: 5}))

	if cards, _ := st.ListCards(ctx); len(cards) != 0 {
		t.Error("a draft is in the cookbook")
	}
	if covers, _ := st.Covers(ctx); !slices.Contains(covers, "c.jpg") {
		t.Error("the cover of a draft does not count as used")
	}
	got, err := st.GetImport(ctx, id)
	must(t, err)
	want := draft()
	want.Number()
	if !reflect.DeepEqual(got.Draft, want) {
		t.Errorf("draft changed on the way:\n got %+v\nwant %+v", got.Draft, want)
	}

	// The same page shared again, with other tracking.
	again, existed, err := st.AddImport(ctx, NewImport{SourceURL: "https://e.com/a?utm_source=y", PageURL: "https://e.com/a"}, t0)
	if again != id || !existed || err != nil {
		t.Errorf("shared again: %d %v %v", again, existed, err)
	}
	if got, _ := st.GetImport(ctx, id); got.Status != Ready {
		t.Errorf("sharing again threw the draft away: %s", got.Status)
	}

	r := got.Draft.Recipe
	r.Cover = got.Cover
	recipe, err := st.SaveDraft(ctx, id, &r, t0)
	must(t, err)
	if n, _ := st.CountOpenImports(ctx); n != 0 {
		t.Error("the import is still open")
	}
	if _, err := st.SaveDraft(ctx, id, &r, t0); !errors.Is(err, ErrChanged) {
		t.Errorf("saved twice: %v", err)
	}
	if cards, _ := st.ListCards(ctx); len(cards) != 1 {
		t.Errorf("%d recipes, want 1", len(cards))
	}
	saved, err := st.GetRecipe(ctx, recipe)
	must(t, err)
	if saved.Sections[0].Ingredients[1].Source != Guessed {
		t.Error("the mark of a guess is gone")
	}
}

func TestQueueWaitsAndRecovers(t *testing.T) {
	ctx := context.Background()
	st := open(t)
	a, _, _ := st.AddImport(ctx, NewImport{SourceURL: "https://e.com/a"}, t0)
	b, _, _ := st.AddImport(ctx, NewImport{Text: "Ciasto: 2 jajka"}, t0)
	claim(t, st, t0, a)
	must(t, st.RequeueImport(ctx, a, "blocked", 1, t0.Add(time.Minute)))
	if at, err := st.NextImportAt(ctx); !at.Equal(t0.Add(time.Minute)) || err != nil {
		t.Errorf("next try at %v %v", at, err)
	}
	if i := claim(t, st, t0, b); !i.Pasted || i.SourceURL != "" || i.SourceText != "Ciasto: 2 jajka" {
		t.Errorf("pasted text: %+v", i)
	}
	must(t, st.FinishImport(ctx, b, Result{Status: NoRecipe}))
	claim(t, st, t0.Add(59*time.Second), 0)
	if i := claim(t, st, t0.Add(time.Minute), a); i.Attempts != 1 {
		t.Errorf("attempts %d", i.Attempts)
	}

	// Cut off again and again: the third time is the last.
	must(t, st.RequeueImport(ctx, a, "", 0, time.Time{}))
	for n := range 3 {
		claim(t, st, t0, a)
		if count, err := st.RecoverImports(ctx); count != 1 || err != nil {
			t.Fatalf("recover %d: %d %v", n, count, err)
		}
	}
	if i, _ := st.GetImport(ctx, a); i.Status != Failed || i.Reason != "interrupted" {
		t.Errorf("after three crashes: %s %s", i.Status, i.Reason)
	}

	// Someone removes an import while it runs: the result must not bring it back.
	must(t, st.StartImport(ctx, a, t0))
	claim(t, st, t0, a)
	must(t, st.RemoveImport(ctx, a, t0), st.FinishImport(ctx, a, Result{Status: Ready, Draft: draft()}))
	if list, _ := st.ListImports(ctx, 10); len(list) != 1 {
		t.Errorf("%d imports on the list, want 1", len(list))
	}
	must(t, st.RestoreImport(ctx, a))
	if n, err := st.PurgeImports(ctx, t0.Add(time.Hour)); n != 0 || err != nil {
		t.Errorf("purged %d restored imports %v", n, err)
	}
}

func TestSharedAgain(t *testing.T) {
	ctx := context.Background()
	st := open(t)
	add := func(n NewImport) (int64, Status) {
		t.Helper()
		id, _, err := st.AddImport(ctx, n, t0)
		must(t, err)
		i, err := st.GetImport(ctx, id)
		must(t, err)
		return id, i.Status
	}
	link := NewImport{SourceURL: "https://e.com/a", PageURL: "https://e.com/a"}
	waiting := link
	waiting.Wait = true
	id, status := add(waiting)
	if status != Received {
		t.Errorf("without an AI key: %s", status)
	}
	if _, status = add(link); status != Queued {
		t.Errorf("an old link shared again: %s", status)
	}
	claim(t, st, t0, id)
	must(t, st.FinishImport(ctx, id, Result{Status: Failed, Reason: "gone"}))
	if _, status = add(link); status != Queued {
		t.Errorf("a failed link shared again: %s", status)
	}
	claim(t, st, t0, id)
	must(t, st.FinishImport(ctx, id, Result{Status: NeedsVideo, Draft: draft()}), st.RemoveImport(ctx, id, t0))
	if _, status = add(link); status != NeedsVideo {
		t.Errorf("a removed link shared again: %s", status)
	}
	if list, _ := st.ListImports(ctx, 10); len(list) != 1 {
		t.Error("a removed link did not come back")
	}
	withText := link
	withText.Text = "the whole recipe"
	if _, status = add(withText); status != Queued {
		t.Errorf("link with text: %s", status)
	}

	// A recipe written by hand has this source already.
	r := sample()
	r.SourceURL = "https://e.com/b"
	recipe, err := st.CreateRecipe(ctx, r, t0)
	must(t, err)
	other, existed, err := st.AddImport(ctx, NewImport{SourceURL: "https://e.com/b?x=1", PageURL: "https://e.com/b"}, t0)
	if i, _ := st.GetImport(ctx, other); !existed || err != nil || i.RecipeID != recipe || i.Status != Saved {
		t.Errorf("known recipe: %v %+v %v", existed, i, err)
	}
	if _, rid, err := st.FindOther(ctx, id, "https://e.com/b"); rid != recipe || err != nil {
		t.Errorf("FindOther: recipe %d %v", rid, err)
	}
	if iid, rid, err := st.FindOther(ctx, id, "https://e.com/a"); iid != 0 || rid != 0 || err != nil {
		t.Errorf("an import found itself: %d %d %v", iid, rid, err)
	}
}
