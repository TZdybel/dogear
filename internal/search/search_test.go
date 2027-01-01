package search

import (
	"fmt"
	"strings"
	"testing"

	"github.com/TZdybel/dogear/internal/textfold"
)

func cookbook() []Recipe {
	recipes := []Recipe{
		{"Zupa z dyni", "pl", []string{"dynia dyni", "cebula cebuli", "sól soli"}},
		{"Risotto jesienne", "pl", []string{"ryż arborio ryżu arborio", "dynia Hokkaido dyni Hokkaido", "parmezan parmezanu"}},
		{"Ciasto, które nie mieści się", "pl", []string{"jajko jajka", "mąka pszenna (typ 550) mąki pszennej", "wiórki kokosowe wiórków kokosowych", "mleko mleka", "sól"}},
		{"Curry", "pl", []string{"mleko kokosowe mleka kokosowego", "pierś z kurczaka piersi z kurczaka", "ryż ryżu", "fasola fasoli"}},
		{"Makowiec", "pl", []string{" maku", "ser biały", "serek śmietankowy"}},
		{"Shakshuka", "en", []string{"eggs", "tomatoes", "self-rising flour"}},
		{"Moussaka", "en", []string{"eggplant", "ground beef"}},
	}
	for i := range recipes {
		recipes[i].Title = textfold.Fold(recipes[i].Title)
	}
	return recipes
}

func TestFind(t *testing.T) {
	recipes := cookbook()
	titles := func(places []int) string {
		var out []string
		for _, i := range places {
			out = append(out, recipes[i].Title)
		}
		return strings.Join(out, ", ")
	}
	const all = "zupa z dyni, risotto jesienne, ciasto, ktore nie miesci sie, curry, makowiec, shakshuka, moussaka"
	for _, c := range []struct{ query, byTitle, byIngredients string }{
		{"", all, ""},
		{" , ", all, ""},
		{"dynia", "zupa z dyni", "risotto jesienne"}, // never in both
		{"DYNIĘ", "zupa z dyni", "risotto jesienne"},
		{"jajek", "", "ciasto, ktore nie miesci sie"},
		{"sol", "", "zupa z dyni, ciasto, ktore nie miesci sie"}, // not "fasola"
		{"mąka", "", "ciasto, ktore nie miesci sie"},             // not "maku"
		{"mak", "makowiec", ""},
		{"ser", "", "makowiec"},
		{"kurcz", "", "curry"}, // not typed to its end
		{"ryzem", "", "risotto jesienne, curry"},
		{"kurczak, ryż", "", "curry"},
		{"kurczak z ryżem", "", "curry"},
		{"kurczak dynia", "", ""},
		{"zupa cebula", "", "zupa z dyni"},                            // one in the title, one in the ingredients
		{"mleko kokosowe", "", "curry, ciasto, ktore nie miesci sie"}, // together before apart
		{"świeża dynia", "", "zupa z dyni, risotto jesienne"},         // "fresh" makes no other food
		{"typ 550", "", "ciasto, ktore nie miesci sie"},
		{"z", "zupa z dyni", ""},
		{"egg", "", "shakshuka"}, // not "eggplant"
		{"eggp", "", "moussaka"},
		{"self-rising", "", "shakshuka"},
		{"jajka eggs", "", ""},
		{"mięso", "", ""}, // not "mieści"
		{"nic takiego", "", ""},
		{strings.Repeat("dynia ", 70), "zupa z dyni", ""},
	} {
		byTitle, byIngredients := Find(c.query, recipes)
		if titles(byTitle) != c.byTitle || titles(byIngredients) != c.byIngredients {
			t.Errorf("%q: %q and %q, want %q and %q", c.query, titles(byTitle), titles(byIngredients), c.byTitle, c.byIngredients)
		}
	}
}

// What the title alone finds is found as before.
func FuzzFind(f *testing.F) {
	for _, query := range []string{"zupa", "ser, 100%", "ł\xff", "--", "jaj"} {
		f.Add(query)
	}
	recipes := cookbook()
	f.Fuzz(func(t *testing.T, query string) {
		byTitle, byIngredients := Find(query, recipes)
		times := map[int]int{}
		for _, i := range append(byTitle, byIngredients...) {
			times[i]++
		}
		for i, r := range recipes {
			if times[i] > 1 {
				t.Errorf("%q finds %q twice", query, r.Title)
			}
			if times[i] == 0 && textfold.Match(r.Title, query) {
				t.Errorf("%q no longer finds %q", query, r.Title)
			}
		}
	})
}

// The search runs while people type, on a Raspberry Pi too.
func BenchmarkFind(b *testing.B) {
	var recipes []Recipe
	for i := range 1000 {
		r := Recipe{Title: fmt.Sprintf("przepis numer %d", i), Language: "pl"}
		for j := range 12 {
			r.Ingredients = append(r.Ingredients, fmt.Sprintf("składnik %d składnika %d", i*j%2500, j))
		}
		recipes = append(recipes, r)
	}
	for b.Loop() {
		Find("kurczak z ryżem i marchewką", recipes)
	}
}
