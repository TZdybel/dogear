package otherapps

import (
	"bytes"
	"compress/gzip"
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

func zipped(data string) string {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	_, _ = io.WriteString(z, data)
	_ = z.Close()
	return b.String()
}

// changed is a JSON object with more fields, or other values for its own. The value
// "MISSING" takes one away.
func changed(o object, more string) string {
	var change object
	if err := json.Unmarshal([]byte("{"+more+"}"), &change); err != nil {
		panic(more + ": " + err.Error())
	}
	maps.Copy(o, change)
	maps.DeleteFunc(o, func(_ string, v any) bool { return v == "MISSING" })
	data, _ := json.Marshal(o)
	return string(data)
}

func paprikaJSON(name, more string) string {
	return changed(object{"name": name, "ingredients": "2 eggs", "directions": "Cook.", "description": "", "rating": 0, "photos": []any{}, "photo_large": nil, "photo_data": ""}, more)
}

// paprikaRecipe is a small recipe file in an export.
func paprikaRecipe(name, more string) file {
	return file{name + ".paprikarecipe", zipped(paprikaJSON(name, more))}
}

// onePaprika reads an export with a single recipe.
func onePaprika(t *testing.T, more string) (Recipe, map[string]int) {
	t.Helper()
	e, err := read(pack(t, paprikaRecipe("Soup", more)))
	if err != nil || e.App != "paprika" || len(e.Recipes) != 1 {
		t.Fatalf("%s: %+v %v", more, e, err)
	}
	return e.Recipes[0], e.Lost
}

func TestPaprika(t *testing.T) {
	r, lost := onePaprika(t, `"name":"Soup\n","ingredients":"for the soup:\n2 EL Mehl\n0,25l Milch","directions":"1. Mix.\n\n2. Cook.","description":"Good.\nVery.","notes":"Use milk.\n\nFreeze.",
		"servings":"Servings: 4","prep_time":"10 mins","cook_time":"1 hr 15 mins","total_time":"2 hours","rating":4,"categories":["Suppen","Soup"],"source":"Chefkoch.de","source_url":"https://e.com/soup",
		"created":"2022-01-04 14:32:18","nutritional_info":"Calories: 718; Total Fat: 40 g","difficulty":"Easy","uid":"SECRET","hash":"SECRET","photo":"SECRET","photo_hash":"SECRET","photo_large":"SECRET","image_url":"https://e.com/SECRET.jpg"`)
	want := `{File:Soup.paprikarecipe Title:Soup Description:Good.
Very. Source:https://e.com/soup Created:2022-01-04 14:32:18 +0000 UTC Servings:4 Prep:10 Cook:75 Stars:4 Labels:[Suppen Soup] Sections:[{Name:for the soup Lines:[{Text:2 EL Mehl AsWritten:false} {Text:0,25l Milch AsWritten:false}] Step:0}] Steps:[{Title: Text:Mix.} {Title: Text:Cook.}] Notes:Use milk.

Freeze. Calories:Calories: 718; Total Fat: 40 g Facts:[{Kind:yield Text:Servings: 4} {Kind:prep_time Text:10 mins} {Kind:cook_time Text:1 hr 15 mins} {Kind:total_time Text:2 hours} {Kind:source Text:Chefkoch.de} {Kind:nutrition Text:Calories: 718; Total Fat: 40 g} {Kind:difficulty Text:Easy}] Picture:<nil> Language: FromDogear:false}`
	if got := fmt.Sprintf("%+v", r); got != want || len(lost) != 0 {
		t.Errorf("got\n%s\nwant\n%s\nlost %v", got, want, lost)
	}

	for more, want := range map[string]string{ // servings, preparation, cooking, source, calories, facts
		`"prep_time":"10-15 min","cook_time":"overnight"`: "0 15 0   [{prep_time 10-15 min} {cook_time overnight}]",
		`"prep_time":"20","cook_time":"about 1 hour"`:     "0 0 0   [{prep_time 20} {cook_time about 1 hour}]",
		`"prep_time":"0 mins","cook_time":"30 days"`:      "0 0 0   [{prep_time 0 mins} {cook_time 30 days}]",
		`"servings":"4"`:                                            "4 0 0   []",
		`"servings":4`:                                              "4 0 0   []",
		`"servings":"0"`:                                            "0 0 0   []",
		`"servings":"2.5"`:                                          "0 0 0   [{yield 2.5}]",
		`"servings":"4 servings"`:                                   "4 0 0   [{yield 4 servings}]",
		`"servings":"Servings: 6 - 8"`:                              "0 0 0   [{yield Servings: 6 - 8}]",
		`"servings":"about 20 rolls"`:                               "0 0 0   [{yield about 20 rolls}]",
		`"source":"Grandma's book, p. 5"`:                           "0 0 0 Grandma's book, p. 5  []",
		`"source":"see https://e.com/a","source_url":" "`:           "0 0 0 see https://e.com/a  []",
		`"source":"https://e.com/a","source_url":"https://e.com/a"`: "0 0 0 https://e.com/a  []",
		`"source":"Anna","source_url":"nowhere"`:                    "0 0 0 nowhere  [{source Anna}]",
		`"nutritional_info":"Calories: 5\nFat: 3 g"`:                "0 0 0   [{nutrition Calories: 5\nFat: 3 g}]",
		`"nutritional_info":"` + strings.Repeat("a", 201) + `"`:     "0 0 0   [{nutrition " + strings.Repeat("a", 201) + "}]",
	} {
		r, _ := onePaprika(t, more)
		if got := fmt.Sprint(r.Servings, r.Prep, r.Cook, " ", r.Source, " ", r.Calories, " ", r.Facts); got != want {
			t.Errorf("%s:\n got %q\nwant %q", more, got, want)
		}
	}
	if r, _ := onePaprika(t, `"ingredients":null,"directions":null`); len(r.Sections)+len(r.Steps) != 0 {
		t.Errorf("no ingredients: %+v", r)
	}
	if _, lost := onePaprika(t, `"SECRET":"x","cookbook":{"name":"Mine"},"on_favorites":false,"scale":0,"links":[],"facts":{},"empty":" "`); !reflect.DeepEqual(lost, map[string]int{"unknown": 1}) {
		t.Errorf("fields of another version: %v", lost)
	}
}

func TestPaprikaStrictFields(t *testing.T) {
	var files []file
	add := func(field string, values ...string) {
		for _, v := range values {
			files = append(files, paprikaRecipe(fmt.Sprint(len(files)), `"`+field+`":`+v))
		}
	}
	add("name", `"MISSING"`, `null`, `" "`, `5`, `true`, `{}`, `["Soup"]`)
	for _, field := range []string{"ingredients", "directions"} {
		add(field, `"MISSING"`, `5`, `true`, `{}`, `["2 eggs"]`)
	}
	for _, data := range []string{"", "[]", "null", "{", `{"name":"a"`, `{} {}`, "{\"name\":\"\xff\",\"ingredients\":\"\",\"directions\":\"\"}"} {
		files = append(files, file{"x.paprikarecipe", zipped(data)})
	}
	files = append(files, file{"no gzip.paprikarecipe", "{}"}, file{"nothing.paprikarecipe", ""}, file{"cut.paprikarecipe", zipped(paprikaJSON("SECRET", ""))[:60]})
	for _, f := range files {
		e, err := read(pack(t, f, paprikaRecipe("Good", "")))
		if err != nil || len(e.Failed) != 1 || e.Failed[0].File != f.name || len(e.Recipes) != 1 || e.Recipes[0].Title != "Good" {
			t.Errorf("%s: %+v %v", f.name, e, err)
		}
	}
}

var lenientPaprika = []struct {
	field, lost string
	kind        Kind
	text        bool // any text or number is right
}{
	{`"description":%s`, "description", "", true},
	{`"notes":%s`, "notes", Notes, true},
	{`"servings":%s`, "servings", Yield, true},
	{`"prep_time":%s`, "prep_time", PrepTime, false},
	{`"cook_time":%s`, "cook_time", CookTime, false},
	{`"total_time":%s`, "total_time", TotalTime, true},
	{`"rating":%s`, "rating", Rating, false},
	{`"categories":%s`, "categories", Labels, false},
	{`"categories":[%s]`, "categories", Labels, true},
	{`"source":%s`, "source", Source, true},
	{`"source_url":%s`, "source_url", Source, true},
	{`"created":%s`, "created", "", false},
	{`"nutritional_info":%s`, "nutritional_info", Nutrition, true},
	{`"difficulty":%s`, "difficulty", Difficulty, true},
	{`"photos":%s`, "photos", "", false},
	{`"photos":[%s]`, "photos", "", false},
	{`"photos":[{"data":%s}]`, "photos.data", "", true},
	{`"photo_data":%s`, "photo_data", "", true},
	{`"photo_large":%s`, "", "", true},
	{`"uid":%s`, "", "", true},
}

func TestPaprikaLenientFields(t *testing.T) {
	for _, f := range lenientPaprika {
		for value, shown := range map[string]string{`{"a":["b"]}`: "", `[["b"]]`: "", `"strange"`: "strange", `7.5`: "7.5", `true`: "true", `null`: "", `""`: ""} {
			more := fmt.Sprintf(f.field, value)
			r, lost := onePaprika(t, more)
			if r.Title != "Soup" || written(r.Sections) != ": 2 eggs" || len(r.Steps) != 1 {
				t.Errorf("%s: %+v", more, r)
			}
			want := map[string]int{f.lost: 1}
			isPhoto := strings.HasSuffix(f.lost, "data") && value == "7.5"
			if f.lost == "" || f.text && (value[0] == '"' || value == "7.5" && f.lost != "servings" && !isPhoto) || value == "null" || value == `""` ||
				f.lost == "photos" && f.field[len(f.field)-1] == ']' && value[0] == '{' {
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

func TestPaprikaPictures(t *testing.T) {
	code := base64.StdEncoding.EncodeToString
	small, one, two := code([]byte("small???>>")), code([]byte("one")), code([]byte("two"))
	if !strings.Contains(small, "/") || !strings.HasSuffix(small, "==") {
		t.Fatal(small)
	}
	breaks := strings.Join(strings.Split(small, ""), `\r\n`)
	for more, want := range map[string]string{
		`"photo_data":"` + small + `"`: "small???>>",
		`"photo_data":"` + small + `","photos":[{"name":"x","filename":"1.jpg","data":"` + one + `"},{"filename":"2.jpg","data":"` + two + `"}]`:            "one",
		`"photo_data":"` + small + `","photos":[{"filename":"1.jpg","data":"` + one + `"},{"filename":"2.jpg","data":"` + two + `"}],"photo_large":"2.jpg"`: "two",
		`"photo_data":"` + small + `","photos":[{"filename":"1.jpg","data":""},{"filename":"2.jpg","data":"` + two + `"}],"photo_large":"1.jpg"`:            "two",
		`"photo_data":"` + small + `","photos":[{"filename":"1.jpg"},null,5,{"data":[]}],"photo_large":"9.jpg"`:                                             "small???>>",
		`"photo_data":"` + strings.TrimRight(small, "=") + `"`:                                                                                              "small???>>",
		`"photo_data":""`:   "none",
		`"photo_data":null`: "none",
		// Only at these two places is it a picture.
		`"notes":"\"photo_data\":\"` + one + `\"","photo_data":"` + small + `"`:                                  "small???>>",
		`"extra":{"photo_data":"` + one + `","photos":[{"data":"` + one + `"}],"data":"x"},"data":"` + one + `"`: "none",
		`"photos":[{"more":{"data":"` + one + `"},"photo_data":"` + one + `"},[{"data":"` + one + `"}]]`:         "none",
		`"photos":{"data":"` + one + `"},"zz":[{"data":"` + one + `"}]`:                                          "none",
		`"photo_data":"%%%%"`:                    "broken",
		`"photo_data":"` + one + `=` + one + `"`: "broken",
		`"photo_data":"b25l==b25l"`:              "broken",
		`"photo_data":"b25lb"`:                   "broken",
		`"photo_data":"\u00e9"`:                  "broken",
	} {
		r, _ := onePaprika(t, more)
		if got := pictureOf(r); got != want {
			t.Errorf("%s: %q, want %q", more, got, want)
		}
	}
	// As a Mac writes it, and other ways that only the raw JSON can show.
	for _, data := range []string{
		strings.ReplaceAll(small, "/", `\/`), strings.ReplaceAll(small, "/", `\u002f`), strings.ReplaceAll(small, "/", `\u002F`), strings.ReplaceAll(small, "=", `\u003d`), breaks, " " + small + `\t`,
	} {
		f := paprikaRecipe("Soup", "")
		f.data = zipped(strings.Replace(paprikaJSON("Soup", ""), `"photo_data":""`, `"photo_data": "`+data+`"`, 1))
		e, err := read(pack(t, f))
		if err != nil {
			t.Fatal(err)
		}
		if got := pictureOf(e.Recipes[0]); got != "small???>>" {
			t.Errorf("%s: %q", data, got)
		}
	}
	// Of any length, whatever the size of the pieces that are read.
	large := strings.Repeat("0123456789?>", 20_000)
	data := strings.ReplaceAll(code([]byte(large)), "/", `\\/`)
	r, _ := onePaprika(t, `"photos":[{"data":"`+strings.ReplaceAll(data, `\\/`, `/`)+`"}]`)
	if got := pictureOf(r); got != large {
		t.Errorf("a large one has %d bytes", len(got))
	}
}

// pictureOf returns the bytes of a picture, or "none" or "broken".
func pictureOf(r Recipe) string {
	if r.Picture == nil {
		return "none"
	}
	in, err := r.Picture()
	if err != nil {
		return "broken"
	}
	defer func() { _ = in.Close() }()
	data, err := io.ReadAll(in)
	if err != nil {
		return "broken"
	}
	return string(data)
}

// TestPaprikaMemory: pictures inside a recipe never are in memory.
func TestPaprikaMemory(t *testing.T) {
	photo := strings.Repeat(`QUJD\/`, 20<<20/6)
	f := paprikaRecipe("Soup", "")
	f.data = zipped(strings.Replace(paprikaJSON("Soup", ""), `"photo_data":""`, `"photo_data":"`+photo+`","photos":[{"data":"`+photo+`"}]`, 1))
	data := pack(t, f)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	e, err := read(data)
	runtime.ReadMemStats(&after)
	if err != nil || len(e.Recipes) != 1 || e.Recipes[0].Picture == nil {
		t.Fatalf("%+v %v", e, err)
	}
	if n := (after.TotalAlloc - before.TotalAlloc) >> 20; n >= 20 {
		t.Errorf("%d MB for a recipe with 40 MB of pictures", n)
	}
}

func TestPaprikaLimits(t *testing.T) {
	defer func(file, files int64, recipe, text int) {
		maxPaprikaFile, maxPaprikaFiles, maxPaprikaRecipe, maxPaprikaText = file, files, recipe, text
	}(maxPaprikaFile, maxPaprikaFiles, maxPaprikaRecipe, maxPaprikaText)
	a, long := paprikaRecipe("a", ""), paprikaRecipe("long", `"notes":"`+strings.Repeat("x", 5000)+`"`)
	pictures := paprikaRecipe("pictures", `"photo_data":"`+strings.Repeat("QUJD", 5000)+`"`)
	set := func(file, files int64, recipe, text int) {
		maxPaprikaFile, maxPaprikaFiles, maxPaprikaRecipe, maxPaprikaText = file, files, recipe, text
	}
	empty := strings.Repeat(zipped(""), 3000) // takes much and gives nothing
	for name, c := range map[string]struct {
		file, files  int64
		recipe, text int
		bad          file
		all          bool // too much for the whole file, not only for this recipe
	}{
		"long text":            {1 << 20, 1 << 20, 4000, 1 << 20, long, false},
		"all texts":            {1 << 20, 1 << 20, 10_000, 5200, long, true},
		"pictures":             {10_000, 1 << 20, 10_000, 1 << 20, pictures, false},
		"all pictures":         {1 << 20, 10_000, 10_000, 1 << 20, pictures, true},
		"streams":              {10_000, 1 << 20, 10_000, 1 << 20, file{"b.paprikarecipe", empty + a.data}, false},
		"all streams":          {1 << 20, 10_000, 10_000, 1 << 20, file{"b.paprikarecipe", empty + a.data}, true},
		"text in many streams": {1 << 20, 1 << 20, 4000, 1 << 20, file{"b.paprikarecipe", strings.Repeat(zipped(" "), 5000) + a.data}, false},
	} {
		set(c.file, c.files, c.recipe, c.text)
		e, err := read(pack(t, a, c.bad, a))
		if c.all && !errors.Is(err, ErrTooMuch) || !c.all && (err != nil || len(e.Recipes) != 2 || len(e.Failed) != 1) {
			t.Errorf("%s: %+v %v", name, e, err)
		}
	}
	set(1<<20, 1<<20, 10_000, 1<<20)
	if e, err := read(pack(t, file{"a.paprikarecipe", strings.Repeat(zipped(""), 5) + a.data[:0] + zipped(paprikaJSON("a", "")[:20]) + zipped(paprikaJSON("a", "")[20:])})); err != nil || len(e.Recipes) != 1 {
		t.Errorf("a few streams: %+v %v", e, err)
	}
	set(1<<20, 60, 10_000, 1<<20) // two that don't fit count too
	other := zipped(`{"a":"` + strings.Repeat("b", 30) + `"}`)
	if _, err := read(pack(t, file{"a.paprikarecipe", other}, file{"b.paprikarecipe", other}, a)); !errors.Is(err, ErrTooMuch) {
		t.Errorf("files that don't fit: %v", err)
	}

	set(256<<20, 2<<30, 2<<20, 64<<20)
	for name, more := range map[string]string{
		"lines":     `"ingredients":"` + strings.Repeat(`a\n`, 200_000) + `"`,
		"sections":  `"ingredients":"` + strings.Repeat(`a:\n`, 200_000) + `"`,
		"steps":     `"directions":"` + strings.Repeat(`a\n`, 200_000) + `"`,
		"titles":    `"directions":"` + strings.Repeat(`a:\n`, 200_000) + `"`,
		"labels":    `"categories":[` + strings.Repeat(`"a",`, 200_000) + `"a"]`,
		"odd ones":  `"categories":[` + strings.Repeat(`true,`, 200_000) + `true]`,
		"long note": `"notes":"` + strings.Repeat("a", 500_001) + `"`,
	} {
		if e, err := read(pack(t, paprikaRecipe("b", more), a)); err != nil || len(e.Failed) != 1 || len(e.Recipes) != 1 || e.Recipes[0].Title != "a" {
			t.Errorf("many %s: %v", name, err)
		}
	}
}

func TestPaprikaDates(t *testing.T) {
	for value, want := range map[string]string{"2022-01-04 14:32:18": "2022-01-04T14:32:18Z", "2022-01-04T14:32:18Z": "2022-01-04T14:32:18Z", "4 January": "0001-01-01T00:00:00Z"} {
		if r, _ := onePaprika(t, `"created":"`+value+`"`); r.Created.Format(time.RFC3339) != want {
			t.Errorf("%s: %v", value, r.Created)
		}
	}
}

// FuzzPaprika: a recipe that comes out can be stored, a field that isn't needed never
// costs it, and taking out the pictures changes nothing else.
func FuzzPaprika(f *testing.F) {
	f.Add([]byte(paprikaJSON("a", `"photo_data":"QUJD","photos":[{"filename":"a","data":"QUJD"}],"photo_large":"a"`)))
	f.Add([]byte(paprikaJSON("a", `"ingredients":"Sauce:\n1. 2 eggs\n2. **a**","directions":"1. a:\n2) b\n[recipe:x]","servings":"Servings: 4","prep_time":"1 hr 5 mins","created":"2022-01-04 14:32:18"`)))
	for _, value := range []string{`"\/\u002f\\\""`, `[{"data":"QUJD"},{"photo_data":"\"","data":"\\"}]`, `{"photos":[[{"data":"x"}]]}`, `"1.\n:"`, `1e999`, `"\u0000"`} {
		f.Add([]byte(value))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if e, err := read(pack(t, file{"a.paprikarecipe", zipped(string(data))})); err == nil {
			for i := range e.Recipes {
				checkRecipe(t, &e.Recipes[i])
				_ = pictureOf(e.Recipes[i])
			}
		} else if !errors.Is(err, ErrUnknown) {
			t.Errorf("%v", err)
		}
		if whole, err := decode(data); err == nil {
			zero := int64(1 << 30)
			in, err := openPaprika(entry{"a", func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(zipped(string(data)))), nil }}, &zero, &zero)
			if err != nil {
				t.Fatal(err)
			}
			text, err := in.withoutPhotos()
			if err != nil {
				t.Fatal(err)
			}
			o, err := decode(text)
			if err != nil {
				t.Fatalf("%q became %q", data, text)
			}
			for _, o := range []object{o, whole} {
				if _, ok := o["photo_data"].(string); ok {
					o["photo_data"] = ""
				}
				photos, _ := o["photos"].([]any)
				for _, v := range photos {
					if p, ok := v.(object); ok {
						if _, ok := p["data"].(string); ok {
							p["data"] = ""
						}
					}
				}
			}
			if !reflect.DeepEqual(o, whole) {
				t.Errorf("%q became %q", data, text)
			}
		}
		if len(data) > 1000 || !json.Valid(data) || bytes.IndexByte(data, 0xff) >= 0 {
			return
		}
		var files []file
		for i, field := range lenientPaprika {
			more := fmt.Sprintf(field.field, `"HERE"`)
			files = append(files, file{fmt.Sprint(i, ".paprikarecipe"), zipped(strings.Replace(paprikaJSON("Soup", more), `"HERE"`, string(bytes.ToValidUTF8(data, nil)), 1))})
		}
		e, err := read(pack(t, files...))
		if err != nil || len(e.Recipes) != len(files) {
			t.Fatalf("%s: %+v %v", data, e, err)
		}
		for i := range e.Recipes {
			checkRecipe(t, &e.Recipes[i])
			if r := &e.Recipes[i]; r.Title != "Soup" || written(r.Sections) != ": 2 eggs" || len(r.Steps) != 1 {
				t.Errorf("%s in %s: %+v", data, lenientPaprika[i].field, r)
			}
		}
	})
}

// TestTries: only the first files say whose export it is, and the names say how many
// recipes there are.
func TestTries(t *testing.T) {
	good := map[string]string{".paprikarecipe": paprikaRecipe("a", "").data, ".zip": string(tandoorZIP(t, tandoorJSON("a", "")))}
	other := map[string]string{".paprikarecipe": zipped(`{"name":"a"}`), ".zip": string(pack(t, file{"notes.txt", "x"}))}
	readers := map[string]func(context.Context, []entry) (*Export, error){".paprikarecipe": readPaprika, ".zip": readTandoor}
	for ending, read := range readers {
		for name, c := range map[string]struct {
			before, bad, after string
			nBefore, nAfter    int
			opened             int
			failed             int
			err                error
		}{
			"damaged first":       {before: "damaged", nBefore: 1, opened: 2, failed: 1},
			"19 damaged first":    {before: "damaged", nBefore: 19, opened: 20, failed: 19},
			"20 damaged first":    {before: "damaged", nBefore: 20, opened: 20, err: errForeign},
			"50 others":           {before: other[ending], nBefore: 50, opened: 20, err: errForeign},
			"too many after one":  {after: other[ending], nAfter: 2000, opened: 1, err: ErrTooMuch},
			"too many, one is 5.": {before: "damaged", nBefore: 4, after: "damaged", nAfter: 1996, opened: 5, err: ErrTooMuch},
		} {
			opened := 0
			var files []entry
			add := func(data string, n int) {
				for range n {
					files = append(files, entry{fmt.Sprint(len(files), ending), func() (io.ReadCloser, error) {
						opened++
						return io.NopCloser(strings.NewReader(data)), nil
					}})
				}
			}
			add(c.before, c.nBefore)
			add(good[ending], 1)
			add(c.after, c.nAfter)
			e, err := read(context.Background(), files)
			if !errors.Is(err, c.err) || opened != c.opened || err == nil && (len(e.Failed) != c.failed || len(e.Recipes) != 1) {
				t.Errorf("%s %s: opened %d, %+v %v", ending, name, opened, e, err)
			}
			// Nobody waits for files that only are tried.
			ctx, stop := context.WithCancel(context.Background())
			opened = 0
			inner := files[0].open
			files[0].open = func() (io.ReadCloser, error) { stop(); return inner() }
			if _, err := read(ctx, files); err != nil && !errors.Is(err, context.Canceled) && c.after == "" || opened > 1 {
				t.Errorf("%s %s stopped: opened %d, %v", ending, name, opened, err)
			}
			stop()
		}
	}
}
