package ingredient

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/TZdybel/dogear/internal/lang"
)

// CupWeight says what one cup of a food weighs in grams, for the units cup_us
// and cup_250. A liquid has 0 grams, because it is measured in millilitres.
// Package nutrition has the tables. It needs this package, so they are handed
// in.
type CupWeight func(words *lang.Pack, unit, name string) (grams float64, known bool)

// Convert turns an amount in one of the units that no recipe is stored with
// into g or ml, rounded to what a kitchen scale and a cook can use. cupGrams
// is what a US cup of the food weighs, or 0 to count it in millilitres.
func Convert(p *Parts, unit string, cupGrams float64) {
	factor := Size(unit)
	switch {
	case Weight(unit):
		p.Unit = "g"
	case unit == "cup_us" && cupGrams > 0:
		p.Unit, factor = "g", cupGrams
	default:
		p.Unit = "ml"
	}
	low := tidy(*p.Amount * factor)
	p.Amount = &low
	if p.AmountMax != nil {
		high := tidy(*p.AmountMax * factor)
		p.AmountMax = &high
		if high <= low {
			p.AmountMax = nil
		}
	}
}

// tidy rounds a calculated amount.
func tidy(n float64) float64 {
	switch {
	case n < 20:
		return max(1, math.Round(n))
	case n < 250:
		return math.Round(n/5) * 5
	default:
		return math.Round(n/10) * 10
	}
}

// Repeated finds the measures in a remark that say the amount of a line once
// more, as in "2 szklanki (260 g) mąki". rest is the remark without them.
// better is the one that counts instead of the line's own amount, or nil:
// what the author gives in grams is better than what we calculate from cups
// or pounds. Millilitres are so only for liquids and foods that we don't
// know. usable has the last word on a better one.
func Repeated(said Parts, remark []RemarkPart, gramsPerML float64, liquid bool, usable func(Parts) bool) (rest []RemarkPart, better *Parts) {
	for _, part := range remark {
		m := part.Measure
		if m == nil || !Same(said, *m, gramsPerML) {
			rest = append(rest, part)
			continue
		}
		if Metric(said.Unit) || Spoon(said.Unit) || !Metric(m.Unit) {
			continue
		}
		weight := Weight(m.Unit)
		if !weight && !liquid && gramsPerML > 0 {
			// "1 szklanka (200 ml) cukru" is a smaller glass than ours.
			ours := *said.Amount * Size(said.Unit)
			if !Weight(said.Unit) && math.Abs(*m.Amount*Size(m.Unit)-ours) > ours/20 {
				rest = append(rest, part)
			}
			continue
		}
		if better != nil && (weight == liquid || Weight(better.Unit) != liquid) {
			continue // the one before is as good
		}
		if usable(*m) {
			better = m
		}
	}
	return rest, better
}

// CutCup takes the first cup out of a remark. It is nil if there is none.
func CutCup(remark []RemarkPart) (cup *RemarkPart, rest []RemarkPart) {
	at := slices.IndexFunc(remark, func(part RemarkPart) bool { return part.Measure != nil && Cup(part.Measure.Unit) })
	if at < 0 {
		return nil, remark
	}
	return &remark[at], slices.Delete(slices.Clone(remark), at, at+1)
}

// JoinRemark builds a remark from its parts.
func JoinRemark(parts []RemarkPart) string {
	texts := make([]string, len(parts))
	for i, part := range parts {
		texts[i] = part.Text
	}
	return strings.Join(texts, ", ")
}

// AddRemark puts one more part at the end of a remark.
func AddRemark(remark, part string) string { return strings.TrimPrefix(remark+", "+part, ", ") }

// stored turns a typed line into one that a recipe can be stored with: "8 oz
// cream cheese" into 225 g, and "2 cups flour" into 240 g with the cups in the
// remark, as imports do it.
func (l *Language) stored(p Parts) Parts {
	if !slices.Contains(converted, p.Unit) {
		return p
	}
	whole := Parts{Name: p.Original, Original: p.Original}
	if *p.Amount <= 0 {
		return whole
	}
	out := p
	// "1 cup (240 ml) milk (warm)": several brackets are still in the name.
	unbracket := func(name string) string {
		for _, m := range brackets.FindAllStringSubmatch(name, -1) {
			out.Remark = AddRemark(out.Remark, strings.TrimSpace(m[1]))
		}
		return strings.TrimSpace(brackets.ReplaceAllString(name, ""))
	}
	out.Name, out.NameAfterAmount = unbracket(p.Name), unbracket(p.NameAfterAmount)

	name := cmp.Or(out.Name, out.NameAfterAmount)
	if l.forEach(name) {
		return whole
	}

	grams, known := l.cups(l.pack, "cup_us", name)
	liquid, gramsPerML := known && grams == 0, grams/Size("cup_us")
	if liquid {
		gramsPerML = 1
	}
	said := Parts{Amount: p.Amount, AmountMax: p.AmountMax, Unit: p.Unit}
	remark, cup := l.Remark(out.Remark), ""
	if Cup(p.Unit) {
		cup = l.Measure(said)
		if len(remark) == 1 && slices.Contains(l.pack.About, strings.ToLower(remark[0].Text)) {
			cup, remark = remark[0].Text+" "+cup, nil // "about 2 cups"
		}
	} else if found, others := CutCup(remark); found != nil {
		cup, remark = found.Text, others
	}
	remark, better := Repeated(said, remark, gramsPerML, liquid, func(Parts) bool { return true })
	if better != nil {
		out.Amount, out.AmountMax, out.Unit = better.Amount, better.AmountMax, better.Unit
	} else {
		Convert(&out, p.Unit, grams)
	}
	if out.Remark = JoinRemark(remark); cup != "" {
		out.Remark = AddRemark(out.Remark, cup)
	}
	// The line in the form must say all of this. If it can't, nothing is
	// converted. An amount or a remark that reads differently changes the name
	// as well.
	line := l.String(out)
	again := l.read(line)
	if utf8.RuneCountInString(line) > MaxLine || again.Name != out.Name || again.NameAfterAmount != out.NameAfterAmount {
		return whole
	}
	return out
}

// halfRead reports whether a line in US units holds more amounts than the one
// that was read: "1 lb 4 oz/570 g beef", "1 cup plus 2 tbsp flour", "beef 1 lb
// / 450 g". Any sign can stand between them, also right after a unit.
func (l *Language) halfRead(p Parts) bool {
	if p.Amount == nil {
		return false
	}
	typed := brackets.ReplaceAllString(cmp.Or(p.Name, p.NameAfterAmount), " ")
	name := apart(typed)
	first := p.Unit
	if first == "" {
		// The sign after the first unit has hidden it: "1 lb/450 g beef".
		if first, name = l.cutUnit(name); slices.Contains(converted, first) {
			return true
		}
	}
	if !Measured(first) {
		return false // "1 can tomatoes, 14 oz" tells a size
	}
	if slices.Contains(converted, first) && p.NameAfterAmount != "" && l.goesOn(typed) {
		return true
	}
	_, afterFirst, _ := strings.Cut(name, " ")
	beforeLast := name[:max(0, strings.LastIndex(name, " "))]
	units := []string{l.amountAtStart(name), l.amountAtEnd(name)}
	// One word can stand between the amounts, such as "plus".
	units = append(units, l.amountAtStart(afterFirst), l.amountAtEnd(beforeLast))
	for n, unit := range units {
		// "1 lb chicken, cut into 8 pieces" says how, and not how much.
		counts := Measured(unit) || n == 0 && unit != "" && unit != "cm"
		if counts && (slices.Contains(converted, first) || slices.Contains(converted, unit)) {
			return true
		}
	}
	return false
}

var (
	goesOnSign = regexp.MustCompile(`^(?:[+&×*−]|x ?\d)`)
	// Not "2%", "00", "80/20" or "1/2-inch", which belong to a name.
	bareNumber = regexp.MustCompile(`^(?:[1-9]\d*(?:[.,]\d+)?|[1-9]/[2-8]|\d*[¼½¾⅓⅔⅛⅜⅝⅞])$`)
)

// goesOn reports whether what follows a unit still belongs to the amount,
// without a unit of its own: "1 pound and a half of beef", "1 lb 1/2 beef",
// "a cup or two of flour". Vague words such as "1 cup or so" change nothing.
func (l *Language) goesOn(name string) bool {
	name = strings.ToLower(strings.TrimLeft(name, " ,;:-–"))
	words := strings.Fields(name)
	if len(words) == 0 {
		return false
	}
	first := strings.TrimRight(words[0], ",;:")
	if goesOnSign.MatchString(name) || slices.Contains(l.pack.GoesOn, first) {
		return true
	}
	if slices.Contains(l.pack.Ranges, first) && len(words) > 1 {
		first = words[1]
		if _, inWords := l.pack.Numbers[first]; inWords {
			return true
		}
	}
	return bareNumber.MatchString(first) && l.amountAtStart(name) == "" // but "2 cm pieces"
}

// amountAtStart returns the unit of the amount that s begins with, if any.
func (l *Language) amountAtStart(s string) string {
	s = l.inDigits(s)
	number := l.leading.FindString(s)
	if number == "" {
		return ""
	}
	unit, _ := l.cutUnit(strings.TrimSpace(s[len(number):]))
	return unit
}

// amountAtEnd returns the unit of the amount that s ends with, if any.
func (l *Language) amountAtEnd(s string) string {
	if m := l.trailing.FindStringSubmatch("x " + s); m != nil {
		return l.units[unitKey(m[4])]
	}
	return ""
}

// apart puts spaces in place of all signs but those within a number or a word,
// and between a word and a number after it.
func apart(s string) string {
	var out strings.Builder
	runes := []rune(s)
	at := func(i int) rune {
		if i < 0 || i >= len(runes) {
			return ' '
		}
		return runes[i]
	}
	for i, r := range runes {
		before, after := at(i-1), at(i+1)
		switch {
		case unicode.IsNumber(r) && unicode.IsLetter(before):
			out.WriteString(" ")
		case unicode.IsLetter(r), unicode.IsNumber(r), r == '%', r == '°', r == '.' && !unicode.IsNumber(after),
			unicode.IsNumber(before) && unicode.IsNumber(after), unicode.IsLetter(before) && unicode.IsLetter(after) && strings.ContainsRune("-'’", r):
		default:
			r = ' '
		}
		out.WriteRune(r)
	}
	return strings.Join(strings.Fields(out.String()), " ")
}

// forEach reports whether the amount counts for each of several foods.
func (l *Language) forEach(name string) bool {
	words := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return !unicode.IsLetter(r) })
	return slices.ContainsFunc(words, func(word string) bool { return slices.Contains(l.pack.Each, word) })
}
