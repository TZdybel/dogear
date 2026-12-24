package otherapps

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func schemaJSON(name, more string) string {
	return changed(object{"@context": "https://schema.org", "@type": "Recipe", "name": name, "recipeIngredient": []any{"2 eggs"}, "recipeInstructions": []any{"Cook."}}, more)
}

// oneSchema reads the same recipe from a ZIP and from a JSON, which must be the same.
func oneSchema(t *testing.T, more string) (Recipe, map[string]int) {
	t.Helper()
	data := schemaJSON("Soup", more)
	e, err := read(pack(t, file{"Soup/recipe.json", data}))
	if err != nil || len(e.Recipes) != 1 {
		t.Fatalf("%s: %+v %v", more, e, err)
	}
	single, err := read([]byte(data))
	if err != nil || len(single.Recipes) != 1 {
		t.Fatalf("%s: %+v %v", more, single, err)
	}
	r, other := e.Recipes[0], single.Recipes[0]
	if single.App == Schema { // of RecipeSage, some fields have another meaning
		if other.File, other.Picture = r.File, nil; !reflect.DeepEqual(r, other) || !maps.Equal(e.Lost, single.Lost) {
			t.Errorf("%s:\nin a ZIP  %+v\nby itself %+v", more, r, other)
		}
	}
	return r, e.Lost
}

// spoken is a method in one line, with the title of each step before its text.
func spoken(steps []Step) string {
	var out []string
	for _, s := range steps {
		if s.Title != "" {
			s.Title = "<" + s.Title + ">"
		}
		out = append(out, s.Title+s.Text)
	}
	return strings.Join(out, " | ")
}

// ofNextcloud is a recipe as Nextcloud Cookbook writes it.
const ofNextcloud = `{"@context":"http:\/\/schema.org","@type":"Recipe","id":"17","name":"K\u00e4sekuchen","description":"Sehr gut.","url":"https:\/\/e.com\/kuchen","image":"\/Recipes\/K\u00e4sekuchen\/full.jpg","printImage":true,"imageUrl":"\/apps\/x",
	"prepTime":"PT0H15M","cookTime":"PT1H20M0S","totalTime":"PT1H35M","recipeCategory":"Dessert","keywords":"Kuchen,Backen","recipeYield":12,"tool":["Springform","Mixer"],"nutrition":[],
	"recipeIngredient":["## Teig","  200 g   Mehl","1.000 g Quark","## 2 Saucen:","2 bis 3 EL Zucker"],"recipeInstructions":["\n     ## Teig\n   ","\n      Alles   mischen.\n\n\n        Ruhen lassen.\n     ","1. Backen."],
	"aggregateRating":{"@type":"AggregateRating","ratingValue":4.578231292517007,"ratingCount":1743,"bestRating":"5"},"author":[{"@type":"Person","name":"Anna"}],"datePublished":"2010-01-01","dateCreated":"2021-01-30T14:58:58+0000","dateModified":"2022-01-30T14:58:58+0000",
	"review":[{"reviewBody":"SECRET"}],"video":{"name":"SECRET"},"publisher":{"name":"SECRET"}}`

func TestNextcloud(t *testing.T) {
	second := strings.NewReplacer(`"2021-01-30T14:58:58+0000"`, `"1612018738"`, "K\\u00e4sekuchen", "Zwei").Replace(ofNextcloud)
	e, err := read(pack(t, file{"Recipes/.nomedia", ""}, file{"Recipes/a/recipe.json", ofNextcloud}, file{"Recipes/a/thumb.jpg", "thumb"}, file{"Recipes/a/full.jpg", "full"}, file{"Recipes/a/full.webp", "other"},
		file{"Recipes/b/recipe.json", second}, file{"Recipes/import.html", "x"}, file{"__MACOSX/Recipes/a/._recipe.json", "x"}, file{"full.jpg", "nobody's"}))
	if err != nil || e.App != "nextcloud" || len(e.Recipes) != 2 || len(e.Failed) != 0 || len(e.Lost) != 0 {
		t.Fatalf("%+v %v", e, err)
	}
	r := e.Recipes[0]
	if pictureOf(r) != "full" || pictureOf(e.Recipes[1]) != "none" || !r.Created.Equal(e.Recipes[1].Created) {
		t.Errorf("%+v", e.Recipes)
	}
	r.Picture = nil
	if got, want := fmt.Sprintf("%+v", r), `{File:Recipes/a/recipe.json Title:Käsekuchen Description:Sehr gut. Source:https://e.com/kuchen Created:2021-01-30 14:58:58 +0000 UTC Servings:12 Prep:15 Cook:80 Stars:0 Labels:[Dessert Kuchen Backen] `+
		`Sections:[{Name:Teig Lines:[{Text:200 g Mehl AsWritten:false} {Text:1.000 g Quark AsWritten:true}] Step:0} {Name:2 Saucen Lines:[{Text:2 bis 3 EL Zucker AsWritten:true}] Step:0}] Steps:[{Title:Teig Text:Alles mischen.
Ruhen lassen.} {Title: Text:Backen.}] Notes: Calories: Facts:[{Kind:total_time Text:95 min} {Kind:source Text:Anna} {Kind:rating Text:4.58 (1743)} {Kind:tools Text:Springform, Mixer}] Picture:<nil> Language: FromDogear:false}`; got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// ofRecipeSage is an export as RecipeSage writes it, with these images.
func ofRecipeSage(images string) string {
	return `{"recipes":[{"@context":"http://schema.org","@type":"Recipe","identifier":"SECRET","datePublished":"2024-05-01T10:20:30.123Z","description":"Fine.","image":[` + images + `],"name":"Pancakes","prepTime":"PT10M",
		"recipeIngredient":["[Batter]","2 cups flour","[2 sauces]","1 egg"],"recipeInstructions":[{"@type":"HowToSection","name":"Batter"},{"@type":"HowToStep","text":"Mix."},{"@type":"HowToStep","text":"Rest."},{"@type":"HowToSection","text":"[Serving]"},{"@type":"HowToStep","text":"Eat."}],
		"recipeYield":"4 servings","totalTime":"about an hour","recipeCategory":["breakfast","quick"],"creditText":"Grandma","isBasedOn":"https://e.com/p","comment":[{"@type":"Comment","name":"Author Notes","text":"Use milk."}],
		"aggregateRating":{"@type":"AggregateRating","ratingValue":"4","bestRating":"5"},"nutrition":{"@type":"NutritionInformation","calories":"350 kcal","fatContent":"12 g","description":"Iron: 2 mg"}},
		{"@context":"http://schema.org","@type":"Recipe","datePublished":"2024-05-02T10:20:30.123Z","description":"","image":[],"name":"Plain","prepTime":"","recipeIngredient":[],"recipeInstructions":[],"recipeYield":"","totalTime":"","recipeCategory":[],"creditText":"","isBasedOn":"","comment":[{"@type":"Comment","name":"Author Notes","text":""}]}]}`
}

func TestRecipeSage(t *testing.T) {
	jpeg := "\xff\xd8\xff" + strings.Repeat("jpeg?>", 50_000)
	code := base64.StdEncoding.EncodeToString([]byte(jpeg))
	for images, want := range map[string]string{
		`"https://e.com/a.jpg","https://e.com/b.jpg"`:                                             "none",
		`"https://e.com/a.jpg","data:image/png;base64,` + code + `","data:image/png;base64,QUJD"`: jpeg,
		`{"url":"data:image\/png;base64,` + strings.ReplaceAll(code, "/", `\/`) + `"}`:            jpeg,
	} {
		e, err := read([]byte(ofRecipeSage(images)))
		if err != nil || e.App != "recipesage" || len(e.Recipes) != 2 || len(e.Failed) != 0 || len(e.Lost) != 0 {
			t.Fatalf("%.100s: %+v %v", images, e, err)
		}
		r := e.Recipes[0]
		if got := pictureOf(r); got != want {
			t.Errorf("%.100s: a picture of %d bytes", images, len(got))
		}
		r.Picture = nil
		if got, want := fmt.Sprintf("%+v", r), `{File:recipe 1 Title:Pancakes Description:Fine. Source:https://e.com/p Created:2024-05-01 10:20:30.123 +0000 UTC Servings:4 Prep:10 Cook:0 Stars:4 Labels:[breakfast quick] `+
			`Sections:[{Name:Batter Lines:[{Text:2 cups flour AsWritten:false}] Step:0} {Name:2 sauces Lines:[{Text:1 egg AsWritten:false}] Step:0}] Steps:[{Title:Batter Text:Mix.} {Title: Text:Rest.} {Title:Serving Text:Eat.}] Notes:Use milk. Calories:350 kcal `+
			`Facts:[{Kind:yield Text:4 servings} {Kind:total_time Text:about an hour} {Kind:source Text:Grandma} {Kind:nutrition Text:fat 12 g, Iron: 2 mg}] Picture:<nil> Language: FromDogear:false}`; got != want {
			t.Errorf("got\n%s\nwant\n%s", got, want)
		}
	}
}

func TestSchemaFiles(t *testing.T) {
	a, b := schemaJSON("a", ""), schemaJSON("b", "")
	bare := `{"name":"a","recipeIngredient":[]}`
	sage := schemaJSON("a", `"creditText":"x"`)
	own := schemaJSON("a", `"dogear":{"made_by":"Dogear 1"},"comment":[{"name":"Author Notes","text":"x"}]`)
	for name, c := range map[string]struct {
		data      []byte
		app       string
		n, failed int
		err       error
	}{
		"one":                    {[]byte(a), Schema, 1, 0, nil},
		"with a mark and spaces": {[]byte("\ufeff \r\n\t" + a + "\n "), Schema, 1, 0, nil},
		"a list":                 {[]byte("[" + a + "," + b + "]"), Schema, 2, 0, nil},
		"recipes":                {[]byte(`{"x":[1,{"recipes":[]}],"recipes" : [` + a + ` , ` + b + `],"y":null}`), "recipesage", 2, 0, nil},
		"graph":                  {[]byte(`{"@context":"x","@graph":[{"@type":"WebSite","name":"x"},` + a + `,{"@type":["Person","x"]}]}`), Schema, 1, 0, nil},
		"with a type in a list":  {[]byte(schemaJSON("a", `"@type":["Thing","Recipe"]`)), Schema, 1, 0, nil},
		"without a type":         {[]byte(bare), Schema, 1, 0, nil},
		"with a credit":          {[]byte("[" + sage + "," + a + "]"), "recipesage", 2, 0, nil},
		"with notes":             {[]byte(schemaJSON("a", `"comment":{"name":"Author Notes"}`)), "recipesage", 1, 0, nil},
		"by Dogear":              {[]byte(own), Schema, 1, 0, nil},
		"one is something else":  {[]byte(`[5,"x",null,{"a":1},` + a + `]`), Schema, 1, 1, nil},
		"one is broken":          {[]byte("[" + schemaJSON("x", `"name":5`) + "," + a + "]"), Schema, 1, 1, nil},
		"one isn't UTF-8":        {[]byte("[{\"name\":\"\xff\",\"recipeIngredient\":[]}," + a + "]"), Schema, 1, 1, nil},
		"ZIP of one":             {pack(t, file{"recipe.json", "\ufeff" + a}, file{"full.jpg", "x"}), "nextcloud", 1, 0, nil},
		"ZIP by Dogear":          {pack(t, file{"a/recipe.json", own}, file{"dogear.json/recipe.json", own}, file{"database.json/recipe.json", own}, file{"data/recipe.json", own}), Schema, 4, 0, nil},
		"ZIP with others":        {pack(t, file{"a/recipe.json", `{"x":1}`}, file{"b/recipe.json", a}, file{"c/recipe.json", "["}, file{"d/recipe.json", `{"@type":"WebSite"}`}), "nextcloud", 1, 2, nil},
		"named like Mealie":      {pack(t, file{"recipes/recipe/recipe.json", a}), "nextcloud", 1, 0, nil},
		"Tandoor by itself":      {tandoorZIP(t, tandoorJSON("a", "")), "tandoor", 1, 0, nil},

		"an empty list":        {[]byte(`[]`), "", 0, 0, ErrUnknown},
		"no recipes":           {[]byte(`{"recipes":[]}`), "", 0, 0, ErrUnknown},
		"something else":       {[]byte(`{"name":"SECRET","version":1}`), "", 0, 0, ErrUnknown},
		"another type":         {[]byte(`{"@type":"WebSite","name":"SECRET","recipeIngredient":[]}`), "", 0, 0, ErrUnknown},
		"all broken":           {[]byte(schemaJSON("SECRET", `"recipeIngredient":5`)), "", 0, 0, ErrUnknown},
		"a foreign ZIP":        {pack(t, file{"recipe.json", `{"name":"SECRET"}`}), "", 0, 0, ErrUnknown},
		"not at the beginning": {[]byte("x" + a), "", 0, 0, ErrUnknown},
		"a text":               {[]byte(`"SECRET"`), "", 0, 0, ErrUnknown},
		"spaces":               {[]byte("  \n"), "", 0, 0, ErrUnknown},
		"nothing":              {nil, "", 0, 0, ErrUnknown},
	} {
		e, err := read(c.data)
		app, n, failed := "", 0, 0
		if err == nil {
			app, n, failed = e.App, len(e.Recipes), len(e.Failed)
		}
		if !errors.Is(err, c.err) || app != c.app || n != c.n || failed != c.failed || err != nil && strings.Contains(err.Error(), "SECRET") {
			t.Errorf("%s: %s %d %d %v", name, app, n, failed, err)
		}
	}
	// If it is broken anywhere, or ends too early, nothing is loaded.
	whole := `{"a":[1,"\"]"],"recipes":[` + a + `,{"@type":"Recipe","name":"b","image":"data:image/png;base64,QUJDQUJD"}],"b":{}}`
	if e, err := read([]byte(whole)); err != nil || len(e.Recipes) != 2 {
		t.Fatalf("%+v %v", e, err)
	}
	for end := range whole {
		if e, err := read([]byte(whole[:end])); !errors.Is(err, ErrUnknown) {
			t.Errorf("up to %q: %+v %v", whole[:end], e, err)
		}
	}
	for _, data := range []string{whole + "x", whole + whole, "[" + a + ",]", "[" + a + " " + b + "]", "[" + a + `,{"a":}]`, "[" + a + ",{]", "[" + a + ",tru]", "[" + a + "}", `{"recipes":[` + a + `],}`, `{"recipes" [` + a + `]}`, `{recipes:[` + a + `]}`, "[," + a + "]"} {
		if e, err := read([]byte(data)); !errors.Is(err, ErrUnknown) {
			t.Errorf("%s: %+v %v", data, e, err)
		}
	}
}

func TestSchemaSteps(t *testing.T) {
	step := func(name, text string) string {
		return fmt.Sprintf(`{"@type":"HowToStep","name":%q,"text":%q}`, name, text)
	}
	for value, want := range map[string]string{
		`"Mix.\n\n2. Bake.\n[Sauce]\nStir."`:  "Mix. | 2. Bake. | <Sauce>Stir.",
		`"1. Mix.\n2. Bake."`:                 "Mix. | Bake.",
		`["1. Mix.\r\n  Rest.  ","2) Bake."]`: "Mix.\nRest. | Bake.",
		`["## 2 sauces","Stir.","a\u2028b"]`:  "<2 sauces>Stir. | a\nb",
		`["## Sauce\nStir."]`:                 "## Sauce\nStir.",
		`"Mix."`:                              "Mix.",
		`""`:                                  "",
		`null`:                                "",
		`[]`:                                  "",
		`["",null," "]`:                       "",
		"[" + step("", "") + "]":              "",
		step("", "Mix."):                      "Mix.",
		"[" + step("Mix.", "") + "]":          "Mix.",
		"[" + step("Mix all", "Mix all well.") + "]":                                                                                 "Mix all well.",
		"[" + step("Step 1.", "Mix.") + "," + step("2 eggs", "B") + "]":                                                              "<Step 1.>Mix. | <2 eggs>B",
		`{"@type":"HowToSection","name":"Dough","itemListElement":[` + step("First", "Mix.") + `,"Bake."]}`:                          "<Dough: First>Mix. | Bake.",
		`[{"@type":"HowToSection","name":"Dough"},` + step("", "Mix.") + `,{"@type":"HowToSection","name":"Rest"}]`:                  "<Dough>Mix. | <Rest>",
		`[{"@type":["HowToSection"],"name":"Dough.","itemListElement":` + step("", "Mix.") + `}]`:                                    "<Dough.>Mix.",
		`{"@type":"ItemList","itemListElement":[` + step("", "a") + `,` + step("", "b") + `]}`:                                       "a | b",
		`[{"@type":"HowToStep","itemListElement":[{"@type":"HowToDirection","text":"Mix."},{"@type":"HowToTip","text":"Slowly."}]}]`: "Mix.\nSlowly.",
		`[{"@type":"HowToStep","text":"Mix. Slowly.","itemListElement":[{"text":"Mix."},"Rest."]}]`:                                  "Mix. Slowly.\nRest.",
		// Nothing is searched for in the text, which would take minutes for very many.
		`[{"@type":"HowToStep","text":"b a","itemListElement":["a","b"]}]`:                                                       "b a\na",
		`[{"@type":"HowToStep","text":"Mix.\n Rest a bit. Salted.","itemListElement":["Mix.","Rest  a bit.","Salt","Salted."]}]`: "Mix.\nRest a bit. Salted.\nSalt",
		`[{"itemListElement":[{"@type":"HowToStep","itemListElement":["a","b"]},"c"]}]`:                                          "a\nb | c",
		`[{"text":null}]`: "",
	} {
		if r, lost := oneSchema(t, `"recipeInstructions":`+value); spoken(r.Steps) != want || len(lost) != 0 {
			t.Errorf("%s:\n got %q\nwant %q, lost %v", value, spoken(r.Steps), want, lost)
		}
	}
	if r, _ := oneSchema(t, `"recipeInstructions":"MISSING"`); len(r.Steps) != 0 {
		t.Errorf("without steps: %+v", r)
	}
	if r, lost := oneSchema(t, `"recipeInstructions":[{"name":["x"],"text":"Mix."}]`); spoken(r.Steps) != "Mix." || lost["step.name"] != 1 {
		t.Errorf("a strange name: %+v %v", r.Steps, lost)
	}
}

func TestSchemaIngredients(t *testing.T) {
	for value, want := range map[string]string{
		`"Sauce:\n- 2 eggs\n[Dough]\n100 g flour"`:                                         "Sauce: 2 eggs; Dough: 100 g flour",
		`["2 eggs\n(large)","1.000 g flour","2 bis 3 EL Öl"]`:                              ": 2 eggs (large) | 1.000 g flour* | 2 bis 3 EL Öl*",
		`["1. 2 eggs","2. 100 g flour"]`:                                                   ": 2 eggs | 100 g flour",
		`["1. 2 eggs","100 g flour"]`:                                                      ": 1. 2 eggs* | 100 g flour",
		`[{"text":"2 eggs"},{"name":"salt"},{"text":"","name":"oil"},"",null,{"text":""}]`: ": 2 eggs | salt | oil",
		`["## 2 sauces","1 egg","## 3 kg:","[ ]","[a] b","[x][y]","##"]`:                   "2 sauces: 1 egg; 3 kg: [ ] | [a] b | [x][y] | ##",
		`null`: "", `""`: "", `[]`: "", `"MISSING"`: "",
	} {
		r, lost := oneSchema(t, `"recipeIngredient":`+value)
		if got := written(r.Sections); got != want || len(lost) != 0 {
			t.Errorf("%s:\n got %q\nwant %q, lost %v", value, got, want, lost)
		}
	}
}

func TestSchemaStrictFields(t *testing.T) {
	var bad []string
	add := func(field string, values ...string) {
		for _, v := range values {
			bad = append(bad, `"`+field+`":`+v)
		}
	}
	add("name", `"MISSING"`, `null`, `" "`, `5`, `true`, `{}`, `["Soup"]`)
	add("recipeIngredient", `5`, `true`, `{}`, `{"text":"2 eggs"}`, `[5]`, `[true]`, `[["2 eggs"]]`, `[{}]`, `[{"amount":2}]`, `[{"text":5}]`)
	add("recipeInstructions", `5`, `true`, `{}`, `[5]`, `[true]`, `[["Mix."]]`, `[{}]`, `[{"@type":"HowToStep"}]`, `[{"text":5}]`, `[{"text":["Mix."]}]`, `[{"name":"a","itemListElement":5}]`, `[{"itemListElement":[{}]}]`,
		`[{"itemListElement":[{"itemListElement":[{"itemListElement":[{"text":"too deep"}]}]}]}]`)
	mark := func(rest string) string { return `"dogear":{"made_by":"x",` + rest + `}` }
	bad = append(bad, mark(`"no_amount":"2 eggs"`), mark(`"no_amount":{}`), mark(`"no_amount":[5]`), mark(`"no_amount":["2 eggs",null]`), mark(`"no_amount":true`))
	for _, more := range bad {
		wrong, good := schemaJSON("SECRET", more), schemaJSON("Good", "")
		for _, data := range [][]byte{pack(t, file{"a/recipe.json", wrong}, file{"b/recipe.json", good}), []byte("[" + wrong + "," + good + "]")} {
			e, err := read(data)
			if err != nil || len(e.Failed) != 1 || e.Failed[0].File != "a/recipe.json" && e.Failed[0].File != "recipe 1" || strings.Contains(e.Failed[0].Err.Error(), "SECRET") || len(e.Recipes) != 1 || e.Recipes[0].Title != "Good" {
				t.Errorf("%s: %+v %v", more, e, err)
			}
		}
	}
}

func TestSchemaFields(t *testing.T) {
	for more, want := range map[string]string{ // servings, times, stars, source, labels, calories, notes, facts
		`"recipeYield":4`:   `4 0 0 0 "" [] "" "" []`,
		`"recipeYield":"4"`: `4 0 0 0 "" [] "" "" []`,
		`"recipeYield":["12 rolls","4 servings","6"]`:                                                                   `4 0 0 0 "" [] "" "" [{yield 12 rolls} {yield 4 servings}]`,
		`"recipeYield":["4","4 servings"]`:                                                                              `4 0 0 0 "" [] "" "" [{yield 4 servings}]`,
		`"recipeYield":{"@type":"QuantitativeValue","value":4}`:                                                         `4 0 0 0 "" [] "" "" []`,
		`"recipeYield":[]`:                                                                                              `0 0 0 0 "" [] "" "" []`,
		`"prepTime":"PT0H15M","cookTime":["PT1H"],"totalTime":"PT0H0M"`:                                                 `0 15 60 0 "" [] "" "" []`,
		`"prepTime":"15 minutes","cookTime":"10-20 min","totalTime":"overnight"`:                                        `0 15 20 0 "" [] "" "" [{prep_time 15 minutes} {cook_time 10-20 min} {total_time overnight}]`,
		`"prepTime":"PT0M","cookTime":"P30D","totalTime":"PT30S"`:                                                       `0 0 0 0 "" [] "" "" [{cook_time P30D} {total_time 1 min}]`,
		`"aggregateRating":{"ratingValue":"4.5"}`:                                                                       `0 0 0 4.5 "" [] "" "" []`,
		`"aggregateRating":{"ratingValue":8,"bestRating":10}`:                                                           `0 0 0 4 "" [] "" "" []`,
		`"aggregateRating":{"ratingValue":5,"ratingCount":0,"reviewCount":"0"}`:                                         `0 0 0 5 "" [] "" "" []`,
		`"aggregateRating":{"ratingValue":5,"ratingCount":0,"reviewCount":3}`:                                           `0 0 0 0 "" [] "" "" [{rating 5 (3)}]`,
		`"aggregateRating":{"ratingValue":0}`:                                                                           `0 0 0 0 "" [] "" "" []`,
		`"aggregateRating":{"ratingValue":"4.9","reviewCount":"10"}`:                                                    `0 0 0 0 "" [] "" "" [{rating 4.9 (10)}]`,
		`"aggregateRating":{"ratingValue":7}`:                                                                           `0 0 0 0 "" [] "" "" [{rating 7}]`,
		`"url":"","isBasedOn":"https://e.com/a","@id":"https://e.com/b"`:                                                `0 0 0 0 "https://e.com/a" [] "" "" []`,
		`"url":{"@id":"HTTP://e.com/a"}`:                                                                                `0 0 0 0 "HTTP://e.com/a" [] "" "" []`,
		`"mainEntityOfPage":{"@type":"WebPage","@id":"https://e.com/a"}`:                                                `0 0 0 0 "https://e.com/a" [] "" "" []`,
		`"@id":"#recipe","author":"Anna"`:                                                                               `0 0 0 0 "Anna" [] "" "" []`,
		`"url":"www.e.com/a","author":[{"name":"Anna"},"Ben"]`:                                                          `0 0 0 0 "Anna, Ben" [] "" "" [{source www.e.com/a}]`,
		`"url":"https://e.com/a","author":{"name":"Anna"}`:                                                              `0 0 0 0 "https://e.com/a" [] "" "" [{source Anna}]`,
		`"recipeCategory":["Soup, Lunch",{"name":"x"}],"keywords":"a,,b ","recipeCuisine":"it"`:                         `0 0 0 0 "" [Soup Lunch x a b it] "" "" []`,
		`"nutrition":{"calories":350,"proteinContent":"3 g","servingSize":"1 bowl"}`:                                    `0 0 0 0 "" [] "350 kcal" "" [{nutrition serving size 1 bowl, protein 3 g}]`,
		`"nutrition":[{"calories":"about 300"}]`:                                                                        `0 0 0 0 "" [] "about 300" "" []`,
		`"tool":[{"name":"Pan"},"Bowl"]`:                                                                                `0 0 0 0 "" [] "" "" [{tools Pan, Bowl}]`,
		`"tool":"Pan"`:                                                                                                  `0 0 0 0 "" [] "" "" [{tools Pan}]`,
		`"comment":[{"name":"Author Notes","text":"a"},{"name":"x","text":"b"},"c",{"name":"Author Notes","text":"d"}]`: `0 0 0 0 "" [] "" "a\n\nd" [{comments b} {comments c}]`,
	} {
		r, lost := oneSchema(t, more)
		if got := fmt.Sprintf("%d %d %d %g %q %v %q %q %v", r.Servings, r.Prep, r.Cook, r.Stars, r.Source, r.Labels, r.Calories, r.Notes, r.Facts); got != want {
			t.Errorf("%s:\n got %s\nwant %s, lost %v", more, got, want, lost)
		}
	}
	if r, _ := oneSchema(t, `"description":" Good.  \n","comment":[{"name":"Author Notes","text":"Good."}],"inLanguage":"en-US"`); r.Description != "" || r.Notes != "Good." || r.Language != "en-US" || r.FromDogear {
		t.Errorf("%+v", r)
	}
	for more, want := range map[string]string{
		`"dateCreated":"2021-01-30T14:58:58+0000"`: "2021-01-30T14:58:58Z", `"dateCreated":"2021-01-30T14:58:58.123+00:00"`: "2021-01-30T14:58:58.123Z", `"dateCreated":"1612018738"`: "2021-01-30T14:58:58Z",
		`"dateCreated":"0","datePublished":"2021-01-30"`: "0001-01-01T00:00:00Z", `"dateCreated":161201873800000`: "0001-01-01T00:00:00Z", `"dateCreated":"soon"`: "0001-01-01T00:00:00Z",
	} {
		if r, _ := oneSchema(t, more); r.Created.UTC().Format(time.RFC3339Nano) != want {
			t.Errorf("%s: %v", more, r.Created)
		}
	}
	if _, lost := oneSchema(t, `"SECRET":"x","empty":[],"id":5,"video":{"a":1},"dogear":"x"`); !maps.Equal(lost, map[string]int{"unknown": 1}) {
		t.Errorf("other fields: %v", lost)
	}
}

// TestByDogear: Dogear's own file is read as it was written, without a guess.
func TestByDogear(t *testing.T) {
	const own = `"name":"Pancakes (2)","alternateName":"Pancakes","inLanguage":"pl","recipeIngredient":["Do podania:","1.125 kg flour","1. egg","# x","[y]","## 2 sosy:","7 Up","- 2 eggs"],
		"recipeInstructions":[{"@type":"HowToStep","name":"","text":"1. Mix:"},{"@type":"HowToStep","name":"","text":"[Rest]\n\n  2. a"},"## b"],"nutrition":{"calories":"350"},"recipeYield":1,`
	r, lost := oneSchema(t, own+`"dogear":{"made_by":"Dogear 1.5.0","no_amount":["7 Up","none"],"no_servings":true}`)
	if r.Title != "Pancakes" || !r.FromDogear || r.Language != "pl" || r.Servings != 0 || r.Calories != "350" || len(lost) != 0 ||
		written(r.Sections) != ": Do podania: | 1.125 kg flour | 1. egg | # x | [y]; 2 sosy:: 7 Up* | - 2 eggs" || spoken(r.Steps) != "1. Mix: | [Rest]\n\n  2. a | ## b" {
		t.Errorf("%+v %v", r, lost)
	}
	for mark, servings := range map[string]int{`"made_by":"x"`: 1, `"made_by":"x","no_servings":false`: 1, `"made_by":"x","no_servings":"yes"`: 1, `"made_by":5,"no_servings":true,"no_amount":null`: 0, `"no_servings":true`: 1} {
		if r, _ := oneSchema(t, own+`"dogear":{`+mark+`}`); r.Servings != servings || r.FromDogear != strings.Contains(mark, "made_by") {
			t.Errorf("%s: %+v", mark, r)
		}
	}
	for name, want := range map[string]string{"Pancakes": "Pancakes and more", "Pancakes and (12)": "Pancakes and more", "Crêpes": "Crêpes", "Crêpes (2)": "Crêpes (2)"} {
		if r, _ := oneSchema(t, `"name":"`+name+`","alternateName":"Pancakes and more","dogear":{"made_by":"x"}`); r.Title != want {
			t.Errorf("%s: %s", name, r.Title)
		}
	}
	// Dogear writes no titles of steps, but another program can add some.
	for steps, want := range map[string]string{
		`{"@type":"HowToSection","name":"Dough:","itemListElement":[{"@type":"HowToStep","text":"1. Mix:"},"2. Rest"]},"Eat"`: "<Dough:>1. Mix: | 2. Rest | Eat",
		`{"@type":"HowToStep","name":"Dough","text":"Mix"}`:                                                                   "<Dough>Mix",
		`{"@type":"HowToSection","name":"Cake"},{"@type":"HowToSection","name":"Dough","itemListElement":["Mix"]}`:            "<Cake: Dough>Mix",
		`"Mix",{"@type":"HowToSection","name":"Rest it","itemListElement":[]}`:                                                "Mix | <Rest it>",
	} {
		if r, _ := oneSchema(t, `"recipeInstructions":[`+steps+`],"dogear":{"made_by":"x"}`); spoken(r.Steps) != want {
			t.Errorf("%s: %s, want %s", steps, spoken(r.Steps), want)
		}
	}
	// Someone changed the servings, and put it into a program that writes plain texts.
	if r, _ := oneSchema(t, own+`"recipeYield":4,"recipeInstructions":"1. Mix.\n2. Bake.","recipeIngredient":"7  Up\r\n 2 eggs\n  ## Dough\n1.000 g  Mehl\n","dogear":{"made_by":"x","no_servings":true,"no_amount":["7 Up","1.000 g Mehl"]}`); r.Servings != 4 || spoken(r.Steps) != "1. Mix.\n2. Bake." || written(r.Sections) != ": 7 Up* | 2 eggs; Dough: 1.000 g Mehl*" {
		t.Errorf("changed: %+v", r)
	}
}

var lenientSchema = []struct {
	field, lost string
	kind        Kind
	text        bool // any text or number is right
}{
	{`"description":%s`, "description", "", true},
	{`"comment":%s`, "comment.text", Comments, true},
	{`"comment":[{"name":"Author Notes","text":%s}]`, "comment.text", Comments, true},
	{`"recipeYield":%s`, "recipeYield", Yield, true},
	{`"recipeYield":{"value":%s}`, "recipeYield", Yield, true},
	{`"prepTime":%s`, "prepTime", PrepTime, false},
	{`"cookTime":%s`, "cookTime", CookTime, false},
	{`"totalTime":%s`, "totalTime", TotalTime, true},
	{`"url":%s`, "url", "", true},
	{`"isBasedOn":%s`, "isBasedOn", "", true},
	{`"mainEntityOfPage":%s`, "mainEntityOfPage", "", true},
	{`"creditText":%s`, "creditText", Source, true},
	{`"author":%s`, "author", Source, true},
	{`"author":{"name":%s}`, "author", Source, true},
	{`"recipeCategory":%s`, "recipeCategory", Labels, true},
	{`"keywords":%s`, "keywords", Labels, true},
	{`"recipeCuisine":[%s]`, "recipeCuisine", Labels, true},
	{`"aggregateRating":%s`, "aggregateRating", Rating, false},
	{`"aggregateRating":{"ratingValue":%s}`, "aggregateRating", Rating, false},
	{`"aggregateRating":{"ratingValue":4,"bestRating":%s}`, "", "", true},
	{`"nutrition":%s`, "nutrition", Nutrition, false},
	{`"nutrition":{"calories":%s}`, "nutrition.calories", Nutrition, true},
	{`"nutrition":{"fatContent":%s}`, "nutrition.fatContent", Nutrition, true},
	{`"tool":%s`, "tool", Tools, true},
	{`"dateCreated":%s`, "dateCreated", "", false},
	{`"datePublished":%s`, "", "", true},
	{`"inLanguage":%s`, "inLanguage", "", true},
	{`"alternateName":%s`, "", "", true},
	{`"image":%s`, "", "", true},
	{`"id":%s`, "", "", true},
}

func TestSchemaLenientFields(t *testing.T) {
	for _, f := range lenientSchema {
		for value, shown := range map[string]string{`{"a":["b"]}`: "", `[["b"]]`: "", `"strange"`: "strange", `7.5`: "7.5", `true`: "true", `null`: "", `""`: ""} {
			more := fmt.Sprintf(f.field, value)
			r, lost := oneSchema(t, more)
			if r.Title != "Soup" || written(r.Sections) != ": 2 eggs" || spoken(r.Steps) != "Cook." {
				t.Errorf("%s: %+v", more, r)
			}
			if f.lost == "" {
				continue
			}
			isText := value[0] == '"' || value == "7.5"
			wrong := value != "null" && value != `""` && (!f.text || !isText)
			if f.lost == "recipeYield" && value == "7.5" || f.lost == "dateCreated" && value == "7.5" {
				continue // no servings, and a second of the year 1970
			}
			if value[0] == '{' && (f.field == `"aggregateRating":%s` || f.field == `"nutrition":%s`) {
				continue // nothing that is known is in it
			}
			if got := lost[f.lost] == 1; got != wrong {
				t.Errorf("%s: lost %v", more, lost)
			}
			if wrong && shown != "" && f.kind != "" && !slices.Contains(r.Facts, Fact{f.kind, shown}) {
				t.Errorf("%s: not in the original text: %+v", more, r.Facts)
			}
		}
	}
}

func TestSchemaPictures(t *testing.T) {
	good := "data:image/png;base64,QUJD"
	for image, want := range map[string]string{
		`"` + good + `"`:   "ABC",
		`["` + good + `"]`: "ABC",
		`{"@type":"ImageObject","url":"` + good + `"}`:                                             "ABC",
		`["https://e.com/a.jpg",{"url":5},"data:image/jpeg;charset=x;base64,QUI=","` + good + `"]`: "AB",
		`"https://e.com/a.jpg"`:         "none",
		`"/data:image/png;base64,QUJD"`: "none",
		`"data:image/svg+xml,%3Csvg"`:   "broken",
		`"data:image/"`:                 "broken",
		`"data:image/png;base64,%%%"`:   "broken",
		`"data:image/png;base64,QUJDR"`: "broken",
		`"\u0064ata:image/12"`:          "broken", // where no picture is
		`"\u0064ata:image/-9"`:          "broken",
		`"\u0064ata:image/999999999"`:   "broken",
		`"\u0064ata:image/x"`:           "none",
	} {
		data := strings.Replace(schemaJSON("Soup", `"image":"HERE"`), `"HERE"`, image, 1)
		e, err := read([]byte(data))
		if err != nil || len(e.Recipes) != 1 {
			t.Fatalf("%s: %+v %v", image, e, err)
		}
		if got := pictureOf(e.Recipes[0]); got != want {
			t.Errorf("%s: %q, want %q", image, got, want)
		}
	}
}

// TestManyPictures: each recipe gets its own picture, wherever it stands in the file.
func TestManyPictures(t *testing.T) {
	var recipes, want []string
	for i := range 60 {
		picture := strings.Repeat(fmt.Sprint("picture ", i, "?>"), 1+i*i)
		code := base64.StdEncoding.EncodeToString([]byte(picture))
		start := "data:image/png;base64,"
		if i%3 == 0 {
			start, code = `data:image\/png;base64,`, strings.ReplaceAll(code, "/", `\/`)
		}
		// The second one of a recipe is passed over.
		recipes = append(recipes, strings.Replace(schemaJSON(fmt.Sprint(i, " ż"), `"image":["HERE","data:image/png;base64,QUJD"]`), "HERE", start+code, 1))
		want = append(want, picture)
	}
	e, err := read([]byte(`{"x":"ż","recipes": [` + strings.Join(recipes, ", ") + `]}`))
	if err != nil || len(e.Recipes) != len(want) {
		t.Fatalf("%+v %v", e, err)
	}
	for i, r := range e.Recipes {
		if got := pictureOf(r); got != want[i] {
			t.Errorf("recipe %d has %.20q with %d bytes, want %.20q with %d", i, got, len(got), want[i], len(want[i]))
		}
	}
}

// ofSize is a file of any size that isn't in memory: a JSON with a picture of this
// many times "QUJD".
type ofSize struct {
	before, after string
	n             int64
}

func (f ofSize) size() int64 { return int64(len(f.before)+len(f.after)) + 4*f.n }

func (f ofSize) ReadAt(p []byte, at int64) (n int, err error) {
	for n < len(p) {
		pos := at + int64(n)
		switch rest := pos - int64(len(f.before)); {
		case pos >= f.size():
			return n, io.EOF
		case rest < 0:
			n += copy(p[n:], f.before[pos:])
		case rest < 4*f.n:
			n += copy(p[n:], quads[rest%4:min(int64(len(quads)), rest%4+4*f.n-rest)])
		default:
			n += copy(p[n:], f.after[rest-4*f.n:])
		}
	}
	return n, nil
}

var quads = strings.Repeat("QUJD", 1<<14)

func TestSchemaMemory(t *testing.T) {
	before, after, _ := strings.Cut(schemaJSON("Soup", `"image":["data:image/png;base64,HERE"]`), "HERE")
	f := ofSize{"[" + before, after + "," + schemaJSON("Cake", "") + "]", 4 << 20}
	var e *Export
	var err error
	if n := allocated(func() { e, err = Read(context.Background(), f, f.size()) }); n >= 2 {
		t.Errorf("%d MB for a file with a picture of 16 MB", n)
	}
	if err != nil || len(e.Recipes) != 2 || e.Recipes[1].Picture != nil {
		t.Fatalf("%+v %v", e, err)
	}
	in, err := e.Recipes[0].Picture()
	if err != nil {
		t.Fatal(err)
	}
	if n, err := io.Copy(io.Discard, in); n != 12<<20 || err != nil {
		t.Errorf("a picture of %d bytes: %v", n, err)
	}
}

// allocated is how many megabytes a function takes, one after the other.
func allocated(f func()) uint64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	f()
	runtime.ReadMemStats(&after)
	return (after.TotalAlloc - before.TotalAlloc) >> 20
}

// TestManyDirections: a step with very many parts is put together in one go. Adding
// one after the other to its text would copy 800 MB here.
func TestManyDirections(t *testing.T) {
	const n = 20_000
	data := []byte(schemaJSON("Soup", `"recipeInstructions":[{"@type":"HowToStep","text":"Mix.","itemListElement":[`+strings.Repeat(`"abc",`, n-1)+`"abc"]}]`))
	var e *Export
	var err error
	if mb := allocated(func() { e, err = read(data) }); mb >= 100 {
		t.Errorf("%d MB for %d directions", mb, n)
	}
	if err != nil || len(e.Recipes) != 1 || len(e.Recipes[0].Steps) != 1 || len(e.Recipes[0].Steps[0].Text) != len("Mix.")+4*n {
		t.Errorf("%.300v %v", e, err)
	}
}

func TestSchemaLimits(t *testing.T) {
	defer func(recipe, text int64) { maxSchemaRecipe, maxSchemaText = recipe, text }(maxSchemaRecipe, maxSchemaText)
	a, long := schemaJSON("a", ""), schemaJSON("long", `"description":"`+strings.Repeat("x", 5000)+`"`)
	both := func(recipes ...string) [][]byte {
		var files []file
		for i, r := range recipes {
			files = append(files, file{fmt.Sprint(i, "/recipe.json"), r})
		}
		return [][]byte{pack(t, files...), []byte("[" + strings.Join(recipes, ",") + "]"), []byte(`{"x":1,"recipes":[` + strings.Join(recipes, ",") + `]}`)}
	}
	for i, data := range both(a, long, a) {
		maxSchemaRecipe, maxSchemaText = 4000, 1<<20
		if e, err := read(data); err != nil || len(e.Recipes) != 2 || len(e.Failed) != 1 {
			t.Errorf("a long one, %d: %+v %v", i, e, err)
		}
		maxSchemaRecipe, maxSchemaText = 10_000, 5200
		if _, err := read(data); !errors.Is(err, ErrTooMuch) {
			t.Errorf("all texts, %d: %v", i, err)
		}
	}
	maxSchemaRecipe, maxSchemaText = 4000, 1<<20
	if _, err := read([]byte(long)); !errors.Is(err, ErrUnknown) {
		t.Errorf("only a long one: %v", err)
	}
	if e, err := read([]byte(strings.Replace(long, "{", `{"@graph":[`+a+`],`, 1))); err != nil || len(e.Recipes) != 1 {
		t.Errorf("a list in a long one: %+v %v", e, err)
	}

	maxSchemaRecipe, maxSchemaText = 2<<20, 64<<20
	for i, data := range both(slices.Repeat([]string{`{"name":"a","recipeIngredient":[]}`}, 2001)...) {
		if _, err := read(data); !errors.Is(err, ErrTooMuch) {
			t.Errorf("2001, %d: %v", i, err)
		}
	}
	if e, err := read([]byte("[" + strings.Repeat(`{"name":"a","recipeIngredient":[]},`, 1999) + a + "]")); err != nil || len(e.Recipes) != 2000 {
		t.Errorf("2000: %v", err)
	}
	for _, n := range []int{19, 20} {
		for i, data := range both(append(slices.Repeat([]string{`{"x":1}`}, n), a)...) {
			if _, err := read(data); (err == nil) != (n == 19) {
				t.Errorf("%d others first, %d: %v", n, i, err)
			}
		}
	}
	for name, more := range map[string]string{
		"lines":     `"recipeIngredient":[` + strings.Repeat(`"a",`, 3000) + `"a"]`,
		"one text":  `"recipeIngredient":"` + strings.Repeat(`a\n`, 3000) + `"`,
		"steps":     `"recipeInstructions":[` + strings.Repeat(`"a",`, 3000) + `"a"]`,
		"labels":    `"keywords":"` + strings.Repeat(`a,`, 3000) + `"`,
		"odd ones":  `"tool":[` + strings.Repeat(`true,`, 3000) + `true]`,
		"yields":    `"recipeYield":[` + strings.Repeat(`"a",`, 3000) + `"a"]`,
		"long note": `"description":"` + strings.Repeat("a", 500_001) + `"`,
	} {
		for _, data := range both(schemaJSON("b", more), a) {
			if e, err := read(data); err != nil || len(e.Failed) != 1 || len(e.Recipes) != 1 || e.Recipes[0].Title != "a" {
				t.Errorf("many %s: %v", name, err)
			}
		}
	}

	ctx, stop := context.WithCancel(context.Background())
	stop()
	for i, data := range both(a, a) {
		if _, err := Read(ctx, bytes.NewReader(data), int64(len(data))); !errors.Is(err, context.Canceled) {
			t.Errorf("stopped, %d: %v", i, err)
		}
	}
}

// FuzzSchema: a recipe that comes out can be stored, whether it is by itself or in a
// ZIP. A field that isn't needed never costs it, and taking out the pictures changes
// nothing else.
func FuzzSchema(f *testing.F) {
	f.Add([]byte(ofNextcloud))
	f.Add([]byte(ofRecipeSage(`"data:image/png;base64,QUJD"`)))
	f.Add([]byte(schemaJSON("a", `"dogear":{"made_by":"x","no_amount":["2 eggs"],"no_servings":true},"alternateName":"b","recipeYield":1`)))
	f.Add([]byte(`{"@graph":[{"@type":"WebSite"},{"@type":["Recipe"],"name":"a","recipeInstructions":{"@type":"HowToSection","name":"b","itemListElement":[{"@type":"HowToStep","itemListElement":[{"text":"c"},"d"]}]}}]}`))
	for _, value := range []string{`"data:image\/png;base64,\/\/8="`, `{"url":"\u0064ata:image/5"}`, `"[a]"`, `"## 1"`, `[{"name":"a","text":"b"}]`, `1e999`, `"\u0000"`, `"PT1H"`, `[[]]`} {
		f.Add([]byte(value))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		for _, whole := range [][]byte{data, pack(t, file{"a/recipe.json", string(data)}, file{"a/full.jpg", "x"})} {
			e, err := read(whole)
			if err != nil {
				if !errors.Is(err, ErrUnknown) && !errors.Is(err, ErrTooMuch) && !errors.Is(err, ErrDogear) {
					t.Errorf("%v", err)
				}
				continue
			}
			for i := range e.Recipes {
				checkRecipe(t, &e.Recipes[i])
				_ = pictureOf(e.Recipes[i])
			}
		}
		if len(data) > 1000 || !json.Valid(data) || !bytes.Equal(data, bytes.ToValidUTF8(data, nil)) {
			return
		}

		// In place of a field that isn't needed, together with the note on lines.
		var all []string
		for _, field := range lenientSchema {
			more := fmt.Sprintf(field.field, `"HERE"`) + `,"recipeIngredient":["7 Up","2 eggs"],"dogear":{"made_by":"x","no_amount":["7 Up"]}`
			all = append(all, strings.Replace(schemaJSON("Soup", more), `"HERE"`, string(data), 1))
		}
		e, err := read([]byte("[" + strings.Join(all, ",") + "]"))
		if err != nil || len(e.Recipes) != len(all) {
			t.Fatalf("%s: %+v %v", data, e, err)
		}
		for i := range e.Recipes {
			r := &e.Recipes[i]
			checkRecipe(t, r)
			_ = pictureOf(*r)
			if written(r.Sections) != ": 7 Up* | 2 eggs" || spoken(r.Steps) != "Cook." {
				t.Errorf("%s in %s: %+v", data, lenientSchema[i].field, r)
			}
		}

		// The items are the same as if the whole JSON were in memory.
		var want any
		if json.Unmarshal(data, &want) != nil || bytes.Contains(data, []byte("data:")) {
			return
		}
		j := newJSONItems(bytes.NewReader([]byte("["+string(data)+"]")), int64(len(data)+2))
		if err := j.each(func(item []byte, _ string) error {
			var got any
			if err := json.Unmarshal(item, &got); err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("%q became %q", data, item)
			}
			return nil
		}); err != nil {
			t.Errorf("%q: %v", data, err)
		}
	})
}
