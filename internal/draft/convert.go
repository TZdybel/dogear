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
)

// convert sets the amount and unit of p, in metric units where the source
// has others. ok is false if the result is only an estimate.
func convert(p *ingredient.Parts, unit string, cupGrams *float64, words *lang.Pack) (ok bool) {
	factor, ok := ingredient.Size(unit), true
	switch unit {
	case ai.Piece:
		p.Unit = "" // "2 jajka" reads better than "2 sztuki jajka"
		return true
	case ai.CupUS:
		grams, known := nutrition.Cup(words, unit, p.Name)
		switch {
		case known && grams == 0:
			unit = "ml"
		case known:
			unit, factor = "g", grams
		case cupGrams != nil && *cupGrams >= 10 && *cupGrams <= 500:
			unit, factor, ok = "g", *cupGrams, false
		default:
			unit, ok = "ml", false
		}
	case ai.Ounce, ai.Pound:
		unit = "g"
	case ai.FlOunce:
		unit = "ml"
	default:
		p.Unit = unit
		return true
	}

	low := tidy(*p.Amount * factor)
	p.Amount, p.Unit = &low, unit
	if p.AmountMax != nil {
		high := tidy(*p.AmountMax * factor)
		p.AmountMax = &high
		if high <= low {
			p.AmountMax = nil
		}
	}
	return ok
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

// tidy rounds to what a kitchen scale and a cook can use.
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

var fahrenheit = regexp.MustCompile(`(\d{2,3})(?:\s*[-–]\s*(\d{2,3}))?\s*(?:°\s*F|º\s*F|F|(?:stopni|st\.)\s+F(?:ahrenheita)?)\b(?:\s*[(/]\s*(\d{2,3}\s*[°º]\s*C)\)?)?`)

// celsius rewrites temperatures such as "350°F" in a step.
func celsius(s string) string {
	return fahrenheit.ReplaceAllStringFunc(s, func(found string) string {
		m := fahrenheit.FindStringSubmatch(found)
		if m[3] != "" {
			return m[3] // the author gives both
		}
		c := func(f string) string {
			n, _ := strconv.ParseFloat(f, 64)
			n = (n - 32) * 5 / 9
			if n >= 100 {
				n = math.Round(n/5) * 5
			}
			return strconv.Itoa(int(math.Round(n)))
		}
		out := c(m[1])
		if m[2] != "" {
			out += "–" + c(m[2])
		}
		return out + "°C"
	})
}
