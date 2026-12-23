package nutrition

import (
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/TZdybel/dogear/internal/lang"
	"github.com/TZdybel/dogear/internal/store"
)

func TestCup(t *testing.T) {
	pl := lang.Get("pl")
	for _, c := range []struct {
		unit, name string
		grams      float64 // 0 for a liquid
		known      bool
	}{
		{"cup_250", "mąki", 150, true}, {"cup_250", "mąka pszenna typ 500", 150, true}, {"cup_250", "mąki pełnoziarnistej", 140, true},
		{"cup_250", "mąki żytniej", 130, true}, {"cup_250", "mąka ryżowa", 150, true}, {"cup_250", "mąki ziemniaczanej", 169, true},
		{"cup_250", "cukru", 210, true}, {"cup_250", "masła", 240, true}, {"cup_250", "ryżu", 195, true}, {"cup_250", "jarmużu", 22, true},
		{"cup_250", "mleka", 0, true}, {"cup_250", "oleju", 0, true}, {"cup_250", "mieszanka babci", 0, false}, {"cup_250", "", 0, false},
		// Names for the table of US cups are in the basic form, as in drafts.
		{"cup_us", "mąka pszenna", 120, true}, {"cup_us", "mąka migdałowa", 100, true}, {"cup_us", "cukier puder", 120, true}, {"cup_us", "brązowy cukier", 200, true},
		{"cup_us", "masło", 225, true}, {"cup_us", "masło orzechowe", 250, true}, {"cup_us", "ser cheddar", 115, true}, {"cup_us", "serek śmietankowy", 230, true},
		{"cup_us", "mleko", 0, true}, {"cup_us", "mleko w proszku", 120, true}, {"cup_us", "mak", 0, false},
		{"g", "mąka", 0, false},
	} {
		grams, known := Cup(pl, c.unit, c.name)
		if known != c.known || math.Abs(grams-c.grams) > c.grams/100 {
			t.Errorf("one %s of %s: %g g, %v; want %g g, %v", c.unit, c.name, grams, known, c.grams, c.known)
		}
	}
	// Version 1.3.0 stored cups of 250 ml in English recipes too.
	for name, want := range map[string]float64{"flour": 150, "all-purpose flour": 150, "sugar": 211, "butter": 240, "milk": 0, "kale chips": -1, "mąka": -1} {
		grams, known := Cup(lang.Get("en"), "cup_250", name)
		if !known {
			grams = -1
		}
		if math.Abs(grams-want) > 0.5 {
			t.Errorf("one cup of %s: %g g, want %g", name, grams, want)
		}
	}
}

// TestFolderIsEnough: the names of the made-up language find the same foods.
func TestFolderIsEnough(t *testing.T) {
	packs, err := lang.Load(os.DirFS("../lang/testdata"))
	if err != nil || len(packs) == 0 {
		t.Fatal(packs, err)
	}
	for code, words := range packs {
		for name, want := range map[string]float64{"faruno": 150, "mola faruno blanka": 150, "lakto": 0, "mola lakto": -1, "lakto mola": 0, "faruno kuko": -1, "butro da": 240} {
			grams, known := Cup(words, "cup_250", name)
			if !known {
				grams = -1
			}
			if grams != want {
				t.Errorf("%s: one cup of %s: %g g, want %g", code, name, grams, want)
			}
		}
	}
}

// TestEnglishCups: a US cup by English names, and other foods with such words.
func TestEnglishCups(t *testing.T) {
	const liquid, unknown = 0, -1
	for name, want := range map[string]float64{
		"flour": 120, "all-purpose flour": 120, "Cake flour": 120, "almond flour": 100, "corn flour": 120, "rice flour": 120, "semolina flour": 170,
		"sugar": 200, "packed brown sugar": 200, "powdered sugar": 120, "confectioners' sugar": 120, "sugar snap peas": unknown, "sugar cookies": unknown,
		"butter": 225, "peanut butter": 250, "buttermilk": liquid, "butternut squash": unknown, "butter lettuce": unknown, "cocoa butter": unknown,
		"cream cheese": 230, "sour cream": 240, "crème fraîche": 240, "heavy cream": liquid, "ice cream": unknown, "whipped cream": unknown,
		"milk": liquid, "coconut milk": liquid, "powdered milk": 120, "sweetened condensed milk": 300, "milk chocolate chips": 170, "chocolate milk": unknown,
		"water": liquid, "watermelon": unknown, "water chestnuts": unknown, "chicken broth": liquid, "bouillon cubes": unknown,
		"honey": 340, "honeydew melon": unknown, "maple syrup": 320, "corn syrup": 320, "corn": 165, "cornstarch": 125, "cornmeal": unknown, "corned beef": unknown,
		"rice": 190, "rice vinegar": liquid, "rice noodles": unknown, "rolled oats": 90, "cooked oats": unknown, "breadcrumbs": 110, "fresh breadcrumbs": unknown,
		"cocoa powder": 85, "hot cocoa mix": unknown, "onion powder": unknown, "chopped walnuts": 120, "nutmeg": unknown, "almond extract": unknown,
		"shredded cheddar cheese": 115, "grated parmesan cheese": 100, "cottage cheese": 225, "feta cheese": unknown, "cheesecake": unknown,
		"peas": 145, "split peas": unknown, "black beans": 180, "green beans": unknown, "coffee beans": unknown, "chocolate chip cookies": unknown,
		"honey nut cheerios": unknown, "sugar substitute": unknown, "sugar peas": unknown, "raisin bran": unknown, "rice bran": unknown, "rice vermicelli": unknown,
		"rice paper": unknown, "dried minced onion": unknown, "butter chicken": unknown, "sour cream and onion chips": unknown,
		"kale": 65, "kale chips": unknown, "spinach": 30, "frozen spinach": unknown, "chopped onion": 150, "green onions": unknown, "chicken": unknown,
	} {
		got, known := Cup(lang.Get("en"), "cup_us", name)
		if !known {
			got = unknown
		}
		if got != want {
			t.Errorf("a cup of %s: %g g, want %g", name, got, want)
		}
	}
}

// TestTypedCup: typed lines find a Polish food in the other table, but imports
// must not.
func TestTypedCup(t *testing.T) {
	pl, en := lang.Get("pl"), lang.Get("en")
	const unknown = -1
	for _, c := range []struct {
		words          *lang.Pack
		unit, name     string
		typed, imports float64
	}{
		{pl, "cup_us", "cukru", 200, unknown}, {pl, "cup_us", "mleka", 0, unknown}, {pl, "cup_us", "ananas", 167.3, unknown},
		{pl, "cup_us", "cukier", 200, 200}, {pl, "cup_us", "mieszanka babci", unknown, unknown}, {pl, "cup_250", "mąki", 150, 150},
		{en, "cup_us", "flour", 120, 120}, {en, "cup_us", "ananas", unknown, unknown}, {en, "cup_us", "kale chips", unknown, unknown},
		// Foods that only the other table has.
		{en, "cup_us", "pineapple", 167.3, unknown}, {en, "cup_us", "green onions", 101.5, unknown}, {en, "cup_us", "penne", 108, unknown}, {en, "cup_us", "watermelon", 154.1, unknown},
		{en, "cup_us", "pineapple, cut into cubes", 167.3, unknown}, {en, "cup_us", "pepper, diced", unknown, unknown}, {en, "cup_us", "diced pepper", unknown, unknown}, {en, "cup_us", "pepper", 112.1, unknown},
		{en, "cup_us", "penne, cooked", unknown, unknown}, {en, "cup_us", "rice noodles, fresh", unknown, unknown},
		{en, "cup_us", "cookies", unknown, unknown}, {en, "cup_us", "ice cream", unknown, unknown}, {en, "cup_us", "butternut squash soup", unknown, unknown},
		{en, "cup_us", "onion, fried in butter", 150, 225},
		// Two foods have a weight only if it is the same.
		{en, "cup_us", "walnuts or chocolate chips", unknown, 170}, {en, "cup_us", "butter or margarine", 225, 225}, {en, "cup_us", "milk and water", 0, 0},
		{en, "cup_us", "flour and something", 120, 120}, {pl, "cup_us", "mąki i cukru", unknown, unknown}, {pl, "cup_us", "groszku cukrowego lub mąki", unknown, unknown},
		{en, "cup_us", "sugar or honey", unknown, 200}, {en, "cup_us", "kale or kale chips", unknown, unknown}, {en, "cup_us", "butter or green onions", unknown, 225}, {en, "cup_us", "sour cream and onion chips", unknown, unknown},
		{en, "cup_us", "white or brown sugar", 200, 200}, {en, "cup_us", "all-purpose or bread flour", 120, 120}, {en, "cup_us", "drained and rinsed chickpeas", 165, 165},
		{en, "cup_us", "melted and cooled butter", 225, 225}, {en, "cup_us", "peeled and diced carrots", 120, 120}, {en, "cup_us", "red or yellow onion", 150, 150},
		{en, "cup_us", "flour or more", 120, 120}, {pl, "cup_us", "obranej i startej marchwi", 120, unknown}, {pl, "cup_us", "masła lub margaryny", 225, unknown},
	} {
		typed, known := TypedCup(c.words, c.unit, c.name)
		if !known {
			typed = unknown
		}
		imported, known := Cup(c.words, c.unit, c.name)
		if !known {
			imported = unknown
		}
		if math.Abs(typed-c.typed) > 0.1 || imported != c.imports {
			t.Errorf("one %s of %s: %g g typed, %g g in an import; want %g and %g", c.unit, c.name, typed, imported, c.typed, c.imports)
		}
	}
}

// TestWeighedFoods: nobody knows what a cup of meat weighs, so no kind of cup
// has a weight. For calories the AI is asked, also about spoons, and only for
// the weight: what is in the food stays ours.
func TestWeighedFoods(t *testing.T) {
	for code, names := range map[string]string{
		"en": "ham, diced ham, kielbasa, bacon, chorizo, salami, chicken breast, ground beef, smoked salmon, hot dogs, puff pastry, brie",
		"pl": "szynka, szynki, kiełbasa, boczek, chorizo, salami, pierś z kurczaka, mięso mielone wołowe, łosoś wędzony, parówki, ciasto francuskie, brie",
	} {
		for name := range strings.SplitSeq(names, ", ") {
			if f := find(lang.Get(code), Key(name), unitML); f == nil || f.grams[unitML] != 0 {
				t.Errorf("%s: %s is %+v", code, name, f)
			}
			for _, unit := range []string{"cup_us", "cup_250"} {
				for how, cup := range map[string]func(*lang.Pack, string, string) (float64, bool){"typed": TypedCup, "imported": Cup} {
					if grams, known := cup(lang.Get(code), unit, name); known {
						t.Errorf("%s: one %s of %s, %s, weighs %g g", code, unit, name, how, grams)
					}
				}
			}
		}
	}
	for _, c := range []struct {
		language, name, unit string
		amount, grams        float64
	}{{"pl", "szynka", "cup_250", 1, 150}, {"pl", "boczek", "tbsp", 2, 18}, {"en", "ham", "ml", 480, 288}, {"en", "ground beef", "tbsp", 1, 9}} {
		r := recipe(nil, ing(c.name, c.unit, c.amount, ""))
		r.Language = c.language
		if e := estimate(r, nil); !slices.Equal(e.Unknown, []string{c.name}) || len(e.Lines) != 0 {
			t.Errorf("%s without an answer: %+v", c.name, e)
		}
		if needs := Missing([]store.UsedIngredient{{Language: c.language, Name: c.name, Unit: c.unit, HasAmount: true}}, nil); len(needs) != 1 || needs[0].Unit != unitML {
			t.Errorf("%s: the AI is asked about %+v", c.name, needs)
		}
		key := store.FoodKey{Language: c.language, Name: Key(c.name), Unit: unitML}
		e := estimate(r, Foods{key: {FoodKey: key, Known: true, Kcal: 999, Grams: 0.6, Model: "test"}})
		if own := find(lang.Get(c.language), key.Name, unitG); len(e.Lines) != 1 || !near(e.Lines[0].Grams, c.grams) || !near(e.Lines[0].Kcal, c.grams*own.values.Kcal/100) {
			t.Errorf("%s with an answer: %+v", c.name, e)
		}
	}
	// These are crumbled into spoons.
	for name, want := range map[string]float64{"świeże drożdże": 10.5, "kostka rosołowa": 13.5} {
		if e := estimate(recipe(nil, ing(name, "tbsp", 1, "")), nil); len(e.Lines) != 1 || !near(e.Lines[0].Grams, want) {
			t.Errorf("a spoon of %s: %+v", name, e)
		}
	}
	// Those that are 1 for another reason still count.
	if grams, known := Cup(lang.Get("en"), "cup_250", "water"); !known || grams != 0 {
		t.Errorf("water: %g %v", grams, known)
	}
}

// TestPolishForms: a typed line has the form after an amount, an import the
// basic one. Both weigh the same.
func TestPolishForms(t *testing.T) {
	pl, tested := lang.Get("pl"), map[string]bool{}
	for key, names := range map[string]string{
		"milk_powder": "mleko w proszku, mleka w proszku", "peanut_butter": "masło orzechowe, masła orzechowego", "condensed_milk": "mleko skondensowane, mleka skondensowanego",
		"milk": "mleko, mleka, mleczko kokosowe, mleczka kokosowego", "water": "woda, wody", "stock": "bulion, bulionu, rosół, rosołu, wywar, wywaru", "oil": "olej, oleju, oliwa, oliwy",
		"cream": "śmietanka 30%, śmietanki 30%", "buttermilk": "maślanka, maślanki", "kefir": "kefir, kefiru", "juice": "sok z cytryny, soku z cytryny", "wine": "wino białe, wina białego",
		"beer": "piwo, piwa", "vinegar": "ocet, octu", "soy_sauce": "sos sojowy, sosu sojowego", "passata": "passata, passaty",
		"almond_flour": "mąka migdałowa, mąki migdałowej", "coconut_flour": "mąka kokosowa, mąki kokosowej", "potato_starch": "mąka ziemniaczana, mąki ziemniaczanej",
		"corn_starch": "skrobia kukurydziana, skrobi kukurydzianej", "flour": "mąka, mąki, mąka pszenna, mąki pszennej, mąka żytnia, mąki żytniej, mąka ryżowa, mąki ryżowej",
		"powdered_sugar": "cukier puder, cukru pudru", "sugar": "cukier, cukru, cukier brązowy, cukru brązowego", "honey": "miód, miodu", "syrup": "syrop klonowy, syropu klonowego",
		"butter": "masło, masła, masło migdałowe, masła migdałowego, margaryna, margaryny", "lard": "smalec, smalcu", "rice": "ryż, ryżu", "semolina": "kasza manna, kaszy manny",
		"groats": "kasza gryczana, kaszy gryczanej", "quinoa": "quinoa, quinoi, komosa biała, komosy białej", "couscous": "kuskus, kuskusu", "oats": "płatki owsiane, płatków owsianych",
		"corn_flakes": "płatki kukurydziane, płatków kukurydzianych", "breadcrumbs": "bułka tarta, bułki tartej", "panko": "panko", "cocoa": "kakao",
		"shredded_coconut": "wiórki kokosowe, wiórków kokosowych", "nuts": "orzechy włoskie, orzechów włoskich", "almonds": "migdały, migdałów", "raisins": "rodzynki, rodzynek",
		"cranberries": "żurawina, żurawiny", "chocolate": "czekolada gorzka, czekolady gorzkiej", "yogurt": "jogurt naturalny, jogurtu naturalnego", "sour_cream": "śmietana 18%, śmietany 18%",
		"mayonnaise": "majonez, majonezu", "ketchup": "ketchup, ketchupu", "cream_cheese": "serek śmietankowy, serka śmietankowego", "curd_cheese": "twaróg, twarogu",
		"ricotta": "ricotta, ricotty", "parmesan": "parmezan, parmezanu", "cheese": "ser cheddar, sera cheddar, mozzarella, mozzarelli, cheddar, cheddara",
		"blueberries": "borówki, borówek, jagody, jagód", "raspberries": "maliny, malin", "strawberries": "truskawki, truskawek", "corn": "kukurydza, kukurydzy",
		"peas": "groszek, groszku", "chickpeas": "ciecierzyca, ciecierzycy", "lentils": "soczewica, soczewicy", "beans": "fasola, fasoli", "spinach": "szpinak, szpinaku",
		"kale": "jarmuż, jarmużu", "onion": "cebula, cebuli", "carrot": "marchew, marchwi, marchewka, marchewki", "mushrooms": "pieczarki, pieczarek",
	} {
		tested[key] = true
		for i, name := range strings.Split(names, ", ") {
			if got, known := TypedCup(pl, "cup_us", name); !known || got != usCups[key] {
				t.Errorf("a typed cup of %s: %g g %v, want %g", name, got, known, usCups[key])
			}
			if i%2 == 0 {
				if got, known := Cup(pl, "cup_us", name); !known || got != usCups[key] {
					t.Errorf("an imported cup of %s: %g g %v, want %g", name, got, known, usCups[key])
				}
			}
		}
	}
	for key := range usCups {
		if !tested[key] {
			t.Errorf("%s has no test", key)
		}
	}
	// In a basic name, the other form belongs to another food.
	if _, known := Cup(pl, "cup_us", "kluski z mąki"); known {
		t.Error("an import takes dumplings for flour")
	}
}

// TestOtherPolishFoods: words that only begin like a food in the table of US
// cups. Typed lines still find what foods.txt knows of them, such as pasta.
func TestOtherPolishFoods(t *testing.T) {
	pl := lang.Get("pl")
	const liquid, unknown, never = 0, -1, -2 // imports never have this form
	for name, want := range map[string]struct{ typed, imports float64 }{
		"makaron": {108, unknown}, "makaronu": {108, unknown}, "makaron ryżowy": {96, unknown}, "makaron kukurydziany": {unknown, unknown}, "makaron penne": {108, unknown},
		"mąka": {120, 120}, "mąka pszenna do makaronu": {120, 120}, "mąka, najlepiej tortowa": {120, 120}, "mąka ryżowa": {120, 120}, "mąka migdałowa": {100, 100}, "Mąka ziemniaczana": {160, 160},
		"winogrona": {153.12, unknown}, "winogron": {153.12, unknown}, "wino białe": {liquid, liquid}, "wina": {liquid, unknown}, "sok z winogron": {liquid, liquid},
		"komosa ryżowa": {170, 170}, "komosy ryżowej": {170, never}, "ryż": {190, 190}, "ryż basmati": {190, 190},
		"maślaki": {unknown, unknown}, "maślaków": {unknown, unknown}, "masło": {225, 225}, "masła": {225, unknown}, "maślanka": {liquid, liquid}, "masła orzechowego": {250, never},
		"dżemu z borówek": {unknown, unknown}, "dżem z truskawek": {unknown, unknown}, "dżem z jagód": {unknown, unknown}, "dżem malinowy": {324, unknown}, "dżemu truskawkowego": {324, unknown}, "dżem żurawinowy": {unknown, unknown},
		"konfitura malinowa": {324, unknown}, "konfitura truskawkowa": {324, unknown}, "konfitury z malin": {unknown, unknown}, "powidła z malin": {unknown, unknown}, "powidła śliwkowe": {324, unknown},
		"borówki": {150, 150}, "truskawek": {150, unknown}, "maliny": {125, 125}, "żurawina suszona": {120, 120},
		"zupy z soczewicy": {unknown, unknown}, "zupa z soczewicą": {unknown, unknown}, "soczewicy": {190, unknown}, "czerwona soczewica": {190, 190},
		"fasoli szparagowej": {unknown, unknown}, "fasola szparagowa": {unknown, unknown}, "fasolki szparagowej": {101.52, unknown}, "fasola biała": {180, 180}, "fasoli": {180, unknown},
		"groszku cukrowego": {unknown, unknown}, "groszek ptysiowy": {unknown, unknown}, "groszku ptysiowego": {unknown, unknown}, "groszek zielony": {145, 145}, "groszku": {145, unknown},
	} {
		for how, c := range map[string]struct {
			cup  func(*lang.Pack, string, string) (float64, bool)
			want float64
		}{"typed": {TypedCup, want.typed}, "imported": {Cup, want.imports}} {
			got, known := c.cup(pl, "cup_us", name)
			if !known {
				got = unknown
			}
			if c.want != never && math.Abs(got-c.want) > 0.1 {
				t.Errorf("a cup of %s, %s: %g g, want %g", name, how, got, c.want)
			}
		}
	}
}

// TestCupNames: the names in the folders and the weights here belong together.
func TestCupNames(t *testing.T) {
	for _, code := range lang.Codes() {
		used := map[string]bool{}
		for _, cup := range lang.Get(code).Cups {
			used[cup.Key] = true
			if cup.Key == "-" {
				continue // another food
			}
			if _, ok := usCups[cup.Key]; !ok {
				t.Errorf("%s: no weight for %s", code, cup.Key)
			}
			for _, word := range cup.Name {
				if word = strings.TrimSuffix(word, "."); Key(word) != word {
					t.Errorf("%s: %q can't fit a folded name", code, word)
				}
			}
		}
		for key := range usCups {
			if !used[key] {
				t.Errorf("%s: no name for %s", code, key)
			}
		}
	}
	for _, row := range []string{"flour", "flour | heavy", "flour | 0", "flour | -1"} {
		if _, err := readCups(row); err == nil {
			t.Errorf("%q was read", row)
		}
	}
}

// TestLiquids: both tables agree on what is measured in millilitres.
func TestLiquids(t *testing.T) {
	for _, name := range []string{"mleko", "mleko kokosowe", "woda", "bulion", "rosół", "olej", "olej kokosowy", "oliwa", "śmietanka", "maślanka", "kefir", "sok z cytryny",
		"wino białe", "piwo", "ocet", "sos sojowy", "passata", "mąka", "cukier", "miód", "masło", "śmietana", "jogurt", "mleko skondensowane", "mleko w proszku", "majonez", "ketchup"} {
		us, a := Cup(lang.Get("pl"), "cup_us", name)
		own, b := Cup(lang.Get("pl"), "cup_250", name)
		if !a || !b || (us == 0) != (own == 0) {
			t.Errorf("%s: %g g %v in a US cup, %g g %v in a szklanka", name, us, a, own, b)
		}
	}
}

// TestSourceOfWeights: each weight of a szklanka that is not the USDA's names
// its source in the line above.
func TestSourceOfWeights(t *testing.T) {
	rows, count := strings.Split(foodsText, "\n"), 0
	for i, row := range rows {
		if !strings.HasPrefix(row, "#") && strings.Contains(row, "cup_250=") {
			count++
			if above := rows[i-1]; !strings.HasPrefix(above, "#") || !strings.Contains(above, "https://") {
				t.Errorf("%s has no source", row)
			}
		}
	}
	if count == 0 {
		t.Error("no such weights")
	}
}

// TestCaloriesOfCups: a szklanka counts with the weight that the page shows. For
// most foods that is what it always was: the USDA's grams in 1 ml.
func TestCaloriesOfCups(t *testing.T) {
	for _, c := range []struct {
		language, name, unit string
		amount               float64
		remark               string
		grams, kcal          float64
	}{
		{"pl", "mąki", "cup_250", 2, "", 300, 1092}, {"pl", "mąki pełnoziarnistej", "cup_250", 1, "", 140, 476}, {"pl", "mąki żytniej", "cup_250", 1, "", 130, 453.7},
		{"pl", "mąki ryżowej", "cup_250", 1, "", 150, 549}, {"en", "flour", "cup_250", 2, "", 300, 1092},
		// As in version 1.3.0.
		{"pl", "mleka", "cup_250", 2, "", 515, 314.15}, {"pl", "cukru", "cup_250", 2, "", 422.5, 1635.075}, {"pl", "masła", "cup_250", 0.5, "", 120, 860.4}, {"pl", "mąki", "tbsp", 2, "", 15.84, 57.6576},
		{"pl", "mąki", "g", 240, "2 szklanki amerykańskie", 240, 873.6}, {"pl", "mąki", "ml", 500, "", 264, 960.96},
		// What the recipe says itself is on the page as well.
		{"pl", "mąki", "cup_250", 2, "250 g", 250, 910}, {"pl", "mąki", "cup_250", 2, "przesiana", 300, 1092}, {"pl", "mąki", "cup_250", 2, "250 ml", 300, 1092},
	} {
		i := ing("", c.unit, c.amount, "")
		i.NameAfterAmount, i.Remark = c.name, c.remark
		r := recipe(nil, i)
		r.Language = c.language
		if e := estimate(r, nil); len(e.Lines) != 1 || !near(e.Lines[0].Grams, c.grams) || !near(e.Lines[0].Kcal, c.kcal) {
			t.Errorf("%g %s %s (%s): %+v, want %g g, %g kcal", c.amount, c.unit, c.name, c.remark, e.Lines, c.grams, c.kcal)
		}
	}
	// The AI knows a food that the table lacks, and the recipe its weight.
	i := ing("ostropest", "cup_250", 1, "")
	i.Remark = "120 g"
	key := store.FoodKey{Language: "pl", Name: "ostropest", Unit: unitML}
	if e := estimate(recipe(nil, i), Foods{key: {FoodKey: key, Known: true, Kcal: 100, Grams: 0.6, Model: "test"}}); len(e.Lines) != 1 || !near(e.Lines[0].Grams, 120) {
		t.Errorf("%+v", e.Lines)
	}
}
