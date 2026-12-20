package server

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/store"
)

func pack(t *testing.T, files map[string]string) string {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, data := range files {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(w, data)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func unpack(t *testing.T, data string) map[string]string {
	t.Helper()
	z, err := zip.NewReader(strings.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range z.File {
		in, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(in)
		if err != nil {
			t.Fatal(err)
		}
		files[f.Name] = string(content)
	}
	return files
}

// load sends a copy and returns what the page says about it.
func load(t *testing.T, h http.Handler, data string) url.Values {
	t.Helper()
	rec := send(t, h, "/settings/copy", "copy", data, script)
	to, err := url.Parse(rec.Header().Get("Location"))
	if rec.Code != http.StatusSeeOther || err != nil || to.Path != "/settings" {
		t.Fatalf("loading: %d %s", rec.Code, rec.Body)
	}
	return to.Query()
}

func wantCounts(t *testing.T, got url.Values, loaded, links, known, broken string) {
	t.Helper()
	if got.Get("loaded") != loaded || got.Get("links") != links || got.Get("known") != known || got.Get("broken") != broken {
		t.Errorf("counts: %v, want %s %s %s %s", got, loaded, links, known, broken)
	}
}

// same makes two exports comparable: numbers and the names of pictures are
// given anew, and so is the time of the export.
func same(export string) string {
	for _, r := range []struct{ from, to string }{
		{`"exported_at":"[^"]*"`, ""}, {`"id": \d+`, ""}, {`pictures/[0-9a-f]{32}`, "pictures/x"},
	} {
		export = regexp.MustCompile(r.from).ReplaceAllString(export, r.to)
	}
	return export
}

// fullCookbook has something of everything.
func fullCookbook(t *testing.T) (*store.Store, http.Handler) {
	t.Helper()
	ctx := context.Background()
	st := openStore(t)
	h := newTestServerWake(t, st, func() {})
	photo := func(w, height int) string {
		var b bytes.Buffer
		if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, w, height))); err != nil {
			t.Fatal(err)
		}
		var cover struct{ Name string }
		if err := json.Unmarshal(send(t, h, "/pictures", "picture", b.String(), nil).Body.Bytes(), &cover); err != nil || cover.Name == "" {
			t.Fatal("no picture", err)
		}
		return cover.Name
	}
	at := now.AddDate(0, 0, -3)
	tick := func() time.Time { at = at.Add(time.Second + time.Millisecond); return at }
	add := func(r store.Recipe) int64 {
		id, err := st.CreateRecipe(ctx, &r, tick())
		if err != nil {
			t.Fatal(err)
		}
		return id
	}

	r := cake().Recipe
	r.Cover, r.Original, r.SourceURL = strings.Replace(photo(80, 60), ".jpg", "-300-700-400.jpg", 1), "mąka\n200 g", "https://e.com/strona"
	r.Author, r.Calories, r.Servings = "Ktoś", "300 kcal", ptr(4)
	r.Sections[0].Ingredients = append(r.Sections[0].Ingredients,
		store.Ingredient{Parts: ingredient.Parts{Amount: ptr(1.0), AmountMax: ptr(1.5), Unit: "tbsp", NameAfterAmount: "miodu", Remark: "płynnego", Original: "honey"}, Source: store.FromVideo, Quote: `a "spoon"`},
		store.Ingredient{Parts: ingredient.Parts{Unit: "to_taste", Name: "sól", Original: "sól"}, Source: store.Confirmed})
	r.Sections = append(r.Sections, store.Section{Name: "Krem", Ingredients: []store.Ingredient{{Parts: ingredient.Parts{Name: "2 x 400 g czegoś", Original: "?"}}}})
	r.Steps = append(r.Steps, store.Step{Text: "Piecz 20 minut", FromVideo: true})
	id := add(r)
	do(h, "POST", recipeAddress(id)+"/rating", url.Values{"rating": {"0"}}, nil)
	do(h, "POST", recipeAddress(id)+"/notes", url.Values{"notes": {"mniej cukru\n\nwięcej soli"}}, nil)
	add(store.Recipe{Title: "Druga ze strony", Language: "en", SourceURL: "https://e.com/strona", Cover: photo(30, 30)})
	gone := add(store.Recipe{Title: "Usunięty", Language: "pl", SourceURL: "https://e.com/usuniety", Rating: ptr(7)})
	if err := st.TrashRecipe(ctx, gone, now.AddDate(0, 0, -2)); err != nil {
		t.Fatal(err)
	}

	post := "https://www.tiktok.com/@a/video/"
	link := func(n store.NewImport, text string, res store.Result) {
		_, _, err := st.AddImport(ctx, n, tick())
		if err != nil {
			t.Fatal(err)
		}
		i, err := st.ClaimImport(ctx, at)
		if err != nil || i == nil {
			t.Fatal("not claimed", err)
		}
		i.PageURL, i.Title, i.Author = n.PageURL, "Tytuł", "Kasia"
		if text != "" {
			i.SourceText = text
		}
		if err := st.SaveImportSource(ctx, i); err != nil {
			t.Fatal(err)
		}
		if err := st.FinishImport(ctx, i.ID, res); err != nil {
			t.Fatal(err)
		}
	}
	short := cake()
	short.Missing, short.Where = []string{"steps", "time"}, map[string][]string{"time": {"pieczenie"}}
	link(store.NewImport{SourceURL: "https://vm.tiktok.com/x1", PageURL: post + "1"}, "opis", store.Result{Status: store.NeedsVideo, Stage: store.StageWatch, Draft: short})
	link(store.NewImport{SourceURL: post + "2", PageURL: post + "2"}, "opis", store.Result{Status: store.Ready, Reason: "login", Stage: store.StageWatch, Draft: short})
	link(store.NewImport{SourceURL: post + "3", PageURL: post + "3"}, "", store.Result{Status: store.Failed, Reason: "login"})
	link(store.NewImport{Text: "cały przepis"}, "", store.Result{Status: store.Ready, Draft: cake()})
	if _, _, err := st.AddImport(ctx, store.NewImport{SourceURL: "https://e.com/czeka", PageURL: "https://e.com/czeka", Wait: true}, tick()); err != nil {
		t.Fatal(err)
	}
	return st, h
}

func TestCopyRoundTrip(t *testing.T) {
	ctx := context.Background()
	_, h := fullCookbook(t)
	wantText(t, body(t, h, "/settings", nil), `action="/settings/copy"`, "Load a copy")
	export := do(h, "GET", "/export", nil, nil).Body.String()
	before := unpack(t, export)

	st := openStore(t)
	empty := newTestServerWake(t, st, func() {})
	got := load(t, empty, export)
	wantCounts(t, got, "3", "5", "0", "0")
	wantText(t, body(t, empty, "/settings?"+got.Encode(), nil), "New recipes: 3. New links and drafts: 5.")
	if i, err := st.ClaimImport(ctx, now.AddDate(1, 0, 0)); err != nil || i != nil {
		t.Errorf("loading a copy started an import: %+v %v", i, err)
	}
	after := unpack(t, do(empty, "GET", "/export", nil, nil).Body.String())
	if a, b := same(before["dogear.json"]), same(after["dogear.json"]); a != b {
		t.Errorf("another export:\n%s\n\n%s", a, b)
	}
	if len(before) != len(after) {
		t.Errorf("%d files, then %d", len(before), len(after))
	}
	// The pages work, and the cookbook shows the same part of the photo.
	cards, err := st.ListCards(ctx)
	if err != nil || len(cards) != 2 {
		t.Fatal(cards, err)
	}
	for _, c := range cards {
		wantText(t, body(t, empty, recipeAddress(c.ID), nil), "/pictures/")
		if rec := do(empty, "GET", smallCover(c.Cover), nil, nil); rec.Code != http.StatusOK {
			t.Errorf("picture %s: %d", c.Cover, rec.Code)
		}
	}
	if !strings.HasSuffix(cards[1].Cover, "-300-700-400.jpg") {
		t.Errorf("cover %s", cards[1].Cover)
	}
	body(t, empty, "/review", nil)

	// Once more: nothing is added, also after changes and from the trash.
	if err := st.TrashRecipe(ctx, cards[0].ID, now); err != nil {
		t.Fatal(err)
	}
	if err := st.SetNotes(ctx, cards[1].ID, "inne"); err != nil {
		t.Fatal(err)
	}
	links, err := st.ListImports(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.RemoveImport(ctx, links[0].ID, now); err != nil {
		t.Fatal(err)
	}
	got = load(t, empty, export)
	wantCounts(t, got, "0", "0", "8", "0")
	wantText(t, body(t, empty, "/settings?"+got.Encode(), nil), "Already here: 8.")
	if r, err := st.GetRecipe(ctx, cards[1].ID); err != nil || r.Notes != "inne" {
		t.Errorf("changed by the copy: %+v %v", r, err)
	}
}

// TestCopyNextToOtherThings: what came here since is not touched or doubled.
func TestCopyNextToOtherThings(t *testing.T) {
	ctx := context.Background()
	_, h := fullCookbook(t)
	export := do(h, "GET", "/export", nil, nil).Body.String()

	st := openStore(t)
	other := newTestServerWake(t, st, func() {})
	mine, err := st.CreateRecipe(ctx, &store.Recipe{Title: "Moje", Language: "pl", SourceURL: "https://e.com/strona"}, now)
	if err != nil {
		t.Fatal(err)
	}
	// The same post, this time under its long address, and one whose recipe is in the trash of the copy.
	kept := finished(t, st, store.NewImport{SourceURL: "https://www.tiktok.com/@a/video/1", PageURL: "https://www.tiktok.com/@a/video/1"}, "", store.Result{Status: store.Ready, Draft: cake()})
	open := finished(t, st, store.NewImport{SourceURL: "https://e.com/usuniety", PageURL: "https://e.com/usuniety"}, "", store.Result{Status: store.Ready, Draft: cake()})
	wantCounts(t, load(t, other, export), "1", "4", "3", "0")
	if r, err := st.GetRecipe(ctx, mine); err != nil || r.Title != "Moje" {
		t.Error(r, err)
	}
	for _, id := range []int64{kept, open} {
		if i, err := st.GetImport(ctx, id); err != nil || i.Status != store.Ready || i.Draft == nil {
			t.Errorf("import %d: %+v %v", id, i, err)
		}
	}
}

// TestCopyFromFirstVersion: 1.0.0 wrote less into the file.
func TestCopyFromFirstVersion(t *testing.T) {
	ctx := context.Background()
	_, h := fullCookbook(t)
	files := unpack(t, do(h, "GET", "/export", nil, nil).Body.String())
	var all map[string]any
	if err := json.Unmarshal([]byte(files["dogear.json"]), &all); err != nil {
		t.Fatal(err)
	}
	removed := map[string]bool{}
	for _, list := range []string{"recipes", "to_review"} {
		for _, v := range all[list].([]any) {
			for _, field := range []string{"picture_square", "page_url", "stage", "pasted", "missing_about"} {
				if m := v.(map[string]any); m[field] != nil {
					delete(m, field)
					removed[field] = true
				}
			}
		}
	}
	if len(removed) != 5 {
		t.Fatal("not all were in the export:", removed)
	}
	old, err := json.Marshal(all)
	if err != nil {
		t.Fatal(err)
	}
	files["dogear.json"] = string(old)
	st := openStore(t)
	empty := newTestServerWake(t, st, func() {})
	wantCounts(t, load(t, empty, pack(t, files)), "3", "5", "0", "0")
	links, err := st.ListImports(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, i := range links {
		got = append(got, string(i.Status)+" "+string(i.Stage)+" "+i.PageURL)
	}
	want := "received  |ready  |failed  |ready watch https://www.tiktok.com/@a/video/2|needs_video watch https://www.tiktok.com/@a/video/1"
	if strings.Join(got, "|") != want || !links[1].Pasted {
		t.Errorf("got %q", strings.Join(got, "|"))
	}
	cards, _ := st.ListCards(ctx)
	if !strings.HasSuffix(cards[1].Cover, "-300-700-1000.jpg") {
		t.Errorf("cover %s", cards[1].Cover)
	}
	if rec := do(empty, "POST", "/review/videos", nil, nil); rec.Code != http.StatusSeeOther {
		t.Error(rec.Code)
	}
	if i, _ := st.ClaimImport(ctx, now.Add(time.Hour)); i == nil || i.Stage != store.StageWatch {
		t.Errorf("not waiting for the video: %+v", i)
	}
}

func TestBadCopies(t *testing.T) {
	ctx := context.Background()
	st := openStore(t)
	h := newTestServerWith(t, st) // works without a key for the AI
	good := `{"format_version":1,"recipes":[{"title":"Zupa","created_at":"2026-12-01T10:00:00Z"}]}`
	whole := pack(t, map[string]string{"dogear.json": good})
	for name, c := range map[string]struct {
		field, data, want string
		code              int
	}{
		"no file":     {"other", whole, "No file was chosen", 400},
		"no ZIP":      {"copy", "not a ZIP", "not a copy made by Dogear", 422},
		"cut off":     {"copy", whole[:len(whole)-30], "not a copy made by Dogear", 422},
		"another ZIP": {"copy", pack(t, map[string]string{"a.txt": "a"}), "not a copy made by Dogear", 422},
		"other JSON":  {"copy", pack(t, map[string]string{"dogear.json": `{"recipes":[]}`}), "not a copy made by Dogear", 422},
		"broken JSON": {"copy", pack(t, map[string]string{"dogear.json": good[:40]}), "not a copy made by Dogear", 422},
		"no title":    {"copy", pack(t, map[string]string{"dogear.json": strings.Replace(good, "Zupa", " ", 1)}), "not a copy made by Dogear", 422},
		"no date":     {"copy", pack(t, map[string]string{"dogear.json": strings.Replace(good, "created_at", "made", 1)}), "not a copy made by Dogear", 422},
		"newer":       {"copy", pack(t, map[string]string{"dogear.json": `{"format_version":2,"recipes":{}}`}), "newer version", 422},
	} {
		for _, headers := range []map[string]string{script, nil} {
			rec := send(t, h, "/settings/copy", c.field, c.data, headers)
			if rec.Code != c.code || !strings.Contains(rec.Body.String(), c.want) || strings.Contains(rec.Body.String(), "<main") != (headers == nil) {
				t.Errorf("%s: %d %.300s", name, rec.Code, rec.Body)
			}
		}
	}
	if rec := send(t, h, "/settings/copy", "copy", whole, map[string]string{"Sec-Fetch-Site": "cross-site"}); rec.Code != http.StatusForbidden {
		t.Errorf("from another website: %d", rec.Code)
	}
	if cards, err := st.ListCards(ctx); err != nil || len(cards) != 0 {
		t.Fatalf("a bad copy left something: %v %v", cards, err)
	}

	// Values that don't fit are left out or read again, and the rest is kept.
	odd := `{"format_version":1,"recipes":[{"title":"Zupa","language":"xx","created_at":"2026-12-01T10:00:00Z","deleted_at":"2020-01-01T00:00:00Z",
		"categories":["soup","soup","nope"],"servings":-1,"rating":11,"source_url":"javascript:alert(1)","picture":"pictures/../../dogear.db",
		"sections":[{"ingredients":[{"text":"2 tbsp butter","unit":"nope","amount_source":"nope"},{"text":""},{"text":"3 eggs","amount_max":3,"name":"x"}]}]},
		{"title":"Bez zdjęcia","created_at":"2026-12-01T10:00:01Z","picture":"pictures/0123456789abcdef0123456789abcdef.jpg"}],
		"to_review":[{"source_url":"https://e.com/1","status":"nope","created_at":"2026-12-01T10:00:00Z"},
		{"source_url":"https://e.com/1","status":"working","created_at":"2026-12-01T10:00:01Z"},
		{"status":"failed","reason":"nope","created_at":"2026-12-01T10:00:02Z"},
		{"source_url":"https://e.com/2","status":"duplicate","created_at":"2026-12-01T10:00:03Z"}]}`
	load(t, h, pack(t, map[string]string{"dogear.json": odd, "pictures/0123456789abcdef0123456789abcdef.jpg": "no picture"}))
	trash, err := st.ListTrash(ctx)
	if err != nil || len(trash) != 1 || !trash[0].DeletedAt.Equal(now.Truncate(time.Millisecond)) {
		t.Fatalf("an old trash starts anew: %+v %v", trash, err)
	}
	r, err := st.GetAnyRecipe(ctx, trash[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	i := r.Sections[0].Ingredients
	if len(r.Categories) != 1 || r.Servings != nil || r.Rating != nil || r.SourceURL != "" || r.Cover != "" || r.Language != "en" || len(i) != 2 || i[0].Unit != "tbsp" || i[0].Source != store.Guessed || *i[1].Amount != 3 {
		t.Errorf("%+v", r)
	}
	links, err := st.ListImports(ctx, 10)
	if err != nil || len(links) != 2 || links[1].Reason != "video_lost" || links[0].Status != store.Received {
		t.Errorf("%+v %v", links, err)
	}
	body(t, h, "/review", nil)
	body(t, h, "/", nil)
}
