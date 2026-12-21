package server

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// The corgi on pages is Tori unless the cookie picks Dango, and the settings
// page sets the cookie.
func TestCorgiChoice(t *testing.T) {
	h := newTestServer(t)
	at := mustSave(t, h, "/recipes", url.Values{"title": {"Soup"}})
	if rec := do(h, "POST", at+"/rating", url.Values{"rating": {"9"}}, htmx); rec.Code != http.StatusOK {
		t.Fatalf("rating: %d", rec.Code)
	}
	dango := map[string]string{"Cookie": "corgi=dango"}

	wantText(t, body(t, h, "/", nil), `class="card-corgi" src="/static/tori-happy.svg`, `src="/static/tori.svg`)
	wantText(t, body(t, h, "/settings", nil), `value="tori" checked`)
	wantText(t, body(t, h, "/", dango), `class="card-corgi" src="/static/dango-happy.svg`, `src="/static/dango.svg`)
	wantText(t, body(t, h, "/settings", dango), `value="dango" checked`)
	wantText(t, body(t, h, at+"/shopping", dango), "/static/dango-postman.svg")

	if rec := do(h, "POST", "/settings/corgi", url.Values{"corgi": {"cat"}}, nil); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown corgi: %d", rec.Code)
	}
	rec := do(h, "POST", "/settings/corgi", url.Values{"corgi": {"dango"}}, nil)
	if rec.Code != http.StatusSeeOther || !strings.Contains(rec.Header().Get("Set-Cookie"), "corgi=dango") {
		t.Errorf("choosing Dango: %d, cookie %q", rec.Code, rec.Header().Get("Set-Cookie"))
	}
}

// A search that finds nothing shows the sad corgi at once, as a part of the
// page, not only after a reload.
func TestSearchNothingShowsSadCorgi(t *testing.T) {
	h := newTestServer(t)
	mustSave(t, h, "/recipes", url.Values{"title": {"Soup"}})
	found := do(h, "GET", "/?q=zzzz", nil, htmx)
	if found.Code != http.StatusOK {
		t.Fatalf("search: %d", found.Code)
	}
	wantText(t, found.Body.String(), "tori-sad.svg")
	wantText(t, do(h, "GET", "/?q=zzzz", nil, map[string]string{"Cookie": "corgi=dango"}).Body.String(), "dango-sad.svg")
}
