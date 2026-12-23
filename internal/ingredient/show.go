package ingredient

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"strings"
)

// View says how lines are shown. Nothing of it is stored.
type View struct {
	Factor   float64 // what amounts are multiplied by, 1 for the recipe as written
	Imperial bool    // ounces, pounds and fluid ounces instead of grams and millilitres
	Forms    FormLookup
}

// Show turns a stored line into the one that people see: scaled, in one system
// of units, and with cups converted. The cups stay in brackets, as in "300 g
// mąki (2 szklanki)". The result can have units that no recipe is stored with,
// and spaces that keep a number and its unit together.
func (l *Language) Show(p Parts, v View) Parts {
	out, how := l.measured(p, v, true)
	out = out.finish(how, v.Imperial)
	for _, part := range l.Remark(out.Remark) {
		if part.Measure != nil {
			out.Remark = strings.Replace(out.Remark, part.Text, numberThenUnit.ReplaceAllString(part.Text, "$1\u00a0$2"), 1)
		}
	}
	return out
}

var numberThenUnit = regexp.MustCompile(`([\d¼½¾⅓⅔⅛⅜⅝⅞]) (\pL)`)

// Purchase is a line for a shopping list, or some that were added together.
type Purchase struct {
	parts    Parts // metric, and not rounded if it will be shown in ounces
	how      rounding
	imperial bool
	alone    bool // never added to another line
	staple   bool
}

// ToBuy is Show for a shopping list. It leaves out all brackets: "200 g masła
// (miękkie)" and "200 g masła (zimne)" are one thing to buy. Only the kind of a
// food moves behind its name: "200 g śmietany 18%". Its state leaves the name, as
// in "30 g miękkiego masła".
func (l *Language) ToBuy(p Parts, v View) Purchase {
	p, how := l.measured(p, v, false)
	said := p.Remark
	p.Name, said = withoutBrackets(p.Name, said)
	p.NameAfterAmount, said = withoutBrackets(p.NameAfterAmount, said)
	p.Remark, p.Name, p.NameAfterAmount = "", l.withoutState(p.Name), l.withoutState(p.NameAfterAmount)
	// "1 kg i pół mięsa" twice is not "2 kg i pół mięsa".
	alone := p.Name == "" && !l.onlyName(p.NameAfterAmount)
	if l.pack.BasicAfterUnit && p.Name == "" && p.Unit != "" && !alone {
		p.Name = l.withoutOf(p.NameAfterAmount)
	}
	staple := l.Staple(p) // "pieprz (czarny)" is pepper
	p = l.withKinds(p, said)
	if !v.Imperial {
		p, how = p.finish(how, false), exactly
	}
	return Purchase{p, how, v.Imperial, alone, staple}
}

// Staple is Language.Staple for the line.
func (b Purchase) Staple() bool { return b.staple }

// withoutBrackets takes the brackets out of a name, and adds what they say to
// remark. A line that has several, or that isn't understood, still has them there.
func withoutBrackets(name, remark string) (bare, said string) {
	bare, said = name, remark
	for before := ""; bare != before; {
		before = bare
		bare = innerBrackets.ReplaceAllStringFunc(bare, func(found string) string {
			said = AddRemark(said, strings.Trim(found, "()"))
			return " "
		})
	}
	if bare = strings.Join(strings.Fields(bare), " "); bare == "" {
		return strings.TrimSpace(strings.NewReplacer("(", "", ")", "").Replace(name)), remark // nothing else is there
	}
	return closeUp(spaceBeforeSign.ReplaceAllString(bare, "$1")), said
}

var (
	innerBrackets   = regexp.MustCompile(`\([^()]*\)`)
	spaceBeforeSign = regexp.MustCompile(` ([,;:])`)
)

// Add puts two lines together if Add for their parts does.
func (b Purchase) Add(other Purchase) (Purchase, bool) {
	if b.alone || other.alone {
		return b, false
	}
	sum, ok := Add(b.parts, other.parts)
	return Purchase{parts: sum, how: max(b.how, other.how), imperial: b.imperial, staple: b.staple}, ok
}

// Shown is the line as people see it.
func (b Purchase) Shown() Parts { return b.parts.finish(b.how, b.imperial) }

// rounding says what an amount still needs before it is shown.
type rounding int

const (
	exactly rounding = iota // nothing: it is as the recipe has it
	scaled
	calculated // from cups
)

// finish converts an amount to ounces if imperial asks for them and they are
// exact enough, or else rounds it. It is rounded once, whatever happens.
func (p Parts) finish(how rounding, imperial bool) Parts {
	if imperial && p.Amount != nil && *p.Amount > 0 && Metric(p.Unit) {
		if q, ok := toImperial(p); ok {
			return q
		}
	}
	switch how {
	case scaled:
		return p.rounded(func(n float64) float64 { return round(n, p.Unit) })
	case calculated:
		return p.rounded(func(n float64) float64 { return poured(n, p.Unit) })
	}
	return p
}

// withoutOf leaves out the "of" that version 1.3.0 stored with the name in "2
// cups of flour".
func (l *Language) withoutOf(name string) string {
	if first, rest, ok := strings.Cut(name, " "); ok && slices.Contains(l.pack.OfWords, strings.ToLower(first)) {
		return rest
	}
	return name
}

// onlyName reports whether what follows a unit is a name and nothing else, not
// as in "2 tbsp plus 1 tsp sugar" or "1 tsp each cumin and coriander".
func (l *Language) onlyName(name string) bool {
	return name != "" && !l.goesOn(name) && !l.forEach(name) && !l.tellsAmount(name)
}

func isCup(part RemarkPart) bool { return part.Measure != nil && Cup(part.Measure.Unit) }

// Holds says what the cups of a line weigh in grams: what is written next to
// them, else by the weight of one cup. It is 0 for all other lines, for liquids
// and for foods whose weight isn't known.
func (l *Language) Holds(p Parts) (grams float64) {
	if p.Unit != "cup_250" || p.Amount == nil {
		return 0
	}
	if c := l.contents(p); Weight(c.Unit) {
		return middle(c.Parts)
	}
	return 0
}

// contents is what the cups of a line hold.
type contents struct {
	Parts                // only amounts and unit, not rounded
	written bool         // the recipe says it itself
	perML   float64      // grams in 1 ml, or 0 if that isn't known
	remark  []RemarkPart // without what is written about it
}

func (l *Language) contents(p Parts) contents {
	grams, known := l.cups(l.pack, p.Unit, l.withoutOf(cmp.Or(p.Name, p.NameAfterAmount)))
	liquid := known && grams == 0
	c := contents{perML: grams / Size(p.Unit), remark: l.Remark(p.Remark)}
	if liquid {
		c.perML = 1
	}
	said := Parts{Amount: p.Amount, AmountMax: p.AmountMax, Unit: p.Unit}
	_, better := Repeated(said, c.remark, c.perML, liquid, func(Parts) bool { return true })
	if at := slices.IndexFunc(c.remark, func(part RemarkPart) bool {
		// The weight next to up to one cup is what is in it, however light.
		return part.Measure != nil && Metric(part.Measure.Unit) && Weight(part.Measure.Unit) && counted(said) <= 1 && follows(said, *part.Measure)
	}); at >= 0 && !liquid {
		better = c.remark[at].Measure
	}
	if better != nil {
		c.Parts, c.written = *better, true
		c.remark = slices.DeleteFunc(c.remark, func(part RemarkPart) bool { return part.Measure == better })
		return c
	}
	if c.Unit = "ml"; grams > 0 {
		c.Unit = "g"
	}
	c.Parts = said.times(cmp.Or(grams, Size(p.Unit)), c.Unit)
	return c
}

// times multiplies the amounts and doesn't round them.
func (p Parts) times(factor float64, unit string) Parts {
	low := *p.Amount * factor
	p.Amount, p.Unit = &low, unit
	if p.AmountMax != nil {
		high := *p.AmountMax * factor
		p.AmountMax = &high
	}
	return p
}

// rounded rounds the amounts. A range that has become one number is no range.
func (p Parts) rounded(round func(float64) float64) Parts {
	low := round(*p.Amount)
	p.Amount = &low
	if p.AmountMax != nil {
		high := round(*p.AmountMax)
		p.AmountMax = &high
		if high <= low {
			p.AmountMax = nil
		}
	}
	return p
}

// measured scales a line and converts its cups. The result is metric, and how
// says what is left to do with a weight or a volume.
func (l *Language) measured(p Parts, v View, withCups bool) (out Parts, how rounding) {
	cups := p.Unit == "cup_250"
	if p.Amount == nil || *p.Amount <= 0 || !cups && !Metric(p.Unit) {
		return l.Scale(p, v.Factor, v.Forms), exactly
	}
	out, c := p, contents{written: true}
	if cups {
		c = l.contents(p)
		out.Amount, out.AmountMax, out.Unit = c.Amount, c.AmountMax, c.Unit
	}
	if v.Factor != 1 {
		out, how = out.times(v.Factor, out.Unit), scaled
	}
	if !c.written {
		how = calculated
	}
	imperial := false
	if v.Imperial {
		_, imperial = toImperial(out)
	}

	line, remark := p, c.remark // the line that the remark belongs to
	if !cups {
		remark = l.Remark(p.Remark)
	}
	kept := remark
	if imperial {
		// Ounces in the remark would say the same twice.
		kept = slices.DeleteFunc(slices.Clone(remark), func(part RemarkPart) bool {
			m := part.Measure
			return m != nil && slices.Contains(converted, m.Unit) && !Cup(m.Unit) && Weight(m.Unit) == Weight(out.Unit) && Same(line, *m, c.perML)
		})
	}
	if cups || len(kept) < len(remark) {
		line.Remark = JoinRemark(kept)
	}
	out.Remark = line.Remark
	if v.Factor != 1 {
		out.Remark = l.scaleRemark(line, v.Factor)
	}
	if cups && withCups {
		out.Remark = l.addCups(out.Remark, p, v.Factor)
	}
	return out, how
}

// addCups puts the cups of a line at the end of its remark.
func (l *Language) addCups(remark string, p Parts, factor float64) string {
	m := measure{Parts: Parts{Amount: p.Amount, AmountMax: p.AmountMax, Unit: p.Unit}}
	if factor != 1 {
		scaled, ok := m.times(factor)
		if !ok {
			return remark
		}
		m = scaled
	}
	if slices.Contains(l.pack.About, strings.ToLower(remark)) {
		return remark + " " + l.Measure(m.Parts) // "ok. 2 szklanki"
	}
	return AddRemark(remark, l.Measure(m.Parts))
}

// poured rounds what cups hold, as imports do it. But a few leaves weigh little,
// and "20 g" would be too far from 22 g. And 1½ szklanki of milk are exactly
// 375 ml, not "380 ml": only weights are estimates.
func poured(n float64, unit string) float64 {
	switch {
	case unit == "g" && n < 50:
		return max(1, math.Round(n))
	case unit == "ml" && n >= 250:
		return round(n, unit)
	}
	return tidy(n)
}

// imperialUnit is a unit that an amount can be shown in.
type imperialUnit struct {
	code  string
	round func(n float64) float64
	least float64 // the smallest amount
	off   float64 // how far rounding may be off, as a part of the amount
	// from is where that no longer matters, because the unit is the usual one.
	from float64
}

var (
	quarters = func(n float64) float64 { return math.Round(n*4) / 4 }
	halves   = func(n float64) float64 { return math.Round(n*2) / 2 }
	// ounces are easy to read on a scale and in a measuring cup.
	ounces = func(n float64) float64 {
		switch {
		case n < 4:
			return quarters(n)
		case n < 16:
			return halves(n)
		}
		return math.Round(n)
	}
	weights = []imperialUnit{
		{"lb", quarters, 1, 0.025, 3}, // 450 g is 1 lb, but 500 g is 18 oz
		{"oz", ounces, 0.5, 0.1, math.Inf(1)},
	}
	volumes = []imperialUnit{
		{"fl_oz", ounces, 0.5, 0.12, math.Inf(1)},
		{"tbsp", halves, 1, 0.07, math.Inf(1)},
		{"tsp", func(n float64) float64 { return round(n, "tsp") }, 0.25, 0.1, math.Inf(1)},
	}
)

// toImperial converts an amount in a metric unit to the first unit that fits. ok
// is false if none does, as for 7 g of yeast.
func toImperial(p Parts) (out Parts, ok bool) {
	low, high := *p.Amount*Size(p.Unit), counted(p)*Size(p.Unit)
	units := weights
	if !Weight(p.Unit) {
		if units = volumes; high < 30-1e-6 {
			units = volumes[1:]
		}
	}
	for _, u := range units {
		a, b := low/Size(u.code), high/Size(u.code)
		off := u.off
		if b >= u.from {
			off = 0.06
		}
		fits := func(n float64) bool {
			r := u.round(n)
			return r >= u.least && math.Abs(r-n) <= off*n
		}
		if !fits(b) || !fits(a) {
			continue
		}
		return p.times(Size(p.Unit)/Size(u.code), u.code).rounded(u.round), true
	}
	return p, false
}

// NamesMetric reports whether a text has an amount in a metric weight or volume,
// such as "100 g" in a step. Lengths and temperatures don't count.
func (l *Language) NamesMetric(text string) bool {
	number := false
	for _, word := range strings.Fields(apart(digitThenLetter.ReplaceAllString(text, "$1 $2"))) {
		word = strings.ToLower(word)
		if number && Metric(l.units[unitKey(word)]) {
			return true
		}
		_, number = l.pack.Numbers[word]
		number = number || strings.ContainsAny(word, "0123456789¼½¾⅓⅔⅛⅜⅝⅞")
	}
	return false
}
