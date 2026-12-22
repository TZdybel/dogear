package lang

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/BurntSushi/toml"
)

// TestSameAsBefore compares every word with version 1.3.0, which had them
// among its interface text. A word that is lost makes saved recipes read
// differently. Someone who adds a word adds it to the list here as well.
func TestSameAsBefore(t *testing.T) {
	for _, code := range []string{"en", "pl"} {
		var old map[string]any
		if _, err := toml.DecodeFile("testdata/1.3.0/"+code+".toml", &old); err != nil {
			t.Fatal(err)
		}
		used := map[string]bool{"count_form": true} // TestCategory has this one
		text := func(key string) string {
			used[key] = true
			s, ok := old[key].(string)
			if !ok {
				t.Errorf("%s: no %s in the old file", code, key)
			}
			return s
		}
		list := func(key string) (l List) {
			if err := l.UnmarshalText([]byte(text(key))); err != nil {
				t.Error(err)
			}
			return l
		}
		p := Get(code)
		for key, got := range map[string]string{"decimal_separator": p.Decimal, "unit_to_taste": p.ToTaste, "unit_some": p.Some, "optional": p.Optional} {
			if want := text(key); got != want {
				t.Errorf("%s: %s is %q, was %q", code, key, got, want)
			}
		}
		for key, got := range map[string]List{"range_words": p.Ranges, "about_words": p.About, "staple_words": p.Staples, "staple_joiners": p.Joiners} {
			if want := list(key); !slices.Equal(got, want) {
				t.Errorf("%s: %s is %q, was %q", code, key, got, want)
			}
		}
		var numbers Numbers
		if err := numbers.UnmarshalText([]byte(text("number_words"))); err != nil || !maps.Equal(p.Numbers, numbers) {
			t.Errorf("%s: numbers are %v, were %v, %v", code, p.Numbers, numbers, err)
		}
		// forms compares what follows each kind of number.
		forms := func(key string, name func(n float64) string) {
			used[key] = true
			was, _ := old[key].(map[string]any)
			for n, category := range map[float64]string{1: "one", 3: "few", 5: "many", 1.5: "other"} {
				want, ok := was[category].(string)
				if !ok {
					want, _ = was["other"].(string)
				}
				if got := name(n); got != want || want == "" {
					t.Errorf("%s: %s after %g is %q, was %q", code, key, n, got, want)
				}
			}
		}
		for unit, u := range p.Units {
			forms("unit_"+unit, func(n float64) string { return p.Unit(unit, n) })
			if want := list("unit_" + unit + "_also"); !slices.Equal(u.Also, want) {
				t.Errorf("%s: other words for %s are %q, were %q", code, unit, u.Also, want)
			}
		}
		for unit := range p.Sources {
			forms("source_"+unit, func(n float64) string { return p.Source(unit, n) })
		}
		for key := range old {
			if !used[key] {
				t.Errorf("%s: %s is gone", code, key)
			}
		}
	}
}

func TestCategory(t *testing.T) {
	for code, want := range map[string]map[float64]string{
		"pl": {0.25: "other", 0.5: "other", 1: "one", 1.5: "other", 2: "few", 4: "few", 5: "many", 12: "many", 22: "few", 25: "many", 100: "many", 1.0 / 3: "other", 10_000_001: "many"},
		// Below one, English has "½ cup", not "½ cups".
		"en": {0: "other", 0.25: "one", 0.5: "one", 1.0 / 3: "one", 1: "one", 1.25: "other", 1.5: "other", 2: "other", 21: "other", 10_000_001: "other"},
	} {
		for n, category := range want {
			if got := Get(code).Category(n); got != category {
				t.Errorf("%s %g: %q, want %q", code, n, got, category)
			}
		}
	}
}

func TestSameWord(t *testing.T) {
	for _, c := range []struct {
		code, a, b string
		want       bool
	}{
		{"pl", "jajko", "jajek", true}, {"pl", "Ząbek", "zabki", true}, {"pl", "jajko", "cebula", false}, {"pl", "z", "z", true}, {"pl", "z", "ze", false}, {"pl", "", "", true},
		{"en", "egg", "eggs", true}, {"en", "egg", "onion", false},
	} {
		if got := Get(c.code).SameWord(c.a, c.b); got != c.want {
			t.Errorf("%s: %q and %q: %v", c.code, c.a, c.b, got)
		}
	}
}

func TestOf(t *testing.T) {
	for code, want := range map[string]string{"pl": "pl", "en": "en", "xx": "en", "": "en"} {
		if got := Of(code).Code; got != want {
			t.Errorf("%q gets recipes in %q, want %q", code, got, want)
		}
	}
	if Get("xx") != nil {
		t.Error("a language without a folder")
	}
}

// TestMistakes: a folder that is wrong says so, instead of misreading recipes.
func TestMistakes(t *testing.T) {
	good, err := fs.ReadFile(folders, "en/words.toml")
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct{ folder, old, new, want string }{
		"nothing wrong": {"en", "", "", ""},
		"folder's name": {"english_words", "", "", "not a language"},
		"unknown key":   {"en", "about_words", "abuot_words", "abuot_words"},
		"unknown form":  {"en", `one = "pinch"`, `ones = "pinch"`, "unit.pinch.ones"},
		"missing key":   {"en", `some = "some"`, "", "some is missing"},
		"bad number":    {"en", "half=0.5", "half", "half"},
		"decimal sign":  {"en", `decimal_separator = "."`, `decimal_separator = "'"`, "decimal_separator"},
	} {
		text := strings.Replace(string(good), c.old, c.new, 1)
		if c.old != "" && text == string(good) {
			t.Fatalf("%s: %q is not in the file", name, c.old)
		}
		_, err := Load(fstest.MapFS{c.folder + "/words.toml": {Data: []byte(text)}})
		if (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestFolderIsEnough: the made-up language works in the tests of other
// packages, but only its own folder names it.
func TestFolderIsEnough(t *testing.T) {
	made, err := Load(os.DirFS("testdata"))
	if err != nil || len(made) == 0 {
		t.Fatalf("%v %v", made, err)
	}
	for code := range made {
		if Get(code) != nil {
			t.Errorf("%s is in the program", code)
		}
		read := 0
		for _, folder := range []string{"cmd", "internal", "web", "tools"} {
			err := filepath.WalkDir("../../"+folder, func(name string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if d.IsDir() {
					if d.Name() == code {
						return filepath.SkipDir
					}
					return nil
				}
				text, err := os.ReadFile(name)
				read++
				if strings.Contains(string(text), code) {
					t.Errorf("%s names %s", name, code)
				}
				return err
			})
			if err != nil {
				t.Error(err)
			}
		}
		if read < 100 {
			t.Errorf("only %d files were read", read)
		}
	}
}
