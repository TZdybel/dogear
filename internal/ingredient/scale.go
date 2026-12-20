package ingredient

import (
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/TZdybel/dogear/internal/textfold"
)

// Forms are the forms of a name after numbers of each plural category, as
// in "1 jajko", "2 jajka", "5 jajek", "1½ jajka". A form that is not known
// is empty. Languages with fewer categories leave the others empty.
type Forms struct {
	One, Few, Many, Other string
}

// For returns the form for a plural category.
func (f Forms) For(category string) string {
	switch category {
	case "one":
		return f.One
	case "few":
		return f.Few
	case "many":
		return f.Many
	default:
		return f.Other
	}
}

// FormLookup returns the remembered forms of a phrase that follows a number
// of the category after. The caller knows the language.
type FormLookup func(phrase, after string) (Forms, bool)

// Example is a number that stands for its plural category.
type Example struct {
	Category string
	Number   float64
}

// Category returns the plural category of a number, such as "few" for 3 in
// Polish. The rules come from the translations ("count_form").
func (l *Language) Category(n float64) string {
	return l.words.Plural("count_form", pluralCount(n))
}

// Examples returns one number for each plural category of the language.
func (l *Language) Examples() []Example {
	var out []Example
	seen := map[string]bool{}
	for _, n := range []float64{1, 2, 5, 1.5} {
		if c := l.Category(n); !seen[c] {
			seen[c] = true
			out = append(out, Example{c, n})
		}
	}
	return out
}

// pluralCount is a number as the translations take it: whole numbers and
// fractions take different word forms.
func pluralCount(n float64) any {
	if n == math.Trunc(n) {
		return int64(n)
	}
	return strconv.FormatFloat(n, 'f', -1, 64)
}

// counted is the number that decides the form of the words after an
// amount: of a range, the larger one.
func counted(p Parts) float64 {
	if p.AmountMax != nil {
		return *p.AmountMax
	}
	return *p.Amount
}

// FormKey names the forms that a line needs when its amount changes, and
// reports whether it needs any. Only a name right after a number without a
// unit changes: "2 jajka" but "2 łyżki masła".
func (l *Language) FormKey(p Parts) (phrase, after string, ok bool) {
	if p.Unit != "" || p.Amount == nil || p.NameAfterAmount == "" {
		return "", "", false
	}
	if p.Name != "" {
		return p.Name, "one", true // the basic form is the one after 1
	}
	return p.NameAfterAmount, l.Category(counted(p)), true
}

// Scale multiplies the amounts of a line by factor, rounds them for a
// kitchen, and picks the form of the name that fits the new amount. When
// that form is not known, the name moves before the amount, where any
// number fits: "jajko: 6".
func (l *Language) Scale(p Parts, factor float64, forms FormLookup) Parts {
	if factor == 1 || p.Amount == nil || p.Unit == ToTaste || p.Unit == Some {
		return p
	}
	out := p
	a := round(*p.Amount*factor, p.Unit)
	out.Amount = &a
	if p.AmountMax != nil {
		if b := round(*p.AmountMax*factor, p.Unit); b > a {
			out.AmountMax = &b
		} else {
			out.AmountMax = nil
		}
	}
	phrase, after, ok := l.FormKey(p)
	if !ok {
		return out
	}
	was, now := l.Category(counted(p)), l.Category(counted(out))
	switch {
	case was == now:
		return out
	case now == "one" && p.Name != "":
		out.NameAfterAmount = p.Name
		return out
	}
	if forms != nil {
		if f, found := forms(phrase, after); found && f.For(now) != "" {
			out.NameAfterAmount = f.For(now)
			return out
		}
	}
	if out.Name == "" {
		out.Name = p.NameAfterAmount
	}
	out.NameAfterAmount = ""
	return out
}

// round makes a scaled amount one that can be measured: "335 g", not
// "333,33 g", and "1⅓ łyżki", not "1,33 łyżki". It is never 0.
func round(n float64, unit string) float64 {
	nearest := func(step float64) float64 { return math.Max(math.Round(n/step)*step, step) }
	switch {
	case unit == "g" || unit == "ml":
		switch {
		case n < 10:
			return nearest(0.5)
		case n < 100:
			return nearest(1)
		case n < 1000:
			return nearest(5)
		default:
			return nearest(10)
		}
	case decimalUnits[unit]:
		return nearest(0.01)
	case n < 3:
		// Quarters and thirds, as spoons and cups are marked.
		whole := math.Floor(n)
		best := whole
		for _, part := range []float64{1.0 / 4, 1.0 / 3, 1.0 / 2, 2.0 / 3, 3.0 / 4, 1} {
			if math.Abs(whole+part-n) < math.Abs(best-n) {
				best = whole + part
			}
		}
		return math.Max(best, 0.25)
	case n < 10:
		return nearest(0.5)
	default:
		return nearest(1)
	}
}

// CheckForms reports whether the forms that the AI gave for a phrase can be
// used. Each of the language's categories needs a form with the same words
// as the phrase, only with other endings: "duże jajko", "dużych jajek".
func (l *Language) CheckForms(phrase string, f Forms) bool {
	want := strings.Fields(textfold.Fold(phrase))
	if len(want) == 0 {
		return false
	}
	for _, e := range l.Examples() {
		form := f.For(e.Category)
		if utf8.RuneCountInString(form) > 100 {
			return false
		}
		got := strings.Fields(textfold.Fold(form))
		if len(got) != len(want) {
			return false
		}
		for i := range got {
			if !sameStem(got[i], want[i]) {
				return false
			}
		}
	}
	return true
}

// sameStem reports whether two folded words can be forms of one word.
// Polish changes the endings, and sometimes all but two letters.
func sameStem(a, b string) bool {
	ra, rb := []rune(a), []rune(b)
	if len(ra) < 2 || len(rb) < 2 {
		return a == b
	}
	return ra[0] == rb[0] && ra[1] == rb[1]
}
