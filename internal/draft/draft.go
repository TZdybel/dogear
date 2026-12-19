// Package draft turns an answer of the AI into a recipe draft. The answer is
// checked against the text it was read from, units are converted by our own
// tables, and everything that can't be trusted is marked as guessed.
package draft

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/TZdybel/dogear/internal/ai"
	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/store"
	"github.com/TZdybel/dogear/internal/textfold"
)

// Language of every draft (PRD 5.3).
const Language = "pl"

// Limits for an answer that went wrong. No real recipe comes near them.
const (
	maxSections    = 20
	maxIngredients = 150
	maxSteps       = 100
	maxWhere       = 4
)

// Words is the part of the translations this package needs, in Language.
type Words interface {
	T(id string, kv ...any) string
	Plural(id string, count any, kv ...any) string
}

// Build makes a draft. source is the text the AI was given. ok is false if
// the AI found no recipe in it, or only its name.
func Build(a *ai.Answer, source string, words Words) (d *store.Draft, ok bool) {
	d = &store.Draft{Recipe: store.Recipe{
		Title: line(a.Title, 200), Language: Language, Calories: line(a.AuthorCalories, 200),
		Servings: whole(a.Servings, 99), PrepMinutes: whole(a.PrepMinutes, 9999), CookMinutes: whole(a.CookMinutes, 9999),
	}}
	r := &d.Recipe
	if !a.HasRecipe {
		return d, false
	}
	for _, c := range store.Categories {
		if slices.Contains(a.Categories, c) {
			r.Categories = append(r.Categories, c)
		}
	}

	text := readable(source)
	missing := map[string]bool{}
	where := map[string][]string{}
	add := func(code, about string) {
		if about = line(about, 60); about != "" && len(where[code]) < maxWhere && !slices.Contains(where[code], about) {
			where[code] = append(where[code], about)
		}
	}
	count := 0
	for _, sec := range a.Sections[:min(len(a.Sections), maxSections)] {
		out := store.Section{Name: line(sec.Name, 100)}
		for _, raw := range sec.Ingredients {
			ing, known := ingredientFrom(raw, text, words)
			if !known || count == maxIngredients {
				continue
			}
			count++
			// What can be left out may lack an amount. It is still marked.
			if ing.Source == store.Guessed && !raw.Optional {
				missing["amounts"] = true
				add("amounts", cmp.Or(ing.Name, ing.NameAfterAmount))
			}
			out.Ingredients = append(out.Ingredients, ing)
		}
		if len(out.Ingredients) > 0 {
			r.Sections = append(r.Sections, out)
		}
	}
	if len(r.Sections) == 1 && count > 0 && len(a.Sections) == 1 {
		r.Sections[0].Name = "" // one group needs no name
	}

	stated := false
	for _, st := range a.Steps[:min(len(a.Steps), maxSteps)] {
		if text := celsius(block(st.Text, 3000)); text != "" {
			guessed := st.Source != ai.FromText
			stated = stated || !guessed
			r.Steps = append(r.Steps, store.Step{Text: text, Guessed: guessed})
		}
	}
	if !stated {
		r.Steps = nil // a method that is only made up is worse than none
		missing["steps"] = true
	}
	if count == 0 {
		missing["ingredients"] = true
	}
	for _, gap := range a.Missing {
		// Amounts are judged by our own check alone.
		if gap.What != "amounts" && slices.Contains(ai.Missing, gap.What) {
			missing[gap.What] = true
			add(gap.What, gap.Where)
		}
	}
	for _, m := range ai.Missing {
		if missing[m] {
			d.Missing = append(d.Missing, m)
		}
	}
	if len(where) > 0 {
		d.Where = where
	}
	return d, count > 0 || stated
}

// Complete reports whether the text told the whole recipe. Posts for which
// it did not wait until the app can read their video (Milestone 4).
func Complete(d *store.Draft) bool { return len(d.Missing) == 0 }

// Polish reports whether the steps are in Polish. The AI sometimes forgets to
// translate them. Short texts can't be judged and pass.
func Polish(d *store.Draft) bool {
	all, own := 0, 0
	for _, st := range d.Recipe.Steps {
		for _, r := range strings.ToLower(st.Text) {
			all++
			// Not "ó", which other languages have too.
			if strings.ContainsRune("ąćęłńśźż", r) {
				own++
			}
		}
	}
	// In Polish, about six of a hundred characters are such letters.
	return all < 120 || own*100 >= all
}

// ingredientFrom checks and converts one ingredient. ok is false if it has
// no name.
func ingredientFrom(raw ai.Ingredient, source string, words Words) (out store.Ingredient, ok bool) {
	p := ingredient.Parts{
		Name: line(raw.Name, 200), NameAfterAmount: line(raw.NameAfterAmount, 200), Remark: line(raw.Remark, 200),
		Original: line(raw.Original, 300), Amount: amount(raw.Amount), AmountMax: amount(raw.AmountMax),
	}
	// "5 plasterków" + "plasterków sera": the unit is already there.
	if first, rest, more := strings.Cut(p.NameAfterAmount, " "); more && raw.Unit != ai.Piece && unitOf(strings.ToLower(first)) == raw.Unit {
		p.NameAfterAmount = rest
	}
	// Both are forms of one Polish word. If they don't even begin alike, the
	// second was left in the source's language.
	if p.Name != "" && !related(p.Name, p.NameAfterAmount) {
		p.NameAfterAmount = ""
	}
	if p.Name == "" && p.NameAfterAmount == "" {
		return out, false
	}
	// "1 łyżeczka soli (czubata łyżeczka)": once is enough.
	if words := strings.Fields(p.Remark); len(words) > 1 && raw.Unit != ai.Piece && !strings.ContainsFunc(p.Remark, unicode.IsDigit) {
		words = slices.DeleteFunc(words, func(w string) bool { return unitOf(strings.ToLower(w)) == raw.Unit })
		p.Remark = strings.Join(words, " ")
	}
	if repeats(p.Name+" "+p.NameAfterAmount, p.Remark) {
		p.Remark = ""
	}
	if word := words.T("optional"); raw.Optional && !strings.Contains(strings.ToLower(p.Remark), word) {
		p.Remark = strings.TrimPrefix(p.Remark+", "+word, ", ")
	}
	if p.Original == "" {
		p.Original = p.Name + p.NameAfterAmount
	}
	if p.Amount == nil || p.AmountMax != nil && *p.AmountMax <= *p.Amount {
		p.AmountMax = nil
	}
	unit := raw.Unit
	if !slices.Contains(ai.Units, unit) {
		unit = ai.Piece
	}

	if unit == ingredient.ToTaste || unit == ingredient.Some {
		// No number, so nothing to check and nothing guessed.
		p.Amount, p.AmountMax, p.Unit = nil, nil, unit
		if unit == ingredient.ToTaste && p.Name != "" {
			p.NameAfterAmount = "" // "sól do smaku", not "soli"
		}
		return store.Ingredient{Parts: p, Source: store.Stated}, true
	}
	out.Source = store.Guessed
	if p.Amount == nil && raw.AmountSource == ai.FromText && !metric(unit) && unitIn(readable(p.Original)) == unit {
		one := 1.0 // "a pinch of salt"
		p.Amount = &one
	}
	if p.Amount == nil {
		if p.Name != "" {
			p.NameAfterAmount = ""
		}
		// "The whole starter from above" has no number, but nothing is missing.
		if quote := readable(p.Original); raw.AmountSource == ai.FromText && strings.Contains(source, quote) {
			out.Source = store.Stated
		}
		out.Parts = p
		return out, true
	}
	if raw.AmountSource == ai.FromText {
		if found, there := check(p, unit, source); there {
			unit, out.Source = found, store.Stated
		}
	}
	if out.Source == store.Guessed && unit == ai.CupUS {
		unit = "cup_250" // a guess needs no American measure
	}
	if !convert(&p, unit, raw.CupGrams, words) {
		out.Source = store.Guessed
	}
	if p.Unit == "" && *p.Amount == 1 && p.AmountMax == nil && p.Name != "" {
		p.NameAfterAmount = p.Name // "1 szalotka": after one, always the basic form
	}
	out.Parts = p
	return out, true
}

// related reports whether two words or phrases share the beginning of a
// word. Polish changes the endings, and sometimes all but two letters.
func related(a, b string) bool {
	for _, x := range strings.Fields(textfold.Fold(a)) {
		for _, y := range strings.Fields(textfold.Fold(b)) {
			if len(x) > 1 && len(y) > 1 && x[:2] == y[:2] {
				return true
			}
		}
	}
	return false
}

// repeats reports whether a remark says nothing new, as in "zimnego masła
// (zimne)". Endings don't matter.
func repeats(name, remark string) bool {
	have := strings.Fields(textfold.Fold(name))
	for _, word := range strings.Fields(textfold.Fold(remark)) {
		if !slices.ContainsFunc(have, func(h string) bool { return strings.HasPrefix(h, word[:min(len(word), 5)]) }) {
			return false
		}
	}
	return true
}

func amount(n *float64) *float64 {
	if n == nil || math.IsNaN(*n) || *n <= 0 || *n > 100_000 {
		return nil
	}
	v := *n
	return &v
}

func whole(n *float64, limit int) *int {
	if n == nil || math.IsNaN(*n) || *n < 1 || *n > float64(limit) {
		return nil
	}
	v := int(math.Round(*n))
	return &v
}

// line makes one line of plain text, without control and invisible
// characters.
func line(s string, limit int) string {
	return block(strings.Join(strings.Fields(s), " "), limit)
}

// block is like line but keeps line breaks.
func block(s string, limit int) string {
	s = strings.Map(func(r rune) rune {
		if r != '\n' && (unicode.IsControl(r) || unicode.Is(unicode.Cf, r)) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > limit {
		s = strings.TrimSpace(string(r[:limit]))
	}
	return s
}
