package ingredient

import (
	"math"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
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
	if len(words) > 1 {
		if m.last = l.fills[strings.ToLower(words[len(words)-1])]; m.last != "" {
			words = words[:len(words)-1]
		}
	}
	m.Unit = l.measures[measureKey(strings.Join(words, " "))]
	return m, Measured(m.Unit)
}

// measureKey is how the name of a unit in a remark is looked up. It ignores
// the dots of "fl. oz." and "szkl.".
func measureKey(words string) string { return strings.ToLower(strings.ReplaceAll(words, ".", "")) }

// scaleRemark makes the measures in the remark of p follow its amount. A
// saved bracket must not be wrong afterwards: what tells an amount but can't
// be scaled is left out.
func (l *Language) scaleRemark(p Parts, factor float64) string {
	if p.Remark == "" || !Measured(p.Unit) {
		return p.Remark
	}
	all := l.Remark(p.Remark)
	cups := p // the cups of the line, if it has any
	for _, part := range all {
		if part.Measure != nil && Cup(part.Measure.Unit) && !Cup(cups.Unit) {
			cups = *part.Measure
		}
	}
	changed := false
	var parts []string
	for _, part := range all {
		m, ok := l.readMeasure(part.Text)
		switch {
		case !ok && !l.tellsAmount(part.Text), ok && Cup(cups.Unit) && glass(m.Parts) && !Same(cups, m.Parts, 0):
			// Also "250 ml" for the size of the glass.
			parts = append(parts, part.Text)
			continue
		case ok && (Cup(m.Unit) || Spoon(m.Unit) || follows(p, m.Parts)):
			// Cups and spoons are never the size of something. Even if they
			// come on top of the amount, more servings need more of them.
			if m, ok = m.times(factor); ok {
				parts = append(parts, l.showMeasure(m))
			}
		}
		changed = true
	}
	if !changed {
		return p.Remark
	}
	return strings.Join(parts, ", ")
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
	words := []string{number, l.pack.Fill(m.before, n), unit, l.pack.Fill(m.last, n)}
	return m.about + strings.Join(strings.Fields(strings.Join(words, " ")), " ")
}

var digitThenLetter = regexp.MustCompile(`(\d)(\pL)`)

// tellsAmount reports whether a part of a remark that is no measure names an
// amount all the same: "6 szklanek po posiekaniu", "4 sztuki po 100 g". It
// is wrong for another number of servings. Lengths don't count: "w kostkę
// 2 cm" stays true.
func (l *Language) tellsAmount(part string) bool {
	number, next := false, false // a number came before, or just now
	for word := range strings.FieldsSeq(digitThenLetter.ReplaceAllString(part, "$1 $2")) {
		word = strings.Trim(strings.ToLower(word), "()[];:/+~")
		_, inWords := l.pack.Numbers[word]
		if inWords || !strings.HasSuffix(word, "%") && strings.ContainsFunc(word, unicode.IsNumber) {
			number, next = true, true
			continue
		}
		unit := l.measures[measureKey(word)]
		// "2 szklanki", "jedna trzecia szklanki", but only "1 puszka": other
		// words between them, as in "2 cm plasterki", tell something else.
		if number && Measured(unit) || next && unit != "" && unit != "cm" {
			return true
		}
		next = next && l.fills[word] != "" // "1 duża puszka"
	}
	return false
}
