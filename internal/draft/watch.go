package draft

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/TZdybel/dogear/internal/ai"
	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/lang"
	"github.com/TZdybel/dogear/internal/store"
	"github.com/TZdybel/dogear/internal/textfold"
)

// Watched makes a draft from what the AI says after it watched the video.
// text is the draft made from the written source alone, or nil. Our code can
// check a text but not a video, so amounts found in the text always win.
func Watched(text *store.Draft, a *ai.Answer, source string, words *lang.Pack) (*store.Draft, bool) {
	b := builder{source: readable(source), words: words, watched: true}
	if text == nil {
		text = &store.Draft{}
	}
	seen := b.basics(a)
	var sections []section
	var steps []store.Step
	// An ingredient that nobody names can't be missing after the video: what
	// the AI only suspects is in the list as a guess.
	gaps := slices.DeleteFunc(slices.Clone(a.Missing), func(g ai.Gap) bool { return g.What == "ingredients" })
	if a.HasRecipe {
		sections, steps = b.read(a), b.steps(a)
	}

	old := text.Recipe
	d := &store.Draft{Recipe: seen}
	r := &d.Recipe
	if len(old.Sections) > 0 {
		sections = b.merge(old.Sections, sections)
		r.Title = first(old.Title, r.Title)
		if len(old.Categories) > 0 {
			r.Categories = old.Categories
		}
	}
	r.Title = first(r.Title, old.Title)
	r.Calories = first(old.Calories, r.Calories)
	// The form can't mark these as unchecked, so only the text may fill them.
	r.Servings, r.PrepMinutes, r.CookMinutes = old.Servings, old.PrepMinutes, old.CookMinutes
	// Written steps that tell everything need nothing from the video.
	told := !slices.ContainsFunc(text.Missing, func(m string) bool { return m == "steps" || m == "temperature" || m == "time" })
	if len(old.Steps) > 0 && (told || len(steps) == 0) {
		steps = old.Steps
		if !told {
			gaps = gapsOf(text)
		} else {
			gaps = nil
		}
	}
	gaps = slices.DeleteFunc(slices.Clone(gaps), func(g ai.Gap) bool { return closed(g, steps) })
	return b.finish(d, sections, steps, gaps)
}

// closed reports whether a step fills a gap after all. The AI tends to name
// what the text lacks, also if the video told it.
func closed(g ai.Gap, steps []store.Step) bool {
	if g.What != "time" && g.What != "temperature" {
		return false
	}
	about := stems(g.Where)
	for _, st := range steps {
		text := readable(st.Text)
		tells := g.What == "time" && timeInWords.MatchString(text)
		for m := range measures(text) {
			tells = tells || (m.kind == "degrees") == (g.What == "temperature") && m.kind != ""
		}
		if tells && !st.Guessed && (len(about) == 0 || slices.ContainsFunc(stems(st.Text), func(s string) bool { return slices.Contains(about, s) })) {
			return true
		}
	}
	return false
}

// stems returns the beginnings of the longer words: "pieczenie" and "piecz"
// have the same.
func stems(s string) []string {
	var out []string
	for word := range strings.FieldsFuncSeq(textfold.Fold(s), func(r rune) bool { return !unicode.IsLetter(r) }) {
		if len(word) >= 4 {
			out = append(out, word[:min(len(word), 5)])
		}
	}
	return out
}

// gapsOf returns what an earlier draft lacks, as the AI would say it.
func gapsOf(d *store.Draft) []ai.Gap {
	var out []ai.Gap
	for _, m := range d.Missing {
		if m == "ingredients" || m == "steps" {
			continue // finish sees that itself
		}
		out = append(out, ai.Gap{What: m})
		for _, where := range d.Where[m] {
			out = append(out, ai.Gap{What: m, Where: where})
		}
	}
	return out
}

// merge fills the gaps of what was read with what was seen. The order and
// the sections of the text stay.
func (b builder) merge(read []store.Section, seen []section) []section {
	var all []*item
	for s := range seen {
		for i := range seen[s].items {
			all = append(all, &seen[s].items[i])
		}
	}
	done := map[*item]bool{}
	// find returns what was seen of an ingredient that was read. That can be
	// more than one: butter for the dough, and butter for the cream.
	find := func(i store.Ingredient) (out []*item) {
		for _, v := range all {
			if !done[v] && i.ID != 0 && v.sameAs == i.ID && related(nameOf(v.Ingredient), nameOf(i)) {
				out = append(out, v)
			}
		}
		if len(out) == 0 { // the AI forgot to say that it is the same
			at := slices.IndexFunc(all, func(v *item) bool { return !done[v] && sameName(v.Ingredient, i) })
			if at >= 0 {
				out = all[at : at+1]
			}
		}
		for _, v := range out {
			done[v] = true
		}
		return out
	}

	var out []section
	for _, sec := range read {
		s := section{name: sec.Name}
		for _, i := range sec.Ingredients {
			old := item{Ingredient: i, optional: strings.Contains(strings.ToLower(i.Remark), b.words.Optional)}
			added := false
			for _, v := range find(i) {
				// An amount in the text is final, and "do smaku" is better
				// than a number from nowhere.
				if !b.open(i) || i.Source != store.Guessed && v.Source == store.Guessed {
					continue
				}
				better := *v
				better.optional = better.optional || old.optional
				better.Remark, better.Original = first(better.Remark, i.Remark), i.Original
				s.items, added = append(s.items, better), true
			}
			if !added {
				s.items = append(s.items, old)
			}
		}
		out = append(out, s)
	}

	// What only the video has goes into the section it belongs to.
	for s := range seen {
		var more []item
		for i := range seen[s].items {
			v := &seen[s].items[i]
			// Once more the same, with a guess or without any amount, tells
			// nothing new.
			if done[v] || slices.ContainsFunc(read, func(r store.Section) bool {
				return slices.ContainsFunc(r.Ingredients, func(i store.Ingredient) bool {
					return v.Source == store.Guessed && covers(i, v.Ingredient) || v.Amount == nil && (covers(i, v.Ingredient) || covers(v.Ingredient, i))
				})
			}) {
				continue
			}
			more = append(more, *v)
		}
		if len(more) == 0 {
			continue
		}
		at := slices.IndexFunc(out, func(o section) bool { return beginning(o.name) == beginning(seen[s].name) })
		if at < 0 && (seen[s].name == "" || len(out) == 1 && out[0].name == "") {
			at = len(out) - 1
		}
		if at < 0 {
			out = append(out, section{name: seen[s].name, items: more})
		} else {
			out[at].items = append(out[at].items, more...)
		}
	}
	return out
}

// open reports whether the text leaves the amount of an ingredient open.
// "Sól" does, "sól do smaku" doesn't.
func (b builder) open(i store.Ingredient) bool {
	if i.Source == store.Guessed {
		return true
	}
	if i.Unit != ingredient.ToTaste && i.Unit != ingredient.Some {
		return false
	}
	said := readable(i.Original)
	return !strings.Contains(said, "do smaku") && !strings.Contains(said, "to taste")
}

// beginning is enough of a section's name to see that "Burger" and "Burgery"
// are the same.
func beginning(name string) string {
	name = textfold.Fold(name)
	return name[:min(len(name), 5)]
}

// sameName also sees that "ciemny sos sojowy" is "sos sojowy ciemny".
func sameName(a, b store.Ingredient) bool { return covers(a, b) && covers(b, a) }

// covers reports whether the name of a has all words of the name of b: "mąka
// pszenna" covers "mąka".
func covers(a, b store.Ingredient) bool {
	have := strings.Fields(textfold.Fold(nameOf(a)))
	for _, word := range strings.Fields(textfold.Fold(nameOf(b))) {
		if !slices.Contains(have, word) {
			return false
		}
	}
	return true
}

func nameOf(i store.Ingredient) string { return first(i.Name, i.NameAfterAmount) }

// ---- Words of the video ----

// spoken looks for an amount in the words the AI says it heard or saw. It is
// the same check as for a text, but speech also has "a tablespoon" and
// "two hundred". It proves little: the AI can make up the words as well.
func spoken(p ingredient.Parts, unit, quote string) (string, bool) {
	said := inDigits(readable(quote))
	if said == "" {
		return "", false
	}
	if *p.Amount == 1 && p.AmountMax == nil && justOne.MatchString(said) {
		said = justOne.ReplaceAllString(said, "${1}1 ")
	}
	p.Original = said
	return check(p, unit, said)
}

// justOne is "a" or "an" before something that can be counted. "A few", "a
// little" and "a bit" are not amounts. Go has no look-ahead, so those words
// are taken out before.
var (
	justOne = regexp.MustCompile(`(^| )(?:an?|ein|eine|einen) `)
	vague   = regexp.MustCompile(`(^| )an? (?:few|little|bit|couple|lot|splash|touch|drizzle|dash|good|nice)( |$)`)
)

// values are numbers in speech, in the languages our readers of units know.
var values = map[string]float64{
	"dwóch": 2, "dwoma": 2, "trzech": 3, "czterech": 4, "pięciu": 5, "sześciu": 6, "siedem": 7, "siedmiu": 7, "ośmiu": 8, "dziewięć": 9, "dziesięciu": 10,
	"jedenaście": 11, "dwanaście": 12, "piętnaście": 15, "piętnastu": 15, "osiemnaście": 18, "dwadzieścia": 20, "dwudziestu": 20, "trzydzieści": 30, "trzydziestu": 30,
	"czterdzieści": 40, "pięćdziesiąt": 50, "sześćdziesiąt": 60, "siedemdziesiąt": 70, "osiemdziesiąt": 80, "dziewięćdziesiąt": 90,
	"sto": 100, "stu": 100, "dwieście": 200, "dwustu": 200, "trzysta": 300, "trzystu": 300, "czterysta": 400, "pięćset": 500, "sześćset": 600, "siedemset": 700, "osiemset": 800, "dziewięćset": 900,
	"seven": 7, "nine": 9, "eleven": 11, "twelve": 12, "fifteen": 15, "eighteen": 18, "twenty": 20, "thirty": 30, "forty": 40, "fifty": 50, "sixty": 60, "seventy": 70, "eighty": 80, "ninety": 90,
	"sieben": 7, "acht": 8, "neun": 9, "zehn": 10, "zwölf": 12, "fünfzehn": 15, "zwanzig": 20, "dreißig": 30, "vierzig": 40, "fünfzig": 50,
	"hundert": 100, "zweihundert": 200, "dreihundert": 300, "vierhundert": 400, "fünfhundert": 500,
}

func value(word string) (float64, bool) {
	if n, ok := values[word]; ok {
		return n, true
	}
	n, ok := numberWords[word]
	return n, ok
}

// inDigits writes the numbers of a readable text in digits: "two hundred and
// fifty grams" becomes "250 grams". "Dwie, trzy łyżki" stays two numbers.
func inDigits(s string) string {
	s = vague.ReplaceAllString(s, " ")
	words := strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || r == ',' && !strings.ContainsFunc(s, unicode.IsDigit) })
	var out []string
	for i := 0; i < len(words); i++ {
		word := strings.Trim(words[i], ".;:!?\"„”")
		n, ok := value(word)
		if !ok {
			// "pięćdziesiąt-pięć", "twenty-five"
			if tens, units, two := strings.Cut(word, "-"); two {
				a, okA := value(tens)
				b, okB := value(units)
				if okA && okB && a >= 20 && b < 10 {
					out = append(out, strconv.FormatFloat(a+b, 'f', -1, 64))
					continue
				}
			}
			out = append(out, words[i])
			continue
		}
		if i+1 < len(words) && words[i+1] == "hundred" && n < 10 {
			n, i = n*100, i+1
		}
		for step := lowest(n); step >= 10 && i+1 < len(words); step = lowest(n) {
			next := i + 1
			if words[next] == "and" && next+1 < len(words) {
				next++
			}
			more, ok := value(strings.Trim(words[next], ".;:!?"))
			if !ok || more >= step || more < 1 {
				break
			}
			n, i = n+more, next
		}
		// "one and a half", "dwie i pół"
		for _, half := range [][]string{{"and", "a", "half"}, {"i", "pół"}} {
			if end := i + 1 + len(half); n >= 1 && end <= len(words) && slices.Equal(words[i+1:end], half) {
				n, i = n+0.5, end-1
			}
		}
		out = append(out, strconv.FormatFloat(n, 'f', -1, 64))
	}
	return strings.Join(out, " ")
}

// lowest is the place of the last digit that is not zero: 200 → 100.
func lowest(n float64) float64 {
	for _, place := range []float64{100, 10} {
		if n >= place && n == float64(int(n/place))*place {
			return place
		}
	}
	return 1
}

var (
	anyNumber  = regexp.MustCompile(`\d+(?:[.,]\d+)?`)
	withKind   = regexp.MustCompile(`(\d+(?:[.,]\d+)?)(?: ?(?:-|do|to|bis) ?(\d+(?:[.,]\d+)?))? ?(min|godz|h(?:ours?|rs?)?\b|std|stund|sek|sec|°|º|stop|deg|c\b)?`)
	kindOfTime = map[string]string{"min": "minutes", "sek": "seconds", "sec": "seconds", "°": "degrees", "º": "degrees", "stop": "degrees", "deg": "degrees", "c": "degrees"}
	// Times without a digit. "Dwie strony" or "na pół" need no check.
	timeInWords = regexp.MustCompile(`(?:(?:pół|półtorej) godziny|kwadrans\pL*|godzinę|minutę)(?:$|[ .,;:)])`)
)

// measure is a number and what it measures: "minutes", "hours", "seconds",
// "degrees" or "" for anything else.
type measure struct{ number, kind string }

// measures finds all numbers of a readable text. In "15-20 min" both are
// minutes.
func measures(s string) map[measure]bool {
	out := map[measure]bool{}
	for _, m := range withKind.FindAllStringSubmatch(s, -1) {
		kind := kindOfTime[m[3]]
		if m[3] != "" && kind == "" {
			kind = "hours"
		}
		for _, n := range m[1:3] {
			if n != "" {
				out[measure{strings.ReplaceAll(n, ",", "."), kind}] = true
			}
		}
	}
	return out
}

// numbersInSource reports whether a step holds no number, or only numbers
// that the text has as well.
func (b builder) numbersInSource(step string) bool {
	step = readable(step)
	written := measures(b.source)
	for m := range measures(step) {
		// "15 minut" is not proven by "T: 15" in a list of nutrients. A bare
		// "185" in the text is enough for 185 degrees.
		bare := measure{m.number, ""}
		if !written[m] && (m.kind != "" && len(m.number) < 3 || !written[bare]) {
			return false
		}
	}
	for _, said := range timeInWords.FindAllString(step, -1) {
		if !strings.Contains(b.source, strings.Trim(said, " .,;:)")) {
			return false
		}
	}
	return true
}
