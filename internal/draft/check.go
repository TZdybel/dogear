package draft

import (
	"cmp"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/TZdybel/dogear/internal/ai"
	"github.com/TZdybel/dogear/internal/ingredient"
)

// unitWords are the words for units in recipes, by our code. A star stands
// for any ending. Symbols of metric units are the same everywhere; for the
// rest, Polish, English and German are known.
var unitWords = map[string]string{
	"g":       "g gr gram*",
	"dag":     "dag dkg deko dekagram*",
	"kg":      "kg kilo kilogram*",
	"ml":      "ml mililit* millilit*",
	"l":       "l litr* liter* litre*",
	"cm":      "cm centymetr* centimet*",
	"tsp":     "łyżeczk* łyżeczek łyżeczce łyżecz tsp tsps teaspoon* tl teelöffel*",
	"tbsp":    "łyżka łyżki łyżkę łyżką łyżek łyżce łyżk łyż tbsp tbsps tbs tablespoon* el esslöffel*",
	"cup_250": "szklan* szkl",
	ai.CupUS:  "cup cups",
	ai.Ounce:  "oz ounce* uncj*",
	ai.Pound:  "lb lbs pound* funt*",
	"pinch":   "szczypt* pinch* prise*",
	"handful": "garść garści* handful*",
	"clove":   "ząb* clove* zehe*",
	"slice":   "plast* slice* scheibe*",
	"bunch":   "pęcz* bunch* bund",
	"sprig":   "gałąz* sprig*",
	"can":     "pusz* can cans tin tins dose*",
	"jar":     "słoi* jar jars",
	"pack":    "opak* paczk* paczek pack* kostk* kostek",
	"bag":     "toreb* bag bags",
	ai.Piece:  "szt sztuk* pc pcs piece* stück*",
}

// numberWords are numbers that recipes write out. "a" and "an" are not
// here: they are too common to prove an amount.
var numberWords = map[string]float64{
	"pół": 0.5, "połowa": 0.5, "połowę": 0.5, "połówka": 0.5, "półtora": 1.5, "półtorej": 1.5, "ćwierć": 0.25,
	"jeden": 1, "jedna": 1, "jedną": 1, "jedno": 1, "dwa": 2, "dwie": 2, "trzy": 3, "cztery": 4, "pięć": 5, "sześć": 6, "osiem": 8, "dziesięć": 10,
	"half": 0.5, "quarter": 0.25, "one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "eight": 8, "ten": 10,
	"halbe": 0.5, "ein": 1, "eine": 1, "zwei": 2, "drei": 3, "vier": 4, "fünf": 5, "sechs": 6,
}

// fractionWords are the fractions that recipes write out after a whole number:
// "one and a half cups", "2 i pół szklanki".
var fractionWords = map[string]string{
	"half": "1/2", "a half": "1/2", "one half": "1/2", "one-half": "1/2", "quarter": "1/4", "a quarter": "1/4", "one quarter": "1/4", "one-quarter": "1/4",
	"three quarters": "3/4", "three-quarters": "3/4", "a third": "1/3", "one third": "1/3", "one-third": "1/3", "two thirds": "2/3", "two-thirds": "2/3",
	"pół": "1/2", "ćwierć": "1/4", "jedna czwarta": "1/4", "trzy czwarte": "3/4", "jedna trzecia": "1/3", "dwie trzecie": "2/3",
	"halbe": "1/2", "eine halbe": "1/2", "ein halber": "1/2", "ein halbes": "1/2",
}

var signs = map[string]float64{
	"¼": 1.0 / 4, "½": 1.0 / 2, "¾": 3.0 / 4, "⅓": 1.0 / 3, "⅔": 2.0 / 3, "⅛": 1.0 / 8, "⅜": 3.0 / 8, "⅝": 5.0 / 8, "⅞": 7.0 / 8,
}

const (
	digits = `\d{1,2}(?: \d{3})+|\d+ \d+/\d+|\d+/\d+|\d+[.,]\d+|\d* ?[¼½¾⅓⅔⅛⅜⅝⅞]|\d+`
	dash   = ` ?- ?| do | to | lub | or | albo | bis `
)

// minutesIn returns every time that a text names, in minutes. A number
// without a unit could be minutes as well.
func minutesIn(text string) map[int]bool {
	out := map[int]bool{}
	for _, m := range anyNumber.FindAllString(text, -1) {
		out[int(math.Round(number(m)))] = true
	}
	for _, m := range hoursInText.FindAllStringSubmatch(text, -1) {
		hours, minutes := number(m[1]), number(m[2])
		out[int(math.Round(hours*60))], out[int(math.Round(hours*60+minutes))] = true, true
	}
	for words, minutes := range map[string]int{"godzinę": 60, "an hour": 60, "pół godziny": 30, "half an hour": 30, "półtorej godziny": 90, "kwadrans": 15} {
		if strings.Contains(text, words) {
			out[minutes] = true
		}
	}
	return out
}

var (
	whole1      = regexp.MustCompile(`(?:^| )(?:cał[yaąe]|whole|ganze[rs]?) `)
	hoursInText = regexp.MustCompile(`(\d+(?:[.,]\d+)?) ?(?:godz\pL*|hours?|hrs?|stunden?|std|h)(?:\.? ?(?:i |and |und )?(\d+))?(?:\PL|m|$)`)
	// A number or a range, perhaps "2x" before it, and the word after it.
	amountInText = regexp.MustCompile(`(?:(\d+) ?[x×*] ?)?(` + digits + `)(?:(?:` + dash + `)(` + digits + `))?(?: ?(fl\.? ?oz|fluid ounces?|\pL+))?(?: (\pL+))?`)
	dashes       = strings.NewReplacer("–", "-", "—", "-", "−", "-", "\u00a0", " ", "⁄", "/")
)

var (
	// A whole number, a joining word and a fraction: "1 and 1/2", "dwie i pół". The
	// "2" of "1/2 and 1/2" is no whole number.
	mixedNumber = regexp.MustCompile(`(?:^|[ (\["„”~:;×*-])([1-9]\d?|` + wholeWords() + `) (?:and|i|und|&) (\d+/\d+|[¼½¾⅓⅔⅛⅜⅝⅞]|` + oneOf(slices.Collect(maps.Keys(fractionWords))) + `)`)
	// What can follow it. In "1 and 1/2-inch pieces" it is a size.
	endsNumber = regexp.MustCompile(`^(?:$|[ .,;:!?)\]]|-\d)`)
	startsWord = regexp.MustCompile(`^\pL`)
)

// wholeWords is a pattern for the whole numbers in words.
func wholeWords() string {
	var words []string
	for _, known := range []map[string]float64{numberWords, values} {
		for word, n := range known {
			if n >= 1 && n == math.Trunc(n) {
				words = append(words, word)
			}
		}
	}
	return oneOf(words)
}

// oneOf is a pattern for any of these words. Of two that begin alike, it finds
// the longer one.
func oneOf(words []string) string {
	slices.SortFunc(words, func(a, b string) int { return cmp.Or(len(b)-len(a), strings.Compare(a, b)) })
	return `(?:` + strings.Join(words, "|") + `)`
}

// joined takes the joining words out of a readable text: "1 and 1/2 cups" becomes
// "1 1/2 cups", and "one and a half cups" becomes "one 1/2 cups".
func joined(s string) string {
	var out strings.Builder
	end := 0
	for _, m := range mixedNumber.FindAllStringSubmatchIndex(s, -1) {
		part, rest := s[m[4]:m[5]], s[m[1]:]
		digits, inWords := fractionWords[part]
		if !inWords {
			digits = part
		}
		// "1 and 1/2cups", but not "1 and halfway".
		glued := !inWords && startsWord.MatchString(rest)
		if n := number(digits); n > 0 && n < 1 && (glued || endsNumber.MatchString(rest)) {
			out.WriteString(s[end:m[3]] + " " + digits)
			end = m[1]
		}
	}
	return out.String() + s[end:]
}

// readable is the form of a text in which amounts are looked for.
func readable(s string) string {
	return strings.Join(strings.Fields(dashes.Replace(strings.ToLower(s))), " ")
}

// check looks for an amount in the text it is said to come from. If it is
// there, it returns the unit the author wrote.
func check(p ingredient.Parts, unit, source string) (string, bool) {
	// The line the AI quotes, or everything if it did not quote exactly.
	where := readable(p.Original)
	at := strings.Index(source, where)
	quoted := where != "" && at >= 0
	if !quoted {
		where = source
	} else if !strings.ContainsFunc(where, unicode.IsDigit) && unitIn(where) == "" {
		where = heading(source[:at]) + " " + where
	}
	where = inNumbers(where)

	other := ""
	var lowThere, highThere bool
	for _, m := range amountInText.FindAllStringSubmatch(where, -1) {
		// "1 czubata łyżeczka", "6 large cloves"
		found := first(unitOf(m[4]), unitOf(m[5]))
		low, high := number(ungroup(m[2], found)), number(ungroup(m[3], found))
		if times := number(m[1]); times > 0 && !same(low, *p.Amount) {
			low *= times
		}
		if p.AmountMax != nil {
			// Also "1 large or 2 small onions", if it is all in one line.
			lowThere = lowThere || quoted && same(low, *p.Amount)
			highThere = highThere || quoted && same(low, *p.AmountMax)
			if (!lowThere || !highThere) && (!same(low, *p.Amount) || !same(high, *p.AmountMax)) {
				continue
			}
		} else if !same(low, *p.Amount) && !same(high, *p.Amount) {
			continue
		}
		switch {
		case found == unit:
			return unit, true
		case found != "":
			other = found
		case !metric(unit):
			// "3 jajka", or a spoon in a language we don't know.
			other = first(other, unit)
		}
	}
	if other != "" {
		return other, true
	}
	// "łyżka oliwy" and "cały zaczyn" mean one.
	if *p.Amount == 1 && p.AmountMax == nil && quoted && (unitIn(where) == unit || unit == ai.Piece && whole1.MatchString(where)) {
		return unit, true
	}
	return "", false
}

// inNumbers writes the number words of a readable text in digits.
func inNumbers(s string) string {
	s = joined(s)
	for word, n := range numberWords {
		if strings.Contains(s, word) {
			s = replaceWord(s, word, strconv.FormatFloat(n, 'f', -1, 64))
		}
	}
	return s
}

// heading is what stands before the last colon, if no other amount comes in
// between: "a teaspoon each: salt, pepper".
func heading(before string) string {
	before = joined(before[max(0, len(before)-200):])
	colon := strings.LastIndex(before, ":")
	if colon < 0 || strings.ContainsFunc(before[colon:], unicode.IsDigit) {
		return ""
	}
	words := strings.Fields(strings.ToValidUTF8(before[:colon], ""))
	return strings.Join(words[max(0, len(words)-4):], " ")
}

// unitIn returns the first unit named in a text.
func unitIn(s string) string {
	for word := range strings.FieldsFuncSeq(s, func(r rune) bool { return strings.ContainsRune(" .,;:()-/", r) }) {
		if u := unitOf(word); u != "" {
			return u
		}
	}
	return ""
}

func metric(unit string) bool {
	switch unit {
	case "g", "dag", "kg", "ml", "l", "cm", ai.Ounce, ai.Pound, ai.FlOunce:
		return true
	}
	return false
}

// unitOf returns the code for a word, or "".
func unitOf(word string) string {
	if word == "" {
		return ""
	}
	if strings.HasPrefix(word, "fl") && strings.HasSuffix(word, "oz") || strings.HasPrefix(word, "fluid") {
		return ai.FlOunce
	}
	for code, words := range unitWords {
		for w := range strings.SplitSeq(words, " ") {
			if stem, open := strings.CutSuffix(w, "*"); word == w || open && strings.HasPrefix(word, stem) {
				return code
			}
		}
	}
	return ""
}

func replaceWord(s, word, by string) string {
	parts := strings.Split(s, " ")
	for i, p := range parts {
		if p == word {
			parts[i] = by
		}
	}
	return strings.Join(parts, " ")
}

var grouped = regexp.MustCompile(`^([1-9]\d{0,2})[.,](\d{3})$`)

// ungroup reads "1,000 g" and "1.000 g" as a thousand, as package ingredient
// does. The sign doesn't matter here, because a source can be in any language.
// "1.250 kg" is a decimal in all of them.
func ungroup(n, unit string) string {
	if unit == "g" || unit == "ml" {
		return grouped.ReplaceAllString(n, "$1$2")
	}
	return n
}

// number reads what the pattern digits matches. 0 means none.
func number(s string) float64 {
	s = strings.TrimSpace(s)
	for sign, value := range signs {
		if head, ok := strings.CutSuffix(s, sign); ok {
			n, _ := strconv.ParseFloat(strings.TrimSpace(head), 64)
			return n + value
		}
	}
	if head, below, ok := strings.Cut(s, "/"); ok {
		units, above, mixed := strings.Cut(head, " ")
		if !mixed {
			units, above = "0", head
		}
		n, _ := strconv.ParseFloat(units, 64)
		a, _ := strconv.ParseFloat(above, 64)
		b, _ := strconv.ParseFloat(below, 64)
		if b == 0 {
			return 0
		}
		return n + a/b
	}
	n, _ := strconv.ParseFloat(strings.ReplaceAll(strings.ReplaceAll(s, " ", ""), ",", "."), 64)
	return n
}

func same(a, b float64) bool { return a > 0 && math.Abs(a-b) <= 0.02*b }

func first(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
