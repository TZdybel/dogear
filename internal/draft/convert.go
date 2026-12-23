package draft

import (
	"math"
	"regexp"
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
		grams, known := nutrition.CupOf(words, unit, *p)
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
