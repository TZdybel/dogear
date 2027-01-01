package server

import (
	"context"
	"html"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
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
	_, page, _ = strings.Cut(page, `<form class="edit"`) // not the search in the bar
	page, _, _ = strings.Cut(page, "</form>")
	for _, m := range regexp.MustCompile(`<input type="hidden" name="(\w+)" value="([^"]*)"|<textarea name="(\w+)"[^>]*>([^<]*)</textarea>|<input name="(\w+)"[^>]*? value="([^"]*)"`).FindAllStringSubmatch(page, -1) {
		for n := 1; n < 6; n += 2 {
			if m[n] != "" {
				f.Add(m[n], html.UnescapeString(m[n+1]))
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
	wantText(t, page, "Ciasto &lt;b&gt;", "sugar &lt;i&gt;", `name="agreed" value="2"`, `name="agreed_step" value="6"`, `name="rating" value="" checked`)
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
	f.Set("rating", "9")
	rec := do(h, "POST", at, f, nil)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad number: %d", rec.Code)
	}
	wantText(t, rec.Body.String(), `name="rating" value="9" checked`)
	if n := strings.Count(rec.Body.String(), `class="mark"`); n != 2 {
		t.Errorf("after an error: %d marks, want 2", n)
	}
	f = fields(rec.Body.String())
	f.Set("servings", "8")
	f.Set("rating", "9")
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
	if r.Rating == nil || *r.Rating != 9 {
		t.Errorf("rating %v, want 9", r.Rating)
	}
	if r.Author != "ola" || r.Calories != "300 kcal" || !strings.Contains(r.Original, "sugar <i>") || r.SourceURL != "https://e.com/ciasto" || r.Language != "pl" {
		t.Errorf("recipe: %+v", r)
	}

	page = body(t, h, recipeAt, nil)
	wantText(t, page, "<span class=\"unchecked guessed\"><b>~50\u00a0g</b> masła</span> <small class=\"muted\">(guessed)</small>", "<b>100\u00a0g</b> cukru</li>", `<span class="unchecked guessed">Ostudź.</span>`, "300 kcal", "sugar &lt;i&gt;")
	// Editing the saved recipe treats marks the same way.
	page = body(t, h, recipeAt+"/edit", nil)
	if n := strings.Count(page, `class="mark"`); n != 2 {
		t.Errorf("edit form: %d marks, want 2", n)
	}
	if strings.Contains(page, `name="rating"`) {
		t.Error("the edit form rates; the recipe page does that")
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

// TestVideoMarks: what comes from the video is marked in its own way, with the
// words that were said, until someone confirms or changes it.
func TestVideoMarks(t *testing.T) {
	ctx := context.Background()
	st := openStore(t)
	h := newTestServerWith(t, st)
	heard := func(amount float64, name, quote string) store.Ingredient {
		return store.Ingredient{Parts: ingredient.Parts{Amount: &amount, Unit: "tbsp", NameAfterAmount: name, Original: name}, Source: store.FromVideo, Quote: quote}
	}
	d := &store.Draft{Recipe: store.Recipe{Title: "Curry", Language: "pl",
		Sections: []store.Section{{Ingredients: []store.Ingredient{heard(1, "imbiru", "one tablespoon of <b>ginger"), heard(2, "curry", "two spoons"), heard(3, "oleju", "three")}}},
		Steps:    []store.Step{{Text: "Piecz 20 minut.", FromVideo: true}, {Text: "Duś 5 minut.", FromVideo: true}, {Text: "Podaj."}}}}
	id := finished(t, st, store.NewImport{SourceURL: "https://www.tiktok.com/@a/video/1"}, "curry", store.Result{Status: store.Ready, Draft: d})
	wantText(t, body(t, h, "/review", nil), "5 values from the video.")
	page := body(t, h, importAddress(id), nil)
	wantText(t, page, `Dots: heard in the video (<span data-count="video">5</span>)`, `<q class="quote">one tablespoon of &lt;b&gt;ginger</q>`, `class="row unchecked video"`, `class="row row-step unchecked video"`)
	if !strings.Contains(page, "<li hidden><i></i>") || strings.Contains(page, `<li hidden><i class="video">`) {
		t.Error("explains guesses, but there are none")
	}

	// The first line stays, the second is confirmed, the third changed. All
	// are in another order, and the form comes back with a mistake once.
	f := fields(page)
	for _, name := range []string{"row_id", "row_text"} {
		f[name][0], f[name][2] = f[name][2], f[name][0]
	}
	f["row_text"][0] = "4 łyżki oleju"
	f["agreed"], f["agreed_step"] = []string{"2"}, []string{"5"}
	f.Set("servings", "many")
	rec := do(h, "POST", importAddress(id), f, nil)
	wantText(t, rec.Body.String(), "one tablespoon of &lt;b&gt;ginger")
	f = fields(rec.Body.String())
	f.Set("servings", "2")
	at := mustSave(t, h, importAddress(id), f)
	r, err := st.GetRecipe(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	got := r.Sections[0].Ingredients
	if got[0].Source != "" || got[0].Quote != "" || got[1].Source != store.Confirmed || got[2].Source != store.FromVideo || got[2].Quote != "one tablespoon of <b>ginger" {
		t.Errorf("ingredients: %+v", got)
	}
	if !r.Steps[0].FromVideo || r.Steps[1].FromVideo || r.Steps[2].FromVideo {
		t.Errorf("steps: %+v", r.Steps)
	}
	page = body(t, h, at, nil)
	wantText(t, page, "<span class=\"unchecked video\"><b>1\u00a0łyżka</b> imbiru</span> <small class=\"muted\">(from the video, check)</small> <q class=\"quote\">one tablespoon of &lt;b&gt;ginger</q>",
		`<span class="unchecked video">Piecz <mark data-seconds="1200">20 minut</mark>.</span>`, "<b>2\u00a0łyżki</b> curry</li>")
	mustSave(t, h, at, fields(body(t, h, at+"/edit", nil)))
	if page = body(t, h, at, nil); strings.Count(page, "(from the video, check)") != 2 {
		t.Error("saving an untouched form changed the marks")
	}
}

// TestDraftChangedMeanwhile: a form from before the video must not turn
// guesses into checked amounts.
func TestDraftChangedMeanwhile(t *testing.T) {
	ctx := context.Background()
	st := openStore(t)
	h := newTestServerWake(t, st, func() {})
	id := finished(t, st, store.NewImport{SourceURL: "https://www.tiktok.com/@a/video/1"}, "opis", store.Result{Status: store.Ready, Reason: "blocked", Stage: store.StageWatch, Draft: cake()})
	f := fields(body(t, h, importAddress(id), nil))
	if err := st.StartVideo(ctx, id, now); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ClaimImport(ctx, now); err != nil {
		t.Fatal(err)
	}
	watched := cake()
	watched.Recipe.Title = "Ciasto z filmu"
	if err := st.FinishImport(ctx, id, store.Result{Status: store.Ready, Stage: store.StageWatched, Draft: watched}); err != nil {
		t.Fatal(err)
	}
	rec := do(h, "POST", importAddress(id), f, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("%d", rec.Code)
	}
	wantText(t, rec.Body.String(), "This draft changed while you were editing", "Ciasto z filmu")
	if cards, _ := st.ListCards(ctx); len(cards) != 0 {
		t.Error("the old form was saved")
	}
	mustSave(t, h, importAddress(id), fields(rec.Body.String()))
}

// Whoever pastes something must know where it goes, but only if it goes there.
func TestPastingNamesGoogle(t *testing.T) {
	st := openStore(t)
	id := finished(t, st, store.NewImport{Text: "nothing"}, "nothing", store.Result{Status: store.NoRecipe})
	const notice = "Dogear sends what you import to Google"
	on, off := newTestServerWake(t, st, func() {}), newTestServerWith(t, st)
	for _, path := range []string{"/add", importAddress(id) + "/text"} {
		wantText(t, body(t, on, path, nil), notice)
		if strings.Contains(body(t, off, path, nil), notice) {
			t.Errorf("%s names Google, but there is no key", path)
		}
	}
}

// TestMoods: the corgi beside each import shows where it stands, whichever corgi it is.
func TestMoods(t *testing.T) {
	st := openStore(t)
	h := newTestServerWith(t, st)
	want := map[int64]string{}
	add := func(mood string, r store.Result) {
		t.Helper()
		id := finished(t, st, store.NewImport{SourceURL: "https://www.tiktok.com/@a/video/" + strconv.Itoa(len(want)+1)}, "text", r)
		want[id] = mood
	}
	add("-happy", store.Result{Status: store.Ready, Draft: cake()})
	add("-happy", store.Result{Status: store.Ready, Reason: "video_long", Draft: cake()})
	add("", store.Result{Status: store.NeedsVideo, Draft: cake()})
	add("-sad", store.Result{Status: store.NoRecipe})
	add("-sad", store.Result{Status: store.Failed, Reason: "private"})
	for look, cookie := range map[string]string{"tori": "", "dango": "corgi=dango"} {
		page := body(t, h, "/review", map[string]string{"Cookie": cookie})
		for id, mood := range want {
			_, item, _ := strings.Cut(page, `id="import-`+strconv.FormatInt(id, 10)+`"`)
			item, _, _ = strings.Cut(item, "</li>")
			if !strings.Contains(item, `src="/static/`+look+mood+`.svg`) {
				t.Errorf("import %d with %s: want %q", id, look, mood)
			}
		}
	}
	// The two states that only a running worker makes, and links that have a recipe.
	for _, c := range []struct {
		v    linkView
		want string
	}{
		{linkView{State: string(store.Working)}, "-postman"}, {linkView{State: string(store.Queued)}, ""}, {linkView{State: string(store.Received)}, ""},
		{linkView{State: string(store.Duplicate)}, ""}, {linkView{State: string(store.Ready), RecipeID: 1}, ""}, {linkView{State: string(store.Failed), TrashedID: 1}, ""},
	} {
		if got := c.v.Mood(); got != c.want {
			t.Errorf("%+v: %q, want %q", c.v, got, c.want)
		}
	}
}

// scenes are the links on the page that show the corgi fetching the recipe, with
// what she does.
func scenes(page string) map[string]string {
	found := map[string]string{}
	for _, item := range strings.Split(page, `<li class="box link`)[1:] {
		_, id, _ := strings.Cut(item, `id="import-`)
		id, _, _ = strings.Cut(id, `"`)
		if m := regexp.MustCompile(`<svg class="scene scene-(\w+)( scene-run)?"`).FindAllStringSubmatch(item, -1); m != nil {
			found[id] += m[0][1]
			if len(m) > 1 {
				found[id] += " twice"
			}
		}
	}
	return found
}

func TestSceneOfEachState(t *testing.T) {
	for _, c := range []struct {
		v    linkView
		want string
	}{
		{linkView{State: string(store.Queued)}, "queued"},
		{linkView{State: string(store.Queued), Watching: true}, "queued"},
		{linkView{State: string(store.Working)}, "reading"},
		{linkView{State: string(store.Working), Watching: true}, "watching"},
		{linkView{State: string(store.Ready)}, "ready"},
		{linkView{State: string(store.Failed)}, "failed"},
		{linkView{State: string(store.NoRecipe)}, "failed"},
		{linkView{State: string(store.Received)}, ""},
		{linkView{State: string(store.NeedsVideo)}, ""},
		{linkView{State: string(store.Duplicate)}, ""},
		{linkView{State: string(store.Ready), RecipeID: 1}, ""},
		{linkView{State: string(store.Failed), TrashedID: 1}, ""},
	} {
		if got := c.v.scene(); got != c.want {
			t.Errorf("%+v: %q, want %q", c.v, got, c.want)
		}
	}
}

// The corgi fetches the link that is being read, or else the one that was just
// added, and never two at once.
func TestOneScene(t *testing.T) {
	ctx := context.Background()
	st := openStore(t)
	h := newTestServerWith(t, st)
	ready := finished(t, st, store.NewImport{SourceURL: "https://e.com/1"}, "text", store.Result{Status: store.Ready, Draft: cake()})
	first, _, err := st.AddImport(ctx, store.NewImport{SourceURL: "https://e.com/2"}, now)
	if err != nil {
		t.Fatal(err)
	}
	last, _, err := st.AddImport(ctx, store.NewImport{SourceURL: "https://e.com/3"}, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	want := func(address string, id int64, scene string) {
		t.Helper()
		found := scenes(body(t, h, address, nil))
		if id == 0 && len(found) == 0 {
			return
		}
		if len(found) != 1 || found[strconv.FormatInt(id, 10)] != scene {
			t.Errorf("%s: %v, want %q for %d", address, found, scene, id)
		}
	}
	added := func(id int64) string { return "/review?added=" + strconv.FormatInt(id, 10) }

	want("/review", 0, "")
	want("/review?added=999", 0, "")
	want(added(last), last, "queued")
	want(added(ready), ready, "ready")

	if i, err := st.ClaimImport(ctx, now.Add(time.Hour)); err != nil || i == nil || i.ID != first {
		t.Fatalf("claim: %+v %v", i, err)
	}
	want("/review", first, "reading")
	want(added(last), first, "reading") // not the new one: that one still waits
	want(added(first), first, "reading")

	// The list is loaded again every few seconds. If anything in the scene were
	// different then, the motion could start anew.
	scene := func(headers map[string]string) string {
		_, rest, _ := strings.Cut(do(h, "GET", "/review?highlight=1", nil, headers).Body.String(), "<svg class=\"scene ")
		rest, _, _ = strings.Cut(rest, "</svg>")
		return rest
	}
	if whole, part := scene(nil), scene(htmx); whole == "" || whole != part || part != scene(htmx) {
		t.Error("the scene changes when the list is loaded again")
	}
	// htmx would break it, see scene.html.
	if part := scene(htmx); strings.Contains(part, " id=") || !strings.Contains(part, `url(#dog-body)`) {
		t.Error("the scene has an id, or no colours from outside")
	}
	if page := body(t, h, "/review", nil); strings.Count(page, `id="dog-body"`) != 1 || strings.Contains(do(h, "GET", "/review", nil, htmx).Body.String(), `id="dog-`) {
		t.Error("the colours of the scene are not on the page once, outside the list")
	}

	if err := st.FinishImport(ctx, first, store.Result{Status: store.Failed, Reason: "private"}); err != nil {
		t.Fatal(err)
	}
	want("/review", 0, "")
	want(added(first), first, "failed")
}

// She comes back with what she ran for, also on a page that does not know which
// link was added: someone opened it again, or shared from another phone.
func TestSceneComesBack(t *testing.T) {
	ctx := context.Background()
	st := openStore(t)
	h := newTestServerWith(t, st)
	var ids []int64
	for n := range 3 {
		id, _, err := st.AddImport(ctx, store.NewImport{SourceURL: "https://e.com/" + strconv.Itoa(n)}, now.Add(time.Duration(n)*time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	// refresh loads the list as the open page does, with what the page has now.
	shown := ""
	refresh := func(id int64, scene string) {
		t.Helper()
		page := do(h, "GET", "/review?highlight=0&scene="+shown, nil, htmx).Body.String()
		m := regexp.MustCompile(`name="scene" value="([^"]*)"`).FindStringSubmatch(page)
		if m == nil {
			t.Fatal("the list does not say which scene it has")
		}
		shown = m[1]
		if found := scenes(page); len(found) != 1 || found[strconv.FormatInt(id, 10)] != scene || shown != strconv.FormatInt(id, 10)+"-"+scene {
			t.Errorf("%v, shown %q, want %q for %d", found, shown, scene, id)
		}
		if first := regexp.MustCompile(`id="import-(\d+)"`).FindStringSubmatch(page); first[1] != strconv.FormatInt(id, 10) {
			t.Errorf("link %s is above the scene", first[1])
		}
	}
	claim := func(id int64) {
		t.Helper()
		if i, err := st.ClaimImport(ctx, now.Add(time.Hour)); err != nil || i == nil || i.ID != id {
			t.Fatalf("claim: %+v %v", i, err)
		}
	}
	finish := func(id int64, r store.Result) {
		t.Helper()
		if err := st.FinishImport(ctx, id, r); err != nil {
			t.Fatal(err)
		}
	}

	claim(ids[0])
	refresh(ids[0], "reading")
	finish(ids[0], store.Result{Status: store.Ready, Draft: cake()})
	claim(ids[1]) // the worker goes on at once
	refresh(ids[0], "ready")
	refresh(ids[1], "reading")
	finish(ids[1], store.Result{Status: store.Failed, Reason: "private"})
	refresh(ids[1], "failed")
	refresh(ids[1], "failed") // nothing else is going on, so she stays

	// A page that shows nonsense, or a link that is gone, has no scene.
	for _, bad := range []string{"", "x", "999-reading", "-"} {
		if found := scenes(do(h, "GET", "/review?scene="+bad, nil, htmx).Body.String()); len(found) != 0 {
			t.Errorf("scene=%q: %v", bad, found)
		}
	}
}

// The scene has the chosen corgi, says nothing to screen readers, and shows the
// picture of the post on the recipe in her mouth.
func TestSceneCorgiAndPicture(t *testing.T) {
	const drawn = `fill="#fff3e0"` // the plate that stands in for a missing picture
	st := openStore(t)
	h := newTestServerWith(t, st)
	plain := finished(t, st, store.NewImport{SourceURL: "https://e.com/1"}, "text", store.Result{Status: store.Ready, Draft: cake()})
	at := "/review?highlight=" + strconv.FormatInt(plain, 10)

	page := body(t, h, at, nil)
	wantText(t, page, `aria-hidden="true"`, `<p role="status">`, toriBlack, drawn)
	if strings.Contains(page, "<image") {
		t.Error("a picture that the post does not have")
	}
	if dango := body(t, h, at, map[string]string{"Cookie": "corgi=dango"}); strings.Contains(dango, toriBlack) || !strings.Contains(dango, `<svg class="scene scene-ready`) {
		t.Error("the scene does not show Dango")
	}

	ctx := context.Background()
	id, _, err := st.AddImport(ctx, store.NewImport{SourceURL: "https://e.com/2"}, now)
	if err != nil {
		t.Fatal(err)
	}
	i, err := st.ClaimImport(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	i.SourceText, i.Cover = "text", "0123456789abcdef.jpg"
	if err := st.SaveImportSource(ctx, i); err != nil {
		t.Fatal(err)
	}
	if err := st.FinishImport(ctx, id, store.Result{Status: store.Ready, Draft: cake()}); err != nil {
		t.Fatal(err)
	}
	page = body(t, h, "/review?highlight="+strconv.FormatInt(id, 10), nil)
	wantText(t, page, `<image href="`+smallCover(i.Cover)+`"`)
	if strings.Contains(page, drawn) || strings.Contains(page, `class="link-pic"`) {
		t.Error("the picture is on the recipe and somewhere else too")
	}
}

// toriBlack is the colour of Tori's back, which Dango does not have.
const toriBlack = `"#3a3736"`

// TestDraftBubble: the corgi explains what is left to check, or says that nothing is.
// A form without marks has no corgi.
func TestDraftBubble(t *testing.T) {
	st := openStore(t)
	h := newTestServerWith(t, st)
	draft := func(url string, status store.Status, reason string, d *store.Draft) string {
		return body(t, h, importAddress(finished(t, st, store.NewImport{SourceURL: url}, "text", store.Result{Status: status, Reason: reason, Draft: d})), nil)
	}
	of := func(source store.AmountSource, missing ...string) *store.Draft {
		return &store.Draft{Missing: missing, Recipe: store.Recipe{Title: "Tea", Language: "en", Sections: []store.Section{{Ingredients: []store.Ingredient{
			{ID: 1, Source: source, Parts: ingredient.Parts{Amount: ptr(1.0), Unit: "l", Name: "water", Original: "1 l water"}},
		}}}}}
	}
	const unsure, sure = `<div data-while="unsure">`, `<p data-while="sure"><strong>Everything is right.`
	page := draft("https://e.com/1", store.Ready, "", of(store.Guessed))
	wantText(t, page, unsure, `<span data-count="guessed">1</span>`, `<p data-while="sure" hidden>`, `data-sure="/static/tori-happy.svg`)
	page = draft("https://e.com/2", store.Ready, "", of(store.Stated))
	wantText(t, page, sure, `src="/static/tori-happy.svg`)
	if strings.Contains(page, unsure) {
		t.Error("unsure about a draft without marks")
	}
	// Something is missing, so not everything is right, also once all lines are checked.
	for n, source := range []store.AmountSource{store.Stated, store.Guessed} {
		page = draft("https://e.com/missing/"+strconv.Itoa(n), store.Ready, "", of(source, "time"))
		wantText(t, page, "Missing: time.", `data-sure="/static/tori.svg`)
		if strings.Contains(page, "Everything is right") || strings.Contains(page, "tori-happy.svg") {
			t.Errorf("%q: praises a draft that lacks something", source)
		}
	}
	for _, page := range []string{body(t, h, "/recipes/new", nil), draft("https://e.com/4", store.NoRecipe, "", nil)} {
		if strings.Contains(page, `id="says"`) {
			t.Error("a form without marks has a corgi that explains them")
		}
	}
}

// TestNoRecipeTriedAgain: a website can be read once more, because it may have a
// recipe by now. The same text or video would only give the same answer.
func TestNoRecipeTriedAgain(t *testing.T) {
	st := openStore(t)
	on, off := newTestServerWake(t, st, func() {}), newTestServerWith(t, st)
	none := store.Result{Status: store.NoRecipe, Draft: &store.Draft{}}
	watched := none
	watched.Reason, watched.Stage = "not_in_video", store.StageWatched
	for name, c := range map[string]struct {
		n     store.NewImport
		r     store.Result
		again bool
	}{
		"website":     {store.NewImport{SourceURL: "https://e.com/news"}, none, true},
		"pasted text": {store.NewImport{Text: "nothing"}, none, false},
		"both":        {store.NewImport{SourceURL: "https://e.com/pasted", Text: "nothing"}, none, false},
		"video":       {store.NewImport{SourceURL: "https://www.tiktok.com/@a/video/1"}, watched, false},
	} {
		id := finished(t, st, c.n, "nothing", c.r)
		button := `action="` + importAddress(id) + `/import"`
		if got := strings.Contains(body(t, on, "/review", nil), button); got != c.again {
			t.Errorf("%s: can be tried again: %v, want %v", name, got, c.again)
		}
		if strings.Contains(body(t, off, "/review", nil), button) {
			t.Errorf("%s: can be tried again without a key", name)
		}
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

	// With a recipe it is not to review any more, also from the trash.
	for _, to := range []string{"", "/trash", "/restore"} {
		if to != "" {
			do(h, "POST", "/recipes/1"+to, nil, nil)
		}
		page = body(t, h, "/review", nil)
		wantText(t, page, `class="badge">2<`)
		if strings.Contains(page, `id="import-2"`) {
			t.Errorf("still to review after %q", to)
		}
	}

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

// TestLinkOnlyOnce: a link with a recipe is not imported again, and the page
// says where the recipe is.
func TestLinkOnlyOnce(t *testing.T) {
	st := openStore(t)
	h := newTestServerWake(t, st, func() {})
	const link = "https://e.com/ciasto"
	id := finished(t, st, store.NewImport{SourceURL: link, PageURL: link}, "flour 200 g", store.Result{Status: store.Ready, Draft: cake()})
	open := fields(body(t, h, importAddress(id), nil)) // also open on another phone
	mustSave(t, h, importAddress(id), open)
	again := func(want ...string) {
		t.Helper()
		for path, field := range map[string]string{"/links": "link", "/share": "text"} {
			rec := do(h, "POST", path, url.Values{field: {link}}, nil)
			if at := rec.Header().Get("Location"); at != "/review?existing=1" {
				t.Fatalf("%s: %d %s", path, rec.Code, at)
			}
			page := body(t, h, "/review?existing=1", nil)
			wantText(t, page, append(want, "This link is already here.")...)
			for _, way := range []string{`action="/review/1/`, `href="/review/1`} {
				if strings.Contains(page, way) {
					t.Errorf("there is still a way to add it: %s", way)
				}
			}
		}
		if i, err := st.ClaimImport(context.Background(), now); i != nil || err != nil {
			t.Errorf("it was started: %+v %v", i, err)
		}
	}
	again("already in the cookbook", `href="/recipes/1"`)
	do(h, "POST", "/recipes/1/trash", nil, nil)
	again("in the trash", `action="/recipes/1/restore"`)
	for _, path := range []string{"", "/text", "/video"} {
		if rec := do(h, "GET", importAddress(id)+path, nil, nil); rec.Header().Get("Location") != "/review?existing=1" {
			t.Errorf("GET %s: %d %s", path, rec.Code, rec.Header().Get("Location"))
		}
	}
	if rec := do(h, "POST", importAddress(id), open, nil); !strings.Contains(rec.Body.String(), "be added twice") {
		t.Errorf("a draft that was still open: %d", rec.Code)
	}
	do(h, "POST", "/recipes/1/restore", nil, nil)
	if cards, _ := st.ListCards(context.Background()); len(cards) != 1 {
		t.Errorf("%d recipes, want 1", len(cards))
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
	wantText(t, page, "Dogear needs a Gemini API key", `href="/review/1"`)
	if strings.Contains(page, "/import") || strings.Contains(page, "/text") {
		t.Error("an import is offered without a key")
	}
	do(h, "POST", "/review/1/import", nil, nil)
	if i, _ := st.GetImport(context.Background(), 1); i.Status != store.Received {
		t.Errorf("status %s", i.Status)
	}
}
