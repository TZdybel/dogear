package temperature

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/TZdybel/dogear/internal/lang"
)

// The tests of package draft have more about °F in imports.

// TestShown: what a step says in both systems.
func TestShown(t *testing.T) {
	for code, table := range map[string]map[string][2]string{ // in °C, in °F; "" is as written
		"en": {
			"Bake at 180°C.": {"", "Bake at 350°F."}, "Bake at 350°F.": {"Bake at 175°C.", ""}, "Bake at 180C for 20 minutes": {"", "Bake at 350°F for 20 minutes"}, "at 180 degrees C": {"", "at 350°F"},
			"at 180–190°C": {"", "at 350–375°F"}, "at 180 to 190 °C": {"", "at 350 to 375°F"}, "between 180° and 190°C": {"", "between 350 and 375°F"}, "at 350 to 375°F": {"at 175 to 190°C", ""},
			// Two that would become one.
			"at 175–180°C": {"", "at 345–355°F"}, "at 345–350°F": {"at 174–177°C", ""}, "at 350–351°F": {"at 177°C", ""},
			// The same temperature twice.
			"at 180°C (350°F)": {"at 180°C", "at 350°F"}, "at 350°F/180°C": {"at 180°C", "at 350°F"}, "at 180°C or 350°F": {"at 180°C", "at 350°F"}, "at 350°F (180°C, fan)": {"at 180°C (fan)", "at 350°F (fan)"}, "at 350F / 180C.": {"at 180°C.", "at 350°F."},
			"at 180 (350°F)": {"at 180°C", "at 350°F"}, "at 180 degrees (350°F)": {"at 180°C", "at 350°F"}, "at 350 degrees (180°C)": {"", "at 350 degrees (350°F)"},
			"at 180–190 degrees (350–375°F)": {"at 180–190°C", "at 350–375°F"},
			// Two temperatures.
			"at 220°C, then 180°C": {"", "at 425°F, then 350°F"}, "at 180°C to 350°F": {"at 180°C to 175°C", "at 350°F to 350°F"}, "at 350°F (160°C fan)": {"at 175°C (160°C fan)", "at 350°F (325°F fan)"}, "at 180C/160C fan": {"", "at 350°F/325°F fan"},
			"at 180/160°C": {"", "at 350/325°F"}, "at 350/325°F": {"at 175/165°C", ""}, "in a 24/180°C oven": {"", "in a 24/350°F oven"},
			// In the food, in the fridge and below zero.
			"until 74°C inside": {"", "until 165°F inside"}, "until 63°C": {"", "until 145°F"}, "until 145°F": {"until 63°C", ""}, "to 37.5°C": {"", "to 100°F"}, "at 4°C": {"", "at 39°F"}, "at 0 to 4°C": {"", "at 32 to 39°F"},
			"at -18°C": {"", "at 0°F"}, "at −18 °C": {"", "at 0°F"}, "at 0°F": {"at -18°C", ""}, "Oven -180°C": {"", "Oven -350°F"}, "Oven – 180°C": {"", "Oven – 350°F"}, "at -20 to -18°C": {"", "at -4 to 0°F"},
			// Differences are no temperatures.
			"lower the heat by 20°C": {"", "lower the heat by 35°F"}, "Reduce by 25°F for a fan oven": {"Reduce by 15°C for a fan oven", ""}, "(20°C less with a fan)": {"", ""}, "drive by 180°C ovens": {"", "drive by 350°F ovens"},
			"about 25°F less": {"about 15°C less", ""}, "reduce the oven temperature by 20°C": {"", "reduce the oven temperature by 35°F"}, "to 40°C more or less": {"", "to 105°F more or less"}, "20°C less or more": {"", "70°F less or more"},
			"raise the heat and add milk by 40°C": {"", ""},
			// A number without a scale is not °F, and other words in brackets make
			// another temperature of it.
			"Bake at 180 degrees (80°C inside).": {"", "Bake at 180 degrees (175°F inside)."}, "at 180°F (80°C inside)": {"at 82°C (80°C inside)", "at 180°F (175°F inside)"}, "at 350 degrees/180°C": {"", "at 350 degrees/350°F"},
			"until 75°C (165°F inside)": {"until 75°C (74°C inside)", "until 165°F (165°F inside)"}, "for 75 (165°F inside)": {"for 75 (74°C inside)", ""}, "at 180°C (350°F, gas 4)": {"at 180°C (gas 4)", "at 350°F (gas 4)"}, "at 180°C (350°F": {"at 180°C (175°C", "at 350°F (350°F"},
			// One sign, but not for both numbers.
			"at 350F/325° or 160°C fan": {"at 175°C/325° or 160°C fan", "at 350F/325° or 325°F fan"}, "at 160 degrees or 165°F": {"at 71 or 74°C", ""}, "at 375/325°F or 160°C": {"at 190/165°C or 160°C", "at 375/325°F or 325°F"}, "at 180 degrees to 350°F": {"at 180 degrees to 175°C", ""}, "at 145°/220°F": {"at 145°/105°C", ""},
			"145℃-37°F": {"145℃-3°C", "300°F-37°F"}, "at 98°F (37 C) now": {"at 37°C now", "at 98°F now"}, "Bake at 37 C/98F": {"Bake at 37°C", "Bake at 98°F"}, "180–190°C (350–450°F)": {"180–190°C (175–230°C)", "350–375°F (350–450°F)"},
			// The author's own value counts, also for differences and what is unclear.
			"reduce by 20°C (35°F)": {"reduce by 20°C", "reduce by 35°F"}, "increase by 25°F (15°C).": {"increase by 15°C.", "increase by 25°F."}, "20°C (35°F) less": {"20°C less", "35°F less"}, "20°C/35°F less": {"20°C less", "35°F less"}, "At 43°C (110°F) lower the heat": {"At 43°C lower the heat", "At 110°F lower the heat"},
			"reduce by 20°C (90°F)": {"", ""}, "reduce by 25°F (165°F inside)": {"reduce by 15°C (74°C inside)", ""},
			// A sign as a word.
			"minus 18°C": {"", "0°F"}, "at minus 4°F": {"at -20°C", ""}, "Freeze (minus 18 °C)": {"", "Freeze (0°F)"}, "the usual temperature minus 20°C": {"", ""}, "180°C minus 20°C": {"", "350°F minus 20°C"}, "minus 18 to minus 20°C": {"", ""},
			// After a comma comes something else.
			"at 180°C (350°F, middle rack)": {"at 180°C (middle rack)", "at 350°F (middle rack)"}, "at 180 (350°F, middle rack)": {"at 180°C (middle rack)", "at 350°F (middle rack)"},
			// Nothing to convert.
			"a 24 cm tin": {"", ""}, "180 g flour": {"", ""}, "at 350 degrees": {"", ""}, "2 C flour": {"", ""}, "12 C flour": {"", ""}, "Cook 5 Fries": {"", ""}, "1180°C": {"", ""}, "1.180°C": {"", ""}, "vitamin C": {"", ""}, "": {"", ""},
			// Lines stay lines.
			"Heat to 180°C.\nBake.": {"", "Heat to 350°F.\nBake."},
		},
		"pl": {
			"Piecz w 180°C.": {"", "Piecz w 350°F."}, "w 180 stopniach C": {"", "w 350°F"}, "w 180 stopniach": {"", ""}, "od 180 do 190°C": {"", "od 350 do 375°F"}, "między 180 a 190 st. C": {"", "między 350 a 375°F"},
			"w 180 stopniach (350°F)": {"w 180°C", "w 350°F"}, "180 stopni (350°F)": {"180°C", "350°F"}, "180 stopni/350°F": {"180°C", "350°F"}, "180 st. lub 350 st. F": {"180°C", "350 st. F"}, "30 stopni (350°F)": {"30 stopni (175°C)", ""},
			"180 stopni do 190 stopni C": {"", "350 do 375°F"}, "180°C termoobieg (200°C góra-dół)": {"", "350°F termoobieg (400°F góra-dół)"},
			"zmniejsz temperaturę o 20°C": {"", "zmniejsz temperaturę o 35°F"}, "(termoobieg 20°C mniej)": {"", "(termoobieg 35°F mniej)"}, "mniej więcej 180°C": {"", "mniej więcej 350°F"},
			"Podgrzej mleko do 105°F mniej więcej": {"Podgrzej mleko do 41°C mniej więcej", ""}, "do 40°C mniej więcej": {"", "do 105°F mniej więcej"}, "do 40°C mniej lub więcej": {"", "do 105°F mniej lub więcej"}, "woda o 105°F": {"woda o 41°C", ""}, "wodę o temperaturze 40°C": {"", "wodę o temperaturze 105°F"},
			"piecz o 20°C niżej": {"", "piecz o 35°F niżej"}, "Obniż temperaturę w piekarniku o 20°C": {"", "Obniż temperaturę w piekarniku o 35°F"}, "Zwiększ ogień i wlej wodę o 40°C": {"", ""}, "Zmniejsz ogień, wlej wodę o 40°C": {"", ""},
			"Piecz karkówkę w 180 stopniach (80°C w środku mięsa).": {"", "Piecz karkówkę w 180 stopniach (175°F w środku mięsa)."}, "w 200 stopniach (96°C w środku)": {"", "w 200 stopniach (205°F w środku)"}, "w 180° (75°C w środku)": {"", "w 180° (165°F w środku)"},
			"w 180 (350°F, z termoobiegiem)": {"w 180°C (z termoobiegiem)", "w 350°F (z termoobiegiem)"}, "170-180 st.C": {"", "340–350°F"}, "350 st.F": {"175°C", ""},
			"w minus 18°C": {"", "w 0°F"}, "180°C (350°F góra dół)": {"180°C (góra dół)", "350°F (góra dół)"},
			"Tortownica 24 cm, 180 g mąki": {"", ""}, "do 37,5°C": {"", "do 100°F"},
		},
	} {
		r := New(lang.Get(code))
		for in, want := range table {
			for i, got := range []string{r.Celsius(in), r.Fahrenheit(in)} {
				if want[i] == "" {
					want[i] = in
				}
				if got != want[i] {
					t.Errorf("%s, %q: %q, want %q", code, in, got, want[i])
				}
			}
		}
	}
}

// TestDifferences: the words around a number of degrees tell a difference from a
// temperature. If they don't do so clearly, the number stays as it is written.
func TestDifferences(t *testing.T) {
	type table map[string]string // to what it becomes in the other scale
	for code, kinds := range map[string]struct{ differences, temperatures, unclear table }{
		"pl": {
			differences: table{
				"ustaw temperaturę o 20°C niższą": "ustaw temperaturę o 35°F niższą", "w temperaturze o 20°C niższej.": "w temperaturze o 35°F niższej.", "w temperaturze niższej o 20°C": "w temperaturze niższej o 35°F", "o 25°F niższą": "o 15°C niższą",
				"Zredukuj temperaturę o 20°C": "Zredukuj temperaturę o 35°F", "skręcamy piekarnik o 20°C": "skręcamy piekarnik o 35°F", "Temperaturę zmniejszamy o 20–30°C.": "Temperaturę zmniejszamy o 35–55°F.", "powinna być o 10°C mniejsza": "powinna być o 20°F mniejsza",
				"zmniejsz temperaturę piekarnika z termoobiegiem jeszcze o 20°C": "zmniejsz temperaturę piekarnika z termoobiegiem jeszcze o 35°F", "termoobieg: 20°C mniej": "termoobieg: 35°F mniej", "o 20 stopni C wyższa": "o 35°F wyższa",
			},
			temperatures: table{
				"woda o 105°F": "woda o 41°C", "Dodaj wodę o 40°C.": "Dodaj wodę o 105°F.", "mniej więcej 40°C": "mniej więcej 105°F", "do 40°C mniej więcej": "do 105°F mniej więcej", "obniż do 160°C": "obniż do 325°F", "Zmniejsz ogień. Podgrzej do 40°C.": "Zmniejsz ogień. Podgrzej do 105°F.",
				"Zwiększ ogień i smaż w 180°C": "Zwiększ ogień i smaż w 350°F", "Piecz w 180°C, niżej niż zwykle": "Piecz w 350°F, niżej niż zwykle",
			},
			unclear: table{"do 105°F więcej nie grzej": "", "Zwiększ ogień i wlej wodę o 40°C": "", "odejmij 20°C": "", "dodaj 20°C": "", "zmniejsz o ok. 20°C": "", "zmniejsz temperaturę 20°C": "", "o 20°C zmniejsz temperaturę": "", "Podgrzej do 40°C i zmniejsz ogień": "", "nie więcej niż 40°C": "", "zmniejsz o 100°C": ""},
		},
		"en": {
			differences: table{
				"reduce by 20°C.": "reduce by 35°F.", "turn it down by 25°F": "turn it down by 15°C", "about 25°F less": "about 15°C less", "a temperature 25°F lower": "a temperature 15°C lower", "turn the oven up by 50°F to 425°F": "turn the oven up by 30°C to 220°C", "lower by 20°C": "lower by 35°F",
			},
			temperatures: table{
				"warm milk to 110°F": "warm milk to 43°C", "40°C more or less": "105°F more or less", "reduce to 350°F": "reduce to 175°C", "When the oven reaches 350°F lower the rack.": "When the oven reaches 175°C lower the rack.", "Lower the heat. Warm it to 40°C.": "Lower the heat. Warm it to 105°F.",
			},
			unclear: table{"When the milk reaches 110°F lower the heat.": "", "When it reaches 40°C lower the heat.": "", "Add 110°F water": "", "subtract 20°C": "", "reduce the heat 25°F": "", "(20°C less with a fan)": "", "not more than 110°F": "", "raise the heat and add milk by 40°C": "", "reduce by 100°C": ""},
		},
	} {
		r := New(lang.Get(code))
		for name, cases := range map[string]table{"difference": kinds.differences, "temperature": kinds.temperatures, "unclear": kinds.unclear} {
			for in, want := range cases {
				if want == "" {
					want = in
				}
				to := r.Fahrenheit
				if strings.Contains(in, "F") {
					to = r.Celsius
				}
				if got := to(in); got != want {
					t.Errorf("%s, %s, %q: %q, want %q", code, name, in, got, want)
				}
			}
		}
	}
}

// TestCelsiusStays: in metric, a step without °F is shown as it is stored, letter
// by letter.
func TestCelsiusStays(t *testing.T) {
	r, count := New(lang.Get("pl")), 0
	numbers := []string{"4", "37,5", "80", "160", "180", "350", "160-180", "350–375", "180 do 190", "180/160", "-18"}
	signs := []string{"", "°", "°C", " °C", "C", " stopni", " stopni C", " stopniach Celsjusza", " st. C", "℃"}
	for _, start := range []string{"Piecz w ", "Zmniejsz o ", "Podgrzej  do ", "Forma 24 cm, ", ""} {
		for _, a := range numbers {
			for _, sign := range signs {
				for _, between := range []string{" (", "/", " lub ", " do ", ", ", " - "} {
					for _, end := range []string{"°C)", " stopni w środku mięsa).", "C, termoobieg)", " g mąki", "°C mniej więcej\n"} {
						for _, b := range []string{"80", "180", "160–170"} {
							count++
							s := start + a + sign + between + b + end
							if got := r.Celsius(s); got != s {
								t.Fatalf("%q became %q", s, got)
							}
						}
					}
				}
			}
		}
	}
	if count < 10000 {
		t.Errorf("only %d steps", count)
	}
}

// TestThereAndBack: imports store °C, and what was on the oven comes back.
func TestThereAndBack(t *testing.T) {
	r := New(lang.Get("en"))
	back := func(f int) {
		in := fmt.Sprintf("Bake at %d°F.", f)
		if got := r.Fahrenheit(r.Celsius(in)); got != in {
			t.Errorf("%q came back as %q", in, got)
		}
	}
	for f := 200; f <= 550; f += 25 {
		back(f)
	}
	for f := 50; f <= 205; f += 5 { // inside meat
		back(f)
	}
}

// TestFolderIsEnough: a made-up language needs only its words.
func TestFolderIsEnough(t *testing.T) {
	packs, err := lang.Load(os.DirFS("../lang/testdata"))
	if err != nil || len(packs) == 0 {
		t.Fatal(packs, err)
	}
	for code, words := range packs {
		r := New(words)
		for in, want := range map[string]string{"en 180 zis 190 gradoj C": "en 350 zis 375°F", "180 gradoj au 350 gradoj F": "350 gradoj F", "malpliigu per 20°C": "malpliigu per 35°F", "per 20°C": "per 70°F", "20°C pli au malpli": "70°F pli au malpli", "20°C pli da": "20°C pli da", "minus 18°C": "0°F"} {
			if got := r.Fahrenheit(in); got != want {
				t.Errorf("%s, %q: %q, want %q", code, in, got, want)
			}
		}
	}
}

func FuzzRewrite(f *testing.F) {
	for _, s := range []string{"180°C (350°F, fan)", "-18 do -20°C", "350/325F", "by 20°C less", "180 (350°F/gas 4)"} {
		f.Add(s)
	}
	r := New(lang.Get("en"))
	f.Fuzz(func(t *testing.T, s string) {
		_, _ = r.Celsius(s), r.Fahrenheit(s)
	})
}
