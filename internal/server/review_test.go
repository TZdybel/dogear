package server

import (
	"context"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/store"
)

var now = time.Date(2026, 12, 18, 11, 30, 0, 0, time.UTC)

func ptr[T any](v T) *T { return &v }

func openStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "dogear.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

// finished adds an import that ended like this.
func finished(t *testing.T, st *store.Store, n store.NewImport, text string, r store.Result) int64 {
	t.Helper()
	ctx := context.Background()
	id, _, err := st.AddImport(ctx, n, now)
	if err != nil {
		t.Fatal(err)
	}
	i, err := st.ClaimImport(ctx, now)
	if err != nil || i == nil || i.ID != id {
		t.Fatalf("claim: %+v %v", i, err)
	}
	i.SourceText, i.PageURL, i.Author = text, n.PageURL, "ola"
	if err := st.SaveImportSource(ctx, i); err != nil {
		t.Fatal(err)
	}
	if err := st.FinishImport(ctx, id, r); err != nil {
		t.Fatal(err)
	}
	return id
}

func cake() *store.Draft {
	return &store.Draft{Recipe: store.Recipe{
		Title: "Ciasto <b>", Language: "pl", Categories: []string{"baking"}, Calories: "300 kcal",
		Sections: []store.Section{{Ingredients: []store.Ingredient{
			{Parts: ingredient.Parts{Amount: ptr(200.0), Unit: "g", Name: "mąka", NameAfterAmount: "mąki", Original: "flour 200 g"}, Source: store.Stated},
			{Parts: ingredient.Parts{Amount: ptr(100.0), Unit: "g", Name: "cukier", NameAfterAmount: "cukru", Original: "sugar"}, Source: store.Guessed},
			{Parts: ingredient.Parts{Amount: ptr(2.0), Name: "jajko", NameAfterAmount: "jajka", Original: "eggs"}, Source: store.Guessed},
			{Parts: ingredient.Parts{Amount: ptr(50.0), Unit: "g", Name: "masło", NameAfterAmount: "masła", Original: "butter"}, Source: store.Guessed},
		}}},
		Steps: []store.Step{{Text: "Wymieszaj."}, {Text: "Upiecz.", Guessed: true}, {Text: "Ostudź.", Guessed: true}},
	}}
}

// fields reads the form as a browser would send it.
func fields(page string) url.Values {
	f := url.Values{}
	page, _, _ = strings.Cut(page, "</form>")
	for _, m := range regexp.MustCompile(`<input type="hidden" name="(\w+)" value="([^"]*)"|<textarea name="(\w+)"[^>]*>([^<]*)</textarea>|<input name="(\w+)"[^>]*? value="([^"]*)"`).FindAllStringSubmatch(page, -1) {
		unescape := strings.NewReplacer("&lt;", "<", "&gt;", ">", "&#34;", `"`, "&amp;", "&", "&#39;", "'").Replace
		for n := 1; n < 6; n += 2 {
			if m[n] != "" {
				f.Add(m[n], unescape(m[n+1]))
			}
		}
	}
	return f
}

func TestGuessMarks(t *testing.T) {
	ctx := context.Background()
	st := openStore(t)
	h := newTestServerWith(t, st)
	id := finished(t, st, store.NewImport{SourceURL: "https://e.com/ciasto", PageURL: "https://e.com/ciasto"}, "flour 200 g,\nsugar <i>", store.Result{Status: store.Ready, Draft: cake()})
	at := importAddress(id)
	if home := body(t, h, "/", nil); strings.Contains(home, "Ciasto") {
		t.Fatal("a draft is in the cookbook")
	}
	page := body(t, h, at, nil)
	wantText(t, page, "Ciasto &lt;b&gt;", "sugar &lt;i&gt;", `name="agreed" value="2"`, `name="agreed_step" value="6"`)
	if n := strings.Count(page, `class="mark"`); n != 5 {
		t.Errorf("%d marks, want 5", n)
	}

	// The second line is confirmed, the third changed, the fourth untouched;
	// the first step of the two guesses is confirmed.
	f := fields(page)
	f["agreed"], f["agreed_step"] = []string{"2"}, []string{"6"}
	f["row_text"][2] = "3 jajka"
	// First with a mistake: nothing may be lost on the way.
	f.Set("servings", "many")
	rec := do(h, "POST", at, f, nil)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad number: %d", rec.Code)
	}
	if n := strings.Count(rec.Body.String(), `class="mark"`); n != 2 {
		t.Errorf("after an error: %d marks, want 2", n)
	}
	f = fields(rec.Body.String())
	f.Set("servings", "8")
	recipeAt := mustSave(t, h, at, f)

	r, err := st.GetRecipe(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	got := r.Sections[0].Ingredients
	for n, want := range []store.AmountSource{store.Stated, store.Confirmed, "", store.Guessed} {
		if got[n].Source != want {
			t.Errorf("ingredient %d: source %q, want %q", n+1, got[n].Source, want)
		}
	}
	if got[2].Name != "jajko" || *got[2].Amount != 3 || got[0].Original != "flour 200 g" {
		t.Errorf("parts lost: %+v %+v", got[2].Parts, got[0].Parts)
	}
	if r.Steps[0].Guessed || r.Steps[1].Guessed || !r.Steps[2].Guessed {
		t.Errorf("steps: %+v", r.Steps)
	}
	if r.Author != "ola" || r.Calories != "300 kcal" || !strings.Contains(r.Original, "sugar <i>") || r.SourceURL != "https://e.com/ciasto" || r.Language != "pl" {
		t.Errorf("recipe: %+v", r)
	}

	page = body(t, h, recipeAt, nil)
	wantText(t, page, "<span class=\"guess\"><b>~50\u00a0g</b> masła</span> <small class=\"muted\">(guessed)</small>", "<b>100\u00a0g</b> cukru</li>", `<span class="guess">Ostudź.</span>`, "300 kcal", "sugar &lt;i&gt;")
	// Editing the saved recipe treats marks the same way.
	page = body(t, h, recipeAt+"/edit", nil)
	if n := strings.Count(page, `class="mark"`); n != 2 {
		t.Errorf("edit form: %d marks, want 2", n)
	}
	mustSave(t, h, recipeAt, fields(page))
	if page = body(t, h, recipeAt, nil); strings.Count(page, "(guessed)") != 2 || !strings.Contains(page, "sugar &lt;i&gt;") {
		t.Error("saving an untouched form changed the marks or the original text")
	}

	// The draft is gone, and can't be saved a second time.
	if rec := do(h, "GET", at, nil, nil); rec.Header().Get("Location") != recipeAt {
		t.Errorf("saved draft: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	rec = do(h, "POST", at, f, nil)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("saved twice: %d", rec.Code)
	}
	wantText(t, rec.Body.String(), "Someone else has just saved this draft")
	if cards, _ := st.ListCards(ctx); len(cards) != 1 {
		t.Errorf("%d recipes", len(cards))
	}
}

func TestReviewList(t *testing.T) {
	st := openStore(t)
	woken := 0
	h := newTestServerWake(t, st, func() { woken++ })
	incomplete := cake()
	incomplete.Missing = []string{"steps", "time"}
	incomplete.Where = map[string][]string{"time": {"redukowanie sosu", "<b>"}}
	video := finished(t, st, store.NewImport{SourceURL: "https://www.tiktok.com/@a/video/1"}, "2 eggs and some more text", store.Result{Status: store.NeedsVideo, Draft: incomplete})
	none := finished(t, st, store.NewImport{Text: "nothing"}, "nothing", store.Result{Status: store.NoRecipe, Draft: &store.Draft{Recipe: store.Recipe{Title: "Obiad"}}})
	failed := finished(t, st, store.NewImport{SourceURL: "https://www.tiktok.com/@a/video/2"}, "", store.Result{Status: store.Failed, Reason: "login"})
	page := body(t, h, "/review", nil)
	wantText(t, page, "Missing: steps, time (redukowanie sosu, &lt;b&gt;).", "No recipe found.", "only after logging in",
		`action="/review/3/import"`, `href="/review/1/text"`, `class="badge">3<`, "Pasted text")

	// Every failed link has pasted text as a way out, and keeps the link.
	text := body(t, h, importAddress(video)+"/text", nil)
	wantText(t, text, "2 eggs and some more text", "https://www.tiktok.com/@a/video/1")
	rec := do(h, "POST", importAddress(video)+"/text", url.Values{"text": {"short"}}, nil)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("short text: %d", rec.Code)
	}
	rec = do(h, "POST", importAddress(video)+"/text", url.Values{"text": {strings.Repeat("2 eggs, bake for an hour. ", 5)}}, nil)
	if rec.Header().Get("Location") != "/review?started=1" || woken != 1 {
		t.Errorf("text: %d %s, woken %d times", rec.Code, rec.Header().Get("Location"), woken)
	}
	if i, _ := st.GetImport(context.Background(), video); !i.Pasted || i.Status != store.Queued || i.SourceURL == "" {
		t.Errorf("after pasting: %+v", i)
	}

	// An idea needs only its name.
	mustSave(t, h, importAddress(none), fields(body(t, h, importAddress(none), nil)))

	do(h, "POST", importAddress(failed)+"/remove", nil, nil)
	page = body(t, h, "/review?removed=3", nil)
	wantText(t, page, `action="/review/3/restore"`)
	if strings.Contains(page, "video/2") {
		t.Error("a removed link is still shown")
	}
	do(h, "POST", importAddress(failed)+"/restore", nil, nil)
	wantText(t, body(t, h, "/review", htmx), "video/2")
	if fragment := body(t, h, "/review", htmx); strings.Contains(fragment, "<html") || strings.Contains(fragment, `class="tabs"`) {
		t.Error("htmx got the whole page")
	}
	for _, path := range []string{"/review/99", "/review/x", "/review/99/text"} {
		if rec := do(h, "GET", path, nil, nil); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s: %d", path, rec.Code)
		}
	}
}

func TestAddLinkOrText(t *testing.T) {
	recipe := "Naleśniki\n2 jajka\n250 ml mleka\n200 g mąki\nSmaż na patelni."
	for name, c := range map[string]struct {
		path, typed string
		text        bool
		url         string
	}{
		"link":              {"/links", "https://e.com/a?utm_source=x", false, "https://e.com/a?utm_source=x"},
		"link in sentence":  {"/links", "Zobacz ten film! https://vm.tiktok.com/a/ #przepis", false, "https://vm.tiktok.com/a/"},
		"recipe":            {"/links", recipe, true, ""},
		"recipe with link":  {"/links", recipe + "\nhttps://e.com/a", true, "https://e.com/a"},
		"shared recipe":     {"/share", recipe, true, ""},
		"shared with words": {"/share", recipe + "\nhttps://e.com/a", false, "https://e.com/a"},
	} {
		t.Run(name, func(t *testing.T) {
			st := openStore(t)
			h := newTestServerWake(t, st, func() {})
			rec := do(h, "POST", c.path, url.Values{"link": {c.typed}, "text": {c.typed}}, nil)
			if rec.Header().Get("Location") != "/review?added=1" {
				t.Fatalf("%d %s", rec.Code, rec.Header().Get("Location"))
			}
			if i, _ := st.GetImport(context.Background(), 1); i.Pasted != c.text || i.SourceURL != c.url || i.Status != store.Queued {
				t.Errorf("stored as %+v", i)
			}
		})
	}
	h := newTestServerWake(t, openStore(t), func() {})
	for _, typed := range []string{"", "hello", strings.Repeat("mąka ", 2001)} {
		if rec := do(h, "POST", "/links", url.Values{"link": {typed}}, nil); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%.10q: %d", typed, rec.Code)
		}
	}
}

// TestWithoutKey: links are kept, and nothing pretends to start.
func TestWithoutKey(t *testing.T) {
	st := openStore(t)
	h := newTestServerWith(t, st)
	do(h, "POST", "/share", url.Values{"text": {"https://e.com/a"}}, nil)
	page := body(t, h, "/review", nil)
	wantText(t, page, "set the Gemini API key", `href="/review/1"`)
	if strings.Contains(page, "/import") || strings.Contains(page, "/text") {
		t.Error("an import is offered without a key")
	}
	do(h, "POST", "/review/1/import", nil, nil)
	if i, _ := st.GetImport(context.Background(), 1); i.Status != store.Received {
		t.Errorf("status %s", i.Status)
	}
}
