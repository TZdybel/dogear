package lang

import (
	"io/fs"
	"slices"
	"strings"
	"unicode"
)

// Keys in a foods.txt that stand for no food in the table.
const (
	otherFood = "-" // names of foods that the table doesn't have
	harmless  = "*" // words that don't make another food of any name
)

// FoodName is one way to write the name of a food in the table of foods, which
// package nutrition has.
type FoodName struct {
	Key   string // or "-" for another food, which isn't in the table
	Unit  string // the only one that the name counts for, or ""
	Words []FoodWord
}

// FoodWord is a word of a name.
type FoodWord struct {
	Forms    []string // one that ends in "*" stands for any ending
	Optional bool
	Not      bool // a name with this word is another food
}

func (w FoodWord) fits(word string) bool {
	return slices.ContainsFunc(w.Forms, func(form string) bool {
		if start, open := strings.CutSuffix(form, "*"); open {
			return strings.HasPrefix(word, start)
		}
		return word == form || form == "#" && digits(word)
	})
}

// readFoods reads the names for the table of foods.
func (p *Pack) readFoods(files fs.FS, file string) error {
	return readNames(files, file, 1, func(key, name string, _ int) {
		if key == harmless {
			forms := []string{""}
			for _, word := range strings.Fields(name) {
				var longer []string
				for _, start := range forms {
					for form := range strings.SplitSeq(word, "/") {
						longer = append(longer, strings.TrimSpace(start+" "+form))
					}
				}
				forms = longer
			}
			p.Harmless.Forms = append(p.Harmless.Forms, forms...)
			return
		}
		f := FoodName{Key: key}
		if unit, rest, only := strings.Cut(name, ": "); only {
			f.Unit, name = unit, rest
		}
		for _, word := range strings.Fields(name) {
			word, optional := strings.CutSuffix(word, "?")
			word, not := strings.CutPrefix(word, "!")
			f.Words = append(f.Words, FoodWord{strings.Split(word, "/"), optional, not})
		}
		p.Foods = append(p.Foods, f)
	})
}

// Food returns the key of the food with this name in the table of foods, or ""
// if it isn't there. The name has no capitals, accents and punctuation. unit
// is that of its amount: a can of tomatoes has others than a kilogram.
//
// A match is strict: a word that no name has makes another food of it. The
// name that asks for the most words wins, and then the first one.
//
// after are words behind a comma, which name leaves out: "diced" for "pepper,
// diced". They only count where a food must not have them.
func (p *Pack) Food(name, unit, after string) string {
	for _, form := range p.Harmless.Forms {
		// "flour plus more for dusting", but not "eggs plus more yolks"
		if start, rest, found := strings.Cut(name+" ", " "+form+" "); found && strings.Contains(form, " ") {
			if slices.ContainsFunc(strings.Fields(rest), func(word string) bool { return !p.Harmless.fits(word) && !digits(word) }) {
				return ""
			}
			name = start
		}
	}
	words, others := strings.Fields(name), strings.Fields(after)
	key, most := "", 0
	for _, f := range p.Foods {
		if f.Unit != "" && f.Unit != unit {
			continue
		}
		n, ok := p.match(f, words, others)
		if f.Unit != "" {
			n += len(words) // before all names without a unit
		}
		if ok && n > most {
			key, most = f.Key, n
		}
	}
	if key == otherFood {
		return ""
	}
	return key
}

// match reports whether a name is this food and nothing else, and how many
// words it had to have.
func (p *Pack) match(f FoodName, words, after []string) (required int, ok bool) {
	used := make([]bool, len(words))
	first, last := len(words), -1 // the places of the required words
	ordered := true
	for _, want := range f.Words {
		if want.Not {
			if slices.ContainsFunc(words, want.fits) || slices.ContainsFunc(after, want.fits) {
				return 0, false
			}
			continue
		}
		at := -1
		for i, word := range words {
			if !used[i] && want.fits(word) && (want.Optional || !p.NameInOrder || i > last) {
				at = i
				break
			}
		}
		if at >= 0 {
			used[at] = true
		}
		if !want.Optional {
			if at < 0 {
				return 0, false
			}
			required++
			ordered = ordered && at > last
			first, last = min(first, at), max(last, at)
		}
	}
	for i, word := range words {
		switch {
		case used[i], p.Harmless.fits(word):
		// "żółtka z 2 jajek" are yolks, but "jajko, 1 żółtko" are two foods.
		case digits(word) && (i < first || i > last || ordered && !p.NameInOrder):
		default:
			return 0, false
		}
	}
	return required, true
}

func digits(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsDigit(r) })
}
