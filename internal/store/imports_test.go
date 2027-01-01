package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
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
		{ID: 9, SourceURL: "https://e.com/trashed", Status: Saved, CreatedAt: time.UnixMilli(3000).UTC(), TrashedID: 3},
		{ID: 5, SourceURL: "https://e.com/cooked", Status: Saved, CreatedAt: time.UnixMilli(2000).UTC(), RecipeID: 2},
		{ID: 3, SourceURL: "https://e.com/open", Status: Received, CreatedAt: time.UnixMilli(1000).UTC()},
	}
	if !reflect.DeepEqual(links, want) {
		t.Errorf("links after the upgrade:\n got %+v\nwant %+v", links, want)
	}
	if n, _ := st.CountOpenImports(ctx); n != 1 {
		t.Errorf("%d open links, want 1: one has a recipe, and one is in the trash", n)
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

// TestUpgradeFrom030 opens a database as version 0.3.0 left it: posts that
// wait for their video, a finished draft and a recipe with marks.
func TestUpgradeFrom030(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "dogear.db")
	old, err := sql.Open("sqlite", path)
	must(t, err)
	sub, _ := fs.Sub(migrations, "migrations")
	p, err := goose.NewProvider(goose.DialectSQLite3, old, sub)
	must(t, err)
	if _, err := p.UpTo(ctx, 3); err != nil {
		t.Fatal(err)
	}
	const saved = `{"recipe":{"title":"Zupa","language":"pl","sections":[{"ingredients":[{"id":1,"amount":2,"unit":"tbsp","name":"oliwa","name_after_amount":"oliwy","original":"2 łyżki oliwy","source":"stated"},{"id":2,"amount":1,"name":"cebula","original":"cebula","source":"guessed"}]}],"steps":[{"id":3,"text":"Gotuj.","guessed":true}]},"missing":["time"],"where":{"time":["gotowanie zupy"]}}`
	_, err = old.ExecContext(ctx, `
		INSERT INTO imports (id, source_url, page_url, status, reason, source_text, draft, pasted, next_at, created_at) VALUES
			(1, 'https://t.co/1', 'https://t.co/1', 'needs_video', '', 'opis', ?1, 0, NULL, 1),
			(2, 'https://t.co/2', 'https://t.co/2', 'no_recipe', 'not_in_text', 'opis', '{"recipe":{"title":"Obiad","language":"pl"}}', 0, NULL, 1),
			(3, 'https://t.co/3', 'https://t.co/3', 'ready', '', 'opis', ?1, 0, NULL, 1),
			(4, 'https://t.co/4', 'https://t.co/4', 'working', '', 'opis', '', 0, NULL, 1),
			(5, NULL, '', 'queued', 'ai_busy', 'wklejone', '', 1, 5, 1),
			(6, 'https://t.co/6', 'https://t.co/6', 'queued', 'blocked', '', '', 0, 5, 1),
			(7, 'https://t.co/7', 'https://t.co/7', 'no_recipe', '', 'strona', '', 0, NULL, 1);
		INSERT INTO recipes (id, title, title_search, language, created_at, updated_at) VALUES (1, 'Placki', 'placki', 'pl', 1, 1);
		INSERT INTO ingredient_sections (id, recipe_id, position) VALUES (1, 1, 0);
		INSERT INTO ingredients (section_id, position, amount, name, original_text, amount_source) VALUES (1, 0, 2, 'jajko', '2 jajka', 'guessed');
		INSERT INTO steps (recipe_id, position, text, guessed) VALUES (1, 0, 'Usmaż.', 1);`, saved)
	must(t, err, old.Close())

	st, err := Open(ctx, path)
	must(t, err)
	defer func() { _ = st.Close() }()
	for id, want := range map[int64]Stage{1: StageWatch, 2: StageWatch, 3: "", 4: StageRead, 5: "", 6: "", 7: ""} {
		if i, err := st.GetImport(ctx, id); err != nil || i.Stage != want {
			t.Errorf("import %d: stage %q, want %q (%v)", id, i.Stage, want, err)
		}
	}
	i, _ := st.GetImport(ctx, 1)
	if i.Status != NeedsVideo || i.SourceText != "opis" || len(i.Draft.Recipe.Sections[0].Ingredients) != 2 || i.Draft.Where["time"][0] != "gotowanie zupy" {
		t.Errorf("waiting post: %+v", i)
	}
	r, err := st.GetRecipe(ctx, 1)
	if err != nil || r.Sections[0].Ingredients[0].Source != Guessed || !r.Steps[0].Guessed || r.Steps[0].FromVideo {
		t.Errorf("recipe: %+v %v", r, err)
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
	r.Rating = ptr(9)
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
	if saved.Rating == nil || *saved.Rating != 9 {
		t.Errorf("rating %v, want 9", saved.Rating)
	}
}

func TestQueueWaitsAndRecovers(t *testing.T) {
	ctx := context.Background()
	st := open(t)
	a, _, _ := st.AddImport(ctx, NewImport{SourceURL: "https://e.com/a"}, t0)
	b, _, _ := st.AddImport(ctx, NewImport{Text: "Ciasto: 2 jajka"}, t0)
	claim(t, st, t0, a)
	must(t, st.RequeueImport(ctx, a, "blocked", 1, t0.Add(time.Minute), time.Time{}))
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
	must(t, st.RequeueImport(ctx, a, "", 0, time.Time{}, time.Time{}))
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
	must(t, st.StartImport(ctx, id, t0))
	claim(t, st, t0, id)
	must(t, st.FinishImport(ctx, id, Result{Status: NeedsVideo, Stage: StageWatch, Draft: draft()}))
	if _, status = add(link); status != Queued {
		t.Errorf("a post that waits for its video shared again: %s", status)
	}
	// A website may have a recipe by now. What was in a video or in a pasted text stays the same.
	for _, c := range []struct {
		name    string
		r       Result
		removed bool
		want    Status
	}{
		{"a website without a recipe", Result{Status: NoRecipe}, false, Queued},
		{"a removed website without a recipe", Result{Status: NoRecipe}, true, Queued},
		{"a video without a recipe", Result{Status: NoRecipe, Reason: "not_in_video", Stage: StageWatched}, false, NoRecipe},
	} {
		must(t, st.StartImport(ctx, id, t0))
		claim(t, st, t0, id)
		must(t, st.FinishImport(ctx, id, c.r))
		if c.removed {
			must(t, st.RemoveImport(ctx, id, t0))
		}
		if _, status = add(link); status != c.want {
			t.Errorf("%s shared again: %s, want %s", c.name, status, c.want)
		}
		if list, _ := st.ListImports(ctx, 10); len(list) != 1 {
			t.Errorf("%s is not on the list", c.name)
		}
	}
	must(t, st.StartImportFromText(ctx, id, "nothing to eat", t0))
	claim(t, st, t0, id)
	must(t, st.FinishImport(ctx, id, Result{Status: NoRecipe}))
	if _, status = add(link); status != NoRecipe {
		t.Errorf("a link with pasted text without a recipe shared again: %s", status)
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

// TestRecipeDeleted: an import with a recipe is not on the list, wherever the
// recipe is. Its link can't be imported again until the recipe is deleted for
// good.
func TestRecipeDeleted(t *testing.T) {
	ctx := context.Background()
	const post = "https://e.com/post"
	listed := func(t *testing.T, st *Store, when string, shared int64, open int, want ...int64) {
		t.Helper()
		list, err := st.ListReview(ctx, shared, 10)
		n, err2 := st.CountOpenImports(ctx)
		must(t, err, err2)
		var got []int64
		for _, i := range list {
			got = append(got, i.ID)
		}
		if !slices.Equal(got, want) || n != open {
			t.Errorf("%s: imports %v and %d open, want %v and %d", when, got, n, want, open)
		}
	}
	// An import with a recipe, and the same post by another short link.
	start := func(t *testing.T) (st *Store, first, double, recipe int64) {
		t.Helper()
		st = open(t)
		first, _, err := st.AddImport(ctx, NewImport{SourceURL: "https://sho.rt/1"}, t0)
		must(t, err)
		i := claim(t, st, t0, first)
		i.PageURL = post
		must(t, st.SaveImportSource(ctx, i), st.FinishImport(ctx, first, Result{Status: Ready, Draft: draft()}))
		r := draft().Recipe
		recipe, err = st.SaveDraft(ctx, first, &r, t0)
		must(t, err)
		double, _, err = st.AddImport(ctx, NewImport{SourceURL: "https://sho.rt/2"}, t0)
		must(t, err)
		claim(t, st, t0, double)
		_, known, err := st.FindOther(ctx, double, post)
		if known != recipe {
			t.Fatalf("the post is known as recipe %d, want %d", known, recipe)
		}
		must(t, err, st.MarkDuplicate(ctx, double, recipe))
		return st, first, double, recipe
	}

	t.Run("list", func(t *testing.T) {
		st, first, double, recipe := start(t)
		listed(t, st, "saved", 0, 0)
		listed(t, st, "just shared", double, 0, double)
		must(t, st.TrashRecipe(ctx, recipe, t0))
		listed(t, st, "in the trash", 0, 0)
		listed(t, st, "in the trash and just shared", first, 0, first)
		if all, _ := st.ListImports(ctx, 10); len(all) != 2 {
			t.Errorf("%d imports for the export, want 2", len(all))
		}
		if n, err := st.PurgeTrash(ctx, t0.Add(time.Hour)); n != 1 || err != nil {
			t.Fatalf("purged %d %v", n, err)
		}
		listed(t, st, "deleted for good", first, 0)
	})
	links := []string{"https://sho.rt/1", "https://sho.rt/2", post}
	for _, trashed := range []bool{false, true} {
		for _, wait := range []bool{false, true} {
			t.Run(fmt.Sprintf("shared again, trash %v, without key %v", trashed, wait), func(t *testing.T) {
				st, first, _, recipe := start(t)
				if trashed {
					must(t, st.TrashRecipe(ctx, recipe, t0))
				}
				must(t, st.RemoveImport(ctx, first, t0)) // also one that was taken off the list
				for _, link := range links {
					for _, text := range []string{"", "the whole recipe"} {
						id, existed, err := st.AddImport(ctx, NewImport{SourceURL: link, PageURL: link, Text: text, Wait: wait}, t0)
						must(t, err)
						i, err := st.GetImport(ctx, id)
						must(t, err)
						if !existed || i.RecipeID+i.TrashedID != recipe || (i.TrashedID != 0) != trashed {
							t.Errorf("%s: existed %v, recipe %d, in the trash %d", link, existed, i.RecipeID, i.TrashedID)
						}
						listed(t, st, link, id, 0, id)
						// Pages that were open before can't start it either.
						for _, err := range []error{st.StartImport(ctx, id, t0), st.StartImportFromText(ctx, id, "text", t0), st.StartUpload(ctx, id, "v.mp4", t0)} {
							if !errors.Is(err, ErrNotFound) {
								t.Errorf("%s was started: %v", link, err)
							}
						}
					}
				}
				claim(t, st, t0, 0)
				// A new short link is known only after the worker has followed it.
				id, _, err := st.AddImport(ctx, NewImport{SourceURL: "https://sho.rt/3"}, t0)
				must(t, err)
				claim(t, st, t0, id)
				if _, r, err := st.FindOther(ctx, id, post); r != recipe || err != nil {
					t.Errorf("new short link: recipe %d %v, want %d", r, err, recipe)
				}
			})
		}
	}
	t.Run("without its import", func(t *testing.T) {
		st, first, double, recipe := start(t)
		must(t, st.RemoveImport(ctx, first, t0), st.RemoveImport(ctx, double, t0))
		_, err := st.sqlDB.ExecContext(ctx, "UPDATE recipes SET source_url = ?", post)
		must(t, err)
		_, err = st.PurgeImports(ctx, t0.Add(time.Hour))
		must(t, err, st.TrashRecipe(ctx, recipe, t0))
		id, existed, err := st.AddImport(ctx, NewImport{SourceURL: post, PageURL: post}, t0)
		must(t, err)
		if i, _ := st.GetImport(ctx, id); !existed || i.TrashedID != recipe {
			t.Errorf("existed %v, recipe %d in the trash", existed, i.TrashedID)
		}
	})
	t.Run("a draft from before", func(t *testing.T) {
		// Version 1.0.4 let a link start again while its recipe was in the trash.
		st, first, _, recipe := start(t)
		must(t, st.TrashRecipe(ctx, recipe, t0))
		_, err := st.sqlDB.ExecContext(ctx, "UPDATE recipes SET source_url = ?", post)
		must(t, err)
		_, err = st.sqlDB.ExecContext(ctx, "UPDATE imports SET status = 'ready', recipe_id = NULL WHERE id = ?", first)
		must(t, err)
		r := draft().Recipe
		if _, err := st.SaveDraft(ctx, first, &r, t0); !errors.Is(err, ErrKnown) {
			t.Errorf("saved a second recipe: %v", err)
		}
		if all, _ := st.AllRecipes(ctx); len(all) != 1 {
			t.Errorf("%d recipes, want 1", len(all))
		}
	})
	t.Run("deleted for good", func(t *testing.T) {
		st, first, double, recipe := start(t)
		must(t, st.TrashRecipe(ctx, recipe, t0))
		_, err := st.PurgeTrash(ctx, t0.Add(time.Hour))
		must(t, err)
		id, _, err := st.AddImport(ctx, NewImport{SourceURL: links[0], Wait: true}, t0)
		must(t, err)
		if i, _ := st.GetImport(ctx, id); id != first || i.Status != Received {
			t.Errorf("without a key import %d is %s", id, i.Status)
		}
		for n, link := range links[:2] {
			id, _, err := st.AddImport(ctx, NewImport{SourceURL: link}, t0)
			must(t, err)
			if i, _ := st.GetImport(ctx, id); id != []int64{first, double}[n] || i.Status != Queued {
				t.Errorf("%s: import %d is %s", link, id, i.Status)
			}
		}
		listed(t, st, "both started", 0, 2, double, first)
	})
}

// TestVideoStages follows a post from its text to its video, and what is kept
// on the way.
func TestVideoStages(t *testing.T) {
	ctx := context.Background()
	st := open(t)
	id, _, err := st.AddImport(ctx, NewImport{SourceURL: "https://t.co/a"}, t0)
	must(t, err)
	i := claim(t, st, t0, id)
	i.SourceText = "opis"
	must(t, st.SaveImportSource(ctx, i), st.SaveTextDraft(ctx, id, Result{Draft: draft(), Model: "m", TokensIn: 5}), st.SaveImportVideo(ctx, id, "a.mp4"),
		st.RequeueImport(ctx, id, "ai_busy", 0, time.Time{}, t0))
	if i = claim(t, st, t0, id); i.Stage != StageWatch || i.Video != "a.mp4" || !i.BusySince.Equal(t0) || i.Uploaded || i.SourceText != "opis" || i.Draft.Recipe.Sections[0].Ingredients[0].ID != 1 {
		t.Errorf("after a pause: %+v", i)
	}
	if names, err := st.Videos(ctx); !slices.Equal(names, []string{"a.mp4"}) || err != nil {
		t.Errorf("videos in use: %v %v", names, err)
	}
	must(t, st.FinishImport(ctx, id, Result{Status: Ready, Reason: "blocked", Stage: StageWatch, Draft: draft()}))
	if names, _ := st.Videos(ctx); len(names) != 0 {
		t.Errorf("videos in use after the end: %v", names)
	}

	// The video can be tried again, or uploaded. The draft from the text stays.
	must(t, st.StartVideo(ctx, id, t0))
	if i = claim(t, st, t0, id); i.Stage != StageWatch || i.Draft == nil || i.Video != "" {
		t.Errorf("watching again: %+v", i)
	}
	if err := st.StartUpload(ctx, id, "b.mp4", t0); !errors.Is(err, ErrNotFound) {
		t.Errorf("an upload into a running import: %v", err)
	}
	must(t, st.FinishImport(ctx, id, Result{Status: Failed, Reason: "blocked", Stage: StageWatch, Draft: draft()}), st.StartUpload(ctx, id, "b.mp4", t0))
	if i = claim(t, st, t0, id); i.Stage != StageWatch || !i.Uploaded || i.Video != "b.mp4" || i.Draft == nil || i.SourceURL == "" {
		t.Errorf("uploaded: %+v", i)
	}
	must(t, st.FinishImport(ctx, id, Result{Status: Ready, Stage: StageWatched, Draft: draft()}))
	if err := st.StartVideo(ctx, id, t0); !errors.Is(err, ErrNotFound) {
		t.Errorf("watched twice: %v", err)
	}

	// An upload without a link, and one for text that nobody has read yet.
	film, _, err := st.AddImport(ctx, NewImport{Video: "c.mp4"}, t0)
	must(t, err)
	if i = claim(t, st, t0, film); i.Stage != StageWatch || !i.Uploaded || i.SourceURL != "" {
		t.Errorf("only a video: %+v", i)
	}
	must(t, st.RemoveImport(ctx, film, t0))
	if names, _ := st.Videos(ctx); len(names) != 0 {
		t.Errorf("a removed import keeps its video: %v", names)
	}
	text, _, _ := st.AddImport(ctx, NewImport{Text: "Placki: mąka"}, t0)
	claim(t, st, t0, text)
	must(t, st.FinishImport(ctx, text, Result{Status: Failed, Reason: "ai_unusable"}), st.StartUpload(ctx, text, "d.mp4", t0))
	if i = claim(t, st, t0, text); i.Stage != StageRead || i.SourceText == "" {
		t.Errorf("text with a video: %+v", i)
	}

	// A recipe that was saved during the upload keeps its import.
	if _, err := st.SaveDraft(ctx, id, &draft().Recipe, t0); err == nil {
		if err := st.StartUpload(ctx, id, "e.mp4", t0); !errors.Is(err, ErrNotFound) {
			t.Errorf("an upload for a saved recipe: %v", err)
		}
	} else {
		t.Error(err)
	}

	// All that wait start with one tap, and nothing else does.
	must(t, st.FinishImport(ctx, text, Result{Status: NeedsVideo, Stage: StageWatch}))
	if n, err := st.StartWaitingVideos(ctx, t0); n != 1 || err != nil {
		t.Errorf("%d started, want 1 (%v)", n, err)
	}
}
