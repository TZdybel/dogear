package server

import (
	"io/fs"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/TZdybel/dogear/internal/i18n"
	"github.com/TZdybel/dogear/internal/lang"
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
	const code = "de"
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
		"locales/en.toml": {Data: english},
		"locales/de.toml": {Data: []byte("language_name = \"Deutsch\"\nsave = \"Speichern\"\n")},
	}
	st := openStore(t)
	h := newTestServerWith(t, st)
	wantText(t, body(t, h, "/settings", nil), `value="de"><span lang="de">Deutsch</span>`)
	change(t, h, url.Values{"language": {code}}, "language")
	wantText(t, body(t, h, "/recipes/new", nil), `<html lang="de"`, "Speichern", "Ingredients", `value="lunch"`)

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
}
