package draft

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/TZdybel/dogear/internal/ai"
	"github.com/TZdybel/dogear/internal/i18n"
	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/store"
)

// TestCategoriesAgree: the AI knows all categories but lunch.
func TestCategoriesAgree(t *testing.T) {
	if want := slices.DeleteFunc(slices.Clone(store.Categories), func(c string) bool { return c == "lunch" }); !slices.Equal(ai.Categories, want) {
		t.Errorf("the AI knows %v, the cookbook %v", ai.Categories, store.Categories)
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
8 oz butter|masło|masła|8|oz| → 225 g masła (8 uncji)|stated
1 lb beef|wołowina|wołowiny|1|lb| → 450 g wołowiny (1 funt)|stated
2 fl oz cream|śmietanka|śmietanki|2|fl_oz| → 60 ml śmietanki (2 uncje płynu)|stated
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
cały zaczyn (z powyżej)|zaczyn|zaczynu|1|piece| → 1 zaczyn|stated
`

func TestIngredients(t *testing.T) {
	tr, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	lang := ingredient.New(tr)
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
		got, ok := (builder{source: readable("Przepis:\n" + f[0] + "\nSmacznego! 12 porcji, 99 min"), words: tr}).ingredient(raw)
		shown := strings.ReplaceAll(lang.String(got.Parts), "\u00a0", " ") + "|" + string(got.Source)
		if !ok || shown != want {
			t.Errorf("%s\n got %s\nwant %s", given, shown, want)
		}
		if got.Original != f[0] {
			t.Errorf("original wording became %q", got.Original)
		}
	}
}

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
	tr, _ := i18n.New("pl")
	d, ok := Build(answer(), "2 jajka", tr)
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
		d, ok := Build(a, "2 jajka", tr)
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
	tr, _ := i18n.New("pl")
	a := answer()
	nan, inf, minus, huge := math.NaN(), math.Inf(1), -3.0, 1e12
	for _, n := range []*float64{&nan, &inf, &minus, &huge} {
		a.Servings, a.PrepMinutes, a.CookMinutes = n, n, n
		a.Sections[0].Ingredients[0].Amount, a.Sections[0].Ingredients[0].AmountMax = n, n
		d, _ := Build(a, "x", tr)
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
	d, _ := Build(many, "2 jajka", tr)
	if len(d.Recipe.Sections[0].Ingredients) > maxIngredients || len(d.Recipe.Steps) > maxSteps || len([]rune(d.Recipe.Steps[5].Text)) > 3000 {
		t.Error("an endless answer was not cut")
	}
}

// TestTimesAndServings: these fields have no mark, so they must be in the text.
func TestTimesAndServings(t *testing.T) {
	tr, _ := i18n.New("pl")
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
		d, _ := Build(a, source, tr)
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

func TestPolish(t *testing.T) {
	for text, want := range map[string]bool{
		"Mix.": true,
		"Cebulę pokrój w kostkę i zeszklij na maśle. Dodaj mąkę, wlej bulion i gotuj przez kwadrans, aż sos zgęstnieje. Dopraw solą i pieprzem.":                 true,
		"Chop the onion and soften it in butter. Add the flour, pour in the stock and cook for fifteen minutes until the sauce thickens. Season to taste.":       false,
		"Picar la cebolla y sofreír en mantequilla. Añadir la harina y el caldo, y dejar la cocción quince minutos hasta que la salsa espese. Salpimentar.":      false,
		"Die Zwiebel würfeln und in Butter andünsten. Das Mehl zugeben, die Brühe angießen und fünfzehn Minuten köcheln lassen, bis die Soße dick wird. Würzen.": false,
	} {
		if got := Polish(&store.Draft{Recipe: store.Recipe{Steps: []store.Step{{Text: text}}}}); got != want {
			t.Errorf("%.30q: %v", text, got)
		}
	}
}

func TestCelsius(t *testing.T) {
	for in, want := range map[string]string{
		"Piecz w 350°F.": "Piecz w 175°C.", "w 350-375 °F": "w 175–190°C", "350°F (180°C)": "180°C", "180°C": "180°C", "do 165 F w środku": "do 74°C w środku", "400 stopni Fahrenheita": "205°C",
		"12 Frytek": "12 Frytek", "300 g farszu": "300 g farszu",
	} {
		if got := celsius(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
