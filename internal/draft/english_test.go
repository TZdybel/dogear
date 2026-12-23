package draft

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/TZdybel/dogear/internal/ai"
	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/lang"
	"github.com/TZdybel/dogear/internal/nutrition"
	"github.com/TZdybel/dogear/internal/store"
)

// lineOf runs one ingredient of an answer through the checks. The columns are
// source | name | after the amount | amount | unit | remark.
func lineOf(t *testing.T, words *lang.Pack, given string) string {
	t.Helper()
	f := strings.Split(given, "|")
	raw := ai.Ingredient{Original: f[0], Name: f[1], NameAfterAmount: f[2], Unit: f[4], Remark: f[5], AmountSource: ai.FromText}
	low, high, _ := strings.Cut(f[3], "-")
	if low != "" {
		raw.Amount = ptr(number(low))
	}
	if high != "" {
		raw.AmountMax = ptr(number(high))
	}
	got, ok := newBuilder("Shopping: "+f[0]+". Serves 12", words).ingredient(raw)
	if !ok {
		t.Errorf("%s: nothing left", given)
	}
	return plain(ingredient.New(words, nutrition.TypedCup).String(got.Parts)) + "|" + string(got.Source)
}

func TestEnglishIngredients(t *testing.T) {
	for row := range strings.Lines(strings.TrimSpace(`
2 cups all-purpose flour|all-purpose flour|all-purpose flour|2|cup_us| → 240 g all-purpose flour (2 cups)|stated
240 g (2 cups) flour|flour|flour|240|g|2 cups → 240 g flour (2 cups)|stated
1 1/2 cups milk|milk|milk|1.5|cup_us|warm → 360 ml milk (warm, 1½ cups)|stated
½ cup shredded mozzarella|mozzarella|mozzarella|0.5|cup_us|shredded → 60 g mozzarella (shredded, ½ cup)|stated
2 cups kale chips|kale chips|kale chips|2|cup_us| → 480 ml kale chips (2 cups)|guessed
8 oz cream cheese|cream cheese|cream cheese|8|oz|softened → 225 g cream cheese (softened)|stated
1 lb ground beef|ground beef|ground beef|1|lb| → 450 g ground beef|stated
225 g (8 oz) cream cheese|cream cheese|cream cheese|225|g|8 oz → 225 g cream cheese|stated
2 large eggs|large egg|large eggs|2|piece| → 2 large eggs|stated
1 egg|egg|eggs|1|piece| → 1 egg|stated
1/2 beef bouillon cube|beef bouillon cube|beef bouillon cubes|0.5|piece| → ½ beef bouillon cube|stated
1 1/2 onions|onion|onions|1.5|piece| → 1½ onions|stated
1/2-1 onion|onion|onions|0.5-1|piece| → ½–1 onions|stated
2 cloves of garlic|garlic|cloves of garlic|2|clove|minced → 2 cloves garlic (minced)|stated
2 jajka|egg|eggs|2|piece| → 2 eggs|stated
200 g mąki|flour|mąki|200|g| → flour 200 g|stated
2 szklanki mąki|flour|flour|2|cup_250| → 2 cups flour|stated
300 g mąki (2 szklanki)|flour|flour|300|g|2 cups → 300 g flour (2 cups)|stated
2 szklanki (260 g) mąki|flour|flour|2|cup_250|260 g → 260 g flour (2 cups)|stated
200 g Mehl|flour|flour|200|g| → 200 g flour|stated
salt to taste|salt|salt||to_taste|to taste → salt to taste|stated
olive oil|olive oil|olive oil||some| → some olive oil|stated
a pinch of salt|salt|salt||pinch| → 1 pinch salt|stated
some flour|flour|flour|200|g| → 200 g flour|guessed
1,000 g potatoes|potato|potatoes|1000|g| → 1000 g potatoes|stated
1 and 1/2 cups milk|milk|milk|1.5|cup_us| → 360 ml milk (1½ cups)|stated
one and 1/2 teaspoons salt|salt|salt|1.5|tsp| → 1½ tsp salt|stated
1 and a half cups milk|milk|milk|1.5|cup_us| → 360 ml milk (1½ cups)|stated
One and a half cups milk|milk|milk|1.5|cup_us| → 360 ml milk (1½ cups)|stated
2 and 3/4 cups sugar|sugar|sugar|2.75|cup_us| → 550 g sugar (2¾ cups)|stated
2 & ½ cups sugar|sugar|sugar|2.5|cup_us| → 500 g sugar (2½ cups)|stated
one and one-third cups sugar|sugar|sugar|1.333|cup_us| → 270 g sugar (1⅓ cups)|stated
sugar (1 and 1/2 cups)|sugar|sugar|1.5|cup_us| → 300 g sugar (1½ cups)|stated
1-1 and 1/2 lb beef|beef|beef|1-1.5|lb| → 450–680 g beef|stated
1 and 1/2 to 2 tsp salt|salt|salt|1.5-2|tsp| → 1½–2 tsp salt|stated
300 g (1 and 1/2 cups) sugar|sugar|sugar|300|g|1½ cups → 300 g sugar (1½ cups)|stated
1 and 1/2 teaspoons each: salt, pepper|salt|salt|1.5|tsp| → 1½ tsp salt|stated
1 und 1/2 TL Salz|salt|salt|1.5|tsp| → 1½ tsp salt|stated
eine und eine halbe Zwiebel|onion|onions|1.5|piece| → 1½ onions|stated
1 i pół łyżki masła|butter|butter|1.5|tbsp| → 1½ tbsp butter|stated
1 and 1/2 sticks butter|butter|butter|1.5|piece| → 170 g butter (¾ cup)|stated
1 and 1/2 tsp salt|salt|salt|0.5|tsp| → ½ tsp salt|guessed
1 egg and 1/2 onion|onion|onions|1.5|piece| → 1½ onions|guessed
1 egg and 1/2 onion|onion|onions|0.5|piece| → ½ onion|stated
1 and 3/2 tsp salt|salt|salt|2.5|tsp| → 2½ tsp salt|guessed
2 and 3 cups milk|milk|milk|2.75|cup_us| → 2¾ cups milk|guessed
1 cup and 1/2 flour|flour|flour|1.5|cup_us| → 1½ cups flour|guessed
salt and 1/2 cup sugar|sugar|sugar|0.5|cup_us| → 100 g sugar (½ cup)|stated
1/2 and 1/2 cup sugar|sugar|sugar|2.5|cup_us| → 2½ cups sugar|guessed
1 and 1/2-inch pieces ginger|ginger|ginger|1.5|piece| → 1½ ginger|guessed
`)) {
		given, want, _ := strings.Cut(strings.TrimSpace(row), " → ")
		if got := lineOf(t, lang.Get("en"), given); got != want {
			t.Errorf("%s\n got %s\nwant %s", given, got, want)
		}
	}
	raw := ai.Ingredient{Original: "nuts (optional)", Name: "walnuts", NameAfterAmount: "walnuts", Amount: ptr(30), Unit: "g", Optional: true, AmountSource: ai.Guess}
	if got, _ := newBuilder("nuts (optional)", lang.Get("en")).ingredient(raw); got.Remark != "optional" {
		t.Errorf("an optional ingredient has the remark %q", got.Remark)
	}
}

// TestSticks: a stick of butter is half a cup, whatever the AI makes of it.
func TestSticks(t *testing.T) {
	for given, want := range map[string]string{
		"1 stick butter|butter|butter|1|piece|":                                                      "115 g butter (½ cup)|stated",
		"1 stick butter|butter|butter|1|pack|":                                                       "115 g butter (½ cup)|stated",
		"1 stick butter|butter|butter|0.5|cup_us|":                                                   "115 g butter (½ cup)|stated",
		"1 stick butter|butter|butter|8|tbsp|":                                                       "115 g butter (½ cup)|stated",
		"1 stick butter|butter|butter|113|g|":                                                        "115 g butter (½ cup)|stated",
		"1 stick butter|butter|butter|4|oz|":                                                         "115 g butter (½ cup)|stated",
		"2 sticks of cold butter|cold butter|cold butter|2|piece|":                                   "225 g cold butter (1 cup)|stated",
		"1 1/2 sticks butter|butter|butter|1.5|piece|melted":                                         "170 g butter (melted, ¾ cup)|stated",
		"half a stick of butter|butter|butter|0.5|piece|":                                            "55 g butter (¼ cup)|stated",
		"a stick of butter|butter|butter||piece|":                                                    "115 g butter (½ cup)|stated",
		"1-2 sticks butter|butter|butter|1-2|piece|":                                                 "115–225 g butter (½–1 cup)|stated",
		"butter, 1 stick|butter|butter|1|piece|":                                                     "115 g butter (½ cup)|stated",
		"1 stick (113 g) butter|butter|butter|1|piece|113 g":                                         "113 g butter (½ cup)|stated",
		"1 stick (113 g) butter|butter|butter|113|g|1 stick":                                         "113 g butter|stated",
		"1/2 cup (1 stick) butter|butter|butter|0.5|cup_us|1 stick":                                  "115 g butter (½ cup)|stated",
		"8 tbsp (1 stick) butter|butter|butter|8|tbsp|cubed, 1 stick":                                "8 tbsp butter (cubed)|stated",
		"1 stick (8 tbsp) cold unsalted butter|unsalted butter|unsalted butter|1|piece|cold, 8 tbsp": "115 g unsalted butter (cold, ½ cup)|stated",
		"unsalted butter (1 stick)|unsalted butter|unsalted butter|1|piece|":                         "115 g unsalted butter (½ cup)|stated",
		"1 egg and 1 stick butter|butter|butter|1|piece|":                                            "115 g butter (½ cup)|stated",
		"1 stick margarine|margarine|margarine|1|piece|":                                             "115 g margarine (½ cup)|stated",
		// The AI takes a stick for a cup or a spoon.
		"1 stick of butter|butter|butter|1|cup_us|":                          "115 g butter (½ cup)|stated",
		"2 sticks butter|butter|butter|2|cup_us|":                            "225 g butter (1 cup)|stated",
		"1 stick butter|butter|butter|1|tbsp|":                               "115 g butter (½ cup)|stated",
		"1 cup (2 sticks) butter|butter|butter|1|cup_us|2 sticks":            "225 g butter (1 cup)|stated",
		"2 sticks plus 2 tbsp butter|butter|butter|2|tbsp|":                  "2 tbsp butter|stated",
		"2 sticks butter plus 2 tbsp|butter|butter|2|tbsp|":                  "2 tbsp butter|stated",
		"1 stick butter or margarine|butter|butter|1|piece|":                 "115 g butter (½ cup)|stated",
		"1 stick margarine or butter|margarine|margarine|1|piece|":           "115 g margarine (½ cup)|stated",
		"1 stick butter plus butter for the pan|butter|butter|1|piece|":      "115 g butter (½ cup)|stated",
		"1 stick plus 1 tablespoon butter|butter|butter|1|piece|plus 1 tbsp": "115 g butter (plus 1 tbsp, ½ cup)|stated",
		"1 stick plus 1 tablespoon butter|butter|butter|1|tbsp|":             "1 tbsp butter|stated",
		"1 stick plus 1 tablespoon butter|butter|butter|1|piece|":            "½ cup butter|guessed",
		"2 (4-ounce) sticks butter|butter|butter|2|piece|":                   "225 g butter (1 cup)|stated",
		// Sticks of something else, with butter near them.
		"2 sticks of celery and 1 leek in butter|celery|celery|2|piece|":            "2 celery|stated",
		"2 sticks of celery fried in butter|celery|celery|2|piece|":                 "2 celery|stated",
		"2 sticks celery, 1 onion, butter|celery|celery|2|piece|":                   "2 celery|stated",
		"2 sticks of celery and butter|celery|celery|2|piece|":                      "2 celery|stated",
		"2 sticks of celery with butter|butter|butter|2|piece|":                     "2 butter|stated",
		"2 cinnamon sticks, butter|cinnamon stick|cinnamon sticks|2|piece|":         "2 cinnamon sticks|stated",
		"1 stick cinnamon and 2 tbsp butter|cinnamon stick|cinnamon stick|1|piece|": "1 cinnamon stick|stated",
		"1 stick peanut butter|peanut butter|peanut butter|1|piece|":                "1 peanut butter|stated",
		// The AI's amount is another one, or it is no butter.
		"1 stick butter|butter|butter|200|g|":                       "200 g butter|guessed",
		"2 cinnamon sticks|cinnamon stick|cinnamon sticks|2|piece|": "2 cinnamon sticks|stated",
		"1 stick cinnamon|cinnamon|cinnamon|1|piece|":               "1 cinnamon|stated",
		"1 stick celery, some butter|celery|celery|3|piece|":        "3 celery|guessed",
	} {
		if got := lineOf(t, lang.Get("en"), given); got != want {
			t.Errorf("%s\n got %s\nwant %s", given, got, want)
		}
	}
	// The language of the source decides, not that of the recipe.
	if got := lineOf(t, lang.Get("pl"), "1 stick butter|masło|masła|1|pack|"); got != "115 g masła (½ szklanki amerykańskiej)|stated" {
		t.Error(got)
	}
	if got := lineOf(t, lang.Get("pl"), "2 sticks of celery and 1 leek in butter|łodyga selera naciowego|łodygi selera naciowego|2|piece|"); got != "2 łodygi selera naciowego|stated" {
		t.Error(got)
	}
	// Said in a video, or not quoted exactly.
	b := newBuilder("Cookies: 1 stick of soft butter; 1 egg", lang.Get("en"))
	raw := ai.Ingredient{Original: "1 stick butter", Name: "butter", NameAfterAmount: "butter", Amount: ptr(1), Unit: "piece", AmountSource: ai.FromText}
	if got, _ := b.ingredient(raw); *got.Amount != 115 || got.Source != store.Stated {
		t.Errorf("not quoted exactly: %+v", got)
	}
	// Another ingredient next to the butter is none.
	for original, source := range map[string]string{"one egg": "1 stick butter. An egg", "1 egg and 1 stick butter": "1 egg and 1 stick butter", "1 vanilla bean": "1 stick butter, vanilla bean"} {
		egg := ai.Ingredient{Original: original, Name: "egg", NameAfterAmount: "egg", Amount: ptr(1), Unit: "piece", AmountSource: ai.FromText}
		if got, _ := newBuilder(source, lang.Get("en")).ingredient(egg); *got.Amount != 1 || got.Unit != "" || got.Remark != "" {
			t.Errorf("%q in %q: %+v", original, source, got)
		}
	}
	// The butter for the pan has no sticks.
	pan := ai.Ingredient{Original: "butter for the pan", Name: "butter", NameAfterAmount: "butter", Unit: "piece", AmountSource: ai.FromText}
	if got, _ := newBuilder("1 stick butter. Some butter for a pan", lang.Get("en")).ingredient(pan); got.Amount != nil {
		t.Errorf("sticks from another place in the text: %+v", got)
	}
	b.watched, raw.AmountSource, raw.Original, raw.Quote = true, ai.FromVideo, "butter", "two sticks of butter"
	raw.Amount = ptr(2)
	if got, _ := b.ingredient(raw); *got.Amount != 225 || got.Source != store.FromVideo || got.Quote != raw.Quote {
		t.Errorf("said in a video: %+v", got)
	}
	raw.AmountSource = ai.Guess
	if got, _ := b.ingredient(raw); got.Source != store.Guessed {
		t.Errorf("a guess became %+v", got)
	}
}

// TestThousands: a source can write them in any way, whatever the language of
// the recipe is.
func TestThousands(t *testing.T) {
	for _, code := range lang.Codes() {
		for _, c := range []struct {
			original string
			amount   float64
			unit     string
			want     store.AmountSource
		}{
			{"1,000 g flour", 1000, "g", store.Stated}, {"1.000 g Mehl", 1000, "g", store.Stated}, {"1 000 g mąki", 1000, "g", store.Stated}, {"1,500 ml water", 1500, "ml", store.Stated},
			{"1,000 grams flour", 1000, "g", store.Stated}, {"1,500 g flour", 1.5, "g", store.Guessed}, {"0,250 g saffron", 250, "g", store.Guessed}, {"0,125 g saffron", 0.125, "g", store.Stated},
			{"1.250 kg flour", 1.25, "kg", store.Stated}, {"1,250 kg flour", 1250, "kg", store.Guessed}, {"1,5 g salt", 1.5, "g", store.Stated},
		} {
			raw := ai.Ingredient{Original: c.original, Name: "x", NameAfterAmount: "x", Amount: &c.amount, Unit: c.unit, AmountSource: ai.FromText}
			if got, _ := newBuilder(c.original, lang.Get(code)).ingredient(raw); got.Source != c.want {
				t.Errorf("%s: %s as %g %s is %s, want %s", code, c.original, c.amount, c.unit, got.Source, c.want)
			}
		}
		low, high := 1000.0, 1200.0
		raw := ai.Ingredient{Original: "1,000-1,200 g beef", Name: "x", Amount: &low, AmountMax: &high, Unit: "g", AmountSource: ai.FromText}
		if got, _ := newBuilder(raw.Original, lang.Get(code)).ingredient(raw); got.Source != store.Stated {
			t.Errorf("%s: a range is %s", code, got.Source)
		}
	}
}

func TestEnglishTemperatures(t *testing.T) {
	b := newBuilder("", lang.Get("en"))
	for in, want := range map[string]string{
		"Bake at 350 degrees F.": "Bake at 175°C.", "Bake at 350F/180C.": "Bake at 180°C.", "Bake at 350°F.": "Bake at 175°C.", "Bake at 350 degrees Fahrenheit for 9 minutes.": "Bake at 175°C for 9 minutes.",
		"Bake at 350ºF (180ºC).": "Bake at 180ºC.", "Bake at 350°F (180 °C) now.": "Bake at 180 °C now.", "Bake at 350 deg. F": "Bake at 175°C", "Bake at 350 Fahrenheit": "Bake at 175°C",
		"at 350–375°F": "at 175–190°C", "at 350 to 375°F": "at 175 to 190°C", "between 350 and 375 degrees F": "between 175 and 190°C", "from 425 to 350°F": "from 220 to 175°C",
		// The same temperature twice: the author's °C stays.
		"Bake at 180°C (350°F) for 9 minutes.": "Bake at 180°C for 9 minutes.", "at 180°C/350°F": "at 180°C", "at 180C / 350F.": "at 180°C.", "at 180°C or 350°F": "at 180°C", "at 350°F or 180°C": "at 180°C", "at 400 degrees F (200 degrees C).": "at 200 degrees C.",
		"at 180–190°C (350–375°F)": "at 180–190°C", "350 to 375°F (180 to 190°C)": "180 to 190°C", "at 180°C (350°F/gas 4).": "at 180°C (gas 4).", "at 350°F (180°C fan)": "at 180°C (fan)", "until 74°C (165°F)": "until 74°C",
		// The same without the sign of the °C.
		"at 180 or 350°F": "at 180°C", "at 180/350°F": "at 180°C", "at 180 (350°F).": "at 180°C.",
		"Bake in a 350-degree F oven.": "Bake in a 175°C oven.", "at 350℉": "at 175°C", "at 350℉ (180℃).": "at 180℃.",
		// Two temperatures.
		"at 180 to 350°F": "at 82 to 175°C", "at 170-325°F": "at 77–165°C", "from 250 to 500°F": "from 120 to 260°C", "between 200 and 400°F": "between 93 and 205°C",
		"at 200 to 350°F": "at 93 to 175°C", "at 250 or 300°F": "at 120 or 150°C",
		"Bake at 180°C, then broil at 450°F.": "Bake at 180°C, then broil at 230°C.", "at 350°F (160°C fan)": "at 175°C (160°C fan)", "at 220°C or 350°F": "at 220°C or 175°C", "from 180°C to 350°F": "from 180°C to 175°C", "350°F, 180°C": "175°C, 180°C",
		"until 165°F inside": "until 74°C inside", "Bake at 180°C.": "Bake at 180°C.", "Cook for 20 to 30 minutes.": "Cook for 20 to 30 minutes.",
		"Fry 12 fritters.": "Fry 12 fritters.", "350 g flour": "350 g flour", "Cut into 24 Fingers": "Cut into 24 Fingers", "at 350 degrees": "at 350 degrees",
	} {
		if got := b.heat.Celsius(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	// Both of the plan's examples in Polish steps.
	b = newBuilder("", lang.Get("pl"))
	if got := b.heat.Celsius("Piecz w 350F/180C."); got != "Piecz w 180°C." {
		t.Error(got)
	}
}

// TestEnglishTimes: a time that only the video tells is marked, also without a
// digit.
func TestEnglishTimes(t *testing.T) {
	b := newBuilder("Bake for half an hour at 350. Rest for an hour.", lang.Get("en"))
	for step, safe := range map[string]bool{
		"Bake for half an hour.": true, "Rest an hour.": true, "Bake at 350°F.": true, "Cut in half and serve.": true, "Fry the extra minute steak.": true,
		// The same times in digits.
		"Bake for 30 minutes.": true, "Bake for 30 min.": true, "Rest 1 hour.": true, "Rest 60 minutes.": true,
		"Rest 90 minutes.": false, "Rest 1.5 hours.": false, "Bake 30 hours.": false, "Fry 30 seconds.": false,
		"Simmer for a minute.": false, "Chill two hours.": false, "Bake a quarter of an hour.": false, "Bake 35 minutes.": false, "Bake at 375°F.": false,
	} {
		if got := b.numbersInSource(step); got != safe {
			t.Errorf("%q: %v, want %v", step, got, safe)
		}
	}
	// Only the whole phrase counts, and the source can be in another language.
	for _, c := range []struct {
		code, source, step string
		safe               bool
	}{
		{"en", "Bake for half an hour.", "Rest for an hour.", false}, {"en", "Bake for half an hour! Really", "Bake for half an hour.", true}, {"en", "An hour and a half", "Rest 90 minutes.", true}, {"en", "An hour and a half", "Rest 1.5 hours.", true},
		{"en", "An hour and a half", "Rest an hour.", false}, {"en", "a quarter of an hour", "Rest 15 minutes.", true}, {"en", "a quarter of an hour", "Rest an hour.", false}, {"en", "three quarters of an hour", "Rest an hour.", false},
		// A part of a longer time is another time.
		{"en", "Bake an hour and 15 minutes", "Bake 1 hour.", false}, {"en", "an hour and fifteen minutes", "Bake 60 minutes.", false}, {"en", "an hour and a quarter", "Bake 1 hour.", false}, {"en", "bake twenty-five minutes", "Bake 5 minutes.", false}, {"en", "half a minute", "Fry 1 minute.", false},
		{"en", "Bake an hour and 15 minutes", "Bake an hour and 15 minutes.", true}, {"en", "Bake for an hour and let it cool", "Bake 1 hour.", true},
		// A temperature before the time is no part of it.
		{"pl", "Piecz w 180°C pół godziny.", "Piecz pół godziny w 180°C.", true}, {"en", "Bake at 350°F half an hour", "Bake for 30 minutes at 350°F.", true},
		{"pl", "dwie i pół godziny", "Piecz 30 minut.", false}, {"pl", "2 i pół godziny", "Piecz pół godziny.", false}, {"pl", "trzy kwadranse", "Duś 15 minut.", false}, {"pl", "godzinę i kwadrans", "Duś 60 minut.", false}, {"pl", "godzinę i kwadrans", "Duś 15 minut.", false},
		{"pl", "dwie i pół godziny", "Piecz dwie i pół godziny.", true}, {"pl", "piecz godzinę i 15 minut", "Piecz godzinę i 15 minut.", true}, {"pl", "wymieszaj i pół godziny piecz", "Piecz 30 minut.", true}, {"pl", "gotuj godzinę na minimalnym ogniu", "Gotuj 1 godzinę.", true},
		{"en", "Piecz pół godziny.", "Bake for 30 minutes.", true}, {"en", "Piecz pół godziny.", "Bake for 60 minutes.", false},
		{"pl", "Piecz pół godziny.", "Piecz 30 minut.", true}, {"pl", "studź godzinę!", "Studź 1 godzinę.", true}, {"pl", "studź godzinę-dwie", "Studź godzinę.", true}, {"pl", "studź godzinę", "Studź 60 minut.", true}, {"pl", "półtorej godziny", "Duś 90 minut.", true},
		{"pl", "duś kwadrans", "Duś 15 minut.", true}, {"pl", "duś kwadrans", "Duś 20 minut.", false}, {"pl", "Bake for half an hour.", "Piecz pół godziny.", true}, {"pl", "pół godziny", "Piecz godzinę.", false},
	} {
		if got := newBuilder(c.source, lang.Get(c.code)).numbersInSource(c.step); got != c.safe {
			t.Errorf("%s: %q in %q: %v, want %v", c.code, c.step, c.source, got, c.safe)
		}
	}

	a := &ai.Answer{HasRecipe: true, Title: "Bread", Steps: []ai.Step{{Text: "Bake for half an hour.", Source: ai.FromVideo}, {Text: "Let it cool.", Source: ai.FromVideo}}}
	for source, marked := range map[string]bool{"Bread. See the video!": true, "Bread. Half an hour in the oven!": false} {
		d, _ := Watched(nil, a, source, lang.Get("en"))
		if d.Recipe.Steps[0].FromVideo != marked || d.Recipe.Steps[1].FromVideo {
			t.Errorf("%s: %+v", source, d.Recipe.Steps)
		}
	}
	gap := ai.Gap{What: "time", Where: "baking the bread"}
	if !b.closed(gap, []store.Step{{Text: "Bake the bread for half an hour."}}) || b.closed(gap, []store.Step{{Text: "Bake the bread until golden."}}) {
		t.Error("a time in words fills a gap, and nothing else does")
	}
}

func TestEnglishDraft(t *testing.T) {
	a := &ai.Answer{HasRecipe: true, Title: "Banana Pancakes", Categories: []string{"lunch", "breakfast"},
		Sections: []ai.Section{{Ingredients: []ai.Ingredient{{Original: "2 cups flour", Name: "flour", NameAfterAmount: "flour", Amount: ptr(2), Unit: ai.CupUS, AmountSource: ai.FromText}}}},
		Steps:    []ai.Step{{Text: "Bake at 350 degrees F.", Source: ai.FromText}}}
	d, ok := Build(a, "2 cups flour. Bake at 350", lang.Get("en"))
	if !ok || d.Recipe.Language != "en" || !slices.Equal(d.Recipe.Categories, []string{"breakfast", "lunch"}) || d.Recipe.Steps[0].Text != "Bake at 175°C." || !Written(d, lang.Get("en")) {
		t.Errorf("%+v", d)
	}
	a.Steps = append(a.Steps, ai.Step{Text: "Wymieszaj mąkę z mlekiem i jajkami na gładkie ciasto, a potem smaż naleśniki na patelni po dwie minuty z każdej strony, aż będą złociste.", Source: ai.FromText})
	if d, _ = Build(a, "2 cups flour", lang.Get("en")); Written(d, lang.Get("en")) {
		t.Error("Polish steps passed as English")
	}
}

// TestFolderToDraft: a language is only a folder. Here a made-up one goes from
// the instructions for the AI to a finished draft.
func TestFolderToDraft(t *testing.T) {
	packs, err := lang.Load(os.DirFS("../lang/testdata"))
	if err != nil || len(packs) == 0 {
		t.Fatal(packs, err)
	}
	for code, words := range packs {
		if told := ai.Instructions(words, true); !strings.Contains(told, words.Rules.Cookbook) || strings.Contains(told, "Polish cookbook") {
			t.Errorf("%s: %s", code, told)
		}
		a := &ai.Answer{HasRecipe: true, Title: "Kuko", Categories: ai.Categories(words), Sections: []ai.Section{{Ingredients: []ai.Ingredient{
			{Original: "2 cups flour", Name: "farun", NameAfterAmount: "faruno", Amount: ptr(2), Unit: ai.CupUS, AmountSource: ai.FromText},
			{Original: "1.5 kg potatoes", Name: "terpom", NameAfterAmount: "terpomo", Amount: ptr(1.5), Unit: "kg", AmountSource: ai.FromText},
			{Original: "1 stick butter", Name: "butr", NameAfterAmount: "butro", Amount: ptr(1), Unit: "pack", AmountSource: ai.FromText},
			{Original: "salt to taste", Name: "salo", NameAfterAmount: "salo", Unit: "to_taste", Remark: "zu lum", AmountSource: ai.FromText},
			{Original: "nuts", Name: "nukso", NameAfterAmount: "walnuts", Unit: "some", Optional: true, AmountSource: ai.FromText},
		}}}, Steps: []ai.Step{
			{Text: "Miksu la farun kaj la butro en granda taso. Baku la kuko zum ora en 350 zis 375 gradoj F, kaj lasu la kuko en la forno da nokto kaj tago.", Source: ai.FromVideo},
			{Text: "Baku hop horo.", Source: ai.FromVideo},
		}}
		d, ok := Watched(nil, a, "2 cups flour, 1.5 kg potatoes, 1 stick butter, salt to taste, nuts. 350 to 375", words)
		if !ok || d.Recipe.Language != code || !Written(d, words) || !slices.Contains(d.Recipe.Categories, "lunch") {
			t.Errorf("%s: %+v", code, d)
		}
		lines := ingredient.New(words, nutrition.TypedCup)
		var got []string
		for _, i := range d.Recipe.Sections[0].Ingredients {
			got = append(got, plain(lines.String(i.Parts))+"|"+string(i.Source))
		}
		want := []string{
			"240 gro faruno (2 usonaj tasoj)|stated", "1,5 kogro terpomo|stated", "115 gro butro (½ usona taso)|stated", "salo zu lum|stated", "miru nukso (nelo)|stated",
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s:\n got %q\nwant %q", code, got, want)
		}
		if st := d.Recipe.Steps; !strings.Contains(st[0].Text, "en 175 zis 190°C,") || st[0].FromVideo || !st[1].FromVideo {
			t.Errorf("%s: %+v", code, st)
		}
	}
}
