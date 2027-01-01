// Package nutrition estimates the calories and nutrients of a recipe. Our
// code does the sums. What is in 100 g of a food comes from a table in this
// package, and for foods that it lacks from the AI.
package nutrition

import (
	"cmp"
	"math"
	"slices"

	"github.com/TZdybel/dogear/internal/ai"
	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/lang"
	"github.com/TZdybel/dogear/internal/store"
)

// Kinds of units in store.FoodKey. Units that are counted keep their code.
const (
	unitG     = "g"
	unitML    = "ml"
	unitPiece = "piece"
)

// rich is how many calories 100 g of a food must have to be worth a mention
// if there is no amount: oil for frying is, parsley is not.
const rich = 100

// Values are calories and grams.
type Values struct{ Kcal, Protein, Fat, Carbs float64 }

func (v Values) times(n float64) Values {
	return Values{v.Kcal * n, v.Protein * n, v.Fat * n, v.Carbs * n}
}

func (v Values) plus(o Values) Values {
	return Values{v.Kcal + o.Kcal, v.Protein + o.Protein, v.Fat + o.Fat, v.Carbs + o.Carbs}
}

// Foods are the remembered answers of the AI.
type Foods map[store.FoodKey]store.Food

// Estimate is what a recipe holds, as far as it is known.
type Estimate struct {
	Total      Values // of one serving, or of everything
	PerServing bool
	Enough     bool // so much was counted that Total means something
	Unchecked  bool // some amounts are guessed or from the video
	Lines      []Line
	Skipped    []string // names of what is not counted but matters
	Unknown    []string // the same, but the AI was not asked yet
}

// Line is one ingredient that was counted, in the whole recipe.
type Line struct {
	store.Ingredient
	Grams float64
	Kcal  float64
	AI    bool // the AI gave the values or the weight
}

// Of estimates a recipe. lines reads the ones of its language.
func Of(r *store.Recipe, foods Foods, lines *ingredient.Language) Estimate {
	var e Estimate
	for _, sec := range r.Sections {
		for _, i := range sec.Ingredients {
			name := cmp.Or(i.Name, i.NameAfterAmount)
			m, ok := measureOf(i.Parts)
			if !ok {
				continue
			}
			f, answered := look(r.Language, name, m.unit, foods)
			switch {
			case !answered:
				e.Unknown = append(e.Unknown, name)
			case !f.Known:
				e.Skipped = append(e.Skipped, name)
			case m.count == 0:
				if f.Kcal >= rich {
					e.Skipped = append(e.Skipped, name)
				}
			default:
				grams := m.count * f.Grams
				if held := lines.Holds(i.Parts); held > 0 {
					grams = held // two weights on one page would look like a mistake
				}
				v := Values{f.Kcal, f.Protein, f.Fat, f.Carbs}.times(grams / 100)
				e.Total = e.Total.plus(v)
				e.Lines = append(e.Lines, Line{Ingredient: i, Grams: grams, Kcal: v.Kcal, AI: f.Model != ""})
				e.Unchecked = e.Unchecked || i.Source.Unchecked() && v.Kcal > 0
			}
		}
	}
	e.Enough = e.Total.Kcal > 0 && len(e.Lines) >= len(e.Skipped)+len(e.Unknown)
	if r.Servings != nil && *r.Servings > 0 {
		e.PerServing = true
		e.Total = e.Total.times(1 / float64(*r.Servings))
	}
	return e
}

// measure is an amount in one of the kinds of units. count is 0 if the recipe
// doesn't say how much.
type measure struct {
	unit  string
	count float64
}

// measureOf reads an amount. ok is false for what is too little to matter.
func measureOf(p ingredient.Parts) (m measure, ok bool) {
	if p.Unit == ingredient.ToTaste || p.Unit == "pinch" {
		return m, false
	}
	if p.Amount == nil || p.Unit == ingredient.Some {
		return measure{unit: unitG}, true
	}
	n := *p.Amount
	if p.AmountMax != nil {
		n = (n + *p.AmountMax) / 2
	}
	switch p.Unit {
	case "g":
		return measure{unitG, n}, true
	case "dag":
		return measure{unitG, n * 10}, true
	case "kg":
		return measure{unitG, n * 1000}, true
	case "ml":
		return measure{unitML, n}, true
	case "l":
		return measure{unitML, n * 1000}, true
	case "tsp":
		return measure{unitML, n * 5}, true
	case "tbsp":
		return measure{unitML, n * 15}, true
	case "cup_250":
		return measure{unitML, n * 250}, true
	case "":
		return measure{unitPiece, n}, true
	}
	return measure{p.Unit, n}, true
}

// look finds a food and the weight of one unit. The table comes before the
// AI. answered is false if only the AI could know it and was not asked yet.
func look(language, name, unit string, foods Foods) (f store.Food, answered bool) {
	key := store.FoodKey{Language: language, Name: Key(name), Unit: unit}
	if key.Name == "" {
		return f, true
	}
	f, answered = foods[key]
	words := lang.Get(language)
	if words == nil {
		return f, answered
	}
	row := find(words, key.Name, unit)
	if row == nil {
		return f, answered
	}
	v := row.values
	own := store.Food{FoodKey: key, Known: true, Kcal: v.Kcal, Protein: v.Protein, Fat: v.Fat, Carbs: v.Carbs, Grams: row.weight(words, unit)}
	if own.Grams > 0 {
		return own, true
	}
	// The table doesn't know how much such a unit weighs.
	own.Known, own.Grams, own.Model = f.Known, f.Grams, f.Model
	return own, answered
}

// Need is a food that the AI must be asked about.
type Need struct {
	store.FoodKey
	Spelled string // the name as the recipe has it: "sól" says more than "sol"
}

// Missing returns what the AI must be asked about these ingredients, each
// food once and in a fixed order.
func Missing(used []store.UsedIngredient, foods Foods) []Need {
	seen := map[store.FoodKey]bool{}
	var out []Need
	for _, u := range used {
		p := ingredient.Parts{Unit: u.Unit, Name: u.Name, NameAfterAmount: u.NameAfterAmount}
		if u.HasAmount {
			one := 1.0
			p.Amount = &one
		}
		m, ok := measureOf(p)
		if !ok {
			continue
		}
		name := cmp.Or(u.Name, u.NameAfterAmount)
		key := store.FoodKey{Language: u.Language, Name: Key(name), Unit: m.unit}
		if _, answered := look(u.Language, name, m.unit, foods); !answered && !seen[key] {
			seen[key] = true
			out = append(out, Need{FoodKey: key, Spelled: name})
		}
	}
	slices.SortFunc(out, func(a, b Need) int {
		return cmp.Or(cmp.Compare(a.Language, b.Language), cmp.Compare(a.Name, b.Name), cmp.Compare(a.Unit, b.Unit))
	})
	return out
}

// Questions are what to ask the AI about these foods. The ID is the place in
// the list, beginning with 1.
func Questions(needs []Need) []ai.FoodQuestion {
	out := make([]ai.FoodQuestion, len(needs))
	for i, n := range needs {
		out[i] = ai.FoodQuestion{ID: i + 1, Name: n.Spelled, Unit: n.Unit}
	}
	return out
}

// Read checks the AI's answers to Questions. Every food is in the result, so
// that none is asked about again and again: what has no usable answer is
// there as not known.
func Read(needs []Need, answers []ai.FoodAnswer, model string) []store.Food {
	out := make([]store.Food, len(needs))
	for i, n := range needs {
		out[i] = store.Food{FoodKey: n.FoodKey, Model: model}
	}
	for _, a := range answers {
		if a.ID < 1 || a.ID > len(needs) || out[a.ID-1].Known || a.Kcal == nil || a.Protein == nil || a.Fat == nil || a.Carbs == nil {
			continue
		}
		f := out[a.ID-1]
		f.Kcal, f.Protein, f.Fat, f.Carbs, f.Grams = *a.Kcal, *a.Protein, *a.Fat, *a.Carbs, 1
		if f.Unit != unitG {
			if a.Grams == nil {
				continue
			}
			f.Grams = *a.Grams
		}
		if possible(Values{f.Kcal, f.Protein, f.Fat, f.Carbs}, number(a.Alcohol), number(a.Polyols)) && weighs(f.Unit, f.Grams) {
			f.Known = true
			out[a.ID-1] = f
		}
	}
	return out
}

func number(n *float64) float64 {
	if n == nil {
		return 0
	}
	return *n
}

// possible reports whether 100 g of a food can hold this. alcohol and polyols
// are grams that have other calories than sugar.
func possible(v Values, alcohol, polyols float64) bool {
	for _, n := range []float64{v.Kcal, v.Protein, v.Fat, v.Carbs, alcohol, polyols} {
		if math.IsNaN(n) || n < 0 {
			return false
		}
	}
	// Pure fat has 902 in some tables, and rounded parts can exceed 100 g.
	if v.Kcal > 905 || v.Protein+v.Fat+v.Carbs+alcohol > 103 || polyols > v.Carbs {
		return false
	}
	most := 4*v.Protein + 9*v.Fat + 4*v.Carbs + 7*alcohol
	// Fibre is among the carbohydrates and has few calories, and polyols can
	// have none.
	return v.Kcal <= most*1.15+25 && v.Kcal >= (most-4*polyols)*0.5-25
}

// weighs reports whether one unit of a food can have this weight.
func weighs(unit string, grams float64) bool {
	switch unit {
	case unitG:
		return true
	case unitML:
		return grams >= 0.03 && grams <= 1.6
	}
	return grams >= 0.01 && grams <= 5000
}
