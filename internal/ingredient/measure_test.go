package ingredient

import (
	"strings"
	"testing"
)

// TestReadMeasure: a part of a remark is a measure only if it is nothing else.
func TestReadMeasure(t *testing.T) {
	for code, table := range map[string]map[string]string{
		// The amount and unit, or "" for what is no measure.
		"pl": {
			"półtorej szklanki": "1.5 cup_250", "1 i pół szklanki": "1.5 cup_250", "2–3 łyżki": "2-3 tbsp", "2 lub 3 łyżki": "2-3 tbsp", "1 funt": "1 lb", "2 uncje płynu": "2 fl_oz",
			"2 czubate szklanki": "2 cup_250", "2 szklanki, czubate": "", "1½ szklanki amerykańskiej": "1.5 cup_us", "2 amerykańskie szklanki": "2 cup_us",
			"ok. 2 szklanki": "2 cup_250", "ok.2 szklanki": "2 cup_250", "~2 szklanki": "2 cup_250", "około 30 g": "30 g", "30g": "30 g", "1,5 szkl.": "1.5 cup_250",
			"Dwie płaskie łyżeczki": "2 tsp", "0,5 kg": "0.5 kg", "1.500 g": "1500 g", "0,250 l": "0.25 l", "1.250 kg": "1.25 kg", "8 oz": "8 oz", "2 cups": "2 cup_us", "1 łyżeczka czubata": "1 tsp",
			"pokrojona w kostkę 2 cm": "", "2 cm": "", "1 duża": "", "30%": "", "4 sztuki po 100 g": "", "po 100 g": "", "1 puszka": "", "2 ząbki": "",
			"6 szklanek po posiekaniu": "", "drobny": "", "ok.": "", "około2 łyżki": "", "szklanka": "", "czubata łyżeczka": "", "2 x 100 g": "", "0 g": "",
			"2": "", "2 czubate": "", "2 kubki": "", "typ 500": "", "do smaku": "", "2 pełne garście": "", "30 g lub 2 łyżki": "", "": "", ",": "", "g": "",
		},
		"en": {
			"2 cups": "2 cup_us", "2 US cups": "2 cup_us", "8 oz": "8 oz", "8 ounces": "8 oz", "1 pound": "1 lb", "2 fl. oz.": "2 fl_oz", "1 cup packed": "1 cup_us",
			"half cup": "0.5 cup_us", "1,500 g": "1500 g", "1,000–1,500 ml": "1000-1500 ml", "1,250 kg": "1.25 kg", "2 heaping tbsp": "2 tbsp", "about 1/2 cup": "0.5 cup_us",
			"1 and 1/2 cups": "1.5 cup_us", "one and a half cups": "1.5 cup_us", "1 and 1/2 cups chopped": "", "1 and 1/2-inch": "",
			"6 cups chopped": "", "1 can": "", "1-inch cubes": "", "2 large": "", "softened": "", "14-ounce": "",
		},
	} {
		l := language(t, code)
		for part, want := range table {
			got := ""
			if m, ok := l.readMeasure(part); ok {
				got = amountText(m.Parts) + " " + m.Unit
			}
			if got != want {
				t.Errorf("%s: %q is %q, want %q", code, part, got, want)
			}
		}
	}
}

func TestScaleRemark(t *testing.T) {
	pl, en := language(t, "pl"), language(t, "en")
	for _, c := range []struct {
		lang   *Language
		line   string
		factor float64
		want   string
	}{
		{pl, "240 g mąki (2 szklanki amerykańskie)", 2, "480 g mąki (4 szklanki amerykańskie)"},
		{pl, "240 g mąki (2 szklanki amerykańskie)", 2.5, "600 g mąki (5 szklanek amerykańskich)"},
		{pl, "240 g mąki (2 szklanki amerykańskie)", 0.25, "60 g mąki (½ szklanki amerykańskiej)"},
		{pl, "300 g mąki (2 czubate szklanki)", 3, "900 g mąki (6 czubatych szklanek)"},
		{pl, "300 g mąki (2 szklanki czubate)", 0.5, "150 g mąki (1 szklanka czubata)"},
		{pl, "225 g masła (8 uncji)", 2, "450 g masła (16 uncji)"},
		{pl, "450 g wołowiny (1 funt)", 1.5, "675 g wołowiny (1½ funta)"},
		{pl, "60 ml śmietanki (2 uncje płynu)", 3, "180 ml śmietanki (6 uncji płynu)"},
		{pl, "2 łyżki masła (30 g)", 2, "4 łyżki masła (60 g)"},
		{pl, "400 g cukru (drobny, ok. 2–3 szklanki)", 2, "800 g cukru (drobny, ok. 4–6 szklanek)"},
		{pl, "400 g cukru (1,5 szklanki, drobny)", 2, "800 g cukru (3 szklanki, drobny)"},
		// What tells an amount but can't be scaled goes.
		{pl, "200 g szpinaku (6 szklanek po posiekaniu)", 2, "400 g szpinaku"},
		{pl, "400 g kotletów (mielone, 4 sztuki po 100 g)", 2, "800 g kotletów (mielone)"},
		{pl, "400 g kotletów (po 100 g)", 2, "800 g kotletów"},
		{pl, "400 g pomidorów (1 puszka)", 2, "800 g pomidorów"},
		{pl, "400 g pomidorów (1 duża puszka)", 2, "800 g pomidorów"},
		{pl, "80 g mąki (jedna trzecia szklanki)", 2, "160 g mąki"},
		{pl, "30 g masła (30g/2 łyżki)", 2, "60 g masła"},
		{pl, "30 g mąki (¼ szklanki)", 0.25, "7,5 g mąki"}, // not "¼ szklanki" again
		// Everything else stays.
		{pl, "400 g marchwi (pokrojona w kostkę 2 cm)", 2, "800 g marchwi (pokrojona w kostkę 2 cm)"},
		{pl, "400 g marchwi (w 2 cm plasterki)", 2, "800 g marchwi (w 2 cm plasterki)"},
		{pl, "200 ml śmietanki (30%)", 2, "400 ml śmietanki (30%)"},
		{pl, "200 g mąki (typ 500)", 2, "400 g mąki (typ 500)"},
		{pl, "100 g cebuli (1 duża)", 2, "200 g cebuli (1 duża)"},
		{pl, "200 g mąki (ok.)", 2, "400 g mąki (ok.)"},
		{pl, "200 g mąki (przesiana ,sucha)", 2, "400 g mąki (przesiana ,sucha)"},
		// A glass keeps its size, and what is no size at all goes.
		{pl, "2 szklanki mąki tortowej (250 ml)", 2, "4 szklanki mąki tortowej (250 ml)"},
		{pl, "1½ szklanki cukru (drobny, 250ml)", 2, "3 szklanki cukru (drobny, 250ml)"},
		{pl, "360 g mąki (240 ml, 3 szklanki amerykańskie)", 2, "720 g mąki (240 ml, 6 szklanek amerykańskich)"},
		{pl, "240 g mąki (240 ml, 2 szklanki amerykańskie)", 2, "480 g mąki (240 ml, 4 szklanki amerykańskie)"},
		{pl, "360 g mąki (120 g, 3 szklanki amerykańskie)", 2, "720 g mąki (6 szklanek amerykańskich)"},
		{pl, "1 szklanka mleka (250 ml)", 2, "2 szklanki mleka (500 ml)"},
		{pl, "2 szklanki mąki (300 g)", 2, "4 szklanki mąki (600 g)"},
		// More on top of the amount grows with it, and so do leaves.
		{pl, "120 g mąki (2 łyżki, 1 szklanka amerykańska)", 2, "240 g mąki (4 łyżki, 2 szklanki amerykańskie)"},
		{pl, "30 g szpinaku (1 szklanka amerykańska)", 3, "90 g szpinaku (3 szklanki amerykańskie)"},
		// Light and heavy foods, where it can't be the weight of each.
		{pl, "1 szklanka szpinaku (30 g)", 2, "2 szklanki szpinaku (60 g)"},
		{pl, "½ szklanki rukoli (10 g)", 2, "1 szklanka rukoli (20 g)"},
		{pl, "2 łyżki koperku (5 g)", 2, "4 łyżki koperku (10 g)"},
		{pl, "1 łyżeczka oregano (1 g)", 2, "2 łyżeczki oregano (2 g)"},
		{pl, "1 łyżka miodu (25 g)", 2, "2 łyżki miodu (50 g)"},
		{pl, "1 łyżeczka soli (8 g)", 2, "2 łyżeczki soli (16 g)"},
		{en, "30 g spinach (1 cup)", 2, "60 g spinach (2 cups)"},
		// Here it can, or it is something else.
		{pl, "2 szklanki rukoli (40 g)", 2, "4 szklanki rukoli"},
		{pl, "3 szklanki mąki (120 g)", 2, "6 szklanek mąki"},
		{pl, "1 łyżka masła (200 g)", 2, "2 łyżki masła"},
		{en, "1 kg water (1,000 ml)", 2, "2 kg water (2000 ml)"},
		// Next to something counted, a measure is the amount of all: see total_test.go.
		{pl, "1 puszka pomidorów (400 g)", 2, "2 puszki pomidorów (800 g)"},
		{pl, "2 piersi (300 g)", 2, "4 piersi (600 g)"},
		{pl, "2 garście szpinaku (60 g)", 2, "4 garście szpinaku (120 g)"},
		{pl, "sól do smaku (1 łyżeczka)", 2, "sól do smaku (1 łyżeczka)"},
		{en, "240 g flour (2 cups)", 0.25, "60 g flour (½ cup)"},
		{en, "240 g flour (packed, 2 cups)", 2, "480 g flour (packed, 4 cups)"},
		{en, "200 g spinach (6 cups chopped)", 2, "400 g spinach"},
	} {
		p := c.lang.Parse(c.line)
		// As saved, the line reads as before, and so it does afterwards:
		// scaling is only for showing.
		if got := plain(c.lang.String(c.lang.Scale(p, 1, nil))); got != c.line {
			t.Errorf("%q reads %q", c.line, got)
		}
		if got := plain(c.lang.String(c.lang.Scale(p, c.factor, nil))); got != c.want {
			t.Errorf("%q × %g = %q, want %q", c.line, c.factor, got, c.want)
		}
		if got := plain(c.lang.String(p)); got != c.line {
			t.Errorf("%q: the stored line became %q", c.line, got)
		}
	}
}

// TestRemark: the parts of a remark, with measures as "=2 szklanki".
func TestRemark(t *testing.T) {
	l := language(t, "pl")
	for remark, want := range map[string]string{
		"drobny, 2 szklanki": "drobny|=2 szklanki", "1,5 szklanki,30 g": "=1½ szklanki|=30 g", "2 szklanki amerykańskie, opcjonalnie": "=2 szklanki amerykańskie|opcjonalnie",
		"zimne": "zimne", "": "", " , ": "", "6 szklanek po posiekaniu, 200 g": "6 szklanek po posiekaniu|=200 g",
	} {
		var got []string
		for _, part := range l.Remark(remark) {
			if part.Measure != nil {
				got = append(got, "="+l.Measure(*part.Measure))
			} else {
				got = append(got, part.Text)
			}
		}
		if strings.Join(got, "|") != want {
			t.Errorf("%q: %q, want %q", remark, got, want)
		}
	}
}

// TestSame: is the second amount the first one in another unit?
func TestSame(t *testing.T) {
	l := language(t, "pl")
	const flour, kale, water = 0.5, 0.27, 1
	for _, c := range []struct {
		a, b  string
		grams float64 // in 1 ml, or 0 if not known
		want  bool
	}{
		// Volumes, and weights, are compared directly.
		{"1 szklanka", "250 ml", flour, true}, {"1 szklanka", "200 ml", 0, true}, {"1 cup", "260 ml", 0, true}, {"2 szklanki", "0,5 l", 0, true},
		{"4 łyżki", "¼ szklanki", 0, true}, {"2 cups", "480 ml", flour, true}, {"8 fl oz", "240 ml", 0, true}, {"2–3 szklanki", "500-750 ml", 0, true},
		{"1 funt", "500 g", 0, true}, {"8 oz", "225 g", 0, true}, {"1 funt", "400 g", 0, true}, {"2 funty", "500 g", 0, false}, {"500 g", "30 g", 0, false},
		{"1 cup", "2 łyżki", flour, false}, {"1 kg", "2 funty", 0, true},
		// What one glass holds.
		{"2 szklanki", "250 ml", flour, false}, {"1¼ szklanki", "250 ml", 0, false}, {"1½ szklanki", "240 ml", 0, false}, {"½ szklanki", "250 ml", 0, false}, {"3 cups", "0,25 l", 0, false},
		// Weight and volume, for a food that we know.
		{"2 szklanki", "250 g", flour, true}, {"2 szklanki", "340 g", flour, true}, {"2 szklanki", "180 g", flour, true}, {"2 cups", "120 g", flour, false},
		{"1½ cups", "120 g", flour, false}, {"3 cups", "120 g", flour, false}, {"1 cup", "30 g", flour, false}, {"4 cups", "260 g", kale, true},
		{"240 g", "2 cups", flour, true}, {"1 szklanka", "245 g", water, true}, {"2 cups", "8 oz", flour, true},
		// And for one that we don't.
		{"2 łyżki", "10 g", 0, true}, {"1 łyżka", "20 g", 0, true}, {"2 cups", "300 g", 0, true}, {"3 cups", "120 g", 0, false}, {"1 cup", "500 g", 0, false}, {"2 szklanki", "150 g", 0, false},
	} {
		a, okA := l.readMeasure(c.a)
		b, okB := l.readMeasure(c.b)
		if !okA || !okB {
			t.Fatalf("%q or %q is no measure", c.a, c.b)
		}
		if got := Same(a.Parts, b.Parts, c.grams); got != c.want {
			t.Errorf("%s and %s at %g g/ml: %v, want %v", c.a, c.b, c.grams, got, c.want)
		}
	}
	if Same(Parts{Unit: "g"}, Parts{Amount: num(1), Unit: "g"}, 0) || Same(Parts{Amount: num(1), Unit: "can"}, Parts{Amount: num(400), Unit: "g"}, 0) {
		t.Error("nothing is the same as no amount, or as a can")
	}
}

func FuzzScaleRemark(f *testing.F) {
	for _, remark := range []string{"ok. 2 czubate szklanki", "2–3 łyżki", "drobny, 1,5 szklanki", "30%,", "około", "~", "½"} {
		f.Add(remark, 2.0)
	}
	l := language(f, "pl")
	f.Fuzz(func(t *testing.T, remark string, factor float64) {
		if factor <= 0 || factor > 1000 {
			return
		}
		n := 100.0
		p := Parts{Amount: &n, Unit: "g", Name: "x", Remark: remark}
		if l.Scale(p, factor, nil); p.Remark != remark || n != 100 {
			t.Errorf("%q: the stored line changed", remark)
		}
		_ = l.String(l.Scale(p, factor, nil))
	})
}
