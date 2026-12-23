package draft

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/TZdybel/dogear/internal/ai"
	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/lang"
	"github.com/TZdybel/dogear/internal/nutrition"
	"github.com/TZdybel/dogear/internal/store"
)

// TestCategoriesAgree: the AI knows all categories, but lunch only for some
// languages.
func TestCategoriesAgree(t *testing.T) {
	if got := ai.Categories(lang.Get("en")); !slices.Equal(got, store.Categories) {
		t.Errorf("the AI knows %v, the cookbook %v", got, store.Categories)
	}
}

// Each case: original|name|after amount|amount|unit|remark → line, source.
// The source text is the original unless a fourth part names another.
var cases = `
200 g mąki|mąka|mąki|200|g| → 200 g mąki|stated
Wołowina mielona - 1,5kg|wołowina|wołowiny|1.5|kg| → 1,5 kg wołowiny|stated
Cebule - 2 szt.|cebula|cebule|2|piece| → 2 cebule|stated
1 szalotka|szalotka|szalotki|1|piece| → 1 szalotka|stated
spora łyżka miodu|miód|miodu|1|tbsp|spora → 1 łyżka miodu (spora)|stated
3-4 ząbki czosnku|czosnek|czosnku|3-4|clove| → 3–4 ząbki czosnku|stated
1 duża lub 2 małe cebule|cebula|cebule|1-2|piece| → 1–2 cebule|stated
½ kostki masła|masło|masła|0.5|pack| → ½ opakowania masła|stated
2x 100 g wołowiny|wołowina|wołowiny|200|g| → 200 g wołowiny|stated
1 1/2 cups milk|mleko|mleka|1.5|cup_us| → 360 ml mleka (1½ szklanki amerykańskiej)|stated
1 cup flour|mąka pszenna|mąki pszennej|1|cup_us| → 120 g mąki pszennej (1 szklanka amerykańska)|stated
2-3 cups sugar|cukier|cukru|2-3|cup_us|drobny → 400–600 g cukru (drobny, 2–3 szklanki amerykańskie)|stated
8 oz butter|masło|masła|8|oz| → 225 g masła|stated
1 lb beef|wołowina|wołowiny|1|lb| → 450 g wołowiny|stated
2 fl oz cream|śmietanka|śmietanki|2|fl_oz| → 60 ml śmietanki|stated
1 cup makowiec|mak|maku|1|cup_us| → 240 ml maku (1 szklanka amerykańska)|guessed
sugar|cukier|cukru|1|cup_us| → 1 szklanka cukru|guessed
70 g mąki|mąka|mąki|70|ml| → 70 g mąki|stated
trochę mąki|mąka|mąki|200|g| → 200 g mąki|guessed
Kilka plasterków papryczki|papryczka|papryczki|5|slice| → 5 plasterków papryczki|guessed
200 g sera|ser|sera|300|g| → 300 g sera|guessed
4 plastry sera|ser|plasterków sera|4|slice| → 4 plasterki sera|stated
zimne masło 50 g|masło|zimnego masła|50|g|zimne → 50 g zimnego masła|stated
sól|sól|soli||to_taste| → sól do smaku|stated
sól do smaku|sól|soli||to_taste|do smaku → sól do smaku|stated
oliwa|oliwa|oliwy||some| → trochę oliwy|stated
1 1/2 cups all-purpose flour|mąka pszenna|all-purpose flour|1.5|cup_us| → mąka pszenna 180 g (1½ szklanki amerykańskiej)|stated
a pinch of salt|sól|soli||pinch| → 1 szczypta soli|stated
spora szczypta pieprzu|pieprz|pieprzu||pinch|spora → 1 szczypta pieprzu (spora)|stated
cały zaczyn|zaczyn|zaczynu||piece|cały → zaczyn (cały)|stated
2 jajka|jajko|jajka|2|nonsense| → 2 jajka|stated
1 i 1/2 szklanki mąki|mąka|mąki|1.5|cup_250| → 1½ szklanki mąki|stated
półtorej szklanki mąki|mąka|mąki|1.5|cup_250| → 1½ szklanki mąki|stated
1 i pół szklanki mąki|mąka|mąki|1.5|cup_250| → 1½ szklanki mąki|stated
dwie i pół łyżki masła|masło|masła|2.5|tbsp| → 2½ łyżki masła|stated
2 i trzy czwarte szklanki mąki|mąka|mąki|2.75|cup_250| → 2¾ szklanki mąki|stated
1 and 1/2 cups milk|mleko|mleka|1.5|cup_us| → 360 ml mleka (1½ szklanki amerykańskiej)|stated
mąka typ 450 i 1/2 szklanki cukru|cukier|cukru|0.5|cup_250| → ½ szklanki cukru|stated
1 kg i pół mięsa|mięso|mięsa|1.5|kg| → 1,5 kg mięsa|guessed
1 jajko i 1/2 cebuli|cebula|cebuli|0.5|piece| → ½ cebuli|stated
1 jajko i 1/2 cebuli|cebula|cebuli|1.5|piece| → 1½ cebuli|guessed
cały zaczyn (z powyżej)|zaczyn|zaczynu|1|piece| → 1 zaczyn|stated
`

func TestIngredients(t *testing.T) {
	words := lang.Get("pl")
	lines := ingredient.New(words, nutrition.TypedCup)
	for row := range strings.Lines(strings.TrimSpace(cases)) {
		given, want, _ := strings.Cut(strings.TrimSpace(row), " → ")
		f := strings.Split(given, "|")
		raw := ai.Ingredient{Original: f[0], Name: f[1], NameAfterAmount: f[2], Unit: f[4], Remark: f[5], AmountSource: ai.FromText}
		low, high, _ := strings.Cut(f[3], "-")
		if n := number(strings.ReplaceAll(low, ".", ",")); n > 0 {
			raw.Amount = &n
		}
		if n := number(high); n > 0 {
			raw.AmountMax = &n
		}
		if f[0] == "sugar" {
			raw.AmountSource = ai.Guess
		}
		got, ok := newBuilder("Przepis:\n"+f[0]+"\nSmacznego! 12 porcji, 99 min", words).ingredient(raw)
		shown := strings.ReplaceAll(lines.String(got.Parts), "\u00a0", " ") + "|" + string(got.Source)
		if !ok || shown != want {
			t.Errorf("%s\n got %s\nwant %s", given, shown, want)
		}
		if got.Original != f[0] {
			t.Errorf("original wording became %q", got.Original)
		}
	}
}

// TestBrackets: an import has at most one measure in brackets, and it is the
// cup of the source. The columns are source | name | after the amount |
// amount | unit | remark, all as the AI gives them, → line, source.
func TestBrackets(t *testing.T) {
	words := lang.Get("pl")
	lines := ingredient.New(words, nutrition.TypedCup)
	for row := range strings.Lines(strings.TrimSpace(`
2 cups flour|mąka|mąki|2|cup_us| → 240 g mąki (2 szklanki amerykańskie)|stated
240 g (2 cups) flour|mąka|mąki|240|g|2 szklanki → 240 g mąki (2 szklanki amerykańskie)|stated
240 g flour (about 2 cups)|mąka|mąki|240|g|ok. 2 szklanki → 240 g mąki (2 szklanki amerykańskie)|stated
400 g (2 cups) fine sugar|cukier|cukru|400|g|drobny, 2 szklanki → 400 g cukru (drobny, 2 szklanki amerykańskie)|stated
300 g mąki (2 szklanki)|mąka|mąki|300|g|2 szklanki → 300 g mąki (2 szklanki)|stated
2 szklanki (260 g) mąki|mąka|mąki|2|cup_250|260 g → 260 g mąki (2 szklanki)|stated
2 szklanki mąki|mąka|mąki|2|cup_250| → 2 szklanki mąki|stated
180 g flour (1 and 1/2 cups)|mąka|mąki|180|g|1½ szklanki → 180 g mąki (1½ szklanki amerykańskiej)|stated
1 cup (8 oz) cream cheese|serek śmietankowy|serka śmietankowego|1|cup_us|8 uncji → 230 g serka śmietankowego (1 szklanka amerykańska)|stated
225 g (8 oz) cream cheese|serek śmietankowy|serka śmietankowego|225|g|8 uncji → 225 g serka śmietankowego|stated
1 lb beef|wołowina|wołowiny|1|lb| → 450 g wołowiny|stated
115 g butter (8 tbsp)|masło|masła|115|g|8 łyżek → 115 g masła|stated
1 can (400 g) tomatoes|pomidory|pomidorów|1|can|400 g → 1 puszka pomidorów (400 g)|stated
400 g tomatoes (1 can)|pomidory|pomidorów|400|g|1 puszka → 400 g pomidorów (1 puszka)|stated
2 cups (250 g) flour|mąka|mąki|2|cup_us|250 g → 250 g mąki (2 szklanki amerykańskie)|stated
2 cups flour|mąka|mąki|2|cup_us|250 g → 240 g mąki (2 szklanki amerykańskie)|stated
2 chicken breasts (300 g)|pierś z kurczaka|piersi z kurczaka|2|piece|300 g → 2 piersi z kurczaka (300 g)|stated
120 g flour (a cup)|mąka|mąki|120|g|1 szklanka → 120 g mąki (1 szklanka amerykańska)|stated
240 g flour, 2 heaped American cups|mąka|mąki|240|g|2 szklanki → 240 g mąki (2 szklanki amerykańskie)|stated
360-480 g flour (3-4 cups)|mąka|mąki|360-480|g|3-4 szklanki → 360–480 g mąki (3–4 szklanki amerykańskie)|stated
240 g mąki (2 szklanki amerykańskie)|mąka|mąki|240|g|2 szklanki amerykańskie → 240 g mąki (2 szklanki amerykańskie)|stated
300 g Mehl (2 Tassen)|mąka|mąki|300|g|2 szklanki → 300 g mąki (2 szklanki)|stated
8 oz (2 cups) shredded cheddar|cheddar|cheddara|8|oz|tarty, 2 szklanki → 225 g cheddara (tarty, 2 szklanki amerykańskie)|stated
4 tbsp (¼ cup) butter|masło|masła|4|tbsp|¼ szklanki → 4 łyżki masła|stated
200 g spinach (6 cups chopped)|szpinak|szpinaku|200|g|6 szklanek po posiekaniu → 200 g szpinaku (6 szklanek po posiekaniu)|stated
250 g flour|mąka|mąki|2|cup_250|250 g → 250 g mąki|stated
2 szklanki (250 ml) mąki|mąka|mąki|2|cup_250|250 ml → 2 szklanki mąki (250 ml)|stated
1,5 szklanki (250ml) cukru|cukier|cukru|1,5|cup_250|250 ml → 1½ szklanki cukru (250 ml)|stated
3 cups flour (120 g per cup)|mąka|mąki|3|cup_us|120 g → 360 g mąki (120 g, 3 szklanki amerykańskie)|stated
3 cups (240 ml) flour|mąka|mąki|3|cup_us|240 ml → 360 g mąki (240 ml, 3 szklanki amerykańskie)|stated
1 cup (120 g) flour, plus 30 g for dusting|mąka|mąki|1|cup_us|30 g → 120 g mąki (30 g, 1 szklanka amerykańska)|stated
1 szklanka cukru (lub 100 g ksylitolu)|cukier|cukru|1|cup_250|100 g → 1 szklanka cukru (100 g)|stated
2 cups (480 ml / 240 g) flour|mąka|mąki|2|cup_us|480 ml, 240 g → 240 g mąki (2 szklanki amerykańskie)|stated
2 cups (260 g / 480 ml) flour|mąka|mąki|2|cup_us|260 g, 480 ml → 260 g mąki (2 szklanki amerykańskie)|stated
2 cups (480 ml) flour|mąka|mąki|2|cup_us|480 ml → 240 g mąki (2 szklanki amerykańskie)|stated
1 cup (245 g / 250 ml) milk|mleko|mleka|1|cup_us|245 g, 250 ml → 250 ml mleka (1 szklanka amerykańska)|stated
1 lb (500 g) beef|wołowina|wołowiny|1|lb|500 g → 500 g wołowiny|stated
2 lb beef, 500 g each|wołowina|wołowiny|2|lb|500 g → 910 g wołowiny (500 g)|stated
8 oz (240 g) cream cheese|serek śmietankowy|serka śmietankowego|8|oz|240 g → 240 g serka śmietankowego|stated
8 fl oz (250 ml) milk|mleko|mleka|8|fl_oz|250 ml → 250 ml mleka|stated
1 cup plus 2 tbsp flour|mąka|mąki|1|cup_us|2 łyżki → 120 g mąki (2 łyżki, 1 szklanka amerykańska)|stated
2 cups (300 g) granola|granola|granoli|2|cup_us|300 g → 300 g granoli (2 szklanki amerykańskie)|stated
3 cups granola (120 g each)|granola|granoli|3|cup_us|120 g → 720 ml granoli (120 g, 3 szklanki amerykańskie)|guessed
1 szklanka (200 ml) cukru|cukier|cukru|1|cup_250|200 ml → 1 szklanka cukru (200 ml)|stated
1 szklanka (240 ml) cukru|cukier|cukru|1|cup_250|240 ml → 1 szklanka cukru|stated
1 cup (250 ml) sugar|cukier|cukru|1|cup_us|250 ml → 200 g cukru (1 szklanka amerykańska)|stated
1 cup (200 ml) sugar|cukier|cukru|1|cup_us|drobny, 200 ml → 200 g cukru (drobny, 200 ml, 1 szklanka amerykańska)|stated
1 cup (240 ml / 230 g) oil|olej|oleju|1|cup_us|240 ml, 230 g → 240 ml oleju (1 szklanka amerykańska)|stated
2 cups (250 ml) flour|mąka|mąki|2|cup_us|250 g → 240 g mąki (2 szklanki amerykańskie)|stated
240 g flour (2x 1 cup)|mąka|mąki|240|g|2 szklanki → 240 g mąki (2 szklanki amerykańskie)|stated
8 oz cold butter|masło|zimnego masła|8|oz|zimne, 225 g → 225 g zimnego masła|stated
`)) {
		given, want, _ := strings.Cut(strings.TrimSpace(row), " → ")
		f := strings.Split(given, "|")
		raw := ai.Ingredient{Original: f[0], Name: f[1], NameAfterAmount: f[2], Unit: f[4], Remark: f[5], AmountSource: ai.FromText}
		low, high, _ := strings.Cut(f[3], "-")
		raw.Amount = ptr(number(low))
		if high != "" {
			raw.AmountMax = ptr(number(high))
		}
		got, ok := newBuilder("Składniki: "+f[0]+" i sól", words).ingredient(raw)
		if shown := plain(lines.String(got.Parts)) + "|" + string(got.Source); !ok || shown != want {
			t.Errorf("%s\n got %s\nwant %s", given, shown, want)
		}
		// Brackets are stored with ordinary spaces, as in 1.3.0.
		if strings.Contains(got.Remark, "\u00a0") {
			t.Errorf("%s: remark %q", given, got.Remark)
		}
	}
	// The same if the amounts are only spoken.
	b := newBuilder("", words)
	b.watched = true
	for _, c := range []struct {
		quote  string
		amount float64
		unit   string
		remark string
		want   string
	}{
		{"two cups, that's 250 grams", 2, ai.CupUS, "250 g", "250 g mąki (2 szklanki amerykańskie)"},
		{"240 grams, about two cups", 240, "g", "2 szklanki", "240 g mąki (2 szklanki amerykańskie)"},
		{"szklanka mąki, taka 200 ml", 1, "cup_250", "200 ml", "1 szklanka mąki (200 ml)"},
		{"szklanka mąki, czyli 250 ml", 1, "cup_250", "250 ml", "1 szklanka mąki"},
		{"dwie szklanki mąki, szklanka ma 250 ml", 2, "cup_250", "250 ml", "2 szklanki mąki (250 ml)"},
	} {
		raw := ai.Ingredient{Original: "flour", Name: "mąka", NameAfterAmount: "mąki", Amount: &c.amount, Unit: c.unit, Remark: c.remark, Quote: c.quote, AmountSource: ai.FromVideo}
		got, _ := b.ingredient(raw)
		if shown := plain(lines.String(got.Parts)); shown != c.want || got.Source != store.FromVideo || got.Quote != c.quote {
			t.Errorf("spoken: %s, %+v, want %s", shown, got, c.want)
		}
	}
}

func plain(s string) string { return strings.ReplaceAll(s, "\u00a0", " ") }

// TestSharedAmount: one amount before a colon counts for what comes after.
func TestSharedAmount(t *testing.T) {
	source := readable("2 jajka. Przyprawy: po płaskiej łyżeczce: soli, pieprzu i kminu")
	one := 1.0
	for unit, want := range map[string]bool{"tsp": true, "tbsp": false} {
		p := ingredient.Parts{Original: "pieprzu", Amount: &one}
		if got, ok := check(p, unit, source); ok && got == unit != want {
			t.Errorf("%s: %s %v", unit, got, ok)
		}
	}
	for amount, want := range map[float64]bool{1.5: true, 0.5: false} {
		p := ingredient.Parts{Original: "pepper", Amount: &amount}
		if _, ok := check(p, "tsp", readable("2 eggs. Spices, 1 and 1/2 teaspoons each: salt, pepper")); ok != want {
			t.Errorf("%g: %v", amount, ok)
		}
	}
}

func ptr(n float64) *float64 { return &n }

func answer() *ai.Answer {
	n := 2.0
	return &ai.Answer{
		HasRecipe: true, Title: " Zupa\u202e \n krem ", Categories: []string{"soup", "hack"},
		Sections: []ai.Section{{Name: "x", Ingredients: []ai.Ingredient{{Original: "2 jajka", Name: "jajko", NameAfterAmount: "jajka", Amount: &n, Unit: "piece", AmountSource: ai.FromText}, {}}}},
		Steps:    []ai.Step{{Text: "Piecz w 350°F przez godzinę.", Source: ai.FromText}, {Text: "Podawaj.", Source: ai.Guess}},
	}
}

func TestBuild(t *testing.T) {
	words := lang.Get("pl")
	d, ok := Build(answer(), "2 jajka", words)
	if !ok || !Complete(d) {
		t.Fatalf("%v %+v", ok, d)
	}
	r := d.Recipe
	if r.Title != "Zupa krem" || len(r.Categories) != 1 || len(r.Sections) != 1 || len(r.Sections[0].Ingredients) != 1 || r.Sections[0].Name != "" {
		t.Errorf("%+v", r)
	}
	if r.Steps[0].Text != "Piecz w 175°C przez godzinę." || r.Steps[0].Guessed || !r.Steps[1].Guessed {
		t.Errorf("steps %+v", r.Steps)
	}

	for name, c := range map[string]struct {
		change  func(*ai.Answer)
		missing string
		ok      bool
	}{
		"no recipe":      {func(a *ai.Answer) { a.HasRecipe = false }, "", false},
		"only the name":  {func(a *ai.Answer) { a.Sections, a.Steps = nil, nil }, "ingredients steps", false},
		"invented steps": {func(a *ai.Answer) { a.Steps = a.Steps[1:] }, "steps", true},
		"guessed amount": {func(a *ai.Answer) { a.Sections[0].Ingredients[0].AmountSource = ai.Guess }, "amounts", true},
		"optional extra": {func(a *ai.Answer) {
			a.Sections[0].Ingredients[1] = ai.Ingredient{Original: "cayenne", Name: "pieprz cayenne", Amount: ptr(1), Unit: "pinch", Optional: true, AmountSource: ai.Guess}
			a.Missing = []ai.Gap{{What: "amounts"}}
		}, "", true},
		"invented amount": {func(a *ai.Answer) { *a.Sections[0].Ingredients[0].Amount = 7 }, "amounts", true},
		"no time": {func(a *ai.Answer) {
			a.Missing = []ai.Gap{{What: "time", Where: "pieczenie ciasta"}, {What: "time", Where: "pieczenie ciasta"}, {What: "time", Where: " studzenie\n"}, {What: "hack", Where: "x"}}
		}, "time", true},
	} {
		a := answer()
		c.change(a)
		d, ok := Build(a, "2 jajka", words)
		if got := strings.Join(d.Missing, " "); got != c.missing || ok != c.ok {
			t.Errorf("%s: missing %q, ok %v", name, got, ok)
		}
		if got := strings.Join(d.Where["time"], "|"); name == "no time" && got != "pieczenie ciasta|studzenie" {
			t.Errorf("time of what: %q", got)
		}
		if got := strings.Join(d.Where["amounts"], "|"); name == "guessed amount" && got != "jajko" {
			t.Errorf("amount of what: %q", got)
		}
		if name == "optional extra" && d.Recipe.Sections[0].Ingredients[1].Remark != "opcjonalnie" {
			t.Errorf("remark %q", d.Recipe.Sections[0].Ingredients[1].Remark)
		}
		if name == "invented steps" && d.Recipe.Steps != nil {
			t.Error("invented steps were kept")
		}
	}
}

// TestAbsurdAnswers: nothing in an answer may break the draft.
func TestAbsurdAnswers(t *testing.T) {
	words := lang.Get("pl")
	a := answer()
	nan, inf, minus, huge := math.NaN(), math.Inf(1), -3.0, 1e12
	for _, n := range []*float64{&nan, &inf, &minus, &huge} {
		a.Servings, a.PrepMinutes, a.CookMinutes = n, n, n
		a.Sections[0].Ingredients[0].Amount, a.Sections[0].Ingredients[0].AmountMax = n, n
		d, _ := Build(a, "x", words)
		i := d.Recipe.Sections[0].Ingredients[0]
		if d.Recipe.Servings != nil || d.Recipe.CookMinutes != nil || i.Amount != nil || i.AmountMax != nil {
			t.Errorf("%v was accepted: %+v", *n, d.Recipe)
		}
	}
	many := answer()
	for range 500 {
		many.Sections[0].Ingredients = append(many.Sections[0].Ingredients, many.Sections[0].Ingredients[0])
		many.Steps = append(many.Steps, ai.Step{Text: strings.Repeat("ż", 9000), Source: ai.FromText})
	}
	d, _ := Build(many, "2 jajka", words)
	if len(d.Recipe.Sections[0].Ingredients) > maxIngredients || len(d.Recipe.Steps) > maxSteps || len([]rune(d.Recipe.Steps[5].Text)) > 3000 {
		t.Error("an endless answer was not cut")
	}
}

// TestTimesAndServings: these fields have no mark, so they must be in the text.
func TestTimesAndServings(t *testing.T) {
	words := lang.Get("pl")
	for source, want := range map[string]string{
		"2 jajka, dla 4 osób, 20 min pracy i 90 min pieczenia": "4 20 90",
		"2 jajka, cztery porcje, praca 20 minut, piecz 1,5 h":  "4 20 90",
		"2 jajka. PT1H30M recipeYield 4, PT20M":                "4 20 90",
		"2 jajka, piecz 1 godz. 30 minut, całość 2 godziny":    "- - 90",
		"2 jajka, piecz półtorej godziny":                      "- - 90",
		"2 jajka, gotowe w 30 minut":                           "- - -",
	} {
		a := answer()
		a.Servings, a.PrepMinutes, a.CookMinutes = ptr(4), ptr(20), ptr(90)
		d, _ := Build(a, source, words)
		show := func(n *int) string {
			if n == nil {
				return "-"
			}
			return strconv.Itoa(*n)
		}
		if got := show(d.Recipe.Servings) + " " + show(d.Recipe.PrepMinutes) + " " + show(d.Recipe.CookMinutes); got != want {
			t.Errorf("%q: %s, want %s", source, got, want)
		}
	}
}

func TestCelsius(t *testing.T) {
	b := newBuilder("", lang.Get("pl"))
	for in, want := range map[string]string{
		"Piecz w 350°F.": "Piecz w 175°C.", "w 350-375 °F": "w 175–190°C", "350°F (180°C)": "180°C", "180°C": "180°C", "do 165 F w środku": "do 74°C w środku", "400 stopni Fahrenheita": "205°C",
		"od 350 do 375 stopni F": "od 175 do 190°C", "350 do 375°F": "175 do 190°C", "w 350 – 375°F": "w 175–190°C", "w 350-375°F": "w 175–190°C", "w 350°–375°F": "w 175–190°C", "między 350 a 375 st. F": "między 175 a 190°C",
		// The same temperature twice: the author's °C stays.
		"Piecz w 180°C (350°F) 20 minut.": "Piecz w 180°C 20 minut.", "w 350°F (180 °C)": "w 180 °C", "w 180°C/350°F.": "w 180°C.", "w 350F / 180C.": "w 180°C.", "w 180°C lub 350°F": "w 180°C", "w 350°F albo 180°C": "w 180°C",
		"180 stopni C (350 stopni F)": "180 stopni C", "180–190°C (350–375°F)": "180–190°C", "350–375°F (180°C)": "180°C", "180°C (350°F, termoobieg)": "180°C (termoobieg)", "350°F (180°C termoobieg)": "180°C (termoobieg)",
		// The same without the sign of the °C.
		"w 180 lub 350°F": "w 180°C", "w 180 albo 350°F": "w 180°C", "w 180/350°F": "w 180°C", "w 180 (350°F) 20 minut": "w 180°C 20 minut", "w 180° (350°F).": "w 180°C.", "180 stopni (350°F)": "180°C", "w 180 stopniach/350°F": "w 180°C", "w 180 stopniach (350–375°F)": "w 180°C",
		"w 350 stopniach Fahrenheita": "w 175°C", "w 350 stopniach F.": "w 175°C.", "w 350 ℉": "w 175°C", "w 180 stopniach Celsjusza (350°F)": "w 180 stopniach Celsjusza",
		// Two temperatures.
		"200 do 350°F": "93 do 175°C", "180 do 350°F": "82 do 175°C", "180–350 °F": "82–175°C", "z 250 do 500°F": "z 120 do 260°C", "między 225 a 450°F": "między 105 a 230°C", "200-400°F": "93–205°C",
		"30 (350°F)": "30 (175°C)", "30 stopni (350°F)": "30 stopni (175°C)", "zmniejsz o 25°F": "zmniejsz o 15°C", "w -4°F": "w -20°C", "24/350°F": "24/175°C",
		"Piecz w 180°C, potem w 450°F.": "Piecz w 180°C, potem w 230°C.", "w 200°C (350°F)": "w 200°C (175°C)", "w 350°F lub 220°C": "w 175°C lub 220°C", "180°C, 350°F": "180°C, 175°C",
		"od 180°C do 350°F": "od 180°C do 175°C", "180C i 24 cm": "180C i 24 cm", "w 180 stopniach": "w 180 stopniach",
		"12 Frytek": "12 Frytek", "300 g farszu": "300 g farszu",
	} {
		if got := b.heat.Celsius(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
