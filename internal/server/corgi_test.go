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
	dango := map[string]string{"Cookie": "corgi=dango"}

	wantText(t, body(t, h, "/", nil), `<span class="pic no-pic"><img class="corgi" src="/static/tori.svg`, `D<img class="corgi" src="/static/tori.svg`, "/static/tori-postman.svg")
	wantText(t, body(t, h, "/settings", nil), `value="tori" checked`)
	wantText(t, body(t, h, "/", dango), `<span class="pic no-pic"><img class="corgi" src="/static/dango.svg`, `D<img class="corgi" src="/static/dango.svg`, "/static/dango-postman.svg")
	wantText(t, body(t, h, "/settings", dango), `value="dango" checked`)
	if strings.Contains(body(t, h, "/", dango), "tori") {
		t.Error("Tori is still on the page")
	}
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
