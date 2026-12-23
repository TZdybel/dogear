package ingredient

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

// parts writes a line with everything that is stored of it.
func (p Parts) parts() string {
	amount := func(n *float64) string {
		if n == nil {
			return "-"
		}
		return strconv.FormatFloat(*n, 'g', 6, 64)
	}
	return strings.Join([]string{amount(p.Amount), amount(p.AmountMax), p.Unit, p.Name, p.NameAfterAmount, p.Remark}, "|")
}

// TestEdit: a line of the form is changed. Of an amount and its cups, the one
// that was changed counts, and what was not changed stays as it is stored.
func TestEdit(t *testing.T) {
	pl, en := language(t, "pl"), language(t, "en")
	stored := func(n float64, unit, name, after, remark string) Parts {
		return Parts{Amount: &n, Unit: unit, Name: name, NameAfterAmount: after, Remark: remark, Original: "x"}
	}
	two := stored(2, "cup_250", "mąka", "mąki", "")
	imported := stored(240, "g", "mąka", "mąki", "2 szklanki amerykańskie")
	flour := stored(240, "g", "flour", "flour", "2 cups")
	old := stored(2, "cup_250", "", "flour", "")
	beef := stored(500, "g", "beef", "beef", "")
	butter := stored(225, "g", "masło", "masła", "8 uncji")
	yoghurt := stored(240, "ml", "jogurt", "jogurtu", "250 g")
	for _, c := range []struct {
		lang        *Language
		old         Parts
		line, parts string // the changed line, and what is stored then
		metric      string // what the page shows then, or "" for the changed line
	}{
		// The table in the plan.
		{pl, two, "350 g mąki (2 szklanki)", "350|-|g|mąka|mąki|", "350 g mąki"},
		{pl, two, "300 g mąki", "300|-|g|mąka|mąki|", ""},
		{pl, two, "300 g mąki (3 szklanki)", "3|-|cup_250|mąka|mąki|", "450 g mąki (3 szklanki)"},
		{pl, two, "400 g mąki (3 szklanki)", "400|-|g|mąka|mąki|3 szklanki", ""},
		{pl, two, "300 g mąki żytniej (2 szklanki)", "300|-|g||mąki żytniej|2 szklanki", ""},
		// The same in imperial.
		{pl, two, "12 uncji mąki (2 szklanki)", "340|-|g|mąka|mąki|", "340 g mąki"},
		{pl, two, "10½ uncji mąki", "300|-|g|mąka|mąki|", "300 g mąki"},
		{pl, two, "10½ uncji mąki (3 szklanki)", "3|-|cup_250|mąka|mąki|", "450 g mąki (3 szklanki)"},
		{pl, two, "14 uncji mąki (3 szklanki)", "400|-|g|mąka|mąki|3 szklanki", "400 g mąki (3 szklanki)"},
		{pl, two, "10½ uncji mąki żytniej (2 szklanki)", "300|-|g||mąki żytniej|2 szklanki", "300 g mąki żytniej (2 szklanki)"},
		// From a form of 1.3.0.
		{pl, two, "3 szklanki mąki", "3|-|cup_250|mąka|mąki|", "450 g mąki (3 szklanki)"},
		{pl, two, "2 szklanki mąki żytniej", "2|-|cup_250||mąki żytniej|", "260 g mąki żytniej (2 szklanki)"},
		{pl, two, "3 szklanki mąki (2 szklanki)", "3|-|cup_250|mąka|mąki|", "450 g mąki (3 szklanki)"},
		{en, old, "3 cups flour", "360|-|g||flour|3 cups", "360 g flour (3 cups)"},
		{en, old, "2 cups rye flour", "2|-|cup_250||rye flour|", "260 g rye flour (2 cups)"},
		// Ounces of cups stay as they were on the screen: 375 g are 13 oz, and 380 g are not.
		{pl, stored(2.5, "cup_250", "mąka", "mąki", ""), "13 uncji mąki żytniej (2½ szklanki)", "370|-|g||mąki żytniej|2½ szklanki", "370 g mąki żytniej (2½ szklanki)"},
		// Ranges, words, and the same thing spelt differently.
		{pl, two, "300 g mąki (2-3 szklanki)", "2|3|cup_250|mąka|mąki|", "300–450 g mąki (2–3 szklanki)"},
		{pl, two, "300 g mąki (2 szkl.)", "300|-|g|mąka|mąki|2 szkl.", ""},
		{pl, two, "300g mąki (przesianej, 2 szklanki)", "300|-|g|mąka|mąki|przesianej, 2 szklanki", "300 g mąki (przesianej, 2 szklanki)"},
		{pl, two, "300 g mąki (przesianej, 3 szklanki)", "3|-|cup_250|mąka|mąki|przesianej", "450 g mąki (przesianej, 3 szklanki)"},
		{pl, two, "300 g mąki (ok. 3 szklanki)", "3|-|cup_250|mąka|mąki|ok.", "450 g mąki (ok. 3 szklanki)"},
		{pl, two, "300 g mąki (3 czubate szklanki)", "450|-|g|mąka|mąki|3 czubate szklanki", "450 g mąki (3 czubate szklanki)"},
		{pl, two, "350 g mąki (przesianej, 2 szklanki)", "350|-|g|mąka|mąki|przesianej", "350 g mąki (przesianej)"},
		{pl, two, "300 g mąki (2 szklanki) (przesianej)", "300|-|g|mąka|mąki|2 szklanki, przesianej", "300 g mąki (2 szklanki, przesianej)"},
		{pl, stored(2, "cup_250", "mąka", "mąki", "ok."), "350 g mąki (ok. 2 szklanki)", "350|-|g|mąka|mąki|", "350 g mąki"},
		{pl, stored(2, "cup_250", "mąka", "mąki", "250 g"), "250 g mąki żytniej (2 szklanki)", "250|-|g||mąki żytniej|2 szklanki", ""},
		{pl, stored(2, "cup_250", "mąka", "", ""), "mąka 350 g (2 szklanki)", "350|-|g|mąka||", "mąka 350 g"},
		{pl, stored(2, "cup_250", "", "mąki (typ 450)", ""), "350 g mąki (typ 450) (2 szklanki)", "350|-|g||mąki|typ 450", "350 g mąki (typ 450)"},
		{pl, stored(1, "cup_250", "mleko", "mleka", ""), "10 uncji płynu mleka (1 szklanka)", "300|-|ml|mleko|mleka|", "300 ml mleka"},
		{pl, stored(1, "cup_250", "mleko", "mleka", ""), "8½ uncji płynu mleka (2 szklanki)", "2|-|cup_250|mleko|mleka|", "500 ml mleka (2 szklanki)"},
		// Cups from the USA.
		{pl, imported, "300 g mąki (2 szklanki amerykańskie)", "300|-|g|mąka|mąki|", "300 g mąki"},
		{pl, imported, "10 uncji mąki (2 szklanki amerykańskie)", "280|-|g|mąka|mąki|", "280 g mąki"},
		{pl, imported, "240 g mąki (3 szklanki amerykańskie)", "360|-|g|mąka|mąki|3 szklanki amerykańskie", "360 g mąki (3 szklanki amerykańskie)"},
		{pl, imported, "240 g mąki (2 szklanki)", "2|-|cup_250|mąka|mąki|", "300 g mąki (2 szklanki)"},
		{pl, imported, "8½ uncji mąki żytniej (2 szklanki amerykańskie)", "240|-|g||mąki żytniej|2 szklanki amerykańskie", "240 g mąki żytniej (2 szklanki amerykańskie)"},
		{en, flour, "8½ oz flour (3 cups)", "360|-|g|flour|flour|3 cups", "360 g flour (3 cups)"},
		{en, flour, "10 oz flour (2 cups)", "280|-|g|flour|flour|", "280 g flour"},
		{en, stored(480, "ml", "", "kale chips", "2 cups"), "16 fl oz kale chips (1 cup)", "240|-|ml||kale chips|1 cup", "240 ml kale chips (1 cup)"},
		// Nobody knows what a cup of these weighs, but the recipe says it.
		{pl, stored(240, "g", "", "płatków dziwnych", "2 szklanki amerykańskie"), "240 g płatków dziwnych (3 szklanki amerykańskie)", "360|-|g||płatków dziwnych|3 szklanki amerykańskie", "360 g płatków dziwnych (3 szklanki amerykańskie)"},
		{pl, stored(240, "g", "", "płatków dziwnych", "2 szklanki amerykańskie"), "8½ uncji płatków dziwnych (3 szklanki amerykańskie)", "360|-|g||płatków dziwnych|3 szklanki amerykańskie", "360 g płatków dziwnych (3 szklanki amerykańskie)"},
		{pl, stored(240, "g", "", "płatków dziwnych", "2 szklanki amerykańskie"), "240 g płatków dziwnych (2 szklanki)", "250|-|g||płatków dziwnych|2 szklanki", "250 g płatków dziwnych (2 szklanki)"},
		{pl, stored(240, "g", "", "płatków dziwnych", "2 szklanki amerykańskie"), "240 g płatków dziwnych (1-2 szklanki amerykańskie)", "120|240|g||płatków dziwnych|1-2 szklanki amerykańskie", "120–240 g płatków dziwnych (1-2 szklanki amerykańskie)"},
		{pl, stored(2, "cup_250", "", "płatków dziwnych", "240 g"), "240 g płatków dziwnych (3 szklanki)", "360|-|g||płatków dziwnych|3 szklanki", "360 g płatków dziwnych (3 szklanki)"},
		{pl, stored(2, "cup_250", "", "płatków dziwnych", ""), "500 ml płatków dziwnych (3 szklanki)", "3|-|cup_250||płatków dziwnych|", "750 ml płatków dziwnych (3 szklanki)"},
		// "ok." before a line that has its cups in brackets.
		{pl, two, "ok. 300 g mąki (2 szklanki)", "300|-|g|mąka|mąki|ok. 2 szklanki", "300 g mąki (ok. 2 szklanki)"},
		{pl, two, "ok. 10½ uncji mąki (przesianej, 2 szklanki)", "300|-|g|mąka|mąki|przesianej, ok. 2 szklanki", "300 g mąki (przesianej, ok. 2 szklanki)"},
		{pl, two, "ok. 300 g mąki (3 szklanki)", "3|-|cup_250|mąka|mąki|ok.", "450 g mąki (ok. 3 szklanki)"},
		{pl, two, "Ok. 350 g mąki (2 szklanki)", "350|-|g|mąka|mąki|ok.", "350 g mąki (ok.)"},
		{en, flour, "about 10 oz flour (2 cups)", "280|-|g|flour|flour|about", "280 g flour (about)"},
		// A cup that 1.3.0 stored in English has the same name, and 250 ml.
		{en, old, "300 g flour (3 cups)", "3|-|cup_250||flour|", "450 g flour (3 cups)"},
		{en, old, "12 oz flour (2 cups)", "340|-|g||flour|", "340 g flour"},
		// The amount was not changed, so it is not read from rounded ounces.
		{en, beef, "18 oz veal", "500|-|g||veal|", "500 g veal"},
		{en, beef, "18 oz beef (lean)", "500|-|g|beef|beef|lean", "500 g beef (lean)"},
		{en, beef, "20 oz beef", "570|-|g|beef|beef|", "570 g beef"},
		{pl, stored(1, "l", "mleko", "mleka", ""), "33 uncji płynu mleka 2%", "1|-|l||mleka 2%|", "1 l mleka 2%"},
		{pl, stored(15, "ml", "sok", "soku", ""), "1 łyżka soku z cytryny", "15|-|ml||soku z cytryny|", "15 ml soku z cytryny"},
		{pl, stored(15, "ml", "sok", "soku", ""), "2 łyżki soku", "2|-|tbsp|sok|soku|", "2 łyżki soku"},
		// Ounces that imperial leaves out of the brackets.
		{pl, butter, "8 uncji margaryny", "225|-|g||margaryny|8 uncji", "225 g margaryny (8 uncji)"},
		{pl, butter, "10 uncji masła", "280|-|g|masło|masła|", "280 g masła"},
		{pl, butter, "300 g masła (8 uncji)", "300|-|g|masło|masła|8 uncji", ""},
		// An old measure doesn't count instead of the new amount.
		{pl, yoghurt, "10 uncji płynu jogurtu (250 g)", "300|-|ml|jogurt|jogurtu|250 g", "300 ml jogurtu (250 g)"},
		{pl, yoghurt, "8 uncji płynu jogurtu (300 g)", "240|-|ml|jogurt|jogurtu|300 g", "240 ml jogurtu (300 g)"},
		// A changed line is read as any other for the rest.
		{pl, two, "mąka", "-|-||mąka||", ""},
		{pl, two, "mąki do smaku", "-|-|to_taste|mąki||", ""},
		{pl, two, "300 g mąki + 2 uncje cukru (2 szklanki)", "-|-||300 g mąki + 2 uncje cukru (2 szklanki)||", ""},
		{en, stored(8, "", "", "oz cream cheese", ""), "8 oz mascarpone", "225|-|g||mascarpone|", "225 g mascarpone"},
		{pl, stored(3, "", "jajko", "jajka", ""), "5 jajek", "5|-|||jajek|", ""},
		{pl, stored(1, "can", "pomidory", "pomidorów", "400 g"), "2 puszki pomidorów (400 g)", "2|-|can|pomidory|pomidorów|400 g", ""},
		{pl, stored(2, "tbsp", "masło", "masła", "30 g"), "3 łyżki masła (30 g)", "3|-|tbsp|masło|masła|30 g", ""},
	} {
		p := c.lang.Edit(c.line, c.old)
		if p.parts() != c.parts || p.Original != c.line {
			t.Errorf("%q changed to %q: stored %s from %q, want %s", c.lang.String(c.old), c.line, p.parts(), p.Original, c.parts)
		}
		if c.metric == "" {
			c.metric = c.line
		}
		if got := c.lang.shown(p, 1, false); got != c.metric {
			t.Errorf("%q changed to %q: shown as %q, want %q", c.lang.String(c.old), c.line, got, c.metric)
		}
		if !Known(p.Unit) {
			t.Errorf("%q: stored in %q", c.line, p.Unit)
		}
	}
}

// TestWordings: version 1.3.0 wrote "½ cups".
func TestWordings(t *testing.T) {
	half := 0.5
	en := language(t, "en")
	for name, p := range map[string]Parts{"½ cups sugar": {NameAfterAmount: "sugar"}, "sugar ½ cups": {Name: "sugar"}, "½ cup sugar": {NameAfterAmount: "sugar"}, "105 g sugar (½ cup)": {NameAfterAmount: "sugar"}, "3¾ oz sugar (½ cup)": {NameAfterAmount: "sugar"}} {
		p.Amount, p.Unit = &half, "cup_250"
		if got := en.Wordings(p); !slices.Contains(got, name) {
			t.Errorf("%q is not in %q", name, got)
		}
	}
}

func FuzzEdit(f *testing.F) {
	f.Add("2 szklanki mąki (ok. 250 g, 8 uncji)", "300 g mąki (3 szklanki)")
	f.Add("240 g mąki (2 szklanki amerykańskie)", "8½ uncji mąki (ok. 3 czubate szklanki amerykańskie)")
	f.Add("1–2 kg x (a) (b)", "2¼–4½ funta y (a) (b)")
	l := language(f, "pl")
	f.Fuzz(func(t *testing.T, old, line string) {
		p := l.Parse(old)
		before := p.parts()
		if got := l.Edit(line, p); !Known(got.Unit) || got.Name == "" && got.NameAfterAmount == "" && strings.TrimSpace(line) != "" {
			t.Errorf("%q changed to %q: stored %s", old, line, got.parts())
		}
		if p.parts() != before {
			t.Errorf("%q: the stored line changed", old)
		}
	})
}
