package draft

import (
	"strings"
	"testing"

	"github.com/TZdybel/dogear/internal/ai"
	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/lang"
	"github.com/TZdybel/dogear/internal/nutrition"
	"github.com/TZdybel/dogear/internal/store"
)

// Texts around the ingredients, made up like those of real pages and posts.
const (
	polishPage  = "Makaron z jajkami to szybki obiad dla całej rodziny. Składniki: %s. Wodę zagotuj, posól i wrzuć makaron. Żółtka wymieszaj z tartym serem, dodaj pieprz i połącz z gorącym makaronem. Smacznego!"
	britishPost = "Loaded wedges! %s. Method: Pop the wedges into the airfryer and cook until golden. Fry the mince in a pan, add the puree and stir until thick. Top with the cheese and serve with the sauce."
	english     = "Pancakes. %s. Whisk the eggs and flour with the milk until smooth. Fry the pancakes in a skillet until golden, and serve them with the syrup."
)

// TestNames: the AI sometimes copies one of the two names from the source. The
// columns are those of TestBrackets, → line, stored name.
func TestNames(t *testing.T) {
	for _, c := range []struct{ code, source, rows string }{
		{"en", polishPage, `
6 żółtek dużych jajek|żółtek dużych jajek|large egg yolks|6|piece| → 6 large egg yolks|
spora szczypta świeżo mielonej gałki|świeżo mielonej gałki|freshly ground nutmeg|1|pinch|large → 1 pinch freshly ground nutmeg (large)|
400 g suchego makaronu penne|suchego makaronu penne|penne|400|g| → 400 g penne|
200 g Pancetta lub wędzonego boczku|Pancetta lub wędzonego boczku|pancetta or smoked bacon|200|g| → 200 g pancetta or smoked bacon|
80 g sera owczego Pecorino|sera owczego Pecorino|Pecorino sheep cheese|80|g| → 80 g Pecorino sheep cheese|
2 jajka|jajko|eggs|2|piece| → 2 eggs|
200 g cukru|sugar|cukru|200|g| → sugar 200 g|sugar
200 g śmietany 18%|18% sour cream|18% sour cream|200|g|18% → 200 g 18% sour cream|18% sour cream
200 g śmietany 18%|śmietany 18%|18% sour cream|200|g| → 200 g 18% sour cream|
100 g gorzkiej czekolady|dark chocolate|dark chocolate|100|g|chopped → 100 g dark chocolate (chopped)|dark chocolate
3 żółtka|żółtko kurze|egg yolks|3|piece| → 3 egg yolks|
3 żółtka|egg yolk|żółtka kurze|3|piece| → egg yolk: 3|egg yolk
2 szklanki mąki|mąki|flour|2|cup_250| → 2 cups flour|
200 g mozzarelli|mozzarella|mozzarella|200|g| → 200 g mozzarella|mozzarella
sól do smaku|soli|salt||to_taste| → salt to taste|
`},
		{"en", britishPost, `
250g 5% beef mince|beef mince|ground beef|250|g|5% fat → 250 g ground beef (5% fat)|
500 g minced beef|minced beef|ground beef|500|g| → 500 g ground beef|
300 g beef mince|beef mince|ground beef|300|g| → 300 g ground beef|
250g 5% beef mince|5% fat ground beef|5% fat ground beef|250|g| → 250 g 5% fat ground beef|5% fat ground beef
150 g spring onions|spring onion|green onions|150|g| → 150 g green onions|
1 tbsp tomato purée|tomato purée|tomato paste|1|tbsp| → 1 tbsp tomato paste|
1 tsp chilli flakes|chilli flakes|red pepper flakes|1|tsp| → 1 tsp red pepper flakes|
3 spring onions|spring onion|green onions|3|piece| → 3 green onions|
1 cup plain flour|plain flour|all-purpose flour|1|cup_us| → 120 g all-purpose flour (1 cup)|
4 cheese slices|cheese slice|cheese slices|4|slice| → 4 slices cheese|cheese
4 cheese slices|cheese slice|cheese slices|4|piece| → 4 slices cheese|cheese
`},
		{"en", english, `
2 cups flour|flour|all-purpose flour|2|cup_us| → 240 g all-purpose flour (2 cups)|flour
4 boneless chicken thighs|chicken thigh|boneless chicken thighs|4|piece| → 4 boneless chicken thighs|chicken thigh
2 eggs|egg|eggs|2|piece| → 2 eggs|egg
3 garlic cloves|garlic clove|garlic cloves|3|clove| → 3 cloves garlic|garlic
4 whole cloves|whole clove|whole cloves|4|clove| → 4 cloves whole cloves|whole clove
10 basil leaves|basil leaf|basil leaves|10|piece| → 10 basil leaves|basil leaf
2 thyme sprigs|thyme sprig|thyme sprigs|2|sprig| → 2 sprigs thyme|thyme
`},
		{"pl", polishPage, `
6 żółtek|żółtko|żółtek|6|piece| → 6 żółtek|żółtko
makaron 400 g|makaron|makaronu|400|g| → 400 g makaronu|makaron
śmietanka 30% 200 ml|śmietanka 30%|śmietanki|200|ml| → 200 ml śmietanki|śmietanka 30%
200 g śmietany 18%|śmietana 18%|śmietany 18%|200|g|18% → 200 g śmietany 18%|śmietana 18%
350 g mąki pszennej typ 550|mąka pszenna typ 550|mąki pszennej typ 550|350|g|przesiana → 350 g mąki pszennej typ 550 (przesiana)|mąka pszenna typ 550
100 g gorzkiej czekolady|czekolada gorzka|czekolady gorzkiej|100|g|gorzka → 100 g czekolady gorzkiej|czekolada gorzka
200 g śmietany 18%|śmietana 18%|jogurtu 18%|200|g| → śmietana 18% 200 g|śmietana 18%
1 cebula|cebula|szalotki|1|piece| → 1 cebula|cebula
1/2 cebuli|cebula|cebuli|0.5|piece| → ½ cebuli|cebula
1,5 cebuli|cebula|cebuli|1.5|piece| → 1½ cebuli|cebula
olej 2 łyżki|olej|oleju rzepakowego|2|tbsp| → 2 łyżki oleju rzepakowego|olej
4 plasterki sera|ser w plasterki|sera w plasterki|4|slice| → 4 plasterki sera w plasterki|ser w plasterki
`},
		{"pl", english, `
2 cups flour|flour|mąki|2|cup_us| → 240 g mąki (2 szklanki amerykańskie)|
200 g cheddar cheese|cheddar cheese|sera cheddar|200|g| → 200 g sera cheddar|
2 cups flour|mąka|flour|2|cup_us| → mąka 240 g (2 szklanki amerykańskie)|mąka
3 eggs|jajko|jajka|3|piece| → 3 jajka|jajko
`},
	} {
		words := lang.Get(c.code)
		for row := range strings.Lines(strings.TrimSpace(c.rows)) {
			given, want, _ := strings.Cut(strings.TrimSpace(row), " → ")
			f := strings.Split(given, "|")
			raw := ai.Ingredient{Original: f[0], Name: f[1], NameAfterAmount: f[2], Unit: f[4], Remark: f[5], AmountSource: ai.FromText}
			if n := number(f[3]); n > 0 {
				raw.Amount = &n
			}
			got, _ := newBuilder(strings.Replace(c.source, "%s", f[0], 1), words).ingredient(raw)
			shown := plain(ingredient.New(words, nutrition.TypedCup).String(got.Parts)) + "|" + got.Name
			if shown != want || got.Source != store.Stated {
				t.Errorf("%s: %s\n got %s, %s\nwant %s", c.code, given, shown, got.Source, want)
			}
		}
	}
	// A short Polish text is known by its letters.
	if got, _ := newBuilder("2 łyżki cukru", lang.Get("pl")).ingredient(ai.Ingredient{Original: "2 łyżki cukru", Name: "cukier", NameAfterAmount: "sugar", Amount: ptr(2), Unit: "tbsp", AmountSource: ai.FromText}); got.Name != "cukier" || got.NameAfterAmount != "" {
		t.Errorf("%+v", got)
	}
	// Without a text, as in a video, the language of the source isn't known.
	if got, _ := newBuilder("", lang.Get("pl")).ingredient(ai.Ingredient{Original: "some flour", Name: "flour", NameAfterAmount: "mąki", Amount: ptr(200), Unit: "g", AmountSource: ai.Guess}); got.Name != "" || got.NameAfterAmount != "mąki" {
		t.Errorf("%+v", got)
	}
}

// TestNamesInAnotherLanguage: if both names are in it, a person has to see the
// line. If most of a list is, the answer can't be used, as with steps.
func TestNamesInAnotherLanguage(t *testing.T) {
	source := strings.Replace(polishPage, "%s", "6 żółtek, 100 g cukru, 200 g mozzarelli", 1)
	line := func(original, name, after string, amount float64, unit string) ai.Ingredient {
		return ai.Ingredient{Original: original, Name: name, NameAfterAmount: after, Amount: &amount, Unit: unit, AmountSource: ai.FromText}
	}
	a := &ai.Answer{HasRecipe: true, Title: "Pasta", Steps: []ai.Step{{Text: "Mix.", Source: ai.FromText}}, Sections: []ai.Section{{Ingredients: []ai.Ingredient{
		line("6 żółtek", "żółtko", "żółtek", 6, "piece"), line("100 g cukru", "cukier", "cukru", 100, "g"), line("200 g mozzarelli", "mozzarella", "mozzarella", 200, "g"),
		line("200 g mozzarelli", "mozzarella", "mozzarella", 200, "g"), line("200 g mozzarelli", "mozzarella", "mozzarella", 200, "g"),
	}}}}
	words := lang.Get("en")
	d, _ := Build(a, source, words)
	if got := d.Recipe.Sections[0].Ingredients; got[0].Source != store.Guessed || got[1].Source != store.Guessed || got[2].Source != store.Stated || !Written(d, words) {
		t.Errorf("%+v", got)
	}
	a.Sections[0].Ingredients = a.Sections[0].Ingredients[:1]
	if d, _ = Build(a, source, words); Written(d, words) {
		t.Error("a list in Polish passed as English")
	}
	if d, _ = Build(a, source, lang.Get("pl")); !Written(d, lang.Get("pl")) || d.Recipe.Sections[0].Ingredients[0].Source != store.Stated {
		t.Errorf("%+v", d.Recipe)
	}
}

// TestSpeechInAnotherLanguage: a post can be written in one language and spoken
// in the language of the recipe. What was said is no foreign name then.
func TestSpeechInAnotherLanguage(t *testing.T) {
	for _, c := range []struct {
		code, text string
		said       ai.Ingredient
	}{
		{"pl", strings.Replace(english, "%s", "See the video", 1), ai.Ingredient{Original: "2 cebule", Name: "cebula", NameAfterAmount: "cebule", Amount: ptr(2), Unit: "piece"}},
		{"pl", strings.Replace(english, "%s", "See the video", 1), ai.Ingredient{Original: "300 g makaronu", Name: "makaron", NameAfterAmount: "makaronu", Amount: ptr(300), Unit: "g"}},
		{"en", strings.Replace(polishPage, "%s", "zobacz film", 1), ai.Ingredient{Original: "2 onions", Name: "onion", NameAfterAmount: "onions", Amount: ptr(2), Unit: "piece"}},
	} {
		c.said.AmountSource, c.said.Quote = ai.FromVideo, c.said.Original
		d, _ := Watched(nil, &ai.Answer{HasRecipe: true, Title: "x", Sections: []ai.Section{{Ingredients: []ai.Ingredient{c.said}}}}, c.text, lang.Get(c.code))
		if got := d.Recipe.Sections[0].Ingredients[0]; got.Source != store.FromVideo || got.Quote != c.said.Quote {
			t.Errorf("%s: %+v", c.code, got)
		}
	}
}

// TestPolishLetters: a name with them is seen as Polish, also if both forms are
// the same and the text is too short to tell its language.
func TestPolishLetters(t *testing.T) {
	a := &ai.Answer{HasRecipe: true, Title: "x", Sections: []ai.Section{{Ingredients: []ai.Ingredient{{Original: "200 g kiełbasy", Name: "kiełbasa", NameAfterAmount: "kiełbasa", Amount: ptr(200), Unit: "g", AmountSource: ai.FromText}}}}}
	for code, want := range map[string]store.AmountSource{"en": store.Guessed, "pl": store.Stated} {
		d, _ := Build(a, "200 g kiełbasy", lang.Get(code))
		if got := d.Recipe.Sections[0].Ingredients[0]; got.Source != want {
			t.Errorf("%s: %+v", code, got)
		}
	}
}

// TestOneLineOnce: what the video says about a line of the text is no second
// ingredient, whatever it is called.
func TestOneLineOnce(t *testing.T) {
	for _, c := range []struct {
		code, source string
		read, seen   []store.Ingredient
		want         string
	}{
		{"en", "250g beef mince. Fry it.", []store.Ingredient{in(1, "beef mince", "beef mince", 250, "g", store.Stated, "250g beef mince")}, []store.Ingredient{in(0, "ground beef", "ground beef", 250, "g", store.Stated, "250g beef mince")}, "250 g beef mince"},
		{"en", "250g beef mince. Fry it.", []store.Ingredient{in(1, "beef mince", "beef mince", 250, "g", store.Stated, "250g beef mince")}, []store.Ingredient{in(0, "ground beef", "ground beef", 100, "g", store.Stated, "100 g beef for later")}, "250 g beef mince, 100 g ground beef"},
		{"pl", "250g beef mince. Fry it.", []store.Ingredient{in(1, "mięso mielone", "mięsa mielonego", 250, "g", store.Stated, "250g beef mince")}, []store.Ingredient{in(0, "wołowina", "wołowiny", 250, "g", store.Stated, "250g beef mince")}, "250 g mięsa mielonego"},
		// The same line twice in the text, for two places.
		{"en", "250g beef mince, 250g beef mince", []store.Ingredient{in(1, "beef mince", "beef mince", 250, "g", store.Stated, "250g beef mince"), in(2, "beef mince", "beef mince", 250, "g", store.Stated, "250g beef mince")}, []store.Ingredient{in(1, "ground chuck", "ground chuck", 250, "g", store.Stated, "250g beef mince"), in(2, "ground chuck", "ground chuck", 250, "g", store.Stated, "250g beef mince")}, "250 g beef mince, 250 g beef mince"},
		// Two ingredients can share the words.
		{"en", "1 tsp each: salt and pepper", []store.Ingredient{in(1, "sea salt", "sea salt", 1, "tsp", store.Stated, "1 tsp each: salt and pepper")}, []store.Ingredient{in(0, "pepper", "pepper", 1, "tsp", store.Stated, "1 tsp each: salt and pepper"), in(0, "salt", "salt", 1, "tsp", store.Stated, "1 tsp each: salt and pepper")}, "1 tsp sea salt, 1 tsp pepper, 1 tsp salt"},
		{"en", "1 tsp each: salt and pepper", []store.Ingredient{in(1, "salt", "salt", 1, "tsp", store.Stated, "1 tsp each: salt and pepper"), in(2, "pepper", "pepper", 1, "tsp", store.Stated, "1 tsp each: salt and pepper")}, []store.Ingredient{in(0, "cumin", "cumin", 1, "tsp", store.Stated, "1 tsp each: salt and pepper")}, "1 tsp salt, 1 tsp pepper, 1 tsp cumin"},
		// Without an amount, the same words prove nothing.
		{"en", "salt and pepper", []store.Ingredient{in(1, "salt", "", 0, "to_taste", store.Stated, "salt and pepper")}, []store.Ingredient{in(0, "pepper", "", 0, "to_taste", store.Stated, "salt and pepper")}, "salt to taste, pepper to taste"},
		{"en", "salt and pepper", []store.Ingredient{in(1, "salt", "", 0, "to_taste", store.Stated, "salt and pepper")}, []store.Ingredient{in(1, "salt", "", 0, "to_taste", store.Stated, "salt and pepper"), in(1, "pepper", "", 0, "to_taste", store.Stated, "salt and pepper")}, "salt to taste, pepper to taste"},
		{"en", "salt and pepper", []store.Ingredient{in(1, "salt", "", 0, "to_taste", store.Stated, "salt and pepper"), in(2, "pepper", "", 0, "to_taste", store.Stated, "salt and pepper")}, []store.Ingredient{in(1, "salt", "", 0, "to_taste", store.Stated, "salt and pepper"), in(1, "pepper", "", 0, "to_taste", store.Stated, "salt and pepper")}, "salt to taste, pepper to taste"},
		{"pl", "sól i pieprz", []store.Ingredient{in(1, "sól", "", 0, "to_taste", store.Stated, "sól i pieprz")}, []store.Ingredient{in(0, "pieprz", "", 0, "to_taste", store.Stated, "sól i pieprz")}, "sól do smaku, pieprz do smaku"},
		{"en", "3 eggs and 1 yolk", []store.Ingredient{in(1, "egg", "eggs", 3, "", store.Stated, "3 eggs and 1 yolk")}, []store.Ingredient{in(0, "yolk", "yolk", 1, "", store.Stated, "3 eggs and 1 yolk")}, "3 eggs, 1 yolk"},
		{"en", "salt and pepper", []store.Ingredient{in(1, "sea salt", "", 0, "to_taste", store.Stated, "salt and pepper")}, []store.Ingredient{in(0, "pepper", "", 0, "to_taste", store.Stated, "salt and pepper"), in(0, "salt", "", 0, "to_taste", store.Stated, "salt and pepper")}, "sea salt to taste, pepper to taste"},
		{"en", "1 tsp each: salt and pepper", []store.Ingredient{in(1, "salt", "salt", 1, "tsp", store.Stated, "1 tsp each: salt and pepper")}, []store.Ingredient{in(0, "salt", "salt", 1, "tsp", store.Stated, "1 tsp each: salt and pepper"), in(0, "pepper", "pepper", 1, "tsp", store.Stated, "1 tsp each: salt and pepper")}, "1 tsp salt, 1 tsp pepper"},
		{"en", "salt and pepper", []store.Ingredient{in(1, "salt", "", 0, "to_taste", store.Stated, "salt and pepper"), in(2, "pepper", "", 0, "to_taste", store.Stated, "salt and pepper")}, []store.Ingredient{in(0, "paprika", "", 0, "to_taste", store.Stated, "salt and pepper")}, "salt to taste, pepper to taste, paprika to taste"},
	} {
		words := lang.Get(c.code)
		b := newBuilder(c.source, words)
		b.watched = true
		var seen section
		for _, i := range c.seen {
			seen.items = append(seen.items, item{Ingredient: i, sameAs: i.ID})
		}
		var got []string
		for _, s := range b.merge([]store.Section{{Ingredients: c.read}}, []section{seen}) {
			for _, i := range s.items {
				got = append(got, plain(ingredient.New(words, nutrition.TypedCup).String(i.Parts)))
			}
		}
		if strings.Join(got, ", ") != c.want {
			t.Errorf("%s: %s, want %s", c.code, strings.Join(got, ", "), c.want)
		}
	}
}

// TestBritishPost goes the whole way: the text of a post, and then its video,
// for which the AI translates the same line again.
func TestBritishPost(t *testing.T) {
	words, source := lang.Get("en"), strings.Replace(britishPost, "%s", "250g 5% beef mince", 1)
	line := func(name, after, from string) *ai.Answer {
		return &ai.Answer{HasRecipe: true, Title: "Loaded Wedges", Steps: []ai.Step{{Text: "Fry the ground beef.", Source: from}}, Sections: []ai.Section{{Ingredients: []ai.Ingredient{
			{Original: "250g 5% beef mince", Name: name, NameAfterAmount: after, Amount: ptr(250), Unit: "g", Remark: "5% fat", AmountSource: ai.FromText},
		}}}}
	}
	for _, name := range []string{"beef mince", "ground beef"} {
		text, _ := Build(line(name, "ground beef", ai.FromText), source, words)
		text.Number()
		text.Missing = []string{"time"}
		d, _ := Watched(text, line("ground beef", "ground beef", ai.FromVideo), source, words)
		if got := d.Recipe.Sections[0].Ingredients; len(got) != 1 || plain(ingredient.New(words, nutrition.TypedCup).String(got[0].Parts)) != "250 g ground beef (5% fat)" || got[0].Source != store.Stated {
			t.Errorf("%s: %+v", name, got)
		}
	}
}
