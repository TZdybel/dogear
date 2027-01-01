package server

import (
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/settings"
	"github.com/TZdybel/dogear/internal/store"
)

// saveUnitsRecipe has lines as version 1.3.0 stored them.
func saveUnitsRecipe(t *testing.T, st *store.Store) int64 {
	t.Helper()
	line := func(n float64, unit, name, after, remark string) store.Ingredient {
		return store.Ingredient{Parts: ingredient.Parts{Amount: &n, Unit: unit, Name: name, NameAfterAmount: after, Remark: remark, Original: "x"}}
	}
	id, err := st.CreateRecipe(t.Context(), &store.Recipe{Title: "Placki", Language: "pl", Servings: ptr(2), Sections: []store.Section{
		{Name: "Ciasto", Ingredients: []store.Ingredient{
			line(2, "cup_250", "mąka", "mąki", ""), line(1, "cup_250", "mleko", "mleka", ""), line(225, "g", "masło", "masła", "8 uncji"), line(2, "", "jajko", "jajka", ""), line(1, "can", "pomidory", "pomidorów", "400 g"),
		}},
		{Name: "Posypka", Ingredients: []store.Ingredient{line(300, "g", "mąka", "mąki", ""), line(7, "g", "drożdże", "drożdży", "")}},
	}, Steps: []store.Step{{Text: "Piecz w 180°C, forma 24 cm."}, {Text: "Dodaj 100 g mąki."}, {Text: "Dopiecz w 400°F."}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// TestUnits: the setting counts for the recipe page, the shopping list and Home
// Assistant, and nothing that is stored changes.
func TestUnits(t *testing.T) {
	st, ha := openStore(t), &fakeHA{}
	h := newTestServerOptions(t, st, func(o *Options) { o.Settings = withHA(t, st, ha) })
	id := saveUnitsRecipe(t, st)
	at := recipeAddress(id)
	before, err := st.GetRecipe(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	calories := kcal(t, body(t, h, at, nil))
	const note = "Amounts in the steps are as written."
	for _, c := range []struct {
		units                string
		page, twice, list    []string
		sent                 []string // name and quantity
		pageLacks, listLacks []string
	}{
		{
			units:     "metric",
			page:      []string{"<b>300\u00a0g</b> mąki", "(2\u00a0szklanki)", "<b>250\u00a0ml</b> mleka", "(1\u00a0szklanka)", "<b>225\u00a0g</b> masła", "(8\u00a0uncji)", "<b>2</b> jajka", "(400\u00a0g)", "<b>7\u00a0g</b> drożdży", "Piecz w 180°C, forma 24 cm.", "Dodaj 100 g mąki.", "Dopiecz w 205°C.", "<li>300\u00a0g mąki – <b>1092 kcal</b></li>", "<li>250\u00a0ml mleka – <b>157 kcal</b></li>"},
			pageLacks: []string{note},
			twice:     []string{"<b>600\u00a0g</b> mąki", "(4\u00a0szklanki)", "<b>500\u00a0ml</b> mleka", "(2\u00a0szklanki)", "(16\u00a0uncji)", "(800\u00a0g)", "<li>600\u00a0g mąki – <b>2184 kcal</b></li>"},
			list:      []string{`"600 g mąki"`, `"250 ml mleka"`, `"225 g masła"`, `"2 jajka"`, `"1 puszka pomidorów"`, `"7 g drożdży"`},
			listLacks: []string{"szklank", "(8 uncji)", "(400 g)"},
			sent:      []string{"mąka|600 g", "mleko|250 ml", "masło|225 g", "jajko|2 sztuki", "pomidory|1 puszka", "drożdże|7 g"},
		},
		{
			units:     "imperial",
			page:      []string{"<b>10½\u00a0uncji</b> mąki", "(2\u00a0szklanki)", "<b>8½\u00a0uncji płynu</b> mleka", "(1\u00a0szklanka)", "<b>8\u00a0uncji</b> masła", "<b>2</b> jajka", "(400\u00a0g)", "<b>7\u00a0g</b> drożdży", "Piecz w 350°F, forma 24 cm.", "Dodaj 100 g mąki.", "Dopiecz w 400°F.", note, "<li>10½\u00a0uncji mąki – <b>1092 kcal</b></li>", "<li>8½\u00a0uncji płynu mleka – <b>157 kcal</b></li>"},
			pageLacks: []string{"(8\u00a0uncji)"},
			twice:     []string{"<b>21\u00a0uncji</b> mąki", "(4\u00a0szklanki)", "<b>17\u00a0uncji płynu</b> mleka", "<b>1\u00a0funt</b> masła", "<li>21\u00a0uncji mąki – <b>2184 kcal</b></li>"},
			list:      []string{`"21 uncji mąki"`, `"8½ uncji płynu mleka"`, `"8 uncji masła"`, `"1 puszka pomidorów"`, `"7 g drożdży"`},
			listLacks: []string{"szklank", "(8 uncji)", "(400 g)"},
			sent:      []string{"mąka|21 uncji", "mleko|8½ uncji płynu", "masło|8 uncji", "jajko|2 sztuki", "pomidory|1 puszka", "drożdże|7 g"},
		},
	} {
		change(t, h, url.Values{"units": {c.units}}, "units")
		wantText(t, body(t, h, "/settings?saved=units", nil), `name="units" value="`+c.units+`" checked`, "Saved")
		page := unmarked(body(t, h, at, nil))
		wantText(t, page, c.page...)
		if got := kcal(t, page); got != calories {
			t.Errorf("%s: %d kcal, want %d", c.units, got, calories)
		}
		for _, text := range c.pageLacks {
			if strings.Contains(page, text) {
				t.Errorf("%s: the page has %q", c.units, text)
			}
		}
		wantText(t, body(t, h, at+"?servings=4", nil), c.twice...)
		wantText(t, body(t, h, at+"?servings=4", htmx), c.twice...)
		list := strings.NewReplacer("\u00a0", " ", "<b>", "", "</b>", "").Replace(body(t, h, at+"/shopping", nil))
		for _, text := range c.list {
			text = strings.Trim(text, `"`)
			wantText(t, list, `data-text="`+text+`"`, "<span>"+text+"</span>") // what is shared, and what is seen
		}
		for _, text := range c.listLacks {
			if strings.Contains(list, text) {
				t.Errorf("%s: the list has %q", c.units, text)
			}
		}
		if rec := sendList(t, h, at+"/shopping", []string{"0", "1", "2", "3", "4", "5", "6"}, htmx); rec.Code != http.StatusOK {
			t.Fatal(rec.Code)
		}
		var sent []string
		for _, i := range ha.lists[len(ha.lists)-1].Items {
			sent = append(sent, i.Name+"|"+i.Quantity)
		}
		if !reflect.DeepEqual(sent, c.sent) {
			t.Errorf("%s: sent %q, want %q", c.units, sent, c.sent)
		}
		mustSave(t, h, at, fields(body(t, h, at+"/edit", nil)))
	}
	after, err := st.GetRecipe(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []*store.Recipe{before, after} { // the numbers that saving the form changes
		r.Revision = 0
		for _, sec := range r.Sections {
			for i := range sec.Ingredients {
				sec.Ingredients[i].ID = 0
			}
		}
		for i := range r.Steps {
			r.Steps[i].ID = 0
		}
	}
	if !reflect.DeepEqual(before, after) {
		t.Errorf("stored as %+v, was %+v", after, before)
	}
}

// TestSendAfterUnitsChanged: what was ticked is sent as it was shown.
func TestSendAfterUnitsChanged(t *testing.T) {
	st, ha := openStore(t), &fakeHA{}
	h := newTestServerOptions(t, st, func(o *Options) { o.Settings = withHA(t, st, ha) })
	line := func(n float64, name, after, remark string) store.Ingredient {
		return store.Ingredient{Parts: ingredient.Parts{Amount: &n, Unit: "g", Name: name, NameAfterAmount: after, Remark: remark}}
	}
	id, err := st.CreateRecipe(t.Context(), &store.Recipe{Title: "Ciasto", Language: "pl", Sections: []store.Section{{Ingredients: []store.Ingredient{
		line(225, "masło", "masła", "8 uncji"), line(225, "masło", "masła", ""), line(300, "mąka", "mąki", ""), line(200, "cukier", "cukru", ""),
	}}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	at := recipeAddress(id) + "/shopping"
	for _, c := range []struct{ shown, now, tick, name, quantity string }{
		{"metric", "imperial", "1", "mąka", "300 g"}, {"imperial", "metric", "2", "cukier", "7 uncji"}, {"metric", "metric", "1", "mąka", "300 g"},
	} {
		change(t, h, url.Values{"units": {c.shown}}, "units")
		form := listForm(t, h, at, c.tick)
		change(t, h, url.Values{"units": {c.now}}, "units")
		page := do(h, "POST", at, form, nil).Body.String()
		got := ha.lists[len(ha.lists)-1].Items
		if len(got) != 1 || got[0].Name != c.name || got[0].Quantity != c.quantity {
			t.Errorf("shown in %s, now %s: sent %+v, want %s %s", c.shown, c.now, got, c.quantity, c.name)
		}
		wantText(t, page, `value="`+c.tick+`" data-text="`+got[0].Text+`" checked`) // the same list comes back
		// With wrong units, it is another list.
		sent := len(ha.lists)
		form.Set("units", "cups")
		if do(h, "POST", at, form, nil); c.shown != c.now && len(ha.lists) != sent {
			t.Errorf("a list in %q was sent", "cups")
		}
	}
}

// TestStepsNote: the note about amounts in steps is there once.
func TestStepsNote(t *testing.T) {
	st := openStore(t)
	h := newTestServerWith(t, st)
	const note = "Amounts in the steps are as written."
	at := mustSave(t, h, "/recipes", lines(url.Values{"title": {"T"}, "step": {"Dodaj 100 g mąki."}}, "300 g mąki"))
	for _, c := range []struct {
		units, query string
		page, swap   int
	}{{"metric", "", 0, 0}, {"metric", "?times=2", 1, 1}, {"imperial", "", 1, 0}, {"imperial", "?times=2", 1, 0}} {
		change(t, h, url.Values{"units": {c.units}}, "units")
		if got := strings.Count(body(t, h, at+c.query, nil), note); got != c.page {
			t.Errorf("%s%s: %d notes on the page, want %d", c.units, c.query, got, c.page)
		}
		// htmx replaces the ingredients only, and the note under the steps stays.
		if got := strings.Count(body(t, h, at+c.query, htmx), note); got != c.swap {
			t.Errorf("%s%s: %d notes for htmx, want %d", c.units, c.query, got, c.swap)
		}
	}
}

// TestLanguageOfSteps: temperatures are read with the words of the recipe's
// language. A recipe in a language without a folder still opens.
func TestLanguageOfSteps(t *testing.T) {
	st := openStore(t)
	h := newTestServerWith(t, st) // in English
	for _, c := range []struct{ language, step, metric, imperial, line string }{
		{"pl", "Piecz w 180 stopniach C.", "Piecz w 180 stopniach C.", "Piecz w 350°F.", "10½\u00a0uncji"},
		{"en", "Bake at 180 degrees C.", "Bake at 180 degrees C.", "Bake at 350°F.", "10½\u00a0oz"},
		{"xx", "Bake at 180 degrees C.", "Bake at 180 degrees C.", "Bake at 350°F.", "10½\u00a0oz"},
	} {
		n := 300.0
		id, err := st.CreateRecipe(t.Context(), &store.Recipe{Title: "T", Language: c.language, Steps: []store.Step{{Text: c.step}}, Sections: []store.Section{{Ingredients: []store.Ingredient{
			{Parts: ingredient.Parts{Amount: &n, Unit: "g", NameAfterAmount: "x"}},
		}}}}, now)
		if err != nil {
			t.Fatal(err)
		}
		change(t, h, url.Values{"units": {"metric"}}, "units")
		wantText(t, unmarked(body(t, h, recipeAddress(id), nil)), c.metric, "<b>300\u00a0g</b> x")
		change(t, h, url.Values{"units": {"imperial"}}, "units")
		wantText(t, unmarked(body(t, h, recipeAddress(id), nil)), c.imperial, "<b>"+c.line+"</b> x")
	}
}

// unmarked is a page without the colour of times and temperatures in the steps.
func unmarked(page string) string {
	return strings.NewReplacer("<mark>", "", "</mark>", "").Replace(page)
}

// TestUnitsOfALanguage: without a choice, the units change with the language.
func TestUnitsOfALanguage(t *testing.T) {
	st := openStore(t)
	h := newTestServerOptions(t, st, func(o *Options) { o.Settings = openSettings(t, st, settings.Options{}) })
	at := mustSave(t, h, "/recipes", lines(map[string][]string{"title": {"Pancakes"}, "step": {"Bake at 180°C."}}, "2 cups flour", "8 oz cream cheese", "3 eggs"))
	wantText(t, body(t, h, "/settings", nil), `value="imperial" checked><span>Imperial</span>`, `value="metric"><span>Metric</span>`, "Cups are converted")
	wantText(t, body(t, h, at, nil), "<b>8½\u00a0oz</b> flour", "(2\u00a0cups)", "<b>8\u00a0oz</b> cream cheese", "<b>3</b> eggs", "Bake at <mark>350°F</mark>.")
	wantText(t, body(t, h, at+"/shopping", nil), `data-text="8½ oz flour"`, `data-text="8 oz cream cheese"`)
	change(t, h, url.Values{"language": {"pl"}}, "language")
	wantText(t, body(t, h, "/settings", nil), `value="metric" checked><span>Metryczne</span>`, `value="imperial"><span>Imperialne</span>`)
	wantText(t, body(t, h, at, nil), "<b>240\u00a0g</b> flour", "(2\u00a0cups)", "<b>225\u00a0g</b> cream cheese", "Bake at <mark>180°C</mark>.")
	change(t, h, url.Values{"units": {"imperial"}}, "units")
	change(t, h, url.Values{"units": {"metric"}}, "units")
	change(t, h, url.Values{"language": {"en"}}, "language")
	wantText(t, body(t, h, at, nil), "<b>240\u00a0g</b> flour")
}

// TestEnglishShoppingList: what follows a unit is the thing to buy, so typed
// and imported lines of it add up.
func TestEnglishShoppingList(t *testing.T) {
	st, ha := openStore(t), &fakeHA{}
	h := newTestServerOptions(t, st, func(o *Options) { o.Settings = withHA(t, st, ha) })
	typed, imported, noForm := 300.0, 200.0, 100.0
	id, err := st.CreateRecipe(t.Context(), &store.Recipe{Title: "Burgers", Language: "en", Sections: []store.Section{{Ingredients: []store.Ingredient{
		{Parts: ingredient.Parts{Amount: &typed, Unit: "g", NameAfterAmount: "ground beef", Original: "300 g ground beef"}},
		{Parts: ingredient.Parts{Amount: &imported, Unit: "g", Name: "ground beef", NameAfterAmount: "ground beef", Original: "200 g mince"}, Source: store.Stated},
		{Parts: ingredient.Parts{Amount: &noForm, Unit: "g", NameAfterAmount: "ground beef", Original: "100 g beef mince"}, Source: store.Guessed},
	}}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	at := recipeAddress(id) + "/shopping"
	wantText(t, body(t, h, at, nil), `value="0" data-text="~600 g ground beef"`)
	sendList(t, h, at, []string{"0"}, htmx)
	if got := ha.lists[0].Items; len(got) != 1 || got[0].Name != "ground beef" || got[0].Quantity != "~600 g" {
		t.Errorf("%+v", got)
	}
}
