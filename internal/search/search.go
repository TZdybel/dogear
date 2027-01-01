// Package search finds recipes by the words of their titles and ingredients.
package search

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/TZdybel/dogear/internal/lang"
	"github.com/TZdybel/dogear/internal/textfold"
)

// Recipe is what the search reads of a recipe.
type Recipe struct {
	Title       string // as textfold.Fold returns it
	Language    string
	Ingredients []string // their names, each in all forms that are known
}

// maxWords limits the words that are looked for in ingredients: each has a bit.
const maxWords = 64

// Find returns the places in recipes of those with all words of the query in the
// title, and of those that need their ingredients for it. Among these, recipes
// with all words in one ingredient come first: "coconut milk" is rather that than
// milk and coconut flakes. Otherwise the order stays.
func Find(query string, recipes []Recipe) (byTitle, byIngredients []int) {
	query = textfold.Fold(strings.ReplaceAll(query, ",", " ")) // "chicken, rice"
	typed, words := strings.Fields(query), split(query)
	if len(words) > maxWords {
		words = nil // no list of ingredients
	}
	languages := map[string]*finder{}
	for _, r := range recipes {
		if languages[r.Language] == nil {
			languages[r.Language] = newFinder(lang.Of(r.Language), typed, words)
		}
	}

	// A word that is no ingredient of any recipe may not be typed to its end yet, so
	// its beginning counts. Any other counts only as a whole: "egg" isn't "eggplant".
	var whole uint64
	for _, r := range recipes {
		for _, name := range r.Ingredients {
			whole |= languages[r.Language].look(name).whole
		}
	}

	var apart []int
	for i, r := range recipes {
		f := languages[r.Language]
		if f.inTitle(r.Title) {
			byTitle = append(byTitle, i)
			continue
		}
		if f.needed == 0 {
			continue
		}
		var all uint64
		together := false
		for _, name := range r.Ingredients {
			found := f.look(name)
			here := (found.whole | found.begun&^whole) & f.needed
			all |= here
			together = together || here == f.needed
		}
		switch {
		case together:
			byIngredients = append(byIngredients, i)
		case all != 0 && all|f.titleWords(r.Title) == f.needed:
			apart = append(apart, i)
		}
	}
	return byTitle, append(byIngredients, apart...)
}

// split returns the words of a text without punctuation.
func split(folded string) []string {
	return strings.FieldsFunc(folded, func(r rune) bool { return r != '%' && !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

type check func(word string) bool

// finder looks for the words of a query in recipes of one language.
type finder struct {
	typed      []string // words as they were typed, for titles
	typedForms []check
	words      []string // without punctuation, for ingredients
	forms      []check
	needed     uint64            // the words that say something about an ingredient
	seen       map[string]result // by the name of the ingredient: many recipes have the same
}

// result tells which words an ingredient has, one bit for each.
type result struct {
	whole uint64
	begun uint64 // words of it begin with them
}

func newFinder(p *lang.Pack, typed, words []string) *finder {
	f := &finder{typed: typed, words: words, seen: map[string]result{}}
	for _, word := range typed {
		f.typedForms = append(f.typedForms, p.FormsOf(word))
	}
	for i, word := range words {
		f.forms = append(f.forms, p.FormsOf(word))
		if utf8.RuneCountInString(word) > 1 && !p.IsHarmless(word) {
			f.needed |= 1 << i
		}
	}
	return f
}

// look finds the words in the name of an ingredient.
func (f *finder) look(name string) result {
	if r, ok := f.seen[name]; ok {
		return r
	}
	var r result
	for _, have := range split(textfold.Fold(name)) {
		for i, word := range f.words {
			if f.forms[i](have) {
				r.whole |= 1 << i
			}
			if strings.HasPrefix(have, word) {
				r.begun |= 1 << i
			}
		}
	}
	f.seen[name] = r
	return r
}

// inTitle reports whether a title has all words, also as a part of others.
func (f *finder) inTitle(title string) bool {
	for i, word := range f.typed {
		if !has(title, word, f.typedForms[i]) {
			return false
		}
	}
	return true
}

// titleWords tells which of the needed words a title has.
func (f *finder) titleWords(title string) (found uint64) {
	for i, word := range f.words {
		if has(title, word, f.forms[i]) {
			found |= 1 << i
		}
	}
	return found & f.needed
}

func has(title, word string, form check) bool {
	if strings.Contains(title, word) {
		return true
	}
	for _, have := range split(title) {
		if form(have) {
			return true
		}
	}
	return false
}
