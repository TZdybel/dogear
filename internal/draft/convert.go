package draft

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/TZdybel/dogear/internal/ai"
	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/lang"
	"github.com/TZdybel/dogear/internal/nutrition"
	"github.com/TZdybel/dogear/internal/store"
)

// convert sets the amount and unit of p, in metric units where the source
// has others. ok is false if the result is only an estimate.
func convert(p *ingredient.Parts, unit string, cupGrams *float64, words *lang.Pack) (ok bool) {
	switch unit {
	case ai.Piece:
		p.Unit = "" // "2 jajka" reads better than "2 sztuki jajka"
	case ai.CupUS:
		grams, known := nutrition.Cup(words, unit, p.Name)
		if !known && cupGrams != nil && *cupGrams >= 10 && *cupGrams <= 500 {
			grams = *cupGrams
		}
		ingredient.Convert(p, unit, grams)
		return known
	case ai.Ounce, ai.Pound, ai.FlOunce:
		ingredient.Convert(p, unit, 0)
	default:
		p.Unit = unit
	}
	return true
}

// cupOf returns a cup from the AI's remark as the source has it: the AI
// translates "2 cups" to "2 szklanki", which is another cup. original are the
// words of the source.
func cupOf(cup ingredient.Parts, original string) *ingredient.Parts {
	if cup.Unit == ai.CupUS {
		return &cup // the AI says it itself
	}
	original = inNumbers(readable(original))
	var named []ingredient.Parts
	for _, m := range amountInText.FindAllStringSubmatch(original, -1) {
		unit := first(unitOf(m[4]), unitOf(m[5]))
		if low := number(m[2]); ingredient.Cup(unit) && m[1] == "" && low > 0 {
			p := ingredient.Parts{Amount: &low, Unit: unit}
			if high := number(m[3]); high > low {
				p.AmountMax = &high
			}
			named = append(named, p)
		}
	}
	if len(named) == 1 {
		return &named[0]
	}
	// "a cup" has no number, and "2 heaped American cups" has too many words.
	kinds := map[string]bool{}
	for word := range strings.FieldsFuncSeq(original, func(r rune) bool { return !unicode.IsLetter(r) }) {
		if unit := unitOf(word); ingredient.Cup(unit) {
			kinds[unit] = true
		}
	}
	if len(kinds) == 1 && kinds[ai.CupUS] {
		cup.Unit = ai.CupUS
	}
	return &cup
}

// thermometer finds the temperatures in the steps of a language.
type thermometer struct {
	// one matches "350°F", "350–375 degrees F" and "180C": the lower number, what
	// stands before the higher one, that number, and the sign for °F or for °C.
	one *regexp.Regexp
	// both matches what stands between the same temperature in °C and °F, and
	// unsigned such a pair without the sign of °C: "180 or 350°F".
	both, unsigned *regexp.Regexp
}

func newThermometer(words *lang.Pack) thermometer {
	between, f, c, or := `\s*[-–]\s*`, `[°º]\s*F|F`, `[°º]\s*C|C`, `/`
	for _, word := range words.TemperatureRanges {
		between += `|\s+` + phrase(word) + `\s+`
	}
	for _, word := range words.Fahrenheit {
		f += `|(?i:` + phrase(word) + `)`
	}
	for _, word := range words.Celsius {
		c += `|(?i:` + phrase(word) + `)`
	}
	for _, word := range words.Or {
		or += `|\s(?i:` + phrase(word) + `)\s`
	}
	return thermometer{
		one:  regexp.MustCompile(`(\d{2,3})(?:[°º]?(` + between + `)(\d{2,3}))?\s*(?:(℉|(?:` + f + `)\b)|(℃|(?:` + c + `)\b))`),
		both: regexp.MustCompile(`^\s*(?:\(|` + or + `)\s*$`),
		// "180 to 350°F" is a range.
		unsigned: regexp.MustCompile(`(\d{2,3})[°º]?(\s*(?:\(|` + or + `)\s*(\d{2,3})\s*(?:℉|(?:` + f + `)\b))`),
	}
}

// phrase matches words with any spaces between them.
func phrase(words string) string {
	return strings.ReplaceAll(regexp.QuoteMeta(words), " ", `\s+`)
}

// temperature is one that thermometer has found.
type temperature struct {
	start, end int // in the text
	fahrenheit bool
	low, high  float64 // in °C, not rounded; the same if it is no range
	text       string  // how it reads in °C
}

func (t thermometer) find(s string) []temperature {
	var out []temperature
	for _, at := range t.one.FindAllStringSubmatchIndex(s, -1) {
		m := func(n int) string {
			if at[2*n] < 0 {
				return ""
			}
			return s[at[2*n]:at[2*n+1]]
		}
		found := temperature{start: at[0], end: at[1], fahrenheit: m(4) != "", text: s[at[0]:at[1]]}
		found.low = number(m(1))
		found.high = max(found.low, number(m(3)))
		switch {
		case found.fahrenheit:
			rounded := func(f string) (exact float64, text string) {
				exact = (number(f) - 32) * 5 / 9
				if exact >= 100 {
					return exact, strconv.Itoa(int(math.Round(exact/5) * 5))
				}
				return exact, strconv.Itoa(int(math.Round(exact)))
			}
			low, text := rounded(m(1))
			found.low, found.high = low, low
			if m(3) != "" {
				high, upper := rounded(m(3))
				word := " " + strings.TrimSpace(m(2)) + " " // "from 425 to 350°F"
				if strings.ContainsAny(word, "-–") {
					word = "–"
				}
				found.low, found.high, text = min(low, high), max(low, high), text+word+upper
			}
			found.text = text + "°C"
		case m(5) == "C":
			found.text = strings.TrimSpace(strings.TrimSuffix(found.text, "C")) + "°C"
		}
		out = append(out, found)
	}
	return out
}

// sameHeat is how far apart °C and °F can be, in °C, if both are the same
// temperature. Authors round: 350°F is 177°C, and is called 170 or 180.
const sameHeat = 10

// celsius rewrites temperatures such as "350°F" in a step. If the author gives
// the same one in °C as well, that stays and the °F goes.
func (t thermometer) celsius(s string) string {
	s = t.unsigned.ReplaceAllStringFunc(s, func(found string) string {
		m := t.unsigned.FindStringSubmatch(found)
		if math.Abs(number(m[1])-(number(m[3])-32)*5/9) > sameHeat {
			return found
		}
		return m[1] + "°C" + m[2]
	})
	var out strings.Builder
	all, done := t.find(s), 0
	for i := 0; i < len(all); i++ {
		a := all[i]
		if i+1 < len(all) {
			b := all[i+1]
			between := s[a.end:b.start]
			if a.fahrenheit != b.fahrenheit && a.low <= b.high+sameHeat && b.low <= a.high+sameHeat && t.both.MatchString(between) {
				kept, rest := a, s[b.end:]
				if a.fahrenheit {
					kept = b
				}
				out.WriteString(s[done:a.start] + kept.text)
				if strings.Contains(between, "(") {
					inside := strings.TrimLeft(rest, " /,;")
					if after, closed := strings.CutPrefix(inside, ")"); closed {
						rest = after
					} else {
						out.WriteString(" (") // "180°C (350°F, fan)"
						rest = inside
					}
				}
				done = len(s) - len(rest)
				i++
				continue
			}
		}
		if a.fahrenheit {
			out.WriteString(s[done:a.start] + a.text)
			done = a.end
		}
	}
	return out.String() + s[done:]
}

// American shops sell butter in sticks of half a cup, which weigh 4 oz. The
// source can be in English whatever the language of the recipe is.
var (
	stick = `(` + digits + `)(?:(?:` + dash + `)(` + digits + `))? ?(?:\([^)]*\) )?sticks?\b`
	// "1 stick (4 oz) of cold butter" and "butter (1 stick)". The words between
	// are checked, because "2 sticks of celery in butter" are no butter. The
	// amount in "1 stick plus 1 tbsp butter" is a group of its own.
	sticksOfButter = regexp.MustCompile(stick + `\)?(?: ?\([^)]*\))?( (?:plus|and) (?:` + digits + `) \pL+)?((?: [\pL-]+){0,4}?) (?:butter|margarine)\b`)
	butterInSticks = regexp.MustCompile(`\b(?:butter|margarine)[ ,:(-]+` + stick)
	anySticks      = regexp.MustCompile(stick)
	onlySticks     = regexp.MustCompile(`^(?:\pL+\.? )?` + stick + `$`)
	otherFood      = regexp.MustCompile(`\b(?:and|or|plus|with|in|for|to|from)\b`)
)

type halfCups struct {
	ingredient.Parts
	source  store.AmountSource
	misread bool // the AI took a stick for another unit
}

// sticks returns the cups in "1 stick butter" for butter, if the words of the
// source name sticks and the AI means that amount: 1 of something, or what it
// worked out itself, such as 113 g.
func (b builder) sticks(p ingredient.Parts, unit, quote, from string) *halfCups {
	if !nutrition.IsButter(b.words, first(p.Name, p.NameAfterAmount)) {
		return nil
	}
	text, out := readable(p.Original), halfCups{source: store.Stated}
	switch {
	case b.watched && from == ai.FromVideo:
		text, out.source = readable(quote), store.FromVideo
	case from != ai.FromText:
		return nil
	}
	if !strings.Contains(text, "stick") {
		return nil
	}
	if out.source == store.Stated && !strings.Contains(b.source, text) {
		text = b.source // the AI did not quote exactly
	}
	text = justOne.ReplaceAllString(strings.ReplaceAll(inDigits(text), "0.5 a stick", "0.5 stick"), "${1}1 ")
	var found []string
	count := 0
	for _, m := range append(sticksOfButter.FindAllStringSubmatch(text, -1), butterInSticks.FindAllStringSubmatch(text, -1)...) {
		if len(m) < 5 || !otherFood.MatchString(m[4]) {
			found, count = m, count+1
		}
	}
	if count != 1 {
		return nil
	}
	low, high := number(found[1])/2, number(found[2])/2
	if low <= 0 {
		return nil
	}
	if p.Amount != nil {
		said := *p.Amount / 2 // in cups, as the AI has it
		if size := ingredient.Size(unit); ingredient.Weight(unit) {
			said = *p.Amount * size / 227
		} else if size > 0 {
			said = *p.Amount * size / ingredient.Size(ai.CupUS)
		}
		if math.Abs(said-low) > low/10 {
			// "1 stick" as 1 cup or 1 tbsp has the right number with a wrong
			// unit. But "2 sticks plus 2 tbsp butter" names both.
			p.Original = anySticks.ReplaceAllString(text, " ")
			if _, there := check(p, unit, p.Original); there || !same(low*2, *p.Amount) {
				return nil
			}
			out.misread = true
		}
	}
	if len(found) == 5 && found[3] != "" && !strings.ContainsFunc(p.Remark, unicode.IsNumber) {
		out.source = store.Guessed // nobody would see that more is needed
	}
	out.Amount, out.Unit = &low, ai.CupUS
	if high > low {
		out.AmountMax = &high
	}
	return &out
}
