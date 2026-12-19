package ingredient

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/TZdybel/dogear/internal/i18n"
)

func language(t *testing.T, lang string) *Language {
	t.Helper()
	tr, err := i18n.New(lang)
	if err != nil {
		t.Fatal(err)
	}
	return New(tr)
}

// Each case: typed line | amount | unit | name | name after amount | remark | shown as.
var polish = `
2 łyżki masła|2|tbsp||masła||=
1 łyżka oliwy|1|tbsp||oliwy||=
5 łyżek cukru|5|tbsp||cukru||=
½ łyżki soli|0.5|tbsp||soli||=
1/2 łyżeczki kminku|0.5|tsp||kminku||½ łyżeczki kminku
1 1/2 szklanki mleka|1.5|cup_250||mleka||1½ szklanki mleka
1½ szklanki bulionu|1.5|cup_250||bulionu||=
1,5 kg ziemniaków|1.5|kg||ziemniaków||=
0,5 l mleka|0.5|l||mleka||=
500g mąki pszennej|500|g||mąki pszennej||500 g mąki pszennej
20 dag sera|20|dag||sera||=
25 deko sera żółtego|25|dag||sera żółtego||25 dag sera żółtego
1 000 g ziemniaków|1000|g||ziemniaków||1000 g ziemniaków
ziemniaki 1 500 g|1500|g|ziemniaki|||ziemniaki 1500 g
mąka tortowa typ 450 300 g|300|g|mąka tortowa typ 450|||=
mąka typ 00 500 g|500|g|mąka typ 00|||=
300 g mąki typ 450|300|g||mąki typ 450||=
200 ml śmietanki 30%|200|ml||śmietanki 30%||=
śmietanka 30% 200 ml|200|ml|śmietanka 30%|||=
1-2 ząbki czosnku|1-2|clove||czosnku||1–2 ząbki czosnku
2 – 3 łyżki wody|2-3|tbsp||wody||2–3 łyżki wody
1 lub 2 cebule|1-2|||cebule||1–2 cebule
1 albo 2 ząbki czosnku|1-2|clove||czosnku||1–2 ząbki czosnku
jedna lub dwie cebule|1-2|||cebule||1–2 cebule
½ lub 1 łyżeczka chili|0.5-1|tsp||chili||½–1 łyżeczka chili
marchewki: 2 lub 3|2-3||marchewki|||marchewki: 2–3
1 cebula lub 2 szalotki|1|||cebula lub 2 szalotki||=
sól lub pieprz|||sól lub pieprz|||=
2 do 3 łyżek wody|2-3|tbsp||wody||2–3 łyżki wody
½-1 łyżeczki chili|0.5-1|tsp||chili||½–1 łyżeczka chili
3 jajka|3|||jajka||=
1 cebula|1|||cebula||=
2 cebule (duże)|2|||cebule|duże|=
2 łyżki (30 g) masła|2|tbsp||masła|30 g|2 łyżki masła (30 g)
3 szt. marchewki|3|piece||marchewki||3 sztuki marchewki
2 szkl. mąki|2|cup_250||mąki||2 szklanki mąki
pół szklanki mleka (ciepłego)|0.5|cup_250||mleka|ciepłego|½ szklanki mleka (ciepłego)
półtorej szklanki cukru|1.5|cup_250||cukru||1½ szklanki cukru
Dwie łyżki miodu|2|tbsp||miodu||2 łyżki miodu
szczypta soli|1|pinch||soli||1 szczypta soli
szklanka mleka|1|cup_250||mleka||1 szklanka mleka
mąka pszenna 500 g|500|g|mąka pszenna|||=
masło - 200 g|200|g|masło|||masło 200 g
masło: 200 g|200|g|masło|||masło 200 g
jajka: 3|3||jajka|||=
jajka - 3 szt.|3|piece|jajka|||jajka 3 sztuki
sól do smaku||to_taste|sól|||=
sól i pieprz, do smaku||to_taste|sól i pieprz|||sól i pieprz do smaku
trochę oleju||some||oleju||=
ok. 200 g mąki|200|g||mąki|ok.|200 g mąki (ok.)
2 łyżki masła,|2|tbsp||masła||2 łyżki masła
2 plastry szynki|2|||plastry szynki||=
1 kostka masła|1|||kostka masła||=
2 kostki rosołowe|2|||kostki rosołowe||=
garnitura wedle uznania|||garnitura wedle uznania|||=
mąka tortowa typ 450|||mąka tortowa typ 450|||=
śmietana 30%|||śmietana 30%|||=
30% śmietanka|||30% śmietanka|||=
2 x 400 g pomidorów z puszki|||2 x 400 g pomidorów z puszki|||=
kilka listków bazylii|||kilka listków bazylii|||=
500 g|||500 g|||=
3|||3|||=
`

var english = `
2 tbsp butter|2|tbsp||butter||=
2 tablespoons butter|2|tbsp||butter||2 tbsp butter
1.5 kg potatoes|1.5|kg||potatoes||=
1 1/2 cups milk|1.5|cup_250||milk||1½ cups milk
2 to 3 cloves garlic|2-3|clove||garlic||2–3 cloves garlic
3 eggs|3|||eggs||=
1 or 2 onions|1-2|||onions||1–2 onions
plain flour 500 g|500|g|plain flour|||=
salt to taste||to_taste|salt|||=
some oil||some||oil||=
a few basil leaves|||a few basil leaves|||=
`

func amountText(p Parts) string {
	if p.Amount == nil {
		return ""
	}
	s := fmt.Sprintf("%g", *p.Amount)
	if p.AmountMax != nil {
		s += fmt.Sprintf("-%g", *p.AmountMax)
	}
	return s
}

func plain(s string) string { return strings.ReplaceAll(s, "\u00a0", " ") }

func TestParseAndShow(t *testing.T) {
	for lang, table := range map[string]string{"pl": polish, "en": english} {
		l := language(t, lang)
		for row := range strings.Lines(strings.TrimSpace(table)) {
			c := strings.Split(strings.TrimSuffix(row, "\n"), "|")
			p := l.Parse(c[0])
			got := []string{amountText(p), p.Unit, p.Name, p.NameAfterAmount, p.Remark, plain(l.String(p))}
			want := append([]string{}, c[1:]...)
			if want[5] == "=" {
				want[5] = c[0]
			}
			if strings.Join(got, "|") != strings.Join(want, "|") {
				t.Errorf("%s: %q\n got %s\nwant %s", lang, c[0], strings.Join(got, "|"), strings.Join(want, "|"))
			}
			if p.Original != c[0] {
				t.Errorf("%q: original wording became %q", c[0], p.Original)
			}
			// What is shown reads back as the same parts.
			again := l.Parse(l.String(p))
			if amountText(again) != amountText(p) || again.Unit != p.Unit || again.Name != p.Name ||
				again.NameAfterAmount != p.NameAfterAmount {
				t.Errorf("%q: shown as %q, which reads back as %+v", c[0], l.String(p), again)
			}
		}
	}
	if os.Getenv("DOGEAR_SHOW") != "" {
		t.Log(polish)
	}
}

// TestPolishWordForms covers how units and names change with the amount.
func TestPolishWordForms(t *testing.T) {
	l := language(t, "pl")
	for n, want := range map[float64]string{
		1: "1 łyżka", 2: "2 łyżki", 5: "5 łyżek", 0.5: "½ łyżki", 12: "12 łyżek", 22: "22 łyżki", 1.5: "1½ łyżki", 1.0 / 3: "⅓ łyżki",
	} {
		if got := plain(l.Format(Parts{Amount: &n, Unit: "tbsp", NameAfterAmount: "cukru"}).Amount); got != want {
			t.Errorf("%v: got %q, want %q", n, got, want)
		}
	}
}

func FuzzParse(f *testing.F) {
	for row := range strings.Lines(polish) {
		f.Add(strings.Split(row, "|")[0])
	}
	tr, err := i18n.New("pl")
	if err != nil {
		f.Fatal(err)
	}
	l := New(tr)
	f.Fuzz(func(t *testing.T, line string) {
		p := l.Parse(line)
		if strings.TrimSpace(line) != "" && p.Name == "" && p.NameAfterAmount == "" {
			t.Errorf("%q lost its name: %+v", line, p)
		}
		if p.AmountMax != nil && (p.Amount == nil || *p.AmountMax <= *p.Amount) {
			t.Errorf("%q: bad range", line)
		}
		_ = l.String(p)
	})
}
