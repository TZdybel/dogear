package draft

import (
	"slices"
	"strings"
	"testing"

	"github.com/TZdybel/dogear/internal/ai"
	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/lang"
	"github.com/TZdybel/dogear/internal/nutrition"
	"github.com/TZdybel/dogear/internal/store"
)

// Each case: the quote|amount|unit → what our code makes of it. The quotes
// are in the languages of real posts, but made up.
func TestQuotes(t *testing.T) {
	words := lang.Get("pl")
	for given, want := range map[string]string{
		"one tablespoon of fresh ginger|1|tbsp":      "video tbsp",
		"a tablespoon of honey|1|tbsp":               "video tbsp",
		"an onion|1|piece":                           "video ",
		"two hundred and fifty grams of flour|250|g": "video g",
		"dwieście pięćdziesiąt gramów mąki|250|g":    "video g",
		"dwie, trzy łyżki oleju|2|tbsp":              "video tbsp",
		"dajemy pół szklanki mleka|0.5|cup_250":      "video cup_250",
		"łyżka musztardy|1|tbsp":                     "video tbsp",
		"2 TBSP SOY SAUCE|2|tbsp":                    "video tbsp",
		"one and a half tbsp|1.5|tbsp":               "video tbsp",
		"one and 1/2 tbsp|1.5|tbsp":                  "video tbsp",
		"1 and a half tbsp of oil|1.5|tbsp":          "video tbsp",
		"two and a quarter cups of milk|2.25|cup_us": "video ml",
		"dwie i pół łyżki masła|2.5|tbsp":            "video tbsp",
		"siedem i pół łyżki masła|7.5|tbsp":          "video tbsp",
		"mówi: „1 i 1/2 szklanki”|1.5|cup_250":       "video cup_250",
		"500g mięsa|500|g":                           "video g",
		"twenty-five grams|25|g":                     "video g",
		"70 gramów oliwy|70|ml":                      "video g", // the unit that was said
		"1 cup of milk|1|cup_us":                     "video ml",
		// No proof: no number, another number, or nothing said at all.
		"a few cloves of garlic|3|clove": "guessed clove",
		"a little bit of honey|1|tbsp":   "guessed tbsp",
		"some flour|200|g":               "guessed g",
		"one and 1/2 tbsp|0.5|tbsp":      "guessed tbsp",
		"one and 1/2-inch pieces|1.5|cm": "guessed cm",
		"three eggs|4|piece":             "guessed ",
		"|2|tbsp":                        "guessed tbsp",
		"kurczak w sosie|500|g":          "guessed g",
	} {
		f := strings.Split(given, "|")
		n := number(strings.ReplaceAll(f[1], ".", ","))
		raw := ai.Ingredient{Original: "x", Name: "mleko", NameAfterAmount: "mleka", Amount: &n, Unit: f[2], Quote: f[0], AmountSource: ai.FromVideo}
		b := newBuilder("opis bez ilości", words)
		b.watched = true
		got, _ := b.ingredient(raw)
		if shown := string(got.Source) + " " + got.Unit; shown != want {
			t.Errorf("%s: %q, want %q", given, shown, want)
		}
		if (got.Quote != "") != (got.Source == store.FromVideo) {
			t.Errorf("%s: quote %q", given, got.Quote)
		}
		// Without a video nobody can claim to have heard something.
		if got, _ := newBuilder("", words).ingredient(raw); got.Source != store.Guessed {
			t.Errorf("%s: %s without a video", given, got.Source)
		}
	}
}

func in(id int64, name, after string, amount float64, unit string, source store.AmountSource, original string) store.Ingredient {
	i := store.Ingredient{ID: id, Parts: ingredient.Parts{Name: name, NameAfterAmount: after, Unit: unit, Original: original}, Source: source}
	if amount > 0 {
		i.Amount = &amount
	}
	return i
}

func heard(same int64, name, after string, amount float64, unit, quote string) ai.Ingredient {
	i := ai.Ingredient{Original: name, Name: name, NameAfterAmount: after, Amount: &amount, Unit: unit, Quote: quote, AmountSource: ai.FromVideo}
	if quote == "" {
		i.AmountSource = ai.Guess
	}
	if same != 0 {
		i.SameAs = &same
	}
	return i
}

func show(d *store.Draft) string {
	lines := ingredient.New(lang.Get("pl"), nutrition.TypedCup)
	var out []string
	for _, s := range d.Recipe.Sections {
		if s.Name != "" {
			out = append(out, "["+s.Name+"]")
		}
		for _, i := range s.Ingredients {
			out = append(out, strings.ReplaceAll(lines.String(i.Parts), "\u00a0", " ")+" "+string(i.Source))
		}
	}
	return strings.Join(out, "; ")
}

func TestMerge(t *testing.T) {
	words := lang.Get("pl")
	const source = "Makaron z pesto. 70 g oliwy, garść bazylii, makaron, sól, ser do smaku, masło"
	text := func() *store.Draft {
		return &store.Draft{Missing: []string{"amounts", "steps", "time"}, Recipe: store.Recipe{Title: "Makaron z pesto", Language: "pl", Sections: []store.Section{{Ingredients: []store.Ingredient{
			in(1, "oliwa", "oliwy", 70, "g", store.Stated, "70 g oliwy"),
			in(2, "bazylia", "bazylii", 1, "handful", store.Stated, "garść bazylii"),
			in(3, "makaron", "makaronu", 300, "g", store.Guessed, "makaron"),
			in(4, "sól", "", 0, "to_taste", store.Stated, "sól"),
			in(5, "ser", "", 0, "to_taste", store.Stated, "ser do smaku"),
			in(6, "masło", "masła", 20, "g", store.Guessed, "masło"),
		}}}}}
	}
	watched := func(i ...ai.Ingredient) *ai.Answer {
		return &ai.Answer{HasRecipe: true, Title: "Inny tytuł", Sections: []ai.Section{{Name: "Sos", Ingredients: i}},
			Steps: []ai.Step{{Text: "Gotuj makaron 9 minut.", Source: ai.FromVideo}, {Text: "Zmiel bazylię z 70 g oliwy.", Source: ai.FromVideo}, {Text: "Wymieszaj.", Source: ai.FromVideo}, {Text: "Podawaj.", Source: ai.Guess}}}
	}
	for name, c := range map[string]struct {
		seen []ai.Ingredient
		want string
	}{
		"amounts in the text win": {
			[]ai.Ingredient{heard(1, "oliwa", "oliwy", 70, "ml", "70 ml oliwy"), heard(2, "bazylia", "bazylii", 2, "handful", "dwie garście")},
			"70 g oliwy stated; 1 garść bazylii stated; 300 g makaronu guessed; sól do smaku stated; ser do smaku stated; 20 g masła guessed",
		},
		"gaps are filled": {
			[]ai.Ingredient{heard(3, "makaron", "makaronu", 400, "g", "czterysta gramów makaronu"), heard(4, "sól", "soli", 1, "tsp", "łyżeczka soli"), heard(5, "ser", "sera", 50, "g", "50 g sera")},
			"70 g oliwy stated; 1 garść bazylii stated; 400 g makaronu video; 1 łyżeczka soli video; ser do smaku stated; 20 g masła guessed",
		},
		"a guess is no reason to drop do smaku": {
			[]ai.Ingredient{heard(4, "sól", "soli", 2, "tsp", ""), heard(3, "makaron", "makaronu", 250, "g", "")},
			"70 g oliwy stated; 1 garść bazylii stated; 250 g makaronu guessed; sól do smaku stated; ser do smaku stated; 20 g masła guessed",
		},
		"used twice": {
			[]ai.Ingredient{heard(6, "masło", "masła", 1, "tbsp", "łyżka masła"), heard(6, "masło", "masła", 2, "tbsp", "two tablespoons")},
			"70 g oliwy stated; 1 garść bazylii stated; 300 g makaronu guessed; sól do smaku stated; ser do smaku stated; 1 łyżka masła video; 2 łyżki masła video",
		},
		"only in the video": {
			[]ai.Ingredient{heard(0, "czosnek", "czosnku", 2, "clove", "dwa ząbki"), heard(0, "pestki", "pestek", 30, "g", "")},
			"70 g oliwy stated; 1 garść bazylii stated; 300 g makaronu guessed; sól do smaku stated; ser do smaku stated; 20 g masła guessed; 2 ząbki czosnku video; 30 g pestek guessed",
		},
		"the AI forgets that it is the same": {
			[]ai.Ingredient{heard(0, "Makaron", "makaronu", 500, "g", "pół kilo, 500 g"), heard(0, "oliwa", "oliwy", 3, "tbsp", "")},
			"70 g oliwy stated; 1 garść bazylii stated; 500 g makaronu video; sól do smaku stated; ser do smaku stated; 20 g masła guessed",
		},
		"other words for the same": {
			[]ai.Ingredient{heard(0, "makaron długi", "makaronu długiego", 80, "g", ""), heard(0, "bazylia świeża", "bazylii", 5, "slice", ""), heard(0, "sól", "soli", 3, "g", "")},
			"70 g oliwy stated; 1 garść bazylii stated; 300 g makaronu guessed; sól do smaku stated; ser do smaku stated; 20 g masła guessed; 80 g makaronu długiego guessed; 5 plasterków bazylii guessed",
		},
		"nothing new": {
			[]ai.Ingredient{{Original: "oliwa", Name: "oliwa do smażenia", NameAfterAmount: "oliwy do smażenia", Unit: "some", AmountSource: ai.FromVideo}, {Original: "olej", Name: "olej", NameAfterAmount: "oleju", Unit: "some", AmountSource: ai.FromVideo}},
			"70 g oliwy stated; 1 garść bazylii stated; 300 g makaronu guessed; sól do smaku stated; ser do smaku stated; 20 g masła guessed; trochę oleju stated",
		},
		"the AI mixes up the numbers": {
			[]ai.Ingredient{heard(3, "cukier", "cukru", 10, "g", "10 g cukru")},
			"70 g oliwy stated; 1 garść bazylii stated; 300 g makaronu guessed; sól do smaku stated; ser do smaku stated; 20 g masła guessed; 10 g cukru video",
		},
	} {
		d, ok := Watched(text(), watched(c.seen...), source, words)
		if got := show(d); got != c.want || !ok {
			t.Errorf("%s:\n got %s\nwant %s", name, got, c.want)
		}
		if d.Recipe.Title != "Makaron z pesto" || d.Recipe.Language != "pl" {
			t.Errorf("%s: title %q", name, d.Recipe.Title)
		}
		// Only the step with a number that the text doesn't have is marked.
		if st := d.Recipe.Steps; len(st) != 4 || !st[0].FromVideo || st[1].FromVideo || st[2].FromVideo || !st[3].Guessed || st[3].FromVideo {
			t.Errorf("%s: steps %+v", name, st)
		}
		if slices.Contains(d.Missing, "time") || slices.Contains(d.Missing, "steps") {
			t.Errorf("%s: missing %v", name, d.Missing)
		}
	}
}

func TestWatched(t *testing.T) {
	words := lang.Get("pl")
	full := &ai.Answer{HasRecipe: true, Title: "Zupa", Categories: []string{"soup"},
		Sections: []ai.Section{{Name: "Baza", Ingredients: []ai.Ingredient{heard(0, "woda", "wody", 1, "l", "litr wody")}}, {Name: "Dodatki", Ingredients: []ai.Ingredient{heard(0, "sól", "soli", 1, "pinch", "a pinch")}}},
		Steps:    []ai.Step{{Text: "Gotuj pół godziny.", Source: ai.FromVideo}}, Missing: []ai.Gap{{What: "temperature", Where: "gotowanie zupy"}}}

	four := 4.0
	full.Servings, full.CookMinutes = &four, &four
	full.Missing = append(full.Missing, ai.Gap{What: "ingredients", Where: "coś jeszcze"})
	// Nothing in the text: everything comes from the video.
	for _, text := range []*store.Draft{nil, {Recipe: store.Recipe{Title: "Opis"}}} {
		d, ok := Watched(text, full, "", words)
		if got := show(d); !ok || got != "[Baza]; 1 l wody video; [Dodatki]; 1 szczypta soli video" || d.Recipe.Title != "Zupa" || !d.Recipe.Steps[0].FromVideo || strings.Join(d.Missing, " ") != "temperature" || d.Recipe.Servings != nil || d.Recipe.CookMinutes != nil {
			t.Errorf("%v %s %+v", ok, got, d)
		}
	}
	// The video has no recipe, but the text has a part of one.
	half := &store.Draft{Missing: []string{"steps"}, Recipe: store.Recipe{Title: "Placek", Sections: []store.Section{{Ingredients: []store.Ingredient{in(1, "mąka", "mąki", 200, "g", store.Stated, "200 g mąki")}}}}}
	d, ok := Watched(half, &ai.Answer{Title: "Reklama"}, "200 g mąki", words)
	if !ok || show(d) != "200 g mąki stated" || strings.Join(d.Missing, " ") != "steps" || d.Recipe.Title != "Placek" {
		t.Errorf("%v %+v", ok, d)
	}
	// Neither has one.
	if _, ok := Watched(nil, &ai.Answer{Title: "Reklama"}, "", words); ok {
		t.Error("a recipe from nothing")
	}
	// Written steps that tell everything stay as they are.
	half.Missing, half.Recipe.Steps = []string{"amounts"}, []store.Step{{ID: 2, Text: "Piecz 20 minut w 180°C."}}
	d, _ = Watched(half, full, "200 g mąki. Piecz 20 minut w 180°C.", words)
	if len(d.Recipe.Steps) != 1 || d.Recipe.Steps[0].Text != "Piecz 20 minut w 180°C." || len(d.Missing) != 0 {
		t.Errorf("%+v", d)
	}
	// If only the time is missing and the video doesn't tell it, it still is.
	half.Missing, half.Where = []string{"time"}, map[string][]string{"time": {"pieczenie placka"}}
	half.Recipe.Steps = []store.Step{{ID: 2, Text: "Upiecz placek."}}
	d, _ = Watched(half, &ai.Answer{HasRecipe: true, Title: "x"}, "200 g mąki", words)
	if strings.Join(d.Missing, " ") != "time" || d.Where["time"][0] != "pieczenie placka" {
		t.Errorf("%+v", d)
	}
}

func TestClosedGaps(t *testing.T) {
	b := newBuilder("", lang.Get("pl"))
	steps := []store.Step{{Text: "Piecz placek 20 minut w 180°C."}, {Text: "Ugotuj makaron."}, {Text: "Duś sos kwadrans."}, {Text: "Studź krem 10 minut.", Guessed: true}}
	for gap, want := range map[ai.Gap]bool{
		{What: "time", Where: "pieczenie placka"}: true, {What: "temperature", Where: "pieczenie placka"}: true, {What: "time", Where: "duszenie sosu"}: false,
		{What: "time", Where: "gotowanie makaronu"}: false, {What: "temperature", Where: "gotowanie makaronu"}: false, {What: "time", Where: "studzenie kremu"}: false,
		{What: "time"}: true, {What: "steps", Where: "pieczenie placka"}: false,
	} {
		if got := b.closed(gap, steps); got != want {
			t.Errorf("%+v: %v, want %v", gap, got, want)
		}
	}
}

func TestStepsToCheck(t *testing.T) {
	b := newBuilder("Piecz 20 minut w 180°C, potem pół godziny studź. Grill at 185 for 18-22 mins. Podziel na 8 części. B: 43 T: 15 W: 30", lang.Get("pl"))
	for step, safe := range map[string]bool{
		"Piecz 20 minut w 180°C.": true, "Studź pół godziny.": true, "Przekrój na pół i usmaż z obu stron.": true, "Wymieszaj.": true,
		"Grilluj w 185 stopniach przez 18–22 minuty.": true, "Podziel na 8 części.": true,
		"Gotuj przez 15 minut.": false, "Smaż 43 sekundy.": false, "Piecz w 30°C.": false, "Piecz 20 godzin.": false, "Podziel na 9 części.": false,
		"Piecz 25 minut.": false, "Duś kwadrans.": false, "Smaż przez minutę.": false, "Gotuj godzinę.": false,
	} {
		if got := b.numbersInSource(step); got != safe {
			t.Errorf("%q: %v, want %v", step, got, safe)
		}
	}
}

func TestInDigits(t *testing.T) {
	for in, want := range map[string]string{
		"two hundred and fifty grams": "250 grams", "sto pięćdziesiąt pięć ml": "155 ml", "dwie trzy łyżki": "2 3 łyżki", "twenty-five minutes": "25 minutes",
		"pięćset gramów": "500 gramów", "one and a half cups": "1 1/2 cups", "dwie i pół łyżki": "2 1/2 łyżki", "one and 1/2 cups": "1 1/2 cups", "2 and ¾ cups": "2 ¾ cups",
		"twenty-five and a half grams": "25 1/2 grams", "sto dwadzieścia i pół grama": "120 1/2 grama", "mąka, dwie i pół łyżki": "mąka 2 1/2 łyżki", "one, and a half cups of milk": "1 1/2 cups of milk", "dwie, i pół łyżki": "2 1/2 łyżki", "1 and 1/2-inch": "1 and 1/2-inch", "one and halfway": "1 and halfway", "2,5 kg": "2,5 kg", "bez liczb": "bez liczb", "": "",
	} {
		if got := inDigits(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
