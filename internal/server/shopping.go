package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/TZdybel/dogear/internal/homeassistant"
	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/settings"
	"github.com/TZdybel/dogear/internal/store"
)

// sendTime is how long sending a list may take. It stays under the server's
// write timeout, so that the person still gets an answer.
const sendTime = 25 * time.Second

// maxAdded is how many lines people can add to a list.
const maxAdded = 30

// shoppingItem is one line of a recipe's shopping list.
type shoppingItem struct {
	homeassistant.Item
	Before, Amount, After string // the same as Text
	Index                 int
	Checked               bool
	Added                 bool // not from the recipe; without a text nobody has used it yet
	parts                 ingredient.Parts
}

// Limit is how long the browser lets the line become, like rowView.Limit.
func (i shoppingItem) Limit() int { return longest(i.Text, ingredient.MaxLine) }

// retype puts what a person wrote in place of the line. Nothing of it is stored.
func (i *shoppingItem) retype(lines *ingredient.Language, text string) {
	i.Name, i.Quantity = lines.Retyped(text, i.parts)
	i.Text, i.Before, i.Amount, i.After = text, "", "", text
}

type shoppingPage struct {
	page
	ID            int64
	RecipeTitle   string
	Cover         string
	Back          string // the recipe at the same scale
	Scale         string // "4 servings" or "×2", or ""
	Servings      string // the scale again, for the form
	Times         string
	Units         string // the units of the lines, so that the same ones are sent
	List          string // tells whether the lines are still these when they are sent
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
// amounts the recipe page shows at the same scale, but no brackets. Lines of the
// same thing are added together where that can't go wrong, and staples such as salt
// start unticked.
func (s *server) shoppingList(ctx context.Context, recipe *store.Recipe, sc scale, units string) []shoppingItem {
	type entry struct {
		ingredient.Purchase
		guessed bool
	}
	lines, view := s.lines(recipe.Language), s.view(ctx, recipe, sc, units)
	var entries []entry
	add := func(p ingredient.Purchase, guessed bool) {
		for k, e := range entries {
			if sum, ok := e.Add(p); ok {
				entries[k] = entry{sum, e.guessed || guessed}
				return
			}
		}
		entries = append(entries, entry{p, guessed})
	}
	for _, sec := range recipe.Sections {
		for _, i := range sec.Ingredients {
			add(lines.ToBuy(i.Parts, view), i.Source == store.Guessed)
		}
	}
	items := make([]shoppingItem, 0, len(entries))
	for k, e := range entries {
		p := e.Shown()
		name, quantity := lines.Shopping(p)
		line := lines.Format(p)
		if e.guessed && p.Amount != nil {
			// As on the recipe page: nobody has checked this amount.
			line.Amount = "~" + line.Amount
			if quantity != "" {
				quantity = "~" + quantity
			}
		}
		text := strings.Join(strings.Fields(line.Before+" "+line.Amount+" "+line.After), " ")
		items = append(items, shoppingItem{
			Item:    homeassistant.Item{Name: name, Quantity: quantity, Text: text},
			Before:  line.Before,
			Amount:  line.Amount,
			After:   line.After,
			Index:   k,
			Checked: !e.Staple(),
			parts:   p,
		})
	}
	return items
}

// withRoom puts empty lines below a list, for what people add to it. The page has
// them from the start, hidden: after going back to it, browsers fill only fields that
// the page itself brought.
func withRoom(items []shoppingItem) []shoppingItem {
	for range maxAdded {
		items = append(items, shoppingItem{Index: len(items), Added: true})
	}
	return items
}

// fingerprint changes with every line of a list, and with their order.
func fingerprint(items []shoppingItem) string {
	sum := sha256.New()
	for _, i := range items {
		_, _ = fmt.Fprintf(sum, "%q %q %q\n", i.Name, i.Quantity, i.Text)
	}
	return hex.EncodeToString(sum.Sum(nil)[:16])
}

func (s *server) shoppingPage(r *http.Request, recipe *store.Recipe, sc scale, units string, items []shoppingItem) shoppingPage {
	t := s.tr()
	p := shoppingPage{
		page:          s.page(r, "recipes", t.T("shopping_title")),
		ID:            recipe.ID,
		RecipeTitle:   recipe.Title,
		Cover:         smallCover(recipe.Cover),
		Back:          recipeAddress(recipe.ID) + sc.query(),
		Units:         units,
		List:          fingerprint(items),
		Items:         items,
		HomeAssistant: s.set.HomeAssistant != nil,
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
	if !s.set.ShoppingListButton {
		s.notFound(w, r)
		return
	}
	recipe := s.getRecipe(w, r)
	if recipe == nil {
		return
	}
	sc := readScale(r.URL.Query(), recipe.Servings)
	p := s.shoppingPage(r, recipe, sc, s.set.Units, s.shoppingList(r.Context(), recipe, sc, s.set.Units))
	p.Items = withRoom(p.Items)
	if r.URL.Query().Has("changed") {
		p.Status = &flash{Kind: "warn", Text: s.tr().T("shopping_changed")} // the next answer replaces it
	}
	s.render(w, http.StatusOK, "shopping", p)
}

// handleSendShopping sends the ticked items to Home Assistant. They are built
// again from the recipe. The form says which list its lines are from, which ones are
// ticked, and how each one reads: a person may have changed some, and added others.
func (s *server) handleSendShopping(w http.ResponseWriter, r *http.Request) {
	ha := s.set.HomeAssistant
	if !s.set.ShoppingListButton || ha == nil {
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
	t := s.tr()
	sc := readScale(r.PostForm, recipe.Servings)
	// Someone may have changed the units since the page was opened. What was
	// ticked is sent as it was shown.
	units, err := settings.Check(settings.Units, r.PostForm.Get("units"))
	if err != nil {
		units = s.set.Units
	}
	items := s.shoppingList(r.Context(), recipe, sc, units)
	if r.PostForm.Get("list") != fingerprint(items) {
		// The recipe was changed since, or the page is from an older version. The
		// numbers would mean other lines, so the person ticks the new list.
		address := shoppingAddress(recipe.ID, sc)
		if strings.Contains(address, "?") {
			address += "&changed=1#shopping-status"
		} else {
			address += "?changed=1#shopping-status"
		}
		if fromHTMX(r) {
			w.Header().Set("HX-Redirect", address)
			return
		}
		http.Redirect(w, r, address, http.StatusSeeOther) //nolint:gosec // always our own page: the only variable parts are numbers
		return
	}
	items = withRoom(items)
	ticked := map[int]bool{}
	for _, v := range r.PostForm["item"] {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 && n < len(items) {
			ticked[n] = true
		}
	}
	lines := s.lines(recipe.Language)
	for k := range items {
		written, ok := r.PostForm["text_"+strconv.Itoa(k)]
		if !ok {
			if items[k].Added {
				ticked[k] = false
			}
			continue // the page is from a version without this
		}
		switch text := cleanLine(written[0], items[k].Limit()); text {
		case "":
			ticked[k] = false
		case items[k].Text:
		default:
			items[k].retype(lines, text)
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
		sent, err := ha.Send(ctx, list)
		cancel()
		if err == nil {
			status = flash{Kind: "ok", Text: t.Plural("shopping_sent", sent)}
		} else {
			reason := homeassistant.Failed
			if e := (*homeassistant.Error)(nil); errors.As(err, &e) {
				reason = e.Reason
			}
			s.Logger.Warn("sending a shopping list to Home Assistant", "entity", ha.Entity(), "recipe", recipe.ID, "err", err)
			status = flash{Kind: "warn", Text: t.T("shopping_error_"+string(reason), "Entity", ha.Entity())}
			if sent > 0 {
				status.Text += " " + t.Plural("shopping_sent_before", sent)
			}
		}
	}
	if fromHTMX(r) {
		s.render(w, http.StatusOK, "shopping-status", &status)
		return
	}
	p := s.shoppingPage(r, recipe, sc, units, items)
	p.List = r.PostForm.Get("list") // the one without the changes, which the fields carry again
	p.Status = &status
	s.render(w, http.StatusOK, "shopping", p)
}
