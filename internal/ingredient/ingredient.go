// Package ingredient splits a typed line such as "2 łyżki masła" into an
// amount, a unit and a name, and builds the line again from those parts.
// The words for units and numbers come from the translation files.
//
// A line that is not understood is never guessed at: it becomes a name
// without an amount, and reads exactly as it was typed.
package ingredient

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Units without a number.
const (
	ToTaste = "to_taste" // "sól do smaku"
	Some    = "some"     // "trochę oleju"
)

// units lists the unit codes that follow a number. A code must never change
// its meaning, because recipes are stored with it. Each has a translation
// "unit_<code>" with plural forms and may have "unit_<code>_also" with more
// spellings of the same word.
var units = []string{
	"g", "dag", "kg", "ml", "l", "cm",
	"tsp", "tbsp", "cup_250", "pinch", "handful",
	"piece", "clove", "slice", "bunch", "sprig",
	"can", "jar", "pack", "bag",
}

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

// Words is the part of the translations this package needs.
type Words interface {
	T(id string, kv ...any) string
	Plural(id string, count any, kv ...any) string
}

// Language splits and builds lines in one language.
type Language struct {
	words   Words
	units   map[string]string  // any form of a unit's name → code
	numbers map[string]float64 // "pół" → 0.5
	decimal string
	toTaste string
	some    string
	about   map[string]bool
	ranges  map[string]bool // "lub" in "1 lub 2"
	staples []string        // "sól": most kitchens have it
	joiners []string        // "i" in "sól i pieprz"

	leading, trailing *regexp.Regexp
}

// New prepares the words of one language.
func New(w Words) *Language {
	l := &Language{
		words:   w,
		units:   map[string]string{},
		numbers: map[string]float64{},
		about:   map[string]bool{},
		ranges:  map[string]bool{},
		decimal: w.T("decimal_separator"),
		toTaste: w.T("unit_to_taste"),
		some:    w.T("unit_some"),
		staples: list(w.T("staple_words")),
		joiners: list(w.T("staple_joiners")),
	}
	for _, code := range units {
		for _, count := range []any{1, 2, 5, "1.5"} {
			l.units[strings.ToLower(w.Plural("unit_"+code, count))] = code
		}
		for _, form := range list(w.T("unit_" + code + "_also")) {
			l.units[form] = code
		}
	}
	for _, pair := range list(w.T("number_words")) {
		word, value, _ := strings.Cut(pair, "=")
		if n, err := strconv.ParseFloat(value, 64); err == nil {
			l.numbers[word] = n
		}
	}
	for _, word := range list(w.T("about_words")) {
		l.about[word] = true
	}
	between := `\s*[-–—]\s*`
	for _, word := range list(w.T("range_words")) {
		l.ranges[word] = true
		between += `|\s+(?i:` + regexp.QuoteMeta(word) + `)\s+`
	}
	l.leading = regexp.MustCompile(`^(` + number + `)(?:(?:` + between + `)(` + number + `))?`)
	l.trailing = regexp.MustCompile(`^(.*?\pL.*?)(\s*[:–—]\s*|\s+-\s*|,?\s+)(` + number + `(?:(?:` + between + `)` + number + `)?)\s*(\pL+\.?)?$`)
	return l
}

// list splits a comma-separated translation. "-" stands for an empty list.
func list(s string) []string {
	var out []string
	for item := range strings.SplitSeq(s, ",") {
		if item = strings.ToLower(strings.TrimSpace(item)); item != "" && item != "-" {
			out = append(out, item)
		}
	}
	return out
}

// number matches "2", "1,5", "1/2", "1 1/2" and "1½". A space groups
// thousands only after one or two digits, as in "1 500 g": in "mąka typ 450
// 300 g" the first number belongs to the name.
const number = `(?:[1-9]\d?(?:[ \x{00a0}]\d{3})+|\d+\s+\d+/\d+|\d+/\d+|\d+[.,]\d+|\d*\s?[¼½¾⅓⅔⅛⅜⅝⅞]|\d+)`

var brackets = regexp.MustCompile(`\s*\(([^()]+)\)`)

var fractions = []struct {
	sign  string
	value float64
}{
	{"¼", 1.0 / 4}, {"½", 1.0 / 2}, {"¾", 3.0 / 4}, {"⅓", 1.0 / 3}, {"⅔", 2.0 / 3},
	{"⅛", 1.0 / 8}, {"⅜", 3.0 / 8}, {"⅝", 5.0 / 8}, {"⅞", 7.0 / 8},
}

// Parse splits one line.
func (l *Language) Parse(line string) Parts {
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

	if rest, ok := cutSuffixFold(text, l.toTaste); ok {
		p.Unit, p.Name = ToTaste, strings.TrimRight(rest, " ,-–:")
		return orWhole(p, whole)
	}
	if rest, ok := cutPrefixFold(text, l.some); ok {
		p.Unit, p.NameAfterAmount = Some, rest
		return orWhole(p, whole)
	}

	// "ok. 200 g mąki"
	if first, rest, ok := strings.Cut(text, " "); ok && l.about[strings.ToLower(first)] {
		if p.Remark == "" {
			p.Remark = strings.ToLower(first)
			text = strings.TrimSpace(rest)
		} else {
			return whole
		}
	}

	if amount, upper, rest, ok := l.cutAmount(text); ok {
		p.Amount, p.AmountMax = amount, upper
		p.Unit, rest = l.cutUnit(rest)
		p.NameAfterAmount = rest
		return orWhole(p, whole)
	}
	// "szklanka mleka" means one.
	if unit, rest := l.cutUnit(text); unit != "" && !decimalUnits[unit] && rest != "" {
		one := 1.0
		p.Amount, p.Unit, p.NameAfterAmount = &one, unit, rest
		return orWhole(p, whole)
	}
	// "mąka pszenna 500 g", "jajka: 3". A bare number needs a separator,
	// because in "mąka typ 500" it belongs to the name.
	if m := l.trailing.FindStringSubmatch(text); m != nil {
		amount, upper, _, _ := l.cutAmount(m[3])
		unit, known := l.units[unitKey(m[4])]
		separated := strings.ContainsAny(m[2], ":–—-")
		if amount != nil && (known || (m[4] == "" && separated)) {
			p.Amount, p.AmountMax, p.Unit, p.Name = amount, upper, unit, strings.TrimSpace(m[1])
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
		if l.Parse(line).Unit != "" {
			n++
		}
	}
	return n
}

// orWhole falls back to the line as typed when nothing is left as a name.
func orWhole(p, whole Parts) Parts {
	if p.Name == "" && p.NameAfterAmount == "" {
		return whole
	}
	return p
}

// cutAmount reads a number or a range from the start of s.
func (l *Language) cutAmount(s string) (amount, upper *float64, rest string, ok bool) {
	s = l.inDigits(s)
	m := l.leading.FindStringSubmatch(s)
	if m == nil {
		return nil, nil, s, false
	}
	a, okA := parseNumber(m[1])
	if !okA {
		return nil, nil, s, false
	}
	rest = s[len(m[0]):]
	// "3,2% śmietanka", "2x400 g", "1/2/3": a number, but not an amount.
	if rest != "" && strings.ContainsAny(rest[:1], "%/.,:x×*+°") || strings.HasPrefix(strings.TrimSpace(rest), "x ") || strings.HasPrefix(strings.TrimSpace(rest), "×") {
		return nil, nil, s, false
	}
	if m[2] != "" {
		b, okB := parseNumber(m[2])
		if !okB || b <= a {
			return nil, nil, s, false
		}
		upper = &b
	}
	return &a, upper, strings.TrimSpace(rest), true
}

// inDigits writes the numbers at the start of s in digits: "dwie lub trzy
// łyżki" becomes "2 lub 3 łyżki".
func (l *Language) inDigits(s string) string {
	words := strings.Split(s, " ")
	if len(words) < 2 {
		return s
	}
	digits := func(i int) {
		if n, ok := l.numbers[strings.ToLower(words[i])]; ok {
			words[i] = strconv.FormatFloat(n, 'f', -1, 64)
		}
	}
	digits(0)
	if len(words) > 3 && l.ranges[strings.ToLower(words[1])] {
		digits(2)
	}
	return strings.Join(words, " ")
}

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

// cutUnit reads a unit from the start of s.
func (l *Language) cutUnit(s string) (code, rest string) {
	first, tail, _ := strings.Cut(s, " ")
	if code, ok := l.units[unitKey(first)]; ok {
		return code, strings.TrimSpace(tail)
	}
	return "", s
}

func unitKey(word string) string { return strings.ToLower(strings.TrimRight(word, ".")) }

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

// String is the whole line as text, as it appears in the form.
func (l *Language) String(p Parts) string {
	line := l.Format(p)
	if line.Remark != "" {
		line.Remark = "(" + line.Remark + ")"
	}
	return strings.Join(strings.Fields(line.Before+" "+line.Amount+" "+line.After+" "+line.Remark), " ")
}

func (l *Language) amount(p Parts) string {
	switch {
	case p.Unit == ToTaste:
		return l.toTaste
	case p.Unit == Some:
		return l.some
	case p.Amount == nil:
		return ""
	}
	text, counted := l.number(*p.Amount, p.Unit), *p.Amount
	if p.AmountMax != nil {
		text, counted = text+"–"+l.number(*p.AmountMax, p.Unit), *p.AmountMax
	}
	if p.Unit == "" {
		return text
	}
	return text + "\u00a0" + l.words.Plural("unit_"+p.Unit, pluralCount(counted))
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
	return strings.Replace(s, ".", l.decimal, 1)
}
