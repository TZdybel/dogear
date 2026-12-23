// Package settings holds what can be changed on the Settings page while Dogear
// runs. The values are in the database. Everyone reads them through Current, so
// a change counts from the next request on, without a restart.
//
// What Dogear needs to start, and every key, stays in package config.
package settings

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"

	"github.com/TZdybel/dogear/internal/homeassistant"
	"github.com/TZdybel/dogear/internal/i18n"
	"github.com/TZdybel/dogear/internal/lang"
)

// Key names a setting in the database and in the form. Don't rename one: the
// names are in people's data.
type Key string

// The settings.
const (
	Language           Key = "language"
	Units              Key = "units"
	GeminiModel        Key = "gemini_model"
	ShoppingListButton Key = "shopping_list_button"
	ShoppingList       Key = "shopping_list"
	HomeAssistantURL   Key = "ha_url"
	BrowserOnlyNote    Key = "browser_only_note"
)

// All lists the settings, each with the environment variable, if any, that can
// give it a value at the first start.
var All = []struct {
	Key      Key
	Variable string
}{
	{Language, "DOGEAR_LANGUAGE"},
	{Units, ""},
	{GeminiModel, "DOGEAR_GEMINI_MODEL"},
	{ShoppingListButton, "DOGEAR_SHOPPING_LIST_BUTTON"},
	{ShoppingList, "DOGEAR_SHOPPING_LIST"},
	{HomeAssistantURL, "DOGEAR_HA_URL"},
	{BrowserOnlyNote, ""},
}

// The values of Units.
const (
	Metric   = "metric"   // g, ml, °C
	Imperial = "imperial" // oz, lb, fl oz, °F
)

// modelName allows what names of models are made of, because the name
// becomes part of an address.
var modelName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`)

// MaxLength limits a value, in characters. The page has the same limit.
const MaxLength = 300

// ErrLong means that a value is longer than MaxLength. Such a value is never
// quoted, so that it can't fill the log.
var ErrLong = fmt.Errorf("longer than %d characters", MaxLength)

// Check returns a value as it is stored, or an error that says what is wrong
// with it. The same rules hold for the environment, the page and the database.
func Check(key Key, value string) (string, error) {
	value = strings.TrimSpace(value)
	if utf8.RuneCountInString(value) > MaxLength {
		return "", ErrLong
	}
	switch key {
	case Language:
		known := i18n.Languages()
		at := slices.IndexFunc(known, func(l string) bool { return strings.EqualFold(l, value) })
		if at < 0 {
			return "", fmt.Errorf("unsupported language %q, choose one of %v", value, known)
		}
		value = known[at]
	case Units:
		if value = strings.ToLower(value); value != Metric && value != Imperial {
			return "", fmt.Errorf("must be %s or %s, got %q", Metric, Imperial, value)
		}
	case GeminiModel:
		if value != "" && !modelName.MatchString(value) {
			return "", fmt.Errorf("%q must be a model name such as gemini-3.5-flash-lite", value)
		}
	case ShoppingListButton, BrowserOnlyNote:
		on, err := strconv.ParseBool(value)
		if err != nil {
			return "", fmt.Errorf("must be true or false, got %q", value)
		}
		value = strconv.FormatBool(on)
	case ShoppingList:
		if value != "" && !homeassistant.ValidEntity(value) {
			return "", fmt.Errorf("%q must be script.<name> or todo.<name>, as Home Assistant shows it", value)
		}
	case HomeAssistantURL:
		if value != "" {
			// The error doesn't quote the address: it could hold a password.
			if err := homeassistant.CheckURL(value); err != nil {
				return "", err
			}
		}
	default:
		return "", errors.New("no such setting")
	}
	return value, nil
}

// HomeAssistant is where a shopping list can be sent.
type HomeAssistant interface {
	Entity() string // the script or to-do list
	Send(ctx context.Context, list homeassistant.List) (sent int, err error)
}

// Values are the settings at one moment. They never change; a new setting
// makes new Values.
type Values struct {
	Language string
	// Translator writes in the interface language.
	Translator *i18n.Translator
	// Units are Metric or Imperial. Until someone chooses, they follow the
	// language.
	Units string
	// GeminiModel is the AI model, or "" for the one Dogear was tested with.
	GeminiModel string
	// ShoppingListButton shows the shopping list under a recipe's
	// ingredients. Off, there is neither the button nor the page.
	ShoppingListButton bool
	// ShoppingList is the script or to-do list in Home Assistant that
	// ingredients can be sent to, or "".
	ShoppingList string
	// HomeAssistantURL is Home Assistant's address, or "" for the usual one.
	HomeAssistantURL string
	// BrowserOnlyNote shows on the first page what is missing without HTTPS,
	// until someone closes the note.
	BrowserOnlyNote bool
	// HomeAssistant sends lists. It is nil if anything it needs is missing.
	HomeAssistant HomeAssistant
}

// Store is where the values are kept.
type Store interface {
	Settings(ctx context.Context) (map[string]string, error)
	SaveSettings(ctx context.Context, values map[string]string) error
}

// Options are what package config knows.
type Options struct {
	// Start has the values from the environment, as Check returns them.
	Start map[Key]string
	// UsualHomeAssistant is the address that is used while none is set. It is
	// known only inside Home Assistant.
	UsualHomeAssistant string
	// Connect reaches Home Assistant with the user's token. It is nil without
	// a token.
	Connect func(address, entity string) (HomeAssistant, error)
	Logger  *slog.Logger
}

// Settings are the current values and the way to change them.
type Settings struct {
	Options
	store       Store
	translators map[string]*i18n.Translator
	current     atomic.Pointer[Values]

	mu     sync.Mutex     // one change at a time
	stored map[Key]string // what the database has, also if it can't be used
}

// Open reads the stored settings. One that isn't stored yet takes its value
// from the environment and keeps it. After that, the stored one counts.
func Open(ctx context.Context, st Store, o Options) (*Settings, error) {
	if o.Logger == nil {
		o.Logger = slog.New(slog.DiscardHandler)
	}
	s := &Settings{Options: o, store: st, translators: map[string]*i18n.Translator{}, stored: map[Key]string{}}
	for _, code := range i18n.Languages() {
		tr, err := i18n.New(code)
		if err != nil {
			return nil, err
		}
		s.translators[code] = tr
	}
	rows, err := st.Settings(ctx)
	if err != nil {
		return nil, err
	}
	fresh := map[string]string{}
	for _, d := range All {
		start, given := o.Start[d.Key]
		stored, ok := rows[string(d.Key)]
		switch {
		case ok:
			s.stored[d.Key] = stored
			if v, err := Check(d.Key, stored); err != nil {
				o.Logger.Warn("a stored setting can't be used, so its default counts. Set it again on the Settings page", "setting", d.Key, "err", err)
			} else if given && v != start {
				o.Logger.Info(d.Variable+" is ignored, because this setting is kept in the app now. Change it on the Settings page", "variable", start, "setting", v)
			}
		case given:
			s.stored[d.Key], fresh[string(d.Key)] = start, start
		}
	}
	if len(fresh) > 0 {
		if err := st.SaveSettings(ctx, fresh); err != nil {
			return nil, err
		}
	}
	v, err := s.build(s.stored)
	if err != nil {
		return nil, err
	}
	s.current.Store(v)
	return s, nil
}

// Current returns the settings that count now. Take them once for a piece of
// work whose parts must fit together.
func (s *Settings) Current() *Values { return s.current.Load() }

// Refused says for each setting why its value can't be used.
type Refused map[Key]error

func (r Refused) Error() string {
	var all []string
	for _, k := range slices.Sorted(maps.Keys(r)) {
		all = append(all, string(k)+": "+r[k].Error())
	}
	return strings.Join(all, "; ")
}

// Save changes some settings for everyone. If one of the values can't be
// used, none is saved and the error is a Refused.
func (s *Settings) Save(ctx context.Context, values map[Key]string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next, changed, refused := maps.Clone(s.stored), map[string]string{}, Refused{}
	language := s.Current().Language
	if v, err := Check(Language, values[Language]); err == nil {
		language = v
	}
	for key, value := range values {
		v, err := Check(key, value)
		if err != nil {
			refused[key] = err
			continue
		}
		// A default that nobody changed isn't stored, so that a variable
		// that is added later still counts.
		if old, ok := s.stored[key]; ok && v == old || !ok && v == initial(key, language) {
			continue
		}
		next[key], changed[string(key)] = v, v
	}
	if len(refused) > 0 {
		return refused
	}
	if len(changed) == 0 {
		return nil
	}
	v, err := s.build(next)
	if err != nil {
		return err
	}
	if err := s.store.SaveSettings(ctx, changed); err != nil {
		return err
	}
	s.stored = next
	s.current.Store(v)
	for _, key := range slices.Sorted(maps.Keys(changed)) {
		s.Logger.Info("setting changed", "setting", key, "value", changed[key])
	}
	return nil
}

// initial is the value of a setting that nobody set, in an installation with
// this language.
func initial(key Key, language string) string {
	switch key {
	case Language:
		return "en"
	case Units:
		// Hardly any country but the USA cooks in ounces, so a language that
		// recipes can't be written in starts with metric.
		if words := lang.Get(language); words != nil && words.Imperial {
			return Imperial
		}
		return Metric
	case ShoppingListButton, BrowserOnlyNote:
		return "true"
	}
	return ""
}

func (s *Settings) build(stored map[Key]string) (*Values, error) {
	language := ""
	value := func(key Key) string {
		if v, ok := stored[key]; ok {
			if v, err := Check(key, v); err == nil {
				return v
			}
		}
		return initial(key, language)
	}
	language = value(Language)
	v := &Values{
		Language:           language,
		Units:              value(Units),
		GeminiModel:        value(GeminiModel),
		ShoppingListButton: value(ShoppingListButton) == "true",
		ShoppingList:       value(ShoppingList),
		HomeAssistantURL:   value(HomeAssistantURL),
		BrowserOnlyNote:    value(BrowserOnlyNote) == "true",
	}
	v.Translator = s.translators[v.Language]
	address := cmp.Or(v.HomeAssistantURL, s.UsualHomeAssistant)
	if s.Connect == nil || v.ShoppingList == "" || address == "" {
		return v, nil
	}
	// The same place keeps its connection.
	if old := s.Current(); old != nil && old.HomeAssistant != nil && old.ShoppingList == v.ShoppingList && old.HomeAssistantURL == v.HomeAssistantURL {
		v.HomeAssistant = old.HomeAssistant
		return v, nil
	}
	ha, err := s.Connect(address, v.ShoppingList)
	if err != nil {
		return nil, err
	}
	v.HomeAssistant = ha
	return v, nil
}

// LogAttrs describes the settings for the log.
func (v *Values) LogAttrs() []any {
	return []any{
		"language", v.Language,
		"units", v.Units,
		"gemini_model", v.GeminiModel,
		"shopping_list_button", v.ShoppingListButton,
		"shopping_list", v.ShoppingList,
		"home_assistant", v.HomeAssistantURL,
	}
}
