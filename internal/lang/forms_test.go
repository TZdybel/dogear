package lang

import (
	"strings"
	"testing"

	"github.com/TZdybel/dogear/internal/textfold"
)

func TestFormsOf(t *testing.T) {
	for _, c := range []struct {
		code  string
		want  bool
		pairs string
	}{
		{"pl", true, `jajko jajek, jajka jajko, jajko jaja, jajkami jajek, mąka mąki, masło maśle, kurczak kurczakiem, czosnek czosnku,
			boczek boczku, ogórek ogórki, ogórek ogórków, marchewka marchewek, marchew marchewki, cukier cukru, koper kopru, ser sera,
			ser serów, sól soli, pierś piersi, dynia dyni, dynia dynią, krewetka krewetek, pieczarki pieczarek, jabłko jabłek, śliwka śliwek,
			groszek groszku, wiśnie wiśni, karczek karczku, żeberka żeberek, kaczka kaczki, łazanki łazanek, szałwia szałwii, mak maku,
			topinambur topinamburu, kalarepa kalarepy, halibut halibuta, mięso mięsa, ziemniaki ziemniaków, śmietana śmietany,
			cytryna cytryn, makaron makaronu, por pora, seler selera, twaróg twarogu, udka udek, ryba ryby, udo uda, ryż ryżem,
			kokosowe kokosowego, pszenna pszennej, mielone mielonego, słodka słodkiej, słodki słodkiego, suszone suszonych,
			pomidory pomidorki, cebula cebulka, koper koperek`},
		{"pl", false, `sól fasola, sól solona, mak mąka, mak makaron, ser serek, ser seler, por porzeczki, pesto pestki, śmietana śmietanka,
			ryż ryżowy, cukier cukinia, kurczak kurkuma, mięso mięta, olej oliwa, mięso mieści, orzechy orzechowe,
			kasza kaszanka, pomidor pomidorowy, biała gorzka, biała białko, słodka ostra, drobiowy warzywny,
			sałata sałatka, cynamon cynamonki, 2 3, 10 100`},
		{"en", true, `egg eggs, tomato tomatoes, berry berries, potatoes potato, onion onions, leaf leaves, anchovies anchovy,
			peach peaches, shrimp shrimps, carrots carrot, kohlrabi kohlrabis`},
		{"en", false, `egg eggplant, butter buttermilk, corn cornstarch, ham hamburger, pea peanut, pea pear, rice ricotta, bell belly,
			cream creamy, lime limeade`},
	} {
		for pair := range strings.SplitSeq(c.pairs, ",") {
			words := strings.Fields(textfold.Fold(pair))
			for range 2 {
				if got := Get(c.code).FormsOf(words[0])(words[1]); got != c.want {
					t.Errorf("%s: is %s a form of %s: %v", c.code, words[1], words[0], got)
				}
				words[0], words[1] = words[1], words[0]
			}
		}
	}
}

// Whatever people type, a word is a form of itself, and the check works both ways.
func FuzzFormsOf(f *testing.F) {
	for _, pair := range [][2]string{{"jajko", "jajek"}, {"ł\xff", "żółć"}, {"", "a"}, {"2", "18%"}, {"0", "#"}} {
		f.Add(pair[0], pair[1])
	}
	f.Fuzz(func(t *testing.T, a, b string) {
		for _, code := range Codes() {
			p := Get(code)
			if !p.FormsOf(a)(a) {
				t.Errorf("%s: %q is no form of itself", code, a)
			}
			if p.FormsOf(a)(b) != p.FormsOf(b)(a) {
				t.Errorf("%s: %q and %q depend on the order", code, a, b)
			}
		}
	})
}
