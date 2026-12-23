package nutrition

import (
	"cmp"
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
func GramsPerML(words *lang.Pack, unit string, food ingredient.Parts) (grams float64, liquid bool) {
	for _, cup := range []string{unit, "cup_us", "cup_250"} {
		if grams, known := CupOf(words, cup, food); known {
			if grams == 0 {
				return 1, true
			}
			return grams / ingredient.Size(cup), false
		}
	}
	return 0, false
}

// TypedCup is Cup for lines that people type. They have names in the form
// after an amount: "mąki" weighs what "mąka" does. A US cup of a food that the
// table of cups lacks weighs what foods.txt has for 1 ml. Imports don't do
// that: there, the AI's guess is marked, and a person checks it.
func TypedCup(words *lang.Pack, unit, name string) (grams float64, known bool) {
	name, after, _ := strings.Cut(name, ", ") // "onion, fried in butter"
	// "walnuts or chocolate chips" are two foods with different weights, but
	// "peeled and diced carrots" and "white or brown sugar" are one.
	const none = -1
	first, found := 0.0, false
	part := ""
	for _, word := range append(strings.Fields(name), "") {
		if word != "" && !slices.Contains(words.Joiners, strings.ToLower(word)) {
			part += " " + word
			continue
		}
		weight, listed, known := typedCup(words, unit, part, after)
		if part = ""; !listed {
			continue
		}
		if !known {
			weight = none
		}
		if found && weight != first {
			return 0, false
		}
		first, found = weight, true
	}
	grams, _, known = typedCup(words, unit, name, after)
	return grams, known
}

// typedCup weighs one food. listed means that a table has it, perhaps only to
// say that its weight isn't known.
func typedCup(words *lang.Pack, unit, name, after string) (grams float64, listed, known bool) {
	if unit == "cup_us" {
		grams, listed, known = usCup(words, name, true)
	} else {
		grams, known = Cup(words, unit, name)
	}
	if known {
		return grams, true, true
	}
	// Also for another food with such a name: foods.txt has pasta.
	switch f := table[words.Food(Key(name), unitML, Key(after))]; {
	case f == nil || f.grams[unitML] == 0:
		return 0, listed || f != nil, false
	case f.liquid:
		return 0, true, true
	default:
		return f.grams[unitML] * ingredient.Size(unit), true, true
	}
}

// usCup looks a food up in the table of US cups, on request also by the form
// of its name after an amount. listed means that one of the names fits.
func usCup(words *lang.Pack, name string, afterAmount bool) (grams float64, listed, known bool) {
	key := usCupKey(words, name, afterAmount)
	grams, known = usCups[key] // it isn't there for "-"
	return grams, key != "", known
}

// usCupKey is the key of the first name that fits, or "".
func usCupKey(words *lang.Pack, name string, afterAmount bool) string {
	have := strings.Fields(textfold.Fold(name))
	for _, cup := range words.Cups {
		if (afterAmount || !cup.AfterAmount) && cup.Fits(have) {
			return cup.Key
		}
	}
	return ""
}

// IsButter reports whether a food is butter or margarine, which American shops
// sell in sticks.
func IsButter(words *lang.Pack, name string) bool { return usCupKey(words, name, true) == "butter" }

// CupOf is Cup for an ingredient of an import. If only the form of its name
// after an amount is known, that one counts.
func CupOf(words *lang.Pack, unit string, food ingredient.Parts) (grams float64, known bool) {
	if food.Name == "" && unit == "cup_us" {
		grams, _, known = usCup(words, food.NameAfterAmount, true)
		return grams, known
	}
	return Cup(words, unit, cmp.Or(food.Name, food.NameAfterAmount))
}

// Cup says what one cup of a food weighs in grams: for the unit cup_us one
// from the USA, for cup_250 a Polish szklanka. A liquid has 0 grams, because
// it is measured in millilitres. The weights are not rounded.
func Cup(words *lang.Pack, unit, name string) (grams float64, known bool) {
	switch unit {
	case "cup_us":
		grams, _, known = usCup(words, name, false)
		return grams, known
	case "cup_250":
		f := find(words, Key(name), unitML)
		switch {
		case f == nil || f.grams[unitML] == 0:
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
