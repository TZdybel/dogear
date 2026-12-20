package server

import (
	"net/url"
	"slices"
	"strconv"

	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/store"
)

// maxServings is the most servings a recipe can be scaled to, unless it
// states more itself.
const maxServings = 99

// timesOptions are what a recipe that doesn't state its servings can be
// multiplied by, with their labels.
var timesOptions = []timesOption{{0.5, "½"}, {1, "1"}, {2, "2"}, {3, "3"}}

type timesOption struct {
	value float64
	label string
}

// scale is how much of a recipe is shown. Nothing of it is stored: the
// address keeps it, as ?servings=6, or ?times=2 when the recipe doesn't
// state its servings.
type scale struct {
	stated   int     // servings in the recipe; 0 if it doesn't state them
	servings int     // shown, when stated
	times    float64 // when not stated
}

func readScale(q url.Values, stated *int) scale {
	if stated != nil && *stated > 0 {
		s := scale{stated: *stated, servings: *stated}
		if n, err := strconv.Atoi(q.Get("servings")); err == nil && n >= 1 && n <= max(maxServings, *stated) {
			s.servings = n
		}
		return s
	}
	s := scale{times: 1}
	if t, err := strconv.ParseFloat(q.Get("times"), 64); err == nil && slices.ContainsFunc(timesOptions, func(o timesOption) bool { return o.value == t }) {
		s.times = t
	}
	return s
}

// factor is what amounts are multiplied by.
func (s scale) factor() float64 {
	if s.stated > 0 {
		return float64(s.servings) / float64(s.stated)
	}
	return s.times
}

// servingsView is the control that scales a recipe: − 4 porcje + when the
// recipe states its servings, else ×½ ×1 ×2 ×3.
type servingsView struct {
	Stated     int
	Label      string // the servings shown, such as "4 porcje"
	Less, More string // addresses; "" at the limit
	Times      []timesView
	Address    string // of what is shown
	StepsNote  string // when scaled: the steps still have the old amounts
	Scalable   bool   // some ingredient has an amount
}

type timesView struct {
	Label, Address string
	On             bool
}

func (s *server) servingsView(id int64, sc scale, sections []store.Section) servingsView {
	t := s.Translator
	address := recipeAddress(id)
	v := servingsView{Stated: sc.stated, Address: address}
	for _, sec := range sections {
		for _, i := range sec.Ingredients {
			if i.Amount != nil && i.Unit != ingredient.ToTaste && i.Unit != ingredient.Some {
				v.Scalable = true
			}
		}
	}
	if sc.stated > 0 {
		to := func(n int) string {
			if n == sc.stated {
				return address
			}
			return address + "?servings=" + strconv.Itoa(n)
		}
		v.Label = t.Plural("servings_count", sc.servings)
		if sc.servings > 1 {
			v.Less = to(sc.servings - 1)
		}
		if sc.servings < max(maxServings, sc.stated) {
			v.More = to(sc.servings + 1)
		}
		if sc.servings != sc.stated {
			v.Address = to(sc.servings)
			v.StepsNote = t.Plural("steps_not_scaled", sc.stated)
		}
		return v
	}
	for _, o := range timesOptions {
		a := address
		if o.value != 1 {
			a += "?times=" + strconv.FormatFloat(o.value, 'f', -1, 64)
		}
		v.Times = append(v.Times, timesView{Label: o.label, Address: a, On: o.value == sc.times})
		if o.value == sc.times {
			v.Address = a
		}
	}
	if sc.times != 1 {
		v.StepsNote = t.T("steps_not_scaled_times")
	}
	return v
}

// formLookup finds the remembered forms of names in one language.
func formLookup(forms map[store.NameFormKey]store.NameForm, lang string) ingredient.FormLookup {
	return func(phrase, after string) (ingredient.Forms, bool) {
		f, ok := forms[store.NameFormKey{Language: lang, Phrase: phrase, After: after}]
		return f.Forms, ok && f.Known
	}
}
