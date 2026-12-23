package ingredient

import (
	"slices"
	"strings"
	"testing"
)

// TestCountedBrackets: next to something counted, a measure is the amount of all
// and follows the servings, unless its own words say that it is the size of one. It
// keeps its unit in both systems. Each line: typed | ×½ | ×2 | ×3, where only the
// brackets count, and "=" stands for those of the line.
func TestCountedBrackets(t *testing.T) {
	for code, table := range map[string]string{
		"pl": `
1 opakowanie cukru wanilinowego (16 g)|8 g|32 g|48 g
1 opakowanie saszetka cukru wanilinowego (16 g)|8 g|32 g|48 g
6 żółtek średniej wielkości jajek (110 g)|55 g|220 g|330 g
6 białek średniej wielkości jajek (około 235 g)|około 120 g|około 470 g|około 705 g
3 opakowania saszetki budyniu śmietankowego lub waniliowego bez cukru (120 g proszku)|60 g proszku|240 g proszku|360 g proszku
3 opakowania budyniu śmietankowego lub waniliowego bez cukru (120 g proszku)|60 g proszku|240 g proszku|360 g proszku
2 piersi (300 g)|150 g|600 g|900 g
2 piersi z kurczaka (300–400 g)|150–200 g|600–800 g|900–1200 g
1 kurczak (ok. 1,5 kg)|ok. 0,75 kg|ok. 3 kg|ok. 4,5 kg
2 cebule (duże, 250 g)|duże, 125 g|duże, 500 g|duże, 750 g
3 cm imbiru (20 g)|10 g|40 g|60 g
4 ząbki czosnku (ok. 1 łyżka)|ok. ½ łyżki|ok. 2 łyżki|ok. 3 łyżki
2 cebule (1 szklanka)|½ szklanki|2 szklanki|3 szklanki
2 cytryny (80 ml)|40 ml|160 ml|240 ml
½ opakowania cukru wanilinowego (8 g)|4 g|16 g|24 g
1 puszka pomidorów (400 g)|200 g|800 g|1200 g
2 puszki pomidorów (800 g)|400 g|1600 g|2400 g
2 opakowania drożdży instant (14 g)|7 g|28 g|42 g
2 opakowania cukru (100 g, 4 uncje)|50 g, 2 uncje|200 g, 8 uncji|300 g, 12 uncji
2 cebule (150 g po obraniu)|75 g po obraniu|300 g po obraniu|450 g po obraniu
3 pomidory (110 g łącznie)|55 g łącznie|220 g łącznie|330 g łącznie
3 pomidory (około 110 g łącznie)|około 55 g łącznie|około 220 g łącznie|około 330 g łącznie
3 pomidory (razem ok. 400 g)|razem ok. 200 g|razem ok. 800 g|razem ok. 1200 g
2 puszki pomidorów (w sumie 400 g)|w sumie 200 g|w sumie 800 g|w sumie 1200 g
2 puszki pomidorów (400 g)|200 g|800 g|1200 g
2 puszki (400 g) pomidorów|200 g|800 g|1200 g
1-2 puszki pomidorów (400 g)|200 g|800 g|1200 g
2 puszki ciecierzycy (400 g)|200 g|800 g|1200 g
2 puszki tuńczyka (170 g)|85 g|340 g|510 g
2 puszki mleka kokosowego (400 ml)|200 ml|800 ml|1200 ml
½ opakowania masła (200 g)|100 g|400 g|600 g
2 cebule (100 g)|50 g|200 g|300 g
6 jajek (rozmiar M, 53–63 g)|rozmiar M, 27–32 g|rozmiar M, 105–125 g|rozmiar M, 160–190 g
2 puszki pomidorów (po 400 g)|=|=|=
1 puszka pomidorów (po 400 g)|=|=|=
2 opakowania budyniu (po ok. 40 g)|=|=|=
2 puszki pomidorów (każda 400 g)|=|=|=
2 puszki pomidorów (400 g każda)|=|=|=
2 steki (200 g/szt.)|=|=|=
2 porcje kaszy (1 szklanka każda)|=|=|=
2 porcje kaszy (po 2 1/2 dag)|=|=|=
1 puszka sosu pomidorowego (8-uncjowa)|4 uncje|16 uncji|24 uncje
2 puszki sosu pomidorowego (14,5-uncjowe)|7½ uncji|29 uncji|44 uncje
2 puszki pomidorów (400-gramowe, krojone)|200 g, krojone|800 g, krojone|1200 g, krojone
2 puszki pomidorów (400 gramowe)|200 g|800 g|1200 g
1 puszka pomidorów (ok. 400-gramowa)|ok. 200 g|ok. 800 g|ok. 1200 g
2 butelki soku (500-mililitrowe)|250 ml|1000 ml|1500 ml
1 butelka soku (1-litrowa)|0,5 l|2 l|3 l
2 steki (1-funtowe)|½ funta|2 funty|3 funty
1 kurczak (2-kilogramowy)|1 kg|4 kg|6 kg
2 puszki sosu (8-uncjowe puszki)|=|=|=
1 puszka sosu (8-uncjowa puszka)|=|=|=
1 puszka sosu (puszka 8-uncjowa)|=|=|=
2 papryki (2-kolorowe)|=|=|=
2 piwa (butelka 500 ml)|=|=|=
2 pomidory (puszka 300 g)|=|=|=
jedna 400 g puszka fasoli|200 g|800 g|1200 g
dwie 200 g puszki fasoli|100 g|400 g|600 g
2 (200 g) opakowania sera|100 g|400 g|600 g
2 pory (10 cm)|=|=|=
2 papryki (typ 550)|=|=|=
2 ciasta (180°C)|=|=|=
2 ciasta (30%)|=|=|=
2 ciasta (rozmiar L)|=|=|=
2 cebule (1 duża)|=|=|=
2 cebule (posiekane)|=|=|=
2 cebule (6 szklanek po posiekaniu)||
2 cebule (duże, 1 szklanka posiekana)|duże|duże|duże
2 kotlety (4 sztuki po 100 g)|||
2 steki (200 g x 2)|||
2 steki (waga 200 g)|||
2 bułki (100 g i 1 łyżka)|||
`,
		"en": `
6 egg yolks (110 g)|55 g|220 g|330 g
1 can tomatoes (14 oz)|7 oz|28 oz|42 oz
2 chicken breasts (1 lb)|½ lb|2 lb|3 lb
2 packages cream cheese (16 oz)|8 oz|32 oz|48 oz
3 packs pudding mix (120 g of powder)|60 g of powder|240 g of powder|360 g of powder
2 onions (about 300 g total)|about 150 g total|about 600 g total|about 900 g total
2 cans tomatoes (in total 400 g)|in total 200 g|in total 800 g|in total 1200 g
2 onions (1 cup)|½ cup|2 cups|3 cups
2 cloves garlic (2 tsp minced)|1 tsp minced|4 tsp minced|6 tsp minced
2 cans tomatoes (14 oz)|7 oz|28 oz|42 oz
2 cans black beans (15 oz)|7½ oz|30 oz|45 oz
2 cans tuna (5 oz)|2½ oz|10 oz|15 oz
2 packs yeast (.5 ounce)|¼ oz|1 oz|1½ oz
2 packs yeast (about .5 ounce)|about ¼ oz|about 1 oz|about 1½ oz
2 packets yeast (2¼ tsp each)|=|=|=
2 cans tomatoes (14-ounce cans)|=|=|=
4 salmon fillets (6-ounce fillets)|=|=|=
4 burgers (1/4-lb patties)|=|=|=
2 packs tofu (8-ounce blocks)|=|=|=
4 salmon fillets (6-ounce)|3 oz|12 oz|18 oz
2 packets yeast (2 1/4 tsp each)|=|=|=
2 fillets (3 1/2 oz each)|=|=|=
2 fillets (5 to 6 oz each)|=|=|=
2 cans tomatoes (can 14 oz)|=|=|=
2 cans tomatoes (14 oz each)|=|=|=
2 cans tomatoes, drained (each 14 oz)|=|=|=
2 packs jelly (packs of 80 g)|=|=|=
1 cola (2 l bottle)|=|=|=
1 (14 oz) can tomatoes|7 oz|28 oz|42 oz
1 14-ounce can tomatoes|7 oz|28 oz|42 oz
1 (8 ounce) package cream cheese|4 oz|16 oz|24 oz
2 14-ounce cans tomatoes|7 oz|28 oz|42 oz
2 (8 oz) packages cream cheese|4 oz|16 oz|24 oz
one or two 200 g cans of corn|100 g|400 g|600 g
2 leeks (10 cm)|=|=|=
2 onions (1 cup chopped)|||
`,
	} {
		l := language(t, code)
		for row := range strings.Lines(strings.TrimSpace(table)) {
			c := strings.Split(strings.TrimSuffix(row, "\n"), "|")
			p := l.Parse(c[0])
			if p.Amount == nil || p.Remark == "" {
				t.Errorf("%q: read as %s", c[0], p.parts())
				continue
			}
			stored := p.parts()
			for i, factor := range []float64{0.5, 2, 3} {
				want := ""
				if i+1 < len(c) {
					want = strings.ReplaceAll(c[i+1], "=", p.Remark)
				}
				for _, imperial := range []bool{false, true} {
					if got := plain(l.Show(p, View{Factor: factor, Imperial: imperial}).Remark); got != want {
						t.Errorf("%q × %g, imperial %v: (%s), want (%s)", c[0], factor, imperial, got, want)
					}
				}
			}
			for _, imperial := range []bool{false, true} {
				if got := plain(l.Show(p, View{Factor: 1, Imperial: imperial}).Remark); got != p.Remark {
					t.Errorf("%q not scaled, imperial %v: (%s), want (%s)", c[0], imperial, got, p.Remark)
				}
			}
			if p.parts() != stored {
				t.Errorf("%q: the stored line changed", c[0])
			}
		}
	}
}

// TestHiddenWording: the wording of the source is not on the line, so it doesn't
// matter: all of these look alike.
func TestHiddenWording(t *testing.T) {
	pl := language(t, "pl")
	for _, original := range []string{"", "2 (8 oz) packages cream cheese", "2 packages cream cheese, 8 ounces each", "2 x 8 oz cream cheese", "2 packages cream cheese (8 oz)"} {
		for remark, want := range map[string]string{"8 uncji": "16 uncji", "8 ounces": "16 ounces", "8 ounce": "16 ounces", "8-ounce": "16 ounces", ".25 ounce": "½ ounce", "po 8 uncji": "po 8 uncji"} {
			p := Parts{Amount: num(2), Unit: "pack", Name: "serek śmietankowy", NameAfterAmount: "serka śmietankowego", Remark: remark, Original: original}
			if got := pl.Scale(p, 2, nil).Remark; got != want {
				t.Errorf("(%s) from %q: (%s), want (%s)", remark, original, got, want)
			}
		}
	}
}

// TestForeignBrackets: a remark can have the words of the source. They scale, and
// nothing else reads them.
func TestForeignBrackets(t *testing.T) {
	for code, table := range map[string]string{
		"pl": `
225 g makaronu (8 ounces)|4 ounces|16 ounces|24 ounces
225 g makaronu (8 ounces, uncooked)|4 ounces, uncooked|16 ounces, uncooked|24 ounces, uncooked
225 g makaronu (8 ounces uncooked)|4 ounces uncooked|16 ounces uncooked|24 ounces uncooked
225 g makaronu (8 oz uncooked)|4 oz uncooked|16 oz uncooked|24 oz uncooked
28 g sera (1 ounce)|½ ounce|2 ounces|3 ounces
450 g wołowiny (1 lb)|½ funta|2 funty|3 funty
450 g wołowiny (1 pound)|½ pound|2 pounds|3 pounds
2 cebule (1 cup)|½ szklanki amerykańskiej|2 szklanki amerykańskie|3 szklanki amerykańskie
240 g mąki (2 cups, sifted)|1 szklanka amerykańska, sifted|4 szklanki amerykańskie, sifted|6 szklanek amerykańskich, sifted
30 g masła (2 tablespoons)|1 tbsp|4 tablespoons|6 tablespoons
30 g masła (about 2 heaping tablespoons)|about 1 heaping tbsp|about 4 heaping tablespoons|about 6 heaping tablespoons
2 marchewki (120 grams total)|60 grams total|240 grams total|360 grams total
2 marchewki (120 g each)|120 g each|120 g each|120 g each
30 g masła (2 large sticks)|2 large sticks|2 large sticks|2 large sticks
2 cebule (half a cup)|||
200 g sera (two 8-ounce packs)|||
`,
		"en": `
240 g flour (2 szklanki)|1 szklanka|4 szklanki|6 szklanek
240 g flour (2 czubate szklanki)|1 czubata szklanka|4 czubate szklanki|6 czubatych szklanek
200 g cheese (20 dag)|10 dag|40 dag|60 dag
200 g cheese (20 deko)|10 deko|40 deko|60 deko
2 onions (razem 300 g)|razem 150 g|razem 600 g|razem 900 g
2 onions (po 300 g)|po 300 g|po 300 g|po 300 g
300 g flour (2 szklanki, z górką)|1 szklanka, z górką|4 szklanki, z górką|6 szklanek, z górką
2 onions (pół szklanki)|¼ szklanki|1 szklanka|1½ szklanki
`,
	} {
		l := language(t, code)
		for row := range strings.Lines(strings.TrimSpace(table)) {
			c := strings.Split(strings.TrimSuffix(row, "\n"), "|")
			p := l.Parse(c[0])
			if got := plain(l.shown(p, 1, false)); got != c[0] {
				t.Errorf("%q not scaled: %q", c[0], got)
			}
			for i, factor := range []float64{0.5, 2, 3} {
				if got := plain(l.Show(p, View{Factor: factor}).Remark); got != c[i+1] {
					t.Errorf("%q × %g: (%s), want (%s)", c[0], factor, got, c[i+1])
				}
			}
		}
	}

	pl, en := language(t, "pl"), language(t, "en")
	if got := en.Scale(Parts{Amount: num(1), Unit: "can", Name: "tomato sauce", NameAfterAmount: "tomato sauce", Remark: "8-uncjowa"}, 2, nil).Remark; got != "16 uncji" {
		t.Errorf("a Polish size in an English recipe: (%s)", got)
	}
	for remark, l := range map[string]*Language{"8-uncjowa": pl, "400 gramowe": pl, "8 ounces": pl, "2 tablespoons": pl, "20 dkg": en, "2 szklanki": en} {
		if parts := l.Remark(remark); len(parts) != 1 || parts[0].Measure != nil {
			t.Errorf("%q is a measure outside of scaling", remark)
		}
	}
	for line, want := range map[string]string{"8 ounces sera": "8|-|||ounces sera|", "2 tablespoons masła": "2|-|||tablespoons masła|", "8 ounces": "8|-|||ounces|", "8-uncjowa puszka sosu": "8|-|||-uncjowa puszka sosu|"} {
		if got := pl.Parse(line).parts(); got != want {
			t.Errorf("%q is read as %s, want %s", line, got, want)
		}
	}
}

// TestAnotherMeaning: a word that this language knows keeps its meaning, and one
// that two others read differently says nothing.
func TestAnotherMeaning(t *testing.T) {
	was := everyone
	t.Cleanup(func() { everyone = was })
	odd := func(code string, units map[string]string) *Language {
		l := language(t, "en")
		pack := *l.pack
		pack.Code, l.pack, l.units = code, &pack, units
		return l
	}
	everyone = func() []*Language {
		return []*Language{odd("xa", map[string]string{"słoik": "cup_us", "kop": "cup_us", "fum": "lb"}), odd("xb", map[string]string{"kop": "tbsp"})}
	}
	pl := language(t, "pl")
	for remark, want := range map[string]bool{"2 słoik": false, "2 kop": false, "2 fum": true, "2 g": true} {
		if _, ok := pl.scalable(remark); ok != want {
			t.Errorf("%q: %v, want %v", remark, ok, want)
		}
	}
}

// TestEditCounted: the form is never scaled, so a changed number leaves the
// brackets as the person typed them.
func TestEditCounted(t *testing.T) {
	pl := language(t, "pl")
	old := Parts{Amount: num(6), Name: "żółtko", NameAfterAmount: "żółtek", Remark: "110 g", Original: "6 żółtek"}
	for line, want := range map[string]string{
		"8 żółtek (110 g)": "8|-||żółtko|żółtek|110 g", "8 żółtek (150 g)": "8|-||żółtko|żółtek|150 g", "6 żółtek (120 g)": "6|-||żółtko|żółtek|120 g", "6 żółtek": "6|-||żółtko|żółtek|",
	} {
		p := pl.Edit(line, old)
		if p.parts() != want {
			t.Errorf("%q: stored %s, want %s", line, p.parts(), want)
		}
		if got := pl.shown(p, 1, false); got != line {
			t.Errorf("%q: shown as %q", line, got)
		}
	}
	if !slices.Contains(pl.Wordings(old), "6 żółtek (110 g)") {
		t.Errorf("the form shows %q", pl.Wordings(old))
	}
}
