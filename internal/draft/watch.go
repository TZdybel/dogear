package draft

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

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
	b := newBuilder(source, words)
	b.watched = true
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
	gaps = slices.DeleteFunc(slices.Clone(gaps), func(g ai.Gap) bool { return b.closed(g, steps) })
	return b.finish(d, sections, steps, gaps)
}

// closed reports whether a step fills a gap after all. The AI tends to name
// what the text lacks, also if the video told it.
func (b builder) closed(g ai.Gap, steps []store.Step) bool {
	if g.What != "time" && g.What != "temperature" {
		return false
	}
	about := stems(g.Where)
	for _, st := range steps {
		text := readable(st.Text)
		tells := g.What == "time" && len(b.times.in(text, inSteps)) > 0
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
	// How many ingredients come from the same words, as from "salt and pepper".
	lines, again := map[string]int{}, map[string]int{}
	for _, sec := range read {
		for _, i := range sec.Ingredients {
			lines[readable(i.Original)]++
		}
	}
	for _, v := range all {
		again[readable(v.Original)]++
	}
	done := map[*item]bool{}
	// find returns what was seen of an ingredient that was read. That can be
	// more than one: butter for the dough, and butter for the cream.
	find := func(i store.Ingredient) (out []*item) {
		for _, v := range all {
			if !done[v] && i.ID != 0 && v.sameAs == i.ID && (b.related(nameOf(v.Ingredient), nameOf(i)) || sameLine(v.Ingredient, i)) {
				out = append(out, v)
			}
		}
		if len(out) == 0 { // the AI forgot to say that it is the same
			at := slices.IndexFunc(all, func(v *item) bool { return !done[v] && sameName(v.Ingredient, i) })
			if at < 0 && lines[readable(i.Original)] == 1 {
				at = slices.IndexFunc(all, func(v *item) bool { return !done[v] && sameLine(v.Ingredient, i) && again[readable(i.Original)] == 1 })
			}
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
	// The source can be in another language than the recipe.
	return !slices.ContainsFunc([]string{"do smaku", "to taste", b.words.ToTaste}, func(words string) bool { return strings.Contains(said, words) })
}

// beginning is enough of a section's name to see that "Burger" and "Burgery"
// are the same.
func beginning(name string) string {
	name = textfold.Fold(name)
	return name[:min(len(name), 5)]
}

// sameLine reports whether two ingredients are the same amount from the same
// words of the source. Their names can differ, if the AI translated them twice.
// Without an amount, "salt and pepper" could be either.
func sameLine(a, b store.Ingredient) bool {
	same := func(x, y *float64) bool { return x == nil && y == nil || x != nil && y != nil && *x == *y }
	return a.Amount != nil && a.Original != "" && readable(a.Original) == readable(b.Original) && a.Unit == b.Unit && same(a.Amount, b.Amount) && same(a.AmountMax, b.AmountMax)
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
)

// timeWords finds times without a digit, such as "half an hour". "Dwie strony"
// or "na pół" are none.
type timeWords struct {
	all     *regexp.Regexp
	minutes []float64 // for each group of all
}

// newTimeWords takes the words of one language for steps, and those of several
// for a source.
func newTimeWords(packs ...*lang.Pack) timeWords {
	known := map[string]float64{}
	for _, words := range packs {
		maps.Copy(known, words.Times)
	}
	// The longest come first: "an hour and a half" is not "an hour".
	phrases := slices.SortedFunc(maps.Keys(known), func(a, b string) int { return cmp.Or(len(b)-len(a), strings.Compare(a, b)) })
	t := timeWords{}
	for i, phrase := range phrases {
		t.minutes = append(t.minutes, known[phrase])
		stem, open := strings.CutSuffix(phrase, "*")
		if stem = regexp.QuoteMeta(stem); open {
			stem += `\pL*`
		}
		phrases[i] = "(" + stem + ")"
	}
	if len(phrases) > 0 {
		t.all = regexp.MustCompile(strings.Join(phrases, "|"))
	}
	return t
}

// wordTime is a time that a text tells without a digit.
type wordTime struct {
	minutes float64
	part    bool // of a longer one: "an hour" in "an hour and 15 minutes"
}

// goesOn matches the rest of a time after "an hour" or "godzinę".
var goesOn = regexp.MustCompile(`^ (?:(?:(?:(?:and|i) )?\d+ ?|(?:and|i) \pL+(?:-\pL+)? )(?:min\.?|mins|minut\pL*|sek\pL*|sec\pL*)(?:\PL|$)|(?:and|i) (?:a )?(?:three |trzy )?(?:half|quarter|pół|ćwierć|kwadrans))`)

// begunBefore reports whether a time goes on after this text: "twenty-", "dwie
// i", "half".
func begunBefore(s string) bool {
	if strings.HasSuffix(s, "-") {
		return true
	}
	words := strings.Fields(s)
	if len(words) == 0 {
		return false
	}
	isNumber := func(word string) bool {
		_, ok := value(word)
		return ok || strings.ContainsFunc(word, unicode.IsNumber) && !strings.ContainsAny(word, ".,;:)°ºcf")
	}
	last := words[len(words)-1]
	if (last == "i" || last == "and") && len(words) > 1 {
		last = words[len(words)-2]
		return isNumber(last) || strings.HasPrefix(last, "godzin") || strings.HasPrefix(last, "hour")
	}
	return isNumber(last)
}

// in returns the times of a readable text. ends says what can follow one.
func (t timeWords) in(s string, ends func(rune) bool) []wordTime {
	if t.all == nil {
		return nil
	}
	var out []wordTime
	for _, at := range t.all.FindAllStringSubmatchIndex(s, -1) {
		before, _ := utf8.DecodeLastRuneInString(s[:at[0]])
		after, _ := utf8.DecodeRuneInString(s[at[1]:])
		if unicode.IsLetter(before) || at[1] < len(s) && !ends(after) {
			continue // "extra minute", "a minuteman"
		}
		for i, minutes := range t.minutes {
			if at[2*i+2] >= 0 {
				out = append(out, wordTime{minutes, begunBefore(s[:at[0]]) || goesOn.MatchString(s[at[1]:])})
			}
		}
	}
	return out
}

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

// inSteps is what can follow a time in a step.
func inSteps(r rune) bool { return strings.ContainsRune(" .,;:)", r) }

// toldInWords returns the times that a readable source tells without a digit.
// It can be in any language that Dogear knows.
func toldInWords(source string, words *lang.Pack) []wordTime {
	packs := []*lang.Pack{words}
	for _, code := range lang.Codes() {
		packs = append(packs, lang.Get(code))
	}
	return newTimeWords(packs...).in(source, func(r rune) bool { return !unicode.IsLetter(r) })
}

// numbersInSource reports whether a step holds no number, or only numbers
// that the text has as well.
func (b builder) numbersInSource(step string) bool {
	step = readable(step)
	written := measures(b.source)
	for m := range measures(step) {
		if n := number(m.number) * map[string]float64{"minutes": 1, "hours": 60}[m.kind]; slices.Contains(b.told, wordTime{minutes: n}) {
			continue // "30 minutes" is "half an hour"
		}
		// "15 minut" is not proven by "T: 15" in a list of nutrients. A bare
		// "185" in the text is enough for 185 degrees.
		bare := measure{m.number, ""}
		if !written[m] && (m.kind != "" && len(m.number) < 3 || !written[bare]) {
			return false
		}
	}
	for _, said := range b.times.in(step, inSteps) {
		if !slices.Contains(b.told, said) && !(said.part && slices.Contains(b.told, wordTime{minutes: said.minutes})) {
			return false
		}
	}
	return true
}
