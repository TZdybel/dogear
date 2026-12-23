package server

import (
	"io/fs"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/TZdybel/dogear/internal/i18n"
	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/lang"
	"github.com/TZdybel/dogear/internal/store"
)

// TestLunch: English offers lunch next to dinner. Polish has one word for both,
// but a recipe that has lunch must not lose it there.
func TestLunch(t *testing.T) {
	const lunch, dinner = `name="category" value="lunch"`, `name="category" value="dinner"`
	h := newTestServer(t)
	wantText(t, body(t, h, "/recipes/new", nil), lunch, dinner, "<span>Lunch</span>", "<span>Dinner</span>")
	at := mustSave(t, h, "/recipes", url.Values{"title": {"Toast"}, "category": {"lunch"}})
	wantText(t, body(t, h, at, nil), "tone-lunch")

	change(t, h, url.Values{"language": {"pl"}}, "language")
	if page := body(t, h, "/recipes/new", nil); strings.Contains(page, lunch) || !strings.Contains(page, dinner) {
		t.Error("a new recipe in Polish: lunch is offered, or dinner is not")
	}
	wantText(t, body(t, h, at+"/edit", nil), lunch+" checked")
	wantText(t, body(t, h, "/?category=lunch", nil), "Toast")
}

// TestInterfaceOnly: a file with interface text is enough to choose a language.
// Without a folder of recipe words for it, new recipes are in English.
func TestInterfaceOnly(t *testing.T) {
	const code = "en-x-interface" // for private use, so nobody adds a folder for it
	if lang.Get(code) != nil {
		t.Fatalf("%s has recipes, choose another language for this test", code)
	}
	english, err := fs.ReadFile(i18n.Files, "locales/en.toml")
	if err != nil {
		t.Fatal(err)
	}
	real := i18n.Files
	t.Cleanup(func() { i18n.Files = real })
	i18n.Files = fstest.MapFS{
		"locales/en.toml":             {Data: english},
		"locales/en-x-interface.toml": {Data: []byte("language_name = \"Deutsch\"\nsave = \"Speichern\"\n")},
	}
	st := openStore(t)
	h := newTestServerWith(t, st)
	wantText(t, body(t, h, "/settings", nil), `value="en-x-interface"><span lang="en-x-interface">Deutsch</span>`)
	wantText(t, body(t, h, "/settings", nil), "New recipes are in this language too")
	change(t, h, url.Values{"language": {code}}, "language")
	wantText(t, body(t, h, "/settings", nil), "so new ones are in English")
	wantText(t, body(t, h, "/recipes/new", nil), `<html lang="en-x-interface"`, "Speichern", "Ingredients", `value="lunch"`)

	for line, shown := range map[string]string{"2 tablespoons butter": "tbsp", "Butter": "Butter"} {
		at := mustSave(t, h, "/recipes", url.Values{"title": {"Toast"}, "row_kind": {"ingredient"}, "row_id": {""}, "row_text": {line}})
		id, err := strconv.ParseInt(strings.TrimPrefix(at, "/recipes/"), 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		r, err := st.GetRecipe(t.Context(), id)
		if err != nil || r.Language != "en" {
			t.Errorf("%q: stored as %q, %v", line, r.Language, err)
		}
		wantText(t, body(t, h, at, nil), shown)
	}

	// Another version of Dogear can know more recipe languages. A recipe that it
	// left in the database is shown with English words, and one from its copy is
	// stored as English.
	two := 2.0
	id, err := st.CreateRecipe(t.Context(), &store.Recipe{Title: "Kuchen", Language: code, Sections: []store.Section{{Ingredients: []store.Ingredient{
		{Parts: ingredient.Parts{Amount: &two, Unit: "tbsp", NameAfterAmount: "Butter", Original: "2 EL Butter"}}}}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	wantText(t, body(t, h, recipeAddress(id), nil), "2\u00a0tbsp")

	backup := do(h, "GET", "/export", nil, nil).Body.String()
	st = openStore(t)
	h = newTestServerWith(t, st)
	change(t, h, url.Values{"language": {code}}, "language")
	load(t, h, backup)
	cards, err := st.ListCards(t.Context())
	at := slices.IndexFunc(cards, func(c store.Card) bool { return c.Title == "Kuchen" })
	if err != nil || at < 0 {
		t.Fatalf("the copy was not loaded: %v %+v", err, cards)
	}
	if r, err := st.GetRecipe(t.Context(), cards[at].ID); err != nil || r.Language != "en" {
		t.Errorf("the copy is stored as %+v, %v", r, err)
	}
}
