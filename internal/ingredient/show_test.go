package ingredient

import (
	"fmt"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/TZdybel/dogear/internal/lang"
)

func (l *Language) shown(p Parts, factor float64, imperial bool) string {
	return plain(l.String(l.Show(p, View{Factor: factor, Imperial: imperial})))
}

// TestShow: what people see of a recipe in both systems.
func TestShow(t *testing.T) {
	pl, en := language(t, "pl"), language(t, "en")
	stored := func(n float64, unit, name, remark string) Parts {
		return Parts{Amount: &n, Unit: unit, NameAfterAmount: name, Remark: remark}
	}
	for _, c := range []struct {
		lang             *Language
		parts            Parts
		metric, imperial string
	}{
		{pl, pl.Parse("2 szklanki mąki"), "300 g mąki (2 szklanki)", "10½ uncji mąki (2 szklanki)"},
		{en, en.Parse("2 cups flour"), "240 g flour (2 cups)", "8½ oz flour (2 cups)"},
		{pl, pl.Parse("szklanka mleka"), "250 ml mleka (1 szklanka)", "8½ uncji płynu mleka (1 szklanka)"},
		{en, en.Parse("2 cups kale chips"), "480 ml kale chips (2 cups)", "16 fl oz kale chips (2 cups)"},
		{en, en.Parse("8 oz cream cheese"), "225 g cream cheese", "8 oz cream cheese"},
		{en, en.Parse("500 g beef"), "500 g beef", "18 oz beef"},
		{en, en.Parse("1 kg potatoes"), "1 kg potatoes", "2¼ lb potatoes"},
		{en, en.Parse("7 g yeast"), "7 g yeast", "7 g yeast"},
		{en, en.Parse("2 tbsp butter"), "2 tbsp butter", "2 tbsp butter"},
		{en, en.Parse("1 pinch salt"), "1 pinch salt", "1 pinch salt"},
		{en, en.Parse("3 eggs"), "3 eggs", "3 eggs"},
		{pl, pl.Parse("1 kg ziemniaków"), "1 kg ziemniaków", "2¼ funta ziemniaków"},
		{pl, pl.Parse("450 g wołowiny"), "450 g wołowiny", "1 funt wołowiny"},
		{pl, pl.Parse("mąka pszenna 500 g"), "mąka pszenna 500 g", "mąka pszenna 18 uncji"},
		{pl, pl.Parse("0,5 l mleka"), "0,5 l mleka", "17 uncji płynu mleka"},
		{pl, pl.Parse("25 dag sera"), "25 dag sera", "9 uncji sera"},
		{pl, pl.Parse("2 kg jabłek"), "2 kg jabłek", "4½ funta jabłek"},
		{pl, pl.Parse("55 g masła"), "55 g masła", "2 uncje masła"},
		{pl, pl.Parse("sól do smaku"), "sól do smaku", "sól do smaku"},
		{pl, pl.Parse("10 cm pora"), "10 cm pora", "10 cm pora"},
		// Cups of 250 ml that version 1.3.0 stored, or the AI guessed, in English.
		{en, stored(2, "cup_250", "flour", ""), "300 g flour (2 cups)", "10½ oz flour (2 cups)"},
		{en, stored(2, "cup_250", "of flour", ""), "300 g of flour (2 cups)", "10½ oz of flour (2 cups)"},
		{en, stored(1, "cup_250", "milk", ""), "250 ml milk (1 cup)", "8½ fl oz milk (1 cup)"},
		// Other foods and amounts of cups.
		{pl, pl.Parse("1 szklanka cukru"), "210 g cukru (1 szklanka)", "7½ uncji cukru (1 szklanka)"},
		{pl, pl.Parse("1½ szklanki mleka"), "375 ml mleka (1½ szklanki)", "12½ uncji płynu mleka (1½ szklanki)"},
		{pl, pl.Parse("½ szklanki masła"), "120 g masła (½ szklanki)", "4 uncje masła (½ szklanki)"},
		{pl, pl.Parse("1 szklanka jarmużu"), "22 g jarmużu (1 szklanka)", "¾ uncji jarmużu (1 szklanka)"},
		{pl, pl.Parse("¼ szklanki jarmużu"), "6 g jarmużu (¼ szklanki)", "6 g jarmużu (¼ szklanki)"},
		{pl, pl.Parse("1 szklanka mieszanki babci"), "250 ml mieszanki babci (1 szklanka)", "8½ uncji płynu mieszanki babci (1 szklanka)"},
		{pl, pl.Parse("2 szklanki szynki"), "500 ml szynki (2 szklanki)", "17 uncji płynu szynki (2 szklanki)"},
		{pl, pl.Parse("2-3 szklanki mąki"), "300–450 g mąki (2–3 szklanki)", "10½–16 uncji mąki (2–3 szklanki)"},
		{pl, pl.Parse("mąka: 2 szklanki"), "mąka 300 g (2 szklanki)", "mąka 10½ uncji (2 szklanki)"},
		{pl, pl.Parse("ok. 2 szklanki mąki"), "300 g mąki (ok. 2 szklanki)", "10½ uncji mąki (ok. 2 szklanki)"},
		{pl, pl.Parse("2 szklanki mąki (przesianej)"), "300 g mąki (przesianej, 2 szklanki)", "10½ uncji mąki (przesianej, 2 szklanki)"},
		{pl, pl.Parse("1 szklanka mąki i cukru"), "250 ml mąki i cukru (1 szklanka)", "8½ uncji płynu mąki i cukru (1 szklanka)"},
		// What the recipe says itself counts more than our weights.
		{pl, stored(2, "cup_250", "mąki", "250 g"), "250 g mąki (2 szklanki)", "9 uncji mąki (2 szklanki)"},
		{pl, stored(1, "cup_250", "mleka", "200 ml"), "200 ml mleka (1 szklanka)", "6½ uncji płynu mleka (1 szklanka)"},
		{pl, stored(1, "cup_250", "rukoli", "20 g"), "20 g rukoli (1 szklanka)", "¾ uncji rukoli (1 szklanka)"},
		{pl, stored(1, "cup_250", "jarmużu", "40 g"), "40 g jarmużu (1 szklanka)", "1½ uncji jarmużu (1 szklanka)"},
		// The size of the glass is no amount.
		{pl, stored(2, "cup_250", "mąki", "250 ml"), "300 g mąki (250 ml, 2 szklanki)", "10½ uncji mąki (250 ml, 2 szklanki)"},
		// Brackets that were saved stay. In imperial, ounces would be there twice.
		{pl, stored(225, "g", "masła", "8 uncji"), "225 g masła (8 uncji)", "8 uncji masła"},
		{pl, stored(225, "g", "masła", "zimne, 8 uncji"), "225 g masła (zimne, 8 uncji)", "8 uncji masła (zimne)"},
		{pl, stored(450, "g", "wołowiny", "1 funt"), "450 g wołowiny (1 funt)", "1 funt wołowiny"},
		{pl, stored(60, "ml", "śmietanki", "2 uncje płynu"), "60 ml śmietanki (2 uncje płynu)", "2 uncje płynu śmietanki"},
		{pl, stored(7, "g", "drożdży", "¼ uncji"), "7 g drożdży (¼ uncji)", "7 g drożdży (¼ uncji)"},
		{pl, stored(2, "cup_250", "mąki", "10 uncji"), "300 g mąki (10 uncji, 2 szklanki)", "10½ uncji mąki (2 szklanki)"},
		{pl, stored(500, "g", "wołowiny", "1 uncja"), "500 g wołowiny (1 uncja)", "18 uncji wołowiny (1 uncja)"}, // of something else
		{pl, stored(240, "g", "mąki", "2 szklanki amerykańskie"), "240 g mąki (2 szklanki amerykańskie)", "8½ uncji mąki (2 szklanki amerykańskie)"},
		{pl, stored(240, "g", "mąki", "2 szklanki amerykańskie, przesiana"), "240 g mąki (2 szklanki amerykańskie, przesiana)", "8½ uncji mąki (2 szklanki amerykańskie, przesiana)"},
		{pl, stored(2, "tbsp", "masła", "30 g"), "2 łyżki masła (30 g)", "2 łyżki masła (30 g)"},
		// Next to something counted, a measure is a size.
		{pl, stored(1, "can", "pomidorów", "400 g"), "1 puszka pomidorów (400 g)", "1 puszka pomidorów (400 g)"},
		{en, stored(1, "can", "tomatoes", "14 oz"), "1 can tomatoes (14 oz)", "1 can tomatoes (14 oz)"},
		// A range has one unit.
		{en, en.Parse("1-2 kg potatoes"), "1–2 kg potatoes", "2¼–4½ lb potatoes"},
		{en, en.Parse("450-500 g beef"), "450–500 g beef", "16–18 oz beef"},
		{en, en.Parse("5-7 g yeast"), "5–7 g yeast", "5–7 g yeast"},
		{en, en.Parse("20-40 ml oil"), "20–40 ml oil", "4–8 tsp oil"},
		{en, en.Parse("500-505 g beef"), "500–505 g beef", "18 oz beef"},
	} {
		before := fmt.Sprint(*orZero(c.parts.Amount), c.parts)
		if got := c.lang.shown(c.parts, 1, false); got != c.metric {
			t.Errorf("%q in metric: %q, want %q", c.lang.String(c.parts), got, c.metric)
		}
		if got := c.lang.shown(c.parts, 1, true); got != c.imperial {
			t.Errorf("%q in imperial: %q, want %q", c.lang.String(c.parts), got, c.imperial)
		}
		if fmt.Sprint(*orZero(c.parts.Amount), c.parts) != before {
			t.Errorf("%q: the stored line changed", c.lang.String(c.parts))
		}
	}
}

func orZero(n *float64) *float64 {
	if n == nil {
		return new(float64)
	}
	return n
}

func TestShowScaled(t *testing.T) {
	pl, en := language(t, "pl"), language(t, "en")
	n := 2.0
	stated := Parts{Amount: &n, Unit: "cup_250", NameAfterAmount: "mąki", Remark: "250 g"}
	glass := Parts{Amount: &n, Unit: "cup_250", NameAfterAmount: "mąki", Remark: "250 ml"}
	for _, c := range []struct {
		lang             *Language
		parts            Parts
		factor           float64
		metric, imperial string
	}{
		{pl, pl.Parse("2 szklanki mąki"), 2, "600 g mąki (4 szklanki)", "21 uncji mąki (4 szklanki)"},
		{pl, pl.Parse("2 szklanki mąki"), 2.5, "750 g mąki (5 szklanek)", "26 uncji mąki (5 szklanek)"},
		{pl, pl.Parse("2 szklanki mąki"), 0.25, "75 g mąki (½ szklanki)", "2¾ uncji mąki (½ szklanki)"},
		{pl, pl.Parse("1 szklanka mleka"), 1.0 / 3, "85 ml mleka (⅓ szklanki)", "2¾ uncji płynu mleka (⅓ szklanki)"},
		{pl, pl.Parse("¼ szklanki mąki"), 0.25, "9 g mąki", "9 g mąki"}, // not "¼ szklanki" again
		{pl, pl.Parse("ok. 2 szklanki mąki"), 2, "600 g mąki (ok. 4 szklanki)", "21 uncji mąki (ok. 4 szklanki)"},
		{pl, stated, 2, "500 g mąki (4 szklanki)", "18 uncji mąki (4 szklanki)"},
		{pl, stated, 1.0 / 3, "83 g mąki (⅔ szklanki)", "3 uncje mąki (⅔ szklanki)"},
		{pl, stated, 4.5, "1130 g mąki (9 szklanek)", "2½ funta mąki (9 szklanek)"},
		// Rounded once: 12½ g are too far from ½ oz, though 13 g are not.
		{pl, pl.Parse("5 g drożdży"), 2.5, "13 g drożdży", "13 g drożdży"},
		{pl, glass, 2, "600 g mąki (250 ml, 4 szklanki)", "21 uncji mąki (250 ml, 4 szklanki)"},
		{en, en.Parse("2 cups flour"), 1.5, "360 g flour (3 cups)", "12½ oz flour (3 cups)"},
		{en, en.Parse("8 oz cream cheese"), 2, "450 g cream cheese", "1 lb cream cheese"},
		{en, en.Parse("8 oz cream cheese"), 0.5, "115 g cream cheese", "4 oz cream cheese"},
		// From the exact amount: 33⅓ ml, not the 33 ml of metric.
		{en, en.Parse("100 ml milk"), 1.0 / 3, "33 ml milk", "1 fl oz milk"},
		{en, en.Parse("10 g yeast"), 0.5, "5 g yeast", "5 g yeast"},
		{en, en.Parse("10 g yeast"), 2, "20 g yeast", "¾ oz yeast"},
		{pl, pl.Parse("225 g masła (8 uncji)"), 2, "450 g masła (16 uncji)", "1 funt masła"},
		{pl, pl.Parse("2 jajka"), 3, "jajka: 6", "jajka: 6"},
	} {
		if got := c.lang.shown(c.parts, c.factor, false); got != c.metric {
			t.Errorf("%q × %g in metric: %q, want %q", c.lang.String(c.parts), c.factor, got, c.metric)
		}
		if got := c.lang.shown(c.parts, c.factor, true); got != c.imperial {
			t.Errorf("%q × %g in imperial: %q, want %q", c.lang.String(c.parts), c.factor, got, c.imperial)
		}
	}
}

// TestMetricAsBefore: without a szklanka, a line in metric reads as it is
// stored, and scaled as version 1.3.0 did it.
func TestMetricAsBefore(t *testing.T) {
	seen := 0
	for code, table := range map[string]string{"pl": polish, "en": english} {
		l := language(t, code)
		for row := range strings.Lines(strings.TrimSpace(table)) {
			c := strings.Split(strings.TrimSuffix(row, "\n"), "|")
			p, want := l.Parse(c[0]), c[len(c)-1]
			if want == "=" {
				want = c[0]
			}
			if p.Unit == "cup_250" {
				continue
			}
			seen++
			if got := l.shown(p, 1, false); got != want {
				t.Errorf("%q reads %q, want %q", c[0], got, want)
			}
			for _, factor := range []float64{0.25, 0.5, 4.0 / 3, 2, 3} {
				if got, want := l.shown(p, factor, false), plain(l.String(l.Scale(p, factor, nil))); got != want {
					t.Errorf("%q × %g reads %q, want %q", c[0], factor, got, want)
				}
			}
		}
	}
	if seen < 60 {
		t.Errorf("only %d lines", seen)
	}
}

func TestImperialAmounts(t *testing.T) {
	en, pl := language(t, "en"), language(t, "pl")
	for unit, table := range map[string]map[float64][2]string{
		"g": {7: {"7 g", "7 g"}, 25: {"25 g", "25 g"}, 100: {"3½ oz", "3½ uncji"}, 225: {"8 oz", "8 uncji"}, 240: {"8½ oz", "8½ uncji"}, 300: {"10½ oz", "10½ uncji"}, 450: {"1 lb", "1 funt"},
			500: {"18 oz", "18 uncji"}, 700: {"25 oz", "25 uncji"}, 1000: {"2¼ lb", "2¼ funta"}, 1500: {"3¼ lb", "3¼ funta"}, 30: {"1 oz", "1 uncja"}, 60: {"2 oz", "2 uncje"}, 2270: {"5 lb", "5 funtów"}, 1361: {"3 lb", "3 funty"}, 1420: {"3¼ lb", "3¼ funta"}, 1300: {"46 oz", "46 uncji"}, 0.3: {"0.3 g", "0,3 g"}},
		"ml": {10: {"2 tsp", "2 łyżeczki"}, 15: {"1 tbsp", "1 łyżka"}, 60: {"2 fl oz", "2 uncje płynu"}, 100: {"3¼ fl oz", "3¼ uncji płynu"}, 250: {"8½ fl oz", "8½ uncji płynu"}, 500: {"17 fl oz", "17 uncji płynu"},
			1000: {"33 fl oz", "33 uncje płynu"}, 5: {"1 tsp", "1 łyżeczka"}, 20: {"4 tsp", "4 łyżeczki"}, 1: {"1 ml", "1 ml"}, 30: {"1 fl oz", "1 uncja płynu"}, 2.5: {"½ tsp", "½ łyżeczki"}, 22.5: {"1½ tbsp", "1½ łyżki"}},
	} {
		for n, want := range table {
			for i, l := range []*Language{en, pl} {
				if got := plain(l.Amount(l.Show(Parts{Amount: &n, Unit: unit, Name: "x"}, View{Factor: 1, Imperial: true}))); got != want[i] {
					t.Errorf("%g %s: %q, want %q", n, unit, got, want[i])
				}
			}
		}
	}
}

// TestImperialIsRight goes through all amounts. Rounding is never far off.
func TestImperialIsRight(t *testing.T) {
	l := language(t, "en")
	check := func(n float64, unit string, most float64) {
		t.Helper()
		got := l.Show(Parts{Amount: &n, Unit: unit, Name: "x"}, View{Factor: 1, Imperial: true})
		is := *got.Amount * Size(got.Unit)
		if want := n * Size(unit); is <= 0 || math.Abs(is-want) > most*want || Weight(got.Unit) != Weight(unit) {
			t.Fatalf("%g %s is %g %s", n, unit, *got.Amount, got.Unit)
		}
		if n*Size(unit) >= 60 && Metric(got.Unit) {
			t.Fatalf("%g %s stays metric", n, unit)
		}
	}
	for n := 57.0; n <= 5000; n += 0.25 {
		check(n, "g", 0.06)
		check(n/1000, "kg", 0.06)
		check(n/10, "dag", 0.06)
	}
	for n := 60.0; n <= 4000; n += 0.25 {
		check(n, "ml", 0.06)
		check(n/1000, "l", 0.06)
	}
	for n := 0.1; n < 60; n += 0.05 {
		check(n, "g", 0.1+1e-9)
		check(n, "ml", 0.12+1e-9)
	}
}

// TestThereAndBack: amounts in ounces and pounds come back from the rounded
// grams that are stored.
func TestThereAndBack(t *testing.T) {
	l := language(t, "en")
	back := func(n float64, unit string) {
		t.Helper()
		got := l.Show(l.Parse(fmt.Sprintf("%g %s beef", n, unit)), View{Factor: 1, Imperial: true})
		if got.Amount == nil || math.Abs(*got.Amount*sixteenths(got.Unit)-n*sixteenths(unit)) > 1e-9 {
			t.Errorf("%g %s became %s", n, unit, l.String(got))
		}
	}
	for n := 0.5; n <= 16; n += 0.5 {
		back(n, "oz")
	}
	for n := 1.0; n <= 38; n++ {
		back(n, "oz")
	}
	for n := 0.25; n <= 10; n += 0.25 {
		back(n, "lb")
	}
	for n := 1.0; n <= 34; n++ {
		if got := l.Show(l.Parse(fmt.Sprintf("%g fl oz milk", n)), View{Factor: 1, Imperial: true}); got.Unit != "fl_oz" || *got.Amount != n {
			t.Errorf("%g fl oz became %s", n, l.String(got))
		}
	}
}

// sixteenths is how many ounces a unit has.
func sixteenths(unit string) float64 {
	if unit == "lb" {
		return 16
	}
	return 1
}

// TestToBuy: no cups in brackets, and lines of one thing add up in both systems.
func TestToBuy(t *testing.T) {
	pl, en := language(t, "pl"), language(t, "en")
	kale := Parts{Amount: num(0.25), Unit: "cup_250", Name: "jarmuż", NameAfterAmount: "jarmużu"}
	flour := func(n float64, unit, remark string) Parts {
		return Parts{Amount: &n, Unit: unit, Name: "mąka", NameAfterAmount: "mąki", Remark: remark}
	}
	for _, c := range []struct {
		lang             *Language
		lines            []Parts
		metric, imperial string
	}{
		{pl, []Parts{flour(300, "g", ""), flour(2, "cup_250", "")}, "600 g mąki", "21 uncji mąki"},
		{pl, []Parts{flour(240, "g", "2 szklanki amerykańskie"), flour(60, "g", "")}, "300 g mąki", "10½ uncji mąki"},
		{pl, []Parts{flour(240, "g", "przesiana, 2 szklanki amerykańskie")}, "240 g mąki", "8½ uncji mąki"},
		// Rounded once, and not for each line.
		{pl, []Parts{flour(20, "g", ""), flour(20, "g", ""), flour(20, "g", "")}, "60 g mąki", "2 uncje mąki"},
		// Too little for ounces, so the sum is rounded: 11.1 g.
		{pl, []Parts{kale, kale}, "12 g jarmużu", "11 g jarmużu"},
		{en, []Parts{en.Parse("2 cups flour"), en.Parse("300 g flour")}, "540 g flour", "19 oz flour"},
		{en, []Parts{en.Parse("300 g ground beef"), en.Parse("Ground beef 200 g")}, "500 g ground beef", "18 oz ground beef"},
		{en, []Parts{en.Parse("2 tbsp butter"), en.Parse("1 tbsp butter")}, "3 tbsp butter", "3 tbsp butter"},
		{en, []Parts{en.Parse("1 can tomatoes (14 oz)")}, "1 can tomatoes", "1 can tomatoes"},
		{en, []Parts{en.Parse("300 g flour"), {Amount: num(2), Unit: "cup_250", NameAfterAmount: "of flour"}}, "600 g flour", "21 oz flour"}, // as 1.3.0 stored it
		// Not the same, or not sure.
		{en, []Parts{en.Parse("300 g flour"), en.Parse("300 g rye flour")}, "300 g flour + 300 g rye flour", "10½ oz flour + 10½ oz rye flour"},
		{en, []Parts{en.Parse("2 eggs"), en.Parse("2 eggs")}, "2 eggs + 2 eggs", "2 eggs + 2 eggs"},
		{pl, []Parts{pl.Parse("300 g mąki"), pl.Parse("300 g mąki żytniej")}, "300 g mąki + 300 g mąki żytniej", "10½ uncji mąki + 10½ uncji mąki żytniej"},
		{pl, []Parts{pl.Parse("1 kg i pół mięsa"), pl.Parse("1 kg i pół mięsa")}, "1 kg i pół mięsa + 1 kg i pół mięsa", "2¼ funta i pół mięsa + 2¼ funta i pół mięsa"},
		{pl, []Parts{pl.Parse("2 łyżki masła"), pl.Parse("100 g masła")}, "2 łyżki masła + 100 g masła", "2 łyżki masła + 3½ uncji masła"},
		{pl, []Parts{pl.Parse("200 ml soku"), pl.Parse("200 g soku")}, "200 ml soku + 200 g soku", "6½ uncji płynu soku + 7 uncji soku"},
		// No brackets at all, so these are one thing.
		{pl, []Parts{pl.Parse("200 g masła (miękkie)"), pl.Parse("200 g masła (zimne, czyli prosto z lodówki)")}, "400 g masła", "14 uncji masła"},
		{pl, []Parts{{Amount: num(200), Unit: "g", Name: "masło", NameAfterAmount: "masła", Remark: "miękkie"}, pl.Parse("200 g masła (zimne)"), {Amount: num(2), Unit: "cup_250", Name: "masło", NameAfterAmount: "masła", Remark: "opcjonalnie"}}, "880 g masła", "31 uncji masła"},
		{pl, []Parts{pl.Parse("1 puszka pomidorów (400 g)"), pl.Parse("2 puszki pomidorów (krojone)")}, "3 puszki pomidorów", "3 puszki pomidorów"},
		{pl, []Parts{pl.Parse("1 kg mąki"), pl.Parse("20 dag mąki (typ 450)"), pl.Parse("50 g mąki")}, "1050 g mąki + 20 dag mąki typ 450", "37 uncji mąki + 7 uncji mąki typ 450"},
		{pl, []Parts{pl.Parse("0,5 l mleka"), pl.Parse("1 szklanka mleka")}, "750 ml mleka", "25 uncji płynu mleka"},
		// Several brackets, and those of a line that isn't understood, are in the name.
		{pl, []Parts{pl.Parse("200 g masła (miękkie) (do ciasta)"), pl.Parse("mąka (typ 450) (przesiana), sucha"), pl.Parse("ok. 300 g mąki (przesianej)"), {Name: "(opcjonalnie)"}, {Name: "ser (żółty (twardy))"}}, "200 g masła + mąka, sucha typ 450 + ok. 300 g mąki + opcjonalnie + ser żółty", "7 uncji masła + mąka, sucha typ 450 + ok. 300 g mąki + opcjonalnie + ser żółty"},
	} {
		for imperial, want := range map[bool]string{false: c.metric, true: c.imperial} {
			view := View{Factor: 1, Imperial: imperial}
			var list []Purchase
		next:
			for _, line := range c.lines {
				p := c.lang.ToBuy(line, view)
				for i := range list {
					if sum, ok := list[i].Add(p); ok {
						list[i] = sum
						continue next
					}
				}
				list = append(list, p)
			}
			var got []string
			for _, p := range list {
				got = append(got, plain(c.lang.String(p.Shown())))
			}
			if strings.Join(got, " + ") != want {
				t.Errorf("imperial %v: %q, want %q", imperial, got, want)
			}
		}
	}
}

// TestBasicForm: in English, what follows a unit names the thing to buy.
func TestBasicForm(t *testing.T) {
	for code, table := range map[string]map[string][2]string{
		"en": {
			"300 g ground beef": {"ground beef", "300 g"}, "2 cloves garlic": {"garlic", "2 cloves"}, "2 cups flour": {"flour", "240 g"}, "some oil": {"oil", "some"}, "1 lb chicken thighs": {"chicken thighs", "450 g"},
			"300 g 00 flour": {"00 flour", "300 g"}, "200 ml 2% milk": {"2% milk", "200 ml"}, "sugar 200 g": {"sugar", "200 g"},
			// More than a name, or perhaps a plural.
			"2 tbsp plus 1 tsp sugar": {"2 tbsp plus 1 tsp sugar", ""}, "1 tsp each cumin and coriander": {"1 tsp each cumin and coriander", ""}, "3 eggs": {"3 eggs", ""}, "salt to taste": {"salt", "to taste"},
		},
		"pl": {"300 g mąki": {"300 g mąki", ""}, "2 szklanki mąki": {"300 g mąki", ""}, "mąka 2 szklanki": {"mąka", "300 g"}},
	} {
		l := language(t, code)
		for line, want := range table {
			name, quantity := l.Shopping(l.ToBuy(l.Parse(line), View{Factor: 1}).Shown())
			if name != want[0] || quantity != want[1] {
				t.Errorf("%q: %q, %q; want %q", line, name, quantity, want)
			}
		}
	}
}

func TestNamesMetric(t *testing.T) {
	pl := language(t, "pl")
	for text, want := range map[string]bool{
		"Wymieszaj 100 g mąki.": true, "Dodaj 200ml mleka": true, "Wlej pół litra wody": true, "Dodaj (ok. 1,5 kg) mięsa": true, "50-100 g cukru": true, "½ l bulionu": true,
		"Piecz 20 minut w 180°C.": false, "Pokrój w kostkę 2 cm.": false, "Dodaj 2 łyżki masła i 2 szklanki mąki.": false, "Foremka 24 cm": false, "Wymieszaj.": false, "Dodaj g": false, "": false,
	} {
		if got := pl.NamesMetric(text); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
}

func FuzzShow(f *testing.F) {
	for _, line := range []string{"2 szklanki mąki (ok. 250 g, 8 uncji)", "1–2 kg ziemniaków", "0 szklanek x", "7 g x (1/2 szklanki)", "½ cup of sugar"} {
		f.Add(line, 1.5)
	}
	l := language(f, "pl")
	f.Fuzz(func(t *testing.T, line string, factor float64) {
		if !(factor > 0.01) || factor > 99 {
			return
		}
		p := l.Parse(line)
		before := l.String(p)
		for _, imperial := range []bool{false, true} {
			v := View{Factor: factor, Imperial: imperial}
			shown, bought := l.Show(p, v), l.ToBuy(p, v).Shown()
			if shown.Amount != nil && p.Amount != nil && *p.Amount > 0 && !(*shown.Amount > 0) || shown.Unit == "cup_250" && *p.Amount > 0 {
				t.Errorf("%q × %g: %q", line, factor, l.String(shown))
			}
			if a, b := l.Amount(shown), l.Amount(bought); a != b {
				t.Errorf("%q × %g: %q on the page, %q on the list", line, factor, a, b)
			}
		}
		if l.String(p) != before {
			t.Errorf("%q: the stored line changed", line)
		}
	})
}

// TestShowInAFolder: a made-up language needs only its words.
func TestShowInAFolder(t *testing.T) {
	packs, err := lang.Load(os.DirFS("../lang/testdata"))
	if err != nil || len(packs) == 0 {
		t.Fatal(packs, err)
	}
	for code, words := range packs {
		l := New(words, RealCups)
		p := l.Parse("2 tasoj faruno")
		if got := l.shown(p, 1.5, false) + ", " + l.shown(p, 1, true); got != "450 gro faruno (3 tasoj), 10½ uncoj faruno (2 tasoj)" {
			t.Errorf("%s: %q", code, got)
		}
	}
}

// TestHolds: what counts for calories.
func TestHolds(t *testing.T) {
	l := language(t, "pl")
	for line, want := range map[string]float64{
		"2 szklanki mąki": 300, "2-3 szklanki mąki": 375, "2-3 szklanki mąki (300–500 g)": 400, "2 szklanki mąki (250 g)": 250, "2 szklanki mąki (0,25 kg)": 250,
		"2 szklanki mleka": 0, "1 szklanka mieszanki babci": 0, "2 łyżki mąki": 0, "300 g mąki": 0, "3 jajka": 0, "sól do smaku": 0,
	} {
		if got := l.Holds(l.Parse(line)); math.Abs(got-want) > 0.01 {
			t.Errorf("%q: %g g, want %g", line, got, want)
		}
	}
}

// TestUnbroken: in brackets too, a number stays with its unit. What is stored and
// what other apps get has ordinary spaces.
func TestUnbroken(t *testing.T) {
	l := language(t, "pl")
	for line, want := range map[string]string{
		"2 szklanki mąki": "2\u00a0szklanki", "240 g mąki (przesiana, ok. 2 szklanki amerykańskie)": "przesiana, ok. 2\u00a0szklanki amerykańskie", "1 puszka fasoli (400 g)": "400\u00a0g", "200 g sera (w kostkę 2 cm)": "w kostkę 2 cm",
	} {
		p := l.Parse(line)
		before := p.Remark
		if got := l.Show(p, View{Factor: 1}).Remark; got != want {
			t.Errorf("%q: %q, want %q", line, got, want)
		}
		_, quantity := l.Shopping(l.ToBuy(p, View{Factor: 1}).Shown())
		if p.Remark != before || strings.Contains(p.Remark+quantity, "\u00a0") {
			t.Errorf("%q: stored %q, bought %q", line, p.Remark, quantity)
		}
	}
}
