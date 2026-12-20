package importer

import (
	"context"
	"fmt"
	"testing"

	"github.com/TZdybel/dogear/internal/ai"
	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/store"
)

// Forms knows eggs and onions, gives a wrong answer for "pomidor" and none
// for the rest.
func (w *world) Forms(_ context.Context, list []ai.FormQuestion) ([]ai.FormAnswer, ai.Usage, error) {
	w.forms = append(w.forms, list)
	if w.formsErr != nil {
		return nil, ai.Usage{}, w.formsErr
	}
	known := map[string][]string{
		"jajko":   {"jajko", "jajka", "jajek", "jajka"},
		"cebule":  {"cebula", "cebule", "cebul", "cebuli"},
		"pomidor": {"pomidor", "dwa pomidory", "pomidorów", "pomidora"},
	}
	var out []ai.FormAnswer
	for _, q := range list {
		if f, ok := known[q.Phrase]; ok {
			out = append(out, ai.FormAnswer{ID: q.ID, Forms: f})
		}
	}
	return out, ai.Usage{Model: "test"}, nil
}

// count saves a recipe with counted ingredients: amount, basic form and form
// after the amount.
func (w *world) count(lines ...ingredient.Parts) {
	w.t.Helper()
	r := &store.Recipe{Title: "T", Language: "pl", Sections: []store.Section{{}}}
	for _, p := range lines {
		p.Original = p.NameAfterAmount
		r.Sections[0].Ingredients = append(r.Sections[0].Ingredients, store.Ingredient{Parts: p})
	}
	if _, err := w.st.CreateRecipe(context.Background(), r, w.now); err != nil {
		w.t.Fatal(err)
	}
}

func TestFormsAskedOnce(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	three, two := 3.0, 2.0
	w.count(
		ingredient.Parts{Amount: &three, Name: "jajko", NameAfterAmount: "jajka"},
		ingredient.Parts{Amount: &two, NameAfterAmount: "cebule"},
		ingredient.Parts{Amount: &two, Name: "pomidor", NameAfterAmount: "pomidory"},
		ingredient.Parts{Amount: &two, Unit: "tbsp", NameAfterAmount: "masła"},
	)
	if w.w.Forms(ctx) || len(w.forms) != 0 {
		t.Fatal("asked although nothing is new")
	}
	w.w.formsDue = true
	if !w.w.Forms(ctx) || len(w.forms) != 1 || len(w.forms[0]) != 3 {
		t.Fatalf("asked %+v", w.forms)
	}
	for _, q := range w.forms[0] {
		if q.Language != "pl" || fmt.Sprint(q.Numbers) != "[1 2 5 1.5]" {
			t.Errorf("question %+v", q)
		}
		if want := map[string]float64{"jajko": 1, "cebule": 2, "pomidor": 1}[q.Phrase]; q.Follows != want {
			t.Errorf("%q follows %g, want %g", q.Phrase, q.Follows, want)
		}
	}
	known, err := w.st.NameForms(ctx)
	if err != nil || len(known) != 3 {
		t.Fatalf("remembered %+v %v", known, err)
	}
	if f := known[store.NameFormKey{Language: "pl", Phrase: "jajko", After: "one"}]; !f.Known || f.Many != "jajek" {
		t.Errorf("eggs %+v", f)
	}
	if f := known[store.NameFormKey{Language: "pl", Phrase: "cebule", After: "few"}]; !f.Known || f.One != "cebula" {
		t.Errorf("onions %+v", f)
	}
	if f := known[store.NameFormKey{Language: "pl", Phrase: "pomidor", After: "one"}]; f.Known || f.Few != "" {
		t.Errorf("a wrong answer was kept: %+v", f)
	}
	if w.w.Forms(ctx) || len(w.forms) != 1 || w.w.formsDue {
		t.Errorf("asked again: %+v", w.forms)
	}
}

func TestManyForms(t *testing.T) {
	w := newWorld(t)
	two := 2.0
	var lines []ingredient.Parts
	for i := range maxForms + 1 {
		lines = append(lines, ingredient.Parts{Amount: &two, NameAfterAmount: fmt.Sprintf("nieznane%d", i)})
	}
	w.count(lines...)
	w.w.formsDue = true
	for w.w.Forms(context.Background()) {
		if len(w.forms) > 2 {
			t.Fatal("no end")
		}
	}
	if len(w.forms) != 2 || len(w.forms[0]) != maxForms || len(w.forms[1]) != 1 {
		t.Errorf("%d requests", len(w.forms))
	}
}

func TestFormsWait(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	two := 2.0
	w.count(ingredient.Parts{Amount: &two, NameAfterAmount: "cebule"})
	w.w.formsDue = true
	w.formsErr = ai.ErrUnusable
	if w.w.Forms(ctx) {
		t.Error("an error is no answer")
	}
	if w.w.Forms(ctx) || len(w.forms) != 1 {
		t.Errorf("%d requests after an error", len(w.forms))
	}
	w.formsErr = nil
	w.now = w.now.Add(asidePause)
	if !w.w.Forms(ctx) || len(w.forms) != 2 {
		t.Error("not asked after the pause")
	}
}
