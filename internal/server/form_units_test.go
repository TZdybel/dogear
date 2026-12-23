package server

import (
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/store"
)

// everyLine has a line of each kind and mark, as version 1.3.0 stored them, and
// the same line as its form showed it.
func everyLine(language string) (list []store.Ingredient, before []string) {
	add := func(text string, amount, upper float64, unit, name, after, remark string, source store.AmountSource, quote string) {
		p := ingredient.Parts{Unit: unit, Name: name, NameAfterAmount: after, Remark: remark, Original: "source of " + text}
		if amount > 0 {
			p.Amount = &amount
		}
		if upper > 0 {
			p.AmountMax = &upper
		}
		list, before = append(list, store.Ingredient{Parts: p, Source: source, Quote: quote}), append(before, text)
	}
	if language == "en" {
		add("2 cups flour", 2, 0, "cup_250", "", "flour", "", store.Guessed, "")
		add("½ cups of sugar", 0.5, 0, "cup_250", "sugar", "of sugar", "", store.FromVideo, "half a cup")
		add("240 g flour (2 cups)", 240, 0, "g", "flour", "flour", "2 cups", store.Stated, "")
		add("8 oz cream cheese", 8, 0, "", "", "oz cream cheese", "", "", "")
		add("500 g beef", 500, 0, "g", "beef", "beef", "", store.Confirmed, "")
		add("15 ml lemon juice", 15, 0, "ml", "lemon juice", "lemon juice", "", store.Guessed, "")
		add("salt to taste", 0, 0, ingredient.ToTaste, "salt", "", "", "", "")
		return list, before
	}
	add("2 szklanki mąki", 2, 0, "cup_250", "mąka", "mąki", "", store.Guessed, "")
	add("2 szklanki mąki", 2, 0, "cup_250", "mąka", "mąki", "", store.FromVideo, "dwie szklanki") // equal, with another mark
	add("2 szklanki mąki (250 g)", 2, 0, "cup_250", "mąka", "mąki", "250 g", store.Stated, "")
	add("1–2 szklanki mleka (ok.)", 1, 2, "cup_250", "mleko", "mleka", "ok.", "", "")
	add("240 g mąki (2 szklanki amerykańskie)", 240, 0, "g", "mąka", "mąki", "2 szklanki amerykańskie", store.Stated, "")
	add("225 g masła (8 uncji)", 225, 0, "g", "masło", "masła", "8 uncji", store.Guessed, "")
	add("500 g wołowiny", 500, 0, "g", "wołowina", "wołowiny", "", store.FromVideo, "pół kilo")
	add("1 l mleka", 1, 0, "l", "mleko", "mleka", "", store.Confirmed, "")
	add("15 ml soku", 15, 0, "ml", "sok", "soku", "", store.Guessed, "")
	add("7 g drożdży (¼ uncji)", 7, 0, "g", "drożdże", "drożdży", "¼ uncji", store.Stated, "")
	add("mąka pszenna 500 g", 500, 0, "g", "mąka pszenna", "", "", store.Guessed, "")
	add("2 łyżki masła (30 g)", 2, 0, "tbsp", "masło", "masła", "30 g", store.Stated, "")
	add("3 jajka", 3, 0, "", "jajko", "jajka", "", store.Guessed, "")
	add("1 puszka pomidorów (400 g)", 1, 0, "can", "pomidory", "pomidorów", "400 g", "", "")
	add("sól do smaku", 0, 0, ingredient.ToTaste, "sól", "", "", store.Guessed, "")
	add("trochę oleju", 0, 0, ingredient.Some, "olej", "oleju", "", "", "")
	add("2 cups flour", 0, 0, "", "2 cups flour", "", "", "", "")
	return list, before
}

var everyStep = []store.Step{
	{Text: "Piecz w 180°C, forma 24 cm.", Guessed: true}, {Text: "Piecz w 180°C, forma 24 cm.", FromVideo: true}, {Text: "Dopiecz w 175°C."},
	{Text: "Bake at 350F.\nThen at 200 °C.", FromVideo: true}, {Text: "Zmniejsz temperaturę o 20°C.", Guessed: true}, {Text: "Dodaj 100 g mąki."},
}

// TestFormKeepsWhatIsStored: whatever the units were when the form was opened and
// are when it is saved, lines and steps that nobody touched stay as they are
// stored: amounts, units, names, remarks, marks and quotes.
func TestFormKeepsWhatIsStored(t *testing.T) {
	for _, language := range []string{"pl", "en"} {
		ingredients, before := everyLine(language)
		recipe := func() store.Recipe {
			half := len(ingredients) / 2
			return store.Recipe{Title: "Old", Language: language, Steps: slices.Clone(everyStep), Sections: []store.Section{
				{Ingredients: slices.Clone(ingredients[:half])}, {Name: "Krem", Ingredients: slices.Clone(ingredients[half:])},
			}}
		}
		for _, app := range []string{"pl", "en"} {
			st := openStore(t)
			h := newTestServerWith(t, st)
			change(t, h, url.Values{"language": {app}}, "language")
			for _, opened := range []string{"metric", "imperial", "1.3.0"} {
				for _, units := range []string{"metric", "imperial"} {
					for _, how := range []string{"at once", "after an error", "in another order", "with other changes", "twice"} {
						r := recipe()
						id, err := st.CreateRecipe(t.Context(), &r, now)
						if err != nil {
							t.Fatal(err)
						}
						draft := finished(t, st, store.NewImport{SourceURL: "https://e.com/" + strconv.FormatInt(id, 10)}, "text", store.Result{Status: store.Ready, Draft: &store.Draft{Recipe: recipe()}})
						for page, at := range map[string]string{recipeAddress(id) + "/edit": recipeAddress(id), importAddress(draft): importAddress(draft)} {
							if opened != "1.3.0" {
								change(t, h, url.Values{"units": {opened}}, "units")
							}
							form := fields(body(t, h, page, nil))
							if opened == "1.3.0" {
								form.Del("language")
								n := 0
								for i, kind := range form["row_kind"] {
									if kind == "ingredient" {
										form["row_text"][i] = before[n]
										n++
									}
								}
								for i := range everyStep {
									form["step"][i] = everyStep[i].Text
								}
							}
							change(t, h, url.Values{"units": {units}}, "units")

							want, steps := slices.Clone(ingredients), slices.Clone(everyStep)
							switch how {
							case "after an error":
								form.Set("title", "")
								rec := do(h, "POST", at, form, nil)
								if rec.Code != http.StatusUnprocessableEntity {
									t.Fatalf("without a title: %d", rec.Code)
								}
								sent := form
								form = fields(rec.Body.String())
								if !reflect.DeepEqual(form["row_text"], sent["row_text"]) || !reflect.DeepEqual(form["step"], sent["step"]) || !reflect.DeepEqual(form["row_id"], sent["row_id"]) || !reflect.DeepEqual(form["step_id"], sent["step_id"]) {
									t.Errorf("the form came back as\n%q\nand not as\n%q", form, sent)
								}
								form.Set("title", "Old")
							case "in another order":
								for _, name := range []string{"row_text", "row_id"} {
									form[name][0], form[name][1] = form[name][1], form[name][0]
								}
								for _, name := range []string{"step", "step_id"} {
									form[name][0], form[name][1] = form[name][1], form[name][0]
								}
								want[0], want[1], steps[0], steps[1] = want[1], want[0], steps[1], steps[0]
							case "with other changes":
								// The first line and step go, and there is a new one of each.
								form["row_text"][0], form["step"][0] = "", ""
								lines(form, "zzz")
								form.Add("step", "zzz")
								want = append(want[1:], store.Ingredient{Parts: ingredient.Parts{Name: "zzz", Original: "zzz"}})
								steps = append(steps[1:], store.Step{Text: "zzz"})
							case "twice":
								if at == importAddress(draft) {
									continue // the second time, it is no draft
								}
								// Someone goes back to the form after saving it. Its
								// lines have other numbers in the database now.
								mustSave(t, h, at, form)
								rec := do(h, "POST", at, form, nil)
								if rec.Code != http.StatusUnprocessableEntity {
									t.Fatalf("saved twice: %d", rec.Code)
								}
								form = fields(rec.Body.String())
							}
							saved := mustSave(t, h, at, form)
							number, _ := strconv.ParseInt(strings.TrimPrefix(saved, "/recipes/"), 10, 64)
							got, err := st.GetRecipe(t.Context(), number)
							if err != nil {
								t.Fatal(err)
							}
							var list []store.Ingredient
							for _, sec := range got.Sections {
								for _, i := range sec.Ingredients {
									i.ID = 0
									list = append(list, i)
								}
							}
							for i := range got.Steps {
								got.Steps[i].ID = 0
							}
							if got.Language != language || !reflect.DeepEqual(list, want) || !reflect.DeepEqual(got.Steps, steps) {
								t.Errorf("%s in the %s app, opened in %s, saved in %s %s: stored as %s\n%+v\n%+v\nwant\n%+v\n%+v", page, app, opened, units, how, got.Language, list, got.Steps, want, steps)
							}
						}
					}
				}
			}
		}
	}
}

// TestFormUnits: the form and the review show what the recipe page shows.
func TestFormUnits(t *testing.T) {
	st := openStore(t)
	h := newTestServerWith(t, st)
	ingredients, _ := everyLine("pl")
	recipe := store.Recipe{Title: "T", Language: "pl", Servings: ptr(4), Steps: everyStep, Sections: []store.Section{{Ingredients: ingredients}}}
	id, err := st.CreateRecipe(t.Context(), &recipe, now)
	if err != nil {
		t.Fatal(err)
	}
	recipe.Steps = slices.Clone(recipe.Steps) // the draft gives them numbers
	draft := finished(t, st, store.NewImport{SourceURL: "https://e.com/1"}, "text", store.Result{Status: store.Ready, Draft: &store.Draft{Recipe: recipe}})
	for units, want := range map[string][]string{
		"metric": {
			"300 g mąki (2 szklanki)", "300 g mąki (2 szklanki)", "250 g mąki (2 szklanki)", "250–500 ml mleka (ok. 1–2 szklanki)", "240 g mąki (2 szklanki amerykańskie)", "225 g masła (8 uncji)", "500 g wołowiny", "1 l mleka", "15 ml soku",
			"7 g drożdży (¼ uncji)", "mąka pszenna 500 g", "2 łyżki masła (30 g)", "3 jajka", "1 puszka pomidorów (400 g)", "sól do smaku", "trochę oleju", "2 cups flour",
			"Piecz w 180°C, forma 24 cm.", "Piecz w 180°C, forma 24 cm.", "Dopiecz w 175°C.", "Bake at 175°C.\nThen at 200 °C.", "Zmniejsz temperaturę o 20°C.", "Dodaj 100 g mąki.",
		},
		"imperial": {
			"10½ uncji mąki (2 szklanki)", "10½ uncji mąki (2 szklanki)", "9 uncji mąki (2 szklanki)", "8½–17 uncji płynu mleka (ok. 1–2 szklanki)", "8½ uncji mąki (2 szklanki amerykańskie)", "8 uncji masła", "18 uncji wołowiny", "33 uncje płynu mleka", "1 łyżka soku",
			"7 g drożdży (¼ uncji)", "mąka pszenna 18 uncji", "2 łyżki masła (30 g)", "3 jajka", "1 puszka pomidorów (400 g)", "sól do smaku", "trochę oleju", "2 cups flour",
			"Piecz w 350°F, forma 24 cm.", "Piecz w 350°F, forma 24 cm.", "Dopiecz w 350°F.", "Bake at 350F.\nThen at 400°F.", "Zmniejsz temperaturę o 35°F.", "Dodaj 100 g mąki.",
		},
	} {
		change(t, h, url.Values{"units": {units}}, "units")
		for _, at := range []string{recipeAddress(id) + "/edit", recipeAddress(id) + "/edit?servings=8", importAddress(draft)} {
			form := fields(body(t, h, at, nil))
			if got := slices.Concat(form["row_text"], form["step"]); !reflect.DeepEqual(got, want) {
				t.Errorf("%s of %s:\n%q\nwant\n%q", units, at, got, want)
			}
		}
	}
}

// TestFormEdits: a changed line is stored as the rule for its brackets says, a
// changed step as it is typed, and everything else stays.
func TestFormEdits(t *testing.T) {
	st := openStore(t)
	h := newTestServerWith(t, st)
	change(t, h, url.Values{"language": {"pl"}}, "language")
	ingredients, _ := everyLine("pl")
	for _, c := range []struct {
		units, from, to string
		amount          float64
		unit, remark    string
		metric          string
	}{
		{"metric", "300 g mąki (2 szklanki)", "350 g mąki (2 szklanki)", 350, "g", "", "350 g mąki"},
		{"metric", "300 g mąki (2 szklanki)", "300 g mąki", 300, "g", "", "300 g mąki"},
		{"metric", "300 g mąki (2 szklanki)", "300 g mąki (3 szklanki)", 3, "cup_250", "", "450 g mąki (3 szklanki)"},
		{"metric", "300 g mąki (2 szklanki)", "400 g mąki (3 szklanki)", 400, "g", "3 szklanki", "400 g mąki (3 szklanki)"},
		{"metric", "300 g mąki (2 szklanki)", "300 g mąki żytniej (2 szklanki)", 300, "g", "2 szklanki", "300 g mąki żytniej (2 szklanki)"},
		{"imperial", "10½ uncji mąki (2 szklanki)", "12 uncji mąki (2 szklanki)", 340, "g", "", "340 g mąki"},
		{"imperial", "10½ uncji mąki (2 szklanki)", "10½ uncji mąki (3 szklanki)", 3, "cup_250", "", "450 g mąki (3 szklanki)"},
		{"imperial", "18 uncji wołowiny", "18 uncji cielęciny", 500, "g", "", "500 g cielęciny"},
		{"metric", "240 g mąki (2 szklanki amerykańskie)", "300 g mąki (2 szklanki amerykańskie)", 300, "g", "", "300 g mąki"},
		{"imperial", "8½ uncji mąki (2 szklanki amerykańskie)", "8½ uncji mąki (3 szklanki amerykańskie)", 360, "g", "3 szklanki amerykańskie", "360 g mąki (3 szklanki amerykańskie)"},
	} {
		id, err := st.CreateRecipe(t.Context(), &store.Recipe{Title: "T", Language: "pl", Steps: everyStep, Sections: []store.Section{{Ingredients: ingredients}}}, now)
		if err != nil {
			t.Fatal(err)
		}
		at := recipeAddress(id)
		change(t, h, url.Values{"units": {c.units}}, "units")
		form := fields(body(t, h, at+"/edit", nil))
		n := slices.Index(form["row_text"], c.from)
		if n < 0 {
			t.Fatalf("no line %q", c.from)
		}
		form["row_text"][n] = c.to
		form["step"][2] = "Dopiecz w 350°F, 5 minut."
		// An error on the way changes nothing.
		form.Set("servings", "many")
		form = fields(do(h, "POST", at, form, nil).Body.String())
		form.Set("servings", "4")
		change(t, h, url.Values{"units": {"metric"}}, "units")
		mustSave(t, h, at, form)
		r, err := st.GetRecipe(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		for i, got := range r.Sections[0].Ingredients {
			got.ID = 0
			if i != n && !reflect.DeepEqual(got, ingredients[i]) {
				t.Errorf("%q: line %d is stored as %+v, was %+v", c.to, i, got, ingredients[i])
			} else if i == n && (*got.Amount != c.amount || got.Unit != c.unit || got.Remark != c.remark || got.Source != "" || got.Quote != "" || got.Original != c.to) {
				t.Errorf("%q: stored as %g %+v", c.to, *got.Amount, got)
			}
		}
		for i, got := range r.Steps {
			want := everyStep[i]
			if i == 2 {
				want = store.Step{Text: "Dopiecz w 350°F, 5 minut."}
			}
			if got.ID = 0; got != want {
				t.Errorf("step stored as %+v, want %+v", got, want)
			}
		}
		if got := fields(body(t, h, at+"/edit", nil))["row_text"][n]; got != c.metric {
			t.Errorf("%q: shown as %q, want %q", c.to, got, c.metric)
		}
	}
}

// TestConfirmInUnits: someone agrees with a mark in imperial units. The amount
// stays as it is stored, also if the form comes back or was opened too early.
func TestConfirmInUnits(t *testing.T) {
	for _, how := range []string{"", "error", "saved meanwhile"} {
		st := openStore(t)
		h := newTestServerWith(t, st)
		change(t, h, url.Values{"units": {"imperial"}}, "units")
		ingredients, _ := everyLine("pl")
		id, err := st.CreateRecipe(t.Context(), &store.Recipe{Title: "T", Language: "pl", Steps: everyStep, Sections: []store.Section{{Ingredients: ingredients}}}, now)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.CreateRecipe(t.Context(), &store.Recipe{Title: "Newer", Language: "pl", Steps: everyStep, Sections: []store.Section{{Ingredients: ingredients}}}, now); err != nil {
			t.Fatal(err) // so that no number is used again
		}
		at := recipeAddress(id)
		form := fields(body(t, h, at+"/edit", nil))
		form["agreed"], form["agreed_step"] = []string{form["row_id"][1], form["row_id"][6]}, []string{form["step_id"][1]}
		switch how {
		case "error":
			form.Set("title", "")
		case "saved meanwhile":
			mustSave(t, h, at, fields(body(t, h, at+"/edit", nil)))
		}
		if how != "" {
			rec := do(h, "POST", at, form, nil)
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("%s: %d", how, rec.Code)
			}
			form = fields(rec.Body.String())
			form.Set("title", "T")
		}
		mustSave(t, h, at, form)
		r, err := st.GetRecipe(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		want := slices.Clone(ingredients)
		want[1].Source, want[6].Source = store.Confirmed, store.Confirmed
		for i, got := range r.Sections[0].Ingredients {
			if got.ID = 0; !reflect.DeepEqual(got, want[i]) {
				t.Errorf("%s: stored as %+v, want %+v", how, got, want[i])
			}
		}
		if s := r.Steps; !s[0].Guessed || s[1].Unchecked() || s[1].Text != everyStep[1].Text || !s[3].FromVideo {
			t.Errorf("%s: steps %+v", how, s)
		}
	}
}

// TestFormComesBackAsTyped: after an error nothing is converted, so what people
// typed is still what a line came from.
func TestFormComesBackAsTyped(t *testing.T) {
	st := openStore(t)
	h := newTestServerWith(t, st)
	change(t, h, url.Values{"units": {"imperial"}}, "units")
	typed := []string{"2 cups flour", "8 oz cream cheese", "300 g beef", "½ cups sugar"}
	form := lines(url.Values{"title": {""}, "step": {"Bake at 180 C."}}, append([]string{"# 2 cups"}, typed...)...)
	for range 2 {
		rec := do(h, "POST", "/recipes", form, nil)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatal(rec.Code)
		}
		form = fields(rec.Body.String())
		if got := form["row_text"]; !reflect.DeepEqual(got, append([]string{"2 cups"}, typed...)) || form.Get("step") != "Bake at 180 C." {
			t.Errorf("came back as %q, %q", got, form["step"])
		}
	}
	form.Set("title", "T")
	mustSave(t, h, "/recipes", form)
	r, err := st.GetRecipe(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	for i, got := range r.Sections[0].Ingredients {
		if got.Original != typed[i] || !ingredient.Known(got.Unit) {
			t.Errorf("%q is stored as %+v", typed[i], got)
		}
	}
	if r.Steps[0].Text != "Bake at 180 C." {
		t.Errorf("the step is stored as %q", r.Steps[0].Text)
	}
}

// TestSavedMeanwhile: the lines of an old form have other numbers now, perhaps
// those of other lines. What it says counts, and not what they are.
func TestSavedMeanwhile(t *testing.T) {
	st := openStore(t)
	h := newTestServerWith(t, st)
	change(t, h, url.Values{"units": {"imperial"}}, "units")
	ingredients, _ := everyLine("pl")
	id, err := st.CreateRecipe(t.Context(), &store.Recipe{Title: "T", Language: "pl", Sections: []store.Section{{Ingredients: ingredients}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	at := recipeAddress(id)
	old := fields(body(t, h, at+"/edit", nil))
	other := fields(body(t, h, at+"/edit", nil))
	other["row_text"][0], other["row_text"][6] = "", "20 uncji wołowiny"
	mustSave(t, h, at, other)

	old["row_text"][4] = "9 uncji mąki (2 szklanki amerykańskie)"
	rec := do(h, "POST", at, old, nil)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatal(rec.Code)
	}
	again := fields(rec.Body.String())
	if !reflect.DeepEqual(again["row_text"], old["row_text"]) {
		t.Errorf("came back as %q", again["row_text"])
	}
	mustSave(t, h, at, again)
	r, err := st.GetRecipe(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	for i, got := range r.Sections[0].Ingredients {
		switch got.ID = 0; i {
		case 0, 1: // one of the two equal lines was removed, and it is back
			if *got.Amount != 2 && *got.Amount != 300 {
				t.Errorf("%+v", got)
			}
		case 4, 6: // typed, as far as anyone knows
			if got.Unit != "g" || got.Source != "" {
				t.Errorf("%+v", got)
			}
		default:
			if !reflect.DeepEqual(got, ingredients[i]) {
				t.Errorf("stored as %+v, was %+v", got, ingredients[i])
			}
		}
	}
}

// TestNumberOfAnotherLine: the number in an old form is that of the sugar now. Its
// cups are the same, but they are not the ones that the changed line had.
func TestNumberOfAnotherLine(t *testing.T) {
	st := openStore(t)
	h := newTestServerWith(t, st)
	cup := func(name, after string) store.Ingredient {
		return store.Ingredient{Parts: ingredient.Parts{Amount: ptr(2.0), Unit: "cup_250", Name: name, NameAfterAmount: after}}
	}
	id, err := st.CreateRecipe(t.Context(), &store.Recipe{Title: "T", Language: "pl", Sections: []store.Section{{Ingredients: []store.Ingredient{cup("mąka", "mąki"), cup("cukier", "cukru")}}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	at := recipeAddress(id)
	old, other := fields(body(t, h, at+"/edit", nil)), fields(body(t, h, at+"/edit", nil))
	other["row_text"][0] = ""
	mustSave(t, h, at, other)
	if n := fields(body(t, h, at+"/edit", nil))["row_id"][0]; n != old["row_id"][0] {
		t.Fatalf("the sugar has the number %s, and this test proves nothing", n)
	}
	old["row_text"][0] = "350 g mąki (2 szklanki)"
	mustSave(t, h, at, fields(do(h, "POST", at, old, nil).Body.String()))
	r, err := st.GetRecipe(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	flour, sugar := r.Sections[0].Ingredients[0], r.Sections[0].Ingredients[1]
	if *flour.Amount != 350 || flour.Unit != "g" || flour.Remark != "2 szklanki" || sugar.Unit != "cup_250" || sugar.Name != "cukier" {
		t.Errorf("stored as %+v and %+v", flour, sugar)
	}
}

// TestLongLineInUnits: the units can make a line longer than people can type. It
// is not cut, and the browser lets people change it.
func TestLongLineInUnits(t *testing.T) {
	st := openStore(t)
	h := newTestServerWith(t, st)
	name := strings.Repeat("ż", ingredient.MaxLine-len("2 cups "))
	long := store.Ingredient{Parts: ingredient.Parts{Amount: ptr(2.0), Unit: "cup_250", NameAfterAmount: name, Original: "x"}, Source: store.Guessed}
	id, err := st.CreateRecipe(t.Context(), &store.Recipe{Title: "T", Language: "en", Sections: []store.Section{{Ingredients: []store.Ingredient{long}}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	at := recipeAddress(id)
	page := body(t, h, at+"/edit", nil)
	wantText(t, page, `name="row_text" rows="1" maxlength="309"`, `name="row_text" rows="1" maxlength="300"`)
	form := fields(page)
	mustSave(t, h, at, form)
	r, err := st.GetRecipe(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Sections[0].Ingredients[0]; got.ID == 0 || got.NameAfterAmount != name || got.Unit != "cup_250" || got.Source != store.Guessed {
		t.Errorf("stored as %+v", got)
	}
	form = fields(body(t, h, at+"/edit", nil))
	form["row_text"][0] = strings.Replace(form.Get("row_text"), "(2 cups)", "(3 cups)", 1)
	mustSave(t, h, at, form)
	if r, err = st.GetRecipe(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if got := r.Sections[0].Ingredients[0]; *got.Amount != 3 || got.Unit != "cup_250" || got.NameAfterAmount != name || got.Remark != "" {
		t.Errorf("changed to %+v", got)
	}
}
