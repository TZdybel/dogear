package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TZdybel/dogear/internal/ai"
	"github.com/TZdybel/dogear/internal/homeassistant"
	"github.com/TZdybel/dogear/internal/i18n"
	"github.com/TZdybel/dogear/internal/importer"
	"github.com/TZdybel/dogear/internal/lang"
	"github.com/TZdybel/dogear/internal/settings"
	"github.com/TZdybel/dogear/internal/store"
	"github.com/TZdybel/dogear/internal/video"
)

// change saves a form of the settings page, and wants to be led back to it.
func change(t *testing.T, h http.Handler, form url.Values, part string) {
	t.Helper()
	rec := do(h, "POST", "/settings", form, map[string]string{"Sec-Fetch-Site": "same-origin"})
	if want := "/settings?saved=" + part + "#" + part; rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != want {
		t.Fatalf("%v: %d to %q, want %q", form, rec.Code, rec.Header().Get("Location"), want)
	}
}

func storedSettings(t *testing.T, st *store.Store) map[string]string {
	t.Helper()
	got, err := st.Settings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// TestChangeLanguage: the language counts from the next page on, for everyone.
func TestChangeLanguage(t *testing.T) {
	st := openStore(t)
	h := newTestServerWith(t, st)
	at := mustSave(t, h, "/recipes", url.Values{"title": {"Soup"}})
	wantText(t, body(t, h, "/settings", nil), `<html lang="en"`, `value="en" checked><span lang="en">English</span>`, `value="pl"><span lang="pl">Polski</span>`,
		"For everyone at home. New recipes are in this language too")

	change(t, h, url.Values{"language": {"pl"}}, "language")
	wantText(t, body(t, h, "/settings?saved=language", nil), `<html lang="pl"`, `value="pl" checked>`, `value="en"><span lang="en">English</span>`, "Zapisano")
	wantText(t, body(t, h, "/", nil), `<html lang="pl"`, "Przepisy")
	wantText(t, body(t, h, at, nil), "Nasza ocena")
	wantText(t, do(h, "GET", "/nope", nil, nil).Body.String(), "Nie ma takiej strony")
	var m manifest
	if err := json.Unmarshal([]byte(body(t, h, "/manifest.webmanifest", nil)), &m); err != nil || m.Lang != "pl" || !strings.HasPrefix(m.Description, "Przepisy") {
		t.Errorf("manifest: %+v %v", m, err)
	}
	if m.ID != "/" || m.Scope != "/" || m.StartURL != "/" {
		t.Errorf("installed apps would lose their identity: %+v", m)
	}
	change(t, h, url.Values{"language": {"en"}}, "language")
	wantText(t, body(t, h, "/", nil), `<html lang="en"`, "Recipes")
}

// TestCheckModel: a name that Google doesn't know is refused at once. If Google
// can't be asked, the name is saved.
func TestCheckModel(t *testing.T) {
	st := openStore(t)
	var asked []string
	var answer error
	h := newTestServerOptions(t, st, func(o *Options) {
		o.Settings = openSettings(t, st, settings.Options{})
		o.CheckModel = func(_ context.Context, name string) error {
			asked = append(asked, name)
			return answer
		}
	})
	answer = fmt.Errorf("%w: gemini-x", ai.ErrModel)
	rec := do(h, "POST", "/settings", url.Values{"gemini_model": {" gemini-x "}}, nil)
	if rec.Code != http.StatusUnprocessableEntity || len(storedSettings(t, st)) != 0 {
		t.Errorf("%d, stored %v", rec.Code, storedSettings(t, st))
	}
	wantText(t, rec.Body.String(), "Google has no Gemini model with this name", `value=" gemini-x "`, `aria-invalid="true"`)

	answer = ai.ErrBusy
	change(t, h, url.Values{"gemini_model": {"gemini-y"}}, "imports")
	answer = nil
	change(t, h, url.Values{"gemini_model": {"gemini-z"}}, "imports")
	if got := storedSettings(t, st)["gemini_model"]; got != "gemini-z" {
		t.Errorf("stored %q", got)
	}
	// Nothing to ask about.
	change(t, h, url.Values{"gemini_model": {""}}, "imports")
	change(t, h, url.Values{"language": {"pl"}}, "language")
	do(h, "POST", "/settings", url.Values{"gemini_model": {"../x"}}, nil)
	if want := "gemini-x gemini-y gemini-z"; strings.Join(asked, " ") != want {
		t.Errorf("asked about %q, want %q", asked, want)
	}
}

func TestChangeShoppingButton(t *testing.T) {
	st := openStore(t)
	h := newTestServerWith(t, st)
	at := recipeAddress(saveShoppingRecipe(t, st, ptr(4)))
	wantText(t, body(t, h, "/settings", nil), `name="shopping_list_button" value="true" checked`)
	wantText(t, body(t, h, at, nil), at+"/shopping")

	change(t, h, url.Values{"shopping_list_button": {"false"}}, "shopping-list") // what a switch that is off sends
	if page := body(t, h, "/settings", nil); strings.Contains(page, `value="true" checked`) {
		t.Error("the switch is still on")
	}
	if page := body(t, h, at, nil); strings.Contains(page, at+"/shopping") {
		t.Error("the button is still there")
	}
	if rec := do(h, "GET", at+"/shopping", nil, nil); rec.Code != http.StatusNotFound {
		t.Errorf("page: %d", rec.Code)
	}
	change(t, h, url.Values{"shopping_list_button": {"false", "true"}}, "shopping-list") // one that is on
	wantText(t, body(t, h, at+"/shopping", nil), "Szarlotka")
}

// TestChangeHomeAssistant sends a list to one Home Assistant after the other,
// with the real client.
func TestChangeHomeAssistant(t *testing.T) {
	st := openStore(t)
	var calls []string
	place := func(name string) string {
		s := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			calls = append(calls, name+" "+r.URL.Path+" "+r.Header.Get("Authorization"))
		}))
		t.Cleanup(s.Close)
		return s.URL
	}
	one, two := place("one"), place("two")
	h := newTestServerOptions(t, st, func(o *Options) {
		o.Settings = openSettings(t, st, settings.Options{Connect: func(address, entity string) (settings.HomeAssistant, error) {
			return homeassistant.New(address, "ha-token", entity)
		}})
	})
	at := recipeAddress(saveShoppingRecipe(t, st, ptr(4)))
	send := func() int { return sendList(t, h, at+"/shopping", []string{"0"}, htmx).Code }

	if code := send(); code != http.StatusNotFound {
		t.Errorf("nothing is set: %d", code)
	}
	change(t, h, url.Values{"shopping_list": {"script.first"}, "ha_url": {""}}, "shopping-list")
	wantText(t, body(t, h, "/settings", nil), `class="notice"`, "without Home Assistant&#39;s address", `value="script.first"`)
	if code := send(); code != http.StatusNotFound {
		t.Errorf("no address: %d", code)
	}
	change(t, h, url.Values{"shopping_list": {"script.first"}, "ha_url": {one}}, "shopping-list")
	if page := body(t, h, "/settings", nil); strings.Contains(page, `class="notice"`) || strings.Contains(page, "ha-token") || strings.Contains(page, "DOGEAR_HA_TOKEN") {
		t.Error("the page warns without a reason, or shows the token")
	}
	wantText(t, body(t, h, at+"/shopping", nil), "Send to Home Assistant")
	send()
	change(t, h, url.Values{"shopping_list": {"todo.second"}, "ha_url": {two}}, "shopping-list")
	send()
	if want := []string{"one /api/services/script/first Bearer ha-token", "two /api/services/todo/add_item Bearer ha-token"}; strings.Join(calls, "\n") != strings.Join(want, "\n") {
		t.Errorf("got %q, want %q", calls, want)
	}
	change(t, h, url.Values{"shopping_list": {""}, "ha_url": {two}}, "shopping-list")
	if code := send(); code != http.StatusNotFound || len(calls) != 2 {
		t.Errorf("no list any more: %d, %d calls", code, len(calls))
	}
}

// TestSettingsWithoutToken: a list or an address does nothing then, and the
// page says why.
func TestSettingsWithoutToken(t *testing.T) {
	st := openStore(t)
	h := newTestServerWith(t, st)
	wantText(t, body(t, h, "/settings", nil), "DOGEAR_HA_TOKEN", "ha_token")
	if strings.Contains(body(t, h, "/settings", nil), `class="notice"`) {
		t.Error("a warning, though nobody wants to send anything")
	}
	at := recipeAddress(saveShoppingRecipe(t, st, ptr(4)))
	for _, form := range []url.Values{{"shopping_list": {"todo.list"}, "ha_url": {""}}, {"shopping_list": {""}, "ha_url": {"http://ha.local:8123"}}} {
		change(t, h, form, "shopping-list")
		wantText(t, body(t, h, "/settings", nil), `<p class="notice">Nothing is sent without a token`)
		if strings.Contains(body(t, h, at+"/shopping", nil), "Send to Home Assistant") {
			t.Error("the list can be sent without a token")
		}
	}
}

func TestInsideHomeAssistant(t *testing.T) {
	st := openStore(t)
	h := newTestServerOptions(t, st, func(o *Options) {
		o.Settings = openSettings(t, st, settings.Options{UsualHomeAssistant: homeassistant.AppURL})
	})
	wantText(t, body(t, h, "/settings", nil), "Leave it empty for http://homeassistant:8123.", `name="ha_url" type="text" value="" placeholder="http://homeassistant:8123"`)
}

func TestRefusedSettings(t *testing.T) {
	st := openStore(t)
	h := newTestServerOptions(t, st, func(o *Options) { o.Settings = openSettings(t, st, settings.Options{}) })
	for _, c := range []struct {
		form url.Values
		want []string
	}{
		{url.Values{"gemini_model": {"../<x>?key="}}, []string{`value="../&lt;x&gt;?key="`, "be the name of a model"}},
		// The other field of the form keeps what was typed too.
		{url.Values{"shopping_list": {"Todo.List"}, "ha_url": {"http://ha.local:8123"}}, []string{`value="Todo.List"`, `value="http://ha.local:8123"`, "Write the name as Home Assistant shows it"}},
		{url.Values{"shopping_list": {"todo.list"}, "ha_url": {"ha.local"}}, []string{`value="todo.list"`, `value="ha.local"`, "Write only the address"}},
	} {
		rec := do(h, "POST", "/settings", c.form, nil)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%v: %d", c.form, rec.Code)
		}
		page := rec.Body.String()
		wantText(t, page, append(c.want, `aria-invalid="true"`, `role="alert"`)...)
		if n := strings.Count(page, `aria-invalid`); n != 1 {
			t.Errorf("%v: %d fields are marked", c.form, n)
		}
	}
	// The page limits the length, and so does Dogear itself.
	long := "http://" + strings.Repeat("a", settings.MaxLength)
	wantText(t, body(t, h, "/settings", nil), fmt.Sprintf(`name="ha_url" type="text" value="" placeholder="http://192.168.1.10:8123" maxlength="%d"`, settings.MaxLength))
	for _, key := range []string{"gemini_model", "shopping_list", "ha_url"} {
		rec := do(h, "POST", "/settings", url.Values{key: {long}}, nil)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("a long %s: %d", key, rec.Code)
		}
		wantText(t, rec.Body.String(), "This is too long. At most 300 characters fit.", `value="`+long+`"`)
	}
	for _, form := range []url.Values{{}, {"language": {"xx"}}, {"units": {"cups"}}, {"units": {""}}, {"shopping_list_button": {"maybe"}}, {"browser_only_note": {"maybe"}}, {"domain": {"evil.example"}}, {"ha_token": {"x"}}} {
		if rec := do(h, "POST", "/settings", form, nil); rec.Code != http.StatusBadRequest {
			t.Errorf("%v: %d", form, rec.Code)
		}
	}
	if got := storedSettings(t, st); len(got) != 0 {
		t.Errorf("stored %v", got)
	}
	for _, lang := range i18n.Languages() {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range settings.All {
			key := "refused_" + string(d.Key)
			if d.Key != settings.Language && d.Key != settings.Units && d.Key != settings.ShoppingListButton && d.Key != settings.BrowserOnlyNote && tr.T(key) == key {
				t.Errorf("%s lacks %s", lang, key)
			}
			if tr.T("refused_long") == "refused_long" {
				t.Errorf("%s lacks refused_long", lang)
			}
			if partOf[d.Key] == "" {
				t.Errorf("%s has no place on the page", d.Key)
			}
		}
	}
}

// TestSettingsFromOtherWebsites: nobody outside can change where the token of
// Home Assistant goes.
func TestSettingsFromOtherWebsites(t *testing.T) {
	st := openStore(t)
	before := map[string]string{"shopping_list": "todo.list", "ha_url": "http://ha.local:8123"}
	if err := st.SaveSettings(context.Background(), before); err != nil {
		t.Fatal(err)
	}
	h := newTestServerOptions(t, st, func(o *Options) { o.Settings = openSettings(t, st, settings.Options{}) })
	for _, headers := range []map[string]string{{"Sec-Fetch-Site": "cross-site"}, {"Sec-Fetch-Site": "same-site"}, {"Origin": "https://evil.example"}, {"Origin": "null"}} {
		for key, value := range map[string]string{
			"language": "pl", "units": "imperial", "browser_only_note": "false", "gemini_model": "x", "shopping_list_button": "false", "shopping_list": "script.unlock", "ha_url": "http://evil.example",
		} {
			if rec := do(h, "POST", "/settings", url.Values{key: {value}}, headers); rec.Code != http.StatusForbidden {
				t.Errorf("%s with %v: %d", key, headers, rec.Code)
			}
		}
	}
	// A link can't do it either.
	body(t, h, "/settings?language=pl&ha_url=http://evil.example", nil)
	if got := storedSettings(t, st); !maps.Equal(got, before) {
		t.Errorf("stored %v", got)
	}
	r := httptest.NewRequest("POST", "/settings", strings.NewReader("language=pl"))
	r.Host = "evil.example"
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != http.StatusMisdirectedRequest {
		t.Errorf("another host name: %d", rec.Code)
	}
}

// restless is a database that calls flip each time a page asks it for
// something, so that the settings can change while the page is put together.
type restless struct {
	*store.Store
	flip func()
}

func (r *restless) CountOpenImports(ctx context.Context) (int, error) {
	defer r.flip()
	return r.Store.CountOpenImports(ctx)
}

func (r *restless) ListCards(ctx context.Context) ([]store.Card, error) {
	defer r.flip()
	return r.Store.ListCards(ctx)
}

func (r *restless) ListReview(ctx context.Context, shared int64, limit int) ([]store.Import, error) {
	defer r.flip()
	return r.Store.ListReview(ctx, shared, limit)
}

func (r *restless) ListTrash(ctx context.Context) ([]store.Trashed, error) {
	defer r.flip()
	return r.Store.ListTrash(ctx)
}

func (r *restless) GetRecipe(ctx context.Context, id int64) (*store.Recipe, error) {
	defer r.flip()
	return r.Store.GetRecipe(ctx, id)
}

func (r *restless) GetImport(ctx context.Context, id int64) (*store.Import, error) {
	defer r.flip()
	return r.Store.GetImport(ctx, id)
}

// TestOnePageOneLanguage: a page looks as it did when it was asked for, also if
// someone changes the settings before it is ready.
func TestOnePageOneLanguage(t *testing.T) {
	ctx, st := context.Background(), openStore(t)
	set := openSettings(t, st, settings.Options{})
	states := []map[settings.Key]string{
		{settings.Language: "en", settings.ShoppingListButton: "true"},
		{settings.Language: "pl", settings.ShoppingListButton: "false"},
	}
	to := func(n int) {
		if err := set.Save(ctx, states[n]); err != nil {
			t.Fatal(err)
		}
	}
	// The settings change once, at the first question to the database, and stay
	// changed. Changing them back would hide what a page reads late.
	next := -1
	db := &restless{Store: st, flip: func() {
		if next >= 0 {
			to(next)
			next = -1
		}
	}}
	h := newTestServerOptions(t, st, func(o *Options) { o.Store, o.Settings = db, set })
	recipe := recipeAddress(saveShoppingRecipe(t, st, ptr(4)))
	trashed := mustSave(t, h, "/recipes", url.Values{"title": {"Soup"}})
	do(h, "POST", trashed+"/trash", nil, nil)
	do(h, "POST", "/share", url.Values{"text": {"https://example.com/a"}}, nil)

	for _, c := range []struct {
		method, path string
		form         url.Values
	}{
		{"GET", "/", nil},
		{"GET", "/settings?saved=language", nil},
		{"GET", "/review?added=1", nil},
		{"GET", "/review/1/text", nil},
		{"GET", "/add", nil},
		{"GET", "/trash", nil},
		{"GET", "/recipes/new", nil},
		{"GET", "/nope", nil},
		{"GET", recipe + "?servings=8", nil},
		{"GET", recipe + "/edit", nil},
		{"GET", recipe + "/shopping", nil},
		{"POST", "/recipes", url.Values{"title": {""}}},
		{"POST", "/links", url.Values{"link": {"nothing"}}},
		{"POST", "/settings", url.Values{"gemini_model": {"a/b"}}},
	} {
		for n := range states {
			to(n)
			want := do(h, c.method, c.path, c.form, nil)
			next = 1 - n
			got := do(h, c.method, c.path, c.form, nil)
			if next >= 0 {
				t.Errorf("%s %s: nothing changed meanwhile", c.method, c.path)
				next = -1
			}
			if got.Code != want.Code || got.Body.String() != want.Body.String() {
				t.Errorf("%s %s in %s: the page is mixed", c.method, c.path, states[n][settings.Language])
			}
		}
	}
}

// TestChangeEverythingAtOnce changes all settings while people use Dogear and
// imports run. It is of use only with the race detector.
func TestChangeEverythingAtOnce(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	st := openStore(t)

	var mu sync.Mutex
	models, slow := map[string]int{}, make(chan struct{})
	google := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		_, model, _ := strings.Cut(r.URL.Path, "/models/")
		model, _, _ = strings.Cut(model, ":")
		mu.Lock()
		models[model]++
		mu.Unlock()
		text := `{}` // about foods and names
		if strings.Contains(string(data), "Naleśniki") {
			<-slow // so that the settings change while an import runs
			text = `{"has_recipe":true,"title":"Naleśniki","sections":[{"name":null,"ingredients":[{"original":"2 jajka","name":"jajko","name_after_amount":"jajka","amount":2,"unit":"piece","amount_source":"stated"}]}],"steps":[{"text":"Smaż 2 minuty.","source":"stated"}],"missing":[]}`
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"candidates": []any{map[string]any{
			"content": map[string]any{"role": "model", "parts": []any{map[string]any{"text": text}}}, "finishReason": "STOP",
		}}})
	}))
	defer google.Close()

	ha := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer ha.Close()
	set := openSettings(t, st, settings.Options{
		Start: map[settings.Key]string{settings.GeminiModel: "model-0", settings.ShoppingList: "todo.list0", settings.HomeAssistantURL: ha.URL},
		Connect: func(address, entity string) (settings.HomeAssistant, error) {
			return homeassistant.New(address, "ha-token", entity)
		},
	})
	gemini, err := ai.NewGemini(ctx, "key", func() string { return set.Current().GeminiModel }, google.URL)
	if err != nil {
		t.Fatal(err)
	}
	films, err := video.Open(filepath.Join(t.TempDir(), "videos"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = films.Close() }()
	worker := importer.New(importer.Worker{Store: st, AI: gemini, Videos: films, Language: func() *lang.Pack { return lang.Of(set.Current().Language) }, Logger: slog.New(slog.DiscardHandler)})
	h := newTestServerOptions(t, st, func(o *Options) { o.Settings, o.Wake = set, worker.Wake })
	at := recipeAddress(saveShoppingRecipe(t, st, ptr(4)))
	list := listForm(t, h, at+"/shopping", "0")

	var imports []int64
	for n := range 5 {
		id, _, err := st.AddImport(ctx, store.NewImport{Text: fmt.Sprintf("Naleśniki %d. 2 jajka. Smaż 2 minuty.", n)}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		imports = append(imports, id)
	}
	var running, people sync.WaitGroup
	running.Go(func() { worker.Run(ctx) })
	defer running.Wait()
	defer stop()

	const rounds = 25
	for person := range 2 {
		people.Go(func() {
			for n := range rounds {
				form := url.Values{
					"language": {[]string{"en", "pl"}[n%2]}, "units": {[]string{"metric", "imperial"}[n%2]}, "gemini_model": {fmt.Sprint("model-", n%3)},
					"shopping_list_button": {fmt.Sprint(n%4 != 0)}, "shopping_list": {fmt.Sprintf("todo.list%d_%d", person, n%3)}, "ha_url": {ha.URL},
				}
				if rec := do(h, "POST", "/settings", form, nil); rec.Code != http.StatusSeeOther {
					t.Errorf("saving: %d", rec.Code)
				}
				if n == rounds/2 && person == 0 {
					close(slow)
				}
			}
		})
	}
	for _, path := range []string{"/", "/settings", "/review", at + "?servings=8", at + "/shopping", "/manifest.webmanifest", "/export"} {
		people.Go(func() {
			for range rounds {
				if rec := do(h, "GET", path, nil, nil); rec.Code != http.StatusOK && (path != at+"/shopping" || rec.Code != http.StatusNotFound) {
					t.Errorf("%s: %d", path, rec.Code)
				}
			}
		})
	}
	people.Go(func() {
		for range rounds {
			if rec := do(h, "POST", at+"/shopping", list, htmx); rec.Code != http.StatusOK && rec.Code != http.StatusNotFound {
				t.Errorf("sending: %d", rec.Code)
			}
		}
	})
	people.Wait()

	for _, id := range imports {
		var i *store.Import
		for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
			if i, err = st.GetImport(ctx, id); err != nil {
				t.Fatal(err)
			}
			if i.Status == store.Ready || time.Now().After(deadline) {
				break
			}
		}
		if i.Status != store.Ready || i.Draft == nil || lang.Get(i.Draft.Recipe.Language) == nil {
			t.Errorf("import %d is %s %q", id, i.Status, i.Reason)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	for model := range models {
		if !strings.HasPrefix(model, "model-") {
			t.Errorf("asked %q", model)
		}
	}
	if len(models) == 0 {
		t.Error("nobody was asked")
	}
}
