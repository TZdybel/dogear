package lang

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/feature/plural"
	"golang.org/x/text/language"

	"github.com/TZdybel/dogear/internal/textfold"
)

// Grammar is what differs between languages and can't be a list of words.
type Grammar interface {
	// Category is the plural category of a number, such as "few" for 3 in
	// Polish. It picks the forms of the words after the number.
	Category(n float64) string
	// SameWord reports whether b can be a form of a: "jajko" and "jajek".
	SameWord(a, b string) bool
	// Written reports whether texts, such as the steps of a recipe, are in
	// this language. Short ones can't be judged and pass.
	Written(texts ...string) bool
	// OwnLetters counts the letters of a text that hardly any other language
	// has.
	OwnLetters(text string) int
}

// own has the languages for which the standard grammar is wrong.
var own = map[string]func(standard) Grammar{
	"pl": func(s standard) Grammar { return polish{s} },
}

func grammar(code string, common List) (Grammar, error) {
	tag, err := language.Parse(code)
	if err != nil {
		return nil, fmt.Errorf("the folder's name is not a language: %w", err)
	}
	s := standard{tag, common}
	if special := own[code]; special != nil {
		return special(s), nil
	}
	if len(common) == 0 {
		return nil, errors.New("common_words is empty, so no text would be in this language")
	}
	return s, nil
}

// standard fits most languages.
type standard struct {
	tag    language.Tag
	common List
}

// Category follows the rules of Unicode's CLDR, with one exception: less than
// one counts as one. It is "½ cup", though CLDR has "0.5 cups".
func (s standard) Category(n float64) string {
	if n > 0 && n < 1 {
		n = 1
	}
	return s.cldr(n)
}

// SameWord compares the first two letters. Endings change, and sometimes all
// but these.
func (s standard) SameWord(a, b string) bool {
	x, y := []rune(textfold.Fold(a)), []rune(textfold.Fold(b))
	if len(x) < 2 || len(y) < 2 {
		return string(x) == string(y)
	}
	return x[0] == y[0] && x[1] == y[1]
}

// judged is how many characters a text needs, so that Written can tell its
// language.
const judged = 120

// Written counts common words. In a recipe, about a third of all words are such
// ones, in short notes a fifth, and in other languages hardly any.
func (s standard) Written(texts ...string) bool {
	characters, words, common := 0, 0, 0
	for _, text := range texts {
		characters += utf8.RuneCountInString(text)
		for word := range strings.FieldsFuncSeq(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) }) {
			words++
			if slices.Contains(s.common, word) {
				common++
			}
		}
	}
	return characters < judged || common*10 >= words
}

func (s standard) OwnLetters(string) int { return 0 }

// polish has a form of its own for all fractions: "½ łyżki", not "½ łyżka".
type polish struct{ standard }

func (p polish) Category(n float64) string { return p.cldr(n) }

func (p polish) OwnLetters(text string) (n int) {
	for _, r := range strings.ToLower(text) {
		// Not "ó", which other languages have too.
		if strings.ContainsRune("ąćęłńśźż", r) {
			n++
		}
	}
	return n
}

// Written counts the letters that only Polish has.
func (p polish) Written(texts ...string) bool {
	all, own := 0, 0
	for _, text := range texts {
		all += utf8.RuneCountInString(strings.ToLower(text))
		own += p.OwnLetters(text)
	}
	// In Polish, about six of a hundred characters are such letters.
	return all < judged || own*100 >= all
}

var categories = map[plural.Form]string{
	plural.Zero: "zero", plural.One: "one", plural.Two: "two", plural.Few: "few", plural.Many: "many", plural.Other: "other",
}

func (s standard) cldr(n float64) string {
	_, decimals, _ := strings.Cut(strconv.FormatFloat(n, 'f', -1, 64), ".")
	// Of a long fraction, the last digits are enough for the rules.
	digits, _ := strconv.Atoi(decimals[max(0, len(decimals)-7):])
	return categories[plural.Cardinal.MatchPlural(s.tag, int(n), len(decimals), len(decimals), digits, digits)]
}
