package server

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/lang"
	"github.com/TZdybel/dogear/internal/nutrition"
	"github.com/TZdybel/dogear/internal/settings"
	"github.com/TZdybel/dogear/internal/store"
)

// noPictures loses every picture between the list and the copy.
type noPictures struct{ Pictures }

func (noPictures) Read(string) (io.ReadCloser, error) { return nil, fs.ErrNotExist }

func TestExport(t *testing.T) {
	t.Setenv("DOGEAR_GEMINI_API_KEY", "AIza-very-secret")
	ctx := context.Background()
	st := openStore(t)
	h := newTestServerWake(t, st, func() {})

	var photo bytes.Buffer
	if err := png.Encode(&photo, image.NewGray(image.Rect(0, 0, 40, 30))); err != nil {
		t.Fatal(err)
	}
	rec := send(t, h, "/pictures", "picture", photo.String(), nil)
	var cover struct{ Name string }
	if err := json.Unmarshal(rec.Body.Bytes(), &cover); err != nil || cover.Name == "" {
		t.Fatalf("picture: %d %s", rec.Code, rec.Body)
	}

	r := cake().Recipe
	r.Cover, r.Original = cover.Name, "flour 200 g"
	r.Sections[0].Ingredients = append(r.Sections[0].Ingredients, store.Ingredient{
		Parts: ingredient.Parts{Amount: ptr(1.0), Unit: "tbsp", Name: "miód", NameAfterAmount: "miodu", Original: "honey"}, Source: store.FromVideo, Quote: "a spoon of \"honey\""})
	id, err := st.CreateRecipe(ctx, &r, now)
	if err != nil {
		t.Fatal(err)
	}
	do(h, "POST", recipeAddress(id)+"/rating", url.Values{"rating": {"0"}}, nil)
	do(h, "POST", recipeAddress(id)+"/notes", url.Values{"notes": {"mniej cukru"}}, nil)
	gone, err := st.CreateRecipe(ctx, &store.Recipe{Title: "Usunięty", Language: "pl"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.TrashRecipe(ctx, gone, now); err != nil {
		t.Fatal(err)
	}
	finished(t, st, store.NewImport{SourceURL: "https://e.com/szkic"}, "tekst szkicu", store.Result{Status: store.Ready, Draft: cake()})
	if _, _, err := st.AddImport(ctx, store.NewImport{SourceURL: "https://e.com/czeka"}, now); err != nil {
		t.Fatal(err)
	}

	rec = do(h, "GET", "/export", nil, nil)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Disposition") != `attachment; filename="dogear-2026-12-18.zip"` {
		t.Fatalf("%d %v", rec.Code, rec.Header())
	}
	z, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range z.File {
		in, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(in)
		if err != nil {
			t.Fatal(err)
		}
		files[f.Name] = string(data)
	}
	var all struct {
		FormatVersion int            `json:"format_version"`
		Recipes       []exportRecipe `json:"recipes"`
		ToReview      []exportImport `json:"to_review"`
	}
	if err := json.Unmarshal([]byte(files["dogear.json"]), &all); err != nil {
		t.Fatalf("%v\n%s", err, files["dogear.json"])
	}
	if all.FormatVersion != 1 || len(all.Recipes) != 2 || len(all.ToReview) != 2 || len(files) != 2 {
		t.Fatalf("%+v, files %d", all, len(files))
	}
	got := all.Recipes[0]
	honey := got.Sections[0].Ingredients[4]
	if got.Title != "Ciasto <b>" || *got.Rating != 0 || got.Notes != "mniej cukru" || got.Original != "flour 200 g" || got.DeletedAt != nil || got.Sections[0].Ingredients[0].Text != "200 g mąki" ||
		honey.Source != "video" || honey.Quote != `a spoon of "honey"` || !got.Steps[1].Guessed {
		t.Errorf("%+v", got)
	}
	if !strings.HasPrefix(got.Picture, "pictures/") || !strings.HasPrefix(files[got.Picture], "\xff\xd8\xff") {
		t.Errorf("picture %q", got.Picture)
	}
	if all.Recipes[1].Title != "Usunięty" || all.Recipes[1].DeletedAt == nil || all.Recipes[1].Rating != nil {
		t.Errorf("from the trash: %+v", all.Recipes[1])
	}
	// Newest first, as on the page.
	if all.ToReview[0].Status != "queued" || all.ToReview[0].Draft != nil || all.ToReview[1].Text != "tekst szkicu" || all.ToReview[1].Draft.Title != "Ciasto <b>" {
		t.Errorf("to review: %+v", all.ToReview)
	}
	for name, data := range files {
		if strings.Contains(data, "very-secret") {
			t.Errorf("a key is in %s", name)
		}
	}
	// A recipe that is deleted for good meanwhile doesn't break the rest.
	lost := &server{Options: Options{Store: st, Pictures: noPictures{}, Settings: openSettings(t, st, settings.Options{}), Logger: slog.New(slog.DiscardHandler)}, ingredients: map[string]*ingredient.Language{"pl": ingredient.New(lang.Get("pl"), nutrition.TypedCup)}}
	if _, err := lost.export(ctx, io.Discard, []int64{id, 99}, now); err != nil {
		t.Errorf("with a recipe and a picture gone: %v", err)
	}
	if rec := do(h, "GET", "/export", nil, map[string]string{"Sec-Fetch-Site": "cross-site"}); rec.Code != http.StatusForbidden {
		t.Errorf("from another website: %d", rec.Code)
	}

	// An empty cookbook gives a valid file too.
	rec = do(newTestServerWith(t, openStore(t)), "GET", "/export", nil, nil)
	if z, err = zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len())); err != nil || len(z.File) != 1 {
		t.Fatalf("empty: %v", err)
	}
	in, _ := z.File[0].Open()
	if err := json.NewDecoder(in).Decode(&all); err != nil {
		t.Errorf("empty: %v", err)
	}
}
