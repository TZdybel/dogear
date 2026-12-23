package nutrition

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/TZdybel/dogear/internal/lang"
	"github.com/TZdybel/dogear/internal/textfold"
)

// tableCountry is where the cans and packs in the table are sold. Elsewhere
// they have other sizes, so there the AI is asked.
const tableCountry = "Poland"

//go:embed foods.txt
var foodsText string

// food is a row of the table.
type food struct {
	number  string // in FoodData Central
	values  Values
	alcohol float64
	grams   map[string]float64 // weight of one unit, also of one "ml" if it is known
	liquid  bool               // a cup of it is measured in millilitres
}

// table has the foods by their keys.
var table = mustRead(foodsText)

func mustRead(text string) map[string]*food {
	foods, err := readTable(text)
	if err != nil {
		panic(err) // the table is part of the program, and a test reads it
	}
	return foods
}

func readTable(text string) (map[string]*food, error) {
	out := map[string]*food{}
	for n, row := range strings.Split(text, "\n") {
		if row == "" || row[0] == '#' {
			continue
		}
		fields := strings.Split(row, "|")
		if len(fields) != 5 {
			return nil, fmt.Errorf("foods.txt, line %d: want 5 fields, got %d", n+1, len(fields))
		}
		key := strings.TrimSpace(fields[0])
		if out[key] != nil {
			return nil, fmt.Errorf("foods.txt, line %d: %s is there twice", n+1, key)
		}
		f := &food{number: strings.TrimSpace(fields[1]), grams: map[string]float64{}}
		fields[3], f.liquid = strings.CutSuffix(strings.TrimSpace(fields[3]), " liquid")
		perML := strings.TrimSpace(fields[3])
		if perML == "?" {
			perML = "0"
		}
		var numbers []float64
		for _, s := range append(strings.Fields(fields[2]), perML) {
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
		f.alcohol = numbers[4]
		if numbers[5] > 0 {
			f.grams[unitML] = numbers[5]
		}
		for _, pair := range strings.Fields(fields[4]) {
			unit, weight, _ := strings.Cut(pair, "=")
			v, err := strconv.ParseFloat(weight, 64)
			if err != nil {
				return nil, fmt.Errorf("foods.txt, line %d: %w", n+1, err)
			}
			f.grams[unit] = v
		}
		out[key] = f
	}
	return out, nil
}

// find looks a food up by its name, as Key returns it, and the unit of its
// amount. It returns nil if the table has no such food.
func find(words *lang.Pack, name, unit string) *food { return table[words.Food(name, unit, "")] }

// weight is what one unit of the food weighs in recipes in the language of
// words, or 0 if that isn't known.
func (f *food) weight(words *lang.Pack, unit string) float64 {
	switch unit {
	case unitG:
		return 1
	case "can", "jar", "pack", "bag":
		if words.Rules.Country != tableCountry {
			return 0
		}
	}
	return f.grams[unit]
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
