package otherapps

import (
	"bytes"
	"encoding/binary"
	"errors"
	"strings"
	"testing"
)

// damage packs a file and changes its content, so that it can't be unpacked whole.
func damage(t *testing.T, f file) []byte {
	t.Helper()
	data := pack(t, f)
	at := 30 + len(f.name) // behind the first header
	size := bytes.LastIndex(data, []byte("PK\x01\x02")) - at
	for i := at + size/2; i < at+size/2+20; i++ {
		data[i] ^= 0xff
	}
	return data
}

func TestRecogniseApps(t *testing.T) {
	soup := paprikaRecipe("Soup", "")
	page := keeperPage(keeperRecipe("Soup"))
	inner := file{"1.zip", string(tandoorZIP(t, tandoorJSON("Soup", "")))}
	schema := `{"@type":"Recipe","name":"Soup","recipeIngredient":["2 eggs"],"recipeInstructions":["Cook."]}`
	for name, c := range map[string]struct {
		data []byte
		app  string // or the error
		n    int
		err  error
	}{
		"Paprika":              {pack(t, soup, paprikaRecipe("Cake", "")), "paprika", 2, nil},
		"in folders":           {pack(t, file{"My/x/1/2 loaf.PaprikaRecipe", soup.data}, file{"__MACOSX/My/._a.paprikarecipe", "x"}, file{"My/.DS_Store", "x"}), "paprika", 1, nil},
		"backslashes":          {pack(t, file{`My\a.paprikarecipe`, soup.data}), "paprika", 1, nil},
		"the same name":        {pack(t, soup, paprikaRecipe("Soup", ""), soup), "paprika", 3, nil},
		"a single recipe":      {[]byte(soup.data), "paprika", 1, nil},
		"next to other files":  {pack(t, file{"notes.txt", "x"}, file{"x.json", "{}"}, soup), "paprika", 1, nil},
		"Recipe Keeper":        {pack(t, page), "recipekeeper", 1, nil},
		"the page at the top":  {pack(t, file{"x/recipes.html", "none"}, page), "recipekeeper", 1, nil},
		"a page in a folder":   {pack(t, file{"x/recipes.html", page.data}, file{"__MACOSX/x/._recipes.html", "x"}, file{"x/.DS_Store", "x"}), "recipekeeper", 1, nil},
		"a page with slashes":  {pack(t, file{`x\recipes.html`, page.data}), "recipekeeper", 1, nil},
		"Tandoor":              {pack(t, inner, file{"2.zip", inner.data}), "tandoor", 2, nil},
		"ZIPs in a folder":     {pack(t, file{"x/1.ZIP", inner.data}, file{"__MACOSX/x/._1.zip", "x"}), "tandoor", 1, nil},
		"ZIPs with slashes":    {pack(t, file{`x\1.zip`, inner.data}), "tandoor", 1, nil},
		"one ZIP by itself":    {[]byte(inner.data), "tandoor", 1, nil},
		"Mealie with others":   {pack(t, soup, page, inner, recipe("a", ""), file{"recipes/a/assets/x.paprikarecipe", soup.data}, file{"recipes/a/assets/1.zip", inner.data}), "mealie", 1, nil},
		"Dogear with others":   {pack(t, soup, page, inner, file{"dogear.json", "{}"}), "", 0, ErrDogear},
		"backup with others":   {pack(t, soup, page, inner, file{"database.json", "{}"}, file{"data/x", "x"}), "", 0, ErrMealieBackup},
		"damaged Mealie first": {pack(t, file{"recipes/a/a.json", "{"}, soup), "paprika", 1, nil},

		"other gzip":             {[]byte(zipped("hello")), "", 0, ErrUnknown},
		"other JSON in gzip":     {[]byte(zipped(`{"name":"Soup"}`)), "", 0, ErrUnknown},
		"cut off gzip":           {[]byte(soup.data[:len(soup.data)-12]), "", 0, ErrUnknown},
		"two bytes":              {[]byte("\x1f\x8b"), "", 0, ErrUnknown},
		"no gzip":                {pack(t, file{"a.paprikarecipe", paprikaJSON("SECRET", "")}), "", 0, ErrUnknown},
		"no recipe can be read":  {pack(t, paprikaRecipe("Soup", `"directions":["SECRET"]`)), "", 0, ErrUnknown},
		"cut off Paprika":        {pack(t, soup)[:200], "", 0, ErrUnknown},
		"a page without any":     {pack(t, file{"recipes.html", "<html><p>SECRET"}), "", 0, ErrUnknown},
		"not a real recipe":      {pack(t, file{"recipes.html", `<div class="recipe-details"><h2 itemprop="name">Soup</h2>SECRET</div>`}), "", 0, ErrUnknown},
		"a page deep down":       {pack(t, file{"a/b/recipes.html", page.data}), "", 0, ErrUnknown},
		"a loose page":           {[]byte(page.data), "", 0, ErrUnknown},
		"all pages damaged":      {pack(t, keeperPage(keeperRecipe("Soup", ` itemprop="recipeDirections"`, " SECRET"))), "", 0, ErrUnknown},
		"other ZIPs":             {pack(t, file{"a.zip", string(pack(t, file{"SECRET", "x"}))}), "", 0, ErrUnknown},
		"ZIPs of ZIPs":           {pack(t, file{"a.zip", string(pack(t, inner))}), "", 0, ErrUnknown},
		"ZIPs deep down":         {pack(t, file{"a/b/1.zip", inner.data}), "", 0, ErrUnknown},
		"schema.org":             {pack(t, file{"recipe.json", schema}), "nextcloud", 1, nil},
		"schema.org in folders":  {pack(t, file{"Soup/recipe.json", schema}, file{"Soup/full.jpg", "x"}), "nextcloud", 1, nil},
		"schema.org in ZIPs":     {pack(t, file{"1.zip", string(tandoorZIP(t, schema))}), "", 0, ErrUnknown},
		"no Tandoor can be read": {pack(t, file{"1.zip", string(tandoorZIP(t, tandoorJSON("SECRET", `"steps":["SECRET"]`)))}), "", 0, ErrUnknown},
		"cut off ZIPs":           {pack(t, file{"1.zip", inner.data[:len(inner.data)-30]}), "", 0, ErrUnknown},
	} {
		e, err := read(c.data)
		app, n := "", 0
		if e != nil {
			app, n = e.App, len(e.Recipes)
		}
		if !errors.Is(err, c.err) || app != c.app || n != c.n || err != nil && strings.Contains(err.Error(), "SECRET") {
			t.Errorf("%s: %s %d %v", name, app, n, err)
		}
		if err == nil && Names[app] == "" {
			t.Errorf("%s has no name", app)
		}
	}
	// The log says why, from the first app whose names did fit.
	_, err := read(pack(t, file{"a.paprikarecipe", "x"}, file{"1.zip", "x"}))
	if err == nil || !strings.Contains(err.Error(), `"a.paprikarecipe": not gzip`) {
		t.Errorf("the reason: %v", err)
	}
	// An inner ZIP without a recipe is none, and one that can't be opened is.
	e, err := read(pack(t, file{"a.zip", string(pack(t, file{"x", "x"}))}, inner, file{"b.zip", "x"}))
	if err != nil || len(e.Recipes) != 1 || len(e.Failed) != 1 || e.Failed[0].File != "b.zip" {
		t.Errorf("odd ZIPs: %+v %v", e, err)
	}
	// The sizes that a ZIP names are not to be trusted.
	for _, f := range []file{soup, page, inner} {
		data := pack(t, f)
		binary.LittleEndian.PutUint32(data[bytes.LastIndex(data, []byte("PK\x01\x02"))+24:], 10)
		if e, err := read(data); err == nil && len(e.Recipes)+len(e.Failed) != 1 || err != nil && !errors.Is(err, ErrUnknown) {
			t.Errorf("%s with a wrong size: %+v %v", f.name, e, err)
		}
	}
}
