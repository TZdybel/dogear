package draft

import (
	"slices"
	"strings"

	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/lang"
	"github.com/TZdybel/dogear/internal/textfold"
)

// The AI gives two forms of a name, and sometimes copies one of them from the
// source instead of translating it. Nothing here knows many words. It compares
// the two forms with each other and with the words of the source.

// agree returns both forms of a name if they fit together. If one of them was
// left in the words of the source, it is empty: a form that isn't known is
// better than one in the wrong language.
func (b builder) agree(name, after, original string) (string, string) {
	if name == "" || after == "" {
		return name, after
	}
	if there, here := otherLetters(b.words, name), otherLetters(b.words, after); there != here {
		if there {
			return "", after
		}
		return name, ""
	}
	related := b.related(name, after)
	if within(name, original) {
		// "suchego makaronu penne" and "penne": the source is in another language,
		// and the name still has words of it.
		untranslated := b.abroad && !within(name, after)
		// "beef mince" and "ground beef", or two names without a common word.
		reworded := b.words.Rewords && !within(name, after) || !related && !b.home
		if untranslated || reworded && !within(after, original) {
			return "", after
		}
	}
	if !related {
		return name, ""
	}
	return name, after
}

// within reports whether all words of a name are in a text, perhaps with other
// endings.
func within(name, text string) bool {
	have := strings.Fields(textfold.Fold(text))
	return !slices.ContainsFunc(strings.Fields(textfold.Fold(name)), func(word string) bool {
		return !slices.ContainsFunc(have, func(h string) bool {
			n := min(len(word), len(h))
			if n < 3 {
				return word == h // the "g" of "500 g" is not the beginning of "ground"
			}
			if n > 3 {
				n = max(3, n-2)
			}
			return word[:n] == h[:n]
		})
	})
}

// foreign reports whether the name that is left is in another language than
// the recipe. "Mozzarella" is the same in many. But a name that has two forms,
// of which one stands in a foreign source as it is, wasn't translated.
func (b builder) foreign(p ingredient.Parts) bool {
	if otherLetters(b.words, first(p.Name, p.NameAfterAmount)) {
		return true
	}
	if !b.abroad || p.Name == "" || p.NameAfterAmount == "" || strings.EqualFold(p.Name, p.NameAfterAmount) || !within(p.Name, p.Original) {
		return false
	}
	if !strings.Contains(b.source, readable(p.Original)) {
		return false // said in a video, perhaps in another language than the text
	}
	have := strings.Fields(readable(p.Original))
	return !slices.ContainsFunc(strings.Fields(readable(p.NameAfterAmount)), func(word string) bool { return !slices.Contains(have, word) })
}

// otherLetters reports whether a name has letters that only another language
// has.
func otherLetters(words *lang.Pack, name string) bool {
	return words.OwnLetters(name) == 0 && slices.ContainsFunc(lang.Codes(), func(code string) bool { return lang.Get(code).OwnLetters(name) > 0 })
}

// withoutUnit takes the unit off the end of a name: "4 slices" of "cheese
// slices". The spice in "4 whole cloves" has no other name.
func (b builder) withoutUnit(name, unit string) string {
	rest, last := name, ""
	if at := strings.LastIndex(name, " "); at > 0 {
		rest, last = name[:at], strings.ToLower(name[at+1:])
	}
	u := b.words.Units[unit]
	if last == "" || rest == "whole" || !slices.Contains(append([]string{u.One, u.Few, u.Many, u.Other}, u.Also...), last) {
		return name
	}
	return rest
}
