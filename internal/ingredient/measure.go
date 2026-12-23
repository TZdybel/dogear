package ingredient

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/TZdybel/dogear/internal/lang"
)

// A remark can give the amount once more, in another unit: "2 łyżki masła
// (30 g)". Such measures are found here, so that they can follow the number
// of servings. People type anything into brackets. So a part of a remark is a
// measure only if it is nothing else, and all other parts stay as they are.

// measure is a measure in a remark, such as "ok. 2 czubate łyżki".
type measure struct {
	Parts               // only amounts and unit
	about        string // "ok. ", as it was typed
	before, last string // keys of the words for how full it is, or ""
	rest         string // what stands behind it: "proszku" in "120 g proszku"
	word         string // the unit as it was typed, to be written again, or ""
	in           *Language
}

// RemarkPart is what stands between two commas of a remark.
type RemarkPart struct {
	Text    string
	Measure *Parts // nil for anything else; only amounts and a unit, also one of converted
}

// Remark splits a remark into its parts.
func (l *Language) Remark(remark string) []RemarkPart {
	var parts []RemarkPart
	for _, text := range splitRemark(remark) {
		part := RemarkPart{Text: text}
		if m, ok := l.readMeasure(text); ok {
			part.Measure = &m.Parts
		}
		parts = append(parts, part)
	}
	return parts
}

// Measure writes an amount as it stands in a remark: "2 szklanki".
func (l *Language) Measure(p Parts) string { return withSpaces(l.amount(p)) }

// splitRemark splits a remark at its commas, but not in "1,5 szklanki".
func splitRemark(remark string) []string {
	var parts []string
	add := func(s string) {
		if s = strings.TrimSpace(s); s != "" {
			parts = append(parts, s)
		}
	}
	digit := func(at int) bool { return at >= 0 && at < len(remark) && remark[at] >= '0' && remark[at] <= '9' }
	start := 0
	for i := range len(remark) {
		if remark[i] == ',' && (!digit(i-1) || !digit(i+1)) {
			add(remark[start:i])
			start = i + 1
		}
	}
	add(remark[start:])
	return parts
}

// readMeasure reads a part of a remark that is a measure and nothing else.
func (l *Language) readMeasure(part string) (m measure, ok bool) {
	m, ok = l.startsWith(part)
	return m, ok && m.rest == ""
}

// startsWith reads the measure that a text begins with.
func (l *Language) startsWith(part string) (m measure, ok bool) {
	m.in = l
	text := strings.Join(strings.Fields(part), " ")
	for _, word := range l.pack.About {
		if len(text) <= len(word) || !strings.EqualFold(text[:len(word)], word) {
			continue
		}
		rest := strings.TrimSpace(text[len(word):])
		// "ok. 2", "ok.2" and "~2", but not "około2".
		if end, _ := utf8.DecodeLastRuneInString(word); text[len(word)] == ' ' || !unicode.IsLetter(end) {
			m.about, text = text[:len(text)-len(rest)], rest
			break
		}
	}
	amount, upper, rest, ok := l.cutAmount(text)
	if !ok || *amount <= 0 {
		return m, false
	}
	m.Amount, m.AmountMax = amount, upper
	words := strings.Fields(rest)
	if len(words) > 1 {
		if m.before = l.fills[strings.ToLower(words[0])]; m.before != "" {
			words = words[1:]
		}
	}
	for n := min(l.longest, len(words)); n > 0 && m.Unit == ""; n-- {
		m.word = strings.Join(words[:n], " ")
		if m.Unit = l.units[unitKey(m.word)]; m.Unit != "" {
			words = words[n:]
		}
	}
	if len(words) == 1 {
		if m.last = l.fills[strings.ToLower(words[0])]; m.last != "" {
			words = nil
		}
	}
	m.rest = strings.Join(words, " ")
	return m, Measured(m.Unit)
}

// everyone has the words of all languages. They only read: they know no cups.
var everyone = sync.OnceValue(func() (all []*Language) {
	for _, code := range lang.Codes() {
		all = append(all, New(lang.Get(code), nil))
	}
	return all
})

// others are the languages besides l. A remark can have the words of the source,
// as in "225 g makaronu (8 ounces)", whatever the language of the recipe is.
func (l *Language) others() []*Language {
	return slices.DeleteFunc(slices.Clone(everyone()), func(other *Language) bool { return other.pack.Code == l.pack.Code })
}

// scalable reads a part of a remark that can follow the number of servings: a
// measure in the words of any language, perhaps with words behind it.
func (l *Language) scalable(part string) (m measure, ok bool) {
	part = bareFraction.ReplaceAllString(part, "${1}0.$2") // ".25 ounce"
	for _, in := range append(l.others(), l) {
		for _, word := range in.pack.Totals {
			if rest, found := cutPrefixFold(part, word); found { // "razem ok. 300 g"
				m, ok = l.scalable(rest)
				m.about = part[:len(part)-len(rest)] + m.about
				return m, ok
			}
		}
	}
	for _, fits := range []func(measure) bool{
		func(m measure) bool { return m.rest == "" },
		l.staysRight,
	} {
		if m, ok = l.startsWith(part); ok && fits(m) {
			m.word = "" // written in our own way
			return m, true
		}
		found := false
		for _, other := range l.others() {
			n, ok := other.startsWith(part)
			if !ok || !fits(n) {
				continue
			}
			// The same word can be something else here.
			if own := l.units[unitKey(n.word)]; own != "" && own != n.Unit || found && (n.Unit != m.Unit || *n.Amount != *m.Amount) {
				return m, false
			}
			m, found = n, true
		}
		if found {
			return m, true
		}
	}
	return m, false
}

// staysRight reports whether the words behind a measure fit any other number
// too: "120 g proszku", "110 g łącznie". Behind "1 szklanka" a word can depend on
// the number, and another number or unit tells something else.
func (l *Language) staysRight(m measure) bool {
	if len(formsOf(m.in.pack.Units[m.Unit].Forms)) > 1 || m.in.goesOn(m.rest) {
		return false
	}
	words := wordsOf(m.rest)
	for _, in := range append(l.others(), l) {
		if slices.ContainsFunc(words, func(word string) bool {
			_, number := in.pack.Numbers[word]
			return number || strings.ContainsFunc(word, unicode.IsNumber) || in.units[unitKey(word)] != "" || in.namesOne(word)
		}) {
			return false
		}
	}
	return true
}

// scaleRemark makes the measures in the remark of p follow its amount. A
// saved bracket must not be wrong afterwards: what tells an amount but can't
// be scaled is left out.
func (l *Language) scaleRemark(p Parts, factor float64) string {
	texts := splitRemark(p.Remark)
	if len(texts) == 0 {
		return p.Remark
	}
	cups := p // the cups of the line, if it has any
	for _, text := range texts {
		if m, ok := l.scalable(text); ok && Cup(m.Unit) && !Cup(cups.Unit) {
			cups = m.Parts
		}
	}
	changed := false
	var parts []string
	for _, text := range texts {
		m, ok := l.scalable(text)
		if !ok && !Measured(p.Unit) {
			m, ok = l.scalable(l.asUnits(text))
			ok = ok && m.rest == "" // "14-ounce", but not "14-ounce cans" or "6-ounce fillets"
		}
		keep, grows := false, false
		switch {
		case !Measured(p.Unit):
			// Next to something counted, only words in the brackets stop it.
			grows = ok
			keep = !l.tellsMeasure(text) || l.saysSize(text)
		case !ok:
			keep = !l.tellsAmount(text) && !slices.ContainsFunc(l.others(), func(other *Language) bool { return other.tellsAmount(text) })
		default:
			// Cups and spoons are never the size of something. Even if they
			// come on top of the amount, more servings need more of them.
			grows = Cup(m.Unit) || Spoon(m.Unit) || follows(p, m.Parts)
			if Cup(cups.Unit) && glass(m.Parts) && !Same(cups, m.Parts, 0) {
				keep, grows = true, false // "250 ml" for the size of the glass
			}
		}
		if grows {
			text, keep = m.grown(factor)
		}
		if keep {
			parts = append(parts, text)
		}
		changed = changed || grows || !keep
	}
	if !changed {
		return p.Remark
	}
	return strings.Join(parts, ", ")
}

// grown writes a measure for other servings, in the words that it had.
func (m measure) grown(factor float64) (text string, ok bool) {
	was := m.in.Category(counted(m.Parts))
	if m, ok = m.times(factor); !ok {
		return "", false
	}
	now := m.in.Category(counted(m.Parts))
	switch unit := m.in.pack.Units[m.Unit]; {
	case slices.Contains(formsOf(unit.Forms), strings.ToLower(m.word)):
		m.word = "" // "oz", which we write anyway
	case now != "one" && slices.Contains(unit.Also, strings.ToLower(m.word)+"s"):
		m.word += "s" // "1 ounce", and also the "8 ounce" of "1 (8 ounce) package"
	case now != was:
		m.word = "" // "2 ounces", but "1 oz"
	}
	return m.in.showMeasure(m), true
}

// times scales a measure. ok is false if the rounded amount would be too far
// off: a sixteenth of a cup is not "¼ szklanki".
func (m measure) times(factor float64) (measure, bool) {
	exact := *m.Amount * factor
	low := round(exact, m.Unit)
	if math.Abs(low-exact) > exact/5 {
		return m, false
	}
	m.Amount = &low
	if m.AmountMax != nil {
		high := round(*m.AmountMax*factor, m.Unit)
		m.AmountMax = &high
		if high <= low {
			m.AmountMax = nil
		}
	}
	return m, true
}

func (l *Language) showMeasure(m measure) string {
	n := counted(m.Parts)
	number, unit, _ := strings.Cut(l.Measure(m.Parts), " ")
	words := []string{number, l.pack.Fill(m.before, n), cmp.Or(m.word, unit), l.pack.Fill(m.last, n), m.rest}
	return m.about + strings.Join(strings.Fields(strings.Join(words, " ")), " ")
}

var digitThenLetter = regexp.MustCompile(`(\d)(\pL)`)

// tellsAmount reports whether a part of a remark that is no measure names an
// amount all the same: "6 szklanek po posiekaniu", "4 sztuki po 100 g". It
// is wrong for another number of servings. Lengths don't count: "w kostkę
// 2 cm" stays true.
func (l *Language) tellsAmount(part string) bool {
	number, next := false, false // a number came before, or just now
	for word := range strings.FieldsSeq(digitThenLetter.ReplaceAllString(closeUp(part), "$1 $2")) {
		word = strings.Trim(strings.ToLower(word), "()[];:/+~")
		_, inWords := l.pack.Numbers[word]
		if inWords || !strings.HasSuffix(word, "%") && strings.ContainsFunc(word, unicode.IsNumber) {
			number, next = true, true
			continue
		}
		unit := l.units[unitKey(word)]
		// "2 szklanki", "jedna trzecia szklanki", but only "1 puszka": other
		// words between them, as in "2 cm plasterki", tell something else.
		if number && Measured(unit) || next && unit != "" && unit != "cm" {
			return true
		}
		next = next && l.fills[word] != "" // "1 duża puszka"
	}
	return false
}
