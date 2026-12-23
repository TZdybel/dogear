package settings

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/TZdybel/dogear/internal/homeassistant"
	"github.com/TZdybel/dogear/internal/i18n"
	"github.com/TZdybel/dogear/internal/store"
)

var ctx = context.Background()

func openStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "dogear.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

// open starts Dogear's settings and returns what was logged.
func open(t *testing.T, st Store, o Options) (*Settings, *bytes.Buffer) {
	t.Helper()
	var log bytes.Buffer
	o.Logger = slog.New(slog.NewTextHandler(&log, nil))
	s, err := Open(ctx, st, o)
	if err != nil {
		t.Fatal(err)
	}
	return s, &log
}

func stored(t *testing.T, st Store) map[string]string {
	t.Helper()
	m, err := st.Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func save(t *testing.T, s *Settings, values map[Key]string) {
	t.Helper()
	if err := s.Save(ctx, values); err != nil {
		t.Fatal(err)
	}
}

// TestFirstStart: without a variable the default counts and nothing is stored,
// so that a variable that is added later still counts.
func TestFirstStart(t *testing.T) {
	st := openStore(t)
	s, log := open(t, st, Options{})
	v := s.Current()
	if v.Language != "en" || v.Translator.Lang() != "en" || v.Units != Imperial || v.GeminiModel != "" ||
		!v.ShoppingListButton || !v.BrowserOnlyNote || v.ShoppingList != "" || v.HomeAssistantURL != "" || v.HomeAssistant != nil {
		t.Errorf("defaults: %+v", v)
	}
	if got := stored(t, st); len(got) != 0 || log.Len() != 0 {
		t.Errorf("stored %v, logged %s", got, log)
	}
	// Saving the form as it is changes nothing either.
	save(t, s, map[Key]string{Language: "en", Units: "imperial", ShoppingListButton: "true", ShoppingList: "", HomeAssistantURL: " ", GeminiModel: ""})
	if got := stored(t, st); len(got) != 0 {
		t.Errorf("defaults were stored: %v", got)
	}

	start := map[Key]string{
		Language: "pl", GeminiModel: "gemini-x", ShoppingListButton: "false", ShoppingList: "todo.list", HomeAssistantURL: "http://ha.local:8123",
	}
	s, log = open(t, st, Options{Start: start})
	v = s.Current()
	if v.Language != "pl" || v.Translator.Lang() != "pl" || v.GeminiModel != "gemini-x" ||
		v.ShoppingListButton || v.ShoppingList != "todo.list" || v.HomeAssistantURL != "http://ha.local:8123" {
		t.Errorf("from the environment: %+v", v)
	}
	got := stored(t, st)
	if len(got) != len(start) || log.Len() != 0 {
		t.Errorf("stored %v, logged %s", got, log)
	}
	for k, want := range start {
		if got[string(k)] != want {
			t.Errorf("%s is stored as %q, want %q", k, got[string(k)], want)
		}
	}
	// It stays when the variables are gone.
	if s, _ = open(t, st, Options{}); s.Current().Language != "pl" {
		t.Error("the language is lost without its variable")
	}
}

func TestStoredValueWins(t *testing.T) {
	st := openStore(t)
	s, _ := open(t, st, Options{Start: map[Key]string{Language: "pl", ShoppingList: "todo.list"}})
	save(t, s, map[Key]string{Language: "en", ShoppingList: ""})
	s, log := open(t, st, Options{Start: map[Key]string{Language: "pl", ShoppingList: "todo.list", GeminiModel: "gemini-x"}})
	if v := s.Current(); v.Language != "en" || v.ShoppingList != "" || v.GeminiModel != "gemini-x" {
		t.Errorf("%+v", v)
	}
	if n := strings.Count(log.String(), "\n"); n != 2 || !strings.Contains(log.String(), "DOGEAR_LANGUAGE is ignored") ||
		!strings.Contains(log.String(), "DOGEAR_SHOPPING_LIST is ignored") || !strings.Contains(log.String(), "Settings page") {
		t.Errorf("%d lines: %s", n, log)
	}
	if _, log = open(t, st, Options{Start: map[Key]string{Language: "en"}}); log.Len() != 0 {
		t.Errorf("the same value was logged: %s", log)
	}
}

// TestBadStoredValue: a value that can't be used never stops Dogear.
func TestBadStoredValue(t *testing.T) {
	st := openStore(t)
	bad := map[string]string{
		"language": "xx", "gemini_model": "../x", "shopping_list_button": "", "browser_only_note": "?", "units": "cups", "shopping_list": "light.kitchen", "ha_url": "http://a:pass-word@b",
		"from_a_newer_version": "?",
	}
	if err := st.SaveSettings(ctx, bad); err != nil {
		t.Fatal(err)
	}
	s, log := open(t, st, Options{})
	if v := s.Current(); v.Language != "en" || v.GeminiModel != "" || !v.ShoppingListButton || v.ShoppingList != "" || v.HomeAssistantURL != "" {
		t.Errorf("%+v", v)
	}
	if n := strings.Count(log.String(), "level=WARN"); n != len(All) || strings.Contains(log.String(), "pass-word") {
		t.Errorf("%d warnings: %s", n, log)
	}
	if !maps.Equal(stored(t, st), bad) {
		t.Error("the stored values were changed")
	}
	// Choosing the default puts it right.
	save(t, s, map[Key]string{Language: "en"})
	if got := stored(t, st)["language"]; got != "en" {
		t.Errorf("stored %q", got)
	}
}

func TestSave(t *testing.T) {
	st := openStore(t)
	s, log := open(t, st, Options{})
	before := s.Current()
	save(t, s, map[Key]string{ShoppingList: " todo.list ", GeminiModel: "gemini-x"})
	if v := s.Current(); v.ShoppingList != "todo.list" || v.GeminiModel != "gemini-x" || v.Language != "en" {
		t.Errorf("%+v", v)
	}
	if before.ShoppingList != "" {
		t.Error("values that someone holds have changed")
	}
	if !strings.Contains(log.String(), "setting=shopping_list value=todo.list") {
		t.Errorf("log: %s", log)
	}

	// One bad value, and none of them is saved.
	for key, value := range map[Key]string{
		Language: "xx", GeminiModel: "a/b", ShoppingListButton: "", ShoppingList: "Todo.List", HomeAssistantURL: "ha.local:8123", "no_such": "x",
	} {
		values := map[Key]string{Language: "pl", ShoppingListButton: "false"}
		values[key] = value
		now := s.Current()
		var refused Refused
		if err := s.Save(ctx, values); !errors.As(err, &refused) || len(refused) != 1 || refused[key] == nil {
			t.Errorf("%s=%q: %v", key, value, err)
		}
		if s.Current() != now {
			t.Errorf("%s=%q: something has changed", key, value)
		}
	}
	if got := stored(t, st); !maps.Equal(got, map[string]string{"shopping_list": "todo.list", "gemini_model": "gemini-x"}) {
		t.Errorf("stored %v", got)
	}

	// What can't be stored doesn't count either.
	_ = st.Close()
	if err := s.Save(ctx, map[Key]string{Language: "pl"}); err == nil || s.Current().Language != "en" {
		t.Errorf("%v, language %s", err, s.Current().Language)
	}
}

// TestSaveTogether: when several people save at the same moment, no change is
// lost, and what counts is what the database has.
func TestSaveTogether(t *testing.T) {
	st := openStore(t)
	s, _ := open(t, st, Options{})
	for n := range 100 {
		values := map[Key]string{
			Language:         []string{"pl", "en"}[n%2], // the first is not the default, which isn't stored
			GeminiModel:      fmt.Sprint("model-", n),
			ShoppingList:     fmt.Sprint("todo.list", n),
			HomeAssistantURL: fmt.Sprint("http://home:", 8000+n),
		}
		var people sync.WaitGroup
		for key, value := range values {
			people.Go(func() {
				if err := s.Save(ctx, map[Key]string{key: value}); err != nil {
					t.Error(err)
				}
			})
		}
		people.Wait()
		v, db := s.Current(), stored(t, st)
		counts := map[Key]string{Language: v.Language, GeminiModel: v.GeminiModel, ShoppingList: v.ShoppingList, HomeAssistantURL: v.HomeAssistantURL}
		for key, want := range values {
			if counts[key] != want || db[string(key)] != want {
				t.Fatalf("round %d, %s: %q counts and %q is stored, want %q", n, key, counts[key], db[string(key)], want)
			}
		}
	}
}

// TestLength: the same limit holds everywhere, and a long value never gets into
// an error or the log.
func TestLength(t *testing.T) {
	long, most := strings.Repeat("a", 60_000), "http://"+strings.Repeat("ą", MaxLength-len("http://"))
	for _, d := range All {
		if _, err := Check(d.Key, long); !errors.Is(err, ErrLong) || len(err.Error()) > 100 {
			t.Errorf("%s: %.200v", d.Key, err)
		}
	}
	if _, err := Check(HomeAssistantURL, " "+most+" "); err != nil {
		t.Errorf("%d characters: %v", MaxLength, err)
	}
	if _, err := Check(HomeAssistantURL, most+"a"); !errors.Is(err, ErrLong) {
		t.Errorf("one more: %v", err)
	}
	st := openStore(t)
	bad := map[string]string{}
	for _, d := range All {
		bad[string(d.Key)] = long
	}
	if err := st.SaveSettings(ctx, bad); err != nil {
		t.Fatal(err)
	}
	s, log := open(t, st, Options{})
	if err := s.Save(ctx, map[Key]string{HomeAssistantURL: "http://" + long}); err == nil {
		t.Error("a long address was saved")
	}
	if s.Current().HomeAssistantURL != "" || strings.Count(log.String(), "level=WARN") != len(All) || log.Len() > 300*len(All) {
		t.Errorf("%d bytes were logged", log.Len())
	}
}

type place struct{ address, entity string }

func (p *place) Entity() string                                        { return p.entity }
func (p *place) Send(context.Context, homeassistant.List) (int, error) { return 0, nil }

func TestHomeAssistant(t *testing.T) {
	st := openStore(t)
	connect := func(address, entity string) (HomeAssistant, error) { return &place{address, entity}, nil }
	s, _ := open(t, st, Options{Connect: connect})
	is := func(want *place) {
		t.Helper()
		got, _ := s.Current().HomeAssistant.(*place)
		if (got == nil) != (want == nil) || got != nil && *got != *want {
			t.Errorf("got %+v, want %+v", got, want)
		}
	}
	is(nil)
	save(t, s, map[Key]string{ShoppingList: "todo.list"})
	is(nil) // no address
	save(t, s, map[Key]string{HomeAssistantURL: "http://one:8123"})
	is(&place{"http://one:8123", "todo.list"})
	same := s.Current().HomeAssistant
	save(t, s, map[Key]string{Language: "pl"})
	if s.Current().HomeAssistant != same {
		t.Error("another setting made a new client")
	}
	save(t, s, map[Key]string{HomeAssistantURL: "http://two:8123"})
	is(&place{"http://two:8123", "todo.list"})
	save(t, s, map[Key]string{ShoppingList: "script.list"})
	is(&place{"http://two:8123", "script.list"})
	save(t, s, map[Key]string{ShoppingList: ""})
	is(nil)

	// Inside Home Assistant the address is known, but not needed.
	save(t, s, map[Key]string{ShoppingList: "todo.list", HomeAssistantURL: ""})
	s, _ = open(t, st, Options{Connect: connect, UsualHomeAssistant: homeassistant.AppURL})
	is(&place{homeassistant.AppURL, "todo.list"})
	// Without a token nothing is sent, whatever is set.
	s, _ = open(t, st, Options{UsualHomeAssistant: homeassistant.AppURL})
	is(nil)
}

// TestTranslated: every language says its own name.
func TestTranslated(t *testing.T) {
	seen := map[string]bool{}
	for _, lang := range i18n.Languages() {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		seen[tr.T("language_name")] = true
	}
	if len(seen) != len(i18n.Languages()) || seen["language_name"] {
		t.Errorf("%v", seen)
	}
}

// TestUnits: they follow the language until someone chooses, and stay after that.
func TestUnits(t *testing.T) {
	st := openStore(t)
	s, _ := open(t, st, Options{})
	is := func(want string, inDatabase bool) {
		t.Helper()
		value, there := stored(t, st)["units"]
		if got := s.Current().Units; got != want || there != inDatabase || there && value != want {
			t.Errorf("%s counts and %q is stored, want %s", got, value, want)
		}
	}
	is(Imperial, false)
	save(t, s, map[Key]string{Language: "pl"})
	is(Metric, false)
	save(t, s, map[Key]string{Units: "metric"}) // the form as it was
	is(Metric, false)
	save(t, s, map[Key]string{Language: "en"})
	is(Imperial, false)
	save(t, s, map[Key]string{Units: " Metric "})
	is(Metric, true)
	for _, language := range []string{"pl", "en"} {
		save(t, s, map[Key]string{Language: language})
		is(Metric, true)
	}
	s, _ = open(t, st, Options{Start: map[Key]string{Language: "pl"}}) // also after a restart
	is(Metric, true)
	save(t, s, map[Key]string{Units: "imperial"})
	is(Imperial, true)

	// Both at once: what is chosen counts, and not the language of before.
	for range 20 { // the order of a map is random
		st = openStore(t)
		s, _ = open(t, st, Options{Start: map[Key]string{Language: "pl"}})
		save(t, s, map[Key]string{Language: "en", Units: "metric"})
		is(Metric, true)
	}
	// Every version before had no such setting.
	st = openStore(t)
	if err := st.SaveSettings(ctx, map[string]string{"language": "pl"}); err != nil {
		t.Fatal(err)
	}
	s, _ = open(t, st, Options{})
	is(Metric, false)
	if got := initial(Units, "xx"); got != Metric {
		t.Errorf("a language without recipes starts with %s", got)
	}
}

// TestLanguageCode: capital letters don't matter, and what is stored is the
// code as the file with the translation has it.
func TestLanguageCode(t *testing.T) {
	real := i18n.Files
	t.Cleanup(func() { i18n.Files = real })
	i18n.Files = fstest.MapFS{"locales/en.toml": {}, "locales/pt-BR.toml": {}}
	for value, want := range map[string]string{"\tEN\n": "en", "pt-br": "pt-BR", "pt-BR": "pt-BR", "pt": "", "pl": "", "": ""} {
		if got, err := Check(Language, value); got != want || (err == nil) != (want != "") {
			t.Errorf("%q: %q, %v", value, got, err)
		}
	}
}
