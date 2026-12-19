package i18n

import (
	"maps"
	"slices"
	"testing"

	"github.com/BurntSushi/toml"
)

func keys(t *testing.T, lang string) []string {
	t.Helper()
	var m map[string]any
	data, err := localeFiles.ReadFile("locales/" + lang + ".toml")
	if err != nil {
		t.Fatal(err)
	}
	if err := toml.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	return slices.Sorted(maps.Keys(m))
}

func TestEveryLanguageHasEveryKey(t *testing.T) {
	want := keys(t, "en")
	for _, lang := range Supported {
		got := keys(t, lang)
		for _, k := range want {
			if !slices.Contains(got, k) {
				t.Errorf("%s.toml is missing %q", lang, k)
			}
		}
		for _, k := range got {
			if !slices.Contains(want, k) {
				t.Errorf("%s.toml has %q, which en.toml lacks", lang, k)
			}
		}
	}
}

func TestTranslate(t *testing.T) {
	pl, err := New("pl")
	if err != nil {
		t.Fatal(err)
	}
	if got := pl.T("paste_button"); got != "Importuj" {
		t.Errorf("pl paste_button = %q", got)
	}
	if got := pl.T("import_next_try", "Time", "12:00"); got != "Następna próba: 12:00." {
		t.Errorf("template data: %q", got)
	}
	if got := pl.T("no_such_key"); got != "no_such_key" {
		t.Errorf("unknown key should come back as is, got %q", got)
	}
	if pl.Lang() != "pl" {
		t.Errorf("Lang() = %q", pl.Lang())
	}
}

func TestUnsupportedLanguage(t *testing.T) {
	if _, err := New("xx"); err == nil {
		t.Error("expected an error")
	}
}
