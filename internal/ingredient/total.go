package ingredient

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Next to something counted, a measure in the remark follows the number of
// servings: "2 puszki pomidorów (400 g)" becomes "4 puszki pomidorów (800 g)".
// Only words in the brackets themselves can say that it is the size of one, as
// in "po 400 g". Nothing that people don't see on the line decides it.

// adjective is the sign in "14-ounce".
var adjective = regexp.MustCompile(`(\d)-(\pL)`)

var numberThenWord = regexp.MustCompile(`([\d¼½¾⅓⅔⅛⅜⅝⅞])(?:-|\s*)(\pL+)`)

// asUnits writes sizes that are adjectives as amounts, in the words of any language:
// "14-ounce" as "14 ounce", and "8-uncjowa" as "8 uncji".
func (l *Language) asUnits(text string) string {
	text = numberThenWord.ReplaceAllStringFunc(text, func(size string) string {
		m := numberThenWord.FindStringSubmatch(size)
		for _, in := range append(l.others(), l) {
			for code, unit := range in.pack.Units {
				if slices.ContainsFunc(unit.Adjectives, func(start string) bool { return strings.HasPrefix(strings.ToLower(m[2]), start) }) {
					return m[1] + " " + in.pack.Unit(code, 5)
				}
			}
		}
		return size
	})
	return adjective.ReplaceAllString(text, "$1 $2")
}

// saysSize reports whether a part of a remark that names a measure says that it is
// the size of one: "po 400 g", "400 g each", "puszka 400 g", "14-ounce cans".
// Another number, as in "4 sztuki po 100 g", would be wrong for other servings.
func (l *Language) saysSize(part string) bool {
	words := wordsOf(part)
	for _, in := range append(l.others(), l) {
		for at := range words {
			m, ok := in.startsWith(strings.Join(words[at:], " "))
			if !ok {
				continue
			}
			around := slices.Concat(words[:at], strings.Fields(m.rest))
			other := slices.ContainsFunc(around, func(word string) bool {
				n, inWords := in.pack.Numbers[word]
				return inWords && n != 1 || word != "1" && strings.ContainsFunc(word, unicode.IsNumber)
			})
			before := at > 0 && slices.Contains(in.pack.SizesBefore, words[at-1])
			if !other && (before || adjective.MatchString(part) || slices.ContainsFunc(around, in.namesOne)) {
				return true
			}
			break
		}
	}
	return false
}

// namesOne reports whether a word stands for one of what is counted: "każda",
// "each", "puszka".
func (l *Language) namesOne(word string) bool {
	word = unitKey(word)
	return slices.Contains(l.pack.Sizes, word) || slices.ContainsFunc(packages, func(unit string) bool { return word == strings.ToLower(l.pack.Units[unit].One) })
}

// tellsMeasure reports whether a part of a remark names an amount of weight or
// volume, in any language.
func (l *Language) tellsMeasure(part string) bool {
	for _, in := range append(l.others(), l) {
		number := false
		for _, word := range wordsOf(part) {
			_, inWords := in.pack.Numbers[word]
			switch {
			case inWords || strings.ContainsFunc(word, unicode.IsNumber) && !strings.HasSuffix(word, "%"):
				number = true
			case number && Measured(in.units[unitKey(word)]):
				return true
			}
		}
	}
	return false
}

// wordsOf splits a text into words and numbers in small letters, without signs:
// "2 (14-oz) cans" has four.
func wordsOf(text string) []string {
	text = closeUp(strings.ReplaceAll(strings.ToLower(text), "×", "x"))
	return strings.Fields(apart(digitThenLetter.ReplaceAllString(text, "$1 $2")))
}

var (
	spaceBeforePercent = regexp.MustCompile(`(\d)\s+%`)
	bareFraction       = regexp.MustCompile(`(^|\s)\.(\d)`)
)

// closeUp writes "30 %" as "30%".
func closeUp(text string) string { return spaceBeforePercent.ReplaceAllString(text, "$1%") }
