package ingredient

import (
	"testing"
)

func TestCategory(t *testing.T) {
	pl := language(t, "pl")
	for n, want := range map[float64]string{1: "one", 2: "few", 4: "few", 5: "many", 12: "many", 22: "few", 25: "many", 1.5: "other", 0.5: "other"} {
		if got := pl.Category(n); got != want {
			t.Errorf("pl %g: %q, want %q", n, got, want)
		}
	}
	en := language(t, "en")
	for n, want := range map[float64]string{1: "one", 2: "other", 1.5: "other", 0.5: "one"} {
		if got := en.Category(n); got != want {
			t.Errorf("en %g: %q, want %q", n, got, want)
		}
	}
	if got := len(pl.Examples()); got != 4 {
		t.Errorf("pl has %d examples, want 4", got)
	}
	if got := len(en.Examples()); got != 2 {
		t.Errorf("en has %d examples, want 2", got)
	}
}

func TestScale(t *testing.T) {
	pl := language(t, "pl")
	eggs := func(phrase, after string) (Forms, bool) {
		if phrase == "jajko" && after == "one" {
			return Forms{"jajko", "jajka", "jajek", "jajka"}, true
		}
		return Forms{}, false
	}
	for _, c := range []struct {
		line   string
		name   string // basic form, as drafts have it
		factor float64
		want   string
	}{
		{"2 łyżki masła", "", 2, "4 łyżki masła"},
		{"1 łyżka oliwy", "", 0.5, "½ łyżki oliwy"},
		{"1 łyżka oliwy", "", 4.0 / 3, "1⅓ łyżki oliwy"},
		{"250 g mąki", "", 4.0 / 3, "335 g mąki"},
		{"3 g drożdży", "", 0.5, "1,5 g drożdży"},
		{"50 g masła", "", 1.0 / 3, "17 g masła"},
		{"750 ml mleka", "", 2, "1500 ml mleka"},
		{"1 kg ziemniaków", "", 2.0 / 3, "0,67 kg ziemniaków"},
		{"1-2 ząbki czosnku", "", 2, "2–4 ząbki czosnku"},
		{"1-2 ząbki czosnku", "", 0.25, "¼–½ ząbka czosnku"},
		{"1-2 ząbki czosnku", "", 0.1, "¼ ząbka czosnku"},
		{"sól do smaku", "", 3, "sól do smaku"},
		{"trochę oleju", "", 3, "trochę oleju"},
		{"7 jajek", "", 2, "14 jajek"},
		// Name forms: stored, basic, remembered, then neutral.
		{"3 jajka", "jajko", 4.0 / 3, "4 jajka"},
		{"2 jajka", "jajko", 0.5, "1 jajko"},
		{"3 jajka", "jajko", 2, "6 jajek"},
		{"2 jajka", "jajko", 0.75, "1½ jajka"},
		{"2 cebule", "cebula", 3, "cebula: 6"},
		{"2 cebule", "", 3, "cebule: 6"},
		{"1 szalotka", "szalotka", 1, "1 szalotka"},
	} {
		p := pl.Parse(c.line)
		if c.name != "" {
			p.Name = c.name
		}
		if got := pl.String(pl.Scale(p, c.factor, eggs)); got != c.want {
			t.Errorf("%q × %g = %q, want %q", c.line, c.factor, got, c.want)
		}
	}
}

func TestScaleKeepsTheStoredLine(t *testing.T) {
	pl := language(t, "pl")
	p := pl.Parse("2 jajka")
	before := *p.Amount
	pl.Scale(p, 3, nil)
	if *p.Amount != before {
		t.Errorf("the stored amount changed to %g", *p.Amount)
	}
}

func TestFormKey(t *testing.T) {
	pl := language(t, "pl")
	for _, c := range []struct {
		line, name, phrase, after string
		ok                        bool
	}{
		{"3 jajka", "jajko", "jajko", "one", true},
		{"3 jajka", "", "jajka", "few", true},
		{"5 jajek", "", "jajek", "many", true},
		{"1-2 cebule", "", "cebule", "few", true},
		{"2 łyżki masła", "", "", "", false},
		{"jajka: 3", "", "", "", false},
		{"sól do smaku", "", "", "", false},
	} {
		p := pl.Parse(c.line)
		if c.name != "" {
			p.Name = c.name
		}
		phrase, after, ok := pl.FormKey(p)
		if phrase != c.phrase || after != c.after || ok != c.ok {
			t.Errorf("%q: %q %q %v, want %q %q %v", c.line, phrase, after, ok, c.phrase, c.after, c.ok)
		}
	}
}

func TestCheckForms(t *testing.T) {
	pl, en := language(t, "pl"), language(t, "en")
	for _, c := range []struct {
		phrase string
		forms  Forms
		want   bool
	}{
		{"jajko", Forms{"jajko", "jajka", "jajek", "jajka"}, true},
		{"duże jajko", Forms{"duże jajko", "duże jajka", "dużych jajek", "dużego jajka"}, true},
		{"pierś z kurczaka", Forms{"pierś z kurczaka", "piersi z kurczaka", "piersi z kurczaka", "piersi z kurczaka"}, true},
		{"Ząbek", Forms{"ząbek", "ząbki", "ząbków", "ząbka"}, true},
		{"jajko", Forms{"jajko", "jajka", "", "jajka"}, false},
		{"jajko", Forms{"jajko", "jajka", "dwa jajka", "jajka"}, false},
		{"jajko", Forms{"jajko", "jajka", "cebul", "jajka"}, false},
		{"pierś z kurczaka", Forms{"pierś z kurczaka", "piersi w kurczaku", "piersi z kurczaka", "piersi z kurczaka"}, false},
		{"", Forms{}, false},
	} {
		if got := pl.CheckForms(c.phrase, c.forms); got != c.want {
			t.Errorf("pl %q %v: %v, want %v", c.phrase, c.forms, got, c.want)
		}
	}
	if !en.CheckForms("egg", Forms{One: "egg", Other: "eggs"}) {
		t.Error("English needs only one and other")
	}
}

// TestScaleTypedCups: a US cup that was typed is grams with the cup in
// brackets, and both follow the servings. A cup of 250 ml, as version 1.3.0
// stored the same words, stays cups here: Show converts it.
func TestScaleTypedCups(t *testing.T) {
	en := language(t, "en")
	typed := en.Parse("2 cups flour")
	stored := Parts{Amount: num(2), Unit: "cup_250", NameAfterAmount: "flour", Remark: "250 g"}
	for factor, want := range map[float64][2]string{
		1:   {"240 g flour (2 cups)", "2 cups flour (250 g)"},
		0.5: {"120 g flour (1 cup)", "1 cup flour (125 g)"},
		1.5: {"360 g flour (3 cups)", "3 cups flour (375 g)"},
		3:   {"720 g flour (6 cups)", "6 cups flour (750 g)"},
	} {
		for i, p := range []Parts{typed, stored} {
			if got := plain(en.String(en.Scale(p, factor, nil))); got != want[i] {
				t.Errorf("× %g: %q, want %q", factor, got, want[i])
			}
		}
	}
}
