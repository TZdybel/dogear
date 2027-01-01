package server

import (
	"context"
	"net/http"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/store"
)

func TestScaling(t *testing.T) {
	ctx, now := context.Background(), time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	st := openStore(t)
	h := newTestServerWith(t, st)
	three, two, flour := 3.0, 2.0, 100.0
	save := func(servings *int) string {
		t.Helper()
		r := store.Recipe{Title: "Placki", Language: "pl", Servings: servings, Steps: []store.Step{{Text: "Wymieszaj 100 g mąki."}},
			Sections: []store.Section{{Ingredients: []store.Ingredient{
				{Parts: ingredient.Parts{Amount: &three, Name: "jajko", NameAfterAmount: "jajka", Original: "3 jajka"}},
				{Parts: ingredient.Parts{Amount: &two, Name: "cebula", NameAfterAmount: "cebule", Original: "2 cebule"}},
				{Parts: ingredient.Parts{Amount: &flour, Unit: "g", Name: "mąka", NameAfterAmount: "mąki", Original: "100 g mąki"}, Source: store.Guessed},
				{Parts: ingredient.Parts{Unit: ingredient.ToTaste, Name: "sól", Original: "sól do smaku"}},
			}}}}
		id, err := st.CreateRecipe(ctx, &r, now)
		if err != nil {
			t.Fatal(err)
		}
		return recipeAddress(id)
	}
	if err := st.SaveNameForms(ctx, []store.NameForm{{
		NameFormKey: store.NameFormKey{Language: "pl", Phrase: "jajko", After: "one"}, Known: true,
		Forms: ingredient.Forms{One: "jajko", Few: "jajka", Many: "jajek", Other: "jajka"},
	}}, now); err != nil {
		t.Fatal(err)
	}
	lacks := func(page string, texts ...string) {
		t.Helper()
		for _, text := range texts {
			if strings.Contains(page, text) {
				t.Errorf("the page has %q", text)
			}
		}
	}

	at := save(ptr(2))
	page := body(t, h, at, nil)
	wantText(t, page, `<output aria-live="polite">2 servings</output>`, `href="`+at+`?servings=1"`, `href="`+at+`?servings=3"`,
		"<b>3</b> jajka", "<b>2</b> cebule", "<b>~100\u00a0g</b> mąki", "sól <b>do smaku</b>")
	lacks(page, "Amounts in the steps", "×1", "<dt>Servings")

	page = body(t, h, at+"?servings=4", nil)
	wantText(t, page, `<output aria-live="polite">4 servings</output>`, `href="`+at+`?servings=3"`, `href="`+at+`?servings=5"`,
		"<b>6</b> jajek", "<b>4</b> cebule", "<b>~200\u00a0g</b> mąki", "sól <b>do smaku</b>",
		"Amounts in the steps are for 2 servings.", "Wymieszaj 100 g mąki.")

	page = body(t, h, at+"?servings=5", nil)
	wantText(t, page, "<b>7½</b> jajka", "cebula: <b>5</b>")

	page = body(t, h, at+"?servings=1", nil)
	wantText(t, page, "<b>1½</b> jajka", "<b>1</b> cebula", `output aria-live="polite">1 serving</output>`, `aria-disabled="true"`)

	rec := do(h, "GET", at+"?servings=4", nil, htmx)
	if rec.Code != http.StatusOK || rec.Header().Get("HX-Replace-Url") != at+"?servings=4" {
		t.Errorf("htmx: %d, address %q", rec.Code, rec.Header().Get("HX-Replace-Url"))
	}
	wantText(t, rec.Body.String(), `id="cook-ingredients"`, `id="servings-more"`, "<b>6</b> jajek")
	lacks(rec.Body.String(), "<h1>", "notes", "nutrition-section")

	for _, bad := range []string{"0", "-2", "abc", "100", "2.5"} {
		page = body(t, h, at+"?servings="+bad, nil)
		wantText(t, page, "<b>3</b> jajka")
		lacks(page, "Amounts in the steps")
	}
	rec = do(h, "GET", at+"?servings=abc", nil, htmx)
	if got := rec.Header().Get("HX-Replace-Url"); got != at {
		t.Errorf("a wrong value stays in the address: %q", got)
	}

	// Without servings, the recipe is multiplied.
	at = save(nil)
	page = body(t, h, at, nil)
	whole := kcal(t, page)
	wantText(t, page, `href="`+at+`?times=0.5"`, `href="`+at+`" hx-get="`+at+`" hx-target="#cook-ingredients" hx-swap="outerHTML" aria-current="true">×1`, "<b>3</b> jajka")
	lacks(page, "<output", "Amounts in the steps")

	rec = do(h, "GET", at+"?times=2", nil, htmx)
	wantText(t, rec.Body.String(), `<dl class="facts" id="facts" hx-swap-oob="true">`)
	wantText(t, rec.Body.String(), `aria-current="true">×2`, "<b>6</b> jajek", "Amounts in the steps are as written.",
		`id="nutrition-section" aria-labelledby="nutrition" hx-swap-oob="true"`)
	if got := kcal(t, rec.Body.String()); got < 2*whole-10 || got > 2*whole+10 {
		t.Errorf("×2: %d kcal, ×1: %d", got, whole)
	}
	lacks(rec.Body.String(), "back to")
	page = body(t, h, at+"?times=0.5", nil)
	wantText(t, page, "<b>1½</b> jajka", "<b>1</b> cebula", "<b>~50\u00a0g</b> mąki")
	if got := kcal(t, page); got < whole/2-10 || got > whole/2+10 {
		t.Errorf("×½: %d kcal, ×1: %d", got, whole)
	}
	page = body(t, h, at+"?times=4", nil)
	lacks(page, "Amounts in the steps")
}

// kcal reads the calories of the estimate.
func kcal(t *testing.T, page string) int {
	t.Helper()
	m := regexp.MustCompile(`<b>(\d+) <small>kcal</small></b>`).FindStringSubmatch(page)
	if m == nil {
		t.Fatal("no estimate")
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

func TestNoScalingWithoutAmounts(t *testing.T) {
	h := newTestServer(t)
	at := mustSave(t, h, "/recipes", lines(map[string][]string{"title": {"Salad"}, "servings": {"2"}}, "salt to taste", "lettuce"))
	page := body(t, h, at, nil)
	wantText(t, page, "Servings</dt><dd>2</dd>")
	if strings.Contains(page, "servings-more") || strings.Contains(page, `class="stepper"`) {
		t.Error("a recipe without amounts offers scaling")
	}
}

// TestScaledBrackets: measures in saved remarks follow the servings on the
// page and the shopping list. What is stored stays as it is.
func TestScaledBrackets(t *testing.T) {
	ctx := t.Context()
	st := openStore(t)
	h := newTestServerWith(t, st)
	flour, can := 240.0, 1.0
	id, err := st.CreateRecipe(ctx, &store.Recipe{Title: "Placki", Language: "pl", Servings: ptr(2), Sections: []store.Section{{Ingredients: []store.Ingredient{
		{Parts: ingredient.Parts{Amount: &flour, Unit: "g", Name: "mąka", NameAfterAmount: "mąki", Remark: "przesiana, 2 szklanki amerykańskie", Original: "2 cups flour, sifted"}, Source: store.Stated},
		{Parts: ingredient.Parts{Amount: &can, Unit: "can", Name: "pomidory", NameAfterAmount: "pomidorów", Remark: "400 g", Original: "1 can (400 g) tomatoes"}},
	}}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	before, err := st.GetRecipe(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	at := recipeAddress(id)
	wantText(t, body(t, h, at, nil), "(przesiana, 2\u00a0szklanki amerykańskie)", "(400\u00a0g)")
	wantText(t, body(t, h, at+"?servings=4", nil), "<b>480\u00a0g</b> mąki", "(przesiana, 4\u00a0szklanki amerykańskie)", "<b>2\u00a0puszki</b> pomidorów", "(800\u00a0g)")
	wantText(t, body(t, h, at+"/shopping?servings=4", nil), ">480 g mąki</textarea>", ">2 puszki pomidorów</textarea>")
	wantText(t, body(t, h, at+"/edit", nil), ">240 g mąki (przesiana, 2 szklanki amerykańskie)</textarea>")
	if after, err := st.GetRecipe(ctx, id); err != nil || !reflect.DeepEqual(before, after) {
		t.Errorf("stored as %+v, was %+v, %v", after, before, err)
	}
}
