package server

import (
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/store"
)

// TestStoredRecipeKeepsItsLanguage: the form shows a szklanka as grams, which
// every language knows. So one line that is left as it was is enough for a stored
// recipe or draft to keep its language, whatever is added.
func TestStoredRecipeKeepsItsLanguage(t *testing.T) {
	line := func(n float64, unit, name, after string) store.Ingredient {
		return store.Ingredient{Parts: ingredient.Parts{Amount: &n, Unit: unit, Name: name, NameAfterAmount: after, Original: "x"}, Source: store.Stated}
	}
	flour, sugar, eggs := line(2, "cup_250", "mąka", "mąki"), line(1, "cup_250", "cukier", "cukru"), line(3, "", "jajko", "jajka")
	milk := line(1, "", "", "cup milk") // as 1.3.0 stored it
	pl, en := []store.Ingredient{flour, sugar, eggs}, []store.Ingredient{line(2, "cup_250", "", "flour"), line(1, "cup_250", "", "sugar")}
	for _, c := range []struct {
		language string
		list     []store.Ingredient
		change   map[int]string // by the number of the line
		add      []string
		want     string
		cups     float64 // cups of 250 ml in the first line afterwards
	}{
		{"pl", []store.Ingredient{flour, sugar, milk, line(1, "", "", "tbsp oil"), eggs}, map[int]string{4: "4 jajka"}, nil, "pl", 2},
		{"pl", []store.Ingredient{flour, milk, eggs}, map[int]string{2: "4 jajka"}, nil, "pl", 2},
		{"pl", pl, nil, []string{"1 tbsp olive oil"}, "pl", 2},
		{"pl", pl, nil, []string{"1 cup milk", "2 tbsp butter", "1 tsp salt", "1 cup sugar"}, "pl", 2},
		{"pl", []store.Ingredient{flour, milk, eggs}, map[int]string{0: "*3 szklanki"}, nil, "pl", 3},
		{"en", en, nil, []string{"1 łyżka oleju"}, "en", 2},
		// One line, and it is changed: its cups tell the language.
		{"pl", pl[:1], nil, []string{"1 tbsp olive oil"}, "pl", 2},
		{"pl", pl[:1], map[int]string{0: "*3 szklanki"}, nil, "pl", 3},
		{"pl", pl[:1], map[int]string{0: "*3 szklanki"}, []string{"1 tbsp olive oil"}, "pl", 3},
		{"en", en[:1], map[int]string{0: "*3 cups"}, nil, "en", 3},
		{"en", en[:1], map[int]string{0: "*3 cups"}, []string{"1 łyżka oleju"}, "en", 3},
		// Nothing is left of the recipe.
		{"pl", pl, map[int]string{0: "2 cups flour", 1: "1 tbsp sugar", 2: "3 eggs"}, nil, "en", 0},
		{"pl", pl, map[int]string{0: "", 1: "", 2: ""}, []string{"2 cups flour", "3 eggs"}, "en", 0},
		{"pl", pl[:1], map[int]string{0: "240 g flour (2 cups)"}, nil, "en", 0},
		{"en", en, map[int]string{0: "2 szklanki mąki", 1: "1 łyżka cukru"}, nil, "pl", 2},
		{"en", en[:1], map[int]string{0: "300 g mąki (2 szklanki)"}, nil, "pl", 0},
		// And what came instead doesn't tell.
		{"pl", pl, map[int]string{0: "500 g flour", 1: "3 eggs", 2: ""}, nil, "pl", 0},
		{"en", en, map[int]string{0: "500 g mąki", 1: "3 jajka"}, nil, "en", 0},
	} {
		for _, app := range []string{"pl", "en"} {
			for _, units := range []string{"metric", "imperial"} {
				st := openStore(t)
				h := newTestServerWith(t, st)
				change(t, h, url.Values{"language": {app}}, "language")
				change(t, h, url.Values{"units": {units}}, "units")
				recipe := func() store.Recipe {
					return store.Recipe{Title: "T", Language: c.language, Sections: []store.Section{{Ingredients: append([]store.Ingredient{}, c.list...)}}}
				}
				r := recipe()
				if _, err := st.CreateRecipe(t.Context(), &r, now); err != nil {
					t.Fatal(err)
				}
				draft := importAddress(finished(t, st, store.NewImport{SourceURL: "https://e.com/1"}, "t", store.Result{Status: store.Ready, Draft: &store.Draft{Recipe: recipe()}}))
				for id, at := range map[int64]string{1: "/recipes/1", 2: draft} {
					page := at
					if id == 1 {
						page += "/edit"
					}
					form := fields(body(t, h, page, nil))
					for n, text := range c.change {
						if cups, only := strings.CutPrefix(text, "*"); only { // only what is in the brackets
							text, _, _ = strings.Cut(form["row_text"][n], "(")
							text += "(" + cups + ")"
						}
						form["row_text"][n] = text
					}
					form = lines(form, c.add...)
					// The same after an error.
					form.Set("title", "")
					rec := do(h, "POST", at, form, nil)
					if rec.Code != http.StatusUnprocessableEntity {
						t.Fatal(rec.Code)
					}
					form = fields(rec.Body.String())
					form.Set("title", "T")
					mustSave(t, h, at, form)
					got, err := st.GetRecipe(t.Context(), id)
					if err != nil {
						t.Fatal(err)
					}
					first := got.Sections[0].Ingredients[0]
					if got.Language != c.want || c.cups > 0 && (first.Unit != "cup_250" || *first.Amount != c.cups) {
						t.Errorf("%s in the %s app in %s, %q: stored in %s, %+v", at, app, units, form["row_text"], got.Language, first)
					}
				}
			}
		}
	}
}

// TestLanguageAfterAConflict: when the recipe was saved in the meantime, the only
// line has no number any more. Its cups still tell the language.
func TestLanguageAfterAConflict(t *testing.T) {
	for _, app := range []string{"pl", "en"} {
		st := openStore(t)
		h := newTestServerWith(t, st)
		change(t, h, url.Values{"language": {app}}, "language")
		n := 2.0
		if _, err := st.CreateRecipe(t.Context(), &store.Recipe{Title: "T", Language: "pl", Sections: []store.Section{{Ingredients: []store.Ingredient{
			{Parts: ingredient.Parts{Amount: &n, Unit: "cup_250", Name: "mąka", NameAfterAmount: "mąki", Original: "x"}},
		}}}}, now); err != nil {
			t.Fatal(err)
		}
		const at = "/recipes/1"
		change(t, h, url.Values{"units": {"metric"}}, "units")
		form := fields(body(t, h, at+"/edit", nil))
		mustSave(t, h, at, fields(body(t, h, at+"/edit", nil)))
		form["row_text"][0] = "300 g mąki żytniej (2 szklanki)"
		rec := do(h, "POST", at, lines(form, "1 tbsp oil"), nil)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatal(rec.Code)
		}
		mustSave(t, h, at, fields(rec.Body.String()))
		r, err := st.GetRecipe(t.Context(), 1)
		if err != nil {
			t.Fatal(err)
		}
		if i := r.Sections[0].Ingredients[0]; r.Language != "pl" || *i.Amount != 300 || i.Remark != "2 szklanki" {
			t.Errorf("in the %s app: stored in %s, %+v", app, r.Language, i)
		}
	}
}

// TestLanguageWithoutLines: a recipe that loses its last ingredient keeps its
// language, also one that this version doesn't know. One that has none gets one.
func TestLanguageWithoutLines(t *testing.T) {
	n := 2.0
	list := []store.Ingredient{{Parts: ingredient.Parts{Amount: &n, Unit: "tbsp", NameAfterAmount: "x", Original: "x"}}}
	for _, c := range []struct{ language, section, line, want string }{
		{"pl", "2 cups cream", "", "pl"}, {"en", "2 łyżki kremu", "", "en"}, {"de", "", "", "de"},
		{"", "", "*", "en"}, {"", "", "", "en"}, {"", "", "2 łyżki masła", "pl"},
	} {
		st := openStore(t)
		h := newTestServerWith(t, st) // in English
		if _, err := st.CreateRecipe(t.Context(), &store.Recipe{Title: "T", Language: c.language, Sections: []store.Section{{Name: c.section, Ingredients: list}}}, now); err != nil {
			t.Fatal(err)
		}
		form := fields(body(t, h, "/recipes/1/edit", nil))
		for i, kind := range form["row_kind"] {
			if kind == "ingredient" && c.line != "*" { // "*" leaves it as it is
				form["row_text"][i] = ""
			}
		}
		if c.line != "" && c.line != "*" {
			form = lines(form, c.line)
		}
		mustSave(t, h, "/recipes/1", form)
		if r, err := st.GetRecipe(t.Context(), 1); err != nil || r.Language != c.want {
			t.Errorf("%+v: stored as %+v, %v", c, r, err)
		}
	}
}

// TestOnlyTheOwnMark: a line is a stored one by its number and its text together.
func TestOnlyTheOwnMark(t *testing.T) {
	st := openStore(t)
	h := newTestServerWith(t, st)
	amount := func(n float64, name, after, original string, source store.AmountSource) store.Ingredient {
		return store.Ingredient{Parts: ingredient.Parts{Amount: &n, Unit: "g", Name: name, NameAfterAmount: after, Original: original}, Source: source}
	}
	guess := amount(300, "mąka", "mąki", "flour", store.Guessed)
	create := func() string {
		id, err := st.CreateRecipe(t.Context(), &store.Recipe{Title: "T", Language: "pl", Sections: []store.Section{{Ingredients: []store.Ingredient{guess, amount(200, "cukier", "cukru", "sugar", store.Stated)}}},
			Steps: []store.Step{{Text: "Piecz w 180°C.", Guessed: true}, {Text: "Ostudź."}}}, now)
		if err != nil {
			t.Fatal(err)
		}
		return recipeAddress(id)
	}
	read := func(at string) *store.Recipe {
		r, err := st.GetRecipe(t.Context(), 1)
		if at != "/recipes/1" {
			r, err = st.GetRecipe(t.Context(), 2)
		}
		if err != nil {
			t.Fatal(err)
		}
		return r
	}

	// The guess goes, and another line and step get the same words.
	at := create()
	form := fields(body(t, h, at+"/edit", nil))
	form["row_text"][0], form["row_text"][1] = "", "300 g mąki"
	form["step"][0], form["step"][1] = "", "Piecz w 180°C."
	mustSave(t, h, at, form)
	r := read(at)
	if i := r.Sections[0].Ingredients[0]; i.Source != "" || i.Original != "300 g mąki" || r.Steps[0].Unchecked() {
		t.Errorf("someone typed this, and it is stored as %+v, %+v", i, r.Steps[0])
	}

	// In an old form, a line is found by its words, but not one that was typed there.
	at = create()
	form = fields(body(t, h, at+"/edit", nil))
	mustSave(t, h, at, fields(body(t, h, at+"/edit", nil)))
	form["row_text"][0], form["step"][0] = "", ""
	form = lines(form, "300 g mąki")
	form.Add("step_id", "")
	form.Add("step", "Piecz w 180°C.")
	form = fields(do(h, "POST", at, form, nil).Body.String())
	mustSave(t, h, at, form)
	r = read(at)
	if list := r.Sections[0].Ingredients; list[0].Source != store.Stated || list[1].Source != "" || list[1].Original != "300 g mąki" || r.Steps[1].Unchecked() {
		t.Errorf("stored as %+v, %+v", list, r.Steps)
	}
}

// TestStepChangedBack: a step that is changed, comes back with an error and gets
// its old words again is the stored one, with its mark.
func TestStepChangedBack(t *testing.T) {
	st := openStore(t)
	h := newTestServerWith(t, st)
	step := store.Step{Text: "Piecz w 180°C.", FromVideo: true}
	if _, err := st.CreateRecipe(t.Context(), &store.Recipe{Title: "T", Language: "pl", Steps: []store.Step{step}}, now); err != nil {
		t.Fatal(err)
	}
	change(t, h, url.Values{"units": {"imperial"}}, "units")
	form := fields(body(t, h, "/recipes/1/edit", nil))
	was := form.Get("step")
	form.Set("step", "Piecz w 400°F.")
	form.Set("title", "")
	form = fields(do(h, "POST", "/recipes/1", form, nil).Body.String())
	form.Set("step", was)
	form.Set("title", "T")
	mustSave(t, h, "/recipes/1", form)
	r, err := st.GetRecipe(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Steps[0]; got.Text != step.Text || !got.FromVideo {
		t.Errorf("stored as %+v", got)
	}
}

// TestFormWithoutAFolder: a recipe in a language that this version doesn't know is
// shown in that of the installation, which can change while the form is open.
func TestFormWithoutAFolder(t *testing.T) {
	st := openStore(t)
	h := newTestServerWith(t, st)
	n := 2.0
	butter := store.Ingredient{Parts: ingredient.Parts{Amount: &n, Unit: "tbsp", NameAfterAmount: "Butter", Original: "2 EL Butter"}, Source: store.Guessed}
	for id, apps := range [][2]string{{"en", "pl"}, {"pl", "en"}} {
		if _, err := st.CreateRecipe(t.Context(), &store.Recipe{Title: "T", Language: "de", Sections: []store.Section{{Ingredients: []store.Ingredient{butter}}}, Steps: []store.Step{{Text: "180 stopni C, 180 degrees C", Guessed: true}}}, now); err != nil {
			t.Fatal(err)
		}
		at := recipeAddress(int64(id + 1))
		change(t, h, url.Values{"language": {apps[0]}}, "language")
		change(t, h, url.Values{"units": {"imperial"}}, "units")
		form := fields(body(t, h, at+"/edit", nil))
		change(t, h, url.Values{"language": {apps[1]}}, "language")
		mustSave(t, h, at, form)
		r, err := st.GetRecipe(t.Context(), int64(id+1))
		if err != nil {
			t.Fatal(err)
		}
		got := r.Sections[0].Ingredients[0]
		if got.ID = 0; r.Language != "de" || !reflect.DeepEqual(got, butter) || !r.Steps[0].Guessed || r.Steps[0].Text != "180 stopni C, 180 degrees C" {
			t.Errorf("opened in %s, saved in %s: stored in %s as %+v, %+v", apps[0], apps[1], r.Language, got, r.Steps)
		}
	}
}
