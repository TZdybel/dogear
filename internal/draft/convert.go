package draft

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/TZdybel/dogear/internal/ai"
	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/textfold"
)

const (
	cupML     = 240.0 // one US cup
	ounceG    = 28.35
	poundG    = 453.6
	flOunceML = 30.0
)

// cupWeights is the weight of one US cup in grams, by the start of the words
// in the Polish basic name, without Polish letters. 0 means a liquid, which is
// measured in millilitres. The first line that fits wins.
var cupWeights = []struct {
	words string // all of them must be in the name
	grams float64
}{
	{"mleko w proszku", 120}, {"maslo orzechow", 250}, {"mleko skondensowan", 300},
	{"mleko", 0}, {"mleczko", 0}, {"woda", 0}, {"bulion", 0}, {"rosol", 0}, {"wywar", 0}, {"olej", 0}, {"oliwa", 0},
	{"smietanka", 0}, {"maslanka", 0}, {"kefir", 0}, {"sok", 0}, {"wino", 0}, {"piwo", 0}, {"ocet", 0}, {"sos sojow", 0}, {"passata", 0},
	{"maka migdalow", 100}, {"maka kokosow", 110}, {"maka ziemniaczan", 160}, {"skrobia", 125}, {"maka", 120},
	{"cukier puder", 120}, {"cukier", 200}, {"miod", 340}, {"syrop", 320},
	{"maslo", 225}, {"margaryna", 225}, {"smalec", 205},
	{"ryz", 190}, {"kasza mann", 170}, {"kasza", 180}, {"quinoa", 170}, {"komosa", 170}, {"kuskus", 175},
	{"platki owsian", 90}, {"platki kukurydz", 30}, {"bulka tarta", 110}, {"panko", 60}, {"kakao", 85},
	{"wiork kokosow", 85}, {"orzech", 120}, {"migdal", 140}, {"rodzyn", 150}, {"zurawin", 120}, {"czekolad", 170},
	{"jogurt", 245}, {"smietana", 240}, {"majonez", 230}, {"ketchup", 270}, {"serek", 230}, {"twarog", 225}, {"ricotta", 245},
	{"parmezan", 100}, {"mozzarella", 115}, {"cheddar", 115}, {"ser", 115},
	{"borowk", 150}, {"jagod", 150}, {"malin", 125}, {"truskawk", 150}, {"kukurydza", 165}, {"groszek", 145},
	{"ciecierzyca", 165}, {"soczewica", 190}, {"fasola", 180}, {"szpinak", 30}, {"jarmuz", 65}, {"cebula", 150}, {"marchew", 120}, {"pieczark", 80},
}

// weightOfCup looks an ingredient up by its name.
func weightOfCup(name string) (grams float64, known bool) {
	have := strings.Fields(textfold.Fold(name))
next:
	for _, w := range cupWeights {
	word:
		for want := range strings.SplitSeq(w.words, " ") {
			for _, h := range have {
				if strings.HasPrefix(h, want) {
					continue word
				}
			}
			continue next
		}
		return w.grams, true
	}
	return 0, false
}

// convert sets the amount and unit of p, in metric units where the source
// has American ones. What the source said then goes into the remark. ok is
// false if the result is only an estimate.
func convert(p *ingredient.Parts, unit string, cupGrams *float64, words Words) (ok bool) {
	var factor float64
	was, ok := "", true
	switch unit {
	case ai.Piece:
		p.Unit = "" // "2 jajka" reads better than "2 sztuki jajka"
		return true
	case ai.CupUS:
		was = "source_cup_us"
		grams, known := weightOfCup(p.Name)
		switch {
		case known && grams == 0:
			unit, factor = "ml", cupML
		case known:
			unit, factor = "g", grams
		case cupGrams != nil && *cupGrams >= 10 && *cupGrams <= 500:
			unit, factor, ok = "g", *cupGrams, false
		default:
			unit, factor, ok = "ml", cupML, false
		}
	case ai.Ounce:
		was, unit, factor = "source_oz", "g", ounceG
	case ai.Pound:
		was, unit, factor = "source_lb", "g", poundG
	case ai.FlOunce:
		was, unit, factor = "source_fl_oz", "ml", flOunceML
	default:
		p.Unit = unit
		return true
	}

	said := fraction(*p.Amount)
	counted := *p.Amount
	if p.AmountMax != nil {
		said, counted = said+"–"+fraction(*p.AmountMax), *p.AmountMax
	}
	var count any = strconv.FormatFloat(counted, 'f', -1, 64)
	if counted == math.Trunc(counted) {
		count = int64(counted)
	}
	said += " " + words.Plural(was, count)
	if p.Remark != "" {
		said = p.Remark + ", " + said
	}
	p.Remark = said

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

func fraction(n float64) string {
	units, part := math.Modf(n)
	for sign, value := range signs {
		if math.Abs(part-value) < 0.005 {
			if units == 0 {
				return sign
			}
			return strconv.Itoa(int(units)) + sign
		}
	}
	return strings.Replace(strconv.FormatFloat(math.Round(n*100)/100, 'f', -1, 64), ".", ",", 1)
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
