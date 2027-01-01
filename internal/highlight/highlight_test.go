package highlight

import (
	"strconv"
	"strings"
	"testing"

	"github.com/TZdybel/dogear/internal/lang"
	"github.com/TZdybel/dogear/internal/temperature"
)

func finder(code string) *Finder {
	words := lang.Get(code)
	return New(words, temperature.New(words))
}

// Times and temperatures are in square brackets.
func TestSplit(t *testing.T) {
	for code, steps := range map[string][]string{
		"pl": {
			"Gotuj na małym ogniu [20 minut].",
			"Podpiecz je [8 minut] w [180°C].",
			"Jajka gotuj [6 i pół minuty], ostudź i zalej sosem na [30 min].",
			"Piecz [40-45 minut] w [170–180°C], potem [5 do 10 minut] bez pary.",
			"Chłodź [2 godziny].", "Odstaw na [pół godziny] albo na [godzinę].", "Duś [1,5 h] i jeszcze [dwie godziny].",
			"Gotuj [1 godzinę i 15 minut].", "Gotuj [1 h 15 min], mieszając co [kwadrans].",
			"Piecz w [200 stopniach] przez [½ godziny].", "Marynuj [2 dni].",
			"[30 minut] w lodówce", "Piecz: [25 minut]",
			"Dodaj 20 minimarchewek i 2 dniowe bułki.", "Wlej 200 ml wody i 3 łyżki oleju.", "Pokrój na 8 części.", "Schłodź przez noc.",
			"",
		},
		"en": {
			"Simmer for [20 minutes].", "Bake at [350°F] for [25 to 30 minutes].", "Rest the dough [1 1/2 hours].", "Rest [1 and a half hours].",
			"Take a [10-minute] break.", "Cook [an hour and 15 minutes].", "Boil [2 min], then [30 s] more.", "Leave it for [half an hour].",
			"Heat the oven to [180 degrees].", "Add 2 minced onions.", "Cut into 4 hearts.", "Use 500 g of flour.", "Turn the heat down to 5.", "Wait [two hours].",
		},
	} {
		f := finder(code)
		for _, want := range steps {
			step := strings.NewReplacer("[", "", "]", "").Replace(want)
			var got, whole strings.Builder
			for _, p := range f.Split(step) {
				whole.WriteString(p.Text)
				if p.Mark {
					got.WriteString("[" + p.Text + "]")
				} else {
					got.WriteString(p.Text)
				}
			}
			if got.String() != want {
				t.Errorf("%s: got  %s\n   want %s", code, got.String(), want)
			}
			if whole.String() != step {
				t.Errorf("%s: the step changed to %q", code, whole.String())
			}
		}
	}
}

// Behind each time stands how long its timer runs, in seconds. Without a number there
// is none.
func TestSeconds(t *testing.T) {
	for code, steps := range map[string][]string{
		"pl": {
			"Gotuj 20 minut. =1200", "Smaż 30 s, potem 2 min. =30 =120", "Piecz 40-45 minut w 180°C. =2400", "Duś 5 do 10 minut. =300",
			"Gotuj 2 lub 3 minuty. =120", "Jajka gotuj 6 i pół minuty. =390", "Duś 1,5 h. =5400", "Duś dwie godziny. =7200", "Piecz ½ godziny. =1800",
			"Odstaw na pół godziny. =1800", "Odstaw na półtorej godziny. =5400", "Mieszaj co kwadrans. =900", "Piecz godzinę i kwadrans. =4500",
			"Gotuj 1 godzinę i 15 minut. =4500", "Gotuj 1 h 15 min 30 s. =4530", "Gotuj 20 minut i 10 minut. =1200 =600",
			"Gotuj 20 Minut. =1200", "Chłodź 4 godziny. =14400", "Chłodź 5 godzin.", "Marynuj 2 dni.", "Marynuj 12-24 h.", "Miksuj 2 s.", "Piecz w 200 stopniach.", "Piecz 0 minut.",
		},
		"en": {
			"Simmer for 20 minutes. =1200", "Bake for 25 to 30 minutes. =1500", "Rest 1 1/2 hours. =5400", "Rest 1½ hours. =5400", "Rest 1 and a half hours. =5400", "Rest 3/4 hour. =2700",
			"Take a 10-minute break. =600", "Cook an hour and 15 minutes. =4500", "Cook an hour and a half. =5400", "Wait two hours. =7200", "Wait 1\u00a0h\u00a030\u00a0min. =5400",
			"Rest 45 minutes to 1 hour. =2700 =3600", "Chill for 2 days.", "Bake at 350°F.", "Bake 1/0 hours.",
		},
	} {
		f := finder(code)
		for _, want := range steps {
			step, _, _ := strings.Cut(want, " =")
			got := step
			for _, p := range f.Split(step) {
				if p.Seconds != 0 {
					got += " =" + strconv.Itoa(p.Seconds)
				}
			}
			if got != want {
				t.Errorf("%s: got  %s\n   want %s", code, got, want)
			}
		}
	}
}

// Whatever a step says, all parts together are the same text, and none is empty.
func FuzzSplit(f *testing.F) {
	for _, s := range []string{"Piecz 20 minut w 180°C.", "1 hour and\xff 20 minutes", "½ h–2 h", "9 9 9 min min", "180°C (350°F) 5 to"} {
		f.Add(s)
	}
	finders := []*Finder{finder("pl"), finder("en")}
	f.Fuzz(func(t *testing.T, s string) {
		for _, find := range finders {
			var whole strings.Builder
			for _, p := range find.Split(s) {
				if p.Text == "" {
					t.Errorf("%q has an empty part", s)
				}
				if p.Seconds < 0 || p.Seconds > longest || p.Seconds > 0 && !p.Mark {
					t.Errorf("%q has a timer of %d seconds", p.Text, p.Seconds)
				}
				whole.WriteString(p.Text)
			}
			if whole.String() != s {
				t.Errorf("%q became %q", s, whole.String())
			}
		}
	})
}
