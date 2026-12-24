package server

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"log/slog"
	"maps"
	"math/rand/v2"
	"mime"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/TZdybel/dogear/internal/i18n"
	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/lang"
	"github.com/TZdybel/dogear/internal/nutrition"
	"github.com/TZdybel/dogear/internal/otherapps"
	"github.com/TZdybel/dogear/internal/settings"
	"github.com/TZdybel/dogear/internal/store"
)

// typedLines are lines as someone typed them in this language.
func typedLines(code string, lines ...string) (out []store.Ingredient) {
	l := ingredient.New(lang.Get(code), nutrition.TypedCup)
	for _, line := range lines {
		out = append(out, store.Ingredient{Parts: l.Parse(line)})
	}
	return out
}

// asTyped is a line that is stored without an amount.
func asTyped(lines ...string) (out []store.Ingredient) {
	for _, line := range lines {
		out = append(out, store.Ingredient{Parts: ingredient.Parts{Name: line, Original: line}})
	}
	return out
}

// add stores recipes, each a second after the one before.
func add(t *testing.T, st *store.Store, recipes ...*store.Recipe) (ids []int64) {
	t.Helper()
	for i, r := range recipes {
		r.Language = cmp.Or(r.Language, "pl")
		id, err := st.CreateRecipe(context.Background(), r, now.Add(time.Duration(i)*time.Second-time.Hour+123*time.Millisecond))
		if err != nil {
			t.Fatal(err)
		}
		if r.Notes != "" {
			if err := st.SetNotes(context.Background(), id, r.Notes); err != nil {
				t.Fatal(err)
			}
		}
		ids = append(ids, id)
	}
	return ids
}

// exported downloads a file for other apps.
func exported(t *testing.T, h http.Handler, path string) string {
	t.Helper()
	rec := do(h, "GET", path, nil, nil)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/zip" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%s: %d %v", path, rec.Code, rec.Header())
	}
	return rec.Body.String()
}

// only is the single recipe in a file, as JSON without the spaces.
func only(t *testing.T, data string) string {
	t.Helper()
	files := unpack(t, data)
	for name, text := range files {
		if strings.HasSuffix(name, "/recipe.json") {
			var b bytes.Buffer
			if err := json.Compact(&b, []byte(text)); err != nil {
				t.Fatal(err)
			}
			return b.String()
		}
	}
	t.Fatalf("no recipe in %v", slices.Collect(maps.Keys(files)))
	return ""
}

func uploadPhoto(t *testing.T, h http.Handler) string {
	t.Helper()
	var cover struct{ Name string }
	rec := send(t, h, "/pictures", "picture", photo(t), nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &cover); err != nil || cover.Name == "" {
		t.Fatalf("picture: %d %s", rec.Code, rec.Body)
	}
	return cover.Name
}

func TestExportForOtherApps(t *testing.T) {
	t.Setenv("DOGEAR_GEMINI_API_KEY", "AIza-very-secret")
	st, h := inLanguage(t, "pl")
	full := &store.Recipe{
		Title: "Sernik & <b>", Categories: []string{"dessert", "baking", "dinner"}, Servings: ptr(12), PrepMinutes: ptr(30), CookMinutes: ptr(90), SourceURL: "https://e.com/s?a=1&b=2", Author: "SECRET", Original: "SECRET",
		Calories: "ok. 350 kcal", Notes: "Mniej cukru.\nZimne.", Cover: uploadPhoto(t, h), Rating: ptr(9),
		Sections: []store.Section{{Name: "Ciasto", Ingredients: typedLines("pl", "2 szklanki mąki", "sól do smaku")}, {Name: "Masa", Ingredients: append(typedLines("pl", "1 kg sera"), asTyped("7 Up", "7 Up")...)}},
		Steps:    []store.Step{{Text: "Zagnieć.\nOdłóż.", Guessed: true}, {Text: "Piecz w 170°C."}},
	}
	ids := add(t, st, full, &store.Recipe{Title: "Sam tytuł"}, &store.Recipe{Title: "W koszu"})
	if err := st.TrashRecipe(context.Background(), ids[2], now); err != nil {
		t.Fatal(err)
	}
	finished(t, st, store.NewImport{SourceURL: "https://e.com/szkic"}, "SECRET", store.Result{Status: store.Ready, Draft: cake()})

	want := `{"@context":"https://schema.org","@type":"Recipe","name":"Sernik & <b>","description":"Mniej cukru.\nZimne.","comment":[{"@type":"Comment","name":"Author Notes","text":"Mniej cukru.\nZimne."}],"inLanguage":"pl","recipeYield":12,` +
		`"prepTime":"PT30M","cookTime":"PT1H30M","url":"https://e.com/s?a=1&b=2","recipeCategory":"Obiad","keywords":"Deser,Wypieki",` +
		`"recipeIngredient":["## Ciasto","2 szklanki mąki","sól do smaku","## Masa","1 kg sera","7 Up","7 Up"],"recipeInstructions":[{"@type":"HowToStep","name":"","text":"Zagnieć.\nOdłóż."},{"@type":"HowToStep","name":"","text":"Piecz w 170°C."}],` +
		`"nutrition":{"@type":"NutritionInformation","calories":"ok. 350 kcal"},"image":"full.jpg","dateCreated":"2026-12-18T10:30:00.123+00:00","dogear":{"made_by":"Dogear test","no_amount":["7 Up"]}}`
	one := exported(t, h, recipeAddress(ids[0])+"/export")
	if got := only(t, one); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	title := `{"@context":"https://schema.org","@type":"Recipe","name":"Sam tytuł","description":"","inLanguage":"pl","recipeYield":1,"recipeIngredient":[],"recipeInstructions":[],"dateCreated":"2026-12-18T10:30:01.123+00:00","dogear":{"made_by":"Dogear test","no_servings":true}}`
	if got := only(t, exported(t, h, recipeAddress(ids[1])+"/export?servings=8")); got != title {
		t.Errorf("only a title:\ngot  %s\nwant %s", got, title)
	}

	rec := do(h, "GET", "/export/recipes", nil, nil)
	if got := rec.Header().Get("Content-Disposition"); rec.Code != http.StatusOK || got != "attachment; filename=recipes-for-other-apps-2026-12-18.zip" {
		t.Errorf("%d %q", rec.Code, got)
	}
	z, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range z.File {
		names = append(names, f.Name)
		if f.Mode() != 0o644 || f.CreatorVersion>>8 != 3 {
			t.Errorf("%s: unzip on a Mac would garble its name", f.Name)
		}
	}
	if got := strings.Join(names, " | "); got != "Sernik & _b_/recipe.json | Sernik & _b_/full.jpg | Sam tytuł/recipe.json" {
		t.Errorf("files: %s", got)
	}
	files := unpack(t, rec.Body.String())
	if !strings.HasPrefix(files["Sernik & _b_/full.jpg"], "\xff\xd8\xff") || unpack(t, one)["Sernik & _b_/recipe.json"] != files["Sernik & _b_/recipe.json"] {
		t.Error("the picture, or one recipe by itself, is not the same")
	}
	for name, text := range files {
		if strings.Contains(strings.ToLower(text), "secret") {
			t.Errorf("%s has something that is not for others:\n%s", name, text)
		}
	}

	for _, path := range []string{"/export/recipes", recipeAddress(ids[0]) + "/export"} {
		if rec := do(h, "GET", path, nil, map[string]string{"Sec-Fetch-Site": "cross-site"}); rec.Code != http.StatusForbidden {
			t.Errorf("%s from another website: %d", path, rec.Code)
		}
	}
	for _, path := range []string{recipeAddress(ids[2]) + "/export", "/recipes/99/export", "/recipes/x/export"} {
		if rec := do(h, "GET", path, nil, nil); rec.Code != http.StatusNotFound || rec.Header().Get("Content-Disposition") != "" {
			t.Errorf("%s: %d", path, rec.Code)
		}
	}
}

func TestExportCard(t *testing.T) {
	for code, want := range map[string][]string{
		"en": {"Recipes for another app", "Download recipes", "Download for another app"},
		"pl": {"Przepisy do innej aplikacji", "Pobierz przepisy", "Pobierz dla innej aplikacji"},
	} {
		st, h := inLanguage(t, code)
		nothing := func(when string) {
			if strings.Contains(body(t, h, "/settings", nil), "/export/recipes") {
				t.Errorf("%s: a card %s", code, when)
			}
			if rec := do(h, "GET", "/export/recipes", nil, nil); rec.Code != http.StatusNotFound || rec.Header().Get("Content-Disposition") != "" {
				t.Errorf("%s: a file %s: %d", code, when, rec.Code)
			}
		}
		nothing("without a recipe")
		id := add(t, st, &store.Recipe{Title: "a"})[0]
		wantText(t, body(t, h, "/settings", nil), `href="/export/recipes" download`, want[0], want[1])
		wantText(t, body(t, h, recipeAddress(id), nil), `href="`+recipeAddress(id)+`/export" download`, want[2])
		if err := st.TrashRecipe(context.Background(), id, now); err != nil {
			t.Fatal(err)
		}
		nothing("for the trash")
	}
}

// TestExportedForms: what other apps need in a form of their own.
func TestExportedForms(t *testing.T) {
	st, h := inLanguage(t, "en")
	line := []store.Section{{Ingredients: typedLines("en", "2 eggs")}}
	step := []store.Step{{Text: "Mix."}}
	for name, c := range map[string]struct {
		recipe     store.Recipe
		has, lacks string
	}{
		"only cooking":  {store.Recipe{CookMinutes: ptr(45)}, `"prepTime":"PT0M","cookTime":"PT45M"`, "totalTime"},
		"only work":     {store.Recipe{PrepMinutes: ptr(9999)}, `"prepTime":"PT166H39M","cookTime":"PT0M"`, "totalTime"},
		"an hour":       {store.Recipe{PrepMinutes: ptr(60)}, `"prepTime":"PT1H"`, "0M\",\"cook"},
		"no steps":      {store.Recipe{Sections: line}, `"recipeInstructions":[{"@type":"HowToStep","name":"","text":""}]`, "Mix"},
		"only steps":    {store.Recipe{Steps: step}, `"recipeIngredient":[],"recipeInstructions":[{"@type":"HowToStep","name":"","text":"Mix."}]`, "eggs"},
		"one category":  {store.Recipe{Categories: []string{"soup"}}, `"recipeCategory":"Soup"`, "keywords"},
		"two":           {store.Recipe{Categories: []string{"soup", "lunch"}}, `"recipeCategory":"Lunch","keywords":"Soup"`, `","]`},
		"all of them":   {store.Recipe{Categories: store.Categories}, `"recipeCategory":"Breakfast","keywords":"Lunch,Dinner,Soup,Salad,Snack,Dessert,Baking,Drinks"`, `","]`},
		"one serving":   {store.Recipe{Servings: ptr(1)}, `"recipeYield":1`, "no_servings"},
		"a normal one":  {store.Recipe{Servings: ptr(4), Sections: line, Steps: step}, `"dogear":{"made_by":"Dogear test"}`, "no_"},
		"lost language": {store.Recipe{Language: "xx"}, `"inLanguage":"en"`, "xx"},
	} {
		c.recipe.Title = name
		got := only(t, exported(t, h, recipeAddress(add(t, st, &c.recipe)[0])+"/export"))
		if !strings.Contains(got, c.has) || strings.Contains(got, c.lacks) {
			t.Errorf("%s: %s", name, got)
		}
	}
}

// TestExportedLines: lines go out as they are stored, whatever the page shows.
func TestExportedLines(t *testing.T) {
	parts := func(n, upper float64, unit, name, after, remark string) store.Ingredient {
		p := ingredient.Parts{Amount: &n, Unit: unit, Name: name, NameAfterAmount: after, Remark: remark, Original: "x"}
		if upper > 0 {
			p.AmountMax = &upper
		}
		return store.Ingredient{Parts: p, Source: store.Guessed}
	}
	for code, lines := range map[string][]store.Ingredient{
		"pl": slices.Concat([]store.Ingredient{parts(300, 0, "g", "mąka", "mąki", ""), parts(2, 0, "cup_250", "mąka", "mąki", ""), parts(240, 0, "g", "mąka", "mąki", "2 szklanki amerykańskie"), parts(2, 3, "tbsp", "cukier", "cukru", ""), parts(3, 0, "", "jajko", "", "")},
			typedLines("pl", "sól do smaku", "trochę oleju", "coś  dziwnego 7-8")),
		"en": slices.Concat([]store.Ingredient{parts(240, 0, "g", "flour", "flour", "2 cups"), parts(1, 0, "cup_250", "", "flour", ""), parts(1, 2, "cup_250", "", "of milk", "warm")}, typedLines("en", "salt to taste", "some oil", "1 lb beef"), asTyped("80/20 ground beef", "7 Up")),
	} {
		want := map[string]string{
			"pl": `"recipeIngredient":["300 g mąki","2 szklanki mąki","240 g mąki (2 szklanki amerykańskie)","2-3 łyżki cukru","jajko: 3","sól do smaku","trochę oleju","coś dziwnego 7-8"]`,
			"en": `"recipeIngredient":["240 g flour (2 cups)","150 g flour (1 cup)","250-500 ml of milk (warm, 1–2 cups)","salt to taste","some oil","450 g beef","80/20 ground beef","7 Up"]`,
		}[code]
		for _, units := range []string{settings.Metric, settings.Imperial} {
			st, h := inLanguage(t, code)
			change(t, h, url.Values{"units": {units}}, "units")
			id := add(t, st, &store.Recipe{Title: "a", Language: code, Servings: ptr(2), Sections: []store.Section{{Ingredients: lines}}})[0]
			if got := only(t, exported(t, h, recipeAddress(id)+"/export?servings=4")); !strings.Contains(got, want) || code == "en" && !strings.Contains(got, `"no_amount":["80/20 ground beef","7 Up"]`) {
				t.Errorf("%s %s: got\n%s\nwant\n%s", code, units, got, want)
			}
		}
	}
}

func TestSchemaNames(t *testing.T) {
	long, emoji, bread := strings.Repeat("Żurek i ", 25), strings.Repeat("🍕", 200), strings.Repeat("パン", 100)
	for name, c := range map[string][][3]string{ // title, name, folder ("=" is the one before)
		"equal":        {{"Pancakes", "=", "="}, {"Pancakes", "Pancakes (2)", "="}, {"Pancakes", "Pancakes (3)", "="}},
		"a real (2)":   {{"Pancakes", "=", "="}, {"Pancakes (2)", "=", "="}, {"Pancakes", "Pancakes (3)", "="}},
		"a late (2)":   {{"Pancakes", "=", "="}, {"Pancakes", "Pancakes (2)", "="}, {"Pancakes (2)", "Pancakes (2) (2)", "="}},
		"nearly equal": {{"Zupa krem", "=", "="}, {"zupa krem", "zupa krem (2)", "="}, {"Zupa 🍅 krem!", "Zupa 🍅 krem! (3)", "="}, {"Żupa-krem", "Żupa-krem (4)", "="}, {"Zupakrem", "=", "="}},
		"apostrophes":  {{"Shepherd’s pie", "=", "="}, {"Shepherds pie", "Shepherds pie (2)", "="}, {"Shepherd's pie", "=", "="}},
		"signs":        {{"Makaron 1/2 na pół", "=", "Makaron 1_2 na pół"}, {`Ciasto "Ania"`, "=", "Ciasto _Ania_"}, {"../../etc", "=", "_._.._etc"}, {`a\b:c*d?e<f>g|h`, "=", "a_b_c_d_e_f_g_h"}, {"Kasia's & co!", "=", "="}, {"a\x01b", "=", "a_b"}},
		"dots":         {{".hidden", "=", "_hidden"}, {"Dr.", "=", "Dr_"}, {"Dr.", "Dr. (2)", "="}, {"..", "=", "__"}, {".", "=", "_"}},
		"Windows":      {{"CON", "=", "_CON"}, {"con", "con (2)", "="}, {"Aux.b", "=", "_Aux.b"}, {"lpt1", "=", "_lpt1"}, {"Conchiglie", "=", "="}},
		"only signs":   {{"🍕", "=", "="}, {"🍕", "🍕 (2)", "="}, {"🍔", "=", "="}, {"?", "=", "_"}, {"*", "* (3)", "_ (3)"}},
		"long": {{long, strings.TrimSpace(string([]rune(long)[:100])), "="}, {long + "x", strings.TrimSpace(string([]rune(long)[:96])) + " (2)", "="},
			{emoji, strings.Repeat("🍕", 100), strings.Repeat("🍕", 50)}, {emoji, strings.Repeat("🍕", 96) + " (2)", strings.Repeat("🍕", 49) + " (2)"},
			// Each letter has 3 bytes, so the limit is inside of one.
			{bread, strings.Repeat("パン", 50), strings.Repeat("パン", 33)}, {bread, strings.Repeat("パン", 48) + " (2)", strings.Repeat("パン", 32) + "パ (2)"}},
	} {
		n := newSchemaNames()
		folders := map[string]bool{}
		for _, row := range c {
			for i := 1; i < 3; i++ {
				if row[i] == "=" {
					row[i] = row[i-1]
				}
			}
			got, folder := n.next(row[0])
			if got != row[1] || folder != row[2] {
				t.Errorf("%s: %q is %q in %q, want %q in %q", name, row[0], got, folder, row[1], row[2])
			}
			key := strings.ToLower(folder)
			if folders[key] || len(folder) > 200 || utf8.RuneCountInString(got) > 100 || !utf8.ValidString(folder) || strings.ContainsAny(folder, `/\`) || strings.Trim(folder, ". ") != folder || strings.ContainsFunc(folder, unicode.IsControl) {
				t.Errorf("%s: folder %q", name, folder)
			}
			folders[key] = true
		}
	}
	n, start := newSchemaNames(), time.Now()
	for range 5000 {
		n.next("Pancakes")
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("5000 equal titles took %v", took)
	}
}

func TestExportFileNames(t *testing.T) {
	st, h := inLanguage(t, "pl")
	for title, want := range map[string]string{"Sernik z rosą": "Sernik z rosą.zip", "a\"b\r\nX: y": "a_b X_ y.zip", "../x": "_._x.zip", "100% kakao; 'a'": "100% kakao; 'a'.zip"} {
		header := do(h, "GET", recipeAddress(add(t, st, &store.Recipe{Title: strings.Join(strings.Fields(title), " ")})[0])+"/export", nil, nil).Header().Get("Content-Disposition")
		kind, fields, err := mime.ParseMediaType(header)
		if err != nil || kind != "attachment" || fields["filename"] != want || strings.ContainsAny(header, "\r\n") {
			t.Errorf("%q: %q %v", title, header, err)
		}
	}
}

// brokenPictures can be opened and not read.
type brokenPictures struct{ Pictures }

func (brokenPictures) Read(string) (io.ReadCloser, error) {
	return io.NopCloser(io.MultiReader(strings.NewReader("\xff\xd8"), errReader{})), nil
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("the disk is gone") }

func TestExportFailures(t *testing.T) {
	st := openStore(t)
	var log bytes.Buffer
	with := func(pictures func(Pictures) Pictures) http.Handler {
		return newTestServerOptions(t, st, func(o *Options) {
			o.Logger, o.Pictures = slog.New(slog.NewTextHandler(&log, nil)), pictures(o.Pictures)
		})
	}
	id := add(t, st, &store.Recipe{Title: "a", Cover: strings.Repeat("a", 32) + ".jpg"})[0]
	paths := []string{"/export/recipes", recipeAddress(id) + "/export"}
	for _, path := range paths {
		data := exported(t, with(func(Pictures) Pictures { return noPictures{} }), path)
		if len(unpack(t, data)) != 1 || strings.Contains(only(t, data), `"image"`) || !strings.Contains(log.String(), "a picture is missing") {
			t.Errorf("%s without the picture: %s, log %s", path, only(t, data), &log)
		}
		log.Reset()
		func() {
			defer func() {
				if err := recover(); err != http.ErrAbortHandler { //nolint:errorlint // it is never wrapped
					t.Errorf("%s: half a file: %v", path, err)
				}
			}()
			do(with(func(p Pictures) Pictures { return brokenPictures{p} }), "GET", path, nil, nil)
		}()
		if !strings.Contains(log.String(), "the disk is gone") {
			t.Errorf("%s: log %s", path, &log)
		}
		log.Reset()
	}
}

// passing is a store where something happens before the first recipe is read.
type passing struct {
	*store.Store
	before func()
}

func (p *passing) GetRecipe(ctx context.Context, id int64) (*store.Recipe, error) {
	if p.before != nil {
		p.before()
		p.before = nil
	}
	return p.Store.GetRecipe(ctx, id)
}

// TestExportWhileRecipesGo: a recipe that is thrown away during the export is left
// out, and the file is whole.
func TestExportWhileRecipesGo(t *testing.T) {
	ctx := context.Background()
	for name, forGood := range map[string]bool{"to the trash": false, "for good": true} {
		st := openStore(t)
		ids := add(t, st, &store.Recipe{Title: "a"}, &store.Recipe{Title: "b"}, &store.Recipe{Title: "c"})
		set := openSettings(t, st, settings.Options{})
		h := newTestServerOptions(t, st, func(o *Options) {
			o.Settings, o.Store = set, &passing{Store: st, before: func() {
				if err := st.TrashRecipe(ctx, ids[1], now); err != nil {
					t.Error(err)
				}
				if !forGood {
					return
				}
				if n, err := st.PurgeTrash(ctx, now.Add(time.Hour)); n != 1 || err != nil {
					t.Errorf("%d recipes deleted, %v", n, err)
				}
			}}
		})
		files := slices.Sorted(maps.Keys(unpack(t, exported(t, h, "/export/recipes"))))
		if want := []string{"a/recipe.json", "c/recipe.json"}; !slices.Equal(files, want) {
			t.Errorf("%s: %v, want %v", name, files, want)
		}
	}
}

// slowWriter waits before the first byte.
type slowWriter struct {
	*httptest.ResponseRecorder
	before func()
}

func (w *slowWriter) Write(p []byte) (int, error) {
	if w.before != nil {
		w.before()
		w.before = nil
	}
	return w.ResponseRecorder.Write(p)
}

// TestOneExport: both kinds of files with everything share the lock. One recipe needs
// none.
func TestOneExport(t *testing.T) {
	st, h := inLanguage(t, "en")
	id := add(t, st, &store.Recipe{Title: "a"})[0]
	for _, path := range []string{"/export", "/export/recipes"} {
		reached, goOn, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
		go func() {
			defer close(done)
			req := httptest.NewRequest("GET", path, nil)
			req.Host = domain
			h.ServeHTTP(&slowWriter{httptest.NewRecorder(), func() { close(reached); <-goOn }}, req)
		}()
		<-reached
		for _, other := range []string{"/export", "/export/recipes"} {
			if rec := do(h, "GET", other, nil, nil); rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "Another copy is being made") {
				t.Errorf("%s during %s: %d", other, path, rec.Code)
			}
		}
		exported(t, h, recipeAddress(id)+"/export")
		close(goOn)
		<-done
		exported(t, h, path)
	}
}

// ---- There and back ----

// moved loads the export of one Dogear into an empty one in this language, and returns
// what is there then, in the order of the first one.
func moved(t *testing.T, from http.Handler, code string) (http.Handler, []*store.Recipe) {
	t.Helper()
	st, h := inLanguage(t, code)
	data := exported(t, from, "/export/recipes")
	q := load(t, h, data)
	if q.Get("app") != otherapps.Schema || q.Get("unread") != "0" || q.Get("known") != "0" || q.Get("broken") != "0" {
		t.Errorf("loaded: %v", q)
	}
	if again := load(t, h, data); again.Get("loaded") != "0" || again.Get("known") != q.Get("loaded") {
		t.Errorf("once more: %v", again)
	}
	return h, allRecipes(t, st)
}

// amountOf is an amount as Dogear writes it, or "" if there is none.
func amountOf(l *ingredient.Language, p ingredient.Parts) string {
	if p.Amount == nil {
		return ""
	}
	return l.Measure(p) + " " + p.Unit
}

func TestThereAndBack(t *testing.T) {
	st, h := inLanguage(t, "pl")
	cover := uploadPhoto(t, h)
	polish := []string{
		"500 g mąki", "2–3 łyżki cukru", "2 szklanki mąki", "240 g mąki (2 szklanki amerykańskie)", "3 jajka", "jajka: 3", "ok. 300 g mąki (2 szklanki)", "1,125 kg mąki", "1,500 g mąki", "2 puszki pomidorów (400 g)", "Do podania:", "1. jajko",
		"[opcjonalnie]", "- 2 jajka", "sól do smaku", "trochę oleju", "**2 jajka**",
	}
	english := []string{"1.125 kg flour", "1,000 g flour", "2 lb 8 oz beef", "2 cups flour", "1–2 tbsp sugar", "one 400 g can of beans", "about 2 cups milk", "# salt"}
	recipes := []*store.Recipe{
		{Title: "Sernik 👩 z <rosą>", Categories: []string{"dinner", "dessert", "baking"}, Servings: ptr(12), PrepMinutes: ptr(30), CookMinutes: ptr(95), SourceURL: "https://E.com/s?utm_source=x&a=1#top", Calories: "350", Notes: "Mniej cukru.\n\n1. Zimne:", Cover: cover,
			Sections: []store.Section{{Ingredients: typedLines("pl", polish...)}, {Name: "2 sosy:", Ingredients: typedLines("pl", "1 l wody")}, {Name: "Nic"}},
			Steps:    []store.Step{{Text: "1. Zagnieć:\n\nodłóż"}, {Text: "## Piecz"}, {Text: "Zjedz:"}, {Text: "[Koniec]"}}},
		{Title: "Pancakes", Language: "en", Servings: ptr(1), CookMinutes: ptr(20), Sections: []store.Section{{Ingredients: typedLines("en", english...)}}},
		{Title: "Pancakes", Language: "en", PrepMinutes: ptr(20), Steps: []store.Step{{Text: "Mix."}}},
		{Title: "PANCAKES!", Language: "pl", Sections: []store.Section{{Ingredients: typedLines("pl", "200 g flour", "1.500 g wody")}}},
		{Title: "a/b: c", Language: "en", Sections: []store.Section{{Ingredients: typedLines("en", "200 g mąka", "1,500 g wody", "5 g x")}}},
		{Title: strings.TrimSpace(strings.Repeat("Długi tytuł ", 16)), SourceURL: "http://e.com/x"},
	}
	add(t, st, recipes...)
	first := allRecipes(t, st)
	for _, code := range []string{"pl", "en"} {
		second, got := moved(t, h, code)
		if len(got) != len(first) {
			t.Fatalf("%d recipes", len(got))
		}
		for i, r := range first {
			back := got[i]
			numbers := func(r *store.Recipe) string {
				n := func(p *int) int { return *cmp.Or(p, ptr(-1)) }
				return fmt.Sprint(n(r.Servings), n(r.PrepMinutes), n(r.CookMinutes), r.Categories, r.Language, r.CreatedAt.UnixMilli())
			}
			if back.Title != r.Title || back.SourceURL != r.SourceURL || back.Calories != r.Calories || back.Notes != r.Notes || numbers(back) != numbers(r) || back.Rating != nil || (back.Cover == "") != (r.Cover == "") {
				t.Errorf("%s: got\n%+v\nwant\n%+v", code, back, r)
			}
			var steps, steps2, names, names2 []string
			for _, s := range r.Steps {
				steps = append(steps, s.Text)
			}
			for _, s := range back.Steps {
				steps2 = append(steps2, s.Text)
			}
			for _, s := range r.Sections {
				names = append(names, fmt.Sprint(s.Name, len(s.Ingredients)))
			}
			for _, s := range back.Sections {
				names2 = append(names2, fmt.Sprint(s.Name, len(s.Ingredients)))
			}
			if !slices.Equal(steps, steps2) || !slices.Equal(names, names2) {
				t.Errorf("%s: got %q %q, want %q %q", code, steps2, names2, steps, names)
				continue
			}
			l := ingredient.New(lang.Get(r.Language), nutrition.TypedCup)
			for s := range r.Sections {
				for n, was := range r.Sections[s].Ingredients {
					is := back.Sections[s].Ingredients[n]
					if amountOf(l, is.Parts) != amountOf(l, was.Parts) || is.Remark != was.Remark || is.Unit != was.Unit {
						t.Errorf("%s: %+v, was %+v", code, is.Parts, was.Parts)
					}
					for _, imperial := range []bool{false, true} {
						v := ingredient.View{Factor: 1, Imperial: imperial}
						if a, b := l.String(l.Show(is.Parts, v)), l.String(l.Show(was.Parts, v)); a != b {
							t.Errorf("%s: shown as %q, was %q", code, a, b)
						}
					}
				}
			}
			if r.Cover != "" {
				size := func(h http.Handler, cover string) image.Point {
					img, err := jpeg.Decode(strings.NewReader(body(t, h, "/pictures/"+cover, nil)))
					if err != nil {
						t.Fatal(err)
					}
					return img.Bounds().Size()
				}
				if a, b := size(second, back.Cover), size(h, r.Cover); a != b {
					t.Errorf("a picture of %v, was %v", a, b)
				}
			}
		}
	}

	// Where they come from, they are known, also from the trash.
	if err := st.TrashRecipe(context.Background(), first[1].ID, now); err != nil {
		t.Fatal(err)
	}
	other, _ := moved(t, h, "pl")
	for _, data := range []string{exported(t, h, "/export/recipes"), exported(t, other, "/export/recipes")} {
		if q := load(t, h, data); q.Get("loaded") != "0" || q.Get("known") != "5" {
			t.Errorf("into the same: %v", q)
		}
	}
	if n := len(allRecipes(t, st)); n != len(first) {
		t.Errorf("%d recipes", n)
	}
	page := onPage(t, h, "/settings?"+load(t, h, exported(t, h, "/export/recipes")).Encode())
	wantText(t, page, "Przepisy wczytane.", "przepisy: 0. Już tu były: 5.")
}

// back is what becomes of a line that goes out and comes in again.
func back(l *ingredient.Language, p ingredient.Parts) ingredient.Parts {
	text, sure := schemaLine(l, p)
	again := readLine(l, plainLine(text))
	if !sure && again.Amount != nil {
		return ingredient.Parts{Name: text, Original: text}
	}
	return again
}

// checkBack: the stored amount and unit come back, or none, but never another one. It
// returns whether they came back.
func checkBack(t *testing.T, code string, l *ingredient.Language, p ingredient.Parts) bool {
	t.Helper()
	q := back(l, p)
	if q.Amount == nil {
		return false
	}
	want := p
	if q.Unit != p.Unit { // a cup of 250 ml comes back as what the page shows
		want = l.Show(p, ingredient.View{Factor: 1})
		if p.Unit != "cup_250" {
			t.Errorf("%s: %q became %q", code, l.String(p), l.String(q))
		}
	}
	if amountOf(l, q) != amountOf(l, want) {
		t.Errorf("%s: %q became %q", code, l.String(p), l.String(q))
	}
	return true
}

func TestAmountsThereAndBack(t *testing.T) {
	units := []string{"", "g", "dag", "kg", "ml", "l", "cm", "tsp", "tbsp", "cup_250", "pinch", "handful", "piece", "clove", "slice", "bunch", "sprig", "can", "jar", "pack", "bag", ingredient.ToTaste, ingredient.Some}
	words := strings.Fields("flour mąki mąka milk 1.125 1,5 kg 1.000 g 2 bis 3 EL Öl ½ szklanki cup cups 7 Up 80/20 beef x × 400 (2 can of tin puszki łyżki ok. about lb oz 8 - – : , salt do smaku to taste trochę some 1/2 and i lub or one jeden 250 ml) %")
	r := rand.New(rand.NewPCG(1, 2))
	some := func(most int) string {
		var out []string
		for range r.IntN(most + 1) {
			out = append(out, words[r.IntN(len(words))])
		}
		return strings.Join(out, " ")
	}
	amount := func() float64 {
		switch r.IntN(5) {
		case 0:
			return float64(r.IntN(12))
		case 1:
			return float64(r.IntN(2000)) / 1000
		case 2:
			return float64(r.IntN(40)) / 8
		case 3:
			return float64(r.IntN(5_000_000))
		}
		return r.Float64() * 3000
	}
	none := map[string]int{}
	const tries = 1500
	for _, code := range lang.Codes() {
		l := ingredient.New(lang.Get(code), nutrition.TypedCup)
		for range tries {
			p := ingredient.Parts{Unit: units[r.IntN(len(units))], Name: some(4), NameAfterAmount: some(4), Remark: some(3), Original: "x"}
			switch {
			case p.Unit == ingredient.ToTaste || p.Unit == ingredient.Some:
			case r.IntN(4) == 0:
				p.Unit = ""
			default:
				p.Amount = ptr(amount())
				if r.IntN(3) == 0 {
					p.AmountMax = ptr(*p.Amount + amount())
				}
			}
			if p.Amount == nil {
				if q := back(l, p); q.Amount != nil {
					t.Errorf("%s: %q has an amount now: %+v", code, l.String(p), q)
				}
				continue
			}
			if !checkBack(t, code, l, p) {
				none[code]++
			}
		}
		// It would be easy to lose them all.
		if none[code] > tries/2 {
			t.Errorf("%s: %d amounts are lost", code, none[code])
		}

		// Every line of the table, once as it is read, and once as it is written.
		table, err := os.ReadFile("../lang/" + code + "/lines.txt")
		if err != nil {
			t.Fatal(err)
		}
		for row := range strings.Lines(string(table)) {
			line, _, ok := strings.Cut(row, "|")
			if line = strings.TrimSpace(line); !ok || line == "" || line[0] == '#' {
				continue
			}
			p := l.Parse(line)
			if q := back(l, p); q.Name != p.Name || q.NameAfterAmount != p.NameAfterAmount || q.Remark != p.Remark || q.Unit != p.Unit || amountOf(l, q) != amountOf(l, p) {
				t.Errorf("%s: %+v became %+v", code, p, q)
			}
			if q := back(l, ingredient.Parts{Name: line, Original: line}); q.Amount != nil {
				t.Errorf("%s: %q has an amount now: %+v", code, line, q)
			}
		}
	}
}

// TestLinesWithoutAmountMove: what has no amount never gets one on the way, and stays
// as it is with more servings.
func TestLinesWithoutAmountMove(t *testing.T) {
	lines := []string{"1.000 g Mehl", "ca. 1.500 g Mehl", "2 bis 3 EL Öl", "80/20 ground beef", "7 Up", "00 flour", "2 pounds 8 oz sirloin steaks", "1 cup sugar"}
	for _, code := range []string{"pl", "en"} {
		st, h := inLanguage(t, code)
		add(t, st, &store.Recipe{Title: "a", Language: code, Servings: ptr(2), Sections: []store.Section{{Ingredients: append(asTyped(lines...), typedLines(code, "2 eggs", "1 cup sugar", "3 g x")...)}}})
		second, got := moved(t, h, code)
		all := got[0].Sections[0].Ingredients
		for i, line := range lines {
			if all[i].Amount != nil || all[i].Name != line {
				t.Errorf("%s: %+v", code, all[i].Parts)
			}
		}
		// The same text with an amount loses it.
		if n := len(lines); *all[n].Amount != 2 || all[n+1].Amount != nil && code == "en" && all[n+1].Unit != "g" || *all[n+2].Amount != 3 {
			t.Errorf("%s: %+v", code, all[n:])
		}
		wantText(t, onPage(t, second, recipeAddress(got[0].ID)+"?servings=4"), append(lines, "6 g x")...)
	}
}

// TestOtherAppsThereAndBack: a file of another app is loaded, goes out and comes into
// another Dogear, and no line changes its amount on the way.
func TestOtherAppsThereAndBack(t *testing.T) {
	const lines = `1.000 g Mehl\nca. 1.500 g Mehl\n2 bis 3 EL Öl\n80/20 ground beef\n7 Up\n2 cups flour\n1 lb 4 oz beef\n2–3 eggs\n½ tsp salt\n1.125 kg flour\nhalf a cup of milk`
	list := strings.Split(lines, `\n`)
	var tandoor, html []string
	for _, line := range list {
		tandoor, html = append(tandoor, `{"amount":0,"unit":null,"food":null,"note":"`+line+`"}`), append(html, "<p>"+line+"</p>")
	}
	tandoor = append(tandoor, `{"amount":2,"unit":{"name":"pounds"},"food":{"name":"8 oz sirloin steaks"},"note":""}`, `{"amount":1,"unit":{"name":"g"},"food":{"name":"5 Alive"},"no_amount":true,"note":""}`)
	for app, data := range map[string]string{
		"mealie":       export(t, "a", `"recipe_ingredient":["`+strings.Join(list, `","`)+`",{"quantity":0,"food":"00 flour"},{"quantity":2,"unit":{"name":"pound"},"food":"8 oz steaks"}]`),
		"paprika":      paprikaFile(t, map[string]any{"name": "a", "ingredients": strings.ReplaceAll(lines, `\n`, "\n"), "directions": "Mix."}),
		"recipekeeper": packInOrder(t, "recipes.html", `<div class="recipe-details"><h2 itemprop="name">a</h2><div itemprop="recipeIngredients">`+strings.Join(html, "")+`</div><div itemprop="recipeDirections"><p>Mix.</p></div></div>`),
		"tandoor":      packInOrder(t, "1.zip", packInOrder(t, "recipe.json", `{"name":"a","steps":[{"name":"","instruction":"Mix.","ingredients":[`+strings.Join(tandoor, ",")+`]}]}`)),
	} {
		for _, code := range []string{"en", "pl"} {
			st, h := inLanguage(t, code)
			if q := load(t, h, data); q.Get("app") != app || q.Get("loaded") != "1" {
				t.Fatalf("%s: %v", app, q)
			}
			r := allRecipes(t, st)[0]
			_, got := moved(t, h, map[string]string{"en": "pl", "pl": "en"}[code])
			if a, b := strings.Join(linesOf(got[0]), "; "), strings.Join(linesOf(r), "; "); a != b || strings.Count(a, ";") < 10 {
				t.Errorf("%s in %s:\n got %s\nwant %s", app, code, a, b)
			}
		}
	}
}

// TestLanguageOfOwnFile: the amounts depend on it, so nothing else decides.
func TestLanguageOfOwnFile(t *testing.T) {
	recipe := func(language string) string {
		return packInOrder(t, "a/recipe.json", `{"@type":"Recipe","name":"a","recipeYield":1,"inLanguage":"`+language+`","recipeIngredient":["1,500 g flour","2 cups flour","1 tbsp sugar","1 tsp salt","sól do smaku"],"recipeInstructions":[],"dogear":{"made_by":"x"}}`)
	}
	for language, want := range map[string]string{
		"pl": "pl 1.5 g|flour", "PL-pl": "pl 1.5 g|flour", "en": "en 1500 g|flour", "de": "en - |1,500 g flour", "": "en - |1,500 g flour",
	} {
		for _, code := range []string{"pl", "en"} {
			st, h := inLanguage(t, code)
			load(t, h, recipe(language))
			r := allRecipes(t, st)[0]
			if got := r.Language + " " + linesOf(r)[0]; got != want {
				t.Errorf("%q in %s: %s, want %s", language, code, got, want)
			}
			if language == "de" && slices.ContainsFunc(r.Sections[0].Ingredients, func(i store.Ingredient) bool { return i.Amount != nil }) {
				t.Errorf("amounts in an unknown language: %v", linesOf(r))
			}
		}
	}
	// In a file of someone else it is only a hint.
	for data, want := range map[string]string{`"inLanguage":"pl-PL","recipeIngredient":["200 g x"]`: "pl", `"inLanguage":"pl","recipeIngredient":["2 cups flour"]`: "en", `"inLanguage":"de","recipeIngredient":["200 g x"]`: "en"} {
		st, h := inLanguage(t, "en")
		load(t, h, `{"name":"a",`+data+`}`)
		if r := allRecipes(t, st)[0]; r.Language != want {
			t.Errorf("%s: %s", data, r.Language)
		}
	}
}

func TestLoadSchema(t *testing.T) {
	const more = `"recipeIngredient":["2 cups flour"],"recipeInstructions":["Mix."]`
	sage := `{"recipes":[{"@type":"Recipe","name":"a","image":"https://e.com/SECRET.jpg","isBasedOn":"https://e.com/a","creditText":"Grandma","recipeCategory":["Soup","quick"],"aggregateRating":{"ratingValue":"4"},"comment":[{"name":"Author Notes","text":"Use milk."}],` + more + `},{"@type":"Recipe","name":"b","recipeIngredient":5}]}`
	for _, c := range []struct{ code, data, message, kind string }{
		{"en", sage, "Recipes from RecipeSage loaded. New recipes: 1. Recipes that could not be read: 1.", "flash-warn"},
		{"pl", sage, "Przepisy z aplikacji RecipeSage wczytane.", "flash-warn"},
		{"en", packInOrder(t, "Recipes/a/recipe.json", `{"name":"a",`+more+`}`, "Recipes/a/full.jpg", photo(t)), "Recipes from Nextcloud Cookbook loaded. New recipes: 1.", "flash-ok"},
		{"pl", packInOrder(t, "recipe.json", `{"name":"a",`+more+`}`), "Przepisy z aplikacji Nextcloud Cookbook wczytane.", "flash-ok"},
		{"en", `[{"name":"a",` + more + `}]`, "Recipes loaded. New recipes: 1.", "flash-ok"},
		{"pl", `{"name":"a",` + more + `}`, "Przepisy wczytane.", "flash-ok"},
	} {
		st, h := inLanguage(t, c.code)
		q := load(t, h, c.data)
		wantText(t, body(t, h, "/settings?"+q.Encode(), nil), c.message, c.kind)
		r := allRecipes(t, st)[0]
		if r.Title != "a" || r.Language != "en" || *r.Sections[0].Ingredients[0].Amount != 240 || (r.Cover != "") != strings.Contains(c.data, "full.jpg") {
			t.Errorf("%s: %+v", c.message, r)
		}
		if c.code == "en" && c.data == sage && (r.SourceURL != "https://e.com/a" || *r.Rating != 8 || r.Notes != "Use milk." || strings.Join(r.Categories, "") != "soup" || r.Original != "Ingredients:\n- 2 cups flour\n\nSteps:\n1. Mix.\n\nSource: Grandma\nCategories and tags: Soup, quick") {
			t.Errorf("%+v", r)
		}
	}
}

// TestCategoryNames: the names in every interface language are found again, or an export
// in that language loses its categories.
func TestCategoryNames(t *testing.T) {
	for _, code := range i18n.Languages() {
		for _, c := range store.Categories {
			name := i18nText(t, code, "category_"+c)
			if got := categoriesOf([]string{name}); !slices.Equal(got, []string{c}) || strings.Contains(name, ",") {
				t.Errorf("%s: %q is %v, want %s. Add it to categoryNames", code, name, got, c)
			}
		}
	}
}
