package otherapps

import (
	"fmt"
	"strings"
	"testing"
)

// written shows sections as "Name: line | line*;", with a star behind each line that
// must stay as it is written.
func written(sections []Section) string {
	var out []string
	for _, sec := range sections {
		var lines []string
		for _, l := range sec.Lines {
			if l.AsWritten {
				l.Text += "*"
			}
			lines = append(lines, l.Text)
		}
		name := sec.Name
		if sec.Step > 0 {
			name += fmt.Sprint("STEP ", sec.Step)
		}
		out = append(out, name+": "+strings.Join(lines, " | "))
	}
	return strings.Join(out, "; ")
}

func TestIngredientLists(t *testing.T) {
	long := strings.Repeat("a", 99)
	for in, want := range map[string]string{
		"2 eggs\nsalt":                      ": 2 eggs | salt",
		"2 eggs\r\n\r\nsalt\rpepper\n\n ":   ": 2 eggs | salt | pepper",
		"":                                  "",
		"\n \r\n":                           "",
		"2 eggs,\u2028beaten":               ": 2 eggs, beaten",
		"400 g Kartoffel(n)\n1/2 cup milk":  ": 400 g Kartoffel(n) | 1/2 cup milk",
		"• 1 cup oats\n-5 g\n* 2 cups milk": ": 1 cup oats | -5 g | 2 cups milk",
		"- – a\n— b\n· c\n◦ d\n▪ e\n● f\n○ g\n▢ h\n☐ i\n□\u00a0j": ": – a | b | c | d | e | f | g | h | i | j",

		"1. 100 g flour\n2. 100 g sugar":                       ": 100 g flour | 100 g sugar",
		"1) flour\n2) 2 eggs\n3) ":                             ": flour | 2 eggs",
		"- 1. flour\n- 2. 2 eggs":                              ": flour | 2 eggs",
		"Dough:\n1. flour\n2. eggs\nSauce:\n1. milk":           "Dough: flour | eggs; Sauce: milk",
		"Dough:\n1. flour\n2. eggs\nSauce:\n3. milk":           "Dough: flour | eggs; Sauce: milk",
		"1. Dough:\n2. flour\n3. eggs\n4. Sauce:\n5. milk":     "Dough: flour | eggs; Sauce: milk",
		"1. For The Pie Crust:\n2 cups flour\n2. Filling:\nx":  "For The Pie Crust: 2 cups flour; Filling: x",
		"1. flour\nsalt\n2. eggs":                              ": 1. flour* | salt | 2. eggs*",
		"1. flour\n3. eggs":                                    ": 1. flour* | 3. eggs*",
		"2. flour\n3. eggs":                                    ": 2. flour* | 3. eggs*",
		"1) 3 eggs":                                            ": 1) 3 eggs*",
		"Eggs:\n1) 3 eggs":                                     "Eggs: 1) 3 eggs*",
		"1.5 l milk\n2 eggs":                                   ": 1.5 l milk | 2 eggs",
		"1.Ei\n2.Milch":                                        ": 1.Ei | 2.Milch",
		"Sauce:\ncream\n# Dough #1\nflour\n###### Top\n#5 can": "Sauce: cream; Dough #1: flour; Top: #5 can",
		"####### a\n**Sauce**\n__Dough__\n**Top:**\n**Side**:": ": ####### a; Sauce: ; Dough: ; Top: ; Side: ",
		"***Sauce***\n# **Dough:**\nfür den Braten :":          "Sauce: ; Dough: ; für den Braten: ",
		"2 eggs:\n**2 cups flour**\n½ cup:\n# 3 eggs":          ": 2 eggs: | **2 cups flour** | ½ cup: | # 3 eggs",
		"**bold\n**a** and **b**\n****\n:\n#\n**":              ": **bold | **a** and **b** | **** | : | # | **",
		"SALT\n\nTopping":                                      ": SALT | Topping",
		long + ":":                                             long + ": ",
		long + "a:":                                            ": " + long + "a:",

		"1 tbsp [recipe:Spice Rub]\n[recipe:Stock]\n[recipe:]\n[photo:x]":                                                                ": 1 tbsp Spice Rub | Stock | [recipe:] | [photo:x]",
		"1.000 g Mehl\n1,000 g flour\n0.125 l\n1.5 kg\n12.345\n1.0000 g\n1000 g\n2 x 1.000 g\n1.000.000 dots":                            ": 1.000 g Mehl* | 1,000 g flour* | 0.125 l | 1.5 kg | 12.345* | 1.0000 g | 1000 g | 2 x 1.000 g* | 1.000.000 dots*",
		"ca. 1.500 g Mehl\nMehl: 1.000 g\n1 Dose (1.000 g) Tomaten\n1'000 g Mehl\n1’000 g Mehl\n1000.125 g\n0.125 l\n(0.125 l)\n1/2.500": ": ca. 1.500 g Mehl* | Mehl: 1.000 g* | 1 Dose (1.000 g) Tomaten* | 1'000 g Mehl* | 1’000 g Mehl* | 1000.125 g | 0.125 l | (0.125 l) | 1/2.500*",
		"3 bis 4 EL Öl\nca. 2 bis 3 Eier\n1 bis 2 TL Senf\n2 oder 3 Eier\n1 und 1/2 Tassen\n½ BIS 1 TL\n1 1/2 bis 2 TL":                  ": 3 bis 4 EL Öl* | ca. 2 bis 3 Eier* | 1 bis 2 TL Senf* | 2 oder 3 Eier* | 1 und 1/2 Tassen* | ½ BIS 1 TL* | 1 1/2 bis 2 TL*",
		"2 to 3 eggs\n2 or 3 eggs\n1 and 1/2 cups\n2 do 3 jajek\n2 lub 3 jajka\n1 i 1/2 szklanki\n4-5 Zwiebeln\n2 EL Mehl":               ": 2 to 3 eggs | 2 or 3 eggs | 1 and 1/2 cups | 2 do 3 jajek | 2 lub 3 jajka | 1 i 1/2 szklanki | 4-5 Zwiebeln | 2 EL Mehl",
		"100 g Zucker und 2 Eier\n2 Eier oder Milch\n200 g Nudeln (2 oder 3 Sorten)":                                                     ": 100 g Zucker und 2 Eier | 2 Eier oder Milch | 200 g Nudeln (2 oder 3 Sorten)",
		"**Use good butter.**\n**Sauce**\n**Hot!:**\n# Now.":                                                                             ": **Use good butter.**; Sauce: ; Hot!: ; Now.: ",
	} {
		if got := written(sectionsOf(linesOf(in))); got != want {
			t.Errorf("%q:\n got %q\nwant %q", in, got, want)
		}
	}
	bold := []textLine{{"Sauce", true}, {"2 eggs", true}, {"salt", false}}
	if got := written(sectionsOf(bold)); got != "Sauce: 2 eggs | salt" {
		t.Errorf("bold in the app: %q", got)
	}
}

func TestStepLists(t *testing.T) {
	var twelve, bare []string
	for i := range 12 {
		twelve = append(twelve, fmt.Sprintf("%d. Do %c", i+1, 'a'+i))
		bare = append(bare, fmt.Sprintf(`{"" "Do %c"}`, 'a'+i))
	}
	for in, want := range map[string]string{
		"1. Mix\n2. Bake":                       `{"" "Mix"} {"" "Bake"}`,
		strings.Join(twelve, "\n\n"):            strings.Join(bare, " "),
		"1) Mix\n\nWait.\n2) Bake":              `{"" "Mix"} {"" "Wait."} {"" "Bake"}`,
		"1.\nMix\n2.\nBake":                     `{"" "Mix"} {"" "Bake"}`,
		"• Mix\n- 1. Bake":                      `{"" "Mix"} {"" "Bake"}`,
		"Dough:\n1. Mix\nSauce:\n1. Cook":       `{"Dough" "Mix"} {"Sauce" "Cook"}`,
		"1. Dough:\n2. Mix\n3. **Sauce**\nStir": `{"Dough" "Mix"} {"Sauce" "Stir"}`,
		// People miss a number or use one twice.
		"1. Mix\n2. Bake\n4. Eat\n4. Rest\n3. Wash":      `{"" "Mix"} {"" "Bake"} {"" "Eat"} {"" "Rest"} {"" "Wash"}`,
		"Preheat to\n350. Bake\n1. Mix\n350. Bake\n0. x": `{"" "Preheat to"} {"" "350. Bake"} {"" "Mix"} {"" "350. Bake"} {"" "0. x"}`,
		"2. Mix":                                   `{"" "2. Mix"}`,
		"1.5 l of water\n2 eggs go in":             `{"" "1.5 l of water"} {"" "2 eggs go in"}`,
		"5 minutes before serving:\nStir":          `{"" "5 minutes before serving:"} {"" "Stir"}`,
		"# Sauce\n**Hot**\nStir\nServe:\nAt once:": `{"Sauce: Hot" "Stir"} {"Serve: At once" ""}`,
		"**Mix all.**\n**Bake it!**\n__Done?__\n**Sauce**\n**Wait…**\nEat": `{"" "**Mix all.**"} {"" "**Bake it!**"} {"" "__Done?__"} {"Sauce" "**Wait…**"} {"" "Eat"}`,
		"Mix.\u2028Rest:\u2029\nAdd [recipe:Rub].":                         `{"" "Mix.\nRest:"} {"" "Add Rub."}`,
		"Mix **well** at 1.000 rpm.\n<b>Bake</b>\n\n":                      `{"" "Mix **well** at 1.000 rpm."} {"" "<b>Bake</b>"}`,
		"": "",
	} {
		if got := strings.Trim(fmt.Sprintf("%q", stepsOf(linesOf(in))), "[]"); got != want {
			t.Errorf("%q:\n got %s\nwant %s", in, got, want)
		}
	}
}

func TestServingsWithColon(t *testing.T) {
	for in, want := range map[string]int{
		"Servings: 4": 4, "servings:4": 4, "Serving : 4 people": 4, "Serves: 6.": 6, "Porcje: 3": 3, "Portionen: 2": 2, "1 serving(s)": 1, "4 Serving(s)": 4,
		"Servings: 6 - 8": 0, "Servings: 4-6": 0, "Servings: 2.5": 0, "about 20 rolls": 0, "Yield: 4": 0, "Servings 4": 0, "Servings:": 0,
	} {
		if got := servings(in); got != want {
			t.Errorf("%q: %d, want %d", in, got, want)
		}
	}
}
