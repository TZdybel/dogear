package server

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/TZdybel/dogear/internal/ai"
	"github.com/TZdybel/dogear/internal/lang"
	"github.com/TZdybel/dogear/internal/otherapps"
	"github.com/TZdybel/dogear/internal/settings"
)

// The parts of the settings page that a saved form leads back to.
const (
	languagePart = "language"
	unitsPart    = "units"
	shoppingPart = "shopping-list"
	importsPart  = "imports"
	homePart     = "home" // on the first page
)

// partOf tells which part of the page holds a setting.
var partOf = map[settings.Key]string{
	settings.Language:           languagePart,
	settings.Units:              unitsPart,
	settings.ShoppingListButton: shoppingPart, settings.ShoppingList: shoppingPart, settings.HomeAssistantURL: shoppingPart,
	settings.GeminiModel:     importsPart,
	settings.BrowserOnlyNote: homePart,
}

// handleSettings shows what can be changed while Dogear runs, the export, and
// what Dogear does by itself.
func (s *server) handleSettings(w http.ResponseWriter, r *http.Request) {
	s.render(w, http.StatusOK, "settings", s.settingsPage(r))
}

func (s *server) settingsPage(r *http.Request) settingsPage {
	set, usual := s.set, s.Settings.UsualHomeAssistant
	t := set.Translator
	p := settingsPage{
		page: s.page(r, "", t.T("settings_title")), uploadView: uploadView{Action: "/settings/copy", Limit: maxCopy}, YTDLP: s.YTDLP,
		Saved:          r.URL.Query().Get("saved"),
		ShoppingButton: set.ShoppingListButton,
		ShoppingList:   fieldView{Name: string(settings.ShoppingList), Value: set.ShoppingList, Hint: t.T("ha_entity_hint"), Placeholder: "todo.shopping_list"},
		HomeAssistant:  fieldView{Name: string(settings.HomeAssistantURL), Value: set.HomeAssistantURL, Hint: t.T("ha_url_hint"), Placeholder: cmp.Or(usual, "http://192.168.1.10:8123")},
		ImportsOff:     s.Wake == nil,
		IPhone:         strings.Contains(r.UserAgent(), "iPhone"),
		Model:          fieldView{Name: string(settings.GeminiModel), Value: set.GeminiModel, Hint: t.T("model_hint", "Model", ai.DefaultModel), Placeholder: ai.DefaultModel},
	}
	for _, l := range s.languages {
		l.On = l.Value == set.Language
		p.Languages = append(p.Languages, l)
	}
	for _, units := range []string{settings.Metric, settings.Imperial} {
		p.Units = append(p.Units, option{Value: units, Text: t.T("units_" + units), On: units == set.Units})
	}
	p.LanguageText = t.T("language_text")
	if lang.Get(set.Language) == nil {
		p.LanguageText = t.T("language_text_interface")
	}
	if usual != "" {
		p.HomeAssistant.Hint = t.T("ha_url_usual", "Address", usual)
	}
	switch {
	case s.Settings.Connect == nil:
		p.NotSent, p.Unfinished = t.T("ha_no_token"), set.ShoppingList != "" || set.HomeAssistantURL != ""
	case set.ShoppingList != "" && set.HomeAssistant == nil:
		p.NotSent, p.Unfinished = t.T("ha_no_address"), true
	}
	if q := r.URL.Query(); q.Has("loaded") {
		n := func(name string) int { n, _ := strconv.Atoi(q.Get(name)); return n }
		p.Flash = &flash{Kind: "ok", Text: t.T("flash_copy", "Recipes", n("loaded"), "Links", n("links"))}
		if app := q.Get("app"); otherapps.Names[app] != "" {
			p.Flash.Text = t.T("flash_loaded", "App", otherapps.Names[app], "Recipes", n("loaded"))
		} else if app == otherapps.Schema {
			p.Flash.Text = t.T("flash_loaded_recipes", "Recipes", n("loaded"))
		}
		if known := n("known"); known > 0 {
			p.Flash.Text += " " + t.T("flash_copy_known", "Count", known)
		}
		if unread := n("unread"); unread > 0 {
			p.Flash.Kind = "warn"
			p.Flash.Text += " " + t.T("flash_loaded_unread", "Count", unread)
		}
		if broken := n("broken"); broken > 0 {
			p.Flash.Kind = "warn"
			p.Flash.Text += " " + t.T("flash_copy_pictures", "Count", broken)
		}
	}
	cards, err := s.Store.ListCards(r.Context())
	if err != nil {
		s.Logger.Error("looking for recipes to export", "err", err)
	}
	p.HasRecipes = len(cards) > 0
	if s.Snapshots != nil {
		if last := s.Snapshots.Last(); !last.IsZero() {
			p.Snapshot = s.when(last)
		}
	}
	return p
}

// handleSaveSettings changes settings for everyone at home. A form sends one
// or more of them, and those that it leaves out stay as they are.
func (s *server) handleSaveSettings(w http.ResponseWriter, r *http.Request) {
	if !s.parseForm(w, r) {
		return
	}
	values, part := map[settings.Key]string{}, ""
	for _, d := range settings.All {
		// The last one counts: a switch that is off sends nothing, so its
		// form sends "false" before it.
		if v := r.PostForm[string(d.Key)]; len(v) > 0 {
			values[d.Key], part = v[len(v)-1], partOf[d.Key]
		}
	}
	if len(values) == 0 {
		http.Error(w, s.tr().T("error_generic"), http.StatusBadRequest)
		return
	}
	err := s.checkModel(r.Context(), values[settings.GeminiModel])
	if err == nil {
		err = s.Settings.Save(r.Context(), values)
	}
	var refused settings.Refused
	switch {
	case errors.As(err, &refused) && (refused[settings.Language] != nil || refused[settings.Units] != nil || refused[settings.ShoppingListButton] != nil || refused[settings.BrowserOnlyNote] != nil):
		// The page offers only what can be chosen.
		http.Error(w, s.tr().T("error_generic"), http.StatusBadRequest)
	case refused != nil:
		p := s.settingsPage(r)
		for _, f := range []*fieldView{&p.ShoppingList, &p.HomeAssistant, &p.Model} {
			key := settings.Key(f.Name)
			if v, ok := values[key]; ok {
				f.Value = v // what was typed, also next to the one that is refused
			}
			switch why := refused[key]; {
			case errors.Is(why, settings.ErrLong):
				f.Error = s.tr().T("refused_long", "Limit", settings.MaxLength)
			case errors.Is(why, ai.ErrModel):
				f.Error = s.tr().T("refused_unknown_model")
			case why != nil:
				f.Error = s.tr().T("refused_" + f.Name)
			}
		}
		s.render(w, http.StatusUnprocessableEntity, "settings", p)
	case err != nil:
		s.fail(w, "saving settings", err)
	case part == homePart:
		http.Redirect(w, r, "/", http.StatusSeeOther)
	default:
		http.Redirect(w, r, "/settings?saved="+part+"#"+part, http.StatusSeeOther)
	}
}

// checkModel refuses an AI model that Google doesn't have, before imports fail
// because of it. If Google can't be asked right now, the name is taken as it is.
func (s *server) checkModel(ctx context.Context, name string) error {
	name, err := settings.Check(settings.GeminiModel, name)
	if err != nil || name == "" || s.CheckModel == nil {
		return nil //nolint:nilerr // Save says what is wrong
	}
	err = s.CheckModel(ctx, name)
	if errors.Is(err, ai.ErrModel) {
		return settings.Refused{settings.GeminiModel: err}
	}
	if err != nil {
		s.Logger.Warn("the AI model could not be checked", "model", name, "err", err)
	}
	return nil
}

// corgiLook returns the corgi drawn on pages: Tori, unless the person picked
// Dango in the settings.
func corgiLook(r *http.Request) string {
	if c, err := r.Cookie("corgi"); err == nil && c.Value == "dango" {
		return "dango"
	}
	return "tori"
}

// handleCorgi keeps the corgi picked in the settings in a cookie, as the
// theme is kept. A cookie, not a database setting, because each phone can
// pick its own.
func (s *server) handleCorgi(w http.ResponseWriter, r *http.Request) {
	look := r.FormValue("corgi")
	if look != "tori" && look != "dango" {
		http.Error(w, "unknown corgi", http.StatusBadRequest)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "corgi", Value: look, Path: "/", MaxAge: 34560000, SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil, HttpOnly: true}) //nolint:gosec // Dogear also runs over plain HTTP, and this is only a picture to show
	http.Redirect(w, r, "/settings?saved=corgi#corgi", http.StatusSeeOther)
}
