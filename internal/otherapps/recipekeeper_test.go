package otherapps

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"
	"testing"
)

const keeperHead = `<!DOCTYPE html><html><head><style type="text/css">.recipe-details h2 {color: #d24400}</style></head><body>`

// keeperRecipe is a recipe as the app writes it. Each change is a pair of a piece of
// it and what is there instead.
func keeperRecipe(name string, changes ...string) string {
	r := `
    <div class="recipe-details">
        <meta content="SECRET" itemprop="recipeId">
        <meta content="SECRET" itemprop="recipeShareId">
        <meta content="True" itemprop="recipeIsFavourite">
        <meta content="0" itemprop="recipeRating">
        <table><tr><td></td><td style="vertical-align:top">
                    <h2 itemprop="name">` + name + `</h2>
                    <div>
                        Courses: <span itemprop="recipeCourse"></span>
                    </div>
                    <div>
                        Source: <span itemprop="recipeSource"></span>
                    </div>
                    <div>
                        Serving size: <span itemprop="recipeYield"></span>
                    </div>
                    <div>
                        Preparation time: <span>SECRET</span>
                        <meta content="PT0S" itemprop="prepTime">
                    </div>
                </td></tr><tr><td>
                    <h3>Ingredients</h3>
                    <div class="recipe-ingredients" itemprop="recipeIngredients">
                        <p>2 eggs</p>
</div>
                </td><td>
                    <h3>Directions</h3>
                    <div itemprop="recipeDirections">
                        <p>1. Cook.</p>
</div>
                </td></tr></table>
        <h3>Notes</h3>
        <div class="recipe-notes" itemprop="recipeNotes">
</div>
        <hr />
    </div>
`
	for i := 0; i < len(changes); i += 2 {
		if !strings.Contains(r, changes[i]) {
			panic(changes[i])
		}
		r = strings.Replace(r, changes[i], changes[i+1], 1)
	}
	return r
}

func keeperPage(recipes ...string) file {
	return file{"recipes.html", keeperHead + strings.Join(recipes, "") + "\n</body>\n</html>\n"}
}

func oneKeeper(t *testing.T, changes ...string) (Recipe, map[string]int) {
	t.Helper()
	e, err := read(pack(t, keeperPage(keeperRecipe("Soup", changes...)), file{"images/a_0.jpg", "right"}, file{"images/a_1.jpg", "wrong"}))
	if err != nil || e.App != "recipekeeper" || len(e.Recipes) != 1 {
		t.Fatalf("%q: %+v %v", changes, e, err)
	}
	return e.Recipes[0], e.Lost
}

const (
	keeperCourse = `<span itemprop="recipeCourse"></span>`
	keeperSource = `<span itemprop="recipeSource"></span>`
	keeperYield  = `<span itemprop="recipeYield"></span>`
	keeperPrep   = `<meta content="PT0S" itemprop="prepTime">`
	keeperEnd    = `<hr />`
	keeperLines  = `<p>2 eggs</p>`
	keeperSteps  = `<p>1. Cook.</p>`
	keeperNotes  = `itemprop="recipeNotes">`
)

func TestRecipeKeeper(t *testing.T) {
	r, lost := oneKeeper(t, ">Soup<", "> Tom &amp; Jerry&#39;s\n <i>Soup</i> <", `content="0"`, `content="4"`,
		keeperCourse, `<span itemprop="recipeCourse">Lunch</span><span>, Main Dish</span><meta content="Main Dish" itemprop="recipeCourse">`,
		"<div>\n                        Source:", `<div>Kategorien: <span>Fish, Lunch</span><meta content="Fish" itemprop="recipeCategory"><meta content="Lunch" itemprop="recipeCategory"><meta content="Best" itemprop="recipeCollection"></div><div>Source:`,
		keeperSource, `<span itemprop="recipeSource"><a href="https://e.com/a?b=1&amp;c=2">https://e.com/a?b=1&amp;c=2</a></span>`,
		keeperYield, `<span itemprop="recipeYield">4 servings</span>`, keeperPrep, `<meta content="PT1H5M" itemprop="prepTime"><meta content="PT10M" itemprop="cookTime">`,
		keeperLines, `<p><b>Sauce</b></p><p>&#189; cup <b>milk</b></p><p></p><p>salt</p>`, keeperSteps, "<p>1. Mix\n  all.</p><p></p><p>2. Cook.</p>", keeperNotes, keeperNotes+"<p>Use milk.</p>\n<p>Freeze &lt;b&gt;.</p>",
		keeperEnd, `<div>Kalorien: 330.6 <meta content="330.6" itemprop="recipeNutCalories"></div><meta content="1 bowl" itemprop="recipeNutServingSize"><meta content="21.5" itemprop="recipeNutTotalFat">
			<meta content="0" itemprop="recipeNutProtein"><meta content="106.5" itemprop="recipeNutCholesterol"><meta content="5 mg" itemprop="recipeNutSodium"><img src="images/a_0.jpg" itemprop=photo0 /><img src="images/a_1.jpg" itemprop=photo1 /><hr />`)
	r.Picture = nil
	want := `{File:recipes.html, recipe 1: Tom & Jerry's Soup Title:Tom & Jerry's Soup Description: Source:https://e.com/a?b=1&c=2 Created:0001-01-01 00:00:00 +0000 UTC Servings:4 Prep:65 Cook:10 Stars:4 Labels:[Lunch Main Dish Fish Best] Sections:[{Name:Sauce Lines:[{Text:½ cup milk AsWritten:false} {Text:salt AsWritten:false}] Step:0}] Steps:[{Title: Text:Mix all.} {Title: Text:Cook.}] Notes:Use milk.
Freeze <b>. Calories:330.6 kcal Facts:[{Kind:yield Text:4 servings} {Kind:nutrition Text:serving size 1 bowl, protein 0 g, fat 21.5 g, cholesterol 106.5 mg, sodium 5 mg}] Picture:<nil> Language: FromDogear:false}`
	if got := fmt.Sprintf("%+v", r); got != want || len(lost) != 0 {
		t.Errorf("got\n%s\nwant\n%s\nlost %v", got, want, lost)
	}

	source := func(s string) []string {
		return []string{keeperSource, `<span itemprop="recipeSource">` + s + `</span>`}
	}
	prep := func(s string) []string { return []string{keeperPrep, `<meta content="` + s + `" itemprop="prepTime">`} }
	yield := func(s string) []string {
		return []string{keeperYield, `<span itemprop="recipeYield">` + s + `</span>`}
	}
	for _, c := range []struct {
		changes []string
		want    string // servings, preparation, source, facts
	}{
		{nil, "0 0  []"},
		{source("Recipe box"), "0 0 Recipe box []"},
		{source(`see https://e.com/a`), "0 0 see https://e.com/a []"},
		{source(`<a href="https://e.com/a">Anna's blog</a>`), "0 0 https://e.com/a [{source Anna's blog}]"},
		{source(`<a href="javascript:alert(1)">Book</a>`), "0 0 Book []"},
		{source(`<a href="HTTP://e.com/a"></a>`), "0 0 HTTP://e.com/a []"},
		{prep("PT45M"), "0 45  []"},
		{prep("P1D"), "0 1440  []"},
		{prep("P312DT23H20M"), "0 0  [{prep_time P312DT23H20M}]"},
		{prep("soon"), "0 0  [{prep_time soon}]"},
		{yield("4"), "4 0  []"},
		{yield("1 serving(s)"), "1 0  [{yield 1 serving(s)}]"},
		{yield("4-6"), "0 0  [{yield 4-6}]"},
		{yield("12 muffins"), "0 0  [{yield 12 muffins}]"},
		{[]string{`content="0" itemprop="recipeRating"`, `content="many" itemprop="recipeRating"`}, "0 0  [{rating many}]"},
	} {
		r, _ := oneKeeper(t, c.changes...)
		if got := fmt.Sprint(r.Servings, r.Prep, " ", r.Source, " ", r.Facts); got != c.want {
			t.Errorf("%q:\n got %q\nwant %q", c.changes, got, c.want)
		}
	}
	if _, lost := oneKeeper(t, keeperEnd, `<meta content="x" itemprop="recipeNew"><meta content="" itemprop="recipeOther"><meta content="0" itemprop="recipeMore">`); !maps.Equal(lost, map[string]int{"unknown": 1}) {
		t.Errorf("fields of another version: %v", lost)
	}
}

func TestRecipeKeeperTexts(t *testing.T) {
	for in, want := range map[string]string{
		`<p>2 eggs</p><p>salt</p>`:                                                                   ": 2 eggs | salt",
		`2 eggs<br>salt<br/>pepper`:                                                                  ": 2 eggs | salt | pepper",
		`<ul><li>2 eggs<li>salt</ul>`:                                                                ": 2 eggs | salt",
		`<div>2 eggs</div><div>salt</div>pepper`:                                                     ": 2 eggs | salt | pepper",
		"<p>2\n   eggs,&nbsp;beaten\u2028well</p>":                                                   ": 2 eggs, beaten well",
		`<p>2 <i>eg</i>gs <a href="x">here</a></p>`:                                                  ": 2 eggs here",
		`<p>&lt;b&gt;Sauce&lt;/b&gt;</p>`:                                                            ": <b>Sauce</b>",
		`<p><b>Sauce</b></p><p><strong> <i>Top</i> </strong></p><p>a`:                                "Sauce: ; Top: a",
		`<p><b>Sauce</b> (hot)</p><p><b>2 eggs</b></p>`:                                              ": Sauce (hot) | 2 eggs",
		`<p><b>Sauce</p><p>milk</p></b><p>salt</p>`:                                                  "Sauce: milk | salt",
		`<table><tr><td>3 eggs</td><td>salt</td></tr><tr><th>milk</th></tr></table><h4>oil</h4>rice`: ": 3 eggs | salt | milk | oil | rice",
		`<p><b>Sauce</b>:</p><p>milk</p>`:                                                            "Sauce: milk",
		`<script>alert("2 eggs")</script><style>p {}</style><p>salt</p>`:                             ": salt",
		`<!-- 2 eggs --><textarea><p>salt</p>`:                                                       ": salt",
		``:                                                                                           "",
	} {
		r, _ := oneKeeper(t, keeperLines, in)
		if got := written(r.Sections); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
	r, _ := oneKeeper(t, keeperSteps, "<p>1. Mix.\u2028Wait.</p><p><b>Bake it</b></p><p>1. Bake.</p>")
	if got := fmt.Sprintf("%q", r.Steps); got != `[{"" "Mix.\nWait."} {"Bake it" "Bake."}]` {
		t.Errorf("steps: %s", got)
	}

	r, _ = oneKeeper(t, keeperSteps, "<p>1. Mix.</p><p><b> Stir until it is golden. </b></p><p>3. Bake.</p>")
	if got := fmt.Sprintf("%q", r.Steps); got != `[{"" "Mix."} {"" "Stir until it is golden."} {"" "Bake."}]` {
		t.Errorf("a bold sentence: %s", got)
	}

	// The same page, written in other ways.
	page := keeperRecipe("Soup", keeperEnd, `<img class="other recipe-photo" src="images/a_0.jpg"/>`)
	for _, change := range [][2]string{
		{`<h2 itemprop="name">`, `<h2 id=x itemprop='name' class="y">`}, {`<h2 itemprop="name">`, `<h2 itemprop=name>`}, {`<h2 itemprop="name">`, `<H2 ITEMPROP = "name">`},
		{`<div class="recipe-details">`, `<div id="x" class='a recipe-details b'>`}, {"<h3>Ingredients</h3>", "<h3>Zutaten: 5 g</h3>"}, {"</h2>", ""}, {"</div>", ""},
	} {
		text := strings.ReplaceAll(page, change[0], change[1])
		if text == page {
			t.Fatal(change)
		}
		e, err := read(pack(t, keeperPage(text), file{"images/a_0.jpg", "right"}))
		if err != nil || len(e.Recipes) != 1 || !strings.HasPrefix(e.Recipes[0].Title, "Soup") || written(e.Recipes[0].Sections) != ": 2 eggs" && change[0] != "</div>" || pictureOf(e.Recipes[0]) != "right" {
			t.Errorf("%q: %+v %v", change, e, err)
		}
	}
}

func TestRecipeKeeperPictures(t *testing.T) {
	img := func(src string) string { return `<img src="` + src + `" class="recipe-photos" itemprop=photo0 />` }
	for more, want := range map[string]string{
		img("images/a_0.jpg"):                                                      "right",
		`<img src="images/a_0.jpg" class="recipe-photo"/>`:                         "right",
		`<img src="images/a_1.jpg" class="recipe-photo"/>` + img("images/a_0.jpg"): "right",
		"":                               "none",
		img(""):                          "none",
		img("images/b_0.jpg"):            "missing",
		img("../images/a_0.jpg"):         "missing",
		img("/images/a_0.jpg"):           "missing",
		img("images/../images/a_0.jpg"):  "missing",
		img("images%2Fa_0.jpg"):          "missing",
		img("http://e.com/a.jpg"):        "missing",
		img("file:///etc/passwd"):        "missing",
		img("data:image/png;base64,QUJ"): "missing",
	} {
		r, lost := oneKeeper(t, keeperEnd, more)
		if got := pictureOf(r); got != strings.Replace(want, "missing", "none", 1) || (lost["photo0"] == 1) != (want == "missing") {
			t.Errorf("%s: %q, lost %v", more, got, lost)
		}
	}
	page := keeperPage(keeperRecipe("Soup", keeperEnd, img("images/a_0.jpg")))
	e, err := read(pack(t, file{"images/a_0.jpg", "wrong"}, file{"export/recipes.html", page.data}, file{"__MACOSX/export/._recipes.html", "x"}, file{`export\images\a_0.jpg`, "right"}))
	if err != nil || len(e.Recipes) != 1 || pictureOf(e.Recipes[0]) != "right" {
		t.Errorf("one more folder: %+v %v", e, err)
	}
}

func TestRecipeKeeperDamaged(t *testing.T) {
	a, b := keeperRecipe("a"), keeperRecipe("b")
	for name, bad := range map[string]string{
		"no name":        keeperRecipe("SECRET", `itemprop="name"`, ""),
		"empty name":     keeperRecipe(" <b></b> "),
		"no ingredients": keeperRecipe("bad", ` itemprop="recipeIngredients"`, ""),
		"no directions":  keeperRecipe("bad", ` itemprop="recipeDirections"`, ""),
	} {
		e, err := read(pack(t, keeperPage(a, bad, b)))
		if err != nil || len(e.Recipes) != 2 || len(e.Failed) != 1 || !strings.HasPrefix(e.Failed[0].File, "recipes.html, recipe 2: ") || strings.Contains(e.Failed[0].Err.Error(), "SECRET") || e.Recipes[1].File != "recipes.html, recipe 3: b" {
			t.Errorf("%s: %+v %v", name, e, err)
		}
	}
	for name, open := range map[string]string{
		"div": "<div><div><div>", "bold": "<p><b>", "textarea": "<textarea>", "style": "<style>", "script": "<script>", "title": "<title>", "plaintext": "<plaintext>", "field": `<span itemprop="recipeNotes">`, "end tags": strings.Repeat("</div>", 9),
	} {
		e, err := read(pack(t, keeperPage(keeperRecipe("a", keeperSteps, open), b)))
		if err != nil || len(e.Recipes) != 2 || e.Recipes[1].Title != "b" || written(e.Recipes[1].Sections) != ": 2 eggs" || fmt.Sprint(e.Recipes[1].Steps) != "[{ Cook.}]" {
			t.Errorf("open %s: %+v %v", name, e, err)
		}
	}
	// The name of the class is no recipe in other places.
	e, err := read(pack(t, keeperPage(`recipe-details <!-- <div class="recipe-details"> --><div class="recipe-details-x"></div><span class="recipe-details"></span>`,
		keeperRecipe("a", keeperSteps, `<p>&lt;div class="recipe-details"&gt;</p>`))))
	if err != nil || len(e.Recipes) != 1 || len(e.Failed) != 0 {
		t.Errorf("the class as a text: %+v %v", e, err)
	}
	// Two recipes that call themselves the same are two.
	if e, err := read(pack(t, keeperPage(a, a))); err != nil || len(e.Recipes) != 2 {
		t.Errorf("twice: %+v %v", e, err)
	}
}

func TestRecipeKeeperLimits(t *testing.T) {
	defer func(page int64, recipe, token int) {
		maxKeeperPage, maxKeeperRecipe, maxKeeperToken = page, recipe, token
	}(maxKeeperPage, maxKeeperRecipe, maxKeeperToken)
	a, b := keeperRecipe("a"), keeperRecipe("b")
	long := keeperRecipe("long", keeperLines, strings.Repeat("<p>salt</p>", 1000))
	text := keeperRecipe("text", keeperLines, strings.Repeat("salt ", 2000))
	tag := keeperRecipe("tag", keeperLines, `<p class="`+strings.Repeat("salt ", 2000)+`">`)
	export := file{"1.zip", string(tandoorZIP(t, tandoorJSON("Tandoor", "")))}
	filler := strings.Repeat("<p>x</p>", 5000)

	maxKeeperPage, maxKeeperRecipe, maxKeeperToken = 1<<20, 10_000, 1<<20
	if e, err := read(pack(t, keeperPage(a, long, b))); err != nil || len(e.Recipes) != 2 || len(e.Failed) != 1 || e.Failed[0].File != "recipes.html, recipe 2: long" || e.Recipes[1].Title != "b" {
		t.Errorf("a large recipe: %+v %v", e, err)
	}
	for name, c := range map[string]struct {
		page  int64
		token int
		file  file
		known bool
	}{
		"a large page":             {20_000, 1 << 20, keeperPage(a, filler), true},
		"a long text":              {1 << 20, 5000, keeperPage(a, text), true},
		"a long tag":               {1 << 20, 5000, keeperPage(a, tag), true},
		"a large page of others":   {20_000, 1 << 20, keeperPage(filler, a), false},
		"a long tag of others":     {1 << 20, 5000, keeperPage(`<p class="`+strings.Repeat("a", 10_000)+`">`, a), false},
		"a long comment of others": {1 << 20, 5000, keeperPage(`<!--`+strings.Repeat("a", 10_000)+`-->`, a), false},
	} {
		maxKeeperPage, maxKeeperRecipe, maxKeeperToken = c.page, 1<<20, c.token
		_, err := read(pack(t, c.file))
		e, errBoth := read(pack(t, c.file, export))
		if c.known && (!errors.Is(err, ErrTooMuch) || !errors.Is(errBoth, ErrTooMuch)) || !c.known && (!errors.Is(err, ErrUnknown) || errBoth != nil || e.App != "tandoor") {
			t.Errorf("%s: %v, next to an export of Tandoor %v", name, err, errBoth)
		}
	}

	maxKeeperPage, maxKeeperRecipe, maxKeeperToken = 64<<20, 2<<20, 1<<20
	for name, recipe := range map[string]string{
		"lines": keeperRecipe("x", keeperLines, strings.Repeat("<p>a", 200_000)),
		"steps": keeperRecipe("x", keeperSteps, strings.Repeat("a<br>", 200_000)),
		"labels": keeperRecipe("x", keeperEnd, func() string {
			var s strings.Builder
			for i := range 30_000 {
				fmt.Fprintf(&s, "<meta itemprop=recipeCourse content=%d>", i)
			}
			return s.String()
		}()),
		"notes": keeperRecipe("x", keeperNotes, keeperNotes+strings.Repeat("<p>aaaaa", 100_000)),
	} {
		if e, err := read(pack(t, keeperPage(recipe, b))); err != nil || len(e.Recipes) != 1 || len(e.Failed) != 1 || e.Recipes[0].Title != "b" {
			t.Errorf("many %s: %v", name, err)
		}
	}
	if _, err := read(pack(t, keeperPage(strings.Repeat(`<div class="recipe-details"><p itemprop="recipeIngredients">`, maxRecipes+1)))); !errors.Is(err, ErrTooMuch) {
		t.Errorf("many recipes: %v", err)
	}
	if _, err := read(pack(t, keeperPage(strings.Repeat(`<div class="recipe-details">`, maxRecipes+1)), export)); err != nil {
		t.Errorf("many that are none: %v", err)
	}

	ctx, stop := context.WithCancel(context.Background())
	stop()
	data := pack(t, keeperPage(a, b))
	if _, err := Read(ctx, strings.NewReader(string(data)), int64(len(data))); !errors.Is(err, context.Canceled) {
		t.Errorf("stopped: %v", err)
	}
	if _, err := read(damage(t, keeperPage(a, strings.Repeat(b, 50)))); !errors.Is(err, ErrUnknown) {
		t.Errorf("a damaged page: %v", err)
	}
}

// FuzzRecipeKeeper: whatever the page holds, a recipe that comes out can be stored,
// and one below it isn't changed.
func FuzzRecipeKeeper(f *testing.F) {
	f.Add(keeperRecipe("a", keeperSource, `<span itemprop="recipeSource"><a href="https://e.com">x</a></span>`, keeperPrep, `<meta content="P1DT5M" itemprop=prepTime>`))
	for _, text := range []string{`<p><b>Sauce</b>:</p><p>1. a<br>2) b</p>`, `</div></div>`, `<textarea><style>`, `<div itemprop=recipeIngredients><meta itemprop=name content=x>`, "&#0;&nbsp;\u2028", `<img itemprop=photo0 src=recipes.html>`} {
		f.Add(text)
	}
	f.Fuzz(func(t *testing.T, text string) {
		e, err := read(pack(t, file{"recipes.html", text}))
		if err != nil && !errors.Is(err, ErrUnknown) && !errors.Is(err, ErrTooMuch) {
			t.Errorf("%v", err)
		}
		e2, err := read(pack(t, keeperPage(keeperRecipe("a", keeperNotes, keeperNotes+text), keeperRecipe("b"))))
		if err != nil {
			t.Fatalf("%q: %v", text, err)
		}
		if e != nil {
			e2.Recipes = append(e.Recipes, e2.Recipes...)
		}
		for i := range e2.Recipes {
			checkRecipe(t, &e2.Recipes[i])
		}
		// A comment or a tag that never ends takes the rest of the page.
		if last := &e2.Recipes[len(e2.Recipes)-1]; !strings.ContainsAny(text, "<&") && (last.Title != "b" || written(last.Sections) != ": 2 eggs" || len(last.Steps) != 1) {
			t.Errorf("%q changed the next recipe: %+v", text, last)
		}
	})
}
