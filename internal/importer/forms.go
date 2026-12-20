package importer

import (
	"context"

	"github.com/TZdybel/dogear/internal/ai"
	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/store"
)

// maxForms is how many names go into one request.
const maxForms = 30

// Forms asks the AI how names of counted ingredients change after other
// numbers, so that amounts can be scaled: "3 jajka", "6 jajek". It comes
// after imports and foods. asked is true if there may be more to ask.
func (w *Worker) Forms(ctx context.Context) (asked bool) {
	return w.aside(ctx, &w.formsDue, &w.formsNext, "name forms", w.askForms)
}

func (w *Worker) askForms(ctx context.Context) (asked bool, err error) {
	counted, err := w.Store.CountedIngredients(ctx)
	if err != nil {
		return false, err
	}
	known, err := w.Store.NameForms(ctx)
	if err != nil {
		return false, err
	}
	var (
		questions []ai.FormQuestion
		keys      []store.NameFormKey
		seen      = map[store.NameFormKey]bool{}
	)
	for _, c := range counted {
		lines := w.Lines[c.Language]
		if lines == nil {
			continue
		}
		phrase, after, ok := lines.FormKey(c.Parts)
		k := store.NameFormKey{Language: c.Language, Phrase: phrase, After: after}
		if !ok || seen[k] {
			continue
		}
		seen[k] = true
		if _, there := known[k]; there {
			continue
		}
		var follows float64
		var numbers []float64
		for _, e := range lines.Examples() {
			numbers = append(numbers, e.Number)
			if e.Category == after {
				follows = e.Number
			}
		}
		questions = append(questions, ai.FormQuestion{ID: len(questions) + 1, Phrase: phrase, Language: c.Language, Follows: follows, Numbers: numbers})
		keys = append(keys, k)
		if len(questions) == maxForms {
			break
		}
	}
	if len(questions) == 0 {
		return false, nil
	}
	answers, usage, err := w.AI.Forms(ctx, questions)
	if err != nil {
		return false, err
	}
	byID := map[int][]string{}
	for _, a := range answers {
		byID[a.ID] = a.Forms
	}
	forms := make([]store.NameForm, len(keys))
	found := 0
	for i, k := range keys {
		forms[i] = store.NameForm{NameFormKey: k, Model: usage.Model}
		lines, got := w.Lines[k.Language], byID[questions[i].ID]
		examples := lines.Examples()
		if len(got) != len(examples) {
			continue
		}
		for j, e := range examples {
			switch e.Category {
			case "one":
				forms[i].One = got[j]
			case "few":
				forms[i].Few = got[j]
			case "many":
				forms[i].Many = got[j]
			default:
				forms[i].Other = got[j]
			}
		}
		if lines.CheckForms(k.Phrase, forms[i].Forms) {
			forms[i].Known = true
			found++
		} else {
			forms[i].Forms = ingredient.Forms{} // not one of them is used
		}
	}
	w.limits = 0
	w.Logger.Info("asked about name forms", "count", len(forms), "found", found, "tokens_in", usage.In, "tokens_out", usage.Out)
	return true, w.Store.SaveNameForms(ctx, forms, w.Now())
}
