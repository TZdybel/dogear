package ingredient

import (
	"slices"
	"strings"
	"unicode"
)

// Shopping is how a line goes onto a shopping list: what to buy, and how
// much. A line whose basic form isn't known goes whole, as the name, because
// the form after an amount ("masła") reads wrong on its own.
func (l *Language) Shopping(p Parts) (name, quantity string) {
	if p.Name == "" {
		return withSpaces(l.String(p)), ""
	}
	q := p
	if q.Amount != nil && q.Unit == "" {
		// "jajka 3" says less on a list than "jajka 3 sztuki".
		q.Unit = "piece"
	}
	quantity = l.Amount(q)
	if p.Remark != "" {
		quantity = strings.TrimSpace(quantity + " (" + p.Remark + ")")
	}
	return p.Name, withSpaces(quantity)
}

// Amount is the amount with its unit, such as "2 łyżki" or "do smaku", or ""
// when the line has none.
func (l *Language) Amount(p Parts) string { return l.amount(p) }

// withSpaces takes out the non-breaking spaces that keep "2 łyżki" together on
// a page. Other apps get ordinary text.
func withSpaces(s string) string { return strings.ReplaceAll(s, "\u00a0", " ") }

// Staple reports whether most kitchens have this already: a line "to taste",
// or one named only with words such as water, salt and pepper. Shopping lists
// start with these unticked. The match is strict, as in nutrition: one other
// word, as in "sól morska", makes it something to buy.
func (l *Language) Staple(p Parts) bool {
	if p.Unit == ToTaste {
		return true
	}
	name := p.Name
	if name == "" {
		name = p.NameAfterAmount
	}
	words := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return !unicode.IsLetter(r) })
	staple := false
	for _, w := range words {
		switch {
		case slices.Contains(l.pack.Staples, w):
			staple = true
		case !slices.Contains(l.pack.Joiners, w):
			return false
		}
	}
	return staple
}

// Add puts two lines of one thing together, as a shopping list does with
// butter for the dough and butter for the filling. It works only where it
// can't go wrong: the same basic form, the same unit after the number, plain
// amounts and no remarks. Counted names ("3 jajka") are left apart, because
// their form changes with the number.
func Add(a, b Parts) (Parts, bool) {
	same := a.Name != "" && strings.EqualFold(a.Name, b.Name) && a.Unit == b.Unit
	plainAmounts := a.Amount != nil && b.Amount != nil && a.AmountMax == nil && b.AmountMax == nil
	if !same || !plainAmounts || a.Remark != "" || b.Remark != "" || !slices.Contains(units, a.Unit) {
		return a, false
	}
	sum := *a.Amount + *b.Amount
	a.Amount = &sum
	if a.NameAfterAmount == "" {
		a.NameAfterAmount = b.NameAfterAmount
	}
	a.Original = ""
	return a, true
}
