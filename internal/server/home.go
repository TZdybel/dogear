package server

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/TZdybel/dogear/internal/picture"
	"github.com/TZdybel/dogear/internal/store"
	"github.com/TZdybel/dogear/internal/textfold"
)

// notRated is the rating filter for recipes without a rating.
const notRated = "none"

// filter is what the cookbook is narrowed down to. It lives in the address,
// so going back returns to the same view.
type filter struct {
	query    string
	category string
	rating   string // "" for any, notRated, or the lowest rating
}

func readFilter(q url.Values) filter {
	f := filter{query: strings.TrimSpace(q.Get("q")), category: q.Get("category"), rating: q.Get("rating")}
	if !slices.Contains(store.Categories, f.category) {
		f.category = ""
	}
	if n, err := strconv.Atoi(f.rating); f.rating != notRated && (err != nil || n < 0 || n > 10) {
		f.rating = ""
	}
	return f
}

// address is the cookbook's address with this filter.
func (f filter) address() string {
	q := url.Values{}
	for k, v := range map[string]string{"q": f.query, "category": f.category, "rating": f.rating} {
		if v != "" {
			q.Set(k, v)
		}
	}
	if len(q) == 0 {
		return "/"
	}
	return "/?" + q.Encode()
}

func (f filter) matches(c store.Card) bool {
	if f.category != "" && !slices.Contains(c.Categories, f.category) {
		return false
	}
	switch {
	case f.rating == notRated:
		if c.Rating != nil {
			return false
		}
	case f.rating != "":
		lowest, _ := strconv.Atoi(f.rating)
		if c.Rating == nil || *c.Rating < lowest {
			return false
		}
	}
	return textfold.Match(c.Folded, f.query)
}

// handleHome shows the cookbook. htmx asks for the same address to refresh
// only the recipes while someone types or picks a filter.
func (s *server) handleHome(w http.ResponseWriter, r *http.Request) {
	cards, err := s.Store.ListCards(r.Context())
	if err != nil {
		s.fail(w, "loading recipes", err)
		return
	}
	f := readFilter(r.URL.Query())
	look := corgiLook(r)
	results := resultsView{Filtered: f != filter{}, Corgi: look}
	for _, c := range cards {
		if f.matches(c) {
			results.Cards = append(results.Cards, s.cardView(c))
		}
	}
	if fromHTMX(r) {
		w.Header().Set("HX-Replace-Url", f.address())
		s.render(w, http.StatusOK, "results", results)
		return
	}

	t := s.tr()
	p := homePage{page: s.page(r, "recipes", ""), resultsView: results, Note: s.browserOnly() && s.set.BrowserOnlyNote}
	p.Home, p.Query = true, f.query
	if id, err := strconv.ParseInt(r.URL.Query().Get("trashed"), 10, 64); err == nil {
		p.Flash = &flash{Kind: "ok", Text: t.T("flash_recipe_trashed"), Undo: recipeAddress(id) + "/restore"}
	}
	p.Categories = append(p.Categories, option{"", t.T("category_all"), f.category == ""})
	for _, code := range store.Categories {
		// Only categories in use.
		on := code == f.category
		if on || slices.ContainsFunc(cards, func(c store.Card) bool { return slices.Contains(c.Categories, code) }) {
			p.Categories = append(p.Categories, option{code, t.T("category_" + code + "_all"), on})
		}
	}
	p.RatingOptions = append(p.RatingOptions, option{"", t.T("rating_any"), f.rating == ""})
	top := strconv.Itoa(topRating)
	p.RatingOptions = append(p.RatingOptions, option{top, t.T("rating_top", "Rating", top), f.rating == top})
	for _, n := range []string{"9", "7", "5"} {
		p.RatingOptions = append(p.RatingOptions, option{n, t.T("rating_at_least", "Rating", n), f.rating == n})
	}
	p.RatingOptions = append(p.RatingOptions, option{notRated, t.T("rating_none"), f.rating == notRated})
	s.render(w, http.StatusOK, "home", p)
}

func (s *server) cardView(c store.Card) cardView {
	v := cardView{ID: c.ID, Title: c.Title, Cover: smallCover(c.Cover), About: s.categoryNames(c.Categories)}
	if c.Minutes > 0 {
		v.About = s.duration(c.Minutes)
	}
	if c.Rating != nil {
		v.Rating, v.Top = strconv.Itoa(*c.Rating), *c.Rating >= topRating
	}
	return v
}

// categoryNames joins the names into one line: "Obiad, zupa".
func (s *server) categoryNames(codes []string) string {
	names := make([]string, len(codes))
	for i, c := range codes {
		names[i] = s.tr().T("category_" + c)
		if i > 0 {
			names[i] = strings.ToLower(names[i])
		}
	}
	return strings.Join(names, ", ")
}

func cover(name string) string {
	if name == "" {
		return ""
	}
	return "/pictures/" + picture.Large(name)
}

func smallCover(name string) string {
	if name == "" {
		return ""
	}
	return "/pictures/" + picture.Small(name)
}
