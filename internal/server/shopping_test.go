package server

import (
	"context"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/TZdybel/dogear/internal/homeassistant"
	"github.com/TZdybel/dogear/internal/i18n"
	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/settings"
	"github.com/TZdybel/dogear/internal/store"
)

type fakeHA struct {
	lists []homeassistant.List
	err   error
	sent  int
}

func (f *fakeHA) Entity() string { return "script.dogear_shopping" }

// withHA are settings that lead to a Home Assistant.
func withHA(t *testing.T, st *store.Store, ha *fakeHA) *settings.Settings {
	t.Helper()
	return openSettings(t, st, settings.Options{
		UsualHomeAssistant: homeassistant.AppURL,
		Connect:            func(string, string) (settings.HomeAssistant, error) { return ha, nil },
		Start:              map[settings.Key]string{settings.ShoppingList: ha.Entity(), settings.Units: settings.Metric},
	})
}

func (f *fakeHA) Send(_ context.Context, l homeassistant.List) (int, error) {
	f.lists = append(f.lists, l)
	if f.err != nil {
		return f.sent, f.err
	}
	return len(l.Items), nil
}

// saveShoppingRecipe has two sections that both use butter, a guessed
// amount, a line typed by hand and two staples.
func saveShoppingRecipe(t *testing.T, st *store.Store, servings *int) int64 {
	t.Helper()
	two, flour, butter, more, water := 2.0, 300.0, 100.0, 50.0, 1.0
	r := store.Recipe{Title: "Szarlotka", Language: "pl", Servings: servings, Sections: []store.Section{
		{Name: "Ciasto", Ingredients: []store.Ingredient{
			{Parts: ingredient.Parts{Amount: &flour, Unit: "g", Name: "mąka pszenna", NameAfterAmount: "mąki pszennej"}},
			{Parts: ingredient.Parts{Amount: &butter, Unit: "g", Name: "masło", NameAfterAmount: "masła"}, Source: store.Guessed},
			{Parts: ingredient.Parts{Amount: &two, Name: "jajka"}},
			{Parts: ingredient.Parts{Amount: &water, Unit: "cup_250", Name: "woda", NameAfterAmount: "wody"}},
		}},
		{Name: "Kruszonka", Ingredients: []store.Ingredient{
			{Parts: ingredient.Parts{Amount: &more, Unit: "g", Name: "masło", NameAfterAmount: "masła"}},
			{Parts: ingredient.Parts{Amount: &two, Unit: "tbsp", NameAfterAmount: "cukru", Original: "2 łyżki cukru"}},
			{Parts: ingredient.Parts{Unit: ingredient.ToTaste, Name: "cynamon"}},
		}},
	}}
	id, err := st.CreateRecipe(context.Background(), &r, time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	return id
}

var (
	hiddenField = regexp.MustCompile(`<input type="hidden" name="(\w+)" value="([^"]*)"`)
	listLine    = regexp.MustCompile(`(?s)name="item" value="(\d+)"( checked)?>.*?<span id="line-\d+">(.*?)</span>.*?<textarea name="(text_\d+)"[^>]*>([^<]*)</textarea>`)
)

// wantList compares all lines of a shopping list, without the empty ones for what
// people add. Ticked ones begin with "✓ ".
// What people see and what their browser sends must be the same.
func wantList(t *testing.T, page string, want ...string) {
	t.Helper()
	var got []string
	for k, m := range listLine.FindAllStringSubmatch(page, -1) {
		if seen := strings.NewReplacer("<b>", "", "</b>", "", "\u00a0", " ").Replace(m[3]); strings.TrimSpace(seen) != m[5] || m[1] != strconv.Itoa(k) || m[4] != "text_"+m[1] {
			t.Errorf("line %d is number %s, shows %q and sends %s=%q", k, m[1], seen, m[4], m[5])
		}
		if m[5] == "" && m[2] == "" {
			continue
		}
		if m[2] != "" {
			m[5] = "✓ " + m[5]
		}
		got = append(got, html.UnescapeString(m[5]))
	}
	if !slices.Equal(got, want) {
		t.Errorf("the list is %q, want %q", got, want)
	}
}

// listForm opens a shopping list and ticks some of its lines, as a browser does.
func listForm(t *testing.T, h http.Handler, address string, items ...string) url.Values {
	t.Helper()
	form, page := url.Values{"item": items}, body(t, h, address, nil)
	for _, m := range hiddenField.FindAllStringSubmatch(page, -1) {
		form.Set(m[1], m[2])
	}
	for _, m := range listLine.FindAllStringSubmatch(page, -1) {
		form.Set(m[4], html.UnescapeString(m[5]))
	}
	return form
}

// sendList sends them.
func sendList(t *testing.T, h http.Handler, address string, items []string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	at, _, _ := strings.Cut(address, "?")
	return do(h, "POST", at, listForm(t, h, address, items...), headers)
}

func TestShoppingPage(t *testing.T) {
	st := openStore(t)
	h := newTestServerWith(t, st)
	at := recipeAddress(saveShoppingRecipe(t, st, ptr(4)))

	// The recipe page leads to the list at the same scale.
	wantText(t, body(t, h, at, nil), `href="`+at+`/shopping"`, "Add to shopping list")
	wantText(t, body(t, h, at+"?servings=8", nil), `href="`+at+`/shopping?servings=8"`)
	wantText(t, body(t, h, at+"?servings=8", htmx), `href="`+at+`/shopping?servings=8"`)

	page := body(t, h, at+"/shopping", nil)
	wantText(t, page, "<strong>Szarlotka</strong>", "4 servings", `href="`+at+`"`, `name="servings" value="4"`,
		"data-share hidden", "tori-postman.svg")
	// Both butters, and the guessed amount marked as on the recipe page.
	wantList(t, page, "✓ 300 g mąki pszennej", "✓ ~150 g masła", "✓ jajka: 2", "250 ml wody", "✓ 2 łyżki cukru", "cynamon do smaku")
	if strings.Contains(page, "Send to Home Assistant") {
		t.Error("the page offers Home Assistant without it")
	}

	page = body(t, h, at+"/shopping?servings=8", nil)
	wantText(t, page, "8 servings", `href="`+at+`?servings=8"`, `name="servings" value="8"`,
		">600 g mąki pszennej</textarea>", ">~300 g masła</textarea>", ">4 łyżki cukru</textarea>")

	// A recipe that doesn't state its servings is scaled by times.
	noServings := recipeAddress(saveShoppingRecipe(t, st, nil))
	page = body(t, h, noServings+"/shopping?times=0.5", nil)
	wantText(t, page, "×½", `href="`+noServings+`?times=0.5"`, `name="times" value="0.5"`, ">150 g mąki pszennej</textarea>")

	if rec := do(h, "GET", "/recipes/999/shopping", nil, nil); rec.Code != http.StatusNotFound {
		t.Errorf("unknown recipe: %d", rec.Code)
	}
	if rec := do(h, "POST", at+"/shopping", url.Values{"item": {"0"}}, nil); rec.Code != http.StatusNotFound {
		t.Errorf("sending without Home Assistant: %d", rec.Code)
	}
}

func TestSendShopping(t *testing.T) {
	st := openStore(t)
	ha := &fakeHA{}
	h := newTestServerOptions(t, st, func(o *Options) { o.Settings = withHA(t, st, ha) })
	id := saveShoppingRecipe(t, st, ptr(4))
	at := recipeAddress(id)

	wantText(t, body(t, h, at+"/shopping", nil), "Send to Home Assistant")

	// Only ticked lines go, built again from the recipe at the form's scale.
	// Numbers out of range are ignored.
	rec := sendList(t, h, at+"/shopping?servings=8", []string{"0", "1", "4", "99", "-1", "x"}, htmx)
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	wantText(t, rec.Body.String(), `id="shopping-status"`, "Sent 3 items to Home Assistant.")
	if strings.Contains(rec.Body.String(), "<h1>") {
		t.Error("htmx got the whole page")
	}
	if len(ha.lists) != 1 {
		t.Fatalf("%d lists", len(ha.lists))
	}
	got := ha.lists[0]
	want := []homeassistant.Item{
		{Name: "mąka pszenna", Quantity: "600 g", Text: "600 g mąki pszennej"},
		{Name: "masło", Quantity: "~300 g", Text: "~300 g masła"},
		{Name: "4 łyżki cukru", Quantity: "", Text: "4 łyżki cukru"},
	}
	if got.Recipe != "Szarlotka" || got.URL != "https://"+domain+at || len(got.Items) != len(want) {
		t.Fatalf("%+v", got)
	}
	for i := range want {
		if got.Items[i] != want[i] {
			t.Errorf("item %d: %+v, want %+v", i, got.Items[i], want[i])
		}
	}

	// Without htmx, the whole page comes back with the same ticks.
	page := sendList(t, h, at+"/shopping", []string{"3"}, nil).Body.String()
	wantText(t, page, "<h1>", "Sent 1 item to Home Assistant.")
	wantList(t, page, "300 g mąki pszennej", "~150 g masła", "jajka: 2", "✓ 250 ml wody", "2 łyżki cukru", "cynamon do smaku")

	rec = sendList(t, h, at+"/shopping", nil, htmx)
	wantText(t, rec.Body.String(), "Nothing is ticked.")
	if len(ha.lists) != 2 {
		t.Error("an empty list was sent")
	}

	ha.err, ha.sent = &homeassistant.Error{Reason: homeassistant.Rejected, Status: 400, Sent: 1}, 1
	rec = sendList(t, h, at+"/shopping", []string{"0", "1"}, htmx)
	wantText(t, rec.Body.String(), "flash-warn", "Check that script.dogear_shopping exists.", "1 item went through before that.")

	// A request from another site is refused before anything is sent.
	before := len(ha.lists)
	rec = do(h, "POST", at+"/shopping", url.Values{"item": {"0"}}, map[string]string{"Sec-Fetch-Site": "cross-site"})
	if rec.Code != http.StatusForbidden || len(ha.lists) != before {
		t.Errorf("cross-site: %d, %d lists", rec.Code, len(ha.lists))
	}
}

// TestSendChangedLines: a line that a person changed on the page goes to Home
// Assistant as they wrote it, and the recipe stays as it is.
func TestSendChangedLines(t *testing.T) {
	st, ha := openStore(t), &fakeHA{}
	h := newTestServerOptions(t, st, func(o *Options) { o.Settings = withHA(t, st, ha) })
	id := saveShoppingRecipe(t, st, ptr(4))
	at := recipeAddress(id)
	before, err := st.GetRecipe(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	form := listForm(t, h, at+"/shopping", "0", "1", "2", "4", "5")
	form.Set("text_0", "400 g mąki pszennej")
	form.Set("text_1", " \r\n ") // nothing is left of it
	form.Set("text_2", "  6\r\n jajek <b>L</b> ")
	form.Set("text_3", "2 l wody") // not ticked
	form.Set("text_4", strings.Repeat("ą", 400))
	form.Del("text_5") // as from a page that was open during the update
	form.Set("text_99", "nothing")
	if rec := do(h, "POST", at+"/shopping", form, htmx); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Sent 4 items to Home Assistant.") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	long := strings.Repeat("ą", ingredient.MaxLine)
	want := []homeassistant.Item{
		{Name: "mąka pszenna", Quantity: "400 g", Text: "400 g mąki pszennej"},
		{Name: "6 jajek <b>L</b>", Text: "6 jajek <b>L</b>"},
		{Name: long, Text: long},
		{Name: "cynamon", Quantity: "do smaku", Text: "cynamon do smaku"},
	}
	if got := ha.lists[0].Items; !slices.Equal(got, want) {
		t.Errorf("sent %+v, want %+v", got, want)
	}

	// Without htmx, the page comes back with what was written, and can send it again.
	form.Set("text_4", "2 łyżki cukru")
	page := do(h, "POST", at+"/shopping", form, nil).Body.String()
	wantText(t, page, ">6 jajek &lt;b&gt;L&lt;/b&gt;</span>", `name="text_2"`, ">6 jajek &lt;b&gt;L&lt;/b&gt;</textarea>")
	wantList(t, page, "✓ 400 g mąki pszennej", "~150 g masła", "✓ 6 jajek <b>L</b>", "2 l wody", "✓ 2 łyżki cukru", "✓ cynamon do smaku")
	form.Set("list", hidden(t, page, "list"))
	if rec := do(h, "POST", at+"/shopping", form, htmx); rec.Code != http.StatusOK || rec.Header().Get("HX-Redirect") != "" || len(ha.lists) != 3 {
		t.Errorf("sending it again: %d to %q, %d lists", rec.Code, rec.Header().Get("HX-Redirect"), len(ha.lists))
	}

	wantList(t, body(t, h, at+"/shopping", nil), "✓ 300 g mąki pszennej", "✓ ~150 g masła", "✓ jajka: 2", "250 ml wody", "✓ 2 łyżki cukru", "cynamon do smaku")
	if after, err := st.GetRecipe(t.Context(), id); err != nil || !reflect.DeepEqual(before, after) {
		t.Errorf("the recipe is %+v, was %+v, %v", after, before, err)
	}
}

// TestSendAddedLines: what a person adds goes to Home Assistant below the lines of
// the recipe, as they wrote it.
func TestSendAddedLines(t *testing.T) {
	st, ha := openStore(t), &fakeHA{}
	h := newTestServerOptions(t, st, func(o *Options) { o.Settings = withHA(t, st, ha) })
	at := recipeAddress(saveShoppingRecipe(t, st, ptr(4))) // it has 6 lines
	if n := strings.Count(body(t, h, at+"/shopping", nil), "<li data-added hidden>"); n != maxAdded {
		t.Errorf("the page has room for %d lines, want %d", n, maxAdded)
	}
	last := strconv.Itoa(6 + maxAdded - 1)
	form := listForm(t, h, at+"/shopping", "0", "6", "7", "9", last, strconv.Itoa(6+maxAdded))
	form.Set("text_6", " 2 l  milk ")
	form.Set("text_7", " ") // ticked, but empty
	form.Set("text_8", "bread")
	form.Del("text_9") // ticked, but not there
	form.Set("text_"+last, "<i>eggs</i>")
	form.Set("text_"+strconv.Itoa(6+maxAdded), "one too many")
	if rec := do(h, "POST", at+"/shopping", form, htmx); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Sent 3 items to Home Assistant.") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	want := []homeassistant.Item{
		{Name: "mąka pszenna", Quantity: "300 g", Text: "300 g mąki pszennej"},
		{Name: "2 l milk", Text: "2 l milk"},
		{Name: "<i>eggs</i>", Text: "<i>eggs</i>"},
	}
	if got := ha.lists[0].Items; !slices.Equal(got, want) {
		t.Errorf("sent %+v, want %+v", got, want)
	}

	// Without htmx, the page comes back with them, and with room for the others.
	page := do(h, "POST", at+"/shopping", form, nil).Body.String()
	wantList(t, page, "✓ 300 g mąki pszennej", "~150 g masła", "jajka: 2", "250 ml wody", "2 łyżki cukru", "cynamon do smaku",
		"✓ 2 l milk", "bread", "✓ <i>eggs</i>")
	if n := strings.Count(page, "<li data-added hidden>"); n != maxAdded-3 {
		t.Errorf("the page still has room for %d lines, want %d", n, maxAdded-3)
	}
}

// hidden reads a hidden field of a page.
func hidden(t *testing.T, page, name string) string {
	t.Helper()
	for _, m := range hiddenField.FindAllStringSubmatch(page, -1) {
		if m[1] == name {
			return m[2]
		}
	}
	t.Fatalf("the page has no %s", name)
	return ""
}

// TestShoppingAddress: Home Assistant gets the address that the recipe was
// opened at, with its port.
func TestShoppingAddress(t *testing.T) {
	for _, c := range []struct {
		domain string
		https  bool
		host   string
		want   string
	}{
		{domain, true, domain + ":8443", "https://dogear.example.com:8443"},
		{domain, true, domain, "https://dogear.example.com"},
		{domain, false, domain + ":8443", "https://dogear.example.com:8443"}, // behind a proxy
		{"192.168.1.10", false, "192.168.1.10:8080", "http://192.168.1.10:8080"},
		{"", false, "192.168.1.10:8080", "http://192.168.1.10:8080"},
		{"", false, "homeassistant.local:443", "http://homeassistant.local:443"},
	} {
		st, ha := openStore(t), &fakeHA{}
		h := newTestServerOptions(t, st, func(o *Options) { o.Domain, o.HTTPS, o.Settings = c.domain, c.https, withHA(t, st, ha) })
		at := recipeAddress(saveShoppingRecipe(t, st, ptr(4)))
		form := url.Values{"item": {"0"}}
		page := httptest.NewRequest("GET", at+"/shopping", nil)
		page.Host = c.host
		shown := httptest.NewRecorder()
		h.ServeHTTP(shown, page)
		for _, m := range hiddenField.FindAllStringSubmatch(shown.Body.String(), -1) {
			form.Set(m[1], m[2])
		}
		r := httptest.NewRequest("POST", at+"/shopping", strings.NewReader(form.Encode()))
		r.Host = c.host
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if len(ha.lists) != 1 || ha.lists[0].URL != c.want+at {
			t.Errorf("%+v: %d %+v", c, rec.Code, ha.lists)
		}
	}
}

func TestShoppingReasonsTranslated(t *testing.T) {
	for _, lang := range i18n.Languages() {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range homeassistant.Reasons {
			if key := "shopping_error_" + string(r); tr.T(key, "Entity", "x") == key {
				t.Errorf("%s lacks %s", lang, key)
			}
		}
	}
}

func TestShoppingListsOff(t *testing.T) {
	st := openStore(t)
	ha := &fakeHA{}
	set := withHA(t, st, ha)
	if err := set.Save(context.Background(), map[settings.Key]string{settings.ShoppingListButton: "false"}); err != nil {
		t.Fatal(err)
	}
	h := newTestServerOptions(t, st, func(o *Options) { o.Settings = set })
	at := recipeAddress(saveShoppingRecipe(t, st, ptr(4)))
	if page := body(t, h, at, nil); strings.Contains(page, "/shopping") || strings.Contains(page, "Add to shopping list") {
		t.Error("the recipe page offers the shopping list")
	}
	if rec := do(h, "GET", at+"/shopping", nil, nil); rec.Code != http.StatusNotFound {
		t.Errorf("page: %d", rec.Code)
	}
	if rec := do(h, "POST", at+"/shopping", url.Values{"item": {"0"}}, nil); rec.Code != http.StatusNotFound || len(ha.lists) != 0 {
		t.Errorf("send: %d, %d lists", rec.Code, len(ha.lists))
	}
}

// TestSendChangedList: line numbers mean nothing in another list than the one
// that was shown. Then nothing is sent, and the new list says why.
func TestSendChangedList(t *testing.T) {
	st, ha := openStore(t), &fakeHA{}
	h := newTestServerOptions(t, st, func(o *Options) { o.Settings = withHA(t, st, ha) })
	id := saveShoppingRecipe(t, st, ptr(4))
	at := recipeAddress(id) + "/shopping"
	form := func(address string) url.Values { return listForm(t, h, address, "1") }
	refused := func(name string, f url.Values, query string) {
		t.Helper()
		sent := len(ha.lists)
		if rec := do(h, "POST", at, f, nil); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != at+query+"#shopping-status" {
			t.Errorf("%s: %d to %q, want %q", name, rec.Code, rec.Header().Get("Location"), at+query)
		}
		if rec := do(h, "POST", at, f, htmx); rec.Code != http.StatusOK || rec.Header().Get("HX-Redirect") != at+query+"#shopping-status" || rec.Body.Len() != 0 {
			t.Errorf("%s, htmx: %d to %q", name, rec.Code, rec.Header().Get("HX-Redirect"))
		}
		if len(ha.lists) != sent {
			t.Errorf("%s: sent %+v", name, ha.lists[len(ha.lists)-1])
		}
	}
	refused("a page of version 1.3.0", url.Values{"servings": {"4"}, "item": {"1"}}, "?changed=1")
	other := form(at)
	other.Set("servings", "8")
	refused("other servings", other, "?servings=8&changed=1")

	open, scaled := form(at), form(at+"?servings=8")
	recipe, err := st.GetRecipe(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	recipe.Sections[0].Ingredients = recipe.Sections[0].Ingredients[1:]
	if err := st.UpdateRecipe(t.Context(), recipe, now); err != nil {
		t.Fatal(err)
	}
	refused("a recipe that was edited", open, "?changed=1")
	refused("the same, scaled", scaled, "?servings=8&changed=1")

	const english, polish = "The list has changed since you opened it. Nothing was sent.", "Lista zmieniła się od otwarcia. Nic nie zostało wysłane."
	wantText(t, body(t, h, at+"?changed=1", nil), `<div id="shopping-status" aria-live="polite"><div class="flash flash-warn" role="status"><span>`+english)
	if strings.Contains(body(t, h, at, nil), english) {
		t.Error("the list says that it changed, but it didn't")
	}
	change(t, h, url.Values{"language": {"pl"}}, "language")
	wantText(t, body(t, h, at+"?servings=8&changed=1", nil), polish, "8 porcji")

	// The new list goes.
	if rec := do(h, "POST", at, form(at+"?changed=1"), htmx); rec.Code != http.StatusOK || len(ha.lists) != 1 || ha.lists[0].Items[0].Name != "jajka" {
		t.Errorf("%d, sent %+v", rec.Code, ha.lists)
	}
}

// TestListWithoutBrackets: brackets never reach the list, wherever a line has
// them, so the same thing with other words in them is one line. A list that was
// opened when it still had them is not sent.
func TestListWithoutBrackets(t *testing.T) {
	st, ha := openStore(t), &fakeHA{}
	h := newTestServerOptions(t, st, func(o *Options) { o.Settings = withHA(t, st, ha) })
	line := func(n float64, unit, name, after, remark string) store.Ingredient {
		return store.Ingredient{Parts: ingredient.Parts{Amount: &n, Unit: unit, Name: name, NameAfterAmount: after, Remark: remark}}
	}
	id, err := st.CreateRecipe(t.Context(), &store.Recipe{Title: "Kruche ciasto z bezą", Language: "pl", Servings: ptr(24), Sections: []store.Section{
		{Name: "Ciasto", Ingredients: []store.Ingredient{
			line(200, "g", "masło", "masła", "zimne, czyli prosto z lodówki"), line(6, "", "żółtko", "żółtek", "110 g"), line(1, "pack", "cukier wanilinowy", "cukru wanilinowego", "16 g"),
			line(1, "cup_250", "woda", "wody", "ciepła"),
		}},
		{Name: "Krem", Ingredients: []store.Ingredient{
			line(200, "g", "masło", "masła", "miękkie"), line(1, "pack", "cukier wanilinowy", "cukru wanilinowego", "16 g"),
			line(50, "g", "", "masła (dobrego) (do formy)", ""), {Parts: ingredient.Parts{Name: "orzechy", Remark: "opcjonalnie"}},
		}},
	}}, now)
	if err != nil {
		t.Fatal(err)
	}
	at := recipeAddress(id)
	wantText(t, body(t, h, at+"?servings=48", nil), "(220\u00a0g)", "(32\u00a0g)", "(zimne, czyli prosto z lodówki)")
	page := body(t, h, at+"/shopping?servings=48", nil)
	wantList(t, page, "✓ 900 g masła", "✓ 12 żółtek", "✓ 4 opakowania cukru wanilinowego", "500 ml wody", "✓ orzechy")
	if rec := sendList(t, h, at+"/shopping?servings=48", []string{"0", "1", "2", "3", "4"}, htmx); rec.Code != http.StatusOK || len(ha.lists) != 1 {
		t.Fatalf("%d, %d lists", rec.Code, len(ha.lists))
	}
	want := []homeassistant.Item{
		{Name: "masło", Quantity: "900 g", Text: "900 g masła"}, {Name: "żółtko", Quantity: "12 sztuk", Text: "12 żółtek"}, {Name: "cukier wanilinowy", Quantity: "4 opakowania", Text: "4 opakowania cukru wanilinowego"},
		{Name: "woda", Quantity: "500 ml", Text: "500 ml wody"}, {Name: "orzechy", Text: "orzechy"},
	}
	if !slices.Equal(ha.lists[0].Items, want) {
		t.Errorf("sent %+v, want %+v", ha.lists[0].Items, want)
	}

	form := listForm(t, h, at+"/shopping", "0")
	form.Set("list", fingerprint([]shoppingItem{{Item: homeassistant.Item{Name: "masło", Quantity: "200 g (zimne, czyli prosto z lodówki)", Text: "200 g masła (zimne, czyli prosto z lodówki)"}}}))
	if rec := do(h, "POST", at+"/shopping", form, nil); rec.Code != http.StatusSeeOther || !strings.Contains(rec.Header().Get("Location"), "changed=1") || len(ha.lists) != 1 {
		t.Errorf("a list from before the update: %d, %d lists", rec.Code, len(ha.lists))
	}
}
