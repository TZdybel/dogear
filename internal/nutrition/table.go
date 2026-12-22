package nutrition

import (
	_ "embed"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/TZdybel/dogear/internal/textfold"
)

// tableLanguage is the language of the names in the table.
const tableLanguage = "pl"

//go:embed foods.txt
var foodsText string

// food is a row of the table.
type food struct {
	number  string // in FoodData Central
	names   []pattern
	values  Values
	alcohol float64
	grams   map[string]float64 // weight of one unit, also of one "ml"
	liquid  bool               // a cup of it is measured in millilitres
}

// pattern is one way to write the name of a food.
type pattern []patternWord

type patternWord struct {
	forms    []string // one that ends in "*" stands for any ending
	optional bool
}

func (w patternWord) fits(word string) bool {
	return slices.ContainsFunc(w.forms, func(form string) bool {
		if start, open := strings.CutSuffix(form, "*"); open {
			return strings.HasPrefix(word, start)
		}
		return word == form
	})
}

var table = mustRead(foodsText)

func mustRead(text string) []food {
	foods, err := readTable(text)
	if err != nil {
		panic(err) // the table is part of the program, and a test reads it
	}
	return foods
}

func readTable(text string) ([]food, error) {
	var out []food
	for n, row := range strings.Split(text, "\n") {
		if row == "" || row[0] == '#' {
			continue
		}
		fields := strings.Split(row, "|")
		if len(fields) != 5 {
			return nil, fmt.Errorf("foods.txt, line %d: want 5 fields, got %d", n+1, len(fields))
		}
		f := food{number: strings.TrimSpace(fields[0]), grams: map[string]float64{}}
		for name := range strings.SplitSeq(strings.TrimSpace(fields[1]), ", ") {
			var p pattern
			for _, word := range strings.Fields(name) {
				word, optional := strings.CutSuffix(word, "?")
				p = append(p, patternWord{forms: strings.Split(word, "/"), optional: optional})
			}
			f.names = append(f.names, p)
		}
		fields[3], f.liquid = strings.CutSuffix(strings.TrimSpace(fields[3]), " liquid")
		var numbers []float64
		for _, s := range append(strings.Fields(fields[2]), strings.TrimSpace(fields[3])) {
			v, err := strconv.ParseFloat(s, 64)
			if err != nil {
				return nil, fmt.Errorf("foods.txt, line %d: %w", n+1, err)
			}
			numbers = append(numbers, v)
		}
		if len(numbers) != 6 {
			return nil, fmt.Errorf("foods.txt, line %d: want 5 values and a weight", n+1)
		}
		f.values = Values{Kcal: numbers[0], Protein: numbers[1], Fat: numbers[2], Carbs: numbers[3]}
		f.alcohol, f.grams[unitML] = numbers[4], numbers[5]
		for _, pair := range strings.Fields(fields[4]) {
			unit, weight, _ := strings.Cut(pair, "=")
			v, err := strconv.ParseFloat(weight, 64)
			if err != nil {
				return nil, fmt.Errorf("foods.txt, line %d: %w", n+1, err)
			}
			f.grams[unit] = v
		}
		out = append(out, f)
	}
	return out, nil
}

// harmless are words that don't make another food of it. What is not here
// does: "mleko kokosowe" is not milk.
var harmless = patternWord{forms: []string{
	"z", "ze", "w", "na", "do",
	"swiez*", "posiekan*", "siekan*", "pokrojon*", "krojon*", "drobn*", "grub*", "obran*", "umyt*", "dojrzal*",
	"miekk*", "zimn*", "ciepl*", "roztopion*", "stopion*", "przesian*", "ulubion*", "dobrej", "jakosci",
	"duzy", "duza", "duze", "duzych", "duzego", "duzej", "sredni", "srednia", "srednie", "srednich", "sredniej", "sredniego",
	"maly", "mala", "male", "malych", "malej", "malego", "niewielk*", "cal*",
}}

// find looks a food up by its name, as Key returns it. The name that asks for
// the most words wins, and then the first one.
func find(name string) *food {
	words := strings.Fields(name)
	var best *food
	most := 0
	for i := range table {
		for _, p := range table[i].names {
			if n, ok := p.match(words); ok && n > most {
				best, most = &table[i], n
			}
		}
	}
	return best
}

// match reports whether a name is this food and nothing else, and how many
// words it had to have.
func (p pattern) match(words []string) (required int, ok bool) {
	used := make([]bool, len(words))
	for _, want := range p {
		at := -1
		for i, word := range words {
			if !used[i] && want.fits(word) {
				at = i
				break
			}
		}
		if at >= 0 {
			used[at] = true
		}
		if !want.optional {
			if at < 0 {
				return 0, false
			}
			required++
		}
	}
	for i, word := range words {
		if !used[i] && !harmless.fits(word) && !digits(word) {
			return 0, false
		}
	}
	return required, true
}

func digits(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsDigit(r) })
}

// maxName limits a name, in characters. A longer one is no name.
const maxName = 80

// Key is a name as it is looked up: folded and without punctuation, so that
// "Śmietanka (30 %)" and "śmietanka 30%" are the same.
func Key(name string) string {
	name = strings.ReplaceAll(textfold.Fold(name), " %", "%")
	var words []string
	for _, word := range strings.Fields(name) {
		word = strings.TrimFunc(word, func(r rune) bool { return r != '%' && !unicode.IsLetter(r) && !unicode.IsDigit(r) })
		if word != "" {
			words = append(words, word)
		}
	}
	key := strings.Join(words, " ")
	if r := []rune(key); len(r) > maxName {
		return ""
	}
	return key
}
