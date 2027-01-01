package nutrition

import (
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/TZdybel/dogear/internal/ai"
	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/lang"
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
	}
}

// TestFoodNames: the names in the folders and the values here belong together,
// and each name finds its own food.
func TestFoodNames(t *testing.T) {
	for _, code := range lang.Codes() {
		words := lang.Get(code)
		named := map[string]bool{}
		for _, f := range words.Foods {
			named[f.Key] = true
			if f.Key != "-" && table[f.Key] == nil {
				t.Errorf("%s: %s is not in the table", code, f.Key)
			}
			if f.Unit != "" && f.Unit != unitG && f.Unit != unitML && !ingredient.Known(f.Unit) {
				t.Errorf("%s: %s has a name for the unit %q", code, f.Key, f.Unit)
			}
			required := 0
			for _, w := range f.Words {
				if !w.Optional && !w.Not {
					required++
				}
				foldedWords(t, code, w)
			}
			if required == 0 {
				t.Errorf("%s: a name of %s without a required word fits everything", code, f.Key)
			}
			for _, name := range spelled(f) {
				own := strings.TrimPrefix(f.Key, "-")
				if other := takenFor[name]; code == "pl" && other != "" {
					own = other
				}
				if got := words.Food(name, f.Unit, ""); got != own {
					t.Errorf("%s: %q is %q, want %q", code, name, got, own)
				}
				back := strings.Fields(name)
				slices.Reverse(back)
				if got := words.Food(strings.Join(back, " "), f.Unit, ""); own != "" && got != own && got != "" {
					t.Errorf("%s: %q is %q backwards, want %q or nothing", code, name, got, own)
				}
			}
		}
		foldedWords(t, code, words.Harmless)
		for key := range table {
			if !named[key] {
				t.Errorf("%s: %s has no name", code, key)
			}
		}
	}
}

// takenFor are names in the Polish table that another food has as well, and
// rightly so: "cytryna, sok" is juice.
var takenFor = map[string]string{"cytryn sok": "lemon_juice", "cytryn soku": "lemon_juice", "pomarancz sok": "orange_juice", "pomarancz soku": "orange_juice"}

func foldedWords(t *testing.T, code string, w lang.FoodWord) {
	t.Helper()
	for _, form := range w.Forms {
		if start := strings.TrimSuffix(form, "*"); start != "#" && Key(start) != start || start == "" {
			t.Errorf("%s: %q can't fit a folded name", code, form)
		}
	}
}

// spelled writes a name in each form of each word, with none and with every
// one of the words that may be missing.
func spelled(f lang.FoodName) []string {
	var out []string
	for with := -1; with < len(f.Words); with++ {
		if with >= 0 && !f.Words[with].Optional {
			continue
		}
		names := []string{""}
		for i, w := range f.Words {
			if w.Not || w.Optional && i != with {
				continue
			}
			var longer []string
			for _, name := range names {
				for _, form := range w.Forms {
					longer = append(longer, strings.TrimSpace(name+" "+strings.NewReplacer("*", "", "#", "2").Replace(form)))
				}
			}
			names = longer
		}
		out = append(out, names...)
	}
	return out
}

func TestReadTableErrors(t *testing.T) {
	for _, row := range []string{"a | 1 | 1 2 3 4 5 | 1", "a | 1 | 1 2 3 4 | 1 |", "a | 1 | x 2 3 4 5 | 1 |", "a | 1 | 1 2 3 4 5 | 1 | piece=x", "a | 1 | 1 2 3 4 5 | 1 |\na | 2 | 1 2 3 4 5 | 1 |"} {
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
		"boczek": "168277", "masło niesolone": "173410", "masła 82%": "173410", "mąka pszenna typ 650 lub 550": "169761", "mąka żytnia typ 720": "168886", "śmietany 18%": "171257", "18% śmietana": "171257", "czekolady gorzkiej": "170273", "czekolada mleczna": "167587",
		"kakao bez cukru": "169593", "budyń waniliowy bez cukru": "169609", "jogurt grecki 0%": "", "mleko 0,5%": "", "wołowina mielona 5% tłuszczu": "", "czekolada": "", "mąka lub cukier": "", "świeży boczek": "167812", "łosoś": "175167", "łososia wędzonego": "173687", "ciecierzyca": "173800",
	} {
		got := ""
		if f := find(lang.Get("pl"), Key(name), unitG); f != nil {
			got = f.number
		}
		if got != want {
			t.Errorf("%s is %q, want %q", name, got, want)
		}
	}
}

// TestSimilarPolishNames: words that begin like a food and are another one, and
// parts that don't weigh what the whole does.
func TestSimilarPolishNames(t *testing.T) {
	for want, names := range map[string]string{
		"oyster_mushroom": "boczniak, boczniaki, boczniaków, świeże boczniaki", "bacon": "boczek, boczku, boczki, wędzony boczek", "pork_belly": "świeży boczek, surowego świeżego boczku",
		"cherry_tomato": "pomidorki, pomidorków, pomidorek, małe pomidorki, pomidorki koktajlowe, pomidorki malinowe", "tomato": "pomidor, pomidory, pomidorów, pomidory malinowe",
		"baguette": "bagietka, bagietki, bagietka pszenna", "wheat_roll": "kajzerka, bułka, ciabatta", "lettuce_leaf": "liść sałaty, liście sałaty", "romaine_lettuce": "sałata, sałaty, sałata rzymska",
		"fresh_yeast": "drożdże, drożdży", "pasta": "makaron, makaronu", "onion": "cebula, cebulka", "potato": "kartofle", "egg": "jajko, jajeczka", "vegetable_broth": "bulion", "chicken_broth": "bulion drobiowy", "bouillon_cube": "bulion w kostce",
		"puff_pastry": "ciasto francuskie", "asparagus": "szparagi, zielone szparagi", "green_beans": "fasolka szparagowa, fasolka szparagówka", "espresso": "kawa, kawy", "blueberries": "jagody", "cinnamon": "cynamon", "herring": "śledzie", "milk_chocolate": "czekolada mleczna",
		"pomegranate": "granat, pestki granatu",
		"": `boczniaki wędzone, drożdżówka, drożdżówek, makaroniki, cebularz, kartoflanka, jajecznica, jaglanka, bulionetka, bulionetka drobiowa, bulionetka warzywna, ciastka francuskie, sałatka, świeża sałatka, mix sałatek, sałatek, szparagówka, zielona szparagówka,
			kawior, jagodzianki, cynamonki, kardamonki, śledziona, czekoladki mleczne, pomidorówka, miętówki, miętus, cytrynówka, imbirówka, malinówka, pieprzówka, pomarańczówka`,
	} {
		for name := range strings.SplitSeq(names, ",") {
			if got := lang.Get("pl").Food(Key(name), unitG, ""); got != want {
				t.Errorf("%s is %q, want %q", strings.TrimSpace(name), got, want)
			}
		}
	}
	for name, want := range map[string]float64{"bagietka": 250, "kajzerka": 60, "sałata": 250, "liście sałaty": 10, "pomidorki": 15, "pomidory": 150, "granat": 200, "pestki granatu": 0} {
		grams := 0.0
		if e := estimate(recipe(nil, ing(name, "", 1, "")), nil); len(e.Lines) > 0 {
			grams = e.Lines[0].Grams
		}
		if grams != want {
			t.Errorf("one %s weighs %g g, want %g", name, grams, want)
		}
	}
}

// TestTurkey: a counted fillet is a portion, and a breast the whole piece. By
// weight, both are the same meat.
func TestTurkey(t *testing.T) {
	for _, c := range []struct {
		language, names string
		grams           float64
	}{
		{"pl", "pierś z indyka, piersi z indyka, pierś indyka, pierś indycza", 800},
		{"pl", "filet z indyka, filety z indyka, filet z piersi indyka, filety z piersi indyka", 200},
		{"en", "turkey breast, turkey breasts, boneless skinless turkey breast", 800},
		{"en", "turkey breast fillet, turkey breast fillets, turkey fillet, turkey fillets, skinless turkey breast fillets, fillet of turkey breast, fillets of turkey", 200},
	} {
		for name := range strings.SplitSeq(c.names, ", ") {
			r := recipe(nil, ing(name, "", 2, ""), ing(name, "g", 500, ""))
			r.Language = c.language
			e := estimate(r, nil)
			if len(e.Lines) != 2 || !near(e.Lines[0].Grams, 2*c.grams) || !near(e.Lines[0].Kcal, 2*c.grams*1.14) || !near(e.Lines[1].Kcal, 570) {
				t.Errorf("%s: %+v, want %g g each", name, e.Lines, c.grams)
			}
		}
	}
}

// TestPolishWordsThatMatter: as in English, a word that changes nothing in one
// food makes another one of the next.
func TestPolishWordsThatMatter(t *testing.T) {
	pl := lang.Get("pl")
	for want, names := range map[string]string{
		"": `zimny ryż, zimnego ryżu, ciepły ryż, ugotowany ryż, wczorajszy ryż, zimny brązowy ryż, zimny makaron, ciepły makaron, zimne spaghetti, zimna kasza gryczana, ciepła kasza jaglana, zimny kuskus, zimna quinoa, ugotowana soczewica, ciepła czerwona soczewica,
			zimna biała fasola, zimne ziemniaki, świeży makaron, świeżego makaronu, świeży makaron jajeczny, świeży makaron spaghetti, świeże tagliatelle, świeży makaron ryżowy, świeża bułka tarta, świeże oregano, świeży majeranek, świeża kurkuma, posiekany rozmaryn, posiekany tymianek,
			pokrojony pieprz, świeża słodka papryka, słodka papryka pokrojona, pokrojona papryka słodka, duża słodka papryka, pokrojone chili, jajko + 1 żółtko, 2 jajka i 1 żółtko, jajka + 2 białka, małe kulki mozzarelli, świeża szynka, świeży chrzan`,
		"rice": "ryż, biały ryż, ryż basmati", "pasta": "makaron, suchy makaron, makaron spaghetti, spaghetti", "egg_noodles": "makaron jajeczny", "buckwheat": "kasza gryczana", "lentils": "soczewica, zielona soczewica", "chickpeas": "ugotowana ciecierzyca, zimna ciecierzyca z puszki",
		"butter": "zimne masło, miękkie masło", "whole_milk": "ciepłe mleko", "water": "zimna woda, gotowana woda, woda po gotowaniu makaronu", "potato": "ziemniaki, młode ziemniaki, obrane ziemniaki",
		"black_pepper": "pieprz, świeżo mielony pieprz, grubo mielony pieprz", "paprika": "słodka papryka, papryka słodka mielona, mielona papryka ostra", "chili_powder": "chili, płatki chili, chili mielone", "breadcrumbs": "bułka tarta",
		"oregano": "oregano, suszone oregano", "thyme": "tymianek, suszony tymianek", "rosemary": "rozmaryn", "fresh_rosemary": "świeży rozmaryn, świeżo posiekany rozmaryn", "fresh_thyme": "świeży tymianek",
		"egg": "jajko, 2 duże jajka", "egg_yolk": "żółtko, żółtka z 2 jajek, żółtko 1 jajka, żółtka jajek, żółtko kurze", "egg_white": "białko, białka z 3 jajek, białko jajka", "lemon_juice": "sok z 1 cytryny",
		"mozzarella": "mozzarella, kulka mozzarelli, duża kulka mozzarelli, mała mozzarella", "ham": "szynka, szynka gotowana", "wheat_flour": "mąka pszenna typ 500, mąka typ 450 tortowa",
	} {
		for name := range strings.SplitSeq(names, ",") {
			if got := pl.Food(Key(name), unitG, ""); got != want {
				t.Errorf("%s is %q, want %q", strings.TrimSpace(name), got, want)
			}
		}
	}
	// "2 słodkie papryki" are vegetables, and "1 chili" is one as well.
	for name, want := range map[string]string{"słodkie papryki": "", "chili": "chili_pepper", "czerwone papryki": "red_bell_pepper"} {
		if got := pl.Food(Key(name), unitPiece, ""); got != want {
			t.Errorf("one %s is %q, want %q", name, got, want)
		}
	}
	if grams, known := TypedCup(pl, "cup_us", "makaronu, ugotowanego"); known {
		t.Errorf("a cup of cooked pasta weighs %g g", grams)
	}
}

// TestFindEnglish: American names, British ones for the same food, and names
// that only look like one of them.
func TestFindEnglish(t *testing.T) {
	for want, names := range map[string]string{
		"butter": "butter; unsalted butter; cold unsalted butter; butter, softened; butter, plus more for greasing", "peanut_butter": "peanut butter; creamy peanut butter",
		"cream_cheese": "cream cheese; cream cheese, softened", "sour_cream": "sour cream; 18% sour cream", "light_sour_cream": "12% sour cream", "whipping_cream": "30% cream; 30% whipping cream", "dark_chocolate": "dark chocolate; 70% dark chocolate", "heavy_cream": "heavy cream; heavy whipping cream; 36% heavy cream; 36% cream", "rye_flour": "rye flour, type 720; type 720 rye flour", "half_and_half": "half-and-half; half and half",
		"whole_milk": "milk; whole milk; warm milk", "reduced_fat_milk": "2% milk", "coconut_milk": "coconut milk; full-fat coconut milk; can: coconut milk", "buttermilk": "buttermilk", "milk_chocolate": "milk chocolate; chopped milk chocolate",
		"wheat_flour": "flour; all-purpose flour; all purpose flour; plain flour; strong white bread flour; 00 flour; type 550 flour", "whole_wheat_flour": "whole wheat flour; wholemeal flour", "flour_tortilla": "flour tortillas",
		"corn": "corn; sweet corn; ears of corn; corn on the cob", "canned_corn": "canned corn; can: corn", "corn_starch": "cornstarch; corn starch; cornflour", "corn_flour": "corn flour",
		"rice": "rice; long-grain white rice", "white_vinegar": "vinegar; rice vinegar", "wine_vinegar": "white wine vinegar", "white_wine": "dry white wine", "rice_noodles": "rice noodles", "rice_flour": "rice flour",
		"sugar": "sugar; granulated sugar; caster sugar", "powdered_sugar": "powdered sugar; confectioners' sugar; icing sugar", "brown_sugar": "packed light brown sugar",
		"egg": "egg; eggs; large eggs; an egg", "egg_yolk": "egg yolks; yolk", "egg_noodles": "egg noodles", "eggplant": "eggplant; aubergine",
		"black_pepper": "pepper; black pepper; freshly ground black pepper; black peppercorns", "red_bell_pepper": "bell pepper; red bell peppers; red peppers", "green_bell_pepper": "green bell pepper",
		"cayenne": "cayenne pepper; ground red pepper", "chili_powder": "chili powder; red pepper flakes; chilli flakes", "chili_pepper": "red chilies; piece: chili",
		"cilantro": "cilantro; fresh coriander; coriander leaves", "ground_coriander": "ground coriander; coriander seeds",
		"onion": "onion; yellow onions; small onion, diced", "green_onion": "green onions; scallions; spring onions", "onion_powder": "onion powder",
		"garlic": "garlic; garlic cloves; cloves of garlic", "cloves": "whole cloves; ground cloves", "garlic_powder": "garlic powder",
		"ground_beef": "ground beef; minced beef; beef mince; beef, minced", "beef": "beef; stewing beef", "chicken_breast": "boneless, skinless chicken breasts", "chicken_thigh": "chicken thighs", "skinless_chicken_thigh": "boneless skinless chicken thighs",
		"chicken_broth": "chicken stock; low-sodium chicken broth; beef broth", "vegetable_broth": "vegetable broth; stock", "bouillon_cube": "stock cube; beef bouillon cubes",
		"tomato": "tomatoes; 2 tomatoes, chopped", "canned_tomatoes": "crushed tomatoes; can: tomatoes; can: diced tomatoes", "tomato_paste": "tomato paste",
		"zucchini": "zucchini; courgettes", "arugula": "arugula; rocket", "shrimp": "large shrimp; prawns", "pasta": "pasta; dried spaghetti; penne pasta", "water": "warm water; reserved pasta water",
		"olive_oil": "olive oil; extra-virgin olive oil", "canola_oil": "vegetable oil; oil for frying", "green_olives": "olives", "pumpkin": "pumpkin; piece: pumpkin", "pumpkin_seeds": "pumpkin seeds",
		"thyme": "thyme; dried thyme", "fresh_thyme": "fresh thyme; thyme, fresh", "lemon_juice": "lemon juice; juice of 1 lemon", "lemon_zest": "zest of 1 lemon", "baking_soda": "baking soda; bicarbonate of soda",
		"almonds": "almonds", "sliced_almonds": "sliced almonds; almonds, sliced", "peas": "frozen peas", "chickpeas": "chickpeas; chick peas", "cocoa": "unsweetened cocoa powder", "broccoli": "broccoli florets", "romaine_lettuce": "lettuce; romaine lettuce", "lettuce_leaf": "lettuce leaves; romaine leaves", "baguette": "baguette; piece: baguette", "wheat_roll": "ciabatta rolls",
		"": `10% cream; 0% Greek yogurt; 5% fat ground beef; lean ground beef; butter lettuce; butter beans; butter chicken; almond butter; cocoa butter; butter or margarine; ice cream; whipped cream; cream; double cream; coconut cream; cream of tartar; cream of mushroom soup; whipped cream cheese;
			chocolate milk; oat milk; skim milk; powdered milk; light coconut milk; rice pudding; cooked rice; rice paper; rice wine; wild rice; cauliflower rice;
			piece: pepper; roasted red peppers; lemon pepper; pepper jack cheese; pepperoni; salt and pepper; chili; chili beans; corn syrup; corn chips; cornmeal; baby corn; corned beef; creamed corn; corn tortillas;
			split peas; snow peas; sugar snap peas; black-eyed peas; can: peas; can: milk; can: sliced mushrooms; can: ham; peanut oil; oil spray; olive tapenade; fish stock; stock pot; chicken bouillon powder; self-rising flour; almond flour;
			coriander; garlic bread; garlic salt; roasted garlic; black garlic; fried onions; caramelized onions; pearl onions; ramen noodles; fresh pasta; pasta, fresh; cooked pasta; pasta sauce; spaghetti squash; fresh oregano; fresh breadcrumbs;
			chicken; cooked chicken; shredded chicken; chicken breast, cooked and shredded; lean ground beef; ground beef and pork; roast beef; pork; pork chops; piece: pork loin; cooked bacon; fresh ham; canned tuna; tuna;
			diced tomatoes; piece: pomegranate seeds; tomato sauce; tomato soup; sun-dried tomato pesto; potato chips; mashed potatoes; baby carrots; cooked spinach; kale chips; can: pumpkin; pumpkin puree; pumpkin pie spice; piece: broccoli florets;
			piece: french bread; egg wash; duck eggs; sugar cookies; brown sugar substitute; vanilla sugar; vanilla ice cream; juice oranges; lemon juice and zest; dried mango; water chestnuts; coconut water; hot cocoa mix; yeast; nutritional yeast; shredded coconut; white beans`,
	} {
		for name := range strings.SplitSeq(names, ";") {
			unit, bare, only := strings.Cut(strings.TrimSpace(name), ": ")
			if !only {
				unit, bare = unitG, unit
			}
			if got := lang.Get("en").Food(Key(bare), unit, ""); got != want {
				t.Errorf("%s is %q, want %q", strings.TrimSpace(name), got, want)
			}
		}
	}
}

// TestWordsThatMatter: a word that changes nothing in one food makes another
// one of the next, wherever it stands.
func TestWordsThatMatter(t *testing.T) {
	en := lang.Get("en")
	for _, c := range []struct{ words, other, same string }{
		{"diced, chopped, sliced, minced, large, small, fresh", "pepper, cloves, paprika", "onion, red bell pepper, garlic"},
		{"chopped, minced, fresh", "oregano, marjoram, rosemary, thyme, turmeric", "parsley, basil, dill"},
		{"cold, warm, chilled, leftover, cooked", "rice, long-grain white rice, brown rice, pasta, penne, whole wheat pasta, egg noodles, rice noodles, quinoa, couscous, bulgur, lentils, red lentils, potatoes, chicken breast", ""},
		{"cold, warm, chilled", "millet, buckwheat, pearl barley, oats, beef, salmon", "butter, unsalted butter, water, milk, whole milk, heavy cream, chicken stock"},
		{"drained", "pasta, lentils, corn, tomatoes, spinach, yogurt, bacon", "chickpeas, kidney beans, canned corn, tuna in water, capers, feta"},
		{"fresh", "pasta, short pasta, pasta shells, elbow macaroni, spaghetti, penne pasta, lasagna sheets, whole wheat pasta, whole-wheat spaghetti, egg noodles, wide egg noodles, rice noodles, wide rice noodles, flat rice noodles, thin rice noodles, rice vermicelli, breadcrumbs, plain breadcrumbs, fine breadcrumbs, bread crumbs, ham, bacon, chorizo, lentils, dates",
			"mozzarella, salmon, spinach, corn, parsley, ground beef"},
		{"serving", "", "bread, butter, parmesan"},
	} {
		for word := range strings.SplitSeq(c.words, ", ") {
			for _, list := range []struct {
				names string
				same  bool
			}{{c.other, false}, {c.same, true}} {
				if list.names == "" {
					continue
				}
				for name := range strings.SplitSeq(list.names, ", ") {
					want := ""
					if list.same || word == "fresh" && (name == "rosemary" || name == "thyme") {
						want = en.Food(Key(name), unitG, "")
						if !list.same {
							want = "fresh_" + name
						} else if want == "" {
							t.Errorf("%s is no food", name)
						}
					} else if en.Food(Key(name), unitG, "") == "" {
						t.Errorf("%s is no food", name)
					}
					spellings := []string{word + " " + name, name + " " + word}
					if first, rest, more := strings.Cut(name, " "); more && !list.same {
						spellings = append(spellings, first+" "+word+" "+rest)
					}
					for _, s := range spellings {
						if got := en.Food(Key(s), unitG, ""); got != want {
							t.Errorf("%s is %q, want %q", s, got, want)
						}
					}
				}
			}
		}
	}
	// Two foods in one name, and numbers and words that don't make two of one.
	for name, want := range map[string]string{
		"egg plus 1 yolk": "", "large egg plus 1 large egg yolk": "", "egg + 1 yolk": "", "eggs, 2 yolks": "", "egg plus 1 white": "", "eggs plus extra yolk": "", "eggs plus more yolks": "", "lemon plus zest": "", "chicken stock, 1 cube": "", "butter plus 2 tbsp": "",
		"flour, plus more for dusting": "wheat_flour", "flour, plus extra": "wheat_flour", "flour, plus more": "wheat_flour", "juice of 2 lemons": "lemon_juice", "juice from 1 large lemon": "lemon_juice", "zest of 1 lemon": "lemon_zest", "egg yolk": "egg_yolk",
		"small mozzarella balls": "", "mozzarella balls": "mozzarella", "extra-sharp cheddar": "cheddar", "extra sharp cheddar cheese": "cheddar", "beef stew": "", "beef stew meat": "beef", "beef for stew": "beef", "ripe olives": "black_olives", "olives": "green_olives",
		"rice, for serving": "", "grated lemon": "", "grated lemon zest": "lemon_zest", "rice, at room temperature": "", "butter, at room temperature": "butter", "freshly ground black pepper": "black_pepper", "fresh ground pepper": "black_pepper", "ground cloves": "cloves", "sugar cane": "", "cane sugar": "sugar",
	} {
		if got := en.Food(Key(name), unitG, ""); got != want {
			t.Errorf("%s is %q, want %q", name, got, want)
		}
	}
}

// TestEnglishRecipe: calories need no AI and are those of the same recipe in
// Polish.
func TestEnglishRecipe(t *testing.T) {
	pl := estimate(recipe(ptr(8), ing("mąka pszenna", "g", 240, ""), ing("jajko", "", 2, ""), ing("cukier", "cup_250", 0.5, ""), ing("masło", "g", 115, ""), ing("mleko", "tbsp", 2, "")), nil)
	r := recipe(ptr(8), ing("all-purpose flour", "g", 240, ""), ing("large eggs", "", 2, ""), ing("sugar", "cup_250", 0.5, ""), ing("unsalted butter", "g", 115, ""), ing("milk", "tbsp", 2, ""))
	r.Language = "en"
	en := estimate(r, nil)
	if !en.Enough || len(en.Lines) != 5 || len(en.Unknown)+len(en.Skipped) != 0 || en.Total.Kcal < 250 || math.Abs(en.Total.Kcal-pl.Total.Kcal) > pl.Total.Kcal/50 {
		t.Errorf("%+v\nin Polish %+v", en, pl)
	}
	for _, l := range en.Lines {
		if l.AI {
			t.Errorf("the AI gave %+v", l)
		}
	}
}

// TestPacks: the table has the packs of Polish shops. An American one has
// another size, which the AI knows. What is in the food stays ours.
func TestPacks(t *testing.T) {
	if e := estimate(recipe(nil, ing("serek śmietankowy", "pack", 1, "")), nil); len(e.Lines) != 1 || !near(e.Lines[0].Grams, 125) {
		t.Errorf("in Polish %+v", e)
	}
	r := recipe(nil, ing("cream cheese", "pack", 1, ""))
	r.Language = "en"
	if e := estimate(r, nil); !reflect.DeepEqual(e.Unknown, []string{"cream cheese"}) {
		t.Errorf("in English %+v", e)
	}
	key := store.FoodKey{Language: "en", Name: "cream cheese", Unit: "pack"}
	if e := estimate(r, Foods{key: {FoodKey: key, Known: true, Kcal: 999, Grams: 226, Model: "test"}}); len(e.Lines) != 1 || !near(e.Lines[0].Kcal, 226*3.5) || !e.Lines[0].AI {
		t.Errorf("with an answer %+v", e)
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

// estimate is Of with the lines of the recipe's language.
func estimate(r *store.Recipe, foods Foods) Estimate {
	return Of(r, foods, ingredient.New(lang.Of(r.Language), TypedCup))
}

func recipe(servings *int, list ...store.Ingredient) *store.Recipe {
	return &store.Recipe{Language: "pl", Servings: servings, Sections: []store.Section{{Ingredients: list}}}
}

func near(a, b float64) bool { return math.Abs(a-b) < 0.01 }

func TestOf(t *testing.T) {
	e := estimate(recipe(ptr(2),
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

	if e := estimate(recipe(nil, ing("mąka", "g", 100, store.FromVideo)), nil); e.PerServing || !e.Unchecked || !near(e.Total.Kcal, 364) {
		t.Errorf("without servings: %+v", e)
	}
	if e := estimate(recipe(nil, ing("masło", "g", 100, store.Confirmed), ing("sól", "tsp", 1, store.Guessed)), nil); e.Unchecked {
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
		if e := estimate(recipe(nil, c.list...), nil); e.Enough != c.want {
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

	e := estimate(recipe(nil, ing("twaróg", "g", 200, ""), ing("masło", "g", 100, ""), ing("por", "cm", 10, ""), ing("coś", "g", 5, ""), ing("skyr", "g", 5, "")), foods)
	if len(e.Lines) != 3 || !near(e.Lines[0].Kcal, 260) || !e.Lines[0].AI || !near(e.Lines[1].Kcal, 717) || e.Lines[1].AI ||
		!near(e.Lines[2].Grams, 120) || !near(e.Lines[2].Kcal, 1.2*61) || !e.Lines[2].AI {
		t.Errorf("lines %+v", e.Lines)
	}
	if !reflect.DeepEqual(e.Skipped, []string{"coś"}) || !reflect.DeepEqual(e.Unknown, []string{"skyr"}) {
		t.Errorf("skipped %q, unknown %q", e.Skipped, e.Unknown)
	}

	// Each language has its own names, and one without a folder has none.
	for language, want := range map[string][]string{"en": {"masło"}, "pl": {"butter"}, "xx": {"butter", "masło"}} {
		r := recipe(nil, ing("butter", "g", 100, ""), ing("masło", "g", 100, ""))
		r.Language = language
		if e := estimate(r, nil); !reflect.DeepEqual(e.Unknown, want) {
			t.Errorf("unknown in %s: %q, want %q", language, e.Unknown, want)
		}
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
		{Language: "en", Name: "zoodles", Unit: "g", HasAmount: true},
	}
	something := store.FoodKey{Language: "pl", Name: "cos", Unit: "g"}
	got := Missing(used, Foods{something: {FoodKey: something}})
	want := []Need{
		{store.FoodKey{Language: "en", Name: "zoodles", Unit: "g"}, "zoodles"},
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
