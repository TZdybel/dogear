package nutrition

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/TZdybel/dogear/internal/ai"
	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/store"
)

func ptr[T any](v T) *T { return &v }

// TestTable holds our own table to the same rules as the AI.
func TestTable(t *testing.T) {
	if len(table) < 200 {
		t.Fatalf("only %d foods", len(table))
	}
	for _, f := range table {
		if !possible(f.values, f.alcohol, 0) {
			t.Errorf("%s: %+v is not possible", f.number, f.values)
		}
		for unit, grams := range f.grams {
			if !weighs(unit, grams) {
				t.Errorf("%s: one %s of %g g is not possible", f.number, unit, grams)
			}
			if !ingredient.Known(unit) {
				t.Errorf("%s: unknown unit %q", f.number, unit)
			}
		}
		for _, p := range f.names {
			required := 0
			for _, w := range p {
				if !w.optional {
					required++
				}
				for _, form := range w.forms {
					if Key(strings.TrimSuffix(form, "*")) != strings.TrimSuffix(form, "*") {
						t.Errorf("%s: %q can't fit a folded name", f.number, form)
					}
				}
			}
			if required == 0 {
				t.Errorf("%s: a name without a required word fits everything", f.number)
			}
		}
	}
}

func TestReadTableErrors(t *testing.T) {
	for _, row := range []string{"1 | a | 1 2 3 4 5 | 1", "1 | a | 1 2 3 4 | 1 |", "1 | a | x 2 3 4 5 | 1 |", "1 | a | 1 2 3 4 5 | 1 | piece=x"} {
		if _, err := readTable(row); err == nil {
			t.Errorf("%q was read", row)
		}
	}
}

func TestFind(t *testing.T) {
	// Each name with the number of its food, or "" if only the AI can know it.
	for name, want := range map[string]string{
		"masło": "173410", "masła": "173410", "zimne masło": "173410", "masło orzechowe": "172470", "maślanka": "172225",
		"mleko": "171265", "mleko 3,2%": "171265", "mleko 2%": "171267", "mleko kokosowe": "170173", "mleko owsiane": "", "mleko w proszku": "170876",
		"mąka": "169761", "mąka pszenna typ 500": "169761", "mąki pszennej": "169761", "mąka ziemniaczana": "168446", "mąka migdałowa": "",
		"makaron": "169736", "makaronu spaghetti": "169736", "makaron ryżowy": "169742", "makaron kukurydziany": "", "mak": "171330", "makrela": "175119",
		"cukier": "169655", "cukier puder": "169656", "cukru trzcinowego": "168833", "cukier wanilinowy": "", "cukinia": "169291",
		"śmietanka (30 %)": "170858", "śmietanka 36%": "170859", "śmietana 18%": "171257", "śmietana": "171257", "śmietanka 12%": "171255",
		"jajko": "171287", "duże jajka": "171287", "jajek": "171287", "białko jajka": "172183", "żółtka": "172184", "makaron jajeczny": "169731",
		"ser żółty": "171241", "sera feta": "173420", "fettuccine": "", "serek wiejski": "172179", "serce wołowe": "",
		"cebula": "170000", "czerwona cebula": "170000", "cebula dymka": "170005", "cebula granulowana": "171327", "ząbek czosnku": "169230", "czosnek granulowany": "171325",
		"papryka": "", "czerwona papryka": "170108", "papryka słodka": "171329", "papryka wędzona": "171329",
		"pierś z kurczaka": "171077", "filet z piersi kurczaka": "171077", "udka kurczaka": "172385", "filet z udka kurczaka": "173627", "mięso z piersi kurczaka": "171077", "mięso z kurczaka": "", "gorąca woda": "173647", "ząbki czosnku": "169230", "śmietany 30%": "170858", "mięso mielone wołowe": "174036", "mięso mielone": "",
		"pomidory z puszki": "170501", "pomidory w puszce": "170501", "pomidory suszone w oleju": "169384", "pomidorki koktajlowe": "170457", "koncentrat pomidorowy": "170459",
		"oliwa z oliwek": "171413", "olej do smażenia": "172336", "olej sezamowy": "171016", "sos sojowy": "174277", "sos": "",
		"sok z cytryny": "167747", "sok z 1 cytryny": "167747", "skórka z cytryny": "167749", "cytryna": "167746", "trawa cytrynowa": "",
		"sól": "173468", "sola": "", "sól i pieprz": "", "pieprz czarny mielony": "170931", "pieprz cayenne": "170932",
		"wino białe": "174837", "winogrona": "174683", "woda": "173647", "wódka": "174818", "wodorosty": "", "rum": "174817", "rumianek": "",
		"por": "169246", "porzeczki": "", "mango": "169910", "boćwina": "", "tofu": "172475", "toffi": "", "koper włoski": "169385", "koperek": "172233",
		"bazylia": "172232", "świeża bazylia": "172232", "bazylia suszona": "171317", "imbir": "169231", "imbir mielony": "170926",
		"proszek do pieczenia": "172804", "proszku do pieczenia": "172804", "soda oczyszczona": "175040", "kasza manna": "168933", "kasztany": "",
		"boczek": "168277", "świeży boczek": "167812", "łosoś": "175167", "łososia wędzonego": "173687", "ciecierzyca": "173800",
	} {
		got := ""
		if f := find(Key(name)); f != nil {
			got = f.number
		}
		if got != want {
			t.Errorf("%s is %q, want %q", name, got, want)
		}
	}
}

func TestKey(t *testing.T) {
	for in, want := range map[string]string{"Śmietanka (30 %), zimna": "smietanka 30% zimna", " - ": "", strings.Repeat("ż", 81): "", "mleko 3,2%": "mleko 3,2%"} {
		if got := Key(in); got != want {
			t.Errorf("Key(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMeasure(t *testing.T) {
	two := ptr(2.0)
	for unit, want := range map[string]measure{
		"g": {"g", 2}, "dag": {"g", 20}, "kg": {"g", 2000}, "ml": {"ml", 2}, "l": {"ml", 2000}, "tsp": {"ml", 10}, "tbsp": {"ml", 30},
		"cup_250": {"ml", 500}, "": {"piece", 2}, "piece": {"piece", 2}, "clove": {"clove", 2}, "can": {"can", 2}, "cm": {"cm", 2},
	} {
		if got, ok := measureOf(ingredient.Parts{Amount: two, Unit: unit}); !ok || got != want {
			t.Errorf("2 %s = %+v %v, want %+v", unit, got, ok, want)
		}
	}
	if got, _ := measureOf(ingredient.Parts{Amount: ptr(1.0), AmountMax: two, Unit: "g"}); got.count != 1.5 {
		t.Errorf("1-2 g = %+v", got)
	}
	if got, ok := measureOf(ingredient.Parts{Unit: ingredient.Some}); !ok || got != (measure{unit: "g"}) {
		t.Errorf("some = %+v %v", got, ok)
	}
	for _, p := range []ingredient.Parts{{Unit: ingredient.ToTaste}, {Unit: "pinch", Amount: two}} {
		if _, ok := measureOf(p); ok {
			t.Errorf("%+v counts", p)
		}
	}
}

func ing(name, unit string, amount float64, source store.AmountSource) store.Ingredient {
	i := store.Ingredient{Parts: ingredient.Parts{Name: name, Unit: unit}, Source: source}
	if amount > 0 {
		i.Amount = &amount
	}
	return i
}

func recipe(servings *int, list ...store.Ingredient) *store.Recipe {
	return &store.Recipe{Language: "pl", Servings: servings, Sections: []store.Section{{Ingredients: list}}}
}

func near(a, b float64) bool { return math.Abs(a-b) < 0.01 }

func TestOf(t *testing.T) {
	e := Of(recipe(ptr(2),
		ing("mąka pszenna", "g", 200, store.Stated),
		ing("jajko", "", 2, ""),
		ing("sól", ingredient.ToTaste, 0, store.Stated),
		ing("cynamon", "pinch", 1, store.Guessed),
		ing("natka pietruszki", ingredient.Some, 0, store.Stated),
		ing("olej", ingredient.Some, 0, store.Stated),
	), nil)
	// 200 g of flour and 100 g of eggs, for two.
	if !e.Enough || !e.PerServing || e.Unchecked || !near(e.Total.Kcal, (2*364+143)/2.0) || !near(e.Total.Protein, (2*10.33+12.56)/2) ||
		!near(e.Total.Fat, (2*0.98+9.51)/2) || !near(e.Total.Carbs, (2*76.31+0.72)/2) {
		t.Errorf("estimate %+v", e)
	}
	if !reflect.DeepEqual(e.Skipped, []string{"olej"}) || len(e.Unknown) != 0 {
		t.Errorf("skipped %q, unknown %q", e.Skipped, e.Unknown)
	}
	if len(e.Lines) != 2 || e.Lines[1].Grams != 100 || e.Lines[1].AI {
		t.Errorf("lines %+v", e.Lines)
	}

	if e := Of(recipe(nil, ing("mąka", "g", 100, store.FromVideo)), nil); e.PerServing || !e.Unchecked || !near(e.Total.Kcal, 364) {
		t.Errorf("without servings: %+v", e)
	}
	if e := Of(recipe(nil, ing("masło", "g", 100, store.Confirmed), ing("sól", "tsp", 1, store.Guessed)), nil); e.Unchecked {
		t.Error("a guess without calories needs no warning")
	}
}

func TestEnough(t *testing.T) {
	flour, strange := ing("mąka", "g", 100, ""), ing("twaróg", "g", 100, "")
	for _, c := range []struct {
		list []store.Ingredient
		want bool
	}{
		{[]store.Ingredient{flour}, true},
		{[]store.Ingredient{flour, strange}, true}, // one half
		{[]store.Ingredient{flour, strange, strange}, false},
		{[]store.Ingredient{strange}, false},
		{[]store.Ingredient{ing("woda", "l", 1, "")}, false}, // nothing to show
		{nil, false},
	} {
		if e := Of(recipe(nil, c.list...), nil); e.Enough != c.want {
			t.Errorf("%d ingredients: enough = %v", len(c.list), e.Enough)
		}
	}
}

func TestRememberedFoods(t *testing.T) {
	foods := Foods{}
	add := func(f store.Food, name, unit string) {
		f.FoodKey = store.FoodKey{Language: "pl", Name: Key(name), Unit: unit}
		f.Model = "test"
		foods[f.FoodKey] = f
	}
	add(store.Food{Known: true, Kcal: 130, Protein: 18, Fat: 5, Carbs: 3, Grams: 1}, "twaróg", "g")
	add(store.Food{}, "coś", "g")
	add(store.Food{Known: true, Kcal: 999, Grams: 1}, "masło", "g")                               // the table comes first
	add(store.Food{Known: true, Kcal: 999, Protein: 1, Fat: 1, Carbs: 1, Grams: 12}, "por", "cm") // only the weight is needed

	e := Of(recipe(nil, ing("twaróg", "g", 200, ""), ing("masło", "g", 100, ""), ing("por", "cm", 10, ""), ing("coś", "g", 5, ""), ing("skyr", "g", 5, "")), foods)
	if len(e.Lines) != 3 || !near(e.Lines[0].Kcal, 260) || !e.Lines[0].AI || !near(e.Lines[1].Kcal, 717) || e.Lines[1].AI ||
		!near(e.Lines[2].Grams, 120) || !near(e.Lines[2].Kcal, 1.2*61) || !e.Lines[2].AI {
		t.Errorf("lines %+v", e.Lines)
	}
	if !reflect.DeepEqual(e.Skipped, []string{"coś"}) || !reflect.DeepEqual(e.Unknown, []string{"skyr"}) {
		t.Errorf("skipped %q, unknown %q", e.Skipped, e.Unknown)
	}

	// A recipe in English says "pasta" and means no paste.
	en := recipe(nil, ing("mango", "g", 100, ""))
	en.Language = "en"
	if e := Of(en, foods); len(e.Unknown) != 1 {
		t.Errorf("the Polish table was used for English: %+v", e)
	}
}

func TestMissing(t *testing.T) {
	used := []store.UsedIngredient{
		{Language: "pl", Name: "twaróg", Unit: "g", HasAmount: true},
		{Language: "pl", Name: "Twaróg", Unit: "kg", HasAmount: true}, // the same question
		{Language: "pl", NameAfterAmount: "skyru", Unit: "tbsp", HasAmount: true},
		{Language: "pl", Name: "masło", Unit: "g", HasAmount: true},
		{Language: "pl", Name: "por", Unit: "cm", HasAmount: true},
		{Language: "pl", Name: "przyprawa", Unit: "to_taste"},
		{Language: "pl", Name: "coś", Unit: "g", HasAmount: true},
		{Language: "pl", Name: strings.Repeat("długie zdanie ", 10)},
		{Language: "en", Name: "butter", Unit: "g", HasAmount: true},
	}
	something := store.FoodKey{Language: "pl", Name: "cos", Unit: "g"}
	got := Missing(used, Foods{something: {FoodKey: something}})
	want := []Need{
		{store.FoodKey{Language: "en", Name: "butter", Unit: "g"}, "butter"},
		{store.FoodKey{Language: "pl", Name: "por", Unit: "cm"}, "por"},
		{store.FoodKey{Language: "pl", Name: "skyru", Unit: "ml"}, "skyru"},
		{store.FoodKey{Language: "pl", Name: "twarog", Unit: "g"}, "twaróg"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("missing %+v", got)
	}
	if q := Questions(got); len(q) != 4 || q[3] != (ai.FoodQuestion{ID: 4, Name: "twaróg", Unit: "g"}) {
		t.Errorf("questions %+v", q)
	}
}

func TestRead(t *testing.T) {
	answer := func(id int, kcal, protein, fat, carbs, grams float64) ai.FoodAnswer {
		return ai.FoodAnswer{ID: id, Kcal: &kcal, Protein: &protein, Fat: &fat, Carbs: &carbs, Grams: &grams}
	}
	erythritol := answer(1, 0, 0, 0, 100, 1)
	erythritol.Polyols = ptr(100.0)
	wine := answer(1, 85, 0, 0, 3, 1)
	wine.Alcohol = ptr(10.5)
	noWeight := answer(1, 130, 18, 5, 3, 0)
	noWeight.Grams = nil
	for _, c := range []struct {
		name, unit string
		answer     ai.FoodAnswer
		want       bool
	}{
		{"good", "g", answer(1, 130, 18, 5, 3, 1), true},
		{"a piece", "piece", answer(1, 130, 18, 5, 3, 250), true},
		{"erythritol", "g", erythritol, true},
		{"wine", "ml", wine, true},
		{"fibre", "g", answer(1, 228, 19.6, 13.7, 57.9, 1), true},
		{"weight not needed", "g", noWeight, true},
		{"weight missing", "piece", noWeight, false},
		{"too many calories", "g", answer(1, 950, 0, 100, 0, 1), false},
		{"more than 100 g", "g", answer(1, 600, 50, 40, 30, 1), false},
		{"calories from nothing", "g", answer(1, 400, 5, 1, 10, 1), false},
		{"calories missing", "g", answer(1, 20, 0, 100, 0, 1), false},
		{"negative", "g", answer(1, 10, -1, 0, 3, 1), false},
		{"heavier than anything", "ml", answer(1, 130, 18, 5, 3, 20), false},
		{"no weight at all", "piece", answer(1, 130, 18, 5, 3, 0), false},
		{"another number", "g", answer(2, 130, 18, 5, 3, 1), false},
		{"nothing known", "g", ai.FoodAnswer{ID: 1}, false},
	} {
		needs := []Need{{FoodKey: store.FoodKey{Language: "pl", Name: "x", Unit: c.unit}}}
		got := Read(needs, []ai.FoodAnswer{c.answer}, "test")
		if len(got) != 1 || got[0].Known != c.want || got[0].FoodKey != needs[0].FoodKey || got[0].Model != "test" {
			t.Errorf("%s: %+v", c.name, got)
		}
		if !c.want && got[0].Kcal != 0 {
			t.Errorf("%s: a refused value is kept", c.name)
		}
	}
}
