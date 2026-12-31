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
		"Not counted: olej.", "still looking up: twaróg &lt;b&gt;.", "according to the author: 300 kcal", "This result is incomplete.", "ring-partial", "<span>Incomplete</span>", "<dt>", "Incomplete</dt><dd>810\u00a0kcal</dd>", `mąka <span class="muted">500 g</span> – <b>1820 kcal</b>`)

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
	lacks(page, "Estimate", "Not counted", "ncomplete", "ring")
	lacks(body(t, off, save(store.Recipe{}), nil), `id="nutrition"`)

	// The worker hears of new and changed recipes.
	woken = 0
	mustSave(t, h, "/recipes", lines(map[string][]string{"title": {"Nowy"}}, "100 g skyru"))
	if woken != 1 {
		t.Errorf("woken %d times", woken)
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
