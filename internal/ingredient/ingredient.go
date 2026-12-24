// Package ingredient splits a typed line such as "2 łyżki masła" into an
// amount, a unit and a name, and builds the line again from those parts.
// The words for units and numbers come from package lang.
//
// A line that is not understood is never guessed at: it becomes a name
// without an amount, and reads exactly as it was typed.
package ingredient

import (
	"cmp"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/TZdybel/dogear/internal/lang"
)

// Units without a number.
const (
	ToTaste = "to_taste" // "sól do smaku"
	Some    = "some"     // "trochę oleju"
)

// units lists the unit codes that follow a number. A code must never change
// its meaning, because recipes are stored with it. Every language has words
// for each of them.
var units = []string{
	"g", "dag", "kg", "ml", "l", "cm",
	"tsp", "tbsp", "cup_250", "pinch", "handful",
	"piece", "clove", "slice", "bunch", "sprig",
	"can", "jar", "pack", "bag",
}

// MaxLine is how many characters a line can have in the form.
const MaxLine = 300

// packages are the units that can have a size, as in "one 400 g can of beans".
var packages = []string{"can", "jar", "pack", "bag"}

// Known reports whether unit is a code that lines can be built with.
func Known(unit string) bool {
	return unit == "" || unit == ToTaste || unit == Some || slices.Contains(units, unit)
}

// decimalUnits show "1,5 kg". All others show "1½ łyżki".
var decimalUnits = map[string]bool{"g": true, "dag": true, "kg": true, "ml": true, "l": true, "cm": true}

// Parts is an ingredient as it is stored. The JSON names are those of drafts
// in the database: don't rename them.
type Parts struct {
	Amount    *float64 `json:"amount,omitempty"`
	AmountMax *float64 `json:"amount_max,omitempty"` // upper bound, as in "1-2"
	Unit      string   `json:"unit,omitempty"`       // a unit code, or "" for none
	// Name is the basic form ("masło") and NameAfterAmount the form that
	// follows an amount ("masła"). A form that is not known is empty.
	Name            string `json:"name,omitempty"`
	NameAfterAmount string `json:"name_after_amount,omitempty"`
	Remark          string `json:"remark,omitempty"`
	Original        string `json:"original"` // the wording the parts came from
}

// Language splits and builds lines in one language.
type Language struct {
	pack *lang.Pack
	cups CupWeight
	// Any form of a unit's name → its code, also one of converted, and any
	// form of a word such as "czubata" → its key.
	units, fills map[string]string
	longest      int // how many words the name of a unit has at most
	kinds        map[string]kindForms
	states       map[string]string

	leading, trailing, sized *regexp.Regexp
	// mixed is "1 and 1/2" at the start of a text, and ranged the first half of
	// a range.
	mixed, ranged *regexp.Regexp
}

// New prepares the words of one language.
func New(pack *lang.Pack, cups CupWeight) *Language {
	l := &Language{pack: pack, cups: cups, units: map[string]string{}, fills: map[string]string{}, kinds: readKinds(pack.Kinds), states: readStates(pack.States)}
	// If both cups have the same word, as in English, it means the later one
	// here: the cup from the USA.
	for _, code := range slices.Concat(units, converted) {
		unit := pack.Units[code]
		for _, form := range append(formsOf(unit.Forms), unit.Also...) {
			l.units[unitKey(form)] = code
			l.longest = max(l.longest, len(strings.Fields(form)))
		}
	}
	for key, fill := range pack.Fills {
		for _, form := range formsOf(fill) {
			l.fills[strings.ToLower(form)] = key
		}
	}
	between := `\s*[-–—]\s*`
	for _, word := range pack.Ranges {
		between += `|\s+(?i:` + regexp.QuoteMeta(word) + `)\s+`
	}
	var wholes []string
	for word, n := range pack.Numbers {
		if n >= 1 && n == math.Trunc(n) {
			wholes = append(wholes, word)
		}
	}
	whole, joiner := `[1-9]\d?|`+oneOf(wholes), `\s+`+oneOf(pack.FractionJoiners)+`\s+`
	fraction := belowOne + `|` + oneOf(slices.Collect(maps.Keys(pack.FractionWords)))
	l.mixed = regexp.MustCompile(`^(` + whole + `)` + joiner + `(` + fraction + `)`)
	l.ranged = regexp.MustCompile(`^(?:` + number + `|` + oneOf(slices.Collect(maps.Keys(pack.Numbers))) + `)(?:` + between + `)`)
	atEnd := `(?:(?:` + whole + `)` + joiner + `(?:` + fraction + `)|` + number + `)`
	l.leading = regexp.MustCompile(`^(` + number + `)(?:(?:` + between + `)(` + number + `))?`)
	l.trailing = regexp.MustCompile(`^(.*?\pL.*?)(\s*[:–—]\s*|\s+-\s*|,?\s+)(` + atEnd + `(?:(?:` + between + `)` + atEnd + `)?)\s*(\pL+\.?(?: \pL+\.?)*)?$`)
	l.sized = regexp.MustCompile(`^(` + count + `)(?:(?:` + between + `)(` + count + `))?\s+(` + number + `)(?:\s*|-)(\pL.*)$`)
	return l
}

// oneOf is a pattern for any of these words, or for nothing at all if there are
// none. Of two that begin alike, it finds the longer one.
func oneOf(words []string) string {
	if len(words) == 0 {
		return `[^\s\S]`
	}
	words = slices.SortedFunc(slices.Values(words), func(a, b string) int { return cmp.Or(len(b)-len(a), strings.Compare(a, b)) })
	for i, word := range words {
		words[i] = regexp.QuoteMeta(word)
	}
	return `(?i:` + strings.Join(words, "|") + `)`
}

// formsOf lists the forms that a word has.
func formsOf(f lang.Forms) []string {
	return slices.DeleteFunc([]string{f.One, f.Few, f.Many, f.Other}, func(form string) bool { return form == "" })
}

// number matches "2", "1,5", "1/2", "1 1/2" and "1½". A space groups
// thousands only after one or two digits, as in "1 500 g": in "mąka typ 450
// 300 g" the first number belongs to the name.
const number = `(?:[1-9]\d?(?:[ \x{00a0}]\d{3})+|\d+\s+\d+/\d+|\d+/\d+|\d+[.,]\d+|\d*\s?[¼½¾⅓⅔⅛⅜⅝⅞]|\d+)`

// belowOne matches the fractions that can follow a whole number: "1/2", but not
// "3/2".
const belowOne = `1/(?:1\d|[2-9])|2/[3-9]|3/[4-9]|4/[5-9]|5/[6-9]|6/[7-9]|7/[89]|8/9|[¼½¾⅓⅔⅛⅜⅝⅞]`

// count is a number of packages. A size can follow it, so "1 400" is not one.
const count = `(?:\d{1,2}\s+\d+/\d+|\d+/\d+|\d{0,2}\s?[¼½¾⅓⅔⅛⅜⅝⅞]|\d{1,2})`

var brackets = regexp.MustCompile(`\s*\(([^()]+)\)`)

var fractions = []struct {
	sign  string
	value float64
}{
	{"¼", 1.0 / 4}, {"½", 1.0 / 2}, {"¾", 3.0 / 4}, {"⅓", 1.0 / 3}, {"⅔", 2.0 / 3},
	{"⅛", 1.0 / 8}, {"⅜", 3.0 / 8}, {"⅝", 5.0 / 8}, {"⅞", 7.0 / 8},
}

// Parse splits one line. Amounts in ounces, pounds and US cups are converted.
// A line of which only a part would be understood stays as it is typed.
func (l *Language) Parse(line string) Parts {
	p := l.read(line)
	if l.halfRead(p) {
		return Parts{Name: p.Original, Original: p.Original}
	}
	return l.stored(p)
}

// read splits one line and keeps the unit that it has, also if it is one of
// converted.
func (l *Language) read(line string) Parts {
	original := strings.Join(strings.Fields(line), " ")
	whole := Parts{Name: original, Original: original}
	text := strings.TrimRight(original, " ,;")
	if text == "" {
		return whole
	}
	p := Parts{Original: original}

	// One remark in brackets: "2 cebule (duże)".
	if found := brackets.FindAllStringSubmatchIndex(text, -1); len(found) == 1 {
		m := found[0]
		p.Remark = strings.TrimSpace(text[m[2]:m[3]])
		text = strings.TrimSpace(text[:m[0]] + text[m[1]:])
	}

	if rest, ok := cutSuffixFold(text, l.pack.ToTaste); ok {
		p.Unit, p.Name = ToTaste, strings.TrimRight(rest, " ,-–:")
		return orWhole(p, whole)
	}
	if rest, ok := cutPrefixFold(text, l.pack.Some); ok {
		p.Unit, p.NameAfterAmount = Some, rest
		return orWhole(p, whole)
	}

	// "ok. 200 g mąki"
	if first, rest, ok := strings.Cut(text, " "); ok && slices.Contains(l.pack.About, strings.ToLower(first)) {
		about := strings.ToLower(first)
		if parts := l.Remark(p.Remark); len(parts) > 0 {
			// "ok. 300 g mąki (2 szklanki)": the page says "ok. 2 szklanki".
			last := &parts[len(parts)-1]
			if m, ok := l.readMeasure(last.Text); !ok || !Cup(m.Unit) {
				return whole
			} else if m.about == "" {
				last.Text = about + " " + last.Text
			}
			about = JoinRemark(parts)
		}
		p.Remark, text = about, strings.TrimSpace(rest)
	}

	if packages, size, ok := l.cutPackages(text); ok {
		if utf8.RuneCountInString(original)+len(" ()") > MaxLine {
			return whole // the brackets need room
		}
		p.Amount, p.AmountMax, p.Unit, p.NameAfterAmount = packages.Amount, packages.AmountMax, packages.Unit, packages.NameAfterAmount
		p.Remark = AddRemark(p.Remark, size)
		return p
	}
	if amount, upper, rest, ok := l.cutAmount(text); ok {
		p.Amount, p.AmountMax = amount, upper
		p.Unit, rest = l.cutUnit(l.skipArticle(rest)) // "half a cup of milk"
		if more, upper, after, ok := l.cutAmount(rest); ok && upper == nil {
			if unit, name := l.cutUnit(after); p.addOunces(more, unit) {
				rest = name
			}
		}
		p.NameAfterAmount = rest
		return orWhole(p, whole)
	}
	if l.joins(text) {
		return whole
	}
	// "szklanka mleka" and "a pinch of salt" mean one. Where articles are
	// usual, "pound cake" without one is a cake.
	noun := l.skipArticle(text)
	if unit, rest := l.cutUnit(noun); unit != "" && rest != "" &&
		(noun != text || !decimalUnits[unit] && (len(l.pack.Articles) == 0 || !Weight(unit))) {
		one := 1.0
		p.Amount, p.Unit, p.NameAfterAmount = &one, unit, rest
		return orWhole(p, whole)
	}
	// "mąka pszenna 500 g", "jajka: 3". A bare number needs a separator,
	// because in "mąka typ 500" it belongs to the name.
	if m := l.trailing.FindStringSubmatch(text); m != nil {
		amount, upper, _, _ := l.cutAmount(strings.TrimSpace(m[3] + " " + m[4]))
		unit, known := l.units[unitKey(m[4])]
		separated := strings.ContainsAny(m[2], ":–—-")
		if amount != nil && (known || (m[4] == "" && separated)) {
			p.Name = strings.TrimSpace(m[1])
			// "beef 1 lb 4 oz", "flour 1 cup 2 tbsp"
			if first := l.read(p.Name); slices.Contains(converted, first.Unit) {
				if upper != nil || strings.Trim(m[2], " ,") != "" || !first.addOunces(amount, unit) {
					return whole
				}
				amount, unit, p.Name = first.Amount, first.Unit, first.Name
			}
			p.Amount, p.AmountMax, p.Unit = amount, upper, unit
			return orWhole(p, whole)
		}
	}
	p = Parts{Name: text, Remark: p.Remark, Original: original}
	if l.String(p) != text && l.String(p) != original {
		return whole
	}
	return orWhole(p, whole)
}

// Reads counts the lines whose unit this language knows. It tells in which
// language a recipe is written.
func (l *Language) Reads(lines []string) int {
	n := 0
	for _, line := range lines {
		// Other languages know the word "cup" too, but in their own recipes it
		// is a "szklanka amerykańska".
		if unit := l.read(line).Unit; unit != "" && (unit != "cup_us" || l.namesUSCup(line)) {
			n++
		}
	}
	return n
}

func (l *Language) namesUSCup(line string) bool {
	line = strings.ToLower(line)
	return slices.ContainsFunc(formsOf(l.pack.Units["cup_us"].Forms), func(form string) bool { return strings.Contains(line, strings.ToLower(form)) })
}

// addOunces adds the second half of "1 lb 4 oz". ok is false for everything
// else.
func (p *Parts) addOunces(more *float64, unit string) (ok bool) {
	if p.Unit != "lb" || unit != "oz" || p.AmountMax != nil {
		return false
	}
	ounces := *p.Amount*16 + *more
	p.Amount, p.Unit = &ounces, unit
	return true
}

// orWhole falls back to the line as typed when nothing is left as a name.
func orWhole(p, whole Parts) Parts {
	if p.Name == "" && p.NameAfterAmount == "" {
		return whole
	}
	return p
}

// cutPackages reads "one 400 g can of beans" and "1 14-ounce can tomatoes":
// how many of what, and the size of each as it was typed.
func (l *Language) cutPackages(typed string) (p Parts, size string, ok bool) {
	s := l.inDigits(typed)
	if first, rest, _ := strings.Cut(typed, " "); slices.Contains(l.pack.Articles, strings.ToLower(first)) {
		s = "1 " + rest // "a 14 oz can of tomatoes"
	}
	m := l.sized.FindStringSubmatchIndex(s)
	if m == nil {
		return p, "", false
	}
	number := s[m[6]:m[7]]
	// "1 1/2 lb" and "1 000 g" are one number, but "one 1/2 lb" is not.
	if len(number) > 1 && number[0] == '0' && number[1] >= '0' && number[1] <= '9' ||
		strings.ContainsAny(number, "/¼½¾⅓⅔⅛⅜⅝⅞") && strings.HasSuffix(l.leading.FindString(typed), number) {
		return p, "", false
	}
	each, rest := l.cutUnit(s[m[8]:])
	p.Unit, p.NameAfterAmount = l.cutUnit(rest)
	low, ok := parseNumber(s[m[2]:m[3]])
	if !ok || !Measured(each) || Spoon(each) || Cup(each) || !slices.Contains(packages, p.Unit) || p.NameAfterAmount == "" {
		return p, "", false
	}
	p.Amount = &low
	if m[4] >= 0 {
		high, ok := parseNumber(s[m[4]:m[5]])
		if !ok || high <= low {
			return p, "", false
		}
		p.AmountMax = &high
	}
	return p, strings.TrimSpace(strings.TrimSuffix(s[m[6]:], rest)), true
}

// joins reports whether the number at the start of s would be put together
// from a word and the digits after it: "one 500 g steak" is not 1500 g.
func (l *Language) joins(s string) bool {
	s = l.joined(s)
	m := l.leading.FindStringSubmatch(l.inDigits(s))
	if m == nil {
		return false
	}
	words := strings.Split(s, " ")
	inWords := func(i int) bool { _, ok := l.pack.Numbers[strings.ToLower(words[i])]; return ok }
	return inWords(0) && strings.Contains(m[1], " ") || len(words) > 2 && inWords(2) && strings.Contains(m[2], " ")
}

// skipArticle leaves out an article before a unit: "a cup of milk", but not
// "a few basil leaves".
func (l *Language) skipArticle(s string) string {
	if first, rest, ok := strings.Cut(s, " "); ok && slices.Contains(l.pack.Articles, strings.ToLower(first)) {
		if unit, _ := l.cutUnit(rest); unit != "" {
			return rest
		}
	}
	return s
}

// cutAmount reads a number or a range from the start of s.
func (l *Language) cutAmount(s string) (amount, upper *float64, rest string, ok bool) {
	if l.joins(s) {
		return nil, nil, s, false
	}
	s = l.inDigits(s)
	m := l.leading.FindStringSubmatch(s)
	if m == nil {
		return nil, nil, s, false
	}
	rest = s[len(m[0]):]
	unit, _ := l.cutUnit(strings.TrimSpace(rest))
	a, okA := parseNumber(l.ungroup(m[1], unit))
	if !okA {
		return nil, nil, s, false
	}
	// "3,2% śmietanka", "2x400 g", "1/2/3": a number, but not an amount.
	if rest != "" && strings.ContainsAny(rest[:1], "%/.,:x×*+°") || strings.HasPrefix(strings.TrimSpace(rest), "x ") || strings.HasPrefix(strings.TrimSpace(rest), "×") {
		return nil, nil, s, false
	}
	if m[2] != "" {
		b, okB := parseNumber(l.ungroup(m[2], unit))
		if !okB || b <= a {
			return nil, nil, s, false
		}
		upper = &b
	}
	return &a, upper, strings.TrimSpace(rest), true
}

var grouped = regexp.MustCompile(`^([1-9]\d{0,2})[.,](\d{3})$`)

// ungroup reads "1,000 g" as a thousand where the decimal sign is a point, and
// "1.000 g" where it is a comma. Only grams and millilitres group thousands:
// "1.250 kg" is a decimal, whatever the language.
func (l *Language) ungroup(n, unit string) string {
	if (unit == "g" || unit == "ml") && !strings.Contains(n, l.pack.Decimal) {
		return grouped.ReplaceAllString(n, "$1$2")
	}
	return n
}

// inDigits writes the numbers at the start of s in digits: "dwie lub trzy
// łyżki" becomes "2 lub 3 łyżki".
func (l *Language) inDigits(s string) string {
	s = l.joined(s)
	words := strings.Split(s, " ")
	if len(words) < 2 {
		return s
	}
	digits := func(i int) {
		if n, ok := l.pack.Numbers[strings.ToLower(words[i])]; ok {
			words[i] = strconv.FormatFloat(n, 'f', -1, 64)
		}
	}
	digits(0)
	if len(words) > 3 && slices.Contains(l.pack.Ranges, strings.ToLower(words[1])) {
		digits(2)
	}
	return strings.Join(words, " ")
}

// joined writes a whole number and a fraction after it as one number: "1 and 1/2
// cups" and "one and a half cups" become "1½ cups". In a range, both can be such.
func (l *Language) joined(s string) string {
	s = l.joinedAtStart(s)
	first := l.ranged.FindString(s)
	return first + l.joinedAtStart(s[len(first):])
}

func (l *Language) joinedAtStart(s string) string {
	m := l.mixed.FindStringSubmatch(s)
	if m == nil {
		return s
	}
	rest := s[len(m[0]):]
	whole, inWords := l.pack.Numbers[strings.ToLower(m[1])]
	if !inWords {
		whole, _ = parseNumber(m[1])
	}
	part, inWords := l.pack.FractionWords[strings.ToLower(m[2])]
	if !inWords {
		part, _ = parseNumber(m[2])
	}
	// "1 and 1/2cups", but not "1 and halfway".
	glued := !inWords && startsWord.MatchString(rest)
	if !glued && !endsNumber.MatchString(rest) {
		return s
	}
	return l.number(whole+part, "") + rest
}

var (
	// endsNumber matches what can follow a fraction. In "1 and 1/2-inch pieces" it
	// is a size.
	endsNumber = regexp.MustCompile(`^(?:$|\s|[-–—]\s*\d)`)
	startsWord = regexp.MustCompile(`^\pL`)
)

func parseNumber(s string) (float64, bool) {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\u00a0", " "))
	for _, f := range fractions {
		if head, ok := strings.CutSuffix(s, f.sign); ok {
			if head = strings.TrimSpace(head); head == "" {
				return f.value, true
			}
			n, err := strconv.Atoi(head)
			return float64(n) + f.value, err == nil
		}
	}
	if head, below, ok := strings.Cut(s, "/"); ok {
		var whole float64
		if w, above, mixed := strings.Cut(head, " "); mixed {
			n, err := strconv.Atoi(w)
			if err != nil {
				return 0, false
			}
			whole, head = float64(n), strings.TrimSpace(above)
		}
		a, errA := strconv.Atoi(head)
		b, errB := strconv.Atoi(below)
		if errA != nil || errB != nil || b == 0 {
			return 0, false
		}
		return whole + float64(a)/float64(b), true
	}
	s = strings.ReplaceAll(strings.ReplaceAll(s, " ", ""), ",", ".")
	n, err := strconv.ParseFloat(s, 64)
	return n, err == nil && n < 1e6
}

// cutUnit reads a unit from the start of s, and a word such as "of" after it.
func (l *Language) cutUnit(s string) (code, rest string) {
	code, rest = l.unitAt(s)
	// In "uncje płynu/125 ml", a sign has hidden the second word.
	if whole, _ := l.unitAt(apart(s)); whole != code && slices.Contains(converted, whole) {
		return "", s
	}
	return code, rest
}

// unitAt is cutUnit for a unit that ends at a space or a comma.
func (l *Language) unitAt(s string) (code, rest string) {
	words := strings.Split(s, " ")
	for n := min(l.longest, len(words)); n > 0; n-- {
		word, sign := strings.CutSuffix(strings.Join(words[:n], " "), ",")
		code, ok := l.units[unitKey(word)]
		if !ok || sign && !slices.Contains(converted, code) { // "1 lb, 4 oz beef"
			continue
		}
		words = words[n:]
		if len(words) > 1 && slices.Contains(l.pack.OfWords, strings.ToLower(words[0])) {
			words = words[1:]
		}
		return code, strings.TrimSpace(strings.Join(words, " "))
	}
	return "", s
}

// unitKey is how the name of a unit is looked up. It ignores the dots of
// "szkl." and "fl. oz.".
func unitKey(words string) string { return strings.ToLower(strings.ReplaceAll(words, ".", "")) }

func cutPrefixFold(s, prefix string) (string, bool) {
	if len(s) > len(prefix) && strings.EqualFold(s[:len(prefix)], prefix) && s[len(prefix)] == ' ' {
		return strings.TrimSpace(s[len(prefix):]), true
	}
	return s, false
}

func cutSuffixFold(s, suffix string) (string, bool) {
	at := len(s) - len(suffix)
	if at > 0 && strings.EqualFold(s[at:], suffix) && s[at-1] == ' ' {
		return strings.TrimSpace(s[:at]), true
	}
	return s, false
}

// Line is an ingredient ready to be shown, with its amount set apart:
// "2 łyżki" before "masła", or after "mąka pszenna".
type Line struct {
	Before string
	Amount string
	After  string
	Remark string
}

// Format builds the line from its parts.
func (l *Language) Format(p Parts) Line {
	line := Line{Amount: l.amount(p), Remark: p.Remark}
	switch {
	case p.NameAfterAmount != "":
		line.After = p.NameAfterAmount
	case p.Unit == Some, p.Amount == nil && p.Unit != ToTaste:
		line.After = p.Name
	case p.Unit == "":
		line.Before = p.Name + ":"
	default:
		line.Before = p.Name
	}
	if p.Unit == ToTaste && line.Before == "" {
		line.Before, line.After = line.After, ""
	}
	return line
}

// String is the whole line as text.
func (l *Language) String(p Parts) string { return l.Format(p).text() }

// Typed is String with a plain hyphen in a range, as people type it. Other programs
// read "2-3", but not always "2–3".
func (l *Language) Typed(p Parts) string {
	line := l.Format(p)
	line.Amount = strings.ReplaceAll(line.Amount, "–", "-")
	return line.text()
}

func (line Line) text() string {
	if line.Remark != "" {
		line.Remark = "(" + line.Remark + ")"
	}
	return strings.Join(strings.Fields(line.Before+" "+line.Amount+" "+line.After+" "+line.Remark), " ")
}

func (l *Language) amount(p Parts) string {
	switch {
	case p.Unit == ToTaste:
		return l.pack.ToTaste
	case p.Unit == Some:
		return l.pack.Some
	case p.Amount == nil:
		return ""
	}
	text := l.number(*p.Amount, p.Unit)
	if p.AmountMax != nil {
		text += "–" + l.number(*p.AmountMax, p.Unit)
	}
	if p.Unit == "" {
		return text
	}
	return text + "\u00a0" + l.pack.Unit(p.Unit, counted(p))
}

func (l *Language) number(n float64, unit string) string {
	if !decimalUnits[unit] {
		whole, part := math.Modf(n)
		for _, f := range fractions {
			if math.Abs(part-f.value) < 0.005 {
				if whole == 0 {
					return f.sign
				}
				return strconv.Itoa(int(whole)) + f.sign
			}
		}
	}
	s := strconv.FormatFloat(math.Round(n*1000)/1000, 'f', -1, 64)
	return strings.Replace(s, ".", l.pack.Decimal, 1)
}
