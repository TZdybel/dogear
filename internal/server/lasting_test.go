package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/TZdybel/dogear/internal/store"
)

// gone sends a form from a phone that hangs up before the answer.
func gone(h http.Handler, target string, form url.Values) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, target, strings.NewReader(form.Encode()))
	req.Host = domain
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	h.ServeHTTP(httptest.NewRecorder(), req)
}

// TestSavedWithoutThePhone: Android may close the app as soon as something was
// shared or saved. It must be there all the same.
func TestSavedWithoutThePhone(t *testing.T) {
	ctx := context.Background()
	st := openStore(t)
	h := newTestServerWith(t, st)

	gone(h, "/share", url.Values{"text": {"Look https://vm.tiktok.com/abc"}})
	if list, err := st.ListImports(ctx, 10); err != nil || len(list) != 1 {
		t.Errorf("shared: %d links, want 1 (%v)", len(list), err)
	}

	gone(h, "/recipes", lines(url.Values{"title": {"Soup"}}, "2 carrots"))
	cards, err := st.ListCards(ctx)
	if err != nil || len(cards) != 1 {
		t.Fatalf("saved: %d recipes, want 1 (%v)", len(cards), err)
	}
	at := recipeAddress(cards[0].ID)
	gone(h, at+"/notes", url.Values{"notes": {"More salt"}})
	gone(h, at+"/rating", url.Values{"rating": {"9"}})
	r, err := st.GetRecipe(ctx, cards[0].ID)
	if err != nil || r.Notes != "More salt" || r.Rating == nil || *r.Rating != 9 {
		t.Errorf("recipe %+v (%v)", r, err)
	}

	id := finished(t, st, store.NewImport{Text: "a cake"}, "a cake", store.Result{Status: store.Ready, Draft: cake()})
	form := fields(body(t, h, importAddress(id), nil))
	gone(h, importAddress(id), form)
	if i, err := st.GetImport(ctx, id); err != nil || i.RecipeID == 0 {
		t.Errorf("draft was not saved: %+v (%v)", i, err)
	}
}
