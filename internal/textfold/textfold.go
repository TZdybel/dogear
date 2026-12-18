// Package textfold simplifies text so that a search finds a word however it
// is typed: "zurek" finds "Żurek".
package textfold

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// letters that Unicode does not split into a plain letter and an accent.
var letters = strings.NewReplacer("ł", "l", "đ", "d", "ø", "o", "ß", "ss", "æ", "ae", "œ", "oe", "ı", "i")

// Fold returns s in lower case, without accents and with single spaces.
func Fold(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		if !unicode.Is(unicode.Mn, r) {
			b.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(letters.Replace(b.String())), " ")
}

// Match reports whether every word of query occurs in folded, which must
// already be the result of Fold. The order of the words does not matter.
func Match(folded, query string) bool {
	for _, word := range strings.Fields(Fold(query)) {
		if !strings.Contains(folded, word) {
			return false
		}
	}
	return true
}
