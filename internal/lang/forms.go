package lang

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/TZdybel/dogear/internal/textfold"
)

// stemLength is how many letters two forms of a word have in common at least.
const stemLength = 3

// readEndings splits word_endings into its groups.
func (p *Pack) readEndings() error {
	for _, group := range p.Endings {
		if textfold.Fold(group) != group {
			return fmt.Errorf("word_endings: %q must have no accents", group)
		}
		p.endings = append(p.endings, strings.Split(group, "/"))
	}
	return nil
}

// IsHarmless reports whether a word never makes another food of a name, such
// as "fresh" or "with".
func (p *Pack) IsHarmless(word string) bool { return p.Harmless.fits(word) }

// FormsOf returns a check whether another word is a form of this one, as
// "jajek" is of "jajko". Both have no capitals and accents. It serves the
// search: SameWord is for two words that are likely the same already.
//
// The names of foods know most forms, also irregular ones. For the rest, both
// words must be the same but for their endings.
func (p *Pack) FormsOf(word string) func(other string) bool {
	if !hasLetter(word) {
		return func(other string) bool { return other == word }
	}
	var known []FoodWord
	for _, f := range p.Foods {
		for _, w := range f.Words {
			if !w.Not && p.formOf(w, word) >= 0 {
				known = append(known, w)
			}
		}
	}
	foods := p.foodsNamed(word)
	return func(other string) bool {
		if other == word {
			return true
		}
		if !hasLetter(other) {
			return false
		}
		// Forms of one word in a name, as in "ser/sera". In "gorzk*/mleczn*" they are
		// other words, so the beginning counts too.
		irregular, similar := false, false
		for _, w := range known {
			if at := p.formOf(w, other); at >= 0 {
				similar = true // only the same "*", as in "pomidor" and "pomidorki"
				irregular = irregular || at != p.formOf(w, word)
			}
		}
		irregular = irregular && p.SameWord(word, other)
		ending := p.sameButEnding(word, other)
		if !irregular && !similar && !ending {
			return false
		}
		others := p.foodsNamed(other)
		if slices.Contains(foods, otherFood) != slices.Contains(others, otherFood) {
			return false // "sałata" and "sałatka"
		}
		shared := slices.ContainsFunc(foods, func(key string) bool { return slices.Contains(others, key) })
		// "mak" and "mąka" look like forms of one word, but are two foods.
		return irregular || similar && shared || ending && (shared || len(foods) == 0 || len(others) == 0)
	}
}

// formOf returns which of the forms a word is, or -1. Here "*" is not for any letters
// but for an ending: "mięs*" is "mięso" and "mięsa", but not "mieści", which begins the
// same without accents and may be in a title.
func (p *Pack) formOf(w FoodWord, word string) int {
	return slices.IndexFunc(w.Forms, func(form string) bool {
		start, open := strings.CutSuffix(form, "*")
		if !open {
			return word == form
		}
		rest, ok := strings.CutPrefix(word, start)
		return ok && (rest == "" || slices.ContainsFunc(p.endings, func(group []string) bool { return slices.Contains(group, rest) }))
	})
}

// foodsNamed returns the keys of the foods for which this word is enough, whatever
// the unit: a can of carrots is another food than carrots.
func (p *Pack) foodsNamed(word string) (keys []string) {
	for _, f := range p.Foods {
		needed, fits := 0, false
		for _, w := range f.Words {
			if !w.Not && !w.Optional {
				needed++
				fits = w.fits(word)
			}
		}
		if needed == 1 && fits && f.Unit == "" {
			keys = append(keys, f.Key)
		}
	}
	return keys
}

func hasLetter(s string) bool { return strings.ContainsFunc(s, unicode.IsLetter) }

func (p *Pack) sameButEnding(a, b string) bool {
	for at := stemLength; at <= min(len(a), len(b)) && a[:at] == b[:at]; at++ {
		if slices.ContainsFunc(p.endings, func(group []string) bool { return slices.Contains(group, a[at:]) && slices.Contains(group, b[at:]) }) {
			return true
		}
	}
	return false
}
