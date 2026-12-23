package lang

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/BurntSushi/toml"
)

// TestSameAsBefore compares every word with version 1.3.0, which had them
// among its interface text. A word that is lost or changed makes saved recipes
// read differently. New words are fine.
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
		// kept reports words that are gone.
		kept := func(key string, got, want List) {
			for _, word := range want {
				if !slices.Contains(got, word) {
					t.Errorf("%s: %s lacks %q", code, key, word)
				}
			}
		}
		for key, got := range map[string]List{"range_words": p.Ranges, "about_words": p.About, "staple_words": p.Staples, "staple_joiners": p.Joiners} {
			kept(key, got, list(key))
		}
		var numbers Numbers
		if err := numbers.UnmarshalText([]byte(text("number_words"))); err != nil || len(numbers) == 0 {
			t.Errorf("%s: numbers were %v, %v", code, numbers, err)
		}
		for word, want := range numbers {
			if got, ok := p.Numbers[word]; !ok || got != want {
				t.Errorf("%s: %q is %g, was %g", code, word, got, want)
			}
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
			if key := "unit_" + unit; old[key] != nil {
				forms(key, func(n float64) string { return p.Unit(unit, n) })
				kept(key+"_also", u.Also, list(key+"_also"))
			}
			// The units that imports convert. In English, no recipe was
			// written with them, so there it is enough to understand them.
			key := "source_" + unit
			if was, _ := old[key].(map[string]any); code == "pl" && was != nil {
				forms(key, func(n float64) string { return p.Unit(unit, n) })
			} else if was != nil {
				used[key] = true
				for _, form := range was {
					kept(key, append(List{u.One, u.Other}, u.Also...), List{strings.ToLower(form.(string))})
				}
			}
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

// TestTexts runs the texts.txt of every folder.
func TestTexts(t *testing.T) {
	made, err := Load(os.DirFS("testdata"))
	if err != nil {
		t.Fatal(err)
	}
	folders := map[string]*Pack{}
	for code, p := range made {
		folders["testdata/"+code] = p
	}
	for _, code := range Codes() {
		folders[code] = Get(code)
	}
	for folder, p := range folders {
		table, err := os.ReadFile(folder + "/texts.txt")
		if err != nil {
			t.Error(err)
			continue
		}
		tested := map[string]int{}
		for row := range strings.Lines(string(table)) {
			if row = strings.TrimSpace(row); row == "" || row[0] == '#' {
				continue
			}
			want, text, _ := strings.Cut(row, " | ")
			tested[want]++
			// In one step, or in many.
			if one, many := p.Written(text), p.Written(strings.SplitAfter(text, ".")...); one != (want == "yes") || many != one {
				t.Errorf("%s: %v as one step, %v as many, want %s: %s", folder, one, many, want, text)
			}
		}
		if tested["yes"] < 2 || tested["no"] < 1 || len(tested) != 2 {
			t.Errorf("%s: %v texts are tested", folder, tested)
		}
	}
}

// TestPolishAsBefore: the check for Polish says what that of version 1.3.0
// said, which is repeated here.
func TestPolishAsBefore(t *testing.T) {
	before := func(steps []string) bool {
		all, own := 0, 0
		for _, step := range steps {
			for _, r := range strings.ToLower(step) {
				all++
				if strings.ContainsRune("ąćęłńśźż", r) {
					own++
				}
			}
		}
		return all < 120 || own*100 >= all
	}
	results := map[bool]int{}
	for length := range 260 {
		for letters := range 6 {
			text := []rune(strings.Repeat("Mix\nó. ", 60)[:length])
			for i := range min(letters, len(text)) {
				text[i*len(text)/6] = []rune("ąĆęŁńż")[i]
			}
			for _, steps := range [][]string{{string(text)}, strings.SplitAfter(string(text), ".")} {
				want := before(steps)
				results[want]++
				if got := Get("pl").Written(steps...); got != want {
					t.Errorf("%d characters with %d Polish letters: %v, was %v", length, letters, got, want)
				}
			}
		}
	}
	if results[true] < 100 || results[false] < 100 {
		t.Errorf("results %v", results)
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
	rules, err := fs.ReadFile(folders, "en/rules.toml")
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
		"no words":      {"en", `common_words = "`, "common_words = \"-\"\n# \"", "common_words is empty"},
		"decimal sign":  {"en", `decimal_separator = "."`, `decimal_separator = "'"`, "decimal_separator"},
	} {
		text := strings.Replace(string(good), c.old, c.new, 1)
		if c.old != "" && text == string(good) {
			t.Fatalf("%s: %q is not in the file", name, c.old)
		}
		files := fstest.MapFS{c.folder + "/words.toml": {Data: []byte(text)}, c.folder + "/rules.toml": {Data: rules}, c.folder + "/cups.txt": {}, c.folder + "/foods.txt": {}}
		_, err := Load(files)
		if (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, file := range []string{"en/rules.toml", "en/cups.txt", "en/foods.txt"} {
		files := fstest.MapFS{"en/words.toml": {Data: good}, "en/rules.toml": {Data: rules}, "en/cups.txt": {}, "en/foods.txt": {}}
		delete(files, file)
		if _, err := Load(files); err == nil || !strings.Contains(err.Error(), file) {
			t.Errorf("without a %s: %v", file, err)
		}
	}
	for old, wrong := range map[string]string{"cookbook = ": "cokbook = ", "steps = ": "# "} {
		text := strings.Replace(string(rules), old, wrong, 1)
		if _, err := Load(fstest.MapFS{"en/words.toml": {Data: good}, "en/rules.toml": {Data: []byte(text)}, "en/cups.txt": {}, "en/foods.txt": {}}); err == nil {
			t.Errorf("rules.toml with %q instead of %q was read", wrong, old)
		}
	}
	for cups, ok := range map[string]bool{"# note\n\nflour | plain flour, flour\n": true, "flour": false, "flour | ": false, "flour | a | ": false, "flour | a | b | c": false, "flour | flour,": false} {
		p, err := Load(fstest.MapFS{"en/words.toml": {Data: good}, "en/rules.toml": {Data: rules}, "en/cups.txt": {Data: []byte(cups)}, "en/foods.txt": {}})
		if (err == nil) != ok || ok && (len(p["en"].Cups) != 2 || p["en"].Cups[0].Key != "flour" || len(p["en"].Cups[0].Name) != 2) {
			t.Errorf("cups.txt with %q: %v", cups, err)
		}
	}
}

// TestFood: how the names in a foods.txt are matched. The names of the real
// ones are tested in package nutrition.
func TestFood(t *testing.T) {
	const table = `
# note
* | plus more/extra, for, big/huge, fresh*
- | fresh pasta, piece: pepper
pasta | pasta dry?
pepper | pepper
milk | milk 3,2%?, milk
milk_chocolate | milk chocolate
tomato | tomato/tomatoes
canned | canned tomatoes, can: tomatoes
crushed | crushed tomatoes
egg | egg
yolk | egg yolk
flour | flour white? !raw/old
juice | juice of #? lemon`
	files := fstest.MapFS{"foods.txt": {Data: []byte(table)}}
	for _, inOrder := range []bool{true, false} {
		p := &Pack{Words: Words{NameInOrder: inOrder}}
		if err := p.readFoods(files, "foods.txt"); err != nil {
			t.Fatal(err)
		}
		backwards := map[bool]string{true: "", false: "milk_chocolate"}[inOrder]
		for name, want := range map[string]string{
			"pasta": "pasta", "dry pasta": "pasta", "pasta dry": "pasta", "big pasta 2": "pasta", "huge pasta": "pasta", "big/huge pasta": "", "fresh pasta": "", "pasta sauce": "", "": "", "big": "", "2": "",
			"milk 3,2%": "milk", "3,2%": "", "milk chocolate": "milk_chocolate", "milk big chocolate": "milk_chocolate", "chocolate milk": backwards,
			"pepper": "pepper", "piece: pepper": "", "piece: big pepper": "", "can: pepper": "pepper",
			"tomatoes": "tomato", "can: tomatoes": "canned", "can: tomato": "tomato", "canned tomatoes": "canned", "crushed tomatoes": "crushed", "can: crushed tomatoes": "crushed", "tomatoes tomatoes": "",
			"egg yolk": "yolk", "2 egg yolk 2": "yolk", "plus more": "", "flour plus": "", "flour plus more": "flour", "flour plus extra": "flour", "flour extra": "", "flour plus more for 2": "flour", "egg plus more yolk": "",
			"white flour": "flour", "raw flour": "", "old white flour": "", "flour raw": "", "juice of lemon": "juice", "juice of 2 lemon": "juice",
			"egg 1 yolk": map[bool]string{true: "", false: "yolk"}[inOrder],
		} {
			unit, bare, only := strings.Cut(name, ": ")
			if !only {
				unit, bare = "g", name
			}
			if got := p.Food(bare, unit, ""); got != want {
				t.Errorf("in order %v: %q is %q, want %q", inOrder, name, got, want)
			}
		}
	}
	p := &Pack{}
	if err := p.readFoods(files, "foods.txt"); err != nil || p.Food("flour", "g", "sifted old") != "" || p.Food("flour", "g", "sifted, for bread") != "flour" {
		t.Errorf("words after a comma: %v", err)
	}
	for _, row := range []string{"milk", "milk | ", "milk | milk | milk", "milk | a, , b"} {
		if err := new(Pack).readFoods(fstest.MapFS{"foods.txt": {Data: []byte(row)}}, "foods.txt"); err == nil {
			t.Errorf("%q was read", row)
		}
	}
}

// TestCupForms: a third column has the names after an amount.
func TestCupForms(t *testing.T) {
	p := &Pack{}
	if err := p.readCups(fstest.MapFS{"cups.txt": {Data: []byte("flour | maka | maki, make\n- | ser")}}, "cups.txt"); err != nil {
		t.Fatal(err)
	}
	want := []Cup{{"flour", []string{"maka"}, false}, {"flour", []string{"maki"}, true}, {"flour", []string{"make"}, true}, {"-", []string{"ser"}, false}}
	if !slices.EqualFunc(p.Cups, want, func(a, b Cup) bool {
		return a.Key == b.Key && a.AfterAmount == b.AfterAmount && slices.Equal(a.Name, b.Name)
	}) {
		t.Errorf("%+v", p.Cups)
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
