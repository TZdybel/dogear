package ingredient

import (
	"strings"
	"testing"
)

// TestKinds: what names the kind of a food moves out of the brackets of a line and
// behind its name on a shopping list. Everything else in brackets goes.
func TestKinds(t *testing.T) {
	// As imports store them: unit | name | after an amount | remark | on the list | name there.
	for code, table := range map[string]string{
		"pl": `
g|śmietana|śmietany|18%|200 g śmietany 18%|śmietana 18%
g|śmietana|śmietany|min. 30%, schłodzona|200 g śmietany 30%|śmietana 30%
g|śmietana|śmietany|co najmniej 30 % tłuszczu|200 g śmietany 30% tłuszczu|śmietana 30% tłuszczu
g|mleko|mleka|3,2%|200 g mleka 3,2%|mleko 3,2%
g|mąka pszenna|mąki pszennej|typ 550|200 g mąki pszennej typ 550|mąka pszenna typ 550
g|mąka pszenna|mąki pszennej|typ 650 lub 550|200 g mąki pszennej typ 650 lub 550|mąka pszenna typ 650 lub 550
g|mąka pszenna|mąki pszennej|najlepiej typ 550, może być też 650|200 g mąki pszennej typ 550|mąka pszenna typ 550
g|wołowina mielona|wołowiny mielonej|5% tłuszczu|200 g wołowiny mielonej 5% tłuszczu|wołowina mielona 5% tłuszczu
g|czekolada|czekolady|gorzka|200 g czekolady gorzkiej|czekolada gorzka
g|czekolada|czekolady|gorzkiej, posiekanej|200 g czekolady gorzkiej|czekolada gorzka
g|czekolada|czekolady|gorzka lub mleczna|200 g czekolady gorzkiej lub mlecznej|czekolada gorzka lub mleczna
g|mięso|mięsa|wędzone|mięso wędzone 200 g|mięso wędzone
g|jogurt|jogurtu|bez cukru, zimny|200 g jogurtu bez cukru|jogurt bez cukru
|śmietana|śmietany|18%|200 śmietany 18%|śmietana 18%
|cebula|cebule|czerwone|200 cebule, czerwone|cebula, czerwone
g|łosoś|łososia|smoked|200 g łososia smoked|łosoś smoked
g|czekolada gorzka|czekolady gorzkiej|gorzka|200 g czekolady gorzkiej|czekolada gorzka
g|śmietana 30%|śmietany 30%|może być też 18%|200 g śmietany 30%|śmietana 30%
g|mąka typ 500|mąki typ 500|typ 550|200 g mąki typ 500|mąka typ 500
can|pomidory|pomidorów|400 g|200 puszek pomidorów|pomidory
g|bulion|bulionu|warzywny|200 g bulionu warzywnego|bulion warzywny
g|bulion|bulionu|lub warzywny|200 g bulionu|bulion
g|syrop|syropu|klonowy|200 g syropu klonowego|syrop klonowy
g|makaron|makaronu|świderki|200 g makaronu świderki|makaron świderki
g|ciecierzyca|ciecierzycy|z puszki|200 g ciecierzycy z puszki|ciecierzyca z puszki
can|ciecierzyca|ciecierzycy|z puszki|200 puszek ciecierzycy|ciecierzyca
g|drożdże|drożdży|suche|drożdże suche 200 g|drożdże suche
g|mięso mielone|mięsa mielonego|wołowe|mięso mielone wołowe 200 g|mięso mielone wołowe
g|mięso mielone|mięsa mielonego|wieprzowo-wołowe|mięso mielone wieprzowo-wołowe 200 g|mięso mielone wieprzowo-wołowe
g|mięso mielone|mięsa mielonego|z indyka|200 g mięsa mielonego z indyka|mięso mielone z indyka
g|cukier|cukru|puder|200 g cukru puder|cukier puder
g|cukier|cukru|trzcinowy|200 g cukru trzcinowego|cukier trzcinowy
g|wino|wina|białe wytrawne|wino białe wytrawne 200 g|wino białe wytrawne
g|orzechy|orzechów|włoskie|orzechy włoskie 200 g|orzechy włoskie
g|jogurt|jogurtu|grecki|200 g jogurtu greckiego|jogurt grecki
g|olej|oleju|rzepakowy|200 g oleju rzepakowego|olej rzepakowy
g|mleko|mleka|roślinne|mleko roślinne 200 g|mleko roślinne
g|śmietana|śmietany|kremówka|200 g śmietany kremówki|śmietana kremówka
g|tuńczyk|tuńczyka|w oleju|200 g tuńczyka w oleju|tuńczyk w oleju
g|tuńczyk|tuńczyka|w sosie własnym, odsączony|200 g tuńczyka w sosie własnym|tuńczyk w sosie własnym
g|mąka|mąki|żytnia|200 g mąki żytniej|mąka żytnia
g|ser|sera|gouda|200 g sera gouda|ser gouda
g|śmietanka|śmietanki|30 lub 36%|200 g śmietanki 30 lub 36%|śmietanka 30 lub 36%
g|śmietanka|śmietanki|30 albo 36 %|200 g śmietanki 30 albo 36%|śmietanka 30 albo 36%
g|śmietanka|śmietanki|30 or 36%|200 g śmietanki 30 or 36%|śmietanka 30 or 36%
g|śmietanka|śmietanki|min. 30 lub 36%|200 g śmietanki 30 lub 36%|śmietanka 30 lub 36%
g|śmietanka|śmietanki|30% lub 36%|200 g śmietanki 30% lub 36%|śmietanka 30% lub 36%
g|śmietanka|śmietanki|30/36%|200 g śmietanki 30/36%|śmietanka 30/36%
g|śmietanka 30 %|śmietanki 30 %|30%|200 g śmietanki 30%|śmietanka 30%
g|śmietanka|śmietanki|lub 30 %|200 g śmietanki|śmietanka
g|patelnia|patelni|na sucho|200 g patelni|patelnia
g|sól|soli|do smaku|200 g soli|sól
g|mąka|mąki|suche składniki|200 g mąki|mąka
g|mięso|mięsa|lub wieprzowe|200 g mięsa|mięso
g|mięso|mięsa|surowe|200 g mięsa|mięso
g|masło|masła|roztopione|200 g masła|masło
g|cebula|cebuli|posiekana|200 g cebuli|cebula
g|masło|masła|zimne|200 g masła|masło
g|masło|masła|miękkie|200 g masła|masło
g|śmietana|śmietany|lub 18%|200 g śmietany|śmietana
g|łosoś|łososia|nie wędzony|200 g łososia|łosoś
g|mąka|mąki|65% hydracji|200 g mąki|mąka
g|mąka|mąki|50% więcej do podsypania|200 g mąki|mąka
g|por|pora|białe części|200 g pora|por
g|mięso|mięsa|lub 50:50 z wieprzowiną|200 g mięsa|mięso
g|orzechy|orzechów|opcjonalnie|200 g orzechów|orzechy
`,
		"en": `
g|ground beef|ground beef|5% fat|200 g ground beef, 5% fat|ground beef, 5% fat
g|chocolate|chocolate|dark|200 g chocolate, dark|chocolate, dark
g|flour|flour|type 550|200 g flour, type 550|flour, type 550
g|butter|butter|unsalted, softened|200 g butter, unsalted|butter, unsalted
g|flour|flour|whole wheat|200 g flour, whole wheat|flour, whole wheat
g|cheese|cheese|wędzony|200 g cheese, wędzony|cheese, wędzony
g|ground meat|ground meat|beef|200 g ground meat, beef|ground meat, beef
g|sugar|sugar|powdered|200 g sugar, powdered|sugar, powdered
g|sugar|sugar|confectioners’|200 g sugar, confectioners’|sugar, confectioners’
g|milk|milk|almond|200 g milk, almond|milk, almond
g|wine|wine|dry white|200 g wine, dry white|wine, dry white
g|yogurt|yogurt|Greek|200 g yogurt, Greek|yogurt, Greek
g|yeast|yeast|active dry|200 g yeast, active dry|yeast, active dry
g|tuna|tuna|in oil, drained|200 g tuna, in oil|tuna, in oil
g|cream|cream|30 or 36%|200 g cream, 30 or 36%|cream, 30 or 36%
g|cream|cream|30 %|200 g cream, 30%|cream, 30%
g|broth|broth|chicken or vegetable|200 g broth, chicken or vegetable|broth, chicken or vegetable
g|broth|broth|or vegetable|200 g broth|broth
g|syrup|syrup|maple|200 g syrup, maple|syrup, maple
g|pasta|pasta|penne|200 g pasta, penne|pasta, penne
g|onion|onion|golden|200 g onion|onion
g|beans|beans|with pork|200 g beans|beans
g|meat|meat|or pork|200 g meat|meat
g|butter|butter|soft|200 g butter|butter
g|water|water|cold|200 g water|water
g|salmon|salmon|not smoked|200 g salmon|salmon
g|milk chocolate|milk chocolate|milk|200 g milk chocolate|milk chocolate
`,
	} {
		l := language(t, code)
		for row := range strings.Lines(strings.TrimSpace(table)) {
			c := strings.Split(strings.TrimSpace(row), "|")
			if strings.HasPrefix(row, "|") {
				c = strings.Split(strings.TrimSuffix(row, "\n"), "|")
			}
			p := Parts{Amount: num(200), Unit: c[0], Name: c[1], NameAfterAmount: c[2], Remark: c[3]}
			stored := p.parts()
			got := l.ToBuy(p, View{Factor: 1}).Shown()
			if name, _ := l.Shopping(got); plain(l.String(got)) != c[4] || name != c[5] {
				t.Errorf("%s (%s): %q, %q; want %q, %q", c[1], c[3], plain(l.String(got)), name, c[4], c[5])
			}
			if page := l.Show(p, View{Factor: 1}).Remark; plain(page) != c[3] || p.parts() != stored {
				t.Errorf("%s: the page has (%s), want (%s)", c[1], page, c[3])
			}
		}
	}
}

// TestKindsOfTypedLines: only the form after the unit is known, or no amount.
func TestKindsOfTypedLines(t *testing.T) {
	for code, table := range map[string]map[string]string{
		"pl": {
			"200 g czekolady (gorzka)": "200 g czekolady gorzkiej", "200 g czekolady (gorzkiej)": "200 g czekolady gorzkiej", "200 g mięsa (wędzone)": "200 g mięsa, wędzone", "śmietana (18%)": "śmietana 18%",
			"200 g masła (niesolonego) (miękkiego)": "200 g masła niesolonego", "ok. 300 g mąki (typ 550)": "ok. 300 g mąki typ 550", "2 cebule (czerwone)": "2 cebule, czerwone", "ser (żółty (twardy))": "ser żółty",
			"1 szklanka mleka (3,2%)": "250 ml mleka 3,2%",
		},
		"en": {"2 cups flour (type 550)": "240 g flour, type 550", "1 cup milk (2%)": "240 ml milk, 2%", "2 onions (red)": "2 onions, red"},
	} {
		l := language(t, code)
		for line, want := range table {
			if got := plain(l.String(l.ToBuy(l.Parse(line), View{Factor: 1}).Shown())); got != want {
				t.Errorf("%q: %q, want %q", line, got, want)
			}
		}
	}
}

// TestKindsStayApart: the kinds of a food are different things to buy, and it is one
// thing whether the kind was in brackets or in the name.
func TestKindsStayApart(t *testing.T) {
	l := language(t, "pl")
	line := func(name, after, remark string) Purchase {
		return l.ToBuy(Parts{Amount: num(100), Unit: "g", Name: name, NameAfterAmount: after, Remark: remark}, View{Factor: 1})
	}
	cream := line("śmietana", "śmietany", "18%")
	for want, others := range map[bool][]Purchase{
		true:  {line("śmietana 18%", "śmietany 18%", ""), line("śmietana", "śmietany", "zimna, 18%"), line("śmietana", "śmietany", "18 %"), line("śmietana 18 %", "śmietany 18 %", ""), line("", "śmietany (18%)", "")},
		false: {line("śmietana", "śmietany", "30%"), line("śmietana", "śmietany", "18 lub 30%"), line("śmietana 30%", "śmietany 30%", ""), line("śmietana", "śmietany", "")},
	} {
		for _, other := range others {
			if _, ok := cream.Add(other); ok != want {
				t.Errorf("%q and %q: %v", l.String(cream.Shown()), l.String(other.Shown()), ok)
			}
		}
	}
	// What most kitchens have starts unticked, whatever its brackets say.
	for name, want := range map[string]bool{"pieprz": true, "śmietana": false} {
		if got := line(name, name, "czarny").Staple(); got != want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// TestDifferentThings: these pairs were added up when their kinds were lost.
func TestDifferentThings(t *testing.T) {
	line := func(n float64, name, after, remark string) Parts {
		return Parts{Amount: &n, Unit: "g", Name: name, NameAfterAmount: after, Remark: remark}
	}
	for code, pairs := range map[string][][2]Parts{
		"pl": {
			{line(7, "drożdże", "drożdży", "suche"), line(25, "drożdże", "drożdży", "")},
			{line(500, "mięso mielone", "mięsa mielonego", "wołowe"), line(500, "mięso mielone", "mięsa mielonego", "wieprzowe")},
			{line(50, "cukier", "cukru", "puder"), line(50, "cukier", "cukru", "")},
		},
		"en": {
			{line(500, "ground meat", "ground meat", "beef"), line(500, "ground meat", "ground meat", "pork")},
			{line(50, "sugar", "sugar", "powdered"), line(50, "sugar", "sugar", "")},
		},
	} {
		l := language(t, code)
		for _, pair := range pairs {
			a, b := l.ToBuy(pair[0], View{Factor: 1}), l.ToBuy(pair[1], View{Factor: 1})
			if sum, ok := a.Add(b); ok {
				t.Errorf("%q and %q became %q", l.String(pair[0]), l.String(pair[1]), l.String(sum.Shown()))
			}
			if _, ok := a.Add(a); !ok {
				t.Errorf("%q twice is not added", l.String(pair[0]))
			}
		}
	}
}
