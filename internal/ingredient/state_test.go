package ingredient

import (
	"strings"
	"testing"
)

// TestWithoutState: temperature and softness leave a name, unless they make
// another product. Each line: name | what stays, or "=" for all of it.
func TestWithoutState(t *testing.T) {
	for code, table := range map[string]string{
		"pl": `
miękkie masło|masło
miękkiego masła|masła
masło miękkie|masło
Bardzo miękkiego masła|masła
miękkiego niesolonego masła|niesolonego masła
zimnego masła|masła
zimne masło extra 82%|masło extra 82%
masło, zimne|masło
zimne, pokrojone masło|pokrojone masło
bardzo zimnej wody|wody
ciepłego mleka|mleka
lekko ciepłe mleko 2%|mleko 2%
letniej wody|wody
letnie mleko|mleko
dobrze schłodzona śmietanka 30%|śmietanka 30%
schłodzonej śmietanki 30%|śmietanki 30%
roztopionej czekolady gorzkiej|czekolady gorzkiej
rozpuszczonego masła|masła
masła w temperaturze pokojowej|masła
jajka o temperaturze pokojowej|jajka
bardzo dobrze schłodzonej śmietanki 30%|śmietanki 30%
całkowicie roztopionej czekolady|czekolady
naprawdę zimnego masła|masła
masło bardzo miękkie|masło
masło, bardzo zimne|masło
świeżo mielonego pieprzu|=
dobrze odsączonej ciecierzycy|=
lekko solonego masła|=
lekko solonego zimnego masła|lekko solonego masła
nie zimnego masła|=
nie bardzo zimnego masła|=
zimnej lub bardzo zimnej wody|=
bardzo zimne|=
pokrojonego i bardzo zimnego masła|=
lody|=
ciepłe lody|=
zimne nóżki|=
zimnych nóżek|=
zimna płyta|=
ser topiony|=
sera topionego|=
miękki ser kozi|=
miękkiego sera|=
miękka tortilla|=
jajko na miękko|=
letnia kapusta|=
cukinia letnia|=
zimne|=
zimne, schłodzone|=
zimnego i pokrojonego masła|=
roztopionego lub miękkiego masła|=
olej zimnotłoczony|=
`,
		"en": `
softened butter|butter
butter, softened|butter
butter, softened, cubed|butter, cubed
soft butter|butter
Soft unsalted butter|unsalted butter
soft cream cheese|cream cheese
cold butter|butter
very cold unsalted butter|unsalted butter
ice cold water|water
ice-cold water|water
lukewarm water|water
warm milk|milk
chilled heavy cream|heavy cream
melted dark chocolate|dark chocolate
butter at room temperature|butter
room-temperature eggs|eggs
eggs, room temperature|eggs
very well chilled heavy cream|heavy cream
completely melted butter|butter
slightly cold milk|milk
very soft butter|butter
butter, really very cold|butter
freshly ground pepper|=
lightly salted butter|=
lightly salted cold butter|lightly salted butter
well-chilled butter|butter
butter, not melted|=
not very cold butter|=
never warm milk|=
cold or very cold water|=
very cold cuts|=
cubed and very cold butter|=
cold cuts|=
Cold Brew|=
cold brew coffee|=
cold smoked salmon|=
cold-pressed olive oil|=
melted cheese|=
soft cheese|=
soft goat cheese|=
soft-boiled eggs|=
soft drink|=
soft tofu|=
soft flour tortillas|=
swarm|=
warming spices|=
lukewarm|=
melted and cooled butter|=
cold or lukewarm water|=
`,
	} {
		l := language(t, code)
		for row := range strings.Lines(strings.TrimSpace(table)) {
			name, want, _ := strings.Cut(strings.TrimSpace(row), "|")
			if want == "=" {
				want = name
			}
			if got := l.withoutState(name); got != want {
				t.Errorf("%s: %q became %q, want %q", code, name, got, want)
			}
		}
	}
}

// TestStatesAddUp: butter is butter on a list, whatever the lines call it. The page
// and what is stored keep the names.
func TestStatesAddUp(t *testing.T) {
	line := func(n float64, name, after, remark string) Parts {
		return Parts{Amount: &n, Unit: "g", Name: name, NameAfterAmount: after, Remark: remark}
	}
	for code, c := range map[string]struct {
		lines []Parts
		want  string
	}{
		"pl": {[]Parts{line(200, "masło", "masła", "miękkie"), line(30, "miękkie masło", "miękkiego masła", ""), line(50, "zimne masło", "zimnego masła", ""), line(20, "masło", "masła", "")}, "300 g masła"},
		"en": {[]Parts{line(200, "butter", "butter", "soft"), line(30, "softened butter", "softened butter", ""), line(50, "cold butter", "cold butter", ""), line(20, "butter", "butter", "")}, "300 g butter"},
	} {
		l := language(t, code)
		sum := l.ToBuy(c.lines[0], View{Factor: 1})
		for _, p := range c.lines[1:] {
			before := p.parts()
			var ok bool
			if sum, ok = sum.Add(l.ToBuy(p, View{Factor: 1})); !ok {
				t.Errorf("%q is not added", l.String(p))
			}
			if got := l.Show(p, View{Factor: 1}); got.parts() != before || p.parts() != before {
				t.Errorf("%s is shown as %s", before, got.parts())
			}
		}
		if got := plain(l.String(sum.Shown())); got != c.want {
			t.Errorf("%s: %q, want %q", code, got, c.want)
		}
	}
	// Typed by hand, and with a kind in brackets.
	pl := language(t, "pl")
	for line, want := range map[string]string{"30 g miękkiego masła": "30 g masła", "1-2 łyżki zimnego masła": "1–2 łyżki masła", "120 ml ciepłego mleka (3,2%)": "120 ml mleka 3,2%", "2 zimne jajka": "2 jajka"} {
		if got := plain(pl.String(pl.ToBuy(pl.Parse(line), View{Factor: 1}).Shown())); got != want {
			t.Errorf("%q: %q, want %q", line, got, want)
		}
	}
}
