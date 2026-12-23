package ingredient

import (
	"cmp"
	"slices"
	"strings"
)

// Wordings lists all lines that the form has for a stored one: in metric, in
// imperial, and as version 1.3.0 wrote it. The units can change while a form is
// open, and phones keep text that was not saved.
func (l *Language) Wordings(p Parts) []string {
	out := []string{l.String(l.Show(p, View{Factor: 1})), l.String(l.Show(p, View{Factor: 1, Imperial: true}))}
	// 1.3.0 showed what is stored, but "½ cups" and not "½ cup".
	line := l.Format(p)
	number, _, _ := strings.Cut(line.Amount, "\u00a0")
	for _, unit := range formsOf(l.pack.Units[p.Unit].Forms) {
		line.Amount = number + " " + unit
		out = append(out, line.text())
	}
	return out
}

// Edit reads a line that the form showed for the stored line old, and that was
// changed there. An amount that still says the same stays as it is stored: 500 g
// must not become 510 g because someone corrected the name in "18 oz beef". And
// of the amount and the cups in "300 g mąki (2 szklanki)", the one that was
// changed counts.
func (l *Language) Edit(line string, old Parts) Parts {
	p := l.readShown(line)
	if p.Amount == nil || l.halfRead(p) {
		return l.Parse(line).named(old)
	}
	metric := l.Show(old, View{Factor: 1})
	metric.Remark = withSpaces(metric.Remark)
	stored := old
	if Cup(old.Unit) {
		stored = metric // what a cup weighs depends on the name, but the line says it
	}
	for _, form := range []struct{ shown, stored Parts }{
		{metric, stored}, {l.Show(old, View{Factor: 1, Imperial: true}), stored}, {old, old},
	} {
		if l.amount(p) != l.amount(form.shown) {
			continue
		}
		was, now := l.cupsIn(form.shown.Remark), l.cupsIn(p.Remark)
		if len(was) == 1 && len(now) == 1 && l.amount(was[0].Parts) != l.amount(now[0].Parts) {
			return l.fromCups(p.named(old), now[0], was[0], form.stored, old.Unit)
		}
		if p.Remark == strings.Join(strings.Fields(form.shown.Remark), " ") {
			p.Remark = form.stored.Remark // also what imperial leaves out
		}
		amount := form.stored
		if Cup(old.Unit) && slices.Contains(converted, p.Unit) && !Cup(p.Unit) {
			// Ounces calculated from cups: those on the screen count.
			amount = p
			Convert(&amount, p.Unit, 0)
		}
		p.Amount, p.AmountMax, p.Unit = amount.Amount, amount.AmountMax, amount.Unit
		return p.named(old)
	}

	// Another amount: the old cups are wrong now. Other measures stay, but they
	// must not count instead of what was typed, as they would in a new line.
	var before []string
	for _, part := range l.Remark(metric.Remark) {
		if m, ok := l.readMeasure(part.Text); ok {
			before = append(before, l.plain(m))
		}
	}
	var kept, rest []RemarkPart
	parts := l.Remark(p.Remark)
	for _, part := range parts {
		m, ok := l.readMeasure(part.Text)
		switch same := ok && slices.Contains(before, l.plain(m)); {
		case same && Cup(m.Unit):
		case same && slices.Contains(converted, p.Unit):
			kept = append(kept, part)
		default:
			rest = append(rest, part)
		}
	}
	if first, _, _ := strings.Cut(p.Original, " "); len(rest)+len(kept) < len(parts) && slices.Contains(l.pack.About, strings.ToLower(first)) {
		p.Remark = AddRemark(JoinRemark(rest), strings.ToLower(first)) // "ok. 350 g": not about the cups
	} else if len(rest) < len(parts) {
		p.Remark = JoinRemark(rest)
	}
	if p = l.stored(p); len(kept) > 0 && p.Amount != nil {
		p.Remark = JoinRemark(append(kept, l.Remark(p.Remark)...))
	}
	return p.named(old)
}

// readShown is read for a line that can end in a bracket of ours, after one that
// belongs to the name.
func (l *Language) readShown(line string) Parts {
	p := l.read(line)
	all := brackets.FindAllStringSubmatchIndex(p.Original, -1)
	if len(all) < 2 || all[len(all)-1][1] != len(p.Original) {
		return p
	}
	last := all[len(all)-1]
	q := l.read(p.Original[:last[0]])
	q.Remark, q.Original = AddRemark(q.Remark, strings.TrimSpace(p.Original[last[2]:last[3]])), p.Original
	return q
}

// named adds the basic name that a line can't tell, if it is about the same thing.
func (p Parts) named(old Parts) Parts {
	if p.Name == "" && p.NameAfterAmount == old.NameAfterAmount {
		p.Name = old.Name
	}
	return p
}

// cupsIn returns the cups in a remark.
func (l *Language) cupsIn(remark string) (cups []measure) {
	for _, part := range l.Remark(remark) {
		if m, ok := l.readMeasure(part.Text); ok && Cup(m.Unit) {
			cups = append(cups, m)
		}
	}
	return cups
}

// plain writes a measure in one way, however it was typed.
func (l *Language) plain(m measure) string {
	m.about, m.word = "", ""
	return l.showMeasure(m)
}

// CupLine turns a changed line around if it has cups in brackets: "300 g mąki (3
// szklanki)" becomes "3 szklanki mąki". The cups tell its language, and the grams
// that only the screen has don't. ok is false for all other lines.
func (l *Language) CupLine(line string) (turned string, ok bool) {
	p := l.readShown(line)
	for _, part := range l.Remark(p.Remark) {
		if isCup(part) {
			words := slices.DeleteFunc(strings.Fields(part.Text), func(word string) bool { return l.fills[strings.ToLower(word)] != "" })
			return strings.Join(words, " ") + " " + cmp.Or(p.NameAfterAmount, p.Name), true
		}
	}
	return "", false
}

// fromCups gives a line the amount that the cups in its remark hold. Before, it
// was stored with the unit unit, and the cups before held shown.
func (l *Language) fromCups(p Parts, cups, before measure, shown Parts, unit string) Parts {
	p.Amount, p.AmountMax, p.Unit = cups.Amount, cups.AmountMax, cups.Unit
	// In English, 1.3.0 stored a cup of 250 ml, and both have the same name.
	if old := (Parts{Amount: p.Amount, AmountMax: p.AmountMax, Unit: unit}); Cup(unit) && l.amount(old) == l.amount(p) {
		p.Unit = unit
	}
	grams, known := l.cups(l.pack, p.Unit, l.withoutOf(cmp.Or(p.Name, p.NameAfterAmount)))
	if !known && Weight(shown.Unit) {
		// Only the recipe says what a cup of this weighs.
		q := cups.Parts.times(Size(cups.Unit)*middle(shown)/middle(before.Parts), "g").rounded(tidy)
		p.Amount, p.AmountMax, p.Unit = q.Amount, q.AmountMax, q.Unit
		return p
	}
	if p.Unit != "cup_250" {
		Convert(&p, p.Unit, grams)
		return p
	}
	rest := slices.DeleteFunc(l.Remark(p.Remark), isCup)
	if cups.before == "" && cups.last == "" && (cups.about == "" || len(rest) == 0) {
		p.Remark = JoinRemark(rest) + strings.TrimSpace(cups.about)
		return p
	}
	// "3 czubate szklanki" can only stand in a remark.
	q := l.Show(Parts{Amount: p.Amount, AmountMax: p.AmountMax, Unit: p.Unit, Name: p.Name, NameAfterAmount: p.NameAfterAmount}, View{Factor: 1})
	p.Amount, p.AmountMax, p.Unit = q.Amount, q.AmountMax, q.Unit
	return p
}
