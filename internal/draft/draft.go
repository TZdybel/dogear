// Package draft turns an answer of the AI into a recipe draft. The answer is
// checked against the text it was read from, units are converted by our own
// tables, and everything that can't be trusted is marked as guessed.
package draft

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/TZdybel/dogear/internal/ai"
	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/lang"
	"github.com/TZdybel/dogear/internal/nutrition"
	"github.com/TZdybel/dogear/internal/store"
	"github.com/TZdybel/dogear/internal/textfold"
)

// Language of every draft, whatever the interface language.
const Language = "pl"

// Limits for an answer that went wrong. No real recipe comes near them.
const (
	maxSections    = 20
	maxIngredients = 150
	maxSteps       = 100
	maxWhere       = 4
)

// Build makes a draft from what the AI read in a text. source is that text.
// ok is false if the AI found no recipe in it, or only its name. words are
// those of Language.
func Build(a *ai.Answer, source string, words *lang.Pack) (d *store.Draft, ok bool) {
	b := newBuilder(source, words)
	d = &store.Draft{Recipe: b.basics(a)}
	if !a.HasRecipe {
		return d, false
	}
	return b.finish(d, b.read(a), b.steps(a), a.Missing)
}

// basics is everything of an answer but the ingredients and steps.
// Servings and times can't be marked as guessed, so they must be in the text.
func (b builder) basics(a *ai.Answer) store.Recipe {
	r := store.Recipe{Title: line(a.Title, 200), Language: Language, Calories: line(a.AuthorCalories, 200), Servings: whole(a.Servings, 99)}
	if n := r.Servings; n != nil && !b.names(*n) {
		r.Servings = nil
	}
	told := minutesIn(b.source)
	if n := whole(a.PrepMinutes, 9999); n != nil && told[*n] {
		r.PrepMinutes = n
	}
	if n := whole(a.CookMinutes, 9999); n != nil && told[*n] {
		r.CookMinutes = n
	}
	if a.HasRecipe {
		for _, c := range store.Categories {
			if slices.Contains(a.Categories, c) {
				r.Categories = append(r.Categories, c)
			}
		}
	}
	return r
}

// names reports whether the text has a number, in digits or as a word.
func (b builder) names(n int) bool {
	if slices.Contains(anyNumber.FindAllString(b.source, -1), strconv.Itoa(n)) {
		return true
	}
	for word := range strings.FieldsFuncSeq(b.source, func(r rune) bool { return !unicode.IsLetter(r) }) {
		if v, ok := value(word); ok && v == float64(n) {
			return true
		}
	}
	return false
}

type builder struct {
	source  string // in readable form
	words   *lang.Pack
	lines   *ingredient.Language // of words
	watched bool                 // the AI saw the video
}

func newBuilder(source string, words *lang.Pack) builder {
	return builder{source: readable(source), words: words, lines: ingredient.New(words)}
}

// item is an ingredient on its way into a draft.
type item struct {
	store.Ingredient
	optional bool
	sameAs   int64 // the ID in an earlier draft, or 0
}

type section struct {
	name  string
	items []item
}

// read checks the ingredients of an answer.
func (b builder) read(a *ai.Answer) []section {
	var out []section
	count := 0
	for _, sec := range a.Sections[:min(len(a.Sections), maxSections)] {
		s := section{name: line(sec.Name, 100)}
		for _, raw := range sec.Ingredients {
			ing, known := b.ingredient(raw)
			if !known || count == maxIngredients {
				continue
			}
			count++
			i := item{Ingredient: ing, optional: raw.Optional}
			if raw.SameAs != nil {
				i.sameAs = *raw.SameAs
			}
			s.items = append(s.items, i)
		}
		if len(s.items) > 0 {
			out = append(out, s)
		}
	}
	if len(out) == 1 && len(a.Sections) == 1 {
		out[0].name = "" // one group needs no name
	}
	return out
}

// steps checks the steps of an answer. They are nil if the AI only made them
// up: that is worse than none.
func (b builder) steps(a *ai.Answer) []store.Step {
	var out []store.Step
	stated := false
	for _, st := range a.Steps[:min(len(a.Steps), maxSteps)] {
		text := celsius(block(st.Text, 3000))
		if text == "" {
			continue
		}
		step := store.Step{Text: text, Guessed: st.Source != ai.FromText && (!b.watched || st.Source != ai.FromVideo)}
		stated = stated || !step.Guessed
		// Temperatures and times are often only spoken, and the AI can
		// mishear them. Those that the text has as well are safe.
		step.FromVideo = b.watched && !step.Guessed && !b.numbersInSource(block(st.Text, 3000))
		out = append(out, step)
	}
	if !stated {
		return nil
	}
	return out
}

// finish puts the parts together and finds out what is missing.
func (b builder) finish(d *store.Draft, sections []section, steps []store.Step, gaps []ai.Gap) (*store.Draft, bool) {
	r := &d.Recipe
	r.Sections, r.Steps, d.Missing, d.Where = nil, steps, nil, nil
	missing := map[string]bool{}
	where := map[string][]string{}
	add := func(code, about string) {
		if about = line(about, 60); about != "" && len(where[code]) < maxWhere && !slices.Contains(where[code], about) {
			where[code] = append(where[code], about)
		}
	}
	for _, sec := range sections {
		out := store.Section{Name: sec.name}
		for _, i := range sec.items {
			// What can be left out may lack an amount. It is still marked.
			if i.Source == store.Guessed && !i.optional {
				missing["amounts"] = true
				add("amounts", cmp.Or(i.Name, i.NameAfterAmount))
			}
			out.Ingredients = append(out.Ingredients, i.Ingredient)
		}
		if len(out.Ingredients) > 0 {
			r.Sections = append(r.Sections, out)
		}
	}
	if len(steps) == 0 {
		missing["steps"] = true
	}
	if len(r.Sections) == 0 {
		missing["ingredients"] = true
	}
	for _, gap := range gaps {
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
	return d, len(r.Sections) > 0 || len(steps) > 0
}

// Complete reports whether the text told the whole recipe. If it did not,
// the video of a post is watched as well.
func Complete(d *store.Draft) bool { return len(d.Missing) == 0 }

// Useful reports whether a draft holds a part of a recipe, and not only a
// title.
func Useful(d *store.Draft) bool {
	return d != nil && (len(d.Recipe.Sections) > 0 || len(d.Recipe.Steps) > 0)
}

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

// ingredient checks and converts one ingredient. ok is false if it has no
// name.
func (b builder) ingredient(raw ai.Ingredient) (out store.Ingredient, ok bool) {
	source, words := b.source, b.words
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
	if word := words.Optional; raw.Optional && !strings.Contains(strings.ToLower(p.Remark), word) {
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
		if p.Remark == "do smaku" {
			p.Remark = "" // "sól do smaku" says it already
		}
		if unit == ingredient.ToTaste && p.Name != "" {
			p.NameAfterAmount = "" // "sól do smaku", not "soli"
		}
		return store.Ingredient{Parts: p, Source: store.Stated}, true
	}
	out.Source = store.Guessed
	heard := b.watched && raw.AmountSource == ai.FromVideo
	quote := line(raw.Quote, 200)
	if p.Amount == nil && heard && !metric(unit) && unitIn(readable(quote)) == unit {
		one := 1.0 // "a pinch of salt"
		p.Amount = &one
	}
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
	// proven returns the unit that the source has with an amount.
	proven := func(p ingredient.Parts, unit string) (found string, from store.AmountSource) {
		if raw.AmountSource == ai.FromText {
			if found, there := check(p, unit, source); there {
				return found, store.Stated
			}
		}
		if heard {
			if found, there := spoken(p, unit, quote); there {
				return found, store.FromVideo
			}
		}
		return unit, store.Guessed
	}
	unit, out.Source = proven(p, unit)
	if out.Source == store.Guessed && unit == ai.CupUS {
		unit = "cup_250" // a guess needs no American measure
	}

	// The AI puts a second measure into the remark. It leaves, if it is the
	// same amount once more. Only a cup stays, next to a weight or a volume.
	said := ingredient.Parts{Amount: p.Amount, AmountMax: p.AmountMax, Unit: unit}
	stated := out.Source != store.Guessed
	var cup, better *ingredient.Parts
	if unit == ai.CupUS {
		cup = &said
	}
	if parts := b.lines.Remark(p.Remark); ingredient.Measured(unit) {
		quoted := p.Original
		if heard {
			quoted = quote
		}
		density, liquid := nutrition.GramsPerML(b.words, unit, p.Name)
		var rest []string
		for _, part := range parts {
			m := part.Measure
			switch {
			case m != nil && cup == nil && ingredient.Cup(m.Unit) && !ingredient.Cup(unit) && !ingredient.Spoon(unit):
				cup = cupOf(*m, quoted)
				continue
			case m == nil || !ingredient.Same(said, *m, density):
				rest = append(rest, part.Text)
				continue
			}
			// "2 szklanki (260 g) mąki", "1 lb (500 g)": what the author gives
			// in grams is better than what we calculate. Millilitres are so
			// only for liquids and foods that we don't know.
			weight := ingredient.Weight(m.Unit)
			if ingredient.Metric(unit) || ingredient.Spoon(unit) || !ingredient.Metric(m.Unit) {
				continue
			}
			if !weight && !liquid && density > 0 {
				// "1 szklanka (200 ml) cukru" is a smaller glass than ours.
				ours := *said.Amount * ingredient.Size(unit)
				if !ingredient.Weight(unit) && math.Abs(*m.Amount*ingredient.Size(m.Unit)-ours) > ours/20 {
					rest = append(rest, part.Text)
				}
				continue
			}
			m.Original = p.Original
			if better != nil && (weight == liquid || ingredient.Weight(better.Unit) != liquid) {
				continue // the one before is as good
			}
			if found, from := proven(*m, m.Unit); found == m.Unit && from != store.Guessed {
				better, out.Source = m, from
			}
		}
		if len(rest) < len(parts) {
			if p.Remark = strings.Join(rest, ", "); repeats(p.Name+" "+p.NameAfterAmount, p.Remark) {
				p.Remark = ""
			}
		}
	}
	if better != nil {
		if ingredient.Cup(unit) && stated {
			cup = &said
		}
		p.Amount, p.AmountMax, unit = better.Amount, better.AmountMax, better.Unit
	}
	if out.Source == store.FromVideo {
		out.Quote = quote
	}
	if !convert(&p, unit, raw.CupGrams, words) {
		out.Source, out.Quote = store.Guessed, ""
	}
	if cup != nil {
		p.Remark = strings.TrimPrefix(p.Remark+", "+b.lines.Measure(*cup), ", ")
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
