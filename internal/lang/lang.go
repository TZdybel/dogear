// Package lang holds what Dogear knows about the languages that recipes can
// be written in: the words of ingredient lines, grammar, and what the AI is
// told about the language. Each one is a folder. Interface text is apart from
// this, in package i18n: an interface can be in a language that has no folder
// here.
package lang

import (
	"cmp"
	"embed"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/BurntSushi/toml"
)

// Adding a folder is enough: it is found by its words.toml.
//
//go:embed */words.toml */rules.toml */cups.txt */foods.txt
var folders embed.FS

var packs = func() map[string]*Pack {
	all, err := Load(folders)
	if err != nil {
		panic(err) // the files are part of the program, and tests read them all
	}
	return all
}()

// english is the language of recipes when the interface has no folder here.
const english = "en"

// Pack is everything about one recipe language.
type Pack struct {
	Code string // such as "pl"; recipes are stored with it
	Words
	Rules Rules
	Grammar
	// Cups are names of foods, to find out what a US cup of them weighs. A name
	// can fit more than one: the first counts.
	Cups []Cup
	// Foods are names of foods, to find out what is in them. Harmless are words
	// that don't make another food of any of them.
	Foods    []FoodName
	Harmless FoodWord
	endings  [][]string // the groups of word_endings
}

// Cup is a food in the table of US cups, which package nutrition has.
type Cup struct {
	Key  string   // or "-" for another food with such a name, which isn't in the table
	Name []string // the beginnings of words, all of which are in the food's name
	// AfterAmount: this is the form after an amount, as in "2 szklanki mąki".
	AfterAmount bool
}

// Fits reports whether a food has this name. words are those of the food's
// name, without accents.
func (c Cup) Fits(words []string) bool {
	return !slices.ContainsFunc(c.Name, func(start string) bool {
		start, whole := strings.CutSuffix(start, ".")
		return !slices.ContainsFunc(words, func(word string) bool {
			rest, ok := strings.CutPrefix(word, start)
			next, _ := utf8.DecodeRuneInString(rest)
			return ok && (!whole || !unicode.IsLetter(next))
		})
	})
}

// Words are the contents of a words.toml, which explains them.
type Words struct {
	Decimal  string  `toml:"decimal_separator"`
	ToTaste  string  `toml:"to_taste"`
	Some     string  `toml:"some"`
	Optional string  `toml:"optional"`
	Ranges   List    `toml:"range_words"`
	About    List    `toml:"about_words"`
	Numbers  Numbers `toml:"number_words"`
	// FractionJoiners stand between a whole number and a fraction below one, and
	// FractionWords are such fractions as words.
	FractionJoiners List    `toml:"fraction_joiners"`
	FractionWords   Numbers `toml:"fraction_words"`
	OfWords         List    `toml:"after_unit_words"`
	Articles        List    `toml:"articles"`
	GoesOn          List    `toml:"amount_goes_on_words"`
	Each            List    `toml:"each_words"`
	// Sizes say that a measure in brackets is that of one and not of all, and
	// SizesBefore do so only right before the amount.
	Sizes       List `toml:"size_words"`
	SizesBefore List `toml:"size_words_before"`
	Totals      List `toml:"total_words"` // stand before the weight of all
	// Kinds are words for the kind of a food: "gorzka=gorzkiej", "typ #".
	Kinds         List `toml:"kind_words"`
	KindAfterName bool `toml:"kind_after_name"`
	// States are words such as "zimne", with what stays of a phrase behind "=".
	States List `toml:"state_words"`
	// HowMuch are words such as "bardzo" before a state, and Not deny it.
	HowMuch List    `toml:"degree_of_state_words"`
	Not     List    `toml:"not_words"`
	Staples List    `toml:"staple_words"`
	Joiners List    `toml:"staple_joiners"`
	Times   Numbers `toml:"time_words"` // in minutes
	// TimeUnits stand after a number: "20 minutes". They are in seconds.
	TimeUnits Numbers `toml:"time_unit_words"`
	// Fahrenheit and Celsius have the words for °F and °C, and Degrees those that
	// don't say which. TemperatureRanges are between two temperatures, Or between
	// two forms of one, and Ovens are about the same heat in another oven. The
	// others tell differences from temperatures.
	Fahrenheit        List `toml:"fahrenheit_words"`
	Celsius           List `toml:"celsius_words"`
	Degrees           List `toml:"degree_words"`
	TemperatureRanges List `toml:"temperature_range_words"`
	Ovens             List `toml:"oven_words"`
	Changes           List `toml:"temperature_change_words"`
	By                List `toml:"temperature_by_words"`
	Less              List `toml:"temperature_less_words"`
	Adds              List `toml:"temperature_add_words"`
	Minus             List `toml:"minus_words"`
	Or                List `toml:"or_words"`
	Common            List `toml:"common_words"`
	Lunch             bool `toml:"lunch"`
	Rewords           bool `toml:"rewords_sources"`
	UnitEndsName      bool `toml:"unit_ends_name"`
	NameInOrder       bool `toml:"name_in_order"`
	BasicAfterUnit    bool `toml:"basic_after_unit"`
	// Endings are groups such as "/s/es": a word can change one for another of its group.
	Endings  List             `toml:"word_endings"`
	Imperial bool             `toml:"imperial"`
	Units    map[string]Unit  `toml:"unit"` // by their codes
	Fills    map[string]Forms `toml:"fill"` // how a spoon or a cup is filled
}

// Rules are the contents of a rules.toml: what the instructions for the AI
// say about this language. Package ai has the rest, with a place for each.
type Rules struct {
	Language        string `toml:"language"`
	Cookbook        string `toml:"cookbook"`
	Wording         string `toml:"wording"`
	Name            string `toml:"name"`
	NameAfterAmount string `toml:"name_after_amount"`
	Remark          string `toml:"remark"`
	RemarkOfAnother string `toml:"remark_of_another"`
	Where           string `toml:"where"`
	Steps           string `toml:"steps"`
	Video           string `toml:"video"`
	FoodNames       string `toml:"food_names"`
	Country         string `toml:"country"`
}

// Unit is a unit with more spellings of it that people type.
type Unit struct {
	Forms
	Also List `toml:"also"`
	// Adjectives are the beginnings of words such as "uncjowa" in "8-uncjowa".
	Adjectives List `toml:"adjectives"`
}

// Forms are the forms of a word after numbers of each plural category, as in
// "1 łyżka", "2 łyżki", "5 łyżek", "½ łyżki". Languages with fewer categories
// leave the others empty.
type Forms struct {
	One, Few, Many, Other string
}

// List is a list of words in small letters. In a file, commas separate them
// and "-" stands for an empty list.
type List []string

// UnmarshalText reads the list from a file.
func (l *List) UnmarshalText(text []byte) error {
	*l = nil
	for item := range strings.SplitSeq(string(text), ",") {
		if item = strings.ToLower(strings.TrimSpace(item)); item != "" && item != "-" {
			*l = append(*l, item)
		}
	}
	return nil
}

// Numbers are numbers as words: "pół=0.5, dwa=2". "-" stands for none, as in a List.
type Numbers map[string]float64

// UnmarshalText reads the numbers from a file.
func (n *Numbers) UnmarshalText(text []byte) error {
	var pairs List
	if err := pairs.UnmarshalText(text); err != nil {
		return err
	}
	*n = Numbers{}
	for _, pair := range pairs {
		word, digits, _ := strings.Cut(pair, "=")
		value, err := strconv.ParseFloat(digits, 64)
		if err != nil {
			return fmt.Errorf("%q must look like half=0.5", pair)
		}
		(*n)[word] = value
	}
	return nil
}

// Unit is the name of a unit after the number n.
func (p *Pack) Unit(code string, n float64) string { return p.after(p.Units[code].Forms, n) }

// Fill is a word such as "heaped", after the number n.
func (p *Pack) Fill(key string, n float64) string { return p.after(p.Fills[key], n) }

// after picks the form that follows n. A word that never changes has only one.
func (p *Pack) after(f Forms, n float64) string {
	form := map[string]string{"one": f.One, "few": f.Few, "many": f.Many}[p.Category(n)]
	return cmp.Or(form, f.Other)
}

// Load reads one folder for each language. The folder's name is the code of
// the language. Everyone but tests uses Codes, Get and Of instead.
func Load(files fs.FS) (map[string]*Pack, error) {
	names, err := fs.Glob(files, "*/words.toml")
	if err != nil {
		return nil, err
	}
	all := map[string]*Pack{}
	for _, name := range names {
		p := &Pack{Code: path.Dir(name)}
		if err := p.read(files, name); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if p.Grammar, err = grammar(p.Code, p.Common); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		rules := p.Code + "/rules.toml"
		if err := readTOML(files, rules, &p.Rules, neededRules); err != nil {
			return nil, fmt.Errorf("%s: %w", rules, err)
		}
		if err := p.readCups(files, p.Code+"/cups.txt"); err != nil {
			return nil, err
		}
		if err := p.readFoods(files, p.Code+"/foods.txt"); err != nil {
			return nil, err
		}
		all[p.Code] = p
	}
	return all, nil
}

// needed are the keys that every words.toml has.
var needed = []string{
	"decimal_separator", "to_taste", "some", "optional", "range_words", "about_words", "number_words", "fraction_joiners", "fraction_words", "after_unit_words", "articles", "amount_goes_on_words", "each_words", "size_words", "size_words_before", "total_words", "kind_words", "kind_after_name", "state_words", "degree_of_state_words", "not_words", "staple_words", "staple_joiners",
	"time_words", "time_unit_words", "fahrenheit_words", "celsius_words", "degree_words", "temperature_range_words", "oven_words", "temperature_change_words", "temperature_by_words", "temperature_less_words", "temperature_add_words", "minus_words", "or_words", "common_words", "lunch", "rewords_sources", "unit_ends_name", "name_in_order", "basic_after_unit", "word_endings", "imperial", "unit", "fill",
}

// neededRules are the keys that every rules.toml has.
var neededRules = []string{"language", "cookbook", "wording", "name", "name_after_amount", "remark", "remark_of_another", "where", "steps", "video", "food_names", "country"}

// readTOML reads a file into v. It must have all the needed keys and no
// others than v has.
func readTOML(files fs.FS, name string, v any, needed []string) error {
	text, err := toml.DecodeFS(files, name, v)
	if err != nil {
		return err
	}
	if unknown := text.Undecoded(); len(unknown) > 0 {
		return fmt.Errorf("unknown keys %v", unknown)
	}
	for _, key := range needed {
		if !text.IsDefined(key) {
			return fmt.Errorf("%s is missing", key)
		}
	}
	return nil
}

func (p *Pack) read(files fs.FS, name string) error {
	if err := readTOML(files, name, &p.Words, needed); err != nil {
		return err
	}
	if p.Decimal != "." && p.Decimal != "," {
		return fmt.Errorf("decimal_separator is %q, but typed lines are read with . and , only", p.Decimal)
	}
	return p.readEndings()
}

// readCups reads the names for the table of US cups.
func (p *Pack) readCups(files fs.FS, file string) error {
	return readNames(files, file, 2, func(key, name string, column int) {
		p.Cups = append(p.Cups, Cup{Key: key, Name: strings.Fields(name), AfterAmount: column == 1})
	})
}

// readNames reads a table of foods: a key and up to columns lists of names.
func readNames(files fs.FS, file string, columns int, add func(key, name string, column int)) error {
	text, err := fs.ReadFile(files, file)
	if err != nil {
		return err
	}
	for row := range strings.Lines(string(text)) {
		if row = strings.TrimSpace(row); row == "" || row[0] == '#' {
			continue
		}
		fields := strings.Split(row, "|")
		if len(fields) < 2 || len(fields) > columns+1 {
			return fmt.Errorf("%s: %q must look like key | name, name", file, row)
		}
		for i, names := range fields[1:] {
			for name := range strings.SplitSeq(names+" ", ", ") { // not the comma in "3,2%"
				if name = strings.TrimSpace(name); name == "" {
					return fmt.Errorf("%s: %q has an empty name, which would fit everything", file, row)
				}
				add(strings.TrimSpace(fields[0]), name, i)
			}
		}
	}
	return nil
}

// Codes lists the languages that recipes can be written in.
func Codes() []string { return slices.Sorted(maps.Keys(packs)) }

// Get returns the pack of a language, or nil if it has none.
func Get(code string) *Pack { return packs[code] }

// Of returns the pack for new recipes while the interface is in the language
// code: that language, or English if it has no folder.
func Of(code string) *Pack { return cmp.Or(packs[code], packs[english]) }
