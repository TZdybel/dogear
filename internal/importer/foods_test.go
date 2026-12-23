package importer

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/TZdybel/dogear/internal/ai"
	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/lang"
	"github.com/TZdybel/dogear/internal/store"
)

func (w *world) Foods(_ context.Context, words *lang.Pack, list []ai.FoodQuestion) ([]ai.FoodAnswer, ai.Usage, error) {
	w.foods, w.foodWords = append(w.foods, list), append(w.foodWords, words)
	if w.onFoods != nil {
		w.onFoods()
	}
	if w.foodsErr != nil {
		return nil, ai.Usage{}, w.foodsErr
	}
	var out []ai.FoodAnswer
	for _, q := range list {
		if q.Name == "coś" {
			continue
		}
		kcal, rest, grams := 130.0, 10.0, 1.0
		out = append(out, ai.FoodAnswer{ID: q.ID, Kcal: &kcal, Protein: &rest, Fat: &rest, Carbs: new(float64), Grams: &grams})
	}
	return out, ai.Usage{Model: "test"}, nil
}

// cook saves a Polish recipe with 100 g of each food.
func (w *world) cook(names ...string) {
	w.t.Helper()
	w.cookIn("pl", names...)
}

func (w *world) cookIn(language string, names ...string) {
	w.t.Helper()
	hundred := 100.0
	r := &store.Recipe{Title: "T", Language: language, Sections: []store.Section{{}}}
	for _, n := range names {
		r.Sections[0].Ingredients = append(r.Sections[0].Ingredients, store.Ingredient{Parts: ingredient.Parts{Name: n, Unit: "g", Amount: &hundred, Original: n}})
	}
	if _, err := w.st.CreateRecipe(context.Background(), r, w.now); err != nil {
		w.t.Fatal(err)
	}
}

func TestFoodsAskedOnce(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	w.cook("masło", "twaróg", "coś")
	if w.w.Foods(ctx) || len(w.foods) != 0 {
		t.Fatal("asked although nothing is new")
	}
	w.w.foodsDue = true
	if !w.w.Foods(ctx) || len(w.foods) != 1 || len(w.foods[0]) != 2 {
		t.Fatalf("asked %+v", w.foods)
	}
	known, err := w.st.Foods(ctx)
	if err != nil || len(known) != 2 || !known[store.FoodKey{Language: "pl", Name: "twarog", Unit: "g"}].Known || known[store.FoodKey{Language: "pl", Name: "cos", Unit: "g"}].Known {
		t.Fatalf("remembered %+v %v", known, err)
	}
	// The one without an answer is not asked again either.
	if w.w.Foods(ctx) || len(w.foods) != 1 || w.w.foodsDue {
		t.Errorf("asked again: %+v", w.foods)
	}
	// Until it is forgotten.
	if n, err := w.st.PurgeFoods(ctx, w.now.Add(time.Second)); err != nil || n != 1 {
		t.Fatalf("forgot %d %v", n, err)
	}
	w.w.foodsDue = true
	if !w.w.Foods(ctx) || len(w.foods[1]) != 1 || w.foods[1][0].Name != "coś" {
		t.Errorf("asked %+v", w.foods)
	}
}

func TestManyFoods(t *testing.T) {
	w := newWorld(t)
	var names []string
	for i := range maxFoods + 1 {
		names = append(names, fmt.Sprintf("nieznane%dx", i))
	}
	w.cook(names...)
	w.w.foodsDue = true
	for w.w.Foods(context.Background()) {
		if len(w.foods) > 2 {
			t.Fatal("no end")
		}
	}
	if len(w.foods) != 2 || len(w.foods[0]) != maxFoods || len(w.foods[1]) != 1 {
		t.Errorf("%d requests", len(w.foods))
	}
}

// TestFoodsInTwoLanguages: a request has foods of one language, and says which.
func TestFoodsInTwoLanguages(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	w.cook("twaróg", "mango", "skyr")
	w.cookIn("en", "mango", "zoodles", "flour")
	w.w.foodsDue = true
	for w.w.Foods(ctx) {
		if len(w.foods) > 2 {
			t.Fatal("no end")
		}
	}
	var got []string
	for i, list := range w.foods {
		for _, q := range list {
			got = append(got, fmt.Sprintf("%d %s %s", i, w.foodWords[i].Code, q.Name))
		}
	}
	if want := []string{"0 en zoodles", "1 pl skyr", "1 pl twaróg"}; !slices.Equal(got, want) {
		t.Errorf("asked %q, want %q", got, want)
	}
	known, err := w.st.Foods(ctx)
	if err != nil || len(known) != 3 || !known[store.FoodKey{Language: "en", Name: "zoodles", Unit: "g"}].Known || !known[store.FoodKey{Language: "pl", Name: "skyr", Unit: "g"}].Known {
		t.Errorf("remembered %+v %v", known, err)
	}
}

func TestFoodsWait(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	w.cook("twaróg")
	w.w.foodsDue = true

	w.foodsErr = ai.ErrUnusable
	if w.w.Foods(ctx) {
		t.Error("an error is no answer")
	}
	if w.w.Foods(ctx) || len(w.foods) != 1 {
		t.Errorf("%d requests after an error", len(w.foods))
	}
	w.now = w.now.Add(asidePause)
	w.foodsErr = ai.LimitError{Until: w.now.Add(3 * time.Hour), Daily: true}
	if w.w.Foods(ctx) || len(w.foods) != 2 || !w.w.paused.Equal(w.now.Add(3*time.Hour)) || w.w.pauseReason != AILimit {
		t.Errorf("limit: %d requests, paused until %v", len(w.foods), w.w.paused)
	}
	w.foodsErr = nil
	if w.w.Foods(ctx) || len(w.foods) != 2 {
		t.Error("asked during the pause")
	}
	w.now = w.now.Add(4 * time.Hour)
	if !w.w.Foods(ctx) || len(w.foods) != 3 {
		t.Error("not asked after the pause")
	}
}

// TestImportsBeforeFoods runs the real loop.
func TestImportsBeforeFoods(t *testing.T) {
	w := newWorld(t)
	w.cook("twaróg")
	w.add(store.NewImport{Text: "Zupa: 1 l wody. Gotuj."})
	w.answers = []any{&ai.Answer{}}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	w.onAI = func() {
		if len(w.foods) != 0 {
			t.Error("foods came before the import")
		}
	}
	w.onFoods = cancel
	w.w.Run(ctx)
	if len(w.sources) != 1 || len(w.foods) != 1 {
		t.Errorf("%d imports, %d requests about foods", len(w.sources), len(w.foods))
	}
}
