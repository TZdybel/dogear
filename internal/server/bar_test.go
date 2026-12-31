package server

import (
	"net/url"
	"strings"
	"testing"
)

// Every page has the bar with one search field, which leads to the cookbook, and
// the ways to all other pages.
func TestBar(t *testing.T) {
	h := newTestServer(t)
	at := mustSave(t, h, "/recipes", lines(url.Values{"title": {"Soup"}}, "1 onion"))
	const current = ` aria-current="true"`
	home, add, review := `<a class="nav-home" href="/"`, `<a class="nav-add" href="/add" aria-label="Add a recipe"`, `<a href="/review" aria-label="To review"`
	for page, tab := range map[string]string{
		"/": home, at: home, at + "/edit": home, at + "/shopping": home,
		"/add": add, "/recipes/new": add, "/review": review, "/trash": "", "/settings": "",
	} {
		text := body(t, h, page, nil)
		if n := strings.Count(text, `id="q"`); n != 1 {
			t.Errorf("%s: %d search fields", page, n)
		}
		if n := strings.Count(text, `id="find"`); n != 1 {
			t.Errorf("%s: %d forms to search with", page, n)
		}
		wantText(t, text, home, add, review, `popovertarget="more"`, `<a href="/trash">`, `<a href="/settings">`, "data-theme-toggle")
		if tab == "" && strings.Contains(text, current+">") {
			t.Errorf("%s: something in the bar is current", page)
		}
		if tab != "" && !strings.Contains(text, tab+current) {
			t.Errorf("%s: its part of the bar is not current", page)
		}
	}
	wantText(t, do(h, "GET", "/?q=so+%22", nil, nil).Body.String(), `name="q" form="find" type="search" value="so &#34;"`)
	rec := do(h, "POST", "/links", url.Values{"link": {"https://example.com/a"}}, nil)
	if rec.Code >= 400 {
		t.Fatalf("adding a link: %d", rec.Code)
	}
	wantText(t, body(t, h, at, nil), `aria-label="To review: 1"`, `<b class="badge">1</b>`)
}
