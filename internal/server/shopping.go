package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/TZdybel/dogear/internal/homeassistant"
	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/store"
)

// sendTime is how long sending a list may take. It stays under the server's
// write timeout, so that the person still gets an answer.
const sendTime = 25 * time.Second

// HomeAssistant is where a shopping list can be sent.
type HomeAssistant interface {
	Entity() string // the script or to-do list, for the log
	Send(ctx context.Context, list homeassistant.List) (sent int, err error)
}

// shoppingItem is one line of a recipe's shopping list.
type shoppingItem struct {
	homeassistant.Item
	Index   int
	Checked bool
}

type shoppingPage struct {
	page
	ID            int64
	RecipeTitle   string
	Back          string // the recipe at the same scale
	Scale         string // "4 servings" or "×2", or ""
	Servings      string // the scale again, for the form
	Times         string
	Items         []shoppingItem
	HomeAssistant bool
	Status        *flash // after sending
}

// shoppingAddress is the recipe's shopping list at the same scale.
func shoppingAddress(id int64, sc scale) string {
	return recipeAddress(id) + "/shopping" + sc.query()
}

// query keeps a scale in an address: "?servings=6", "?times=2", or "" for
// the recipe as written.
func (sc scale) query() string {
	switch {
	case sc.stated > 0 && sc.servings != sc.stated:
		return "?servings=" + strconv.Itoa(sc.servings)
	case sc.stated == 0 && sc.times != 1:
		return "?times=" + strconv.FormatFloat(sc.times, 'f', -1, 64)
	}
	return ""
}

// nameForms are the remembered forms of counted names, needed only when the
// recipe is scaled. Without them, names that would change move before their
// amounts.
func (s *server) nameForms(ctx context.Context, recipe *store.Recipe, sc scale) ingredient.FormLookup {
	if sc.factor() == 1 {
		return nil
	}
	all, err := s.Store.NameForms(ctx)
	if err != nil {
		s.Logger.Error("loading name forms", "err", err)
		return nil
	}
	return formLookup(all, recipe.Language)
}

// shoppingList is the recipe's ingredients as things to buy, with the
// amounts the recipe page shows at the same scale. Lines of the same thing
// are added together where that can't go wrong, and staples such as salt
// start unticked.
func (s *server) shoppingList(ctx context.Context, recipe *store.Recipe, sc scale) []shoppingItem {
	type entry struct {
		parts   ingredient.Parts
		guessed bool
	}
	lines, forms := s.lines(recipe.Language), s.nameForms(ctx, recipe, sc)
	var entries []entry
	add := func(p ingredient.Parts, guessed bool) {
		for k, e := range entries {
			if sum, ok := ingredient.Add(e.parts, p); ok {
				entries[k] = entry{sum, e.guessed || guessed}
				return
			}
		}
		entries = append(entries, entry{p, guessed})
	}
	for _, sec := range recipe.Sections {
		for _, i := range sec.Ingredients {
			add(lines.Scale(i.Parts, sc.factor(), forms), i.Source == store.Guessed)
		}
	}
	items := make([]shoppingItem, 0, len(entries))
	for k, e := range entries {
		name, quantity := lines.Shopping(e.parts)
		line := lines.Format(e.parts)
		if e.guessed && e.parts.Amount != nil {
			// As on the recipe page: nobody has checked this amount.
			line.Amount = "~" + line.Amount
			if quantity != "" {
				quantity = "~" + quantity
			}
		}
		if line.Remark != "" {
			line.Remark = "(" + line.Remark + ")"
		}
		text := strings.Join(strings.Fields(line.Before+" "+line.Amount+" "+line.After+" "+line.Remark), " ")
		items = append(items, shoppingItem{
			Item:    homeassistant.Item{Name: name, Quantity: quantity, Text: text},
			Index:   k,
			Checked: !lines.Staple(e.parts),
		})
	}
	return items
}

func (s *server) shoppingPage(r *http.Request, recipe *store.Recipe, sc scale, items []shoppingItem) shoppingPage {
	t := s.Translator
	p := shoppingPage{
		page:          s.page(r, "", t.T("shopping_title")),
		ID:            recipe.ID,
		RecipeTitle:   recipe.Title,
		Back:          recipeAddress(recipe.ID) + sc.query(),
		Items:         items,
		HomeAssistant: s.HomeAssistant != nil,
	}
	switch {
	case sc.stated > 0:
		p.Scale = t.Plural("servings_count", sc.servings)
		p.Servings = strconv.Itoa(sc.servings)
	case sc.times != 1:
		for _, o := range timesOptions {
			if o.value == sc.times {
				p.Scale = "×" + o.label
			}
		}
		p.Times = strconv.FormatFloat(sc.times, 'f', -1, 64)
	}
	return p
}

func (s *server) handleShopping(w http.ResponseWriter, r *http.Request) {
	if !s.ShoppingLists {
		s.notFound(w, r)
		return
	}
	recipe := s.getRecipe(w, r)
	if recipe == nil {
		return
	}
	sc := readScale(r.URL.Query(), recipe.Servings)
	s.render(w, http.StatusOK, "shopping", s.shoppingPage(r, recipe, sc, s.shoppingList(r.Context(), recipe, sc)))
}

// handleSendShopping sends the ticked items to Home Assistant. The form says
// only which lines are ticked; the items are built again from the recipe, so
// nothing else a request holds reaches Home Assistant.
func (s *server) handleSendShopping(w http.ResponseWriter, r *http.Request) {
	if !s.ShoppingLists || s.HomeAssistant == nil {
		s.notFound(w, r)
		return
	}
	if !s.parseForm(w, r) {
		return
	}
	recipe := s.getRecipe(w, r)
	if recipe == nil {
		return
	}
	t := s.Translator
	sc := readScale(r.PostForm, recipe.Servings)
	items := s.shoppingList(r.Context(), recipe, sc)
	ticked := map[int]bool{}
	for _, v := range r.PostForm["item"] {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 && n < len(items) {
			ticked[n] = true
		}
	}
	// hostCheck has accepted r.Host. Unlike the domain, it has the port.
	list := homeassistant.List{Recipe: recipe.Title, URL: s.scheme() + "://" + r.Host + recipeAddress(recipe.ID)}
	for k := range items {
		items[k].Checked = ticked[k]
		if ticked[k] {
			list.Items = append(list.Items, items[k].Item)
		}
	}

	var status flash
	if len(list.Items) == 0 {
		status = flash{Kind: "warn", Text: t.T("shopping_nothing")}
	} else {
		ctx, cancel := context.WithTimeout(r.Context(), sendTime)
		sent, err := s.HomeAssistant.Send(ctx, list)
		cancel()
		if err == nil {
			status = flash{Kind: "ok", Text: t.Plural("shopping_sent", sent)}
		} else {
			reason := homeassistant.Failed
			if e := (*homeassistant.Error)(nil); errors.As(err, &e) {
				reason = e.Reason
			}
			s.Logger.Warn("sending a shopping list to Home Assistant", "entity", s.HomeAssistant.Entity(), "recipe", recipe.ID, "err", err)
			status = flash{Kind: "warn", Text: t.T("shopping_error_"+string(reason), "Entity", s.HomeAssistant.Entity())}
			if sent > 0 {
				status.Text += " " + t.Plural("shopping_sent_before", sent)
			}
		}
	}
	if fromHTMX(r) {
		s.render(w, http.StatusOK, "shopping-status", &status)
		return
	}
	p := s.shoppingPage(r, recipe, sc, items)
	p.Status = &status
	s.render(w, http.StatusOK, "shopping", p)
}
