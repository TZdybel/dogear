package ingredient

import "testing"

func num(n float64) *float64 { return &n }

func TestShopping(t *testing.T) {
	pl := language(t, "pl")
	for _, c := range []struct {
		parts          Parts
		name, quantity string
	}{
		// As the AI gives them: the basic form is known.
		{Parts{Amount: num(500), Unit: "g", Name: "mąka pszenna", NameAfterAmount: "mąki pszennej"}, "mąka pszenna", "500 g"},
		{Parts{Amount: num(1.5), Unit: "tbsp", Name: "masło", NameAfterAmount: "masła"}, "masło", "1½ łyżki"},
		{Parts{Amount: num(3), Name: "jajka"}, "jajka", "3 sztuki"},
		{Parts{Amount: num(1), Name: "cebula"}, "cebula", "1 sztuka"},
		{Parts{Amount: num(1), AmountMax: num(2), Unit: "clove", Name: "czosnek", NameAfterAmount: "czosnku"}, "czosnek", "1–2 ząbki"},
		{Parts{Amount: num(2), Name: "cebule", Remark: "duże"}, "cebule", "2 sztuki"},
		{Parts{Unit: ToTaste, Name: "sól"}, "sól", "do smaku"},
		{Parts{Name: "natka pietruszki"}, "natka pietruszki", ""},
		{Parts{Name: "mąka", Remark: "do podsypania"}, "mąka", ""},
		// Typed by hand: only the form after the amount is known.
		{pl.Parse("2 łyżki masła"), "2 łyżki masła", ""},
		{pl.Parse("1/2 łyżeczki kminku"), "½ łyżeczki kminku", ""},
		{pl.Parse("trochę oleju"), "trochę oleju", ""},
		// Typed by hand with the name first: the basic form is known.
		{pl.Parse("mąka pszenna 500 g"), "mąka pszenna", "500 g"},
	} {
		name, quantity := pl.Shopping(pl.ToBuy(c.parts, View{Factor: 1}).Shown())
		if name != c.name || quantity != c.quantity {
			t.Errorf("%+v: got %q, %q; want %q, %q", c.parts, name, quantity, c.name, c.quantity)
		}
	}
}

// TestRetyped: what a person wrote on the list is never changed. Only a new amount
// is set apart from the name.
func TestRetyped(t *testing.T) {
	pl, en := language(t, "pl"), language(t, "en")
	flour := Parts{Amount: num(500), Unit: "g", Name: "mąka pszenna", NameAfterAmount: "mąki pszennej"}
	eggs := Parts{Amount: num(3), Name: "jajko", NameAfterAmount: "jajka"}
	for _, c := range []struct {
		l              *Language
		was            Parts
		text           string
		name, quantity string
	}{
		{pl, flour, "400 g mąki pszennej", "mąka pszenna", "400 g"},
		{pl, flour, "~0,5 kg mąki pszennej", "mąka pszenna", "~0,5 kg"},
		{pl, flour, "2–3 szklanki mąki pszennej", "mąka pszenna", "2–3 szklanki"},
		{pl, flour, "mąki pszennej", "mąka pszenna", ""},
		{pl, flour, "500 g mąki żytniej", "500 g mąki żytniej", ""},
		{pl, flour, "500 g dobrej mąki pszennej", "500 g dobrej mąki pszennej", ""},
		{pl, flour, "trochę mąki pszennej", "trochę mąki pszennej", ""},
		{pl, flour, "mąka", "mąka", ""},
		{pl, eggs, "4 jajka", "jajko", "4 sztuki"},
		{pl, eggs, "~4 jajka", "jajko", "~4 sztuki"},
		{pl, eggs, "6 jajek", "6 jajek", ""},
		{pl, eggs, "2 duże jajka", "2 duże jajka", ""},
		{pl, Parts{Amount: num(6), Name: "jajko"}, "jajko: 7", "jajko", "7 sztuk"},
		{pl, Parts{Amount: num(500), Unit: "g", Name: "mąka"}, "mąka 1 kg", "mąka", "1 kg"},
		{pl, Parts{Unit: ToTaste, Name: "cynamon"}, "cynamon 2 łyżeczki", "cynamon", "2 łyżeczki"},
		{pl, Parts{Name: "orzechy"}, "100 g orzechy", "orzechy", "100 g"},
		{pl, pl.Parse("2 łyżki cukru"), "3 łyżki cukru", "3 łyżki cukru", ""}, // the basic form isn't known
		// The units of the list, which no recipe is stored with.
		{en, Parts{Amount: num(4), Unit: "oz", Name: "butter", NameAfterAmount: "butter"}, "5½ oz butter", "butter", "5½ oz"},
		{en, Parts{Amount: num(4), Unit: "oz", Name: "butter", NameAfterAmount: "butter"}, "2 cups butter", "butter", "2 cups"},
	} {
		if name, quantity := c.l.Retyped(c.text, c.was); name != c.name || quantity != c.quantity {
			t.Errorf("%s: got %q, %q; want %q, %q", c.text, name, quantity, c.name, c.quantity)
		}
	}
}

func TestStaple(t *testing.T) {
	pl, en := language(t, "pl"), language(t, "en")
	for _, c := range []struct {
		lang  *Language
		line  string
		want  bool
		parts *Parts
	}{
		{pl, "sól do smaku", true, nil},
		{pl, "sól i pieprz", true, nil},
		{pl, "sól, pieprz", true, nil},
		{pl, "2 szklanki wody", true, nil},
		{pl, "szczypta soli", true, nil},
		{pl, "woda gazowana 1 l", false, nil},
		{pl, "sól morska", false, nil},
		{pl, "200 g mąki", false, nil},
		{pl, "i", false, nil},
		{pl, "", true, &Parts{Amount: num(1), Unit: "l", Name: "Woda", NameAfterAmount: "wody"}},
		{pl, "", true, &Parts{Unit: ToTaste, Name: "kolendra"}},
		{en, "salt and pepper", true, nil},
		{en, "2 cups water", true, nil},
		{en, "sea salt", false, nil},
	} {
		p := c.lang.Parse(c.line)
		if c.parts != nil {
			p = *c.parts
		}
		if got := c.lang.Staple(p); got != c.want {
			t.Errorf("%q %+v: %v, want %v", c.line, p, got, c.want)
		}
	}
}

func TestAdd(t *testing.T) {
	butter := func(n float64) Parts {
		return Parts{Amount: num(n), Unit: "g", Name: "masło", NameAfterAmount: "masła", Original: "masło"}
	}
	got, ok := Add(butter(100), butter(50))
	if !ok || *got.Amount != 150 || got.Name != "masło" || got.NameAfterAmount != "masła" {
		t.Errorf("butter: %+v %v", got, ok)
	}
	b := butter(50)
	b.Name = "Masło"
	if _, ok := Add(butter(100), b); !ok {
		t.Error("case should not matter")
	}
	for name, b := range map[string]Parts{
		"other unit":    {Amount: num(2), Unit: "tbsp", Name: "masło"},
		"other name":    {Amount: num(50), Unit: "g", Name: "masło klarowane"},
		"range":         {Amount: num(50), AmountMax: num(60), Unit: "g", Name: "masło"},
		"no amount":     {Unit: "g", Name: "masło"},
		"a volume":      {Amount: num(50), Unit: "ml", Name: "masło"},
		"same genitive": {Amount: num(50), Unit: "g", Name: "masło klarowane", NameAfterAmount: "masła"},
		"other, typed":  {Amount: num(50), Unit: "g", NameAfterAmount: "masła klarowanego"},
	} {
		if _, ok := Add(butter(100), b); ok {
			t.Errorf("%s: added", name)
		}
	}
	// Typed by hand, only the form after the unit is known.
	typed := Parts{Amount: num(50), Unit: "g", NameAfterAmount: "masła"}
	for _, two := range [][2]Parts{{butter(100), typed}, {typed, butter(100)}} {
		if got, ok := Add(two[0], two[1]); !ok || *got.Amount != 150 || got.Name != "masło" || got.NameAfterAmount != "masła" {
			t.Errorf("typed butter: %+v %v", got, ok)
		}
	}
	for _, two := range [][2]Parts{{butter(200), {Amount: num(1), Unit: "kg", Name: "masło"}}, {{Amount: num(1), Unit: "kg", Name: "masło"}, butter(200)}} {
		if got, ok := Add(two[0], two[1]); !ok || *got.Amount != 1200 || got.Unit != "g" {
			t.Errorf("1 kg and 200 g: %+v %v", got, ok)
		}
	}
	eggs := Parts{Amount: num(2), Name: "jajka"}
	if _, ok := Add(eggs, eggs); ok {
		t.Error("counted names were added")
	}
	salt := Parts{Unit: ToTaste, Name: "sól"}
	if _, ok := Add(salt, salt); ok {
		t.Error("lines to taste were added")
	}
}
