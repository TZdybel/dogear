package i18n

import (
	"io/fs"
	"maps"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/BurntSushi/toml"
)

func keys(t *testing.T, lang string) []string {
	t.Helper()
	var m map[string]any
	if _, err := toml.DecodeFS(Files, "locales/"+lang+".toml", &m); err != nil {
		t.Fatal(err)
	}
	return slices.Sorted(maps.Keys(m))
}

// TestKeys: English and Polish are complete. Any other language may lack
// texts, but has none that nobody uses, and says its own name.
func TestKeys(t *testing.T) {
	want := keys(t, "en")
	if got := Languages(); !slices.Contains(got, "en") || !slices.Contains(got, "pl") {
		t.Fatalf("languages: %v", got)
	}
	for _, lang := range Languages() {
		got := keys(t, lang)
		for _, k := range want {
			if !slices.Contains(got, k) && (lang == "pl" || k == "language_name") {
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

// TestMissingText: people never see a key, but the English text. Its plural
// follows the English rules.
func TestMissingText(t *testing.T) {
	english, err := fs.ReadFile(Files, "locales/en.toml")
	if err != nil {
		t.Fatal(err)
	}
	real := Files
	t.Cleanup(func() { Files = real })
	Files = fstest.MapFS{
		"locales/en.toml": {Data: english},
		"locales/pl.toml": {Data: []byte("save = \"Zapisz\"\n[trash_days_left]\none = \"{{.Count}} dzień\"\nother = \"{{.Count}} dni\"\n")},
	}
	pl, err := New("pl")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ got, want string }{
		{pl.T("save"), "Zapisz"},
		{pl.T("paste_button"), "Import"},
		{pl.T("import_next_try", "Time", "12:00"), "Next try: 12:00."},
		{pl.Plural("servings_count", 1), "1 serving"},
		{pl.Plural("servings_count", 3), "3 servings"},
		{pl.Plural("servings_count", "1.5"), "1.5 servings"},
		{pl.Plural("trash_days_left", 1), "1 dzień"},
		{pl.Plural("trash_days_left", 3), "3 dni"}, // without "few"
		{pl.T("no_such_key"), "no_such_key"},
	} {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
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
