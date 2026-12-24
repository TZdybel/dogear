package server

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/TZdybel/dogear/internal/otherapps"
	"github.com/TZdybel/dogear/internal/settings"
	"github.com/TZdybel/dogear/internal/store"
)

func paprikaFile(t *testing.T, fields map[string]any) string {
	t.Helper()
	data, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	_, _ = z.Write(data)
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func inLanguage(t *testing.T, lang string) (*store.Store, http.Handler) {
	t.Helper()
	st := openStore(t)
	return st, newTestServerOptions(t, st, func(o *Options) {
		o.Settings = openSettings(t, st, settings.Options{Start: map[settings.Key]string{settings.Language: lang}})
	})
}

// onPage is the text of a page in one line, without its tags.
func onPage(t *testing.T, h http.Handler, path string) string {
	t.Helper()
	text := regexp.MustCompile(`<[^>]*>`).ReplaceAllString(body(t, h, path, nil), " ")
	return strings.Join(strings.Fields(html.UnescapeString(text)), " ")
}

func linesOf(r *store.Recipe) (out []string) {
	for _, sec := range r.Sections {
		for _, i := range sec.Ingredients {
			amount := "-"
			if i.Amount != nil {
				amount = fmt.Sprint(*i.Amount)
			}
			out = append(out, amount+" "+i.Unit+"|"+cmp.Or(i.NameAfterAmount, i.Name))
		}
	}
	return out
}

func TestLoadPaprika(t *testing.T) {
	for lang, want := range map[string]struct{ message, original string }{
		"en": {"Recipes from Paprika loaded. New recipes: 3.", "Work: overnight\nCooking: 20\nSource: Chefkoch.de\nDifficulty: Easy\nNutrition: 300 per bowl"},
		"pl": {"Przepisy z aplikacji Paprika wczytane.", "Praca: overnight\nGotowanie: 20\nŹródło: Chefkoch.de\nTrudność: Easy\nWartości odżywcze: 300 per bowl"},
	} {
		st, h := inLanguage(t, lang)
		data := packInOrder(t, "Suppe.paprikarecipe", paprikaFile(t, map[string]any{
			"name": "Suppe", "servings": "4", "directions": "1. Rühren.\n\n2. Kochen.", "prep_time": "overnight", "cook_time": "20", "source": "Chefkoch.de", "source_url": "https://e.com/suppe", "difficulty": "Easy",
			"nutritional_info": "300 per bowl", "photo_data": base64.StdEncoding.EncodeToString([]byte(photo(t))),
			"ingredients": "für die Suppe:\n2 EL Mehl\n400 g Kartoffeln\n0,25l Brühe\n4-5 Zwiebeln\neine Prise Salz\n1.000 g Karotten\nca. 1.500 g Lauch\nMehl: 1.000 g\n1 Dose (1.000 g) Tomaten\n2 bis 3 EL Senf\n2 oder 3 Eier\n",
		}), "Same.paprikarecipe", paprikaFile(t, map[string]any{"name": "Same", "ingredients": "2 eggs", "directions": ""}),
			"Same.paprikarecipe", paprikaFile(t, map[string]any{"name": "Same", "ingredients": "3 eggs", "directions": ""}))
		q := load(t, h, data)
		if got := q.Encode(); got != "app=paprika&broken=0&known=0&links=0&loaded=3&unread=0" {
			t.Errorf("%s: %s", lang, got)
		}
		wantText(t, body(t, h, "/settings?"+q.Encode(), nil), "flash-ok", want.message)

		all := allRecipes(t, st)
		r := all[0]
		if r.PrepMinutes != nil || r.CookMinutes != nil || *r.Servings != 4 || r.Cover == "" || r.Calories != "300 per bowl" || r.SourceURL != "https://e.com/suppe" || len(r.Steps) != 2 || r.Steps[1].Text != "Kochen." {
			t.Errorf("%s: %+v", lang, r)
		}
		if !strings.HasSuffix(r.Original, "\n\n"+want.original) || !strings.Contains(r.Original, "für die Suppe:\n- 2 EL Mehl\n- 400 g Kartoffeln\n- 0,25l Brühe\n") {
			t.Errorf("%s: original text:\n%s", lang, r.Original)
		}
		if got := strings.Join(linesOf(r), ", "); !strings.HasPrefix(got, "2 |EL Mehl, 400 g|Kartoffeln, ") || !strings.HasSuffix(got, "- |1.000 g Karotten, - |ca. 1.500 g Lauch, - |Mehl: 1.000 g, - |1 Dose (1.000 g) Tomaten, - |2 bis 3 EL Senf, - |2 oder 3 Eier") || r.Sections[0].Name != "für die Suppe" {
			t.Errorf("%s: %s", lang, got)
		}
		once, twice := onPage(t, h, recipeAddress(r.ID)+"?servings=4"), onPage(t, h, recipeAddress(r.ID)+"?servings=8")
		wantText(t, once, "2 EL Mehl", "4–5 Zwiebeln", "eine Prise Salz", "1.000 g Karotten", "ca. 1.500 g Lauch", "Mehl: 1.000 g", "1 Dose (1.000 g) Tomaten", "2 bis 3 EL Senf", "2 oder 3 Eier")
		wantText(t, twice, "4 EL Mehl", "8–10 Zwiebeln", "eine Prise Salz", "1.000 g Karotten", "ca. 1.500 g Lauch", "Mehl: 1.000 g", "1 Dose (1.000 g) Tomaten", "2 bis 3 EL Senf", "2 oder 3 Eier")
		if q := load(t, h, data); q.Get("loaded") != "0" || q.Get("known") != "3" || len(allRecipes(t, st)) != 3 {
			t.Errorf("%s again: %v", lang, q)
		}
	}
}

func TestLoadRecipeKeeper(t *testing.T) {
	recipe := func(name, source, more string) string {
		return `<div class="recipe-details"><h2 itemprop="name">` + name + `</h2><span itemprop="recipeCourse">Main Dish</span><span itemprop="recipeSource">` + source + `</span>
			<div itemprop="recipeIngredients"><p>2 cups flour</p><p><b>Sauce</b></p><p>1) 2 eggs</p></div><div itemprop="recipeDirections"><p>1. Mix.</p><p></p><p>2. Bake.</p></div>` + more + `</div>`
	}
	for lang, want := range map[string][2]string{
		"en": {"Recipes from Recipe Keeper loaded. New recipes: 2. Recipes that could not be read: 1.", "Source: Grandma's book\nCategories and tags: Main Dish\nNutrition: fat 12 g"},
		"pl": {"Przepisy z aplikacji Recipe Keeper wczytane.", "Źródło: Grandma's book\nKategorie i tagi: Main Dish\nWartości odżywcze: fat 12 g"},
	} {
		st, h := inLanguage(t, lang)
		data := packInOrder(t, "recipes.html", "<html><body>"+recipe("Pie", `<a href="https://e.com/pie">https://e.com/pie</a>`, `<img src="images/p_0.jpg" itemprop=photo0 />`)+
			`<div class="recipe-details"><h2 itemprop="name">Broken</h2></div>`+recipe("Cake", "Grandma&#39;s book", `<meta content="12" itemprop="recipeNutTotalFat">`), "images/p_0.jpg", photo(t))
		q := load(t, h, data)
		if got := q.Encode(); got != "app=recipekeeper&broken=0&known=0&links=0&loaded=2&unread=1" {
			t.Errorf("%s: %s", lang, got)
		}
		wantText(t, body(t, h, "/settings?"+q.Encode(), nil), "flash-warn", want[0])
		all := allRecipes(t, st)
		pie, cake := all[0], all[1]
		if pie.Title != "Pie" || pie.Cover == "" || pie.SourceURL != "https://e.com/pie" || strings.Join(pie.Categories, " ") != "dinner" {
			t.Errorf("%s: %+v", lang, pie)
		}
		if cake.Title != "Cake" || cake.Cover != "" || cake.SourceURL != "" || !strings.HasSuffix(cake.Original, "\n\n"+want[1]) || len(cake.Steps) != 2 || cake.Steps[0].Text != "Mix." || cake.Steps[1].Text != "Bake." {
			t.Errorf("%s: %+v", lang, cake)
		}
		if got := strings.Join(linesOf(cake), ", "); !strings.HasSuffix(got, "- |1) 2 eggs") || len(cake.Sections) != 2 || cake.Sections[1].Name != "Sauce" {
			t.Errorf("%s: %s", lang, got)
		}
		if !pie.CreatedAt.After(cake.CreatedAt) {
			t.Errorf("%s: the first in the file is not on top", lang)
		}
		if q := load(t, h, data); q.Get("loaded") != "0" || q.Get("known") != "2" {
			t.Errorf("%s again: %v", lang, q)
		}
	}
}

func TestLoadTandoor(t *testing.T) {
	long := strings.Repeat("Stir. ", 400) + `\n` + strings.Repeat("Stir. ", 400) // more than one step here
	for lang, want := range map[string][2]string{
		"en": {"Recipes from Tandoor loaded. New recipes: 1.", "Step"},
		"pl": {"Przepisy z aplikacji Tandoor wczytane.", "Krok"},
	} {
		st, h := inLanguage(t, lang)
		recipe := `{"name":"Käsespätzle","servings":4,"servings_text":"","keywords":[{"name":"Main dish"}],"nutrition":{"calories":500},"steps":[
			{"name":"","instruction":"\u200b","ingredients":[]},
			{"name":"Dough","instruction":"` + long + `","time":10,"ingredients":[{"amount":500,"unit":{"name":"g"},"food":{"name":"flour"},"note":"sifted"},{"is_header":true,"note":"For the sauce"},{"amount":0,"food":{"name":"00 flour"}}]},
			{"name":"","instruction":"Fry {{ ingredients[0] }}.","ingredients":[{"amount":2,"unit":{"name":"tablespoon","plural_name":"tablespoons"},"food":{"name":"butter"}},
				{"no_amount":true,"amount":7,"food":{"name":"7 Up"}},{"no_amount":true,"note":"6 lemons"},{"no_amount":true,"note":"3 onions"},{"amount":0,"note":"2 eggs"}]}]}`
		data := packInOrder(t, "1.zip", packInOrder(t, "recipe.json", recipe, "image.png", photo(t)))
		q := load(t, h, data)
		if got := q.Encode(); got != "app=tandoor&broken=0&known=0&links=0&loaded=1&unread=0" {
			t.Fatalf("%s: %s", lang, got)
		}
		wantText(t, body(t, h, "/settings?"+q.Encode(), nil), "flash-ok", want[0])
		r := allRecipes(t, st)[0]
		var names []string
		for _, sec := range r.Sections {
			names = append(names, sec.Name)
		}
		// The first step is empty and the second one too long: the page has Fry as 3.
		if got := strings.Join(names, "|"); got != "Dough|For the sauce|"+want[1]+" 3" || len(r.Steps) != 3 || r.Steps[2].Text != "Fry 2 tablespoons butter." || !strings.HasPrefix(r.Steps[0].Text, "Dough (10 min)\nStir.") {
			t.Errorf("%s: %s, %d steps", lang, got, len(r.Steps))
		}
		if !strings.Contains(r.Original, "\n"+want[1]+" 2:\n- 2 tablespoons butter\n") || !strings.Contains(r.Original, "\n2. Fry 2 tablespoons butter.") || r.Cover == "" || r.Calories != "500 kcal" {
			t.Errorf("%s: %+v", lang, r)
		}
		if got := strings.Join(linesOf(r)[2:], ", "); !strings.Contains(got, "- |7 Up, - |6 lemons, - |3 onions, 2 |") {
			t.Errorf("%s: %s", lang, got)
		}
		if lang == "en" { // in Polish the page has other words for eggs
			once, twice := onPage(t, h, recipeAddress(r.ID)+"?servings=4"), onPage(t, h, recipeAddress(r.ID)+"?servings=8")
			wantText(t, once, "00 flour", "7 Up", "6 lemons", "3 onions", "2 eggs")
			wantText(t, twice, "00 flour", "7 Up", "6 lemons", "3 onions", "4 eggs")
		}
		if q := load(t, h, data); q.Get("loaded") != "0" || q.Get("known") != "1" {
			t.Errorf("%s again: %v", lang, q)
		}
	}
}

// TestSectionsOfSteps: a section keeps to its step when empty ones fall away. Without
// a step or without lines it is none.
func TestSectionsOfSteps(t *testing.T) {
	line := []otherapps.Line{{Text: "1 a"}}
	r := &otherapps.Recipe{Title: "a", Steps: []otherapps.Step{{Text: "\u200b"}, {Text: "x"}},
		Sections: []otherapps.Section{{Name: "Sauce", Lines: line}, {Step: 1, Lines: line}, {Step: 2, Lines: line}, {Step: 3, Lines: line}, {Step: 2}}}
	tidy(r)
	if got, want := fmt.Sprintf("%+v", r.Sections), fmt.Sprintf("%+v", []otherapps.Section{{Name: "Sauce", Lines: append(line, line...)}, {Step: 1, Lines: append(line, line...)}}); got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}
