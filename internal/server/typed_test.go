package server

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/TZdybel/dogear/internal/ai"
	"github.com/TZdybel/dogear/internal/importer"
	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/store"
	"github.com/TZdybel/dogear/internal/video"
)

// foodsAI answers questions about foods and nothing else.
type foodsAI struct {
	importer.AI
	asked [][]ai.FoodQuestion
}

func (f *foodsAI) Foods(_ context.Context, list []ai.FoodQuestion) ([]ai.FoodAnswer, ai.Usage, error) {
	f.asked = append(f.asked, list)
	var out []ai.FoodAnswer
	for _, q := range list {
		out = append(out, ai.FoodAnswer{ID: q.ID, Kcal: ptr(500.0), Protein: ptr(10.0), Fat: ptr(30.0), Carbs: ptr(47.5), Grams: ptr(0.1)})
	}
	return out, ai.Usage{Model: "test"}, nil
}

// work lets the import worker run until the food is known.
func work(t *testing.T, st *store.Store, f *foodsAI, food store.FoodKey) {
	t.Helper()
	videos, err := video.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		importer.New(importer.Worker{Store: st, AI: f, Videos: videos, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}).Run(ctx)
	}()
	for ctx.Err() == nil {
		if foods, err := st.Foods(t.Context()); err != nil || foods[food].Known {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	<-done
}

// TestTypedCups: a cup of a food whose weight isn't known is stored in
// millilitres, and the AI is asked once what those weigh.
func TestTypedCups(t *testing.T) {
	st := openStore(t)
	h := newTestServerWake(t, st, func() {})
	at := mustSave(t, h, "/recipes", lines(url.Values{"title": {"Snack"}, "servings": {"2"}}, "2 cups kale chips", "2 cups flour"))
	r, err := st.GetRecipe(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	want := []store.Ingredient{
		{Parts: ingredient.Parts{Amount: ptr(480.0), Unit: "ml", NameAfterAmount: "kale chips", Remark: "2 cups", Original: "2 cups kale chips"}},
		{Parts: ingredient.Parts{Amount: ptr(240.0), Unit: "g", NameAfterAmount: "flour", Remark: "2 cups", Original: "2 cups flour"}},
	}
	for i := range want {
		want[i].ID = r.Sections[0].Ingredients[i].ID
	}
	if got := r.Sections[0].Ingredients; r.Language != "en" || !reflect.DeepEqual(got, want) {
		t.Errorf("stored in %s as %+v", r.Language, got)
	}
	wantText(t, body(t, h, at, nil), "<b>480\u00a0ml</b> kale chips", "<b>240\u00a0g</b> flour", "(2 cups)")
	wantText(t, body(t, h, at+"?servings=3", nil), "<b>720\u00a0ml</b> kale chips", "<b>360\u00a0g</b> flour", "(3 cups)")

	// Without a key nobody is asked.
	flour := store.Food{FoodKey: store.FoodKey{Language: "en", Name: "flour", Unit: "g"}, Known: true, Kcal: 364, Protein: 10, Fat: 1, Carbs: 76, Grams: 1, Model: "test"}
	if err := st.SaveFoods(t.Context(), []store.Food{flour}, now); err != nil {
		t.Fatal(err)
	}
	wantText(t, body(t, h, at, nil), "still looking up: kale chips")
	wantText(t, body(t, newTestServerWith(t, st), at, nil), "Not counted: kale chips.")

	f := &foodsAI{}
	work(t, st, f, store.FoodKey{Language: "en", Name: "kale chips", Unit: "ml"})
	// 480 ml × 0.1 g × 5 kcal
	page := body(t, h, at, nil)
	wantText(t, page, `kale chips <span class="muted">48 g</span> – <b>240 kcal</b>`)
	if strings.Contains(page, "still looking up") {
		t.Error("the answer does not count")
	}
	mustSave(t, h, "/recipes", lines(url.Values{"title": {"More"}}, "1/2 cup kale chips", "1 cup zoodles"))
	work(t, st, f, store.FoodKey{Language: "en", Name: "zoodles", Unit: "ml"})
	if len(f.asked) != 2 || len(f.asked[0]) != 1 || f.asked[0][0].Name != "kale chips" || f.asked[0][0].Unit != "ml" || len(f.asked[1]) != 1 || f.asked[1][0].Name != "zoodles" {
		t.Errorf("asked %+v", f.asked)
	}

	// A copy has the same lines.
	copied := openStore(t)
	other := newTestServerWith(t, copied)
	export := do(h, "GET", "/export", nil, nil).Body.String()
	load(t, other, export)
	again := do(other, "GET", "/export", nil, nil).Body.String()
	if a, b := same(unpack(t, export)["dogear.json"]), same(unpack(t, again)["dogear.json"]); a != b || !strings.Contains(a, `"text": "240 g flour (2 cups)"`) || !strings.Contains(a, `"original_text": "2 cups flour"`) {
		t.Errorf("exported\n%s\nand after loading\n%s", a, b)
	}
}

// TestStoredCupsStay: version 1.3.0 stored "2 cups flour" as cups of 250 ml. The
// same words typed today mean something else, but a line that nobody touched
// stays as it is, with everything that the form doesn't show. And a recipe
// without a touched line keeps its language, whatever its lines look like.
func TestStoredCupsStay(t *testing.T) {
	en := []store.Ingredient{
		{Parts: ingredient.Parts{Amount: ptr(2.0), Unit: "cup_250", NameAfterAmount: "flour", Original: "2 cups flour"}},
		{Parts: ingredient.Parts{Amount: ptr(0.5), Unit: "cup_250", Name: "sugar", NameAfterAmount: "of sugar", Remark: "100 g", Original: "half a cup"}, Source: store.Guessed},
		{Parts: ingredient.Parts{Amount: ptr(8.0), NameAfterAmount: "oz cream cheese", Original: "8 oz cream cheese"}, Source: store.FromVideo, Quote: "eight ounces"},
		{Parts: ingredient.Parts{Name: "a pinch of salt", Original: "a pinch of salt"}, Source: store.Stated},
		{Parts: ingredient.Parts{Amount: ptr(1400.0), Unit: "g", NameAfterAmount: "can of beans", Original: "one 400 g can of beans"}},
	}
	pl := []store.Ingredient{
		{Parts: ingredient.Parts{Amount: ptr(2.0), Unit: "cup_250", Name: "mąka", NameAfterAmount: "mąki", Original: "2 cups"}, Source: store.Guessed},
		{Parts: ingredient.Parts{Amount: ptr(2.0), NameAfterAmount: "funty wołowiny", Original: "2 funty wołowiny"}, Source: store.FromVideo, Quote: "dwa funty"},
		{Parts: ingredient.Parts{Amount: ptr(240.0), Unit: "g", Name: "mąka", NameAfterAmount: "mąki", Remark: "2 szklanki amerykańskie", Original: "2 cups"}, Source: store.Stated},
		{Parts: ingredient.Parts{Amount: ptr(225.0), Unit: "g", Name: "masło", NameAfterAmount: "masła", Remark: "8 uncji", Original: "8 oz"}, Source: store.Confirmed},
	}
	eggs := store.Ingredient{Parts: ingredient.Parts{Amount: ptr(3.0), Name: "jajko", NameAfterAmount: "jajka", Original: "3 jajka"}}
	grams := func(n float64, name, after, remark string) store.Ingredient {
		return store.Ingredient{Parts: ingredient.Parts{Amount: &n, Unit: "g", Name: name, NameAfterAmount: after, Remark: remark, Original: after}, Source: store.Guessed}
	}
	plain := func(r *store.Recipe) []store.Ingredient {
		list := slices.Clone(r.Sections[0].Ingredients)
		for i := range list {
			list[i].ID = 0
		}
		return list
	}
	for _, c := range []struct {
		language string
		lines    []store.Ingredient
	}{
		{"en", en}, {"pl", pl},
		// Brackets in the words of the other language, and nothing else to tell.
		{"pl", []store.Ingredient{grams(240, "mąka", "mąki", "2 cups"), grams(200, "cukier", "cukru", "1 cup"), eggs}},
		{"en", []store.Ingredient{grams(300, "mąka", "mąki", "2 szklanki")}},
		// Whole lines of it.
		{"pl", []store.Ingredient{{Parts: ingredient.Parts{Name: "2 tablespoons butter", Original: "butter"}}, eggs}},
		{"en", []store.Ingredient{{Parts: ingredient.Parts{Name: "2 łyżki masła", Original: "masło"}}}},
		// Longer than the form accepts.
		{"pl", []store.Ingredient{grams(100, "mąka", "mąki "+strings.Repeat("b", 190), strings.Repeat("a", 195))}},
	} {
		for _, app := range []string{"en", "pl"} {
			st := openStore(t)
			h := newTestServerWith(t, st)
			change(t, h, url.Values{"language": {app}}, "language")
			old := func() *store.Recipe {
				return &store.Recipe{Title: "Old", Language: c.language, Sections: []store.Section{{Ingredients: slices.Clone(c.lines)}}}
			}
			same := func(what string, id int64) {
				t.Helper()
				r, err := st.GetRecipe(t.Context(), id)
				if err != nil {
					t.Fatal(err)
				}
				if r.Language != c.language || !reflect.DeepEqual(plain(r), c.lines) {
					t.Errorf("%s in the %s app: stored as %s %+v\nwas %s %+v", what, app, r.Language, plain(r), c.language, c.lines)
				}
			}
			id, err := st.CreateRecipe(t.Context(), old(), now)
			if err != nil {
				t.Fatal(err)
			}
			at := recipeAddress(id)
			form := fields(body(t, h, at+"/edit", nil))
			if form.Get("language") != c.language {
				t.Errorf("the form says %q", form.Get("language"))
			}
			mustSave(t, h, at, form)
			same("recipe", id)
			// A form from before the update doesn't tell its language.
			form = fields(body(t, h, at+"/edit", nil))
			form.Del("language")
			mustSave(t, h, at, form)
			same("old form", id)
			// Nor does one that names another language change anything.
			for _, wrong := range []string{"xx", "en", "pl"} {
				form = fields(body(t, h, at+"/edit", nil))
				form.Set("language", wrong)
				mustSave(t, h, at, form)
				same("form in "+wrong, id)
			}

			// The same in a draft, also if the form comes back with an error first.
			i := finished(t, st, store.NewImport{SourceURL: "https://e.com/1"}, "text", store.Result{Status: store.Ready, Draft: &store.Draft{Recipe: *old()}})
			form = fields(body(t, h, importAddress(i), nil))
			form.Set("title", "")
			rec := do(h, "POST", importAddress(i), form, nil)
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("without a title: %d", rec.Code)
			}
			form = fields(rec.Body.String())
			form.Set("title", "Old")
			if saved := mustSave(t, h, importAddress(i), form); saved != recipeAddress(2) {
				t.Fatal(saved)
			}
			same("draft", 2)
		}
	}

	// A line that is changed is read as it stands, and the others stay.
	st := openStore(t)
	h := newTestServerWith(t, st)
	id, err := st.CreateRecipe(t.Context(), &store.Recipe{Title: "Old", Language: "en", Sections: []store.Section{{Ingredients: en}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	form := fields(body(t, h, recipeAddress(id)+"/edit", nil))
	form["row_text"][0] = "3 cups flour"
	mustSave(t, h, recipeAddress(id), form)
	r, err := st.GetRecipe(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	got := plain(r)
	if i := got[0]; *i.Amount != 360 || i.Unit != "g" || i.Remark != "3 cups" || !reflect.DeepEqual(got[1:], en[1:]) {
		t.Errorf("changed to %+v", got)
	}
}

// TestUnknownLanguageInForm: a changed line without a unit tells nothing, so
// the recipe's own language counts, and not that of the app.
func TestUnknownLanguageInForm(t *testing.T) {
	st := openStore(t)
	h := newTestServerWith(t, st)
	at := mustSave(t, h, "/recipes", lines(url.Values{"title": {"x"}}, "2 eggs"))
	change(t, h, url.Values{"language": {"pl"}}, "language")
	form := fields(body(t, h, at+"/edit", nil))
	form.Set("language", "xx")
	form["row_text"][0] = "3 eggs"
	mustSave(t, h, at, form)
	if r, err := st.GetRecipe(t.Context(), 1); err != nil || r.Language != "en" {
		t.Errorf("%+v %v", r, err)
	}
}

// TestLanguageOfTypedRecipe: Polish knows "cups" and "oz" too, but that makes
// no recipe Polish. Brackets tell nothing.
func TestLanguageOfTypedRecipe(t *testing.T) {
	st := openStore(t)
	h := newTestServerWith(t, st)
	saved := func(at string) *store.Recipe {
		t.Helper()
		id, err := strconv.ParseInt(strings.TrimPrefix(at, "/recipes/"), 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		r, err := st.GetRecipe(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	for _, c := range []struct {
		app, want string
		lines     []string
	}{
		{"pl", "en", []string{"2 cups flour", "3 eggs"}}, {"pl", "en", []string{"8 ounces cream cheese"}},
		{"pl", "pl", []string{"240 g mąki (2 cups)", "2 jajka"}}, {"pl", "pl", []string{"8 oz sera", "3 jajka"}}, {"pl", "pl", []string{"funt wołowiny"}}, {"pl", "pl", []string{"500 g mąki"}},
		{"en", "pl", []string{"funt wołowiny"}}, {"en", "pl", []string{"8 oz sera", "2 łyżki masła"}},
		{"en", "en", []string{"300 g flour (2 szklanki)"}}, {"en", "en", []string{"8 oz cream cheese"}}, {"en", "en", []string{"500 g flour"}},
	} {
		change(t, h, url.Values{"language": {c.app}}, "language")
		if r := saved(mustSave(t, h, "/recipes", lines(url.Values{"title": {"x"}}, c.lines...))); r.Language != c.want {
			t.Errorf("%q in the %s app is in %s", c.lines, c.app, r.Language)
		}
	}

	// After an error, the lines come back converted, and still in English.
	change(t, h, url.Values{"language": {"pl"}}, "language")
	again := func(path string, form url.Values) *store.Recipe {
		t.Helper()
		form.Set("title", "")
		rec := do(h, "POST", path, form, nil)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("without a title: %d", rec.Code)
		}
		form = fields(rec.Body.String())
		if form.Get("language") != "en" {
			t.Errorf("the form came back in %q", form.Get("language"))
		}
		form.Set("title", "Again")
		return saved(mustSave(t, h, path, form))
	}
	r := again("/recipes", lines(url.Values{}, "2 cups flour"))
	if i := r.Sections[0].Ingredients[0]; r.Language != "en" || *i.Amount != 240 || i.Unit != "g" || i.NameAfterAmount != "flour" || i.Remark != "2 cups" {
		t.Errorf("%s %+v", r.Language, i)
	}

	// Lines in another language make another recipe of a Polish one. The stored
	// line comes back in the new words, and it is still the stored line.
	two := store.Ingredient{Parts: ingredient.Parts{Amount: ptr(2.0), Unit: "cup_250", Name: "mąka", NameAfterAmount: "mąki", Original: "2 cups"}, Source: store.Guessed}
	id, err := st.CreateRecipe(t.Context(), &store.Recipe{Title: "Old", Language: "pl", Sections: []store.Section{{Ingredients: []store.Ingredient{two}}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	form := fields(body(t, h, recipeAddress(id)+"/edit", nil))
	r = again(recipeAddress(id), lines(form, "2 tablespoons butter", "3 cups milk"))
	if i := r.Sections[0].Ingredients[0]; r.Language != "en" || *i.Amount != 2 || i.Unit != "cup_250" || i.Name != "mąka" || i.Source != store.Guessed {
		t.Errorf("%s %+v", r.Language, i)
	}
	// What a form says about its language is not trusted.
	if r := saved(mustSave(t, h, "/recipes", lines(url.Values{"title": {"x"}, "language": {"xx"}}, "500 g mąki"))); r.Language != "pl" {
		t.Errorf("stored in %q", r.Language)
	}
}

// TestLongLine: a line that the form couldn't hold with its cups in brackets
// stays as it is typed, so that the next save doesn't cut it.
func TestLongLine(t *testing.T) {
	st := openStore(t)
	h := newTestServerWith(t, st)
	for _, start := range []string{"2 cups ", "1 400g can of "} {
		typed := start + strings.Repeat("ż", ingredient.MaxLine-len(start))
		at := mustSave(t, h, "/recipes", lines(url.Values{"title": {"x"}}, typed, "2 tbsp butter"))
		if form := fields(body(t, h, at+"/edit", nil)); form.Get("row_text") != typed {
			t.Errorf("the line became %q", form.Get("row_text"))
		}
	}
}
