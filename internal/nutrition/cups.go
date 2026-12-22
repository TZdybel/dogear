package nutrition

import (
	_ "embed"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/lang"
	"github.com/TZdybel/dogear/internal/textfold"
)

//go:embed cups.txt
var cupsText string

// usCups has the grams in a US cup of a food, by its key. 0 means a liquid.
var usCups = func() map[string]float64 {
	cups, err := readCups(cupsText)
	if err != nil {
		panic(err) // the table is part of the program, and a test reads it
	}
	return cups
}()

func readCups(text string) (map[string]float64, error) {
	out := map[string]float64{}
	for n, row := range strings.Split(text, "\n") {
		if row == "" || row[0] == '#' {
			continue
		}
		key, weight, _ := strings.Cut(row, " | ")
		grams, err := strconv.ParseFloat(weight, 64)
		if weight == "liquid" {
			grams, err = 0, nil
		} else if err == nil && grams <= 0 {
			err = fmt.Errorf("%q weighs nothing", key)
		}
		if err != nil {
			return nil, fmt.Errorf("cups.txt, line %d: %w", n+1, err)
		}
		out[key] = grams
	}
	return out, nil
}

// GramsPerML says how heavy a food is, by the table of cups for unit if it is
// a cup, else by the first that has the food. It is 0 for a food that neither
// has. For a liquid, 1 is close enough.
func GramsPerML(words *lang.Pack, unit, name string) (grams float64, liquid bool) {
	for _, cup := range []string{unit, "cup_us", "cup_250"} {
		if grams, known := Cup(words, cup, name); known {
			if grams == 0 {
				return 1, true
			}
			return grams / ingredient.Size(cup), false
		}
	}
	return 0, false
}

// Cup says what one cup of a food weighs in grams: for the unit cup_us one
// from the USA, for cup_250 a Polish szklanka. A liquid has 0 grams, because
// it is measured in millilitres. The weights are not rounded.
func Cup(words *lang.Pack, unit, name string) (grams float64, known bool) {
	switch unit {
	case "cup_us":
		have := strings.Fields(textfold.Fold(name))
		for _, cup := range words.Cups {
			missing := func(start string) bool {
				return !slices.ContainsFunc(have, func(word string) bool { return strings.HasPrefix(word, start) })
			}
			if !slices.ContainsFunc(cup.Name, missing) {
				grams, known = usCups[cup.Key]
				return grams, known
			}
		}
	case "cup_250":
		if words.Code != tableLanguage {
			return 0, false
		}
		f := find(Key(name))
		switch {
		case f == nil:
			return 0, false
		case f.liquid:
			return 0, true
		case f.grams[unit] > 0:
			return f.grams[unit], true
		}
		return f.grams[unitML] * ingredient.Size(unit), true
	}
	return 0, false
}
