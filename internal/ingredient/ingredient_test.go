package ingredient

import (
	"cmp"
	"fmt"
	"math"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/TZdybel/dogear/internal/lang"
)

// RealCups are the weights of cups from package nutrition: see weights_test.go.
var RealCups CupWeight

func language(t testing.TB, code string) *Language {
	t.Helper()
	pack := lang.Get(code)
	if pack == nil {
		t.Fatalf("no language %q", code)
	}
	return New(pack, RealCups)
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
1 1/2 cups milk|360|ml||milk|1½ cups|360 ml milk (1½ cups)
1/2 cup sugar|100|g||sugar|½ cup|100 g sugar (½ cup)
¼ to ½ cup sugar|50-100|g||sugar|¼–½ cup|50–100 g sugar (¼–½ cup)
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

// packs are the languages of Dogear and the made-up one of the tests, each
// with its folder.
func packs(t *testing.T) map[string]*lang.Pack {
	t.Helper()
	made, err := lang.Load(os.DirFS("../lang/testdata"))
	if err != nil || len(made) == 0 {
		t.Fatalf("%d made-up languages, %v", len(made), err)
	}
	all := map[string]*lang.Pack{}
	for code, pack := range made {
		all["../lang/testdata/"+code] = pack
	}
	for _, code := range lang.Codes() {
		all["../lang/"+code] = lang.Get(code)
	}
	return all
}

// TestUnits: every language names every unit, in all the forms it needs, and
// no two units share a word, except the two cups.
func TestUnits(t *testing.T) {
	for folder, pack := range packs(t) {
		l, names := New(pack, RealCups), map[string]string{}
		complete := func(code string, u lang.Forms) {
			for _, e := range l.Examples() {
				form := map[string]string{"one": u.One, "few": u.Few, "many": u.Many, "other": u.Other}[e.Category]
				if form == "" && (u.Other == "" || u.One+u.Few+u.Many != "") {
					t.Errorf("%s: %s has no form for %g", folder, code, e.Number)
				}
			}
		}
		for key, fill := range pack.Fills {
			complete(key, fill)
		}
		for _, code := range slices.Concat(units, converted) {
			u := pack.Units[code]
			complete(code, u.Forms)
			for _, word := range append(formsOf(u.Forms), u.Also...) {
				if other := names[word]; other != "" && other != code && (!Cup(other) || !Cup(code)) {
					t.Errorf("%s: %q means %s and %s", folder, word, other, code)
				}
				names[word] = code
			}
		}
		for code := range pack.Units {
			if !Known(code) && !slices.Contains(converted, code) {
				t.Errorf("%s: there is no unit %q", folder, code)
			}
		}
	}
}

// TestLines runs the lines.txt of every language. The file explains itself.
func TestLines(t *testing.T) {
	for folder, pack := range packs(t) {
		table, err := os.ReadFile(folder + "/lines.txt")
		if err != nil {
			t.Error(err)
			continue
		}
		l, count := New(pack, RealCups), 0
		for row := range strings.Lines(string(table)) {
			if row = strings.TrimSpace(row); row == "" || row[0] == '#' {
				continue
			}
			count++
			want := strings.Split(row, "|")
			for i := range want {
				want[i] = strings.TrimSpace(want[i])
			}
			p := l.Parse(want[0])
			amount := cmp.Or(amountText(p), "none")
			got := []string{want[0], amount, p.Unit, p.Name + p.NameAfterAmount, p.Remark, plain(l.String(p)), plain(l.String(l.Scale(p, 2, nil)))}
			for i := 5; i < len(want); i++ {
				if want[i] == "=" {
					want[i] = want[0]
				}
			}
			if !slices.Equal(got, want) {
				t.Errorf("%s:\n got %s\nwant %s", folder, strings.Join(got, " | "), strings.Join(want, " | "))
			}
			again := l.Parse(l.String(p))
			if amountText(again) != amountText(p) || again.Unit != p.Unit || again.Name != p.Name || again.NameAfterAmount != p.NameAfterAmount || again.Remark != p.Remark {
				t.Errorf("%s: shown as %q, which reads back as %+v", folder, l.String(p), again)
			}
		}
		if count < 10 {
			t.Errorf("%s: only %d lines are tested", folder, count)
		}
	}
}

// TestNoFractionWords: a language can have no words for fractions, or no joining
// words. "-" says so in both lists.
func TestNoFractionWords(t *testing.T) {
	const folder = "../lang/en"
	words, err := os.ReadFile(folder + "/words.toml")
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string][2]string{
		"nothing": {"1.5 tbsp", "1.5 tbsp"}, "fraction_words": {"1.5 tbsp", "1 "}, "fraction_joiners": {"1 ", "1 "},
	} {
		text := regexp.MustCompile(`(?m)^`+key+` = .*$`).ReplaceAllString(string(words), key+` = "-"`)
		if key != "nothing" && text == string(words) {
			t.Fatalf("%s is not in the file", key)
		}
		files := fstest.MapFS{"en/words.toml": {Data: []byte(text)}}
		for _, name := range []string{"rules.toml", "cups.txt", "foods.txt"} {
			data, err := os.ReadFile(folder + "/" + name)
			if err != nil {
				t.Fatal(err)
			}
			files["en/"+name] = &fstest.MapFile{Data: data}
		}
		all, err := lang.Load(files)
		if err != nil {
			t.Errorf("without %s: %v", key, err)
			continue
		}
		l := New(all["en"], RealCups)
		for i, line := range []string{"1 and 1/2 tbsp butter", "one and a half tbsp butter"} {
			if p := l.Parse(line); amountText(p)+" "+p.Unit != want[i] {
				t.Errorf("without %s: %q is %s %s, want %s", key, line, amountText(p), p.Unit, want[i])
			}
		}
	}
}

// TestTwoAmounts: a line with two amounts, one of them in a US unit, is
// understood completely or stays as it is typed, whatever stands between them.
func TestTwoAmounts(t *testing.T) {
	for code, c := range map[string]struct {
		units []string
		name  string
		and   []string
	}{
		"en": {[]string{"lb", "ounces", "fl. oz.", "cups", "g", "tbsp"}, "beef", []string{" and ", " plus ", " or "}},
		"pl": {[]string{"funt", "uncje", "uncje płynu", "szklanka amerykańska", "g", "szklanki"}, "mąki", []string{" i ", " plus ", " lub "}},
	} {
		l := language(t, code)
		var words []string
		for word, unit := range l.units {
			if Measured(unit) {
				words = append(words, regexp.QuoteMeta(word))
			}
		}
		slices.SortFunc(words, func(a, b string) int { return len(b) - len(a) })
		amount := `[\d½][\s\-]*(?:` + strings.ReplaceAll(strings.Join(words, "|"), " ", `\.? `) + `)`
		half := regexp.MustCompile(`(?i)^[^\pL\d½]*[\d,./-]*` + amount + `(?:\PL|$)|` + amount + `[^\pL\d]*$`)
		separators := append([]string{" ", "/", " / ", ",", ", ", "; ", ";", ": ", "+", " + ", "-", " - ", "–", " – ", " & ", "|", " = ", "\\", ". "}, c.and...)
		lines, sums := 0, 0
		for _, first := range c.units {
			for _, second := range c.units {
				a, b := l.units[unitKey(first)], l.units[unitKey(second)]
				if !slices.Contains(converted, a) && !slices.Contains(converted, b) {
					continue
				}
				for _, separator := range separators {
					for _, glue := range []string{" ", "", "-"} {
						for _, n := range []string{"4", "4-6"} {
							amounts := "1" + glue + first + separator + n + glue + second
							for _, line := range []string{
								amounts + " " + c.name, amounts + ", " + c.name, amounts + "/" + c.name, amounts + "/9 g " + c.name,
								c.name + " " + amounts, c.name + ": " + amounts,
							} {
								lines++
								p := l.Parse(line)
								name := p.Name + p.NameAfterAmount
								if name == line && p.Amount == nil {
									continue
								}
								if a == "lb" && b == "oz" && !half.MatchString(name) && p.Unit == "g" && math.Abs(*p.Amount-453.6) > 5 {
									sums++
									continue
								}
								t.Errorf("%s: %q is %s %s of %q", code, line, amountText(p), p.Unit, name)
							}
						}
					}
				}
			}
		}
		if lines < 20_000 || sums < 20 {
			t.Errorf("%s: only %d lines and %d sums", code, lines, sums)
		}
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
	for row := range strings.Lines(polish + english) {
		f.Add(strings.Split(row, "|")[0])
	}
	for _, line := range []string{"jedna 400 g puszka fasoli", "one or two 14-ounce cans of beans", "1 cup (240 ml) milk (warm)", "2 cups (250 g) flour", "about 3 lb beef (1,500 g)", "2 fl. oz. cream"} {
		f.Add(line)
	}
	languages := []*Language{New(lang.Get("pl"), RealCups), New(lang.Get("en"), RealCups)}
	f.Fuzz(func(t *testing.T, line string) {
		for _, l := range languages {
			p := l.Parse(line)
			if strings.TrimSpace(line) != "" && p.Name == "" && p.NameAfterAmount == "" {
				t.Errorf("%q lost its name: %+v", line, p)
			}
			if p.AmountMax != nil && (p.Amount == nil || *p.AmountMax <= *p.Amount) {
				t.Errorf("%q: bad range", line)
			}
			if !Known(p.Unit) {
				t.Errorf("%q would be stored with the unit %s", line, p.Unit)
			}
			// A converted line must read back as what is stored.
			if again := l.Parse(l.String(p)); slices.Contains(converted, l.read(line).Unit) &&
				(l.String(again) != l.String(p) || again.Unit != p.Unit || again.Remark != p.Remark) {
				t.Errorf("%q is shown as %q, which reads back as %+v", line, l.String(p), again)
			}
		}
	})
}
