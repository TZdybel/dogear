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

var t0 = time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)

func ptr[T any](v T) *T { return &v }

func open(t *testing.T) *Store {
	t.Helper()
	st, err := Open(context.Background(), filepath.Join(t.TempDir(), "dogear.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func sample() *Recipe {
	return &Recipe{
		Title: "Żurek", Language: "pl", Servings: ptr(4), PrepMinutes: ptr(20), Categories: []string{"soup", "dinner"},
		Cover: "a.jpg", Author: "Magda", SourceURL: "https://example.com/zurek",
		Sections: []Section{
			{Ingredients: []Ingredient{
				{Parts: ingredient.Parts{Amount: ptr(0.5), Unit: "l", NameAfterAmount: "zakwasu", Original: "0,5 l zakwasu"}},
				{Parts: ingredient.Parts{Amount: ptr(1.0), AmountMax: ptr(2.0), Unit: "clove", NameAfterAmount: "czosnku", Original: "1-2 ząbki czosnku"}},
			}},
			{Name: "Dodatki", Ingredients: []Ingredient{
				{Parts: ingredient.Parts{Amount: ptr(3.0), NameAfterAmount: "jajka", Remark: "na twardo", Original: "3 jajka (na twardo)"}, Source: Guessed},
			}},
		},
		Steps:    []Step{{Text: "Zagotuj."}, {Text: "Podawaj.", Guessed: true}},
		Original: "Żurek od babci. #zurek", Calories: "350 kcal / porcja",
	}
}

// TestUpgradeFrom010 opens a database as version 0.1.0 left it.
func TestUpgradeFrom010(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "dogear.db")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	p, err := goose.NewProvider(goose.DialectSQLite3, old, sub)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := old.ExecContext(ctx, `INSERT INTO imports (source_url, created_at) VALUES ('https://example.com/1', 1000), ('https://example.com/2', 2000)`); err != nil {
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
		{ID: 2, SourceURL: "https://example.com/2", Status: Received, CreatedAt: time.UnixMilli(2000).UTC()},
		{ID: 1, SourceURL: "https://example.com/1", Status: Received, CreatedAt: time.UnixMilli(1000).UTC()},
	}
	if !reflect.DeepEqual(links, want) {
		t.Errorf("links after the upgrade:\n got %+v\nwant %+v", links, want)
	}
	if _, err := st.CreateRecipe(ctx, sample(), t0); err != nil {
		t.Errorf("new tables missing: %v", err)
	}
}

func TestRecipeRoundTrip(t *testing.T) {
	ctx := context.Background()
	st := open(t)
	in := sample()
	id, err := st.CreateRecipe(ctx, in, t0)
	if err != nil {
		t.Fatal(err)
	}
	got, err := st.GetRecipe(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if got.Rating != nil || got.Notes != "" || !got.CreatedAt.Equal(t0) {
		t.Errorf("a new recipe should be unrated and without notes: %+v", got)
	}
	want := sample()
	want.ID, want.CreatedAt, want.Revision = id, t0, t0.UnixMilli()
	want.Categories = []string{"dinner", "soup"} // in the fixed order
	for i := range got.Sections {
		for j := range got.Sections[i].Ingredients {
			want.Sections[i].Ingredients[j].ID = got.Sections[i].Ingredients[j].ID
		}
	}
	for i := range got.Steps {
		want.Steps[i].ID = got.Steps[i].ID
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("recipe changed on the way:\n got %+v\nwant %+v", got, want)
	}

	// Saving the form again keeps rating and notes.
	if err := errors.Join(st.SetRating(ctx, id, ptr(0)), st.SetNotes(ctx, id, "mniej soli")); err != nil {
		t.Fatal(err)
	}
	got.Title, got.Steps = "Żurek biały", []Step{{Text: "Tylko jeden krok."}}
	stale := *got
	if err := st.UpdateRecipe(ctx, got, t0); err != nil {
		t.Fatal(err)
	}
	after, err := st.GetRecipe(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if after.Title != "Żurek biały" || len(after.Steps) != 1 || len(after.Sections) != 2 ||
		after.Rating == nil || *after.Rating != 0 || after.Notes != "mniej soli" || after.Original != sample().Original || after.Calories != sample().Calories {
		t.Errorf("after the update: %+v", after)
	}

	// An older copy must not overwrite a newer one.
	if err := st.UpdateRecipe(ctx, &stale, t0.Add(time.Hour)); !errors.Is(err, ErrChanged) {
		t.Errorf("stale save: got %v, want ErrChanged", err)
	}
	stale.ID = 99
	if err := st.UpdateRecipe(ctx, &stale, t0); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown recipe: got %v, want ErrNotFound", err)
	}
}

func TestRatingLimits(t *testing.T) {
	ctx := context.Background()
	st := open(t)
	id, err := st.CreateRecipe(ctx, &Recipe{Title: "x"}, t0)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []int{-1, 11} {
		if err := st.SetRating(ctx, id, &bad); err == nil {
			t.Errorf("rating %d was accepted", bad)
		}
	}
	if err := errors.Join(st.SetRating(ctx, id, ptr(10)), st.SetRating(ctx, id, nil)); err != nil {
		t.Fatal(err)
	}
	if r, _ := st.GetRecipe(ctx, id); r.Rating != nil {
		t.Error("rating was not cleared")
	}
}

func TestCardsAndTrash(t *testing.T) {
	ctx := context.Background()
	st := open(t)
	old, _ := st.CreateRecipe(ctx, sample(), t0)
	second, err := st.CreateRecipe(ctx, &Recipe{Title: "Bułki"}, t0.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	cards, err := st.ListCards(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(cards) != 2 || cards[0].ID != second || cards[0].Folded != "bulki" || cards[1].Cover != "a.jpg" ||
		!reflect.DeepEqual(cards[1].Categories, []string{"dinner", "soup"}) {
		t.Fatalf("cards: %+v", cards)
	}

	names, err := st.IngredientNames(ctx)
	if err != nil || len(names) != 1 || len(names[old]) != 3 {
		t.Errorf("names of ingredients: %v %v", names, err)
	}

	if err := st.TrashRecipe(ctx, old, t0); err != nil {
		t.Fatal(err)
	}
	if names, err := st.IngredientNames(ctx); err != nil || len(names) != 0 {
		t.Errorf("names from the trash: %v %v", names, err)
	}
	if _, err := st.GetRecipe(ctx, old); !errors.Is(err, ErrNotFound) {
		t.Errorf("a recipe in the trash opened: %v", err)
	}
	if err := st.SetNotes(ctx, old, "x"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a recipe in the trash was changed: %v", err)
	}
	if covers, _ := st.Covers(ctx); !reflect.DeepEqual(covers, []string{"a.jpg"}) {
		t.Errorf("pictures of recipes in the trash must stay: %v", covers)
	}
	if n, err := st.PurgeTrash(ctx, t0); n != 0 || err != nil {
		t.Errorf("purged too early: %d %v", n, err)
	}
	if err := st.RestoreRecipe(ctx, old); err != nil {
		t.Fatal(err)
	}
	if r, err := st.GetRecipe(ctx, old); err != nil || len(r.Sections) != 2 || len(r.Steps) != 2 {
		t.Errorf("restored recipe is incomplete: %+v %v", r, err)
	}

	if err := st.TrashRecipe(ctx, old, t0); err != nil {
		t.Fatal(err)
	}
	if n, err := st.PurgeTrash(ctx, t0.Add(time.Millisecond)); n != 1 || err != nil {
		t.Errorf("purge: %d %v", n, err)
	}
	var left int
	if err := st.sqlDB.QueryRow(`SELECT (SELECT COUNT(*) FROM steps) + (SELECT COUNT(*) FROM ingredients)
		+ (SELECT COUNT(*) FROM ingredient_sections) + (SELECT COUNT(*) FROM recipe_categories)`).Scan(&left); err != nil || left != 0 {
		t.Errorf("parts left behind: %d %v", left, err)
	}
	if cards, _ := st.ListCards(ctx); len(cards) != 1 {
		t.Errorf("the other recipe is gone: %+v", cards)
	}
}

func TestLinksWithRecipes(t *testing.T) {
	ctx := context.Background()
	st := open(t)
	_, _, err := st.AddImport(ctx, NewImport{SourceURL: "https://example.com/zurek"}, t0)
	if err != nil {
		t.Fatal(err)
	}
	check := func(when string, open int, recipe int64) {
		t.Helper()
		n, err := st.CountOpenImports(ctx)
		links, err2 := st.ListImports(ctx, 10)
		if err := errors.Join(err, err2); err != nil || n != open || links[0].RecipeID != recipe {
			t.Errorf("%s: %d open, recipe %d, want %d and %d (%v)", when, n, links[0].RecipeID, open, recipe, err)
		}
	}
	check("new link", 1, 0)
	id, _ := st.CreateRecipe(ctx, sample(), t0)
	check("recipe written", 0, id)
	_ = st.TrashRecipe(ctx, id, t0)
	check("recipe in the trash", 0, 0)
}

// TestFoodsAfterUpgrade opens a database as version 1.0.4 left it.
func TestFoodsAfterUpgrade(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "dogear.db")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	p, err := goose.NewProvider(goose.DialectSQLite3, old, sub)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 4); err != nil {
		t.Fatal(err)
	}
	if _, err := old.ExecContext(ctx, `
		INSERT INTO recipes (id, title, title_search, language, created_at, updated_at, deleted_at) VALUES (1, 'A', 'a', 'pl', 1, 1, NULL), (2, 'B', 'b', 'pl', 1, 1, 5);
		INSERT INTO ingredient_sections (id, recipe_id, position) VALUES (1, 1, 0), (2, 2, 0);
		INSERT INTO ingredients (section_id, position, amount, unit, name, original_text)
		VALUES (1, 0, 5, 'g', 'skyr', ''), (1, 1, 9, 'g', 'skyr', ''), (1, 2, NULL, '', 'sos', ''), (2, 0, 1, 'g', 'kosz', '')`); err != nil {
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
	if r, err := st.GetRecipe(ctx, 1); err != nil || len(r.Sections[0].Ingredients) != 3 {
		t.Fatalf("recipe after the upgrade: %+v %v", r, err)
	}
	used, err := st.UsedIngredients(ctx)
	if err != nil || len(used) != 2 || !slices.Contains(used, UsedIngredient{Language: "pl", Name: "skyr", Unit: "g", HasAmount: true}) || !slices.Contains(used, UsedIngredient{Language: "pl", Name: "sos"}) {
		t.Errorf("used %+v %v", used, err)
	}

	f := Food{FoodKey: FoodKey{"pl", "skyr", "g"}, Model: "test"}
	for range 2 { // the second time it has an answer
		if err := st.SaveFoods(ctx, []Food{f}, t0); err != nil {
			t.Fatal(err)
		}
		if all, err := st.Foods(ctx); err != nil || len(all) != 1 || all[f.FoodKey] != f {
			t.Errorf("foods %+v %v, want %+v", all, err, f)
		}
		f.Known, f.Kcal, f.Protein, f.Fat, f.Carbs, f.Grams = true, 64, 12, 0, 4, 1
	}
	if n, err := st.PurgeFoods(ctx, t0.AddDate(1, 0, 0)); err != nil || n != 0 {
		t.Errorf("forgot %d foods that are known: %v", n, err)
	}
}
