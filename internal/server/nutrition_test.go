package server

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/store"
)

func TestNutrition(t *testing.T) {
	ctx, now := context.Background(), time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	st := openStore(t)
	woken := 0
	h := newTestServerWake(t, st, func() { woken++ })
	save := func(r store.Recipe, list ...store.Ingredient) string {
		t.Helper()
		r.Title, r.Language, r.Sections = "T", "pl", []store.Section{{Ingredients: list}}
		id, err := st.CreateRecipe(ctx, &r, now)
		if err != nil {
			t.Fatal(err)
		}
		return recipeAddress(id)
	}
	of := func(name, unit string, amount float64, source store.AmountSource) store.Ingredient {
		i := store.Ingredient{Parts: ingredient.Parts{Name: name, Unit: unit, Original: name}, Source: source}
		if amount > 0 {
			i.Amount = &amount
		}
		return i
	}
	lacks := func(page string, texts ...string) {
		t.Helper()
		for _, text := range texts {
			if strings.Contains(page, text) {
				t.Errorf("the page has %q", text)
			}
		}
	}

	path := save(store.Recipe{Servings: ptr(4), Calories: "300 kcal"},
		of("mąka", "g", 500, store.Stated), of("masło", "g", 200, store.Guessed), of("olej", ingredient.Some, 0, ""), of("twaróg <b>", "g", 250, ""))
	page := body(t, h, path, nil)
	// (5 × 364 + 2 × 717) / 4 = 813.5
	wantText(t, page, "Estimate for one serving", "<b>810 <small>kcal</small></b>", "<b>13 <small>g</small></b>", "<b>42 <small>g</small></b>", "<b>95 <small>g</small></b>", "Some amounts are guessed",
		"Not counted: olej.", "still looking up: twaróg &lt;b&gt;.", "according to the author: 300 kcal", "This result is incomplete.", "ring-partial", "<span>Incomplete</span>", "<dt>", "Incomplete</dt><dd>810\u00a0kcal</dd>", "<li>mąka 500\u00a0g – <b>1820 kcal</b></li>", "<li>masło ~200\u00a0g – <b>1434 kcal</b></li>")

	if err := st.SaveFoods(ctx, []store.Food{{FoodKey: store.FoodKey{Language: "pl", Name: "twarog b", Unit: "g"}, Known: true, Kcal: 130, Protein: 18, Fat: 5, Carbs: 3, Grams: 1, Model: "test"}}, now); err != nil {
		t.Fatal(err)
	}
	page = body(t, h, path, nil)
	wantText(t, page, "<b>890 <small>kcal</small></b>")
	lacks(page, "still looking up")

	page = body(t, h, save(store.Recipe{}, of("mąka", "g", 100, "")), nil)
	wantText(t, page, "Estimate for the whole recipe", "<b>360 <small>kcal</small></b>", "ring-full", "Calories</dt><dd>360\u00a0kcal</dd>")
	lacks(page, "guessed", "ncomplete", "ring-partial", "Not counted", "according to the author")

	// Without an AI, nothing is being looked up.
	off := newTestServerWith(t, st)
	page = body(t, off, save(store.Recipe{}, of("mąka", "g", 100, ""), of("skyr", "g", 100, "")), nil)
	wantText(t, page, "Not counted: skyr.", "This result is incomplete.")
	lacks(page, "still looking up")
	page = body(t, off, save(store.Recipe{Calories: "9 kcal"}, of("skyr", "g", 100, "")), nil)
	wantText(t, page, "according to the author: 9 kcal")
	lacks(page, "Estimate", "Not counted", "ncomplete", `class="ring`)
	lacks(body(t, off, save(store.Recipe{}), nil), `id="nutrition"`)

	// The worker hears of new and changed recipes.
	woken = 0
	mustSave(t, h, "/recipes", lines(map[string][]string{"title": {"Nowy"}}, "100 g skyru"))
	if woken != 1 {
		t.Errorf("woken %d times", woken)
	}
}

// TestNutritionLines: the list under the calories has the amounts of the list of
// ingredients, whatever they are and however much the recipe is scaled.
func TestNutritionLines(t *testing.T) {
	st := openStore(t)
	h := newTestServerWith(t, st)
	sections := []store.Section{{Ingredients: []store.Ingredient{
		{Parts: ingredient.Parts{Amount: ptr(50.0), Unit: "ml", Name: "oliwa z oliwek", NameAfterAmount: "oliwy z oliwek", Remark: "do smażenia"}},
		{Parts: ingredient.Parts{Amount: ptr(2.0), AmountMax: ptr(3.0), Name: "jajko", NameAfterAmount: "jajka"}, Source: store.FromVideo},
		{Parts: ingredient.Parts{Amount: ptr(2.0), Unit: "tbsp", NameAfterAmount: "cukru", Original: "2 łyżki cukru"}, Source: store.Guessed},
		{Parts: ingredient.Parts{Unit: ingredient.ToTaste, Name: "sól"}},
	}}}
	save := func(servings *int) string {
		t.Helper()
		id, err := st.CreateRecipe(t.Context(), &store.Recipe{Title: "Omlet", Language: "pl", Servings: servings, Sections: sections}, now)
		if err != nil {
			t.Fatal(err)
		}
		return recipeAddress(id)
	}
	list := func(page string) string {
		t.Helper()
		_, rest, found := strings.Cut(page, `<ul id="nutrition-lines"`)
		if !found || strings.Contains(rest, `id="nutrition-lines"`) {
			t.Fatal("the page needs one list of what was counted")
		}
		lines, _, _ := strings.Cut(rest, "</ul>")
		return strings.ReplaceAll(lines, "\u00a0", " ")
	}
	const (
		once  = "<li>50 ml oliwy z oliwek – <b>404 kcal</b></li><li>2–3 jajka – <b>179 kcal</b></li><li>~2 łyżki cukru – <b>98 kcal</b></li>"
		twice = "<li>100 ml oliwy z oliwek – <b>807 kcal</b></li><li>jajko: 4–6 – <b>358 kcal</b></li><li>~4 łyżki cukru – <b>196 kcal</b></li>"
		swap  = ` hx-swap-oob="true"`
	)

	// For one serving, only the lines change with the servings.
	at := save(ptr(2))
	page := body(t, h, at, nil)
	if got := list(page); got != ">"+once {
		t.Errorf("as written: %s", got)
	}
	scaled := body(t, h, at+"?servings=4", nil)
	if got := list(scaled); got != ">"+twice || kcal(t, scaled) != kcal(t, page) {
		t.Errorf("for 4: %s, %d kcal, for 2 %d", got, kcal(t, scaled), kcal(t, page))
	}
	// The rest stays on the page, so that what is open there isn't closed.
	part := body(t, h, at+"?servings=4", htmx)
	if got := list(part); got != swap+">"+twice || strings.Contains(part, "nutrition-section") || strings.Contains(part, `id="facts"`) {
		t.Errorf("sent for 4: %s", got)
	}

	// Without servings, the whole estimate is sent, and the list only inside it.
	at = save(nil)
	part = body(t, h, at+"?times=2", htmx)
	if got := list(part); got != ">"+twice || !strings.Contains(part, `id="nutrition-section"`) {
		t.Errorf("sent for ×2: %s", got)
	}

	// Nothing to put where there is no estimate.
	sections = []store.Section{{Ingredients: []store.Ingredient{{Parts: ingredient.Parts{Amount: ptr(100.0), Unit: "g", Name: "skyr", NameAfterAmount: "skyru"}}}}}
	if part := body(t, h, save(ptr(2))+"?servings=4", htmx); strings.Contains(part, "nutrition-lines") {
		t.Error("a list for an estimate that isn't there")
	}
}

// The shares are whole numbers that add up to 100, also if some are nothing.
func TestShares(t *testing.T) {
	for _, c := range []struct {
		parts []float64
		want  []int
	}{
		{[]float64{1, 1, 1}, []int{34, 33, 33}},
		{[]float64{31 * 4, 34 * 9, 44 * 4}, []int{20, 51, 29}},
		{[]float64{0, 5, 0}, []int{0, 100, 0}},
		{[]float64{1, 0, 2}, []int{33, 0, 67}},
		{[]float64{0.004, 999, 0}, []int{0, 100, 0}},
		{[]float64{0, 0, 0}, []int{0, 0, 0}},
	} {
		if got := shares(c.parts...); !slices.Equal(got, c.want) {
			t.Errorf("%v: %v, want %v", c.parts, got, c.want)
		}
	}
	for a := range 40 {
		for b := range 40 {
			got := shares(float64(a), float64(b)*1.7, 3.3)
			if got[0]+got[1]+got[2] != 100 || min(got[0], got[1], got[2]) < 0 {
				t.Fatalf("%d, %d: %v", a, b, got)
			}
		}
	}
}
