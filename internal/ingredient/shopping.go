package ingredient

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
)

// Shopping is how a line goes onto a shopping list: what to buy, and how
// much. A line whose basic form isn't known goes whole, as the name, because
// the form after an amount ("masła") reads wrong on its own. ToBuy has taken out
// the brackets.
func (l *Language) Shopping(p Parts) (name, quantity string) {
	if p.Name == "" {
		return withSpaces(l.String(p)), ""
	}
	q := p
	if q.Amount != nil && q.Unit == "" {
		// "jajka 3" says less on a list than "jajka 3 sztuki".
		q.Unit = "piece"
	}
	return p.Name, withSpaces(l.Amount(q))
}

// Retyped is Shopping for a line that a person wrote in place of another one on
// the list. If only the amount is new, the name stays apart from it. All else goes
// whole, as it was written, because Dogear could read it wrong.
func (l *Language) Retyped(text string, was Parts) (name, quantity string) {
	line := l.Format(was)
	bare := line.After
	amount, same := strings.CutSuffix(text, " "+bare)
	if bare == "" {
		bare = line.Before
		amount, same = strings.CutPrefix(text, bare+" ")
	}
	switch {
	case was.Name == "":
		return text, ""
	case text == bare:
		return was.Name, ""
	case !same:
		return text, ""
	}
	sure, guessed := strings.CutPrefix(amount, "~")
	low, high, rest, ok := l.cutAmount(sure)
	unit, rest := l.cutUnit(rest)
	if !ok || rest != "" {
		return text, ""
	}
	if unit == "" {
		amount = withSpaces(l.Amount(Parts{Amount: low, AmountMax: high, Unit: "piece"})) // as in Shopping
		if guessed {
			amount = "~" + amount
		}
	}
	return was.Name, amount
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
// can't go wrong: the same name, the same unit after the number or another one of
// weight or volume, and plain amounts. Counted names ("3 jajka") are left apart,
// because their form changes with the number.
func Add(a, b Parts) (Parts, bool) {
	plainAmounts := a.Amount != nil && b.Amount != nil && a.AmountMax == nil && b.AmountMax == nil
	if !sameName(a, b) || !plainAmounts || !slices.Contains(units, a.Unit) {
		return a, false
	}
	if a.Unit != b.Unit {
		if !Metric(a.Unit) || !Metric(b.Unit) || Weight(a.Unit) != Weight(b.Unit) {
			return a, false
		}
		// "1 kg" and "200 g" are 1200 g.
		unit := a.Unit
		if Size(b.Unit) < Size(unit) {
			unit = b.Unit
		}
		a, b = a.times(Size(a.Unit)/Size(unit), unit), b.times(Size(b.Unit)/Size(unit), unit)
	}
	sum := *a.Amount + *b.Amount
	a.Amount = &sum
	a.Name, a.NameAfterAmount = cmp.Or(a.Name, b.Name), cmp.Or(a.NameAfterAmount, b.NameAfterAmount)
	a.Original = ""
	return a, true
}

// sameName compares the basic forms. A line that was typed has only the form
// after the unit, and that one is as good: "masła" is always "masło".
func sameName(a, b Parts) bool {
	if a.Name != "" && b.Name != "" {
		return strings.EqualFold(a.Name, b.Name)
	}
	return a.NameAfterAmount != "" && strings.EqualFold(a.NameAfterAmount, b.NameAfterAmount)
}
