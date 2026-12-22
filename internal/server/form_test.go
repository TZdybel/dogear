package server

import (
	"net/url"
	"strings"
	"testing"
)

// TestLunch: English offers lunch next to dinner. Polish has one word for both,
// but a recipe that has lunch must not lose it there.
func TestLunch(t *testing.T) {
	const lunch, dinner = `name="category" value="lunch"`, `name="category" value="dinner"`
	h := newTestServer(t)
	wantText(t, body(t, h, "/recipes/new", nil), lunch, dinner, "<span>Lunch</span>", "<span>Dinner</span>")
	at := mustSave(t, h, "/recipes", url.Values{"title": {"Toast"}, "category": {"lunch"}})
	wantText(t, body(t, h, at, nil), "tone-lunch")

	change(t, h, url.Values{"language": {"pl"}}, "language")
	if page := body(t, h, "/recipes/new", nil); strings.Contains(page, lunch) || !strings.Contains(page, dinner) {
		t.Error("a new recipe in Polish: lunch is offered, or dinner is not")
	}
	wantText(t, body(t, h, at+"/edit", nil), lunch+" checked")
	wantText(t, body(t, h, "/?category=lunch", nil), "Toast")
}
