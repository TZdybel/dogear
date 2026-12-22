package nutrition

import (
	"math"
	"strings"
	"testing"

	"github.com/TZdybel/dogear/internal/ingredient"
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
	// "Mango" is a mango in English too, but the table has only Polish names.
	if _, known := Cup(lang.Get("en"), "cup_250", "mango"); known {
		t.Error("the Polish table was used for English")
	}
}

// TestCupNames: the names in the folders and the weights here belong together.
func TestCupNames(t *testing.T) {
	for _, code := range lang.Codes() {
		used := map[string]bool{}
		for _, cup := range lang.Get(code).Cups {
			used[cup.Key] = true
			if _, ok := usCups[cup.Key]; !ok {
				t.Errorf("%s: no weight for %s", code, cup.Key)
			}
			for _, word := range cup.Name {
				if Key(word) != word {
					t.Errorf("%s: %q can't fit a folded name", code, word)
				}
			}
		}
		for key := range usCups {
			if len(used) > 0 && !used[key] {
				t.Errorf("%s: no name for %s", code, key)
			}
		}
	}
	if len(lang.Get("pl").Cups) == 0 {
		t.Error("no Polish names")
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

// TestCaloriesOfCups: a szklanka of flour still counts by the USDA's grams in
// 1 ml, as before.
func TestCaloriesOfCups(t *testing.T) {
	two := 2.0
	r := &store.Recipe{Language: "pl", Sections: []store.Section{{Ingredients: []store.Ingredient{
		{Parts: ingredient.Parts{Amount: &two, Unit: "cup_250", NameAfterAmount: "mąki"}},
		{Parts: ingredient.Parts{Amount: &two, Unit: "cup_250", NameAfterAmount: "mleka"}},
	}}}}
	e := Of(r, nil)
	if len(e.Lines) != 2 || !near(e.Lines[0].Grams, 264) || !near(e.Lines[0].Kcal, 960.96) || !near(e.Lines[1].Grams, 515) {
		t.Errorf("%+v", e.Lines)
	}
}
