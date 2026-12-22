package lang

import (
	"strconv"
	"strings"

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
}

// own has the languages for which the standard grammar is wrong.
var own = map[string]func(standard) Grammar{
	"pl": func(s standard) Grammar { return polish{s} },
}

func grammar(code string) (Grammar, error) {
	tag, err := language.Parse(code)
	if err != nil {
		return nil, err
	}
	s := standard{tag}
	if special := own[code]; special != nil {
		return special(s), nil
	}
	return s, nil
}

// standard fits most languages.
type standard struct{ tag language.Tag }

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

// polish has a form of its own for all fractions: "½ łyżki", not "½ łyżka".
type polish struct{ standard }

func (p polish) Category(n float64) string { return p.cldr(n) }

var categories = map[plural.Form]string{
	plural.Zero: "zero", plural.One: "one", plural.Two: "two", plural.Few: "few", plural.Many: "many", plural.Other: "other",
}

func (s standard) cldr(n float64) string {
	_, decimals, _ := strings.Cut(strconv.FormatFloat(n, 'f', -1, 64), ".")
	// Of a long fraction, the last digits are enough for the rules.
	digits, _ := strconv.Atoi(decimals[max(0, len(decimals)-7):])
	return categories[plural.Cardinal.MatchPlural(s.tag, int(n), len(decimals), len(decimals), digits, digits)]
}
