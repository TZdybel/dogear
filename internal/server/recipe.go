package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/TZdybel/dogear/internal/highlight"
	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/nutrition"
	"github.com/TZdybel/dogear/internal/picture"
	"github.com/TZdybel/dogear/internal/settings"
	"github.com/TZdybel/dogear/internal/store"
)

// maxNotes limits the notes field, in characters.
const maxNotes = 5000

// recipeID reads the recipe's number from the address.
func recipeID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

func recipeAddress(id int64) string { return "/recipes/" + strconv.FormatInt(id, 10) }

// toRecipe sends the browser to a recipe's page. done names what happened,
// for the message there, or is "".
func toRecipe(w http.ResponseWriter, r *http.Request, id int64, done string) {
	address := recipeAddress(id)
	if done != "" {
		address += "?" + done + "=1"
	}
	http.Redirect(w, r, address, http.StatusSeeOther) //nolint:gosec // always our own page: the only variable part is a number
}

// getRecipe loads the recipe named in the address, or answers the request
// and returns nil.
func (s *server) getRecipe(w http.ResponseWriter, r *http.Request) *store.Recipe {
	id, ok := recipeID(r)
	if !ok {
		s.notFound(w, r)
		return nil
	}
	recipe, err := s.Store.GetRecipe(r.Context(), id)
	if err != nil {
		s.failRecipe(w, r, "loading recipe", err)
		return nil
	}
	return recipe
}

// lines reads and writes ingredient lines in a recipe's language.
func (s *server) lines(lang string) *ingredient.Language {
	if l, ok := s.ingredients[lang]; ok {
		return l
	}
	return s.ingredients[s.newLanguage()]
}

// view is how the lines of a recipe are shown: at this scale, and
// in these units.
func (s *server) view(ctx context.Context, recipe *store.Recipe, sc scale, units string) ingredient.View {
	return ingredient.View{Factor: sc.factor(), Imperial: units == settings.Imperial, Forms: s.nameForms(ctx, recipe, sc)}
}

// heat writes the temperatures in a step in the units of the setting.
func (s *server) heat(lang, step string) string {
	r, ok := s.temperatures[lang]
	if !ok {
		r = s.temperatures[s.newLanguage()]
	}
	if s.set.Units == settings.Imperial {
		return r.Fahrenheit(step)
	}
	return r.Celsius(step)
}

// parts sets the times and temperatures in a step apart, as it is shown.
func (s *server) parts(lang, step string) []highlight.Part {
	f, ok := s.highlights[lang]
	if !ok {
		f = s.highlights[s.newLanguage()]
	}
	return f.Split(step)
}

func (s *server) failRecipe(w http.ResponseWriter, r *http.Request, what string, err error) {
	if errors.Is(err, store.ErrNotFound) {
		s.notFound(w, r)
		return
	}
	s.fail(w, what, err)
}

func (s *server) handleRecipe(w http.ResponseWriter, r *http.Request) {
	recipe := s.getRecipe(w, r)
	if recipe == nil {
		return
	}
	t := s.tr()
	p := recipePage{
		page:        s.page(r, "recipes", recipe.Title),
		ID:          recipe.ID,
		RecipeTitle: recipe.Title,
		Cover:       cover(recipe.Cover),
		Glow:        smallCover(recipe.Cover),
		Nutrition:   nutritionView{Author: recipe.Calories},
		Original:    recipe.Original,
		Notes:       notesView{ID: recipe.ID, Text: recipe.Notes},
		SourceURL:   recipe.SourceURL,
	}
	if recipe.Cover != "" {
		x, y := picture.Middle(recipe.Cover)
		p.CoverX, p.CoverY = fmt.Sprintf("%g%%", x), fmt.Sprintf("%g%%", y)
	}
	p.Rating = s.ratingView(recipe, p.Look)
	switch q := r.URL.Query(); {
	case q.Has("saved"):
		p.Flash = &flash{Kind: "ok", Text: t.T("flash_recipe_saved")}
	case q.Has("restored"):
		p.Flash = &flash{Kind: "ok", Text: t.T("flash_recipe_restored")}
	}
	if u, err := url.Parse(recipe.SourceURL); err == nil {
		p.SourceHost = strings.TrimPrefix(u.Hostname(), "www.")
	}
	sc := readScale(r.URL.Query(), recipe.Servings)
	p.Servings = s.servingsView(recipe.ID, sc, recipe.Sections)
	if sc.stated > 0 && !p.Servings.Scalable {
		p.Facts = append(p.Facts, factView{"cutlery", t.T("servings"), strconv.Itoa(sc.stated)})
	}
	if recipe.PrepMinutes != nil {
		p.Facts = append(p.Facts, factView{"knife", t.T("prep_time"), s.duration(*recipe.PrepMinutes)})
	}
	if recipe.CookMinutes != nil {
		p.Facts = append(p.Facts, factView{"pot", t.T("cook_time"), s.duration(*recipe.CookMinutes)})
	}
	if len(recipe.Categories) > 0 {
		p.Facts = append(p.Facts, factView{"book", t.T("category"), s.categoryNames(recipe.Categories)})
	}
	if s.set.ShoppingListButton {
		p.Shopping = shoppingAddress(recipe.ID, sc)
	}
	view := s.view(r.Context(), recipe, sc, s.set.Units)
	lines := s.lines(recipe.Language)
	show := func(i store.Ingredient) ingredientView {
		return ingredientView{Line: lines.Format(lines.Show(i.Parts, view)), Mark: amountMark(i.Source), Quote: i.Quote}
	}
	for _, sec := range recipe.Sections {
		v := sectionView{Name: sec.Name}
		for _, i := range sec.Ingredients {
			v.Items = append(v.Items, show(i))
		}
		p.Sections = append(p.Sections, v)
	}
	for _, st := range recipe.Steps {
		p.Steps = append(p.Steps, stepView{Parts: s.parts(recipe.Language, s.heat(recipe.Language, st.Text)), Mark: stepMark(st)})
		// Only temperatures are converted there.
		p.StepsMetric = p.StepsMetric || view.Imperial && lines.NamesMetric(st.Text)
	}
	if p.StepsMetric && sc.stated == 0 {
		p.Servings.StepsNote = "" // the one under the steps says the same
	}
	// The recipe matters more than its calories.
	if foods, err := s.Store.Foods(r.Context()); err != nil {
		s.Logger.Error("loading foods", "err", err)
	} else {
		p.Nutrition.fill(nutrition.Of(recipe, foods, lines), s.Wake != nil, sc.factor(), show)
	}
	if n := p.Nutrition; n.Shown {
		name := t.T("kcal")
		if n.Partial() {
			name = t.T("nutrition_partial")
		}
		p.Facts = append(p.Facts, factView{"flame", name, strconv.Itoa(n.Kcal) + "\u00a0kcal"})
	}
	if fromHTMX(r) {
		// Only what the scale changes.
		w.Header().Set("HX-Replace-Url", p.Servings.Address)
		p.Swap, p.Nutrition.Swap = true, true
		s.render(w, http.StatusOK, "recipe-scaled", p)
		return
	}
	s.render(w, http.StatusOK, "recipe", p)
}

// duration shows minutes as "45 min" or "1 h 30 min".
func (s *server) duration(minutes int) string {
	h, m := minutes/60, minutes%60
	switch {
	case h == 0:
		return s.tr().T("minutes", "Minutes", m)
	case m == 0:
		return s.tr().T("hours", "Hours", h)
	default:
		return s.tr().T("hours_minutes", "Hours", h, "Minutes", m)
	}
}

// handleRating saves a rating from 0 to 10. An empty value removes it.
func (s *server) handleRating(w http.ResponseWriter, r *http.Request) {
	id, ok := recipeID(r)
	if !ok {
		s.notFound(w, r)
		return
	}
	if !s.parseForm(w, r) {
		return
	}
	rating, ok := readRating(r.PostForm.Get("rating"))
	if !ok || !r.PostForm.Has("rating") {
		http.Error(w, s.tr().T("error_generic"), http.StatusBadRequest)
		return
	}
	if err := s.Store.SetRating(r.Context(), id, rating); err != nil {
		s.failRecipe(w, r, "saving rating", err)
		return
	}
	if fromHTMX(r) {
		recipe, err := s.Store.GetRecipe(r.Context(), id)
		if err != nil {
			s.failRecipe(w, r, "loading recipe", err)
			return
		}
		v := s.ratingView(recipe, corgiLook(r))
		v.Swap = true
		s.render(w, http.StatusOK, "rating-saved", v)
		return
	}
	toRecipe(w, r, id, "")
}

func (s *server) handleNotes(w http.ResponseWriter, r *http.Request) {
	id, ok := recipeID(r)
	if !ok {
		s.notFound(w, r)
		return
	}
	if !s.parseForm(w, r) {
		return
	}
	notes := cleanText(r.PostForm.Get("notes"), maxNotes)
	if err := s.Store.SetNotes(r.Context(), id, notes); err != nil {
		s.failRecipe(w, r, "saving notes", err)
		return
	}
	if fromHTMX(r) {
		s.render(w, http.StatusOK, "notes", notesView{ID: id, Text: notes, Saved: true})
		return
	}
	toRecipe(w, r, id, "")
}

func (s *server) handleTrash(w http.ResponseWriter, r *http.Request) {
	id, ok := recipeID(r)
	if !ok {
		s.notFound(w, r)
		return
	}
	if err := s.Store.TrashRecipe(r.Context(), id, s.Now()); err != nil {
		s.failRecipe(w, r, "moving recipe to the trash", err)
		return
	}
	s.Logger.Info("recipe moved to the trash", "id", id)
	http.Redirect(w, r, "/?trashed="+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

func (s *server) handleRestore(w http.ResponseWriter, r *http.Request) {
	id, ok := recipeID(r)
	if !ok {
		s.notFound(w, r)
		return
	}
	if err := s.Store.RestoreRecipe(r.Context(), id); err != nil {
		s.failRecipe(w, r, "restoring recipe", err)
		return
	}
	s.Logger.Info("recipe restored", "id", id)
	s.wake()
	toRecipe(w, r, id, "restored")
}

func (s *server) handleTrashList(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.ListTrash(r.Context())
	if err != nil {
		s.fail(w, "loading trash", err)
		return
	}
	t := s.tr()
	p := trashPage{page: s.page(r, "", t.T("trash_title")), Hint: t.Plural("trash_hint", store.TrashDays)}
	for _, i := range items {
		left := store.TrashDays - int(s.Now().Sub(i.DeletedAt)/(24*time.Hour))
		p.Items = append(p.Items, trashView{ID: i.ID, Title: i.Title, Left: t.Plural("trash_days_left", max(left, 1))})
	}
	s.render(w, http.StatusOK, "trash", p)
}

// cleanText trims text from a form, limits its length and uses one kind of
// line break.
func cleanText(s string, limit int) string {
	s = trimText(s)
	if r := []rune(s); len(r) > limit {
		s = string(r[:limit])
	}
	return s
}

func trimText(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
}
