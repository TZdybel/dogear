package otherapps

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"
)

// file is a file in a ZIP. The order matters.
type file struct{ name, data string }

func pack(t testing.TB, files ...file) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, f := range files {
		w, err := z.Create(f.name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(w, f.data)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func read(data []byte) (*Export, error) {
	return Read(context.Background(), bytes.NewReader(data), int64(len(data)))
}

// recipe is a small export file with more fields, or other values for its own.
func recipe(slug, more string) file {
	o := object{"slug": slug, "name": "Soup " + slug, "recipe_ingredient": []any{object{"note": "2 eggs"}}, "recipe_instructions": []any{object{"text": "Cook."}}}
	var change object
	if err := json.Unmarshal([]byte("{"+more+"}"), &change); err != nil {
		panic(err)
	}
	for k, v := range change {
		if o[k] = v; v == "MISSING" {
			delete(o, k)
		}
	}
	data, _ := json.Marshal(o)
	return file{"recipes/" + slug + "/" + slug + ".json", string(data)}
}

// one reads an export with a single recipe.
func one(t *testing.T, more string) (Recipe, map[string]int) {
	t.Helper()
	e, err := read(pack(t, recipe("a", more)))
	if err != nil || len(e.Recipes) != 1 {
		t.Fatalf("%s: %+v %v", more, e, err)
	}
	return e.Recipes[0], e.Lost
}

func TestRecognise(t *testing.T) {
	a, b := recipe("a", ""), recipe("b", "")
	top := file{"a.json", a.data}
	for name, c := range map[string]struct {
		files []file
		want  string // the files that recipes came from
		err   error
	}{
		"many":              {[]file{a, b}, "recipes/a/a.json recipes/b/b.json", nil},
		"outer folder":      {[]file{{"mealie_2021/" + a.name, a.data}}, "mealie_2021/recipes/a/a.json", nil},
		"backslashes":       {[]file{{`recipes\a\a.json`, a.data}}, "recipes/a/a.json", nil},
		"twice":             {[]file{a, {a.name, b.data}}, "recipes/a/a.json", nil},
		"one recipe":        {[]file{top}, "a.json", nil},
		"another top name":  {[]file{{"b.json", a.data}}, "", ErrUnknown},
		"junk":              {[]file{{"__MACOSX/recipes/a/._a.json", "x"}, {"recipes/.DS_Store", "x"}, {"recipes/a/._a.json", "x"}, a}, "recipes/a/a.json", nil},
		"only junk":         {[]file{{"__MACOSX/" + a.name, a.data}}, "", ErrUnknown},
		"attachment":        {[]file{a, {"recipes/a/assets/notes.json", `{"a":1}`}, {"recipes/a/timeline/x.json", "x"}}, "recipes/a/a.json", nil},
		"backup":            {[]file{{"database.json", "{}"}, {"data/.secret", "x"}, a}, "", ErrMealieBackup},
		"backup in folder":  {[]file{{"b/data/recipes/x/a.webp", "x"}, {"b/database.json", "{}"}}, "", ErrMealieBackup},
		"no backup":         {[]file{{"database.json", "{}"}, {"b/data/x", "x"}}, "", ErrUnknown},
		"made by Dogear":    {[]file{a, {"dogear.json", "{}"}}, "", ErrDogear},
		"Dogear before all": {[]file{{"database.json", "{}"}, {"data/x", "x"}, {"dogear.json", "x"}}, "", ErrDogear},
		"other JSON":        {[]file{{"x.json", "{}"}, {"recipes/x/x.json", `{"name":"Cake"}`}, {"recipes/y/y.json", "[]"}}, "", ErrUnknown},
		"empty":             {nil, "", ErrUnknown},
	} {
		e, err := read(pack(t, c.files...))
		var got []string
		if e != nil {
			for _, r := range e.Recipes {
				got = append(got, r.File)
			}
			if len(e.Failed) != 0 || e.App != "mealie" {
				t.Errorf("%s: %+v", name, e)
			}
		}
		if !errors.Is(err, c.err) || strings.Join(got, " ") != c.want {
			t.Errorf("%s: %q %v", name, got, err)
		}
	}
	whole := pack(t, a, b)
	for name, data := range map[string][]byte{"no ZIP": []byte(a.data), "cut off": whole[:len(whole)-30], "nothing": nil} {
		if _, err := read(data); !errors.Is(err, ErrUnknown) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestDamagedRecipe(t *testing.T) {
	good, cut := recipe("a", ""), recipe("b", "")
	cut.data = cut.data[:40]
	secret := recipe("c", `"recipe_ingredient":"SECRET"`)
	e, err := read(pack(t, cut, good, secret, file{"recipes/d/d.json", "{} {}"}, file{"recipes/e/e.json", "{\"slug\":\"\xff\"}"}))
	if err != nil || len(e.Recipes) != 1 || len(e.Failed) != 4 || e.Failed[0].File != cut.name || strings.Contains(fmt.Sprint(e.Failed), "SECRET") {
		t.Errorf("%+v %v", e, err)
	}
	if _, err := read(pack(t, cut, secret)); !errors.Is(err, ErrUnknown) || strings.Contains(err.Error(), "SECRET") {
		t.Errorf("all damaged: %v", err)
	}
}

// TestStrictFields: a wrong amount or a lost step must not go unnoticed. The
// recipe next to it is read.
func TestStrictFields(t *testing.T) {
	ingredient := func(s string) string { return `"recipe_ingredient":[{"note":"salt"},` + s + `]` }
	step := func(s string) string { return `"recipe_instructions":[{"text":"Mix."},` + s + `]` }
	bad := []string{
		`"name":"MISSING"`, `"name":null`, `"name":" "`, `"name":5`, `"name":true`, `"name":{}`, `"name":["Soup"]`,
		`"recipe_ingredient":"MISSING"`, `"recipe_ingredient":{}`, `"recipe_ingredient":"2 eggs"`, `"recipe_ingredient":3`, `"recipe_ingredient":true`,
		ingredient(`null`), ingredient(`5`), ingredient(`true`), ingredient(`["egg"]`), ingredient(`{}`), ingredient(`{"title":"Sauce","text":"2 eggs"}`),
		`"recipe_instructions":"MISSING"`, `"recipe_instructions":{}`, `"recipe_instructions":"Cook."`, `"recipe_instructions":3`, `"recipe_instructions":true`,
		step(`null`), step(`5`), step(`true`), step(`["Cook."]`), step(`{}`), step(`{"title":"Bake"}`), step(`{"text":null}`), step(`{"text":5}`), step(`{"text":{}}`), step(`{"text":[]}`), step(`{"text":true}`),
	}
	for _, v := range []string{`"two"`, `"1,5"`, `"-1"`, `"NaN"`, `"0x10"`, `-1`, `1000000`, `true`, `{}`, `[1]`} {
		bad = append(bad, ingredient(`{"note":"eggs","quantity":`+v+`}`))
	}
	for _, v := range []string{`{}`, `{"name":null}`, `{"name":" "}`, `{"name":5}`, `5`, `true`, `["cup"]`} {
		for _, field := range []string{"unit", "food", "referenced_recipe"} {
			bad = append(bad, ingredient(`{"quantity":1,"`+field+`":`+v+`}`))
		}
	}
	bad = append(bad, ingredient(`{"referenced_recipe":"Stock"}`))
	for _, v := range []string{`5`, `true`, `{}`, `["x"]`} {
		bad = append(bad, ingredient(`{"note":`+v+`}`))
	}
	huge := recipe("a", ingredient(`{"note":"eggs","quantity":123}`))
	huge.data = strings.Replace(huge.data, "123", "1e999", 1) // Go can't write it
	files := []file{huge}
	for _, more := range bad {
		files = append(files, recipe("a", more))
	}
	for _, f := range files {
		e, err := read(pack(t, f, recipe("b", "")))
		if err != nil || len(e.Failed) != 1 || len(e.Recipes) != 1 || e.Recipes[0].Title != "Soup b" {
			t.Errorf("%s: %+v %v", f.data, e, err)
		}
	}

	// Nothing is not the same as something wrong.
	for _, more := range []string{`"recipe_ingredient":null,"recipe_instructions":null`, `"recipe_ingredient":[],"recipe_instructions":[]`} {
		if r, _ := one(t, more); len(r.Sections) != 0 || len(r.Steps) != 0 {
			t.Errorf("%s: %+v", more, r)
		}
	}
	r, _ := one(t, ingredient(`{"quantity":null,"unit":null,"food":"","referenced_recipe":"","note":null},"  "`)+`,`+step(`{"text":" ","title":""},""`))
	if len(r.Sections) != 1 || len(r.Sections[0].Lines) != 1 || len(r.Steps) != 1 {
		t.Errorf("empty ones: %+v", r)
	}
}

// lenientFields are all that may be missing, with a place for the value, the name
// in Lost and the kind under which people find it.
var lenientFields = []struct {
	more, lost string
	kind       Kind
	// What is right there. The items of a list have a name of their own in Lost.
	text, number, list bool
}{
	{`"recipe_ingredient":[{"note":"2 eggs","title":%s}]`, "ingredient.title", "", true, true, false},
	{`"recipe_ingredient":[{"note":"2 eggs","disable_amount":%s}]`, "disable_amount", "", false, false, false},
	{`"recipe_ingredient":[{"quantity":2,"food":{"name":"egg","plural_name":%s}}]`, "plural_name", "", true, true, false},
	{`"recipe_ingredient":[{"quantity":2,"unit":{"name":"cup","plural_name":%s},"food":"milk"}]`, "plural_name", "", true, true, false},
	{`"recipe_ingredient":[{"note":"2 eggs","substitutions":%s}]`, "substitutions", Substitutes, false, false, true},
	{`"recipe_ingredient":[{"note":"2 eggs","substitutions":[{"substitute_food":%s}]}]`, "substitutions", Substitutes, true, false, false},
	{`"recipe_ingredient":[{"note":"2 eggs","substitutions":[{"note":%s}]}]`, "substitutions.note", Substitutes, true, true, false},
	{`"recipe_instructions":[{"text":"Cook.","title":%s}]`, "step.title", "", true, true, false},
	{`"recipe_instructions":[{"text":"Cook.","summary":%s}]`, "step.summary", "", true, true, false},
	{`"description":%s`, "description", "", true, true, false},
	{`"org_url":%s`, "org_url", Source, true, true, false},
	{`"prep_time":%s`, "prep_time", PrepTime, false, false, false},
	{`"prep_time_seconds":%s`, "prep_time_seconds", PrepTime, false, true, false},
	{`"perform_time":%s`, "perform_time", CookTime, false, false, false},
	{`"perform_time_seconds":%s`, "perform_time_seconds", CookTime, false, true, false},
	{`"cook_time":%s`, "cook_time", CookTime, false, false, false},
	{`"total_time":%s`, "total_time", TotalTime, true, true, false},
	{`"total_time_seconds":%s`, "total_time_seconds", TotalTime, false, true, false},
	{`"recipe_servings":%s`, "recipe_servings", Servings, false, false, false},
	{`"recipe_yield_quantity":%s`, "recipe_yield_quantity", Yield, false, true, false},
	{`"recipe_yield":%s`, "recipe_yield", Yield, true, true, false},
	{`"rating":%s`, "rating", Rating, false, true, false},
	{`"recipe_category":%s`, "recipe_category", Labels, false, false, true},
	{`"recipe_category":[%s]`, "recipe_category", Labels, true, true, false},
	{`"tags":%s`, "tags", Labels, false, false, true},
	{`"tags":[{"name":%s}]`, "tags", Labels, true, true, false},
	{`"tools":%s`, "tools", Tools, false, false, true},
	{`"tools":[%s]`, "tools", Tools, true, true, false},
	{`"notes":%s`, "notes", Notes, false, false, true},
	{`"notes":[%s]`, "notes.text", Notes, true, true, false},
	{`"notes":[{"title":%s,"text":"x"}]`, "notes.title", Notes, true, true, false},
	{`"nutrition":%s`, "nutrition", Nutrition, false, false, false},
	{`"nutrition":{"calories":%s}`, "nutrition.calories", Nutrition, true, true, false},
	{`"nutrition":{"fat_content":%s}`, "nutrition.fat_content", Nutrition, true, true, false},
	{`"comments":%s`, "comments", Comments, false, false, true},
	{`"comments":[{"text":%s}]`, "comments.text", Comments, true, true, false},
	{`"created_at":%s`, "created_at", "", false, false, false},
	{`"date_added":%s`, "date_added", "", false, false, false},
}

func TestLenientFields(t *testing.T) {
	plain, _ := one(t, "")
	for _, f := range lenientFields {
		for value, shown := range map[string]string{`{"a":["b"]}`: "", `[["b"]]`: "", `"strange"`: "strange", `3.5`: "3.5", `true`: "true", `null`: "", `""`: ""} {
			more := fmt.Sprintf(f.more, value)
			r, lost := one(t, more)
			if r.Title != plain.Title || len(r.Sections) != 1 || len(r.Sections[0].Lines) != 1 || len(r.Steps) != 1 {
				t.Errorf("%s: %+v", more, r)
			}
			want := 1
			if f.text && value[0] == '"' || f.number && value == "3.5" || value == "null" || value == `""` ||
				f.lost == "disable_amount" && value == "true" || f.lost == "nutrition" && value[0] == '{' {
				want = 0
			}
			got := 0
			for name, n := range lost {
				if name == f.lost || f.list && strings.HasPrefix(name, f.lost) {
					got = n
				}
			}
			if got != want || len(lost) > 1 {
				t.Errorf("%s: lost %v", more, lost)
			}
			if want == 1 && shown != "" && f.kind != "" && !slices.Contains(r.Facts, Fact{f.kind, shown}) {
				t.Errorf("%s: not in the original text: %+v", more, r.Facts)
			}
		}
	}
	r, _ := one(t, `"tags":["a",{"name":[]},{"name":"b"},null,"c"]`)
	if strings.Join(r.Labels, " ") != "a b c" {
		t.Errorf("tags: %q", r.Labels)
	}
	if _, lost := one(t, `"tags":[{"title":"a"}],"notes":[{"body":"a"}],"comments":[{"body":"a"}]`); len(lost) != 3 {
		t.Errorf("objects of another form: %v", lost)
	}

	// A new kind of value must cost nobody all recipes.
	var files []file
	for i := range 5 {
		files = append(files, recipe(fmt.Sprint(i), `"rating":"good","nutrition":{"calories":{"value":5}}`))
	}
	e, err := read(pack(t, files...))
	if err != nil || len(e.Recipes) != 5 || len(e.Failed) != 0 || len(e.Lost) != 2 || e.Lost["rating"] != 5 || e.Lost["nutrition.calories"] != 5 {
		t.Errorf("%+v %v", e, err)
	}
}

func TestLines(t *testing.T) {
	cup, egg := `"unit":{"name":"cup","plural_name":"cups","abbreviation":"c"}`, `"food":{"name":"egg","plural_name":"eggs"}`
	for in, want := range map[string]string{
		`"quantity":2,` + cup + `,"food":{"name":"flour"},"note":"sifted"`:        "2 cups flour (sifted)",
		`"quantity":2,"unit":"tbsp","food":"butter","note":"melted (warm)"`:       "2 tbsp butter, melted (warm)",
		`"quantity":1,` + cup + `,` + egg:                                         "1 cup egg",
		`"quantity":2,` + cup + `,` + egg:                                         "2 cups egg",
		`"quantity":0.5,` + cup + `,"food":"flour"`:                               "½ cup flour",
		`"quantity":0.333,` + cup + `,"food":"flour"`:                             "⅓ cup flour",
		`"quantity":1.333,` + cup + `,"food":"flour"`:                             "1⅓ cups flour",
		`"quantity":0,` + cup + `,"food":"flour","note":"for dusting"`:            "flour (for dusting)",
		`"quantity":"1.5",` + cup + `,"food":"flour"`:                             "1½ cups flour",
		`"quantity":0.12,"unit":"kg","food":"flour"`:                              "0.12 kg flour",
		`"quantity":0.0004,"unit":"kg","food":"flour"`:                            "flour",
		`"quantity":28.349,"unit":"g","food":"masło"`:                             "28.35 g masło", // "28.349 g" is a lot in Polish
		`"quantity":1500,"unit":"g","food":"flour"`:                               "1500 g flour",
		`"quantity":1,` + egg:                                                     "1 egg",
		`"quantity":2,` + egg:                                                     "2 eggs",
		`"quantity":null,` + egg:                                                  "eggs",
		`"quantity":2,"referenced_recipe":{"name":"Stock","recipe_ingredient":5}`: "2 Stock",
		`"quantity":2,"food":{"name":"tomatoes","plural_name":" "}`:               "2 tomatoes",
		`"quantity":1,"note":"240 g sugar"`:                                       "240 g sugar",
		`"quantity":1,"note":"½ cup milk"`:                                        "½ cup milk",
		`"quantity":1,"note":"salt","disable_amount":true`:                        "salt",
		`"quantity":1,"note":"lemon","disable_amount":false`:                      "1 lemon",
		`"quantity":2,"note":"lemons","disable_amount":true`:                      "2 lemons",
		`"quantity":2,"note":"400 g tins"`:                                        "2 x 400 g tins",
		`"quantity":2,"food":"½-inch slices"`:                                     "2 x ½-inch slices",
		`"quantity":2,` + cup + `,"note":"flour"`:                                 "2 cups flour",
		`"quantity":2,` + cup:                                                     "2 cups",
		`"note":" a \n pinch of  salt "`:                                          "a pinch of salt",
	} {
		r, _ := one(t, `"recipe_ingredient":[{`+in+`}]`)
		if len(r.Sections) != 1 || len(r.Sections[0].Lines) != 1 || r.Sections[0].Lines[0].Text != want {
			t.Errorf("%s: %+v, want %q", in, r.Sections, want)
		}
	}
}

// TestAsWritten: only a food without a quantity, or pounds of something in ounces,
// must keep its numbers.
func TestAsWritten(t *testing.T) {
	for in, want := range map[string]bool{
		`"quantity":0,"food":{"name":"00 flour"}`:                              true,
		`"quantity":null,"food":"80/20 ground beef"`:                           true,
		`"unit":"cup","food":"7 Up"`:                                           true,
		`"referenced_recipe":{"name":"5-spice powder"}`:                        true,
		`"quantity":1,"food":"clove powder"`:                                   false,
		`"quantity":0,"note":"2 cups milk"`:                                    false,
		`"quantity":2,"unit":{"name":"pound"},"food":"8 oz sirloin steaks"`:    true,
		`"quantity":2,"unit":{"name":"pound"},"note":"8-ounce sirloin steaks"`: true,
		`"quantity":2,"unit":"lb.","food":"eight oz steaks"`:                   true,
		`"quantity":2,"unit":"funty","food":"½ uncji czegoś"`:                  true,
		`"quantity":2,"unit":"pound","food":"beef"`:                            false,
		`"quantity":2,"unit":"pound","food":"00 flour"`:                        false,
		`"quantity":1,"unit":"can","food":"14 oz tomatoes"`:                    false,
		`"quantity":0,"note":"2 lb 8 oz beef"`:                                 false,
	} {
		r, _ := one(t, `"recipe_ingredient":[{`+in+`}]`)
		if got := r.Sections[0].Lines[0]; got.AsWritten != want {
			t.Errorf("%s: %+v", in, got)
		}
	}
}

func TestSectionsAndSteps(t *testing.T) {
	r, _ := one(t, `"recipe_ingredient":["2 eggs",{"note":"salt","title":" "},{"note":"flour","title":"Dough"},{"note":"milk"},{"note":"","title":"Sauce"},{"note":"cream"}],
		"recipe_instructions":["Mix.",{"text":"Knead.\n\nRest.","title":"Dough","summary":""},{"text":"Wait.","title":"","summary":"Rest"},{"text":"Bake.","title":"Oven","summary":"Hot"},{"text":"","title":"Serve"}]`)
	if got := fmt.Sprint(r.Sections); got != `[{ [{2 eggs false} {salt false}] 0} {Dough [{flour false} {milk false}] 0} {Sauce [{cream false}] 0}]` {
		t.Error(got)
	}
	if got := fmt.Sprintf("%q", r.Steps); got != `[{"" "Mix."} {"Dough" "Knead.\n\nRest."} {"Rest" "Wait."} {"Oven: Hot" "Bake."} {"Serve" ""}]` {
		t.Error(got)
	}
	if r, _ := one(t, `"recipe_ingredient":[{"note":"flour","title":"Dough"}]`); len(r.Sections) != 1 {
		t.Errorf("an empty section came first: %+v", r.Sections)
	}
}

func TestTimesAndServings(t *testing.T) {
	for more, want := range map[string]string{ // servings, preparation, cooking, facts
		`"prep_time":"10 minutes","prep_time_seconds":600,"perform_time":"1 h","total_time":"70 min"`: "0 10 60 [{prep_time 10 minutes} {cook_time 1 h} {total_time 70 min}]",
		`"prep_time_seconds":5400,"total_time_seconds":20`:                                            "0 90 0 [{prep_time 90 min} {total_time 1 min}]",
		`"prep_time_seconds":0,"prep_time":"PT20S"`:                                                   "0 1 0 [{prep_time PT20S}]",
		`"prep_time":"overnight"`:                                                                     "0 0 0 [{prep_time overnight}]",
		`"prep_time":"None","perform_time":"0 minutes"`:                                               "0 0 0 [{cook_time 0 minutes}]",
		`"prep_time":"30 days"`:                                                                       "0 0 0 [{prep_time 30 days}]",
		`"cook_time":"20 min"`:                                                                        "0 0 20 [{cook_time 20 min}]",
		`"cook_time":"20 min","perform_time":"30 min"`:                                                "0 0 30 [{cook_time 30 min}]",
		`"recipe_servings":4.0`:                                                                       "4 0 0 []",
		`"recipe_servings":2.5`:                                                                       "0 0 0 [{servings 2.5}]",
		`"recipe_servings":4,"recipe_yield_quantity":12.0,"recipe_yield":"pancakes"`:                  "4 0 0 [{yield 12 pancakes}]",
		`"recipe_servings":0,"recipe_yield_quantity":4,"recipe_yield":"Portionen"`:                    "4 0 0 [{yield 4 Portionen}]",
		`"recipe_servings":0,"recipe_yield_quantity":4,"recipe_yield":""`:                             "0 0 0 [{yield 4}]",
		`"recipe_yield":"4"`:                                                                          "4 0 0 [{yield 4}]",
		`"recipe_yield":"Serves 6"`:                                                                   "6 0 0 [{yield Serves 6}]",
		`"recipe_servings":0,"recipe_yield_quantity":1,"recipe_yield":"Blech"`:                        "0 0 0 [{yield 1 Blech}]",
		`"recipe_servings":3,"recipe_yield":"4 servings"`:                                             "3 0 0 [{yield 4 servings}]",
	} {
		r, _ := one(t, more)
		if got := fmt.Sprint(r.Servings, r.Prep, r.Cook, r.Facts); got != want {
			t.Errorf("%s: %s, want %s", more, got, want)
		}
	}
	for in, want := range map[string]float64{
		"PT1H30M": 90, "P1DT2H": 26 * 60, "pt45m": 45, "PT1.5H": 90, "P": -1, "PT": -1,
		"1 hour 20 minutes": 80, "1 hour, 20 minutes": 80, "1 hour and 5 mins.": 65, "1h30m": 90, "2 days": 2880, "90 seconds": 1.5,
		"1 godz. 5 min": 65, "1 godzina i 15 minut": 75, "1,5 godziny": 90, "2 doby": 2880,
		"2 Stunden": 120, "1 Std. 30 Min.": 90, "1 Stunde und 10 Minuten": 70, "1½ h": 90, "½ hour": 30, "1 1/2 hours": 90,
		"10-15 Minutes": 15, "1 – 2 h": 120, "0 minutes": 0,
		"about 20 minutes": -1, "20 minutes or so": -1, "20": -1, "1:30": -1, "1 hour 30": -1, "1 hour and": -1, "": -1, "20 cups": -1,
	} {
		got, ok := minutes(in)
		if ok != (want >= 0) || ok && got != want {
			t.Errorf("%q: %v %v, want %v", in, got, ok, want)
		}
	}
	for in, want := range map[string]int{
		"4 servings": 4, "1 serving": 1, "4 Portionen": 4, "2 osoby": 2, "6 osób": 6, "3 porcje": 3, "Serves 4.": 4, "8 people": 8,
		"4-6 servings": 0, "2.5 servings": 0, "4": 0, "12 pancakes": 0, "0 servings": 0, "1000 servings": 0, "": 0,
	} {
		if got := servings(in); got != want {
			t.Errorf("%q: %d, want %d", in, got, want)
		}
	}
}

func TestOtherFields(t *testing.T) {
	for value, want := range map[string]string{"0": "0 []", "0.2": "0.2 []", "4.5": "4.5 []", "5": "5 []", "7": "0 [{rating 7}]", "-1": "0 [{rating -1}]", "null": "0 []"} {
		if r, _ := one(t, `"rating":`+value); fmt.Sprint(r.Stars, r.Facts) != want {
			t.Errorf("rating %s: %v %v", value, r.Stars, r.Facts)
		}
	}
	for value, want := range map[string]string{
		"2024-05-01T10:20:30.123456Z": "2024-05-01T10:20:30.123456Z", "2024-05-01T10:20:30+02:00": "2024-05-01T08:20:30Z", "2024-05-01T10:20:30+0200": "2024-05-01T08:20:30Z",
		"2024-05-01T10:20:30": "2024-05-01T10:20:30Z", "2024-05-01 10:20:30.5": "2024-05-01T10:20:30.5Z", "2024-05-01": "2024-05-01T00:00:00Z",
		"yesterday": "2020-01-02T00:00:00Z", "": "2020-01-02T00:00:00Z",
	} {
		if r, _ := one(t, `"date_added":"2020-01-02","created_at":"`+value+`"`); r.Created.UTC().Format(time.RFC3339Nano) != want {
			t.Errorf("date %q: %v", value, r.Created)
		}
	}
	r, _ := one(t, `"description":"Good.\nVery.","org_url":"Grandma's book","recipe_category":[{"name":"Breakfast"}],"tags":["quick"],"tools":[{"name":"Pan"},{"name":"Bowl"}],
		"notes":[{"title":"Tip","text":"Use milk."},{"title":"","text":"Freeze."}],"comments":[{"text":"Great!","user":{"username":"SECRET"}}],
		"nutrition":{"calories":"350","protein_content":"10","fat_content":"12 g","sugar_content":null},
		"recipe_ingredient":[{"quantity":1,"food":{"name":"butter"},"substitutions":[{"substitute_food":{"name":"margarine"},"note":"or oil"},{"note":"nothing"}]}],
		"assets":[{"name":"SECRET"}],"extras":{"a":"SECRET"}`)
	r.File = ""
	want := `{File: Title:Soup a Description:Good.
Very. Source:Grandma's book Created:0001-01-01 00:00:00 +0000 UTC Servings:0 Prep:0 Cook:0 Stars:0 Labels:[Breakfast quick] Sections:[{Name: Lines:[{Text:1 butter AsWritten:false}] Step:0}] Steps:[{Title: Text:Cook.}] Notes:Tip
Use milk.

Freeze. Calories:350 kcal Facts:[{Kind:substitutes Text:butter: margarine, or oil; nothing} {Kind:tools Text:Pan, Bowl} {Kind:nutrition Text:protein 10, fat 12 g} {Kind:comments Text:Great!}] Picture:<nil> Language: FromDogear:false}`
	if got := fmt.Sprintf("%+v", r); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestPictures(t *testing.T) {
	a, b := recipe("a", ""), recipe("b", "")
	e, err := read(pack(t, file{"recipes/a/images/min-original.webp", "small"}, file{"recipes/a/assets/original.png", "wrong"},
		file{"recipes/a/images/original.webp", "right"}, file{"recipes/a/images/original.jpg", "second"}, a, b))
	if err != nil || len(e.Recipes) != 2 || e.Recipes[0].Picture == nil || e.Recipes[1].Picture != nil {
		t.Fatalf("%+v %v", e, err)
	}
	single, err := read(pack(t, file{"a.json", a.data}, file{"original.webp", "right"}))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []Recipe{e.Recipes[0], single.Recipes[0]} {
		in, err := r.Picture()
		if err != nil {
			t.Fatal(err)
		}
		if data, err := io.ReadAll(in); err != nil || string(data) != "right" {
			t.Errorf("%s: %q %v", r.File, data, err)
		}
		_ = in.Close()
	}
	two, err := read(pack(t, file{"a.json", a.data}, file{"b.json", b.data}, file{"original.webp", "whose?"}))
	if err != nil || len(two.Recipes) != 2 || two.Recipes[0].Picture != nil {
		t.Errorf("%+v %v", two, err)
	}
}

func TestLimits(t *testing.T) {
	defer func(one, all int64) { maxMealieRecipe, maxMealieText = one, all }(maxMealieRecipe, maxMealieText)
	a, b := recipe("a", ""), recipe("b", `"description":"`+strings.Repeat("x", 1000)+`"`)
	maxMealieRecipe = 1000
	e, err := read(pack(t, a, b))
	if err != nil || len(e.Recipes) != 1 || len(e.Failed) != 1 || e.Failed[0].File != b.name {
		t.Errorf("a large recipe: %+v %v", e, err)
	}
	maxMealieRecipe, maxMealieText = 10_000, 1000
	if _, err := read(pack(t, a, b)); !errors.Is(err, ErrTooMuch) {
		t.Errorf("much text: %v", err)
	}
	// The sizes that a ZIP names are not to be trusted.
	data := pack(t, a, b)
	at := bytes.LastIndex(data, []byte("PK\x01\x02"))
	binary.LittleEndian.PutUint32(data[at+24:], 10)
	if e, err := read(data); !errors.Is(err, ErrTooMuch) && (err != nil || len(e.Failed) != 1) {
		t.Errorf("a wrong size: %+v %v", e, err)
	}

	// Bytes don't tell what a recipe takes in memory.
	many := func(item string, n int) string { return strings.TrimSuffix(strings.Repeat(item+",", n), ",") }
	maxMealieRecipe, maxMealieText = 2<<20, 64<<20
	for name, more := range map[string]string{
		"lines":       `"recipe_ingredient":[` + many(`"a"`, 200_000) + `]`,
		"sections":    `"recipe_ingredient":[` + many(`{"note":"","title":"a"}`, 50_000) + `]`,
		"steps":       `"recipe_instructions":[` + many(`"a"`, 200_000) + `]`,
		"categories":  `"recipe_category":[` + many(`"a"`, 200_000) + `]`,
		"tags":        `"tags":[` + many(`"a"`, 200_000) + `]`,
		"odd tags":    `"tags":[` + many(`true`, 200_000) + `]`,
		"tools":       `"tools":[` + many(`"a"`, 200_000) + `]`,
		"notes":       `"notes":[` + many(`"a"`, 200_000) + `]`,
		"comments":    `"comments":[` + many(`"a"`, 200_000) + `]`,
		"substitutes": `"recipe_ingredient":[{"note":"a","substitutions":[` + many(`"a"`, 200_000) + `]}]`,
		"a text":      `"description":"` + strings.Repeat("a", 500_001) + `"`,
	} {
		if e, err := read(pack(t, recipe("a", more), recipe("b", ""))); err != nil || len(e.Failed) != 1 || len(e.Recipes) != 1 || e.Recipes[0].Title != "Soup b" {
			t.Errorf("many %s: %v", name, err)
		}
	}

	var files []file
	for i := range maxAllItems/1000 + 1 {
		files = append(files, recipe(fmt.Sprint(i), `"tags":[`+many(`"a"`, 1000)+`]`))
	}
	if _, err := read(pack(t, files...)); !errors.Is(err, ErrTooMuch) {
		t.Errorf("many tags in all: %v", err)
	}
	files = nil
	for i := range 50 {
		files = append(files, recipe(fmt.Sprint(i), `"description":"`+strings.Repeat("a", 450_000)+`"`))
	}
	if _, err := read(pack(t, files...)); !errors.Is(err, ErrTooMuch) {
		t.Errorf("much text in all: %v", err)
	}
	files = nil
	for i := range maxRecipes + 1 {
		files = append(files, file{fmt.Sprintf("recipes/%d/%d.json", i, i), "{"})
	}
	if _, err := read(pack(t, files...)); !errors.Is(err, ErrTooMuch) {
		t.Errorf("many recipes: %v", err)
	}
	files = []file{a}
	for i := range maxEntries {
		files = append(files, file{fmt.Sprint(i), ""})
	}
	if _, err := read(pack(t, files...)); !errors.Is(err, ErrTooMuch) {
		t.Errorf("many files: %v", err)
	}
	stopped, stop := context.WithCancel(context.Background())
	stop()
	data = pack(t, a)
	if _, err := Read(stopped, bytes.NewReader(data), int64(len(data))); !errors.Is(err, context.Canceled) {
		t.Errorf("stopped: %v", err)
	}
}

// FuzzMealie: whatever a file holds, a recipe that comes out can be stored, and a
// field that isn't needed never costs the recipe.
func FuzzMealie(f *testing.F) {
	f.Add([]byte(recipe("a", "").data))
	f.Add([]byte(recipe("a", `"recipe_ingredient":[{"quantity":0.333,"unit":{"name":"cup","plural_name":"cups"},"food":"flour","note":"(a)","title":"Dough"}],
		"recipe_instructions":["Mix.",{"title":"Bake","text":""}],"prep_time":"1 hour and 10-15 min","perform_time_seconds":1e9,"recipe_yield":"4 servings","rating":4.5,
		"notes":["x"],"nutrition":{"calories":5},"created_at":"2024-05-01T00:00:00Z"`).data))
	for _, value := range []string{`"PT1H"`, `[{"name":"Soup","text":"x"}]`, `1e999`, `-0.0`, `"\u0000"`} {
		f.Add([]byte(value))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		e, err := read(pack(t, file{"recipes/a/a.json", string(data)}))
		if err == nil {
			for i := range e.Recipes {
				checkRecipe(t, &e.Recipes[i])
			}
		}
		if len(data) > 1000 || !json.Valid(data) || bytes.IndexByte(data, 0xff) >= 0 {
			return
		}
		var files []file
		for i, field := range lenientFields {
			r := recipe(fmt.Sprint(i), fmt.Sprintf(field.more, `"HERE"`))
			r.data = strings.Replace(r.data, `"HERE"`, string(bytes.ToValidUTF8(data, nil)), 1)
			files = append(files, r)
		}
		if e, err = read(pack(t, files...)); err != nil || len(e.Recipes) != len(files) {
			t.Fatalf("%s: %+v %v", data, e, err)
		}
		for i := range e.Recipes {
			r := &e.Recipes[i]
			checkRecipe(t, r)
			lines := 0
			for _, sec := range r.Sections {
				lines += len(sec.Lines)
			}
			if r.Title != fmt.Sprint("Soup ", i) || lines != 1 || len(r.Steps) != 1 {
				t.Errorf("%s in %s: %+v", data, lenientFields[i].more, r)
			}
		}
	})
}

func checkRecipe(t *testing.T, r *Recipe) {
	t.Helper()
	in := func(n, limit int) bool { return n >= 0 && n <= limit }
	if strings.TrimSpace(r.Title) == "" || !in(r.Servings, 999) || !in(r.Prep, 9999) || !in(r.Cook, 9999) || r.Stars < 0 || r.Stars > 5 {
		t.Errorf("%+v", r)
	}
	for _, sec := range r.Sections {
		for _, line := range sec.Lines {
			if strings.TrimSpace(line.Text) == "" {
				t.Errorf("an empty line: %+v", r)
			}
		}
	}
	for _, step := range r.Steps {
		if strings.TrimSpace(step.Title+step.Text) == "" {
			t.Errorf("an empty step: %+v", r)
		}
	}
}
