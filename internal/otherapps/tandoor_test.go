package otherapps

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

func tandoorJSON(name, more string) string {
	step := object{"name": "", "instruction": "Cook.", "ingredients": []any{object{"food": object{"name": "egg", "plural_name": "eggs"}, "unit": nil, "amount": 2, "note": "", "is_header": false, "no_amount": false}}, "time": 0}
	return changed(object{"name": name, "steps": []any{step}}, more)
}

// tandoorZIP is the ZIP of one recipe.
func tandoorZIP(t testing.TB, recipe string, more ...file) []byte {
	t.Helper()
	return pack(t, append([]file{{"recipe.json", recipe}}, more...)...)
}

func oneTandoor(t *testing.T, more string) (Recipe, map[string]int) {
	t.Helper()
	e, err := read(pack(t, file{"1.zip", string(tandoorZIP(t, tandoorJSON("Soup", more)))}))
	if err != nil || e.App != "tandoor" || len(e.Recipes) != 1 {
		t.Fatalf("%s: %+v %v", more, e, err)
	}
	return e.Recipes[0], e.Lost
}

// step is a step of Tandoor with these ingredients.
func step(name, text, ingredients string) string {
	quoted, _ := json.Marshal(text)
	return `{"name":"` + name + `","instruction":` + string(quoted) + `,"ingredients":[` + ingredients + `]}`
}

func TestTandoor(t *testing.T) {
	flour := `{"food":{"name":"flour","supermarket_category":{"name":"SECRET"}},"unit":{"name":"g","description":"SECRET"},"amount":500.0,"note":"sifted","order":0,"is_header":false,"no_amount":false,"always_use_plural_unit":true}`
	r, lost := oneTandoor(t, `"name":" Soup ","description":"**Good**","keywords":[{"name":"Main","icon":"SECRET","created_at":"SECRET"},{"name":"Zupy"}],"working_time":20,"waiting_time":35,"internal":true,
		"nutrition":{"id":1,"carbohydrates":70.0,"fats":3.333333,"proteins":12.5,"calories":500.0,"source":"me"},"servings":4,"servings_text":"portions","source_url":"https://e.com/x",
		"steps":[{"name":"Dough","instruction":"Mix.\n\n1. knead\n2. rest","ingredients":[`+flour+`],"time":10,"order":0,"show_as_header":true,"type":"TEXT"},
			{"name":"","instruction":null,"ingredients":[],"time":5},{"name":"Rest","instruction":"","ingredients":[],"time":0},{"name":"","instruction":" ","ingredients":[],"time":null}]`)
	want := `{File:1.zip Title:Soup Description:**Good** Source:https://e.com/x Created:0001-01-01 00:00:00 +0000 UTC Servings:4 Prep:20 Cook:35 Stars:0 Labels:[Main Zupy] Sections:[{Name: Lines:[{Text:500 g flour (sifted) AsWritten:false}] Step:0}] Steps:[{Title:Dough (10 min) Text:Mix.

1. knead
2. rest} {Title:5 min Text:} {Title:Rest Text:}] Notes: Calories:500 kcal Facts:[{Kind:nutrition Text:protein 12.5 g, fat 3.33 g, carbohydrate 70 g, source: me}] Picture:<nil> Language: FromDogear:false}`
	if got := fmt.Sprintf("%+v", r); got != want || len(lost) != 0 {
		t.Errorf("got\n%s\nwant\n%s\nlost %v", got, want, lost)
	}

	for more, want := range map[string]string{ // servings, preparation, cooking, calories, facts
		`"servings":1,"servings_text":""`:         "1 0 0  []",
		`"servings":0,"servings_text":""`:         "0 0 0  []",
		`"servings":6,"servings_text":"Personen"`: "6 0 0  []",
		`"servings":12,"servings_text":"muffins"`: "0 0 0  [{yield 12 muffins}]",
		`"servings":0,"servings_text":"muffins"`:  "0 0 0  [{yield muffins}]",
		`"servings":1000`:                         "0 0 0  [{servings 1000}]",
		`"working_time":0,"waiting_time":10000`:   "0 0 0  [{cook_time 10000}]",
		`"working_time":0.2`:                      "0 1 0  []",
		`"nutrition":{"carbohydrates":0,"fats":0,"proteins":0,"calories":0,"source":"me"}`: "0 0 0  []",
		`"nutrition":{"calories":99.9,"source":""}`:                                        "0 0 0 99.9 kcal []",
	} {
		r, _ := oneTandoor(t, more)
		if got := fmt.Sprint(r.Servings, r.Prep, r.Cook, " ", r.Calories, " ", r.Facts); got != want {
			t.Errorf("%s:\n got %q\nwant %q", more, got, want)
		}
	}
	if _, lost := oneTandoor(t, `"SECRET":5,"empty":null,"internal":false`); !maps.Equal(lost, map[string]int{"unknown": 1}) {
		t.Errorf("fields of another version: %v", lost)
	}
}

func TestTandoorLines(t *testing.T) {
	cup, egg := `"unit":{"name":"cup","plural_name":"cups"}`, `"food":{"name":"egg","plural_name":"eggs"}`
	for in, want := range map[string]string{
		`"amount":2,"unit":{"name":"tablespoons"},"food":{"name":"butter"},"note":"melted (warm)"`: "2 tablespoons butter, melted (warm)",
		`"amount":0.333,` + cup + `,"food":"flour","note":"sifted"`:                                "⅓ cups flour (sifted)",
		`"amount":0.5,` + cup + `,` + egg:                                                          "½ cups eggs",
		`"amount":1,` + cup + `,` + egg:                                                            "1 cup egg",
		`"amount":1.00001,` + egg:                                                                  "1 egg",
		`"amount":2,` + cup + `,` + egg:                                                            "2 cups eggs",
		`"amount":2,` + egg:                                                                        "2 eggs",
		`"amount":0,` + egg:                                                                        "eggs*",
		`"amount":0,` + cup + `,` + egg:                                                            "eggs*",
		`"amount":null,"food":"00 flour"`:                                                          "00 flour*",
		`"amount":0,"note":"2 eggs"`:                                                               "2 eggs",
		`"amount":0,"note":"ca. 1.000 g Mehl"`:                                                     "ca. 1.000 g Mehl*",
		`"amount":0,"note":"2 bis 3 Eier"`:                                                         "2 bis 3 Eier*",
		`"note":"2 eggs"`:                                                                          "2 eggs",
		`"amount":7,` + cup + `,` + egg + `,"no_amount":true`:                                      "egg*",
		`"amount":0,"food":"7 Up","no_amount":true`:                                                "7 Up*",
		`"amount":0,"note":"7 Up","no_amount":true`:                                                "7 Up*",
		`"note":"2 eggs","no_amount":true`:                                                         "2 eggs*",
		`"amount":2,"food":"400 g tins"`:                                                           "2 x 400 g tins",
		`"amount":2,"unit":"pounds","food":"8 oz steaks"`:                                          "2 pounds 8 oz steaks*",
		`"amount":1,"note":"just a note"`:                                                          "1 just a note",
		`"amount":3`:                                                                               "",
		`"amount":0,` + cup:                                                                        "",
		`"food":" ","unit":"","note":null,"is_header":null,"no_amount":null`:                       "",
	} {
		r, _ := oneTandoor(t, `"steps":[`+step("", "x", `{`+in+`}`)+`]`)
		if want != "" {
			want = ": " + want
		}
		if got := written(r.Sections); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
}

func TestTandoorSections(t *testing.T) {
	line := func(food string) string { return `{"amount":1,"food":"` + food + `"}` }
	heading := func(note string) string { return `{"is_header":true,"amount":5,"food":"old","note":"` + note + `"}` }
	for in, want := range map[string]string{
		step("Dough", "x", line("a")):                                                                            ": 1 a",
		step("Dough", "x", line("a")) + "," + step("Rest", "x", ""):                                              ": 1 a",
		step("Dough", "x", line("a")) + "," + step("Pan", "x", line("a")):                                        "Dough: 1 a; Pan: 1 a",
		step("", "x", line("a")) + "," + step("", "x", line("b")) + "," + step("", "x", line("c")):               ": 1 a | 1 b | 1 c",
		step("", "x", line("a")) + "," + step("Pan", "x", line("b")) + "," + step("", "x", line("c")):            ": 1 a; Pan: 1 b; STEP 3: 1 c",
		step("", "x", line("a")+","+heading("Sauce")+","+line("b")) + "," + step("", "x", line("c")):             ": 1 a; Sauce: 1 b; STEP 2: 1 c",
		step("", "x", heading("Sauce")+","+line("b")) + "," + step("", "x", heading("Top")+","+line("c")):        "Sauce: 1 b; Top: 1 c",
		step("", "x", heading("Sauce")+","+line("b")) + "," + step("", " ", "") + "," + step("", "x", line("c")): "Sauce: 1 b; STEP 2: 1 c",
		step("", "x", heading("Sauce")+","+line("b")) + "," + step("", "", line("c")):                            "Sauce: 1 b | 1 c",
		step("Dough", "", heading("Sauce")+","+line("b")) + "," + step("", "x", line("c")):                       "Dough: ; Sauce: 1 b; STEP 2: 1 c",
		step("", "x", heading("")+","+line("b")+`,{"is_header":true,"note":" "},`+heading("Last")):               "old: 1 b; Last: ",
		step("", "x", ""): "",
	} {
		r, _ := oneTandoor(t, `"steps":[`+in+`]`)
		if got := written(r.Sections); got != want {
			t.Errorf("%s:\n got %q\nwant %q", in, got, want)
		}
	}
}

func TestTandoorTemplates(t *testing.T) {
	lines := `{"amount":500,"unit":"g","food":"flour","note":"sifted"},{"is_header":true,"note":"Sauce"},{"amount":2,"food":{"name":"egg","plural_name":"eggs"}},{"no_amount":true,"amount":3,"unit":"g","food":"salt"},
		{"amount":1,"food":"{{ ingredients[0] }}"},{"amount":2,"food":"400 g tins"}`
	for in, want := range map[string]string{
		"Mix {{ ingredients[0] }} and {{ingredients[2]}}.":                                                                  "Mix 500 g flour and 2 eggs.",
		"{{   ingredients [ 0 ]  . amount }}|{{ ingredients[0].unit }}|{{ ingredients[0].food }}|{{ ingredients[0].note }}": "500|g|flour|sifted",
		"{{ ingredients[1] }}|{{ ingredients[3] }}|{{ ingredients[3].amount }}|{{ ingredients[5] }}":                        "|salt||2 x 400 g tins",
		"{{ ingredients[4] }}":                        "1 {{ ingredients[0] }}", // not again
		"{{ scale(5) }} and {{scale( 0.5 )}}":         "5 and 0.5",
		"{{ ingredients[6] }} {{ ingredients[-1] }}":  "{{ ingredients[6] }} {{ ingredients[-1] }}",
		"{{ ingredients[99999999999999999999] }}":     "{{ ingredients[99999999999999999999] }}",
		"{{ ingredients }} {{ ingredients[0].name }}": "{{ ingredients }} {{ ingredients[0].name }}",
		"{% if x %}{{ 7*7 }}{% endif %} {# a #}":      "{% if x %}{{ 7*7 }}{% endif %} {# a #}",
		"{{ {{ ingredients[2] }} }}":                  "{{ 2 eggs }}",
	} {
		r, _ := oneTandoor(t, `"steps":[`+step("", in, lines)+`]`)
		if got := r.Steps[0].Text; got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}

	// A few kilobytes that would become gigabytes.
	bomb := func(templates, name int) string {
		return step("", strings.Repeat("{{ingredients[0]}}", templates), `{"food":"`+strings.Repeat("a", name)+`"}`)
	}
	for name, steps := range map[string]string{"one step": bomb(50_000, 100_000), "many steps": strings.TrimSuffix(strings.Repeat(bomb(200, 1000)+",", 100), ",")} {
		e, err := read(pack(t, file{"1.zip", string(tandoorZIP(t, tandoorJSON("Bomb", `"steps":[`+steps+`]`)))}, file{"2.zip", string(tandoorZIP(t, tandoorJSON("Soup", "")))}))
		if err != nil || len(e.Failed) != 1 || !errors.Is(e.Failed[0].Err, errTooLarge) || len(e.Recipes) != 1 {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestTandoorStrictFields(t *testing.T) {
	with := func(s string) string { return `"steps":[` + step("", "x", `{"note":"salt"},`+s) + `]` }
	bad := []string{
		`"name":"MISSING"`, `"name":null`, `"name":" "`, `"name":5`, `"name":{}`,
		`"steps":"MISSING"`, `"steps":{}`, `"steps":"Cook."`, `"steps":5`, `"steps":true`,
		`"steps":[null]`, `"steps":["Cook."]`, `"steps":[5]`, `"steps":[[]]`, `"steps":[{"ingredients":[]}]`,
		`"steps":[{"instruction":"x"}]`, `"steps":[{"instruction":"x","ingredients":null}]`, `"steps":[{"instruction":"x","ingredients":{}}]`, `"steps":[{"instruction":"x","ingredients":"2 eggs"}]`,
		with(`null`), with(`"2 eggs"`), with(`5`), with(`[]`), with(`{}`), with(`{"is_header":true}`), with(`{"name":"egg"}`),
	}
	for _, v := range []string{`5`, `true`, `{}`, `["x"]`} {
		bad = append(bad, `"steps":[{"instruction":`+v+`,"ingredients":[]}]`, with(`{"food":"egg","note":`+v+`}`))
	}
	for _, v := range []string{`"two"`, `"1,5"`, `-1`, `1000000`, `true`, `{}`, `[1]`} {
		bad = append(bad, with(`{"food":"egg","amount":`+v+`}`))
	}
	for _, v := range []string{`{}`, `{"name":null}`, `{"name":" "}`, `{"name":5}`, `5`, `true`, `["cup"]`} {
		bad = append(bad, with(`{"amount":1,"unit":`+v+`}`), with(`{"amount":1,"food":`+v+`}`))
	}
	for _, v := range []string{`"true"`, `1`, `0`, `""`, `{}`, `[]`} {
		bad = append(bad, with(`{"food":"egg","is_header":`+v+`}`), with(`{"food":"egg","no_amount":`+v+`}`))
	}
	good := file{"2.zip", string(tandoorZIP(t, tandoorJSON("Good", "")))}
	for _, more := range bad {
		e, err := read(pack(t, file{"1.zip", string(tandoorZIP(t, tandoorJSON("Soup", more)))}, good))
		if err != nil || len(e.Failed) != 1 || e.Failed[0].File != "1.zip" || len(e.Recipes) != 1 || e.Recipes[0].Title != "Good" {
			t.Errorf("%s: %+v %v", more, e, err)
		}
	}
	for _, more := range []string{`"steps":[]`, `"steps":[{"instruction":null,"ingredients":[]}]`} {
		if r, _ := oneTandoor(t, more); len(r.Steps)+len(r.Sections) != 0 {
			t.Errorf("%s: %+v", more, r)
		}
	}
}

var lenientTandoor = []struct {
	field, lost string
	kind        Kind
	text        bool // any text or number is right
}{
	{`"description":%s`, "description", "", true},
	{`"working_time":%s`, "working_time", PrepTime, false},
	{`"waiting_time":%s`, "waiting_time", CookTime, false},
	{`"servings":%s`, "servings", Servings, false},
	{`"servings_text":%s`, "servings_text", Yield, true},
	{`"keywords":%s`, "keywords", Labels, false},
	{`"keywords":[{"name":%s}]`, "keywords", Labels, true},
	{`"source_url":%s`, "source_url", Source, true},
	{`"nutrition":%s`, "nutrition", Nutrition, false},
	{`"nutrition":{"calories":%s}`, "nutrition.calories", Nutrition, false},
	{`"nutrition":{"fats":%s}`, "nutrition.fats", Nutrition, false},
	{`"nutrition":{"source":%s}`, "nutrition.source", Nutrition, true},
	{`"steps":[{"instruction":"Cook.","ingredients":[{"note":"2 eggs"}],"name":%s}]`, "step.name", "", true},
	{`"steps":[{"instruction":"Cook.","ingredients":[{"note":"2 eggs"}],"time":%s}]`, "step.time", "", false},
	{`"steps":[{"instruction":"Cook.","ingredients":[{"note":"2 eggs"}],"order":%s}]`, "", "", true},
	{`"steps":[{"instruction":"Cook.","ingredients":[{"note":"2 eggs","order":%s}]}]`, "", "", true},
	{`"steps":[{"instruction":"Cook.","ingredients":[{"amount":2,"unit":{"name":"x","plural_name":%s},"food":"eggs"}]}]`, "plural_name", "", true},
	{`"internal":%s`, "", "", true},
}

func TestTandoorLenientFields(t *testing.T) {
	for _, f := range lenientTandoor {
		for value, shown := range map[string]string{`{"a":["b"]}`: "", `[["b"]]`: "", `"strange"`: "strange", `3`: "3", `true`: "true", `null`: "", `""`: ""} {
			more := fmt.Sprintf(f.field, value)
			r, lost := oneTandoor(t, more)
			if r.Title != "Soup" || len(r.Sections) != 1 || len(r.Sections[0].Lines) != 1 || len(r.Steps) != 1 {
				t.Errorf("%s: %+v", more, r)
			}
			want := map[string]int{f.lost: 1}
			if f.lost == "" || f.text && value[0] == '"' || value == "3" && (f.text || !slices.Contains([]string{"keywords", "nutrition"}, f.lost)) ||
				value == "null" || value == `""` || f.lost == "nutrition" && value[0] == '{' {
				want = map[string]int{}
			}
			if !maps.Equal(lost, want) {
				t.Errorf("%s: lost %v, want %v", more, lost, want)
			}
			if len(want) == 1 && shown != "" && f.kind != "" && !slices.Contains(r.Facts, Fact{f.kind, shown}) {
				t.Errorf("%s: not in the original text: %+v", more, r.Facts)
			}
		}
	}
}

func TestTandoorPictures(t *testing.T) {
	recipe := tandoorJSON("Soup", "")
	for name, c := range map[string]struct {
		files []file
		want  string
	}{
		"jpeg":        {[]file{{"image.jpeg", "right"}, {"image.png", "second"}}, "right"},
		"webp":        {[]file{{"notes.txt", "x"}, {"image.webp", "right"}}, "right"},
		"gif":         {[]file{{"image.gif", "GIF89a"}}, "GIF89a"},
		"none":        {nil, "none"},
		"other names": {[]file{{"x/image.png", "x"}, {"images.png", "x"}, {"inner.zip", "x"}}, "none"},
	} {
		inner := tandoorZIP(t, recipe, c.files...)
		var stored bytes.Buffer // ZIPs in the export are not packed
		z := zip.NewWriter(&stored)
		w, _ := z.CreateHeader(&zip.FileHeader{Name: "1.zip", Method: zip.Store})
		_, _ = w.Write(inner)
		_ = z.Close()
		for kind, data := range map[string][]byte{"packed": pack(t, file{"1.zip", string(inner)}), "stored": stored.Bytes(), "single": inner} {
			e, err := read(data)
			if err != nil || len(e.Recipes) != 1 {
				t.Fatalf("%s %s: %+v %v", name, kind, e, err)
			}
			if got := pictureOf(e.Recipes[0]); got != c.want {
				t.Errorf("%s %s: %q", name, kind, got)
			}
		}
	}
}

func TestTandoorLimits(t *testing.T) {
	defer func(one, all, dir, recipe, text int64) {
		maxTandoorZIP, maxTandoorZIPs, maxTandoorDirectory, maxTandoorRecipe, maxTandoorText = one, all, dir, recipe, text
	}(maxTandoorZIP, maxTandoorZIPs, maxTandoorDirectory, maxTandoorRecipe, maxTandoorText)
	set := func(one, all, dir, recipe, text int64) {
		maxTandoorZIP, maxTandoorZIPs, maxTandoorDirectory, maxTandoorRecipe, maxTandoorText = one, all, dir, recipe, text
	}
	const much = 1 << 20
	a := file{"a.zip", string(tandoorZIP(t, tandoorJSON("a", "")))}
	long := file{"long.zip", string(tandoorZIP(t, tandoorJSON("long", `"description":"`+strings.Repeat("x", 5000)+`"`)))}
	var random strings.Builder
	for i := range 2000 {
		fmt.Fprintf(&random, "%x", i*i*7919)
	}
	picture := file{"picture.zip", string(tandoorZIP(t, tandoorJSON("picture", ""), file{"image.png", random.String()}))}
	var names []file
	for i := range 200 {
		names = append(names, file{fmt.Sprint(i), ""})
	}
	crowded := file{"crowded.zip", string(tandoorZIP(t, tandoorJSON("crowded", ""), names...))}
	for name, c := range map[string]struct {
		one, all, dir, recipe, text int64
		bad                         file
		tooMuch                     bool
	}{
		"a large ZIP":    {3000, much, much, much, much, picture, false},
		"large ZIPs":     {much, 3000, much, much, much, picture, true},
		"a directory":    {much, much, 8000, much, much, crowded, false},
		"a large recipe": {much, much, much, 3000, much, long, false},
		"large recipes":  {much, much, much, much, 3000, long, true},
		"others count":   {much, 3000, much, much, much, file{"x.zip", string(pack(t, file{"x", random.String()}))}, true},
		"not even a ZIP": {much, much, much, much, much, file{"b.zip", "PK"}, false},
		"without steps":  {much, much, much, much, much, file{"b.zip", string(tandoorZIP(t, `{"name":"SECRET"}`))}, false},
	} {
		set(c.one, c.all, c.dir, c.recipe, c.text)
		for _, files := range [][]file{{a, c.bad}, {c.bad, a}} {
			e, err := read(pack(t, files...))
			if c.tooMuch && !errors.Is(err, ErrTooMuch) || !c.tooMuch && (err != nil || len(e.Recipes) != 1 || len(e.Failed) != 1 || e.Failed[0].File != c.bad.name || strings.Contains(e.Failed[0].Err.Error(), "SECRET")) {
				t.Errorf("%s: %+v %v", name, e, err)
			}
		}
	}

	set(30<<20, 2<<30, 1<<20, 2<<20, 64<<20)
	many := func(item string, n int) string { return strings.TrimSuffix(strings.Repeat(item+",", n), ",") }
	for name, more := range map[string]string{
		"lines":    `"steps":[` + step("", "x", many(`{"note":"a"}`, 100_000)) + `]`,
		"headings": `"steps":[` + step("", "x", many(`{"note":"a","is_header":true}`, 50_000)) + `]`,
		"steps":    `"steps":[` + many(`{"instruction":"a","ingredients":[]}`, 40_000) + `]`,
		"keywords": `"keywords":[` + many(`{"name":"a"}`, 100_000) + `]`,
		"a text":   `"description":"` + strings.Repeat("a", 500_001) + `"`,
		"a step":   `"steps":[` + step("", strings.Repeat("a", 500_001), "") + `]`,
	} {
		if e, err := read(pack(t, file{"b.zip", string(tandoorZIP(t, tandoorJSON("b", more)))}, a)); err != nil || len(e.Failed) != 1 || len(e.Recipes) != 1 || e.Recipes[0].Title != "a" {
			t.Errorf("many %s: %v", name, err)
		}
	}
}

// FuzzTandoor: a recipe that comes out can be stored, and a field that isn't needed
// never costs it.
func FuzzTandoor(f *testing.F) {
	f.Add([]byte(tandoorJSON("a", "")))
	f.Add([]byte(tandoorJSON("a", `"steps":[`+step("Dough", "Mix {{ ingredients[0] }} {{ scale(5) }} {{ ingredients[9].food }}", `{"amount":0.333,"unit":{"name":"cup","plural_name":"cups"},"food":"flour"},{"is_header":true,"note":"Sauce"}`)+`,`+
		step("", "Fry.", `{"no_amount":true,"note":"2 eggs"}`)+`],"servings":4,"servings_text":"portions","nutrition":{"calories":5,"fats":1e300,"proteins":1e308,"carbohydrates":1e308},"working_time":5`)))
	for _, value := range []string{`"PT1H"`, `[{"name":"Soup"}]`, `{"name":"x"}`, `1e999`, `-0.0`, `"\u0000"`} {
		f.Add([]byte(value))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if e, err := read(pack(t, file{"1.zip", string(pack(t, file{"recipe.json", string(data)}))})); err == nil {
			for i := range e.Recipes {
				r := &e.Recipes[i]
				checkRecipe(t, r)
				for _, sec := range r.Sections {
					if sec.Step < 0 || sec.Step > len(r.Steps) || sec.Step > 0 && sec.Name != "" {
						t.Errorf("a section of step %d: %+v", sec.Step, r)
					}
				}
			}
		} else if !errors.Is(err, ErrUnknown) {
			t.Errorf("%v", err)
		}
		if len(data) > 1000 || !json.Valid(data) || bytes.IndexByte(data, 0xff) >= 0 {
			return
		}
		var files []file
		for i, field := range lenientTandoor {
			recipe := strings.Replace(tandoorJSON("Soup", fmt.Sprintf(field.field, `"HERE"`)), `"HERE"`, string(bytes.ToValidUTF8(data, nil)), 1)
			files = append(files, file{fmt.Sprint(i, ".zip"), string(pack(t, file{"recipe.json", recipe}))})
		}
		e, err := read(pack(t, files...))
		if err != nil || len(e.Recipes) != len(files) {
			t.Fatalf("%s: %+v %v", data, e, err)
		}
		for i := range e.Recipes {
			checkRecipe(t, &e.Recipes[i])
			if r := &e.Recipes[i]; r.Title != "Soup" || len(r.Sections) != 1 || len(r.Sections[0].Lines) != 1 || len(r.Steps) != 1 {
				t.Errorf("%s in %s: %+v", data, lenientTandoor[i].field, r)
			}
		}
	})
}
