package server

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/TZdybel/dogear/internal/i18n"
	"github.com/TZdybel/dogear/internal/otherapps"
	"github.com/TZdybel/dogear/internal/settings"
	"github.com/TZdybel/dogear/internal/store"
	"github.com/TZdybel/dogear/internal/video"
)

// export is a file as Mealie writes it: pairs of a slug and more fields for a
// recipe, in this order.
func export(t *testing.T, recipes ...string) string {
	t.Helper()
	var files []string
	for i := 0; i < len(recipes); i += 2 {
		slug := recipes[i]
		files = append(files, "recipes/"+slug+"/"+slug+".json", mealieRecipe(slug, recipes[i+1]))
	}
	return packInOrder(t, files...)
}

// mealieRecipe has only what each recipe needs, and more fields. Of two with the
// same name, the last one counts.
func mealieRecipe(slug, more string) string {
	if more != "" {
		more = "," + more
	}
	return `{"slug":"` + slug + `","name":"` + slug + `","recipe_ingredient":[{"note":"2 eggs"}],"recipe_instructions":[{"text":"Cook."}]` + more + `}`
}

func packInOrder(t *testing.T, files ...string) string {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for i := 0; i < len(files); i += 2 {
		w, err := z.Create(files[i])
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(w, files[i+1])
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func photo(t *testing.T) string {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 40, 30))); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// counts loads a file of another app and returns the numbers of new, known and
// unreadable recipes and of broken pictures.
func counts(t *testing.T, h http.Handler, data string) string {
	t.Helper()
	q := load(t, h, data)
	if q.Get("app") != "mealie" {
		t.Errorf("app %q", q.Get("app"))
	}
	return q.Get("loaded") + " " + q.Get("known") + " " + q.Get("unread") + " " + q.Get("broken")
}

// allRecipes returns all recipes, also those in the trash, in the order in which
// they were added.
func allRecipes(t *testing.T, st *store.Store) (out []*store.Recipe) {
	t.Helper()
	ctx := context.Background()
	ids, err := st.AllRecipes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		r, err := st.GetAnyRecipe(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

const pancakes = `"name":"Pancakes <i>","description":"Fluffy pancakes\u200b for a\tslow morning.\r\n","org_url":"https://E.com/pancakes?utm_source=x#top","rating":4.5,
	"recipe_servings":4,"recipe_yield_quantity":12,"recipe_yield":"pancakes","prep_time":"10 minutes","perform_time":"1 hour 20 minutes","total_time":"1 hour 30 minutes",
	"recipe_category":[{"name":"BREAKFAST"},{"name":"Main dish"}],"tags":[{"name":"quick"},{"name":"Śniadania"}],"tools":[{"name":"Pan"}],"created_at":"2024-05-01T10:20:30.123456Z",
	"recipe_ingredient":[{"title":"Batter","quantity":2,"unit":{"name":"cup","plural_name":"cups"},"food":{"name":"flour"},"note":"sifted"},{"quantity":2,"food":{"name":"egg","plural_name":"eggs"}},
		{"quantity":0.5,"unit":{"name":"tablespoon"},"food":{"name":"butter"},"substitutions":[{"substitute_food":{"name":"margarine"},"note":null}]},{"note":"2 EL Mehl <b>","title":"To serve"}],
	"recipe_instructions":[{"title":"Make batter","text":"Mix all."},{"text":"Fry at 180°C.\r\n\r\n**Eat**."}],"notes":[{"title":"Tip","text":"Use milk."}],
	"nutrition":{"calories":"350","protein_content":"10","fat_content":"12 g"},"comments":[{"text":"Great!"}]`

func TestLoadMealie(t *testing.T) {
	ctx := context.Background()
	st := openStore(t)
	woken := 0
	h := newTestServerWake(t, st, func() { woken++ })
	page := body(t, h, "/settings", nil)
	wantText(t, page, "Load a copy or recipes from another app", "download a ZIP above", `data-lost="The connection broke.`)
	if strings.Contains(page, "accept=") {
		t.Error("phones may not let people pick every file")
	}
	data := packInOrder(t, "recipes/a/a.json", mealieRecipe("a", pancakes), "recipes/a/images/original.webp", photo(t), "recipes/a/assets/notes.json", "{}",
		"recipes/b/b.json", `{"slug":"b"`, "recipes/c/c.json", mealieRecipe("c", `"recipe_ingredient":["2 łyżki masła"]`), "recipes/c/images/original.png", "broken")
	q := load(t, h, data)
	if got := q.Encode(); got != "app=mealie&broken=1&known=0&links=0&loaded=2&unread=1" {
		t.Error(got)
	}
	wantText(t, body(t, h, "/settings?"+q.Encode(), nil), "flash-warn", "Recipes from Mealie loaded. New recipes: 2. Recipes that could not be read: 1. Dogear&#39;s log names them. Pictures that could not be read: 1.")
	if i, err := st.ClaimImport(ctx, now.AddDate(1, 0, 0)); err != nil || i != nil || woken != 1 {
		t.Errorf("an import started: %+v %v, woken %d times", i, err, woken)
	}

	all := allRecipes(t, st)
	r := all[0]
	if r.Title != "Pancakes <i>" || r.Language != "en" || *r.Servings != 4 || *r.PrepMinutes != 10 || *r.CookMinutes != 80 || *r.Rating != 9 || r.SourceURL != "https://e.com/pancakes" ||
		strings.Join(r.Categories, " ") != "breakfast dinner" || r.Notes != "Tip\nUse milk." || r.Calories != "350 kcal" || r.Cover == "" || r.Author != "" ||
		r.CreatedAt.Format(time.RFC3339Nano) != "2024-05-01T10:20:30.123Z" || r.Revision != r.CreatedAt.UnixMilli() {
		t.Errorf("%+v", r)
	}
	if len(r.Steps) != 2 || r.Steps[0].Text != "Make batter\nMix all." || r.Steps[1].Text != "Fry at 180°C.\n\n**Eat**." || r.Steps[0].Unchecked() {
		t.Errorf("steps: %+v", r.Steps)
	}
	i := r.Sections[0].Ingredients
	if len(r.Sections) != 2 || r.Sections[0].Name != "Batter" || r.Sections[1].Name != "To serve" || len(i) != 3 || i[0].Unit != "g" || i[0].NameAfterAmount != "flour" || i[0].Source != "" ||
		*i[2].Amount != 0.5 || i[2].Unit != "tbsp" || r.Sections[1].Ingredients[0].NameAfterAmount != "EL Mehl <b>" {
		t.Errorf("ingredients: %+v", r.Sections)
	}
	if r.Original != `Fluffy pancakes for a slow morning.

Ingredients:
Batter:
- 2 cups flour (sifted)
- 2 eggs
- ½ tablespoon butter
To serve:
- 2 EL Mehl <b>

Steps:
1. Make batter
Mix all.
2. Fry at 180°C.

**Eat**.

Yield: 12 pancakes
Work: 10 minutes
Cooking: 1 hour 20 minutes
Total time: 1 hour 30 minutes
Categories and tags: BREAKFAST, Main dish, quick, Śniadania
Tools: Pan
Nutrition: protein 10, fat 12 g
Substitutes: butter: margarine
Comments: Great!` {
		t.Errorf("original text:\n%s", r.Original)
	}
	if all[1].Language != "pl" || all[1].Cover != "" || *all[1].Sections[0].Ingredients[0].Amount != 2 || all[1].Rating != nil {
		t.Errorf("%+v", all[1])
	}

	// The pages show it, with nothing of the file as HTML, and a form that is
	// saved untouched changes nothing.
	at := recipeAddress(r.ID)
	page = body(t, h, at, nil)
	wantText(t, page, "Pancakes &lt;i&gt;", "2 EL Mehl &lt;b&gt;", "240", "Total time: 1 hour 30 minutes", "/pictures/", `href="https://e.com/pancakes"`)
	if strings.Contains(page, "<i>") || strings.Contains(page, "Mehl <b>") {
		t.Error("HTML from the file is on the page")
	}
	f := fields(body(t, h, at+"/edit", nil))
	f.Set("title", r.Title)
	f["category"] = r.Categories
	mustSave(t, h, at, f)
	saved, err := st.GetRecipe(ctx, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	saved.Revision = r.Revision
	for n := range saved.Sections { // lines get new numbers
		for m := range saved.Sections[n].Ingredients {
			saved.Sections[n].Ingredients[m].ID = r.Sections[n].Ingredients[m].ID
		}
	}
	for n := range saved.Steps {
		saved.Steps[n].ID = r.Steps[n].ID
	}
	if !reflect.DeepEqual(saved, r) {
		t.Errorf("the form changed it:\n%+v\n%+v", saved, r)
	}

	// Once more, and with one of them in the trash.
	if got := counts(t, h, data); got != "0 2 1 0" {
		t.Errorf("again: %s", got)
	}
	if err := st.TrashRecipe(ctx, r.ID, now); err != nil {
		t.Fatal(err)
	}
	if got := counts(t, h, data); got != "0 2 1 0" || len(allRecipes(t, st)) != 2 {
		t.Errorf("with one in the trash: %s", got)
	}
}

// TestLinesWithoutAmount: if the other app says that a food has no amount, none is
// read out of its name, and nothing changes with the servings.
func TestLinesWithoutAmount(t *testing.T) {
	st := openStore(t)
	h := newTestServerWith(t, st)
	want := map[string]string{ // the food and its note, and the line on the page
		`"00 flour","note":"for dusting"`: "00 flour (for dusting)", `"80/20 ground beef"`: "80/20 ground beef", `"5-spice powder"`: "5-spice powder", `"7 Up"`: "7 Up",
		`"clove powder"`: "clove powder", `"pack choi"`: "pack choi", `"can sugar"`: "can sugar", `"flour 500 g"`: "flour 500 g", `"butter","note":"soft"`: "butter (soft)", `"salt to taste"`: "salt to taste",
	}
	foods := slices.Sorted(maps.Keys(want))
	lines := `"recipe_servings":4,"recipe_ingredient":[`
	for _, food := range foods {
		lines += `{"quantity":0,"food":` + food + `},`
	}
	lines += `{"quantity":2,"unit":{"name":"pound"},"food":"8 oz sirloin steaks"},{"note":"2 lb 8 oz beef"},{"note":"2 cups flour"}]`
	if got := counts(t, h, export(t, "a", lines)); got != "1 0 0 0" {
		t.Fatal(got)
	}
	r := allRecipes(t, st)[0]
	stored := r.Sections[0].Ingredients
	for i, food := range foods {
		if p := stored[i].Parts; p.Amount != nil || p.AmountMax != nil || p.Original != want[food] {
			t.Errorf("%s: %+v", food, p)
		}
	}
	steaks, beef, flour := stored[len(foods)], stored[len(foods)+1], stored[len(foods)+2]
	if steaks.Amount != nil || steaks.Name != "2 pound 8 oz sirloin steaks" {
		t.Errorf("steaks: %+v", steaks.Parts)
	}
	if beef.Amount == nil || beef.Unit != "g" || flour.Amount == nil || flour.Unit != "g" {
		t.Errorf("only a note is read like a typed line: %+v %+v", beef.Parts, flour.Parts)
	}
	for _, servings := range []string{"4", "8"} {
		page := regexp.MustCompile(`<[^>]*>`).ReplaceAllString(body(t, h, recipeAddress(r.ID)+"?servings="+servings, nil), "")
		page = strings.Join(strings.Fields(page), " ")
		for _, food := range foods {
			if !strings.Contains(page, want[food]) && food != `"salt to taste"` {
				t.Errorf("at %s servings the page lacks %q", servings, want[food])
			}
		}
	}
}

func TestLoadMealieInPolish(t *testing.T) {
	st := openStore(t)
	h := newTestServerOptions(t, st, func(o *Options) {
		o.Settings = openSettings(t, st, settings.Options{Start: map[settings.Key]string{settings.Language: "pl"}})
	})
	got := load(t, h, export(t, "a", `"name":"Zupa","description":"Dobra.","org_url":"Książka babci, https://e.com/zupa","recipe_servings":2.5,"rating":7,"recipe_yield":"garnek","prep_time":"5 min","perform_time":"1 godz.",
		"total_time":"65 min","tags":["Zupy"],"tools":["Garnek"],"nutrition":{"fat_content":"1"},"comments":["Pycha"],"recipe_ingredient":[{"note":"sól","substitutions":["sos"]}]`))
	wantText(t, body(t, h, "/settings?"+got.Encode(), nil), "Przepisy z aplikacji Mealie wczytane.", "przepisy: 1.", "flash-ok")
	r := allRecipes(t, st)[0]
	if r.SourceURL != "https://e.com/zupa" || r.Servings != nil || r.Rating != nil || strings.Join(r.Categories, " ") != "soup" || r.Language != "pl" {
		t.Errorf("%+v", r)
	}
	if want := `Dobra.

Składniki:
- sól

` + i18nText(t, "pl", "steps") + `:
1. Cook.

Porcje: 2.5
Ilość: garnek
Praca: 5 min
Gotowanie: 1 godz.
Czas łącznie: 65 min
Źródło: Książka babci, https://e.com/zupa
Kategorie i tagi: Zupy
Ocena: 7
Przybory: Garnek
Wartości odżywcze: fat 1
Zamienniki: sól: sos
Komentarze: Pycha`; r.Original != want {
		t.Errorf("original text:\n%s\nwant\n%s", r.Original, want)
	}
}

func i18nText(t *testing.T, lang, key string) string {
	t.Helper()
	tr, err := i18n.New(lang)
	if err != nil {
		t.Fatal(err)
	}
	return tr.T(key)
}

func TestKnownRecipes(t *testing.T) {
	ctx := context.Background()
	st := openStore(t)
	h := newTestServerWake(t, st, func() {})
	add := func(title, link string) int64 {
		id, err := st.CreateRecipe(ctx, &store.Recipe{Title: title, Language: "en", SourceURL: link}, now)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	add("Żurek", "https://e.com/zurek?utm_source=x")
	gone := add("Gone", "https://e.com/gone")
	if err := st.TrashRecipe(ctx, gone, now); err != nil {
		t.Fatal(err)
	}
	// A short link, whose post is known by another address.
	short := finished(t, st, store.NewImport{SourceURL: "https://vm.tiktok.com/x1", PageURL: "https://www.tiktok.com/@a/video/1"}, "", store.Result{Status: store.Ready, Draft: cake()})
	if _, err := st.SaveDraft(ctx, short, &store.Recipe{Title: "Post", Language: "en"}, now); err != nil {
		t.Fatal(err)
	}
	wait := func(link string) int64 {
		return finished(t, st, store.NewImport{SourceURL: link, PageURL: link}, "", store.Result{Status: store.Ready, Draft: cake()})
	}
	waits := wait("https://e.com/waits")
	link := func(s string) string { return `"org_url":"` + s + `"` }
	for name, c := range map[string]struct{ title, link string }{
		"the title of one with a link": {"zurek", ""},
		"the title of one in trash":    {"GONE", ""},
		"the link":                     {"Other", "https://E.com/zurek#a"},
		"the link of one in trash":     {"Other", "https://e.com/gone"},
		"a short link":                 {"Other", "https://vm.tiktok.com/x1?_r=1"},
		"the long link of a short one": {"Other", "https://www.tiktok.com/@a/video/1?lang=en"},
	} {
		if got := counts(t, h, export(t, "a", `"name":"`+c.title+`","org_url":"`+c.link+`"`)); got != "0 1 0 0" {
			t.Errorf("%s: %s", name, got)
		}
	}

	// With a link, the title doesn't matter. A link that only waits is not known,
	// and is closed. What is in one file is not compared with each other.
	several := export(t, "a", link("https://e.com/new?utm_medium=y")+`,"name":"Zurek"`, "b", link("https://e.com/waits"), "c", link("https://e.com/waits"), "d", "", "e", `"name":"D"`)
	if got := counts(t, h, several); got != "5 0 0 0" {
		t.Fatalf("new ones: %s", got)
	}
	if got := counts(t, h, several); got != "0 5 0 0" {
		t.Errorf("once more: %s", got)
	}
	all := allRecipes(t, st)
	first := slices.IndexFunc(all, func(r *store.Recipe) bool { return r.Title == "b" })
	if i, err := st.GetImport(ctx, waits); err != nil || i.Status != store.Saved || i.RecipeID != all[first].ID {
		t.Errorf("the link still waits: %+v %v", i, err)
	}
	if rec := do(h, "POST", "/share", url.Values{"text": {"https://e.com/new?utm_source=z"}}, nil); !strings.HasPrefix(rec.Header().Get("Location"), "/review?existing=") {
		t.Errorf("sharing it later: %q", rec.Header().Get("Location"))
	}

	// Gone from the trash for good: it can come back.
	if _, err := st.PurgeTrash(ctx, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := counts(t, h, export(t, "a", link("https://e.com/gone"))); got != "1 0 0 0" {
		t.Errorf("after the trash was emptied: %s", got)
	}
}

// TestMomentsInTwoDogears: a copy tells recipes apart only by the moment they were
// made. None may be skipped, and none doubled.
func TestMomentsInTwoDogears(t *testing.T) {
	same := export(t, "a", `"date_added":"2024-05-01"`, "b", `"date_added":"2024-05-01"`, "c", `"created_at":"2024-05-01T10:00:00Z"`, "d", `"created_at":"2024-05-01T10:00:00Z"`)
	other := export(t, "e", `"date_added":"2024-05-01"`, "f", `"date_added":"2024-05-01"`, "g", `"created_at":"2024-05-01T10:00:00Z"`)
	first, second := newTestServer(t), newTestServer(t)
	for _, h := range []http.Handler{first, second} {
		if got := counts(t, h, same); got != "4 0 0 0" {
			t.Fatal(got)
		}
	}
	if got := counts(t, first, other); got != "3 0 0 0" {
		t.Fatal(got)
	}
	zipped := func(h http.Handler) string { return do(h, "GET", "/export", nil, nil).Body.String() }
	wantCounts(t, load(t, second, zipped(first)), "3", "0", "4")
	wantCounts(t, load(t, first, zipped(second)), "0", "0", "7")
}

// saver counts the pictures that are stored, and fails or waits if a test wants it.
type saver struct {
	Pictures
	saved  int
	before func() error
}

func (s *saver) Save(data []byte) (string, error) {
	if s.before != nil {
		if err := s.before(); err != nil {
			return "", err
		}
	}
	s.saved++
	return s.Pictures.Save(data)
}

// failing is a store whose database fails at the last recipe.
type failing struct {
	*store.Store
	before func()
}

func (f *failing) AddRecipes(ctx context.Context, recipes []store.Recipe, now time.Time) (int, error) {
	if f.before != nil {
		f.before()
		return f.Store.AddRecipes(ctx, recipes, now)
	}
	// A category can't be there twice.
	return f.Store.AddRecipes(ctx, append(slices.Clone(recipes), store.Recipe{Title: "x", Language: "en", Categories: []string{"soup", "soup"}}), now)
}

// noRoom is a videos folder on a disk that fills up.
type noRoom struct {
	Videos
	after int
}

func (n *noRoom) Room(size int64) error {
	if n.after--; n.after < 0 {
		return video.ErrNoSpace
	}
	return n.Videos.Room(size)
}

func TestLoadedPictures(t *testing.T) {
	st := openStore(t)
	var pictures *saver
	h := newTestServerOptions(t, st, func(o *Options) {
		pictures = &saver{Pictures: o.Pictures}
		o.Pictures = pictures
	})
	files := []string{}
	for slug, data := range map[string]string{"good": photo(t), "broken": "GIF89a", "large": photo(t) + strings.Repeat("\x00", maxUpload), "none": ""} {
		files = append(files, "recipes/"+slug+"/"+slug+".json", mealieRecipe(slug, ""))
		if data != "" {
			files = append(files, "recipes/"+slug+"/images/original.webp", data)
		}
	}
	data := packInOrder(t, files...)
	if got := counts(t, h, data); got != "4 0 0 2" {
		t.Error(got)
	}
	for _, r := range allRecipes(t, st) {
		if (r.Cover != "") != (r.Title == "good") {
			t.Errorf("%s: %q", r.Title, r.Cover)
		}
	}
	pictures.saved = 0
	if got := counts(t, h, data); got != "0 4 0 0" || pictures.saved != 0 {
		t.Errorf("again: %s, %d pictures", got, pictures.saved)
	}
}

// TestDamagedPicture: a picture that ends in the middle costs neither its recipe nor
// the next one.
func TestDamagedPicture(t *testing.T) {
	st := openStore(t)
	var log bytes.Buffer
	h := newTestServerOptions(t, st, func(o *Options) { o.Logger = slog.New(slog.NewTextHandler(&log, nil)) })
	whole := base64.StdEncoding.EncodeToString([]byte(photo(t)))
	recipe := func(title, picture string) string {
		return paprikaFile(t, map[string]any{"name": title, "ingredients": "salt", "directions": "Mix.", "photo_data": picture})
	}
	q := load(t, h, packInOrder(t, "a.paprikarecipe", recipe("damaged", whole[:40]+"*"+whole[40:]), "b.paprikarecipe", recipe("whole", whole)))
	if q.Get("loaded") != "2" || q.Get("unread") != "0" || q.Get("broken") != "1" || !strings.Contains(log.String(), "a picture from another app is damaged") {
		t.Errorf("%v, log %s", q, &log)
	}
	for _, r := range allRecipes(t, st) {
		if (r.Cover != "") != (r.Title == "whole") {
			t.Errorf("%s: %q", r.Title, r.Cover)
		}
	}
}

// smallDisk takes only a few bytes as one file, as the real one takes 1 GB.
type smallDisk struct{ Videos }

func (s smallDisk) Temp(r io.Reader, _ int64) (*os.File, int64, error) { return s.Videos.Temp(r, 10) }

// TestFilesThatDoNotArrive: one that is too large or breaks off adds nothing, and the
// next one can be loaded.
func TestFilesThatDoNotArrive(t *testing.T) {
	st := openStore(t)
	set := openSettings(t, st, settings.Options{})
	h := newTestServerOptions(t, st, func(o *Options) { o.Settings = set })
	kind, data := form(t, "copy", export(t, "a", ""))

	small := newTestServerOptions(t, st, func(o *Options) { o.Settings, o.Videos = set, smallDisk{o.Videos} })
	for name, c := range map[string]struct {
		h      http.Handler
		length int64
	}{"the size says so": {h, maxCopy + formRoom + 1}, "no size": {small, -1}} {
		for _, accept := range []string{"text/plain", ""} {
			req := httptest.NewRequest("POST", "/settings/copy", bytes.NewReader(data))
			req.Host, req.ContentLength = domain, c.length
			req.Header.Set("Content-Type", kind)
			req.Header.Set("Accept", accept)
			rec := httptest.NewRecorder()
			c.h.ServeHTTP(rec, req)
			if rec.Code != http.StatusRequestEntityTooLarge || !strings.Contains(rec.Body.String(), "too large. Dogear takes files of up to 1 GB") || strings.Contains(rec.Body.String(), "<main") != (accept == "") {
				t.Errorf("%s: %d %.200s", name, rec.Code, rec.Body)
			}
		}
	}

	s := httptest.NewServer(h)
	conn, err := net.Dial("tcp", s.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fmt.Fprintf(conn, "POST /settings/copy HTTP/1.1\r\nHost: %s\r\nContent-Type: %s\r\nContent-Length: %d\r\n\r\n%s", domain, kind, len(data), data[:len(data)/2])
	_ = conn.Close()
	s.Close() // waits until the request has ended

	if n := len(allRecipes(t, st)); n != 0 {
		t.Errorf("%d recipes were added", n)
	}
	if got := counts(t, h, export(t, "a", "")); got != "1 0 0 0" {
		t.Errorf("afterwards: %s", got)
	}
}

// TestLoadAllOrNothing: whatever fails, no recipe is there and links still wait.
func TestLoadAllOrNothing(t *testing.T) {
	ctx := context.Background()
	var files []string
	for _, slug := range []string{"a", "b", "c"} {
		files = append(files, "recipes/"+slug+"/"+slug+".json", mealieRecipe(slug, `"org_url":"https://e.com/`+slug+`"`), "recipes/"+slug+"/images/original.png", photo(t))
	}
	data := packInOrder(t, files...)
	for name, c := range map[string]struct {
		change func(*Options, *store.Store)
		code   int
		want   string
	}{
		"pictures": {func(o *Options, _ *store.Store) {
			o.Pictures = &saver{Pictures: o.Pictures, before: func() error { return errors.New("disk is gone") }}
		}, 500, "Loading did not work. Nothing was added."},
		"room":     {func(o *Options, _ *store.Store) { o.Videos = &noRoom{o.Videos, 3} }, 507, "not enough free disk space. Nothing"},
		"database": {func(o *Options, st *store.Store) { o.Store = &failing{Store: st} }, 500, "Loading did not work. Nothing was added."},
	} {
		st := openStore(t)
		waits := finished(t, st, store.NewImport{SourceURL: "https://e.com/a", PageURL: "https://e.com/a"}, "", store.Result{Status: store.Ready, Draft: cake()})
		set := openSettings(t, st, settings.Options{})
		h := newTestServerOptions(t, st, func(o *Options) { o.Settings = set; c.change(o, st) })
		if rec := send(t, h, "/settings/copy", "copy", data, script); rec.Code != c.code || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
		if n := len(allRecipes(t, st)); n != 0 {
			t.Errorf("%s: %d recipes were added", name, n)
		}
		if i, err := st.GetImport(ctx, waits); err != nil || i.Status != store.Ready {
			t.Errorf("%s: %+v %v", name, i, err)
		}
	}
}

func TestBadFilesOfOtherApps(t *testing.T) {
	st := openStore(t)
	var log bytes.Buffer
	h := newTestServerOptions(t, st, func(o *Options) { o.Logger = slog.New(slog.NewTextHandler(&log, nil)) })
	var many []string
	for i := range 2001 {
		many = append(many, fmt.Sprint(i), "")
	}
	for name, c := range map[string]struct {
		data, want string
		code       int
	}{
		"backup":      {packInOrder(t, "database.json", `{"SECRET":1}`, "data/.secret", "SECRET"), "full backup of Mealie", 422},
		"all damaged": {packInOrder(t, "recipes/a/a.json", "{"), "an export that Dogear knows, or the file is damaged", 422},
		"all empty":   {export(t, "a", `"name":"\u200b"`), "an export that Dogear knows, or the file is damaged", 422},
		"too many":    {export(t, many...), "more than Dogear can load in one go", 422},
	} {
		for _, headers := range []map[string]string{script, nil} {
			rec := send(t, h, "/settings/copy", "copy", c.data, headers)
			if rec.Code != c.code || !strings.Contains(rec.Body.String(), c.want) || strings.Contains(rec.Body.String(), "<main") != (headers == nil) {
				t.Errorf("%s: %d %.300s", name, rec.Code, rec.Body)
			}
		}
	}
	if rec := send(t, h, "/settings/copy", "copy", export(t, "a", ""), map[string]string{"Sec-Fetch-Site": "cross-site"}); rec.Code != http.StatusForbidden {
		t.Errorf("from another website: %d", rec.Code)
	}
	if n := len(allRecipes(t, st)); n != 0 || strings.Contains(log.String(), "SECRET") {
		t.Errorf("%d recipes, log %s", n, &log)
	}

	// The log names what is missing, but not too much of it.
	log.Reset()
	var some []string
	for i := range 30 {
		some = append(some, fmt.Sprintf("bad-%d", i), `"name":"SECRET","recipe_ingredient":"SECRET"`, fmt.Sprintf("odd-%d", i), `"rating":"SECRET","nutrition":{"calories":{"a":"SECRET"}}`)
	}
	if got := counts(t, h, export(t, some...)); got != "30 0 30 0" {
		t.Error(got)
	}
	text := log.String()
	for want, n := range map[string]int{"recipes/bad-": 20, "bad-0.json": 1, "field=rating recipes=30": 1, "field=nutrition.calories recipes=30": 1, "field=": 2, "SECRET": 0, "app=mealie recipes=30": 1} {
		if got := strings.Count(text, want); got != n {
			t.Errorf("%q is %d times in the log, want %d:\n%s", want, got, n, text)
		}
	}
}

// TestTwoLoads: the second one is refused while the first one still works, and the
// first one goes on without its browser.
func TestTwoLoads(t *testing.T) {
	st := openStore(t)
	reached, goOn := make(chan struct{}), make(chan struct{})
	set := openSettings(t, st, settings.Options{})
	h := newTestServerOptions(t, st, func(o *Options) {
		o.Settings, o.Store = set, &failing{Store: st, before: func() { close(reached); <-goOn }}
	})
	kind, data := form(t, "copy", export(t, "a", ""))
	ctx, leave := context.WithCancel(context.Background())
	req := httptest.NewRequestWithContext(ctx, "POST", "/settings/copy", bytes.NewReader(data))
	req.Host = domain
	req.Header.Set("Content-Type", kind)
	done := make(chan struct{})
	go func() {
		h.ServeHTTP(httptest.NewRecorder(), req)
		close(done)
	}()
	<-reached
	if rec := send(t, h, "/settings/copy", "copy", export(t, "b", ""), script); rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "Another file is being loaded") {
		t.Errorf("a second one: %d %s", rec.Code, rec.Body)
	}
	leave()
	close(goOn)
	<-done
	if n := len(allRecipes(t, st)); n != 1 {
		t.Errorf("%d recipes after the browser went away", n)
	}
}

// TestSlowLoad: a load ends by itself before the browser gives up.
func TestSlowLoad(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := openStore(t)
		h := newTestServerOptions(t, st, func(o *Options) {
			o.Pictures = &saver{Pictures: o.Pictures, before: func() error { time.Sleep(20 * time.Minute); return nil }}
		})
		var files []string
		for _, slug := range []string{"a", "b", "c", "d"} {
			files = append(files, "recipes/"+slug+"/"+slug+".json", mealieRecipe(slug, ""), "recipes/"+slug+"/images/original.png", photo(t))
		}
		if rec := send(t, h, "/settings/copy", "copy", packInOrder(t, files...), script); rec.Code != 422 || !strings.Contains(rec.Body.String(), "in one go") {
			t.Errorf("%d %s", rec.Code, rec.Body)
		}
		if n := len(allRecipes(t, st)); n != 0 {
			t.Errorf("%d recipes", n)
		}
		if got := counts(t, h, packInOrder(t, files[:8]...)); got != "2 0 0 0" {
			t.Error(got)
		}
	})
}

func TestLongRecipes(t *testing.T) {
	ctx := context.Background()
	st := openStore(t)
	h := newTestServerWith(t, st)
	word := strings.Repeat("ż", 99) + " "
	long := strings.Repeat(word, 25) + "\\n" + strings.Repeat(word, 45) // 7,000 characters
	name, note := strings.Repeat("n", 250), strings.Repeat("o", 6000)
	steps := func(n int) string {
		return `"recipe_instructions":["` + strings.TrimSuffix(strings.Repeat(strings.Repeat("ż", 100)+`","`, n), `,"`) + `]`
	}
	// Each step takes 660 bytes in the form.
	got := counts(t, h, export(t, "a", `"name":"`+name+`","notes":["`+note+`"],"recipe_ingredient":["`+strings.Repeat("i", 400)+`"],"recipe_instructions":["`+long+`","`+strings.Repeat("x", 3001)+`"]`,
		"fits", steps(90), "form", steps(91), "original", `"description":"`+strings.Repeat("d", 100_000)+`"`))
	if got != "2 0 2 0" {
		t.Fatal(got)
	}
	all := allRecipes(t, st)
	r := all[0]
	if r.Title != name[:200] || !strings.HasPrefix(r.Original, name+"\n\nIngredients:") || r.Notes != note[:5000] || !strings.HasSuffix(r.Original, "\nNotes: "+note) ||
		len(r.Sections[0].Ingredients[0].Name) != 300 || !strings.Contains(r.Original, "- "+strings.Repeat("i", 400)+"\n") {
		t.Errorf("%+v", r)
	}
	var texts, lengths []string
	for _, step := range r.Steps {
		texts, lengths = append(texts, step.Text), append(lengths, fmt.Sprint(len([]rune(step.Text))))
	}
	if strings.Join(lengths, " ") != "2499 2999 1499 3000 1" || strings.Join(strings.Fields(strings.Join(texts[:3], " ")), " ") != strings.TrimSpace(strings.ReplaceAll(long, "\\n", "")) {
		t.Errorf("steps of %s characters", lengths)
	}
	// One that just fits can be changed.
	at := recipeAddress(all[1].ID)
	f := fields(body(t, h, at+"/edit", nil))
	f.Set("title", "changed")
	if n := len(f.Encode()); n < maxForm-5000 || n > maxBody {
		t.Errorf("the form has %d bytes", n)
	}
	mustSave(t, h, at, f)
	if r, err := st.GetRecipe(ctx, all[1].ID); err != nil || r.Title != "changed" || len(r.Steps) != 90 {
		t.Errorf("%+v %v", r, err)
	}
}

func TestTidy(t *testing.T) {
	r := &otherapps.Recipe{Title: " a\x00\u202e\tb ", Labels: []string{"\u200b"}, Sections: []otherapps.Section{{Name: "\u200b"}, {Name: "x", Lines: []otherapps.Line{{Text: "\u200b"}, {Text: "1 a"}}}, {Name: "\ufeff", Lines: []otherapps.Line{{Text: "2 b", AsWritten: true}}}, {Name: "y"}},
		Steps: []otherapps.Step{{Title: "\u200b", Text: "\r"}, {Text: "a\rb\r\nc\xff"}}}
	tidy(r)
	if got := fmt.Sprintf("%q %q %v %q", r.Title, r.Labels, r.Sections, r.Steps); got != `"a b" [""] [{x [{1 a false} {2 b true}] 0} {y [] 0}] [{"" "a\nb\nc"}]` {
		t.Error(got)
	}
}

// TestLoadedMessage: an address can't make the page say anything of its own.
func TestLoadedMessage(t *testing.T) {
	h := newTestServer(t)
	page := body(t, h, "/settings?app=EVIL&loaded=EVIL&known=EVIL&unread=EVIL&broken=EVIL&links=EVIL", nil)
	if strings.Contains(page, "EVIL") {
		t.Error("the address is on the page")
	}
	page = body(t, h, "/settings?app=mealie&loaded=3&known=2&unread=0&broken=0&links=0", nil)
	wantText(t, page, "flash-ok", "Recipes from Mealie loaded. New recipes: 3. Already here: 2.<")
}

// TestLoadErrorsFitTheScript: app.js shows only texts below 300 characters. What is
// longer could be the page of a proxy.
func TestLoadErrorsFitTheScript(t *testing.T) {
	for _, lang := range i18n.Languages() {
		for _, name := range []string{"file", "mealie", "newer", "large", "much", "space", "none", "failed", "busy"} {
			if text := i18nText(t, lang, "error_copy_"+name); len([]rune(text)) >= 300 || strings.HasPrefix(text, "error_") {
				t.Errorf("%s %s: %q", lang, name, text)
			}
		}
	}
}
