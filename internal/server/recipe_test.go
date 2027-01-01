package server

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/jpeg"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/TZdybel/dogear/internal/picture"
	"github.com/TZdybel/dogear/internal/store"
)

var htmx = map[string]string{"HX-Request": "true"}

// lines builds the three parallel fields of the ingredient rows. "# Name"
// is a section.
func lines(f url.Values, texts ...string) url.Values {
	for _, text := range texts {
		kind := "ingredient"
		if name, ok := strings.CutPrefix(text, "# "); ok {
			kind, text = "section", name
		}
		f.Add("row_kind", kind)
		f.Add("row_id", "")
		f.Add("row_text", text)
	}
	return f
}

func mustSave(t *testing.T, h http.Handler, path string, f url.Values) string {
	t.Helper()
	rec := do(h, "POST", path, f, nil)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("POST %s: %d %s", path, rec.Code, rec.Body.String())
	}
	return strings.TrimSuffix(rec.Header().Get("Location"), "?saved=1")
}

func body(t *testing.T, h http.Handler, path string, headers map[string]string) string {
	t.Helper()
	rec := do(h, "GET", path, nil, headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s: %d", path, rec.Code)
	}
	return rec.Body.String()
}

func wantText(t *testing.T, page string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(page, w) {
			t.Errorf("page lacks %q", w)
		}
	}
}

func TestOnlyTitleRequired(t *testing.T) {
	h := newTestServer(t)
	at := mustSave(t, h, "/recipes", url.Values{"title": {"  Toast  "}})
	wantText(t, body(t, h, at, nil), "<h1>Toast</h1>")

	rec := do(h, "POST", "/recipes", lines(url.Values{"title": {" "}, "step": {"Keep me"}}, "2 eggs"), nil)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("no title: %d", rec.Code)
	}
	wantText(t, rec.Body.String(), "Give the recipe a name.", "Keep me", "2 eggs")
}

func TestRecipeShownAndEdited(t *testing.T) {
	h := newTestServer(t)
	f := lines(url.Values{
		"title": {"Goulash <script>"}, "category": {"soup", "dinner", "nonsense"}, "servings": {"4"}, "prep": {"20"}, "cook": {"90"},
		"step": {"Brown the meat.", "  ", "Simmer."}, "source_url": {"https://www.example.com/goulash"},
	}, "600 g pork", "", "salt to taste", "# Sauce", "2 tablespoons paprika")
	at := mustSave(t, h, "/recipes", f)
	page := body(t, h, at, nil)
	wantText(t, page, "Goulash &lt;script&gt;", "Category</dt><dd>Dinner, soup</dd>", `<output aria-live="polite">4 servings</output>`, "<dd>20 min</dd>", "<dd>1 h 30 min</dd>",
		"<b>600\u00a0g</b> pork", "salt <b>to taste</b>", "<h3>Sauce</h3>", "<b>2\u00a0tbsp</b> paprika",
		"<li><p>Brown the meat.</p></li><li><p>Simmer.</p></li>", "example.com</a>")

	wantText(t, page, `href="`+at+`/edit">`, "</svg>Edit</a>")

	// Saving the edit form untouched, in a new order, keeps every part,
	// including the wording that was typed first.
	form := body(t, h, at+"/edit", nil)
	ids := regexp.MustCompile(`name="row_id" value="(\d+)"`).FindAllStringSubmatch(form, -1)
	revision := regexp.MustCompile(`name="revision" value="(\d+)"`).FindStringSubmatch(form)
	if len(ids) != 3 || revision == nil {
		t.Fatalf("form: ids %v, revision %v", ids, revision)
	}
	edit := url.Values{
		"title": {"Goulash"}, "revision": {revision[1]},
		"row_kind": {"ingredient", "ingredient"}, "row_id": {ids[2][1], ids[0][1]}, "row_text": {"2 tbsp paprika", "700 g pork"},
	}
	mustSave(t, h, at, edit)
	page = body(t, h, at, nil)
	wantText(t, page, "<b>2\u00a0tbsp</b> paprika", "<b>700\u00a0g</b> pork")
	if strings.Contains(page, "Simmer") || strings.Contains(page, "salt <b>") {
		t.Error("removed lines are still there")
	}

	// The same form again is now out of date. Nothing typed may be lost.
	edit.Set("title", "Second version")
	rec := do(h, "POST", at, edit, nil)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("stale form: %d", rec.Code)
	}
	wantText(t, rec.Body.String(), "Someone else changed this recipe", "Second version", "700 g pork")
	edit.Set("revision", regexp.MustCompile(`name="revision" value="(\d+)"`).FindStringSubmatch(rec.Body.String())[1])
	mustSave(t, h, at, edit)
}

func TestUntouchedLineKeepsItsWording(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "dogear.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	h := newTestServerWith(t, st)
	at := mustSave(t, h, "/recipes", lines(url.Values{"title": {"x"}}, "2 tablespoons butter"))
	form := body(t, h, at+"/edit", nil)
	field := func(name string) string {
		return regexp.MustCompile(`name="` + name + `" value="(\d+)"`).FindStringSubmatch(form)[1]
	}
	mustSave(t, h, at, url.Values{"title": {"y"}, "revision": {field("revision")},
		"row_kind": {"ingredient"}, "row_id": {field("row_id")}, "row_text": {"2 tbsp butter"}})
	r, err := st.GetRecipe(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Sections[0].Ingredients[0].Original; got != "2 tablespoons butter" {
		t.Errorf("original wording became %q", got)
	}
}

// TestRecipeInAnotherLanguage writes a Polish recipe in an English
// interface: the parts must be stored just as well.
func TestRecipeInAnotherLanguage(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "dogear.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	h := newTestServerWith(t, st)
	at := mustSave(t, h, "/recipes", lines(url.Values{"title": {"Gulasz"}}, "600 g łopatki", "2 łyżki smalcu", "sól do smaku"))
	wantText(t, body(t, h, at, nil), "Ingredients", "<b>2\u00a0łyżki</b> smalcu", "sól <b>do smaku</b>")
	wantText(t, body(t, h, at+"/edit", nil), ">2 łyżki smalcu</textarea>")
	r, err := st.GetRecipe(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if i := r.Sections[0].Ingredients[1]; r.Language != "pl" || i.Unit != "tbsp" || i.NameAfterAmount != "smalcu" {
		t.Errorf("stored as %q %+v", r.Language, i.Parts)
	}
	at = mustSave(t, h, "/recipes", lines(url.Values{"title": {"Toast"}}, "2 slices bread", "500 g flour"))
	wantText(t, body(t, h, at, nil), "<b>2\u00a0slices</b> bread")
}

func TestBadFormValues(t *testing.T) {
	h := newTestServer(t)
	for name, c := range map[string]struct{ field, value, want string }{
		"servings": {"servings", "four", "whole numbers"},
		"zero":     {"cook", "0", "whole numbers"},
		"script":   {"source_url", "javascript:alert(1)", "must be a link"},
		"cover":    {"cover", "../dogear.db", "no longer available"},
	} {
		rec := do(h, "POST", "/recipes", url.Values{"title": {"x"}, c.field: {c.value}}, nil)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s: %d", name, rec.Code)
		}
	}
	if strings.Contains(body(t, h, "/", nil), `<li class="card`) {
		t.Error("a bad recipe was saved")
	}
}

func TestRatingAndNotes(t *testing.T) {
	h := newTestServer(t)
	at := mustSave(t, h, "/recipes", url.Values{"title": {"Soup"}})
	// In the cookbook only a rated recipe has a folded corner. On its own page it
	// always has one, to rate it with.
	corner := regexp.MustCompile(`href="#fold(-top)?"></use></svg><b>([^<]*)</b>`)
	fold := func(page string) (shown string, top bool) {
		if m := corner.FindStringSubmatch(page); m != nil {
			return m[2], m[1] != ""
		}
		return "", false
	}
	if got, _ := fold(body(t, h, "/", nil)); got != "" || strings.Contains(body(t, h, "/", nil), "folded") {
		t.Errorf("not rated shows %q", got)
	}
	for _, c := range []struct {
		value, home, page string
		top               bool
	}{{"0", "0", "0", false}, {"7", "7", "7", false}, {"8", "8", "8", true}, {"10", "10", "10", true}, {"", "", "+", false}} {
		rec := do(h, "POST", at+"/rating", url.Values{"rating": {c.value}}, htmx)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "hx-swap-oob") {
			t.Fatalf("rating %q: %d", c.value, rec.Code)
		}
		if got, top := fold(rec.Body.String()); got != c.page || top != c.top {
			t.Errorf("rating %q: the answer shows %q, stands out %v", c.value, got, top)
		}
		if got, top := fold(body(t, h, "/", nil)); got != c.home || top != c.top {
			t.Errorf("rating %q: the cookbook shows %q, stands out %v", c.value, got, top)
		}
		if got, top := fold(body(t, h, at, nil)); got != c.page || top != c.top {
			t.Errorf("rating %q: the recipe shows %q, stands out %v", c.value, got, top)
		}
	}
	for _, f := range []url.Values{{"rating": {"11"}}, {"rating": {"-1"}}, {"rating": {"x"}}, {}} {
		if rec := do(h, "POST", at+"/rating", f, htmx); rec.Code != http.StatusBadRequest {
			t.Errorf("rating %v: %d", f, rec.Code)
		}
	}
	rec := do(h, "POST", at+"/notes", url.Values{"notes": {"less salt"}}, htmx)
	wantText(t, rec.Body.String(), "less salt", "Saved")
	wantText(t, body(t, h, at, nil), "less salt")
	if rec := do(h, "POST", "/recipes/99/notes", url.Values{"notes": {"x"}}, nil); rec.Code != http.StatusNotFound {
		t.Errorf("notes of an unknown recipe: %d", rec.Code)
	}
}

// TestCorgiOverPicture: with a picture, the corgi looks over it, and its face follows
// the rating at once.
func TestCorgiOverPicture(t *testing.T) {
	h := newTestServer(t)
	var photo bytes.Buffer
	if err := jpeg.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 800, 600)), nil); err != nil {
		t.Fatal(err)
	}
	var answer struct{ Name string }
	if err := json.Unmarshal(upload(t, h, "picture", photo.Bytes(), nil).Body.Bytes(), &answer); err != nil {
		t.Fatal(err)
	}
	at := mustSave(t, h, "/recipes", url.Values{"title": {"Soup"}, "cover": {answer.Name}})
	small := "/pictures/" + picture.Small(answer.Name)
	wantText(t, body(t, h, at, nil), `<img class="glow" src="`+small+`"`, `id="peek" src="/static/tori.svg`, `class="paws"`)
	peek := regexp.MustCompile(`id="peek" hx-swap-oob="true" src="/static/([\w-]+)\.svg`)
	for value, want := range map[string]string{"0": "tori-sad", "4": "tori-sad", "5": "tori", "9": "tori", "10": "tori-starry", "": "tori"} {
		saved := do(h, "POST", at+"/rating", url.Values{"rating": {value}}, htmx).Body.String()
		if m := peek.FindStringSubmatch(saved); m == nil || m[1] != want {
			t.Errorf("rating %q: %v, want %s", value, m, want)
		}
	}
	do(h, "POST", at+"/rating", url.Values{"rating": {""}}, htmx)
	wantText(t, body(t, h, at, map[string]string{"Cookie": "corgi=dango"}), `id="peek" src="/static/dango.svg`, `data-mood="/static/dango-happy.svg`)

	without := mustSave(t, h, "/recipes", url.Values{"title": {"Tea"}})
	saved := do(h, "POST", without+"/rating", url.Values{"rating": {"10"}}, htmx).Body.String()
	for _, page := range []string{body(t, h, without, nil), saved} {
		if strings.Contains(page, `id="peek"`) || strings.Contains(page, `class="paws"`) {
			t.Error("a recipe without a picture has a second corgi")
		}
	}
	wantText(t, body(t, h, without, nil), `<div class="glow"></div>`, `<span class="pic no-pic">`)
}

// TestStepsHighlighted: times and temperatures are marked, and what people wrote
// stays text.
func TestStepsHighlighted(t *testing.T) {
	h := newTestServer(t)
	at := mustSave(t, h, "/recipes", url.Values{"title": {"Pie"}, "step": {"Bake <b>20 minutes</b> at 180°C & rest for 1 hour."}})
	wantText(t, body(t, h, at, nil), "<p>Bake &lt;b&gt;<mark data-seconds=\"1200\">20 minutes</mark>&lt;/b&gt; at <mark>180°C</mark> &amp; rest for <mark data-seconds=\"3600\">1 hour</mark>.</p>")
}

// TestTimeOnCard: under a title stands how long the recipe takes, all of it, or its
// categories if nobody knows.
func TestTimeOnCard(t *testing.T) {
	h := newTestServer(t)
	for _, c := range []struct{ prep, cook, want string }{
		{"20", "50", "1 h 10 min"}, {"20", "", "20 min"}, {"", "60", "1 h"}, {"", "", "Dinner, soup"},
	} {
		at := mustSave(t, h, "/recipes", url.Values{"title": {"Goulash"}, "category": {"soup", "dinner"}, "prep": {c.prep}, "cook": {c.cook}})
		page := body(t, h, "/", nil)
		wantText(t, page, `<a href="`+at+`">`, "<small>"+c.want+"</small>")
	}
	at := mustSave(t, h, "/recipes", url.Values{"title": {"Toast"}})
	wantText(t, body(t, h, "/?q=toast", nil), `<a href="`+at+`">`, "<small></small>")
}

func TestSearchAndFilters(t *testing.T) {
	h := newTestServer(t)
	for _, r := range []struct{ title, category, rating string }{
		{"Żurek", "soup", "9"}, {"Bułka z masłem", "baking", "0"}, {"Łosoś 100%", "dinner", "7"}, {"Gęś", "dinner", ""},
	} {
		at := mustSave(t, h, "/recipes", url.Values{"title": {r.title}, "category": {r.category}})
		if r.rating != "" {
			do(h, "POST", at+"/rating", url.Values{"rating": {r.rating}}, nil)
		}
	}
	title := regexp.MustCompile(`<strong>([^<]*)</strong>`)
	for query, want := range map[string]string{
		"":        "Gęś|Łosoś 100%|Bułka z masłem|Żurek", // newest first
		"q=zurek": "Żurek", "q=bulka": "Bułka z masłem", "q=ŁOSOŚ": "Łosoś 100%", "q=ges": "Gęś",
		"q=maslem+bulka": "Bułka z masłem", "q=%25": "Łosoś 100%", "q=_": "", "q=nothing": "",
		"category=dinner": "Gęś|Łosoś 100%", "category=dinner&rating=none": "Gęś", "category=drinks": "",
		"rating=none": "Gęś", "rating=0": "Łosoś 100%|Bułka z masłem|Żurek", "rating=8": "Żurek", "rating=7": "Łosoś 100%|Żurek",
		"rating=abc&category=nonsense": "Gęś|Łosoś 100%|Bułka z masłem|Żurek",
	} {
		rec := do(h, "GET", "/?"+query, nil, htmx)
		var got []string
		for _, m := range title.FindAllStringSubmatch(rec.Body.String(), -1) {
			got = append(got, m[1])
		}
		if strings.Join(got, "|") != want {
			t.Errorf("%q: got %v, want %s", query, got, want)
		}
		// Only the list, or the page would end up inside itself.
		if strings.Contains(rec.Body.String(), "<html") || strings.Contains(rec.Body.String(), `type="search"`) {
			t.Errorf("%q: htmx got more than the results", query)
		}
	}
	if got := do(h, "GET", "/?q=+zurek+&category=&rating=", nil, htmx).Header().Get("HX-Replace-Url"); got != "/?q=zurek" {
		t.Errorf("address %q", got)
	}
	page := body(t, h, "/?q=zurek&category=soup", nil)
	wantText(t, page, `value="zurek"`, `value="soup" checked`)
	if strings.Contains(page, `value="drinks"`) {
		t.Error("a category without recipes is shown")
	}
}

// What only the ingredients have stands apart, below what the titles have.
func TestSearchIngredients(t *testing.T) {
	h := newTestServer(t)
	for _, r := range []struct{ title, category, line string }{
		{"Zupa z dyni", "soup", "1 cebula"}, {"Risotto", "dinner", "300 g dyni"}, {"Deser <b>", "dessert", "2 jajka"}, {"Kosz", "dinner", "1 dynia"},
	} {
		mustSave(t, h, "/recipes", url.Values{"title": {r.title}, "category": {r.category}, "language": {"pl"},
			"row_kind": {"ingredient"}, "row_id": {""}, "row_text": {r.line}})
	}
	do(h, "POST", "/recipes/4/trash", nil, nil)
	part := regexp.MustCompile(`<h2[^>]*>([^<]*)</h2>|<strong>([^<]*)</strong>`)
	for query, want := range map[string]string{
		"q=dynia":                  "Zupa z dyni|# In the ingredients|Risotto",
		"q=dynia&category=dinner":  "# In the ingredients|Risotto",
		"q=dynia&category=soup":    "Zupa z dyni",
		"q=dynia&category=dessert": "",
		"q=jajek":                  "# In the ingredients|Deser &lt;b&gt;",
		"q=dynia&rating=5":         "",
		"category=dinner":          "Risotto",
	} {
		for _, headers := range []map[string]string{nil, htmx} {
			rec := do(h, "GET", "/?"+query, nil, headers)
			_, results, whole := strings.Cut(rec.Body.String(), `<section id="results"`)
			if !whole {
				results = rec.Body.String()
			}
			results, _, _ = strings.Cut(results, "</section>")
			var got []string
			for _, m := range part.FindAllStringSubmatch(results, -1) {
				if m[1] != "" {
					got = append(got, "# "+m[1])
				} else {
					got = append(got, m[2])
				}
			}
			if strings.Join(got, "|") != want {
				t.Errorf("%q: got %v, want %s", query, got, want)
			}
			if empty := strings.Contains(results, "No recipe matches."); empty != (want == "") {
				t.Errorf("%q: says that nothing matches: %v", query, empty)
			}
		}
	}
}

func TestTrashAndRestore(t *testing.T) {
	h := newTestServer(t)
	at := mustSave(t, h, "/recipes", url.Values{"title": {"Soup"}})
	rec := do(h, "POST", at+"/trash", nil, nil)
	if rec.Header().Get("Location") != "/?trashed=1" {
		t.Fatalf("trash: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	home := body(t, h, "/?trashed=1", nil)
	wantText(t, home, "moved to the trash", `action="/recipes/1/restore"`)
	if strings.Contains(home, `href="/recipes/1"`) {
		t.Error("the recipe is still in the cookbook")
	}
	for _, path := range []string{at, at + "/edit", "/recipes/99", "/recipes/x", "/recipes/-1", "/nope"} {
		if rec := do(h, "GET", path, nil, nil); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s: %d, want 404", path, rec.Code)
		}
	}
	wantText(t, body(t, h, "/trash", nil), "Soup", "30 days left")
	if rec := do(h, "POST", at+"/restore", nil, nil); rec.Header().Get("Location") != at+"?restored=1" {
		t.Errorf("restore: %d", rec.Code)
	}
	wantText(t, body(t, h, at+"?restored=1", nil), "Recipe restored.", "Soup")
}

func TestWriteRecipeFromLink(t *testing.T) {
	h := newTestServer(t)
	do(h, "POST", "/links", url.Values{"link": {"https://example.com/soup"}}, nil)
	wantText(t, body(t, h, "/", nil), `<b class="badge">1</b>`)
	wantText(t, body(t, h, "/review", nil), `href="/review/1"`)
	wantText(t, body(t, h, "/review/1", nil), `value="https://example.com/soup"`)
	at := mustSave(t, h, "/recipes", url.Values{"title": {"Soup"}, "source_url": {"https://example.com/soup"}})
	if review := body(t, h, "/review", nil); strings.Contains(review, `class="badge"`) || strings.Contains(review, "example.com/soup") {
		t.Error("a link with a recipe is still to review")
	}
	wantText(t, body(t, h, "/review?existing=1", nil), `href="`+at+`"`, "Open recipe")
}

func upload(t *testing.T, h http.Handler, field string, data []byte, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var b bytes.Buffer
	m := multipart.NewWriter(&b)
	part, err := m.CreateFormFile(field, "../../evil.jpg")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	_ = m.Close()
	req := httptest.NewRequest("POST", "/pictures", &b)
	req.Host = domain
	req.Header.Set("Content-Type", m.FormDataContentType())
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestPictures(t *testing.T) {
	h := newTestServer(t)
	var photo bytes.Buffer
	if err := jpeg.Encode(&photo, image.NewGray(image.Rect(0, 0, 900, 600)), nil); err != nil {
		t.Fatal(err)
	}
	rec := upload(t, h, "picture", photo.Bytes(), nil)
	var got struct{ Name, URL string }
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}
	at := mustSave(t, h, "/recipes", url.Values{"title": {"Soup"}, "cover": {got.Name}})
	wantText(t, body(t, h, at, nil), `src="`+got.URL+`"`)
	// Placed on the plate: the cookbook gets its own square.
	form := body(t, h, at+"/edit", nil)
	placed := strings.TrimSuffix(got.Name, ".jpg") + "-300-600-500.jpg"
	mustSave(t, h, at, url.Values{"title": {"Soup"}, "cover": {placed},
		"revision": {regexp.MustCompile(`name="revision" value="(\d+)"`).FindStringSubmatch(form)[1]}})
	wantText(t, body(t, h, at, nil), `src="`+got.URL+`"`, `data-x="30%" data-y="60%"`)
	wantText(t, body(t, h, at+"/edit", nil), `name="cover" value="`+placed+`"`, `src="`+got.URL+`"`)
	small := regexp.MustCompile(`src="(/pictures/[0-9a-f]+-300-600-500\.jpg)"`).FindStringSubmatch(body(t, h, "/", nil))
	if small == nil {
		t.Fatal("no small picture in the cookbook")
	}
	for _, u := range []string{got.URL, small[1]} {
		if rec := do(h, "GET", u, nil, nil); rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/jpeg" ||
			rec.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s: %d %v", u, rec.Code, rec.Header())
		}
	}

	for name, c := range map[string]struct {
		field   string
		data    []byte
		headers map[string]string
		want    int
	}{
		"not a picture": {"picture", []byte("<html>"), nil, http.StatusUnsupportedMediaType},
		"too large":     {"picture", make([]byte, maxUpload), nil, http.StatusRequestEntityTooLarge},
		"wrong field":   {"other", photo.Bytes(), nil, http.StatusBadRequest},
		"cross-site":    {"picture", photo.Bytes(), map[string]string{"Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
	} {
		if rec := upload(t, h, c.field, c.data, c.headers); rec.Code != c.want {
			t.Errorf("%s: %d, want %d", name, rec.Code, c.want)
		}
	}
	// The larger limit is for pictures only.
	for _, path := range []string{"/recipes", at, at + "/rating", at + "/notes"} {
		if rec := do(h, "POST", path, url.Values{"title": {strings.Repeat("a", maxBody)}}, nil); rec.Code != http.StatusRequestEntityTooLarge {
			t.Errorf("%s accepted a large body: %d", path, rec.Code)
		}
	}
}

// TestNewAddressesAreProtected checks the protections of Milestone 1 on
// everything that changes data.
func TestNewAddressesAreProtected(t *testing.T) {
	h := newTestServer(t)
	at := mustSave(t, h, "/recipes", url.Values{"title": {"Soup"}})
	do(h, "POST", "/links", url.Values{"link": {"https://example.com/"}}, nil)
	for _, path := range []string{"/recipes", at, at + "/rating", at + "/notes", at + "/trash", at + "/restore",
		"/links", "/review/1", "/review/1/import", "/review/1/text", "/review/1/remove", "/review/1/restore"} {
		if rec := do(h, "POST", path, url.Values{"title": {"x"}}, map[string]string{"Sec-Fetch-Site": "cross-site"}); rec.Code != http.StatusForbidden {
			t.Errorf("cross-site POST %s: %d", path, rec.Code)
		}
	}
	// The strict CSP blocks inline code, so a page must not need any.
	inline := regexp.MustCompile(`(?i)<script>|<style|\sstyle=|\son[a-z]+=|hx-on|javascript:`)
	for _, path := range []string{"/", "/recipes/new", at, at + "/edit", "/add", "/review", "/review/1", "/review/1/text", "/trash", "/nope"} {
		rec := do(h, "GET", path, nil, nil)
		if m := inline.FindString(rec.Body.String()); m != "" {
			t.Errorf("%s contains %q", path, m)
		}
		if csp := rec.Header().Get("Content-Security-Policy"); !strings.HasPrefix(csp, "default-src 'self'; img-src 'self'; object-src 'none'") {
			t.Errorf("%s: CSP %q", path, csp)
		}
	}
}

func TestTheme(t *testing.T) {
	h := newTestServer(t)
	for cookie, want := range map[string]string{"": `<html lang="en">`, "theme=dark": `data-theme="dark"`, `theme="><script>`: `<html lang="en">`} {
		wantText(t, body(t, h, "/", map[string]string{"Cookie": cookie}), want)
	}
}

func TestCleanUp(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "dogear.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	dir := filepath.Join(t.TempDir(), "pictures")
	pics, err := picture.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pics.Close() }()
	var photo bytes.Buffer
	_ = jpeg.Encode(&photo, image.NewGray(image.Rect(0, 0, 9, 9)), nil)
	now := time.Now()
	add := func(title string, trashedDaysAgo int) (int64, string) {
		name, err := pics.Save(photo.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range []string{name, picture.Small(name)} {
			if err := os.Chtimes(filepath.Join(dir, n), now, now.AddDate(0, 0, -60)); err != nil {
				t.Fatal(err)
			}
		}
		id, err := st.CreateRecipe(ctx, &store.Recipe{Title: title, Cover: name}, now)
		if err != nil {
			t.Fatal(err)
		}
		if trashedDaysAgo > 0 {
			if err := st.TrashRecipe(ctx, id, now.AddDate(0, 0, -trashedDaysAgo)); err != nil {
				t.Fatal(err)
			}
		}
		return id, name
	}
	_, kept := add("kept", 0)
	id29, day29 := add("29 days", 29)
	id31, day31 := add("31 days", 31)
	unknown := func(phrase string) store.NameForm {
		return store.NameForm{NameFormKey: store.NameFormKey{Language: "pl", Phrase: phrase, After: "one"}}
	}
	if err := st.SaveNameForms(ctx, []store.NameForm{unknown("cebula")}, now.Add(-25*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveNameForms(ctx, []store.NameForm{unknown("jajko")}, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	CleanUp(ctx, st, pics, now, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if forms, err := st.NameForms(ctx); err != nil || len(forms) != 1 || forms[store.NameFormKey{Language: "pl", Phrase: "jajko", After: "one"}].Phrase != "jajko" {
		t.Errorf("after a day, a name without an answer is asked again: %+v %v", forms, err)
	}
	if !pics.Exists(kept) || !pics.Exists(day29) || pics.Exists(day31) {
		t.Error("the wrong pictures were deleted")
	}
	if err := st.RestoreRecipe(ctx, id29); err != nil {
		t.Errorf("day 29 should still be restorable: %v", err)
	}
	if err := st.RestoreRecipe(ctx, id31); err == nil {
		t.Error("day 31 should be gone")
	}
}
